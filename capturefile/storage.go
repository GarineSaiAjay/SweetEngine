package capturefile

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	}
	return nil, "", fmt.Errorf("%w: %s://", ErrUnsupportedScheme, scheme)
}

type gzipWriter struct {
	*gzip.Writer
	dst io.Closer
}

func (g gzipWriter) Close() error {
	err := g.Writer.Close()
	if cerr := g.dst.Close(); err == nil {
		err = cerr
	}
	return err
}

type gzipReader struct {
	*gzip.Reader
	src io.Closer
}

func (g gzipReader) Close() error { return g.src.Close() }

// Compress wraps dst in the compression that the name's extension asks for.
func Compress(name string, dst io.WriteCloser) io.WriteCloser {
	if strings.HasSuffix(name, ".gz") {
		return gzipWriter{gzip.NewWriter(dst), dst}
	}
	return dst
}

// Open opens a capture for reading.
func Open(path string) (*Reader, error) {
	backend, name, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	var src io.ReadCloser
	if src, err = backend.Open(name); err != nil {
		return nil, err
	}
	if strings.HasSuffix(name, ".gz") {
		gz, err := gzip.NewReader(src)
		if err != nil {
			src.Close()
			return nil, readError(err, 0)
		}
		src = gzipReader{gz, src}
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
