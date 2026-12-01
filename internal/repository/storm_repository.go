package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/asdine/storm/v3"
	"github.com/eldius/mineserver-manager/internal/model"
)

type stormRepository struct {
	db *storm.DB
}

func NewStormRepository(dbPath string) (Repository, error) {
	_ = os.MkdirAll(filepath.Dir(dbPath), os.ModePerm)
	db, err := storm.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening storm db: %w", err)
	}
	return &stormRepository{db: db}, nil
}

func (r *stormRepository) SaveInstance(ctx context.Context, i *model.Instance) error {
	if err := r.db.Save(i); err != nil {
		return fmt.Errorf("%w: %v", ErrSaveFailed, err)
	}
	return nil
}

func (r *stormRepository) GetInstance(ctx context.Context, id string) (*model.Instance, error) {
	var i model.Instance
	if err := r.db.One("ID", id, &i); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, fmt.Errorf("getting instance %s: %w", id, ErrNotFound)
		}
		return nil, fmt.Errorf("getting instance %s: %w", id, err)
	}
	return &i, nil
}

func (r *stormRepository) ListInstances(ctx context.Context) ([]model.Instance, error) {
	var instances []model.Instance
	if err := r.db.All(&instances); err != nil {
		return nil, fmt.Errorf("listing instances: %w", err)
	}
	return instances, nil
}

func (r *stormRepository) DeleteInstance(ctx context.Context, id string) error {
	var i model.Instance
	if err := r.db.One("ID", id, &i); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return fmt.Errorf("finding instance to delete %s: %w", id, ErrNotFound)
		}
		return fmt.Errorf("finding instance to delete %s: %w", id, err)
	}
	if err := r.db.DeleteStruct(&i); err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}
	return nil
}

func (r *stormRepository) SaveUser(ctx context.Context, u *model.User) error {
	if err := r.db.Save(u); err != nil {
		return fmt.Errorf("%w: %v", ErrSaveFailed, err)
	}
	return nil
}

func (r *stormRepository) UpdateUser(ctx context.Context, u *model.User) error {
	if err := r.db.Update(u); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return fmt.Errorf("updating user %s: %w", u.ID, ErrNotFound)
		}
		return fmt.Errorf("updating user %s: %w", u.ID, err)
	}
	return nil
}

func (r *stormRepository) GetUser(ctx context.Context, id string) (*model.User, error) {
	var u model.User
	if err := r.db.One("ID", id, &u); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, fmt.Errorf("getting user %s: %w", id, ErrNotFound)
		}
		return nil, fmt.Errorf("getting user %s: %w", id, err)
	}
	return &u, nil
}

func (r *stormRepository) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	if err := r.db.One("Username", username, &u); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, fmt.Errorf("getting user %s: %w", username, ErrNotFound)
		}
		return nil, fmt.Errorf("getting user %s: %w", username, err)
	}
	return &u, nil
}

func (r *stormRepository) ListUsers(ctx context.Context) ([]model.User, error) {
	var users []model.User
	if err := r.db.All(&users); err != nil {
		return nil, fmt.Errorf("listing users: %w", err)
	}
	return users, nil
}

func (r *stormRepository) DeleteUser(ctx context.Context, id string) error {
	u, err := r.GetUser(ctx, id)
	if err != nil {
		return err
	}
	if err := r.db.DeleteStruct(u); err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}
	return nil
}

func (r *stormRepository) CountUsers(ctx context.Context) (int, error) {
	n, err := r.db.Count(&model.User{})
	if err != nil {
		return 0, fmt.Errorf("counting users: %w", err)
	}
	return n, nil
}

// metadataBucket is the storm KV bucket used by GetMetadata/SetMetadata.
const metadataBucket = "web_metadata"

func (r *stormRepository) GetMetadata(ctx context.Context, key string) ([]byte, error) {
	var value []byte
	if err := r.db.Get(metadataBucket, key, &value); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, fmt.Errorf("getting metadata %s: %w", key, ErrNotFound)
		}
		return nil, fmt.Errorf("getting metadata %s: %w", key, err)
	}
	return value, nil
}

func (r *stormRepository) SetMetadata(ctx context.Context, key string, value []byte) error {
	if err := r.db.Set(metadataBucket, key, value); err != nil {
		return fmt.Errorf("setting metadata %s: %w", key, err)
	}
	return nil
}

func (r *stormRepository) Close() error {
	return r.db.Close()
}
