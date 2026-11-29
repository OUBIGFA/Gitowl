package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Editors/downloaders can deny content reads while writing. Listing untracked
// files must still work: Git status itself does not need those file contents.
func TestStatusListsUntrackedFileWhileWriterDeniesRead(t *testing.T) {
	_, r := fixture(t)
	path := filepath.Join(r.Path, "writing.bin")
	if err := os.WriteFile(path, []byte("in progress"), 0600); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(handle)
	if _, err := r.Run(context.Background(), nil, "status", "--porcelain=v2", "-z", "--untracked-files=all"); err != nil {
		t.Fatal(err)
	}
	state, err := r.Status(context.Background())
	if err != nil {
		t.Fatalf("listing changes tried to read a writer-owned file: %v", err)
	}
	if len(state.Files) != 1 || state.Files[0].Path != "writing.bin" {
		t.Fatalf("missing untracked file: %+v", state.Files)
	}
}
