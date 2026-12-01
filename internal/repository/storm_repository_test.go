package repository

import (
	"context"
	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
)

func TestStormRepository(t *testing.T) {
	repo, err := NewStormRepository(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() {
		_ = repo.Close()
	}()

	ctx := context.Background()

	t.Run("getting a missing instance returns ErrNotFound", func(t *testing.T) {
		_, err := repo.GetInstance(ctx, "missing-id")
		assert.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("deleting a missing instance returns ErrNotFound", func(t *testing.T) {
		err := repo.DeleteInstance(ctx, "missing-id")
		assert.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("saved instance can be retrieved", func(t *testing.T) {
		inst := model.NewInstance("test-instance", "/tmp/test-instance", model.ServerProperties{})
		require.NoError(t, repo.SaveInstance(ctx, inst))

		got, err := repo.GetInstance(ctx, inst.ID)
		require.NoError(t, err)
		assert.Equal(t, inst.ID, got.ID)
		assert.Equal(t, "test-instance", got.Name)
	})
}

func TestStormRepositoryUsers(t *testing.T) {
	repo, err := NewStormRepository(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() {
		_ = repo.Close()
	}()

	ctx := context.Background()

	t.Run("getting a missing user returns ErrNotFound", func(t *testing.T) {
		_, err := repo.GetUser(ctx, "missing-id")
		assert.ErrorIs(t, err, ErrNotFound)

		_, err = repo.GetUserByUsername(ctx, "ghost")
		assert.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("saved user can be retrieved by id and username", func(t *testing.T) {
		u := model.NewUser("root", "Root", model.RoleAdmin, "hash")
		require.NoError(t, repo.SaveUser(ctx, u))

		byID, err := repo.GetUser(ctx, u.ID)
		require.NoError(t, err)
		assert.Equal(t, "root", byID.Username)

		byName, err := repo.GetUserByUsername(ctx, "root")
		require.NoError(t, err)
		assert.Equal(t, u.ID, byName.ID)
	})

	t.Run("duplicate username is rejected", func(t *testing.T) {
		u := model.NewUser("root", "Another Root", model.RoleAdmin, "hash")
		err := repo.SaveUser(ctx, u)
		assert.ErrorIs(t, err, ErrSaveFailed)
	})

	t.Run("update, list, count and delete", func(t *testing.T) {
		u, err := repo.GetUserByUsername(ctx, "root")
		require.NoError(t, err)
		u.Name = "The Root"
		u.TokenVersion = 3
		require.NoError(t, repo.UpdateUser(ctx, u))

		got, err := repo.GetUser(ctx, u.ID)
		require.NoError(t, err)
		assert.Equal(t, "The Root", got.Name)
		assert.Equal(t, 3, got.TokenVersion)

		require.NoError(t, repo.SaveUser(ctx, model.NewUser("jane", "Jane", model.RoleCustomer, "hash")))
		users, err := repo.ListUsers(ctx)
		require.NoError(t, err)
		assert.Len(t, users, 2)

		n, err := repo.CountUsers(ctx)
		require.NoError(t, err)
		assert.Equal(t, 2, n)

		require.NoError(t, repo.DeleteUser(ctx, u.ID))
		_, err = repo.GetUser(ctx, u.ID)
		assert.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("metadata roundtrip", func(t *testing.T) {
		_, err := repo.GetMetadata(ctx, "missing")
		assert.ErrorIs(t, err, ErrNotFound)

		require.NoError(t, repo.SetMetadata(ctx, "auth_secret", []byte("s3cr3t")))
		got, err := repo.GetMetadata(ctx, "auth_secret")
		require.NoError(t, err)
		assert.Equal(t, []byte("s3cr3t"), got)
	})
}
