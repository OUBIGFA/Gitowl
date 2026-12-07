package document

import (
	"errors"
	"slices"
)

// EditPosition is the selection and pending style at a committed revision.
type EditPosition struct {
	Anchor, Caret int
	Typing        Style
	Explicit      bool
}

// BlockChange owns before/after copies of one top-level block. A nil side means
// insertion or deletion. Nested rich structures and stable IDs remain intact.
type BlockChange struct {
	ID            string
	Before, After *Block
}

// CommittedChange is a reversible, source-checked change, not an OS input event.
// Order is present only when top-level blocks were inserted, removed or moved.
type CommittedChange struct {
	Before, After           EditPosition
	Blocks                  []BlockChange
	BeforeOrder, AfterOrder []string
	BeforePage, AfterPage   *Document
}

// EditLog is explicitly enabled, kept in memory, and never sent or saved by the
// application. It contains document text; callers must choose any export.
type EditLog struct {
	Initial Snapshot
	Changes []CommittedChange
}
type editRecorder struct {
	log     EditLog
	last    Snapshot
	version uint64
}

func position(s Snapshot) EditPosition { return EditPosition{s.Anchor, s.Caret, s.Typing, s.Explicit} }

func (e *Engine) StartRecording() {
	s := e.Capture()
	e.recorder = &editRecorder{log: EditLog{Initial: s}, last: s, version: e.version}
}
func (e *Engine) StopRecording() EditLog {
	if e.recorder == nil {
		return EditLog{}
	}
	// Pairing and host commands can move the caret after publishing their
	// content. Retain that final view state without inventing an input event.
	last := e.recorder.last
	now := EditPosition{e.Anchor, e.Caret, e.Typing, e.Explicit}
	if position(last) != now {
		e.recorder.log.Changes = append(e.recorder.log.Changes, CommittedChange{Before: position(last), After: now})
	}
	log := e.recorder.log
	e.recorder = nil
	return log
}

func (e *Engine) recordPublished() {
	r := e.recorder
	if r == nil || r.version == e.version {
		return
	}
	next := e.sharedCapture()
	change := diffSnapshots(r.last, next)
	r.log.Changes = append(r.log.Changes, change)
	r.last, r.version = next, e.version
}

func pageOnly(d *Document) *Document { out := *d; out.Blocks = nil; return &out }
func blockOrder(d *Document) []string {
	ids := make([]string, len(d.Blocks))
	for i, b := range d.Blocks {
		ids[i] = b.ID
	}
	return ids
}
func blockMap(d *Document) map[string]*Block {
	out := make(map[string]*Block, len(d.Blocks))
	for _, b := range d.Blocks {
		out[b.ID] = b
	}
	return out
}

func diffSnapshots(a, b Snapshot) CommittedChange {
	c := CommittedChange{Before: position(a), After: position(b)}
	old, next := blockMap(a.Doc), blockMap(b.Doc)
	for _, block := range a.Doc.Blocks {
		if SameBlock(block, next[block.ID]) {
			continue
		}
		item := BlockChange{ID: block.ID, Before: block.Clone()}
		if n := next[block.ID]; n != nil {
			item.After = n.Clone()
		}
		c.Blocks = append(c.Blocks, item)
	}
	for _, block := range b.Doc.Blocks {
		if old[block.ID] == nil {
			c.Blocks = append(c.Blocks, BlockChange{ID: block.ID, After: block.Clone()})
		}
	}
	x, y := blockOrder(a.Doc), blockOrder(b.Doc)
	if !slices.Equal(x, y) {
		c.BeforeOrder, c.AfterOrder = x, y
	}
	xp, yp := pageOnly(a.Doc), pageOnly(b.Doc)
	if !SameDocument(xp, yp) {
		c.BeforePage, c.AfterPage = xp, yp
	}
	return c
}

// Replay validates each baseline and output. It neither invokes UI callbacks
// nor regenerates IDs, so replay is independent of clock and random state.
func Replay(log EditLog) (*Engine, error) {
	if log.Initial.Doc == nil {
		return nil, errors.New("replay has no initial document")
	}
	if err := log.Initial.Doc.Validate(); err != nil {
		return nil, err
	}
	e := NewEngine(log.Initial.Doc)
	e.Anchor, e.Caret, e.Typing, e.Explicit = log.Initial.Anchor, log.Initial.Caret, log.Initial.Typing, log.Initial.Explicit
	for _, c := range log.Changes {
		if position(Snapshot{Anchor: e.Anchor, Caret: e.Caret, Typing: e.Typing, Explicit: e.Explicit}) != c.Before {
			return nil, errors.New("replay selection baseline differs")
		}
		if c.BeforePage != nil && !SameDocument(pageOnly(e.Doc), c.BeforePage) {
			return nil, errors.New("replay metadata baseline differs")
		}
		if c.BeforeOrder != nil && !slices.Equal(blockOrder(e.Doc), c.BeforeOrder) {
			return nil, errors.New("replay block order differs")
		}
		blocks := blockMap(e.Doc)
		seen := map[string]bool{}
		for _, delta := range c.Blocks {
			if seen[delta.ID] || !SameBlock(blocks[delta.ID], delta.Before) {
				return nil, errors.New("replay block baseline differs")
			}
			seen[delta.ID] = true
			if delta.After == nil {
				delete(blocks, delta.ID)
			} else {
				if delta.After.ID != delta.ID {
					return nil, errors.New("replay block identity differs")
				}
				blocks[delta.ID] = delta.After.Clone()
			}
		}
		order := c.AfterOrder
		if order == nil {
			order = blockOrder(e.Doc)
		}
		if len(order) != len(blocks) {
			return nil, errors.New("replay order omits blocks")
		}
		if c.AfterPage != nil {
			e.Doc = pageOnly(c.AfterPage)
		}
		e.Doc.Blocks = nil
		seen = map[string]bool{}
		for _, id := range order {
			if blocks[id] == nil || seen[id] {
				return nil, errors.New("invalid replay order")
			}
			seen[id] = true
			e.Doc.Blocks = append(e.Doc.Blocks, blocks[id])
		}
		if err := e.Doc.Validate(); err != nil {
			return nil, err
		}
		e.Anchor, e.Caret, e.Typing, e.Explicit = c.After.Anchor, c.After.Caret, c.After.Typing, c.After.Explicit
		e.version++
		e.revision++
		e.InvalidateIndex()
	}
	return e, nil
}
