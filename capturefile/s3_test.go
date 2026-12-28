package capturefile

import (
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// fakeS3 is an in-memory S3 with a small page size and injectable failures.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	uploads map[string]map[int32][]byte
	fail    map[string]int // operation name to number of calls that fail
	gets    int
	largest int // largest range returned
}

func newFakeS3() *fakeS3 {
	return &fakeS3{objects: map[string][]byte{}, uploads: map[string]map[int32][]byte{}, fail: map[string]int{}}
}

func (f *fakeS3) failing(op string) error {
	if f.fail[op] > 0 {
		f.fail[op]--
		return errors.New("injected " + op + " failure")
	}
	return nil
}

func etag(b []byte) *string { return aws.String(fmt.Sprintf("%x", md5.Sum(b))) }

func (f *fakeS3) ListObjectsV2(_ context.Context, in *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keys []string
	for name := range f.objects {
		key := strings.TrimPrefix(name, *in.Bucket+"/")
		if key != name && strings.HasPrefix(key, *in.Prefix) && key > aws.ToString(in.ContinuationToken) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	out := &s3.ListObjectsV2Output{IsTruncated: aws.Bool(len(keys) > 2)}
	if len(keys) > 2 {
		keys = keys[:2]
		out.NextContinuationToken = aws.String(keys[1])
	}
	for _, k := range keys {
		out.Contents = append(out.Contents, types.Object{Key: aws.String(k)})
	}
	return out, nil
}

func (f *fakeS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	if err := f.failing("get"); err != nil {
		return nil, err
	}
	data, ok := f.objects[*in.Bucket+"/"+*in.Key]
	if !ok {
		return nil, errors.New("NoSuchKey")
	}
	if in.IfMatch != nil && *in.IfMatch != *etag(data) {
		return nil, errors.New("PreconditionFailed")
	}
	var start, end int
	fmt.Sscanf(*in.Range, "bytes=%d-%d", &start, &end)
	if start >= len(data) {
		return nil, errors.New("InvalidRange")
	}
	end = min(end, len(data)-1)
	f.largest = max(f.largest, end-start+1)
	return &s3.GetObjectOutput{
		Body:         io.NopCloser(bytes.NewReader(data[start : end+1])),
		ContentRange: aws.String(fmt.Sprintf("bytes %d-%d/%d", start, end, len(data))),
		ETag:         etag(data),
	}, nil
}

func (f *fakeS3) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing("put"); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(in.Body)
	f.objects[*in.Bucket+"/"+*in.Key] = data
	return &s3.PutObjectOutput{}, err
}

func (f *fakeS3) CreateMultipartUpload(_ context.Context, in *s3.CreateMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing("create"); err != nil {
		return nil, err
	}
	id := fmt.Sprint(len(f.uploads), *in.Key)
	f.uploads[id] = map[int32][]byte{}
	return &s3.CreateMultipartUploadOutput{UploadId: &id}, nil
}

func (f *fakeS3) UploadPart(_ context.Context, in *s3.UploadPartInput, _ ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing("part"); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(in.Body)
	f.uploads[*in.UploadId][*in.PartNumber] = data
	return &s3.UploadPartOutput{ETag: etag(data)}, err
}

func (f *fakeS3) CompleteMultipartUpload(_ context.Context, in *s3.CompleteMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing("complete"); err != nil {
		return nil, err
	}
	var data []byte
	for i, part := range in.MultipartUpload.Parts {
		body := f.uploads[*in.UploadId][*part.PartNumber]
		if i < len(in.MultipartUpload.Parts)-1 && len(body) < MinPartSize {
			return nil, errors.New("EntityTooSmall")
		}
		data = append(data, body...)
	}
	f.objects[*in.Bucket+"/"+*in.Key] = data
	delete(f.uploads, *in.UploadId)
	return &s3.CompleteMultipartUploadOutput{}, nil
}

func (f *fakeS3) AbortMultipartUpload(_ context.Context, in *s3.AbortMultipartUploadInput, _ ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.uploads, *in.UploadId)
	return &s3.AbortMultipartUploadOutput{}, nil
}

func put(t *testing.T, b *S3, name string, data []byte) error {
	t.Helper()
	w, err := b.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	// Uneven writes, to cross part boundaries.
	for len(data) > 0 {
		n := min(len(data), 1<<20+13)
		if _, err := w.Write(data[:n]); err != nil {
			w.Close()
			return err
		}
		data = data[n:]
	}
	return w.Close()
}

