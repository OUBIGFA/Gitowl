package gitcli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShelfPreservesStagedAndWorkingBytesWithoutStash(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.Path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		data, err := r.Run(ctx, nil, args...)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write("file.txt", "base\n")
	if _, err := r.Commit(ctx, []string{"file.txt"}, "base", false, false); err != nil {
		t.Fatal(err)
	}
	write("file.txt", "staged\n")
	run("add", "file.txt")
	write("file.txt", "working\n")
	entry, err := r.SaveShelf(ctx, "separate versions", []string{"file.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if run("stash", "list") != "" {
		t.Fatal("shelf changed stash")
	}
	run("restore", "--source=HEAD", "--staged", "--worktree", "--", "file.txt")
	if err = r.ApplyShelf(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(r.Path, "file.txt"))
	if string(data) != "working\n" {
		t.Fatal("working content lost")
	}
	if got := run("show", ":file.txt"); got != "staged\n" {
		t.Fatal("index content lost", got)
	}
	if err = r.ApplyShelf(ctx, entry.ID); err == nil {
		t.Fatal("overlapping shelf applied twice")
	}
	_, patch, _, err := r.ReadShelf(entry.ID)
	if err != nil || !strings.Contains(string(patch), "+working") {
		t.Fatal("shelf was not retained")
	}
}

func TestShelfRestoresUntrackedBinaryAndDetectsCorruption(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	name := "new [image].bin"
	data := []byte{0, 1, 2, 255, 13, 10}
	if err := os.WriteFile(filepath.Join(r.Path, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	entry, err := r.SaveShelf(ctx, "binary", []string{name})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(r.Path, name)); err != nil {
		t.Fatal(err)
	}
	if err = r.ApplyShelf(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(r.Path, name))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("binary bytes changed")
	}
	directory, err := r.ShelfPath(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "working.patch"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = r.ReadShelf(entry.ID); err == nil {
		t.Fatal("accepted corrupted shelf")
	}
}

func TestShelfPatchesIgnorePresentationConfiguration(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	path := filepath.Join(r.Path, "file.txt")
	if err := os.WriteFile(path, []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit(ctx, []string{"file.txt"}, "base", false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, nil, "config", "color.diff", "always"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("saved\n"), 0600); err != nil {
		t.Fatal(err)
	}
	entry, err := r.SaveShelf(ctx, "colored Git configuration", []string{"file.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Run(ctx, nil, "restore", "--source=HEAD", "--worktree", "--", "file.txt"); err != nil {
		t.Fatal(err)
	}
	if err = r.ApplyShelf(ctx, entry.ID); err != nil {
		t.Fatal("saved shelf cannot be restored with color.diff=always:", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "saved\n" {
		t.Fatalf("restored content = %q, %v", got, err)
	}
}

func TestShelfRestoresEmptyUntrackedFile(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	path := filepath.Join(r.Path, "empty.txt")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	entry, err := r.SaveShelf(ctx, "empty file", []string{"empty.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, filepath.Join(t.TempDir(), "saved-empty.txt")); err != nil {
		t.Fatal(err)
	}
	if err = r.ApplyShelf(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 0 {
		t.Fatalf("empty file was not restored: %v", err)
	}
}
