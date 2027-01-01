package testsuite

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/c2fo/vfs/v7/backend/mem"
)

func TestSameFile(t *testing.T) {
	loc, err := mem.NewFileSystem().NewLocation("", "/same-file/")
	require.NoError(t, err)
	runSameFileTests(t, loc)
}
