package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestRequests(t *testing.T) {
	seen := map[string]any{"id": 7, "start": "2026-12-27T03:04:05Z", "ms": 120, "done": true, "method": "GET", "url": "https://api.example.com/v1/me", "proto": "HTTP/2.0", "status": 404, "respSize": 2048, "rules": []string{"mark"},
		"reqHeader": map[string]any{"X-B": []string{"2"}, "Accept": []string{"*/*"}}, "respHeader": map[string]any{"Server": []string{"nginx"}}}
	list := []any{seen, map[string]any{"id": 6, "url": "https://bank.example.com", "raw": true, "done": true}, map[string]any{"id": 5, "url": "https://x.example.com/", "method": "GET", "failed": "upstream", "error": "no route"}}
	state := map[string]any{"state": "off", "sites": []string{}}
	socket, calls := fake(t, map[string]func(map[string]any) (any, error){
		"list_requests": func(args map[string]any) (any, error) {
			return map[string]any{"requests": list, "total": 40}, nil
		},
		"get_processing": func(map[string]any) (any, error) { return state, nil },
		"set_processing": func(args map[string]any) (any, error) {
			return map[string]any{"enabled": args["enabled"], "state": "idle", "detail": "No sites picked yet", "sites": []string{}}, nil
		},
		"get_request": func(args map[string]any) (any, error) {
			if args["id"] != 7.0 {
				return nil, errors.New("This request is no longer kept")
			}
			return map[string]any{"request": seen, "respBody": `{"error":"no"}`}, nil
		},
	})
	env := Env{Socket: socket}

	code, out, _ := run(t, env, "requests")
	if code != 0 || !strings.Contains(out, "https://api.example.com/v1/me") || !strings.Contains(out, "404") || !strings.Contains(out, "120 ms") || !strings.Contains(out, "mark") ||
		!strings.Contains(out, "not decrypted") || !strings.Contains(out, "failed") || !strings.Contains(out, "40 in all") {
		t.Errorf("requests: %d\n%s", code, out)
	}
	if code, _, _ := run(t, env, "requests", "list", "--filter", "me", "-n", "5"); code != 0 || !strings.Contains((*calls)[len(*calls)-1], `"filter":"me"`) || !strings.Contains((*calls)[len(*calls)-1], `"limit":5`) {
		t.Errorf("filtered: %d, %v", code, *calls)
	}
	if code, out, _ := run(t, env, "requests", "show", "7"); code != 0 || !strings.Contains(out, "GET https://api.example.com/v1/me HTTP/2.0\nAccept: */*\nX-B: 2\n") || !strings.Contains(out, "404\nServer: nginx\n\n{\"error\":\"no\"}") {
		t.Errorf("show: %d\n%s", code, out)
	}
	if code, _, errOut := run(t, env, "requests", "show", "8"); code != 1 || !strings.Contains(errOut, "no longer kept") {
		t.Errorf("one that is gone: %d %s", code, errOut)
	}
	if code, _, errOut := run(t, env, "requests", "show", "x"); code != 1 || !strings.Contains(errOut, "no request's id") {
		t.Errorf("no id: %d %s", code, errOut)
	}
	if code, out, _ := run(t, env, "requests", "on"); code != 0 || !strings.Contains(out, "Request handling is on") || !strings.Contains(out, "No sites picked yet") || !strings.Contains(out, "bowel settings set processing") {
		t.Errorf("on: %d\n%s", code, out)
	}
	if code, out, _ := run(t, env, "requests", "off"); code != 0 || !strings.Contains(out, "Request handling is off") {
		t.Errorf("off: %d\n%s", code, out)
	}
	list = nil
	if code, out, _ := run(t, env, "requests"); code != 0 || !strings.Contains(out, "No requests.") || !strings.Contains(out, "bowel requests on") {
		t.Errorf("none: %d\n%s", code, out)
	}
}
