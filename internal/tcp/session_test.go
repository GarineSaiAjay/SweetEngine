package tcp

import (
	"net"
	"testing"
	"time"

	"github.com/GarineSaiAjay/SweetEngine/proto"
)

func packet(at int, seq uint32, flags string, payload string) *Packet {
	p := &Packet{
		SrcIP: net.IPv4(10, 0, 0, 1), DstIP: net.IPv4(10, 0, 0, 2),
		SrcPort: 5000, DstPort: 80, Direction: DirIncoming,
		Seq: seq, Ack: 1, Timestamp: time.Unix(int64(at), 0), Payload: []byte(payload),
	}
	for _, f := range flags {
		switch f {
		case 'S':
			p.SYN = true
		case 'A':
			p.ACK = true
		case 'F':
			p.FIN = true
		case 'R':
			p.RST = true
		}
	}
	return p
}

func TestSessionTracker(t *testing.T) {
	tracker := NewSessionTracker(time.Minute)
	observe := func(p *Packet) (string, string) { return tracker.Observe(p, len(p.Payload) > 0) }

	first, _ := observe(packet(0, 100, "S", ""))
	if first == "" {
		t.Fatal("a SYN should open a session")
	}
	if id, _ := observe(packet(0, 100, "S", "")); id != first {
		t.Fatal("a retransmitted SYN is the same connection")
	}

	// The response direction belongs to the same connection.
	response := packet(1, 7, "A", "HTTP/1.1 200 OK")
	response.SrcIP, response.DstIP = response.DstIP, response.SrcIP
	response.SrcPort, response.DstPort = response.DstPort, response.SrcPort
	response.Direction = DirOutcoming
	if id, _ := observe(response); id != first {
		t.Fatal("both directions should share an ID")
	}

	id, ended := observe(packet(2, 101, "FA", ""))
	if id != first || ended != "FIN" {
		t.Fatal("FIN:", id, ended)
	}
	if _, ended := observe(packet(2, 102, "FA", "")); ended != "" {
		t.Fatal("a connection closes once")
	}
	if id, _ := observe(packet(3, 101, "A", "late retransmission")); id != first {
		t.Fatal("a retransmission just after closing keeps the ID")
	}

	second, _ := observe(packet(4, 900, "S", ""))
	if second == first {
		t.Fatal("a new SYN on the same ports is a new connection")
	}
	if _, ended := observe(packet(5, 901, "R", "")); ended != "RST" {
		t.Fatal("RST:", ended)
	}

	// Without the SYN, as when capture starts in the middle of a connection.
	third, _ := observe(packet(20, 5, "A", "data"))
	if third == "" || third == second {
		t.Fatal("data after a close should open a new session")
	}
	if id, _ := observe(packet(50, 9, "A", "data")); id != third {
		t.Fatal("still the same session")
	}
	if id, _ := observe(packet(200, 9, "A", "data")); id == third {
		t.Fatal("an idle session should expire")
	}
	if id, _ := observe(packet(500, 9, "A", "")); id != "" {
		t.Fatal("an ACK alone should not open a session")
	}
}

func httpParser() (*MessageParser, chan *Message) {
	messages := make(chan *Message, 100)
	parser := NewMessageParser(messages, []uint16{80}, nil, time.Minute, false)
	parser.Start = func(p *Packet) (bool, bool) { return proto.HasRequestTitle(p.Payload), false }
	parser.End = func(m *Message) bool {
		return !m.MissingChunk() && proto.HasFullPayload(m, m.PacketData()...)
	}
	return parser, messages
}

func collect(t *testing.T, messages chan *Message, n int) (got []string) {
	t.Helper()
	for range n {
		select {
		case m := <-messages:
			if m.Closed != "" {
				got = append(got, m.Closed)
			} else {
				got = append(got, string(m.Data()))
			}
		case <-time.After(time.Second):
			t.Fatalf("got %d of %d messages: %q", len(got), n, got)
		}
	}
	return got
}

func TestPipelinedRequestsInOnePacket(t *testing.T) {
	parser, messages := httpParser()
	defer parser.Close()

	a := "GET /a HTTP/1.1\r\nHost: x\r\n\r\n"
	b := "POST /b HTTP/1.1\r\nContent-Length: 3\r\n\r\nxyz"
	c := "GET /c HTTP/1.1\r\n\r\n"
	parser.handle(packet(0, 1, "A", a+b+c))

	got := collect(t, messages, 3)
	if got[0] != a || got[1] != b || got[2] != c {
		t.Fatalf("%q", got)
	}
}

func TestSequenceWraparound(t *testing.T) {
	parser, messages := httpParser()
	defer parser.Close()

	head := "POST / HTTP/1.1\r\nContent-Length: 6\r\n\r\nabc"
	start := ^uint32(0) - uint32(len(head)) + 1 // the body begins at sequence 0
	parser.handle(packet(0, 0, "A", "def"))     // arrives first
	parser.handle(packet(0, start, "A", head))

	if got := collect(t, messages, 1); got[0] != head+"def" {
		t.Fatalf("%q", got)
	}
}

func TestCloseIsReportedAfterData(t *testing.T) {
	parser, messages := httpParser()
	parser.Sessions = NewSessionTracker(0)
	parser.ReportClose = true
	defer parser.Close()

	request := "GET / HTTP/1.1\r\n\r\n"
	parser.handle(packet(0, 1, "FA", request))

	m := <-messages
	event := <-messages
	if m.Closed != "" || event.Closed != "FIN" || m.SessionID == "" || m.SessionID != event.SessionID {
		t.Fatalf("%+v %+v", m, event)
	}
	if event.StreamID != string(m.UUID()[:16]) {
		t.Fatal("the event should share the request's stream ID:", event.StreamID, string(m.UUID()))
	}
}
