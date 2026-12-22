//go:build darwin

package main

// testExeOverride makes the test look like an installed bundle.
func testExeOverride() func() {
	old := autostartExe
	autostartExe = "/Applications/Clm0123.app/Contents/MacOS/Clm0123"
	return func() { autostartExe = old }
}
