package backend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeStashSelectsOlderEntryAndPreviewsEveryLayer(t *testing.T) {
	k, ref, _ := historyStatisticsFixture(t, 1)
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		data, err := k.native.current.Run(ctx, nil, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(ref.Path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("file.txt", "staged\n")
	run("add", "file.txt")
	write("file.txt", "working\n")
	write("new.txt", "untracked\n")
	if err := k.native.current.CreateStash(ctx, "older"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ref.Path, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("stash push left untracked file: %v status=%s", err, run("status", "--short"))
	}
	older := run("rev-parse", "refs/stash")
	write("file.txt", "newer\n")
	run("stash", "push", "-m", "newer")
	if _, err := k.RefreshRepository(ctx, ref); err != nil {
		t.Fatal(err)
	}
	result, err := k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "stash.select", SHA: older})
	if err != nil {
		t.Fatal(err)
	}
	if result.Snapshot.Workspace.Stash.SHA != older || len(result.Snapshot.Workspace.Stashes) != 2 {
		t.Fatal("older stash not selected")
	}
	for _, tc := range []struct{ layer, path, text string }{{"working", "file.txt", "+working"}, {"index", "file.txt", "+staged"}, {"untracked", "new.txt", "+untracked"}} {
		if _, err = k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "stash.layer", SHA: older, Mode: tc.layer}); err != nil {
			t.Fatal(err)
		}
		result, err = k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "stash.file", SHA: older, FileID: tc.path})
		if err != nil || result.Snapshot.Selected.Diff == nil || !strings.Contains(*result.Snapshot.Selected.Diff.Text, tc.text) {
			t.Fatalf("%s %v %+v", tc.layer, err, result.Snapshot.Selected.Diff)
		}
	}
	if _, err := os.Stat(filepath.Join(ref.Path, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote untracked file: %v", err)
	}
	if _, err = k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "stash.restore", SHA: older}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(ref.Path, "new.txt"))
	if err != nil || string(data) != "untracked\n" {
		t.Fatal("untracked content not restored")
	}
	if !strings.Contains(run("stash", "list", "--format=%H"), older) {
		t.Fatal("restore removed the selected stash")
	}
}

func TestNativeStashRenamePreviewKeepsBothPaths(t *testing.T) {
	k, ref, _ := historyStatisticsFixture(t, 1)
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		data, err := k.native.current.Run(ctx, nil, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	run("mv", "file.txt", "renamed.txt")
	if err := k.native.current.CreateStash(ctx, "rename"); err != nil {
		t.Fatal(err)
	}
	sha := run("rev-parse", "refs/stash")
	if _, err := k.RefreshRepository(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "stash.layer", SHA: sha, Mode: "index"}); err != nil {
		t.Fatal(err)
	}
	result, err := k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "stash.file", SHA: sha, FileID: "renamed.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Snapshot.Selected.Diff == nil || result.Snapshot.Selected.Diff.Text == nil {
		t.Fatal("missing stash rename preview")
	}
	patch := *result.Snapshot.Selected.Diff.Text
	if !strings.Contains(patch, "rename from file.txt") || !strings.Contains(patch, "rename to renamed.txt") || strings.Contains(patch, "new file mode") {
		t.Fatalf("stash rename shown as a new file: %s", patch)
	}
}
