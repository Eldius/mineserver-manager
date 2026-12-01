package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupInstanceWithBackups creates an instance inside the sandbox home
// with two fake backup files (contents of different sizes) and returns
// the handler, the owning user and the instance.
func setupInstanceWithBackups(t *testing.T) (*instanceHandler, *model.User, *model.Instance) {
	t.Helper()
	h, repo := newTestHandler(t)
	owner := newTestUser(t, "jane", model.RoleCustomer)
	repo.users[owner.ID] = owner

	dir := filepath.Join(h.sb.InstancesDir(), "my-server")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	inst := &model.Instance{ID: "1", Name: "my-server", Path: dir, Owner: "jane"}
	repo.instances[inst.ID] = inst

	files := map[string]string{
		"my-server_2026-11-01_10-00-00_backup.zip":    "old backup content",
		"my-server_2026-11-29_23-00-00_backup.zip":    "newer backup content, bigger",
		"other-server_2026-11-29_23-00-00_backup.zip": "not mine",
	}
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(h.sb.BackupsDir(), name), []byte(content), 0o644))
	}
	return h, owner, inst
}

func TestListBackups(t *testing.T) {
	h, owner, inst := setupInstanceWithBackups(t)

	t.Run("owner lists backups newest first with sizes", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/backups", nil), owner)
		req.SetPathValue("id", inst.ID)
		h.listBackups(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := rec.Body.String()
		assert.Contains(t, body, "my-server_2026-11-29_23-00-00_backup.zip")
		assert.Contains(t, body, "my-server_2026-11-01_10-00-00_backup.zip")
		assert.NotContains(t, body, "other-server")
		assert.Contains(t, body, fmt.Sprintf(`"size":%d`, len("newer backup content, bigger")))
		// newest first
		assert.Less(t,
			strings.Index(body, "2026-11-29"),
			strings.Index(body, "2026-11-01"),
		)
	})

	t.Run("customer cannot list other people's backups", func(t *testing.T) {
		intruder := newTestUser(t, "john", model.RoleCustomer)
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/backups", nil), intruder)
		req.SetPathValue("id", inst.ID)
		h.listBackups(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("admin can list any instance backups", func(t *testing.T) {
		admin := newTestUser(t, "root", model.RoleAdmin)
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/backups", nil), admin)
		req.SetPathValue("id", inst.ID)
		h.listBackups(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
	})
}

func TestDownloadBackup(t *testing.T) {
	h, owner, inst := setupInstanceWithBackups(t)

	download := func(user *model.User, file string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/backups/"+file+"/download", nil), user)
		req.SetPathValue("id", inst.ID)
		req.SetPathValue("file", file)
		h.downloadBackup(rec, req)
		return rec
	}

	t.Run("serves the file as attachment", func(t *testing.T) {
		rec := download(owner, "my-server_2026-11-01_10-00-00_backup.zip")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "old backup content", rec.Body.String())
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "attachment")
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "my-server_2026-11-01_10-00-00_backup.zip")
	})

	t.Run("rejects traversal attempts", func(t *testing.T) {
		for _, file := range []string{
			".._2026-11-01_10-00-00_backup.zip",
			"my-server_2026-11-01_10-00-00_backup.zip%00",
			"..%2F..%2Fsecret.zip",
		} {
			rec := download(owner, file)
			assert.Equal(t, http.StatusNotFound, rec.Code, file)
		}
	})

	t.Run("rejects backups of other instances", func(t *testing.T) {
		rec := download(owner, "other-server_2026-11-29_23-00-00_backup.zip")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("rejects unknown backup", func(t *testing.T) {
		rec := download(owner, "my-server_2020-01-01_00-00-00_backup.zip")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("customer cannot download other people's backups", func(t *testing.T) {
		intruder := newTestUser(t, "john", model.RoleCustomer)
		rec := download(intruder, "my-server_2026-11-01_10-00-00_backup.zip")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestBackupFilePattern(t *testing.T) {
	re := backupFilePattern("my-server")
	assert.True(t, re.MatchString("my-server_2026-11-01_10-00-00_backup.zip"))
	assert.False(t, re.MatchString("my-server2_2026-11-01_10-00-00_backup.zip"))
	assert.False(t, re.MatchString("my-server_2026-11-01_10-00-00_backup.zip.bak"))
	assert.False(t, re.MatchString("../my-server_2026-11-01_10-00-00_backup.zip"))
}
