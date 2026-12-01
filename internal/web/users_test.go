package web

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestUserHandler(t *testing.T) (*userHandler, *fakeRepo) {
	t.Helper()
	repo := newFakeRepo()
	return &userHandler{repo: repo, sb: newTestSandbox(t)}, repo
}

func TestCreateUser(t *testing.T) {
	h, repo := newTestUserHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)
	repo.users[admin.ID] = admin

	t.Run("admin creates customer", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodPost, "/api/users",
			strings.NewReader(`{"username":"jane","name":"Jane","role":"customer","password":"12345678"}`)), admin)
		h.create(rec, req)

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"username":"jane"`)
		assert.Contains(t, rec.Body.String(), `"role":"customer"`)
		assert.NotContains(t, rec.Body.String(), "Hash")

		created, err := repo.GetUserByUsername(context.Background(), "jane")
		require.NoError(t, err)
		assert.NoError(t, checkPassword(created.PasswordHash, "12345678"))
	})

	t.Run("customer is forbidden", func(t *testing.T) {
		jane := newTestUser(t, "jane2", model.RoleCustomer)
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodPost, "/api/users",
			strings.NewReader(`{"username":"x1","role":"customer","password":"12345678"}`)), jane)
		h.create(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("validation errors", func(t *testing.T) {
		for body, want := range map[string]int{
			`{"username":"a","role":"customer","password":"12345678"}`:        http.StatusBadRequest, // too short
			`{"username":"bad name","role":"customer","password":"12345678"}`: http.StatusBadRequest,
			`{"username":"ok","role":"superuser","password":"12345678"}`:      http.StatusBadRequest,
			`{"username":"ok","role":"customer","password":"short"}`:          http.StatusBadRequest,
			`{`: http.StatusBadRequest,
		} {
			rec := httptest.NewRecorder()
			req := withUser(httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(body)), admin)
			h.create(rec, req)
			assert.Equal(t, want, rec.Code, body)
		}
	})
}

func TestListUsersAdminOnly(t *testing.T) {
	h, repo := newTestUserHandler(t)
	admin := newTestUser(t, "root", model.RoleAdmin)
	repo.users[admin.ID] = admin
	repo.users["2"] = newTestUser(t, "jane", model.RoleCustomer)

	rec := httptest.NewRecorder()
	h.list(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/users", nil), admin))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"jane"`)

	rec = httptest.NewRecorder()
	h.list(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/users", nil), repo.users["2"]))
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestDeleteUser(t *testing.T) {
	setup := func(t *testing.T) (*userHandler, *fakeRepo, *model.User, *model.User) {
		h, repo := newTestUserHandler(t)
		admin := newTestUser(t, "root", model.RoleAdmin)
		jane := newTestUser(t, "jane", model.RoleCustomer)
		repo.users[admin.ID] = admin
		repo.users[jane.ID] = jane
		return h, repo, admin, jane
	}

	t.Run("admin deletes customer", func(t *testing.T) {
		h, repo, admin, jane := setup(t)
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodDelete, "/api/users/"+jane.ID, nil), admin)
		req.SetPathValue("id", jane.ID)
		h.delete(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)
		_, err := repo.GetUser(context.Background(), jane.ID)
		assert.Error(t, err)
	})

	t.Run("cannot delete yourself", func(t *testing.T) {
		h, _, admin, _ := setup(t)
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodDelete, "/api/users/"+admin.ID, nil), admin)
		req.SetPathValue("id", admin.ID)
		h.delete(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("cannot delete the last admin", func(t *testing.T) {
		h, _, admin, _ := setup(t)
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodDelete, "/api/users/"+admin.ID, nil), newTestUser(t, "someone", model.RoleAdmin))
		req.SetPathValue("id", admin.ID)
		h.delete(rec, req)
		// only one admin exists in the store
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestMeEndpoints(t *testing.T) {
	h, repo := newTestUserHandler(t)
	u := newTestUser(t, "jane", model.RoleCustomer)
	repo.users[u.ID] = u

	t.Run("get profile", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.me(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/me", nil), u))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"username":"jane"`)
	})

	t.Run("update name", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodPatch, "/api/me", strings.NewReader(`{"name":"Jane Doe"}`)), u)
		h.updateMe(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		stored, err := repo.GetUser(context.Background(), u.ID)
		require.NoError(t, err)
		assert.Equal(t, "Jane Doe", stored.Name)
	})

	t.Run("change password bumps token version", func(t *testing.T) {
		before := u.TokenVersion
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodPut, "/api/me/password",
			strings.NewReader(`{"current_password":"s3cr3t-p4ss","new_password":"new-password-1"}`)), u)
		h.changePassword(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		stored, err := repo.GetUser(context.Background(), u.ID)
		require.NoError(t, err)
		assert.Equal(t, before+1, stored.TokenVersion)
		assert.NoError(t, checkPassword(stored.PasswordHash, "new-password-1"))
	})

	t.Run("wrong current password", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodPut, "/api/me/password",
			strings.NewReader(`{"current_password":"nope","new_password":"new-password-1"}`)), u)
		h.changePassword(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestPictureUploadAndServe(t *testing.T) {
	h, repo := newTestUserHandler(t)
	u := newTestUser(t, "jane", model.RoleCustomer)
	repo.users[u.ID] = u

	// minimal valid PNG (1x1 transparent pixel)
	png := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
		0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}

	upload := func(t *testing.T, field, filename string, data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile(field, filename)
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
		require.NoError(t, w.Close())

		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodPut, "/api/me/picture", &body), u)
		req.Header.Set("Content-Type", w.FormDataContentType())
		h.uploadPicture(rec, req)
		return rec
	}

	t.Run("upload png", func(t *testing.T) {
		rec := upload(t, "picture", "avatar.png", png)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"has_picture":true`)

		stored, err := repo.GetUser(context.Background(), u.ID)
		require.NoError(t, err)
		require.NotEmpty(t, stored.PicturePath)
		assert.FileExists(t, fmt.Sprintf("%s/%s", h.sb.Home(), stored.PicturePath))

		t.Run("serve it back", func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/users/"+u.ID+"/picture", nil)
			req.SetPathValue("id", u.ID)
			h.picture(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
		})
	})

	t.Run("reject non-image", func(t *testing.T) {
		rec := upload(t, "picture", "evil.txt", []byte("not an image at all"))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("missing picture is 404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/users/nobody/picture", nil)
		req.SetPathValue("id", "nobody")
		h.picture(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestEnsureAuthSecret(t *testing.T) {
	repo := newFakeRepo()
	ctx := context.Background()

	secret, err := ensureAuthSecret(ctx, repo)
	require.NoError(t, err)
	require.NotEmpty(t, secret)

	again, err := ensureAuthSecret(ctx, repo)
	require.NoError(t, err)
	assert.Equal(t, secret, again, "secret must be stable across boots")
}

func TestEnsureInitialUser(t *testing.T) {
	ctx := context.Background()

	t.Run("creates admin with configured username and password", func(t *testing.T) {
		repo := newFakeRepo()

		require.NoError(t, ensureInitialUser(ctx, repo, "boss", "initial-pass-1"))

		u, err := repo.GetUserByUsername(ctx, "boss")
		require.NoError(t, err)
		assert.Equal(t, model.RoleAdmin, u.Role)
		assert.NoError(t, checkPassword(u.PasswordHash, "initial-pass-1"))
	})

	t.Run("invalid username falls back to root and empty password is generated", func(t *testing.T) {
		repo := newFakeRepo()
		require.NoError(t, ensureInitialUser(ctx, repo, "", ""))

		u, err := repo.GetUserByUsername(ctx, "root")
		require.NoError(t, err)
		assert.Equal(t, model.RoleAdmin, u.Role)
		assert.NotEmpty(t, u.PasswordHash)
	})

	t.Run("no-op when users exist", func(t *testing.T) {
		repo := newFakeRepo()
		repo.users["1"] = newTestUser(t, "existing", model.RoleCustomer)

		require.NoError(t, ensureInitialUser(ctx, repo, "boss", "initial-pass-1"))
		n, err := repo.CountUsers(ctx)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
	})
}
