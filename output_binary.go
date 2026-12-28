package sweetengine

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	binaryQueueLen     = 1000 // most chunks waiting in one session
	maxEndedSessions   = 100000
	defaultBinaryLimit = 5 * time.Second
)

// Encoder writes captured client data to a replayed connection. Each session
// has its own, so an implementation for a particular protocol can keep state,
// such as to replace a login with a fresh one. Without one, data is sent as it
// was captured, except for HTTP/2, which follows the target's flow control.
type Encoder interface {
	Encode(w io.Writer, chunk []byte) error
}

// rawEncoder sends data as it was captured.
type rawEncoder struct{}

func (rawEncoder) Encode(w io.Writer, chunk []byte) error {
	_, err := w.Write(chunk)
	return err
}

// BinaryWait says what to wait for before sending data that followed a reply
// from the server in the capture.
type BinaryWait string

// Ways of waiting.
const (
	WaitNone  BinaryWait = "none"
	WaitReply BinaryWait = "reply"
	WaitBytes BinaryWait = "bytes"
)

// Set implements flag.Value.
func (w *BinaryWait) Set(v string) error {
	switch BinaryWait(v) {
	case "", WaitNone, WaitReply, WaitBytes:
		*w = BinaryWait(v)
		return nil
	}
	return fmt.Errorf("unknown wait mode %q: use none, reply or bytes", v)
}

func (w *BinaryWait) String() string { return string(*w) }

// BinaryOutputConfig struct for holding binary output configuration
type BinaryOutputConfig struct {
	Timeout        time.Duration `json:"output-binary-timeout"`
	Wait           BinaryWait    `json:"output-binary-wait"`
	MaxSessions    int           `json:"output-binary-max-sessions"`
	SessionTimeout time.Duration `json:"output-binary-session-timeout"`
	Debug          bool          `json:"output-binary-debug"`
	TrackResponses bool          `json:"output-binary-track-response"`
	// NewEncoder, if set, makes the encoder for each session.
	NewEncoder func() Encoder `json:"-"`
}

// BinaryOutput replays captured connections, sending each one's client data
// over a connection of its own.
//
// A connection that fails or is closed is not opened again for the same
// session: the rest of its data would arrive mid-stream.
type BinaryOutput struct {
	address string
	config  BinaryOutputConfig

	mu       sync.Mutex
	sessions map[string]*binarySession
	ended    map[string]bool // sessions whose remaining data is discarded
	closed   bool
	running  sync.WaitGroup

	responses chan *Message
	stop      chan struct{}

	failed, waitTimeouts atomic.Int64
}

type binarySession struct {
	key    string
	queue  chan *Message // closed to finish the session
	active time.Time

	received atomic.Int64
	arrived  chan struct{} // signals that received grew, or reading ended
	readDone chan struct{}

	// Until the client's first data shows the protocol, what the target sends
	// is kept in early.
	mu      sync.Mutex
	decided bool
	early   []byte
	h2      *http2Replay
}

// maxEarly is the most kept from the target before the client has sent data.
const maxEarly = 64 << 10

// observe passes what the target sends to the protocol handler, if any.
func (s *binarySession) observe(data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.h2 != nil:
		s.h2.Received(data)
	case !s.decided && len(s.early) < maxEarly:
		s.early = append(s.early, data...)
	}
}

// decide settles the protocol, replaying it as HTTP/2 if h2 is not nil.
func (s *binarySession) decide(h2 *http2Replay) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decided, s.h2 = true, h2
	if h2 != nil {
		h2.Received(s.early)
	}
	s.early = nil
}

func (s *binarySession) closed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.h2 != nil {
		s.h2.Closed()
	}
}

// connWriter lets a protocol handler write from two goroutines.
type connWriter struct {
	mu      sync.Mutex
	conn    net.Conn
	timeout time.Duration
}

func (w *connWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.conn.SetWriteDeadline(time.Now().Add(w.timeout))
	return w.conn.Write(p)
}

var _ PluginReadWriter = (*BinaryOutput)(nil)

