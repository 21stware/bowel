package bridge

// 附近的 Bowel on a phone or a TV (internal/nearby). Go serves the offers
// and sends them; the host announces and finds the others (Android's
// NsdManager, iOS's Bonjour), since Go can't list Android's interfaces.
//
// What reaches the interface:
//   - "nearbyOffer": an offer waits here, {id, from, via, summary}; it is
//     answered with the "nearbyAnswer" call.
//   - "nearbyGone": the offer id was withdrawn or expired before an answer.
//   - "nearbyDone": an offer taken here, {from, answer, error}.
//   - "nearbySent": what came of one of ours, {to, answer, error}; nothing
//     when it was withdrawn here.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/settings"
)

type nearbyState struct {
	mu   sync.Mutex
	srv  *nearby.Server
	kind string
	// name is the device's own, from the host: what is shown until one is
	// set here.
	name string
	// ask is the offer waiting for the person, answered on its channel.
	askID string
	ask   chan nearby.Answer
	// cancel withdraws the offer of ours waiting.
	cancel context.CancelFunc
}

// nearbyStart serves offers, once; kind and name are the host's: tv,
// android or ios, and the device's own name.
func (x *bridge) nearbyStart(kind, name string) (map[string]any, error) {
	x.near.mu.Lock()
	x.near.kind, x.near.name = kind, strings.TrimSpace(name)
	srv := x.near.srv
	x.near.mu.Unlock()
	x.nearbyID()
	if srv == nil {
		srv = &nearby.Server{Self: x.nearbySelf, Receive: x.nearbyReceive}
		if _, err := srv.Start(nearby.DefaultPort); err != nil {
			return nil, err
		}
		x.near.mu.Lock()
		x.near.srv = srv
		x.near.mu.Unlock()
	}
	return x.nearbyInfo(), nil
}

// nearbyInfo is this device and the port, which the host announces.
func (x *bridge) nearbyInfo() map[string]any {
	x.near.mu.Lock()
	port := 0
	if x.near.srv != nil {
		port = x.near.srv.Port()
	}
	x.near.mu.Unlock()
	d := x.nearbySelf()
	return map[string]any{"id": d.ID, "name": d.Name, "kind": d.Kind, "ver": d.Version, "port": port, "custom": x.set.Get().Nearby.Name != ""}
}

