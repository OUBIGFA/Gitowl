package gitcli

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

type BlameLine struct {
	Commit, Author, Summary, Text string
	Line                          int
}

// Follow renames at one fixed revision, with literal pathspecs so names such
// as [draft].txt cannot turn a single-file history into a wildcard query.
func (r *Repository) FileHistory(ctx context.Context, revision, path string) ([]Commit, error) {
	if !objectID(revision) {
		return nil, errors.New("a full commit object ID is required")
	}
	data, err := r.Run(ctx, nil, "--literal-pathspecs", "log", "--follow", "--encoding=UTF-8", "--format=%H%x00%P%x00%s%x00%b%x00%an%x00%ae%x00%aI%x00", "--max-count=100", revision, "--", path)
	if err != nil {
		return nil, err
	}
	return parseHistory(data), nil
}

// Resolve a followed file's name at an older revision. Git emits status and
// rename paths with NUL framing, so tabs/newlines in names remain unambiguous.
func (r *Repository) HistoricalPath(ctx context.Context, head, revision, path string) (string, error) {
	if !objectID(head) || !objectID(revision) {
		return "", errors.New("a full commit object ID is required")
	}
	if _, err := r.Run(ctx, nil, "merge-base", "--is-ancestor", revision, head); err != nil {
		var command *CommandError
		if errors.As(err, &command) && command.ExitCode == 1 {
			return path, nil
		}
		return "", err
	}
	// The selected commit need not touch the file and therefore may not occur
	// in a --follow log. Traverse only renames after the requested revision.
	data, err := r.Run(ctx, nil, "log", "--follow", "--format=", "--name-status", "-z", revision+".."+head, "--", path)
	if err != nil {
		return "", err
	}
	parts := strings.Split(string(data), "\x00")
	current := path
	for i := 0; i < len(parts); i++ {
		status := strings.TrimSpace(parts[i])
		if strings.HasPrefix(status, "R") && i+2 < len(parts) {
			old, new := parts[i+1], parts[i+2]
			if new == current {
				current = old
			}
			i += 2
		}
	}
	return current, nil
}

// Git's line-porcelain format repeats attribution for every content line.
// Parse the machine header and the tab-prefixed content instead of splitting
// source text on whitespace; original Unicode and empty lines survive.
func (r *Repository) Blame(ctx context.Context, revision, path string) ([]BlameLine, error) {
	if !objectID(revision) {
		return nil, errors.New("a full commit object ID is required")
	}
	data, err := r.Run(ctx, nil, "--literal-pathspecs", "blame", "--line-porcelain", "--encoding=UTF-8", revision, "--", path)
	if err != nil {
		return nil, err
	}
	var result []BlameLine
	var current BlameLine
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "\t") {
			if current.Commit == "" || current.Line < 1 {
				return nil, errors.New("invalid Git blame record")
			}
			current.Text = strings.TrimPrefix(line, "\t")
			result = append(result, current)
			current = BlameLine{}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && objectID(fields[0]) {
			n, e := strconv.Atoi(fields[2])
			if e != nil {
				return nil, e
			}
			current = BlameLine{Commit: fields[0], Line: n}
		} else if value, ok := strings.CutPrefix(line, "author "); ok {
			current.Author = value
		} else if value, ok := strings.CutPrefix(line, "summary "); ok {
			current.Summary = value
		}
	}
	return result, nil
}
