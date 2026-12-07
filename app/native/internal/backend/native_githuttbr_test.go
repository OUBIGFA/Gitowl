package backend

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

func TestNativeGitHuttBrGraphStagingUndoAndTools(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available")
	}
	ctx := context.Background()
	userData := t.TempDir()
	k, err := NewNativeKernel(ctx, gitBin, userData, nil)
	if err != nil {
		t.Fatalf("NewNativeKernel: %v", err)
	}
	defer k.Close()

	repoDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = repoDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Tester")
	runGit("config", "user.email", "tester@example.com")
	runGit("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(repoDir, "readme.md"), []byte("# Gitowl\nhello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "feat: initial commit")

	if _, err := k.AddRepositories(ctx, []string{repoDir}); err != nil {
		t.Fatalf("AddRepositories: %v", err)
	}

	// Create branch via Kernel + undo + redo.
	if err := k.CreateBranchAt(ctx, repoDir, "feat/workbench", "", true); err != nil {
		t.Fatalf("CreateBranchAt: %v", err)
	}
	snap, err := k.GraphSnapshot(ctx, repoDir, 50, true, gitcli.GraphTopologyFull)
	if err != nil {
		t.Fatalf("GraphSnapshot: %v", err)
	}
	if snap.Graph.CurrentBranch != "feat/workbench" || !snap.Undo.CanUndo {
		t.Fatalf("unexpected graph snapshot: branch=%q undo=%+v", snap.Graph.CurrentBranch, snap.Undo)
	}

	undoSt, err := k.RunUndo(ctx, repoDir)
	if err != nil || !undoSt.CanRedo {
		t.Fatalf("RunUndo: err=%v state=%+v", err, undoSt)
	}
	snapAfterUndo, err := k.GraphSnapshot(ctx, repoDir, 50, true, gitcli.GraphTopologyFull)
	if err != nil || snapAfterUndo.Graph.CurrentBranch != "main" {
		t.Fatalf("expected back on main after undo: err=%v branch=%q", err, snapAfterUndo.Graph.CurrentBranch)
	}
	if _, err := k.RunRedo(ctx, repoDir); err != nil {
		t.Fatalf("RunRedo: %v", err)
	}

	// Real staging + commit + undo soft reset.
	if err := os.WriteFile(filepath.Join(repoDir, "code.go"), []byte("package demo\n// uniqueSearchNeedle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := k.StageFiles(ctx, repoDir, []string{"code.go"}); err != nil {
		t.Fatalf("StageFiles: %v", err)
	}
	snapStaged, err := k.GraphSnapshot(ctx, repoDir, 50, true, gitcli.GraphTopologyFull)
	if err != nil || len(snapStaged.Working.Staged) != 1 {
		t.Fatalf("expected 1 staged file: err=%v working=%+v", err, snapStaged.Working)
	}
	if _, err := k.CommitStaged(ctx, repoDir, "feat: add code.go", false); err != nil {
		t.Fatalf("CommitStaged: %v", err)
	}

	// Code Search + Insights + Mission Control.
	hits, err := k.SearchCode(ctx, repoDir, "uniqueSearchNeedle", "grep", 20)
	if err != nil || len(hits) != 1 || hits[0].Path != "code.go" {
		t.Fatalf("SearchCode: err=%v hits=%+v", err, hits)
	}
	insights, err := k.ReadInsights(ctx, repoDir, 30)
	if err != nil || insights.TotalCommits < 2 {
		t.Fatalf("ReadInsights: err=%v insights=%+v", err, insights)
	}
	mc, err := k.ScanMissionControl(ctx)
	if err != nil || len(mc.Entries) != 1 || mc.Entries[0].Urgency != "clean" {
		t.Fatalf("ScanMissionControl: err=%v mc=%+v", err, mc)
	}
}
