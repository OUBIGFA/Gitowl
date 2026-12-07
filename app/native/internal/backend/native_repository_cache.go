package backend

import (
	"encoding/json"
	"slices"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

const repositoryViewCacheBytes = 4 << 20
const repositoryViewCacheEntries = 8

// Cache only the lightweight initial view, never diffs, images, history,
// credentials or drafts. Serialized payloads give the shared cache a precise
// byte budget; only the selected repository owns decoded state and watchers.
type nativeRepositoryView struct {
	Status                            gitcli.Status
	Refs                              []gitcli.Reference
	Worktrees, Stash, Remotes, Author []byte
	Stamp                             string
}

type nativeRepositoryCacheEntry struct {
	repository *gitcli.Repository
	data       []byte
}

func (n *NativeOwner) cacheRepositoryView() {
	if n.current == nil || n.refreshPending || n.status.Fingerprint == "" || n.metadataStamp == "" || n.state.Selected == nil || n.state.Selected.Refreshing {
		return
	}
	data, err := json.Marshal(nativeRepositoryView{n.status, n.metadata.refs, n.metadata.worktrees, n.metadata.stash, n.metadata.remotes, n.metadata.author, n.metadataStamp})
	if err != nil {
		panic(err) // This value contains only plain Git data, never arbitrary JSON.
	}
	n.repositoryViews = slices.DeleteFunc(n.repositoryViews, func(entry nativeRepositoryCacheEntry) bool { return entry.repository.Path == n.current.Path })
	if len(data) > repositoryViewCacheBytes {
		return
	}
	n.repositoryViews = append(n.repositoryViews, nativeRepositoryCacheEntry{n.current, data})
	size := 0
	for _, entry := range n.repositoryViews {
		size += len(entry.data)
	}
	for len(n.repositoryViews) > repositoryViewCacheEntries || size > repositoryViewCacheBytes {
		size -= len(n.repositoryViews[0].data)
		n.repositoryViews = slices.Delete(n.repositoryViews, 0, 1)
	}
}

func (n *NativeOwner) restoreRepositoryView() bool {
	for i, entry := range n.repositoryViews {
		if entry.repository.Path != n.current.Path {
			continue
		}
		n.repositoryViews = slices.Delete(n.repositoryViews, i, i+1)
		// Open has just asked Git to resolve the root/gitdir/common-dir again.
		// A changed worktree target must not reuse the old repository's view.
		if entry.repository != n.current {
			return false
		}
		var view nativeRepositoryView
		if err := json.Unmarshal(entry.data, &view); err != nil {
			panic(err) // Only our own successfully encoded payload enters the cache.
		}
		n.status, n.metadataStamp = view.Status, view.Stamp
		n.metadata = nativeMetadata{refs: view.Refs, worktrees: view.Worktrees, stash: view.Stash, remotes: view.Remotes, author: view.Author}
		n.applyRepositoryStatus(view.Status)
		if err := n.applyRepositoryMetadata(n.metadata); err != nil {
			panic(err) // Applying already validated metadata performs no I/O.
		}
		return true
	}
	return false
}
