package main

import (
	"testing"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

func TestBuildGraphRefGroupsCollapsesRemoteAndHead(t *testing.T) {
	groups := buildGraphRefGroups([]string{"HEAD -> main", "origin/main", "tag: v1.0.0", "feature/ui"}, []string{"origin"})
	if len(groups) != 3 {
		t.Fatalf("expected 3 groups (head main, local feature/ui, tag v1.0.0), got %+v", groups)
	}
	if !groups[0].IsHead || groups[0].Label != "main" || !groups[0].HasRemote {
		t.Fatalf("unexpected head group: %+v", groups[0])
	}
	if !groups[2].IsTag || groups[2].Label != "v1.0.0" {
		t.Fatalf("unexpected tag group: %+v", groups[2])
	}
}

func TestFilterGraphFocusModesAndQuery(t *testing.T) {
	commits := []gitcli.GraphCommit{
		{Hash: "c3", ShortHash: "c3", Parents: []string{"c2", "b1"}, Refs: []string{"HEAD -> main"}, Subject: "Merge feat", Author: "Alice"},
		{Hash: "b1", ShortHash: "b1", Parents: []string{"c1"}, Refs: []string{"feat/side"}, Subject: "Side work", Author: "Bob"},
		{Hash: "c2", ShortHash: "c2", Parents: []string{"c1"}, Subject: "Main work", Author: "Alice"},
		{Hash: "c1", ShortHash: "c1", Subject: "Initial", Author: "Alice"},
	}
	data := gitcli.GraphLogResult{
		Commits: commits,
		Layout:  gitcli.LayoutGraph(commits, nil, gitcli.GraphTopologyFull, "c3"),
		Branches: []gitcli.GraphBranch{
			{Name: "main", FullName: "main", Hash: "c3", IsCurrent: true},
			{Name: "feat/side", FullName: "feat/side", Hash: "b1", MergedIntoCurrent: true},
		},
		HeadSHA: "c3",
	}

	linear, _ := filterGraphForView(data, graphFocusLinear, "")
	if len(linear) != 3 {
		t.Fatalf("linear should keep first-parent chain c3->c2->c1, got %d", len(linear))
	}
	queried, _ := filterGraphForView(data, graphFocusAll, "bob")
	if len(queried) != 1 || queried[0].Hash != "b1" {
		t.Fatalf("query 'bob' should match b1, got %+v", queried)
	}
}

func TestCommitLintAndConventionalHelpers(t *testing.T) {
	s := applyConventionalType("add graph", "feat")
	if s != "feat: add graph" {
		t.Fatalf("applyConventionalType = %q", s)
	}
	s = applyConventionalScope(s, "ui")
	if s != "feat(ui): add graph" {
		t.Fatalf("applyConventionalScope = %q", s)
	}
	s = applyGitmojiPrefix(s, "✨")
	if s != "✨ feat(ui): add graph" {
		t.Fatalf("applyGitmojiPrefix = %q", s)
	}
	if got := emojifyCommitSubject(":sparkles: feat: hi"); got != "✨ feat: hi" {
		t.Fatalf("emojifyCommitSubject = %q", got)
	}
	hints := lintCommitMessage("this is a commit subject that is deliberately much longer than seventy two characters.", "")
	if len(hints) < 2 {
		t.Fatalf("expected length + trailing period lint hints, got %+v", hints)
	}
}
