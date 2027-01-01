package machine

import (
	"fmt"
	"regexp"
	"strings"
)

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// SecretEnvArgs returns --secret-env NAME=NAME args for every forward var
// that is set (non-empty) on the host.
func SecretEnvArgs(forward []string, environ []string) []string {
	env := envMap(environ)
	var args []string
	for _, name := range forward {
		if !envNameRe.MatchString(name) {
			continue
		}
		if v, ok := env[name]; ok && v != "" {
			args = append(args, "--secret-env", name+"="+name)
		}
	}
	return args
}

// SSHAgentFlag maps the SVM_SSH_AGENT setting to the --ssh-agent create flag.
func SSHAgentFlag(agent, sshAuthSock string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "on":
		return []string{"--ssh-agent"}, nil
	case "auto", "1", "true", "yes":
		if sshAuthSock != "" {
			return []string{"--ssh-agent"}, nil
		}
		return nil, nil
	case "off", "0", "false", "no":
		return nil, nil
	default:
		return nil, fmt.Errorf("invalid SVM_SSH_AGENT: %s (use auto, on, or off)", agent)
	}
}

// GitEnvArgs returns `-e KEY=VALUE` pairs for the guest exec environment:
// TERM/COLORTERM plus the host git identity when known.
func GitEnvArgs(environ []string, gitName, gitEmail string) []string {
	env := envMap(environ)
	var args []string

	term := env["TERM"]
	if term == "" {
		term = "xterm-256color"
	}
	args = append(args, "-e", "TERM="+term)
	if ct := env["COLORTERM"]; ct != "" {
		args = append(args, "-e", "COLORTERM="+ct)
	}
	if gitName != "" {
		args = append(args, "-e", "GIT_AUTHOR_NAME="+gitName, "-e", "GIT_COMMITTER_NAME="+gitName)
	}
	if gitEmail != "" {
		args = append(args, "-e", "GIT_AUTHOR_EMAIL="+gitEmail, "-e", "GIT_COMMITTER_EMAIL="+gitEmail)
	}
	return args
}

func envValue(environ []string, key string) string {
	return envMap(environ)[key]
}

func envMap(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, kv := range environ {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	return out
}
