package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

type graphFocusMode string

const (
	graphFocusAll        graphFocusMode = "all"
	graphFocusLinear     graphFocusMode = "linear"
	graphFocusHideMerged graphFocusMode = "hideMerged"
	graphFocusSolo       graphFocusMode = "solo"
)

type graphRefGroup struct {
	Key       string
	Label     string
	Kind      string // "head" | "local" | "remote" | "tag" | "stash"
	IsHead    bool
	IsLocal   bool
	IsTag     bool
	HasRemote bool
}

// buildGraphRefGroups collapses local branches and their matching remote
// tracking refs (e.g. `main` + `origin/main`) into clean badges, mirroring
// GitHuttBr's `buildRefGroups`.
func buildGraphRefGroups(refs []string, remotes []string) []graphRefGroup {
	remoteSet := make(map[string]bool, len(remotes))
	for _, r := range remotes {
		remoteSet[r] = true
	}
	byBranch := make(map[string]*graphRefGroup)
	var order []string
	var tags []graphRefGroup

	ensureBranch := func(name string) *graphRefGroup {
		if g, ok := byBranch[name]; ok {
			return g
		}
		g := &graphRefGroup{Key: "b:" + name, Label: name, Kind: "local"}
		byBranch[name] = g
		order = append(order, name)
		return g
	}

	for _, raw := range refs {
		r := strings.TrimSpace(raw)
		if r == "" {
			continue
		}
		if r == "HEAD" {
			g := ensureBranch("HEAD")
			g.IsHead = true
			g.Kind = "head"
			continue
		}
		if strings.HasPrefix(r, "HEAD -> ") {
			name := strings.TrimSpace(strings.TrimPrefix(r, "HEAD -> "))
			g := ensureBranch(name)
			g.IsHead = true
			g.IsLocal = true
			g.Kind = "head"
			continue
		}
		if strings.HasPrefix(r, "tag: ") {
			name := strings.TrimSpace(strings.TrimPrefix(r, "tag: "))
			tags = append(tags, graphRefGroup{Key: "t:" + name, Label: name, Kind: "tag", IsTag: true})
			continue
		}
		if slash := strings.IndexByte(r, '/'); slash > 0 && remoteSet[r[:slash]] {
			name := r[slash+1:]
			if name == "HEAD" {
				continue
			}
			g := ensureBranch(name)
			g.HasRemote = true
			if !g.IsLocal && !g.IsHead {
				g.Kind = "remote"
				g.Label = r
			}
			continue
		}
		g := ensureBranch(r)
		g.IsLocal = true
		if !g.IsHead {
			g.Kind = "local"
			g.Label = r
		}
	}

	out := make([]graphRefGroup, 0, len(order)+len(tags))
	for _, name := range order {
		g := byBranch[name]
		if g.IsHead {
			out = append([]graphRefGroup{*g}, out...)
		} else {
			out = append(out, *g)
		}
	}
	out = append(out, tags...)
	return out
}

// filterGraphForView applies GitHuttBr focus modes (`all`, `linear`,
// `hideMerged`, `solo`) and search query filtering, returning filtered commits
// and a fresh multi-lane GraphLayout so rails stay clean without broken edges.
func filterGraphForView(data gitcli.GraphLogResult, focus graphFocusMode, query string) ([]gitcli.GraphCommit, gitcli.GraphLayout) {
	commits := data.Commits
	if len(commits) == 0 {
		return nil, gitcli.GraphLayout{}
	}
	keep := focusedCommitHashes(commits, data.Branches, data.Remotes, focus)
	q := strings.ToLower(strings.TrimSpace(query))
	if keep == nil && q == "" {
		return commits, data.Layout
	}
	filtered := make([]gitcli.GraphCommit, 0, len(commits))
	spurs := make(map[string]bool)
	for _, c := range commits {
		if keep != nil && !c.IsStash && !keep[c.Hash] {
			continue
		}
		if keep != nil && c.IsStash {
			if len(c.Parents) > 0 && !keep[c.Parents[0]] {
				continue
			}
		}
		if q != "" && !matchesGraphQuery(c, q) {
			continue
		}
		filtered = append(filtered, c)
		if c.IsStash {
			spurs[c.Hash] = true
		}
	}
	layout := gitcli.LayoutGraph(filtered, spurs, gitcli.GraphTopologyFull, data.HeadSHA)
	return filtered, layout
}

