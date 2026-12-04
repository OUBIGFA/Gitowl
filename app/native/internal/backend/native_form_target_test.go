package backend

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeRepositoryFormsCannotFollowAnotherRepositoryOrBranch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	run := func(repo string, args ...string) string {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = repo
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s %v", args, data, err)
		}
		return strings.TrimSpace(string(data))
	}
	var paths []string
	for _, name := range []string{"first", "second"} {
		repo := filepath.Join(root, name)
		if err := os.Mkdir(repo, 0700); err != nil {
			t.Fatal(err)
		}
		run(repo, "init", "-b", "main")
		run(repo, "config", "user.name", "Fixture")
		run(repo, "config", "user.email", "fixture@example.invalid")
		run(repo, "commit", "--allow-empty", "-m", "base")
		paths = append(paths, repo)
	}
	k, err := NewNativeKernel(ctx, git, filepath.Join(root, "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	added, err := k.AddRepositories(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	first, second := added.AddedRepositories[0], added.AddedRepositories[1]
	if _, err = k.SelectRepository(ctx, first); err != nil {
		t.Fatal(err)
	}
	opened, err := k.ExecuteMenu(ctx, "create-branch")
	if err != nil {
		t.Fatal(err)
	}
	id := *opened.Snapshot.CurrentPopup.ID
	if _, err = k.SelectRepository(ctx, second); err != nil {
		t.Fatal(err)
	}
	if _, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: id, Action: "save", Values: map[string]any{"name": "wrong-repository"}}); err == nil {
		t.Fatal("a stale branch form mutated the newly selected repository")
	}
	if got := run(paths[1], "branch", "--list", "wrong-repository"); got != "" {
		t.Fatal(got)
	}
	if _, err = k.SelectRepository(ctx, first); err != nil {
		t.Fatal(err)
	}
	opened, err = k.ExecuteMenu(ctx, "create-branch")
	if err != nil {
		t.Fatal(err)
	}
	run(paths[0], "switch", "-c", "external")
	if _, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save", Values: map[string]any{"name": "wrong-base"}}); err == nil {
		t.Fatal("a branch form ignored its changed source branch")
	}
	if got := run(paths[0], "branch", "--list", "wrong-base"); got != "" {
		t.Fatal(got)
	}
}
