//go:build !darwin && !windows

package main

// pumpUntil waits for done.
func pumpUntil(done <-chan struct{}) { <-done }
