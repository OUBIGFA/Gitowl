package main

import (
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Menu, palette and toolbar share one dispatch boundary. Editing actions stay
// with the visible native editor, while Git actions retain the owner's queue.
func (a *app) executeWorkbenchAction(id string) {
	switch id {
	case "show-repository-list":
		a.wb.repoSwitcherOpen = true
		a.wb.repoSwitcherQuery = ""
		return
	case "compare-to-branch":
		if a.repo != nil && a.wb.pendingRepoPath == "" {
			a.openWorkbenchPage(wbPageCompare)
		}
		return
	case "remove-repository", "discard-all-changes", "squash-and-merge-branch":
		if a.wb.pendingRepoPath != "" {
			return
		}
	case "all-actions":
		a.notebook.actionsOpen = true
		return
	}
	if a.repo != nil {
		d := a.notes().current
		if id == "close-file" && a.reviewingFile {
			a.backFromReview()
			return
		}
		if id == "find-in-file" && a.reviewingFile && a.preview != nil && len(a.preview.patches) > 0 {
			a.preview.patches[0].state.Run(editor.Find)
			return
		}
		if d != nil && !a.reviewingFile {
			if d.diff != nil {
				switch id {
				case "find-in-file":
					d.diff.patches[d.diff.activePatch].state.Run(editor.Find)
					return
				case "close-file":
					a.notes().close(d)
					return
				case "save-file", "replace-in-file", "go-to-line":
					return
				}
			}
			switch id {
			case "find-in-file":
				d.run(editor.Find)
				return
			case "replace-in-file":
				if !d.readOnly {
					d.run(editor.FindReplace)
				}
				return
			case "go-to-line":
				d.run(editor.GoToLine)
				return
			case "save-file":
				a.saveNote(d)
				return
			case "close-file":
				if d.dirty() || d.saving {
					a.notebook.closing = d
				} else {
					a.notes().close(d)
				}
				return
			}
		}
	}
	if id == "find-in-file" {
		id = "show-filter"
	}
	if strings.HasSuffix(id, "-in-file") || id == "go-to-line" || id == "save-file" || id == "close-file" {
		return
	}
	if a.core == nil || a.closed {
		return
	}
	core, ctx := a.core, a.ctx
	a.queueCore(nativeOperation{call: func() (backend.KernelResult, error) { return core.ExecuteMenu(ctx, id) }, complete: func(_ backend.KernelResult, err error) { a.openErr = err }})
}

func (a *app) workbenchActionsDialog(c *ui.Context) {
	n := &a.notebook
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) {
		n.actionsOpen = true
	}
	if !n.actionsOpen {
		return
	}
	ui.Modal(c.Key("workbench-actions"), &n.actionsOpen, func() {
		search := ui.SearchField(c.Key("action-query"), &n.actionQuery).Label(bookLabel(c, "SearchActions")).Placeholder(bookLabel(c, "SearchActions")).FillWidth().AutoFocus().OnChange(func() { n.actionIndex = 0 })
		query := strings.ToLower(strings.TrimSpace(n.actionQuery))
		var items []backend.KernelMenuItem
		var collect func([]backend.KernelMenuItem)
		collect = func(source []backend.KernelMenuItem) {
			for _, item := range source {
				if item.Type == "submenu" {
					collect(item.Items)
				} else if item.Visible && item.Role == "" && item.Type != "separator" {
					items = append(items, item)
				}
			}
		}
		if a.coreSnapshot != nil {
			collect(a.coreSnapshot.Menu.Items)
		}
		filtered := items[:0]
		for _, item := range items {
			if item.ID != "all-actions" && strings.Contains(strings.ToLower(nativeMenuLabel(item, c.Locale())+" "+item.ID), query) {
				filtered = append(filtered, item)
			}
		}
		n.actionIndex = max(0, min(n.actionIndex, len(filtered)-1))
		if search.Shortcut(0, ui.KeyDown) {
			n.actionIndex = min(n.actionIndex+1, len(filtered)-1)
			n.actionList.list().ScrollIntoView(n.actionIndex)
		}
		if search.Shortcut(0, ui.KeyUp) {
			n.actionIndex = max(0, n.actionIndex-1)
			n.actionList.list().ScrollIntoView(n.actionIndex)
		}
		choose := func(i int) {
			if i >= 0 && i < len(filtered) && filtered[i].Enabled {
				n.actionsOpen = false
				a.executeWorkbenchAction(filtered[i].ID)
			}
		}
		search.OnSubmit(func() { choose(n.actionIndex) })
		n.actionList.list().Key = func(i int) any { return filtered[i].ID }
		ui.List(c.Key("action-results"), n.actionList.list(), len(filtered), func(i int) {
			item := filtered[i]
			button := quietButton(c.Key(item.ID), nativeMenuLabel(item, c.Locale()), "").FillWidth().Justify(ui.Start).Disabled(!item.Enabled).OnClick(func() { choose(i) })
			if i == n.actionIndex {
				button.Background(c.Theme().SurfacePressed)
			}
		}).FillWidth().Height(360)
		quietButton(c, bookLabel(c, "Close"), "").OnClick(func() { n.actionsOpen = false })
	}).Width(520).MaxWidthPercent(94).Padding(20).Gap(12)
}
