package machine

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"sort"
	"strings"
)

// MachineName derives the deterministic machine name for a cwd+profile.
func MachineName(prefix, profile, cwd string) string {
	resolved := resolveCwd(cwd)
	base := sanitize(filepath.Base(resolved))
	sum := sha256.Sum256([]byte(resolved))
	return prefix + "-" + profile + "-" + base + "-" + hex.EncodeToString(sum[:])[:8]
}

// ImageName derives the published image name for a profile.
func ImageName(prefix, profile string) string { return prefix + "-" + profile }

// ImagePath is the on-disk path of a published image.
func ImagePath(dir, name string) string { return filepath.Join(dir, name+".smolmachine") }

// MountsJoin joins mount specs with ";" for the svm.mounts label.
func MountsJoin(specs []string) string { return strings.Join(specs, ";") }

// MountsHash fingerprints a sorted mount spec list (first 16 hex chars),
// matching the legacy shasum-of-sorted-lines behavior.
func MountsHash(specs []string) string {
	s := append([]string(nil), specs...)
	sort.Strings(s)
	var b strings.Builder
	for _, spec := range s {
		b.WriteString(spec)
		b.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])[:16]
}

func sanitize(base string) string {
	s := strings.ToLower(base)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	s = b.String()
	if len(s) > 20 {
		s = s[:20]
	}
	if s == "" {
		s = "root"
	}
	return s
}

func resolveCwd(cwd string) string {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		abs = cwd
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func splitSemi(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ";")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
