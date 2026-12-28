package sweetengine

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2/hpack"
)

// h2Server is a plaintext HTTP/2 server with small flow control windows. It
// records the requests it receives in full.
func h2Server(t *testing.T) (address string, requests func() []string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []string
	server := &http.Server{
		Protocols: new(http.Protocols),
		HTTP2:     &http.HTTP2Config{MaxReceiveBufferPerStream: 20000, MaxReceiveBufferPerConnection: 65535},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(20 * time.Millisecond) // so that the window fills
			n, err := io.Copy(io.Discard, r.Body)
			mu.Lock()
			got = append(got, fmt.Sprint(r.URL.Path, " ", n, " ", err))
			mu.Unlock()
			w.Write(make([]byte, 200<<10)) // more than the client's window
		}),
	}
	server.Protocols.SetUnencryptedHTTP2(true)
	go server.Serve(l)
	t.Cleanup(func() { server.Close() })
	return l.Addr().String(), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

// h2Capture builds what a client sends for some requests, as captured from a
// server that allowed it everything: no window updates at all.
func h2Capture(sizes []int) (opening []byte, requests [][]byte) {
	opening = append([]byte(http2Preface), newFrame(frameSettings, 0, 0, nil)...)
	// Answers to the original server's settings and ping, not to be replayed.
	opening = append(opening, newFrame(frameSettings, flagAck, 0, nil)...)
	opening = append(opening, newFrame(framePing, flagAck, 0, make([]byte, 8))...)

	var block bytes.Buffer
	encoder := hpack.NewEncoder(&block)
	for i, size := range sizes {
		stream := uint32(2*i + 1)
		block.Reset()
		for _, f := range [][2]string{{":method", "POST"}, {":scheme", "http"}, {":authority", "x"}, {":path", fmt.Sprint("/", i)}} {
			encoder.WriteField(hpack.HeaderField{Name: f[0], Value: f[1]})
		}
		// Split, to cover a header block of more than one frame.
		header := block.Bytes()
		request := newFrame(frameHeaders, 0, stream, header[:2])
		request = append(request, newFrame(frameContinuation, flagEndHeaders, stream, header[2:])...)
		for size > 0 {
			n := min(size, 16384)
			size -= n
			var flags byte
			if size == 0 {
				flags = flagEndStream
			}
			request = append(request, newFrame(frameData, flags, stream, make([]byte, n))...)
		}
		requests = append(requests, request)
	}
	return opening, requests
}

func TestBinaryOutputHTTP2(t *testing.T) {
	for _, mode := range []BinaryWait{WaitNone, WaitBytes} {
		t.Run(string(mode), func(t *testing.T) {
			address, requests := h2Server(t)
			o := binaryOutput(t, address, BinaryOutputConfig{Wait: mode})
			sizes := []int{10, 300 << 10, 100, 70 << 10}
			opening, all := h2Capture(sizes)

			// The server's captured side: its settings, then an end of each
			// stream. The byte counts are unlike what the target will send.
			o.PluginWrite(rawMsg(RawServerPayload, "a", newFrame(frameSettings, 0, 0, make([]byte, 60))))
			o.PluginWrite(rawMsg(RawClientPayload, "a", opening))
			for i, request := range all {
				// Cut into pieces that do not follow frame boundaries.
				for len(request) > 0 {
					n := min(len(request), 30000)
					o.PluginWrite(rawMsg(RawClientPayload, "a", request[:n]))
					request = request[n:]
				}
				o.PluginWrite(rawMsg(RawServerPayload, "a", newFrame(frameHeaders, flagEndStream|flagEndHeaders, uint32(2*i+1), nil)))
			}
			// A goodbye with the responses still on their way.
			o.PluginWrite(rawMsg(RawClientPayload, "a", newFrame(frameGoAway, 0, 0, make([]byte, 8))))
			o.PluginWrite(rawMsg(SessionEndPayload, "a", []byte("FIN")))

			start := time.Now()
			o.Close()
			got := requests()
			if len(got) != len(sizes) {
				t.Fatal("requests received:", got)
			}
			seen := map[string]bool{}
			for _, r := range got {
				seen[r] = true
			}
			for i, size := range sizes {
				if !seen[fmt.Sprint("/", i, " ", size, " <nil>")] {
					t.Fatal("incomplete:", got)
				}
			}
			if o.failed.Load() != 0 || o.waitTimeouts.Load() != 0 || time.Since(start) > 4*time.Second {
				t.Fatal("failed:", o.failed.Load(), "timed out:", o.waitTimeouts.Load(), time.Since(start))
			}
		})
	}
}
