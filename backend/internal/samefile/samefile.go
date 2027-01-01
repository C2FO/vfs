// Package samefile handles copying or moving a file onto itself, which the usual copy-then-delete or
// delete-then-rename steps would turn into data loss.
package samefile

import (
	"errors"
	"reflect"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend"
	"github.com/c2fo/vfs/v7/utils"
)

var (
	// errDiscarded marks a write to the target that is dropped because the move replaces it.
	errDiscarded = errors.New("write discarded")

	errUnidentified = errors.New("cannot tell whether the source and target are the same file")
)

// Keep completes a copy or move of f onto target when both name the same file. The file is left as it is, but the rest
// of the contract still holds: the cursor must be at 0, both handles are closed, and a missing file is an error. A write
// that target has not committed yet is discarded, because the move would have overwritten it.
func Keep(f, target vfs.File) error {
	return KeepAt(f, target, backend.ValidateCopySeekPosition(f))
}

// KeepAt is Keep for a backend that checks the cursor itself and passes the result as cursorErr.
func KeepAt(f, target vfs.File, cursorErr error) error {
	closeErr := closeBoth(f, target)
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

// closeBoth closes both handles, discarding a write that target has not committed yet.
func closeBoth(f, target vfs.File) error {
	var targetErr error
	if target != f {
		utils.AbortWrite(target, errDiscarded)
		targetErr = withoutDiscarded(target.Close())
	}
	return errors.Join(targetErr, f.Close())
}

// withoutDiscarded removes errDiscarded from err, keeping any other error it was joined with.
func withoutDiscarded(err error) error {
	if !errors.Is(err, errDiscarded) {
		return err
	}
	switch e := err.(type) { //nolint:errorlint // this walks the error tree itself
	case interface{ Unwrap() []error }:
		var kept []error
		for _, inner := range e.Unwrap() {
			kept = append(kept, withoutDiscarded(inner))
		}
		return errors.Join(kept...)
	case interface{ Unwrap() error }:
		return withoutDiscarded(e.Unwrap())
	}
	return nil
}

// Server says how the servers behind two handles relate.
type Server int

const (
	// Unknown means that the handles may or may not reach one server, for example through two host names.
	Unknown Server = iota
	// Same means that both handles are known to reach one server.
	Same
	// Different means that the handles are known to reach two servers.
	Different
)

// Check decides whether two handles with the same bucket and key name one object. T identifies an object's current
// version, such as its ETag and modification time.
type Check[T comparable] struct {
	// Server compares the servers behind the handles.
	Server func() Server
	// Source and Target look up the object through each handle's own client.
	Source, Target func() (T, error)
	// Unavailable reports whether a lookup failed because the object is missing or may not be read.
	Unavailable func(error) bool
	// Identifies reports whether a T holds enough to prove that two equal ones are one object. Nil means always.
	Identifies func(T) bool
}

// Move copies f to target and deletes f, unless both name one object, which is kept. It returns true once target holds the
// contents, even if deleting f then failed. A nil check means that the names already differ.
//
// When the servers aren't known to be the same or different, the objects are compared. An unavailable target counts as
// different, so that a target that can be written but not read still works, but f is then only deleted if the copy did not
// replace it. That relies on the version changing, which S3 reports to the second.
func Move[T comparable](f, target vfs.File, check *Check[T]) (bool, error) {
	server := Different
	if check != nil {
		server = check.Server()
	}

	var before *T
	switch server {
	case Same:
		err := Keep(f, target)
		return err == nil, err
	case Unknown:
		same, source, err := check.sameObject(f)
		if err != nil {
			return false, errors.Join(err, closeBoth(f, target))
		}
		if same {
			err := Keep(f, target)
			return err == nil, err
		}
		before = source
	case Different:
	}

	if err := f.CopyToFile(target); err != nil {
		return false, err
	}
	if before != nil {
		after, err := check.Source()
		if err != nil {
			return true, err
		}
		if after != *before {
			return true, nil // the copy replaced f, so deleting f would delete the result
		}
	}
	return true, f.Delete()
}

// sameObject compares the objects behind both handles. It also returns the source's version, or nil if it is unavailable.
func (c *Check[T]) sameObject(f vfs.File) (bool, *T, error) {
	// A source that was written but not committed would look missing, so commit it first.
	if err := backend.ValidateCopySeekPosition(f); err != nil {
		return false, nil, err
	}
	if err := f.Close(); err != nil {
		return false, nil, err
	}

	source, err := c.lookup(c.Source)
	if err != nil || source == nil {
		return false, nil, err
	}
	target, err := c.lookup(c.Target)
	if err != nil || target == nil {
		return false, source, err
	}
	if *source != *target {
		return false, source, nil
	}
	if c.Identifies != nil && !c.Identifies(*source) {
		return false, nil, errUnidentified
	}
	return true, source, nil
}

func (c *Check[T]) lookup(get func() (T, error)) (*T, error) {
	id, err := get()
	if err != nil {
		if c.Unavailable(err) {
			return nil, nil //nolint:nilnil // nil means unavailable
		}
		return nil, err
	}
	return &id, nil
}

// SameClient reports whether two file systems share one client, and so one server.
func SameClient(a, b any) bool {
	return a != nil && b != nil && reflect.ValueOf(a).Comparable() && reflect.ValueOf(b).Comparable() && a == b
}
