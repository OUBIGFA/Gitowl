package backend

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFirstSelectionPublishesTabBeforeFileScan(t *testing.T) {
	kernel, _ := nativeRepositoryFixture(t)
	ctx := context.Background()
	root := t.TempDir()
	if _, err := kernel.native.git.Init(ctx, root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Project"), 0600); err != nil {
		t.Fatal(err)
	}
	added, err := kernel.AddRepositories(ctx, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	ref := added.AddedRepositories[0]
	var first *KernelSelected
	kernel.native.onEvent = func(event KernelEvent) {
		if snapshot := event.Snapshot; first == nil && snapshot != nil && snapshot.Selected != nil && snapshot.Selected.Repository.ID == ref.ID {
			first = snapshot.Selected
		}
	}
	result, err := kernel.SelectRepository(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || !first.Refreshing || len(first.Files) != 0 || result.Snapshot.Selected.Refreshing || len(result.Snapshot.Selected.Files) != 1 {
		t.Fatal("the first tab must precede the file list and remain read-only until Git verifies it")
	}
}

func TestRepositoryActionMenus(t *testing.T) {
	kernel, ref := nativeRepositoryFixture(t)
	ctx := context.Background()
	owner := kernel.native
	for _, args := range [][]string{{"commit", "--allow-empty", "-m", "base"}, {"branch", "topic"}} {
		if _, err := owner.current.Run(ctx, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(ref.Path, "draft.txt")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.ExecuteMenu(ctx, "refresh"); err != nil {
		t.Fatal(err)
	}
	items := map[string]KernelMenuItem{}
	for _, group := range owner.menu().Items {
		for _, item := range group.Items {
			items[item.ID] = item
		}
	}
	for id, shortcut := range map[string]string{
		"compare-to-branch": "Ctrl+Shift+B", "squash-and-merge-branch": "Ctrl+Shift+H",
		"remove-repository": "Ctrl+Backspace", "discard-all-changes": "Ctrl+Shift+Backspace",
	} {
		if item := items[id]; !item.Visible || !item.Enabled || item.Accelerator != shortcut {
			t.Errorf("missing or disabled menu item %s", id)
		}
	}
	for _, check := range []struct{ id, target string }{
		{"squash-and-merge-branch", ""}, {"discard-all-changes", "draft.txt"}, {"remove-repository", ref.Path},
	} {
		result, err := kernel.ExecuteMenu(ctx, check.id)
		if err != nil {
			t.Error(err)
			continue
		}
		popup := result.Snapshot.CurrentPopup
		if popup == nil || popup.ID == nil {
			t.Fatalf("%s did not prompt", check.id)
		}
		if check.id == "squash-and-merge-branch" {
			if popup.Type != "NativeMerge" || popup.Fields[1].Value != "squash" {
				t.Fatal("expected squash merge strategy")
			}
		} else if popup.Type != "NativeConfirm" || !popup.Actions[0].Destructive || !strings.Contains(popup.Fields[0].Text, check.target) {
			t.Fatalf("%s did not confirm the affected target", check.id)
		}
		if _, err := kernel.ReplyPopup(ctx, KernelPopupReply{PopupID: *popup.ID, Action: "cancel"}); err != nil {
			t.Fatal(err)
		}
		if content, err := os.ReadFile(path); err != nil || string(content) != "keep" || owner.state.Selected == nil || len(owner.state.Repositories) != 1 {
			t.Fatalf("%s affected the repository despite cancellation", check.id)
		}
	}
	opened, err := kernel.ExecuteMenu(ctx, "discard-all-changes")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("new draft"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.ReplyPopup(ctx, KernelPopupReply{PopupID: *opened.Snapshot.CurrentPopup.ID, Action: "save"}); err == nil || !strings.Contains(err.Error(), "files changed") {
		t.Fatalf("expected stale confirmation rejection, got %v", err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "new draft" {
		t.Fatal("discard affected a newer change")
	}
}

func TestGitHubRepositoryMenuTargets(t *testing.T) {
	kernel, _ := nativeRepositoryFixture(t)
	owner := kernel.native
	ctx := context.Background()
	git := func(args ...string) {
		t.Helper()
		if _, err := owner.current.Run(ctx, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	git("commit", "--allow-empty", "-m", "Start")
	git("remote", "add", "origin", "git@github.com:example/project.git")
	git("update-ref", "refs/remotes/origin/topic/one", "HEAD")
	git("branch", "--set-upstream-to=origin/topic/one")
	if _, err := kernel.ExecuteMenu(ctx, "refresh"); err != nil {
		t.Fatal(err)
	}
	var opened string
	owner.onEvent = func(event KernelEvent) {
		if req := event.External; req != nil {
			opened = req.URL
			if err := owner.answer(req.ID, true, nil); err != nil {
				t.Error(err)
			}
		}
	}
	for action, suffix := range map[string]string{
		"view-repository-on-github": "", "branch-on-github": "/tree/topic%2Fone",
		"compare-on-github": "/compare/topic%2Fone", "create-issue-in-repository-on-github": "/issues/new/choose",
	} {
		opened = ""
		if _, err := kernel.ExecuteMenu(ctx, action); err != nil || opened != "https://github.com/example/project"+suffix {
			t.Errorf("%s: unexpected destination %q, %v", action, opened, err)
		}
	}
	git("remote", "set-url", "origin", "https://git.example.org/example/project.git")
	if _, err := kernel.ExecuteMenu(ctx, "refresh"); err != nil {
		t.Fatal(err)
	}
	opened = ""
	if _, err := kernel.ExecuteMenu(ctx, "view-repository-on-github"); err == nil || opened != "" {
		t.Fatal("unrecognized host reused the previous destination")
	}
	result, err := kernel.ExecuteMenu(ctx, "rename-branch")
	if err != nil || result.Snapshot.CurrentPopup == nil || result.Snapshot.CurrentPopup.Type != "RenameBranch" {
		t.Fatalf("branch rename not reachable: %v", err)
	}
}

func TestGenerationUsesOnlyRelevantSelectedDiffs(t *testing.T) {
	kernel, ref := nativeRepositoryFixture(t)
	owner := kernel.native
	ctx := context.Background()
	prompts := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
		}
		prompts <- string(body)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"done":true,"done_reason":"stop","message":{"role":"assistant","content":"{\"title\":\"Update dependencies\",\"description\":\"\"}"}}`)
	}))
	defer server.Close()
	for name, value := range map[string]string{"main.go": "package app", "Cargo.lock": "locked-dependency"} {
		if err := os.WriteFile(filepath.Join(ref.Path, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := owner.refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	owner.state.CommitGeneration = &KernelGenerationSettings{
		Source: "custom", Language: "en", Selection: &KernelProviderSelection{ProviderID: "test", ModelID: "model"},
		Providers: []Provider{{ProviderSettings: ProviderSettings{ID: "test", Format: "ollama", BaseURL: server.URL, AuthKind: "none"}, Models: []ProviderModel{{ID: "model", Enabled: true, Available: true}}}},
	}
	for _, includeCode := range []bool{true, false} {
		owner.include["main.go"], owner.include["Cargo.lock"] = includeCode, true
		if err := owner.generateMessage(ctx); err != nil {
			t.Fatal(err)
		}
		prompt := <-prompts
		if strings.Contains(prompt, "package app") != includeCode || strings.Contains(prompt, "locked-dependency") == includeCode || !owner.include["Cargo.lock"] {
			t.Errorf("wrong selected diff for includeCode=%v", includeCode)
		}
	}
}

func TestLockfileRenames(t *testing.T) {
	code, lock := "src/main.go", "vendor/Cargo.lock"
	if !lockfileChange(KernelFile{Path: code, OldPath: &lock}) || !lockfileChange(KernelFile{Path: lock, OldPath: &code}) || lockfileChange(KernelFile{Path: code}) {
		t.Fatal("lockfile detection must inspect both sides of a rename")
	}
}

func TestRepositoryFileActions(t *testing.T) {
	kernel, _ := nativeRepositoryFixture(t)
	owner := kernel.native
	owner.state.Selected.Files = []KernelFile{{ID: "readme.md"}, {ID: "setup.ExE"}, {ID: "build.cmd"}, {ID: "link.lnk"}}
	owner.state.Selected.HistoryFiles = []KernelFile{{ID: "archive.bin"}}
	owner.workspaceMenus()
	for _, menu := range owner.state.Workspace.Menus {
		if menu.Target.Kind != "file" && menu.Target.Kind != "historyFile" {
			continue
		}
		open, reveal := false, false
		for _, item := range menu.Items {
			open = open || item.LabelKey == "workspace.openDefault"
			reveal = reveal || item.LabelKey == "native.revealFile"
		}
		wantOpen := menu.Target.Kind == "file" && (runtime.GOOS != "windows" || menu.Target.ID == "readme.md")
		if open != wantOpen || !reveal {
			t.Errorf("%s has open=%v reveal=%v", menu.Target.ID, open, reveal)
		}
	}
}

func TestCreateRepositoryAccountAndDestination(t *testing.T) {
	ctx := context.Background()
	kernel, _ := nativeRepositoryFixture(t)
	owner := kernel.native
	owner.accounts = []nativeAccount{{Login: "alex", Endpoint: "https://api.github.com"}, {Login: "alex", Endpoint: "https://git.example.org/api/v3"}}
	result, err := kernel.ExecuteMenu(ctx, "new-repository")
	if err != nil {
		t.Fatal(err)
	}
	popup := result.Snapshot.CurrentPopup
	fields := popup.Fields
	picker := fields[len(fields)-1]
	if picker.ID != "account" || len(picker.Choices) != 3 || picker.Value != "" {
		t.Fatalf("missing optional account picker: %+v", picker)
	}
	parent := t.TempDir()
	create := func(name, assignment string) (KernelResult, error) {
		return kernel.ReplyPopup(ctx, KernelPopupReply{PopupID: *popup.ID, Action: "save", Values: map[string]any{"path": parent, "name": name, "account": assignment}})
	}
	if _, err := create("sub/project", picker.Choices[2].ID); err == nil {
		t.Fatal("accepted a path instead of a repository name")
	}
	if _, err := create("project", "https://api.github.com\nremoved"); err == nil {
		t.Fatal("accepted a signed-out account")
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
		t.Fatalf("invalid input created files: %v %v", entries, err)
	}
	created, err := create("project", picker.Choices[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	selected := created.Snapshot.Selected.Repository
	if selected.Path != filepath.Join(parent, "project") || selected.Account == nil || selected.Account.Endpoint != owner.accounts[1].Endpoint || selected.Account.Login != "alex" {
		t.Fatalf("wrong selection: %+v", selected)
	}
	stored, err := owner.store.Repositories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range stored {
		if repo.ID == selected.ID && repo.Account != nil && *repo.Account == *selected.Account {
			return
		}
	}
	t.Fatal("account assignment not saved")
}

func TestEnterpriseRenewalCapability(t *testing.T) {
	for _, test := range []struct {
		version string
		allowed bool
	}{{"3.22.9", false}, {"3.23.0", true}, {"3.24.1", true}, {"", false}, {"invalid", false}} {
		client := &http.Client{Transport: componentTransport(func(request *http.Request) (*http.Response, error) {
			if request.Method != http.MethodHead || request.URL.Path != "/api/v3/meta" || request.URL.User != nil {
				t.Fatalf("unexpected probe: %s %s", request.Method, request.URL.Path)
			}
			header := http.Header{}
			header.Set("X-GitHub-Enterprise-Version", test.version)
			return &http.Response{StatusCode: http.StatusOK, Header: header, Body: http.NoBody}, nil
		})}
		if got := supportsRenewableSignIn(context.Background(), client, "https://git.example.org/api/v3"); got != test.allowed {
			t.Errorf("version %q: got %v", test.version, got)
		}
	}
}

func TestOAuthFailureReturnsToRetryableSignIn(t *testing.T) {
	kernel, _ := nativeRepositoryFixture(t)
	owner := kernel.native
	owner.oauthConfig = nativeOAuthConfig{ClientID: "fixture", CallbackScheme: "x-github-desktop-auth"}
	owner.oauthPending = &nativeOAuthPending{state: "current", endpoint: "https://api.github.com", expires: time.Now().Add(time.Minute)}
	owner.state.SignIn = &KernelSignIn{Kind: "Authentication", Loading: true}
	for _, state := range []string{"other", "current"} {
		_, err := kernel.DispatchApplicationURL(context.Background(), "x-github-desktop-auth://oauth?error=unverified_user_email&error_description=Verify+your+email&state="+state)
		if err == nil {
			t.Fatal("unexpected success")
		}
		signIn := owner.state.SignIn
		if state == "other" {
			if owner.oauthPending == nil || !signIn.Loading || signIn.Error != nil {
				t.Fatal("unmatched response changed the active sign-in")
			}
		} else if owner.oauthPending != nil || signIn.Loading || signIn.Error == nil || !strings.Contains(*signIn.Error, "Verify your email") {
			t.Fatalf("not ready to retry: %+v (%v)", signIn, err)
		}
	}
}
