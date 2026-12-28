package sweetengine

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GarineSaiAjay/SweetEngine/capturefile"
	"github.com/GarineSaiAjay/SweetEngine/internal/size"
)

// S3OutputConfig holds the settings specific to s3:// outputs. Segment size
// comes from FileOutputConfig.SizeLimit.
type S3OutputConfig struct {
	SegmentAge time.Duration `json:"output-s3-segment-age"`
	PartSize   size.Size     `json:"output-s3-part-size"`
	SpoolDir   string        `json:"output-s3-spool"`
	SpoolLimit size.Size     `json:"output-s3-spool-limit"`
}

const (
	defaultSegmentSize = 32 << 20
	defaultSpoolLimit  = 1 << 30
	spoolRetryMax      = time.Minute
)

// S3Output writes captures to S3 as a series of segment objects.
//
// Without a spool, records stream straight into a multipart upload and writing
// blocks while a part uploads. A segment that cannot be uploaded is lost.
//
// With a spool, segments are written to disk and uploaded in the background.
// They are deleted only once uploaded, so they survive restarts. While the
// spool is full, new records are dropped.
type S3Output struct {
	url     string
	backend capturefile.Backend
	config  S3OutputConfig
	maxSize int64

	mu       sync.Mutex
	segment  *s3Segment
	count    int
	sequence uint64
	closed   bool

	spool   *spool
	dropped uint64

	stop chan struct{}
	done sync.WaitGroup
}

type s3Segment struct {
	writer  *capturefile.Writer
	object  io.WriteCloser // the upload or spool file under any compression
	created time.Time
	records int
}

// NewS3Output writes to url, which may contain the date patterns that file
// outputs accept, such as "s3://bucket/%Y-%m-%d/capture.sweet.zst".
func NewS3Output(url string, fileConfig *FileOutputConfig, config *S3OutputConfig) *S3Output {
	backend, err := capturefile.DefaultS3()
	if err != nil {
		log.Fatal("[OUTPUT-S3] ", err)
	}
	backend.PartSize = int(config.PartSize)

	o, err := newS3Output(url, backend, int64(fileConfig.SizeLimit), *config)
	if err != nil {
		log.Fatal("[OUTPUT-S3] ", err)
	}
	return o
}

func newS3Output(url string, backend capturefile.Backend, maxSize int64, config S3OutputConfig) (*S3Output, error) {
	if _, key, err := capturefile.ParseS3URL(url); err != nil || key == "" {
		return nil, fmt.Errorf("output needs the form s3://bucket/key, got %q", url)
	}
	if strings.Contains(url, "%r") || strings.Contains(url, "%t") {
		return nil, errors.New("%r and %t are not supported for s3:// outputs")
	}
	if maxSize <= 0 {
		maxSize = defaultSegmentSize
	}
	if config.SegmentAge <= 0 {
		config.SegmentAge = time.Minute
	}
	if config.SpoolLimit <= 0 {
		config.SpoolLimit = defaultSpoolLimit
	}

	o := &S3Output{url: url, backend: backend, config: config, maxSize: maxSize, stop: make(chan struct{})}

	if config.SpoolDir != "" {
		// Each destination gets its own directory, so recovered segments
		// cannot be sent to the wrong place.
		dir := filepath.Join(config.SpoolDir, fmt.Sprintf("%x", sha1.Sum([]byte(url)))[:12])
		s, err := openSpool(dir, backend, int64(config.SpoolLimit))
		if err != nil {
			return nil, err
		}
		o.spool = s
	}

	o.done.Add(1)
	go o.maintain()
	return o, nil
}

// segmentName gives each segment its own key, so that restarts and other
// instances do not overwrite earlier objects.
func (o *S3Output) segmentName(now time.Time) string {
	name := o.url
	for pattern, layout := range map[string]string{"%Y": "2006", "%m": "01", "%d": "02", "%H": "15", "%M": "04", "%S": "05"} {
		name = strings.ReplaceAll(name, pattern, now.Format(layout))
	}
	name = strings.ReplaceAll(name, "%NS", fmt.Sprint(now.Nanosecond()))
	name = strings.ReplaceAll(name, "%i", instanceID)

	dir, file := name[:strings.LastIndex(name, "/")+1], name[strings.LastIndex(name, "/")+1:]
	stem, ext, found := strings.Cut(file, ".")
	if found {
		ext = "." + ext
	}
	return fmt.Sprintf("%s%s_%s_%s_%06d%s", dir, stem, now.UTC().Format("20060102T150405"), instanceID, o.count, ext)
}

// open starts a segment. The caller holds o.mu.
func (o *S3Output) open() error {
	now := time.Now()
	o.count++
	name := o.segmentName(now)

	var object io.WriteCloser
	var err error
	if o.spool != nil {
		object, err = o.spool.create(name)
	} else {
		object, err = o.backend.Create(name)
	}
	if err != nil {
		return err
	}
	writer, err := capturefile.NewWriter(capturefile.Compress(name, object))
	if err != nil {
		return err
	}
	o.segment = &s3Segment{writer: writer, object: object, created: now}
	return nil
}