func (x *bridge) nearbyID() string {
	if id := x.set.Get().Nearby.ID; id != "" {
		return id
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	if _, err := x.set.Update(func(s *settings.Settings) {
		if s.Nearby.ID == "" {
			s.Nearby.ID = id
		}
	}); err != nil {
		log.Println("nearby: id:", err)
	}
	return x.set.Get().Nearby.ID
}

func (x *bridge) nearbySelf() nearby.Device {
	n := x.set.Get().Nearby
	x.near.mu.Lock()
	kind, own := x.near.kind, x.near.name
	x.near.mu.Unlock()
	name := strings.TrimSpace(n.Name)
	if name == "" {
		name = own
	}
	if name == "" {
		name = "Bowel"
	}
	if kind == "" {
		kind = nearby.KindAndroid
	}
	x.mu.Lock()
	ver := x.version
	x.mu.Unlock()
	return nearby.Device{ID: n.ID, Name: name, Kind: kind, Version: ver}
}

// nearbySetName renames this device for the others; "" is its own name.
func (x *bridge) nearbySetName(name string) (map[string]any, error) {
	name = strings.TrimSpace(name)
	x.near.mu.Lock()
	if name == x.near.name {
		name = ""
	}
	x.near.mu.Unlock()
	if len(name) > 60 {
		name = name[:60]
	}
	if _, err := x.set.Update(func(s *settings.Settings) { s.Nearby.Name = name }); err != nil {
		return nil, err
	}
	return x.nearbyInfo(), nil
}

func (x *bridge) emitJSON(name string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	x.sink.Emit(name, string(data))
}

// nearbyReceive asks the interface about an offer and waits; taken, it is
// imported as the person chose.
func (x *bridge) nearbyReceive(ctx context.Context, o nearby.Offer) (nearby.Answer, error) {
	sum, err := nearby.Summarize(o.Decoded, x.store.List())
	if err != nil {
		return nearby.Reject, nil
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	reply := make(chan nearby.Answer, 1)
	x.near.mu.Lock()
	x.near.askID, x.near.ask = id, reply
	x.near.mu.Unlock()
	defer func() {
		x.near.mu.Lock()
		if x.near.askID == id {
			x.near.askID, x.near.ask = "", nil
		}
		x.near.mu.Unlock()
	}()
	log.Printf("nearby: an offer from %s (%s)", o.From.Name, o.From.Addr)
	x.emitJSON("nearbyOffer", map[string]any{"id": id, "from": o.From, "via": o.Via, "summary": sum})
	var ans nearby.Answer
	select {
	case ans = <-reply:
	case <-ctx.Done():
		x.emitJSON("nearbyGone", map[string]any{"id": id})
		return "", ctx.Err()
	}
	if !ans.Taken() {
		return ans, nil
	}
	mode := configmerge.Compatible
	if ans == nearby.Overwrite {
		mode = configmerge.Overwrite
	}
	ictx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err = x.importBundle(ictx, o.Bundle, "", string(mode))
	done := map[string]any{"from": o.From, "answer": ans}
	if err != nil {
		done["error"] = err.Error()
	}
	x.emitJSON("nearbyDone", done)
	x.push()
	return ans, err
}

// nearbyAnswer answers the offer id waiting here.
func (x *bridge) nearbyAnswer(id, answer string) error {
	a := nearby.Answer(answer)
	if a != nearby.Merge && a != nearby.Overwrite {
		a = nearby.Reject
	}
	x.near.mu.Lock()
	defer x.near.mu.Unlock()
	if x.near.askID != id || x.near.ask == nil {
		return errors.New(i18n.T("对方已经撤回了", "The sender already withdrew it"))
	}
	x.near.ask <- a
	x.near.askID, x.near.ask = "", nil
	return nil
}

// nearbySend offers this configuration to the Bowel at addr. It returns at
// once; what comes of it is "nearbySent".
func (x *bridge) nearbySend(addr, via, to string) error {
	if via != nearby.ViaQR {
		via = nearby.ViaList
	}
	b, err := x.configBundle()
	if err != nil {
		return err
	}
	data, err := backup.Encode(b, "")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	x.near.mu.Lock()
	if x.near.cancel != nil {
		x.near.mu.Unlock()
		cancel()
		return errors.New(i18n.T("上一份配置还在等对方确认", "The last one is still waiting for an answer"))
	}
	x.near.cancel = cancel
	x.near.mu.Unlock()
	self := x.nearbySelf()
	go func() {
		ans, err := nearby.Send(ctx, addr, self, data, via)
		x.near.mu.Lock()
		x.near.cancel = nil
		x.near.mu.Unlock()
		cancel()
		if errors.Is(err, context.Canceled) {
			return
		}
		out := map[string]any{"to": to, "addr": addr, "answer": ans}
		if err != nil {
			out["error"] = err.Error()
		}
		x.emitJSON("nearbySent", out)
	}()
	return nil
}

// nearbyCancel withdraws the offer of ours waiting, if any.
func (x *bridge) nearbyCancel() {
	x.near.mu.Lock()
	cancel := x.near.cancel
	x.near.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// nearbyHello asks the Bowel at a scanned link or a typed address who it is.
func nearbyHello(ctx context.Context, input string) (nearby.Device, error) {
	addr, ok := nearby.ParseLink(input)
	if !ok {
		addr = strings.TrimSpace(input)
		if !strings.Contains(addr, ":") {
			addr = nearby.HostPort(addr, nearby.DefaultPort)
		}
	}
	if addr == "" {
		return nearby.Device{}, errors.New(i18n.T("这不是 Bowel 的码", "That isn't a Bowel code"))
	}
	return nearby.Hello(ctx, addr)
}
