package backend

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNativeWorkbenchOperationsOrganizationAndShelf(t *testing.T) {
	k, ref, shas := historyStatisticsFixture(t, 3)
	ctx := context.Background()
	menu := func(kind, id, key string) KernelResult {
		t.Helper()
		state := k.native.snapshot()
		for _, m := range state.Workspace.Menus {
			if m.Target.Kind == kind && m.Target.ID == id {
				for i, item := range m.Items {
					if item.LabelKey == key {
						r, e := k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "menu", Target: m.Target, Lease: m.Lease, MenuPath: []int{i}})
						if e != nil {
							t.Fatal(e)
						}
						return r
					}
				}
			}
		}
		t.Fatal("missing action", key)
		return KernelResult{}
	}
	opened := menu("commit", shas[1], "native.resetCommit")
	result, err := k.ReplyPopup(ctx, KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save", Values: map[string]any{"strategy": "soft"}})
	if err != nil || *result.Snapshot.Selected.HeadSHA != shas[1] {
		t.Fatalf("reset failed %v", err)
	}
	data, err := os.ReadFile(filepath.Join(ref.Path, "file.txt"))
	if err != nil || string(data) != "line 2\n" {
		t.Fatal("soft reset lost working edits")
	}
	opened, err = k.ExecuteMenu(ctx, "save-shelf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save", Values: map[string]any{"name": "saved changes", "keep": true}}); err != nil {
		t.Fatal(err)
	}
	opened, err = k.ExecuteMenu(ctx, "show-shelves")
	if err != nil {
		t.Fatal(err)
	}
	if len(opened.Snapshot.CurrentPopup.Fields[0].Choices) != 1 {
		t.Fatal("saved shelf unavailable")
	}
	if _, err = k.ClosePopup(ctx, *opened.Snapshot.CurrentPopup.ID); err != nil {
		t.Fatal(err)
	}
	if err = k.native.repositoryOrganize(ref); err != nil {
		t.Fatal(err)
	}
	k.native.publish()
	opened.Snapshot = k.native.snapshot()
	result, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save", Values: map[string]any{"alias": "Workbench", "groups": "work, personal, work"}})
	if err != nil || result.Snapshot.Selected.Repository.Alias == nil || *result.Snapshot.Selected.Repository.Alias != "Workbench" || !slices.Equal(result.Snapshot.Selected.Repository.Groups, []string{"work", "personal"}) {
		t.Fatalf("organization: %v %+v", err, result.Snapshot.Selected.Repository)
	}
	stored, err := k.native.store.Repositories(ctx)
	if err != nil || !slices.Equal(stored[0].Groups, []string{"work", "personal"}) {
		t.Fatal("groups not persisted")
	}
}

func TestNativeFetchAllKeepsDraftAndReportsEachRepository(t *testing.T) {
	k, ref, _ := historyStatisticsFixture(t, 1)
	ctx := context.Background()
	if _, err := k.SetMessage(ctx, ref, KernelMessage{Summary: "retained draft"}); err != nil {
		t.Fatal(err)
	}
	remote := filepath.Join(t.TempDir(), "remote.git")
	if _, err := k.native.git.Global(ctx, "clone", "--bare", ref.Path, remote); err != nil {
		t.Fatal(err)
	}
	if _, err := k.native.current.Run(ctx, nil, "remote", "add", "origin", remote); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "missing-remote")
	if _, err := k.native.current.Run(ctx, nil, "remote", "add", "bad", bad); err != nil {
		t.Fatal(err)
	}
	result, err := k.ExecuteMenu(ctx, "fetch-all")
	if err == nil || !strings.Contains(err.Error(), "missing-remote") {
		t.Fatal("failed remote not reported", err)
	}
	if result.Snapshot.Selected.Message.Summary != "retained draft" || result.Snapshot.Selected.Repository.Path != ref.Path {
		t.Fatal("batch fetch changed selection or draft")
	}
	if _, err := k.native.current.Run(ctx, nil, "rev-parse", "--verify", "refs/remotes/origin/main"); err != nil {
		t.Fatal("one failed remote prevented healthy fetch", err)
	}
}

func TestNativeNestedRepositoryDiscoveryDoesNotAutoImport(t *testing.T) {
	k, ref := nativeRepositoryFixture(t)
	ctx := context.Background()
	child := filepath.Join(ref.Path, "nested")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := k.native.git.Init(ctx, child); err != nil {
		t.Fatal(err)
	}
	result, err := k.ExecuteMenu(ctx, "discover-repositories")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Snapshot.Repositories) != 1 {
		t.Fatal("discovery imported without selection")
	}
	popup := result.Snapshot.CurrentPopup
	if len(popup.Fields) != 1 || popup.Fields[0].ID != child {
		t.Fatal("wrong discovery list")
	}
	result, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: *popup.ID, Action: "save", Values: map[string]any{child: true}})
	if err != nil || len(result.Snapshot.Repositories) != 2 || result.Snapshot.Selected.Repository.Path != ref.Path {
		t.Fatal("nested import changed active repository", err)
	}
}

func TestNativeWorktreeLockAndRemovalProtectDirtyFiles(t *testing.T) {
	k, ref, _ := historyStatisticsFixture(t, 1)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "linked")
	if _, err := k.native.current.Run(ctx, nil, "worktree", "add", "-b", "linked", path); err != nil {
		t.Fatal(err)
	}
	if _, err := k.RefreshRepository(ctx, ref); err != nil {
		t.Fatal(err)
	}
	action := func(key string) (KernelResult, error) {
		state := k.native.snapshot()
		for _, m := range state.Workspace.Menus {
			if m.Target.Kind != "worktree" || m.Target.ID != path {
				continue
			}
			for i, item := range m.Items {
				if item.LabelKey == key {
					return k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "menu", Target: m.Target, Lease: m.Lease, MenuPath: []int{i}})
				}
			}
		}
		return KernelResult{}, fmt.Errorf("missing action %s", key)
	}
	if _, err := action("native.lockWorktree"); err != nil {
		t.Fatal(err)
	}
	if _, err := action("native.unlockWorktree"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "dirty.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	opened, err := action("native.removeWorktree")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save"}); err == nil {
		t.Fatal("removed dirty worktree")
	}
	if data, err := os.ReadFile(filepath.Join(path, "dirty.txt")); err != nil || string(data) != "keep" {
		t.Fatal("worktree content lost")
	}
}
