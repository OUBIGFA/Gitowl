package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type TagInfo struct {
	Name      string `json:"name"`
	SHA       string `json:"sha"`
	Annotated bool   `json:"annotated"`
	Message   string `json:"message,omitempty"`
	Timestamp int64  `json:"timestamp,omitempty"`
}

type RemoteInfo struct {
	Name     string `json:"name"`
	FetchURL string `json:"fetchURL"`
	PushURL  string `json:"pushURL"`
}

type SubmoduleInfo struct {
	Path   string `json:"path"`
	SHA    string `json:"sha"`
	Status string `json:"status"` // clean, uninitialized, modified, conflict
	Desc   string `json:"desc,omitempty"`
}

type LFSFile struct {
	OID    string `json:"oid"`
	Status string `json:"status"` // * downloaded, - pointer
	Path   string `json:"path"`
}

type LFSLock struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Owner string `json:"owner"`
}

type LFSInfo struct {
	Installed bool      `json:"installed"`
	Tracked   []string  `json:"tracked,omitempty"`
	Files     []LFSFile `json:"files,omitempty"`
	Locks     []LFSLock `json:"locks,omitempty"`
}

type CleanEntry struct {
	Path    string `json:"path"`
	Ignored bool   `json:"ignored"`
	IsDir   bool   `json:"isDir"`
	Bytes   int64  `json:"bytes"`
}

type CleanPreview struct {
	Entries    []CleanEntry `json:"entries"`
	TotalBytes int64        `json:"totalBytes"`
}

type MaintenanceStats struct {
	LooseCount     int    `json:"looseCount"`
	LooseSize      string `json:"looseSize"`
	PackedCount    int    `json:"packedCount"`
	PackFiles      int    `json:"packFiles"`
	PackSize       string `json:"packSize"`
	PrunePackable  int    `json:"prunePackable"`
	GarbageCount   int    `json:"garbageCount"`
	Raw            string `json:"raw"`
}

// RepoPulse is the lightweight multi-repo health summary shown in Mission Control.
type RepoPulse struct {
	Path          string `json:"path"`
	Branch        string `json:"branch"`
	HeadSHA       string `json:"headSHA,omitempty"`
	Upstream      string `json:"upstream,omitempty"`
	Ahead         int    `json:"ahead"`
	Behind        int    `json:"behind"`
	Staged        int    `json:"staged"`
	Unstaged      int    `json:"unstaged"`
	Untracked     int    `json:"untracked"`
	Conflicted    int    `json:"conflicted"`
	Stashes       int    `json:"stashes"`
	MergeState    string `json:"mergeState,omitempty"` // merge, rebase, cherry-pick, revert
	LatestTag     string `json:"latestTag,omitempty"`
	RemoteURL     string `json:"remoteURL,omitempty"`
	LastCommitAt  int64  `json:"lastCommitAt,omitempty"`
	LastAuthor    string `json:"lastAuthor,omitempty"`
	LastSubject   string `json:"lastSubject,omitempty"`
	LastFetchAt   int64  `json:"lastFetchAt,omitempty"`
	Error         string `json:"error,omitempty"`
}

func (r *Repository) Tags(ctx context.Context) ([]TagInfo, error) {
	out, err := r.Run(ctx, nil, "for-each-ref", "--sort=-creatordate",
		"--format=%(refname:short)%00%(objectname)%00%(objecttype)%00%(creatordate:unix)%00%(contents:subject)",
		"refs/tags")
	if err != nil {
		return nil, err
	}
	var tags []TagInfo
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) < 5 {
			continue
		}
		ts, _ := strconv.ParseInt(parts[3], 10, 64)
		tags = append(tags, TagInfo{
			Name:      parts[0],
			SHA:       parts[1],
			Annotated: parts[2] == "tag",
			Timestamp: ts,
			Message:   parts[4],
		})
	}
	return tags, nil
}

func (r *Repository) CreateTag(ctx context.Context, name, target, message string, annotated bool) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if strings.TrimSpace(name) == "" {
		return errors.New("tag name is required")
	}
	args := []string{"tag"}
	if annotated || strings.TrimSpace(message) != "" {
		args = append(args, "-a", name, "-m", message)
	} else {
		args = append(args, name)
	}
	if strings.TrimSpace(target) != "" {
		args = append(args, target)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}

func (r *Repository) DeleteTag(ctx context.Context, name string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "tag", "-d", "--", name)
	return err
}

func (r *Repository) Remotes(ctx context.Context) ([]RemoteInfo, error) {
	out, err := r.Run(ctx, nil, "remote", "-v")
	if err != nil {
		return nil, err
	}
	byName := map[string]*RemoteInfo{}
	var order []string
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		name, url, kind := fields[0], fields[1], fields[2]
		info, ok := byName[name]
		if !ok {
			info = &RemoteInfo{Name: name}
			byName[name] = info
			order = append(order, name)
		}
		if kind == "(fetch)" {
			info.FetchURL = url
		} else if kind == "(push)" {
			info.PushURL = url
		}
	}
	res := make([]RemoteInfo, 0, len(order))
	for _, name := range order {
		res = append(res, *byName[name])
	}
	return res, nil
}

