package vpn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Each entry names one native setting. Record both values before touching
// the OS, so a crash or a partially applied change can be rolled back.
type proxyChange struct{ Key, Before, Applied string }
type proxyLease struct {
	path  string
	read  func(string) (string, error)
	write func(string, string) error
}

func (l proxyLease) apply(changes []proxyChange) error {
	if err := l.restore(); err != nil {
		return err
	}
	for i, c := range changes {
		old, err := l.read(c.Key)
		if err != nil {
			return err
		}
		changes[i].Before = old
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	tmp := l.path + ".tmp"
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err = os.Rename(tmp, l.path); err != nil {
		return err
	}
	for _, c := range changes {
		if c.Before == c.Applied {
			continue
		}
		if err = l.write(c.Key, c.Applied); err != nil {
			return errors.Join(err, l.restore())
		}
	}
	return nil
}

func (l proxyLease) restore() error {
	if l.path == "" {
		return nil
	}
	data, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var changes []proxyChange
	if err = json.Unmarshal(data, &changes); err != nil {
		return err
	}
	var failures error
	for i := len(changes) - 1; i >= 0; i-- {
		c := changes[i]
		if c.Before == c.Applied {
			continue
		}
		current, e := l.read(c.Key)
		if e == nil && current == c.Applied {
			e = l.write(c.Key, c.Before)
		}
		failures = errors.Join(failures, e)
	}
	if failures != nil {
		return failures
	}
	return os.Remove(l.path)
}

func proxyCommand(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("%s: %w (%s)", name, err, s)
	}
	return s, nil
}
