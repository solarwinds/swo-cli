package main

import (
	"io/fs"
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// skillFiles returns the content of every skills/<name>/SKILL.md, keyed by <name>.
func skillFiles(t *testing.T) map[string]string {
	t.Helper()
	skills := os.DirFS("../../skills")
	paths, err := fs.Glob(skills, "*/SKILL.md")
	require.NoError(t, err)
	require.NotEmpty(t, paths)

	files := map[string]string{}
	for _, p := range paths {
		content, err := fs.ReadFile(skills, p)
		require.NoError(t, err)
		files[path.Dir(p)] = string(content)
	}
	return files
}

func TestSkillFrontmatter(t *testing.T) {
	for dir, content := range skillFiles(t) {
		assert.Empty(t, checkSkillFrontmatter(content, dir), dir)
	}
}

func TestSkillCommandsExist(t *testing.T) {
	for dir, content := range skillFiles(t) {
		assert.Empty(t, checkSkillCommands(content, newApp()), dir)
	}
}

func TestCheckSkillFrontmatter(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		problem string
	}{
		{"missing", "# swo\n", "frontmatter: missing"},
		{"extra key", "---\nname: swo\ndescription: d\ntriggers: [a]\n---\n", `frontmatter: unexpected key "triggers"`},
		{"name differs from directory", "---\nname: other\ndescription: d\n---\n", `frontmatter: name "other" must equal the directory name "swo"`},
		{"invalid name", "---\nname: Swo_CLI\ndescription: d\n---\n", `frontmatter: name "Swo_CLI" must be 1-64 lowercase letters, digits or hyphens`},
		{"empty description", "---\nname: swo\ndescription: \"\"\n---\n", "frontmatter: description must be 1-1024 characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, checkSkillFrontmatter(tt.doc, "swo"), tt.problem)
		})
	}

	assert.Empty(t, checkSkillFrontmatter("---\nname: swo\ndescription: Search logs.\n---\n# swo\n", "swo"))
}

func TestCheckSkillCommands(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		problem string
	}{
		{"unknown flag in code block", "```bash\nswo logs get --limitt 5 --json error\n```\n", `swo logs get: unknown flag "--limitt"`},
		{"unknown short flag inline", "Run `swo logs get -x error`.", `swo logs get: unknown flag "-x"`},
		{"unknown command", "`swo logs search error`", `swo logs: unknown command "search"`},
		{"flag after query", "`swo logs get error --json`", `swo logs get: flag "--json" after the query is searched as text`},
		{"global flag after command", "`swo logs get --api-url https://example.com x`", `swo logs get: unknown flag "--api-url"`},
		{"continued line", "```bash\nswo logs get --json \\\n  --nope x\n```\n", `swo logs get: unknown flag "--nope"`},
		{"piped command", "`echo x | swo entities list --type Host --bad`", `swo entities list: unknown flag "--bad"`},
		{"flag mentioned in prose", "Never use `--tail`.", `unknown flag "--tail"`},
		{"short flag mentioned in prose", "Never use `-F`.", `unknown flag "-F"`},
		{"logs get without --json", "`swo logs get --limit 5 --min-time a --max-time b x`", "swo logs get: missing --json"},
		{"logs get without --limit", "`swo logs get --json --min-time a --max-time b x`", "swo logs get: missing --limit"},
		{"logs get without --min-time", "`swo logs get --json --limit 5 --max-time b x`", "swo logs get: missing --min-time"},
		{"logs get without --max-time", "`swo logs get --json --limit 5 --min-time a x`", "swo logs get: missing --max-time"},
		{"logs get with --follow", "`swo logs get -f --json --limit 5 --min-time a x`", "swo logs get: never use --follow"},
		{"value flag without value", "`swo logs get --json --min-time a --max-time b --limit`", `swo logs get: missing value for "--limit"`},
		{"api token", "`swo --api-token x logs get --json --limit 5 --min-time a --max-time b x`", "swo: never pass --api-token"},
		{"json turned off", "`swo logs get --json=false --limit 5 --min-time a --max-time b x`", "swo logs get: missing --json"},
		{"empty min-time", "`swo logs get --json --limit 5 --min-time= --max-time b x`", "swo logs get: missing --min-time"},
		{"empty quoted max-time", "`swo logs get --json --limit 5 --min-time a --max-time \"\" x`", "swo logs get: missing --max-time"},
		{"unguarded variable", "`swo logs get --json --limit 5 --min-time \"$START\" --max-time b x`", `swo logs get: --min-time "$START" can expand to empty; use "${START:?}"`},
		{"command substitution", "`swo logs get --json --limit 5 --min-time \"$(date -u)\" --max-time b x`", `swo logs get: --min-time from a command substitution can expand to empty; assign it to a variable and use "${VAR:?}"`},
		{"bare logs get in code block", "```bash\nswo logs get\n```\n", "swo logs get: missing --json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, checkSkillCommands(tt.doc, newApp()), tt.problem)
		})
	}

	valid := "```bash\n" +
		"swo logs get --min-time '1 hour ago' --max-time now --limit 100 --json -s web-01 -- -healthcheck \"a --b\"\n" +
		"swo logs get --json --limit=5 --min-time=a --max-time b 'severity:error' | jq -c '{time, message}'\n" +
		"(set -o pipefail; swo logs get --json --limit 5 --min-time \"${START:?}\" --max-time \"${END:?}\" x | jq -s length)\n" +
		"swo -c ~/.swo-cli.yml entities list -t Host -n web --json | head -n 50\n" +
		"```\n" +
		"Never pass `--api-token` or `--follow` (`-f`); `swo entities list-types --json` prints one object.\n" +
		"Exclude with `-healthcheck` or `-program:cron`; see `swo logs get`."
	assert.Empty(t, checkSkillCommands(valid, newApp()))
}
