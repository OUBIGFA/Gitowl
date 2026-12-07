package main

import (
	"path"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// All variants retain MyGo's native focus, keyboard and accessibility behavior.
// Only their surface, spacing and Solar icon content differ from the default button.
func quietSurface(c *ui.Context, button ui.Element) ui.Element {
	button.Radius(radiusControl).TextColor(c.Theme().Text)
	if !button.IsDisabled() && button.Pressed() {
		button.Background(c.Theme().SurfacePressed)
	} else if !button.IsDisabled() && button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	return button
}

func quietButton(c *ui.Context, label, icon string) ui.Element {
	button := ui.ButtonBase(c).MinHeight(controlHeight).Padding(8, 12).Gap(8).AlignItems(ui.Center).Label(label)
	quietSurface(c, button).Children(func() {
		if icon != "" {
			ui.Icon(c, icons[icon]).FontSize(16).Shrink(0).TextColor(c.Theme().TextMuted)
		}
		ui.Text(c, label).NoWrap()
	})
	return button
}

func iconButton(c *ui.Context, label, icon string) ui.Element {
	button := ui.ButtonBase(c).Size(controlHeight, controlHeight).Padding(8).Center().Label(label).Tooltip(label)
	quietSurface(c, button).Children(func() {
		ui.Icon(c, icons[icon]).FontSize(16).TextColor(c.Theme().TextMuted)
	})
	return button
}

// workspaceSegmented renders a borderless, quiet segmented switch backed by
// MyGo's native radio-group accessibility and keyboard arrow navigation.
func workspaceSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	t := c.Theme()
	parts := ui.SegmentedBase(c, selected, len(labels))
	track := parts.Track.AlignItems(ui.Stretch).Padding(4).Gap(4).Radius(radiusControl).Background(t.SurfaceHover)
	if c.Preferences().HighContrast {
		track.Border(1, t.Border)
	}
	track.Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i).MinHeight(24).Padding(4, 12).Radius(radiusInner).Center()
			if i == *selected {
				bg := t.Background
				if t.Dark {
					bg = t.SurfacePressed
				}
				seg.Background(bg).TextColor(t.Text).FontWeight(500)
				if track.IsDisabled() {
					seg.Border(1, t.Border)
				}
			} else {
				seg.TextColor(t.TextMuted)
				if !seg.IsDisabled() && seg.Hovered() {
					seg.Background(t.Background.Alpha(0.5)).TextColor(t.Text)
				}
			}
			seg.Children(func() { ui.Text(c, label).SingleLine() })
		}
	})
	return track
}

func workspaceDialogChrome(c *ui.Context, panel ui.Element) ui.Element {
	t := c.Theme()
	panel.Radius(radiusSurface).Border(1, t.Border).Background(t.Background)
	if !c.Preferences().HighContrast {
		shadow := ui.RGBA(0, 0, 0, 0.12)
		if t.Dark {
			shadow = ui.RGBA(0, 0, 0, 0.36)
		}
		panel.Shadow(0, 8, 24, 0, shadow)
	}
	return panel
}

// Keep a stable hit target and keyboard order. Hiding the element or ignoring
// input would make an action undiscoverable to Tab and assistive technology.
func revealContextAction(owner, action ui.Element) {
	if !owner.Hovered() && !owner.FocusWithin() && !action.Focused() {
		action.Opacity(0)
	}
}

// changeStats shows lines added and deleted as +n −n in the diff colors, the
// form every Git tool uses; a zero side is left out. Its label is the sentence.
func changeStats(c *ui.Context, tx locales.Messages, added, deleted int) ui.Element {
	locale, t := c.Locale(), c.Theme()
	stats := tx.CommitStats(added, deleted)
	return ui.Row(c.Key("change-stats")).Shrink(0).Gap(8).AlignItems(ui.Center).FontSize(t.Rem(textSecondary / textBody)).FontFeatures("tnum").Label(stats).Tooltip(stats).Children(func() {
		if added > 0 {
			ui.Text(c, "+"+i18n.FormatNumber(locale, added, i18n.NumberOptions{})).TextColor(t.Success).NoWrap()
		}
		if deleted > 0 {
			ui.Text(c, "−"+i18n.FormatNumber(locale, deleted, i18n.NumberOptions{})).TextColor(t.Danger).NoWrap()
		}
	})
}

