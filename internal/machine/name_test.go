package machine

import (
	"strings"
	"testing"
)

func TestMachineNameDeterministicAndSanitized(t *testing.T) {
	a := MachineName("svm", "default", "/projects/My-App")
	b := MachineName("svm", "default", "/projects/My-App")
	if a != b {
		t.Fatalf("not deterministic: %q vs %q", a, b)
	}
	if !strings.HasPrefix(a, "svm-default-my-app-") {
		t.Errorf("name = %q, want prefix svm-default-my-app-", a)
	}
	parts := strings.Split(a, "-")
	if hash := parts[len(parts)-1]; len(hash) != 8 {
		t.Errorf("hash = %q, want 8 hex chars", hash)
	}
}

func TestMachineNameIncludesProfile(t *testing.T) {
	a := MachineName("svm", "default", "/p")
	b := MachineName("svm", "omp", "/p")
	if a == b {
		t.Errorf("profile must differentiate names: %q", a)
	}
	if !strings.Contains(b, "-omp-") {
		t.Errorf("name = %q, want -omp-", b)
	}
}

func TestMachineNameFallbackRoot(t *testing.T) {
	if got := MachineName("svm", "default", "///"); !strings.Contains(got, "-root-") {
		t.Errorf("name = %q, want -root- fallback", got)
	}
}

func TestMachineNameTruncatesBase(t *testing.T) {
	long := strings.Repeat("a", 30)
	got := MachineName("svm", "default", "/"+long)
	parts := strings.Split(got, "-")
	// parts: svm default <base> <hash>
	if len(parts) != 4 || len(parts[2]) != 20 {
		t.Errorf("name = %q, want base truncated to 20", got)
	}
}

func TestImageNameAndPath(t *testing.T) {
	if got := ImageName("svm", "omp"); got != "svm-omp" {
		t.Errorf("ImageName = %q", got)
	}
	if got := ImagePath("/d", "svm-omp"); got != "/d/svm-omp.smolmachine" {
		t.Errorf("ImagePath = %q", got)
	}
}

func TestMountsJoinAndHash(t *testing.T) {
	if got := MountsJoin([]string{"a:b", "c:d"}); got != "a:b;c:d" {
		t.Errorf("MountsJoin = %q", got)
	}
	a := MountsHash([]string{"b:b", "a:a"})
	b := MountsHash([]string{"a:a", "b:b"})
	if a != b {
		t.Errorf("hash must be order-independent: %q vs %q", a, b)
	}
	if len(a) != 16 {
		t.Errorf("hash length = %d, want 16", len(a))
	}
	c := MountsHash([]string{"a:a"})
	if a == c {
		t.Errorf("different spec lists must hash differently")
	}
}
