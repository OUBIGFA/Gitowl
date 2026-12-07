package document

// AllowsBlockBackground names the prose blocks that can carry a semantic fill.
func AllowsBlockBackground(kind string) bool {
	switch kind {
	case "paragraph", "heading", "bullet", "numbered", "task", "quote", "toggle", "footnote":
		return true
	}
	return false
}

func AllowsBackground(kind string) bool { return kind == "cell" || AllowsBlockBackground(kind) }

// SetBlockBackground is one undoable edit and preserves unrelated block data.
func (e *Engine) SetBlockBackground(id, color string) {
	if color != "" && !oneOf(color, TextHighlights) {
		return
	}
	if parent, index := e.find(id); parent != nil && AllowsBlockBackground((*parent)[index].Kind) {
		e.Edit(func() { (*parent)[index].Background = color })
	}
}

func (e *Engine) SetBlocksBackground(ids []string, color string) {
	if color != "" && !oneOf(color, TextHighlights) {
		return
	}
	e.Edit(func() {
		for _, i := range e.exactSet(ids) {
			if b := e.Doc.Blocks[i]; AllowsBlockBackground(b.Kind) {
				b.Background = color
			}
		}
	})
}
