package backend

import (
	"context"
	"errors"
	"strings"
)

func (n *NativeOwner) shelfForm() error {
	entries, err := n.current.Shelves()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return errors.New("no saved shelves are available")
	}
	choices := []KernelDialogChoice{}
	for _, entry := range entries {
		choices = append(choices, KernelDialogChoice{ID: entry.ID, Label: entry.Name + " · " + entry.Branch})
	}
	n.form("NativeShelf", "menu.show-shelves", []KernelDialogField{{ID: "entry", LabelKey: "native.shelfEntry", Kind: "select", Value: choices[0].ID, Choices: choices}})
	n.state.CurrentPopup.Actions = []KernelDialogAction{{ID: "preview", LabelKey: "native.previewShelf", Fields: []string{"entry"}}, {ID: "restore", LabelKey: "native.restoreShelf", Primary: true, Fields: []string{"entry"}}, {ID: "discard", LabelKey: "native.removeShelf", Destructive: true, Fields: []string{"entry"}}, {ID: "cancel", LabelKey: "settings.cancel"}}
	return nil
}

func (n *NativeOwner) replyShelf(ctx context.Context, reply KernelPopupReply) error {
	if n.state.CurrentPopup.Type == "NativeSaveShelf" {
		name, _ := reply.Values["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return errors.New("enter a shelf name")
		}
		paths := []string{}
		for _, file := range n.state.Selected.Files {
			if n.include[file.Path] {
				paths = append(paths, file.Path)
			}
		}
		if len(paths) == 0 {
			return errors.New("select files to shelve")
		}
		status, err := n.current.StatusWithContent(ctx)
		if err != nil {
			return err
		}
		if _, err = n.current.SaveShelf(ctx, name, paths); err != nil {
			return err
		}
		keep, _ := reply.Values["keep"].(bool)
		if !keep {
			if err = n.discardFiles(ctx, status.Fingerprint, paths); err != nil {
				return errors.New("shelf saved; working changes could not be cleared: " + err.Error())
			}
		}
	} else {
		id, _ := reply.Values["entry"].(string)
		entry, patch, _, err := n.current.ReadShelf(id)
		if err != nil {
			return err
		}
		switch reply.Action {
		case "preview":
			text := string(patch)
			n.form("NativeShelfPreview", "native.previewShelf", []KernelDialogField{{ID: "patch", LabelKey: "native.shelfEntry", Kind: "diff", Diff: &Diff{Kind: "text", Text: &text}, DiffPath: entry.Name, ReadOnly: true}})
			n.state.CurrentPopup.Actions = []KernelDialogAction{{ID: "cancel", LabelKey: "settings.cancel"}}
			return nil
		case "restore":
			if err = n.current.ApplyShelf(ctx, id); err != nil {
				return err
			}
		case "discard":
			n.confirm("native.removeShelf", entry.Name, func(ctx context.Context) error {
				path, err := n.current.ShelfPath(id)
				if err != nil {
					return err
				}
				return n.recycle(path)
			})
			return nil
		default:
			return errors.New("unknown shelf operation")
		}
	}
	n.state.CurrentPopup = nil
	n.state.Popups = nil
	n.formTarget = nil
	_, err := n.refresh(ctx, true)
	return err
}
