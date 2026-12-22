package vpn

import "net"

// Access is serialized by Tool's network operation queue.
type helperSession struct{ conn net.Conn }
