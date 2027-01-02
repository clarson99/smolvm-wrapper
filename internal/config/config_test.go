package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaults(t *testing.T) {
	d := Defaults()
	if d.DefaultExe != "bash" {
		t.Errorf("DefaultExe = %q, want bash", d.DefaultExe)
	}
	if d.ImageDir != "$HOME/.local/share/svm/images" {
		t.Errorf("ImageDir = %q, want $HOME/.local/share/svm/images", d.ImageDir)
	}
	if got := len(d.Mounts); got != 3 {
		t.Fatalf("base Mounts = %d, want 3", got)
	}
	if got := len(d.ForwardEnvVars); got != 19 {
		t.Errorf("ForwardEnvVars = %d, want 19", got)
	}
	if got := d.Profiles(); len(got) != 5 || got[0] != "default" || got[1] != "omp" || got[2] != "pi" || got[3] != "oc" || got[4] != "maki" {
		t.Errorf("Profiles() = %v", got)
	}
}

func TestLoadScalarEnvPrecedence(t *testing.T) {
	path := writeConfig(t, "svm:\n  SVM_CPUS: \"4\"\n  SVM_MEMORY: \"8192\"\n  SVM_DEFAULT_EXE: bash\n  SVM_SSH_AGENT: auto\n")
	s, err := Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Effective("default", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if e.CPUs != "4" {
		t.Errorf("CPUs = %q, want 4", e.CPUs)
	}

	s2, err := Load(path, []string{"SVM_CPUS=2"})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := s2.Effective("default", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if e2.CPUs != "2" {
		t.Errorf("CPUs = %q, want 2 (env override)", e2.CPUs)
	}
}

func TestProfileStrictOverride(t *testing.T) {
	yamlDoc := `
svm:
  SVM_DEFAULT_EXE: bash
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
  SVM_PROVISION_SCRIPTS: ["~/.config/svm/provision/default.sh"]
  MOUNTS: [[~/.agents, .agents, rw], [~/.claude, .claude, rw]]
  FORWARD_ENV_VARS: [A, B]
  PROFILES:
    - omp: {SVM_PROFILE_NAME: omp, SVM_DEFAULT_EXE: omp, MOUNTS: [[~/.claude, .claude, rw], [~/.omp, .omp, rw]], FORWARD_ENV_VARS: [A, C]}
    - pi: {SVM_PROFILE_NAME: pi, SVM_DEFAULT_EXE: pi, SVM_PROVISION_SCRIPTS: ["~/.pi.sh"]}
`
	path := writeConfig(t, yamlDoc)
	s, err := Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}

	e, err := s.Effective("omp", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if e.DefaultExe != "omp" {
		t.Errorf("DefaultExe = %q", e.DefaultExe)
	}
	// Lists strictly replace the defaults — no merge, no dedupe.
	if got := e.Mounts; len(got) != 2 || got[0].Host != "~/.claude" || got[1].Host != "~/.omp" {
		t.Errorf("Mounts = %v, want omp's two mounts exactly", e.Mounts)
	}
	if got := e.ForwardEnvVars; len(got) != 2 || got[0] != "A" || got[1] != "C" {
		t.Errorf("ForwardEnvVars = %v, want [A C]", got)
	}
	// omp does not set PROVISION_SCRIPTS → inherits default.
	if len(e.ProvisionScripts) != 1 || e.ProvisionScripts[0] != "/home/u/.config/svm/provision/default.sh" {
		t.Errorf("ProvisionScripts = %v (want inherited, expanded)", e.ProvisionScripts)
	}

	ep, err := s.Effective("pi", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	// pi sets PROVISION_SCRIPTS → it replaces the default list entirely.
	want := []string{"/home/u/.pi.sh"}
	if !slices.Equal(ep.ProvisionScripts, want) {
		t.Errorf("pi ProvisionScripts = %v (want strict replacement)", ep.ProvisionScripts)
	}
}

func TestDefaultProfileOverride(t *testing.T) {
	yamlDoc := `
svm:
  SVM_DEFAULT_EXE: bash
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
  PROFILES:
    - default: {SVM_PROFILE_NAME: default, SVM_DEFAULT_EXE: zsh}
`
	s, err := Load(writeConfig(t, yamlDoc), nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Effective("default", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if e.DefaultExe != "zsh" {
		t.Errorf("default profile DefaultExe = %q, want zsh (profile override)", e.DefaultExe)
	}
	// The default profile must also resolve without an explicit entry.
	plain := `
svm:
  SVM_DEFAULT_EXE: bash
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
`
	s2, err := Load(writeConfig(t, plain), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Effective("default", "/home/u"); err != nil {
		t.Errorf("default profile without entry: %v", err)
	}
}

func TestEmbeddedProfileProvisionScripts(t *testing.T) {
	d := Defaults()
	home := "/home/u"
	want := map[string][]string{
		"default": {home + "/.config/svm/provision/default.sh"},
		"omp":     {home + "/.config/svm/provision/default.sh", home + "/.config/svm/provision/omp.sh"},
		"pi":      {home + "/.config/svm/provision/default.sh", home + "/.config/svm/provision/pi.sh"},
		"oc":      {home + "/.config/svm/provision/default.sh", home + "/.config/svm/provision/oc.sh"},
		"maki":    {home + "/.config/svm/provision/default.sh", home + "/.config/svm/provision/maki.sh"},
	}
	for _, p := range []string{"default", "omp", "pi", "oc", "maki"} {
		e, err := d.Effective(p, home)
		if err != nil {
			t.Fatalf("Effective(%q): %v", p, err)
		}
		if !slices.Equal(e.ProvisionScripts, want[p]) {
			t.Errorf("%s ProvisionScripts = %v, want %v", p, e.ProvisionScripts, want[p])
		}
	}
}

func TestPathExpansionAndGuestFallback(t *testing.T) {
	t.Setenv("USER", "alice")
	yamlDoc := `
svm:
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
  SVM_GUEST_USER: "$USER"
  SVM_GUEST_HOME: "/home/$USER"
  SVM_LOG_DIR: "$HOME/.local/logs/svm"
`
	s, err := Load(writeConfig(t, yamlDoc), nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Effective("default", "/Users/alice")
	if err != nil {
		t.Fatal(err)
	}
	if e.GuestUser != "alice" || e.GuestHome != "/home/alice" {
		t.Errorf("guest = %s/%s, want alice//home/alice", e.GuestUser, e.GuestHome)
	}
	if e.LogDir != "/Users/alice/.local/logs/svm" {
		t.Errorf("LogDir = %q", e.LogDir)
	}
	if e.ImageDir != "/Users/alice/.local/share/svm/images" {
		t.Errorf("ImageDir = %q", e.ImageDir)
	}
}

func TestGuestUserFallsBackToDevWhenUserEmpty(t *testing.T) {
	t.Setenv("USER", "")
	s, err := Load(writeConfig(t, "svm:\n  SVM_CPUS: \"1\"\n  SVM_MEMORY: \"1\"\n  SVM_SSH_AGENT: auto\n  SVM_GUEST_USER: \"$USER\"\n  SVM_GUEST_HOME: \"/home/$USER\"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Effective("default", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if e.GuestUser != "dev" || e.GuestHome != "/home/dev" {
		t.Errorf("guest = %s/%s, want dev//home/dev", e.GuestUser, e.GuestHome)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"bad ssh agent", "svm:\n  SVM_CPUS: \"1\"\n  SVM_MEMORY: \"1\"\n  SVM_SSH_AGENT: nope\n", "SVM_SSH_AGENT"},
		{"bad cpu", "svm:\n  SVM_CPUS: \"0\"\n  SVM_MEMORY: \"1\"\n  SVM_SSH_AGENT: auto\n", "SVM_CPUS"},
		{"bad mount mode", "svm:\n  SVM_CPUS: \"1\"\n  SVM_MEMORY: \"1\"\n  SVM_SSH_AGENT: auto\n  MOUNTS: [[/a, /b, x]]\n", "mount mode"},
		{"profile name mismatch", "svm:\n  SVM_CPUS: \"1\"\n  SVM_MEMORY: \"1\"\n  SVM_SSH_AGENT: auto\n  PROFILES: [{omp: {SVM_PROFILE_NAME: pi}}]\n", "SVM_PROFILE_NAME"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, tc.yaml), nil); err == nil {
				t.Fatalf("expected error containing %q", tc.wantErr)
			} else if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestUnknownProfile(t *testing.T) {
	s, err := Load(writeConfig(t, "svm:\n  SVM_CPUS: \"1\"\n  SVM_MEMORY: \"1\"\n  SVM_SSH_AGENT: auto\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Effective("nope", "/home/u"); err == nil {
		t.Fatal("expected unknown profile error")
	}
}
