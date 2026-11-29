package gitcli

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
)

// Used only by explicit byte-accurate guards. Check cancellation between chunks
// so a large asset cannot keep a cancelled generation/confirmation alive.
func fileDigest(ctx context.Context, path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		count, err := file.Read(buffer)
		hash.Write(buffer[:count])
		if errors.Is(err, io.EOF) {
			return hash.Sum(nil), nil
		}
		if err != nil {
			return nil, err
		}
	}
}
