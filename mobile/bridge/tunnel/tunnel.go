// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only

// Package tunnel runs mihomo as a library inside the iOS packet tunnel
// extension. It reads the config the app wrote into the App Group folder,
// points the core's TUN at the utun descriptor the system gave the extension
// and serves the controller on a unix socket in the same folder.
//
// It is a package of its own so the extension links mihomo and the app does
// not: gomobile builds one framework for each.
package tunnel

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/iface"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/process"
)

var (
	mu      sync.Mutex
	running bool
	// requests is what the core sends the sites to whose requests are read
	// (请求处理), set up by a file of the app's in the same folder. It runs
	// nothing while there is none.
	requests *process.Host
)

// SocketName is the controller's socket, in the App Group folder.
const SocketName = "c.sock"

const tunFDFile = "tun.fd"

// maxSocketPath is the longest path a unix socket may have on Apple's
// systems (sun_path, 104 bytes with the zero at its end).
const maxSocketPath = 103

// The configs the app leaves in its folder. config.yaml is the one it last
// made, which has no TUN when the VPN was off then. A tunnel it does not start
// itself, but its widget, Control Center or the system's settings do, may find
// that one: it runs readyFile, made as the VPN would be on.
const (
	configFile = "config.yaml"
	readyFile  = "config.on.yaml"
)

// readConfig returns the config to run and its TUN.
func readConfig(dir string) (cfg, tun map[string]any, err error) {
	for _, name := range []string{configFile, readyFile} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if name == readyFile && os.IsNotExist(err) {
				break
			}
			return nil, nil, err
		}
		cfg = nil
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return nil, nil, err
		}
		if tun, _ = cfg["tun"].(map[string]any); tun != nil {
			return cfg, tun, nil
		}
	}
	return nil, nil, fmt.Errorf("config has no tun section")
}

// Start blocks until the core is up, or returns why it could not start.
// memLimitMB bounds the Go heap softly; 0 leaves it alone.
func Start(dir string, fd int32, memLimitMB int32) error {
	mu.Lock()
	defer mu.Unlock()
	if running {
		return fmt.Errorf("already running")
	}
	if memLimitMB > 0 {
		debug.SetMemoryLimit(int64(memLimitMB) << 20)
	}
	debug.SetGCPercent(50)

	cfg, tun, err := readConfig(dir)
	if errors.Is(err, fs.ErrNotExist) {
		// An Apple TV empties the folder when it needs the room; the app
		// writes it again as it opens.
		return fmt.Errorf("no config yet: open Bowel and turn the VPN on there (%w)", err)
	}
	if err != nil {
		return err
	}
	tun["file-descriptor"] = int(fd)
	// The app names the same descriptor when it reloads the config.
	if err := os.WriteFile(filepath.Join(dir, tunFDFile), []byte(strconv.Itoa(int(fd))), 0o600); err != nil {
		return err
	}
	patched, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	C.SetHomeDir(dir)
	sock := filepath.Join(dir, SocketName)
	// The MyGo app's config names the socket its core manager reaches the
	// core by (core.Manager.ControllerFields); the Flutter app's names none.
	if s, _ := cfg["external-controller-unix"].(string); s != "" {
		sock = s
	}
	var opts []hub.Option
	// A socket's path takes 103 bytes. The folder on an Apple TV is past
	// that, and the app's config has a port of its own then.
	if len(sock) <= maxSocketPath {
		_ = os.Remove(sock)
		opts = append(opts, hub.WithExternalControllerUnix(sock))
	}
	prepareSites(patched)
	// Before the core, whose config may send it connections at once. What
	// keeps it from running is the app's to say: it asks over the socket. An
	// Apple TV has neither the socket nor a setup.
	h := process.NewHost(dir)
	if err := h.Load(); err != nil {
		log.Println("requests:", err)
	}
	if len(filepath.Join(dir, process.SocketName)) <= maxSocketPath {
		if err := h.Serve(); err != nil {
			log.Println("requests:", err)
		}
	}
	if err := hub.Parse(patched, opts...); err != nil {
		h.Close()
		return err
	}
	running, requests = true, h
	// What reading the config took, before the first connections come.
	FreeMemory()
	return nil
}

// Stop shuts the core down.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if !running {
		return
	}
	executor.Shutdown()
	requests.Close()
	running, requests = false, nil
}

// NetworkChanged drops what belongs to the network the device left: the
// connections, whose sockets are bound to its address and would only time
// out, and the resolvers' own. Apps see theirs closed and connect again. The
// core does the same itself where it watches the interfaces, which it does
// only for a TUN it routes to (auto-detect-interface), not for this one.
func NetworkChanged() {
	mu.Lock()
	defer mu.Unlock()
	if !running {
		return
	}
	iface.FlushCache()
	resolver.ResetConnection()
	requests.NetworkChanged()
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		_ = c.Close()
		return true
	})
}

// Woke drops the resolvers' connections, which a server or a NAT gives up
// during a long sleep without the device hearing of it. The apps' are left:
// one that lived through it is worth keeping.
func Woke() {
	mu.Lock()
	defer mu.Unlock()
	if running {
		resolver.ResetConnection()
	}
}

// FreeMemory returns what the Go runtime can give back to the system. The
// extension calls it when the system warns about memory, when it nears its
// own limit, and before the device sleeps.
func FreeMemory() {
	forgetSiteDomains()
	debug.FreeOSMemory()
}

// GoStats describes the Go runtime's memory, as "heapInuse sys goroutines"
// in KiB, KiB and a count.
func GoStats() string {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return fmt.Sprintf("%d %d %d %d", m.HeapInuse>>10, m.Sys>>10, runtime.NumGoroutine(), time.Now().UnixMilli())
}
