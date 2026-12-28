package sweetengine

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GarineSaiAjay/SweetEngine/internal/capture"
	"github.com/GarineSaiAjay/SweetEngine/internal/tcp"
)

// replayTarget records which connection each request arrived on.
type replayTarget struct {
	*httptest.Server
	mu    sync.Mutex
	paths map[string][]string // connection address to request paths
	got   chan struct{}
	delay time.Duration
}

func newReplayTarget() *replayTarget {
	r := &replayTarget{paths: map[string][]string{}, got: make(chan struct{}, 1000)}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		time.Sleep(r.delay)
		r.mu.Lock()
		r.paths[req.RemoteAddr] = append(r.paths[req.RemoteAddr], req.URL.Path)
		r.mu.Unlock()
		// A body the client must read before it can reuse the connection.
		w.Write(make([]byte, 64<<10))
		r.got <- struct{}{}
	}))
	return r
}

func (r *replayTarget) wait(t *testing.T, n int) {
	t.Helper()
	for range n {
		select {
		case <-r.got:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for replayed requests: ", r.connections())
		}
	}
}

// connections lists the requests seen on each connection.
func (r *replayTarget) connections() (all []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, paths := range r.paths {
		all = append(all, strings.Join(paths, " "))
	}
	return all
}

func (r *replayTarget) expect(t *testing.T, want ...string) {
	t.Helper()
	got := map[string]int{}
	for _, c := range r.connections() {
		got[c]++
	}
	for _, c := range want {
		got[c]--
	}
	for _, n := range got {
		if n != 0 {
			t.Fatalf("connections: %q, want %q", r.connections(), want)
		}
	}
}

func sessionOutput(t *testing.T, url string, config HTTPOutputConfig) *HTTPOutput {
	Settings.RecognizeTCPSessions = true
	t.Cleanup(func() { Settings.RecognizeTCPSessions = false })
	o := NewHTTPOutput(url, &config).(*HTTPOutput)
	t.Cleanup(func() { o.Close() })
	return o
}

func request(session, path string) *Message {
	return &Message{
		Meta:      []byte("1 aaaaaaaaaaaaaaaaaaaaaaaa 1 0\n"),
		Data:      []byte("GET " + path + " HTTP/1.1\r\nHost: x\r\n\r\n"),
		SessionID: session,
	}
}

func sessionEnd(session string) *Message {
	return &Message{Meta: []byte("4 aaaaaaaaaaaaaaaaaaaaaaaa 1 0\n"), Data: []byte("FIN"), SessionID: session}
}

func TestSessionReplayPinsAndOrders(t *testing.T) {
	target := newReplayTarget()
	defer target.Close()
	target.delay = time.Millisecond
	output := sessionOutput(t, target.URL, HTTPOutputConfig{})

	want := map[string][]string{}
	for i := range 20 {
		for _, s := range []string{"a", "b", "c"} {
			path := fmt.Sprintf("/%s%d", s, i)
			want[s] = append(want[s], path)
			output.PluginWrite(request(s, path))
		}
	}
	target.wait(t, 60)
	target.expect(t, strings.Join(want["a"], " "), strings.Join(want["b"], " "), strings.Join(want["c"], " "))
	if n := output.sessions.reconnects.Load(); n != 0 {
		t.Fatal("unexpected reconnects:", n)
	}
}

func TestSessionReplayClose(t *testing.T) {
	target := newReplayTarget()
	defer target.Close()
	output := sessionOutput(t, target.URL, HTTPOutputConfig{})

	output.PluginWrite(request("a", "/1"))
	output.PluginWrite(request("a", "/2"))
	output.PluginWrite(sessionEnd("a"))
	output.PluginWrite(request("a", "/3"))
	target.wait(t, 3)
	target.expect(t, "/1 /2", "/3")
}

