package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type RebasePlan struct {
	Head, Branch, Base, Todo string
	Commits                  []string
}

// GitHalo previews the exact ancestry and supplies Git's sequence editor with
// an explicit plan. Only known commits and supported actions are accepted;
// arbitrary shell commands and `exec` lines cannot enter the todo file.
func (r *Repository) PrepareRebase(ctx context.Context, from string) (RebasePlan, error) {
	var plan RebasePlan
	if !objectID(from) {
		return plan, errors.New("a full commit object ID is required")
	}
	status, err := r.Status(ctx)
	if err != nil {
		return plan, err
	}
	if status.Operation != "" || status.Branch == "" || len(status.Files) > 0 {
		return plan, errors.New("commit or stash changes before rebasing a local branch")
	}
	if _, err = r.Run(ctx, nil, "merge-base", "--is-ancestor", from, status.Head); err != nil {
		return plan, errors.New("select an ancestor of the current branch")
	}
	parents, err := r.Run(ctx, nil, "rev-list", "--parents", "-n", "1", from)
	if err != nil {
		return plan, err
	}
	fields := strings.Fields(string(parents))
	if len(fields) > 1 {
		plan.Base = fields[1]
	}
	span := status.Head
	if plan.Base != "" {
		span = plan.Base + ".." + status.Head
	}
	data, err := r.Run(ctx, nil, "rev-list", "--reverse", "--topo-order", "--parents", span)
	if err != nil {
		return plan, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 2 {
			return plan, errors.New("this range contains merge commits; choose a linear range")
		}
		if len(fields) > 0 {
			plan.Commits = append(plan.Commits, fields[0])
			plan.Todo += "pick " + fields[0] + "\n"
		}
	}
	plan.Head, plan.Branch = status.Head, status.Branch
	return plan, nil
}

func (r *Repository) ApplyRebase(ctx context.Context, plan RebasePlan, todo string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	status, err := r.Status(ctx)
	if err != nil {
		return err
	}
	if status.Head != plan.Head || status.Branch != plan.Branch || status.Operation != "" || len(status.Files) > 0 {
		return errors.New("branch or working changes changed; reopen the rebase plan")
	}
	seen := map[string]bool{}
	hasPrevious := false
	var verified strings.Builder
	for _, line := range strings.Split(todo, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 || !slices.Contains([]string{"pick", "drop", "fixup", "squash"}, fields[0]) || !slices.Contains(plan.Commits, fields[1]) || seen[fields[1]] {
			return errors.New("each listed commit must occur once using pick, drop, fixup or squash")
		}
		if (fields[0] == "fixup" || fields[0] == "squash") && !hasPrevious {
			return errors.New("a fixup or squash needs a preceding kept commit")
		}
		seen[fields[1]] = true
		if fields[0] != "drop" {
			hasPrevious = true
		}
		verified.WriteString(fields[0] + " " + fields[1] + "\n")
	}
	if len(seen) != len(plan.Commits) {
		return errors.New("mark omitted commits as drop explicitly")
	}
	dir, err := os.MkdirTemp(r.GitDir, "gitowl-rebase-")
	if err != nil {
		return err
	}
	file := filepath.Join(dir, "todo")
	if err = os.WriteFile(file, []byte(verified.String()), 0600); err != nil {
		return err
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(filepath.ToSlash(value), "'", `'\''`) + "'" }
	// The fixed cp program comes from the packaged Git shell. The todo data
	// is a file, not executable content, and its path is shell-quoted.
	env := append(slices.Clone(r.Environment), "GIT_SEQUENCE_EDITOR=cp "+quote(file), "GIT_EDITOR=true")
	args := []string{"rebase", "--interactive"}
	if plan.Base == "" {
		args = append(args, "--root")
	} else {
		args = append(args, plan.Base)
	}
	_, err = r.RunWithEnvironment(context.WithoutCancel(ctx), env, args...)
	return err
}
