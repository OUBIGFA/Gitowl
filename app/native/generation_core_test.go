package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func TestCoreComposerActionsFitMinimumWorkspace(t *testing.T) {
	for _, tag := range []string{"en", "zh-Hans", "zh-Hant"} {
		t.Run(tag, func(t *testing.T) {
			a := newApp(nil, nil)
			defer a.close()
			a.core = &backend.Kernel{} // Production presentation, no kernel mutation.
			a.repo = &backend.Repository{ID: 1, Path: "C:/view-fixture"}
			a.ready = true
			for i := 0; i < 10000; i++ {
				a.included[fmt.Sprintf("file-%d.txt", i)] = true
			}
			// The minimum window also contains its project rail and canvas gutters.
			width := 900 - int(projectRailWidth) - 48
			tt := ui.NewTester(func(c *ui.Context) {
				setWorkspaceTheme(c)
				a.commitForm(c, locales.In(c.Locale()), float32(width))
			}, width, 620)
			tt.SetLocale(tag)
			tx := locales.In(tag)
			for _, open := range []bool{false, true} {
				a.descriptionOpen = open
				tt.Frame()
				model := visibleControl(t, tt, tx.GenerationModel()+" / "+tx.GenerationLanguage(), width, 620)
				if model.W < 100 {
					t.Fatalf("file count squeezed the model entry: %+v", model)
				}
				for _, label := range []string{tx.IncludedFiles(10000), tx.GenerateMessage(), tx.SaveVersion()} {
					visibleControl(t, tt, label, width, 620)
				}
			}
		})
	}
}

func TestComposerModelStaysInlineOnResize(t *testing.T) {
	for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
		t.Run(locale, func(t *testing.T) {
			a := newApp(nil, nil)
			defer a.close()
			a.core = &backend.Kernel{}
			a.repo = &backend.Repository{ID: 1, Path: "C:/view-fixture"}
			a.ready = true
			tx := locales.In(locale)
			commit := &backend.KernelCommitView{Mode: "manual"}
			a.coreSnapshot = &backend.KernelSnapshot{Selected: &backend.KernelSelected{CommitView: commit}}
			label := tx.GenerationModel() + " / " + tx.GenerationLanguage()
			tt := ui.NewTester(func(c *ui.Context) {
				setWorkspaceTheme(c)
				width, _ := c.Size()
				a.commitForm(c, tx, width)
			}, 620, 760)
			tt.SetLocale(locale)
			for _, size := range []struct {
				width int
				scale float32
			}{
				{620, 1}, {440, 1}, {360, 1}, {359, 1}, {264, 1}, {264, 1.25}, {360, 1.25}, {620, 1.25},
			} {
				width := size.width
				tt.SetSize(width, 760)
				tt.SetPreferences(ui.Preferences{TextScale: size.scale})
				for _, state := range []struct{ push, saving, generating, amend bool }{
					{}, {amend: true}, {push: true}, {saving: true}, {push: true, saving: true}, {push: true, generating: true},
				} {
					commit.Amending = state.amend
					a.windowPreferences.PushAfterCommit, a.savingVersion, a.generating = state.push, state.saving, state.generating
					action := tx.GenerateMessage()
					if state.generating {
						action = tx.StopGeneration()
					}
					tt.Frame()
					model := visibleControl(t, tt, label, width, 760)
					generate := visibleControl(t, tt, action, width, 760)
					arrow := visibleControl(t, tt, tx.SaveOptions(), width, 760)
					compact := float32(width) < 360*size.scale
					if model.Y != generate.Y || model.Y != arrow.Y || model.X+model.W+4 > generate.X || arrow.W < 26 ||
						compact && model.W != controlHeight || !compact && model.W < 80 {
						t.Fatalf("width=%d state=%+v model=%+v generate=%+v arrow=%+v", width, state, model, generate, arrow)
					}
				}
			}
		})
	}
}

