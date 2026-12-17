// Package openspec reads OpenSpec changes so that PipeSpec can run them as
// tasks. It reads the files directly and does not need the openspec CLI.
//
// An OpenSpec folder looks like this:
//
//	openspec/
//	  specs/<capability>/spec.md        current specs
//	  changes/<name>/proposal.md        why and what changes
//	  changes/<name>/design.md          optional
//	  changes/<name>/tasks.md           checklist of the work
//	  changes/<name>/specs/.../spec.md  spec deltas
//	  changes/archive/                  finished changes
package openspec

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultDir is where OpenSpec keeps its files in a project.
const DefaultDir = "openspec"

const (
	changesDir = "changes"
	archiveDir = "archive"
)

// Detect returns the OpenSpec folder of the project at root, relative to
// root, or "" if there is none.
func Detect(root string) string {
	if IsDir(filepath.Join(root, DefaultDir)) {
		return DefaultDir
	}
	return ""
}

// IsDir reports whether dir looks like an OpenSpec folder: it has changes/
// or specs/.
func IsDir(dir string) bool {
	for _, sub := range []string{changesDir, "specs"} {
		if fi, err := os.Stat(filepath.Join(dir, sub)); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

// Changes returns the names of active changes (not archived), sorted.
func Changes(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, changesDir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != archiveDir && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// ChangeDir returns the folder of a change.
func ChangeDir(dir, name string) string {
	return filepath.Join(dir, changesDir, name)
}

// Exists reports whether an active change with this name exists.
func Exists(dir, name string) bool {
	fi, err := os.Stat(ChangeDir(dir, name))
	return err == nil && fi.IsDir() && name != archiveDir
}

// Describe builds the task description (task.md) of a change: its proposal,
// design, tasks and spec deltas. rel is how the change folder is shown to
// agents, for example openspec/changes/add-login.
func Describe(dir, name, rel string) (string, error) {
	cdir := ChangeDir(dir, name)
	if !Exists(dir, name) {
		return "", fmt.Errorf("OpenSpec change %q not found in %s", name, filepath.Join(dir, changesDir))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s · OpenSpec change\n\n", name)
	fmt.Fprintf(&b, "Implement the OpenSpec change in %s.\n", filepath.ToSlash(rel))
	b.WriteString("The result must meet the spec deltas below: every requirement and every scenario.\n")
	fmt.Fprintf(&b, "%s/tasks.md is the checklist of the work: tick an item ([x]) once it is done.\n", filepath.ToSlash(rel))

	found := false
	for _, s := range []struct{ file, title string }{
		{"proposal.md", "Proposal"},
		{"design.md", "Design"},
		{"tasks.md", "Tasks"},
	} {
		data, err := os.ReadFile(filepath.Join(cdir, s.file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		found = true
		fmt.Fprintf(&b, "\n## %s (%s)\n\n%s\n", s.title, s.file, demote(string(data), 2))
	}

	var deltas []string
	specs := filepath.Join(cdir, "specs")
	err := filepath.WalkDir(specs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			deltas = append(deltas, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(deltas)
	if len(deltas) > 0 {
		b.WriteString("\n## Spec deltas\n")
	}
	for _, p := range deltas {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		found = true
		r, _ := filepath.Rel(cdir, p)
		fmt.Fprintf(&b, "\n### %s\n\n%s\n", filepath.ToSlash(r), demote(string(data), 3))
	}
	if !found {
		return "", fmt.Errorf("OpenSpec change %s has no proposal.md, tasks.md or spec deltas", name)
	}
	return b.String(), nil
}

// demote pushes markdown headings n levels down, so that a file's own
// headings sit under the section that includes it. Code blocks are left alone.
func demote(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	fence := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		level := len(l) - len(strings.TrimLeft(l, "#"))
		if !fence && level > 0 && strings.HasPrefix(l[level:], " ") {
			lines[i] = strings.Repeat("#", min(6, level+n)-level) + l
		}
	}
	return strings.Join(lines, "\n")
}
