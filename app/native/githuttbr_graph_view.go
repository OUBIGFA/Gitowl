package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

const (
	graphRowHeight float32 = 36
	graphLaneWidth float32 = 20
	graphLeftPad   float32 = 14
	graphNodeR     float32 = 4.5
)

type graphRowPaint struct {
	node       gitcli.GraphNode
	hasNode    bool
	isHead     bool
	isMerge    bool
	isStash    bool
	hasWipLine bool
	passLanes  []graphLaneStroke
	exits      []gitcli.GraphEdgeSpec
	arrivals   []gitcli.GraphEdgeSpec
}

type graphLaneStroke struct {
	lane  int
	color int
	spur  bool
}

func buildGraphRowPaints(commits []gitcli.GraphCommit, layout gitcli.GraphLayout, headSHA string, hasWip bool) []graphRowPaint {
	paints := make([]graphRowPaint, len(commits))
	for i, c := range commits {
		if n, ok := layout.Nodes[c.Hash]; ok {
			paints[i].node = n
			paints[i].hasNode = true
		}
		paints[i].isHead = headSHA != "" && c.Hash == headSHA
		paints[i].isMerge = !c.IsStash && len(c.Parents) >= 2
		paints[i].isStash = c.IsStash
		if hasWip && i == 0 && paints[i].isHead {
			paints[i].hasWipLine = true
		}
	}
	for _, e := range layout.Edges {
		if e.FromRow < 0 || e.FromRow >= len(paints) || e.ToRow < 0 || e.ToRow >= len(paints) {
			continue
		}
		paints[e.FromRow].exits = append(paints[e.FromRow].exits, e)
		paints[e.ToRow].arrivals = append(paints[e.ToRow].arrivals, e)
		midLane := e.FromLane
		if e.ToLane > e.FromLane {
			// Merge edge turns right at child row, then descends on ToLane.
			midLane = e.ToLane
		}
		for r := e.FromRow + 1; r < e.ToRow; r++ {
			paints[r].passLanes = append(paints[r].passLanes, graphLaneStroke{
				lane:  midLane,
				color: e.Color,
				spur:  e.Kind == gitcli.GraphEdgeSpur,
			})
		}
	}
	return paints
}

// graphViewCache keeps the filtered rows, relayout and per-row rail paints of
// the last graph frame. Frames arrive for every hover and keystroke; the rows
// change only with a new snapshot, focus mode, search text or WIP row.
type graphViewCache struct {
	snap    *backend.KernelGraphSnapshot
	focus   graphFocusMode
	query   string
	showWip bool
	commits []gitcli.GraphCommit
	layout  gitcli.GraphLayout
	paints  []graphRowPaint
}

func (g *graphViewCache) rows(snap *backend.KernelGraphSnapshot, focus graphFocusMode, query string, showWip bool) ([]gitcli.GraphCommit, gitcli.GraphLayout, []graphRowPaint) {
	if g.snap != snap || g.focus != focus || g.query != query || g.showWip != showWip {
		g.snap, g.focus, g.query, g.showWip = snap, focus, query, showWip
		g.commits, g.layout = filterGraphForView(snap.Graph, focus, query)
		g.paints = buildGraphRowPaints(g.commits, g.layout, snap.Graph.HeadSHA, showWip)
	}
	return g.commits, g.layout, g.paints
}

func laneCenterX(originX float32, lane int) float32 {
	return originX + graphLeftPad + float32(lane)*graphLaneWidth
}

func drawDashedVLine(p *ui.Painter, x, y1, y2, width float32, col ui.Color) {
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	const dash, gap float32 = 3.5, 3
	for y := y1; y < y2; y += dash + gap {
		end := min(y+dash, y2)
		var seg ui.Path
		seg.MoveTo(x, y).LineTo(x, end)
		p.StrokePath(&seg, width, col)
	}
}

