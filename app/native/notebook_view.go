package main

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rich "github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/editor"
	arclang "github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/i18n"
	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

type notebookNode struct {
	name   string
	depth  int
	folder bool
}
type notebookProject struct {
	sortByTime, descending bool
	docs                   []*notebookDocument
	current                *notebookDocument
	expanded               map[string]bool
	rows                   []notebookNode
	list                   nativeListState
	treeGeneration         uint64
	treeCancel             context.CancelFunc
	treeLoading            bool
	treeInitialized        bool
	openGeneration         uint64
	opening                bool
}
type notebookWorkspace struct {
	projects                                                    map[string]*notebookProject
	projectPicker, searchOpen, outline, quitPrompt, discardQuit bool
	closing                                                     *notebookDocument
	err                                                         error
	saving                                                      int
	width                                                       float32
	// inspector is the right pane's remembered width, zero for the default
	// share; shown and total are what the last frame laid out, so a divider
	// move is told from a window resize, which keeps the pane's width.
	inspector, shown, total float32
	editorHidden            bool
	search                  notebookSearch
	fileHistory             notebookFileHistory
	reload                  *notebookDocument
	actionsOpen             bool
	actionQuery             string
	actionIndex             int
	actionList              nativeListState
	conflict                notebookConflict
}

func (a *app) notes() *notebookProject {
	root := a.repo.Path
	if a.notebook.projects == nil {
		a.notebook.projects = map[string]*notebookProject{}
	}
	p := a.notebook.projects[root]
	if p == nil {
		p = &notebookProject{expanded: map[string]bool{".": true}}
		a.notebook.projects[root] = p
	}
	return p
}
func (p *notebookProject) load(root string) error {
	return p.loadContext(context.Background(), root)
}

