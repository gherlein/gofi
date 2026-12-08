package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gherlein/gofi/skill"
	"github.com/gherlein/gofi/utilities/internal/ips"
	"github.com/gherlein/gofi/version"
)

// C-GLOBAL-013: --version prints exactly the embedded X.Y.Z, and a malformed
// config cannot block it.
func TestVersion_printsBareVersionDespiteBrokenConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(configPath, []byte("this is [not toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOFI_CONFIG", configPath)

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"--version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("--version: %v", err)
	}
	if got, want := out.String(), version.Version+"\n"; got != want {
		t.Errorf("--version printed %q, want %q", got, want)
	}
}

func TestConfigInit_writesStarterFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOFI_CONFIG", filepath.Join(dir, "config.toml"))

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"config", "init"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config init: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "config.toml")); err != nil {
		t.Errorf("expected config.toml to exist: %v", err)
	}
}

func TestConfigInit_refusesToOverwriteWithoutForce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	t.Setenv("GOFI_CONFIG", path)
	if err := os.WriteFile(path, []byte("default = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"config", "init"})
	if err := root.Execute(); err == nil {
		t.Fatal("config init: error = nil, want a refusal for an existing file")
	}
}

func TestConfigTargets_listsConfiguredNames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	t.Setenv("GOFI_CONFIG", path)
	if err := os.WriteFile(path, []byte("[targets.home]\nhost = \"192.168.1.1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"config", "targets"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config targets: %v", err)
	}
}

