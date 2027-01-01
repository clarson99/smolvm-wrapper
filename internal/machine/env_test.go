package machine

import "testing"

func TestSecretEnvArgs(t *testing.T) {
	got := SecretEnvArgs([]string{"SET_VAR", "UNSET_VAR", "bad-name!", "VALID_1"}, []string{"SET_VAR=x", "VALID_1=y"})
	if len(got) != 4 {
		t.Fatalf("got %v", got)
	}
	if got[0] != "--secret-env" || got[1] != "SET_VAR=SET_VAR" {
		t.Errorf("got %v", got)
	}
	if got[2] != "--secret-env" || got[3] != "VALID_1=VALID_1" {
		t.Errorf("got %v", got)
	}
}

func TestSSHAgentFlag(t *testing.T) {
	cases := []struct {
		agent, sock string
		wantArgs    int
		wantErr     bool
	}{
		{"on", "", 1, false},
		{"auto", "", 0, false},
		{"auto", "/tmp/sock", 1, false},
		{"off", "/tmp/sock", 0, false},
		{"1", "/tmp/sock", 1, false},
		{"0", "/tmp/sock", 0, false},
		{"true", "/tmp/sock", 1, false},
		{"false", "/tmp/sock", 0, false},
		{"bogus", "", 0, true},
	}
	for _, tc := range cases {
		got, err := SSHAgentFlag(tc.agent, tc.sock)
		if tc.wantErr && err == nil {
			t.Errorf("agent %q: want error", tc.agent)
			continue
		}
		if !tc.wantErr && err != nil {
			t.Errorf("agent %q: %v", tc.agent, err)
			continue
		}
		if len(got) != tc.wantArgs {
			t.Errorf("agent %q sock %q: got %v, want %d args", tc.agent, tc.sock, got, tc.wantArgs)
		}
	}
}

func TestGitEnvArgs(t *testing.T) {
	got := GitEnvArgs([]string{"TERM=xterm", "COLORTERM=truecolor"}, "Alice", "a@x")
	wantContains := []string{"-e", "TERM=xterm", "-e", "COLORTERM=truecolor",
		"-e", "GIT_AUTHOR_NAME=Alice", "-e", "GIT_COMMITTER_NAME=Alice",
		"-e", "GIT_AUTHOR_EMAIL=a@x", "-e", "GIT_COMMITTER_EMAIL=a@x"}
	if len(got) != len(wantContains) {
		t.Fatalf("got %v", got)
	}
	for i := range wantContains {
		if got[i] != wantContains[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], wantContains[i])
		}
	}
}
