package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	graphRecordSep = "\x1e"
	graphFieldSep  = "\x1f"
)

// GraphTopology controls how stash spurs are placed in the commit DAG layout.
type GraphTopology string

const (
	GraphTopologyFull    GraphTopology = "full"
	GraphTopologySimple  GraphTopology = "simple"
	GraphTopologyMinimal GraphTopology = "minimal"
)

// GraphEdgeKind classifies a rail segment between child and parent commits.
type GraphEdgeKind string

const (
	GraphEdgeNormal GraphEdgeKind = "normal"
	GraphEdgeBranch GraphEdgeKind = "branch"
	GraphEdgeMerge  GraphEdgeKind = "merge"
	GraphEdgeSpur   GraphEdgeKind = "spur"
)

// GraphNode holds the computed row, lane, and color index for one commit hash.
type GraphNode struct {
	Hash  string `json:"hash"`
	Row   int    `json:"row"`
	Lane  int    `json:"lane"`
	Color int    `json:"color"`
}

// GraphEdgeSpec describes a single child-to-parent rail segment.
type GraphEdgeSpec struct {
	FromRow  int           `json:"fromRow"`
	FromLane int           `json:"fromLane"`
	ToRow    int           `json:"toRow"`
	ToLane   int           `json:"toLane"`
	Color    int           `json:"color"`
	Kind     GraphEdgeKind `json:"kind"`
	FromHash string        `json:"fromHash"`
	ToHash   string        `json:"toHash"`
}

// GraphLayout is the two-pass DAG lane layout computed from ordered commits.
type GraphLayout struct {
	Nodes     map[string]GraphNode `json:"nodes"`
	Edges     []GraphEdgeSpec      `json:"edges"`
	LaneCount int                  `json:"laneCount"`
}

// GraphLogOptions configures Repository.GraphLog.
type GraphLogOptions struct {
	MaxCount     int
	IncludeStash bool
	Topology     GraphTopology
}

// GraphLogResult combines DAG commits, stash spurs, sidebar metadata, and the
// computed multi-lane layout.
type GraphLogResult struct {
	Commits       []GraphCommit    `json:"commits"`
	Layout        GraphLayout      `json:"layout"`
	Branches      []GraphBranch    `json:"branches"`
	Remotes       []string         `json:"remotes"`
	Tags          []GraphTag       `json:"tags"`
	Stashes       []GraphStash     `json:"stashes"`
	Submodules    []GraphSubmodule `json:"submodules"`
	HeadSHA       string           `json:"headSHA"`
	CurrentBranch string           `json:"currentBranch"`
}

