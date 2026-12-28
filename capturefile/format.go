package capturefile

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

const (
	// Version is the format version this package writes.
	Version = 1

	magic          = "SWEETCAP"
	fileHeaderSize = 16
	prefixSize     = 8
	checksumSize   = 4
	fixedSize      = 27

	// MaxRecordSize limits the size of one encoded record body.
	MaxRecordSize = 256 << 20
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

func checksum(b []byte) uint32 { return crc32.Checksum(b, castagnoli) }

func fileHeader() []byte {
	h := make([]byte, fileHeaderSize)
	copy(h, magic)
	binary.BigEndian.PutUint16(h[8:], Version)
	binary.BigEndian.PutUint32(h[12:], checksum(h[:12]))
	return h
}

// encode returns the complete frame for a record.
func encode(r *Record) ([]byte, error) {
	strs := [...]string{r.ID, r.SessionID, r.Source, r.Destination}
	headerLen := fixedSize
	for _, s := range strs {
		headerLen += 2 + len(s)
	}
	if headerLen > 0xffff {
		return nil, fmt.Errorf("record header is too large: %d bytes", headerLen)
	}
	bodyLen := 2 + headerLen + len(r.Payload)
	if bodyLen > MaxRecordSize {
		return nil, fmt.Errorf("record is too large: %d bytes", bodyLen)
	}

	frame := make([]byte, 0, prefixSize+bodyLen+checksumSize)
	frame = binary.BigEndian.AppendUint32(frame, uint32(bodyLen))
	frame = binary.BigEndian.AppendUint32(frame, checksum(frame[:4]))
	frame = binary.BigEndian.AppendUint16(frame, uint16(headerLen))

	var flags byte
	if r.HasLatency {
		flags |= 1
	}
	frame = append(frame, r.Type, byte(r.Direction), flags)
	frame = binary.BigEndian.AppendUint64(frame, uint64(r.Timestamp))
	frame = binary.BigEndian.AppendUint64(frame, uint64(r.Latency))
	frame = binary.BigEndian.AppendUint64(frame, r.Sequence)
	for _, s := range strs {
		frame = binary.BigEndian.AppendUint16(frame, uint16(len(s)))
		frame = append(frame, s...)
	}
	frame = append(frame, r.Payload...)
	return binary.BigEndian.AppendUint32(frame, checksum(frame[prefixSize:])), nil
}

// decode parses a record body whose checksum has already been verified.
func decode(body []byte) (*Record, error) {
	if len(body) < 2 {
		return nil, fmt.Errorf("%w: record too short", ErrCorrupt)
	}
	headerLen := int(binary.BigEndian.Uint16(body))
	if headerLen < fixedSize || 2+headerLen > len(body) {
		return nil, fmt.Errorf("%w: bad header length %d", ErrCorrupt, headerLen)
	}
	h := body[2 : 2+headerLen]

	r := &Record{
		Type:       h[0],
		Direction:  Direction(h[1]),
		HasLatency: h[2]&1 != 0,
		Timestamp:  int64(binary.BigEndian.Uint64(h[3:])),
		Latency:    int64(binary.BigEndian.Uint64(h[11:])),
		Sequence:   binary.BigEndian.Uint64(h[19:]),
		Payload:    body[2+headerLen:],
	}

	h = h[fixedSize:]
	for _, dst := range []*string{&r.ID, &r.SessionID, &r.Source, &r.Destination} {
		if len(h) < 2 || 2+int(binary.BigEndian.Uint16(h)) > len(h) {
			return nil, fmt.Errorf("%w: bad field in record header", ErrCorrupt)
		}
		n := int(binary.BigEndian.Uint16(h))
		*dst = string(h[2 : 2+n])
		h = h[2+n:]
	}
	// Any bytes left belong to fields added by a later writer.
	return r, nil
}
