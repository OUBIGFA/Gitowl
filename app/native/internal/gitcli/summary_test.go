package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestSummariesPreserveGitStatisticsAndCache(t *testing.T) {
	e, r := fixture(t)
	e.cache = newCache(DefaultCacheBytes)
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		out, err := r.Run(ctx, nil, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.Path, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(message string) string {
		run("add", "-A")
		run("commit", "--allow-empty", "-m", message)
		return run("rev-parse", "HEAD")
	}
	write("file.txt", "one\ntwo\n")
	root := commit("root")
	empty := commit("empty")
	// Rename destinations can look exactly like commit headers.
	run("mv", "file.txt", root)
	rename := commit("rename")
	write("binary.dat", "\x00binary\x00")
	binary := commit("binary")
	run("switch", "-c", "side", root)
	write("side.txt", "side\n")
	side := commit("side")
	run("switch", "main")
	run("merge", "--no-ff", "side", "-m", "merge")
	merge := run("rev-parse", "HEAD")
	ids := []string{merge, root, empty, rename, binary, side, merge}
	want := []CommitSummary{{merge, 1, 1, 0}, {root, 1, 2, 0}, {empty, 0, 0, 0}, {rename, 1, 0, 0}, {binary, 1, 0, 0}, {side, 1, 1, 0}, {merge, 1, 1, 0}}
	before := e.Stats().Commands
	got, err := r.Summaries(ctx, ids)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("summaries = %+v, %v; want %+v", got, err, want)
	}
	if e.Stats().Commands-before != 1 {
		t.Fatal("batch started multiple Git processes")
	}
	before = e.Stats().Commands
	for _, expected := range want {
		count, added, deleted, err := r.Summary(ctx, expected.ID)
		if err != nil || (CommitSummary{expected.ID, count, added, deleted}) != expected {
			t.Fatal("single summary disagrees", expected, err)
		}
	}
	if e.Stats().Commands != before {
		t.Fatal("batch did not fill single-commit cache")
	}
	e.cache = newCache(DefaultCacheBytes)
	if _, _, _, err := r.Summary(ctx, root); err != nil {
		t.Fatal(err)
	}
	before = e.Stats().Commands
	got, err = r.Summaries(ctx, ids)
	if err != nil || !reflect.DeepEqual(got, want) || e.Stats().Commands-before != 1 {
		t.Fatal("mixed cache result", got, err)
	}
	// A failed batch must not cache a fabricated zero for a missing object.
	e.cache = newCache(DefaultCacheBytes)
	if _, err := r.Summaries(ctx, []string{root, strings.Repeat("f", len(root))}); err == nil {
		t.Fatal("missing commit succeeded")
	}
	if _, err := r.Summaries(ctx, []string{root}); err != nil {
		t.Fatal("valid retry failed", err)
	}
	before = e.Stats().Commands
	if _, err := r.Summaries(ctx, []string{"HEAD"}); err == nil || e.Stats().Commands != before {
		t.Fatal("mutable reference was accepted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Summaries(cancelled, ids); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled cache read succeeded", err)
	}
	if got, err := r.Summaries(ctx, nil); err != nil || len(got) != 0 || e.Stats().Commands != before {
		t.Fatal("empty request ran Git", err)
	}
	// Shared object IDs must not leak counts between first-parent and range reads.
	if count, added, deleted, err := r.SummaryBetween(ctx, root, merge); err != nil || count != 3 || added != 1 || deleted != 0 {
		t.Fatalf("range statistics changed: %d %d %d %v", count, added, deleted, err)
	}
	// Root-like behavior in a shallow clone is still Git's decision.
	clone := filepath.Join(t.TempDir(), "shallow")
	if _, err := e.Global(ctx, "clone", "--depth=1", "--no-local", r.Path, clone); err != nil {
		t.Fatal(err)
	}
	shallow, err := e.Open(ctx, clone)
	if err != nil {
		t.Fatal(err)
	}
	got, err = shallow.Summaries(ctx, []string{merge})
	if err != nil || !reflect.DeepEqual(got, []CommitSummary{{merge, 3, 3, 0}}) {
		t.Fatal("shallow root statistics", got, err)
	}
}

func TestConcurrentSummaryBatchesShareReads(t *testing.T) {
	e, r := fixture(t)
	e.cache = newCache(DefaultCacheBytes)
	ctx := context.Background()
	var ids []string
	for i := 0; i < 3; i++ {
		if err := os.WriteFile(filepath.Join(r.Path, "file"), []byte(strings.Repeat("line\n", i+1)), 0600); err != nil {
			t.Fatal(err)
		}
		id, err := r.Commit(ctx, []string{"file"}, "fixture", false, false)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	before := e.Stats().Commands
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := 0; i < 12; i++ {
		group.Go(func() {
			<-start
			request := slices.Clone(ids)
			if i%2 == 0 {
				slices.Reverse(request)
			}
			result, err := r.Summaries(ctx, request)
			if err != nil || len(result) != len(request) {
				t.Errorf("concurrent statistics: %v %v", result, err)
				return
			}
			for j, summary := range result {
				if summary.ID != request[j] || summary.Files != 1 || summary.Added != 1 || summary.Deleted != 0 {
					t.Errorf("wrong result: %+v", summary)
				}
			}
		})
	}
	close(start)
	group.Wait()
	if e.Stats().Commands-before != 1 {
		t.Fatal("overlapping batches duplicated Git reads")
	}
}

func TestSplitSummariesRejectsIncompleteRecords(t *testing.T) {
	id := strings.Repeat("a", 40)
	for _, raw := range []string{"", id, id + "\x00\n1\t0\t\x00old\x00", id + "\x00\nbad\t0\tfile\x00", id + "\x00" + id + "\x00"} {
		if _, err := splitSummaries([]byte(raw), []string{id}); err == nil {
			t.Fatalf("accepted incomplete statistics %q", raw)
		}
	}
}
