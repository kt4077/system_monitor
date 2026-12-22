//go:build linux

package main

func testExeOverride() func() { return func() {} }
