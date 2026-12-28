package capturefile

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// Backend is a place where captures are stored. Each backend carries the same
// bytes, so the format does not depend on where a capture lives.
type Backend interface {
	// List returns the names matching a pattern.
	List(pattern string) ([]string, error)
	Open(name string) (io.ReadCloser, error)
	Create(name string) (io.WriteCloser, error)
}

// ErrUnsupportedScheme is returned for a URL with no backend.
var ErrUnsupportedScheme = errors.New("unsupported storage scheme")

// Files stores captures on the local file system.
type Files struct{}

// List expands a glob pattern.
func (Files) List(pattern string) ([]string, error) { return filepath.Glob(pattern) }

// Open opens a file for reading.
func (Files) Open(name string) (io.ReadCloser, error) { return os.Open(name) }

// Create creates or truncates a file.
func (Files) Create(name string) (io.WriteCloser, error) {
	return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0660)
}

// Resolve returns the backend for a path or URL, and the name within it.
func Resolve(path string) (Backend, string, error) {
	scheme, rest, found := strings.Cut(path, "://")
	switch {
	case !found:
		return Files{}, path, nil
	case scheme == "file":
		return Files{}, rest, nil
	case scheme == "s3":
		backend, err := DefaultS3()
		if err != nil {
			return nil, "", err
		}
		return backend, path, nil
	}
	return nil, "", fmt.Errorf("%w: %s://", ErrUnsupportedScheme, scheme)
}

type compressor interface {
	io.WriteCloser
	Flush() error
}

type compressedWriter struct {
	compressor
	dst io.Closer
}

func (c compressedWriter) Close() error {
	err := c.compressor.Close()
	if cerr := c.dst.Close(); err == nil {
		err = cerr
	}
	return err
}

type compressedReader struct {
	io.Reader
	release func()
	src     io.Closer
}

func (c compressedReader) Close() error {
	if c.release != nil {
		c.release()
	}
	return c.src.Close()
}

// Compress wraps dst in the compression that the name's extension asks for:
// ".gz" for gzip, ".zst" for zstd. Closing the result closes dst.
func Compress(name string, dst io.WriteCloser) io.WriteCloser {
	switch {
	case strings.HasSuffix(name, ".gz"):
		return compressedWriter{gzip.NewWriter(dst), dst}
	case strings.HasSuffix(name, ".zst"):
		// The options are fixed and valid, so there is no error to handle.
		z, _ := zstd.NewWriter(dst, zstd.WithEncoderConcurrency(1))
		return compressedWriter{z, dst}
	}
	return dst
}

// Decompress is the reverse of Compress. Closing the result closes src.
func Decompress(name string, src io.ReadCloser) (io.ReadCloser, error) {
	switch {
	case strings.HasSuffix(name, ".gz"):
		gz, err := gzip.NewReader(src)
		if err != nil {
			return nil, readError(err, 0)
		}
		return compressedReader{Reader: gz, src: src}, nil
	case strings.HasSuffix(name, ".zst"):
		z, err := zstd.NewReader(src, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
		if err != nil {
			return nil, readError(err, 0)
		}
		return compressedReader{Reader: z, release: z.Close, src: src}, nil
	}
	return src, nil
}

// Open opens a capture for reading.
func Open(path string) (*Reader, error) {
	backend, name, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	raw, err := backend.Open(name)
	if err != nil {
		return nil, err
	}
	src, err := Decompress(name, raw)
	if err != nil {
		raw.Close()
		return nil, err
	}
	r, err := NewReader(src)
	if err != nil {
		src.Close()
		return nil, err
	}
	return r, nil
}

// Create creates a capture for writing.
func Create(path string) (*Writer, error) {
	backend, name, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	dst, err := backend.Create(name)
	if err != nil {
		return nil, err
	}
	return NewWriter(Compress(name, dst))
}