func (r *Repository) AddRemote(ctx context.Context, name, url string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "remote", "add", "--", name, url)
	return err
}

func (r *Repository) RemoveRemote(ctx context.Context, name string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "remote", "remove", "--", name)
	return err
}

func (r *Repository) Submodules(ctx context.Context) ([]SubmoduleInfo, error) {
	out, err := r.Run(ctx, nil, "submodule", "status")
	if err != nil {
		return nil, nil
	}
	var list []SubmoduleInfo
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if len(line) < 2 {
			continue
		}
		prefix := line[0]
		status := "clean"
		switch prefix {
		case '-':
			status = "uninitialized"
		case '+':
			status = "modified"
		case 'U':
			status = "conflict"
		}
		fields := strings.Fields(line[1:])
		if len(fields) < 2 {
			continue
		}
		desc := ""
		if len(fields) > 2 {
			desc = strings.Join(fields[2:], " ")
		}
		list = append(list, SubmoduleInfo{
			SHA:    fields[0],
			Path:   fields[1],
			Status: status,
			Desc:   desc,
		})
	}
	return list, nil
}

func (r *Repository) UpdateSubmodules(ctx context.Context, init, recursive bool) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	args := []string{"submodule", "update"}
	if init {
		args = append(args, "--init")
	}
	if recursive {
		args = append(args, "--recursive")
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}

func (r *Repository) LFSInfo(ctx context.Context) (LFSInfo, error) {
	info := LFSInfo{}
	if _, err := r.Run(ctx, nil, "lfs", "version"); err != nil {
		return info, nil
	}
	info.Installed = true
	if trackOut, err := r.Run(ctx, nil, "lfs", "track"); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(trackOut), "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "Listing") {
				continue
			}
			if pat, _, ok := strings.Cut(line, " ("); ok {
				info.Tracked = append(info.Tracked, strings.TrimSpace(pat))
			}
		}
	}
	if lsOut, err := r.Run(ctx, nil, "lfs", "ls-files"); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(lsOut), "\r\n", "\n"), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				info.Files = append(info.Files, LFSFile{OID: fields[0], Status: fields[1], Path: strings.Join(fields[2:], " ")})
			}
		}
	}
	return info, nil
}

func (r *Repository) LFSTrack(ctx context.Context, pattern string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "lfs", "track", pattern)
	return err
}

func (r *Repository) LFSUntrack(ctx context.Context, pattern string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "lfs", "untrack", pattern)
	return err
}

// CleanPreview lists untracked (and optionally ignored) paths with disk sizes
// without deleting anything.
func (r *Repository) CleanPreview(ctx context.Context, includeIgnored bool) (CleanPreview, error) {
	preview := CleanPreview{}
	seen := map[string]bool{}
	scan := func(ignored bool) error {
		args := []string{"-c", "core.quotePath=false", "clean", "-nd", "-e", ".git"}
		if ignored {
			args = []string{"-c", "core.quotePath=false", "clean", "-ndX"}
		}
		out, err := r.Run(ctx, nil, args...)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
			rel, ok := strings.CutPrefix(strings.TrimSpace(line), "Would remove ")
			if !ok || rel == "" {
				continue
			}
			cleanRel := strings.TrimSuffix(rel, "/")
			if seen[cleanRel] {
				continue
			}
			seen[cleanRel] = true
			full := filepath.Join(r.Path, filepath.FromSlash(cleanRel))
			size, isDir := pathDiskSize(full)
			preview.Entries = append(preview.Entries, CleanEntry{
				Path:    cleanRel,
				Ignored: ignored,
				IsDir:   isDir,
				Bytes:   size,
			})
			preview.TotalBytes += size
		}
		return nil
	}
	if err := scan(false); err != nil {
		return CleanPreview{}, err
	}
	if includeIgnored {
		_ = scan(true)
	}
	return preview, nil
}

func pathDiskSize(full string) (int64, bool) {
	info, err := os.Lstat(full)
	if err != nil {
		return 0, false
	}
	if !info.IsDir() {
		return info.Size(), false
	}
	var total int64
	_ = filepath.WalkDir(full, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return total, true
}

func (r *Repository) MaintenanceStats(ctx context.Context) (MaintenanceStats, error) {
	out, err := r.Run(ctx, nil, "count-objects", "-vH")
	if err != nil {
		return MaintenanceStats{}, err
	}
	st := MaintenanceStats{Raw: strings.TrimSpace(string(out))}
	for _, line := range strings.Split(strings.ReplaceAll(st.Raw, "\r\n", "\n"), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "count":
			st.LooseCount, _ = strconv.Atoi(v)
		case "size":
			st.LooseSize = v
		case "in-pack":
			st.PackedCount, _ = strconv.Atoi(v)
		case "packs":
			st.PackFiles, _ = strconv.Atoi(v)
		case "size-pack":
			st.PackSize = v
		case "prune-packable":
			st.PrunePackable, _ = strconv.Atoi(v)
		case "garbage":
			st.GarbageCount, _ = strconv.Atoi(v)
		}
	}
	return st, nil
}

