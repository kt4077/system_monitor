package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// A small WebSocket (RFC 6455) implementation: the handshake both ways and
// text frames, which is what a debugger needs.

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// WebSocket opcodes.
const (
	wsText   = 0x1
	wsBinary = 0x2
	wsClose  = 0x8
	wsPing   = 0x9
	wsPong   = 0xA
)

var errWSClosed = errors.New("websocket closed")

// wsAccept is the Sec-WebSocket-Accept the server answers a key with.
func wsAccept(key string) string {
	h := sha1.New()
	_, _ = io.WriteString(h, key+wsGUID)
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// wsKey makes the random key a client offers.
func wsKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

// wsWrite sends a frame: a client masks its frames, a server does not.
func wsWrite(w io.Writer, opcode byte, payload []byte, masked bool) error {
	head := make([]byte, 0, 14)
	head = append(head, 0x80|opcode)
	n := len(payload)
	maskBit := byte(0)
	if masked {
		maskBit = 0x80
	}
	switch {
	case n < 126:
		head = append(head, maskBit|byte(n))
	case n < 1<<16:
		head = append(head, maskBit|126, 0, 0)
		binary.BigEndian.PutUint16(head[len(head)-2:], uint16(n))
	default:
		head = append(head, maskBit|127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(head[len(head)-8:], uint64(n))
	}
	if !masked {
		_, err := w.Write(append(head, payload...))
		return err
	}
	var key [4]byte
	_, _ = rand.Read(key[:])
	head = append(head, key[:]...)
	masked2 := make([]byte, n)
	for i, b := range payload {
		masked2[i] = b ^ key[i%4]
	}
	_, err := w.Write(append(head, masked2...))
	return err
}

// wsRead reads one frame, joining its continuation frames, and answers the
// pings it finds.
func wsRead(r *bufio.Reader, w io.Writer, masked bool) (byte, []byte, error) {
	var opcode byte
	var payload []byte
	for {
		h, err := r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		fin := h&0x80 != 0
		op := h & 0x0f
		b2, err := r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		mask := b2&0x80 != 0
		n := int(b2 & 0x7f)
		switch n {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(r, ext[:]); err != nil {
				return 0, nil, err
			}
			n = int(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(r, ext[:]); err != nil {
				return 0, nil, err
			}
			n = int(binary.BigEndian.Uint64(ext[:]))
		}
		var key [4]byte
		if mask {
			if _, err := io.ReadFull(r, key[:]); err != nil {
				return 0, nil, err
			}
		}
		if n < 0 || n > 1<<22 {
			return 0, nil, fmt.Errorf("websocket frame of %d bytes", n)
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return 0, nil, err
		}
		if mask {
			for i := range body {
				body[i] ^= key[i%4]
			}
		}
		switch op {
		case wsPing:
			_ = wsWrite(w, wsPong, body, masked)
			continue
		case wsPong:
			continue
		case wsClose:
			return wsClose, nil, errWSClosed
		}
		if opcode == 0 {
			opcode = op
		}
		payload = append(payload, body...)
		if fin {
			return opcode, payload, nil
		}
	}
}

// wsURL is the ws:// URL of a host, port and path.
func wsURL(host, port, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "ws://" + netJoin(host, port) + path
}

// httpURL is the http:// URL of a host, port and path.
func httpURL(host, port, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "http://" + netJoin(host, port) + path
}
