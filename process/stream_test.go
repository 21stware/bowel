// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEvents(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     []Event
	}{
		{"plain", "data: 1\n\ndata: 2\n\n", []Event{{Name: "message", Data: "1"}, {Name: "message", Data: "2"}}},
		{"named", "event: add\nid: 7\ndata:x\n\ndata: y\n\n", []Event{{Name: "add", ID: "7", Data: "x"}, {Name: "message", ID: "7", Data: "y"}}},
		{"lines", "data: a\ndata:  b\ndata\n\n", []Event{{Name: "message", Data: "a\n b\n"}}},
		{"CRLF", "data: 1\r\n\r\ndata: 2\r\n\r\n", []Event{{Name: "message", Data: "1"}, {Name: "message", Data: "2"}}},
		{"CR", "data: 1\r\rdata: 2\r\r", []Event{{Name: "message", Data: "1"}, {Name: "message", Data: "2"}}},
		{"BOM and comment", "\ufeffdata: 1\n: still here\n\n: and here\n\n", []Event{{Name: "message", Data: "1"}}},
		{"no data", "event: ping\n\ndata: 1\n\n", []Event{{Name: "message", Data: "1"}}},
		{"no end", "data: 1\n\ndata: 2\n", []Event{{Name: "message", Data: "1"}}},
		{"cut in a line", "data: 1\n\ndata: 2", []Event{{Name: "message", Data: "1"}}},
		{"nothing", "", nil},
	} {
		if got := Events([]byte(tc.in), nil); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

// An event came when its last byte did, and one past the marks is undated.
func TestEventTimes(t *testing.T) {
	b := []byte("data: 1\n\ndata: 2\n\ndata: 3\n\n") // 9 bytes each
	got := Events(b, []Mark{{4, 10}, {9, 20}, {20, 30}})
	var at []int64
	for _, e := range got {
		at = append(at, e.Millis)
	}
	if !slices.Equal(at, []int64{20, 30, 0}) {
		t.Errorf("%v", at)
	}
}

func TestStreamIsTimed(t *testing.T) {
	const wait = 60 * time.Millisecond
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.(http.Flusher).Flush()
		for _, s := range []string{"data: 1\n\n", "data: 2\n\n"} {
			time.Sleep(wait)
			io.WriteString(w, s)
			w.(http.Flusher).Flush()
		}
	})
	r := newRig(t, srv, Rule{URL: "*", Do: DoRespBody, Find: "data", Replace: "x"})
	if _, body := r.get(r.client("exit-1", true), "https://example.com/"); body != "data: 1\n\ndata: 2\n\n" {
		t.Fatalf("%q", body)
	}
	x := r.last()
	if !x.Skipped || !x.SkippedStream {
		t.Error("the record doesn't say a stream was left as it was")
	}
	ev := Events(x.Resp, x.Marks)
	if len(ev) != 2 {
		t.Fatalf("%+v", ev)
	}
	ms := wait.Milliseconds()
	if x.FirstByte < ms || ev[0].Millis < ms || ev[1].Millis < 2*ms || ev[1].Millis > x.Millis {
		t.Errorf("first byte %d, events %+v, whole %d", x.FirstByte, ev, x.Millis)
	}
}

// The first byte's time is the site's, though a rule waits for the last.
func TestFirstByteBeforeRules(t *testing.T) {
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/none" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		io.WriteString(w, "one ")
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond)
		io.WriteString(w, "two")
	})
	r := newRig(t, srv, Rule{URL: "*", Do: DoRespBody, Find: "two", Replace: "three"}, Rule{URL: "*/mock", Do: DoMock, Body: "hi"})
	c := r.client("exit-1", true)
	if _, body := r.get(c, "https://example.com/"); body != "one three" {
		t.Fatalf("%q", body)
	}
	if x := r.last(); x.FirstByte == 0 || x.Millis-x.FirstByte < 200 || x.Marks != nil {
		t.Errorf("first byte %d of %d, marks %v", x.FirstByte, x.Millis, x.Marks)
	}
	for _, path := range []string{"/none", "/mock"} {
		r.get(c, "https://example.com"+path)
		if x := r.last(); !strings.HasSuffix(x.URL, path) || x.FirstByte != 0 {
			t.Errorf("%s: first byte %d", x.URL, x.FirstByte)
		}
	}
}

// A packed stream's events are read, and not dated.
func TestPackedStreamHasNoMarks(t *testing.T) {
	s := &store{}
	s.limits.fill()
	x := s.begin(&Exchange{RespHeader: http.Header{"Content-Type": {"text/event-stream"}, "Content-Encoding": {"gzip"}}})
	s.came(x, []byte("packed"))
	if x.marks != nil {
		t.Errorf("%v", x.marks)
	}
}

func TestMarksAreBounded(t *testing.T) {
	s := &store{}
	s.limits.fill()
	x := s.begin(&Exchange{RespHeader: http.Header{"Content-Type": {"text/event-stream"}}})
	for i := range 2 * marksKept {
		s.add(x, true, []byte("x"))
		s.mark(x, int64(i+1))
	}
	if len(x.marks) != marksKept {
		t.Errorf("%d", len(x.marks))
	}
}
