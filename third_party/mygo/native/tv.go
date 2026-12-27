//go:build tvos

package native

// appleTV reports whether the app is an Apple TV's: GOOS=ios with the build
// tag tvos. Its modules are those whose Package.swift names tvOS.
const appleTV = true
