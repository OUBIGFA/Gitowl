package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileHistoryAndBlameKeepExactRevisionAndLiteralPath(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	name := "[draft].txt"
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.Path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first\n")
	first, err := r.Commit(ctx, []string{name}, "first", false, false)
	if err != nil {
		t.Fatal(err)
	}
	write("first\n第二行\n")
	second, err := r.Commit(ctx, []string{name}, "second", false, false)
	if err != nil {
		t.Fatal(err)
	}
	write("unsaved disk change\n")
	history, err := r.FileHistory(ctx, second, name)
	if err != nil || len(history) != 2 || history[0].ID != second || history[1].ID != first {
		t.Fatalf("history=%+v err=%v", history, err)
	}
	lines, err := r.Blame(ctx, second, name)
	if err != nil || len(lines) != 2 || lines[0].Commit != first || lines[1].Commit != second || lines[1].Text != "第二行" {
		t.Fatalf("blame=%+v err=%v", lines, err)
	}
	lines, err = r.Blame(ctx, first, name)
	if err != nil || len(lines) != 1 || lines[0].Line != 1 {
		t.Fatalf("old revision blame=%+v err=%v", lines, err)
	}
	if _, err = r.Run(ctx, nil, "restore", "--", name); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Run(ctx, nil, "mv", name, "renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Run(ctx, nil, "commit", "-m", "rename"); err != nil {
		t.Fatal(err)
	}
	head, err := r.Run(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	old, err := r.HistoricalPath(ctx, strings.TrimSpace(string(head)), first, "renamed.txt")
	if err != nil || old != name {
		t.Fatalf("rename history path=%q error=%v", old, err)
	}
}
