package backend

import (
	"context"
	"errors"
	"slices"
)

// Like GitHalo's WorktreeState, a pending operation belongs to the worktree
// and HEAD the user reviewed, never to whichever repository is selected later.
type nativeFormTarget struct {
	repository              KernelRepositoryReference
	head, branch, operation string
}

func (n *NativeOwner) bindFormTarget(kind string) {
	n.formTarget = nil
	if n.current == nil || n.state.Selected == nil || slices.Contains([]string{"Preferences", "SignIn", "CloneRepository", "CreateRepository"}, kind) {
		return
	}
	n.formTarget = &nativeFormTarget{n.state.Selected.Repository.KernelRepositoryReference, n.status.Head, n.status.Branch, n.status.Operation}
}

func (n *NativeOwner) verifyFormTarget(ctx context.Context) error {
	target := n.formTarget
	if target == nil {
		return nil
	}
	if n.current == nil || n.state.Selected == nil || target.repository != n.state.Selected.Repository.KernelRepositoryReference {
		return errors.New("repository changed; reopen the operation")
	}
	status, err := n.current.Status(ctx)
	if err != nil {
		return err
	}
	if status.Head != target.head || status.Branch != target.branch || status.Operation != target.operation {
		return errors.New("branch or operation changed; review the current repository before retrying")
	}
	return nil
}
