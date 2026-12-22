//go:build darwin

package main

import (
	"syscall"
	"unsafe"
)

// xucred is the structure LOCAL_PEERCRED fills in.
type xucred struct {
	Version uint32
	Uid     uint32
	NGroups int16
	Groups  [16]uint32
}

// getPeerCred reads the uid of the process on the other end of fd.
func getPeerCred(fd uintptr) (int, error) {
	cred := &xucred{}
	size := uint32(unsafe.Sizeof(*cred))
	_, _, errno := syscall.Syscall6(syscall.SYS_GETSOCKOPT, fd,
		uintptr(0x0000), // SOL_LOCAL
		uintptr(0x0001), // LOCAL_PEERCRED
		uintptr(unsafe.Pointer(cred)), uintptr(unsafe.Pointer(&size)), 0)
	if errno != 0 {
		return 0, errno
	}
	return int(cred.Uid), nil
}
