// Package embedded holds the first-launch assets shipped inside the binary.
package embedded

import (
	"embed"
	"fmt"
	"sort"
)

//go:embed assets/config.yaml assets/provision/*.sh
var FS embed.FS

func read(name string) []byte {
	b, err := FS.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("embedded asset %s unreadable: %v", name, err))
	}
	return b
}

// ConfigYAML returns the canonical built-in config.yaml.
func ConfigYAML() []byte { return read("assets/config.yaml") }

// ProvisionScript is one bundled per-profile provision script.
type ProvisionScript struct {
	Name string
	Data []byte
}

// ProvisionScripts returns every bundled provision script, sorted by name.
// These are written to ~/.config/svm/provision/ on bootstrap and by
// `svm reset scripts`; the per-profile SVM_PROVISION_SCRIPTS list in
// config.yaml decides which of them a build concatenates and runs.
func ProvisionScripts() []ProvisionScript {
	entries, err := FS.ReadDir("assets/provision")
	if err != nil {
		panic(fmt.Sprintf("embedded assets/provision unreadable: %v", err))
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	out := make([]ProvisionScript, 0, len(names))
	for _, n := range names {
		out = append(out, ProvisionScript{Name: n, Data: read("assets/provision/" + n)})
	}
	return out
}