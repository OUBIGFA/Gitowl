package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInteractiveRebaseUsesVerifiedPlanAndRejectsExec(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	var commits []string
	for _, text := range []string{"one\n", "one\ntwo\n", "one\ntwo\nthree\n"} {
		if err := os.WriteFile(filepath.Join(r.Path, "file"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		sha, err := r.Commit(ctx, []string{"file"}, strings.TrimSpace(text), false, false)
		if err != nil {
			t.Fatal(err)
		}
		commits = append(commits, sha)
	}
	plan, err := r.PrepareRebase(ctx, commits[1])
	if err != nil {
		t.Fatal(err)
	}
	if err = r.ApplyRebase(ctx, plan, "exec echo bad\n"+plan.Todo); err == nil {
		t.Fatal("accepted arbitrary execution")
	}
	todo := "pick " + commits[1] + "\nfixup " + commits[2] + "\n"
	if err = r.ApplyRebase(ctx, plan, todo); err != nil {
		t.Fatal(err)
	}
	data, err := r.Run(ctx, nil, "rev-list", "--count", "HEAD")
	if err != nil || strings.TrimSpace(string(data)) != "2" {
		t.Fatalf("count=%s err=%v", data, err)
	}
	text, _ := os.ReadFile(filepath.Join(r.Path, "file"))
	if string(text) != "one\ntwo\nthree\n" {
		t.Fatal("rebase lost file content")
	}
}
