package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/eldius/mineserver-manager/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	instances map[string]*model.Instance
	users     map[string]*model.User
	metadata  map[string][]byte
}

func (f *fakeRepo) SaveInstance(_ context.Context, i *model.Instance) error {
	f.instances[i.ID] = i
	return nil
}

func (f *fakeRepo) GetInstance(_ context.Context, id string) (*model.Instance, error) {
	if i, ok := f.instances[id]; ok {
		return i, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) ListInstances(_ context.Context) ([]model.Instance, error) {
	res := make([]model.Instance, 0, len(f.instances))
	for _, i := range f.instances {
		res = append(res, *i)
	}
	return res, nil
}

func (f *fakeRepo) DeleteInstance(_ context.Context, id string) error {
	delete(f.instances, id)
	return nil
}

func (f *fakeRepo) SaveUser(_ context.Context, u *model.User) error {
	f.users[u.ID] = u
	return nil
}

func (f *fakeRepo) UpdateUser(_ context.Context, u *model.User) error {
	if _, ok := f.users[u.ID]; !ok {
		return repository.ErrNotFound
	}
	f.users[u.ID] = u
	return nil
}

func (f *fakeRepo) GetUser(_ context.Context, id string) (*model.User, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) GetUserByUsername(_ context.Context, username string) (*model.User, error) {
	for _, u := range f.users {
		if u.Username == username {
			return u, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) ListUsers(_ context.Context) ([]model.User, error) {
	res := make([]model.User, 0, len(f.users))
	for _, u := range f.users {
		res = append(res, *u)
	}
	return res, nil
}

func (f *fakeRepo) DeleteUser(_ context.Context, id string) error {
	delete(f.users, id)
	return nil
}

func (f *fakeRepo) CountUsers(_ context.Context) (int, error) {
	return len(f.users), nil
}

func (f *fakeRepo) GetMetadata(_ context.Context, key string) ([]byte, error) {
	if v, ok := f.metadata[key]; ok {
		return v, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) SetMetadata(_ context.Context, key string, value []byte) error {
	f.metadata[key] = value
	return nil
}

func (f *fakeRepo) Close() error { return nil }

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		instances: map[string]*model.Instance{},
		users:     map[string]*model.User{},
		metadata:  map[string][]byte{},
	}
}

// withUser attaches u to the request context like the auth middleware does.
func withUser(r *http.Request, u *model.User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxUserKey, u))
}

func newTestHandler(t *testing.T) (*instanceHandler, *fakeRepo) {
	t.Helper()
	repo := newFakeRepo()
	return &instanceHandler{
		repo: repo,
		sb:   newTestSandbox(t),
	}, repo
}

func TestListInstances(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)
	repo.users[admin.ID] = admin

	inside := filepath.Join(h.sb.InstancesDir(), "my-server")
	require.NoError(t, os.MkdirAll(inside, 0o755))
	outside := t.TempDir()

	repo.instances["1"] = &model.Instance{ID: "1", Name: "my-server", Path: inside, Owner: "root"}
	repo.instances["2"] = &model.Instance{ID: "2", Name: "elsewhere", Path: outside, Owner: "root"}

	rec := httptest.NewRecorder()
	h.list(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/instances", nil), admin))

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `"my-server"`)
	assert.Contains(t, body, filepath.Join("instances", "my-server"))
	assert.Contains(t, body, `"manageable":true`)
	assert.Contains(t, body, `"manageable":false`)
	assert.Contains(t, body, `"owner":"root"`)
	assert.Contains(t, body, `"owner_name":"root"`)
}

func TestListInstancesScopesCustomersToTheirOwn(t *testing.T) {
	h, repo := newTestHandler(t)
	jane := newTestUser(t, "jane", model.RoleCustomer)
	jane.Name = "Jane Doe"
	john := newTestUser(t, "john", model.RoleCustomer)
	repo.users[jane.ID] = jane
	repo.users[john.ID] = john

	repo.instances["1"] = &model.Instance{ID: "1", Name: "jane-server", Path: t.TempDir(), Owner: "jane"}
	repo.instances["2"] = &model.Instance{ID: "2", Name: "john-server", Path: t.TempDir(), Owner: "john"}
	repo.instances["3"] = &model.Instance{ID: "3", Name: "cli-server", Path: t.TempDir()}

	t.Run("customer sees only own instances", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.list(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/instances", nil), jane))

		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "jane-server")
		assert.NotContains(t, body, "john-server")
		assert.NotContains(t, body, "cli-server")
		assert.Contains(t, body, `"owner_name":"Jane Doe"`)
	})

	t.Run("admin sees all instances", func(t *testing.T) {
		admin := newTestUser(t, "root", model.RoleAdmin)
		rec := httptest.NewRecorder()
		h.list(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/instances", nil), admin))

		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "jane-server")
		assert.Contains(t, body, "john-server")
		assert.Contains(t, body, "cli-server")
	})
}