// GraphCommit represents one commit row in the DAG log, matching GitHuttBr's
// `git log --all --date-order` projection without invoking extra per-commit
// processes.
type GraphCommit struct {
	Hash        string   `json:"hash"`
	ShortHash   string   `json:"shortHash"`
	Parents     []string `json:"parents"`
	Refs        []string `json:"refs"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	Author      string   `json:"author"`
	AuthorEmail string   `json:"authorEmail"`
	Timestamp   int64    `json:"timestamp"`
	IsStash     bool     `json:"isStash,omitempty"`
	StashRef    string   `json:"stashRef,omitempty"`
}

// GraphBranch describes a local or remote-tracking branch for the Git sidebar,
// graph focus modes, and branch operations.
type GraphBranch struct {
	Name              string `json:"name"`
	FullName          string `json:"fullName"`
	Remote            string `json:"remote,omitempty"`
	Upstream          string `json:"upstream,omitempty"`
	Hash              string `json:"hash"`
	IsCurrent         bool   `json:"isCurrent"`
	IsRemote          bool   `json:"isRemote"`
	Ahead             int    `json:"ahead"`
	Behind            int    `json:"behind"`
	MergedIntoCurrent bool   `json:"mergedIntoCurrent"`
	UpstreamGone      bool   `json:"upstreamGone"`
}

// GraphTag describes a repository tag (lightweight or annotated).
type GraphTag struct {
	Name      string `json:"name"`
	Hash      string `json:"hash"`
	Message   string `json:"message,omitempty"`
	Timestamp int64  `json:"timestamp"`
	Annotated bool   `json:"annotated"`
}

// GraphStash describes a stash entry together with its parent commit hash so
// the commit graph can attach a dashed spur directly to its base commit.
type GraphStash struct {
	Index      int    `json:"index"`
	Ref        string `json:"ref"`
	Hash       string `json:"hash"`
	ParentHash string `json:"parentHash"`
	Message    string `json:"message"`
	Timestamp  int64  `json:"timestamp"`
}

// GraphSubmodule describes one configured submodule entry.
type GraphSubmodule struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Hash   string `json:"hash"`
	Status string `json:"status"`
}

// GraphData aggregates the full Git-first repository graph and sidebar state.
type GraphData struct {
	Commits       []GraphCommit    `json:"commits"`
	Branches      []GraphBranch    `json:"branches"`
	Remotes       []string         `json:"remotes"`
	Tags          []GraphTag       `json:"tags"`
	Stashes       []GraphStash     `json:"stashes"`
	Submodules    []GraphSubmodule `json:"submodules"`
	HeadSHA       string           `json:"headSHA"`
	CurrentBranch string           `json:"currentBranch"`
}

// ReadGraph loads the DAG commits, local/remote branches, remotes, tags,
// stashes, and submodules using batched machine-formatted Git reads.
func (r *Repository) ReadGraph(ctx context.Context, limit int) (GraphData, error) {
	if limit <= 0 {
		limit = 300
	}
	var out GraphData
	// Each read is an independent Git process. Running them together bounds a
	// repository switch by the slowest read instead of the sum of ~10 process
	// launches, which dominates on Windows. Only the commit and branch reads
	// can fail the snapshot; the others keep their best-effort behavior.
	var wg sync.WaitGroup
	var commitsErr, branchesErr error
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f()
		}()
	}
	run(func() {
		if headOut, err := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err == nil {
			out.HeadSHA = strings.TrimSpace(string(headOut))
		}
	})
	run(func() {
		if branchOut, err := r.Run(ctx, nil, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
			out.CurrentBranch = strings.TrimSpace(string(branchOut))
		}
	})
	run(func() {
		if remotesOut, err := r.Run(ctx, nil, "remote"); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(remotesOut)), "\n") {
				if name := strings.TrimSpace(line); name != "" {
					out.Remotes = append(out.Remotes, name)
				}
			}
		}
		out.Branches, branchesErr = r.readGraphBranches(ctx, out.Remotes)
	})
	run(func() { out.Commits, commitsErr = r.readGraphCommits(ctx, limit) })
	run(func() { out.Tags, _ = r.readGraphTags(ctx) })
	run(func() { out.Stashes, _ = r.readGraphStashes(ctx) })
	run(func() { out.Submodules, _ = r.readGraphSubmodules(ctx) })
	wg.Wait()
	if commitsErr != nil {
		return out, commitsErr
	}
	if branchesErr != nil {
		return out, branchesErr
	}
	return out, nil
}

// GraphLog loads commits, optional stash spur rows, refs/tags/submodules, and
// computes the GitHuttBr two-pass rail layout in one call.
func (r *Repository) GraphLog(ctx context.Context, opts GraphLogOptions) (GraphLogResult, error) {
	data, err := r.ReadGraph(ctx, opts.MaxCount)
	if err != nil {
		return GraphLogResult{}, err
	}
	topo := opts.Topology
	if topo == "" {
		topo = GraphTopologyFull
	}
	commits := append([]GraphCommit(nil), data.Commits...)
	spurs := make(map[string]bool)
	if opts.IncludeStash && len(data.Stashes) > 0 {
		commits = insertStashRows(commits, data.Stashes, spurs)
	}
	layout := LayoutGraph(commits, spurs, topo, data.HeadSHA)
	return GraphLogResult{
		Commits:       commits,
		Layout:        layout,
		Branches:      data.Branches,
		Remotes:       data.Remotes,
		Tags:          data.Tags,
		Stashes:       data.Stashes,
		Submodules:    data.Submodules,
		HeadSHA:       data.HeadSHA,
		CurrentBranch: data.CurrentBranch,
	}, nil
}

// insertStashRows places each stash immediately above its parent commit row
// (or at the top when its parent is outside the loaded window), mirroring
// GitHuttBr's `withStashRows`.
func insertStashRows(commits []GraphCommit, stashes []GraphStash, spurs map[string]bool) []GraphCommit {
	byParent := make(map[string][]GraphCommit)
	commitPresent := make(map[string]bool, len(commits))
	for _, c := range commits {
		commitPresent[c.Hash] = true
	}
	var floating []GraphCommit
	for _, s := range stashes {
		spurs[s.Hash] = true
		short := s.Hash
		if len(short) > 7 {
			short = short[:7]
		}
		var parents []string
		if s.ParentHash != "" {
			parents = []string{s.ParentHash}
		}
		row := GraphCommit{
			Hash:      s.Hash,
			ShortHash: short,
			Parents:   parents,
			Subject:   s.Message,
			Timestamp: s.Timestamp,
			IsStash:   true,
			StashRef:  s.Ref,
		}
		if s.ParentHash != "" && commitPresent[s.ParentHash] {
			byParent[s.ParentHash] = append(byParent[s.ParentHash], row)
		} else {
			floating = append(floating, row)
		}
	}
	out := make([]GraphCommit, 0, len(commits)+len(stashes))
	out = append(out, floating...)
	for _, c := range commits {
		if attached := byParent[c.Hash]; len(attached) > 0 {
			out = append(out, attached...)
		}
		out = append(out, c)
	}
	return out
}

// LayoutGraph implements GitHuttBr's two-pass commit DAG lane assignment:
// Pass 1 lays out real commits while keeping HEAD anchored on lane 0 when HEAD
// is the newest real commit; Pass 2 places stash spurs without disturbing the
// trunk rail.
func LayoutGraph(commits []GraphCommit, spurs map[string]bool, topology GraphTopology, headHash string) GraphLayout {
	nodes := make(map[string]GraphNode, len(commits))
	var edges []GraphEdgeSpec

	var lanes []string
	var laneColor []int
	colorCounter := 0
	laneCount := 0

	var firstReal string
	for _, c := range commits {
		if !spurs[c.Hash] {
			firstReal = c.Hash
			break
		}
	}
	if headHash != "" && firstReal == headHash {
		lanes = append(lanes, headHash)
		laneColor = append(laneColor, colorCounter)
		colorCounter++
	}

	indexOf := func(target string) int {
		for i, v := range lanes {
			if v == target {
				return i
			}
		}
		return -1
	}
	firstFree := func() int {
		for i, v := range lanes {
			if v == "" {
				return i
			}
		}
		lanes = append(lanes, "")
		laneColor = append(laneColor, 0)
		return len(lanes) - 1
	}

	for row, c := range commits {
		if spurs[c.Hash] {
			continue
		}
		lane := indexOf(c.Hash)
		if lane == -1 {
			lane = firstFree()
			laneColor[lane] = colorCounter
			colorCounter++
		}
		for j := range lanes {
			if j != lane && lanes[j] == c.Hash {
				lanes[j] = ""
			}
		}
		nodes[c.Hash] = GraphNode{Hash: c.Hash, Row: row, Lane: lane, Color: laneColor[lane]}
		if lane+1 > laneCount {
			laneCount = lane + 1
		}
		if len(c.Parents) > 0 {
			p0 := c.Parents[0]
			existing := indexOf(p0)
			if existing == -1 {
				lanes[lane] = p0
			} else if existing < lane {
				lanes[lane] = ""
			} else {
				lanes[existing] = ""
				lanes[lane] = p0
			}
			for _, pk := range c.Parents[1:] {
				if indexOf(pk) == -1 {
					l := firstFree()
					lanes[l] = pk
					laneColor[l] = colorCounter
					colorCounter++
					if l+1 > laneCount {
						laneCount = l + 1
					}
				}
			}
		} else {
			lanes[lane] = ""
		}
	}

	type interval struct{ lo, hi, lane int }
	var occupied []interval
	if len(spurs) > 0 && topology != GraphTopologyMinimal {
		for _, c := range commits {
			n, ok := nodes[c.Hash]
			if !ok {
				continue
			}
			occupied = append(occupied, interval{n.Row, n.Row, n.Lane})
			for _, p := range c.Parents {
				pn, ok := nodes[p]
				if !ok {
					continue
				}
				lo, hi := n.Row, pn.Row
				if lo > hi {
					lo, hi = hi, lo
				}
				maxLane := n.Lane
				if pn.Lane > maxLane {
					maxLane = pn.Lane
				}
				occupied = append(occupied, interval{lo, hi, maxLane})
			}
		}
	}

	var spurSpans []interval
	for row, c := range commits {
		if !spurs[c.Hash] {
			continue
		}
		var parentNode *GraphNode
		if len(c.Parents) > 0 {
			if pn, ok := nodes[c.Parents[0]]; ok {
				copyPN := pn
				parentNode = &copyPN
			}
		}
		spurLane := 0
		spurColor := colorCounter
		colorCounter++
		if topology == GraphTopologyMinimal && parentNode != nil {
			spurLane = parentNode.Lane
			spurColor = parentNode.Color
		} else {
			lo, hi := row, row
			if parentNode != nil {
				if parentNode.Row < lo {
					lo = parentNode.Row
				}
				if parentNode.Row > hi {
					hi = parentNode.Row
				}
			}
			minLane := 0
			for _, seg := range occupied {
				if seg.hi >= lo && seg.lo <= hi && seg.lane+1 > minLane {
					minLane = seg.lane + 1
				}
			}
			if topology == GraphTopologyFull {
				for _, sp := range spurSpans {
					if sp.hi >= lo && sp.lo <= hi && sp.lane+1 > minLane {
						minLane = sp.lane + 1
					}
				}
			}
			spurLane = minLane
			spurSpans = append(spurSpans, interval{lo, hi, spurLane})
		}
		nodes[c.Hash] = GraphNode{Hash: c.Hash, Row: row, Lane: spurLane, Color: spurColor}
		if spurLane+1 > laneCount {
			laneCount = spurLane + 1
		}
	}

	for _, c := range commits {
		n, ok := nodes[c.Hash]
		if !ok {
			continue
		}
		isSpur := spurs[c.Hash]
		for i, p := range c.Parents {
			pn, ok := nodes[p]
			if !ok {
				continue
			}
			kind := GraphEdgeNormal
			color := n.Color
			if isSpur {
				kind = GraphEdgeSpur
				color = n.Color
			} else if i > 0 {
				kind = GraphEdgeMerge
				color = pn.Color
			} else if n.Lane != pn.Lane {
				kind = GraphEdgeBranch
				color = n.Color
			}
			edges = append(edges, GraphEdgeSpec{
				FromRow:  n.Row,
				FromLane: n.Lane,
				ToRow:    pn.Row,
				ToLane:   pn.Lane,
				Color:    color,
				Kind:     kind,
				FromHash: c.Hash,
				ToHash:   p,
			})
		}
	}

	return GraphLayout{Nodes: nodes, Edges: edges, LaneCount: laneCount}
}

// graphCommitFormat is the one record layout parseGraphCommits reads; every
// log that feeds it must use this format.
const graphCommitFormat = graphRecordSep +
	"%H" + graphFieldSep +
	"%h" + graphFieldSep +
	"%P" + graphFieldSep +
	"%D" + graphFieldSep +
	"%s" + graphFieldSep +
	"%b" + graphFieldSep +
	"%an" + graphFieldSep +
	"%ae" + graphFieldSep +
	"%at"

func (r *Repository) readGraphCommits(ctx context.Context, limit int) ([]GraphCommit, error) {
	// No %G?: it runs GPG for every signed commit (seconds per snapshot on
	// GitHub-merged histories) and the graph never shows signature state.
	format := graphCommitFormat
	data, err := r.Run(ctx, nil, "log", "--all", "--date-order", "--decorate=short", "--max-count="+strconv.Itoa(limit), "--format="+format)
	if err != nil {
		var cmdErr *CommandError
		if errAsCommand(err, &cmdErr) && (strings.Contains(cmdErr.Stderr, "does not have any commits") || strings.Contains(cmdErr.Stderr, "bad default revision")) {
			return nil, nil
		}
		return nil, err
	}
	return parseGraphCommits(string(data)), nil
}

func parseGraphCommits(raw string) []GraphCommit {
	records := strings.Split(raw, graphRecordSep)
	commits := make([]GraphCommit, 0, len(records))
	for _, record := range records {
		record = strings.TrimLeft(record, "\r\n")
		if record == "" {
			continue
		}
		fields := strings.Split(record, graphFieldSep)
		if len(fields) < 9 {
			continue
		}
		hash := strings.TrimSpace(fields[0])
		if hash == "" {
			continue
		}
		var parents []string
		if p := strings.TrimSpace(fields[2]); p != "" {
			parents = strings.Fields(p)
		}
		var refs []string
		if d := strings.TrimSpace(fields[3]); d != "" {
			for _, part := range strings.Split(d, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					refs = append(refs, trimmed)
				}
			}
		}
		ts, _ := strconv.ParseInt(strings.TrimSpace(fields[8]), 10, 64)
		commits = append(commits, GraphCommit{
			Hash:        hash,
			ShortHash:   strings.TrimSpace(fields[1]),
			Parents:     parents,
			Refs:        refs,
			Subject:     strings.TrimRight(fields[4], "\r\n"),
			Body:        strings.TrimRight(fields[5], "\r\n"),
			Author:      strings.TrimSpace(fields[6]),
			AuthorEmail: strings.TrimSpace(fields[7]),
			Timestamp:   ts,
		})
	}
	return commits
}

func (r *Repository) readGraphBranches(ctx context.Context, remotes []string) ([]GraphBranch, error) {
	// One --merged listing replaces separate local and remote "git branch"
	// runs. It fails without a HEAD commit, which leaves nothing merged.
	merged := make(map[string]bool)
	var mergedWG sync.WaitGroup
	mergedWG.Add(1)
	go func() {
		defer mergedWG.Done()
		if out, err := r.Run(ctx, nil, "for-each-ref", "--merged", "HEAD", "--format=%(refname:short)", "refs/heads", "refs/remotes"); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if name := strings.TrimSpace(line); name != "" {
					merged[name] = true
				}
			}
		}
	}()
	defer mergedWG.Wait()

	remoteSet := make(map[string]bool, len(remotes))
	for _, remote := range remotes {
		remoteSet[remote] = true
	}

	format := "%(HEAD)" + graphFieldSep +
		"%(refname)" + graphFieldSep +
		"%(refname:short)" + graphFieldSep +
		"%(objectname)" + graphFieldSep +
		"%(upstream:short)" + graphFieldSep +
		"%(upstream:track)"
	data, err := r.Run(ctx, nil, "for-each-ref", "--sort=-committerdate", "--format="+format, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	mergedWG.Wait()

	var branches []GraphBranch
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.Split(line, graphFieldSep)
		if len(fields) < 6 {
			continue
		}
		fullRef := fields[1]
		short := fields[2]
		if strings.HasSuffix(fullRef, "/HEAD") {
			continue
		}
		isRemote := strings.HasPrefix(fullRef, "refs/remotes/")
		b := GraphBranch{
			Name:      short,
			FullName:  short,
			Hash:      fields[3],
			Upstream:  fields[4],
			IsCurrent: strings.TrimSpace(fields[0]) == "*",
			IsRemote:  isRemote,
		}
		if isRemote {
			if slash := strings.IndexByte(short, '/'); slash > 0 {
				prefix := short[:slash]
				if remoteSet[prefix] {
					b.Remote = prefix
					b.Name = short[slash+1:]
				}
			}
			b.MergedIntoCurrent = merged[short]
		} else {
			b.MergedIntoCurrent = merged[short]
			b.Ahead, b.Behind, b.UpstreamGone = parseUpstreamTrack(fields[5])
		}
		branches = append(branches, b)
	}
	return branches, nil
}

func parseUpstreamTrack(track string) (ahead, behind int, gone bool) {
	track = strings.TrimSpace(track)
	if track == "" {
		return 0, 0, false
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(track, "["), "]")
	for _, part := range strings.Split(inner, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "gone":
			gone = true
		case strings.HasPrefix(part, "ahead "):
			ahead, _ = strconv.Atoi(strings.TrimPrefix(part, "ahead "))
		case strings.HasPrefix(part, "behind "):
			behind, _ = strconv.Atoi(strings.TrimPrefix(part, "behind "))
		}
	}
	return ahead, behind, gone
}

func (r *Repository) readGraphTags(ctx context.Context) ([]GraphTag, error) {
	format := "%(refname:short)" + graphFieldSep +
		"%(objecttype)" + graphFieldSep +
		"%(*objectname)" + graphFieldSep +
		"%(objectname)" + graphFieldSep +
		"%(creatordate:unix)" + graphFieldSep +
		"%(contents:subject)"
	data, err := r.Run(ctx, nil, "for-each-ref", "--sort=-creatordate", "--format="+format, "refs/tags")
	if err != nil {
		return nil, err
	}
	var tags []GraphTag
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.Split(line, graphFieldSep)
		if len(fields) < 6 {
			continue
		}
		annotated := fields[1] == "tag"
		target := fields[2]
		if target == "" {
			target = fields[3]
		}
		ts, _ := strconv.ParseInt(strings.TrimSpace(fields[4]), 10, 64)
		tags = append(tags, GraphTag{
			Name:      fields[0],
			Hash:      target,
			Message:   fields[5],
			Timestamp: ts,
			Annotated: annotated,
		})
	}
	return tags, nil
}

func (r *Repository) readGraphStashes(ctx context.Context) ([]GraphStash, error) {
	format := "%gd" + graphFieldSep + "%H" + graphFieldSep + "%P" + graphFieldSep + "%at" + graphFieldSep + "%gs"
	data, err := r.Run(ctx, nil, "stash", "list", "--format="+format)
	if err != nil {
		return nil, err
	}
	var stashes []GraphStash
	for idx, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.Split(line, graphFieldSep)
		if len(fields) < 5 {
			continue
		}
		parentHash := ""
		if parents := strings.Fields(fields[2]); len(parents) > 0 {
			parentHash = parents[0]
		}
		ts, _ := strconv.ParseInt(strings.TrimSpace(fields[3]), 10, 64)
		stashes = append(stashes, GraphStash{
			Index:      idx,
			Ref:        fields[0],
			Hash:       fields[1],
			ParentHash: parentHash,
			Message:    fields[4],
			Timestamp:  ts,
		})
	}
	return stashes, nil
}

// readGraphSubmodules lists submodules the way "git submodule status" marks
// them, without its script and per-submodule processes (seconds on Windows):
// paths come from .gitmodules, recorded commits and conflicts from the index,
// and the checked-out commit from each submodule's own HEAD file. A checked
// out submodule that was never initialized in .git/config reads as clean here
// where the script says uninitialized; the sidebar only lists the state.
func (r *Repository) readGraphSubmodules(ctx context.Context) ([]GraphSubmodule, error) {
	if _, err := os.Stat(filepath.Join(r.Path, ".gitmodules")); err != nil {
		return nil, nil
	}
	config, err := r.Run(ctx, nil, "config", "--file", ".gitmodules", "-z", "--get-regexp", `^submodule\..*\.path$`)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range strings.Split(string(config), "\x00") {
		if _, value, ok := strings.Cut(entry, "\n"); ok && strings.TrimSpace(value) != "" {
			paths = append(paths, filepath.ToSlash(strings.TrimSpace(value)))
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	index, err := r.Run(ctx, nil, append([]string{"ls-files", "--stage", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	type gitlink struct {
		hash     string
		conflict bool
	}
	links := make(map[string]gitlink, len(paths))
	for _, entry := range strings.Split(string(index), "\x00") {
		// "<mode> <object> <stage>\t<path>"
		meta, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[0] != "160000" {
			continue
		}
		link := links[path]
		if fields[2] != "0" {
			link.conflict = true
		} else {
			link.hash = fields[1]
		}
		links[path] = link
	}
	var out []GraphSubmodule
	for _, path := range paths {
		link, ok := links[path]
		if !ok {
			continue
		}
		sub := GraphSubmodule{Name: filepath.Base(path), Path: path, Hash: link.hash, Status: "clean"}
		head := submoduleHead(filepath.Join(r.Path, filepath.FromSlash(path)))
		switch {
		case link.conflict:
			sub.Status = "conflict"
		case head == "":
			sub.Status = "uninitialized"
		case head != link.hash:
			sub.Status, sub.Hash = "modified", head
		}
		out = append(out, sub)
	}
	return out, nil
}

// submoduleHead resolves the commit checked out in a submodule work tree from
// its git directory's HEAD, loose ref or packed-refs; "" means uninitialized
// or unreadable, as "git submodule status" reports with "-".
func submoduleHead(worktree string) string {
	gitDir := filepath.Join(worktree, ".git")
	info, err := os.Stat(gitDir)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		data, err := os.ReadFile(gitDir)
		if err != nil {
			return ""
		}
		target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
		if !ok {
			return ""
		}
		gitDir = filepath.FromSlash(strings.TrimSpace(target))
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(worktree, gitDir)
		}
	}
	data, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(data))
	ref, symbolic := strings.CutPrefix(head, "ref:")
	if !symbolic {
		return head
	}
	ref = strings.TrimSpace(ref)
	if loose, err := os.ReadFile(filepath.Join(gitDir, filepath.FromSlash(ref))); err == nil {
		return strings.TrimSpace(string(loose))
	}
	// A linked submodule git dir keeps shared refs in its common directory.
	common := gitDir
	if data, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		common = filepath.FromSlash(strings.TrimSpace(string(data)))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
		if loose, err := os.ReadFile(filepath.Join(common, filepath.FromSlash(ref))); err == nil {
			return strings.TrimSpace(string(loose))
		}
	}
	packed, err := os.ReadFile(filepath.Join(common, "packed-refs"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(packed), "\n") {
		if hash, name, ok := strings.Cut(strings.TrimSpace(line), " "); ok && name == ref {
			return hash
		}
	}
	return ""
}

func errAsCommand(err error, target **CommandError) bool {
	ce, ok := err.(*CommandError)
	if ok {
		*target = ce
	}
	return ok
}
