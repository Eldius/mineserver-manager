package minecraft

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eldius/cli-telemetry-helper/pkg/setup"
	"github.com/stretchr/testify/assert"
)

func initTest(t *testing.T) {
	t.Helper()
	assert.Nil(t, setup.InitViper(t.Context(), setup.Service{
		Name:    "my-testing-case",
		Version: "",
	}, setup.WithConfigFileLookupDirectories("../..")))
}

func TestRestoreBackupFileNotFound(t *testing.T) {
	initTest(t)

	s := NewBackupService()
	err := s.Restore(context.Background(), t.TempDir(), "/nonexistent/my-backup.zip")
	assert.ErrorIs(t, err, ErrBackupFileNotFound)
}

func TestMapBackupFiles(t *testing.T) {
	initTest(t)

	t.Run("given a folder containing some valid backup files should return the right size files map", func(t *testing.T) {
		files, err := mapBackupFiles(context.Background(), "./testdata/")
		assert.NoError(t, err)
		assert.Len(t, files, 2)
		assert.Len(t, files["mybackup_file"], 5)
		assert.Len(t, files["my_other_backup_file"], 1)

		myBkpFileOlder := files["mybackup_file"].olderFile()
		ts, _ := time.Parse(bkpTimestampFormat, "2024-12-29_00-00-01")

		assert.NotNil(t, myBkpFileOlder)

		assert.Equal(t, ts, myBkpFileOlder.Timestamp)
		assert.Equal(t, "testdata/mybackup_file_2024-12-29_00-00-01_backup.zip", myBkpFileOlder.Path)
		assert.Equal(t, "mybackup_file", myBkpFileOlder.Name)
	})
	t.Run("given a folder without valid backup files should return an empty files map", func(t *testing.T) {
		files, err := mapBackupFiles(context.Background(), "./config/")
		assert.NoError(t, err)
		assert.Empty(t, files)
	})
	t.Run("backup files carry their file size", func(t *testing.T) {
		dir := t.TempDir()
		content := []byte("some backup content")
		name := "srv_2026-11-29_23-00-00_backup.zip"
		assert.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))

		files, err := mapBackupFiles(context.Background(), dir)
		assert.NoError(t, err)
		assert.Len(t, files["srv"], 1)
		assert.Equal(t, int64(len(content)), files["srv"][0].Size)
	})
}

func TestListBackups(t *testing.T) {
	initTest(t)

	s := NewBackupService()

	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "mine_2026-11-01_10-00-00_backup.zip"), []byte("backup a"), 0o644))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "mine_2026-11-29_23-00-00_backup.zip"), []byte("backup b"), 0o644))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "other_2026-11-29_23-00-00_backup.zip"), []byte("not mine"), 0o644))

	t.Run("lists only the requested instance backups, oldest first, with sizes", func(t *testing.T) {
		backups, err := s.ListBackups(context.Background(), dir, "mine")
		assert.NoError(t, err)
		assert.Len(t, backups, 2)
		assert.Equal(t, "mine", backups[0].Name)
		assert.Equal(t, int64(len("backup a")), backups[0].Size)
		assert.True(t, backups[0].Timestamp.Before(backups[1].Timestamp))
	})

	t.Run("unknown instance returns an empty list", func(t *testing.T) {
		backups, err := s.ListBackups(context.Background(), dir, "no-such-instance")
		assert.NoError(t, err)
		assert.Empty(t, backups)
	})
}
