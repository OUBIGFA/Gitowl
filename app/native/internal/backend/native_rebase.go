package backend

import (
	"context"
	"errors"
)

func (n *NativeOwner) rebaseForm(ctx context.Context, from string) error {
	plan, err := n.current.PrepareRebase(ctx, from)
	if err != nil {
		return err
	}
	n.rebasePlan = &plan
	n.form("NativeInteractiveRebase", "native.interactiveRebase", []KernelDialogField{{ID: "todo", LabelKey: "native.rebaseTodo", Kind: "multiline", Value: plan.Todo, Height: 240}})
	n.state.CurrentPopup.DescriptionKey = "native.rebaseInstructions"
	n.state.CurrentPopup.Actions[0].Destructive = true
	return nil
}
func (n *NativeOwner) replyRebase(ctx context.Context, reply KernelPopupReply) error {
	if n.rebasePlan == nil {
		return errors.New("rebase plan expired")
	}
	todo, _ := reply.Values["todo"].(string)
	err := n.current.ApplyRebase(ctx, *n.rebasePlan, todo)
	if err != nil {
		status, readErr := n.current.Status(ctx)
		if readErr == nil && status.Operation == "" && status.Head == n.rebasePlan.Head {
			return err
		}
	}
	n.rebasePlan = nil
	n.state.CurrentPopup = nil
	n.state.Popups = nil
	n.formTarget = nil
	_, refreshErr := n.refresh(ctx, true)
	return errors.Join(err, refreshErr)
}
