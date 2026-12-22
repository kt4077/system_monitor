package main

import (
	"os"
	"strconv"
	"time"
)

type cpuTicks struct{ user, system, idle, nice uint64 }

type procSample struct {
	cpu uint64
	at  time.Time
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func parseU64(s string) uint64 {
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}
