package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	cfg "github.com/eldius/mineserver-manager/internal/config"
	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/eldius/mineserver-manager/internal/repository"
)

// authSecretMetadataKey is the repository metadata key holding the HMAC
// secret used to sign auth tokens.
const authSecretMetadataKey = "auth_secret"

// randomHex returns n random bytes hex-encoded.
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("reading random bytes: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// ensureAuthSecret loads the token-signing secret from the repository,
// generating and persisting a new one on first boot.
func ensureAuthSecret(ctx context.Context, repo repository.Repository) ([]byte, error) {
	secret, err := repo.GetMetadata(ctx, authSecretMetadataKey)
	if err == nil && len(secret) > 0 {
		return secret, nil
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("loading auth secret: %w", err)
	}
	raw, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	secret = []byte(raw)
	if err := repo.SetMetadata(ctx, authSecretMetadataKey, secret); err != nil {
		return nil, fmt.Errorf("persisting auth secret: %w", err)
	}
	slog.InfoContext(ctx, "generated new api auth secret")
	return secret, nil
}

// ensureInitialUser creates the first admin user when the user store is
// empty. An invalid username falls back to the default ("root"); an empty
// password generates a random one that is logged once.
func ensureInitialUser(ctx context.Context, repo repository.Repository, username, password string) error {
	n, err := repo.CountUsers(ctx)
	if err != nil {
		return fmt.Errorf("checking existing users: %w", err)
	}
	if n > 0 {
		return nil
	}

	if !usernameRegex.MatchString(username) {
		slog.WarnContext(ctx, "invalid initial username in configuration, falling back to default",
			"configured", username, "default", cfg.ApiAuthInitialUserDefault)
		username = cfg.ApiAuthInitialUserDefault
	}

	generated := false
	if password == "" {
		password, err = randomHex(12)
		if err != nil {
			return err
		}
		generated = true
	}

	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	u := model.NewUser(username, username, model.RoleAdmin, hash)
	if err := repo.SaveUser(ctx, u); err != nil {
		return fmt.Errorf("creating initial admin user: %w", err)
	}

	if generated {
		// The only chance to learn this password is the log: change it
		// via the profile page after the first login.
		slog.WarnContext(ctx, "created initial admin user with a GENERATED password — change it after the first login",
			"username", username, "password", password)
	} else {
		slog.InfoContext(ctx, "created initial admin user", "username", username)
	}
	return nil
}
