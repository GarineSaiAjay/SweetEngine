package sweetengine

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultMaxSessions    = 1000
	defaultSessionTimeout = 5 * time.Minute
)

// sessionPool replays each captured connection over a connection of its own,
// sending its requests one at a time and in order. Different sessions run
// concurrently.
//
// This keeps transport affinity only. It does not recreate logins, cookies or
// tokens: rewrite those with header options or middleware.
type sessionPool struct {
	output  *HTTPOutput
	limit   int
	queue   int // most requests waiting, across sessions
	timeout time.Duration

	mu       sync.Mutex
	changed  *sync.Cond
	sessions map[string]*replaySession
	live     int // sessions holding a connection, including ended ones
	pending  int
	closed   bool
	stop     chan struct{}

	reconnects atomic.Int64
}

type replaySession struct {
	client    *HTTPClient
	transport *http.Transport
	queue     []*Message
	running   bool
	ended     bool
	lastUsed  time.Time
}

func newSessionPool(o *HTTPOutput) *sessionPool {
	p := &sessionPool{
		output:   o,
		limit:    o.config.MaxSessions,
		queue:    o.config.QueueLen,
		timeout:  o.config.SessionTimeout,
		sessions: make(map[string]*replaySession),
		stop:     make(chan struct{}),
	}
	if p.limit <= 0 {
		p.limit = defaultMaxSessions
	}
	if p.timeout <= 0 {
		p.timeout = defaultSessionTimeout
	}
	p.changed = sync.NewCond(&p.mu)
	go p.sweep()
	return p
}

func (p *sessionPool) newSession() *replaySession {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxConnsPerHost = 1
	transport.MaxIdleConnsPerHost = 1
	transport.IdleConnTimeout = p.timeout
	// HTTP/1.1, as captured. HTTP/2 would interleave requests.
	transport.ForceAttemptHTTP2 = false
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetHTTP1(true)
	if p.output.config.SkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}

	client := NewHTTPClient(p.output.config)
	client.Client.Transport = transport
	client.session = true
	client.reconnect = func() {
		n := p.reconnects.Add(1)
		Debug(1, fmt.Sprintf("[OUTPUT-HTTP] a session had to reconnect, %d so far", n))
	}
	return &replaySession{client: client, transport: transport, lastUsed: time.Now()}
}

// dispatch queues a request on its session. It blocks while the queue is full,
// or while the session limit is reached and every session is busy.
func (p *sessionPool) dispatch(key string, msg *Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	var s *replaySession
	for {
		if p.closed {
			return ErrorStopped
		}
		s = p.sessions[key]
		if p.pending < p.queue && (s != nil || p.live < p.limit || p.evict()) {
			break
		}
		p.changed.Wait()
	}

	if s == nil {
		s = p.newSession()
		p.sessions[key] = s
		p.live++
	}
	s.queue = append(s.queue, msg)
	p.pending++
	if !s.running {
		s.running = true
		go p.drain(s)
	}
	return nil
}

// drain sends a session's requests until none are waiting.
func (p *sessionPool) drain(s *replaySession) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for len(s.queue) > 0 && !p.closed {
		msg := s.queue[0]
		s.queue = s.queue[1:]

		p.mu.Unlock()
		p.output.sendRequest(s.client, msg)
		p.mu.Lock()

		p.pending--
		p.changed.Broadcast()
	}
	s.running = false
	s.lastUsed = time.Now()
	if s.ended || p.closed {
		p.release(s)
	}
	p.changed.Broadcast()
}

// release closes a session's connection. The caller holds p.mu.
func (p *sessionPool) release(s *replaySession) {
	s.transport.CloseIdleConnections()
	p.live--
}

// end closes a session once its queued requests are sent. Later requests with
// the same key start a new one.
func (p *sessionPool) end(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	s := p.sessions[key]
	if s == nil {
		return
	}
	delete(p.sessions, key)
	s.ended = true
	if !s.running {
		p.release(s)
		p.changed.Broadcast()
	}
}

// evict closes the idle session used longest ago. The caller holds p.mu.
func (p *sessionPool) evict() bool {
	var oldest string
	var found *replaySession
	for key, s := range p.sessions {
		if !s.running && (found == nil || s.lastUsed.Before(found.lastUsed)) {
			oldest, found = key, s
		}
	}
	if found == nil {
		return false
	}
	delete(p.sessions, oldest)
	p.release(found)
	return true
}

func (p *sessionPool) sweep() {
	ticker := time.NewTicker(min(time.Second, p.timeout))
	defer ticker.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
		}
		p.mu.Lock()
		for key, s := range p.sessions {
			if !s.running && time.Since(s.lastUsed) >= p.timeout {
				delete(p.sessions, key)
				p.release(s)
				p.changed.Broadcast()
			}
		}
		p.mu.Unlock()
	}
}

func (p *sessionPool) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	close(p.stop)
	for key, s := range p.sessions {
		delete(p.sessions, key)
		if !s.running {
			p.release(s)
		}
	}
	p.changed.Broadcast()
	if n := p.reconnects.Load(); n > 0 {
		Debug(0, fmt.Sprintf("[OUTPUT-HTTP] sessions reconnected %d times", n))
	}
}
