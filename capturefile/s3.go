package capturefile

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
	// MinPartSize is the smallest multipart upload part S3 accepts.
	MinPartSize = 5 << 20
	// DefaultPartSize is the upload part size used if none is set.
	DefaultPartSize = 8 << 20
	// MaxParts is the largest number of parts in one upload.
	MaxParts = 10000

	firstRangeSize = 64 << 10
	maxRangeSize   = 4 << 20
	readAttempts   = 4
	requestTimeout = 5 * time.Minute
)

// s3API is the part of the S3 client that captures need.
type s3API interface {
	s3.ListObjectsV2APIClient
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	CreateMultipartUpload(context.Context, *s3.CreateMultipartUploadInput, ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	UploadPart(context.Context, *s3.UploadPartInput, ...func(*s3.Options)) (*s3.UploadPartOutput, error)
	CompleteMultipartUpload(context.Context, *s3.CompleteMultipartUploadInput, ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	AbortMultipartUpload(context.Context, *s3.AbortMultipartUploadInput, ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
}

// S3 stores captures in S3 or a compatible service. Names are
// "s3://bucket/key" URLs.
type S3 struct {
	// PartSize is the upload part size. Writers buffer one part in memory.
	PartSize int
	client   s3API
}

var _ Backend = (*S3)(nil)

var (
	defaultS3Once sync.Once
	defaultS3     *S3
	defaultS3Err  error
)

// DefaultS3 returns a backend configured by the standard AWS credential and
// configuration chain: environment variables, shared config files, and IAM roles.
//
// A custom endpoint set with AWS_ENDPOINT_URL or AWS_ENDPOINT_URL_S3 is
// addressed path-style, as MinIO and most compatible services expect.
func DefaultS3() (*S3, error) {
	defaultS3Once.Do(func() {
		cfg, err := config.LoadDefaultConfig(context.Background())
		if err != nil {
			defaultS3Err = fmt.Errorf("loading AWS configuration: %w", err)
			return
		}
		if cfg.Region == "" {
			cfg.Region = "us-east-1"
		}
		custom := os.Getenv("AWS_ENDPOINT_URL") != "" || os.Getenv("AWS_ENDPOINT_URL_S3") != ""
		defaultS3 = &S3{client: s3.NewFromConfig(cfg, func(o *s3.Options) { o.UsePathStyle = custom })}
	})
	return defaultS3, defaultS3Err
}

// ParseS3URL splits "s3://bucket/key".
func ParseS3URL(url string) (bucket, key string, err error) {
	rest, ok := strings.CutPrefix(url, "s3://")
	bucket, key, _ = strings.Cut(rest, "/")
	if !ok || bucket == "" {
		return "", "", fmt.Errorf("not an s3://bucket/key URL: %q", url)
	}
	return bucket, key, nil
}

// List returns the objects under a prefix. If the pattern contains wildcards,
// keys must also match it, as with path.Match.
func (b *S3) List(pattern string) (names []string, err error) {
	bucket, key, err := ParseS3URL(pattern)
	if err != nil {
		return nil, err
	}
	prefix := key
	wildcard := strings.IndexAny(key, "*?[")
	if wildcard >= 0 {
		prefix = key[:wildcard]
	}

	pages := s3.NewListObjectsV2Paginator(b.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})
	for pages.HasMorePages() {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		page, err := pages.NextPage(ctx)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("listing %s: %w", pattern, err)
		}
		for _, object := range page.Contents {
			name := aws.ToString(object.Key)
			if wildcard >= 0 {
				if ok, err := path.Match(key, name); err != nil {
					return nil, err
				} else if !ok {
					continue
				}
			}
			names = append(names, "s3://"+bucket+"/"+name)
		}
	}
	return names, nil
}

// Open returns a reader that fetches the object in ranges, holding one range in
// memory and no connection open between requests.
func (b *S3) Open(name string) (io.ReadCloser, error) {
	bucket, key, err := ParseS3URL(name)
	if err != nil {
		return nil, err
	}
	r := &s3Reader{client: b.client, bucket: bucket, key: key, name: name, size: -1, next: firstRangeSize}
	if err := r.fetch(); err != nil {
		return nil, err
	}
	return r, nil
}

type s3Reader struct {
	client            s3API
	bucket, key, name string
	etag              *string
	offset, size      int64
	next              int64 // size of the next range
	chunk             []byte
	closed            bool
}

func (r *s3Reader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, os.ErrClosed
	}
	if len(r.chunk) == 0 {
		if r.offset >= r.size {
			return 0, io.EOF
		}
		if err := r.fetch(); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.chunk)
	r.chunk = r.chunk[n:]
	return n, nil
}

func (r *s3Reader) Close() error {
	r.closed = true
	return nil
}

// fetch reads the next range, retrying if the transfer breaks.
func (r *s3Reader) fetch() (err error) {
	for attempt := 0; attempt < readAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*attempt) * 200 * time.Millisecond)
		}
		if err = r.fetchOnce(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("reading %s at byte %d: %w", r.name, r.offset, err)
}

