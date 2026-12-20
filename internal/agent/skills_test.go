package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, SkillsDir, name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsIndex(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, InstructionsFile), []byte("# Dev\nDo it."), 0o644)
	writeSkill(t, dir, "tdd", "---\nname: test-driven-development\ndescription: Use when implementing\n  any feature\n---\n# TDD\n")
	writeSkill(t, dir, "debug", "---\ndescription: \"Use when a test fails\"\n---\nbody")
	os.MkdirAll(filepath.Join(dir, SkillsDir, "empty"), 0o755)

	a := Agent{Name: "dev", Dir: dir}
	skills, err := a.Skills()
	if err != nil || len(skills) != 2 {
		t.Fatalf("%v %v", skills, err)
	}
	if skills[0].Name != "debug" || skills[1].Name != "test-driven-development" || skills[0].Description != "Use when a test fails" {
		t.Fatalf("%+v", skills)
	}
	text, err := a.Instructions()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Dev\nDo it.\n\n## Skills", "- **debug** (" + filepath.Join(dir, "skills/debug/SKILL.md") + "): Use when a test fails"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

func TestSkillWithoutDescription(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "x", "# no front matter\n")
	if _, err := (Agent{Name: "dev", Dir: dir}).Skills(); err == nil || !strings.Contains(err.Error(), "no description") {
		t.Fatal(err)
	}
}

func TestNoSkillsKeepsInstructions(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, InstructionsFile), []byte("plain"), 0o644)
	if text, _ := (Agent{Dir: dir}).Instructions(); text != "plain" {
		t.Fatalf("%q", text)
	}
}
