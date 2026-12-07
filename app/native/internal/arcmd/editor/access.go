package editor

import (
	"reflect"
	"sort"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/i18n"
	"github.com/egoist/mygo/ui"
)

const (
	// Keep full accessibility text for ordinary documents, and bound huge
	// documents to a quantized window around the selection so frame-end AX
	// serialization never flattens or copies megabytes on every keystroke.
	accessWindowThreshold = 16_384
	accessWindowHalf      = 1024
	accessWindowStep      = 512
)

// MyGo 0.7.4 exposes a lazy Access callback but keeps its node type internal.
// Infer that callback's type and set only its exported Value field. This keeps
// screen readers' full text current without building it on every visual frame;
// no unsafe access, private fields or changes to MyGo's module are involved.
func accessTextValue[T any](access func(func(T)) ui.Element, text func() string) {
	access(func(node T) { reflect.ValueOf(node).Elem().FieldByName("Value").SetString(text()) })
}

// Accessibility-only names do not become visual or hit-test labels.
func accessOnlyName[T any](access func(func(T)) ui.Element, text func() string) {
	access(func(node T) { reflect.ValueOf(node).Elem().FieldByName("Label").SetString(text()) })
}

// accessStructure describes the visible document alongside its single native
// text-input surface. Nodes paint nothing and take no input. Virtualized content
// stays bounded to the viewport; scrolling updates the stable block identities.
func (e *Editor) accessStructure(c *ui.Context) {
	tables := map[string][]int{}
	for i := range e.visibleRows(0) {
		r := e.indexedRow(i)
		if r.leaf.Block.Kind == "cell" {
			id := r.leaf.Owner
			tables[id] = append(tables[id], i)
			continue
		}
	}
	emitted := map[string]bool{}
	for i := range e.visibleRows(0) {
		r := e.indexedRow(i)
		if r.leaf.Block.Kind != "cell" {
			e.accessBlock(c, r, 0, 0)
			continue
		}
		id := r.leaf.Owner
		if emitted[id] {
			continue
		}
		emitted[id] = true
		indices := tables[id]
		// Geometry and cells come from the layout that also paints/hit-tests.
		var bounds ui.Rect
		for n, i := range indices {
			r := e.indexedRow(i)
			if n == 0 {
				bounds = r.rect
			} else {
				bounds = accessUnion(bounds, r.rect)
			}
		}
		rows := map[*document.Block][]int{}
		var rowOrder []*document.Block
		for _, i := range indices {
			r := e.indexedRow(i)
			parent := r.leaf.Parent
			if parent == nil {
				continue
			}
			// Leaf.Parent names the row's cell slice. Its first cell is a stable
			// row key, without looking up/scanning the entire document tree.
			key := (*parent)[0]
			if _, ok := rows[key]; !ok {
				rowOrder = append(rowOrder, key)
			}
			rows[key] = append(rows[key], i)
		}
		table := ui.Box(c.Key("access-table-" + id)).Absolute().Left(bounds.X).Top(bounds.Y).Width(max(1, bounds.W)).Height(max(1, bounds.H)).
			Role(ui.RoleTable).PassThrough()
		accessOnlyName(table.Access, func() string { return i18n.T("表格") })
		table.Children(func() {
			for _, key := range rowOrder {
				cells := rows[key]
				sort.Slice(cells, func(a, b int) bool { return e.indexedRow(cells[a]).leaf.Index < e.indexedRow(cells[b]).leaf.Index })
				rb := e.indexedRow(cells[0]).rect
				for _, i := range cells[1:] {
					rb = accessUnion(rb, e.indexedRow(i).rect)
				}
				ui.Box(c.Key("access-row-" + key.ID)).Absolute().Left(rb.X - bounds.X).Top(rb.Y - bounds.Y).Width(max(1, rb.W)).Height(max(1, rb.H)).Role(ui.RoleRow).PassThrough().Children(func() {
					for _, i := range cells {
						e.accessBlock(c, e.indexedRow(i), rb.X, rb.Y)
					}
				})
			}
		})
	}
}

func accessUnion(a, b ui.Rect) ui.Rect {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}

func (e *Editor) accessBlock(c *ui.Context, r *row, x, y float32) {
	b := r.leaf.Block
	role := ui.RoleText
	switch b.Kind {
	case "heading":
		role = ui.RoleHeading
	case "bullet", "numbered", "task":
		role = ui.RoleListItem
	case "image":
		role = ui.RoleImage
	case "cell":
		role = ui.RoleCell
		if r.tableHeader {
			role = ui.RoleColumnHeader
		}
	case "rule":
		role = ui.RoleSeparator
	}
	n := ui.Box(c.Key("access-block-" + b.ID)).Absolute().Left(r.rect.X - x).Top(r.rect.Y - y).Width(max(1, r.rect.W)).Height(max(1, r.rect.H)).
		Role(role).PassThrough().ReadOnly(e.ReadOnly)
	accessOnlyName(n.Access, func() string {
		// Bound semantic names; native text ranges retain the remaining content.
		name := e.Engine.TextRange(r.leaf.Start, min(r.leaf.End, r.leaf.Start+accessWindowHalf))
		if b.Kind == "image" && name == "" {
			return i18n.T("图片")
		}
		if b.Kind == "math" {
			return i18n.T("公式") + " " + name
		}
		return name
	})
	if b.Kind == "heading" {
		n.Level(b.Level)
	}
	if b.Kind == "cell" {
		n.ColumnIndex(r.leaf.Index + 1).ColumnSpan(max(1, b.ColSpan)).RowSpan(max(1, b.RowSpan))
	}
	if b.Kind == "task" {
		n.Checked(b.Checked)
	}
	if b.Kind == "code" {
		n.RoleDescription(i18n.T("代码块"))
	}
	if b.Kind == "math" {
		n.RoleDescription(i18n.T("公式"))
	}
}

func (e *Editor) accessText() string {
	n := e.Len()
	if n <= accessWindowThreshold {
		return e.displayText()
	}
	sel := e.Selection().Range
	lo := max(0, (sel.Start-accessWindowHalf)/accessWindowStep*accessWindowStep)
	hi := min(n, ((max(sel.End, sel.Start)+accessWindowHalf+accessWindowStep-1)/accessWindowStep)*accessWindowStep)
	if hi-lo > 4*accessWindowHalf {
		hi = min(n, lo+4*accessWindowHalf)
	}
	rev := e.Revision()
	if e.accessDoc == e.Doc && e.accessRev == rev && e.accessStart == lo && e.accessEnd == hi {
		return e.accessVal
	}
	e.accessVal = e.Engine.TextRange(lo, hi)
	e.accessDoc, e.accessRev, e.accessStart, e.accessEnd = e.Doc, rev, lo, hi
	return e.accessVal
}
