// Package samefile handles copying or moving a file onto itself, which the usual copy-then-delete or
// delete-then-rename steps would turn into data loss.
package samefile

import (
	"errors"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend"
)

// Keep completes a copy or move of f onto target when both name the same file. The file is left as it is, but the rest
// of the contract still holds: the cursor must be at 0, both handles are closed, and a missing file is an error.
func Keep(f, target vfs.File) error {
	seekErr := backend.ValidateCopySeekPosition(f)
	closeErr := errors.Join(target.Close(), f.Close())
	if seekErr != nil {
		return seekErr
	}
	if closeErr != nil {
		return closeErr
	}
	// Size reports a missing file with the backend's own not-found error.
	_, err := f.Size()
	return err
}