func paintGraphRowCanvas(c *ui.Context, p *ui.Painter, r ui.Rect, rp graphRowPaint, t *ui.Theme) {
	cy := r.Y + r.H/2
	topY := r.Y
	botY := r.Y + r.H

	// 1. Pass-through vertical rails.
	for _, pass := range rp.passLanes {
		x := laneCenterX(r.X, pass.lane)
		col := workspaceGraphRailColor(c, pass.color)
		if pass.spur {
			drawDashedVLine(p, x, topY, botY, 1.5, col.Alpha(0.75))
		} else {
			var path ui.Path
			path.MoveTo(x, topY).LineTo(x, botY)
			p.StrokePath(&path, 2, col)
		}
	}

	// 2. Vertical connector from WIP row down into HEAD.
	if rp.hasWipLine && rp.hasNode {
		hx := laneCenterX(r.X, rp.node.Lane)
		drawDashedVLine(p, hx, topY, cy-graphNodeR-1, 1.75, t.Accent.Alpha(0.75))
	}

	// 3. Arriving edges (top -> node).
	for _, e := range rp.arrivals {
		col := workspaceGraphRailColor(c, e.Color)
		toX := laneCenterX(r.X, e.ToLane)
		fromX := laneCenterX(r.X, e.FromLane)
		if e.FromLane == e.ToLane {
			if e.Kind == gitcli.GraphEdgeSpur {
				drawDashedVLine(p, toX, topY, cy, 1.5, col.Alpha(0.8))
			} else {
				var path ui.Path
				path.MoveTo(toX, topY).LineTo(toX, cy)
				p.StrokePath(&path, 2, col)
			}
			continue
		}
		if e.ToLane > e.FromLane {
			// Merge edge descended on ToLane from child row.
			var path ui.Path
			path.MoveTo(toX, topY).LineTo(toX, cy)
			p.StrokePath(&path, 2, col)
		} else {
			// Branch or stash spur turns left from FromLane into ToLane at parent row.
			rad := float32(math.Min(8, math.Abs(float64(fromX-toX))*0.45))
			var path ui.Path
			path.MoveTo(fromX, topY).LineTo(fromX, cy-rad).QuadTo(fromX, cy, fromX-rad, cy).LineTo(toX, cy)
			if e.Kind == gitcli.GraphEdgeSpur {
				p.StrokePath(&path, 1.5, col.Alpha(0.75))
			} else {
				p.StrokePath(&path, 2, col)
				p.Fill(ui.Rect{X: fromX - 2, Y: cy - 2, W: 4, H: 4}, col, 2)
			}
		}
	}

	// 4. Exiting edges (node -> bottom).
	for _, e := range rp.exits {
		col := workspaceGraphRailColor(c, e.Color)
		fromX := laneCenterX(r.X, e.FromLane)
		toX := laneCenterX(r.X, e.ToLane)
		if e.FromLane == e.ToLane || e.ToLane < e.FromLane {
			if e.Kind == gitcli.GraphEdgeSpur {
				drawDashedVLine(p, fromX, cy, botY, 1.5, col.Alpha(0.8))
			} else {
				var path ui.Path
				path.MoveTo(fromX, cy).LineTo(fromX, botY)
				p.StrokePath(&path, 2, col)
			}
		} else {
			// Merge edge exits right at child row then bends down into ToLane.
			rad := float32(math.Min(8, math.Abs(float64(toX-fromX))*0.45))
			var path ui.Path
			path.MoveTo(fromX, cy).LineTo(toX-rad, cy).QuadTo(toX, cy, toX, cy+rad).LineTo(toX, botY)
			p.StrokePath(&path, 2, col)
			p.Fill(ui.Rect{X: toX - 2, Y: cy - 2, W: 4, H: 4}, col, 2)
		}
	}

	// 5. Commit / Stash node marker.
	if rp.hasNode {
		nx := laneCenterX(r.X, rp.node.Lane)
		col := workspaceGraphRailColor(c, rp.node.Color)
		if rp.isStash {
			p.Fill(ui.Rect{X: nx - 4.5, Y: cy - 4.5, W: 9, H: 9}, t.Background, 2)
			p.Stroke(ui.Rect{X: nx - 4.5, Y: cy - 4.5, W: 9, H: 9}, col, 2, 1.75)
		} else if rp.isHead {
			p.Fill(ui.Rect{X: nx - 7.5, Y: cy - 7.5, W: 15, H: 15}, t.Accent.Alpha(0.18), 7.5)
			p.Fill(ui.Rect{X: nx - 5, Y: cy - 5, W: 10, H: 10}, t.Accent, 5)
			p.Fill(ui.Rect{X: nx - 2, Y: cy - 2, W: 4, H: 4}, t.Background, 2)
		} else if rp.isMerge {
			p.Fill(ui.Rect{X: nx - 5.5, Y: cy - 5.5, W: 11, H: 11}, t.Background, 5.5)
			p.Stroke(ui.Rect{X: nx - 5.5, Y: cy - 5.5, W: 11, H: 11}, col, 5.5, 2)
			p.Fill(ui.Rect{X: nx - 2, Y: cy - 2, W: 4, H: 4}, col, 2)
		} else {
			p.Fill(ui.Rect{X: nx - graphNodeR, Y: cy - graphNodeR, W: graphNodeR * 2, H: graphNodeR * 2}, col, graphNodeR)
		}
	}
}

