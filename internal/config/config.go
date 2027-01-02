// Package config loads, validates, and resolves the single ~/.config/svm/config.yaml.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"svm/internal/embedded"

	"gopkg.in/yaml.v3"
)

const (
	// DefaultProfile is the profile used when none is named.
	DefaultProfile = "default"
	// EnvImageDir overrides the SVM_IMAGE_DIR published-image directory.
	EnvImageDir = "SVM_IMAGE_DIR"
	// EnvAllowHomeMount disables the refusal to mount a directory that contains $HOME.
	EnvAllowHomeMount = "SVM_ALLOW_HOME_MOUNT"
)

// SVM is the raw `svm:` block from config.yaml (file values, unexpanded).
type SVM struct {
	ProfileName      string    `yaml:"SVM_PROFILE_NAME"`
	DefaultExe       string    `yaml:"SVM_DEFAULT_EXE"`
	ProvisionScripts []string  `yaml:"SVM_PROVISION_SCRIPTS"`
	ImageNamePrefix  string    `yaml:"SVM_IMAGE_NAME_PREFIX"`
	MountCwd         string    `yaml:"SVM_MOUNT_CWD"`
	LogDir           string    `yaml:"SVM_LOG_DIR"`
	ImageDir         string    `yaml:"SVM_IMAGE_DIR"`
	MachinePrefix    string    `yaml:"SVM_MACHINE_PREFIX"`
	CPUs             string    `yaml:"SVM_CPUS"`
	Memory           string    `yaml:"SVM_MEMORY"`
	NetFlags         string    `yaml:"SVM_NET_FLAGS"`
	SSHAgent         string    `yaml:"SVM_SSH_AGENT"`
	ExtraFlags       string    `yaml:"SVM_EXTRA_FLAGS"`
	GuestUser        string    `yaml:"SVM_GUEST_USER"`
	GuestHome        string    `yaml:"SVM_GUEST_HOME"`
	BaseImage        string    `yaml:"SVM_BASE_IMAGE"`
	Mounts           []Mount   `yaml:"MOUNTS"`
	ForwardEnvVars   []string  `yaml:"FORWARD_ENV_VARS"`
	ProfileEntries   []Profile `yaml:"PROFILES"`

	environ []string
}

// Mount is one [host, guest, rw|ro] entry.
type Mount struct {
	Host  string
	Guest string
	Mode  string
}

// Profile is `- name: { ... }` in PROFILES.
type Profile struct {
	Name      string
	Overrides ProfileOverrides
}

// ProfileOverrides are the keys a named profile may override.
type ProfileOverrides struct {
	ProfileName      string   `yaml:"SVM_PROFILE_NAME"`
	DefaultExe       string   `yaml:"SVM_DEFAULT_EXE"`
	ProvisionScripts []string `yaml:"SVM_PROVISION_SCRIPTS"`
	ImageNamePrefix  string   `yaml:"SVM_IMAGE_NAME_PREFIX"`
	MountCwd         string   `yaml:"SVM_MOUNT_CWD"`
	LogDir           string   `yaml:"SVM_LOG_DIR"`
	MachinePrefix    string   `yaml:"SVM_MACHINE_PREFIX"`
	CPUs             string   `yaml:"SVM_CPUS"`
	Memory           string   `yaml:"SVM_MEMORY"`
	NetFlags         string   `yaml:"SVM_NET_FLAGS"`
	SSHAgent         string   `yaml:"SVM_SSH_AGENT"`
	ExtraFlags       string   `yaml:"SVM_EXTRA_FLAGS"`
	GuestUser        string   `yaml:"SVM_GUEST_USER"`
	GuestHome        string   `yaml:"SVM_GUEST_HOME"`
	BaseImage        string   `yaml:"SVM_BASE_IMAGE"`
	Mounts           []Mount  `yaml:"MOUNTS"`
	ForwardEnvVars   []string `yaml:"FORWARD_ENV_VARS"`
}

// Effective is the resolved per-profile view: defaults merged with the named
// profile, env overrides applied last, and scalar path fields expanded.
type Effective struct {
	Profile          string
	DefaultExe       string
	ProvisionScripts []string
	ImageNamePrefix  string
	ImageName        string
	MachinePrefix    string
	MountCwd         bool
	LogDir           string
	ImageDir         string
	CPUs             string
	Memory           string
	NetFlags         string
	SSHAgent         string
	ExtraFlags       string
	GuestUser        string
	GuestHome        string
	BaseImage        string
	Mounts           []Mount
	ForwardEnvVars   []string
}

