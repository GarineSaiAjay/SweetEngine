package sweetengine

import (
	"fmt"
	"net"
	"testing"
	"time"
)

// Messages wait in a queue, so reading the next one must not change them.
func TestTCPInputKeepsQueuedMessages(t *testing.T) {
	input := NewTCPInput("127.0.0.1:0", &TCPInputConfig{})
	defer input.Close()

	conn, err := net.Dial("tcp", input.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	const n = 100
	for i := 0; i < n; i++ {
		fmt.Fprintf(conn, "1 id%03d 1 0\nGET /%03d HTTP/1.1\r\n\r\n%s", i, i, payloadSeparator)
	}
	// Let them all queue up before reading any.
	for deadline := time.Now().Add(5 * time.Second); len(input.data) < n; {
		if time.Now().After(deadline) {
			t.Fatalf("queued %d of %d messages", len(input.data), n)
		}
		time.Sleep(10 * time.Millisecond)
	}

	for i := 0; i < n; i++ {
		msg, err := input.PluginRead()
		if err != nil {
			t.Fatal(err)
		}
		meta := fmt.Sprintf("1 id%03d 1 0\n", i)
		data := fmt.Sprintf("GET /%03d HTTP/1.1\r\n\r\n", i)
		if string(msg.Meta) != meta || string(msg.Data) != data {
			t.Fatalf("message %d changed: %q %q", i, msg.Meta, msg.Data)
		}
	}
}
