package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func TestNotebookEditorCanCollapseCompletely(t *testing.T) {
	for _, size := range designEvidenceSizes {
		for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
			for _, dark := range []bool{false, true} {
				t.Run(fmt.Sprintf("%dx%d/%s/dark=%v", size[0], size[1], locale, dark), func(t *testing.T) {
					a := designEvidenceApp(t, time.Now(), "changes")
					a.openNote("budget.csv")
					settleDesignNotebook(a, nil)
					doc := a.notes().current
					doc.code.Buffer.Set("item,amount\ntransport,240\n")
					tt := designEvidenceTester(a, size[0], size[1], locale, dark)
					tx := locales.In(locale)
					hide := locales.Catalog.Format(locale, "editorHide", nil)
					show := locales.Catalog.Format(locale, "editorShow", nil)
					click := func(label string) {
						t.Helper()
						if err := tt.Click(label); err != nil {
							t.Fatal(err)
						}
					}
					before := visibleControl(t, tt, tx.ChangedFiles(), size[0], size[1])
					width, inspector := a.notebook.width, a.notebook.inspector
					click(hide)
					tt.Frame()
					if _, ok := tt.AccessByRole(ui.RoleTab, "budget.csv *"); ok {
						t.Fatal("collapsed editor still exposes a tab or keyboard target")
					}
					folded := visibleControl(t, tt, tx.ChangedFiles(), size[0], size[1])
					if folded.X > projectRailWidth+40 || folded.W < before.W+width-32 {
						t.Fatalf("editor left a blank column: before=%+v folded=%+v", before, folded)
					}
					visibleControl(t, tt, show, size[0], size[1])
					visibleControl(t, tt, tx.SaveVersion(), size[0], size[1])
					// A fully hidden editor must not leave the split's vertical
					// border touching the now full-width review content.
					image := tt.Image()
					x, y := int(folded.X), int(folded.Y+folded.H/2)
					if image.At(x, y) != image.At(x-2, y) {
						t.Fatal("hidden editor left a separator beside the review content")
					}
					saveDesignEvidence(t, tt, fmt.Sprintf("editor-hidden-%s-%d-dark-%v.png", locale, size[0], dark))
					// Apply the selected page as a kernel snapshot would; this
					// deterministic layout fixture has no live RPC consumer.
					a.tab, a.coreSnapshot.Selected.Section = historyTab, "history"
					tt.Frame()
					visibleControl(t, tt, show, size[0], size[1])
					visibleControl(t, tt, a.commits[0].Summary, size[0], size[1])
					a.tab, a.coreSnapshot.Selected.Section = changesTab, "changes"
					tt.Frame()
					click(show)
					tt.Frame()
					if a.notebook.width != width || a.notebook.inspector != inspector || a.notes().current != doc || !doc.dirty() || doc.code.Buffer.String() != "item,amount\ntransport,240\n" {
						t.Fatal("restoring the editor lost the buffer, active document or pane width")
					}
					visibleControl(t, tt, "budget.csv *", size[0], size[1])
					click(hide)
					a.openNote("budget.csv")
					tt.Frame()
					visibleControl(t, tt, hide, size[0], size[1])
					click(hide)
					a.reviewFile(0)
					tt.Frame()
					visibleControl(t, tt, hide, size[0], size[1])
				})
			}
		}
	}
}
