package web

import (
	"encoding/json"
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

// setupPropertiesInstance registers an instance rooted inside the test
// sandbox, optionally with a server.properties file.
func setupPropertiesInstance(t *testing.T, h *instanceHandler, repo *fakeRepo, props string) (string, *model.User) {
	t.Helper()
	admin := newTestUser(t, "root", model.RoleAdmin)
	dir := filepath.Join(h.sb.InstancesDir(), "props")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	if props != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "server.properties"), []byte(props), 0o644))
	}
	repo.instances["1"] = &model.Instance{ID: "1", Name: "props", Path: dir, Owner: "root"}
	return dir, admin
}

func TestGetProperties(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupPropertiesInstance(t, h, repo, "motd=hello\n")

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/properties", nil), admin)
	req.SetPathValue("id", "1")
	h.getProperties(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "motd=hello\n", body["content"])
}

func TestGetPropertiesMissingFile(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupPropertiesInstance(t, h, repo, "")

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/properties", nil), admin)
	req.SetPathValue("id", "1")
	h.getProperties(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestGetPropertiesOutsideHome(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)
	repo.instances["1"] = &model.Instance{ID: "1", Name: "elsewhere", Path: t.TempDir(), Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/properties", nil), admin)
	req.SetPathValue("id", "1")
	h.getProperties(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestGetPropertiesOtherCustomersInstance(t *testing.T) {
	h, repo := newTestHandler(t)
	jane := newTestUser(t, "jane", model.RoleCustomer)
	setupPropertiesInstance(t, h, repo, "motd=secret\n") // owned by root

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodGet, "/api/instances/1/properties", nil), jane)
	req.SetPathValue("id", "1")
	h.getProperties(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestUpdateProperties(t *testing.T) {
	h, repo := newTestHandler(t)
	dir, admin := setupPropertiesInstance(t, h, repo, "motd=old\n")

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPut, "/api/instances/1/properties",
		strings.NewReader(`{"content":"motd=new\nview-distance=8\n"}`)), admin)
	req.SetPathValue("id", "1")
	h.updateProperties(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	data, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	require.NoError(t, err)
	assert.Equal(t, "motd=new\nview-distance=8\n", string(data))

	// the atomic write must not leave temp files behind
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), ".server.properties-")
	}
}

func TestUpdatePropertiesInvalidBody(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupPropertiesInstance(t, h, repo, "motd=old\n")

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPut, "/api/instances/1/properties",
		strings.NewReader(`{`)), admin)
	req.SetPathValue("id", "1")
	h.updateProperties(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
