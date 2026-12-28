// Package capturefile defines how SweetEngine stores captured traffic.
//
// The on-disk format is described in docs/Capture-format.md.
package capturefile

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

// Direction tells which way a payload travelled.
type Direction uint8

// Directions of a captured payload.
const (
	DirUnknown Direction = iota
	ClientToServer
	ServerToClient
)

// Payload types. They match the first field of the in-memory message metadata.
const (
	TypeRequest          = '1'
	TypeResponse         = '2'
	TypeReplayedResponse = '3'
	TypeSessionEnd       = '4'
	TypeRawClient        = '5'
	TypeRawServer        = '6'
	TypeRawReplayed      = '7'
)

// Errors returned by readers. Use errors.Is to test for them.
var (
	// ErrTruncated means the capture ends in the middle of a header or record.
	ErrTruncated = errors.New("capture is truncated")
	// ErrCorrupt means the capture contains bytes that fail validation.
	ErrCorrupt = errors.New("capture is corrupt")
	// ErrUnsupportedVersion means the capture was written by a newer format.
	ErrUnsupportedVersion = errors.New("unsupported capture format version")
	// ErrMalformed means one record could not be parsed. Reading can continue.
	ErrMalformed = errors.New("malformed record")
)

// Record is one captured payload.
type Record struct {
	Type      byte
	Direction Direction
	// Timestamp is when the payload started, in Unix nanoseconds.
	Timestamp int64
	// Latency is in nanoseconds, and only meaningful if HasLatency is set.
	Latency    int64
	HasLatency bool
	// Sequence is the order in which the recorder wrote the record.
	Sequence uint64
	// ID links a request with its responses.
	ID string
	// SessionID identifies the connection. It is empty if unknown.
	SessionID string
	// Source and Destination are "host:port", or empty if unknown.
	Source      string
	Destination string
	Payload     []byte
}

// CaptureReader reads records in the order they were stored.
// ReadRecord returns io.EOF after the last record.
type CaptureReader interface {
	ReadRecord() (*Record, error)
	Close() error
}

// CaptureWriter stores records.
type CaptureWriter interface {
	WriteRecord(*Record) error
	Flush() error
	Close() error
}

// ParseMeta builds a record from a metadata line, "type id timestamp [latency]\n",
// and a payload.
func ParseMeta(meta, payload []byte) (*Record, error) {
	fields := bytes.Fields(meta)
	if len(fields) < 3 || len(fields[0]) != 1 {
		return nil, fmt.Errorf("%w: metadata %q", ErrMalformed, meta)
	}
	r := &Record{Type: fields[0][0], ID: string(fields[1]), Payload: payload}

	var err error
	if r.Timestamp, err = strconv.ParseInt(string(fields[2]), 10, 64); err != nil {
		return nil, fmt.Errorf("%w: timestamp in %q", ErrMalformed, meta)
	}
	if len(fields) > 3 {
		if r.Latency, err = strconv.ParseInt(string(fields[3]), 10, 64); err != nil {
			return nil, fmt.Errorf("%w: latency in %q", ErrMalformed, meta)
		}
		r.HasLatency = true
	}

	switch r.Type {
	case TypeRequest, TypeRawClient:
		r.Direction = ClientToServer
	case TypeResponse, TypeReplayedResponse, TypeRawServer, TypeRawReplayed:
		r.Direction = ServerToClient
	}
	return r, nil
}

// Meta returns the metadata line for the record.
func (r *Record) Meta() []byte {
	if r.HasLatency {
		return []byte(fmt.Sprintf("%c %s %d %d\n", r.Type, r.ID, r.Timestamp, r.Latency))
	}
	return []byte(fmt.Sprintf("%c %s %d\n", r.Type, r.ID, r.Timestamp))
}