func (a *app) githuttbrGraphView(c *ui.Context, tx locales.Messages, colors workspaceColors, availWidth float32) {
	snap := a.wb.graphSnap
	t := c.Theme()
	if a.wb.graphErr != "" {
		// A failed read keeps the last graph and says why; refresh retries.
		showError(c.Key("graph-err"), a.wb.graphErr)
	}
	if snap == nil {
		emptyStateIcon(c, "git-branch", wbLabel(c, "workbench.emptyGraph"))
		return
	}

	workingCount := len(snap.Working.Staged) + len(snap.Working.Unstaged) + len(snap.Working.Conflicted)
	showWip := workingCount > 0 && strings.TrimSpace(a.wb.graphQuery) == ""
	commits, layout, paints := a.wb.graphView.rows(snap, a.wb.graphFocus, a.wb.graphQuery, showWip)
	totalRows := len(commits)
	if showWip {
		totalRows++
	}
	if totalRows == 0 {
		label := wbLabel(c, "workbench.emptyGraph")
		if a.wb.graphLoading || a.coreSnapshot != nil && a.coreSnapshot.Selected != nil && a.coreSnapshot.Selected.Refreshing {
			label = locales.In(c.Locale()).LoadingHistory()
		}
		emptyStateIcon(c, "git-branch", label)
		return
	}

	laneCount := max(1, layout.LaneCount)
	if laneCount > 8 {
		laneCount = 8
	}
	graphColW := max(float32(56), graphLeftPad*2+float32(laneCount)*graphLaneWidth)
	refColW := float32(160)
	showMetaCols := availWidth >= 520
	showSHACol := availWidth >= 780
	authorColW := float32(116)
	dateColW := float32(72)
	if availWidth < 520 {
		refColW = 124
	} else if availWidth < 740 {
		refColW = 148
		authorColW = 88
		dateColW = 56
	}

	ui.Column(c.Key("graph-container")).Fill().MinHeight(0).Children(func() {
		// Column headers.
		ui.Row(c.Key("graph-header")).FillWidth().Height(32).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.colRefs")).Width(refColW).Shrink(0).SingleLine().
				FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
			ui.Text(c, wbLabel(c, "workbench.colGraph")).Width(graphColW).Shrink(0).SingleLine().
				FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
			ui.Text(c, wbLabel(c, "workbench.colMessage")).Grow(1).MinWidth(0).SingleLine().
				FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
			if showMetaCols {
				ui.Text(c, wbLabel(c, "workbench.colAuthor")).Width(authorColW).Shrink(0).SingleLine().
					FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
				ui.Text(c, wbLabel(c, "workbench.colDate")).Width(dateColW).Shrink(0).SingleLine().
					FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
			}
			if showSHACol {
				ui.Text(c, wbLabel(c, "workbench.colSHA")).Width(68).Shrink(0).SingleLine().
					FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
			}
		})

		now := time.Now()
		list := ui.List(c.Key("graph-list"), &a.wb.graphList, totalRows, func(i int) {
			if showWip && i == 0 {
				a.renderGraphWipRow(c, colors, snap, refColW, graphColW, showMetaCols, showSHACol)
				return
			}
			ci := i
			if showWip {
				ci = i - 1
			}
			commit := commits[ci]
			rp := paints[ci]
			selected := (commit.IsStash && a.wb.selectedKind == "stash" && a.wb.selectedStash == commit.StashRef) ||
				(!commit.IsStash && a.wb.selectedKind == "commit" && a.wb.selectedSHA == commit.Hash)
			rowBg := ui.Transparent
			if selected {
				rowBg = colors.selected
			}
			row := ui.Row(c.Key("gr:"+commit.Hash)).FillWidth().Height(graphRowHeight).Padding(0, 12).Gap(8).
				AlignItems(ui.Center).Background(rowBg).Cursor(ui.CursorPointer)
			if !selected && row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if !commit.IsStash {
				a.commitContextMenu(c, row, commit.Hash)
			}
			row.OnClick(func() {
				a.wb.inspectorOpen = true
				if commit.IsStash {
					a.wb.selectedKind = "stash"
					a.wb.selectedStash = commit.StashRef
					a.wb.selectedSHA = commit.Hash
				} else {
					a.wb.selectedKind = "commit"
					a.wb.selectedSHA = commit.Hash
					a.syncSelectedCommitToCore(commit.Hash)
				}
			})
			row.Children(func() {
				// 1. Branch / Tag badges column.
				ui.Row(c).Width(refColW).Shrink(0).Gap(4).AlignItems(ui.Center).Clip().Children(func() {
					if commit.IsStash {
						renderRefPill(c, commit.StashRef, "stash", false)
					} else {
						groups := buildGraphRefGroups(commit.Refs, snap.Graph.Remotes)
						maxBadges := 2
						if refColW < 180 {
							maxBadges = 1
						}
						shown := min(len(groups), maxBadges)
						for idx := 0; idx < shown; idx++ {
							renderRefPill(c, groups[idx].Label, groups[idx].Kind, groups[idx].HasRemote)
						}
						if len(groups) > shown {
							ui.Text(c, fmt.Sprintf("+%d", len(groups)-shown)).
								FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).Shrink(0)
						}
					}
				})

				// 2. GPU DAG rail cell.
				ui.Box(c).Width(graphColW).Height(graphRowHeight).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
					paintGraphRowCanvas(c, p, r, rp, t)
				})

				// 3. Commit subject.
				subject := emojifyCommitSubject(commit.Subject)
				if subject == "" {
					subject = commit.ShortHash
				}
				subjEl := ui.Text(c, subject).Grow(1).MinWidth(0).SingleLine()
				if selected || rp.isHead {
					subjEl.FontWeight(600).TextColor(t.Text)
				} else if commit.IsStash {
					subjEl.TextColor(t.TextMuted)
				}

				// 4. Author + Date + Short SHA.
				if showMetaCols {
					ui.Text(c, commit.Author).Width(authorColW).Shrink(0).SingleLine().
						FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted)
					ui.Text(c, formatShortRelativeTime(c.Locale(), commit.Timestamp, now)).Width(dateColW).Shrink(0).SingleLine().
						FontSize(t.Rem(textSecondary / textBody)).FontFeatures("tnum").TextColor(t.TextMuted)
				}
				if showSHACol {
					ui.Text(c, commit.ShortHash).Width(68).Shrink(0).SingleLine().
						Font(workspaceCodeFont()).FontSize(t.Rem(13.0 / textBody)).FontFeatures("tnum").TextColor(t.TextMuted)
				}
			})
		}).Grow(1).MinHeight(0).FillWidth().Label(wbLabel(c, "workbench.tabGraph"))
		_ = list
	})
}

