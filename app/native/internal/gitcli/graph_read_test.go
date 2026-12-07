package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The concurrent graph read keeps every field of the sequential one: commit
// records, merged flags from one --merged listing, and the compare log, which
// shares the same record layout.
func TestReadGraphFieldsMergedBranchesAndCompareCommits(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	base := writeFileCommit(t, repo, dir, "a.txt", "v1\n", "feat: base")
	for _, args := range [][]string{{"branch", "merged-work"}, {"checkout", "-b", "open-work"}} {
		if _, err := repo.Run(ctx, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	open := writeFileCommit(t, repo, dir, "b.txt", "open\n", "feat: open work")
	if _, err := repo.Run(ctx, nil, "checkout", "main"); err != nil {
		t.Fatal(err)
	}
	head := writeFileCommit(t, repo, dir, "a.txt", "v2\n", "fix: main change")
	if _, err := repo.Run(ctx, nil, "tag", "-a", "v1", "-m", "release one", base); err != nil {
		t.Fatal(err)
	}

	data, err := repo.ReadGraph(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	if data.HeadSHA != head || data.CurrentBranch != "main" {
		t.Fatalf("head = %q on %q", data.HeadSHA, data.CurrentBranch)
	}
	var latest GraphCommit
	for _, c := range data.Commits {
		if c.Hash == head {
			latest = c
		}
	}
	if latest.Subject != "fix: main change" || latest.Author != "Gitowl Test" || latest.AuthorEmail != "test@gitowl.local" ||
		latest.Timestamp <= 0 || !strings.HasPrefix(head, latest.ShortHash) || len(latest.Parents) != 1 || latest.Parents[0] != base {
		t.Fatalf("commit record = %+v", latest)
	}
	merged := map[string]bool{}
	for _, b := range data.Branches {
		merged[b.Name] = b.MergedIntoCurrent
	}
	if !merged["main"] || !merged["merged-work"] || merged["open-work"] {
		t.Fatalf("merged flags = %v", merged)
	}
	if len(data.Tags) != 1 || data.Tags[0].Name != "v1" || data.Tags[0].Hash != base || !data.Tags[0].Annotated {
		t.Fatalf("tags = %+v", data.Tags)
	}

	cmp, err := repo.CompareRefs(ctx, "main", "open-work")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Commits) != 1 || cmp.Commits[0].Hash != open || cmp.Commits[0].Subject != "feat: open work" ||
		cmp.Commits[0].Author != "Gitowl Test" || cmp.Commits[0].Timestamp <= 0 {
		t.Fatalf("compare commits = %+v", cmp.Commits)
	}
}

// The process-free submodule listing reports the same commit and state as
// "git submodule status" for clean, moved and uninitialized submodules. The
// fixture is built with plumbing (clone, gitlink, .gitmodules and the url that
// "submodule init" records) so the test avoids the slow submodule script
// except for one parity read.
func TestReadGraphSubmodulesMatchSubmoduleStatus(t *testing.T) {
	eng, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	writeFileCommit(t, repo, dir, "a.txt", "root\n", "root")
	libDir := t.TempDir()
	if _, err := eng.Init(ctx, libDir); err != nil {
		t.Fatal(err)
	}
	lib, err := eng.Open(ctx, libDir)
	if err != nil {
		t.Fatal(err)
	}
	identity := [][]string{{"config", "user.name", "Gitowl Test"}, {"config", "user.email", "test@gitowl.local"}, {"config", "commit.gpgsign", "false"}}
	for _, cfg := range identity {
		if _, err := lib.Run(ctx, nil, cfg...); err != nil {
			t.Fatal(err)
		}
	}
	first := writeFileCommit(t, lib, libDir, "lib.txt", "one\n", "lib one")
	subDir := filepath.Join(dir, "vendor", "lib")
	if _, err := eng.Global(ctx, "clone", "--quiet", "--", libDir, subDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitmodules"), []byte("[submodule \"lib\"]\n\tpath = vendor/lib\n\turl = ../lib\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"update-index", "--add", "--cacheinfo", "160000," + first + ",vendor/lib"}, {"add", ".gitmodules"}, {"commit", "-m", "add lib"}, {"config", "submodule.lib.url", libDir}} {
		if _, err := repo.Run(ctx, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(status, hash string) {
		t.Helper()
		got, err := repo.readGraphSubmodules(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Path != "vendor/lib" || got[0].Name != "lib" || got[0].Status != status || got[0].Hash != hash {
			t.Fatalf("submodules = %+v, want %s at %s", got, status, hash)
		}
	}
	check("clean", first)
	official, err := repo.Submodules(ctx)
	if err != nil || len(official) != 1 || official[0].Status != "clean" || official[0].SHA != first || official[0].Path != "vendor/lib" {
		t.Fatalf("git submodule status = %+v, %v", official, err)
	}

	sub, err := eng.Open(ctx, subDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range identity {
		if _, err := sub.Run(ctx, nil, cfg...); err != nil {
			t.Fatal(err)
		}
	}
	second := writeFileCommit(t, sub, subDir, "lib.txt", "two\n", "lib two")
	check("modified", second)
	// "git submodule deinit" leaves the directory without its .git link.
	if err := os.RemoveAll(filepath.Join(subDir, ".git")); err != nil {
		t.Fatal(err)
	}
	check("uninitialized", first)
}
