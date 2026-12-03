package backend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

// Fast-import supplies real, distinct changes without measuring fixture setup.
func historyStatisticsFixture(t testing.TB, count int) (*Kernel, KernelRepositoryReference, []string) {
	t.Helper()
	k, ref := nativeRepositoryFixture(t)
	var input strings.Builder
	for i := 0; i < count; i++ {
		message, content := fmt.Sprintf("commit %d", i), fmt.Sprintf("line %d\n", i)
		fmt.Fprintf(&input, "commit refs/heads/main\ncommitter Fixture <fixture@example.invalid> %d +0000\ndata %d\n%s\nM 100644 inline file.txt\ndata %d\n%s\n", 1700000000+i, len(message), message, len(content), content)
	}
	input.WriteString("done\n")
	r := k.native.current
	if _, err := r.Run(context.Background(), strings.NewReader(input.String()), "fast-import", "--quiet"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(context.Background(), nil, "reset", "--hard", "HEAD"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.RefreshRepository(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	result, err := k.ChangeSection(context.Background(), ref, "history")
	if err != nil {
		t.Fatal(err)
	}
	var shas []string
	for _, commit := range result.Snapshot.Selected.History {
		shas = append(shas, commit.SHA)
	}
	return k, ref, shas
}

func TestNativeHistorySummariesBatchAndCache(t *testing.T) {
	k, ref, shas := historyStatisticsFixture(t, 32)
	revision := k.native.snapshot().Revision
	before := k.native.git.Stats().Commands
	result, err := k.HistorySummaries(context.Background(), ref, shas)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.HistorySummaries) != len(shas) {
		t.Fatal("missing statistics", result.HistorySummaries)
	}
	for i, summary := range result.HistorySummaries {
		deleted := 1
		if i == len(shas)-1 {
			deleted = 0
		}
		if summary != (KernelHistorySummary{shas[i], 1, 1, deleted}) {
			t.Fatalf("wrong statistics: %+v", summary)
		}
	}
	if commands := k.native.git.Stats().Commands - before; commands != 1 {
		t.Fatalf("visible statistics used %d Git commands, want 1", commands)
	}
	before = k.native.git.Stats().Commands
	if _, err := k.HistorySummaries(context.Background(), ref, shas); err != nil {
		t.Fatal(err)
	}
	if k.native.git.Stats().Commands != before {
		t.Fatal("cached statistics started Git again")
	}
	if k.native.snapshot().Revision != revision {
		t.Fatal("read-only statistics published a replacement snapshot")
	}
}

// Only the first numstat process waits at the gate. All output still comes
// from the actual packaged Git; a foreground request can read the same commit.
func runHistoryStatisticsTestGit() bool {
	git := os.Getenv("GITOWL_STATISTICS_TEST_GIT")
	if git == "" || len(os.Args) < 2 || os.Args[1] != "--literal-pathspecs" {
		return false
	}
	if slices.Contains(os.Args, "--numstat") {
		response, err := http.Get(os.Getenv("GITOWL_STATISTICS_TEST_GATE"))
		if err != nil {
			os.Exit(1)
		}
		response.Body.Close()
	}
	command := exec.Command(git, os.Args[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		os.Exit(1)
	}
	return true
}

func gateHistoryStatistics(t *testing.T, k *Kernel, ref KernelRepositoryReference) (<-chan struct{}, func()) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}
	}))
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITOWL_STATISTICS_TEST_GIT", git)
	t.Setenv("GITOWL_STATISTICS_TEST_GATE", server.URL)
	k.native.git = gitcli.New(executable, gitcli.DefaultCacheBytes)
	k.native.current, err = k.native.git.Open(context.Background(), ref.Path)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	return entered, func() { once.Do(func() { close(release); server.Close() }) }
}

