package gitcli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type ShelfEntry struct {
	ID, Name, Base, Branch, WorkingSHA256, IndexSHA256 string
	Created                                            int64
	Paths                                              []string
}

func (r *Repository) shelfDirectory(id string) (string, error) {
	if !strings.HasPrefix(id, "shelf-") || filepath.Base(id) != id || !filepath.IsLocal(id) {
		return "", errors.New("invalid shelf identity")
	}
	return filepath.Join(r.CommonDir, "gitowl-shelf", id), nil
}

// Shelf is independent of refs/stash. Save Git's binary-capable patches for
// both the working tree and the index, so partially staged files retain both
// versions when restored, rather than becoming a single text approximation.
func (r *Repository) SaveShelf(ctx context.Context, name string, paths []string) (ShelfEntry, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	status, err := r.StatusWithContent(ctx)
	if err != nil {
		return ShelfEntry{}, err
	}
	if status.Operation != "" {
		return ShelfEntry{}, errors.New("finish the current operation before shelving")
	}
	entry := ShelfEntry{ID: "shelf-" + rand.Text(), Name: name, Base: status.Head, Branch: status.Branch, Created: time.Now().Unix()}
	var working, index strings.Builder
	base := status.Head
	if base == "" {
		empty, err := r.Run(ctx, strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return entry, err
		}
		base = strings.TrimSpace(string(empty))
	}
	for _, file := range status.Files {
		if len(paths) > 0 && !slices.Contains(paths, file.Path) {
			continue
		}
		if file.Conflict || strings.HasPrefix(file.Submodule, "S") {
			return entry, errors.New("resolve conflicts and submodule changes before shelving")
		}
		// Stored patches are machine input; user-facing color configuration must
		// not inject escape codes that make a successfully saved shelf unusable.
		args := []string{"diff", "--no-color", "--binary", "--full-index", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "-M", base, "--", file.Path}
		if file.OldPath != "" {
			args = append(args, file.OldPath)
		}
		var patch []byte
		if file.Index == "?" {
			patch, err = r.Run(ctx, nil, "diff", "--no-index", "--no-color", "--no-ext-diff", "--no-textconv", "--binary", "--full-index", "--src-prefix=a/", "--dst-prefix=b/", "--", "/dev/null", file.Path)
			var command *CommandError
			if errors.As(err, &command) && command.ExitCode == 1 {
				err = nil
			}
		} else {
			patch, err = r.Run(ctx, nil, args...)
		}
		if err != nil {
			return entry, err
		}
		working.Write(patch)
		if file.Index != "?" {
			stagedArgs := append([]string{"diff", "--cached"}, args[1:]...)
			staged, err := r.Run(ctx, nil, stagedArgs...)
			if err != nil {
				return entry, err
			}
			index.Write(staged)
		}
		entry.Paths = append(entry.Paths, file.Path)
	}
	if len(entry.Paths) == 0 {
		return entry, errors.New("select changed files to shelve")
	}
	latest, err := r.StatusWithContent(ctx)
	if err != nil {
		return entry, err
	}
	if latest.Fingerprint != status.Fingerprint {
		return entry, errors.New("files changed while preparing the shelf")
	}
	dir, err := r.shelfDirectory(entry.ID)
	if err != nil {
		return entry, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return entry, err
	}
	if err = os.WriteFile(filepath.Join(dir, "working.patch"), []byte(working.String()), 0600); err != nil {
		return entry, err
	}
	if err = os.WriteFile(filepath.Join(dir, "index.patch"), []byte(index.String()), 0600); err != nil {
		return entry, err
	}
	entry.WorkingSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(working.String())))
	entry.IndexSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(index.String())))
	data, err := json.Marshal(entry)
	if err != nil {
		return entry, err
	}
	err = os.WriteFile(filepath.Join(dir, "entry.json"), data, 0600)
	return entry, err
}

func (r *Repository) Shelves() ([]ShelfEntry, error) {
	dirs, err := os.ReadDir(filepath.Join(r.CommonDir, "gitowl-shelf"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []ShelfEntry
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		entry, _, _, err := r.ReadShelf(dir.Name())
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b ShelfEntry) int {
		if a.Created > b.Created {
			return -1
		}
		if a.Created < b.Created {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return entries, nil
}
func (r *Repository) ReadShelf(id string) (ShelfEntry, []byte, []byte, error) {
	var entry ShelfEntry
	dir, err := r.shelfDirectory(id)
	if err != nil {
		return entry, nil, nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return entry, nil, nil, err
	}
	defer root.Close()
	meta, err := root.ReadFile("entry.json")
	if err != nil {
		return entry, nil, nil, err
	}
	if err = json.Unmarshal(meta, &entry); err != nil {
		return entry, nil, nil, err
	}
	if entry.ID != id {
		return entry, nil, nil, errors.New("shelf identity changed")
	}
	working, err := root.ReadFile("working.patch")
	if err != nil {
		return entry, nil, nil, err
	}
	index, err := root.ReadFile("index.patch")
	if err != nil {
		return entry, nil, nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(working)) != entry.WorkingSHA256 || fmt.Sprintf("%x", sha256.Sum256(index)) != entry.IndexSHA256 {
		return entry, nil, nil, errors.New("shelf contents failed verification")
	}
	return entry, working, index, nil
}

func (r *Repository) ApplyShelf(ctx context.Context, id string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, working, index, err := r.ReadShelf(id)
	if err != nil {
		return err
	}
	status, err := r.StatusWithContent(ctx)
	if err != nil {
		return err
	}
	if status.Operation != "" {
		return errors.New("finish the current operation before restoring a shelf")
	}
	apply := func(patch []byte, cached, check bool) error {
		if len(patch) == 0 {
			return nil
		}
		args := []string{"apply", "--whitespace=nowarn"}
		if cached {
			args = append(args, "--cached")
		}
		if check {
			args = append(args, "--check")
		}
		_, err := r.Run(ctx, strings.NewReader(string(patch)), append(args, "-")...)
		return err
	}
	if err = apply(working, false, true); err != nil {
		return err
	}
	if err = apply(index, true, true); err != nil {
		return err
	}
	latest, err := r.StatusWithContent(ctx)
	if err != nil {
		return err
	}
	if latest.Fingerprint != status.Fingerprint {
		return errors.New("files changed before applying the shelf")
	}
	if err = apply(working, false, false); err != nil {
		return err
	}
	if err = apply(index, true, false); err != nil {
		return fmt.Errorf("working changes restored but staging failed; shelf retained: %w", err)
	}
	return nil
}

func (r *Repository) ShelfPath(id string) (string, error) {
	_, _, _, err := r.ReadShelf(id)
	if err != nil {
		return "", err
	}
	return r.shelfDirectory(id)
}
