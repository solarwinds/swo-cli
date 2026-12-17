package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	cli "github.com/urfave/cli/v2"
	"gopkg.in/yaml.v3"

	"github.com/solarwinds/swo-cli/v2/config"
)

var (
	skillNamePattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)
	inlineCode       = regexp.MustCompile("`([^`\n]+)`")
	proseFlag        = regexp.MustCompile(`^(--[[:alpha:]][[:alnum:]-]*|-[[:alpha:]])(\s|$)`)
	guardedVar       = regexp.MustCompile(`^\$\{[[:alpha:]_][[:alnum:]_]*:\?[^}]*\}$`)

	// logsGetRequired are the flags every `swo logs get` example in a skill must pass, so agents run bounded JSON searches.
	logsGetRequired = []string{"json", "limit", "min-time", "max-time"}
)

// checkSkillFrontmatter validates the agent skill frontmatter: only name and description, name equal to its directory.
func checkSkillFrontmatter(doc, dirName string) []string {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	rest, ok := strings.CutPrefix(doc, "---\n")
	if !ok {
		return []string{"frontmatter: missing"}
	}
	raw, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return []string{"frontmatter: missing"}
	}

	var fields map[string]any
	if err := yaml.Unmarshal([]byte(raw), &fields); err != nil {
		return []string{"frontmatter: " + err.Error()}
	}

	var problems []string
	for key := range fields {
		if key != "name" && key != "description" {
			problems = append(problems, fmt.Sprintf("frontmatter: unexpected key %q", key))
		}
	}
	slices.Sort(problems)

	name, _ := fields["name"].(string)
	if !skillNamePattern.MatchString(name) {
		problems = append(problems, fmt.Sprintf("frontmatter: name %q must be 1-64 lowercase letters, digits or hyphens", name))
	}
	if name != dirName {
		problems = append(problems, fmt.Sprintf("frontmatter: name %q must equal the directory name %q", name, dirName))
	}

	description, _ := fields["description"].(string)
	if n := utf8.RuneCountInString(strings.TrimSpace(description)); n < 1 || n > 1024 {
		problems = append(problems, "frontmatter: description must be 1-1024 characters")
	}
	return problems
}

// checkSkillCommands checks that every swo command line in the skill parses against app,
// and that every flag named on its own in inline code exists on some command.
func checkSkillCommands(doc string, app *cli.App) []string {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	var problems []string

	var prose []string
	inFence := false
	for line := range strings.SplitSeq(strings.ReplaceAll(doc, "\\\n", " "), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			problems = append(problems, checkCommandLine(line, app, true)...)
			continue
		}
		for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
			problems = append(problems, checkCommandLine(m[1], app, false)...)
			prose = append(prose, m[1])
		}
	}

	known := allFlagNames(app.Flags, app.Commands)
	for _, span := range prose {
		if m := proseFlag.FindStringSubmatch(span); m != nil && !known[strings.TrimLeft(m[1], "-")] {
			problems = append(problems, fmt.Sprintf("unknown flag %q", m[1]))
		}
	}
	return problems
}

func allFlagNames(flags []cli.Flag, commands []*cli.Command) map[string]bool {
	names := map[string]bool{}
	for _, f := range append(slices.Clone(flags), cli.HelpFlag, cli.VersionFlag) {
		for _, n := range f.Names() {
			names[n] = true
		}
	}
	for _, c := range commands {
		for n := range allFlagNames(c.Flags, c.Subcommands) {
			names[n] = true
		}
	}
	return names
}

// checkCommandLine parses each swo invocation in a shell line the way urfave/cli would.
// inFence is true for lines of a fenced code block, where every invocation is an example to run.
func checkCommandLine(line string, app *cli.App, inFence bool) []string {
	var problems []string
	for _, args := range swoInvocations(shellWords(line)) {
		problems = append(problems, checkInvocation(args, app, inFence)...)
	}
	return problems
}

