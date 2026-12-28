package tcp

import (
	"fmt"
	"time"
)

const (
	// maxHeld limits the out-of-order data kept for one direction.
	maxHeld = 4 << 20
	// minGapWait allows for retransmissions before data is counted as lost.
	minGapWait = 5 * time.Second
	streamIdle = 10 * time.Minute
)

// Gap is the close reason for a connection with data that was not captured.
const Gap = "GAP"

// rawDecoder passes on the bytes of each direction of each connection, in
// order and without gaps, as they arrive.
type rawDecoder struct {
	emit    func(*Message)
	gapWait time.Duration
	conns   map[string]*rawConn
}

type rawConn struct {
	client, server stream
	chunks         uint32
	closing        *Message // close event not yet reported
	closedAt       time.Time
	lastAt         time.Time // timestamp of the last message passed on
	broken         bool      // nothing more is passed on
	lastSeen       time.Time
}

type stream struct {
	next    uint32 // sequence number of the next byte
	started bool
	held    map[uint32]*Packet // out of order, by sequence number
	size    int
	since   time.Time // when the oldest gap appeared
	finAt   uint32    // sequence number after the last byte, once FIN is seen
	fin     bool
}

func newRawDecoder(emit func(*Message), wait time.Duration) *rawDecoder {
	return &rawDecoder{emit: emit, gapWait: max(wait, minGapWait), conns: make(map[string]*rawConn)}
}

// missing reports whether data is known to exist that has not been passed on.
func (s *stream) missing() bool {
	return len(s.held) > 0 || (s.fin && s.started && seqLess(s.next, s.finAt))
}

func (d *rawDecoder) Decode(p *Packet, sessionID, closed string) {
	if sessionID == "" || p.Direction == DirUnknown {
		return
	}
	c := d.conns[sessionID]
	if c == nil {
		c = &rawConn{}
		d.conns[sessionID] = c
	}
	c.lastSeen = p.Timestamp

	s := &c.client
	if p.Direction == DirOutcoming {
		s = &c.server
	}
	if p.SYN {
		s.next, s.started = p.Seq+1, true
	}
	if p.FIN {
		s.finAt, s.fin = p.Seq+uint32(len(p.Payload)), true
	}
	if len(p.Payload) > 0 && !c.broken {
		d.add(c, s, sessionID, p)
	}

	if closed != "" && c.closing == nil && !c.broken {
		c.closing, c.closedAt = closeEvent(p, sessionID, closed), p.Timestamp
		if closed == "RST" {
			c.client.fin, c.server.fin = false, false
		}
	}
	d.finish(c, p.Timestamp, false)
}

// stamp returns a time later than that of the connection's previous message, so
// that ordering records by time keeps them in the order they were passed on.
func (c *rawConn) stamp(at time.Time) time.Time {
	if !at.After(c.lastAt) {
		at = c.lastAt.Add(time.Nanosecond)
	}
	c.lastAt = at
	return at
}

func (d *rawDecoder) add(c *rawConn, s *stream, sessionID string, p *Packet) {
	if !s.started {
		s.next, s.started = p.Seq, true // capture began mid-connection
	}
	if seqLess(s.next, p.Seq) {
		if len(s.held) == 0 {
			s.since = p.Timestamp
			s.held = make(map[uint32]*Packet)
		}
		if old := s.held[p.Seq]; old == nil || len(old.Payload) < len(p.Payload) {
			if old != nil {
				s.size -= len(old.Payload)
			}
			s.held[p.Seq] = p
			s.size += len(p.Payload)
		}
		if s.size > maxHeld {
			d.abandon(c, sessionID, p)
		}
		return
	}

	d.deliver(c, s, sessionID, p, p.Timestamp)

	// Pass on any held data that is now contiguous.
	for progressed := true; progressed; {
		progressed = false
		for seq, q := range s.held {
			if !seqLess(s.next, seq) {
				delete(s.held, seq)
				s.size -= len(q.Payload)
				d.deliver(c, s, sessionID, q, p.Timestamp)
				progressed = true
			}
		}
	}
}

// deliver emits the part of a packet that has not been passed on yet.
func (d *rawDecoder) deliver(c *rawConn, s *stream, sessionID string, p *Packet, at time.Time) {
	seen := int(int32(s.next - p.Seq))
	if seen < 0 || seen >= len(p.Payload) {
		return // a retransmission
	}
	data := p.Payload[seen:]
	s.next += uint32(len(data))

	c.chunks++
	m := &Message{Chunk: data, SessionID: sessionID, StreamID: fmt.Sprintf("%s%08x", streamID(p), c.chunks)}
	// The time the data became available, not when its packet arrived.
	at = c.stamp(at)
	m.Start, m.End = at, at
	m.Direction = p.Direction
	m.SrcAddr, m.DstAddr = p.Src(), p.Dst()
	m.Length = len(data)
	d.emit(m)
}

// finish reports the close once all data before it has been passed on. After a
// FIN from one side it waits for the other's, as that side may still be sending,
// unless that side is not being captured or overdue is set.
func (d *rawDecoder) finish(c *rawConn, now time.Time, overdue bool) {
	if c.closing == nil || c.broken || c.client.missing() || c.server.missing() {
		return
	}
	halfClosed := c.closing.Closed == "FIN" && c.client.started && c.server.started &&
		!(c.client.fin && c.server.fin)
	if halfClosed && !overdue {
		return
	}
	d.report(c, c.closing, now)
}

func (d *rawDecoder) report(c *rawConn, event *Message, at time.Time) {
	event.Start = c.stamp(at)
	event.End = event.Start
	d.emit(event)
	c.broken = true
}

// abandon ends a connection whose data has a hole in it.
func (d *rawDecoder) abandon(c *rawConn, sessionID string, p *Packet) {
	stats.Add("stream_gaps", 1)
	d.report(c, closeEvent(p, sessionID, Gap), p.Timestamp)
	c.client.held, c.server.held = nil, nil
}

func (d *rawDecoder) Expire(now time.Time) {
	for id, c := range d.conns {
		if now.Sub(c.lastSeen) > streamIdle {
			delete(d.conns, id)
			continue
		}
		if c.broken {
			continue
		}
		for _, s := range []*stream{&c.client, &c.server} {
			for _, p := range s.held {
				if now.Sub(s.since) > d.gapWait {
					d.abandon(c, id, p)
				}
				break
			}
		}
		if c.broken || c.closing == nil || now.Sub(c.closedAt) <= d.gapWait {
			continue
		}
		if c.client.missing() || c.server.missing() {
			c.closing.Closed = Gap // the last data never arrived
			d.report(c, c.closing, now)
		} else {
			d.finish(c, now, true)
		}
	}
}

// HasData counts zero bytes as data, unlike HTTP.
func (d *rawDecoder) HasData(payload []byte) bool { return len(payload) > 0 }
