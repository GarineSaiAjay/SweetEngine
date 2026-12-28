package capturefile

import (
	"bytes"
	"io"
	"testing"
)

func benchRecord() *Record {
	return &Record{Type: TypeRequest, Timestamp: 1, ID: "0123456789abcdef01234567", Payload: make([]byte, 1024)}
}

func BenchmarkWrite(b *testing.B) {
	w, err := NewWriter(io.Discard)
	if err != nil {
		b.Fatal(err)
	}
	r := benchRecord()
	b.SetBytes(int64(len(r.Payload)))
	for range b.N {
		if err := w.WriteRecord(r); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRead(b *testing.B) {
	var file bytes.Buffer
	w, err := NewWriter(&file)
	if err != nil {
		b.Fatal(err)
	}
	r := benchRecord()
	for range 1000 {
		w.WriteRecord(r)
	}
	w.Flush()
	b.SetBytes(int64(len(r.Payload)))
	var reader *Reader
	for i := range b.N {
		if i%1000 == 0 {
			if reader, err = NewReader(bytes.NewReader(file.Bytes())); err != nil {
				b.Fatal(err)
			}
		}
		if _, err := reader.ReadRecord(); err != nil {
			b.Fatal(err)
		}
	}
}
