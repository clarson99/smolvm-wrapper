package machine

import (
	"os"
	"path/filepath"
	"strings"

	"svm/internal/config"
)

// BuildMountSpecs returns `host:guest[:ro]` specs for the configured mounts,
// prepending cwd:cwd when mountCwd is set. Missing rw host dirs are created;
// a mount it cannot create, and any ro mount whose host dir is absent, is
// skipped with a warning.
func BuildMountSpecs(mounts []config.Mount, cwd string, mountCwd bool, hostHome, guestHome string, warn func(string, ...any)) []string {
	var specs []string
	if mountCwd {
		specs = append(specs, cwd+":"+cwd)
	}
	for _, m := range mounts {
		host := expandHost(m.Host, hostHome)
		if host == cwd {
			continue
		}
		if m.Mode == "ro" {
			fi, err := os.Stat(host)
			if err != nil || !fi.IsDir() {
				continue
			}
		} else {
			if err := os.MkdirAll(host, 0o755); err != nil {
				warn("svm: warning: could not create mount directory '%s'; skipping\n", host)
				continue
			}
			fi, err := os.Stat(host)
			if err != nil || !fi.IsDir() {
				continue
			}
		}
		guest := resolveGuest(m.Guest, guestHome)
		spec := host + ":" + guest
		if m.Mode == "ro" {
			spec += ":ro"
		}
		specs = append(specs, spec)
	}
	return specs
}

func expandHost(host, hostHome string) string {
	switch {
	case host == "~":
		return hostHome
	case strings.HasPrefix(host, "~/"):
		return filepath.Join(hostHome, host[2:])
	case strings.HasPrefix(host, "/"):
		return host
	case host == "":
		return ""
	default:
		return filepath.Join(hostHome, host)
	}
}

func resolveGuest(guest, guestHome string) string {
	return GuestPath(guest, guestHome)
}

// GuestPath resolves a configured guest mount target to an absolute in-guest
// path (used at build time to pre-create mount targets in the image).
func GuestPath(guest, guestHome string) string {
	switch {
	case guest == "~":
		return guestHome
	case strings.HasPrefix(guest, "~/"):
		return filepath.Join(guestHome, guest[2:])
	case strings.HasPrefix(guest, "/"):
		return guest
	default:
		return filepath.Join(guestHome, guest)
	}
}