func (a *app) renderGraphWipRow(c *ui.Context, colors workspaceColors, snap *backend.KernelGraphSnapshot, refColW, graphColW float32, showMetaCols, showSHACol bool) {
	t := c.Theme()
	selected := a.wb.selectedKind == "wip"
	rowBg := t.Accent.Alpha(0.05)
	if selected {
		rowBg = colors.selected
	}
	row := ui.Row(c.Key("gr-wip")).FillWidth().Height(graphRowHeight).Padding(0, 12).Gap(8).
		AlignItems(ui.Center).Background(rowBg).Cursor(ui.CursorPointer).OnClick(func() {
		a.wb.selectedKind = "wip"
		a.wb.inspectorOpen = true
	})
	if !selected && row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).Width(refColW).Shrink(0).AlignItems(ui.Center).Children(func() {
			renderRefPill(c, wbLabel(c, "workbench.wipTitle"), "wip", false)
		})
		ui.Box(c).Width(graphColW).Height(graphRowHeight).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
			cx := laneCenterX(r.X, 0)
			cy := r.Y + r.H/2
			drawDashedVLine(p, cx, cy+graphNodeR+1, r.Y+r.H, 1.75, t.Accent.Alpha(0.75))
			p.Fill(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, t.Background, 5)
			p.Stroke(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, t.Accent, 5, 2)
		})
		summary := fmt.Sprintf("%d %s · %d %s", len(snap.Working.Staged), wbLabel(c, "workbench.stagedChanges"), len(snap.Working.Unstaged), wbLabel(c, "workbench.unstagedChanges"))
		ui.Text(c, summary).Grow(1).MinWidth(0).SingleLine().FontWeight(500).TextColor(t.Accent)
		if showMetaCols {
			ui.Box(c).Width(116 + 72 + 8).Shrink(0)
		}
		if showSHACol {
			ui.Text(c, "WIP").Width(68).Shrink(0).SingleLine().Font(workspaceCodeFont()).
				FontSize(t.Rem(13.0 / textBody)).TextColor(t.Accent)
		}
	})
}

