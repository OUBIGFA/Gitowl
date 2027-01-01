package backend

import (
	"context"
	"errors"
	"slices"
	"strings"
)

func operationChoice(id, label, value string, choices ...string) KernelDialogField {
	field := KernelDialogField{ID: id, LabelKey: label, Kind: "select", Value: value}
	for _, choice := range choices {
		field.Choices = append(field.Choices, KernelDialogChoice{ID: choice, Label: "native.strategy." + choice})
	}
	return field
}

func (n *NativeOwner) gitOperationForm(ctx context.Context, id, target string) error {
	switch id {
	case "pull-options":
		n.form("NativePull", "menu.pull-options", []KernelDialogField{operationChoice("strategy", "native.strategy", "ff-only", "ff-only", "merge", "rebase")})
	case "branch-upstream":
		choices := []KernelDialogChoice{}
		for _, group := range n.state.Workspace.Branches {
			for _, branch := range group.Items {
				if branch.Remote {
					choices = append(choices, KernelDialogChoice{ID: branch.Ref, Label: branch.Name})
				}
			}
		}
		if len(choices) == 0 {
			return errors.New("fetch a remote branch before setting its upstream")
		}
		n.form("NativeUpstream", "menu.branch-upstream", []KernelDialogField{{ID: "ref", Kind: "select", LabelKey: "native.upstream", Value: choices[0].ID, Choices: choices}})
	case "merge-options", "rebase-branch", "squash-and-merge-branch":
		choices := []KernelDialogChoice{}
		for _, group := range n.state.Workspace.Branches {
			for _, branch := range group.Items {
				if !branch.Current {
					choices = append(choices, KernelDialogChoice{ID: branch.Ref, Label: branch.Name})
				}
			}
		}
		if len(choices) == 0 {
			return errors.New("no other branch is available")
		}
		value := choices[0].ID
		if target != "" {
			value = target
		}
		strategy := "merge"
		switch id {
		case "rebase-branch":
			strategy = "rebase"
		case "squash-and-merge-branch":
			strategy = "squash"
		}
		n.form("NativeMerge", "menu."+id, []KernelDialogField{{ID: "ref", Kind: "select", LabelKey: "native.targetBranch", Value: value, Choices: choices}, operationChoice("strategy", "native.strategy", strategy, "merge", "no-ff", "ff-only", "squash", "rebase")})
	case "reset-commit":
		n.form("NativeReset", "native.resetCommit", []KernelDialogField{{ID: "sha", LabelKey: "native.resetCommit", Kind: "readonly", ReadOnly: true, Value: target, Text: target}, operationChoice("strategy", "native.strategy", "soft", "soft", "mixed", "keep")})
		n.state.CurrentPopup.Actions[0].Destructive = true
	case "undo-commit":
		if n.status.Head == "" {
			return errors.New("there is no commit to undo")
		}
		parent, err := n.current.Run(ctx, nil, "rev-parse", "--verify", "HEAD^")
		if err != nil {
			return err
		}
		return n.gitOperationForm(ctx, "reset-commit", strings.TrimSpace(string(parent)))
	default:
		return errors.New("unknown Git operation")
	}
	return nil
}

func (n *NativeOwner) replyGitOperation(ctx context.Context, popup *KernelPopupPresentation, reply KernelPopupReply) error {
	value := func(id string) string { s, _ := reply.Values[id].(string); return s }
	choice := func(id string) (string, error) {
		v := value(id)
		for _, field := range popup.Fields {
			if field.ID == id && slices.ContainsFunc(field.Choices, func(c KernelDialogChoice) bool { return c.ID == v }) {
				return v, nil
			}
		}
		return "", errors.New("operation selection changed")
	}
	if popup.Type == "NativeUpstream" {
		ref, err := choice("ref")
		if err != nil {
			return err
		}
		if n.status.Branch == "" {
			return errors.New("select a local branch")
		}
		_, err = n.current.Run(ctx, nil, "branch", "--set-upstream-to="+ref, "--", n.status.Branch)
		return err
	}
	strategy, err := choice("strategy")
	if err != nil {
		return err
	}
	switch popup.Type {
	case "NativePull":
		args := []string{"pull"}
		switch strategy {
		case "ff-only":
			args = append(args, "--ff-only")
		case "merge":
			args = append(args, "--no-rebase")
		case "rebase":
			args = append(args, "--rebase", "--autostash")
		}
		return n.runRemote(ctx, args...)
	case "NativeMerge":
		ref, err := choice("ref")
		if err != nil {
			return err
		}
		if n.status.Operation != "" {
			return errors.New("finish the current Git operation first")
		}
		if strategy == "rebase" {
			return n.runRemote(context.WithoutCancel(ctx), "rebase", "--autostash", ref)
		}
		args := []string{"merge"}
		if strategy != "merge" {
			args = append(args, "--"+strategy)
		}
		return n.runRemote(context.WithoutCancel(ctx), append(args, "--", ref)...)
	case "NativeReset":
		if n.status.Operation != "" {
			return errors.New("finish the current operation before resetting")
		}
		sha, _ := popup.Fields[0].Value.(string)
		_, err := n.current.Run(ctx, nil, "reset", "--"+strategy, sha, "--")
		return err
	}
	return errors.New("unknown operation form")
}

func (n *NativeOwner) worktreeOperation(ctx context.Context, key, path string) error {
	worktrees := n.state.Workspace.Worktrees
	i := slices.IndexFunc(worktrees, func(w KernelWorkspaceWorktree) bool { return w.Path == path })
	if i < 0 || worktrees[i].Main {
		return errors.New("worktree selection changed")
	}
	w := worktrees[i]
	switch key {
	case "native.lockWorktree":
		_, err := n.current.Run(ctx, nil, "worktree", "lock", "--", path)
		return err
	case "native.unlockWorktree":
		_, err := n.current.Run(ctx, nil, "worktree", "unlock", "--", path)
		return err
	case "native.removeWorktree":
		if w.Current || w.Locked {
			return errors.New("unlock and leave this worktree before removing it")
		}
		n.confirm(key, path, func(ctx context.Context) error {
			// Re-read Git's registration at confirmation: another tool can lock
			// or replace the worktree while the confirmation is open.
			data, err := n.current.Run(ctx, nil, "worktree", "list", "--porcelain", "-z")
			if err != nil {
				return err
			}
			current := nativeWorktrees(data, n.current.Path)
			i := slices.IndexFunc(current, func(w KernelWorkspaceWorktree) bool { return w.Path == path })
			if i < 0 || current[i].Main || current[i].Current || current[i].Locked {
				return errors.New("worktree changed; review it before removing")
			}
			repository, err := n.git.Open(ctx, path)
			if err != nil {
				return err
			}
			if repository.Path != path || repository.CommonDir != n.current.CommonDir {
				return errors.New("worktree repository changed")
			}
			status, err := repository.Status(ctx)
			if err != nil {
				return err
			}
			if len(status.Files) > 0 || status.Operation != "" {
				return errors.New("commit or stash this worktree's changes before removing it")
			}
			if err = n.recycle(path); err != nil {
				return err
			}
			// The directory is safely recycled; remove only its registration.
			// Global prune would also forget unrelated offline worktrees.
			_, err = n.current.Run(ctx, nil, "worktree", "remove", "--", path)
			return err
		})
		return nil
	}
	return errors.New("unknown worktree operation")
}
