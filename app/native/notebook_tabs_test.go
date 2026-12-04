package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func TestNotebookTabCloseKeepsOtherDocumentAndUnsavedChanges(t *testing.T) {
	for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
		t.Run(locale, func(t *testing.T) {
			a := designEvidenceApp(t, time.Now(), "changes")
			a.openNote("budget.csv")
			settleDesignNotebook(a, nil)
			first := a.notes().current
			a.openNote(filepath.FromSlash("photos/day-one/readme.txt"))
			settleDesignNotebook(a, nil)
			second := a.notes().current
			// The layout fixture has no live Git owner. Exercise real file
			// saving without asking its static kernel snapshot to refresh Git.
			a.coreSnapshot.Selected = nil
			tt := designEvidenceTester(a, 1180, 760, locale, false)
			closeFirst := locales.Catalog.Format(locale, "editorClose", nil) + " " + first.name
			// Closing an inactive tab must neither activate it nor close the
			// currently edited file; dirty content still needs a decision.
			first.code.Buffer.Set("unsaved edit\n")
			tt.Frame()
			if err := tt.Click(closeFirst); err != nil {
				t.Fatal(err)
			}
			if a.notebook.closing != first || a.notes().current != second || len(a.notes().docs) != 2 {
				t.Fatal("closing an inactive dirty tab changed the active file or skipped confirmation")
			}
			if err := tt.Click(locales.Catalog.Format(locale, "editorCancel", nil)); err != nil {
				t.Fatal(err)
			}
			if a.notebook.closing != nil || !first.dirty() || a.notes().current != second {
				t.Fatal("cancel did not preserve both documents")
			}
			if err := tt.Click(closeFirst); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click(locales.Catalog.Format(locale, "editorSave", nil)); err != nil {
				t.Fatal(err)
			}
			settleDesignNotebook(a, tt)
			data, err := os.ReadFile(filepath.Join(a.repo.Path, first.name))
			if err != nil || string(data) != "unsaved edit\n" || a.notes().current != second || len(a.notes().docs) != 1 {
				t.Fatalf("save-and-close did not close only its target: data=%q error=%v", data, err)
			}
			if err := tt.Click(locales.Catalog.Format(locale, "editorClose", nil) + " " + second.name); err != nil {
				t.Fatal(err)
			}
			if a.notes().current != nil || len(a.notes().docs) != 0 || a.notebook.closing != nil {
				t.Fatal("clean final tab did not close directly")
			}
		})
	}
}

func TestNotebookTabCloseStaysInsideTabAndKeyboardReachable(t *testing.T) {
	for _, size := range designEvidenceSizes {
		for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
			for _, dark := range []bool{false, true} {
				t.Run(fmt.Sprintf("%dx%d/%s/dark=%v", size[0], size[1], locale, dark), func(t *testing.T) {
					a := designEvidenceApp(t, time.Now(), "changes")
					a.openNote("budget.csv")
					settleDesignNotebook(a, nil)
					tt := designEvidenceTester(a, size[0], size[1], locale, dark)
					tab, ok := tt.AccessByRole(ui.RoleTab, "budget.csv")
					if !ok {
						t.Fatal("file tab is absent from accessibility")
					}
					label := locales.Catalog.Format(locale, "editorClose", nil) + " budget.csv"
					close := visibleControl(t, tt, label, size[0], size[1])
					if close.Y != tab.Bounds.Y || close.H != tab.Bounds.H || close.X < tab.Bounds.X+tab.Bounds.W {
						t.Fatalf("close action is not beside its tab title: tab=%+v close=%+v", tab.Bounds, close)
					}
					saveDesignEvidence(t, tt, fmt.Sprintf("tab-close-%s-%d-dark-%v.png", locale, size[0], dark))
					tt.ClickAt(tab.Bounds.X+tab.Bounds.W/2, tab.Bounds.Y+tab.Bounds.H/2)
					tt.Key(0, ui.KeyTab)
					tt.Key(0, ui.KeyEnter)
					if len(a.notes().docs) != 0 {
						t.Fatal("Tab then Enter did not close the focused file tab")
					}
				})
			}
		}
	}
}

func TestNotebookTabDiscardAndReviewClose(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "review")
	a.openNote("budget.csv")
	settleDesignNotebook(a, nil)
	doc := a.notes().current
	doc.code.Buffer.Set("discard this edit")
	a.reviewingFile = true
	tt := designEvidenceTester(a, 1180, 760, "en", false)
	// Clicking the selected review tab keeps it open; only its close button
	// returns to the editor, without disposing its unsaved document.
	file, _, _ := a.currentFile()
	tab, ok := tt.AccessByRole(ui.RoleTab, filepath.Base(file.Path))
	if !ok {
		t.Fatal("review tab missing")
	}
	tt.ClickAt(tab.Bounds.X+tab.Bounds.W/2, tab.Bounds.Y+tab.Bounds.H/2)
	if !a.reviewingFile {
		t.Fatal("selecting review closed the tab")
	}
	if err := tt.Click("Close " + locales.In("en").Changes()); err != nil {
		t.Fatal(err)
	}
	if a.reviewingFile || a.notes().current != doc || !doc.dirty() {
		t.Fatal("closing review lost the editor state")
	}
	if err := tt.Click("Close budget.csv"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(locales.Catalog.Format("en", "editorDiscard", nil)); err != nil {
		t.Fatal(err)
	}
	if a.notebook.closing != nil || a.notes().current != nil || len(a.notes().docs) != 0 {
		t.Fatal("discard left the tab or confirmation open")
	}
	data, err := os.ReadFile(filepath.Join(a.repo.Path, "budget.csv"))
	if err != nil || string(data) != "item,amount\ntransport,120\n" {
		t.Fatalf("discard wrote to disk: %q, %v", data, err)
	}
}

func TestNotebookQuitPromptCancelAndDiscard(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	a.openNote("budget.csv")
	settleDesignNotebook(a, nil)
	doc := a.notes().current
	doc.code.Buffer.Set("keep until explicitly discarded")
	quits := 0
	a.requestQuit = func() { quits++ }
	a.notebook.quitPrompt = true
	tt := designEvidenceTester(a, 1180, 760, "en", false)
	if err := tt.Click(locales.Catalog.Format("en", "editorCancel", nil)); err != nil {
		t.Fatal(err)
	}
	if a.notebook.quitPrompt || quits != 0 || !doc.dirty() {
		t.Fatal("cancel did not keep unsaved content and cancel quitting")
	}
	a.notebook.quitPrompt = true
	tt.Frame()
	if err := tt.Click(locales.Catalog.Format("en", "editorDiscard", nil)); err != nil {
		t.Fatal(err)
	}
	if a.notebook.quitPrompt || !a.notebook.discardQuit || quits != 1 {
		t.Fatal("discard did not dismiss the prompt and request quitting exactly once")
	}
}