func (r *s3Reader) fetchOnce() error {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	input := &s3.GetObjectInput{
		Bucket: aws.String(r.bucket),
		Key:    aws.String(r.key),
		Range:  aws.String(fmt.Sprintf("bytes=%d-%d", r.offset, r.offset+r.next-1)),
		// Fail rather than mix two versions of an object that was replaced.
		IfMatch: r.etag,
	}
	out, err := r.client.GetObject(ctx, input)
	if err != nil {
		// An empty object has no satisfiable range.
		if r.offset == 0 && strings.Contains(err.Error(), "InvalidRange") {
			r.size = 0
			return nil
		}
		return err
	}
	defer out.Body.Close()

	chunk, err := io.ReadAll(out.Body)
	if err != nil {
		return err
	}
	var start, end, size int64
	if _, err := fmt.Sscanf(aws.ToString(out.ContentRange), "bytes %d-%d/%d", &start, &end, &size); err != nil {
		return fmt.Errorf("unexpected Content-Range %q", aws.ToString(out.ContentRange))
	}
	if start != r.offset || int64(len(chunk)) != end-start+1 {
		return fmt.Errorf("short or misplaced range %q", aws.ToString(out.ContentRange))
	}

	r.chunk, r.size, r.etag = chunk, size, out.ETag
	r.offset += int64(len(chunk))
	r.next = min(r.next*4, maxRangeSize)
	return nil
}

// Aborter is implemented by writers whose output can be discarded.
type Aborter interface{ Abort() error }

// Create returns a writer that uploads an object in parts. The object appears
// only when the writer is closed.
func (b *S3) Create(name string) (io.WriteCloser, error) {
	bucket, key, err := ParseS3URL(name)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, fmt.Errorf("missing object key in %q", name)
	}
	size := b.PartSize
	if size == 0 {
		size = DefaultPartSize
	}
	return &s3Writer{client: b.client, bucket: bucket, key: key, name: name, partSize: max(size, MinPartSize)}, nil
}

type s3Writer struct {
	client            s3API
	bucket, key, name string
	partSize          int
	buf               bytes.Buffer
	uploadID          *string
	parts             []types.CompletedPart
	err               error
	done              bool
}

var _ Aborter = (*s3Writer)(nil)

func (w *s3Writer) Write(p []byte) (n int, err error) {
	if w.done {
		return 0, os.ErrClosed
	}
	for len(p) > 0 && w.err == nil {
		space := min(w.partSize-w.buf.Len(), len(p))
		w.buf.Write(p[:space])
		p, n = p[space:], n+space
		if w.buf.Len() == w.partSize {
			w.err = w.uploadPart()
		}
	}
	return n, w.err
}

func (w *s3Writer) uploadPart() error {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	if w.uploadID == nil {
		out, err := w.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
			Bucket: aws.String(w.bucket), Key: aws.String(w.key),
		})
		if err != nil {
			return fmt.Errorf("starting upload of %s: %w", w.name, err)
		}
		w.uploadID = out.UploadId
	}
	if len(w.parts) >= MaxParts {
		return fmt.Errorf("uploading %s: more than %d parts", w.name, MaxParts)
	}

	number := aws.Int32(int32(len(w.parts) + 1))
	out, err := w.client.UploadPart(ctx, &s3.UploadPartInput{
		Bucket: aws.String(w.bucket), Key: aws.String(w.key),
		UploadId: w.uploadID, PartNumber: number,
		Body: bytes.NewReader(w.buf.Bytes()),
	})
	if err != nil {
		return fmt.Errorf("uploading part %d of %s: %w", *number, w.name, err)
	}
	w.parts = append(w.parts, types.CompletedPart{ETag: out.ETag, PartNumber: number})
	w.buf.Reset()
	return nil
}

// Close completes the upload. If it fails, the upload is aborted and nothing
// is stored.
func (w *s3Writer) Close() error {
	if w.done {
		return w.err
	}
	if w.err == nil {
		w.err = w.finish()
	}
	if w.err != nil {
		w.Abort()
	}
	w.done = true
	return w.err
}

func (w *s3Writer) finish() error {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	// A small object needs only one request.
	if w.uploadID == nil {
		_, err := w.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(w.bucket), Key: aws.String(w.key),
			Body: bytes.NewReader(w.buf.Bytes()),
		})
		if err != nil {
			return fmt.Errorf("uploading %s: %w", w.name, err)
		}
		return nil
	}
	if w.buf.Len() > 0 {
		if err := w.uploadPart(); err != nil {
			return err
		}
	}
	_, err := w.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(w.bucket), Key: aws.String(w.key), UploadId: w.uploadID,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: w.parts},
	})
	if err != nil {
		return fmt.Errorf("completing upload of %s: %w", w.name, err)
	}
	return nil
}

// Abort discards the upload.
func (w *s3Writer) Abort() error {
	w.done = true
	w.buf.Reset()
	if w.uploadID == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := w.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket: aws.String(w.bucket), Key: aws.String(w.key), UploadId: w.uploadID,
	})
	w.uploadID = nil
	return err
}
