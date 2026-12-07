package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func initTestGitRepo(t *testing.T) (*Engine, *Repository, string) {
	t.Helper()
	gitExe := os.Getenv("GITOWL_TEST_GIT")
	if gitExe == "" {
		gitExe = "git"
	}
	dir := t.TempDir()
	eng := New(gitExe, DefaultCacheBytes)
	ctx := context.Background()
	if _, err := eng.Init(ctx, dir); err != nil {
		t.Fatalf("git init: %v", err)
	}
	repo, err := eng.Open(ctx, dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	for _, cfg := range [][]string{
		{"config", "user.name", "Gitowl Test"},
		{"config", "user.email", "test@gitowl.local"},
		{"config", "commit.gpgsign", "false"},
	} {
		if _, err := repo.Run(ctx, nil, cfg...); err != nil {
			t.Fatalf("git %v: %v", cfg, err)
		}
	}
	return eng, repo, dir
}

func writeFileCommit(t *testing.T, repo *Repository, dir, name, content, msg string) string {
	t.Helper()
	ctx := context.Background()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Run(ctx, nil, "add", "--", name); err != nil {
		t.Fatalf("git add: %v", err)
	}
	if _, err := repo.Run(ctx, nil, "commit", "-m", msg); err != nil {
		t.Fatalf("git commit: %v", err)
	}
	out, err := repo.Run(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestGraphLogAndMultiLaneLayout(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	c1 := writeFileCommit(t, repo, dir, "a.txt", "v1\n", "feat: initial")
	if _, err := repo.Run(ctx, nil, "checkout", "-b", "feature/lane"); err != nil {
		t.Fatal(err)
	}
	c2 := writeFileCommit(t, repo, dir, "b.txt", "feat\n", "feat: branch work")
	if _, err := repo.Run(ctx, nil, "checkout", "main"); err != nil {
		t.Fatal(err)
	}
	_ = writeFileCommit(t, repo, dir, "a.txt", "v2\n", "fix: main change")
	if _, err := repo.Run(ctx, nil, "merge", "--no-ff", "feature/lane", "-m", "merge feature/lane"); err != nil {
		t.Fatal(err)
	}
	// Create a stash spur to verify Pass 2 spur lane placement.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("wip stash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Run(ctx, nil, "stash", "push", "-m", "wip-test"); err != nil {
		t.Fatal(err)
	}

	res, err := repo.GraphLog(ctx, GraphLogOptions{MaxCount: 50, IncludeStash: true, Topology: GraphTopologyFull})
	if err != nil {
		t.Fatalf("GraphLog: %v", err)
	}
	if len(res.Commits) < 5 {
		t.Fatalf("expected >=5 graph commits (4 commits + 1 stash), got %d", len(res.Commits))
	}
	if res.Layout.LaneCount < 2 {
		t.Fatalf("expected multi-lane layout (>=2 lanes), got %d", res.Layout.LaneCount)
	}
	if _, ok := res.Layout.Nodes[c1]; !ok {
		t.Fatalf("missing root commit %s in layout", c1)
	}
	if _, ok := res.Layout.Nodes[c2]; !ok {
		t.Fatalf("missing branch commit %s in layout", c2)
	}
	hasMerge, hasSpur := false, false
	for _, e := range res.Layout.Edges {
		if e.Kind == GraphEdgeMerge {
			hasMerge = true
		}
		if e.Kind == GraphEdgeSpur {
			hasSpur = true
		}
	}
	if !hasMerge || !hasSpur {
		t.Fatalf("expected merge (%v) and spur (%v) edges in layout", hasMerge, hasSpur)
	}
}

func TestConflictRadarAndRebaseSimulation(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	_ = writeFileCommit(t, repo, dir, "shared.txt", "line1\nline2\n", "base")
	if _, err := repo.Run(ctx, nil, "checkout", "-b", "conflict-branch"); err != nil {
		t.Fatal(err)
	}
	_ = writeFileCommit(t, repo, dir, "shared.txt", "branch-edit\nline2\n", "branch edit")
	if _, err := repo.Run(ctx, nil, "checkout", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Run(ctx, nil, "checkout", "-b", "clean-branch"); err != nil {
		t.Fatal(err)
	}
	_ = writeFileCommit(t, repo, dir, "other.txt", "clean\n", "clean edit")
	if _, err := repo.Run(ctx, nil, "checkout", "main"); err != nil {
		t.Fatal(err)
	}
	_ = writeFileCommit(t, repo, dir, "shared.txt", "main-edit\nline2\n", "main edit")

	preview, err := repo.MergePreview(ctx, "main", []string{"conflict-branch", "clean-branch"})
	if err != nil {
		t.Fatalf("MergePreview: %v", err)
	}
	if len(preview.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(preview.Entries))
	}
	if preview.Entries[0].Risk != MergeRiskHigh || preview.Entries[0].ConflictCount != 1 {
		t.Fatalf("expected high risk conflict on conflict-branch, got %+v", preview.Entries[0])
	}
	if preview.Entries[1].Risk != MergeRiskSafe {
		t.Fatalf("expected safe risk on clean-branch, got %+v", preview.Entries[1])
	}
	pair, err := repo.ScanConflictPair(ctx, "conflict-branch", "main")
	if err != nil || !pair.HasConflicts || len(pair.ConflictedFiles) != 1 || pair.ConflictedFiles[0] != "shared.txt" {
		t.Fatalf("ScanConflictPair unexpected: err=%v pair=%+v", err, pair)
	}
	sim, err := repo.SimulateRebase(ctx, "conflict-branch", "main")
	if err != nil || sim.Clean || len(sim.Steps) != 1 || len(sim.Steps[0].Conflicts) != 1 {
		t.Fatalf("SimulateRebase unexpected: err=%v sim=%+v", err, sim)
	}
}

func TestBranchCleanupAndUndoRestore(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	_ = writeFileCommit(t, repo, dir, "base.txt", "base\n", "base")
	if _, err := repo.Run(ctx, nil, "checkout", "-b", "done-feature"); err != nil {
		t.Fatal(err)
	}
	featSHA := writeFileCommit(t, repo, dir, "feat.txt", "done\n", "feat done")
	if _, err := repo.Run(ctx, nil, "checkout", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Run(ctx, nil, "merge", "--no-ff", "done-feature", "-m", "merge done"); err != nil {
		t.Fatal(err)
	}

	scan, err := repo.ScanBranchCleanup(ctx, "main")
	if err != nil {
		t.Fatalf("ScanBranchCleanup: %v", err)
	}
	if len(scan.Candidates) != 1 || scan.Candidates[0].Name != "done-feature" || !scan.Candidates[0].Safe {
		t.Fatalf("unexpected cleanup candidates: %+v", scan.Candidates)
	}
	del := repo.DeleteBranches(ctx, []BranchDeleteRequest{{Name: "done-feature", SHA: featSHA}})
	if len(del) != 1 || !del[0].Deleted {
		t.Fatalf("DeleteBranches failed: %+v", del)
	}
	if err := repo.RestoreBranches(ctx, []BranchDeleteRequest{{Name: "done-feature", SHA: featSHA}}); err != nil {
		t.Fatalf("RestoreBranches failed: %v", err)
	}
	if out, err := repo.Run(ctx, nil, "rev-parse", "refs/heads/done-feature"); err != nil || strings.TrimSpace(string(out)) != featSHA {
		t.Fatalf("restored branch mismatch: err=%v sha=%q", err, string(out))
	}
}

func TestTimeMachineSnapshotsReflogLockAndPulse(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	_ = writeFileCommit(t, repo, dir, "file.txt", "one\n", "first")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("modified-before-reset\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("keep-me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := repo.CreateSnapshot(ctx, "pre-discard", "before cleanup", 10)
	if err != nil || snap.SHA == "" {
		t.Fatalf("CreateSnapshot failed: err=%v snap=%+v", err, snap)
	}
	list, err := repo.ListSnapshots(ctx)
	if err != nil || len(list) != 1 || list[0].SHA != snap.SHA {
		t.Fatalf("ListSnapshots unexpected: err=%v list=%+v", err, list)
	}
	// Wipe working changes, then restore from snapshot.
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "untracked.txt")); err != nil {
		t.Fatal(err)
	}
	if err := repo.RestoreSnapshot(ctx, snap.SHA, nil); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "untracked.txt"))
	if strings.ReplaceAll(string(got), "\r\n", "\n") != "keep-me\n" {
		t.Fatalf("untracked file not restored from snapshot: %q", string(got))
	}
	// Stale lockfile detection and safe removal.
	lockPath := filepath.Join(repo.GitDir, "index.lock")
	if err := os.WriteFile(lockPath, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	locks, err := repo.FindLockFiles(ctx)
	if err != nil || len(locks) != 1 || locks[0].RelPath != "index.lock" {
		t.Fatalf("FindLockFiles unexpected: err=%v locks=%+v", err, locks)
	}
	if err := repo.RemoveLockFile(ctx, "index.lock"); err != nil {
		t.Fatalf("RemoveLockFile: %v", err)
	}
	// Pulse & Reflog & CleanPreview & MaintenanceStats.
	pulse := repo.Pulse(ctx)
	if pulse.Error != "" || pulse.Branch != "main" {
		t.Fatalf("Pulse unexpected: %+v", pulse)
	}
	reflog, err := repo.Reflog(ctx, "HEAD", 20)
	if err != nil || len(reflog) == 0 {
		t.Fatalf("Reflog unexpected: err=%v len=%d", err, len(reflog))
	}
	if _, err := repo.MaintenanceStats(ctx); err != nil {
		t.Fatalf("MaintenanceStats: %v", err)
	}
	if err := repo.CreateTag(ctx, "v1.0.0", "HEAD", "release 1.0", true); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	tags, err := repo.Tags(ctx)
	if err != nil || len(tags) != 1 || tags[0].Name != "v1.0.0" || !tags[0].Annotated {
		t.Fatalf("Tags unexpected: err=%v tags=%+v", err, tags)
	}
}

func TestAbsorbPlanAndApplyAndCompareRefs(t *testing.T) {
	_, repo, dir := initTestGitRepo(t)
	ctx := context.Background()
	c1 := writeFileCommit(t, repo, dir, "app.go", "line1\nline2\nline3\n", "feat: add app.go")
	_ = writeFileCommit(t, repo, dir, "other.go", "hello\n", "feat: add other.go")

	if err := os.WriteFile(filepath.Join(dir, "app.go"), []byte("line1\nline2-fixed\nline3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Run(ctx, nil, "add", "app.go"); err != nil {
		t.Fatal(err)
	}
	plan, err := repo.PlanAbsorb(ctx)
	if err != nil || plan.MatchedCount != 1 || plan.Hunks[0].TargetSHA != c1 {
		t.Fatalf("PlanAbsorb unexpected: err=%v plan=%+v (want target %s)", err, plan, c1)
	}
	res, err := repo.ApplyAbsorb(ctx, false)
	if err != nil || res.CreatedCommits != 1 {
		t.Fatalf("ApplyAbsorb unexpected: err=%v res=%+v", err, res)
	}
	cmp, err := repo.CompareRefs(ctx, c1, "HEAD")
	if err != nil || len(cmp.Commits) < 2 || len(cmp.Files) < 2 {
		t.Fatalf("CompareRefs unexpected: err=%v cmp=%+v", err, cmp)
	}
}
