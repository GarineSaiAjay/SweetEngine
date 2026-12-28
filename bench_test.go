package sweetengine

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func BenchmarkSessionReplay(b *testing.B) {
	var got atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got.Add(1) }))
	defer server.Close()
	Settings.RecognizeTCPSessions = true
	defer func() { Settings.RecognizeTCPSessions = false }()
	output := NewHTTPOutput(server.URL, &HTTPOutputConfig{}).(*HTTPOutput)
	defer output.Close()
	sessions := []string{"a", "b", "c", "d", "e", "f", "g", "h"}

	b.ResetTimer()
	for i := range b.N {
		output.PluginWrite(request(sessions[i%len(sessions)], "/"))
	}
	for start := time.Now(); got.Load() < int64(b.N); time.Sleep(time.Millisecond) {
		if time.Since(start) > 30*time.Second {
			b.Fatalf("replayed %d of %d", got.Load(), b.N)
		}
	}
}

func BenchmarkBinaryReplay(b *testing.B) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	defer listener.Close()
	received := make(chan int64, 1)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		n, _ := io.Copy(io.Discard, c)
		c.Close()
		received <- n
	}()
	output := NewBinaryOutput(listener.Addr().String(), &BinaryOutputConfig{}).(*BinaryOutput)
	chunk := make([]byte, 16<<10)
	b.SetBytes(int64(len(chunk)))

	b.ResetTimer()
	for range b.N {
		output.PluginWrite(rawMsg(RawClientPayload, "a", chunk))
	}
	output.Close()
	if n := <-received; n != int64(b.N*len(chunk)) {
		b.Fatal("received", n)
	}
}

// The inherited client closed connections with their responses unread, and lost
// requests once the target started refusing new ones.
func TestHTTPOutputReusesConnections(t *testing.T) {
	var opened, got atomic.Int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, 16<<10))
		got.Add(1)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	server.Start()
	defer server.Close()
	const workers = 10
	output := NewHTTPOutput(server.URL, &HTTPOutputConfig{WorkersMin: workers, WorkersMax: workers}).(*HTTPOutput)
	defer output.Close()

	const total = 500
	for range total {
		output.PluginWrite(request("", "/"))
	}
	for start := time.Now(); got.Load() < total; time.Sleep(time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("replayed", got.Load())
		}
	}
	if n := opened.Load(); n > 2*workers {
		t.Fatal("connections opened:", n)
	}
}
