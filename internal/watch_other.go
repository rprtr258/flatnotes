//go:build !linux

package internal

func newWatch() directoryWatch { return nil }
