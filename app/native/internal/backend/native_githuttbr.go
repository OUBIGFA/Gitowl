package backend

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

var errNativeBackendRequired = errors.New("native Go backend is required for this operation")

// UndoState describes the top reversible action available for Undo/Redo on a
// repository.
type UndoState struct {
	CanUndo   bool   `json:"canUndo"`
	CanRedo   bool   `json:"canRedo"`
	UndoLabel string `json:"undoLabel,omitempty"`
	RedoLabel string `json:"redoLabel,omitempty"`
}

type nativeUndoEntry struct {
	label string
	undo  func(context.Context, *gitcli.Repository) error
	redo  func(context.Context, *gitcli.Repository) error
}

type nativeUndoStack struct {
	undo []nativeUndoEntry
	redo []nativeUndoEntry
}

const maxUndoDepth = 50

// KernelGraphSnapshot bundles everything the GitHuttBr-style Git-first
// workbench renders for the active repository: DAG commits + lane layout,
// sidebar refs/tags/stashes/submodules, real staged/unstaged split, and undo
// stack state.
type KernelGraphSnapshot struct {
	RepoPath   string                   `json:"repoPath"`
	Graph      gitcli.GraphLogResult    `json:"graph"`
	Working    gitcli.WorkingTreeSplit  `json:"working"`
	Operation  string                   `json:"operation,omitempty"`
	Undo       UndoState                `json:"undo"`
}

// MissionControlEntry summarizes one repository in the Mission Control table,
// ranked worst-first (blocked/conflict -> to sync -> dirty -> clean).
type MissionControlEntry struct {
	RepositoryID int              `json:"repositoryID"`
	Name         string           `json:"name"`
	Path         string           `json:"path"`
	Group        string           `json:"group,omitempty"`
	Pulse        gitcli.RepoPulse `json:"pulse"`
	Urgency      string           `json:"urgency"` // "blocked" | "sync" | "dirty" | "clean"
}

// MissionControlReport aggregates every tracked repository in Gitowl.
type MissionControlReport struct {
	Entries      []MissionControlEntry `json:"entries"`
	BlockedCount int                   `json:"blockedCount"`
	SyncCount    int                   `json:"syncCount"`
	DirtyCount   int                   `json:"dirtyCount"`
	CleanCount   int                   `json:"cleanCount"`
}

func (n *NativeOwner) undoStackFor(repoPath string) *nativeUndoStack {
	key := filepath.Clean(repoPath)
	n.undoMu.Lock()
	defer n.undoMu.Unlock()
	if n.undoStacks == nil {
		n.undoStacks = make(map[string]*nativeUndoStack)
	}
	st := n.undoStacks[key]
	if st == nil {
		st = &nativeUndoStack{}
		n.undoStacks[key] = st
	}
	return st
}

func (n *NativeOwner) recordUndo(repoPath string, entry nativeUndoEntry) {
	if entry.undo == nil {
		return
	}
	key := filepath.Clean(repoPath)
	n.undoMu.Lock()
	defer n.undoMu.Unlock()
	if n.undoStacks == nil {
		n.undoStacks = make(map[string]*nativeUndoStack)
	}
	st := n.undoStacks[key]
	if st == nil {
		st = &nativeUndoStack{}
		n.undoStacks[key] = st
	}
	st.undo = append(st.undo, entry)
	if len(st.undo) > maxUndoDepth {
		st.undo = st.undo[len(st.undo)-maxUndoDepth:]
	}
	st.redo = nil
}

func (n *NativeOwner) undoState(repoPath string) UndoState {
	if strings.TrimSpace(repoPath) == "" {
		return UndoState{}
	}
	key := filepath.Clean(repoPath)
	n.undoMu.Lock()
	defer n.undoMu.Unlock()
	st := n.undoStacks[key]
	if st == nil {
		return UndoState{}
	}
	var out UndoState
	if l := len(st.undo); l > 0 {
		out.CanUndo = true
		out.UndoLabel = st.undo[l-1].label
	}
	if l := len(st.redo); l > 0 {
		out.CanRedo = true
		out.RedoLabel = st.redo[l-1].label
	}
	return out
}

