//go:build !darwin

package main

func (a *app) trayImage() []byte { return nil }

func trayImagePNG(a *app) []byte { return nil }
