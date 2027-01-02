package buildimg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"svm/internal/config"
	"svm/internal/testutil"
)

func quiet() func(string, ...any) { return func(string, ...any) {} }

func configWithProfileScript(t *testing.T, doc string) (*config.SVM, string) {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, home
}

func TestBuildSingleProfile(t *testing.T) {
	home := t.TempDir()
	prov := filepath.Join(home, ".config", "svm", "provision", "default.sh")
	if err := os.MkdirAll(filepath.Dir(prov), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prov, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := testutil.NewFake()
	fake.PackSidecar = true

	if err := Build(context.Background(), fake, config.Defaults(), "default", home, nil, false, quiet()); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(home, ".local", "share", "svm", "images", "svm-default.smolmachine")
	if _, err := os.Stat(img); err != nil {
		t.Errorf("image not published: %v", err)
	}
	if fake.CountCalls("machine", "create") != 1 {
		t.Errorf("created %d build VMs, want 1", fake.CountCalls("machine", "create"))
	}
	if fake.FindCall("pack", "create") == nil {
		t.Error("no pack create call")
	}
	if fake.FindCall("machine", "cp") == nil {
		t.Error("no provision.sh copy")
	}
	foundMkdir := false
	for _, c := range fake.Calls {
		for i := range len(c) - 2 {
			if c[i] == "mkdir" && c[i+1] == "-p" {
				foundMkdir = true
			}
		}
	}
	if !foundMkdir {
		t.Error("no guest mount directory creation (mkdir -p) in build")
	}
}

func writeProvisionScripts(t *testing.T, home string) {
	t.Helper()
	dir := filepath.Join(home, ".config", "svm", "provision")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"default.sh", "omp.sh", "pi.sh", "oc.sh", "maki.sh"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuildNoArgBuildsDefaultOnly(t *testing.T) {
	home := t.TempDir()
	writeProvisionScripts(t, home)

	fake := testutil.NewFake()
	fake.PackSidecar = true

	if err := Build(context.Background(), fake, config.Defaults(), "", home, nil, false, quiet()); err != nil {
		t.Fatal(err)
	}
	// No argument builds only the default image.
	if fake.CountCalls("machine", "create") != 1 {
		t.Errorf("created %d build VMs, want 1", fake.CountCalls("machine", "create"))
	}
	img := filepath.Join(home, ".local", "share", "svm", "images", "svm-default.smolmachine")
	if _, err := os.Stat(img); err != nil {
		t.Errorf("default image not published: %v", err)
	}
	for _, p := range []string{"omp", "pi", "oc", "maki"} {
		other := filepath.Join(home, ".local", "share", "svm", "images", "svm-"+p+".smolmachine")
		if _, err := os.Stat(other); err == nil {
			t.Errorf("unexpected image for %s built: %s", p, other)
		}
	}
}

func TestBuildMissingProvisionScript(t *testing.T) {
	home := t.TempDir()
	doc := `svm:
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
  SVM_PROVISION_SCRIPTS: ["/nope/missing.sh"]
`
	cfg, home2 := configWithProfileScript(t, doc)
	_ = home
	fake := testutil.NewFake()
	fake.PackSidecar = true
	err := Build(context.Background(), fake, cfg, "default", home2, nil, false, quiet())
	if err == nil {
		t.Fatal("expected missing provision script error")
	}
}

func TestBuildMissingSidecar(t *testing.T) {
	home := t.TempDir()
	prov := filepath.Join(home, ".config", "svm", "provision", "default.sh")
	if err := os.MkdirAll(filepath.Dir(prov), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prov, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := testutil.NewFake() // PackSidecar false
	if err := Build(context.Background(), fake, config.Defaults(), "default", home, nil, false, quiet()); err == nil {
		t.Fatal("expected missing sidecar error")
	}
}