// MarshalYAML encodes a Mount back to its [host, guest, mode] sequence form.
func (m Mount) MarshalYAML() (any, error) {
	return []string{m.Host, m.Guest, m.Mode}, nil
}

// UnmarshalYAML accepts [host, guest] or [host, guest, mode].
func (m *Mount) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.SequenceNode || (len(value.Content) != 2 && len(value.Content) != 3) {
		return fmt.Errorf("mount must be [host, guest] or [host, guest, rw|ro]")
	}
	m.Host = value.Content[0].Value
	m.Guest = value.Content[1].Value
	m.Mode = "rw"
	if len(value.Content) == 3 && value.Content[2].Value != "" {
		m.Mode = value.Content[2].Value
	}
	return nil
}

// UnmarshalYAML accepts `- name: { ... }` — a mapping with exactly one key.
func (p *Profile) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode || len(value.Content) != 2 {
		return fmt.Errorf("profile must be a single-key mapping: - name: { ... }")
	}
	p.Name = value.Content[0].Value
	return value.Content[1].Decode(&p.Overrides)
}

// fileConfig matches the on-disk shape: a top-level `svm:` block.
type fileConfig struct {
	SVM SVM `yaml:"svm"`
}

// Load parses and validates config.yaml, remembering environ for later
// resolution (env scalars win over file and profile values).
func Load(path string, environ []string) (*SVM, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f fileConfig
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	s := f.SVM
	applyBuiltins(&s)
	if err := s.validate(); err != nil {
		return nil, err
	}
	s.environ = environ
	return &s, nil
}

// Defaults returns the built-in defaults (embedded config.yaml), with no env
// or file applied.
func Defaults() *SVM {
	var f fileConfig
	if err := yaml.Unmarshal(embedded.ConfigYAML(), &f); err != nil {
		panic(fmt.Sprintf("embedded config.yaml invalid: %v", err))
	}
	return &f.SVM
}

// Profiles returns profile names: "default" first, then file order.
func (s *SVM) Profiles() []string {
	out := []string{DefaultProfile}
	for i := range s.ProfileEntries {
		if s.ProfileEntries[i].Name != "" && s.ProfileEntries[i].Name != DefaultProfile {
			out = append(out, s.ProfileEntries[i].Name)
		}
	}
	return out
}

// HasProfile reports whether name is a known profile (including default).
func (s *SVM) HasProfile(name string) bool {
	if name == DefaultProfile {
		return true
	}
	return s.profileIndex(name) >= 0
}

// Effective resolves the config for one profile.
func (s *SVM) Effective(profile, home string) (*Effective, error) {
	v := *s
	if profile != DefaultProfile {
		i := s.profileIndex(profile)
		if i < 0 {
			return nil, fmt.Errorf("unknown profile: %s", profile)
		}
		mergeProfile(&v, &s.ProfileEntries[i].Overrides)
	}
	applyEnv(&v, s.environ)

	e := &Effective{
		Profile:          profile,
		DefaultExe:       v.DefaultExe,
		ProvisionScripts: expandList(v.ProvisionScripts, home),
		ImageNamePrefix:  v.ImageNamePrefix,
		MachinePrefix:    v.MachinePrefix,
		LogDir:           expandPath(v.LogDir, home),
		ImageDir:         expandPath(v.ImageDir, home),
		CPUs:             v.CPUs,
		Memory:           v.Memory,
		NetFlags:         v.NetFlags,
		SSHAgent:         v.SSHAgent,
		ExtraFlags:       v.ExtraFlags,
		GuestUser:        expandPath(v.GuestUser, home),
		GuestHome:        expandPath(v.GuestHome, home),
		BaseImage:        v.BaseImage,
		Mounts:           append([]Mount(nil), v.Mounts...),
		ForwardEnvVars:   append([]string(nil), v.ForwardEnvVars...),
	}

	if e.GuestUser == "" {
		e.GuestUser = "dev"
	}
	if e.GuestHome == "" || strings.TrimSuffix(e.GuestHome, "/") == "/home" {
		e.GuestHome = "/home/" + e.GuestUser
	}

	mountCwd, err := parseBool(v.MountCwd)
	if err != nil {
		return nil, fmt.Errorf("invalid SVM_MOUNT_CWD %q: %w", v.MountCwd, err)
	}
	e.MountCwd = mountCwd

	if err := validateEffective(e); err != nil {
		return nil, err
	}
	e.ImageName = e.ImageNamePrefix + "-" + profile
	return e, nil
}

func (s *SVM) profileIndex(name string) int {
	for i := range s.ProfileEntries {
		if s.ProfileEntries[i].Name == name {
			return i
		}
	}
	return -1
}