func get(b *S3, name string) ([]byte, error) {
	r, err := b.Open(name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func TestS3Objects(t *testing.T) {
	fake := newFakeS3()
	b := &S3{client: fake, PartSize: MinPartSize}

	for _, size := range []int{0, 1, firstRangeSize, MinPartSize, 3*MinPartSize + 7} {
		data := bytes.Repeat([]byte("0123456789abcdef"), size/16+1)[:size]
		if err := put(t, b, "s3://bucket/object", data); err != nil {
			t.Fatal(size, err)
		}
		got, err := get(b, "s3://bucket/object")
		if err != nil || !bytes.Equal(got, data) {
			t.Fatal(size, len(got), err)
		}
	}
	if fake.largest > maxRangeSize {
		t.Fatal("range larger than the limit:", fake.largest)
	}
	if len(fake.uploads) != 0 {
		t.Fatal("unfinished uploads left behind")
	}
}

func TestS3ReadRetriesAndDetectsChanges(t *testing.T) {
	fake := newFakeS3()
	b := &S3{client: fake}
	data := make([]byte, 2*firstRangeSize)
	if err := put(t, b, "s3://bucket/object", data); err != nil {
		t.Fatal(err)
	}

	fake.fail["get"] = 2
	if got, err := get(b, "s3://bucket/object"); err != nil || len(got) != len(data) {
		t.Fatal("should retry:", err)
	}

	r, err := b.Open("s3://bucket/object")
	if err != nil {
		t.Fatal(err)
	}
	fake.objects["bucket/object"] = append(data, 1)
	if _, err := io.ReadAll(r); err == nil {
		t.Fatal("should not mix two versions of an object")
	}
}

func TestS3FailedUploadStoresNothing(t *testing.T) {
	for _, op := range []string{"create", "part", "complete"} {
		fake := newFakeS3()
		fake.fail[op] = 1
		err := put(t, &S3{client: fake, PartSize: MinPartSize}, "s3://bucket/object", make([]byte, MinPartSize+1))
		if err == nil || len(fake.objects) != 0 || len(fake.uploads) != 0 {
			t.Fatal(op, err, len(fake.objects), len(fake.uploads))
		}
	}
}

func TestS3List(t *testing.T) {
	fake := newFakeS3()
	for _, key := range []string{"a/1.sweet", "a/2.sweet", "a/3.sweet.gz", "a/4.sweet", "a/5.sweet", "b/1.sweet"} {
		fake.objects["bucket/"+key] = nil
	}
	b := &S3{client: fake}

	names, err := b.List("s3://bucket/a/")
	if err != nil || len(names) != 5 {
		t.Fatal("should follow every page:", names, err)
	}
	names, err = b.List("s3://bucket/a/*.sweet")
	want := []string{"s3://bucket/a/1.sweet", "s3://bucket/a/2.sweet", "s3://bucket/a/4.sweet", "s3://bucket/a/5.sweet"}
	if err != nil || !reflect.DeepEqual(names, want) {
		t.Fatal(names, err)
	}
}

// TestS3Server runs against a real S3-compatible server. Set SWEET_TEST_S3 to
// an existing bucket, and AWS_ENDPOINT_URL and credentials as needed.
func TestS3Server(t *testing.T) {
	bucket := os.Getenv("SWEET_TEST_S3")
	if bucket == "" {
		t.Skip("SWEET_TEST_S3 is not set")
	}
	want := randomRecords(4000) // about 16 MB, so several parts
	for _, ext := range []string{"sweet", "sweet.gz", "sweet.zst"} {
		path := fmt.Sprintf("s3://%s/test-%d/capture.%s", bucket, time.Now().UnixNano(), ext)
		w, err := Create(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range want {
			if err := w.WriteRecord(r); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}

		backend, _, _ := Resolve(path)
		names, err := backend.List(path)
		if err != nil || len(names) != 1 {
			t.Fatal(names, err)
		}
		r, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, expected := range want {
			got, err := r.ReadRecord()
			if err != nil || !reflect.DeepEqual(got, expected) {
				t.Fatalf("%s: record %d differs, err = %v", ext, i, err)
			}
		}
		if _, err := r.ReadRecord(); err != io.EOF {
			t.Fatal(ext, err)
		}
		r.Close()
	}
}