func (r *Repository) RunMaintenance(ctx context.Context, task string) (string, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	var args []string
	switch task {
	case "gc":
		args = []string{"gc", "--auto"}
	case "gc-aggressive":
		args = []string{"gc"}
	case "repack":
		args = []string{"repack", "-ad"}
	case "prune":
		args = []string{"prune"}
	case "fsck":
		args = []string{"fsck", "--no-dangling"}
	default:
		return "", errors.New("unsupported maintenance task")
	}
	out, err := r.Run(ctx, nil, args...)
	return string(out), err
}

// Pulse returns a fast repository health summary for Mission Control.
func (r *Repository) Pulse(ctx context.Context) RepoPulse {
	p := RepoPulse{Path: r.Path}
	out, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "status", "--porcelain=v2", "--branch", "-z")
	if err != nil {
		p.Error = err.Error()
		return p
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		if rec == "" {
			continue
		}
		switch {
		case strings.HasPrefix(rec, "# branch.head "):
			head := strings.TrimSpace(strings.TrimPrefix(rec, "# branch.head "))
			if head != "(detached)" {
				p.Branch = head
			}
		case strings.HasPrefix(rec, "# branch.oid "):
			oid := strings.TrimSpace(strings.TrimPrefix(rec, "# branch.oid "))
			if oid != "(initial)" {
				p.HeadSHA = oid
			}
		case strings.HasPrefix(rec, "# branch.upstream "):
			p.Upstream = strings.TrimSpace(strings.TrimPrefix(rec, "# branch.upstream "))
		case strings.HasPrefix(rec, "# branch.ab "):
			fields := strings.Fields(strings.TrimPrefix(rec, "# branch.ab "))
			if len(fields) == 2 {
				p.Ahead, _ = strconv.Atoi(strings.TrimPrefix(fields[0], "+"))
				p.Behind, _ = strconv.Atoi(strings.TrimPrefix(fields[1], "-"))
			}
		case strings.HasPrefix(rec, "u "):
			p.Conflicted++
		case strings.HasPrefix(rec, "? "):
			p.Untracked++
		case strings.HasPrefix(rec, "1 ") || strings.HasPrefix(rec, "2 "):
			if len(rec) >= 4 {
				if rec[2] != '.' {
					p.Staged++
				}
				if rec[3] != '.' {
					p.Unstaged++
				}
			}
		}
	}
	// Detect active merge/rebase/cherry-pick/revert state from GitDir markers.
	switch {
	case pathExists(filepath.Join(r.GitDir, "rebase-merge")) || pathExists(filepath.Join(r.GitDir, "rebase-apply")):
		p.MergeState = "rebase"
	case pathExists(filepath.Join(r.GitDir, "MERGE_HEAD")):
		p.MergeState = "merge"
	case pathExists(filepath.Join(r.GitDir, "CHERRY_PICK_HEAD")):
		p.MergeState = "cherry-pick"
	case pathExists(filepath.Join(r.GitDir, "REVERT_HEAD")):
		p.MergeState = "revert"
	}
	if fi, err := os.Stat(filepath.Join(r.GitDir, "FETCH_HEAD")); err == nil {
		p.LastFetchAt = fi.ModTime().Unix()
	}
	if stOut, err := r.Run(ctx, nil, "stash", "list"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(string(stOut)), "\n") {
			if strings.TrimSpace(l) != "" {
				p.Stashes++
			}
		}
	}
	if logOut, err := r.Run(ctx, nil, "log", "-1", "--format=%ct%x1f%an%x1f%s"); err == nil {
		parts := strings.SplitN(strings.TrimSpace(string(logOut)), "\x1f", 3)
		if len(parts) == 3 {
			p.LastCommitAt, _ = strconv.ParseInt(parts[0], 10, 64)
			p.LastAuthor = parts[1]
			p.LastSubject = parts[2]
		}
	}
	if tagOut, err := r.Run(ctx, nil, "describe", "--tags", "--abbrev=0"); err == nil {
		p.LatestTag = strings.TrimSpace(string(tagOut))
	}
	if remotes, err := r.Remotes(ctx); err == nil && len(remotes) > 0 {
		p.RemoteURL = remotes[0].FetchURL
		for _, rm := range remotes {
			if rm.Name == "origin" && rm.FetchURL != "" {
				p.RemoteURL = rm.FetchURL
				break
			}
		}
	}
	return p
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