// finish completes the open segment, if any. The caller holds o.mu.
func (o *S3Output) finish() {
	s := o.segment
	if s == nil {
		return
	}
	o.segment = nil

	if err := s.writer.Close(); err != nil {
		if o.spool == nil {
			atomic.AddUint64(&o.dropped, uint64(s.records))
		}
		Debug(0, fmt.Sprintf("[OUTPUT-S3] lost a segment of %d records: %v", s.records, err))
	}
}

// discard abandons the open segment after a failed write. Spooled segments are
// kept, since recovery can save the records before the failure.
func (o *S3Output) discard(err error) {
	s := o.segment
	o.segment = nil
	if a, ok := s.object.(capturefile.Aborter); ok {
		a.Abort()
		atomic.AddUint64(&o.dropped, uint64(s.records))
	} else {
		s.writer.Close()
	}
	Debug(0, fmt.Sprintf("[OUTPUT-S3] abandoned a segment of %d records: %v", s.records, err))
}

// PluginWrite adds a message to the current segment. Upload failures are logged
// rather than returned, so that they do not stop other outputs.
func (o *S3Output) PluginWrite(msg *Message) (int, error) {
	record, err := capturefile.ParseMeta(msg.Meta, msg.Data)
	if err != nil {
		Debug(0, "[OUTPUT-S3] skipping record:", err)
		return 0, nil
	}
	record.SessionID, record.Source, record.Destination = msg.SessionID, msg.Source, msg.Destination

	o.mu.Lock()
	defer o.mu.Unlock()

	if o.closed {
		return 0, io.ErrClosedPipe
	}
	if o.spool != nil && o.spool.full() {
		if n := atomic.AddUint64(&o.dropped, 1); n%1000 == 1 {
			Debug(0, fmt.Sprintf("[OUTPUT-S3] spool is full, %d records dropped so far", n))
		}
		return 0, nil
	}
	if o.segment == nil {
		if err := o.open(); err != nil {
			atomic.AddUint64(&o.dropped, 1)
			Debug(0, "[OUTPUT-S3] dropping record:", err)
			return 0, nil
		}
	}

	o.sequence++
	record.Sequence = o.sequence

	before := o.segment.writer.BytesWritten()
	o.segment.records++
	if err := o.segment.writer.WriteRecord(record); err != nil {
		o.discard(err)
		return 0, nil
	}
	n := int(o.segment.writer.BytesWritten() - before)

	if o.segment.writer.BytesWritten() >= o.maxSize {
		o.finish()
	}
	return n, nil
}

// maintain flushes spool files and ends segments that are old enough.
func (o *S3Output) maintain() {
	defer o.done.Done()
	ticker := time.NewTicker(min(time.Second, o.config.SegmentAge))
	defer ticker.Stop()

	for {
		select {
		case <-o.stop:
			return
		case <-ticker.C:
		}

		o.mu.Lock()
		if s := o.segment; s != nil {
			if time.Since(s.created) >= o.config.SegmentAge {
				o.finish()
			} else if o.spool != nil {
				if err := s.writer.Flush(); err != nil {
					o.discard(err)
				}
			}
		}
		o.mu.Unlock()
	}
}

// Close uploads what remains. Spooled segments that cannot be uploaded now stay
// on disk for the next start.
func (o *S3Output) Close() error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	o.finish()
	o.mu.Unlock()

	close(o.stop)
	o.done.Wait()

	var err error
	if o.spool != nil {
		err = o.spool.close()
	}
	if n := atomic.LoadUint64(&o.dropped); n > 0 {
		Debug(0, fmt.Sprintf("[OUTPUT-S3] %d records were dropped", n))
	}
	return err
}

func (o *S3Output) String() string {
	return "S3 output: " + o.url
}

// spool keeps segments on disk until they are uploaded. A segment is a data
// file and a ".dest" file holding its destination URL. The data file ends in
// ".part" while being written and ".ready" once complete.
type spool struct {
	dir     string
	backend capturefile.Backend
	limit   int64
	used    atomic.Int64
	unlock  func()

	wake, stop chan struct{}
	done       sync.WaitGroup
}

func openSpool(dir string, backend capturefile.Backend, limit int64) (*spool, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	unlock, err := lockDir(dir)
	if err != nil {
		return nil, fmt.Errorf("spool %s is in use: %w", dir, err)
	}
	s := &spool{dir: dir, backend: backend, limit: limit, unlock: unlock,
		wake: make(chan struct{}, 1), stop: make(chan struct{})}
	s.recover()

	files, _ := filepath.Glob(filepath.Join(dir, "*.ready"))
	for _, f := range files {
		if info, err := os.Stat(f); err == nil {
			s.used.Add(info.Size())
		}
	}

	s.done.Add(1)
	go s.upload()
	return s, nil
}