// patchStats counts the lines a text preview adds and deletes.
func patchStats(p *preview) (added, deleted int) {
	if p == nil {
		return 0, 0
	}
	for _, patch := range p.patches {
		for _, hunk := range patch.file.Hunks {
			for _, line := range hunk.Lines {
				switch {
				case strings.HasPrefix(line, "+"):
					added++
				case strings.HasPrefix(line, "-"):
					deleted++
				}
			}
		}
	}
	return added, deleted
}

// File states use words on neutral surfaces. Semantic colors are reserved for
// diff content and actionable problems, so a file list is not a wall of badges.
func fileStatusPill(c *ui.Context, tx locales.Messages, status string, submodule bool) ui.Element {
	t := c.Theme()
	label, color := fileStatus(tx, status), t.TextMuted
	if submodule {
		label, color = tx.FileSubmodule(), t.TextMuted
	}
	return ui.Box(c.Key("status")).Shrink(0).Padding(4, 8).Radius(radiusInner).Background(t.SurfaceHover).Children(func() {
		ui.Text(c, label).FontSize(t.Rem(textSecondary / textBody)).TextColor(color).NoWrap()
	})
}

func taskTitle(c *ui.Context, title, detail string) {
	ui.Row(c).Gap(16).AlignItems(ui.Baseline).Margin(0, 0, 16, 0).Children(func() {
		ui.Text(c, title).FontSize(c.Theme().Rem(textHeading / textBody)).FontWeight(600).
			Role(ui.RoleHeading).Level(1).Grow(1).MinWidth(0)
		if detail != "" {
			ui.Text(c, detail).TextColor(c.Theme().TextMuted).NoWrap().Shrink(0).FontFeatures("tnum")
		}
	})
}

// Only the patch header's presentation changes. Native expansion controls for
// collapsed unchanged lines, original hunk ranges and the diff model stay intact.
func workspaceDiffSeparator(c *ui.Context, sep ui.Element, section *editor.DiffSeparator) {
	workspaceDiffSeparatorWithActions(c, sep, section, nil)
}

func workspaceDiffSeparatorWithActions(c *ui.Context, sep ui.Element, section *editor.DiffSeparator, actions func(*ui.Context)) {
	if section.Lines != 0 {
		editor.DefaultSeparator(c, sep, section)
		return
	}
	tx := locales.In(c.Locale())
	sep.Padding(4).Description(section.Header)
	sep.Children(func() {
		// Keep function context visible; range-only hunks retain their exact
		// old/new line ranges instead of repeating a generic section label.
		context := section.Header
		if _, suffix, ok := strings.Cut(strings.TrimPrefix(section.Header, "@@"), "@@"); ok && strings.TrimSpace(suffix) != "" {
			context = strings.TrimSpace(suffix)
		}
		ui.Row(c).Grow(1).AlignSelf(ui.Stretch).AlignItems(ui.Center).Padding(4, 12).Radius(radiusInner).Background(c.Theme().SurfaceHover).
			Label(tx.DiffSection()).Tooltip(tx.RawDiffRange(section.Header)).Children(func() {
			if actions != nil {
				actions(c)
			}
			ui.Text(c, context).SingleLine().Grow(1).MinWidth(0).FontSize(c.Theme().Rem(textSecondary / textBody)).TextColor(c.Theme().TextMuted)
		})
	})
}

func fileIcon(filePath string, submodule bool) string {
	if submodule {
		return "folder"
	}
	switch strings.ToLower(path.Ext(filePath)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico":
		return "image"
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".json", ".css", ".html", ".py", ".rs", ".yaml", ".yml":
		return "file-code"
	case ".md", ".txt", ".csv", ".rst":
		return "file-text"
	default:
		return "file"
	}
}

// Navigation changes only the canvas. The selected whole files, draft and list
// scroll positions belong to the project, not to the currently visible page.
func (a *app) navigateWorkspace(tab int) {
	a.reviewingFile, a.viewingCommit = false, false
	a.setTab(tab)
}

func (a *app) reviewFile(index int) {
	a.notebook.editorHidden = false
	if a.wb.initialized {
		a.wb.diffPath = ""
		a.openWorkbenchPage(wbPageEditor)
	}
	a.reviewingFile = true
	current := a.changeIndex
	if a.tab == historyTab {
		current = a.commitFileIndex
	}
	if index != current || a.preview == nil && !a.loadingDiff && a.diffErr == nil {
		a.selectFile(index)
	}
}

func (a *app) backFromReview() {
	// Keep the native DiffState too: a return should not reload or erase review
	// position, and a delayed reply must never send the user back into a file.
	a.reviewingFile = false
}

func (a *app) openVersion(index int) {
	a.viewingCommit, a.reviewingFile = true, false
	a.selectCommit(index)
}