func mergeProfile(v *SVM, o *ProfileOverrides) {
	setIfNotEmpty(&v.DefaultExe, o.DefaultExe)
	v.ProvisionScripts = mergeStrings(v.ProvisionScripts, o.ProvisionScripts)
	setIfNotEmpty(&v.ImageNamePrefix, o.ImageNamePrefix)
	setIfNotEmpty(&v.MountCwd, o.MountCwd)
	setIfNotEmpty(&v.LogDir, o.LogDir)
	setIfNotEmpty(&v.MachinePrefix, o.MachinePrefix)
	setIfNotEmpty(&v.CPUs, o.CPUs)
	setIfNotEmpty(&v.Memory, o.Memory)
	setIfNotEmpty(&v.NetFlags, o.NetFlags)
	setIfNotEmpty(&v.SSHAgent, o.SSHAgent)
	setIfNotEmpty(&v.ExtraFlags, o.ExtraFlags)
	setIfNotEmpty(&v.GuestUser, o.GuestUser)
	setIfNotEmpty(&v.GuestHome, o.GuestHome)
	setIfNotEmpty(&v.BaseImage, o.BaseImage)
	v.Mounts = mergeMounts(v.Mounts, o.Mounts)
	v.ForwardEnvVars = mergeStrings(v.ForwardEnvVars, o.ForwardEnvVars)
}

func setIfNotEmpty(dst *string, src string) {
	if src != "" {
		*dst = src
	}
}

func mergeMounts(base, extra []Mount) []Mount {
	out := append([]Mount(nil), base...)
	for _, m := range extra {
		replaced := false
		for i := range out {
			if out[i].Host == m.Host && out[i].Guest == m.Guest {
				out[i] = m
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, m)
		}
	}
	return out
}

func mergeStrings(base, extra []string) []string {
	out := append([]string(nil), base...)
	for _, s := range extra {
		found := false
		for _, x := range out {
			if x == s {
				found = true
				break
			}
		}
		if !found {
			out = append(out, s)
		}
	}
	return out
}

// Env keys that may override scalar config file values.
var envScalars = []string{
	"SVM_DEFAULT_EXE",
	"SVM_IMAGE_NAME_PREFIX",
	"SVM_MOUNT_CWD",
	"SVM_LOG_DIR",
	"SVM_IMAGE_DIR",
	"SVM_MACHINE_PREFIX",
	"SVM_CPUS",
	"SVM_MEMORY",
	"SVM_NET_FLAGS",
	"SVM_SSH_AGENT",
	"SVM_EXTRA_FLAGS",
	"SVM_GUEST_USER",
	"SVM_GUEST_HOME",
	"SVM_BASE_IMAGE",
}

func applyEnv(s *SVM, environ []string) {
	env := lookupEnv(environ)
	for _, key := range envScalars {
		if val, ok := env[key]; ok && val != "" {
			setScalar(s, key, val)
		}
	}
}

func setScalar(s *SVM, key, val string) {
	switch key {
	case "SVM_DEFAULT_EXE":
		s.DefaultExe = val
	case "SVM_IMAGE_NAME_PREFIX":
		s.ImageNamePrefix = val
	case "SVM_MOUNT_CWD":
		s.MountCwd = val
	case "SVM_LOG_DIR":
		s.LogDir = val
	case "SVM_IMAGE_DIR":
		s.ImageDir = val
	case "SVM_MACHINE_PREFIX":
		s.MachinePrefix = val
	case "SVM_CPUS":
		s.CPUs = val
	case "SVM_MEMORY":
		s.Memory = val
	case "SVM_NET_FLAGS":
		s.NetFlags = val
	case "SVM_SSH_AGENT":
		s.SSHAgent = val
	case "SVM_EXTRA_FLAGS":
		s.ExtraFlags = val
	case "SVM_GUEST_USER":
		s.GuestUser = val
	case "SVM_GUEST_HOME":
		s.GuestHome = val
	case "SVM_BASE_IMAGE":
		s.BaseImage = val
	}
}

