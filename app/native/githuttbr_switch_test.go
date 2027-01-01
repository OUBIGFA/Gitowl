package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func TestWorkbenchNavigationMenu(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	app := designEvidenceApp(t, now, "changes")
	populateRichWorkbenchState(app, now)
	tester := designEvidenceTester(app, 900, 620, "zh-Hans", false)
	app.wb.repoSwitcherQuery = "previous"
	app.executeWorkbenchAction("show-repository-list")
	tester.Frame()
	tester.Advance(time.Second)
	if !app.wb.repoSwitcherOpen || app.wb.repoSwitcherQuery != "" {
		t.Error("Ctrl+T did not open a fresh repository switcher")
	}
	saveDesignEvidence(t, tester, "menu-switcher.png")
	app.wb.repoSwitcherOpen = false
	tester.Frame()
	app.executeWorkbenchAction("compare-to-branch")
	tester.Frame()
	tester.Advance(time.Second)
	if app.wb.activePage != wbPageCompare || !app.wb.proOpen {
		t.Error("comparison menu did not reveal the comparison page")
	}
	visibleControl(t, tester, nativeDialogLabel("zh-Hans", "workbench.compareRun"), 900, 620)
	saveDesignEvidence(t, tester, "menu-compare.png")
}

func TestPendingRepositoryTabStaysVisible(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	a.ensureWorkbenchInitialized()
	snapshot := &backend.KernelSnapshot{}
	for index := 0; index < 9; index++ {
		name := fmt.Sprintf("%d-very-long-repository-name-for-the-tab-bar", index)
		snapshot.Repositories = append(snapshot.Repositories, backend.KernelRepository{
			Name: name, Local: &backend.KernelRepositoryLocal{ChangedFiles: 127},
			KernelRepositoryReference: backend.KernelRepositoryReference{ID: index + 1, Path: filepath.Join("C:/fixture", name)},
		})
	}
	a.coreSnapshot = snapshot
	for _, locale := range []string{"zh-Hans", "zh-Hant", "en"} {
		for _, width := range []int{620, 721, 722, 900, 1021, 1022, 1180, 1920} {
			for _, dark := range []bool{false, true} {
				tester := ui.NewTester(func(c *ui.Context) {
					setWorkspaceTheme(c)
					a.githuttbrRepoTabBar(c, locales.In(c.Locale()), workspaceColorsFor(c), float32(width))
				}, width, 48)
				tester.SetTitleBar(ui.TitleBar{Height: 48, Right: 138})
				tester.SetLocale(locale)
				tester.SetDark(dark)
				if dark {
					tester.SetPreferences(ui.Preferences{TextScale: 1.25})
				}
				for _, index := range []int{8, 0, 4} {
					repo := snapshot.Repositories[index]
					a.wb.pendingRepoPath = repo.Path
					tester.Frame()
					tab, found := tester.AccessByRole(ui.RoleButton, repo.Name)
					add, _ := tester.AccessByRole(ui.RoleButton, locales.In(locale).OpenRepository())
					switcher, _ := tester.AccessByRole(ui.RoleButton, nativeDialogLabel(locale, "workbench.repoSwitcher"))
					palette, _ := tester.AccessByRole(ui.RoleButton, nativeDialogLabel(locale, "workbench.commandPalette"))
					const rounding = 0.001
					if !found || tab.Value != locales.In(locale).CurrentPage() || tab.Bounds.W < 72 || tab.Bounds.X+tab.Bounds.W+4 > add.Bounds.X+rounding ||
						add.Bounds.W < compactHeight-rounding || add.Bounds.X+add.Bounds.W+4 > switcher.Bounds.X+rounding || switcher.Bounds.W < compactHeight-rounding ||
						switcher.Bounds.X+switcher.Bounds.W+4 > palette.Bounds.X+rounding || palette.Bounds.W < compactHeight-rounding || palette.Bounds.X+palette.Bounds.W > float32(width-138-12)+rounding {
						t.Fatalf("%s/%d/%d dark=%v: tab %+v add %+v switcher %+v palette %+v", locale, width, index, dark, tab.Bounds, add.Bounds, switcher.Bounds, palette.Bounds)
					}
					if index == 8 {
						saveDesignEvidence(t, tester, fmt.Sprintf("pending-%s-%d-%v.png", locale, width, dark))
					}
				}
			}
		}
	}
}

func TestRepositoryTabsFollowImportAndCreation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "empty.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := backend.NewNativeKernel(ctx, git, filepath.Join(root, "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer kernel.Close()
	var paths []string
	for _, name := range []string{"api", "desktop", "client", "web", "tools", "mobile", "imported-project"} {
		path := filepath.Join(root, name)
		if out, err := exec.Command(git, "init", "-b", "main", path).CombinedOutput(); err != nil {
			t.Fatalf("%s %v", out, err)
		}
		paths = append(paths, path)
	}
	added, err := kernel.AddRepositories(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := kernel.SelectRepository(ctx, added.AddedRepositories[6])
	if err != nil {
		t.Fatal(err)
	}
	app := newApp(nil, nil)
	defer app.close()
	app.core = kernel
	app.ensureWorkbenchInitialized()
	check := func(result backend.KernelResult, name string) {
		t.Helper()
		app.wb.activePage = wbPageMission
		app.applyCoreSnapshot(result.Snapshot)
		if app.repo == nil || app.repo.Name != name || app.wb.activePage == wbPageMission {
			t.Errorf("expected %s workspace, got %v on %s", name, app.repo, app.wb.activePage)
		}
		for _, width := range []int{680, 900, 1180} {
			tester := ui.NewTester(func(c *ui.Context) {
				setWorkspaceTheme(c)
				app.githuttbrRepoTabBar(c, locales.In(c.Locale()), workspaceColorsFor(c), float32(width))
			}, width, 48)
			tester.SetTitleBar(ui.TitleBar{Height: 48, Right: 138})
			tester.SetLocale("en")
			tester.Frame()
			if bounds, found := tester.Find(name); !found || bounds.W <= 0 || bounds.X+bounds.W > float32(width-138) {
				t.Errorf("%s tab not visible at %d: %+v", name, width, bounds)
			}
			saveDesignEvidence(t, tester, fmt.Sprintf("tabs-%s-%d.png", name, width))
		}
	}
	check(selected, "imported-project")
	opened, err := kernel.ExecuteMenu(ctx, "new-repository")
	if err != nil {
		t.Fatal(err)
	}
	created, err := kernel.ReplyPopup(ctx, backend.KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save", Values: map[string]any{"path": root, "name": "new-project"}})
	if err != nil {
		t.Fatal(err)
	}
	check(created, "new-project")
}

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

	a.wb.composerAmend = true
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
	if !a.wb.composerAmend {
		t.Fatal("a draft edit cleared the amend selection")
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
	if a.wb.composerAmend {
		t.Fatal("the new repository inherited the previous amend selection")
	}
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
