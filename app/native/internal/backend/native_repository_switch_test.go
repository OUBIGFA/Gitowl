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
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

func repositorySwitchFixture(t testing.TB) (*Kernel, []KernelRepositoryReference) {
	t.Helper()
	k, first := nativeRepositoryFixture(t)
	ctx := context.Background()
	second := t.TempDir()
	if _, err := k.native.git.Init(ctx, second); err != nil {
		t.Fatal(err)
	}
	added, err := k.AddRepositories(ctx, []string{second})
	if err != nil {
		t.Fatal(err)
	}
	refs := []KernelRepositoryReference{first, added.AddedRepositories[0]}
	for _, ref := range refs {
		for i := range 128 {
			if err := os.WriteFile(filepath.Join(ref.Path, fmt.Sprintf("change-%03d.txt", i)), []byte("local change\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := k.SelectRepository(ctx, ref); err != nil {
			t.Fatal(err)
		}
		stopSwitchWatcher(k)
	}
	return k, refs
}

func stopSwitchWatcher(k *Kernel) {
	k.native.mu.Lock()
	k.native.watchCancel()
	k.native.mu.Unlock()
}

func BenchmarkNativeRepositorySwitch(b *testing.B) {
	k, refs := repositorySwitchFixture(b)
	before := k.native.git.Stats().Commands
	var firstContent time.Duration
	var start time.Time
	k.native.onEvent = func(event KernelEvent) {
		if event.Snapshot != nil && event.Snapshot.Selected != nil && len(event.Snapshot.Selected.Files) == 128 && !start.IsZero() {
			firstContent += time.Since(start)
			start = time.Time{}
		}
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		start = time.Now()
		if _, err := k.SelectRepository(context.Background(), refs[i%2]); err != nil {
			b.Fatal(err)
		}
		stopSwitchWatcher(k)
		i++
	}
	b.ReportMetric(float64(k.native.git.Stats().Commands-before)/float64(b.N), "Git/op")
	b.ReportMetric(float64(firstContent.Microseconds())/float64(b.N)/1000, "first-content-ms/op")
}

// The helper delays one command but delegates every read to the actual Git.
// It lets a test prove that visible content does not depend on that read.
func runRepositorySwitchTestGit() bool {
	git := os.Getenv("GITOWL_SWITCH_TEST_GIT")
	if git == "" || len(os.Args) < 2 || os.Args[1] != "--literal-pathspecs" {
		return false
	}
	if slices.Contains(os.Args, os.Getenv("GITOWL_SWITCH_TEST_COMMAND")) {
		response, err := http.Get(os.Getenv("GITOWL_SWITCH_TEST_GATE"))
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

func TestNativeRepositorySwitchShowsContentBeforeMetadata(t *testing.T) {
	k, refs := repositorySwitchFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var enterOnce, releaseOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enterOnce.Do(func() { close(entered) })
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITOWL_SWITCH_TEST_GIT", git)
	t.Setenv("GITOWL_SWITCH_TEST_GATE", server.URL)
	t.Setenv("GITOWL_SWITCH_TEST_COMMAND", "remote")
	k.native.git = gitcli.New(executable, gitcli.DefaultCacheBytes)
	visible := make(chan struct{}, 1)
	k.native.onEvent = func(event KernelEvent) {
		if s := event.Snapshot; s != nil && s.Selected != nil && s.Selected.Repository.KernelRepositoryReference == refs[0] && len(s.Selected.Files) == 128 {
			select {
			case visible <- struct{}{}:
			default:
			}
		}
	}
	finished := make(chan error, 1)
	go func() { _, err := k.SelectRepository(context.Background(), refs[0]); finished <- err }()
	defer func() { unblock(); <-finished }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("metadata read did not reach the gate")
	}
	select {
	case <-visible:
	case <-time.After(time.Second):
		t.Fatal("repository content waited for unrelated metadata")
	}
}

func TestNativeRepositorySwitchReusesOnlyUnchangedMetadata(t *testing.T) {
	k, refs := repositorySwitchFixture(t)
	ctx := context.Background()
	// Prime both directions. A return still reads status and current identity.
	for _, ref := range refs {
		if _, err := k.SelectRepository(ctx, ref); err != nil {
			t.Fatal(err)
		}
		stopSwitchWatcher(k)
	}
	before := k.native.git.Stats().Commands
	if _, err := k.SelectRepository(ctx, refs[0]); err != nil {
		t.Fatal(err)
	}
	stopSwitchWatcher(k)
	if got := k.native.git.Stats().Commands - before; got != 5 {
		t.Fatalf("unchanged return used %d Git commands, want 5", got)
	}
	if _, err := k.SelectRepository(ctx, refs[1]); err != nil {
		t.Fatal(err)
	}
	stopSwitchWatcher(k)
	r, err := k.native.git.Open(ctx, refs[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, strings.NewReader("commit refs/heads/added-outside\ncommitter Fixture <fixture@example.invalid> 1700000000 +0000\ndata 7\nchanged\n\ndone\n"), "fast-import", "--quiet"); err != nil {
		t.Fatal(err)
	}
	result, err := k.SelectRepository(ctx, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, group := range result.Snapshot.Workspace.Branches {
		for _, branch := range group.Items {
			found = found || branch.Name == "added-outside"
		}
	}
	if !found {
		t.Fatal("return reused metadata after an external ref change")
	}
}

func TestNativeRepositorySwitchCachedViewPrecedesStatusAndCanBeCancelled(t *testing.T) {
	k, refs := repositorySwitchFixture(t)
	ctx := context.Background()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITOWL_SWITCH_TEST_GIT", git)
	t.Setenv("GITOWL_SWITCH_TEST_COMMAND", "")
	k.native.git = gitcli.New(executable, gitcli.DefaultCacheBytes)
	for _, ref := range refs {
		if _, err := k.SelectRepository(ctx, ref); err != nil {
			t.Fatal(err)
		}
		stopSwitchWatcher(k)
	}
	// A draft is loaded from SQLite rather than copied from another tab/cache.
	if err := k.native.store.Set(ctx, "draft:"+refs[0].Path, `{"summary":"saved draft"}`); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(entered) })
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	t.Setenv("GITOWL_SWITCH_TEST_GATE", server.URL)
	t.Setenv("GITOWL_SWITCH_TEST_COMMAND", "status")
	finished := make(chan error, 1)
	go func() { _, err := k.SelectRepository(ctx, refs[0]); finished <- err }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("status did not reach gate")
	}
	view := k.native.snapshot().Selected
	if view.Repository.KernelRepositoryReference != refs[0] || len(view.Files) != 128 || !view.Refreshing || view.CommitView.CanCommit || view.Message.Summary != "saved draft" {
		t.Fatalf("cached display was missing or actionable before validation: %+v", view)
	}
	// Allow the next repository's status and supersede the blocked selection.
	t.Setenv("GITOWL_SWITCH_TEST_COMMAND", "")
	result, err := k.SelectRepository(ctx, refs[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded selection: %v", err)
	}
	if result.Snapshot.Selected.Repository.KernelRepositoryReference != refs[1] || result.Snapshot.Selected.Refreshing {
		t.Fatal("superseded cached selection replaced the latest repository")
	}
	// Returning after cancellation revalidates changes made while inactive.
	if err := os.WriteFile(filepath.Join(refs[0].Path, "new-after-cache.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err = k.SelectRepository(ctx, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	if s := result.Snapshot.Selected; len(s.Files) != 129 || s.Refreshing || !s.CommitView.CanCommit || s.Message.Summary != "saved draft" {
		t.Fatal("cancelled view failed to revalidate new files and its stored draft")
	}
}

func TestNativeRepositoryViewCacheBudget(t *testing.T) {
	// Cache accounting is a serialization contract, independent of Git I/O.
	n := &NativeOwner{status: gitcli.Status{Fingerprint: "valid"}, metadataStamp: "valid", state: KernelSnapshot{Selected: &KernelSelected{}}}
	for i := range repositoryViewCacheEntries + 3 {
		n.current = &gitcli.Repository{Path: fmt.Sprint(i)}
		n.metadata.stash = []byte(strings.Repeat("x", repositoryViewCacheBytes/5))
		n.cacheRepositoryView()
	}
	bytes := 0
	for _, entry := range n.repositoryViews {
		bytes += len(entry.data)
	}
	if bytes > repositoryViewCacheBytes || len(n.repositoryViews) > repositoryViewCacheEntries || n.repositoryViews[len(n.repositoryViews)-1].repository != n.current {
		t.Fatal("cache lost its budget or evicted the newest entry")
	}
	n.metadata.stash = make([]byte, repositoryViewCacheBytes+1)
	n.cacheRepositoryView()
	for _, entry := range n.repositoryViews {
		if entry.repository == n.current {
			t.Fatal("oversized entry retained its previous cached view")
		}
	}
}

func TestNativeRepositorySwitchDetectsDroppedOlderStash(t *testing.T) {
	k, refs := repositorySwitchFixture(t)
	ctx := context.Background()
	r, err := k.native.git.Open(ctx, refs[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit(ctx, []string{"change-000.txt"}, "base", false, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"older", "latest"} {
		if err := os.WriteFile(filepath.Join(refs[0].Path, "change-000.txt"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Run(ctx, nil, "stash", "push", "-m", name); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range refs {
		if _, err := k.SelectRepository(ctx, ref); err != nil {
			t.Fatal(err)
		}
		stopSwitchWatcher(k)
	}
	if _, err := r.Run(ctx, nil, "stash", "drop", "stash@{1}"); err != nil {
		t.Fatal(err)
	}
	result, err := k.SelectRepository(ctx, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	if stashes := result.Snapshot.Workspace.Stashes; len(stashes) != 1 || !strings.Contains(stashes[0].Branch, "latest") {
		t.Fatal("unchanged stash tip hid an older stash removal", stashes)
	}
}
