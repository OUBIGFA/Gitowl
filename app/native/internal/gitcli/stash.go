package gitcli

import "context"

// Stash invokes an internal `git clean ... :/` for untracked files. Propagating
// --literal-pathspecs makes that root pathspec a literal filename and silently
// leaves the files behind. This whole-worktree operation has no caller pathspec;
// restore Git's own pathspec semantics only here, keeping literal reads elsewhere.
func (r *Repository) CreateStash(ctx context.Context, message string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "--no-literal-pathspecs", "stash", "push", "--include-untracked", "-m", message)
	return err
}