// NewBinaryOutput constructor for BinaryOutput
func NewBinaryOutput(address string, config *BinaryOutputConfig) PluginReadWriter {
	if _, _, err := net.SplitHostPort(address); err != nil {
		log.Fatal("[OUTPUT-BINARY] address must be host:port: ", err)
	}
	o := &BinaryOutput{
		address:  address,
		config:   *config,
		sessions: make(map[string]*binarySession),
		ended:    make(map[string]bool),
		stop:     make(chan struct{}),
	}
	c := &o.config
	if c.Timeout <= 0 {
		c.Timeout = defaultBinaryLimit
	}
	if c.MaxSessions <= 0 {
		c.MaxSessions = defaultMaxSessions
	}
	if c.SessionTimeout <= 0 {
		c.SessionTimeout = defaultSessionTimeout
	}
	if c.Wait == "" {
		c.Wait = WaitNone
	}
	if c.TrackResponses {
		o.responses = make(chan *Message, 1000)
	}
	go o.sweep()
	return o
}

// PluginWrite queues client data on its session. Server data is only used to
// know when to wait.
func (o *BinaryOutput) PluginWrite(msg *Message) (n int, err error) {
	kind := msg.Meta[0]
	if kind != RawClientPayload && kind != RawServerPayload && kind != SessionEndPayload {
		return len(msg.Data), nil
	}
	key := sessionKey(msg)

	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return 0, io.ErrClosedPipe
	}

	s := o.sessions[key]
	if kind == SessionEndPayload {
		if s != nil {
			o.finish(s)
		}
		delete(o.ended, key) // the ID will not be used again
		return len(msg.Data), nil
	}
	if o.ended[key] {
		return 0, nil
	}
	if s == nil {
		if len(o.sessions) >= o.config.MaxSessions && !o.evict() {
			o.failed.Add(1)
			o.drop(key)
			Debug(0, "[OUTPUT-BINARY] too many sessions, skipping one")
			return 0, nil
		}
		s = &binarySession{key: key, queue: make(chan *Message, binaryQueueLen),
			arrived: make(chan struct{}, 1), readDone: make(chan struct{})}
		o.sessions[key] = s
		o.running.Add(1)
		go o.run(s)
	}
	s.active = time.Now()

	// Blocks while the session is far behind. run takes o.mu only after it
	// has emptied the queue, so this cannot deadlock.
	s.queue <- msg
	return len(msg.Data) + len(msg.Meta), nil
}

// drop discards the rest of a session's data. The caller holds o.mu.
func (o *BinaryOutput) drop(key string) {
	if len(o.ended) >= maxEndedSessions {
		clear(o.ended)
	}
	o.ended[key] = true
}

// finish closes a session once its queued data is sent. The caller holds o.mu.
func (o *BinaryOutput) finish(s *binarySession) {
	delete(o.sessions, s.key)
	close(s.queue)
}

// evict finishes the session idle longest, if any has nothing to send.
func (o *BinaryOutput) evict() bool {
	var oldest *binarySession
	for _, s := range o.sessions {
		if len(s.queue) == 0 && (oldest == nil || s.active.Before(oldest.active)) {
			oldest = s
		}
	}
	if oldest == nil {
		return false
	}
	o.drop(oldest.key)
	o.finish(oldest)
	return true
}

func (o *BinaryOutput) sweep() {
	ticker := time.NewTicker(min(time.Second, o.config.SessionTimeout))
	defer ticker.Stop()
	for {
		select {
		case <-o.stop:
			return
		case <-ticker.C:
		}
		o.mu.Lock()
		for _, s := range o.sessions {
			if len(s.queue) == 0 && time.Since(s.active) >= o.config.SessionTimeout {
				o.drop(s.key)
				o.finish(s)
			}
		}
		o.mu.Unlock()
	}
}

