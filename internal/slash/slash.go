// Package slash writes the /pipe: slash commands and the pipespec skill into
// a project, so that the AI the user chats with there can drive PipeSpec.
//
// Every file it writes carries Marker. Only such files are ever rewritten or
// removed: a file the user wrote with the same name is left alone.
package slash

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed commands/*.md skill.md
var files embed.FS

// Marker marks a generated file.
const Marker = "pipespec:generated"

// Tool is an AI tool that can get the commands.
type Tool struct {
	ID    string // claude, codex, ...
	Name  string // Claude Code, ...
	Dir   string // its project folder, used to detect it
	Typed string // how the user types the run command
}

// Tools lists the supported tools in the order they are shown.
var Tools = []Tool{
	{"claude", "Claude Code", ".claude", "/pipe:run"},
	{"codex", "Codex", ".agents", "$pipespec-run"},
	{"qwen", "Qwen Code", ".qwen", "/pipe:run"},
	{"gigacode", "GigaCode", ".gigacode", "/pipe:run"},
	{"gemini", "Gemini CLI", ".gemini", "/pipe:run"},
	{"cursor", "Cursor", ".cursor", "/pipe-run"},
}

// Lookup finds a tool by id.
func Lookup(id string) (Tool, bool) {
	for _, t := range Tools {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}

// IDs lists the tool ids.
func IDs() []string {
	var ids []string
	for _, t := range Tools {
		ids = append(ids, t.ID)
	}
	return ids
}

type command struct {
	id, description, hint, body string
}

func commands() ([]command, error) {
	rules, err := files.ReadFile("commands/_rules.md")
	if err != nil {
		return nil, err
	}
	entries, err := files.ReadDir("commands")
	if err != nil {
		return nil, err
	}
	var out []command
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "_") {
			continue
		}
		data, err := files.ReadFile("commands/" + name)
		if err != nil {
			return nil, err
		}
		meta, body := frontMatter(string(data))
		body = strings.Replace(body, "$RULES", strings.TrimSpace(string(rules)), 1)
		out = append(out, command{
			id:          strings.TrimSuffix(name, ".md"),
			description: meta["description"],
			hint:        meta["argument-hint"],
			body:        strings.TrimSpace(body) + "\n",
		})
	}
	return out, nil
}

// frontMatter splits "---\nk: v\n---\nbody" into its keys and the body.
func frontMatter(s string) (map[string]string, string) {
	meta := map[string]string{}
	if !strings.HasPrefix(s, "---\n") {
		return meta, s
	}
	end := strings.Index(s[4:], "\n---\n")
	if end < 0 {
		return meta, s
	}
	for _, line := range strings.Split(s[4:4+end], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok {
			meta[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return meta, s[4+end+5:]
}

// file is one file to write, relative to the project root.
type file struct {
	path, content string
}

// render lists the files of one tool.
func render(t Tool) ([]file, error) {
	cmds, err := commands()
	if err != nil {
		return nil, err
	}
	skill, err := files.ReadFile("skill.md")
	if err != nil {
		return nil, err
	}
	smeta, sbody := frontMatter(string(skill))
	mdMark := "<!-- " + Marker + ": `pipespec commands` rewrites this file, edits are lost -->\n"
	skillFile := func(dir, name, desc, body string) file {
		return file{filepath.Join(dir, name, "SKILL.md"),
			"---\nname: " + name + "\ndescription: " + yamlString(desc) + "\n---\n" + mdMark + strings.TrimLeft(body, "\n")}
	}
	var out []file
	switch t.ID {
	case "claude":
		for _, c := range cmds {
			body := strings.ReplaceAll(c.body, "$ARGS", "$ARGUMENTS")
			out = append(out, file{filepath.Join(".claude", "commands", "pipe", c.id+".md"),
				"---\ndescription: " + yamlString(c.description) + "\nargument-hint: " + yamlString(c.hint) + "\n---\n" + mdMark + body})
		}
		out = append(out, skillFile(filepath.Join(".claude", "skills"), "pipespec", smeta["description"], sbody))
	case "qwen", "gigacode", "gemini":
		for _, c := range cmds {
			body := strings.ReplaceAll(c.body, "$ARGS", "{{args}}")
			if strings.Contains(body, "'''") {
				return nil, fmt.Errorf("command %s: ''' cannot go into a TOML literal string", c.id)
			}
			out = append(out, file{filepath.Join(t.Dir, "commands", "pipe", c.id+".toml"),
				"# " + Marker + ": `pipespec commands` rewrites this file, edits are lost\n" +
					"description = " + tomlString(c.description) + "\n" +
					"prompt = '''\n" + body + "'''\n"})
		}
		out = append(out, skillFile(filepath.Join(t.Dir, "skills"), "pipespec", smeta["description"], sbody))
	case "cursor":
		for _, c := range cmds {
			body := strings.ReplaceAll(c.body, "$ARGS", "the text after the command")
			out = append(out, file{filepath.Join(".cursor", "commands", "pipe-"+c.id+".md"), mdMark + body})
		}
		out = append(out, skillFile(filepath.Join(".cursor", "skills"), "pipespec", smeta["description"], sbody))
	case "codex":
		// Codex has no project commands: every command is a skill, typed $pipespec-<id>.
		for _, c := range cmds {
			body := strings.ReplaceAll(c.body, "$ARGS", "what the user wrote with the skill")
			body = strings.ReplaceAll(body, "/pipe:", "$pipespec-")
			out = append(out, skillFile(filepath.Join(".agents", "skills"), "pipespec-"+c.id,
				c.description+". Use only when the user invokes $pipespec-"+c.id+".", body))
		}
		out = append(out, skillFile(filepath.Join(".agents", "skills"), "pipespec", smeta["description"], sbody))
	default:
		return nil, fmt.Errorf("unknown tool %q", t.ID)
	}
	if t.ID == "cursor" {
		for i := range out {
			out[i].content = strings.ReplaceAll(out[i].content, "/pipe:", "/pipe-")
		}
	}
	return out, nil
}

func yamlString(s string) string { return fmt.Sprintf("%q", s) }

func tomlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// generated reports whether path holds a file PipeSpec wrote.
func generated(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), Marker)
}

// Result says what Install or Remove did, with paths relative to the root.
type Result struct {
	Written []string
	Kept    []string // a file of the user's with the same name: not touched
	Removed []string
}

// Install writes the commands of the given tools into the project at root.
// It rewrites files it generated before and removes generated commands that
// no longer exist.
func Install(root string, tools []string) (Result, error) {
	var res Result
	for _, id := range tools {
		t, ok := Lookup(id)
		if !ok {
			return res, fmt.Errorf("unknown tool %q, known: %s", id, strings.Join(IDs(), ", "))
		}
		fs, err := render(t)
		if err != nil {
			return res, err
		}
		want := map[string]bool{}
		for _, f := range fs {
			want[f.path] = true
			abs := filepath.Join(root, f.path)
			if _, err := os.Stat(abs); err == nil && !generated(abs) {
				res.Kept = append(res.Kept, f.path)
				continue
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				return res, err
			}
			if err := os.WriteFile(abs, []byte(f.content), 0o644); err != nil {
				return res, err
			}
			res.Written = append(res.Written, f.path)
		}
		for _, old := range found(root, t) {
			if !want[old] {
				if err := removeFile(root, old); err != nil {
					return res, err
				}
				res.Removed = append(res.Removed, old)
			}
		}
	}
	return res, nil
}

// Remove deletes the generated files of the given tools.
func Remove(root string, tools []string) (Result, error) {
	var res Result
	for _, id := range tools {
		t, ok := Lookup(id)
		if !ok {
			return res, fmt.Errorf("unknown tool %q, known: %s", id, strings.Join(IDs(), ", "))
		}
		for _, p := range found(root, t) {
			if err := removeFile(root, p); err != nil {
				return res, err
			}
			res.Removed = append(res.Removed, p)
		}
	}
	return res, nil
}

// Installed lists the tools that have generated commands in the project.
func Installed(root string) []string {
	var ids []string
	for _, t := range Tools {
		if len(found(root, t)) > 0 {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// Detect lists the tools whose folder the project already has.
func Detect(root string) []string {
	var ids []string
	for _, t := range Tools {
		if st, err := os.Stat(filepath.Join(root, t.Dir)); err == nil && st.IsDir() {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// found lists the generated files of a tool in the project.
func found(root string, t Tool) []string {
	var globs []string
	switch t.ID {
	case "claude":
		globs = []string{".claude/commands/pipe/*.md", ".claude/skills/pipespec/SKILL.md"}
	case "qwen", "gigacode", "gemini":
		globs = []string{t.Dir + "/commands/pipe/*.toml", t.Dir + "/skills/pipespec/SKILL.md"}
	case "cursor":
		globs = []string{".cursor/commands/pipe-*.md", ".cursor/skills/pipespec/SKILL.md"}
	case "codex":
		globs = []string{".agents/skills/pipespec/SKILL.md", ".agents/skills/pipespec-*/SKILL.md"}
	}
	var out []string
	for _, g := range globs {
		matches, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(g)))
		for _, m := range matches {
			if generated(m) {
				rel, _ := filepath.Rel(root, m)
				out = append(out, rel)
			}
		}
	}
	sort.Strings(out)
	return out
}

// removeFile deletes a file and the folders it leaves empty, up to the root.
func removeFile(root, rel string) error {
	if err := os.Remove(filepath.Join(root, rel)); err != nil && !os.IsNotExist(err) {
		return err
	}
	for dir := filepath.Dir(rel); dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
		if os.Remove(filepath.Join(root, dir)) != nil {
			break // not empty
		}
	}
	return nil
}