func TestComposerModelIconOpensChoices(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	selection := backend.KernelProviderSelection{ProviderID: "source", ModelID: "model"}
	name := "Review assistant with a long model name"
	a.coreSnapshot.CommitGeneration = &backend.KernelGenerationSettings{
		Source: "custom", Selection: &selection, Language: "auto",
		Providers:     []backend.Provider{{ProviderSettings: backend.ProviderSettings{ID: selection.ProviderID}, Models: []backend.ProviderModel{{ID: selection.ModelID, Name: name, Enabled: true, Available: true}}}},
		EnabledModels: []backend.KernelEnabledProviderModel{{KernelProviderSelection: selection, ProviderName: "Local", ModelName: name}},
	}
	tt := designEvidenceTester(a, 900, 620, "en", false)
	tx := locales.In("en")
	label := tx.GenerationModel() + " / " + tx.GenerationLanguage()
	button, found := tt.AccessByRole(ui.RoleButton, label)
	if !found || button.Bounds.W != controlHeight || !strings.Contains(button.Value, name) {
		t.Fatalf("compact trigger lost the selected model: %+v", button)
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	saveDesignEvidence(t, tt, "model-open.png")
	for _, choice := range []string{tx.GenerationModel(), tx.GenerationLanguage()} {
		visibleControl(t, tt, choice, 900, 620)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if a.coreGenerationChoicesOpen {
		t.Fatal("Escape did not dismiss the model choices")
	}
	tt.Key(0, ui.KeyEnter)
	if !a.coreGenerationChoicesOpen {
		t.Fatal("Enter did not reopen the model choices")
	}
	tt.Key(0, ui.KeyEscape)
	if err := tt.Click(locales.Catalog.Format("en", "editorHide", nil)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	wide, found := tt.AccessByRole(ui.RoleButton, label)
	if !found || wide.Bounds.W <= controlHeight || wide.Value != button.Value {
		t.Fatalf("widening the pane did not restore the model caption: %+v", wide)
	}
	saveDesignEvidence(t, tt, "model-wide.png")
}

func TestCoreGenerationChoicesRestoreSavedCustomLanguage(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	a.core = &backend.Kernel{} // View-only; no business request is substituted or sent.
	a.ready = true
	a.coreSnapshot = &backend.KernelSnapshot{CommitGeneration: &backend.KernelGenerationSettings{Providers: []backend.Provider{}, EnabledModels: []backend.KernelEnabledProviderModel{}, Source: "custom", Language: "fr-CA"}}
	tt := ui.NewTester(func(c *ui.Context) { a.coreGenerationChoices(c, locales.In(c.Locale())) }, 900, 260)
	tt.SetLocale("en")
	tx := locales.In("en")
	field, ok := tt.AccessByRole(ui.RoleTextField, tx.GenerationLanguageTag())
	if !ok || field.Value != "fr-CA" || !a.generationLanguageCustom {
		t.Fatalf("the saved custom output language was hidden or lost: %+v", field)
	}
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("sr-Latn-RS")
	tt.Frame()
	if a.generationLanguageDraft != "sr-Latn-RS" || a.coreGenerationSettings().Language != "fr-CA" || a.generationConfig != nil {
		t.Fatal("a frame reset the unsaved input or changed the original language without Apply")
	}
}

func TestCoreGenerationChoicesFollowOriginalSourceNotInactiveCustomSelection(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	a.core = &backend.Kernel{}
	a.ready = true
	selection := backend.KernelProviderSelection{ProviderID: "view-fixture", ModelID: "model"}
	a.coreSnapshot = &backend.KernelSnapshot{CommitGeneration: &backend.KernelGenerationSettings{
		Providers:     []backend.Provider{{ProviderSettings: backend.ProviderSettings{ID: selection.ProviderID, Name: "Fixture source"}, Models: []backend.ProviderModel{{ID: selection.ModelID, Name: "Fixture model", Enabled: true, Available: true}}}},
		EnabledModels: []backend.KernelEnabledProviderModel{{KernelProviderSelection: selection, ProviderName: "Fixture source", ModelName: "Fixture model"}},
		Source:        "copilot", Selection: &selection, Language: "auto",
	}}
	tt := ui.NewTester(func(c *ui.Context) { a.coreGenerationChoices(c, locales.In(c.Locale())) }, 900, 260)
	tt.SetLocale("en")
	field, ok := tt.AccessByRole(ui.RolePopUpButton, locales.In("en").GenerationModel())
	if !ok || field.Value != locales.In("en").CopilotSettings() {
		t.Fatalf("inactive metadata changed the shown original source: %+v", field)
	}
}

func TestCoreComposerLocksOriginalAssistedLifetime(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	a.core = &backend.Kernel{}
	a.ready = true
	a.included["fixture.txt"] = true
	vm := &backend.KernelCommitView{}
	a.coreSnapshot = &backend.KernelSnapshot{Selected: &backend.KernelSelected{
		Repository:          backend.KernelRepository{KernelRepositoryReference: backend.KernelRepositoryReference{ID: 1, Path: "C:/view-fixture"}},
		GenerationAvailable: true, CommitView: vm,
	}}
	for _, kind := range []string{"preparing", "planning", "error", "closing"} {
		vm.Assisted = backend.KernelAssistedState{Kind: kind, Busy: true}
		if !a.composerLocked() || a.generationActionEnabled() {
			t.Fatalf("original %s ownership did not lock the draft and generator", kind)
		}
	}
	vm.Assisted.Busy = false
	if a.composerLocked() || !a.generationActionEnabled() {
		t.Fatal("released original ownership did not unlock the native composer")
	}
	a.core = nil
	vm.Assisted.Busy = true
	if a.composerLocked() {
		t.Fatal("research presentation was coupled to native commit metadata")
	}
	a.generating = true
	if !a.composerLocked() {
		t.Fatal("the original research generation lock was removed")
	}
}
