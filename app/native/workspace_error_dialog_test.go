package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

const divergentPullDiagnostic = "git pull: hint: You have divergent branches and need to specify how to reconcile them.\n" +
	"hint: You can do so by running one of the following commands sometime before\n" +
	"hint: your next pull:\n" +
	"hint:\n" +
	"hint:   git config pull.rebase false  # merge\n" +
	"hint:   git config pull.rebase true   # rebase\n" +
	"hint:   git config pull.ff only       # fast-forward only\n" +
	"hint:\n" +
	"hint: You can replace \"git config\" with \"git config --global\" to set a default\n" +
	"hint: preference for all repositories. You can also pass --rebase, --no-rebase,\n" +
	"hint: or --ff-only on the command line to override the configured default per\n" +
	"hint: invocation.\nfatal: Need to specify how to reconcile divergent branches."

func TestWorkspaceErrorDialogAlsoAppearsInHistory(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "history")
	tt := designEvidenceTester(a, 1180, 760, "en", false)
	a.statusErr = errors.New(divergentPullDiagnostic)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, locales.In("en").PopupErrorTitle()); !ok {
		t.Fatal("a remote failure is hidden while reading history")
	}
}

func TestWorkspaceErrorDialogPreservesFullDiagnostics(t *testing.T) {
	for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dark=%v", locale, dark), func(t *testing.T) {
				a := designEvidenceApp(t, time.Now(), "changes")
				tt := designEvidenceTester(a, 900, 620, locale, dark)
				tx := locales.In(locale)
				before := visibleControl(t, tt, tx.OpenFile("budget.csv"), 900, 620)
				a.statusErr = errors.New(divergentPullDiagnostic)
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleDialog, tx.PopupErrorTitle()); !ok {
					t.Fatal("a failed pull did not automatically open an error dialog")
				}
				details := visibleControl(t, tt, tx.FullErrorDetails(), 900, 620)
				if details.W < 600 || details.H < 240 {
					t.Fatalf("diagnostics still use a cramped inline field: %+v", details)
				}
				visibleControl(t, tt, tx.Close(), 900, 620)
				saveDesignEvidence(t, tt, fmt.Sprintf("pull-error-%s-dark-%v.png", locale, dark))
				if err := tt.Click(tx.FullErrorDetails()); err != nil {
					t.Fatal(err)
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Key(ui.Cmd, ui.KeyC)
				if tt.Clipboard() != tx.FailedStatus(divergentPullDiagnostic) {
					t.Fatal("the full original diagnostic was truncated or rewritten")
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleDialog, tx.PopupErrorTitle()); ok {
					t.Fatal("dismissed diagnostics reopened on an unchanged frame")
				}
				after := visibleControl(t, tt, tx.OpenFile("budget.csv"), 900, 620)
				if after.Y-before.Y > 56 || after.W != before.W {
					t.Fatalf("error text displaced the file list: before=%+v after=%+v", before, after)
				}
				if err := tt.Click(tx.ErrorDetails()); err != nil {
					t.Fatal(err)
				}
				visibleControl(t, tt, tx.FullErrorDetails(), 900, 620)
				if err := tt.Click(tx.Close()); err != nil {
					t.Fatal(err)
				}
				a.statusErr = nil
				tt.Frame()
				a.statusErr = errors.New(divergentPullDiagnostic)
				tt.Frame()
				visibleControl(t, tt, tx.FullErrorDetails(), 900, 620)
				if err := tt.Click(tx.Close()); err != nil {
					t.Fatal(err)
				}
				// A different failure must alert again; inspecting it never retries Git.
				a.statusErr = errors.New(strings.Repeat("long diagnostic line\n", 1000) + "final recovery instruction")
				tt.Frame()
				if err := tt.Click(tx.FullErrorDetails()); err != nil {
					t.Fatal(err)
				}
				tt.Key(ui.Cmd, ui.KeyEnd)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Key(ui.Cmd, ui.KeyC)
				if tt.Clipboard() != tx.FailedStatus(a.statusErr.Error()) || a.commitSummary != "调整湖区两日行程" || !a.included["budget.csv"] || a.coreRemotePending {
					t.Fatal("error inspection lost text, changed the draft or started a remote operation")
				}
			})
		}
	}
}
