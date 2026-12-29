// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"time"
)

// The core and Bowel's part hand connections to each other over SOCKS5 on
// loopback (RFC 1928, 1929). The user name says which way out the connection
// is for; the password keeps the machine's other programs out.

var errSocks = errors.New("malformed SOCKS5")

// acceptSocks reads a client's request: whose it is and where it wants to go.
func acceptSocks(c net.Conn, pass string) (user, addr string, err error) {
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	defer c.SetDeadline(time.Time{})
	var b [512]byte
	if _, err = io.ReadFull(c, b[:2]); err != nil {
		return
	}
	if b[0] != 5 {
		return "", "", errSocks
	}
	if _, err = io.ReadFull(c, b[:b[1]]); err != nil {
		return
	}
	if _, err = c.Write([]byte{5, 2}); err != nil { // a login, whatever it offered
		return
	}
	if _, err = io.ReadFull(c, b[:2]); err != nil {
		return
	}
	n := int(b[1])
	if _, err = io.ReadFull(c, b[:n+1]); err != nil {
		return
	}
	user = string(b[:n])
	n = int(b[n])
	if _, err = io.ReadFull(c, b[:n]); err != nil {
		return
	}
	if subtle.ConstantTimeCompare(b[:n], []byte(pass)) != 1 {
		_, _ = c.Write([]byte{1, 1})
		return "", "", errors.New("wrong password")
	}
	if _, err = c.Write([]byte{1, 0}); err != nil {
		return
	}
	if _, err = io.ReadFull(c, b[:4]); err != nil {
		return
	}
	if b[0] != 5 || b[1] != 1 { // CONNECT alone
		_, _ = c.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return "", "", errSocks
	}
	host, err := socksHost(c, b[3])
	if err != nil {
		return "", "", err
	}
	if _, err = io.ReadFull(c, b[:2]); err != nil {
		return
	}
	addr = net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(b[:2]))))
	_, err = c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	return user, addr, err
}

func socksHost(r io.Reader, kind byte) (string, error) {
	var b [256]byte
	n := 0
	switch kind {
	case 1:
		n = 4
	case 4:
		n = 16
	case 3:
		if _, err := io.ReadFull(r, b[:1]); err != nil {
			return "", err
		}
		n = int(b[0])
	default:
		return "", errSocks
	}
	if _, err := io.ReadFull(r, b[:n]); err != nil {
		return "", err
	}
	if kind == 3 {
		return string(b[:n]), nil
	}
	a, _ := netip.AddrFromSlice(b[:n])
	return a.Unmap().String(), nil
}

// dialSocks connects to addr through the SOCKS5 server at via.
func dialSocks(ctx context.Context, via, user, pass, addr string) (net.Conn, error) {
	host, p, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(p, 10, 16)
	if err != nil {
		return nil, err
	}
	if len(host) > 255 {
		return nil, fmt.Errorf("the name is too long: %.40s…", host)
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", via)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.SetDeadline(time.Unix(1, 0)) })
	fail := func(err error) (net.Conn, error) {
		stop()
		c.Close()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, err
	}
	req := []byte{5, 1, 2, 1, byte(len(user))}
	req = append(req, user...)
	req = append(req, byte(len(pass)))
	req = append(req, pass...)
	req = append(req, 5, 1, 0)
	if a, err := netip.ParseAddr(host); err == nil && a.Is4() {
		req = append(append(req, 1), a.AsSlice()...)
	} else if err == nil {
		req = append(append(req, 4), a.AsSlice()...)
	} else {
		req = append(append(req, 3, byte(len(host))), host...)
	}
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	// All at once: the answers are known, and this is a loopback.
	if _, err := c.Write(req); err != nil {
		return fail(err)
	}
	var b [4]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return fail(err)
	}
	if b != [4]byte{5, 2, 1, 0} {
		return fail(errors.New("the core refused the login"))
	}
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return fail(err)
	}
	if b[1] != 0 {
		return fail(fmt.Errorf("the core could not connect (%d)", b[1]))
	}
	if _, err := socksHost(c, b[3]); err != nil {
		return fail(err)
	}
	if _, err := io.ReadFull(c, b[:2]); err != nil {
		return fail(err)
	}
	if !stop() {
		return fail(ctx.Err())
	}
	return c, nil
}
