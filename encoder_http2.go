package sweetengine

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"time"
)

// Replaying a captured HTTP/2 connection byte for byte does not work: how much
// a client may send depends on what the server it is talking to allows at that
// moment, and it must answer that server's settings and pings. http2Replay
// therefore acts as the client's side of the connection. It sends the captured
// requests, holding data back until the target's flow control windows allow,
// and writes its own acknowledgements and window updates in place of the
// captured ones.

const (
	http2Preface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"

	frameData         = 0x0
	frameHeaders      = 0x1
	frameRSTStream    = 0x3
	frameSettings     = 0x4
	framePing         = 0x6
	frameGoAway       = 0x7
	frameWindowUpdate = 0x8
	frameContinuation = 0x9

	flagEndStream  = 0x1 // DATA and HEADERS
	flagAck        = 0x1 // SETTINGS and PING
	flagEndHeaders = 0x4

	settingInitialWindowSize = 0x4
	defaultWindow            = 65535

	frameHeaderLen = 9
)

var errWindowClosed = errors.New("the target did not open its HTTP/2 flow control window")

// frameReader splits a byte stream into HTTP/2 frames.
type frameReader struct{ buf []byte }

// next returns the next complete frame, header included.
func (r *frameReader) next() (frame []byte, ok bool) {
	if len(r.buf) < frameHeaderLen {
		return nil, false
	}
	n := frameHeaderLen + (int(r.buf[0])<<16 | int(r.buf[1])<<8 | int(r.buf[2]))
	if len(r.buf) < n {
		return nil, false
	}
	frame, r.buf = r.buf[:n:n], r.buf[n:]
	return frame, true
}

func frameStream(frame []byte) uint32 { return binary.BigEndian.Uint32(frame[5:9]) & 0x7fffffff }

func newFrame(kind, flags byte, stream uint32, payload []byte) []byte {
	n := len(payload)
	frame := append(make([]byte, 0, frameHeaderLen+n), byte(n>>16), byte(n>>8), byte(n), kind, flags)
	return append(binary.BigEndian.AppendUint32(frame, stream), payload...)
}

type http2Replay struct {
	out     io.Writer // safe for concurrent use; each frame is one Write
	timeout time.Duration
	ordered bool   // hold requests until earlier responses have arrived
	gaveUp  func() // counts a wait that timed out

	// Used only by the sending goroutine.
	client   frameReader
	captured frameReader
	preface  bool
	block    []byte   // a header block until it is complete
	due      []uint32 // streams the captured server had ended by now
	finished map[uint32]bool
	sent     []uint32 // streams whose requests are complete

	mu          sync.Mutex
	changed     chan struct{} // signals a change to the fields below
	server      frameReader
	settings    bool // the target's settings have arrived
	closed      bool // no more will arrive from the target
	connWindow  int64
	initial     int64
	streamDelta map[uint32]int64 // window updates less data sent
	ended       map[uint32]bool  // streams the target has finished
	ready       bool             // our settings are sent, so replies may be
	replies     []byte
}

func newHTTP2Replay(out io.Writer, timeout time.Duration, ordered bool, gaveUp func()) *http2Replay {
	return &http2Replay{
		out: out, timeout: timeout, ordered: ordered, gaveUp: gaveUp,
		changed: make(chan struct{}, 1), connWindow: defaultWindow, initial: defaultWindow,
		finished: map[uint32]bool{}, streamDelta: map[uint32]int64{}, ended: map[uint32]bool{},
	}
}

// Captured notes what the server sent at this point of the capture.
func (h *http2Replay) Captured(chunk []byte) {
	h.captured.buf = append(h.captured.buf, chunk...)
	for {
		frame, ok := h.captured.next()
		if !ok {
			return
		}
		kind, flags, stream := frame[3], frame[4], frameStream(frame)
		if kind == frameRSTStream || ((kind == frameData || kind == frameHeaders) && flags&flagEndStream != 0) {
			h.due = append(h.due, stream)
			h.finished[stream] = true
		}
	}
}

// Received handles what the target sends.
func (h *http2Replay) Received(data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.server.buf = append(h.server.buf, data...)
	for {
		frame, ok := h.server.next()
		if !ok {
			break
		}
		kind, flags, stream, payload := frame[3], frame[4], frameStream(frame), frame[frameHeaderLen:]
		switch kind {
		case frameSettings:
			if flags&flagAck != 0 {
				continue
			}
			for ; len(payload) >= 6; payload = payload[6:] {
				if binary.BigEndian.Uint16(payload) == settingInitialWindowSize {
					h.initial = int64(binary.BigEndian.Uint32(payload[2:]))
				}
			}
			h.settings = true
			h.reply(newFrame(frameSettings, flagAck, 0, nil))
		case framePing:
			if flags&flagAck == 0 {
				h.reply(newFrame(framePing, flagAck, 0, payload))
			}
		case frameWindowUpdate:
			if len(payload) == 4 {
				n := int64(binary.BigEndian.Uint32(payload) & 0x7fffffff)
				if stream == 0 {
					h.connWindow += n
				} else {
					h.streamDelta[stream] += n
				}
			}
		case frameData:
			// Return what was used, so that the target can go on sending.
			if n := len(payload); n > 0 {
				size := binary.BigEndian.AppendUint32(nil, uint32(n))
				h.reply(newFrame(frameWindowUpdate, 0, 0, size))
				if flags&flagEndStream == 0 {
					h.reply(newFrame(frameWindowUpdate, 0, stream, size))
				}
			}
			if flags&flagEndStream != 0 {
				h.ended[stream] = true
			}
		case frameHeaders:
			if flags&flagEndStream != 0 {
				h.ended[stream] = true
			}
		case frameRSTStream:
			h.ended[stream] = true
		case frameGoAway:
			h.closed = true
		}
	}
	h.flushReplies()
	signal(h.changed)
}

