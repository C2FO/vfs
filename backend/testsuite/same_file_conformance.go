package testsuite

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/utils"
)

// runSameFileTests checks that copying or moving a file onto itself never loses it, and that a move whose source is
// missing leaves an existing target alone.
func runSameFileTests(t *testing.T, loc vfs.Location) {
	t.Helper()

	// larger than the copy buffer, so a backend that streams a file onto itself is caught truncating it
	contents := bytes.Repeat([]byte("0123456789abcdef"), utils.TouchCopyMinBufferSize/8)

	write := func(t *testing.T, name string) vfs.File {
		t.Helper()
		file, err := loc.NewFile(name)
		require.NoError(t, err)
		_, err = file.Write(contents)
		require.NoError(t, err)
		require.NoError(t, file.Close())
		t.Cleanup(func() {
			if exists, err := file.Exists(); err == nil && exists {
				assert.NoError(t, file.Delete())
			}
		})
		return file
	}

	requireKept := func(t *testing.T, name string) {
		t.Helper()
		file, err := loc.NewFile(name)
		require.NoError(t, err)
		exists, err := file.Exists()
		require.NoError(t, err)
		require.True(t, exists, "the file should still exist")
		got, err := io.ReadAll(file)
		require.NoError(t, err)
		require.NoError(t, file.Close())
		require.Len(t, got, len(contents), "the file should keep its size")
		require.True(t, bytes.Equal(contents, got), "the file should keep its contents")
	}

	// A service may refuse to copy a file onto itself, so an error is allowed as long as the file is unharmed.
	t.Run("CopyToFile onto itself", func(t *testing.T) {
		const name = "copyToSelf.txt"
		src := write(t, name)
		target, err := loc.NewFile(name)
		require.NoError(t, err)
		if err := src.CopyToFile(target); err != nil {
			t.Logf("copying a file onto itself was refused: %v", err)
		}
		requireKept(t, name)
	})

	t.Run("CopyToLocation onto itself", func(t *testing.T) {
		const name = "copyToSelfLocation.txt"
		src := write(t, name)
		if _, err := src.CopyToLocation(loc); err != nil {
			t.Logf("copying a file onto itself was refused: %v", err)
		}
		requireKept(t, name)
	})

	t.Run("MoveToFile onto itself", func(t *testing.T) {
		const name = "moveToSelf.txt"
		src := write(t, name)
		target, err := loc.NewFile(name)
		require.NoError(t, err)
		require.NoError(t, src.MoveToFile(target))
		requireKept(t, name)
	})

	// Reading first can leave a backend with local state that rules out its native move.
	t.Run("MoveToFile onto itself after reading", func(t *testing.T) {
		const name = "moveToSelfAfterRead.txt"
		src := write(t, name)
		_, err := io.ReadAll(src)
		require.NoError(t, err)
		_, err = src.Seek(0, io.SeekStart)
		require.NoError(t, err)
		target, err := loc.NewFile(name)
		require.NoError(t, err)
		require.NoError(t, src.MoveToFile(target))
		requireKept(t, name)
	})

	t.Run("MoveToLocation onto itself", func(t *testing.T) {
		const name = "moveToSelfLocation.txt"
		src := write(t, name)
		moved, err := src.MoveToLocation(loc)
		require.NoError(t, err)
		require.Equal(t, src.URI(), moved.URI())
		requireKept(t, name)
	})

	t.Run("MoveToFile of a missing file onto itself", func(t *testing.T) {
		src, err := loc.NewFile("missingSelf.txt")
		require.NoError(t, err)
		target, err := loc.NewFile("missingSelf.txt")
		require.NoError(t, err)
		err = src.MoveToFile(target)
		require.Error(t, err)
		require.True(t, errors.Is(err, vfs.ErrNotExist) || errors.Is(err, fs.ErrNotExist), "should match ErrNotExist: %v", err)
		exists, err := target.Exists()
		require.NoError(t, err)
		require.False(t, exists, "a failed move should not create the file")
	})

	t.Run("MoveToFile of a missing file onto an existing one", func(t *testing.T) {
		const name = "moveTarget.txt"
		target := write(t, name)
		src, err := loc.NewFile("missingSource.txt")
		require.NoError(t, err)
		require.Error(t, src.MoveToFile(target))
		requireKept(t, name)
	})
}