func TestListInstancesWithoutRepo(t *testing.T) {
	h := &instanceHandler{sb: newTestSandbox(t)}

	rec := httptest.NewRecorder()
	h.list(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/instances", nil), newTestUser(t, "root", model.RoleAdmin)))

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestStartStopScriptsRunInsideHome(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	dir := filepath.Join(h.sb.InstancesDir(), "scripted")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	marker := filepath.Join(dir, "started.marker")
	stopped := filepath.Join(dir, "stopped.marker")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "start.sh"),
		[]byte("#!/bin/bash\ntouch \""+marker+"\"\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "stop.sh"),
		[]byte("#!/bin/bash\ntouch \""+stopped+"\"\n"), 0o755))
	repo.instances["1"] = &model.Instance{ID: "1", Name: "scripted", Path: dir, Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/start", nil), admin)
	req.SetPathValue("id", "1")
	h.start(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.FileExists(t, marker)

	rec = httptest.NewRecorder()
	req = withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/stop", nil), admin)
	req.SetPathValue("id", "1")
	h.stop(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.FileExists(t, stopped)
}

func TestRestartStartsStoppedInstance(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	dir := filepath.Join(h.sb.InstancesDir(), "restartable")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	started := filepath.Join(dir, "started.marker")
	stopped := filepath.Join(dir, "stopped.marker")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "start.sh"),
		[]byte("#!/bin/bash\ntouch \""+started+"\"\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "stop.sh"),
		[]byte("#!/bin/bash\ntouch \""+stopped+"\"\n"), 0o755))
	repo.instances["1"] = &model.Instance{ID: "1", Name: "restartable", Path: dir, Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/restart", nil), admin)
	req.SetPathValue("id", "1")
	h.restart(rec, req)

	// no server.pid: not running, so only start.sh runs
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.FileExists(t, started)
	assert.NoFileExists(t, stopped)
}

func TestRestartStopsAndStartsRunningInstance(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	dir := filepath.Join(h.sb.InstancesDir(), "restartable")
	require.NoError(t, os.MkdirAll(dir, 0o755))

	// a real process stands in for the server; stop.sh kills it like the
	// provisioned script does. proc.Wait runs in the background so the
	// killed child is reaped (a zombie would still look "alive").
	proc := exec.Command("sleep", "60")
	require.NoError(t, proc.Start())
	t.Cleanup(func() { _ = proc.Process.Kill() })
	go func() { _ = proc.Wait() }()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "server.pid"),
		[]byte(strconv.Itoa(proc.Process.Pid)), 0o644))

	started := filepath.Join(dir, "started.marker")
	stopped := filepath.Join(dir, "stopped.marker")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "stop.sh"),
		[]byte("#!/bin/bash\nkill $(cat \""+dir+"/server.pid\")\ntouch \""+stopped+"\"\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "start.sh"),
		[]byte("#!/bin/bash\ntouch \""+started+"\"\n"), 0o755))
	repo.instances["1"] = &model.Instance{ID: "1", Name: "restartable", Path: dir, Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/restart", nil), admin)
	req.SetPathValue("id", "1")
	h.restart(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.FileExists(t, stopped)
	assert.FileExists(t, started)
	assert.Eventually(t, func() bool { return !processAlive(proc.Process.Pid) },
		2*time.Second, 50*time.Millisecond)
}

func TestRestartWithoutStartScript(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	dir := filepath.Join(h.sb.InstancesDir(), "restartable")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	repo.instances["1"] = &model.Instance{ID: "1", Name: "restartable", Path: dir, Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/restart", nil), admin)
	req.SetPathValue("id", "1")
	h.restart(rec, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestRunScriptRejectsInstanceOutsideHome(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	outside := t.TempDir()
	repo.instances["1"] = &model.Instance{ID: "1", Name: "elsewhere", Path: outside, Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/start", nil), admin)
	req.SetPathValue("id", "1")
	h.start(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "outside")
}

func TestRunScriptUnknownInstance(t *testing.T) {
	h, _ := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/nope/start", nil), admin)
	req.SetPathValue("id", "nope")
	h.start(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestCustomerCannotReachOtherPeoplesInstances(t *testing.T) {
	h, repo := newTestHandler(t)
	jane := newTestUser(t, "jane", model.RoleCustomer)
	repo.users[jane.ID] = jane

	dir := filepath.Join(h.sb.InstancesDir(), "john-server")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	repo.instances["1"] = &model.Instance{ID: "1", Name: "john-server", Path: dir, Owner: "john"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/start", nil), jane)
	req.SetPathValue("id", "1")
	h.start(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestInstallValidatesInput(t *testing.T) {
	h, _ := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid json", `{`, http.StatusBadRequest},
		{"invalid name", `{"name":"../evil"}`, http.StatusBadRequest},
		{"path-ish name", `{"name":"a/b"}`, http.StatusBadRequest},
		{"rcon without password", `{"name":"ok-name","rcon_enabled":true}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances", strings.NewReader(tt.body)), admin)
			h.install(rec, req)
			assert.Equal(t, tt.want, rec.Code)
		})
	}
}

func TestOwnerInjectingRepoStampsInstances(t *testing.T) {
	repo := newFakeRepo()
	wrapped := ownerInjectingRepo{Repository: repo, owner: "jane"}

	inst := &model.Instance{ID: "1", Name: "srv", Path: "/tmp/srv"}
	require.NoError(t, wrapped.SaveInstance(context.Background(), inst))

	got, err := repo.GetInstance(context.Background(), "1")
	require.NoError(t, err)
	assert.Equal(t, "jane", got.Owner)
}

func TestBackupWritesZipInsideBackupsDir(t *testing.T) {
	h, repo := newTestHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)

	dir := filepath.Join(h.sb.InstancesDir(), "bkp-me")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=test"), 0o644))
	repo.instances["1"] = &model.Instance{ID: "1", Name: "bkp-me", Path: dir, Owner: "root"}

	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/instances/1/backup", nil), admin)
	req.SetPathValue("id", "1")
	h.backup(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), filepath.Join("backups", "bkp-me_"))

	entries, err := os.ReadDir(h.sb.BackupsDir())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Contains(t, entries[0].Name(), "_backup.zip")
}