// recover keeps the complete records of segments that were being written when
// the process stopped.
func (s *spool) recover() {
	parts, _ := filepath.Glob(filepath.Join(s.dir, "*.part"))
	for _, part := range parts {
		base := strings.TrimSuffix(part, ".part")
		saved, err := salvage(base)
		if err != nil {
			// Left in place for a later attempt or for inspection.
			Debug(0, fmt.Sprintf("[OUTPUT-S3] cannot recover %s: %v", part, err))
			continue
		}
		os.Remove(part)
		Debug(0, fmt.Sprintf("[OUTPUT-S3] recovered %d records from an unfinished segment", saved))
	}
}

func salvage(base string) (records int, err error) {
	dest, err := os.ReadFile(base + ".dest")
	if err != nil {
		return 0, err
	}
	file, err := os.Open(base + ".part")
	if err != nil {
		return 0, err
	}
	defer file.Close()

	var reader *capturefile.Reader
	src, err := capturefile.Decompress(string(dest), file)
	if err == nil {
		reader, err = capturefile.NewReader(src)
	}
	if errors.Is(err, capturefile.ErrTruncated) {
		os.Remove(base + ".dest") // nothing was written
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer reader.Close()

	out, err := os.OpenFile(base+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return 0, err
	}
	writer, err := capturefile.NewWriter(capturefile.Compress(string(dest), out))
	if err != nil {
		return 0, err
	}
	for {
		record, err := reader.ReadRecord()
		if err != nil {
			break // the end, or the point where writing stopped
		}
		if err := writer.WriteRecord(record); err != nil {
			return records, err
		}
		records++
	}
	if records == 0 {
		out.Close()
		os.Remove(base + ".dest")
		return 0, os.Remove(base + ".tmp")
	}
	if err := writer.Flush(); err != nil {
		return records, err
	}
	if err := out.Sync(); err != nil {
		return records, err
	}
	if err := writer.Close(); err != nil {
		return records, err
	}
	return records, os.Rename(base+".tmp", base+".ready")
}

type spoolFile struct {
	*os.File
	spool *spool
	base  string
}

func (f *spoolFile) Write(p []byte) (int, error) {
	n, err := f.File.Write(p)
	f.spool.used.Add(int64(n))
	return n, err
}

// Close marks the segment ready for upload.
func (f *spoolFile) Close() error {
	err := f.File.Sync()
	if cerr := f.File.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err // recovered on the next start
	}
	if err := os.Rename(f.base+".part", f.base+".ready"); err != nil {
		return err
	}
	select {
	case f.spool.wake <- struct{}{}:
	default:
	}
	return nil
}

func (s *spool) create(dest string) (io.WriteCloser, error) {
	base := filepath.Join(s.dir, fmt.Sprintf("%020d_%s", time.Now().UnixNano(), instanceID))
	if err := os.WriteFile(base+".dest", []byte(dest), 0600); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(base+".part", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	return &spoolFile{File: f, spool: s, base: base}, nil
}

func (s *spool) full() bool { return s.used.Load() >= s.limit }

// send uploads every ready segment, oldest first.
func (s *spool) send() error {
	files, err := filepath.Glob(filepath.Join(s.dir, "*.ready"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, ready := range files {
		if err := s.sendOne(strings.TrimSuffix(ready, ".ready")); err != nil {
			return err
		}
	}
	return nil
}

func (s *spool) sendOne(base string) error {
	dest, err := os.ReadFile(base + ".dest")
	if err != nil {
		return err
	}
	file, err := os.Open(base + ".ready")
	if err != nil {
		return err
	}
	defer file.Close()

	object, err := s.backend.Create(string(dest))
	if err != nil {
		return err
	}
	n, err := io.Copy(object, file)
	if err != nil {
		if a, ok := object.(capturefile.Aborter); ok {
			a.Abort()
		}
		return err
	}
	if err := object.Close(); err != nil {
		return err
	}
	if err := os.Remove(base + ".ready"); err != nil {
		return err
	}
	s.used.Add(-n)
	return os.Remove(base + ".dest")
}

// upload sends segments as they become ready, backing off after failures.
func (s *spool) upload() {
	defer s.done.Done()
	var delay time.Duration

	for {
		if err := s.send(); err != nil {
			delay = min(max(2*delay, time.Second), spoolRetryMax)
			Debug(0, fmt.Sprintf("[OUTPUT-S3] upload failed, retrying in %s: %v", delay, err))
			select {
			case <-s.stop:
				return
			case <-time.After(delay):
				continue
			}
		}
		delay = 0
		select {
		case <-s.stop:
			return
		case <-s.wake:
		}
	}
}

// close makes one last attempt to upload, then releases the directory.
func (s *spool) close() error {
	close(s.stop)
	s.done.Wait()
	defer s.unlock()

	if err := s.send(); err != nil {
		return fmt.Errorf("segments remain in %s for the next start: %w", s.dir, err)
	}
	return nil
}
