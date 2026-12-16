//go:build !linux || !cgo

package main

import "errors"

func runViewer() error {
	return errors.New("HTML viewing requires a Linux build with cgo and WebKitGTK 4.1")
}
