package backend

import (
	"context"
	"errors"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

type KernelConflictFile = gitcli.ConflictFile

func (k *Kernel) ReadConflict(ctx context.Context, repository KernelRepositoryReference, path string) (KernelResult, error) {
	return k.command(ctx, map[string]any{"name": "conflict.read", "repository": repository, "text": path})
}
func (k *Kernel) SaveConflict(ctx context.Context, repository KernelRepositoryReference, file KernelConflictFile, resolved []byte) (KernelResult, error) {
	return k.command(ctx, map[string]any{"name": "conflict.save", "repository": repository, "conflict": file, "resolved": resolved})
}
func (n *NativeOwner) conflictCommand(ctx context.Context, c nativeCommand) (KernelResult, error) {
	if n.current == nil {
		return KernelResult{}, errors.New("no repository selected")
	}
	if c.Name == "conflict.read" {
		n.summaryWorkers.Add(1)
		defer n.summaryWorkers.Done()
		repository := n.current
		n.mu.Unlock()
		file, err := repository.ReadConflict(ctx, c.Text)
		n.mu.Lock()
		if n.current != repository {
			return KernelResult{Snapshot: n.snapshot()}, context.Canceled
		}
		return KernelResult{Snapshot: n.snapshot(), ConflictFile: &file}, err
	}
	if c.Conflict == nil {
		return KernelResult{}, errors.New("conflict snapshot is required")
	}
	err := n.current.MarkConflictResolved(ctx, c.Conflict.Path, c.Conflict.Identity, c.Conflict.Working, c.Resolved)
	_, refreshErr := n.refresh(ctx, true)
	n.publish()
	return KernelResult{Snapshot: n.snapshot()}, errors.Join(err, refreshErr)
}
