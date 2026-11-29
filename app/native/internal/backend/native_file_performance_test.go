package backend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func BenchmarkNativeManyFileRefresh(b *testing.B) {
	k, ref := nativeRepositoryFixture(b)
	ctx := context.Background()
	for i := 0; i < 2000; i++ {
		if err := os.WriteFile(filepath.Join(ref.Path, fmt.Sprintf("file-%04d.txt", i)), []byte("untracked"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := k.RefreshChanges(ctx, ref); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := k.RefreshChanges(ctx, ref); err != nil {
			b.Fatal(err)
		}
	}
}

func TestNativeFetchDoesNotBlockProjectSelection(t *testing.T) {
	k, ref := nativeRepositoryFixture(t)
	ctx := context.Background()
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
	other := added.AddedRepositories[0]
	entered, release := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	defer close(release)
	if _, err := k.native.current.Run(ctx, nil, "remote", "add", "origin", server.URL+"/fixture.git"); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { _, err := k.Fetch(ctx, ref); finished <- err }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("fetch did not enter transport")
	}
	selected := make(chan error, 1)
	go func() { _, err := k.SelectRepository(ctx, other); selected <- err }()
	select {
	case err := <-selected:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("project selection waited for another project's network fetch")
	}
	if s := k.native.snapshot().Selected; s.Repository.KernelRepositoryReference != other || s.RemoteInProgress {
		t.Fatal("fetch busy state leaked across projects")
	}
	// Closing must cancel the request and drain its worker before closing storage.
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("close fetch: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("close left fetch running")
	}
}

func TestNativeFileRefreshDoesNotReloadMetadata(t *testing.T) {
	k, ref := nativeRepositoryFixture(t)
	if err := os.WriteFile(filepath.Join(ref.Path, "edited.txt"), []byte("edit"), 0600); err != nil {
		t.Fatal(err)
	}
	before := k.native.git.Stats().Commands
	result, err := k.RefreshChanges(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Snapshot.Selected.Files) != 1 {
		t.Fatal("file refresh lost changed files")
	}
	if commands := k.native.git.Stats().Commands - before; commands != 1 {
		t.Fatalf("file refresh spawned %d Git commands, want only status", commands)
	}
}

func TestNativeSelectionInterruptsObsoleteStatusRead(t *testing.T) {
	k, ref := nativeRepositoryFixture(t)
	ctx := context.Background()
	r := k.native.current
	if err := os.WriteFile(filepath.Join(ref.Path, "file.txt"), []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit(ctx, []string{"file.txt"}, "base", false, false); err != nil {
		t.Fatal(err)
	}
	otherPath := t.TempDir()
	if _, err := k.native.git.Init(ctx, otherPath); err != nil {
		t.Fatal(err)
	}
	added, err := k.AddRepositories(ctx, []string{otherPath})
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-request.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	hook := "'" + strings.ReplaceAll(filepath.ToSlash(executable), "'", "'\\''") + "' --gitowl-test-fsmonitor " + server.URL
	if _, err := r.Run(ctx, nil, "config", "core.fsmonitor", hook); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { _, err := k.RefreshChanges(ctx, ref); finished <- err }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("status did not enter fsmonitor")
	}
	selected := make(chan error, 1)
	go func() { _, err := k.SelectRepository(ctx, added.AddedRepositories[0]); selected <- err }()
	select {
	case err := <-selected:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("selection waited for obsolete status read")
	}
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("obsolete status was not cancelled: %v", err)
	}
}

func TestNativeVisiblePreviewDetectsPreservedFileTimestamp(t *testing.T) {
	k, ref := nativeRepositoryFixture(t)
	ctx := context.Background()
	path := filepath.Join(ref.Path, "edited.txt")
	if err := os.WriteFile(path, []byte("first\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := k.RefreshChanges(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := k.SelectFiles(ctx, ref, []string{"edited.txt"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	result, err := k.RefreshChanges(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if diff := result.Snapshot.Selected.Diff; diff == nil || diff.Text == nil || !strings.Contains(*diff.Text, "+other") {
		t.Fatal("same-size, same-mtime edit left stale visible diff")
	}
}

func TestNativeDiscardConfirmationChecksActualBytes(t *testing.T) {
	k, ref := nativeRepositoryFixture(t)
	ctx := context.Background()
	path := filepath.Join(ref.Path, "file.txt")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	state, err := k.RefreshChanges(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	var menu KernelWorkspaceMenu
	for _, candidate := range state.Snapshot.Workspace.Menus {
		if candidate.Target.Kind == "file" {
			menu = candidate
			break
		}
	}
	confirmation, err := k.WorkspaceAction(ctx, ref, KernelWorkspaceAction{Type: "menu", Target: menu.Target, Lease: menu.Lease, MenuPath: []int{4}})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	recycled := false
	k.native.recycle = func(string) error { recycled = true; return errors.New("recycle must not run") }
	_, err = k.ReplyPopup(ctx, KernelPopupReply{PopupID: *confirmation.Snapshot.CurrentPopup.ID, Action: "save"})
	if err == nil || recycled {
		t.Fatal("confirmation did not reject same-size same-mtime replacement before recycling")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "other" {
		t.Fatal("replacement was lost")
	}
}

// Measure the production selection/refresh path with a large untracked asset.
// Git only needs its name for status; content throughput must not govern UI work.
func BenchmarkNativeLargeUntrackedFile(b *testing.B) {
	for _, operation := range []string{"refresh", "select"} {
		b.Run(operation, func(b *testing.B) {
			k, ref := nativeRepositoryFixture(b)
			ctx := context.Background()
			file, err := os.Create(filepath.Join(ref.Path, "asset.bin"))
			if err != nil {
				b.Fatal(err)
			}
			if err := file.Truncate(512 << 20); err != nil {
				b.Fatal(err)
			}
			if err := file.Close(); err != nil {
				b.Fatal(err)
			}
			if _, err := k.RefreshRepository(ctx, ref); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if operation == "select" {
					k.native.mu.Lock()
					k.native.current = nil
					k.native.mu.Unlock()
					_, err = k.SelectRepository(ctx, ref)
					k.native.mu.Lock()
					k.native.watchCancel()
					k.native.mu.Unlock()
				} else {
					_, err = k.RefreshRepository(ctx, ref)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
