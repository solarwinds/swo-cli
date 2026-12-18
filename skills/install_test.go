package skills

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	cli "github.com/urfave/cli/v2"
)

func embeddedSkill(t *testing.T) []byte {
	t.Helper()
	content, err := FS.ReadFile("swo/SKILL.md")
	require.NoError(t, err)
	require.NotEmpty(t, content)
	return content
}

func run(t *testing.T, opts Options) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	opts.Stdout, opts.Stderr = &out, &errOut
	if opts.Version == "" {
		opts.Version = "v0.0.0-test"
	}
	err = Install(opts)
	return out.String(), errOut.String(), err
}

func targets(base string) []string {
	return []string{
		filepath.Join(base, ".claude", "skills", "swo"),
		filepath.Join(base, ".agents", "skills", "swo"),
	}
}

func TestInstallFresh(t *testing.T) {
	base := t.TempDir()

	stdout, stderr, err := run(t, Options{Base: base})
	require.NoError(t, err)
	assert.Empty(t, stderr)

	want := embeddedSkill(t)
	for _, dir := range targets(base) {
		got, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "SKILL.md")))
		require.NoError(t, err)
		assert.Equal(t, want, got)
		assert.FileExists(t, filepath.Join(dir, sidecarName))
		assert.Contains(t, stdout, "installed "+dir+"\n")
	}
}

func TestInstallTwiceIsUpToDate(t *testing.T) {
	base := t.TempDir()
	_, _, err := run(t, Options{Base: base})
	require.NoError(t, err)

	before := map[string]os.FileInfo{}
	for _, dir := range targets(base) {
		for _, name := range []string{"SKILL.md", sidecarName} {
			info, err := os.Stat(filepath.Join(dir, name))
			require.NoError(t, err)
			before[filepath.Join(dir, name)] = info
		}
	}

	stdout, stderr, err := run(t, Options{Base: base})
	require.NoError(t, err)
	assert.Empty(t, stderr)
	for _, dir := range targets(base) {
		assert.Contains(t, stdout, "up to date "+dir+"\n")
	}
	for path, info := range before {
		after, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, info.ModTime(), after.ModTime(), path)
	}
}

func TestInstallUpdatesOlderVersion(t *testing.T) {
	base := t.TempDir()
	dir := targets(base)[0]
	require.NoError(t, os.MkdirAll(dir, 0o750))
	old := []byte("---\nname: swo\ndescription: older version\n---\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), old, 0o600))
	require.NoError(t, writeSidecar(dir, sidecar{Version: "v0.0.1", SHA256: sha(old)}))

	stdout, _, err := run(t, Options{Base: base})
	require.NoError(t, err)
	assert.Contains(t, stdout, "updated "+dir+"\n")
	got, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "SKILL.md")))
	require.NoError(t, err)
	assert.Equal(t, embeddedSkill(t), got)
}

func TestInstallModified(t *testing.T) {
	edited := func(t *testing.T, dir string) {
		_, _, err := run(t, Options{Base: filepath.Dir(filepath.Dir(filepath.Dir(dir)))})
		require.NoError(t, err)
		f, err := os.OpenFile(filepath.Clean(filepath.Join(dir, "SKILL.md")), os.O_APPEND|os.O_WRONLY, 0)
		require.NoError(t, err)
		_, err = f.WriteString("\nmy own note\n")
		require.NoError(t, err)
		require.NoError(t, f.Close())
	}
	manualCopy := func(t *testing.T, dir string) {
		require.NoError(t, os.MkdirAll(dir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("copied by hand\n"), 0o600))
	}
	corruptSidecar := func(t *testing.T, dir string) {
		require.NoError(t, os.MkdirAll(dir, 0o750))
		edited := []byte("edited\n")
		require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), edited, 0o600))
		bad := `{"version": 1, "sha256": "` + sha(edited) + `"}`
		require.NoError(t, os.WriteFile(filepath.Join(dir, sidecarName), []byte(bad), 0o600))
	}
	symlink := func(t *testing.T, dir string) {
		require.NoError(t, os.MkdirAll(dir, 0o750))
		other := filepath.Join(t.TempDir(), "SKILL.md")
		require.NoError(t, os.WriteFile(other, embeddedSkill(t), 0o600))
		if err := os.Symlink(other, filepath.Join(dir, "SKILL.md")); err != nil {
			t.Skipf("symlinks not available: %v", err)
		}
	}

	for name, tc := range map[string]struct {
		setup  func(*testing.T, string)
		reason string
	}{
		"edited after install":    {edited, "SKILL.md was modified since swo installed it"},
		"manual copy, no sidecar": {manualCopy, "SKILL.md was not installed by swo"},
		"corrupt sidecar":         {corruptSidecar, "cannot read " + sidecarName},
		"symlink":                 {symlink, "SKILL.md is not a regular file"},
	} {
		t.Run(name, func(t *testing.T) {
			setup := tc.setup
			base := t.TempDir()
			claude, agents := targets(base)[0], targets(base)[1]
			setup(t, agents)
			before, err := os.ReadFile(filepath.Clean(filepath.Join(agents, "SKILL.md")))
			require.NoError(t, err)

			stdout, stderr, err := run(t, Options{Base: base})
			require.ErrorIs(t, err, errSkillModified)
			assert.Contains(t, stderr, "skipped "+agents+": "+tc.reason+"; rerun with --force to overwrite it\n")
			assert.NotContains(t, stdout, agents)
			assert.FileExists(t, filepath.Join(claude, "SKILL.md"), "other targets are still installed")
			after, err := os.ReadFile(filepath.Clean(filepath.Join(agents, "SKILL.md")))
			require.NoError(t, err)
			assert.Equal(t, before, after)

			stdout, _, err = run(t, Options{Base: base, Force: true})
			require.NoError(t, err)
			assert.Contains(t, stdout, "overwritten "+agents+"\n")
			info, err := os.Lstat(filepath.Join(agents, "SKILL.md"))
			require.NoError(t, err)
			assert.True(t, info.Mode().IsRegular())
			got, err := os.ReadFile(filepath.Clean(filepath.Join(agents, "SKILL.md")))
			require.NoError(t, err)
			assert.Equal(t, embeddedSkill(t), got)

			stdout, _, err = run(t, Options{Base: base})
			require.NoError(t, err, "after --force the next run is clean")
			assert.Contains(t, stdout, "up to date "+agents+"\n")
		})
	}
}

