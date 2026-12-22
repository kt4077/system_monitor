//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type authItem struct {
	Name        *byte
	ValueLength uintptr
	Value       unsafe.Pointer
	Flags       uint32
	_           uint32
}

type authItemSet struct {
	Count uint32
	_     uint32
	Items *authItem
}

var authState struct {
	once   sync.Once
	mu     sync.Mutex
	ref    unsafe.Pointer
	create func(unsafe.Pointer, unsafe.Pointer, uint32, *unsafe.Pointer) int32
	copy   func(unsafe.Pointer, *authItemSet, unsafe.Pointer, uint32, *unsafe.Pointer) int32
	exec   func(unsafe.Pointer, *byte, uint32, uintptr, uintptr) int32
	free   func(unsafe.Pointer, uint32) int32
}

func authLoad() {
	authState.once.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&authState.create, lib, "AuthorizationCreate")
		purego.RegisterLibFunc(&authState.copy, lib, "AuthorizationCopyRights")
		purego.RegisterLibFunc(&authState.exec, lib, "AuthorizationExecuteWithPrivileges")
		purego.RegisterLibFunc(&authState.free, lib, "AuthorizationFree")
	})
}

// releaseSystemMemory purges the caches. The first call asks for the
// administrator's approval; the authorization is kept for later calls, so
// pressing Release again does not ask again.
func releaseSystemMemory() error {
	out, err := exec.Command("/usr/sbin/purge").CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	if !strings.Contains(msg, "Operation not permitted") && !strings.Contains(msg, "must be run as root") {
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	if err := authorizedPurge(); err != nil {
		if strings.Contains(err.Error(), "could not run purge") {
			return osascriptPurge()
		}
		return err
	}
	return nil
}

func authorizedPurge() error {
	authLoad()
	if authState.create == nil {
		return fmt.Errorf("authorization unavailable")
	}
	authState.mu.Lock()
	defer authState.mu.Unlock()
	if authState.ref == nil {
		st := authState.create(nil, nil, 0, &authState.ref)
		if st != 0 || authState.ref == nil {
			return authError(st)
		}
	}
	name := append([]byte("system.privilege.admin"), 0)
	item := authItem{Name: &name[0]}
	rights := authItemSet{Count: 1, Items: &item}
	var granted unsafe.Pointer
	if st := authState.copy(authState.ref, &rights, nil, 1|2|16, &granted); st != 0 {
		return authError(st)
	}
	path := append([]byte("/usr/sbin/purge"), 0)
	argv := []*byte{&path[0], nil}
	st := authState.exec(authState.ref, &path[0], 0, uintptr(unsafe.Pointer(&argv[0])), 0)
	if st != 0 {
		return authError(st)
	}
	return nil
}

func authError(st int32) error {
	switch st {
	case -60005:
		return fmt.Errorf("authorization denied")
	case -60006:
		return fmt.Errorf("authorization canceled")
	case -60007:
		return fmt.Errorf("authorization interaction not allowed")
	case -60008:
		return fmt.Errorf("authorization internal error")
	case -60031:
		return fmt.Errorf("could not run purge")
	}
	return fmt.Errorf("authorization error %d", st)
}

func osascriptPurge() error {
	script := `do shell script "/usr/sbin/purge" with administrator privileges`
	if o, e := exec.Command("/usr/bin/osascript", "-e", script).CombinedOutput(); e != nil {
		m := strings.TrimSpace(string(o))
		if m == "" {
			m = e.Error()
		}
		return fmt.Errorf("%s", m)
	}
	return nil
}

func freeAuthorization() {
	authState.mu.Lock()
	defer authState.mu.Unlock()
	if authState.ref != nil && authState.free != nil {
		authState.free(authState.ref, 0)
		authState.ref = nil
	}
}
