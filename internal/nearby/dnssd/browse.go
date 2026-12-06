//go:build !android

package dnssd

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/ipv4"

	"github.com/oboo/moho/internal/nearby"
)

var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// Browse asks the local network who is there for wait, and returns the
// Bowels that answered, but self. Each has Addr set.
//
// It asks for what is missing as it goes: Android's NsdManager answers the
// service's records without its host's address, which takes a question of
// its own.
func Browse(ctx context.Context, self string, wait time.Duration) []nearby.Device {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	b := &browser{self: self, inst: map[string]*instance{}, addrs: map[string]netip.Addr{}}
	var wg sync.WaitGroup
	for _, ifc := range Interfaces() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.on(ctx, ifc)
		}()
	}
	wg.Wait()
	return b.found()
}

type instance struct {
	host string
	port int
	txt  []string
}

type browser struct {
	self  string
	mu    sync.Mutex
	inst  map[string]*instance  // by instance name
	addrs map[string]netip.Addr // host → IPv4
	order []string
}

// on asks on one interface until ctx ends, again every so often for what
// is still missing, and takes every answer heard.
func (b *browser) on(ctx context.Context, ifc Iface) {
	uc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ifc.IPs[0].AsSlice()})
	if err != nil {
		return
	}
	defer uc.Close()
	pc := ipv4.NewPacketConn(uc)
	_ = pc.SetMulticastInterface(ifc.Net)
	_ = pc.SetMulticastTTL(255)
	// Answers sent to the group, not back to this socket, too.
	mc, err := net.ListenMulticastUDP("udp4", ifc.Net, mdnsGroup)
	if err == nil {
		defer mc.Close()
		go b.read(mc)
	}
	go b.read(uc)
	go func() {
		<-ctx.Done()
		_ = uc.SetReadDeadline(time.Now())
		if mc != nil {
			_ = mc.SetReadDeadline(time.Now())
		}
	}()
	ask := func(qs ...dns.Question) {
		m := new(dns.Msg)
		m.Question = qs
		if data, err := m.Pack(); err == nil {
			_, _ = uc.WriteToUDP(data, mdnsGroup)
		}
	}
	t := time.NewTicker(400 * time.Millisecond)
	defer t.Stop()
	for i := 0; ; i++ {
		if i%3 == 0 {
			ask(question(nearby.Service+".local.", dns.TypePTR))
		}
		ask(b.missing()...)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// question asks for name's records, with the answer wanted back by unicast.
func question(name string, t uint16) dns.Question {
	return dns.Question{Name: name, Qtype: t, Qclass: dns.ClassINET | 1<<15}
}

// missing asks for the records of the instances found but not yet complete.
func (b *browser) missing() []dns.Question {
	b.mu.Lock()
	defer b.mu.Unlock()
	var qs []dns.Question
	for name, in := range b.inst {
		switch {
		case in.host == "" || len(in.txt) == 0:
			qs = append(qs, question(name, dns.TypeSRV), question(name, dns.TypeTXT))
		case !b.addrs[strings.ToLower(in.host)].IsValid():
			qs = append(qs, question(in.host, dns.TypeA))
		}
	}
	return qs
}

func (b *browser) read(c *net.UDPConn) {
	buf := make([]byte, 9000)
	for {
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		m := new(dns.Msg)
		if m.Unpack(buf[:n]) != nil {
			continue
		}
		b.take(append(append(m.Answer, m.Ns...), m.Extra...))
	}
}

var suffix = "." + nearby.Service + ".local."

func (b *browser) take(rrs []dns.RR) {
	b.mu.Lock()
	defer b.mu.Unlock()
	get := func(name string) *instance {
		name = strings.ToLower(name)
		in := b.inst[name]
		if in == nil {
			in = &instance{}
			b.inst[name] = in
			b.order = append(b.order, name)
		}
		return in
	}
	for _, rr := range rrs {
		switch r := rr.(type) {
		case *dns.PTR:
			if strings.EqualFold(r.Hdr.Name, nearby.Service+".local.") {
				get(r.Ptr)
			}
		case *dns.SRV:
			if strings.HasSuffix(strings.ToLower(r.Hdr.Name), suffix) {
				in := get(r.Hdr.Name)
				in.host, in.port = r.Target, int(r.Port)
			}
		case *dns.TXT:
			if strings.HasSuffix(strings.ToLower(r.Hdr.Name), suffix) {
				get(r.Hdr.Name).txt = r.Txt
			}
		case *dns.A:
			if ip, ok := netip.AddrFromSlice(r.A); ok && nearby.Local(ip.Unmap()) {
				b.addrs[strings.ToLower(r.Hdr.Name)] = ip.Unmap()
			}
		}
	}
}

// found are the complete ones, one per id.
func (b *browser) found() []nearby.Device {
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := map[string]int{}
	var out []nearby.Device
	for _, name := range b.order {
		in := b.inst[name]
		ip := b.addrs[strings.ToLower(in.host)]
		d := FromTXT(in.txt)
		if d.ID == "" || d.ID == b.self || d.Name == "" || in.port == 0 || !ip.IsValid() {
			continue
		}
		d.Addr = nearby.HostPort(ip.String(), in.port)
		if i, ok := seen[d.ID]; ok {
			out[i] = d
			continue
		}
		seen[d.ID] = len(out)
		out = append(out, d)
	}
	return out
}

// unescape undoes the escaping miekg/dns gives a TXT string: \DDD for a
// byte outside printable ASCII, \X for a character of its syntax.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			out = append(out, c)
			continue
		}
		if i+3 < len(s) && isDigit(s[i+1]) && isDigit(s[i+2]) && isDigit(s[i+3]) {
			if n, err := strconv.Atoi(s[i+1 : i+4]); err == nil && n < 256 {
				out = append(out, byte(n))
				i += 3
				continue
			}
		}
		out = append(out, s[i+1])
		i++
	}
	return string(out)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
