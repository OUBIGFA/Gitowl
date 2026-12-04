package gitcli

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type ConflictVersion struct {
	OID, Mode string
	Content   []byte
	Exists    bool
}
type ConflictFile struct {
	Path, Identity, Operation string
	Base, Ours, Theirs        ConflictVersion
	Working                   []byte
	WorkingExists             bool
}

// Git index stages are the authority: 1 is the common base, 2 the checked-out
// side, and 3 the incoming side (the latter two have rebase-specific meaning).
func (r *Repository) ReadConflict(ctx context.Context, path string) (ConflictFile, error) {
	result := ConflictFile{Path: path}
	if !filepath.IsLocal(path) || strings.ContainsRune(path, 0) {
		return result, errors.New("invalid conflict path")
	}
	root, err := os.OpenRoot(r.Path)
	if err != nil {
		return result, err
	}
	defer root.Close()
	prefix := ""
	for _, part := range strings.Split(filepath.Clean(path), string(os.PathSeparator)) {
		if strings.EqualFold(part, ".git") {
			return result, errors.New("invalid conflict path")
		}
		prefix = filepath.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if err != nil && !os.IsNotExist(err) {
			return result, err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return result, errors.New("resolve symbolic links with an external Git tool")
		}
	}
	data, err := r.Run(ctx, nil, "ls-files", "--unmerged", "-z", "--", path)
	if err != nil {
		return result, err
	}
	if len(data) == 0 {
		return result, errors.New("file is no longer conflicted")
	}
	for _, record := range strings.Split(string(data), "\x00") {
		if record == "" {
			continue
		}
		header, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || name != filepath.ToSlash(path) {
			return result, errors.New("invalid conflict index entry")
		}
		stage, err := strconv.Atoi(fields[2])
		if err != nil || stage < 1 || stage > 3 {
			return result, errors.New("invalid conflict stage")
		}
		if fields[0] != "100644" && fields[0] != "100755" {
			return result, errors.New("resolve submodule or symbolic-link conflicts with an external Git tool")
		}
		content, err := r.Blob(ctx, "", fmt.Sprintf("%d:%s", stage, path), 8<<20)
		if err != nil {
			return result, err
		}
		version := ConflictVersion{fields[1], fields[0], content, true}
		switch stage {
		case 1:
			result.Base = version
		case 2:
			result.Ours = version
		case 3:
			result.Theirs = version
		}
	}
	if info, err := root.Stat(path); err == nil {
		if !info.Mode().IsRegular() || info.Size() > 8<<20 {
			return result, ErrOutputLimit
		}
		result.Working, err = root.ReadFile(path)
		if err != nil {
			return result, err
		}
		result.WorkingExists = true
	} else if !os.IsNotExist(err) {
		return result, err
	}
	status, err := r.Status(ctx)
	if err != nil {
		return result, err
	}
	result.Operation = status.Operation
	hash := sha256.New()
	hash.Write(data)
	hash.Write(result.Working)
	fmt.Fprintf(hash, "\x00%t\x00%s\x00%s\x00%s", result.WorkingExists, status.Head, status.Branch, status.Operation)
	result.Identity = fmt.Sprintf("%x", hash.Sum(nil))
	return result, nil
}

// Save only after rechecking all three index objects and the original working
// bytes. Rooted atomic replacement keeps the save inside the worktree; only
// after it succeeds does Git stage the exact result.
func (r *Repository) MarkConflictResolved(ctx context.Context, path, identity string, original, resolved []byte) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	current, err := r.ReadConflict(ctx, path)
	if err != nil {
		return err
	}
	if current.Identity != identity {
		return errors.New("conflict changed; reopen it before saving")
	}
	if !bytes.Equal(current.Working, original) {
		return errors.New("working file changed")
	}
	for _, line := range strings.Split(string(resolved), "\n") {
		// Git uses CRLF in Windows worktrees and can emit the common-base
		// section in diff3/zdiff3 mode; neither may survive a resolved save.
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "<<<<<<< ") || line == "=======" || strings.HasPrefix(line, ">>>>>>> ") || strings.HasPrefix(line, "||||||| ") {
			return errors.New("resolve all conflict markers before saving")
		}
	}
	root, err := os.OpenRoot(r.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	mode := os.FileMode(0600)
	if info, err := root.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := filepath.Join(filepath.Dir(path), ".gitowl-merge-"+rand.Text())
	file, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	if err = file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	_, writeErr := file.Write(resolved)
	err = errors.Join(writeErr, file.Sync(), file.Close())
	if err != nil {
		return err
	}
	latest, err := r.ReadConflict(ctx, path)
	if err != nil {
		return err
	}
	if latest.Identity != identity {
		return errors.New("conflict changed while saving; your result remains open")
	}
	if err = root.Rename(tmp, path); err != nil {
		return err
	}
	_, err = r.Run(context.WithoutCancel(ctx), nil, "add", "--", path)
	return err
}
