package sweetengine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GarineSaiAjay/SweetEngine/internal/capture"
	"github.com/GarineSaiAjay/SweetEngine/internal/tcp"
)

// echoServer speaks a made-up protocol: it sends a greeting, then answers each
// frame (a length and a body) with the same frame. It records the frames of
// each connection.
type echoServer struct {
	net.Listener
	mu       sync.Mutex
	conns    []*echoConn
	early    int // frames that arrived before the previous reply was sent
	delay    time.Duration
	greeting string
}

type echoConn struct {
	frames []string
	closed bool
}

func newEchoServer(t *testing.T) *echoServer {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &echoServer{Listener: l, greeting: "hi"}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func frame(body string) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
}

func readFrame(r io.Reader) (string, error) {
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return "", err
	}
	body := make([]byte, n)
	_, err := io.ReadFull(r, body)
	return string(body), err
}

func (s *echoServer) serve(c net.Conn) {
	defer c.Close()
	record := &echoConn{}
	s.mu.Lock()
	s.conns = append(s.conns, record)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		record.closed = true
		s.mu.Unlock()
	}()

	frames := make(chan string, 1000)
	go func() {
		defer close(frames)
		for {
			body, err := readFrame(c)
			if err != nil {
				return
			}
			frames <- body
		}
	}()

	time.Sleep(s.delay)
	c.Write(frame(s.greeting))
	for body := range frames {
		time.Sleep(s.delay)
		s.mu.Lock()
		record.frames = append(record.frames, body)
		s.early += len(frames)
		s.mu.Unlock()
		c.Write(frame(body))
	}
}

// wait returns each connection's frames once n connections have closed.
func (s *echoServer) wait(t *testing.T, n int) map[string]int {
	t.Helper()
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		s.mu.Lock()
		got, closed := map[string]int{}, 0
		for _, c := range s.conns {
			if c.closed {
				closed++
				got[strings.Join(c.frames, " ")]++
			}
		}
		s.mu.Unlock()
		if closed == n {
			return got
		}
		if time.Since(start) > 10*time.Second {
			t.Fatalf("%d of %d connections closed: %v", closed, n, got)
		}
	}
}

func rawMsg(kind byte, session string, data []byte) *Message {
	return &Message{Meta: payloadHeader(kind, uuid(), 1, 0), Data: data, SessionID: session}
}

func binaryOutput(t *testing.T, address string, config BinaryOutputConfig) *BinaryOutput {
	o := NewBinaryOutput(address, &config).(*BinaryOutput)
	t.Cleanup(func() { o.Close() })
	return o
}

func TestBinaryOutputWaits(t *testing.T) {
	for _, mode := range []BinaryWait{WaitNone, WaitReply, WaitBytes} {
		t.Run(string(mode), func(t *testing.T) {
			server := newEchoServer(t)
			server.delay = 30 * time.Millisecond
			o := binaryOutput(t, server.Addr().String(), BinaryOutputConfig{Wait: mode})

			o.PluginWrite(rawMsg(RawServerPayload, "a", frame("hi")))
			for _, body := range []string{"one", "two", "three"} {
				o.PluginWrite(rawMsg(RawClientPayload, "a", frame(body)))
				o.PluginWrite(rawMsg(RawServerPayload, "a", frame(body)))
			}
			o.PluginWrite(rawMsg(SessionEndPayload, "a", []byte("FIN")))

			if got := server.wait(t, 1); got["one two three"] != 1 {
				t.Fatal(got)
			}
			server.mu.Lock()
			defer server.mu.Unlock()
			if waited := server.early == 0; waited != (mode != WaitNone) {
				t.Fatal("frames sent early:", server.early)
			}
		})
	}
}

func TestBinaryOutputDoesNotReconnect(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var mu sync.Mutex
	accepted := 0
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			accepted++
			mu.Unlock()
			c.(*net.TCPConn).SetLinger(0)
			c.Close()
		}
	}()

	o := binaryOutput(t, l.Addr().String(), BinaryOutputConfig{Timeout: time.Second})
	for range 50 {
		o.PluginWrite(rawMsg(RawClientPayload, "a", make([]byte, 1000)))
		time.Sleep(2 * time.Millisecond)
	}
	o.Close()
	mu.Lock()
	defer mu.Unlock()
	if accepted != 1 || o.failed.Load() != 1 {
		t.Fatal("connections:", accepted, "failed:", o.failed.Load())
	}
}

type upperEncoder struct{}

func (upperEncoder) Encode(w io.Writer, chunk []byte) error {
	_, err := w.Write(append(chunk[:4:4], bytes.ToUpper(chunk[4:])...))
	return err
}

