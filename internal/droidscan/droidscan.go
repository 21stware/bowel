// Package droidscan is Android's QR scanner: a screen of its own over the
// camera, upright, with a square to put the code in, that reads one code
// with ZXing (zxing-android-embedded's BarcodeView, which needs no Google
// Play services, as the Flutter app's scanQR). It is a native module,
// implemented in Kotlin (see AGENTS.md); elsewhere its constructor reports
// errors.ErrUnsupported, and the desktop reads the camera itself (internal/qr).
package droidscan

import "github.com/egoist/mygo/native"

// ErrNoCamera is a camera refused, or none.
var ErrNoCamera = native.NewError("no_camera")

// ErrFromPicture is the user's asking for a picture to read instead: the
// scanner's 从相册选择. The app then reads a picture the user picks.
var ErrFromPicture = native.NewError("from_picture")

// Look is how the scanner looks and what it says, the app's: its words in
// the app's language, which may not be the phone's, and its accent.
type Look struct {
	// Accent is the app's accent on its dark paper, 0xRRGGBB; OnAccent is
	// text on it.
	Accent, OnAccent uint32
	// Hint is under the square (将二维码放入框内); Close, TorchOn,
	// TorchOff and Picture are the buttons' words.
	Hint, Close, TorchOn, TorchOff, Picture string
	// NeedCamera and NeedCameraWhy are the dialog when the camera is
	// refused; Settings and Cancel its buttons.
	NeedCamera, NeedCameraWhy, Settings, Cancel string
}

// Scanner reads a QR code with the camera.
//
//mygo:native
type Scanner interface {
	// Scan asks for the camera when the app may not use it yet, then shows
	// the scanner over the app until it reads a code or the user goes back.
	// It returns the code's text, "" when the user went back,
	// ErrFromPicture when the user asked to pick a picture instead, and
	// ErrNoCamera when the camera was refused or there is none.
	Scan(look Look) (string, error)
}
