package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/egoist/mygo/ui"
)

func TestWorkbenchOperationFormsUseRealOwnerAndFitSmallWindow(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "empty"))
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = repo
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s %v", args, data, err)
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "Fixture")
	run("config", "user.email", "fixture@example.invalid")
	run("commit", "--allow-empty", "-m", "base")
	run("branch", "other")
	run("commit", "--allow-empty", "-m", "next")
	core, err := backend.NewNativeKernel(ctx, git, filepath.Join(root, "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	added, err := core.AddRepositories(ctx, []string{repo})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = core.SelectRepository(ctx, added.AddedRepositories[0]); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"pull-options", "merge-options", "rebase-branch", "undo-commit", "save-shelf"} {
		result, err := core.ExecuteMenu(ctx, id)
		if err != nil {
			t.Fatal(id, err)
		}
		popup := result.Snapshot.CurrentPopup
		if !nativeDialogValid(popup) {
			t.Fatalf("invalid production form %s: %+v", id, popup)
		}
		for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
			for _, dark := range []bool{false, true} {
				var replies []backend.KernelPopupReply
				var closes []int
				tt := dialogTester(popup, &nativeDialogForm{}, locale, 900, 620, &replies, &closes)
				tt.SetDark(dark)
				tt.Frame()
				for _, action := range popup.Actions {
					if !nativeDialogFooterAction(action) {
						continue
					}
					label := nativeDialogLabel(locale, action.LabelKey)
					info, ok := tt.AccessByRole(ui.RoleButton, label)
					if !ok || info.Offscreen || info.Bounds.Y+info.Bounds.H > 620 {
						t.Fatalf("%s/%s clipped %s: %+v", id, locale, label, info)
					}
				}
				for _, text := range tt.Texts() {
					if strings.Contains(text, "dialogLabel_") || strings.Contains(text, "native.strategy.") {
						t.Fatalf("%s/%s untranslated %s", id, locale, text)
					}
				}
				saveDesignEvidence(t, tt, fmt.Sprintf("operation-%s-%s-%v.png", id, locale, dark))
			}
		}
		if _, err = core.ClosePopup(ctx, *popup.ID); err != nil {
			t.Fatal(err)
		}
	}
}
