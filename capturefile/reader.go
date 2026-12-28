package capturefile

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// legacySeparator ends each record in GoReplay's text format.
const legacySeparator = "🐵🙈🙉\n"

// Reader reads the current format and GoReplay's text (.gor) format.
type Reader struct {
	src      *bufio.Reader
	closer   io.Closer
	legacy   bool
	offset   int64
	sequence uint64
	err      error // sticky: set once reading cannot continue
}

var _ CaptureReader = (*Reader)(nil)

// NewReader detects the format of src. Closing the reader closes src if it is
// an io.Closer. An empty src is a capture with no records.
func NewReader(src io.Reader) (*Reader, error) {
	r := &Reader{src: bufio.NewReader(src)}
	r.closer, _ = src.(io.Closer)

	start, err := r.src.Peek(len(magic))
	if err != nil && err != io.EOF {
		return nil, readError(err, 0)
	}
	switch {
	case string(start) == magic:
		return r, r.readFileHeader()
	case len(start) > 0 && len(start) < len(magic) && string(start) == magic[:len(start)]:
		return nil, fmt.Errorf("%w: incomplete file header", ErrTruncated)
	}
	r.legacy = true
	return r, nil
}

// ReadRecord returns the next record, or io.EOF at the end of the capture.
func (r *Reader) ReadRecord() (*Record, error) {
	if r.err != nil {
		return nil, r.err
	}
	read := r.readBinary
	if r.legacy {
		read = r.readLegacy
	}
	rec, err := read()
	if err != nil && !errors.Is(err, ErrMalformed) {
		r.err = err
	}
	return rec, err
}

// Close closes the source.
func (r *Reader) Close() error {
	if r.closer != nil {
		return r.closer.Close()
	}
	return nil
}

func readError(err error, offset int64) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w at byte %d", ErrTruncated, offset)
	}
	return fmt.Errorf("reading capture at byte %d: %w", offset, err)
}

func (r *Reader) read(b []byte) error {
	n, err := io.ReadFull(r.src, b)
	r.offset += int64(n)
	if err != nil {
		return readError(err, r.offset)
	}
	return nil
}

func (r *Reader) readFileHeader() error {
	h := make([]byte, fileHeaderSize)
	if err := r.read(h); err != nil {
		return err
	}
	if binary.BigEndian.Uint32(h[12:]) != checksum(h[:12]) {
		return fmt.Errorf("%w: bad file header", ErrCorrupt)
	}
	if v := binary.BigEndian.Uint16(h[8:]); v != Version {
		return fmt.Errorf("%w: %d", ErrUnsupportedVersion, v)
	}
	return nil
}

func (r *Reader) readBinary() (*Record, error) {
	for {
		start, err := r.src.Peek(len(magic))
		if len(start) == 0 && err == io.EOF {
			return nil, io.EOF
		}
		if string(start) != magic {
			break
		}
		// Captures joined with cat have a header in the middle.
		if err := r.readFileHeader(); err != nil {
			return nil, err
		}
	}

	at := r.offset
	var prefix [prefixSize]byte
	if err := r.read(prefix[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(prefix[:4])
	if binary.BigEndian.Uint32(prefix[4:]) != checksum(prefix[:4]) || size > MaxRecordSize {
		return nil, fmt.Errorf("%w: bad record length at byte %d", ErrCorrupt, at)
	}

	// Grow as data arrives, so a short file cannot force a large allocation.
	var buf bytes.Buffer
	n, err := io.CopyN(&buf, r.src, int64(size)+checksumSize)
	r.offset += n
	if err != nil {
		return nil, readError(err, r.offset)
	}
	body := buf.Bytes()[:size]
	if binary.BigEndian.Uint32(buf.Bytes()[size:]) != checksum(body) {
		return nil, fmt.Errorf("%w: checksum mismatch in record at byte %d", ErrCorrupt, at)
	}
	return decode(body)
}

func (r *Reader) readLegacy() (*Record, error) {
	var buf bytes.Buffer
	for {
		line, err := r.src.ReadBytes('\n')
		r.offset += int64(len(line))
		if string(line) == legacySeparator && buf.Len() > 0 {
			break
		}
		buf.Write(line)
		if err == io.EOF && len(bytes.TrimSpace(buf.Bytes())) == 0 {
			return nil, io.EOF
		}
		if err != nil {
			return nil, readError(err, r.offset)
		}
	}

	data := buf.Bytes()[:buf.Len()-1] // drop the newline before the separator
	end := bytes.IndexByte(data, '\n')
	if end < 0 {
		return nil, fmt.Errorf("%w ending at byte %d: no metadata line", ErrMalformed, r.offset)
	}
	rec, err := ParseMeta(data[:end+1], data[end+1:])
	if err != nil {
		return nil, err
	}
	r.sequence++
	rec.Sequence = r.sequence
	return rec, nil
}
