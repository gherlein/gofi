# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased

### Changed
- `gofi install-skill` follows the Skill Self-Installation Specification v0.7 and the
  Skills Directory Specification v0.4: the default store is now `~/skills` (was
  `$XDG_DATA_HOME/skills`, usually `~/.local/share/skills`, which `sm` still reads).
  `SM_DEFAULT_STORE_DIR` still takes precedence.

### Added
- `gofi install-skill --dir DIR` installs the skill into `DIR` for one run, ahead of
  `SM_DEFAULT_STORE_DIR`. `~` expands, a relative path is taken from the current
  directory, and an empty value is a usage error (exit 2).

## [0.3.0] - 2026-12-04

### Added
- `gofi --version` (and `-v`) prints the bare release version, `X.Y.Z`. The version
  lives in `version/VERSION` and is embedded in the binary, so release builds,
  `make build`, and `go install …@vX.Y.Z` all report the same value.
- `.deb` packages for Linux amd64 and arm64 on every release, installing `gofi` into
  `/usr/bin`. The README gives the one-step `apt install` lines and how to build the
  package yourself with `make deb`.
- `gofi install-skill` honors `SM_DEFAULT_STORE_DIR` (Skill Self-Installation
  Specification v0.6): when it is set, the skill installs there instead of under
  `XDG_DATA_HOME`, with a leading `~/` expanded. An empty or relative value is an
  error (exit 1) naming the variable, with no fallback.
- Makefile `deps` target, which installs golangci-lint if missing; `make lint` runs
  it first. `prereqs`, `snapshot`, `deb`, and `release` targets wrap GoReleaser,
  pinned to v2.18.3.

### Fixed
- Known-client records (`users`) whose `dev_id_override` the controller returns as a
  string no longer fail to decode. The mock server now returns that field as a
  string, as a UDM Pro does, so the mismatch can't come back unnoticed.

## [0.2.0] - 2026-10-21

### Changed
- **BREAKING:** The module path changed from `github.com/unifi-go/gofi` to
  `github.com/gherlein/gofi`, matching the repository it actually lives at (the old
  path resolved nowhere). Every import must be updated; there is no compatibility
  shim or redirect.
- **BREAKING:** `gofips`, `gofimac`, `gofinet`, `gofidns`, and `gofiuser` are removed.
  One binary, `gofi`, replaces all five. See README's "Migrating from the old tools"
  for the command mapping.

### Added
- Released via GoReleaser to GitHub Releases and the `gherlein/homebrew-tap` Homebrew
  tap. See the README for `brew install gofi` and `go install` instructions.
- `gofi config` — a TOML config file with named targets, supporting both local
  (username/password) and connector (API key) authentication modes.
- `gofi ips clear`, `gofi network show`, `gofi clients vendor` — new commands with no
  predecessor in the old tools.
- `gofi profile export`/`import` — captures and applies a site's networks, WLANs, and
  fixed IPs as one JSON file.
- `gofi install-skill` — installs the agent skill embedded in the binary
  (`skill/gofi-cli/`) into `$XDG_DATA_HOME/skills/`, per the Skill Self-Installation
  Specification v0.4. `-f`/`--force` replaces a differing copy; exit 3 when it refuses.
- `gofi print-skill` — writes the same embedded skill's `SKILL.md` to stdout, byte for
  byte, with no filesystem change.

### Fixed
- `gofi ips rm --force` and `gofi ips clear` no longer delete user records. Both
  issued `DELETE /rest/user/<id>`, which a UDM answers with 404, after already
  removing the DNS record; they now release the fixed IP and keep the record
  (C-IPS-009). `ips rm --force` now does what its help says: it releases every
  reservation an ambiguous `--name`/`--ip` matches.
- `gofi ips add` conflicts and ambiguous `gofi ips rm` identifiers exit 3
  (refused), not 1 (C-IPS-004, C-IPS-006, C-GLOBAL-012). `ips rm --name` no
  longer silently picks the first of several matches.
- The mock server answers `DELETE /rest/user/<id>` with 404 like a UDM, so code
  depending on it fails in tests instead of only on hardware.