func TestBinaryOutputEncoderAndResponses(t *testing.T) {
	server := newEchoServer(t)
	o := binaryOutput(t, server.Addr().String(), BinaryOutputConfig{
		TrackResponses: true,
		NewEncoder:     func() Encoder { return upperEncoder{} },
	})
	o.PluginWrite(rawMsg(RawClientPayload, "a", frame("abc")))

	var got []byte
	for len(got) < len(frame("hi"))+len(frame("ABC")) {
		msg, err := o.PluginRead()
		if err != nil || msg.Meta[0] != RawReplayedPayload || msg.SessionID != "a" {
			t.Fatal(msg, err)
		}
		got = append(got, msg.Data...)
	}
	if string(got) != string(frame("hi"))+string(frame("ABC")) {
		t.Fatalf("%q", got)
	}
}

func TestLimiterKeepsStreamsWhole(t *testing.T) {
	half := &Limiter{limit: 50, isPercent: true}
	kept := 0
	for i := range 200 {
		session := fmt.Sprint("session", i)
		first := half.limited(rawMsg(RawClientPayload, session, nil))
		for range 10 {
			if half.limited(rawMsg(RawClientPayload, session, nil)) != first {
				t.Fatal("part of a session was dropped")
			}
		}
		if !first {
			kept++
		}
	}
	if kept < 60 || kept > 140 {
		t.Fatal("kept sessions:", kept)
	}
	if rate := (&Limiter{limit: 0}); rate.limited(rawMsg(RawClientPayload, "a", nil)) {
		t.Fatal("raw payloads must not be rate limited")
	}
}

// TestBinaryEndToEnd captures live connections speaking a custom protocol and
// replays them, both directly and from a file.
func TestBinaryEndToEnd(t *testing.T) {
	origin := newEchoServer(t)
	_, port, _ := net.SplitHostPort(origin.Addr().String())

	input := NewRAWInput("127.0.0.1:"+port, RAWInputConfig{Engine: capture.EnginePcap, Protocol: tcp.ProtocolBinary, TrackResponse: true})
	live := newEchoServer(t)
	file := filepath.Join(t.TempDir(), "capture.sweet")
	fileOutput := NewFileOutput(file, &FileOutputConfig{Append: true, FlushInterval: time.Second})
	liveOutput := binaryOutput(t, live.Addr().String(), BinaryOutputConfig{Wait: WaitBytes})

	plugins := &InOutPlugins{Inputs: []PluginReader{input}, Outputs: []PluginWriter{liveOutput, fileOutput}}
	plugins.All = []interface{}{input, liveOutput, fileOutput}
	emitter := NewEmitter()
	emitter.Start(plugins, "")

	// Frames: empty, all zero bytes, containing the text separator, and large.
	bodies := []string{"", string(make([]byte, 100)), payloadSeparator, strings.Repeat("0123456789", 30000), "bye"}
	const clients = 3
	var conns []net.Conn
	for c := range clients {
		conn, err := net.Dial("tcp", origin.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		if _, err := readFrame(conn); err != nil {
			t.Fatal(c, err)
		}
	}
	want := map[string]int{}
	sent := make([][]string, clients)
	for _, body := range bodies {
		for c, conn := range conns {
			b := fmt.Sprintf("client%d:%s", c, body)
			sent[c] = append(sent[c], b)
			if _, err := conn.Write(frame(b)); err != nil {
				t.Fatal(err)
			}
			if reply, err := readFrame(conn); err != nil || reply != b {
				t.Fatal("echo:", err)
			}
		}
	}
	for c, conn := range conns {
		want[strings.Join(sent[c], " ")]++
		conn.Close()
	}

	check := func(name string, got map[string]int) {
		t.Helper()
		for frames := range want {
			if got[frames] != 1 {
				var sizes []int
				for g := range got {
					sizes = append(sizes, len(g))
				}
				t.Fatalf("%s: connections differ, sizes %v", name, sizes)
			}
		}
	}
	check("live", live.wait(t, clients))
	emitter.Close()

	replayed := newEchoServer(t)
	fileInput := NewFileInput(file, false, 100, 0, false)
	output := binaryOutput(t, replayed.Addr().String(), BinaryOutputConfig{Wait: WaitBytes})
	plugins = &InOutPlugins{Inputs: []PluginReader{fileInput}, Outputs: []PluginWriter{output}}
	plugins.All = []interface{}{fileInput, output}
	emitter = NewEmitter()
	emitter.Start(plugins, "")
	defer emitter.Close()

	check("file", replayed.wait(t, clients))
}