func renderRefPill(c *ui.Context, label, kind string, hasRemote bool) {
	t := c.Theme()
	bg := t.Surface
	fg := t.Text
	border := t.Border
	weight := 500
	switch kind {
	case "head", "wip":
		bg = t.Accent.Alpha(0.14)
		fg = t.Accent
		border = t.Accent.Alpha(0.42)
		weight = 600
	case "tag":
		bg = t.Warning.Alpha(0.14)
		fg = t.Warning
		border = t.Warning.Alpha(0.36)
	case "remote":
		bg = t.SurfaceHover
		fg = t.TextMuted
		border = t.Border
	case "stash":
		bg = t.SurfaceHover
		fg = t.TextMuted
		border = t.Border
	}
	ui.Row(c).Height(24).Padding(0, 8).Gap(4).AlignItems(ui.Center).Radius(radiusPill).
		Background(bg).BorderWidth(1).BorderColor(border).MaxWidth(136).Shrink(1).Children(func() {
		if kind == "tag" {
			ui.Icon(c, icons["tag"]).FontSize(12).TextColor(fg).Shrink(0)
		} else if kind == "head" {
			ui.Icon(c, icons["git-branch"]).FontSize(12).TextColor(fg).Shrink(0)
		}
		ui.Text(c, label).SingleLine().MinWidth(0).Shrink(1).FontSize(t.Rem(12.0 / textBody)).FontWeight(weight).TextColor(fg)
		if hasRemote {
			ui.Icon(c, icons["cloud-upload"]).FontSize(11).TextColor(fg.Alpha(0.8)).Shrink(0)
		}
	})
}

func (a *app) syncSelectedCommitToCore(sha string) {
	if a.core == nil || a.coreSnapshot == nil || a.coreSnapshot.Selected == nil || sha == "" {
		return
	}
	repo := a.coreSnapshot.Selected.Repository.KernelRepositoryReference
	core, ctx := a.core, a.ctx
	a.queueCore(nativeOperation{
		call: func() (backend.KernelResult, error) {
			return core.SelectHistory(ctx, repo, []string{sha}, true)
		},
	})
}
