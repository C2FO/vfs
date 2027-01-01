// Package samefile handles copying or moving a file onto itself, which the usual copy-then-delete or
// delete-then-rename steps would turn into data loss.
package samefile

import (
	"errors"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend"
	"github.com/c2fo/vfs/v7/utils"
)

// errDiscarded marks a write to the target that is dropped because the move replaces it.
var errDiscarded = errors.New("write discarded")

// Keep completes a copy or move of f onto target when both name the same file. The file is left as it is, but the rest
// of the contract still holds: the cursor must be at 0, both handles are closed, and a missing file is an error. A write
// that target has not committed yet is discarded, because the move would have overwritten it.
func Keep(f, target vfs.File) error {
	return KeepAt(f, target, backend.ValidateCopySeekPosition(f))
}

// KeepAt is Keep for a backend that checks the cursor itself and passes the result as cursorErr.
func KeepAt(f, target vfs.File, cursorErr error) error {
	var targetErr error
	if target != f {
		utils.AbortWrite(target, errDiscarded)
		if targetErr = target.Close(); errors.Is(targetErr, errDiscarded) {
			targetErr = nil
		}
	}
	closeErr := errors.Join(targetErr, f.Close())
	if cursorErr != nil {
		return cursorErr
	}
	if closeErr != nil {
		return closeErr
	}
	// Size reports a missing file with the backend's own not-found error.
	_, err := f.Size()
	return err
}

// Check decides whether two handles with the same bucket and key name one object. T identifies an object's current
// version, such as its ETag and modification time.
type Check[T comparable] struct {
	// SameServer reports whether both handles are known to reach the same server. False means different or unknown.
	SameServer func() bool
	// Source and Target look up the object through each handle's own client.
	Source, Target func() (T, error)
	// Unavailable reports whether a lookup failed because the object is missing or may not be read.
	Unavailable func(error) bool
}

// KeepIfSame calls Keep and returns true when f and target name one object. When the servers aren't known to be the same,
// it compares the objects themselves. If either one is unavailable they are taken to be different, so a move to a target
// that can be written but not read still works. Both handles are closed when an error is returned.
func KeepIfSame[T comparable](f, target vfs.File, check Check[T]) (bool, error) {
	same := check.SameServer()
	if !same {
		var err error
		if same, err = check.sameObject(); err != nil {
			return false, errors.Join(err, target.Close(), f.Close())
		}
	}
	if !same {
		return false, nil
	}
	return true, Keep(f, target)
}

func (c Check[T]) sameObject() (bool, error) {
	var found [2]T
	for i, lookup := range []func() (T, error){c.Target, c.Source} {
		id, err := lookup()
		if err != nil {
			if c.Unavailable(err) {
				return false, nil
			}
			return false, err
		}
		found[i] = id
	}
	return found[0] == found[1], nil
}
