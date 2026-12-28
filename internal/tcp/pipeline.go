package tcp

import (
	"bytes"

	"github.com/GarineSaiAjay/SweetEngine/proto"
)

// splitPipelined divides a packet that carries several HTTP requests, so that
// each becomes its own message. Only requests with a Content-Length or no body
// are divided.
func splitPipelined(p *Packet) []*Packet {
	var packets []*Packet
	for {
		n := requestLength(p.Payload)
		if n <= 0 || n >= len(p.Payload) || !proto.HasRequestTitle(p.Payload[n:]) {
			return append(packets, p)
		}
		first, rest := *p, *p
		first.Payload, rest.Payload = p.Payload[:n:n], p.Payload[n:]
		first.FIN, first.RST = false, false
		rest.Seq += uint32(n)
		rest.messageID = 0
		packets = append(packets, &first)
		p = &rest
	}
}

// requestLength returns the size of the request at the start of data, or 0 if
// it cannot tell.
func requestLength(data []byte) int {
	if !proto.HasRequestTitle(data) {
		return 0
	}
	end := bytes.Index(data, []byte("\r\n\r\n"))
	if end < 0 {
		return 0
	}
	head := data[:end+4]
	if len(proto.Header(head, []byte("Transfer-Encoding"))) > 0 {
		return 0
	}
	length := 0
	for _, c := range bytes.TrimSpace(proto.Header(head, []byte("Content-Length"))) {
		if c < '0' || c > '9' || length > len(data) {
			return 0
		}
		length = length*10 + int(c-'0')
	}
	return len(head) + length
}
