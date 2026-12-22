package vpn

import (
	"net"
	"strconv"
	"time"
)

// pingNode measures how long a TCP handshake to a node takes, in
// milliseconds, or -1 when it does not answer.
func pingNode(n Node) int {
	addr := net.JoinHostPort(n.Host, strconv.Itoa(n.Port))
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return -1
	}
	_ = conn.Close()
	return int(time.Since(start).Milliseconds())
}
