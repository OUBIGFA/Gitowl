package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/egoist/mygo/ui"
)

// With the real Go owner, the commit graph loads only in the expanded
// professional workbench and once per Git state there: a draft
// edit does not start Git reads, a repository tab reads as chosen at once,
// and the switch ends on the new repository's graph, never a stale one.
func TestGitHuttBrRepositorySwitchAndGraphReloadUseGitState(t *testing.T) {
	ctx := context.Background()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "empty.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	makeRepo := func(name string) string {
		t.Helper()
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Fixture"}, {"config", "user.email", "fixture@example.invalid"}, {"commit", "--allow-empty", "-m", name + " start"}} {
			cmd := exec.Command(git, args...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s %v", out, err)
			}
		}
		return dir
	}
	first, second := makeRepo("first"), makeRepo("second")
	a := newCoreApp(nil, nil)
	updates := make(chan func(), 256)
	a.update = func(fn func()) { updates <- fn }
	store, err := backend.OpenNativeStore(ctx, filepath.Join(root, "profile"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set(ctx, "has-shown-welcome-flow", "1"); err != nil {
		t.Fatal(err)
	}
	store.Close()
	core, err := backend.NewNativeKernel(ctx, git, filepath.Join(root, "profile"), func(event backend.KernelEvent) { updates <- func() { a.receiveCoreEvent(event) } })
	if err != nil {
		t.Fatal(err)
	}
	a.core = core
	defer func() {
		a.close()
		if err := core.Close(); err != nil {
			t.Error(err)
		}
	}()
	added, err := core.AddRepositories(ctx, []string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	result, err := core.SelectRepository(ctx, added.AddedRepositories[0])
	if err != nil {
		t.Fatal(err)
	}
	a.applyCoreSnapshot(result.Snapshot)
	a.ready, a.commitCapable = true, true
	tt := ui.NewTester(a.view, 1180, 760)
	tt.SetTitleBar(ui.TitleBar{Height: 48, Right: 138})
	tt.SetLocale("en")
	settle := func(done func() bool) {
		t.Helper()
		deadline := time.After(20 * time.Second)
		for {
			loadsBefore := a.wb.graphSeq
			tt.Frame()
			if s := a.coreSnapshot.Selected; s != nil && s.Refreshing {
				if a.canSaveVersion() || a.wb.graphSeq != loadsBefore {
					t.Fatal("an unvalidated view enabled saving or reloaded the graph")
				}
				if a.wb.graphSnap != nil && !samePath(a.wb.graphSnap.RepoPath, s.Repository.Path) {
					t.Fatal("initial view retained another repository's graph")
				}
				if tt.HasText("No commits in this repository yet") {
					t.Fatal("loading the graph was presented as an empty repository")
				}
				saveDesignEvidence(t, tt, "repository-switch-refreshing.png")
			}
			if done() {
				return
			}
			select {
			case fn := <-updates:
				fn()
			case <-deadline:
				t.Fatal("workbench did not settle")
			}
		}
	}
	graphFor := func(path string) func() bool {
		return func() bool {
			return !a.wb.graphLoading && a.wb.graphSnap != nil && samePath(a.wb.graphSnap.RepoPath, path) &&
				len(a.wb.graphSnap.Graph.Commits) == 1 && a.wb.pendingRepoPath == "" && a.repo != nil && samePath(a.repo.Path, path)
		}
	}
	// The folded basic workbench reads no graph.
	for range 3 {
		tt.Frame()
	}
	if a.wb.graphSeq != 0 {
		t.Fatal("the folded basic workbench loaded the commit graph")
	}
	a.setProWorkbench(true)
	settle(graphFor(first))
	loads := a.wb.graphSeq
	if loads != 1 {
		t.Fatalf("first repository loaded its graph %d times", loads)
	}

	result, err = core.SetMessage(ctx, added.AddedRepositories[0], backend.KernelMessage{Summary: "draft only"})
	if err != nil {
		t.Fatal(err)
	}
	a.applyCoreSnapshot(result.Snapshot)
	tt.Frame()
	tt.Frame()
	if a.wb.graphSeq != loads {
		t.Fatal("a draft edit reloaded the commit graph")
	}

	a.selectCoreRepository(added.AddedRepositories[1])
	if !samePath(a.wb.pendingRepoPath, second) {
		t.Fatalf("chosen repository is not shown as selected at once: %q", a.wb.pendingRepoPath)
	}
	if _, ok := a.coreReference(); ok {
		t.Fatal("pending tab still targeted the previous repository")
	}
	pendingLoads := a.wb.graphSeq
	tt.Frame()
	if a.wb.graphSeq != pendingLoads {
		t.Fatal("pending switch restarted the old repository's graph")
	}
	revision := a.coreSnapshot.Revision
	stale := result.Snapshot
	stale.Revision = revision + 1
	a.applyCoreSnapshot(stale)
	if a.coreSnapshot.Revision != revision {
		t.Fatal("a late snapshot replaced the chosen tab")
	}
	settle(graphFor(second))
	if a.wb.graphSnap.Graph.Commits[0].Subject != "second start" {
		t.Fatalf("graph after switch shows %q", a.wb.graphSnap.Graph.Commits[0].Subject)
	}

	// A refresh started right after another supersedes it; the switch back
	// ends on the first repository's graph.
	a.refreshGitHuttBrGraph()
	a.selectCoreRepository(added.AddedRepositories[0])
	settle(graphFor(first))
	if a.wb.graphSnap.Graph.Commits[0].Subject != "first start" {
		t.Fatalf("graph after switching back shows %q", a.wb.graphSnap.Graph.Commits[0].Subject)
	}
	saveDesignEvidence(t, tt, "repository-switch-ready.png")
}
