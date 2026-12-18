package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	cli "github.com/urfave/cli/v2"

	"github.com/solarwinds/swo-cli/v2/shared"
)

// InstallCommandName is the name of the command that installs the skill; it needs no API token.
const InstallCommandName = "install-skill"

// sidecarName records what install-skill wrote, so a later run can tell an older install from a user edit.
const sidecarName = ".swo-install.json"

var (
	errSkillModified = errors.New("modified skill left unchanged; rerun with --force to overwrite it")
	errUnexpectedArg = errors.New("install-skill takes no arguments")
	errEmptyDir      = errors.New("--dir must not be empty")
)

// userHomeDir is the default base directory; tests replace it so the real home directory is never touched.
var userHomeDir = shared.HomeDir

// Options configures Install.
type Options struct {
	// Base replaces the home directory: the skill goes to <Base>/.claude/skills/swo and <Base>/.agents/skills/swo.
	Base    string
	Force   bool
	DryRun  bool
	Version string
	Stdout  io.Writer
	Stderr  io.Writer
}

type sidecar struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// NewInstallSkillCommand creates the 'install-skill' command.
func NewInstallSkillCommand() *cli.Command {
	return &cli.Command{
		Name:  InstallCommandName,
		Usage: "Install the swo agent skill for Claude Code, Codex, Cursor and other agents",
		Description: "Writes the skill bundled with this swo version to ~/.claude/skills/swo/ and ~/.agents/skills/swo/. " +
			"Running it again updates an older install. A SKILL.md you edited is left alone unless you pass --force.",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "dir", Usage: "install under `PATH` instead of the home directory (e.g. --dir . for the current project)"},
			&cli.BoolFlag{Name: "force", Usage: "overwrite a SKILL.md that was modified since swo installed it"},
			&cli.BoolFlag{Name: "dry-run", Usage: "show what would be written without changing anything"},
		},
		Action: func(cCtx *cli.Context) error {
			if cCtx.NArg() > 0 {
				return fmt.Errorf("%w: got %q", errUnexpectedArg, cCtx.Args().First())
			}
			base := cCtx.String("dir")
			if cCtx.IsSet("dir") && strings.TrimSpace(base) == "" {
				return errEmptyDir
			}
			if base == "" {
				home, err := userHomeDir()
				if err != nil {
					return fmt.Errorf("cannot find the home directory, use --dir: %w", err)
				}
				base = home
			}
			return Install(Options{
				Base:    base,
				Force:   cCtx.Bool("force"),
				DryRun:  cCtx.Bool("dry-run"),
				Version: cCtx.App.Version,
				Stdout:  cCtx.App.Writer,
				Stderr:  cCtx.App.ErrWriter,
			})
		},
	}
}

// Install writes the embedded swo skill to every agent skills folder under opts.Base.
// It handles every target before returning errSkillModified for any it skipped.
func Install(opts Options) error {
	content, err := FS.ReadFile("swo/SKILL.md")
	if err != nil {
		return fmt.Errorf("read embedded skill: %w", err)
	}

	skipped := 0
	dirs := targetDirs(opts.Base)
	for _, dir := range dirs {
		ok, err := installTo(dir, content, opts)
		if err != nil {
			return fmt.Errorf("install skill to %s: %w", dir, err)
		}
		if !ok {
			skipped++
		}
	}
	if skipped > 0 {
		return fmt.Errorf("%w (%d of %d targets skipped)", errSkillModified, skipped, len(dirs))
	}
	return nil
}

func targetDirs(base string) []string {
	return []string{
		filepath.Join(base, ".claude", "skills", "swo"),
		filepath.Join(base, ".agents", "skills", "swo"),
	}
}

// installTo installs content as dir/SKILL.md and reports false when it skipped a modified file.
func installTo(dir string, content []byte, opts Options) (bool, error) {
	skillPath := filepath.Join(dir, "SKILL.md")
	want := sha(content)

	action, reason := "install", ""
	info, err := os.Lstat(skillPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, err
	case !info.Mode().IsRegular():
		action, reason = "overwrite", "SKILL.md is not a regular file"
	default:
		current, err := os.ReadFile(skillPath) // #nosec G304 -- fixed file name under the chosen skills folder
		if err != nil {
			return false, err
		}
		recorded, sidecarErr := readSidecar(dir)
		if bytes.Equal(current, content) {
			if !opts.DryRun && recorded.SHA256 != want {
				if err := writeSidecar(dir, sidecar{Version: opts.Version, SHA256: want}); err != nil {
					return false, err
				}
			}
			_, _ = fmt.Fprintf(opts.Stdout, "up to date %s\n", dir)
			return true, nil
		}
		switch {
		case errors.Is(sidecarErr, fs.ErrNotExist):
			action, reason = "overwrite", "SKILL.md was not installed by swo"
		case sidecarErr != nil:
			action, reason = "overwrite", "cannot read "+sidecarName
		case recorded.SHA256 == sha(current):
			action = "update"
		default:
			action, reason = "overwrite", "SKILL.md was modified since swo installed it"
		}
	}

	if action == "overwrite" && !opts.Force {
		_, _ = fmt.Fprintf(opts.Stderr, "skipped %s: %s; rerun with --force to overwrite it\n", dir, reason)
		return false, nil
	}

	if opts.DryRun {
		_, _ = fmt.Fprintf(opts.Stdout, "would %s %s\n", action, dir)
		return true, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- skills are read by agents running as the user
		return false, err
	}
	if err := writeFileAtomic(skillPath, content); err != nil {
		return false, err
	}
	if err := writeSidecar(dir, sidecar{Version: opts.Version, SHA256: want}); err != nil {
		return false, err
	}
	_, _ = fmt.Fprintf(opts.Stdout, "%s %s\n", pastTense[action], dir)
	return true, nil
}

var pastTense = map[string]string{"install": "installed", "update": "updated", "overwrite": "overwritten"}

func readSidecar(dir string) (sidecar, error) {
	var s sidecar
	data, err := os.ReadFile(filepath.Join(dir, sidecarName)) // #nosec G304 -- fixed file name under the chosen skills folder
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return sidecar{}, err
	}
	return s, nil
}

func writeSidecar(dir string, s sidecar) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, sidecarName), append(data, '\n'))
}

// writeFileAtomic replaces path via a temp file in the same directory, so readers never see a partial file.
func writeFileAtomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), 0o644); err != nil { // #nosec G302 -- skills are plain documentation read by agents
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