func matchesGraphQuery(c gitcli.GraphCommit, lowerQuery string) bool {
	if strings.Contains(strings.ToLower(c.Subject), lowerQuery) ||
		strings.Contains(strings.ToLower(c.Author), lowerQuery) ||
		strings.Contains(strings.ToLower(c.AuthorEmail), lowerQuery) ||
		strings.Contains(strings.ToLower(c.Hash), lowerQuery) {
		return true
	}
	for _, r := range c.Refs {
		if strings.Contains(strings.ToLower(r), lowerQuery) {
			return true
		}
	}
	return false
}

func focusedCommitHashes(commits []gitcli.GraphCommit, branches []gitcli.GraphBranch, remotes []string, focus graphFocusMode) map[string]bool {
	if focus == "" || focus == graphFocusAll {
		return nil
	}
	byHash := make(map[string]gitcli.GraphCommit, len(commits))
	var headHash string
	for _, c := range commits {
		if c.IsStash {
			continue
		}
		byHash[c.Hash] = c
		if headHash == "" {
			for _, r := range c.Refs {
				if r == "HEAD" || strings.HasPrefix(r, "HEAD ->") {
					headHash = c.Hash
					break
				}
			}
		}
	}
	keep := make(map[string]bool)
	walkFirstParent := func(start string) {
		cur := start
		for cur != "" && !keep[cur] {
			c, ok := byHash[cur]
			if !ok {
				break
			}
			keep[cur] = true
			if len(c.Parents) > 0 {
				cur = c.Parents[0]
			} else {
				break
			}
		}
	}

	walkFirstParent(headHash)
	if focus == graphFocusLinear {
		return keep
	}
	if focus == graphFocusSolo {
		for _, b := range branches {
			if !b.IsRemote && (b.Name == "main" || b.Name == "master" || b.IsCurrent) {
				walkFirstParent(b.Hash)
			}
		}
		return keep
	}
	// hideMerged: keep commits reachable from non-merged branches or tagged commits.
	merged := make(map[string]bool)
	for _, b := range branches {
		if b.MergedIntoCurrent && !b.IsCurrent {
			merged[b.FullName] = true
		}
	}
	var tips []string
	for _, b := range branches {
		if !merged[b.FullName] && b.Hash != "" {
			tips = append(tips, b.Hash)
		}
	}
	for _, c := range commits {
		for _, r := range c.Refs {
			if strings.HasPrefix(r, "tag:") {
				tips = append(tips, c.Hash)
				break
			}
		}
	}
	stack := tips
	for len(stack) > 0 {
		h := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if keep[h] {
			continue
		}
		c, ok := byHash[h]
		if !ok {
			continue
		}
		keep[h] = true
		for _, p := range c.Parents {
			if !keep[p] {
				stack = append(stack, p)
			}
		}
	}
	return keep
}

// branchGroup groups slash-prefixed local branches (e.g. `feature/auth`,
// `feature/ui`) for clean GitHuttBr sidebar rendering.
type branchGroup struct {
	Prefix   string
	Branches []gitcli.GraphBranch
}