func (p *notebookProject) loadContext(ctx context.Context, root string) error {
	tree, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer tree.Close()
	var rows []notebookNode
	var visit func(string, int) error
	visit = func(parent string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := tree.Open(parent)
		if err != nil {
			return err
		}
		entries, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			return err
		}
		// Sort siblings before descending so folders always retain their children.
		type entry struct {
			name, folded string
			folder       bool
			modified     time.Time
		}
		children := make([]entry, 0, len(entries))
		for _, item := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if strings.EqualFold(item.Name(), ".git") || item.Type()&os.ModeSymlink != 0 {
				continue
			}
			e := entry{name: item.Name(), folded: strings.ToLower(item.Name()), folder: item.IsDir()}
			if p.sortByTime {
				info, err := item.Info()
				if err != nil {
					return err
				}
				e.modified = info.ModTime()
			}
			children = append(children, e)
		}
		slices.SortFunc(children, func(a, b entry) int {
			if a.folder != b.folder {
				if a.folder {
					return -1
				}
				return 1
			}
			if p.descending {
				a, b = b, a
			}
			if order := a.modified.Compare(b.modified); order != 0 {
				return order
			}
			if order := strings.Compare(a.folded, b.folded); order != 0 {
				return order
			}
			return strings.Compare(a.name, b.name)
		})
		for _, e := range children {
			name := filepath.Join(parent, e.name)
			rows = append(rows, notebookNode{name, depth, e.folder})
			if e.folder && p.expanded[name] {
				if err := visit(name, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(".", 0); err != nil {
		return err
	}
	p.rows = rows
	return nil
}

// Filesystem traversal and sorting run off the UI thread. A newer expand/sort
// request replaces the pending result, while failures retain the current tree.
func (a *app) reloadNotebookTree(p *notebookProject, root string, byTime, descending bool) {
	if p.treeCancel != nil {
		p.treeCancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	p.treeCancel = cancel
	p.treeGeneration++
	generation := p.treeGeneration
	p.treeLoading = true
	p.treeInitialized = true
	input := notebookProject{expanded: maps.Clone(p.expanded), sortByTime: byTime, descending: descending}
	go func() {
		defer cancel()
		err := input.loadContext(ctx, root)
		a.update(func() {
			if a.closed || p.treeGeneration != generation {
				return
			}
			p.treeLoading = false
			if err == nil {
				p.rows, p.sortByTime, p.descending = input.rows, byTime, descending
			}
			if a.repo != nil && a.repo.Path == root {
				a.notebook.err = err
			}
		})
	}()
}

func (a *app) openNote(name string) {
	a.notebook.editorHidden = false
	if a.core != nil {
		a.ensureWorkbenchInitialized()
		a.wb.diffPath = ""
		a.openWorkbenchPage(wbPageEditor)
	}
	p := a.notes()
	p.openGeneration++
	generation := p.openGeneration
	for _, d := range p.docs {
		if d.name == name && d.sourceRevision == "" && !d.readOnly {
			p.current = d
			p.opening = false
			a.backFromReview()
			a.notebook.err = nil
			return
		}
	}
	root := a.repo.Path
	p.opening = true
	go func() {
		d, err := openNotebookDocument(root, name)
		a.update(func() {
			if a.closed || p.openGeneration != generation {
				return
			}
			p.opening = false
			if err == nil {
				p.docs = append(p.docs, d)
				p.current = d
			}
			if a.repo != nil && a.repo.Path == root {
				a.notebook.err = err
				if err == nil {
					a.backFromReview()
				}
			}
		})
	}()
}
func (p *notebookProject) close(d *notebookDocument) {
	if i := slices.Index(p.docs, d); i >= 0 {
		if d.cancelImages != nil {
			d.cancelImages()
		}
		p.docs = slices.Delete(p.docs, i, i+1)
		if p.current == d {
			p.current = nil
			if len(p.docs) > 0 {
				p.current = p.docs[min(i, len(p.docs)-1)]
			}
		}
	}
}
func (a *app) saveNote(d *notebookDocument) { a.saveNoteThen(d, nil) }

func (a *app) saveNoteThen(d *notebookDocument, complete func(bool)) {
	if d == nil || d.saving {
		return
	}
	if !d.dirty() {
		if complete != nil {
			complete(true)
		}
		return
	}
	data, original := d.bytes(), d.original
	root, name := d.root, d.name
	d.saving = true
	a.notebook.saving++
	a.notebook.err = nil
	go func() {
		err := writeNotebookFile(root, name, original, data)
		a.update(func() {
			d.saving = false
			a.notebook.saving--
			if a.closed {
				return
			}
			if err != nil {
				a.notebook.err = err
			}
			if err == nil {
				d.original = data
				// Switching editor modes replaces its revision counter. Compare
				// the current buffer with the saved snapshot across that boundary.
				d.modified = !bytes.Equal(d.bytes(), data)
				d.observedRevision = d.revision()
				a.noteSaved(d)
			}
			if complete != nil {
				complete(err == nil && !d.dirty())
			}
		})
	}()
}

func (a *app) noteSaved(d *notebookDocument) {
	if ref, ok := a.coreReference(); ok && ref.Path == d.root {
		core, ctx := a.core, a.ctx
		a.runCoreTask(func() (backend.KernelResult, error) { return core.RefreshChanges(ctx, ref) }, func(_ backend.KernelResult, err error) {
			if err != nil {
				a.notebook.err = err
			}
		})
	}
	if project := a.notebook.projects[d.root]; project != nil && project.sortByTime {
		a.reloadNotebookTree(project, d.root, project.sortByTime, project.descending)
	}
}
func bookLabel(c *ui.Context, key string) string {
	return locales.Catalog.Format(c.Locale(), "editor"+key, nil)
}

func (a *app) notebookRail(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	p := a.notes()
	if !p.treeInitialized && a.update != nil {
		a.reloadNotebookTree(p, a.repo.Path, p.sortByTime, p.descending)
	}
	n := &a.notebook
	picker := notebookPathButton(c.Key("project-picker"), a.repo.Name, "chevron-down", a.repo.Path).FillWidth().Height(controlHeight).FontWeight(500).OnClick(func() { n.projectPicker = !n.projectPicker })
	if ref, ok := a.coreReference(); ok {
		picker.PopoverMenu(func(m *ui.Menu) { a.renderRepositoryMenu(m, c.Locale(), ref) })
	}
	if a.coreFocusTarget == "focus-projects" {
		n.projectPicker = true
	}
	if n.projectPicker {
		a.coreProjectList(c, tx, colors)
		return
	}
	tools := ui.Row(c).FillWidth().MinHeight(compactHeight).Padding(0, 0, 0, 8).Margin(16, 0, 4, 0).AlignItems(ui.Center).Gap(4)
	tools.Children(func() {
		label := bookLabel(c, "Files")
		if p.treeLoading {
			label = tx.PopupWorking()
		}
		ui.Text(c, label).Busy(p.treeLoading).Grow(1).FontSize(c.Theme().Rem(textSecondary / textBody)).FontWeight(500).TextColor(c.Theme().TextMuted)
		notebookIcon(c, "find-files", bookLabel(c, "Search"), "search", func() { a.startNotebookSearch("files", "") })
		revealContextAction(tools, notebookIcon(c, "reload-tree", tx.Refresh(), "refresh-cw", func() { a.reloadNotebookTree(p, a.repo.Path, p.sortByTime, p.descending) }))
	})
	ui.Row(c.Key("tree-sort")).FillWidth().Height(compactHeight).Margin(0, 0, 4, 0).AlignItems(ui.Center).Gap(8).Children(func() {
		method := 0
		if p.sortByTime {
			method = 1
		}
		workspaceSegmented(c.Key("method"), &method, bookLabel(c, "SortName"), bookLabel(c, "SortTime")).Label(bookLabel(c, "Sort")).OnChange(func() {
			a.reloadNotebookTree(p, a.repo.Path, method == 1, method == 1)
		})
		ui.Spacer(c)
		label, icon := "Ascending", "arrow-up"
		if p.descending {
			label, icon = "Descending", "arrow-down"
		}
		notebookIcon(c, "reverse", bookLabel(c, label), icon, func() {
			a.reloadNotebookTree(p, a.repo.Path, p.sortByTime, !p.descending)
		})
	})
	status := map[string]string{}
	if a.status != nil {
		for _, f := range a.status.Files {
			status[filepath.Clean(f.Path)] = f.Status
		}
	}
	rows := p.rows
	p.list.list().KeepOffset = true
	p.list.list().Key = func(i int) any { return rows[i].name }
	ui.List(c.Key("notebook-tree"), p.list.list(), len(p.rows), func(i int) {
		row := p.rows[i]
		label := filepath.Base(row.name)
		icon := fileIcon(label, false)
		if row.folder {
			icon = "chevron-right"
			if p.expanded[row.name] {
				icon = "chevron-down"
			}
		}
		el := ui.ButtonBase(c.Key(row.name)).Justify(ui.Start).AlignItems(ui.Center).Height(controlHeight).FillWidth().Padding(0, 8, 0, float32(8+min(7, row.depth)*16)).Gap(8).Label(label).Tooltip(row.name)
		quietSurface(c, el)
		if p.current != nil && p.current.name == row.name {
			el.Background(colors.selected).FontWeight(500)
		}
		if row.folder {
			el.Expanded(p.expanded[row.name])
		}
		el.Children(func() {
			ui.Icon(c, icons[icon]).FontSize(16).Shrink(0).TextColor(c.Theme().TextMuted)
			ui.Text(c, label).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			if kind := status[row.name]; kind != "" {
				ui.Text(c, fileStatus(tx, kind)).SingleLine().Shrink(0).TextColor(c.Theme().TextMuted).FontSize(c.Theme().Rem(textSecondary / textBody))
			}
		}).OnClick(func() {
			if row.folder {
				p.expanded[row.name] = !p.expanded[row.name]
				a.reloadNotebookTree(p, a.repo.Path, p.sortByTime, p.descending)
			} else {
				a.openNote(row.name)
			}
		})
	}).Grow(1).MinHeight(0).FillWidth().Label(bookLabel(c, "Files"))
}

// Paths can be wider than their container. Keep both ends readable and
// expose the complete path on hover and to assistive technology.
func notebookPathButton(c *ui.Context, text, icon, fullPath string) ui.Element {
	b := ui.ButtonBase(c).Height(compactHeight).Padding(0, 8).Gap(8).Justify(ui.Start).AlignItems(ui.Center).Clip().Label(text).Tooltip(fullPath)
	return quietSurface(c, b).Children(func() {
		ui.Icon(c, icons[icon]).FontSize(16).Shrink(0).TextColor(c.Theme().TextMuted)
		ui.Text(c, text).MinWidth(0).Shrink(1).SingleLine().TruncateMiddle()
	})
}

func notebookIcon(c *ui.Context, id, label, icon string, action func()) ui.Element {
	b := ui.ButtonBase(c.Key(id)).Size(compactHeight, compactHeight).Padding(8).Center().Label(label).Tooltip(label)
	return quietSurface(c, b).Children(func() { ui.Icon(c, icons[icon]).FontSize(16).TextColor(c.Theme().TextMuted) }).OnClick(action)
}

// Selection and close are sibling native buttons inside one tab surface.
// Closing an inactive tab must not first select it or bubble into activation.
func notebookTab(c *ui.Context, title, icon, path string, active bool, selectTab, closeTab func()) {
	colors := workspaceColorsFor(c)
	row := ui.Row(c).Height(compactHeight).MaxWidth(240).Shrink(0).AlignItems(ui.Center).Radius(radiusControl)
	if active {
		row.Background(colors.selected)
	} else if row.Hovered() {
		row.Background(c.Theme().SurfaceHover)
	}
	row.Children(func() {
		tab := notebookPathButton(c.Key("select"), title, icon, path).MinWidth(0).Shrink(1).
			Role(ui.RoleTab).AccessSelected(active).OnClick(selectTab)
		if active {
			tab.TextColor(c.Theme().Text).FontWeight(600)
		} else {
			tab.TextColor(c.Theme().TextMuted)
		}
		close := notebookIcon(c, "close", bookLabel(c, "Close")+" "+path, "x", closeTab).Shrink(0)
		if !active {
			revealContextAction(row, close)
		}
	})
}

func (a *app) notebookView(c *ui.Context, tx locales.Messages, colors workspaceColors, width float32) {
	arclang.SetLanguage(c.Locale())
	_, winH := c.Size()
	tabBarHeight := float32(44)
	tabBarMargin := float32(12)
	if winH < 660 {
		tabBarHeight = controlHeight
		tabBarMargin = 4
	}
	n := &a.notebook
	p := a.notes()
	if n.shown != 0 && n.width != n.shown {
		n.inspector = n.total - n.width
	}
	n.width = width * .54
	if width < 760 {
		// Preserve readable review content after the wider divider inset.
		n.width = width - min(float32(344), width*.55)
	}
	if n.inspector > 0 {
		n.width = width - n.inspector
	}
	// Both review pages share one reading width. Switching to History must
	// not narrow its text or move the editor splitter; expanded files need
	// the same space as change rows and the Save split button.
	minimumPane := min(float32(300), width*.47)
	n.width = max(width*.38, min(n.width, width-minimumPane))
	n.shown, n.total = n.width, width
	// Keep the native subtree alive for undo, selection and scroll state. A
	// fixed zero-width pane plus Hidden removes every editor keyboard target.
	splitWidth, buildSplit := n.width, ui.Split
	if n.editorHidden {
		splitWidth, buildSplit = 0, ui.SplitFixed
	}
	baseTheme := c.Theme()
	if n.editorHidden {
		// SplitFixed keeps a one-DIP separator even with a zero-width pane.
		// Hide that line as well; each pane restores the regular control theme.
		foldedTheme := *baseTheme
		foldedTheme.Border = ui.RGBA(0, 0, 0, 0)
		c.SetTheme(&foldedTheme)
	}
	split := buildSplit(c.Key("notebook-split"), &splitWidth, func() {
		c.SetTheme(baseTheme)
		ui.Column(c.Key("note-pane")).Hidden(n.editorHidden).Fill().MinWidth(0).Padding(0, 12, 0, 0).Children(func() {
			ui.Row(c.Key("note-tabs-bar")).Height(tabBarHeight).FillWidth().Padding(0, 0, 4, 0).Margin(0, 0, tabBarMargin, 0).
				AlignItems(ui.Center).Gap(8).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
				ui.ScrollHorizontal(c.Key("note-tabs")).Height(compactHeight).Grow(1).MinWidth(0).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						for _, d := range p.docs {
							title := d.title()
							if d.blameView {
								title += " · " + bookLabel(c, "Blame")
							}
							if d.diff != nil {
								title += " · " + tx.DiffTitle()
							}
							if d.dirty() {
								title += " *"
							}
							fullName := d.name
							if d.readOnly {
								fullName += " @" + d.sourceRevision
								if d.blameView {
									fullName += " · " + bookLabel(c, "Blame")
								}
							}
							notebookTab(c.Key(d.key()), title, fileIcon(d.name, false), fullName, p.current == d && !a.reviewingFile,
								func() { p.openGeneration++; p.opening = false; p.current = d; a.backFromReview() }, func() {
									if d.saving || d.dirty() {
										n.closing = d
									} else {
										p.close(d)
									}
								})
						}
						if a.reviewingFile {
							label := tx.Changes()
							if file, _, ok := a.currentFile(); ok {
								label = filepath.Base(file.Path)
							}
							notebookTab(c.Key("review-tab"), label, "git-branch", tx.Changes(), true, func() {}, a.backFromReview)
						}
					})
				})
				if !a.reviewingFile {
					a.workspaceDiffToggle(c, tx)
				}
			})
			if n.err != nil {
				msg := n.err.Error()
				for _, e := range []struct {
					value error
					key   string
				}{{errNotebookPath, "Path"}, {errNotebookBinary, "Binary"}, {errNotebookConflict, "Conflict"}, {errNotebookTooLarge, "TooLarge"}, {errNotebookLink, "LinkError"}} {
					if errors.Is(n.err, e.value) {
						msg = bookLabel(c, e.key)
						break
					}
				}
				showError(c, msg)
			}
			d := p.current
			if a.reviewingFile {
				theme := *c.Theme()
				style := theme.ScrollbarStyle.Resolve(&theme)
				theme.ScrollbarStyle.TrackWidth = max(style.TrackWidth, style.ThumbWidth+12)
				ui.Themed(c.Key("notebook-diff"), &theme).Grow(1).MinHeight(0).FillWidth().Children(func() { a.diffPane(c, tx, n.width-12) })
				return
			}
			if d == nil {
				label := bookLabel(c, "Choose")
				if p.opening {
					label = tx.PopupWorking()
				}
				ui.Column(c).Grow(1).MinHeight(0).FillWidth().Center().Padding(24).Gap(12).Children(func() {
					ui.Icon(c, icons["file-text"]).FontSize(28).TextColor(c.Theme().TextMuted.Alpha(0.7))
					ui.Text(c, label).Busy(p.opening).TextAlign(ui.Center).TextColor(c.Theme().TextMuted)
				})
				return
			}
			if d.diff != nil {
				a.pinnedDiffView(c, d)
				return
			}
			tools := ui.Row(c.Key("note-tools")).MinHeight(controlHeight).FillWidth().Padding(0, 4).Margin(0, 0, 12, 0).AlignItems(ui.Center).Gap(4)
			tools.Children(func() {
				ui.Text(c, filepath.ToSlash(d.name)).FontSize(c.Theme().Rem(textSecondary / textBody)).SingleLine().TruncateMiddle().Grow(1).MinWidth(0).Tooltip(d.name).TextColor(c.Theme().TextMuted)
				if d.rich != nil {
					toggle := quietButton(c.Key("note-outline"), bookLabel(c, "Outline"), "").Height(compactHeight).MinHeight(compactHeight).Padding(4, 12).
						Expanded(d.rich.OutlineOpen()).OnClick(d.rich.ToggleOutline)
					if d.rich.OutlineOpen() {
						toggle.Background(colors.selected)
					}
				}
				if d.markdown {
					key := "Preview"
					if d.rich != nil {
						key = "Code"
					}
					quietButton(c.Key("note-mode"), bookLabel(c, key), "").Height(compactHeight).MinHeight(compactHeight).Padding(4, 12).OnClick(d.switchMode)
				}
				quietButton(c.Key("save-note"), bookLabel(c, "Save"), "").Height(compactHeight).MinHeight(compactHeight).Padding(4, 12).Disabled(d.saving || !d.dirty()).OnClick(func() { a.saveNote(d) })
				a.notebookEditorActions(c, d)
			})
			if d.rich == nil {
				a.notebookCodeView(c, d)
				return
			}
			arclang.SetLanguage(c.Locale())
			rich.View(c.Key(d.key()), d.rich, rich.Options{
				Width: max(90, n.width-12), Theme: c.Theme(), FontSize: c.Theme().Rem(16.0 / textBody), LineHeight: 1.55,
				LoadImage: func(src string) rich.ImageResource { return a.notebookImage(d, src, false) },
				RetryImage: func(src string) {
					delete(d.webImages, src)
					a.notebookImage(d, src, true)
					d.rich.InvalidateImage(src)
				},
				Outline:   n.outline,
				SetOutline: func(open bool) { n.outline = open },
				OpenWiki: func(name string) { a.startNotebookSearch("wiki", name) },
				OpenLink: func(url string) { a.openNotebookLink(d, url) },
			}).Grow(1).FillWidth().MinHeight(0)
		})
	}, func() {
		c.SetTheme(baseTheme)
		inset := float32(16)
		if n.editorHidden {
			inset = 0
		}
		ui.Column(c.Key("review-pane")).Fill().MinWidth(0).Padding(0, 0, 0, inset).Children(func() {
			ui.Row(c.Key("review-tabs")).FillWidth().Height(tabBarHeight).Padding(0, 0, 4, 0).Margin(0, 0, tabBarMargin, 0).
				AlignItems(ui.Center).Gap(4).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
				a.reviewTabs(c, tx, colors)
				ui.Spacer(c)
				label, icon := bookLabel(c, "Hide"), "panel-left-close"
				if n.editorHidden {
					label, icon = bookLabel(c, "Show"), "panel-left-open"
				}
				notebookIcon(c, "toggle-editor", label, icon, func() { n.editorHidden = !n.editorHidden }).Expanded(!n.editorHidden)
			})
			if a.workspaceStashView(c) {
				return
			}
			if a.tab == historyTab {
				a.historyPage(c, tx)
			} else {
				a.changesOverview(c, tx, colors)
				if a.commitCapable {
					a.commitForm(c, tx)
				}
			}
		})
	}).Fill().MinHeight(0)
	c.SetTheme(baseTheme)
	if !n.editorHidden {
		// The divider stops at the same bounds the width is fitted to. Without
		// them a drag past a bound stores a size the next frame fits back, so
		// the divider drifts from the pointer and saves a wrong right pane.
		split.SplitLimits(ui.SplitLimits{FirstMin: width * .38, SecondMin: minimumPane})
		if split.Changed() {
			n.width = max(width*.38, min(splitWidth, width-minimumPane))
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) && p.current != nil {
		a.saveNote(p.current)
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyO) {
		a.startNotebookSearch("files", "")
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyF) {
		a.startNotebookSearch("text", "")
	}
}
func (a *app) notebookDialogs(c *ui.Context) {
	n := &a.notebook
	a.notebookFileDialogs(c)
	if n.searchOpen && a.repo != nil {
		a.notebookSearchDialog(c)
	}
	if n.closing == nil && !n.quitPrompt {
		return
	}
	open := true
	// MyGo runs click callbacks after construction. Update the persistent
	// prompt state there; changing only this frame's local open is too late.
	dismiss := func() { n.closing, n.quitPrompt = nil, false }
	ui.Modal(c.Key("unsaved-note"), &open, func() {
		ui.Text(c, bookLabel(c, "Unsaved")).FontWeight(500)
		if n.closing != nil {
			ui.Text(c, n.closing.name).SingleLine()
		}
		ui.Row(c).Gap(8).Children(func() {
			quietButton(c, bookLabel(c, "Cancel"), "").OnClick(dismiss)
			quietButton(c, bookLabel(c, "Discard"), "").Disabled(n.saving > 0).OnClick(func() {
				if n.quitPrompt {
					n.discardQuit = true
					dismiss()
					if a.requestQuit != nil {
						a.requestQuit()
					}
				} else if n.closing != nil {
					n.projects[n.closing.root].close(n.closing)
					dismiss()
				}
			})
			quietButton(c, bookLabel(c, "Save"), "").Disabled(n.saving > 0).OnClick(func() {
				if n.quitPrompt {
					a.saveNotesBeforeQuit()
				} else if d := n.closing; d != nil {
					a.saveNoteThen(d, func(saved bool) {
						if saved && n.closing == d {
							n.projects[d.root].close(d)
							n.closing = nil
						}
					})
				}
			})
		})
	})
	if !open {
		dismiss()
	}
}

// Finish all requested saves before attempting quit. A failed write or edits
// made during a save keep the dialog and buffers available for correction.
func (a *app) saveNotesBeforeQuit() {
	var documents []*notebookDocument
	for _, p := range a.notebook.projects {
		for _, d := range p.docs {
			if d.dirty() {
				documents = append(documents, d)
			}
		}
	}
	remaining, failed := len(documents), false
	finish := func(saved bool) {
		failed = failed || !saved
		remaining--
		if remaining == 0 && !failed && a.notebook.quitPrompt {
			a.notebook.quitPrompt = false
			if a.requestQuit != nil {
				a.requestQuit()
			}
		}
	}
	if remaining == 0 {
		remaining = 1
		finish(true)
		return
	}
	for _, d := range documents {
		a.saveNoteThen(d, finish)
	}
}