// Closed reports that nothing more will arrive from the target.
func (h *http2Replay) Closed() {
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
	signal(h.changed)
}

// reply queues a frame for the target. The caller holds h.mu.
func (h *http2Replay) reply(frame []byte) { h.replies = append(h.replies, frame...) }

// flushReplies sends queued frames, once the connection has been opened. The
// caller holds h.mu.
func (h *http2Replay) flushReplies() {
	if h.ready && len(h.replies) > 0 {
		h.out.Write(h.replies) // a failure shows up when the next request is sent
		h.replies = h.replies[:0]
	}
}

// wait blocks until done, which is called with h.mu held, returns true. It
// returns false if nothing more can arrive or too long passes without it.
func (h *http2Replay) wait(done func() bool) bool {
	timer := time.NewTimer(h.timeout)
	defer timer.Stop()
	for {
		h.mu.Lock()
		ok, closed := done(), h.closed
		h.mu.Unlock()
		if ok || closed {
			return ok
		}
		select {
		case <-h.changed:
		case <-timer.C:
			h.gaveUp()
			return false
		}
	}
}

// waitEnded waits for the target to finish each of the streams.
func (h *http2Replay) waitEnded(streams []uint32) {
	h.wait(func() bool {
		for _, stream := range streams {
			if !h.ended[stream] {
				return false
			}
		}
		return true
	})
}

// Encode sends the frames completed by the next captured client data.
func (h *http2Replay) Encode(chunk []byte) error {
	h.client.buf = append(h.client.buf, chunk...)
	if !h.preface {
		if len(h.client.buf) < len(http2Preface) {
			return nil
		}
		if _, err := h.out.Write(h.client.buf[:len(http2Preface)]); err != nil {
			return err
		}
		h.client.buf, h.preface = h.client.buf[len(http2Preface):], true
	}
	for {
		frame, ok := h.client.next()
		if !ok {
			return nil
		}
		if err := h.send(frame); err != nil {
			return err
		}
	}
}

func (h *http2Replay) send(frame []byte) error {
	kind, flags, stream := frame[3], frame[4], frameStream(frame)
	switch kind {
	case framePing, frameWindowUpdate:
		return nil // ours answer the target; the captured ones answered another
	case frameSettings:
		if flags&flagAck != 0 {
			return nil
		}
		if _, err := h.out.Write(frame); err != nil {
			return err
		}
		h.mu.Lock()
		h.ready = true
		h.flushReplies()
		h.mu.Unlock()
		return nil
	case frameHeaders, frameContinuation:
		if len(h.block) == 0 {
			h.beforeRequest()
			if flags&flagEndStream != 0 {
				h.sent = append(h.sent, stream)
			}
		}
		// Nothing may come between the frames of a header block.
		h.block = append(h.block, frame...)
		if flags&flagEndHeaders == 0 {
			return nil
		}
		frame, h.block = h.block, nil
	case frameData:
		h.beforeRequest()
		if err := h.takeWindow(stream, int64(len(frame)-frameHeaderLen)); err != nil {
			return err
		}
		if flags&flagEndStream != 0 {
			h.sent = append(h.sent, stream)
		}
	case frameGoAway:
		h.awaitResponses() // as the original client had before leaving
	}
	_, err := h.out.Write(frame)
	return err
}

// beforeRequest waits for the responses the client had seen when it went on.
func (h *http2Replay) beforeRequest() {
	// The target's settings say how much may be sent.
	h.wait(func() bool { return h.settings })
	if h.ordered && len(h.due) > 0 {
		h.waitEnded(h.due)
	}
	h.due = h.due[:0]
}

// takeWindow waits until the target allows n bytes of data on a stream.
func (h *http2Replay) takeWindow(stream uint32, n int64) error {
	ok := h.wait(func() bool {
		if h.connWindow < n || h.initial+h.streamDelta[stream] < n {
			return false
		}
		h.connWindow -= n
		h.streamDelta[stream] -= n
		return true
	})
	if !ok {
		return errWindowClosed
	}
	return nil
}

// awaitResponses waits for the target to answer the requests sent to it. When
// the server was captured, only those it answered then are waited for.
func (h *http2Replay) awaitResponses() {
	var streams []uint32
	for _, stream := range h.sent {
		if len(h.finished) == 0 || h.finished[stream] {
			streams = append(streams, stream)
		}
	}
	h.waitEnded(streams)
	h.sent = h.sent[:0]
}