func groupLocalBranches(branches []gitcli.GraphBranch, filter string) (topLevel []gitcli.GraphBranch, groups []branchGroup) {
	q := strings.ToLower(strings.TrimSpace(filter))
	grouped := make(map[string][]gitcli.GraphBranch)
	for _, b := range branches {
		if b.IsRemote {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(b.Name), q) {
			continue
		}
		if slash := strings.IndexByte(b.Name, '/'); slash > 0 {
			prefix := b.Name[:slash]
			grouped[prefix] = append(grouped[prefix], b)
		} else {
			topLevel = append(topLevel, b)
		}
	}
	sort.SliceStable(topLevel, func(i, j int) bool {
		if topLevel[i].IsCurrent != topLevel[j].IsCurrent {
			return topLevel[i].IsCurrent
		}
		return strings.ToLower(topLevel[i].Name) < strings.ToLower(topLevel[j].Name)
	})
	prefixes := make([]string, 0, len(grouped))
	for p := range grouped {
		prefixes = append(prefixes, p)
	}
	sort.Strings(prefixes)
	for _, p := range prefixes {
		list := grouped[p]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].IsCurrent != list[j].IsCurrent {
				return list[i].IsCurrent
			}
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
		groups = append(groups, branchGroup{Prefix: p, Branches: list})
	}
	return topLevel, groups
}

// --- Commit Composer Linting, Conventional Commits & Gitmoji ---

const (
	commitSubjectIdeal = 50
	commitSubjectMax   = 72
	commitBodyWrap     = 72
)

var conventionalTypes = []string{"feat", "fix", "refactor", "docs", "perf", "test", "chore"}

type gitmojiChoice struct {
	Emoji string
	Code  string
	Label string
}

var commonGitmojis = []gitmojiChoice{
	{Emoji: "✨", Code: ":sparkles:", Label: "feat"},
	{Emoji: "🐛", Code: ":bug:", Label: "fix"},
	{Emoji: "♻️", Code: ":recycle:", Label: "refactor"},
	{Emoji: "📝", Code: ":memo:", Label: "docs"},
	{Emoji: "⚡", Code: ":zap:", Label: "perf"},
	{Emoji: "✅", Code: ":white_check_mark:", Label: "test"},
	{Emoji: "🔧", Code: ":wrench:", Label: "chore"},
	{Emoji: "🎨", Code: ":art:", Label: "style"},
	{Emoji: "🚀", Code: ":rocket:", Label: "deploy"},
	{Emoji: "🔒", Code: ":lock:", Label: "security"},
}

var ccPrefixPattern = regexp.MustCompile(`^([a-zA-Z]+)(\([^)]*\))?(!)?:\s*`)

type commitLintHint struct {
	Level    string // "warn" | "error"
	LabelKey string
}

func commitSubjectLength(summary string) int {
	trimmed := strings.TrimSpace(summary)
	_, rest := splitLeadingGitmoji(trimmed)
	return len([]rune(strings.TrimSpace(rest)))
}

func splitLeadingGitmoji(summary string) (emoji, rest string) {
	s := strings.TrimSpace(summary)
	for _, g := range commonGitmojis {
		if strings.HasPrefix(s, g.Emoji) {
			return g.Emoji, strings.TrimSpace(strings.TrimPrefix(s, g.Emoji))
		}
		if strings.HasPrefix(s, g.Code) {
			return g.Emoji, strings.TrimSpace(strings.TrimPrefix(s, g.Code))
		}
	}
	return "", s
}

func applyConventionalType(summary, ccType string) string {
	emoji, rest := splitLeadingGitmoji(summary)
	scope := ""
	bang := ""
	body := rest
	if m := ccPrefixPattern.FindStringSubmatchIndex(rest); m != nil {
		if m[4] >= 0 && m[5] >= 0 {
			scope = rest[m[4]:m[5]]
		}
		if m[6] >= 0 && m[7] >= 0 {
			bang = rest[m[6]:m[7]]
		}
		body = rest[m[1]:]
	}
	out := body
	if ccType != "" {
		out = ccType + scope + bang + ": " + body
	}
	if emoji != "" {
		return emoji + " " + out
	}
	return out
}

