package web

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPassword = "s3cr3t-p4ss"

func newTestUser(t *testing.T, username, role string) *model.User {
	t.Helper()
	hash, err := hashPassword(testPassword)
	require.NoError(t, err)
	return model.NewUser(username, username, role, hash)
}

func newTestAuth(repo *fakeRepo) *authenticator {
	return newAuthenticator(repo, []byte("test-secret-that-is-long-enough"), time.Hour)
}

func TestTokenRoundtrip(t *testing.T) {
	repo := &fakeRepo{users: map[string]*model.User{}}
	u := newTestUser(t, "root", model.RoleAdmin)
	repo.users[u.ID] = u
	a := newTestAuth(repo)

	token, exp, err := a.issue(u, time.Now())
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(time.Hour), exp, 5*time.Second)

	got, err := a.authenticate(context.Background(), token, time.Now())
	require.NoError(t, err)
	assert.Equal(t, u.ID, got.ID)
}

func TestAuthenticateRejectsBadTokens(t *testing.T) {
	repo := &fakeRepo{users: map[string]*model.User{}}
	u := newTestUser(t, "root", model.RoleAdmin)
	repo.users[u.ID] = u
	a := newTestAuth(repo)

	token, _, err := a.issue(u, time.Now())
	require.NoError(t, err)

	otherSecret := newAuthenticator(repo, []byte("another-secret"), time.Hour)

	for name, bad := range map[string]string{
		"garbage":                  "not-a-token",
		"tampered":                 token + "x",
		"expired":                  token,
		"signed by another secret": token,
	} {
		now := time.Now()
		if name == "expired" {
			now = now.Add(2 * time.Hour)
		}
		auth := a
		if name == "signed by another secret" {
			auth = otherSecret
		}
		_, err := auth.authenticate(context.Background(), bad, now)
		assert.ErrorIs(t, err, ErrInvalidToken, name)
	}

	// forged expiry without the secret
	raw, _ := base64.RawURLEncoding.DecodeString(token)
	parts := strings.Split(string(raw), ".")
	swapped := base64.RawURLEncoding.EncodeToString(
		fmt.Appendf(nil, "%s.%d.%s.%s.%s", parts[0], time.Now().Add(48*time.Hour).Unix(), parts[2], parts[3], parts[4]),
	)
	_, err = a.authenticate(context.Background(), swapped, time.Now())
	assert.ErrorIs(t, err, ErrInvalidToken, "re-signed expiry without the secret")
}

func TestAuthenticateRejectsStaleAndDeletedUsers(t *testing.T) {
	repo := &fakeRepo{users: map[string]*model.User{}}
	u := newTestUser(t, "root", model.RoleAdmin)
	repo.users[u.ID] = u
	a := newTestAuth(repo)

	token, _, err := a.issue(u, time.Now())
	require.NoError(t, err)

	t.Run("password change invalidates token", func(t *testing.T) {
		u.TokenVersion++
		_, err := a.authenticate(context.Background(), token, time.Now())
		assert.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("deleted user invalidates token", func(t *testing.T) {
		delete(repo.users, u.ID)
		_, err := a.authenticate(context.Background(), token, time.Now())
		assert.ErrorIs(t, err, ErrInvalidToken)
	})
}

func TestLoginHandler(t *testing.T) {
	newRepo := func(t *testing.T) *fakeRepo {
		repo := &fakeRepo{users: map[string]*model.User{}}
		u := newTestUser(t, "root", model.RoleAdmin)
		repo.users[u.ID] = u
		return repo
	}

	t.Run("valid credentials return usable token and user", func(t *testing.T) {
		a := newTestAuth(newRepo(t))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"root","password":"s3cr3t-p4ss"}`))
		a.loginHandler(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `"token"`)
		assert.Contains(t, body, `"username":"root"`)
		assert.Contains(t, body, `"role":"admin"`)
		assert.NotContains(t, body, "password")
		assert.NotContains(t, body, "Hash")
	})

	t.Run("wrong password is unauthorized", func(t *testing.T) {
		a := newTestAuth(newRepo(t))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"root","password":"nope"}`))
		a.loginHandler(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("unknown user is unauthorized", func(t *testing.T) {
		a := newTestAuth(newRepo(t))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"ghost","password":"s3cr3t-p4ss"}`))
		a.loginHandler(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("bad body is a 400", func(t *testing.T) {
		a := newTestAuth(newRepo(t))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{`))
		a.loginHandler(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestLoginHandlerWithoutRepository(t *testing.T) {
	a := newAuthenticator(nil, []byte("secret"), time.Hour)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"root","password":"x"}`))
	a.loginHandler(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestMiddleware(t *testing.T) {
	repo := &fakeRepo{users: map[string]*model.User{}}
	u := newTestUser(t, "root", model.RoleAdmin)
	repo.users[u.ID] = u
	a := newTestAuth(repo)

	var gotUser *model.User
	protected := a.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = userFrom(r)
		w.WriteHeader(http.StatusNoContent)
	}))
	token, _, err := a.issue(u, time.Now())
	require.NoError(t, err)

	t.Run("no token is unauthorized", func(t *testing.T) {
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/instances", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("valid token passes and attaches the user", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/instances", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		protected.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		require.NotNil(t, gotUser)
		assert.Equal(t, u.ID, gotUser.ID)
	})

	t.Run("unavailable auth answers 503", func(t *testing.T) {
		open := newAuthenticator(nil, nil, time.Hour).middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		rec := httptest.NewRecorder()
		open.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/instances", nil))
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	})
}

func TestRequireAdmin(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !requireAdmin(w, r) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	withUser := func(u *model.User) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
		return req.WithContext(context.WithValue(req.Context(), ctxUserKey, u))
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, withUser(newTestUser(t, "root", model.RoleAdmin)))
	assert.Equal(t, http.StatusNoContent, rec.Code)

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, withUser(newTestUser(t, "jane", model.RoleCustomer)))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/users", nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)
}
