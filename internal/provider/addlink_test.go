package provider

import (
	"net/url"
	"testing"
)

func TestParseAddLink(t *testing.T) {
	sub := "https://Sub.Example.com/api/v1/client/subscribe?token=x&flag=meta"
	q := url.QueryEscape(sub)
	for _, in := range []string{
		"bowel://add-provider?url=" + q,
		"BOWEL://Add-Provider?url=" + q,
		"bowel://add-provider/?url=" + q,
		"bowel:add-provider?url=" + q,
		"bowel://add-provider?name=x&url=" + q,
		"  bowel://add-provider?url=" + q + "\n",
	} {
		got, err := ParseAddLink(in)
		if err != nil {
			t.Errorf("ParseAddLink(%q): %v", in, err)
			continue
		}
		if got.URL != sub || got.Host != "sub.example.com" {
			t.Errorf("ParseAddLink(%q) = %+v; want %s from sub.example.com", in, got, sub)
		}
	}
	// Unencoded, the subscription's own & starts the link's next parameter:
	// what is left is still the subscription's address, only shorter.
	if got, err := ParseAddLink("bowel://add-provider?url=https://a.example/s?token=x&flag=meta"); err != nil || got.URL != "https://a.example/s?token=x" {
		t.Errorf("unencoded url = %+v, %v", got, err)
	}
	if got, err := ParseAddLink("bowel://add-provider?url=https://a.example:8443/s"); err != nil || got.Host != "a.example" {
		t.Errorf("a port = %+v, %v; want the host without it", got, err)
	}
	for _, in := range []string{
		"",
		"https://sub.example.com/s",
		"clash://install-config?url=" + q,
		"bowel://",
		"bowel://add-provider",
		"bowel://add-provider?url=",
		"bowel://add-pack?url=" + q,
		"bowel://remove-provider?url=" + q,
		"bowel://add-provider?url=http%3A%2F%2Fsub.example.com%2Fs",
		"bowel://add-provider?url=ftp%3A%2F%2Fsub.example.com%2Fs",
		"bowel://add-provider?url=javascript%3Aalert(1)",
		"bowel://add-provider?url=file%3A%2F%2F%2Fetc%2Fpasswd",
		"bowel://add-provider?url=https%3A%2F%2F",
		"bowel://add-provider?url=https%3A%2F%2F%3A443%2Fs",
		"bowel://add-provider?url=sub.example.com%2Fs",
		"bowel://add-provider?url=https%3A%2F%2Fbank.example%40evil.example%2Fs",
		"bowel://add-provider?url=https%3A%2F%2Fa.example%2Fs%0Ab",
		"bowel://add-provider?url=https%3A%2F%2Fa.example%2Fs%20b",
		"bowel://add-provider?url=%zz",
		"bowel://add-provider?url=https%3A%2F%2Fa.example%2F%;x",
	} {
		if got, err := ParseAddLink(in); err == nil {
			t.Errorf("ParseAddLink(%q) = %+v; should be refused", in, got)
		}
	}
}
