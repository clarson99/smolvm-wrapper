package machine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"svm/internal/config"
	"svm/internal/testutil"
)

func TestEnsureNoDuplicateCwdMount(t *testing.T) {
	hostHome := t.TempDir()
	cwd := t.TempDir()
	imageDir := t.TempDir()

	eff := &config.Effective{
		Profile:         "default",
		DefaultExe:      "bash",
		ImageNamePrefix: "svm",
		ImageName:       "svm-default",
		MachinePrefix:   "svm",
		MountCwd:        true,
		CPUs:            "4",
		Memory:          "8192",
		NetFlags:        "--net",
		SSHAgent:        "auto",
		GuestUser:       "u",
		GuestHome:       "/home/u",
		BaseImage:       "debian:12",
		Mounts:          []config.Mount{{Host: filepath.Join(hostHome, "agents"), Guest: ".agents", Mode: "rw"}},
	}
	if err := os.WriteFile(filepath.Join(imageDir, "svm-default.smolmachine"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := testutil.NewFake()
	client := New(fake)

	if _, err := client.Ensure(context.Background(), eff, cwd, hostHome, imageDir, false, []string{"PATH=/usr/bin"}, quiet()); err != nil {
		t.Fatal(err)
	}

	create := fake.FindCall("machine", "create")
	if create == nil {
		t.Fatal("no machine create call")
	}
	count := func(mount string) int {
		n := 0
		for i := range len(create) - 1 {
			if create[i] == "-v" && create[i+1] == mount {
				n++
			}
		}
		return n
	}
	if got := count(cwd + ":" + cwd); got != 1 {
		t.Errorf("cwd mount specified %d times, want 1\nargs=%v", got, create)
	}
	agents := filepath.Join(hostHome, "agents") + ":/home/u/.agents"
	if got := count(agents); got != 1 {
		t.Errorf("agents mount specified %d times, want 1\nargs=%v", got, create)
	}
}
