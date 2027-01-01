// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"
)

// Mark says that an answer's bytes up to End, exclusive, had come Millis
// after the request began.
type Mark struct {
	End    int64 `json:"end"`
	Millis int64 `json:"ms"`
}

// marksKept bounds the marks of one answer.
const marksKept = 4096

// Event is one of a stream's (text/event-stream).
type Event struct {
	Name string // "message" unless it says another
	ID   string
	Data string
	// Millis is when its last byte came, after the request began; 0 when
	// that isn't known.
	Millis int64
}

// IsStream says whether h is of a body that comes as events.
func IsStream(h http.Header) bool {
	kind, _, _ := strings.Cut(h.Get("Content-Type"), ";")
	return strings.EqualFold(strings.TrimSpace(kind), "text/event-stream")
}

// firstByte notes when the site's answer begins to come: ahead of the rules,
// which read a body whole before they change it.
type firstByte struct {
	io.ReadCloser
	s    *store
	x    *Exchange
	seen bool
}

func (f *firstByte) Read(p []byte) (int, error) {
	n, err := f.ReadCloser.Read(p)
	if n > 0 && !f.seen {
		f.seen = true
		f.s.change(f.x, func(x *Exchange) { x.FirstByte = x.sinceStart() })
	}
	return n, err
}

// sinceStart is the ms since x began, 1 at least: 0 stands for not known.
func (x *Exchange) sinceStart() int64 { return max(time.Since(x.Start).Milliseconds(), 1) }

// mark notes how far x's answer, a stream, had come by now. s.mu is held,
// and the bytes are kept already.
func (s *store) mark(x *Exchange, ms int64) {
	// What is kept of a packed body has other offsets than its text.
	if enc := x.RespHeader.Get("Content-Encoding"); !IsStream(x.RespHeader) || enc != "" && !strings.EqualFold(enc, "identity") {
		return
	}
	end, n := int64(len(x.resp)), len(x.marks)
	switch {
	case n > 0 && x.marks[n-1].End == end: // no more is kept
	case n > 0 && x.marks[n-1].Millis == ms:
		x.marks[n-1].End = end
	case n < marksKept:
		x.marks = append(x.marks, Mark{end, ms})
	}
}

// Events reads the events of b, a stream or its beginning, as the HTML
// standard says to. One that b doesn't have the end of is left out, as are
// comments. marks say when they came.
func Events(b []byte, marks []Mark) []Event {
	var out []Event
	var e Event
	var data []string
	var id string
	at := len(b) - len(bytes.TrimPrefix(b, []byte("\ufeff")))
	for at < len(b) {
		n := bytes.IndexAny(b[at:], "\r\n")
		if n < 0 {
			break // a line without its end
		}
		line := string(b[at : at+n])
		at += n + 1
		if b[at-1] == '\r' && at < len(b) && b[at] == '\n' {
			at++
		}
		if line == "" {
			if data != nil {
				e.Data, e.ID = strings.Join(data, "\n"), id
				if e.Name == "" {
					e.Name = "message"
				}
				for len(marks) > 0 && marks[0].End < int64(at) {
					marks = marks[1:]
				}
				if len(marks) > 0 {
					e.Millis = marks[0].Millis
				}
				out = append(out, e)
			}
			e, data = Event{}, nil
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			e.Name = value
		case "data":
			data = append(data, value)
		case "id":
			if !strings.Contains(value, "\x00") {
				id = value
			}
		}
	}
	return out
}
