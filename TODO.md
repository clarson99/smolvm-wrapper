# svm Go rewrite — TODO

- [x] Mark legacy scripts/configs with DEPRECATED_FILE
- [x] `go mod init svm` + gopkg.in/yaml.v3 dependency
- [x] Create package tree (`internal/{config,smolvm,machine,buildimg,cli,embedded}`)
- [x] Config package: structs, YAML load, env precedence, profile merge, expansion, validation, embedded defaults
- [x] smolvm CommandRunner + CLI impl
- [x] Machine ops: list/state/label/managed/ensure/exec/stop/rm/disks/clean/reset/status
- [x] Naming, mount-spec, env-flag helpers
- [x] CLI dispatch + every command in PLAN.md help surface
- [x] shell-source, auto-complete, help, quickstart
- [x] First-launch bootstrap (config/provision/image/log dirs + config.yaml + default.sh)
- [x] Embedded assets (config.yaml with PLAN.md comments, default.sh, provision.sh parameterized)
- [x] `svm build` orchestration (per-profile images, pack reuse, atomic publish)
- [x] Taskfile.yaml (env-check, build, clean, test, run)
- [x] Unit tests: config, machine helpers, CLI dispatch/bounds, bootstrap, build
- [x] `go vet ./...` clean + `go test ./...` green
