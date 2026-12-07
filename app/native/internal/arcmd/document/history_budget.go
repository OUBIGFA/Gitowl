package document

// DefaultHistoryBudget bounds retained history using conservative byte charges.
// Shared blocks/strings may be charged more than once; this is not a heap meter.
const DefaultHistoryBudget = 32 << 20

func historyCharge(h historyEntry) int {
	charge := 256
	runs := func(rs []Run) {
		for _, r := range rs {
			charge += 256 + len(r.Text) + len(r.Style.Link) + len(r.Style.Color) + len(r.Style.Highlight) + len(r.Style.Annotation) + len(r.Style.AnnotationColor) + len(r.Style.Script)
		}
	}
	comments := func(cs []InlineComment) {
		for _, c := range cs {
			charge += 24 + len(c.Text)
		}
	}
	if h.state.Doc == nil {
		runs(h.runs)
		comments(h.comments)
		return charge
	}
	d := h.state.Doc
	charge += len(d.ImportSource) + len(d.Frontmatter) + len(d.Cover) + len(d.Icon) + len(d.Format)
	var walk func([]*Block)
	walk = func(bs []*Block) {
		for _, b := range bs {
			charge += 512 + len(b.ID) + len(b.URL) + len(b.Language) + len(b.Kind) + len(b.NoteLabel) + len(b.Color) + len(b.Background) + len(b.Emoji) + 4*len(b.Widths) + 8*len(b.Children)
			runs(b.Runs)
			comments(b.Comments)
			walk(b.Children)
		}
	}
	walk(d.Blocks)
	return charge
}

// SetHistoryBudget changes the session's memory allowance without changing the
// file. Oldest entries are discarded first; an oversize entry is not retained.
func (e *Engine) SetHistoryBudget(bytes int) {
	if bytes <= 0 {
		bytes = DefaultHistoryBudget
	}
	e.historyBudget = bytes
	e.trimHistory()
}

// HistoryBytes reports the conservative charge of undo and redo entries.
func (e *Engine) HistoryBytes() int {
	n := 0
	for _, stack := range [][]historyEntry{e.undo, e.redo} {
		for _, h := range stack {
			n += h.charge
		}
	}
	return n
}

func (e *Engine) trimHistory() {
	budget := e.historyBudget
	if budget <= 0 {
		budget = DefaultHistoryBudget
	}
	for len(e.undo) > 200 {
		e.undo[0] = historyEntry{}
		e.undo = e.undo[1:]
	}
	used := e.HistoryBytes()
	for used > budget && len(e.undo) > 0 {
		used -= e.undo[0].charge
		e.undo[0] = historyEntry{}
		e.undo = e.undo[1:]
	}
	for used > budget && len(e.redo) > 0 {
		used -= e.redo[0].charge
		e.redo[0] = historyEntry{}
		e.redo = e.redo[1:]
	}
	if len(e.undo) == 0 {
		e.lastEditGroup = ""
	}
}

// Charge immutable entries once; typing must not traverse old document trees.
func chargedHistory(h historyEntry) historyEntry { h.charge = historyCharge(h); return h }
