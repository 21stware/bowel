package nearby

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/oboo/moho/internal/i18n"
)

// client goes straight to the address: never through a proxy, Bowel's own
// included, which would take the request off the local network. Nor does it
// follow a redirect, which would carry the configuration to another host.
var client = &http.Client{
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		MaxIdleConns:        4,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Hello asks the Bowel at addr who it is. Its Addr is addr.
func Hello(ctx context.Context, addr string) (Device, error) {
	var d Device
	if !localHost(addr) {
		return d, errNotLocal()
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+helloPath, nil)
	if err != nil {
		return d, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return d, unreachable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return d, unreachable(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&d); err != nil || d.ID == "" {
		return d, unreachable(errors.New("not a Bowel"))
	}
	d.Addr = addr
	return d, nil
}

// Send offers bundle (internal/backup's encoding, unsealed) to the Bowel at
// addr and waits for its answer, as long as AnswerTimeout and a little.
// Cancelling ctx withdraws the offer there.
func Send(ctx context.Context, addr string, from Device, bundle []byte, via string) (Answer, error) {
	if !localHost(addr) {
		return "", errNotLocal()
	}
	ctx, cancel := context.WithTimeout(ctx, AnswerTimeout+30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+offerPath+"?via="+via, bytes.NewReader(bundle))
	if err != nil {
		return "", err
	}
	req.Header.Set(fromHead, encodeFrom(from))
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return "", ctx.Err()
		}
		return "", unreachable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 3 {
		return "", unreachable(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	var r reply
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&r); err != nil || r.Answer == "" {
		return "", unreachable(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	if r.Answer == Failed {
		return Failed, fmt.Errorf(i18n.T("对方导入失败：%s", "The import failed there: %s"), r.Error)
	}
	if r.Answer == Reject && resp.StatusCode == http.StatusTooManyRequests {
		return Reject, errors.New(i18n.T("对方刚拒绝过，一分钟后再发", "They just turned one down; send again in a minute"))
	}
	return r.Answer, nil
}

func unreachable(err error) error {
	return fmt.Errorf(i18n.T("连不上对方的 Bowel：%v", "Can't reach that Bowel: %v"), err)
}

func errNotLocal() error {
	return errors.New(i18n.T("只能发给同一局域网里的设备", "Only devices on this local network can be sent to"))
}
