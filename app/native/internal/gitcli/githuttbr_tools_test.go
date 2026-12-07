package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStageRepoFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStagingSearchInsightsAndGraphDirectOps(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()

	writeStageRepoFile(t, dir, "app.txt", "line1\nline2\nline3\n")
	if err := repo.StageAll(ctx); err != nil {
		t.Fatalf("StageAll: %v", err)
	}
	firstSHA, err := repo.CommitStaged(ctx, "feat: initial scaffold", false)
	if err != nil || firstSHA == "" {
		t.Fatalf("CommitStaged: %v", err)
	}
	writeStageRepoFile(t, dir, "extra.txt", "needle-token-xyz\n")
	if err := repo.StageAll(ctx); err != nil {
		t.Fatalf("StageAll extra: %v", err)
	}
	secondSHA, err := repo.CommitStaged(ctx, "fix: add searchable token", false)
	if err != nil || secondSHA == "" {
		t.Fatalf("CommitStaged second: %v", err)
	}

	writeStageRepoFile(t, dir, "app.txt", "line1\nstaged-edit\nline3\n")
	if err := repo.StageFiles(ctx, []string{"app.txt"}); err != nil {
		t.Fatalf("StageFiles: %v", err)
	}
	writeStageRepoFile(t, dir, "app.txt", "line1\nstaged-edit\nunstaged-edit\n")
	writeStageRepoFile(t, dir, "untracked.txt", "hello\n")

	st, err := repo.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	split := SplitWorkingTree(st)
	if len(split.Staged) != 1 || split.Staged[0].Path != "app.txt" {
		t.Fatalf("unexpected staged split: %+v", split.Staged)
	}
	if len(split.Unstaged) != 2 {
		t.Fatalf("unexpected unstaged split: %+v", split.Unstaged)
	}

	if err := repo.UnstageFiles(ctx, []string{"app.txt"}); err != nil {
		t.Fatalf("UnstageFiles: %v", err)
	}
	stAfter, err := repo.Status(ctx)
	if err != nil {
		t.Fatalf("Status after unstage: %v", err)
	}
	if splitAfter := SplitWorkingTree(stAfter); len(splitAfter.Staged) != 0 {
		t.Fatalf("expected 0 staged after UnstageFiles, got %+v", splitAfter.Staged)
	}

	grepHits, err := repo.SearchCode(ctx, "needle-token-xyz", "grep", 20)
	if err != nil || len(grepHits) != 1 || grepHits[0].Path != "extra.txt" || grepHits[0].Line != 1 {
		t.Fatalf("unexpected grep hits: %+v err=%v", grepHits, err)
	}
	pickaxeHits, err := repo.SearchCode(ctx, "needle-token-xyz", "pickaxe", 20)
	if err != nil || len(pickaxeHits) != 1 || !strings.HasPrefix(secondSHA, pickaxeHits[0].Commit) {
		t.Fatalf("unexpected pickaxe hits: %+v err=%v", pickaxeHits, err)
	}

	insights, err := repo.ReadInsights(ctx, 30)
	if err != nil || insights.TotalCommits < 2 || len(insights.Contributors) == 0 || len(insights.Hotspots) == 0 {
		t.Fatalf("unexpected insights: %+v err=%v", insights, err)
	}

	writeStageRepoFile(t, dir, "extra.txt", "corrupted\n")
	if err := repo.RestoreFileFromRef(ctx, "HEAD", "extra.txt"); err != nil {
		t.Fatalf("RestoreFileFromRef: %v", err)
	}
	restored, _ := os.ReadFile(filepath.Join(dir, "extra.txt"))
	if strings.TrimSpace(string(restored)) != "needle-token-xyz" {
		t.Fatalf("unexpected restored content: %q", string(restored))
	}
}