func TestIPsRm_requiresExactlyOneIdentifier(t *testing.T) {
	cmd := newIPsCommand()
	cmd.SetArgs([]string{"rm"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("ips rm with no identifier: error = nil, want a usage error")
	}
}

func TestIPsClear_refusesWithoutForce(t *testing.T) {
	cmd := newIPsCommand()
	cmd.SetArgs([]string{"clear"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("ips clear without --force: error = nil, want a refusal")
	}
	if !errors.Is(err, errUsage) && !errors.Is(err, errRefused) {
		t.Errorf("ips clear without --force: error = %v, want errUsage or errRefused", err)
	}
}

func TestIPsAdd_rejectsFlagsAndPositionalTogether(t *testing.T) {
	cmd := newIPsCommand()
	cmd.SetArgs([]string{"add", "--name", "x", "--mac", "aa:bb:cc:dd:ee:ff", "--ip", "10.0.0.1",
		"host x { hardware ethernet aa:bb:cc:dd:ee:ff; fixed-address 10.0.0.1; }"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("ips add with both flags and a positional declaration: error = nil, want a usage error")
	}
}

func TestDNSRm_requiresExactlyOneIdentifier(t *testing.T) {
	cmd := newDNSCommand()
	cmd.SetArgs([]string{"rm"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("dns rm with no identifier: error = nil, want a usage error")
	}
}

func TestUsersRm_requiresExactlyOneIdentifier(t *testing.T) {
	cmd := newUsersCommand()
	cmd.SetArgs([]string{"rm"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("users rm with no identifier: error = nil, want a usage error")
	}
}

func TestClientsList_rejectsWifiAndWiredTogether(t *testing.T) {
	cmd := newClientsCommand()
	cmd.SetArgs([]string{"list", "--wifi", "--wired"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("clients list --wifi --wired: error = nil, want a usage error")
	}
}

func TestClientsVendor_worksWithoutAControllerSession(t *testing.T) {
	seedOUIFixture(t)

	var out bytes.Buffer
	cmd := newClientsCommand()
	cmd.SetOut(&out)
	// No --host, --target, or credentials given: this must not attempt to
	// connect (I-CLIENTS-001).
	cmd.SetArgs([]string{"vendor", "b4:0e:cf:2a:85:6f"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("clients vendor: %v (should need no controller connection)", err)
	}
	// Also proves the seeded fixture is what answered, rather than the test
	// silently falling through to a downloaded registry.
	if !strings.Contains(out.String(), "Texas Instruments") {
		t.Errorf("clients vendor output = %q, want the manufacturer from the seeded OUI fixture", out.String())
	}
}

// seedOUIFixture points XDG_DATA_HOME at a temp dir holding a hand-written,
// freshly-modified oui.txt in the IEEE "(hex)" line format. Without it,
// LoadOUIDatabase would find no cache and download the real registry from
// standards-oui.ieee.org, making `go test ./...` fail offline and crawl on a
// cold CI run.
func seedOUIFixture(t *testing.T) {
	t.Helper()

	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	dir := filepath.Join(dataHome, "gofi")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := "OUI/MA-L                                                    Organization\n" +
		"company_id                                                  Organization\n" +
		"                                                            Address\n\n" +
		"B4-0E-CF     (hex)\t\tTexas Instruments\n" +
		"B40ECF     (base 16)\t\tTexas Instruments\n" +
		"\t\t\t\t12500 TI Blvd\n" +
		"\t\t\t\tDallas TX 75243\n" +
		"\t\t\t\tUS\n\n" +
		"00-1A-2B     (hex)\t\tAyecom Technology Co., Ltd.\n" +
		"001A2B     (base 16)\t\tAyecom Technology Co., Ltd.\n"
	if err := os.WriteFile(filepath.Join(dir, "oui.txt"), []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProfileImport_rejectsMalformedJSON(t *testing.T) {
	cmd := newProfileCommand()
	cmd.SetIn(strings.NewReader(`not json`))
	cmd.SetArgs([]string{"import", "--dry-run"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("profile import with malformed JSON: error = nil, want a usage error")
	}
	if !errors.Is(err, errUsage) {
		t.Errorf("profile import with malformed JSON: error = %v, want errUsage", err)
	}
}

// TestProfileImport_readsFromStdinWithNoArgs exercises the same wiring as
// the brief's suggested test (well-formed JSON on stdin, no positional
// file), but clears every credential env var first. This sandbox happens to
// carry real UNIFI_API_KEY/UNIFI_CONSOLE_ID values, and connect() honors
// them unconditionally (C-GLOBAL-006..010) -- without clearing them, this
// test would make a live network call to api.ui.com with real credentials.
// With credentials cleared, ReadProfile/JSON-decode wiring is still
// exercised (a usage error would surface first if it weren't), and connect()
// fails deterministically before any network I/O.
func TestProfileImport_readsFromStdinWithNoArgs(t *testing.T) {
	for _, k := range []string{"UNIFI_API_KEY", "UNIFI_CONSOLE_ID", "UNIFI_USERNAME", "UNIFI_PASSWORD", "UNIFI_CONTROLLER_IP"} {
		t.Setenv(k, "")
	}
	t.Setenv("GOFI_CONFIG", filepath.Join(t.TempDir(), "config.toml"))

	cmd := newProfileCommand()
	cmd.SetIn(strings.NewReader(`{"site":"default"}`))
	cmd.SetArgs([]string{"import", "--dry-run"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("profile import: error = nil, want a connection error (no credentials in test env)")
	}
	if errors.Is(err, errUsage) {
		t.Errorf("profile import: error = %v, want a connection failure, not a usage error (JSON parsed fine)", err)
	}
}

// TestProfileImport_dnsDomainFlagIsAccepted mirrors
// TestProfileImport_readsFromStdinWithNoArgs: credentials are cleared so
// connect() fails deterministically before any network I/O, which is enough
// to prove --dns-domain parses as a flag (a usage error would surface first
// otherwise) and reaches the point of connecting, without depending on
// whatever real credentials this sandbox happens to carry.
func TestProfileImport_dnsDomainFlagIsAccepted(t *testing.T) {
	for _, k := range []string{"UNIFI_API_KEY", "UNIFI_CONSOLE_ID", "UNIFI_USERNAME", "UNIFI_PASSWORD", "UNIFI_CONTROLLER_IP"} {
		t.Setenv(k, "")
	}
	t.Setenv("GOFI_CONFIG", filepath.Join(t.TempDir(), "config.toml"))

	cmd := newProfileCommand()
	cmd.SetIn(strings.NewReader(`{"site":"default"}`))
	cmd.SetArgs([]string{"import", "--dry-run", "--dns-domain", "bench.test"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("profile import --dns-domain: error = nil, want a connection error (no credentials in test env)")
	}
	if errors.Is(err, errUsage) {
		t.Errorf("profile import --dns-domain: error = %v, want a connection failure, not a usage error (flag should be accepted)", err)
	}
}

// TestExitCodes_cobraGeneratedUsageErrors covers the invocations whose errors
// come from cobra itself rather than from a hand-written check: an unknown
// command, an unknown flag, and positional-arg validators across several
// areas. Each must exit 2 under C-GLOBAL-012, not cobra's default 1.
func TestExitCodes_cobraGeneratedUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"unknown area", []string{"badarea"}},
		{"unknown subcommand of an area", []string{"network", "bogus"}},
		{"unknown flag", []string{"network", "list", "--bogus"}},
		{"flag missing its value", []string{"network", "list", "--output"}},
		{"too many args (MaximumNArgs)", []string{"network", "show", "a", "b"}},
		{"too few args (ExactArgs)", []string{"clients", "vendor"}},
		{"args on a NoArgs command", []string{"config", "targets", "extra"}},
		{"too many args on ips import", []string{"ips", "import", "a", "b"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFI_CONFIG", filepath.Join(t.TempDir(), "config.toml"))

			root := newRootCommand()
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs(tc.args)

			err := root.Execute()
			if err == nil {
				t.Fatalf("gofi %v: error = nil, want a usage error", tc.args)
			}
			if got := codeFor(err); got != exitUsage {
				t.Errorf("gofi %v: exit code = %d (%v), want %d", tc.args, got, err, exitUsage)
			}
		})
	}
}

// TestSecureAgainstConnectorTarget_exitsUsage is the end-to-end half of
// C-GLOBAL-007: conn returns a sentinel, connect() classifies it, codeFor maps
// it to 2.
func TestSecureAgainstConnectorTarget_exitsUsage(t *testing.T) {
	t.Setenv("GOFI_CONFIG", filepath.Join(t.TempDir(), "config.toml"))
	t.Setenv("UNIFI_API_KEY", "k123")
	t.Setenv("UNIFI_CONSOLE_ID", "console-abc")

	root := newRootCommand()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"network", "list", "--secure"})

	err := root.Execute()
	if err == nil {
		t.Fatal("gofi --secure network list against a connector target: error = nil, want a usage error")
	}
	if got := codeFor(err); got != exitUsage {
		t.Errorf("exit code = %d (%v), want %d", got, err, exitUsage)
	}
	if !strings.Contains(err.Error(), "--secure") {
		t.Errorf("error = %v, want it to name --secure", err)
	}
	if strings.Contains(err.Error(), "--insecure") {
		t.Errorf("error = %v, names --insecure, a flag gofi does not have", err)
	}
}

func TestNetworkShow_requiresOneArg(t *testing.T) {
	cmd := newNetworkCommand()
	cmd.SetArgs([]string{"show"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("network show with no name: error = nil, want a usage error")
	}
}

// C-IPS-004/C-IPS-006 under C-GLOBAL-012: an ips add conflict and an
// ambiguous ips rm identifier are guard refusals (exit 3); any other ips
// error stays exit 1.
func TestRefuseGuards_mapsIPsGuardsToExitRefused(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"conflict", fmt.Errorf("%w: IP taken", ips.ErrConflict), exitRefused},
		{"ambiguous", fmt.Errorf("%w: two matches", ips.ErrAmbiguous), exitRefused},
		{"other", errors.New("no user found with MAC aa:bb:cc:dd:ee:ff"), exitError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := codeFor(refuseGuards(tc.err)); got != tc.want {
				t.Errorf("codeFor(refuseGuards(%v)) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
	if refuseGuards(nil) != nil {
		t.Error("refuseGuards(nil) != nil")
	}
}

// B-SKILL-004, C-SKILL-004: install-skill runs from the root command without
// loading config.toml, so a malformed config and missing credentials don't
// block it.
func TestInstallSkill_ignoresBrokenConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("default = \n[targets\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOFI_CONFIG", cfg)
	isolateSkillStore(t, dir)
	t.Setenv("UNIFI_API_KEY", "")

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"install-skill"})
	if err := root.Execute(); err != nil {
		t.Fatalf("install-skill with a broken config: %v", err)
	}
	if !strings.Contains(out.String(), "installed skill gofi-cli") {
		t.Errorf("stdout = %q, want an installed confirmation", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "gofi-cli", "SKILL.md")); err != nil {
		t.Errorf("skill not installed: %v", err)
	}
}

// isolateSkillStore points HOME and XDG_DATA_HOME into dir and unsets
// SM_DEFAULT_STORE_DIR, so the default store is dir/skills and a developer's
// real store is never touched.
func isolateSkillStore(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("SM_DEFAULT_STORE_DIR", "")
	if err := os.Unsetenv("SM_DEFAULT_STORE_DIR"); err != nil {
		t.Fatal(err)
	}
}

// B-SKILL-009: with no --dir and no SM_DEFAULT_STORE_DIR the skill goes to
// ~/skills, never to the legacy $XDG_DATA_HOME/skills.
func TestInstallSkill_defaultStoreIsHomeSkills(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOFI_CONFIG", filepath.Join(dir, "none.toml"))
	isolateSkillStore(t, dir)

	root := newRootCommand()
	root.SetOut(&bytes.Buffer{})
	root.SetArgs([]string{"install-skill"})
	if err := root.Execute(); err != nil {
		t.Fatalf("install-skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "gofi-cli", "SKILL.md")); err != nil {
		t.Errorf("skill not in ~/skills: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("install-skill wrote to the legacy $XDG_DATA_HOME/skills")
	}
}

// B-SKILL-010, C-SKILL-011: --dir beats SM_DEFAULT_STORE_DIR, expands ~, takes
// a relative path from the cwd, and an empty value is a usage error.
func TestInstallSkill_dir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOFI_CONFIG", filepath.Join(dir, "none.toml"))
	isolateSkillStore(t, dir)
	envStore := filepath.Join(dir, "env-store")
	t.Setenv("SM_DEFAULT_STORE_DIR", envStore)

	run := func(args ...string) error {
		root := newRootCommand()
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})
		root.SetArgs(append([]string{"install-skill"}, args...))
		return root.Execute()
	}

	if err := run("--dir", "~/tilde"); err != nil {
		t.Fatalf("--dir ~/tilde: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tilde", "gofi-cli", "SKILL.md")); err != nil {
		t.Errorf("--dir ~/tilde did not install under $HOME/tilde: %v", err)
	}

	t.Chdir(dir)
	if err := run("--dir", "rel"); err != nil {
		t.Fatalf("--dir rel: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "rel", "gofi-cli", "SKILL.md")); err != nil {
		t.Errorf("--dir rel did not install under the cwd: %v", err)
	}

	if err := run("--dir", ""); codeFor(err) != exitUsage {
		t.Errorf("--dir \"\": err=%v (exit %d), want exit %d", err, codeFor(err), exitUsage)
	}
	if _, err := os.Stat(envStore); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("--dir must win over SM_DEFAULT_STORE_DIR, but %s was created", envStore)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("--dir must win over the default store, but ~/skills was created")
	}
}

// B-SKILL-002/003, C-SKILL-005/006: a re-run is a no-op (exit 0), an edited
// copy is refused (exit 3), and -f replaces it (exit 0).
func TestInstallSkill_exitCodes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOFI_CONFIG", filepath.Join(dir, "none.toml"))
	isolateSkillStore(t, dir)

	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		root := newRootCommand()
		root.SetOut(&out)
		root.SetArgs(append([]string{"install-skill"}, args...))
		err := root.Execute()
		return out.String(), err
	}

	if _, err := run(); err != nil {
		t.Fatalf("first install: %v", err)
	}
	out, err := run()
	if err != nil || !strings.Contains(out, "nothing changed") {
		t.Fatalf("identical re-run: out=%q err=%v, want a no-op", out, err)
	}

	skillFile := filepath.Join(dir, "skills", "gofi-cli", "SKILL.md")
	if err := os.WriteFile(skillFile, []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := run(); codeFor(err) != exitRefused {
		t.Fatalf("edited copy: err=%v (exit %d), want exit %d", err, codeFor(err), exitRefused)
	}
	if out, err := run("-f"); err != nil || !strings.Contains(out, "replaced skill") {
		t.Fatalf("-f: out=%q err=%v, want replaced", out, err)
	}
}

// B-SKILL-005, C-SKILL-008: print-skill writes exactly the embedded SKILL.md
// to stdout, nothing more, nothing less.
func TestPrintSkill_writesExactEmbeddedBytes(t *testing.T) {
	want, err := skill.MD()
	if err != nil {
		t.Fatalf("skill.MD(): %v", err)
	}

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"print-skill"})
	if err := root.Execute(); err != nil {
		t.Fatalf("print-skill: %v", err)
	}
	if out.String() != string(want) {
		t.Errorf("print-skill stdout does not match the embedded SKILL.md byte-for-byte")
	}
}

// C-SKILL-009: print-skill never touches the store, even where install-skill
// would create it.
func TestPrintSkill_touchesNoFilesystem(t *testing.T) {
	dir := t.TempDir()
	dataHome := filepath.Join(dir, "data")
	isolateSkillStore(t, dir)
	t.Setenv("GOFI_CONFIG", filepath.Join(dir, "none.toml"))

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"print-skill"})
	if err := root.Execute(); err != nil {
		t.Fatalf("print-skill: %v", err)
	}
	for _, store := range []string{dataHome, filepath.Join(dir, "skills")} {
		if _, err := os.Stat(store); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("print-skill created %s; it must never touch the store", store)
		}
	}
}

// B-SKILL-006, C-SKILL-008: print-skill runs from the root command without
// loading config.toml, so a malformed config doesn't block it.
func TestPrintSkill_ignoresBrokenConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("default = \n[targets\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOFI_CONFIG", cfg)

	var out bytes.Buffer
	root := newRootCommand()
	root.SetOut(&out)
	root.SetArgs([]string{"print-skill"})
	if err := root.Execute(); err != nil {
		t.Fatalf("print-skill with a broken config: %v", err)
	}
	if !strings.HasPrefix(out.String(), "---\n") {
		t.Errorf("stdout = %q, want it to start with the SKILL.md frontmatter", out.String()[:min(40, len(out.String()))])
	}
}

// print-skill takes no arguments.
func TestPrintSkill_rejectsArgs(t *testing.T) {
	cmd := newPrintSkillCommand()
	cmd.SetArgs([]string{"extra"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("print-skill with an argument: error = nil, want a usage error")
	}
}
