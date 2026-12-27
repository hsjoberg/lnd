package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpeedloaderService(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "speedloader.log")
	log, err := NewLogger(logPath)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, log.Close()) })

	// A failed open must not leave a service for the next caller.
	blocker := filepath.Join(dir, "data")
	require.NoError(t, os.WriteFile(blocker, nil, 0600))
	_, err = acquireService(dir, log)
	require.Error(t, err)
	require.NoError(t, os.Remove(blocker))

	first, err := acquireService(dir, log)
	require.NoError(t, err)

	// Keep one reference while other syncs acquire and release theirs.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			shared, err := acquireService(dir, log)
			if !assert.NoError(t, err) {
				return
			}
			assert.Same(t, first, shared)
			assert.NoError(t, shared.release())
		})
	}
	wg.Wait()

	other, err := acquireService(t.TempDir(), log)
	require.NoError(t, err)
	require.NotSame(t, first.db, other.db)
	require.NoError(t, other.release())

	tx, err := first.db.BeginReadTx()
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	require.NoError(t, first.release())
	_, err = first.db.BeginReadTx()
	require.Error(t, err)

	// A later sync must be able to reopen the same Bolt file.
	reopened, err := acquireService(dir, log)
	require.NoError(t, err)
	require.NotSame(t, first, reopened)
	require.Error(t, first.release())
	require.NoError(t, reopened.release())
}
