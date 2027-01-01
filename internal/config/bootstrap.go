package config

import (
	"os"
	"path/filepath"

	"svm/internal/embedded"
)

// ImageDir returns the published-image directory: $SVM_IMAGE_DIR if set, else ~/.smolvms.
func ImageDir(home string, environ []string) string {
	if v := lookupEnv(environ)[EnvImageDir]; v != "" {
		return expandPath(v, home)
	}
	return filepath.Join(home, ".smolvms")
}

// LogDirFor returns the expanded SVM_LOG_DIR for a resolved config.
func LogDirFor(s *SVM, home string) string {
	return expandPath(s.LogDir, home)
}

// Bootstrap creates the config, provision, image, and log dirs and writes the
// canonical config.yaml + default.sh on first launch. Idempotent: a present
// config.yaml makes it a no-op.
func Bootstrap(home string, environ []string) error {
	cfgPath := ConfigPath(home)
	if _, err := os.Stat(cfgPath); err == nil {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(ProvisionDir(home), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(ImageDir(home, environ), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(expandPath("$HOME/.local/logs/svm", home), 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(cfgPath, embedded.ConfigYAML(), 0o644); err != nil {
		return err
	}
	defaultSH := filepath.Join(ProvisionDir(home), "default.sh")
	if _, err := os.Stat(defaultSH); err != nil {
		if err := os.WriteFile(defaultSH, embedded.DefaultSH(), 0o644); err != nil {
			return err
		}
	}
	return nil
}
