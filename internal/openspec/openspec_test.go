package openspec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangesAndDescribe(t *testing.T) {
	root := t.TempDir()
	if Detect(root) != "" {
		t.Fatal("found OpenSpec in an empty folder")
	}
	dir := filepath.Join(root, DefaultDir)
	c := filepath.Join(dir, "changes", "add-login")
	write(t, filepath.Join(c, "proposal.md"), "# Change: add login\n\n## Why\nUsers need it.\n")
	write(t, filepath.Join(c, "tasks.md"), "## 1. Login\n- [ ] 1.1 Add the form\n")
	write(t, filepath.Join(c, "specs", "auth", "spec.md"), "## ADDED Requirements\n### Requirement: Login\nThe system SHALL log users in.\n\n```\n# not a heading\n```\n")
	write(t, filepath.Join(dir, "changes", "zz-empty", ".keep"), "")
	write(t, filepath.Join(dir, "changes", "archive", "2026-01-01-old", "proposal.md"), "old")

	if Detect(root) != DefaultDir {
		t.Fatal("openspec/ not detected")
	}
	names, err := Changes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "add-login,zz-empty" {
		t.Fatalf("changes = %v", names)
	}

	desc, err := Describe(dir, "add-login", "openspec/changes/add-login")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# add-login · OpenSpec change",
		"openspec/changes/add-login/tasks.md",
		"## Proposal (proposal.md)\n\n### Change: add login",
		"#### Why",
		"## Tasks (tasks.md)\n\n#### 1. Login",
		"### specs/auth/spec.md\n\n##### ADDED Requirements\n###### Requirement: Login",
		"# not a heading",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("description has no %q:\n%s", want, desc)
		}
	}
	if strings.Contains(desc, "Design") {
		t.Error("a missing design.md must not add a section")
	}

	if _, err := Describe(dir, "zz-empty", "x"); err == nil {
		t.Error("a change without files must fail")
	}
	if _, err := Describe(dir, "nope", "x"); err == nil {
		t.Error("a missing change must fail")
	}
	if Exists(dir, "archive") {
		t.Error("archive is not a change")
	}
}
