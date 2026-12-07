package hosting

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseRemoteRecognizesSupportedHosts(t *testing.T) {
	target, ok := ParseRemote("git@github.com:OUBIGFA/Gitowl.git", nil)
	if !ok || target.Kind != ProviderGitHub || target.Owner != "OUBIGFA" || target.Repo != "Gitowl" {
		t.Fatalf("unexpected github remote: %+v ok=%v", target, ok)
	}
	target, ok = ParseRemote("https://gitlab.example.com/team/sub/repo.git", []HostServer{{Kind: ProviderGitLab, BaseURL: "https://gitlab.example.com"}})
	if !ok || target.Kind != ProviderGitLab || target.Owner != "team/sub" || target.Repo != "repo" {
		t.Fatalf("unexpected gitlab remote: %+v ok=%v", target, ok)
	}
}

func TestClientRejectsCrossHostTokenLeakAndListsGitHubPRs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"number":7,"title":"Refactor UI","state":"open","user":{"login":"alice"},"head":{"ref":"feat","sha":"abc"},"base":{"ref":"main","sha":"def"},"requested_reviewers":[{"login":"bob"}]}]`))
	}))
	defer srv.Close()

	client := &Client{
		HTTP: srv.Client(),
		Resolve: func(_ context.Context, _ string) (string, string, error) {
			return "secret-tok", "bob", nil
		},
	}
	target := RepoTarget{
		Kind:    ProviderGitHub,
		Host:    srv.Listener.Addr().String(),
		BaseURL: srv.URL,
		Owner:   "acme",
		Repo:    "demo",
	}
	prs, err := client.ListPullRequests(context.Background(), target, "open")
	if err != nil {
		t.Fatalf("ListPullRequests: %v", err)
	}
	if len(prs) != 1 || prs[0].Number != 7 || !prs[0].AwaitingMyReview {
		t.Fatalf("unexpected PRs: %+v", prs)
	}
	if err := client.doJSON(context.Background(), http.MethodGet, srv.URL+"/test", "https://other.example.com", "Bearer", "secret-tok", nil, nil, nil); err == nil {
		t.Fatal("expected cross-host origin check to reject mismatched destination")
	}
}
