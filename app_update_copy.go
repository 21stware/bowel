package main

// Whose updating this copy of bowel is. A bundle in /Applications, the
// Windows installer's and a user install (~/.local) update themselves. One
// that a package manager put there, a container's image or a build of
// one's own does not, and the command line (app_update_cli.go) says what
// updates it instead. MyGo's own check, whether the copy's folder can be
// written, answers for a user and not for root, who can write everywhere:
// `sudo bowel update` on a package's copy would replace files the package
// manager believes are its own.

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nowindow"
)

// copyKind says what updates a copy that does not itself; the zero value
// is one that nothing speaks against.
type copyKind struct {
	// by: "container", "apt", "dnf", "aur", "brew", "own" (another user's
	// copy), "readonly" or "dev".
	by string
	// name is the package, or for "own" the user, or the folder.
	name string
	// repo: bowel's package repository is set up, so that the package
	// manager has the new version. Without it the package was downloaded.
	repo bool
}

// copySystem is what kindOf asks of the system. Tests replace it.
type copySystem struct {
	goos      string
	exe       string
	container bool
	root      bool
	run       func(name string, args ...string) (out string, ok bool)
	exists    func(path string) bool
	owner     func(path string) int
	writable  func(dir string) bool
}

func thisSystem() copySystem {
	exe, err := os.Executable()
	if real, rerr := filepath.EvalSymlinks(exe); err == nil && rerr == nil {
		exe = real
	}
	return copySystem{
		goos: runtime.GOOS, exe: exe, container: inContainer(), root: os.Geteuid() == 0,
		run: func(name string, args ...string) (string, bool) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			out, err := nowindow.CommandContext(ctx, name, args...).Output()
			return strings.TrimSpace(string(out)), err == nil
		},
		exists: exists, owner: fileOwner,
		writable: func(dir string) bool { // as MyGo's Enabled finds out
			probe, err := os.MkdirTemp(dir, ".bowel-update-")
			if err != nil {
				return false
			}
			os.Remove(probe)
			return true
		},
	}
}

// foreign says what else updates this copy, whatever may be written: the
// zero value when nothing does. It is asked before an update, by root too.
func (s copySystem) foreign() copyKind {
	switch {
	case s.container:
		return copyKind{by: "container"}
	case s.goos == "linux":
		if k := s.packaged(); k.by != "" {
			return k
		}
	}
	// Root's update of a user's copy would leave files there that the user
	// can no longer update.
	if s.root {
		if uid := s.owner(s.exe); uid > 0 {
			name := strconv.Itoa(uid)
			if u, err := user.LookupId(name); err == nil {
				name = u.Username
			}
			return copyKind{by: "own", name: name}
		}
	}
	return copyKind{}
}

// packaged asks the package managers whether the executable is a file of
// theirs. rpm and dpkg are each found on the other's systems too, so what
// answers is what counts, not what is installed.
func (s copySystem) packaged() copyKind {
	if out, ok := s.run("dpkg-query", "-S", s.exe); ok { // "bowel: /opt/bowel/bowel"
		name, _, _ := strings.Cut(out, ":")
		return copyKind{by: "apt", name: name, repo: s.exists("/etc/apt/sources.list.d/bowel.list")}
	}
	if out, ok := s.run("rpm", "-qf", "--qf", "%{NAME}", s.exe); ok {
		return copyKind{by: "dnf", name: out, repo: s.exists("/etc/yum.repos.d/bowel.repo")}
	}
	if out, ok := s.run("pacman", "-Qqo", s.exe); ok {
		return copyKind{by: "aur", name: out}
	}
	return copyKind{}
}

// kind is why this copy can't update itself, asked once it is known that
// it can't.
func (s copySystem) kind() copyKind {
	if k := s.foreign(); k.by != "" {
		return k
	}
	place := filepath.Dir(s.exe)
	if s.goos == "darwin" {
		place = filepath.Dir(filepath.Dir(place)) // <bundle>/Contents/MacOS
		if !strings.HasSuffix(place, ".app") {
			return copyKind{by: "dev"}
		}
	}
	dir := filepath.Dir(place)
	switch {
	case s.writable(dir): // so it was built without updates
		return copyKind{by: "dev"}
	case s.goos == "darwin" && (s.exists("/opt/homebrew/Caskroom/bowel") || s.exists("/usr/local/Caskroom/bowel")):
		return copyKind{by: "brew", name: dir}
	}
	return copyKind{by: "readonly", name: dir}
}

// say is what the kind means to the user: why, and the command that does
// update such a copy, "" where there is no one command.
func (k copyKind) say() (why, command string) {
	const get = "curl -fsSL https://21stware.github.io/packages/install.sh | sh"
	switch k.by {
	case "container":
		return i18n.T("容器里的 Bowel 随镜像更新：在宿主机上拉取新镜像，再重建容器", "Bowel in a container is updated with its image: pull the new one on the host and create the container again"),
			"docker compose pull && docker compose up -d"
	case "apt", "dnf":
		if k.repo {
			command = "sudo apt update && sudo apt install --only-upgrade " + k.name
			if k.by == "dnf" {
				command = "sudo dnf upgrade " + k.name
			}
			return fmt.Sprintf(i18n.T("这份 Bowel 由 %s 更新", "This copy of Bowel is updated by %s"), k.by), command
		}
		file := map[string]string{"apt": ".deb", "dnf": ".rpm"}[k.by]
		return fmt.Sprintf(i18n.T("这份 Bowel 是用下载的 %s 安装的：从 %s 下载新的装上，或者添加 Bowel 的软件源，以后就由 %s 更新", "This copy of Bowel was installed from a downloaded %s: install the new one from %s, or add Bowel's package repository and %s updates it from then on"),
			file, apkReleasesURL+"/latest", k.by), get
	case "aur":
		return fmt.Sprintf(i18n.T("这份 Bowel 来自 AUR 的软件包 %s，用你的 AUR 助手更新", "This copy of Bowel is the AUR package %s: update it with your AUR helper"), k.name), "yay -S " + k.name
	case "brew":
		return fmt.Sprintf(i18n.T("这份 Bowel 由 Homebrew 安装，而当前用户不能写入 %s", "This copy of Bowel was installed by Homebrew, and this user can't write to %s"), k.name),
			"brew upgrade --cask --greedy 21stware/tap/bowel"
	case "own":
		return fmt.Sprintf(i18n.T("这份 Bowel 是用户 %s 装的：用这个用户运行 `bowel update`，不要加 sudo", "This copy of Bowel is the user %s's: run `bowel update` as that user, without sudo"), k.name), ""
	case "readonly":
		return fmt.Sprintf(i18n.T("当前用户不能写入 Bowel 所在的 %s：换能写入的用户来更新，或者从 %s 重新安装", "This user can't write to %s, where Bowel is: update it as one who can, or install it again from %s"), k.name, apkReleasesURL+"/latest"), ""
	}
	return fmt.Sprintf(i18n.T("这是自己编译的开发版，不能自动更新：更新源代码后重新编译，或者从 %s 安装发布版", "This is a development build and can't update itself: update the source and build it again, or install a release from %s"), apkReleasesURL+"/latest"), ""
}

// selfUpdates is osUpdate.enabled: MyGo can update this copy, and nothing
// else does.
func selfUpdates() bool {
	return mygo.Updater.Enabled() && thisSystem().foreign().by == ""
}

// copyOf is kind for this process, asked once: it may run a few commands.
// Tests replace it.
var copyOf = sync.OnceValue(func() copyKind { return thisSystem().kind() })
