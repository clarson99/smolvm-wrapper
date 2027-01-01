package machine

import (
	"os"
	"path/filepath"
	"testing"

	"svm/internal/config"
)

func quiet() func(string, ...any) { return func(string, ...any) {} }

func TestBuildMountSpecs(t *testing.T) {
	hostHome := t.TempDir()
	cwd := t.TempDir()
	guestHome := "/home/dev"

	mounts := []config.Mount{
		{Host: "~/.agents", Guest: ".agents", Mode: "rw"},
		{Host: "~/.absent-ro", Guest: ".absent-ro", Mode: "ro"},
	}

	specs := BuildMountSpecs(mounts, cwd, true, hostHome, guestHome, quiet())
	if len(specs) != 2 {
		t.Fatalf("specs = %v, want cwd + 1 (ro absent skipped)", specs)
	}
	if specs[0] != cwd+":"+cwd {
		t.Errorf("specs[0] = %q, want cwd:cwd", specs[0])
	}
	wantHost := filepath.Join(hostHome, ".agents")
	want := wantHost + ":" + filepath.Join(guestHome, ".agents")
	if specs[1] != want {
		t.Errorf("specs[1] = %q, want %q", specs[1], want)
	}
	if _, err := os.Stat(wantHost); err != nil {
		t.Errorf("rw mount dir should have been created: %v", err)
	}
}

func TestBuildMountSpecsSkipsCwdAndRespectsMountCwd(t *testing.T) {
	hostHome := t.TempDir()
	cwd := t.TempDir()
	mounts := []config.Mount{{Host: cwd, Guest: ".", Mode: "rw"}}

	specs := BuildMountSpecs(mounts, cwd, true, hostHome, "/home/dev", quiet())
	if len(specs) != 1 { // only cwd:cwd; the cwd-host mount is skipped
		t.Fatalf("specs = %v", specs)
	}

	specs = BuildMountSpecs(mounts, cwd, false, hostHome, "/home/dev", quiet())
	if len(specs) != 0 {
		t.Fatalf("specs = %v, want empty when mountCwd=false", specs)
	}
}

func TestBuildMountSpecsRoMode(t *testing.T) {
	hostHome := t.TempDir()
	guestHome := "/home/dev"
	present := filepath.Join(hostHome, "ro-dir")
	if err := os.MkdirAll(present, 0o755); err != nil {
		t.Fatal(err)
	}

	specs := BuildMountSpecs(
		[]config.Mount{{Host: "~/" + filepath.Base(present), Guest: ".ro", Mode: "ro"}},
		t.TempDir(), false, hostHome, guestHome, quiet())
	if len(specs) != 1 || specs[0] != present+":"+filepath.Join(guestHome, ".ro")+":ro" {
		t.Errorf("specs = %v", specs)
	}
}
