package document

import (
	"errors"
	"fmt"
	"slices"
)

// FrozenDocument owns immutable blocks. Callers obtain a mutable copy with Clone;
// no shared node escapes to the editor or a background writer.
type FrozenDocument struct{ doc *Document }

func (f FrozenDocument) Clone() *Document { return f.doc.Clone() }

// Freeze shares unchanged blocks with the last frozen revision. Reconciliation
// still compares the tree, but copies only changed subtrees. The mutable editing
// model remains isolated, including public Capture/Restore and IME snapshots.
func (e *Engine) Freeze() FrozenDocument {
	old := map[string]*Block{}
	var index func([]*Block)
	index = func(bs []*Block) {
		for _, b := range bs {
			old[b.ID] = b
			index(b.Children)
		}
	}
	if e.frozen.doc != nil {
		index(e.frozen.doc.Blocks)
	}
	var freeze func(*Block) *Block
	freeze = func(b *Block) *Block {
		previous := old[b.ID]
		children := slices.Clone(b.Children)
		shared := previous != nil && len(previous.Children) == len(children)
		for i, child := range children {
			children[i] = freeze(child)
			shared = shared && previous.Children[i] == children[i]
		}
		if shared {
			x, y := *previous, *b
			x.Children, y.Children = nil, nil
			placement := x.MapList == nil && y.MapList == nil || x.MapList != nil && y.MapList != nil && *x.MapList == *y.MapList
			if placement && SameBlock(&x, &y) {
				return previous
			}
		}
		out := *b
		out.Runs, out.Comments, out.Widths = slices.Clone(b.Runs), slices.Clone(b.Comments), slices.Clone(b.Widths)
		if b.MapList != nil {
			placement := *b.MapList
			out.MapList = &placement
		}
		out.Children = children
		return &out
	}
	d := *e.Doc
	d.Blocks = make([]*Block, len(e.Doc.Blocks))
	for i, b := range e.Doc.Blocks {
		d.Blocks[i] = freeze(b)
	}
	e.frozen = FrozenDocument{&d}
	return e.frozen
}

func (e *Engine) sharedCapture() Snapshot {
	return Snapshot{e.Freeze().doc, e.Anchor, e.Caret, e.Typing, e.Explicit}
}

// TryEdit publishes one validated structural transaction. Rejection restores
// content, selection, revisions and history; caller errors are returned unchanged.
// Callback panics are converted to errors so a host can report a rejected edit.
func (e *Engine) TryEdit(change func() error) (err error) {
	if e.ReadOnly {
		return errors.New("document is read-only")
	}
	if e.depth > 0 {
		return change()
	}
	e.notifyBeforeChange()
	before := e.sharedCapture()
	version, revision := e.version, e.revision
	textChange, readOnly := e.textChange, e.ReadOnly
	undo, redo, group := e.undo, e.redo, e.lastEditGroup
	e.depth++
	defer func() {
		e.depth--
		if fault := recover(); fault != nil {
			err = fmt.Errorf("document edit failed: %v", fault)
		}
		if err != nil {
			e.Doc, e.Anchor, e.Caret = before.Doc.Clone(), before.Anchor, before.Caret
			e.Typing, e.Explicit = before.Typing, before.Explicit
			e.version, e.revision, e.undo, e.redo, e.lastEditGroup = version, revision, undo, redo, group
			e.textChange, e.ReadOnly = textChange, readOnly
		}
		e.indexDoc, e.hiddenDoc = nil, nil
	}()
	if err = change(); err != nil {
		return err
	}
	dropStrayColors(e.Doc.Blocks)
	if err = e.Doc.Validate(); err != nil {
		return err
	}
	if SameDocument(before.Doc, e.Doc) {
		return nil
	}
	e.recordUndo(historyEntry{state: before})
	e.version++
	e.revision++
	e.recordPublished()
	return nil
}

// Preview exercises the same engine operations in an isolated document. It
// never publishes content, history, selection or callbacks to the live editor.
func (e *Engine) Preview(change func(*Engine) error) (Snapshot, error) {
	work := NewEngine(e.Doc)
	work.Anchor, work.Caret, work.Typing, work.Explicit = e.Anchor, e.Caret, e.Typing, e.Explicit
	work.ReadOnly = e.ReadOnly
	if err := work.TryEdit(func() error { return change(work) }); err != nil {
		return Snapshot{}, err
	}
	return work.Capture(), nil
}