func applyConventionalScope(summary, scope string) string {
	emoji, rest := splitLeadingGitmoji(summary)
	m := ccPrefixPattern.FindStringSubmatchIndex(rest)
	if m == nil {
		return summary
	}
	ccType := rest[m[2]:m[3]]
	bang := ""
	if m[6] >= 0 && m[7] >= 0 {
		bang = rest[m[6]:m[7]]
	}
	body := rest[m[1]:]
	cleanScope := strings.TrimSpace(scope)
	out := ccType
	if cleanScope != "" {
		out += "(" + cleanScope + ")"
	}
	out += bang + ": " + body
	if emoji != "" {
		return emoji + " " + out
	}
	return out
}

func applyGitmojiPrefix(summary, emoji string) string {
	_, rest := splitLeadingGitmoji(summary)
	if emoji == "" {
		return rest
	}
	return emoji + " " + rest
}

func emojifyCommitSubject(subject string) string {
	out := subject
	for _, g := range commonGitmojis {
		if strings.Contains(out, g.Code) {
			out = strings.ReplaceAll(out, g.Code, g.Emoji)
		}
	}
	return out
}

// lintCommitMessage produces non-blocking Conventional Commit & readability
// hints matching GitHuttBr's `lib/commitLint.ts`.
func lintCommitMessage(summary, body string) []commitLintHint {
	s := strings.TrimSpace(summary)
	if s == "" {
		return nil
	}
	var hints []commitLintHint
	length := commitSubjectLength(s)
	if length > commitSubjectMax {
		hints = append(hints, commitLintHint{Level: "error", LabelKey: "workbench.lintTooLong"})
	} else if length > commitSubjectIdeal {
		hints = append(hints, commitLintHint{Level: "warn", LabelKey: "workbench.lintLong"})
	}
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "。") {
		hints = append(hints, commitLintHint{Level: "warn", LabelKey: "workbench.lintTrailingPeriod"})
	}
	if body != "" {
		for _, line := range strings.Split(body, "\n") {
			if len([]rune(line)) > commitBodyWrap {
				hints = append(hints, commitLintHint{Level: "warn", LabelKey: "workbench.lintBodyWrap"})
				break
			}
		}
	}
	return hints
}

func formatShortRelativeTime(locale string, unixSeconds int64, now time.Time) string {
	if unixSeconds <= 0 {
		return ""
	}
	diff := now.Sub(time.Unix(unixSeconds, 0))
	if diff < 0 {
		diff = 0
	}
	isZh := strings.HasPrefix(locale, "zh")
	switch {
	case diff < time.Minute:
		if isZh {
			return "刚刚"
		}
		return "now"
	case diff < time.Hour:
		m := int(diff.Minutes())
		if isZh {
			return fmt.Sprintf("%d 分钟前", m)
		}
		return fmt.Sprintf("%dm", m)
	case diff < 24*time.Hour:
		h := int(diff.Hours())
		if isZh {
			return fmt.Sprintf("%d 小时前", h)
		}
		return fmt.Sprintf("%dh", h)
	case diff < 30*24*time.Hour:
		d := int(diff.Hours() / 24)
		if isZh {
			return fmt.Sprintf("%d 天前", d)
		}
		return fmt.Sprintf("%dd", d)
	default:
		return time.Unix(unixSeconds, 0).Format("2006-01-02")
	}
}

// fuzzyMatchScore returns >0 when query matches target as a subsequence or
// substring (higher is better), 0 when no match.
func fuzzyMatchScore(query, target string) int {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 1
	}
	t := strings.ToLower(target)
	if t == q {
		return 100
	}
	if strings.HasPrefix(t, q) {
		return 80
	}
	if strings.Contains(t, q) {
		return 60
	}
	qi := 0
	qr := []rune(q)
	for _, r := range t {
		if r == qr[qi] {
			qi++
			if qi == len(qr) {
				return 30
			}
		}
	}
	return 0
}
