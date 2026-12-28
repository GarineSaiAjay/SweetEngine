package capturefile

import (
	"bufio"
	"io"
)

// Writer writes records in the current format.
type Writer struct {
	dst     io.Writer
	buf     *bufio.Writer
	written int64
}

var _ CaptureWriter = (*Writer)(nil)

// NewWriter writes the file header to dst and returns a writer for records.
// Closing the writer closes dst if it is an io.Closer.
func NewWriter(dst io.Writer) (*Writer, error) {
	w := &Writer{dst: dst, buf: bufio.NewWriter(dst)}
	n, err := w.buf.Write(fileHeader())
	w.written = int64(n)
	return w, err
}

// WriteRecord appends a record.
func (w *Writer) WriteRecord(r *Record) error {
	frame, err := encode(r)
	if err != nil {
		return err
	}
	n, err := w.buf.Write(frame)
	w.written += int64(n)
	return err
}

// BytesWritten returns the uncompressed size of the capture so far.
func (w *Writer) BytesWritten() int64 { return w.written }

// Flush passes buffered data to dst, and flushes dst if it buffers too.
func (w *Writer) Flush() error {
	if err := w.buf.Flush(); err != nil {
		return err
	}
	if f, ok := w.dst.(interface{ Flush() error }); ok {
		return f.Flush()
	}
	return nil
}

// Close flushes and closes the writer.
func (w *Writer) Close() error {
	err := w.buf.Flush()
	if c, ok := w.dst.(io.Closer); ok {
		if cerr := c.Close(); err == nil {
			err = cerr
		}
	}
	return err
}