func checkInvocation(args []shellWord, app *cli.App, inFence bool) []string {
	path := "swo"
	flags := append(slices.Clone(app.Flags), cli.HelpFlag, cli.VersionFlag)
	commands := app.Commands
	var problems []string
	querySeen := false
	values := map[string]string{}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !arg.quoted && arg.text == "--" {
			break
		}
		if !arg.quoted && len(arg.text) > 1 && strings.HasPrefix(arg.text, "-") {
			name, value, hasValue := strings.Cut(strings.TrimLeft(arg.text, "-"), "=")
			if querySeen {
				problems = append(problems, fmt.Sprintf("%s: flag %q after the query is searched as text", path, arg.text))
				continue
			}
			canonical, takesValue, found := lookupFlag(flags, name)
			if !found {
				problems = append(problems, fmt.Sprintf("%s: unknown flag %q", path, strings.SplitN(arg.text, "=", 2)[0]))
				continue
			}
			if canonical == config.TokenContextKey {
				problems = append(problems, path+": never pass --api-token")
			}
			if takesValue && !hasValue {
				if i+1 >= len(args) {
					problems = append(problems, fmt.Sprintf("%s: missing value for %q", path, arg.text))
					continue
				}
				i++
				value = args[i].text
			} else if !takesValue && !hasValue {
				value = "true"
			}
			values[canonical] = value
			continue
		}
		if len(commands) == 0 {
			querySeen = true
			continue
		}
		cmd := findCommand(commands, arg.text)
		if cmd == nil {
			return append(problems, fmt.Sprintf("%s: unknown command %q", path, arg.text))
		}
		path += " " + cmd.Name
		flags = append(slices.Clone(cmd.Flags), cli.HelpFlag)
		commands = cmd.Subcommands
	}

	// A bare `swo logs get` in prose names the command; in a code block or with arguments it is an example to run.
	if path == "swo logs get" && (inFence || len(args) > 2) {
		for _, name := range logsGetRequired {
			if v, ok := values[name]; !ok || v == "" || v == "false" {
				problems = append(problems, fmt.Sprintf("%s: missing --%s", path, name))
			}
		}
		for _, name := range []string{"min-time", "max-time"} {
			v := values[name]
			if strings.HasPrefix(v, "$(") || strings.HasPrefix(v, "`") {
				problems = append(problems, fmt.Sprintf(`%s: --%s from a command substitution can expand to empty; assign it to a variable and use "${VAR:?}"`, path, name))
				continue
			}
			if strings.HasPrefix(v, "$") && !guardedVar.MatchString(v) {
				variable := strings.Trim(v, "${}")
				problems = append(problems, fmt.Sprintf(`%s: --%s %q can expand to empty; use "${%s:?}"`, path, name, v, variable))
			}
		}
		if v, ok := values["follow"]; ok && v != "false" {
			problems = append(problems, path+": never use --follow")
		}
	}
	return problems
}

// lookupFlag finds the flag called name and returns its main name and whether it takes a value.
func lookupFlag(flags []cli.Flag, name string) (canonical string, takesValue, found bool) {
	for _, f := range flags {
		if slices.Contains(f.Names(), name) {
			v, ok := f.(cli.DocGenerationFlag)
			return f.Names()[0], ok && v.TakesValue(), true
		}
	}
	return "", false, false
}

func findCommand(commands []*cli.Command, name string) *cli.Command {
	for _, c := range commands {
		if c.HasName(name) {
			return c
		}
	}
	return nil
}

type shellWord struct {
	text   string
	quoted bool
	op     bool
}

// swoInvocations returns the arguments of every command that starts with the word swo.
func swoInvocations(words []shellWord) [][]shellWord {
	var result [][]shellWord
	start := true
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w.op {
			start = true
			continue
		}
		if start && !w.quoted && w.text == "swo" {
			j := i + 1
			for j < len(words) && !words[j].op {
				j++
			}
			result = append(result, words[i+1:j])
			i = j - 1
		}
		start = false
	}
	return result
}

// shellWords splits a line into words and operators, honouring quotes. <placeholders> stay one word.
func shellWords(line string) []shellWord {
	var words []shellWord
	var cur strings.Builder
	inWord, quoted := false, false
	flush := func() {
		if inWord {
			words = append(words, shellWord{text: cur.String(), quoted: quoted})
		}
		cur.Reset()
		inWord, quoted = false, false
	}

	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			flush()
		case c == '#' && !inWord:
			flush()
			return words
		case c == '\'' || c == '"':
			end := strings.IndexByte(line[i+1:], c)
			if end < 0 {
				end = len(line) - i - 1
			}
			cur.WriteString(line[i+1 : i+1+end])
			inWord, quoted = true, true
			i += end + 1
		case c == '<' && !inWord:
			end := strings.IndexByte(line[i:], '>')
			if end < 0 {
				end = len(line) - i - 1
			}
			cur.WriteString(line[i : i+end+1])
			inWord = true
			i += end
		case strings.IndexByte("|;&()<>", c) >= 0:
			flush()
			words = append(words, shellWord{text: string(c), op: true})
		case c == '\\' && i+1 < len(line):
			cur.WriteByte(line[i+1])
			inWord = true
			i++
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	flush()
	return words
}
