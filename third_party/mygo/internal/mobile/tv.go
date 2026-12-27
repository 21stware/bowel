//go:build tvos

package mobile

// appleTV reports whether the host is that of an Apple TV
// (ios/Sources/MyGoHostTV): GOOS=ios with the build tag tvos. It has no bar
// of tabs and no navigation bar, and shows no native views.
const appleTV = true