func TestInstallDryRun(t *testing.T) {
	base := filepath.Join(t.TempDir(), "project")

	stdout, stderr, err := run(t, Options{Base: base, DryRun: true})
	require.NoError(t, err)
	assert.Empty(t, stderr)
	for _, dir := range targets(base) {
		assert.Contains(t, stdout, "would install "+dir+"\n")
	}
	assert.NoDirExists(t, base)
}

func TestInstallSkillCommandDefaultsToHome(t *testing.T) {
	home := t.TempDir()
	orig := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = orig })

	var out bytes.Buffer
	app := &cli.App{Writer: &out, ErrWriter: &out, Commands: []*cli.Command{NewInstallSkillCommand()}}
	require.NoError(t, app.Run([]string{"swo", InstallCommandName}))

	for _, dir := range targets(home) {
		assert.FileExists(t, filepath.Join(dir, "SKILL.md"))
	}
	assert.ErrorIs(t, app.Run([]string{"swo", InstallCommandName, "extra"}), errUnexpectedArg)
}

func TestInstallSkillCommandRejectsEmptyDir(t *testing.T) {
	home := t.TempDir()
	orig := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = orig })

	for _, dir := range []string{"", "  "} {
		var out bytes.Buffer
		app := &cli.App{Writer: &out, ErrWriter: &out, Commands: []*cli.Command{NewInstallSkillCommand()}}
		err := app.Run([]string{"swo", InstallCommandName, "--force", "--dir", dir})
		require.ErrorIs(t, err, errEmptyDir, "--dir %q", dir)
	}
	entries, err := os.ReadDir(home)
	require.NoError(t, err)
	assert.Empty(t, entries, "an empty --dir must not fall back to the home directory")
}

func TestInstallDryRunChangesNothing(t *testing.T) {
	snapshot := func(t *testing.T, dir string) map[string][]byte {
		t.Helper()
		files := map[string][]byte{}
		for _, name := range []string{"SKILL.md", sidecarName} {
			data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, name)))
			if err == nil {
				files[name] = data
			}
		}
		return files
	}
	older := func(t *testing.T, dir string) {
		old := []byte("older version\n")
		require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), old, 0o600))
		require.NoError(t, writeSidecar(dir, sidecar{Version: "v0.0.1", SHA256: sha(old)}))
	}
	identicalNoSidecar := func(t *testing.T, dir string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), embeddedSkill(t), 0o600))
	}
	modified := func(t *testing.T, dir string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("my own\n"), 0o600))
	}

	tests := []struct {
		name    string
		setup   func(*testing.T, string)
		line    string
		wantErr error
	}{
		{"older install", older, "would update ", nil},
		{"identical copy without sidecar", identicalNoSidecar, "up to date ", nil},
		{"modified", modified, "", errSkillModified},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			for _, dir := range targets(base) {
				require.NoError(t, os.MkdirAll(dir, 0o750))
				tt.setup(t, dir)
			}
			before := map[string]map[string][]byte{}
			for _, dir := range targets(base) {
				before[dir] = snapshot(t, dir)
			}

			stdout, stderr, err := run(t, Options{Base: base, DryRun: true})
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Contains(t, stderr, "skipped ")
			} else {
				require.NoError(t, err)
			}
			for _, dir := range targets(base) {
				if tt.line != "" {
					assert.Contains(t, stdout, tt.line+dir+"\n")
				}
				assert.Equal(t, before[dir], snapshot(t, dir), "dry run must not write")
			}
		})
	}
}

func TestInstallRecordsIdenticalCopy(t *testing.T) {
	base := t.TempDir()
	dir := targets(base)[0]
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), embeddedSkill(t), 0o600))

	stdout, _, err := run(t, Options{Base: base})
	require.NoError(t, err)
	assert.Contains(t, stdout, "up to date "+dir+"\n")
	recorded, err := readSidecar(dir)
	require.NoError(t, err)
	assert.Equal(t, sha(embeddedSkill(t)), recorded.SHA256, "a later upgrade can then update it without --force")
}
