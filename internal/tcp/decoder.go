package tcp

import "time"

// Decoder turns captured packets into messages. There is one for each
// protocol: HTTP assembles requests and responses, and Raw passes on each
// connection's bytes in order. A MessageParser calls its decoder with its lock
// held.
type Decoder interface {
	// Decode takes one packet. closed is "FIN" or "RST" if the packet closed
	// its connection.
	Decode(p *Packet, sessionID, closed string)
	// Expire gives up on data that has waited too long.
	Expire(now time.Time)
	// HasData reports whether a payload is data, which may open a session.
	HasData(payload []byte) bool
}

// httpDecoder assembles HTTP messages.
type httpDecoder struct{ parser *MessageParser }

func (d httpDecoder) Decode(p *Packet, sessionID, closed string) {
	parser := d.parser
	if !isPadding(p.Payload) {
		p.sessionID = sessionID
		parts := []*Packet{p}
		if parser.End != nil {
			parts = splitPipelined(p)
		}
		for _, part := range parts {
			parser.assemble(part)
		}
	}
	// Reported after the data, which may arrive in the closing packet.
	if closed != "" && parser.ReportClose {
		parser.messages <- closeEvent(p, sessionID, closed)
	}
}

func (d httpDecoder) Expire(now time.Time) { d.parser.expireMessages(now) }

func (d httpDecoder) HasData(payload []byte) bool { return !isPadding(payload) }

// closeEvent describes the end of the connection that p belongs to.
func closeEvent(p *Packet, sessionID, closed string) *Message {
	event := &Message{SessionID: sessionID, Closed: closed, StreamID: streamID(p)}
	event.Start, event.End = p.Timestamp, p.Timestamp
	event.Direction = DirIncoming
	event.SrcAddr, event.DstAddr = endpoints(p)
	return event
}

// endpoints returns the client and server addresses of a packet's connection.
func endpoints(p *Packet) (client, server string) {
	if p.Direction == DirOutcoming {
		return p.Dst(), p.Src()
	}
	return p.Src(), p.Dst()
}