func TestSessionReplayLimit(t *testing.T) {
	target := newReplayTarget()
	defer target.Close()
	output := sessionOutput(t, target.URL, HTTPOutputConfig{MaxSessions: 2, QueueLen: 1})

	for i := range 6 {
		output.PluginWrite(request(fmt.Sprint(i), fmt.Sprintf("/%d", i)))
		output.sessions.mu.Lock()
		live := output.sessions.live
		output.sessions.mu.Unlock()
		if live > 2 {
			t.Fatal("too many sessions:", live)
		}
	}
	target.wait(t, 6)
}

func TestSessionReplayIdleTimeout(t *testing.T) {
	target := newReplayTarget()
	defer target.Close()
	output := sessionOutput(t, target.URL, HTTPOutputConfig{SessionTimeout: 50 * time.Millisecond})

	output.PluginWrite(request("a", "/1"))
	target.wait(t, 1)
	time.Sleep(200 * time.Millisecond)
	output.PluginWrite(request("a", "/2"))
	target.wait(t, 1)
	target.expect(t, "/1", "/2")
}

func TestSessionKeyWithoutID(t *testing.T) {
	a := &Message{Meta: []byte("1 0123456789abcdef00000001 1\n")}
	b := &Message{Meta: []byte("1 0123456789abcdef00000002 1\n")}
	if sessionKey(a) != sessionKey(b) || sessionKey(a) != "0123456789abcdef" {
		t.Fatal(sessionKey(a), sessionKey(b))
	}
}

// TestSessionEndToEnd captures live keep-alive connections, replays them both
// directly and from a file, and checks each arrives on its own connection.
func TestSessionEndToEnd(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	defer origin.Close()
	_, port, _ := net.SplitHostPort(origin.Listener.Addr().String())

	Settings.RecognizeTCPSessions = true
	defer func() { Settings.RecognizeTCPSessions = false }()

	input := NewRAWInput("127.0.0.1:"+port, RAWInputConfig{Engine: capture.EnginePcap, Protocol: tcp.ProtocolHTTP})
	live := newReplayTarget()
	defer live.Close()
	file := filepath.Join(t.TempDir(), "capture.sweet")
	fileOutput := NewFileOutput(file, &FileOutputConfig{Append: true, FlushInterval: time.Second})
	liveOutput := sessionOutput(t, live.URL, HTTPOutputConfig{})

	plugins := &InOutPlugins{Inputs: []PluginReader{input}, Outputs: []PluginWriter{liveOutput, fileOutput}}
	plugins.All = []interface{}{input, liveOutput, fileOutput}
	emitter := NewEmitter()
	emitter.Start(plugins, "")

	// Three clients, each on its own connection, with interleaved requests.
	const clients, requests = 3, 5
	var all []*http.Client
	for range clients {
		all = append(all, &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}})
	}
	var want []string
	paths := make([][]string, clients)
	for i := range requests {
		for c, client := range all {
			path := fmt.Sprintf("/client%d/%d", c, i)
			paths[c] = append(paths[c], path)
			resp, err := client.Get(origin.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}
	for c := range clients {
		want = append(want, strings.Join(paths[c], " "))
	}

	live.wait(t, clients*requests)
	live.expect(t, want...)

	// Closing the captured connections closes the replayed ones.
	for _, client := range all {
		client.CloseIdleConnections()
	}
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		liveOutput.sessions.mu.Lock()
		open := liveOutput.sessions.live
		liveOutput.sessions.mu.Unlock()
		if open == 0 {
			break
		}
		if time.Since(start) > 5*time.Second {
			t.Fatal("replayed connections still open:", open)
		}
	}
	emitter.Close()

	replayed := newReplayTarget()
	defer replayed.Close()
	fileInput := NewFileInput(file, false, 100, 0, false)
	output := sessionOutput(t, replayed.URL, HTTPOutputConfig{})
	plugins = &InOutPlugins{Inputs: []PluginReader{fileInput}, Outputs: []PluginWriter{output}}
	plugins.All = []interface{}{fileInput, output}
	emitter = NewEmitter()
	emitter.Start(plugins, "")
	defer emitter.Close()

	replayed.wait(t, clients*requests)
	replayed.expect(t, want...)
}