func (n *NativeOwner) openRepoForWork(ctx context.Context, repoPath string) (*gitcli.Repository, error) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return nil, errors.New("backend closed")
	}
	if strings.TrimSpace(repoPath) == "" && n.current != nil {
		repo := n.current
		n.mu.Unlock()
		return repo, nil
	}
	if n.current != nil && strings.EqualFold(filepath.Clean(n.current.Path), filepath.Clean(repoPath)) {
		repo := n.current
		n.mu.Unlock()
		return repo, nil
	}
	engine := n.git
	n.mu.Unlock()
	if strings.TrimSpace(repoPath) == "" {
		return nil, errors.New("no repository selected")
	}
	return engine.Open(ctx, repoPath)
}

func (n *NativeOwner) refreshIfCurrent(ctx context.Context, repoPath string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || n.current == nil {
		return
	}
	if repoPath == "" || strings.EqualFold(filepath.Clean(n.current.Path), filepath.Clean(repoPath)) {
		_, _ = n.refreshAndPublish(ctx, true)
	}
}

// GraphSnapshot reads the commit DAG, lane layout, sidebar refs/tags/stashes,
// real staged/unstaged split, and current undo state without holding n.mu
// during Git I/O.
func (k *Kernel) GraphSnapshot(ctx context.Context, repoPath string, maxCount int, includeStash bool, topology gitcli.GraphTopology) (KernelGraphSnapshot, error) {
	if k.native == nil {
		return KernelGraphSnapshot{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return KernelGraphSnapshot{}, err
	}
	// The working-tree split does not depend on the graph; read both at once.
	var st gitcli.Status
	var statusErr error
	statusDone := make(chan struct{})
	go func() {
		defer close(statusDone)
		st, statusErr = repo.Status(ctx)
	}()
	graph, err := repo.GraphLog(ctx, gitcli.GraphLogOptions{
		MaxCount:     maxCount,
		IncludeStash: includeStash,
		Topology:     topology,
	})
	<-statusDone
	if err != nil {
		return KernelGraphSnapshot{}, err
	}
	if statusErr != nil {
		return KernelGraphSnapshot{}, statusErr
	}
	return KernelGraphSnapshot{
		RepoPath:  repo.Path,
		Graph:     graph,
		Working:   gitcli.SplitWorkingTree(st),
		Operation: st.Operation,
		Undo:      k.native.undoState(repo.Path),
	}, nil
}

// UndoState returns the current Undo/Redo stack metadata for repoPath.
func (k *Kernel) UndoState(repoPath string) UndoState {
	if k.native == nil {
		return UndoState{}
	}
	return k.native.undoState(repoPath)
}

// RunUndo reverses the latest recorded Git operation on repoPath.
func (k *Kernel) RunUndo(ctx context.Context, repoPath string) (UndoState, error) {
	if k.native == nil {
		return UndoState{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return UndoState{}, err
	}
	key := filepath.Clean(repo.Path)
	k.native.undoMu.Lock()
	st := k.native.undoStacks[key]
	if st == nil || len(st.undo) == 0 {
		k.native.undoMu.Unlock()
		return UndoState{}, errors.New("nothing to undo")
	}
	entry := st.undo[len(st.undo)-1]
	st.undo = st.undo[:len(st.undo)-1]
	k.native.undoMu.Unlock()

	if err := entry.undo(ctx, repo); err != nil {
		// Restore entry on failure so the user does not lose the undo record.
		k.native.undoMu.Lock()
		st.undo = append(st.undo, entry)
		k.native.undoMu.Unlock()
		return k.native.undoState(repo.Path), err
	}
	if entry.redo != nil {
		k.native.undoMu.Lock()
		st.redo = append(st.redo, entry)
		k.native.undoMu.Unlock()
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return k.native.undoState(repo.Path), nil
}

// RunRedo replays the most recently undone Git operation on repoPath.
func (k *Kernel) RunRedo(ctx context.Context, repoPath string) (UndoState, error) {
	if k.native == nil {
		return UndoState{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return UndoState{}, err
	}
	key := filepath.Clean(repo.Path)
	k.native.undoMu.Lock()
	st := k.native.undoStacks[key]
	if st == nil || len(st.redo) == 0 {
		k.native.undoMu.Unlock()
		return UndoState{}, errors.New("nothing to redo")
	}
	entry := st.redo[len(st.redo)-1]
	st.redo = st.redo[:len(st.redo)-1]
	k.native.undoMu.Unlock()

	if err := entry.redo(ctx, repo); err != nil {
		k.native.undoMu.Lock()
		st.redo = append(st.redo, entry)
		k.native.undoMu.Unlock()
		return k.native.undoState(repo.Path), err
	}
	k.native.undoMu.Lock()
	st.undo = append(st.undo, entry)
	k.native.undoMu.Unlock()
	k.native.refreshIfCurrent(ctx, repo.Path)
	return k.native.undoState(repo.Path), nil
}

// StageFiles stages explicit paths and records an undoable unstage step.
func (k *Kernel) StageFiles(ctx context.Context, repoPath string, paths []string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	copied := append([]string(nil), paths...)
	if err := repo.StageFiles(ctx, copied); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "stage",
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.UnstageFiles(c, copied) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.StageFiles(c, copied) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// UnstageFiles unstages explicit paths and records an undoable restage step.
func (k *Kernel) UnstageFiles(ctx context.Context, repoPath string, paths []string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	copied := append([]string(nil), paths...)
	if err := repo.UnstageFiles(ctx, copied); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "unstage",
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.StageFiles(c, copied) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.UnstageFiles(c, copied) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// StageAll stages every working-tree change.
func (k *Kernel) StageAll(ctx context.Context, repoPath string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.StageAll(ctx); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "stage-all",
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.UnstageAll(c) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.StageAll(c) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// UnstageAll clears the Git index back to HEAD without modifying disk files.
func (k *Kernel) UnstageAll(ctx context.Context, repoPath string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.UnstageAll(ctx); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "unstage-all",
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.StageAll(c) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.UnstageAll(c) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// StagePatch applies a hunk or line patch directly into the Git index.
func (k *Kernel) StagePatch(ctx context.Context, repoPath, patch string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.StagePatch(ctx, patch); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "stage-patch",
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.UnstagePatch(c, patch) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.StagePatch(c, patch) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// UnstagePatch reverses a hunk or line patch out of the Git index.
func (k *Kernel) UnstagePatch(ctx context.Context, repoPath, patch string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.UnstagePatch(ctx, patch); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "unstage-patch",
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.StagePatch(c, patch) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.UnstagePatch(c, patch) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// CommitStaged commits what is currently in the Git index and records a soft
// reset undo entry when a parent commit exists.
func (k *Kernel) CommitStaged(ctx context.Context, repoPath, message string, amend bool) (string, error) {
	if k.native == nil {
		return "", errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return "", err
	}
	prevHead := ""
	if out, err := repo.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err == nil {
		prevHead = strings.TrimSpace(string(out))
	}
	sha, err := repo.CommitStaged(ctx, message, amend)
	if err != nil {
		return "", err
	}
	if prevHead != "" {
		k.native.recordUndo(repo.Path, nativeUndoEntry{
			label: "commit",
			undo:  func(c context.Context, r *gitcli.Repository) error { return r.ResetSoft(c, prevHead) },
			redo:  func(c context.Context, r *gitcli.Repository) error { return r.ResetSoft(c, sha) },
		})
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return sha, nil
}

// DiffStagedOrUnstaged returns the unified diff for a staged or unstaged path.
func (k *Kernel) DiffStagedOrUnstaged(ctx context.Context, repoPath, path string, staged bool) (string, error) {
	if k.native == nil {
		return "", errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return "", err
	}
	if staged {
		return repo.DiffStagedFile(ctx, path, 3)
	}
	return repo.DiffUnstagedFile(ctx, path, 3)
}

// CheckoutRef switches HEAD and records a reversible checkout back to the
// prior branch or commit SHA.
func (k *Kernel) CheckoutRef(ctx context.Context, repoPath, ref string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	prev := ""
	if out, err := repo.Run(ctx, nil, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		prev = strings.TrimSpace(string(out))
	} else if out, err := repo.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err == nil {
		prev = strings.TrimSpace(string(out))
	}
	if err := repo.CheckoutRef(ctx, ref); err != nil {
		return err
	}
	if prev != "" && prev != ref {
		k.native.recordUndo(repo.Path, nativeUndoEntry{
			label: "checkout:" + ref,
			undo:  func(c context.Context, r *gitcli.Repository) error { return r.CheckoutRef(c, prev) },
			redo:  func(c context.Context, r *gitcli.Repository) error { return r.CheckoutRef(c, ref) },
		})
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// CreateBranchAt creates a branch at startPoint and optionally checks it out.
func (k *Kernel) CreateBranchAt(ctx context.Context, repoPath, name, startPoint string, checkout bool) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	prev := ""
	if out, err := repo.Run(ctx, nil, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		prev = strings.TrimSpace(string(out))
	}
	if err := repo.CreateBranchAt(ctx, name, startPoint, checkout); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "branch:" + name,
		undo: func(c context.Context, r *gitcli.Repository) error {
			if checkout && prev != "" {
				if err := r.CheckoutRef(c, prev); err != nil {
					return err
				}
			}
			_, err := r.Run(c, nil, "branch", "-D", "--", name)
			return err
		},
		redo: func(c context.Context, r *gitcli.Repository) error {
			return r.CreateBranchAt(c, name, startPoint, checkout)
		},
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// CreateTag creates a tag with undo support.
func (k *Kernel) CreateTag(ctx context.Context, repoPath, name, target, message string, annotated bool) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.CreateTag(ctx, name, target, message, annotated); err != nil {
		return err
	}
	k.native.recordUndo(repo.Path, nativeUndoEntry{
		label: "tag:" + name,
		undo:  func(c context.Context, r *gitcli.Repository) error { return r.DeleteTag(c, name) },
		redo:  func(c context.Context, r *gitcli.Repository) error { return r.CreateTag(c, name, target, message, annotated) },
	})
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// DeleteTag deletes a local tag and records its exact target so Undo restores it.
func (k *Kernel) DeleteTag(ctx context.Context, repoPath, name string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	targetSHA := ""
	if out, err := repo.Run(ctx, nil, "rev-parse", "--verify", "refs/tags/"+name+"^{}"); err == nil {
		targetSHA = strings.TrimSpace(string(out))
	}
	if err := repo.DeleteTag(ctx, name); err != nil {
		return err
	}
	if targetSHA != "" {
		k.native.recordUndo(repo.Path, nativeUndoEntry{
			label: "delete-tag:" + name,
			undo:  func(c context.Context, r *gitcli.Repository) error { return r.CreateTag(c, name, targetSHA, "", false) },
			redo:  func(c context.Context, r *gitcli.Repository) error { return r.DeleteTag(c, name) },
		})
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// CherryPickCommit cherry-picks sha onto HEAD.
func (k *Kernel) CherryPickCommit(ctx context.Context, repoPath, sha string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.CherryPickCommit(ctx, sha); err != nil {
		return err
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// RevertCommit reverts sha onto HEAD.
func (k *Kernel) RevertCommit(ctx context.Context, repoPath, sha string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.RevertCommit(ctx, sha); err != nil {
		return err
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// ResetSoft soft-resets HEAD to target.
func (k *Kernel) ResetSoft(ctx context.Context, repoPath, target string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	prev := ""
	if out, err := repo.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err == nil {
		prev = strings.TrimSpace(string(out))
	}
	if err := repo.ResetSoft(ctx, target); err != nil {
		return err
	}
	if prev != "" {
		k.native.recordUndo(repo.Path, nativeUndoEntry{
			label: "reset-soft",
			undo:  func(c context.Context, r *gitcli.Repository) error { return r.ResetSoft(c, prev) },
			redo:  func(c context.Context, r *gitcli.Repository) error { return r.ResetSoft(c, target) },
		})
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// StashAction executes create/apply/pop/drop/branch on a stash entry.
func (k *Kernel) StashAction(ctx context.Context, repoPath, action, ref, arg string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	switch action {
	case "create":
		err = repo.CreateStash(ctx, arg)
	case "apply":
		err = repo.StashApply(ctx, ref)
	case "pop":
		err = repo.StashPop(ctx, ref)
	case "drop":
		err = repo.StashDrop(ctx, ref)
	case "branch":
		err = repo.StashToBranch(ctx, arg, ref)
	default:
		return errors.New("unknown stash action")
	}
	if err != nil {
		return err
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// ScanMissionControl probes every registered repository concurrently (capped
// at 4 workers) and sorts results worst-first: blocked -> sync -> dirty -> clean.
func (k *Kernel) ScanMissionControl(ctx context.Context) (MissionControlReport, error) {
	if k.native == nil {
		return MissionControlReport{}, errNativeBackendRequired
	}
	k.native.mu.Lock()
	repos := append([]KernelRepository(nil), k.native.state.Repositories...)
	engine := k.native.git
	k.native.mu.Unlock()

	entries := make([]MissionControlEntry, len(repos))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func(idx int, kr KernelRepository) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			entry := MissionControlEntry{
				RepositoryID: kr.ID,
				Name:         kr.Name,
				Path:         kr.Path,
				Group:        strings.Join(kr.Groups, ", "),
				Urgency:      "clean",
			}
			repo, err := engine.Open(ctx, kr.Path)
			if err != nil {
				entry.Pulse.Error = err.Error()
				entry.Urgency = "blocked"
				entries[idx] = entry
				return
			}
			pulse := repo.Pulse(ctx)
			entry.Pulse = pulse
			switch {
			case pulse.Error != "" || pulse.Conflicted > 0 || pulse.MergeState != "":
				entry.Urgency = "blocked"
			case pulse.Ahead > 0 || pulse.Behind > 0:
				entry.Urgency = "sync"
			case pulse.Staged > 0 || pulse.Unstaged > 0 || pulse.Untracked > 0:
				entry.Urgency = "dirty"
			default:
				entry.Urgency = "clean"
			}
			entries[idx] = entry
		}(i, r)
	}
	wg.Wait()

	urgencyRank := func(u string) int {
		switch u {
		case "blocked":
			return 0
		case "sync":
			return 1
		case "dirty":
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		ri, rj := urgencyRank(entries[i].Urgency), urgencyRank(entries[j].Urgency)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	report := MissionControlReport{Entries: entries}
	for _, e := range entries {
		switch e.Urgency {
		case "blocked":
			report.BlockedCount++
		case "sync":
			report.SyncCount++
		case "dirty":
			report.DirtyCount++
		default:
			report.CleanCount++
		}
	}
	return report, nil
}

// ConflictRadarPreview runs zero-checkout merge simulation against baseRef.
func (k *Kernel) ConflictRadarPreview(ctx context.Context, repoPath, baseRef string, refs []string) (gitcli.MergePreviewResult, error) {
	if k.native == nil {
		return gitcli.MergePreviewResult{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.MergePreviewResult{}, err
	}
	return repo.MergePreview(ctx, baseRef, refs)
}

// ConflictRadarPair inspects per-file overlap between source and target.
func (k *Kernel) ConflictRadarPair(ctx context.Context, repoPath, source, target string) (gitcli.RadarPairResult, error) {
	if k.native == nil {
		return gitcli.RadarPairResult{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.RadarPairResult{}, err
	}
	return repo.ScanConflictPair(ctx, source, target)
}

// SimulateRebase simulates replaying source onto target without checkout.
func (k *Kernel) SimulateRebase(ctx context.Context, repoPath, source, target string) (gitcli.RebaseSimResult, error) {
	if k.native == nil {
		return gitcli.RebaseSimResult{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.RebaseSimResult{}, err
	}
	return repo.SimulateRebase(ctx, source, target)
}

// ScanBranchCleanup detects local branches safe to clean up.
func (k *Kernel) ScanBranchCleanup(ctx context.Context, repoPath, base string) (gitcli.BranchCleanupScan, error) {
	if k.native == nil {
		return gitcli.BranchCleanupScan{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.BranchCleanupScan{}, err
	}
	return repo.ScanBranchCleanup(ctx, base)
}

// ExecuteBranchCleanup deletes selected branches in one undoable batch.
func (k *Kernel) ExecuteBranchCleanup(ctx context.Context, repoPath string, reqs []gitcli.BranchDeleteRequest) ([]gitcli.BranchDeleteResult, error) {
	if k.native == nil {
		return nil, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	results := repo.DeleteBranches(ctx, reqs)
	var deleted []gitcli.BranchDeleteRequest
	for i, res := range results {
		if res.Deleted && i < len(reqs) {
			deleted = append(deleted, reqs[i])
		}
	}
	if len(deleted) > 0 {
		k.native.recordUndo(repo.Path, nativeUndoEntry{
			label: "branch-cleanup",
			undo:  func(c context.Context, r *gitcli.Repository) error { return r.RestoreBranches(c, deleted) },
			redo: func(c context.Context, r *gitcli.Repository) error {
				r.DeleteBranches(c, deleted)
				return nil
			},
		})
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return results, nil
}

// CompareRefs compares two arbitrary refs.
func (k *Kernel) CompareRefs(ctx context.Context, repoPath, baseRef, headRef string) (gitcli.CompareResult, error) {
	if k.native == nil {
		return gitcli.CompareResult{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.CompareResult{}, err
	}
	return repo.CompareRefs(ctx, baseRef, headRef)
}

// CompareFileDiff returns one file's diff between baseRef and headRef.
func (k *Kernel) CompareFileDiff(ctx context.Context, repoPath, baseRef, headRef, path string) (string, error) {
	if k.native == nil {
		return "", errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return "", err
	}
	return repo.CompareFileDiff(ctx, baseRef, headRef, path)
}

// ReadReflog loads HEAD reflog entries for Time Machine.
func (k *Kernel) ReadReflog(ctx context.Context, repoPath, ref string, maxCount int) ([]gitcli.ReflogEntry, error) {
	if k.native == nil {
		return nil, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	return repo.Reflog(ctx, ref, maxCount)
}

// ListSnapshots lists WIP safety snapshots created for Time Machine recovery.
func (k *Kernel) ListSnapshots(ctx context.Context, repoPath string) ([]gitcli.SnapshotInfo, error) {
	if k.native == nil {
		return nil, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	return repo.ListSnapshots(ctx)
}

// CreateSnapshot captures an untracked-inclusive WIP snapshot without altering HEAD.
func (k *Kernel) CreateSnapshot(ctx context.Context, repoPath, kind, label string) (gitcli.SnapshotInfo, error) {
	if k.native == nil {
		return gitcli.SnapshotInfo{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.SnapshotInfo{}, err
	}
	return repo.CreateSnapshot(ctx, kind, label, 20)
}

// RestoreSnapshot restores a saved WIP snapshot (all files or selected paths).
func (k *Kernel) RestoreSnapshot(ctx context.Context, repoPath, sha string, files []string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	if err := repo.RestoreSnapshot(ctx, sha, files); err != nil {
		return err
	}
	k.native.refreshIfCurrent(ctx, repo.Path)
	return nil
}

// FindLockFiles detects stale .lock files inside .git.
func (k *Kernel) FindLockFiles(ctx context.Context, repoPath string) ([]gitcli.GitLockFile, error) {
	if k.native == nil {
		return nil, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	return repo.FindLockFiles(ctx)
}

// RemoveLockFile safely removes one stale .lock file inside .git.
func (k *Kernel) RemoveLockFile(ctx context.Context, repoPath, relPath string) error {
	if k.native == nil {
		return errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return err
	}
	return repo.RemoveLockFile(ctx, relPath)
}

// PlanAbsorb previews routing staged hunks to unpushed ancestor commits.
func (k *Kernel) PlanAbsorb(ctx context.Context, repoPath string) (gitcli.AbsorbPlan, error) {
	if k.native == nil {
		return gitcli.AbsorbPlan{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.AbsorbPlan{}, err
	}
	return repo.PlanAbsorb(ctx)
}

// ApplyAbsorb creates fixup! commits for staged hunks.
func (k *Kernel) ApplyAbsorb(ctx context.Context, repoPath string, autosquash bool) (gitcli.AbsorbResult, error) {
	if k.native == nil {
		return gitcli.AbsorbResult{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.AbsorbResult{}, err
	}
	res, err := repo.ApplyAbsorb(ctx, autosquash)
	if err == nil {
		k.native.refreshIfCurrent(ctx, repo.Path)
	}
	return res, err
}

// SearchCode executes working-tree grep or commit-history pickaxe search.
func (k *Kernel) SearchCode(ctx context.Context, repoPath, query, mode string, limit int) ([]gitcli.CodeSearchHit, error) {
	if k.native == nil {
		return nil, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	return repo.SearchCode(ctx, query, mode, limit)
}

// ReadInsights aggregates commit activity, contributors, and file hotspots.
func (k *Kernel) ReadInsights(ctx context.Context, repoPath string, days int) (gitcli.InsightsReport, error) {
	if k.native == nil {
		return gitcli.InsightsReport{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.InsightsReport{}, err
	}
	return repo.ReadInsights(ctx, days)
}

// MaintenanceStats inspects loose/packed object sizes and disk usage.
func (k *Kernel) MaintenanceStats(ctx context.Context, repoPath string) (gitcli.MaintenanceStats, error) {
	if k.native == nil {
		return gitcli.MaintenanceStats{}, errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return gitcli.MaintenanceStats{}, err
	}
	return repo.MaintenanceStats(ctx)
}

// RunMaintenance runs a specific Git maintenance task (gc/repack/prune/fsck).
func (k *Kernel) RunMaintenance(ctx context.Context, repoPath, task string) (string, error) {
	if k.native == nil {
		return "", errNativeBackendRequired
	}
	repo, err := k.native.openRepoForWork(ctx, repoPath)
	if err != nil {
		return "", err
	}
	return repo.RunMaintenance(ctx, task)
}
