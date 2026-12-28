package sweetengine

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GarineSaiAjay/SweetEngine/capturefile"
)

// memoryBackend stores objects in memory, and can be made unavailable.
type memoryBackend struct {
	mu      sync.Mutex
	objects map[string][]byte
	down    bool
}

func newMemoryBackend() *memoryBackend { return &memoryBackend{objects: map[string][]byte{}} }

type memoryObject struct {
	bytes.Buffer
	backend *memoryBackend
	name    string
}

func (o *memoryObject) Close() error {
	o.backend.mu.Lock()
	defer o.backend.mu.Unlock()
	if o.backend.down {
		return errors.New("storage is down")
	}
	o.backend.objects[o.name] = o.Bytes()
	return nil
}

func (b *memoryBackend) Create(name string) (io.WriteCloser, error) {
	return &memoryObject{backend: b, name: name}, nil
}

func (b *memoryBackend) Open(name string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(b.objects[name])), nil
}

func (b *memoryBackend) List(string) (names []string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for name := range b.objects {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (b *memoryBackend) setDown(down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = down
}

// ids returns the record IDs stored in all objects.
func (b *memoryBackend) ids(t *testing.T) (ids []string) {
	t.Helper()
	names, _ := b.List("")
	for _, name := range names {
		src, _ := b.Open(name)
		src, err := capturefile.Decompress(name, src)
		if err != nil {
			t.Fatal(name, err)
		}
		r, err := capturefile.NewReader(src)
		if err != nil {
			t.Fatal(name, err)
		}
		for {
			record, err := r.ReadRecord()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(name, err)
			}
			ids = append(ids, record.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func writeIDs(t *testing.T, o *S3Output, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if _, err := o.PluginWrite(&Message{Meta: []byte("1 " + id + " 1\n"), Data: []byte("data")}); err != nil {
			t.Fatal(err)
		}
	}
}

const testURL = "s3://bucket/%Y/capture.sweet.zst"

func TestS3OutputSegments(t *testing.T) {
	backend := newMemoryBackend()
	o, err := newS3Output(testURL, backend, 100, S3OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	writeIDs(t, o, "a", "b", "c", "d", "e")
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	names, _ := backend.List("")
	if len(names) < 2 {
		t.Fatal("should rotate by size:", names)
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "s3://bucket/"+time.Now().Format("2006")+"/capture_") || !strings.HasSuffix(name, ".sweet.zst") {
			t.Fatal("unexpected name:", name)
		}
	}
	if got := strings.Join(backend.ids(t), ""); got != "abcde" {
		t.Fatal(got)
	}
	if _, err := o.PluginWrite(&Message{Meta: []byte("1 f 1\n")}); err != io.ErrClosedPipe {
		t.Fatal("write after close:", err)
	}
}

func TestS3OutputSegmentAge(t *testing.T) {
	backend := newMemoryBackend()
	o, err := newS3Output(testURL, backend, 0, S3OutputConfig{SegmentAge: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	writeIDs(t, o, "a")
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if names, _ := backend.List(""); len(names) == 1 {
			break
		}
		if time.Since(start) > 2*time.Second {
			t.Fatal("an idle segment should still be uploaded")
		}
	}
}

func TestS3SpoolSurvivesOutageAndRestart(t *testing.T) {
	backend := newMemoryBackend()
	backend.setDown(true)
	config := S3OutputConfig{SpoolDir: t.TempDir()}

	o, err := newS3Output(testURL, backend, 0, config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newS3Output(testURL, backend, 0, config); err == nil {
		t.Fatal("a spool should not be shared")
	}
	writeIDs(t, o, "a", "b")
	if err := o.Close(); err == nil {
		t.Fatal("should report segments left behind")
	}

	backend.setDown(false)
	o, err = newS3Output(testURL, backend, 0, config)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(backend.ids(t), ""); got != "ab" {
		t.Fatal(got)
	}
	left, _ := filepath.Glob(filepath.Join(config.SpoolDir, "*", "*_*"))
	if len(left) != 0 {
		t.Fatal("spool should be empty:", left)
	}
}

func TestS3SpoolRecoversUnfinishedSegment(t *testing.T) {
	for _, ext := range []string{"sweet", "sweet.gz", "sweet.zst"} {
		backend := newMemoryBackend()
		config := S3OutputConfig{SpoolDir: t.TempDir()}
		url := "s3://bucket/capture." + ext

		o, err := newS3Output(url, backend, 0, config)
		if err != nil {
			t.Fatal(err)
		}
		writeIDs(t, o, "a", "b", "c")

		// Stop without closing the segment, as a killed process would.
		o.mu.Lock()
		if err := o.segment.writer.Flush(); err != nil {
			t.Fatal(err)
		}
		o.segment, o.closed = nil, true
		o.mu.Unlock()
		close(o.stop)
		close(o.spool.stop)
		o.spool.done.Wait()
		o.spool.unlock()

		o, err = newS3Output(url, backend, 0, config)
		if err != nil {
			t.Fatal(err)
		}
		if err := o.Close(); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(backend.ids(t), ""); got != "abc" {
			t.Fatal(ext, got)
		}
	}
}

func TestS3SpoolLimit(t *testing.T) {
	backend := newMemoryBackend()
	backend.setDown(true)
	o, err := newS3Output("s3://bucket/capture.sweet", backend, 1, S3OutputConfig{SpoolDir: t.TempDir(), SpoolLimit: 200})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	for i := 0; i < 100; i++ {
		writeIDs(t, o, "a")
	}
	if o.dropped == 0 || o.spool.used.Load() > 400 {
		t.Fatal("should drop records while full:", o.dropped, o.spool.used.Load())
	}
}

func TestInputFileManySegments(t *testing.T) {
	dir := t.TempDir()
	// Segments written out of name order, replayed in time order.
	for name, records := range map[string]string{"a": "5 6", "b": "1 2", "c": "3 4"} {
		w, err := capturefile.Create(filepath.Join(dir, name+".sweet"))
		if err != nil {
			t.Fatal(err)
		}
		for _, ts := range strings.Fields(records) {
			record, _ := capturefile.ParseMeta([]byte("1 "+ts+" "+ts+"\n"), []byte("x"))
			w.WriteRecord(record)
		}
		w.Close()
	}
	os.WriteFile(filepath.Join(dir, "empty.sweet"), nil, 0600)

	input := NewFileInput(filepath.Join(dir, "*.sweet"), false, 100, 0, false)
	defer input.Close()
	var got string
	for i := 0; i < 6; i++ {
		msg, err := input.PluginRead()
		if err != nil {
			t.Fatal(err)
		}
		got += strings.Fields(string(msg.Meta))[1]
	}
	if got != "123456" {
		t.Fatal(got)
	}
}
