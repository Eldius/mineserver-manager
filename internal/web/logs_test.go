package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupLogInstance registers an instance rooted inside the test sandbox,
// optionally with a server.log file holding content.
func setupLogInstance(t *testing.T, h *instanceHandler, repo *fakeRepo, content string) (string, *model.User) {
	t.Helper()
	admin := newTestUser(t, "root", model.RoleAdmin)
	dir := filepath.Join(h.sb.InstancesDir(), "logged")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	if content != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "server.log"), []byte(content), 0o644))
	}
	repo.instances["1"] = &model.Instance{ID: "1", Name: "logged", Path: dir, Owner: "root"}
	return dir, admin
}

func getLogsRequest(t *testing.T, h *instanceHandler, u *model.User, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodGet, target, nil), u)
	req.SetPathValue("id", "1")
	h.getLogs(rec, req)
	return rec
}

func TestGetLogsMissingFile(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "")

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs")

	assert.Equal(t, http.StatusOK, rec.Code)
	var body logResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, int64(0), body.Offset)
	assert.Empty(t, body.Lines)
}

func TestGetLogsTail(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "line1\nline2\nline3\n")

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs")

	assert.Equal(t, http.StatusOK, rec.Code)
	var body logResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, []string{"line1", "line2", "line3"}, body.Lines)
	assert.Equal(t, int64(len("line1\nline2\nline3\n")), body.Offset)
}

func TestGetLogsTailLimitedLines(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "line1\nline2\nline3\n")

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs?lines=2")

	assert.Equal(t, http.StatusOK, rec.Code)
	var body logResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, []string{"line2", "line3"}, body.Lines)
}

func TestGetLogsInvalidLines(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "line1\n")

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs?lines=nope")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = getLogsRequest(t, h, admin, "/api/instances/1/logs?lines=-1")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGetLogsIncremental(t *testing.T) {
	h, repo := newTestHandler(t)
	dir, admin := setupLogInstance(t, h, repo, "a\nb\n")
	offset := int64(len("a\nb\n"))

	require.NoError(t, appendLog(dir, "c\n"))

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs?offset=4")

	assert.Equal(t, http.StatusOK, rec.Code)
	var body logResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, []string{"c"}, body.Lines)
	assert.Equal(t, offset+2, body.Offset)
}

func TestGetLogsIncrementalAtEOF(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "a\nb\n")

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs?offset=4")

	assert.Equal(t, http.StatusOK, rec.Code)
	var body logResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Empty(t, body.Lines)
	assert.Equal(t, int64(4), body.Offset)
}

func TestGetLogsRotatedFallsBackToTail(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "fresh\n")

	// offset past the end of the (rotated) log: the answer must be a
	// fresh tail with the real size, so clients detect the rotation.
	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs?offset=1000")

	assert.Equal(t, http.StatusOK, rec.Code)
	var body logResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, []string{"fresh"}, body.Lines)
	assert.Equal(t, int64(len("fresh\n")), body.Offset)
}

func TestGetLogsInvalidOffset(t *testing.T) {
	h, repo := newTestHandler(t)
	_, admin := setupLogInstance(t, h, repo, "a\n")

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs?offset=nope")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = getLogsRequest(t, h, admin, "/api/instances/1/logs?offset=-5")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGetLogsOutsideHome(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)
	repo.instances["1"] = &model.Instance{ID: "1", Name: "elsewhere", Path: t.TempDir(), Owner: "root"}

	rec := getLogsRequest(t, h, admin, "/api/instances/1/logs")

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

// appendLog appends content to the instance's server.log.
func appendLog(dir, content string) error {
	f, err := os.OpenFile(filepath.Join(dir, "server.log"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.WriteString(content)
	return err
}