func lookupEnv(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, kv := range environ {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	return out
}

// applyBuiltins fills empty scalar fields from the embedded defaults, so a
// hand-written config may omit any scalar key.
func applyBuiltins(s *SVM) {
	d := Defaults()
	setFirstEmpty(&s.DefaultExe, d.DefaultExe)
	setFirstEmpty(&s.ImageNamePrefix, d.ImageNamePrefix)
	setFirstEmpty(&s.MountCwd, d.MountCwd)
	setFirstEmpty(&s.LogDir, d.LogDir)
	setFirstEmpty(&s.ImageDir, d.ImageDir)
	setFirstEmpty(&s.MachinePrefix, d.MachinePrefix)
	setFirstEmpty(&s.CPUs, d.CPUs)
	setFirstEmpty(&s.Memory, d.Memory)
	setFirstEmpty(&s.NetFlags, d.NetFlags)
	setFirstEmpty(&s.SSHAgent, d.SSHAgent)
	setFirstEmpty(&s.GuestUser, d.GuestUser)
	setFirstEmpty(&s.GuestHome, d.GuestHome)
	setFirstEmpty(&s.BaseImage, d.BaseImage)
}

func setFirstEmpty(dst *string, src string) {
	if *dst == "" {
		*dst = src
	}
}

func (s *SVM) validate() error {
	if s.ProfileName != "" && s.ProfileName != DefaultProfile {
		return fmt.Errorf("svm.SVM_PROFILE_NAME must be %q (got %q)", DefaultProfile, s.ProfileName)
	}
	for i := range s.ProfileEntries {
		p := &s.ProfileEntries[i]
		if p.Name == "" {
			return fmt.Errorf("PROFILES[%d] has no name", i)
		}
		if p.Overrides.ProfileName != "" && p.Overrides.ProfileName != p.Name {
			return fmt.Errorf("profile %q has SVM_PROFILE_NAME %q", p.Name, p.Overrides.ProfileName)
		}
		for _, m := range p.Overrides.Mounts {
			if err := validateMount(m); err != nil {
				return fmt.Errorf("profile %q: %w", p.Name, err)
			}
		}
	}
	for _, m := range s.Mounts {
		if err := validateMount(m); err != nil {
			return err
		}
	}
	if err := validateFileScalars(s); err != nil {
		return err
	}
	return nil
}

func validateMount(m Mount) error {
	if m.Host == "" || m.Guest == "" {
		return fmt.Errorf("mount must have host and guest paths: %v", m)
	}
	if m.Mode != "rw" && m.Mode != "ro" {
		return fmt.Errorf("invalid mount mode %q (want rw or ro)", m.Mode)
	}
	return nil
}

func validateFileScalars(s *SVM) error {
	if !validSSHAgent(s.SSHAgent) {
		return fmt.Errorf("invalid SVM_SSH_AGENT: %s (use auto, on, or off)", s.SSHAgent)
	}
	if !validPositiveInt(s.CPUs) {
		return fmt.Errorf("invalid SVM_CPUS: %q (must be a positive integer)", s.CPUs)
	}
	if !validPositiveInt(s.Memory) {
		return fmt.Errorf("invalid SVM_MEMORY: %q (must be a positive integer)", s.Memory)
	}
	if _, err := parseBool(s.MountCwd); err != nil {
		return fmt.Errorf("invalid SVM_MOUNT_CWD %q: %w", s.MountCwd, err)
	}
	return nil
}

func validateEffective(e *Effective) error {
	if !validSSHAgent(e.SSHAgent) {
		return fmt.Errorf("invalid SVM_SSH_AGENT: %s (use auto, on, or off)", e.SSHAgent)
	}
	if !validPositiveInt(e.CPUs) {
		return fmt.Errorf("invalid SVM_CPUS: %q (must be a positive integer)", e.CPUs)
	}
	if !validPositiveInt(e.Memory) {
		return fmt.Errorf("invalid SVM_MEMORY: %q (must be a positive integer)", e.Memory)
	}
	return nil
}

func validSSHAgent(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "auto", "on", "off":
		return true
	}
	return false
}

func validPositiveInt(v string) bool {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	return err == nil && n > 0
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	}
	return false, fmt.Errorf("must be true/false")
}

func expandList(paths []string, home string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = expandPath(p, home)
	}
	return out
}

// expandPath resolves a leading `~` to home and expands $HOME/$USER (and any
// other env var via the process environment).
func expandPath(s, home string) string {
	if s == "" {
		return s
	}
	if s == "~" {
		return home
	}
	if strings.HasPrefix(s, "~/") {
		s = filepath.Join(home, s[2:])
	}
	return os.Expand(s, func(k string) string {
		if k == "HOME" {
			return home
		}
		return os.Getenv(k)
	})
}

// ConfigPath is ~/.config/svm/config.yaml.
func ConfigPath(home string) string {
	return filepath.Join(home, ".config", "svm", "config.yaml")
}

// ProvisionDir is ~/.config/svm/provision.
func ProvisionDir(home string) string {
	return filepath.Join(home, ".config", "svm", "provision")
}
