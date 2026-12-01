package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eldius/cli-telemetry-helper/pkg/telemetry"
	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/eldius/mineserver-manager/internal/repository"
	"go.opentelemetry.io/otel/metric"
	"golang.org/x/crypto/bcrypt"
)

// authenticator implements the API's multi-user auth: users stored in the
// repository exchange username+password at the login endpoint for a
// stateless HMAC-signed bearer token bound to their user ID and token
// version (bumped on password change).
type authenticator struct {
	repo    repository.Repository // may be nil when the DB could not be opened
	secret  []byte
	ttl     time.Duration
	metrics authMetrics
}

type authMetrics struct {
	successAuth metric.Int64Counter
	failureAuth metric.Int64Counter
}

func newAuthenticator(repo repository.Repository, secret []byte, ttl time.Duration) *authenticator {
	return &authenticator{
		repo:   repo,
		secret: secret,
		ttl:    ttl,
		metrics: authMetrics{
			successAuth: telemetry.NewInt64CounterMeter("mineserver_auth_success"),
			failureAuth: telemetry.NewInt64CounterMeter("mineserver_auth_failure"),
		},
	}
}

// enabled reports whether auth can operate (user store + signing secret
// available). When not, every authenticated endpoint answers 503 instead
// of silently allowing access.
func (a *authenticator) enabled() bool { return a.repo != nil && len(a.secret) > 0 }

// issue creates a token for u valid until the returned expiry time.
func (a *authenticator) issue(u *model.User, now time.Time) (string, time.Time, error) {
	exp := now.Add(a.ttl)
	nonce, err := randomHex(16)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("generating token nonce: %w", err)
	}
	body := fmt.Sprintf("%s.%d.%d.%s", u.ID, exp.Unix(), u.TokenVersion, nonce)
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(body))
	token := base64.RawURLEncoding.EncodeToString(
		fmt.Appendf(nil, "%s.%s", body, hex.EncodeToString(mac.Sum(nil))),
	)
	return token, exp, nil
}

// authenticate validates a token and resolves it to the current user
// record, so role changes, password changes (token version bump) and
// deletions take effect immediately.
func (a *authenticator) authenticate(ctx context.Context, token string, now time.Time) (*model.User, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, ErrInvalidToken
	}
	parts := strings.Split(string(raw), ".")
	if len(parts) != 5 {
		return nil, ErrInvalidToken
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || now.Unix() >= exp {
		return nil, ErrInvalidToken
	}
	tokenVersion, err := strconv.Atoi(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(strings.Join(parts[:4], ".")))
	expected := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[4])) != 1 {
		return nil, ErrInvalidToken
	}
	userID := parts[0]
	u, err := a.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	if u.TokenVersion != tokenVersion {
		return nil, ErrInvalidToken
	}
	return u, nil
}

type ctxKey string

const ctxUserKey ctxKey = "user"

// userFrom returns the authenticated user attached to the request
// context by the auth middleware (nil when absent).
func userFrom(r *http.Request) *model.User {
	if u, ok := r.Context().Value(ctxUserKey).(*model.User); ok {
		return u
	}
	return nil
}

// middleware protects the API routes: it requires a valid bearer token,
// answering 401 for missing/invalid tokens and 503 when auth is not
// available, and attaches the authenticated user to the request context.
func (a *authenticator) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			writeError(w, http.StatusServiceUnavailable, "api auth is not available: check the repository and api.auth.password")
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		u, err := a.authenticate(r.Context(), strings.TrimSpace(token), time.Now())
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxUserKey, u)))
	})
}

// requireAdmin writes a 403 and returns false unless the authenticated
// user is an admin.
func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if u := userFrom(r); u == nil || !u.IsAdmin() {
		writeError(w, http.StatusForbidden, "admin role required")
		return false
	}
	return true
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string           `json:"token"`
	ExpiresAt time.Time        `json:"expires_at"`
	User      model.PublicUser `json:"user"`
}

// loginHandler exchanges username+password for a bearer token.
func (a *authenticator) loginHandler(w http.ResponseWriter, r *http.Request) {
	if !a.enabled() {
		writeError(w, http.StatusServiceUnavailable, "api auth is not available: check the repository and api.auth.password")
		return
	}
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u, err := a.repo.GetUserByUsername(r.Context(), req.Username)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("getting user: %v", err))
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	token, exp, err := a.issue(u, time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Token: token, ExpiresAt: exp, User: u.Public()})
}

// hashPassword bcrypt-hashes a password for storage.
func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return string(hash), nil
}

// checkPassword compares a stored bcrypt hash with a candidate password.
func checkPassword(hash, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return fmt.Errorf("comparing password: %w", err)
	}
	return nil
}
