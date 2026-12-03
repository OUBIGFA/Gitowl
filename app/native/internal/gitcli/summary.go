package gitcli

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// CommitSummary describes one commit's first-parent change statistics.
type CommitSummary struct {
	ID                    string
	Files, Added, Deleted int
}

func (r *Repository) summaryKey(base, commit string) string {
	return "summary\x00" + r.CommonDir + "\x00" + base + "\x00" + commit
}

// Summaries batches only cache misses, preserving request order and duplicates.
// Each immutable commit shares the existing cache and in-flight read with
// SummaryBetween; no second cache or retained batch payload grows with scrolling.
func (r *Repository) Summaries(ctx context.Context, commits []string) ([]CommitSummary, error) {
	for _, commit := range commits {
		if !objectID(commit) {
			return nil, errors.New("a full commit object ID is required")
		}
	}
	e := r.engine
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data := make(map[string][]byte, len(commits))
		var missing []string
		var wait *objectLoad
		e.mu.Lock()
		for _, commit := range commits {
			if _, seen := data[commit]; seen {
				continue
			}
			key := r.summaryKey("", commit)
			if cached, ok := e.cache.get(key); ok {
				data[commit] = cached
				e.hits.Add(1)
			} else {
				data[commit] = nil
				missing = append(missing, commit)
				if flight := e.loads[key]; flight != nil {
					wait = flight
				}
			}
		}
		// Wait before reserving any keys so overlapping batches cannot each
		// hold a key needed by the other. Cancelled owners do not cancel peers.
		if wait != nil {
			e.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-wait.done:
			}
			if wait.err != nil && !errors.Is(wait.err, context.Canceled) && !errors.Is(wait.err, context.DeadlineExceeded) {
				return nil, wait.err
			}
			continue
		}
		for _, commit := range missing {
			e.loads[r.summaryKey("", commit)] = &objectLoad{done: make(chan struct{})}
		}
		e.mu.Unlock()
		if len(missing) > 0 {
			var loaded map[string][]byte
			raw, err := r.Run(ctx, strings.NewReader(strings.Join(missing, "\n")+"\n"), "show", "--format=%H", "--first-parent", "--numstat", "-z", "--stdin", "--")
			if err == nil {
				loaded, err = splitSummaries(raw, missing)
			}
			e.mu.Lock()
			for _, commit := range missing {
				key := r.summaryKey("", commit)
				flight := e.loads[key]
				flight.err = err
				if err == nil {
					flight.data = loaded[commit]
					data[commit] = flight.data
					e.cache.put(key, flight.data)
				}
				delete(e.loads, key)
				close(flight.done)
			}
			e.mu.Unlock()
			if err != nil {
				return nil, err
			}
		}
		result := make([]CommitSummary, 0, len(commits))
		for _, commit := range commits {
			count, added, deleted, err := parseSummary(data[commit])
			if err != nil {
				return nil, err
			}
			result = append(result, CommitSummary{commit, count, added, deleted})
		}
		return result, nil
	}
}

// Git's NUL-delimited numstat has two extra path fields for renames. Consume
// them as paths, even if a filename happens to be a requested object ID.
func splitSummaries(raw []byte, commits []string) (map[string][]byte, error) {
	parts := bytes.Split(raw, []byte{0})
	if len(parts) == 0 || len(parts[len(parts)-1]) != 0 {
		return nil, errors.New("unterminated statistics")
	}
	wanted := make(map[string]bool, len(commits))
	for _, commit := range commits {
		wanted[commit] = true
	}
	result := make(map[string][]byte, len(commits))
	var current string
	for i := 0; i < len(parts)-1; i++ {
		part := bytes.TrimPrefix(parts[i], []byte{'\n'})
		if len(part) == 0 {
			continue
		}
		if id := string(part); wanted[id] {
			if _, seen := result[id]; seen {
				return nil, errors.New("duplicate commit statistics")
			}
			current = id
			result[id] = []byte{}
			continue
		}
		fields := bytes.SplitN(part, []byte{'\t'}, 3)
		if current == "" || len(fields) != 3 {
			return nil, errors.New("invalid commit statistics")
		}
		result[current] = append(append(result[current], part...), 0)
		if len(fields[2]) == 0 {
			if i+2 >= len(parts)-1 || len(parts[i+1]) == 0 || len(parts[i+2]) == 0 {
				return nil, errors.New("missing rename path")
			}
			for j := 0; j < 2; j++ {
				i++
				result[current] = append(append(result[current], parts[i]...), 0)
			}
		}
	}
	if len(result) != len(wanted) {
		return nil, errors.New("missing commit statistics")
	}
	for _, data := range result {
		if _, _, _, err := parseSummary(data); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func parseSummary(data []byte) (int, int, int, error) {
	count, added, deleted := 0, 0, 0
	parts := strings.Split(string(data), "\x00")
	if parts[len(parts)-1] != "" {
		return 0, 0, 0, errors.New("unterminated numstat")
	}
	for i := 0; i < len(parts)-1; i++ {
		if parts[i] == "" {
			continue
		}
		fields := strings.SplitN(parts[i], "\t", 3)
		if len(fields) != 3 {
			return 0, 0, 0, errors.New("invalid numstat")
		}
		count++
		if fields[0] != "-" || fields[1] != "-" {
			a, aerr := strconv.Atoi(fields[0])
			d, derr := strconv.Atoi(fields[1])
			if aerr != nil || derr != nil || a < 0 || d < 0 {
				return 0, 0, 0, errors.New("invalid numstat count")
			}
			added += a
			deleted += d
		}
		if fields[2] == "" {
			if i+2 >= len(parts)-1 || parts[i+1] == "" || parts[i+2] == "" {
				return 0, 0, 0, errors.New("missing rename path")
			}
			i += 2
		}
	}
	return count, added, deleted, nil
}