func TestNativeHistorySummariesYieldToSelections(t *testing.T) {
	for _, action := range []string{"commit", "workspace-commit", "file", "repository", "new-statistics", "draft", "close"} {
		t.Run(action, func(t *testing.T) {
			k, ref, shas := historyStatisticsFixture(t, 3)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if _, err := k.SelectHistory(ctx, ref, shas[:1], true); err != nil {
				t.Fatal(err)
			}
			otherPath := filepath.Join(t.TempDir(), "other")
			if err := os.Mkdir(otherPath, 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := k.native.git.Init(ctx, otherPath); err != nil {
				t.Fatal(err)
			}
			added, err := k.AddRepositories(ctx, []string{otherPath})
			if err != nil {
				t.Fatal(err)
			}
			entered, release := gateHistoryStatistics(t, k, ref)
			defer release()
			finished := make(chan error, 1)
			go func() { _, err := k.HistorySummaries(ctx, ref, shas); finished <- err }()
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatal("statistics did not enter Git gate")
			}
			selected := make(chan error, 1)
			go func() {
				var err error
				switch action {
				case "commit":
					_, err = k.SelectHistory(ctx, ref, shas[1:2], true)
				case "workspace-commit":
					_, err = k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "history.select", SHAs: shas[1:2]})
				case "file":
					_, err = k.SelectHistoryFile(ctx, ref, "file.txt")
				case "repository":
					_, err = k.SelectRepository(ctx, added.AddedRepositories[0])
				case "new-statistics":
					_, err = k.HistorySummaries(ctx, ref, shas[:1])
				case "draft":
					_, err = k.SetMessage(ctx, ref, KernelMessage{Summary: "still editable"})
				case "close":
					err = k.Close()
				}
				selected <- err
			}()
			select {
			case err := <-selected:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("foreground action waited for background statistics")
			}
			state := k.native.snapshot().Selected
			switch action {
			case "commit", "workspace-commit":
				if !slices.Equal(state.HistorySelection, shas[1:2]) {
					t.Fatal("foreground commit selection was lost")
				}
			case "file":
				if state.HistoryFileID == nil || *state.HistoryFileID != "file.txt" || state.Diff == nil {
					t.Fatal("foreground file preview was lost")
				}
			case "repository":
				if state.Repository.KernelRepositoryReference != added.AddedRepositories[0] {
					t.Fatal("old statistics restored the previous repository")
				}
			}
			if action == "draft" {
				select {
				case err := <-finished:
					t.Fatalf("draft incorrectly cancelled statistics: %v", err)
				default:
				}
				release()
				if err := <-finished; err != nil {
					t.Fatal(err)
				}
				if k.native.snapshot().Selected.Message.Summary != "still editable" {
					t.Fatal("statistics replaced the latest draft")
				}
				return
			}
			select {
			case err := <-finished:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("obsolete statistics were not cancelled: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("obsolete statistics remained active")
			}
		})
	}
}

// Compare the former per-commit loop and the new batch against the same real
// 32-commit repository, excluding cache/handle setup from the measured region.
func BenchmarkNativeHistoryStatistics(b *testing.B) {
	k, ref, shas := historyStatisticsFixture(b, 32)
	git, err := exec.LookPath("git")
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	for _, mode := range []string{"cold-single", "cold-batch", "warm-batch"} {
		b.Run(mode, func(b *testing.B) {
			engine := gitcli.New(git, gitcli.DefaultCacheBytes)
			r, err := engine.Open(ctx, ref.Path)
			if err != nil {
				b.Fatal(err)
			}
			if mode == "warm-batch" {
				if _, err := r.Summaries(ctx, shas); err != nil {
					b.Fatal(err)
				}
			}
			var commands int64
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if mode != "warm-batch" {
					b.StopTimer()
					engine = gitcli.New(git, gitcli.DefaultCacheBytes)
					r, err = engine.Open(ctx, ref.Path)
					if err != nil {
						b.Fatal(err)
					}
					b.StartTimer()
				}
				before := engine.Stats().Commands
				if mode == "cold-single" {
					for _, sha := range shas {
						if _, _, _, err := r.Summary(ctx, sha); err != nil {
							b.Fatal(err)
						}
					}
				} else if _, err := r.Summaries(ctx, shas); err != nil {
					b.Fatal(err)
				}
				commands += engine.Stats().Commands - before
			}
			b.ReportMetric(float64(commands)/float64(b.N), "git/op")
		})
	}
	_ = k // The fixture owns the kernel lifecycle until all sub-benchmarks finish.
}
