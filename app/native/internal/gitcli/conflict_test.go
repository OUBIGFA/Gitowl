package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestConflictReadsThreeStagesAndRejectsExternalEdits(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.Path, "file.txt"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := r.Run(ctx, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	write("base\n")
	if _, err := r.Commit(ctx, []string{"file.txt"}, "base", false, false); err != nil {
		t.Fatal(err)
	}
	run("switch", "-c", "incoming")
	write("incoming\n")
	run("commit", "-am", "incoming")
	run("switch", "main")
	write("current\n")
	run("commit", "-am", "current")
	if _, err := r.Run(ctx, nil, "merge", "incoming"); err == nil {
		t.Fatal("fixture did not conflict")
	}
	file, err := r.ReadConflict(ctx, "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(file.Base.Content) != "base\n" || string(file.Ours.Content) != "current\n" || string(file.Theirs.Content) != "incoming\n" {
		t.Fatalf("wrong stages: %+v", file)
	}
	write("external\n")
	if err := r.MarkConflictResolved(ctx, file.Path, file.Identity, file.Working, []byte("resolved\n")); err == nil {
		t.Fatal("overwrote external edit")
	}
	file, err = r.ReadConflict(ctx, "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err = r.MarkConflictResolved(ctx, file.Path, file.Identity, file.Working, []byte("resolved\n")); err != nil {
		t.Fatal(err)
	}
	status, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range status.Files {
		if f.Conflict {
			t.Fatal("resolution was not staged")
		}
	}
}
