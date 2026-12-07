package gitcli

import (
	"context"
	"testing"
)

func TestMetadataFingerprintTracksReftableRefs(t *testing.T) {
	_, r := fixture(t)
	ctx := context.Background()
	if _, err := r.Run(ctx, nil, "refs", "migrate", "--ref-format=reftable"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, nil, "commit", "--allow-empty", "-m", "base"); err != nil {
		t.Fatal(err)
	}
	before, err := r.MetadataFingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, nil, "branch", "new-branch"); err != nil {
		t.Fatal(err)
	}
	after, err := r.MetadataFingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("reftable branch change did not invalidate cached refs")
	}
}
