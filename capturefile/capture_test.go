package capturefile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/rand"
	"path/filepath"
	"reflect"
	"testing"
)

func randomRecords(n int) []*Record {
	rnd := rand.New(rand.NewSource(1))
	records := make([]*Record, n)
	for i := range records {
		payload := make([]byte, rnd.Intn(8192))
		rnd.Read(payload)
		// Bytes that would break a delimiter-based format.
		payload = append(payload, ("\n" + legacySeparator + magic)...)
		records[i] = &Record{
			Type: TypeRequest, Direction: ClientToServer,
			Timestamp: rnd.Int63(), Latency: -rnd.Int63(), HasLatency: i%2 == 0,
			Sequence: uint64(i), ID: "abc", SessionID: "session",
			Source: "10.0.0.1:5000", Destination: "[::1]:80", Payload: payload,
		}
	}
	return records
}

func readAll(data []byte) (records []*Record, err error) {
	r, err := NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	for {
		rec, err := r.ReadRecord()
		if err == io.EOF {
			return records, nil
		}
		if err != nil {
			return records, err
		}
		records = append(records, rec)
	}
}

func write(t testing.TB, records []*Record) []byte {
	var buf bytes.Buffer
	w, err := NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if err := w.WriteRecord(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if w.BytesWritten() != int64(buf.Len()) {
		t.Fatalf("BytesWritten = %d, size = %d", w.BytesWritten(), buf.Len())
	}
	return buf.Bytes()
}

func TestRoundTrip(t *testing.T) {
	want := randomRecords(100)
	got, err := readAll(write(t, want))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("records differ after round trip")
	}
}

func TestFiles(t *testing.T) {
	want := randomRecords(10)
	for _, name := range []string{"plain.sweet", "packed.sweet.gz", "packed.sweet.zst"} {
		path := "file://" + filepath.Join(t.TempDir(), name)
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
		r, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, expected := range want {
			got, err := r.ReadRecord()
			if err != nil || !reflect.DeepEqual(got, expected) {
				t.Fatalf("%s: record differs, err = %v", name, err)
			}
		}
		if _, err := r.ReadRecord(); err != io.EOF {
			t.Fatalf("%s: want EOF, got %v", name, err)
		}
		r.Close()
	}
}

func TestEveryTruncationIsReported(t *testing.T) {
	records := randomRecords(3)
	for _, r := range records {
		r.Payload = r.Payload[len(r.Payload)-20:]
	}
	data := write(t, records)

	// Cuts that fall exactly between records leave a valid, shorter capture.
	boundary := map[int]bool{0: true}
	for i := 0; i <= len(records); i++ {
		boundary[len(write(t, records[:i]))] = true
	}
	for n := 0; n < len(data); n++ {
		_, err := readAll(data[:n])
		if boundary[n] && err != nil {
			t.Fatalf("cut at %d: %v", n, err)
		}
		if !boundary[n] && !errors.Is(err, ErrTruncated) {
			t.Fatalf("cut at %d: want ErrTruncated, got %v", n, err)
		}
	}
}

func TestEveryFlippedByteIsReported(t *testing.T) {
	records := randomRecords(2)
	for _, r := range records {
		r.Payload = r.Payload[len(r.Payload)-20:]
	}
	data := write(t, records)

	// A damaged magic number makes the file look like text, so start after it.
	for i := len(magic); i < len(data); i++ {
		damaged := append([]byte(nil), data...)
		damaged[i] ^= 0xff
		if _, err := readAll(damaged); !errors.Is(err, ErrCorrupt) && !errors.Is(err, ErrTruncated) {
			t.Fatalf("byte %d: want ErrCorrupt, got %v", i, err)
		}
	}
}

func TestNewerVersion(t *testing.T) {
	h := fileHeader()
	binary.BigEndian.PutUint16(h[8:], Version+1)
	binary.BigEndian.PutUint32(h[12:], checksum(h[:12]))
	if _, err := readAll(h); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatal("want ErrUnsupportedVersion, got", err)
	}
}

func TestJoinedCaptures(t *testing.T) {
	data := write(t, randomRecords(2))
	got, err := readAll(append(append([]byte(nil), data...), data...))
	if err != nil || len(got) != 4 {
		t.Fatal(len(got), err)
	}
}

func TestLegacy(t *testing.T) {
	data := "1 a 5 7\nGET / HTTP/1.1\r\n\r\n\n" + legacySeparator + "2 a 6\nline one\nline two\n" + legacySeparator
	got, err := readAll([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || string(got[0].Meta()) != "1 a 5 7\n" || string(got[0].Payload) != "GET / HTTP/1.1\r\n\r\n" ||
		string(got[1].Meta()) != "2 a 6\n" || string(got[1].Payload) != "line one\nline two" {
		t.Fatalf("unexpected records: %+v", got)
	}

	if _, err := readAll([]byte(data[:len(data)-3])); !errors.Is(err, ErrTruncated) {
		t.Fatal("want ErrTruncated, got", err)
	}

	r, _ := NewReader(bytes.NewReader([]byte("junk\n" + legacySeparator + data)))
	if _, err := r.ReadRecord(); !errors.Is(err, ErrMalformed) {
		t.Fatal("want ErrMalformed, got", err)
	}
	if rec, err := r.ReadRecord(); err != nil || rec.ID != "a" {
		t.Fatal("reading should continue after a malformed record:", err)
	}
}

func TestUnknownScheme(t *testing.T) {
	if _, err := Open("ftp://bucket/key"); !errors.Is(err, ErrUnsupportedScheme) {
		t.Fatal(err)
	}
}

func FuzzReader(f *testing.F) {
	f.Add(write(f, randomRecords(1)))
	f.Add([]byte("1 a 5 7\nbody\n" + legacySeparator))
	f.Fuzz(func(t *testing.T, data []byte) {
		readAll(data) // must not panic or hang
	})
}
