//go:build !darwin

package vpn

// switchTun is only wired up on macOS for now.
func (*helperSession) switchTun(on bool, port int, peer string) error {
	return errf("Err TUN Unsupported")
}