// run owns one session's connection.
func (o *BinaryOutput) run(s *binarySession) {
	defer o.running.Done()

	conn, err := net.DialTimeout("tcp", o.address, o.config.Timeout)
	if err != nil {
		o.fail(s, err)
		return
	}
	defer conn.Close()
	go o.read(s, conn)

	out := &connWriter{conn: conn, timeout: o.config.Timeout}
	var encoder Encoder // made when the client first sends
	var h2 *http2Replay
	var captured []byte // server data seen before then

	var expected int64 // bytes the server sent in the capture
	var seen int64     // bytes received by the end of the last wait
	awaiting := false  // the server replied since data was last sent

	// wait holds back until the server has replied, as it had in the capture.
	wait := func() {
		if !awaiting {
			return
		}
		awaiting = false
		switch o.config.Wait {
		case WaitReply:
			// Anything not yet waited for counts, even if it came early, as
			// with a server that speaks first.
			o.await(s, seen+1)
			seen = s.received.Load()
		case WaitBytes:
			if !o.await(s, expected) {
				// Do not time out again over the same shortfall.
				expected = s.received.Load()
			}
		}
	}

	for msg := range s.queue {
		if msg.Meta[0] == RawServerPayload {
			switch {
			case h2 != nil:
				h2.Captured(msg.Data)
			default:
				expected += int64(len(msg.Data))
				awaiting = true
				if encoder == nil && len(captured) < maxEarly {
					captured = append(captured, msg.Data...)
				}
			}
			continue
		}

		if encoder == nil && h2 == nil {
			switch {
			case o.config.NewEncoder != nil:
				encoder = o.config.NewEncoder()
				s.decide(nil)
			case bytes.HasPrefix(msg.Data, []byte(http2Preface)):
				h2 = newHTTP2Replay(out, o.config.Timeout, o.config.Wait != WaitNone,
					func() { o.waitTimeouts.Add(1) })
				h2.Captured(captured)
				s.decide(h2)
			default:
				encoder = rawEncoder{}
				s.decide(nil)
			}
			captured = nil
		}

		if h2 != nil {
			err = h2.Encode(msg.Data)
		} else {
			wait()
			err = encoder.Encode(out, msg.Data)
		}
		if err != nil {
			o.fail(s, err)
			return
		}
	}

	// Finish sending, then let the server answer before closing.
	if h2 != nil {
		h2.awaitResponses()
	}
	// Finish sending, then let the server answer before closing.
	if c, ok := conn.(interface{ CloseWrite() error }); ok {
		c.CloseWrite()
	}
	if h2 == nil {
		wait()
	}
	select {
	case <-s.readDone:
	case <-time.After(o.config.Timeout):
	}
}

// await blocks until the server has sent at least n bytes. It reports false if
// it gave up.
func (o *BinaryOutput) await(s *binarySession, n int64) bool {
	timeout := time.NewTimer(o.config.Timeout)
	defer timeout.Stop()
	for s.received.Load() < n {
		select {
		case <-s.arrived:
		case <-s.readDone:
			return s.received.Load() >= n
		case <-timeout.C:
			o.waitTimeouts.Add(1)
			Debug(1, "[OUTPUT-BINARY] gave up waiting for a reply")
			return false
		}
	}
	return true
}

// read consumes what the server sends, so that it is never blocked.
func (o *BinaryOutput) read(s *binarySession, conn net.Conn) {
	defer close(s.readDone)
	defer s.closed()
	buf := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			s.observe(buf[:n])
			s.received.Add(int64(n))
			signal(s.arrived)
			if o.responses != nil {
				msg := &Message{
					Meta:      payloadHeader(RawReplayedPayload, uuid(), time.Now().UnixNano(), 0),
					Data:      append([]byte(nil), buf[:n]...),
					SessionID: s.key,
				}
				select {
				case o.responses <- msg:
				case <-o.stop:
				}
			}
		}
		if err != nil {
			if o.config.Debug && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				Debug(0, "[OUTPUT-BINARY] read:", err)
			}
			return
		}
	}
}

// fail abandons a session, discarding what is queued and still to come.
func (o *BinaryOutput) fail(s *binarySession, err error) {
	o.failed.Add(1)
	Debug(0, "[OUTPUT-BINARY] abandoning a session:", err)

	// Keep the queue moving so that a blocked PluginWrite can return.
	go func() {
		for range s.queue {
		}
	}()

	o.mu.Lock()
	defer o.mu.Unlock()
	if o.sessions[s.key] == s {
		o.drop(s.key)
		o.finish(s)
	}
}

// PluginRead returns what the replayed server sent, if responses are tracked.
func (o *BinaryOutput) PluginRead() (*Message, error) {
	if o.responses == nil {
		return nil, ErrorStopped
	}
	select {
	case msg := <-o.responses:
		return msg, nil
	case <-o.stop:
		return nil, ErrorStopped
	}
}

func (o *BinaryOutput) String() string {
	return "Binary output: " + o.address
}

// Close finishes every session, sending what is queued first.
func (o *BinaryOutput) Close() error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	for _, s := range o.sessions {
		o.finish(s)
	}
	o.mu.Unlock()

	done := make(chan struct{})
	go func() {
		o.running.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * o.config.Timeout):
		Debug(0, "[OUTPUT-BINARY] closing with data still unsent")
	}
	close(o.stop)

	if f, w := o.failed.Load(), o.waitTimeouts.Load(); f > 0 || w > 0 {
		Debug(0, fmt.Sprintf("[OUTPUT-BINARY] %d sessions abandoned, %d replies timed out", f, w))
	}
	return nil
}
