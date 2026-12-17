package slash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInstallEveryTool(t *testing.T) {
	root := t.TempDir()
	res, err := Install(root, IDs())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Kept) != 0 || len(res.Written) != len(Tools)*9 { // 8 commands and the skill
		t.Fatalf("written %d, kept %v", len(res.Written), res.Kept)
	}
	claude := read(t, filepath.Join(root, ".claude/commands/pipe/run.md"))
	for _, want := range []string{"description: \"Start a new", "argument-hint:", Marker, "$ARGUMENTS", "--no-input", "PIPESPEC_TASK_ID"} {
		if !strings.Contains(claude, want) {
			t.Errorf("claude run.md has no %q", want)
		}
	}
	if strings.Contains(claude, "$RULES") || strings.Contains(claude, "$ARGS ") {
		t.Error("placeholders left in claude run.md")
	}
	qwen := read(t, filepath.Join(root, ".qwen/commands/pipe/run.toml"))
	if !strings.HasPrefix(qwen, "# "+Marker) || !strings.Contains(qwen, "prompt = '''\n") || !strings.Contains(qwen, "{{args}}") {
		t.Errorf("qwen run.toml:\n%s", qwen)
	}
	codex := read(t, filepath.Join(root, ".agents/skills/pipespec-approve/SKILL.md"))
	if !strings.Contains(codex, "name: pipespec-approve") || !strings.Contains(codex, "$pipespec-run") || strings.Contains(codex, "/pipe:") {
		t.Errorf("codex skill:\n%s", codex)
	}
	cursor := read(t, filepath.Join(root, ".cursor/commands/pipe-status.md"))
	if !strings.Contains(cursor, "/pipe-approve") || strings.Contains(cursor, "/pipe:") {
		t.Errorf("cursor command:\n%s", cursor)
	}
	skill := read(t, filepath.Join(root, ".claude/skills/pipespec/SKILL.md"))
	if !strings.HasPrefix(skill, "---\nname: pipespec\ndescription: \"Reference for PipeSpec") {
		t.Errorf("skill:\n%s", skill[:200])
	}
	if got := Installed(root); len(got) != len(Tools) {
		t.Fatalf("installed %v", got)
	}
}

func TestUserFilesAreKept(t *testing.T) {
	root := t.TempDir()
	own := filepath.Join(root, ".claude/commands/pipe/run.md")
	os.MkdirAll(filepath.Dir(own), 0o755)
	os.WriteFile(own, []byte("my own run\n"), 0o644)
	other := filepath.Join(root, ".claude/settings.json")
	os.WriteFile(other, []byte("{}"), 0o644)

	res, err := Install(root, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Kept) != 1 || read(t, own) != "my own run\n" {
		t.Fatalf("kept %v, file %q", res.Kept, read(t, own))
	}
	// A generated command that no longer exists is removed on refresh.
	stale := filepath.Join(root, ".claude/commands/pipe/old.md")
	os.WriteFile(stale, []byte(Marker), 0o644)
	if res, _ = Install(root, []string{"claude"}); len(res.Removed) != 1 {
		t.Fatalf("removed %v", res.Removed)
	}

	res, err = Remove(root, []string{"claude"})
	if err != nil || len(res.Removed) != 8 { // 7 commands and the skill; run.md is the user's
		t.Fatalf("removed %v, %v", res.Removed, err)
	}
	if read(t, own) != "my own run\n" || read(t, other) != "{}" {
		t.Fatal("remove touched the user's files")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude/skills")); !os.IsNotExist(err) {
		t.Fatal("empty skills folder left behind")
	}
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, ".qwen"), 0o755)
	os.Mkdir(filepath.Join(root, ".cursor"), 0o755)
	if got := strings.Join(Detect(root), ","); got != "qwen,cursor" {
		t.Fatal(got)
	}
}
