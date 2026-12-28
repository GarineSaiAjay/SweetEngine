package tcp

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"sync"
	"time"
)

const (
	// DefaultSessionTimeout is how long a silent connection keeps its ID.
	DefaultSessionTimeout = 5 * time.Minute
	// closedGrace lets late retransmissions keep the ID of a closed connection.
	closedGrace = 10 * time.Second
	maxSessions = 100000
)

// SessionTracker gives every TCP connection an ID. A connection is identified
// by its addresses and ports, and gets a new ID when they are reused: after a
// new SYN, after FIN or RST, or after an idle timeout.
//
// It is safe for use by several parsers.
type SessionTracker struct {
	mu       sync.Mutex
	timeout  time.Duration
	sessions map[sessionKey]*session
	swept    time.Time
}

type sessionKey struct{ client, server netip.AddrPort }

type session struct {
	id       string
	isn      uint32 // sequence number of the client's SYN
	hasISN   bool
	lastSeen time.Time
	closedAt time.Time // zero while open
}

// NewSessionTracker returns a tracker with the given idle timeout.
func NewSessionTracker(timeout time.Duration) *SessionTracker {
	if timeout <= 0 {
		timeout = DefaultSessionTimeout
	}
	return &SessionTracker{timeout: timeout, sessions: make(map[sessionKey]*session)}
}

func addrPort(ip []byte, port uint16) netip.AddrPort {
	addr, _ := netip.AddrFromSlice(ip)
	return netip.AddrPortFrom(addr.Unmap(), port)
}

func keyOf(p *Packet) sessionKey {
	src, dst := addrPort(p.SrcIP, p.SrcPort), addrPort(p.DstIP, p.DstPort)
	switch {
	case p.Direction == DirIncoming:
		return sessionKey{src, dst}
	case p.Direction == DirOutcoming:
		return sessionKey{dst, src}
	case src.Compare(dst) < 0:
		return sessionKey{src, dst}
	}
	return sessionKey{dst, src}
}

func newSessionID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Observe records a packet, including ones without data, and returns the ID of
// its connection. The ID is empty for a packet that belongs to no connection,
// such as the last ACK of a close. If this packet closes the connection, ended
// is "FIN" or "RST".
func (t *SessionTracker) Observe(p *Packet, hasData bool) (id, ended string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := p.Timestamp
	t.sweep(now)

	key := keyOf(p)
	s := t.sessions[key]
	if s != nil && (now.Sub(s.lastSeen) > t.timeout || (!s.closedAt.IsZero() && now.Sub(s.closedAt) > closedGrace)) {
		delete(t.sessions, key)
		s = nil
	}

	// A SYN without ACK opens a connection. A repeat of it is a retransmission.
	opening := p.SYN && !p.ACK
	if opening && s != nil && (!s.hasISN || s.isn != p.Seq) {
		s = nil
	}

	if s == nil {
		if !opening && !hasData {
			return "", ""
		}
		if len(t.sessions) >= maxSessions {
			return "", ""
		}
		s = &session{id: newSessionID(), isn: p.Seq, hasISN: opening}
		t.sessions[key] = s
	}
	s.lastSeen = now

	if (p.FIN || p.RST) && s.closedAt.IsZero() {
		s.closedAt = now
		ended = "FIN"
		if p.RST {
			ended = "RST"
		}
	}
	return s.id, ended
}

// sweep forgets connections that can no longer be matched.
func (t *SessionTracker) sweep(now time.Time) {
	if now.Sub(t.swept) < closedGrace {
		return
	}
	t.swept = now
	for key, s := range t.sessions {
		if now.Sub(s.lastSeen) > t.timeout || (!s.closedAt.IsZero() && now.Sub(s.closedAt) > closedGrace) {
			delete(t.sessions, key)
		}
	}
}

// streamID is the connection part of a message UUID: the first 16 characters.
func streamID(p *Packet) string {
	client, ip := p.SrcPort, p.SrcIP
	server := p.DstPort
	if p.Direction == DirOutcoming {
		client, server, ip = p.DstPort, p.SrcPort, p.DstIP
	}
	return fmt.Sprintf("%016x", uint64(client)<<48|uint64(server)<<32|uint64(ip2int(ip)))
}
