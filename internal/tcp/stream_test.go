package tcp

import (
	"strings"
	"testing"
	"time"
)

type rawFeed struct {
	parser   *MessageParser
	messages chan *Message
}

func newRawFeed(t *testing.T) rawFeed {
	messages := make(chan *Message, 100)
	parser := NewMessageParser(messages, []uint16{80}, nil, time.Second, false)
	parser.Sessions = NewSessionTracker(0)
	parser.UseRawDecoder()
	t.Cleanup(func() { parser.Close() })
	return rawFeed{parser, messages}
}

func (f rawFeed) client(seq uint32, flags, data string) { f.parser.handle(packet(0, seq, flags, data)) }

func (f rawFeed) server(seq uint32, flags, data string) {
	p := packet(0, seq, flags, data)
	p.SrcIP, p.DstIP = p.DstIP, p.SrcIP
	p.SrcPort, p.DstPort = p.DstPort, p.SrcPort
	p.Direction = DirOutcoming
	f.parser.handle(p)
}

// take returns what has been passed on, as ">client <server" data and closes,
// checking that timestamps only increase.
func (f rawFeed) take(t *testing.T) string {
	t.Helper()
	var got []string
	var last time.Time
	for {
		select {
		case m := <-f.messages:
			if !m.Start.After(last) {
				t.Fatal("timestamps must increase:", last, m.Start)
			}
			last = m.Start
			switch {
			case m.Closed != "":
				got = append(got, m.Closed)
			case m.Direction == DirIncoming:
				got = append(got, ">"+string(m.Chunk))
			default:
				got = append(got, "<"+string(m.Chunk))
			}
		default:
			return strings.Join(got, " ")
		}
	}
}

func (f rawFeed) expect(t *testing.T, want string) {
	t.Helper()
	if got := f.take(t); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRawStreamOrder(t *testing.T) {
	f := newRawFeed(t)
	f.client(99, "S", "")
	f.client(103, "A", "def") // ahead of a gap
	f.expect(t, "")
	f.client(106, "A", "ghi")
	f.client(100, "A", "abc")
	f.expect(t, ">abc >def >ghi")
	f.client(100, "A", "abc")    // retransmission
	f.client(106, "A", "ghijkl") // overlaps what was passed on
	f.expect(t, ">jkl")
	f.client(112, "A", "\x00\x00\x00") // zero bytes are data here
	f.expect(t, ">\x00\x00\x00")
}

func TestRawStreamClose(t *testing.T) {
	f := newRawFeed(t)
	f.client(99, "S", "")
	f.server(499, "SA", "")
	f.client(100, "FA", "ask") // half close
	f.expect(t, ">ask")
	f.server(500, "A", "answer")
	f.server(506, "FA", "")
	f.expect(t, "<answer FIN")

	// The server is not captured: the client's FIN is enough.
	f = newRawFeed(t)
	f.client(99, "S", "")
	f.client(103, "FA", "def") // FIN arrives before data preceding it
	f.expect(t, "")
	f.client(100, "A", "abc")
	f.expect(t, ">abc >def FIN")
}

func TestRawStreamGap(t *testing.T) {
	f := newRawFeed(t)
	f.client(99, "S", "")
	f.client(100, "A", "abc")
	f.client(200, "A", "xyz")
	f.parser.decoder.Expire(time.Unix(2, 0))
	f.expect(t, ">abc") // still time for a retransmission
	f.parser.decoder.Expire(time.Unix(60, 0))
	f.expect(t, "GAP")
	f.client(103, "A", "late")
	f.expect(t, "")
}

func TestIPLength(t *testing.T) {
	header := make([]byte, 40)
	header[0], header[3] = 0x45, 40
	if n := ipLength(append(header, make([]byte, 6)...)); n != 40 {
		t.Fatal("padding should be cut:", n)
	}
	header[3] = 0 // segmentation offload
	if n := ipLength(header); n != 0 {
		t.Fatal(n)
	}
}
