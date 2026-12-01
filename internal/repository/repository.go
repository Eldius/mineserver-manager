package repository

import (
	"context"
	"github.com/eldius/mineserver-manager/internal/model"
)

type Repository interface {
	SaveInstance(ctx context.Context, i *model.Instance) error
	GetInstance(ctx context.Context, id string) (*model.Instance, error)
	ListInstances(ctx context.Context) ([]model.Instance, error)
	DeleteInstance(ctx context.Context, id string) error

	SaveUser(ctx context.Context, u *model.User) error
	UpdateUser(ctx context.Context, u *model.User) error
	GetUser(ctx context.Context, id string) (*model.User, error)
	GetUserByUsername(ctx context.Context, username string) (*model.User, error)
	ListUsers(ctx context.Context) ([]model.User, error)
	DeleteUser(ctx context.Context, id string) error
	CountUsers(ctx context.Context) (int, error)

	// GetMetadata/SetMetadata store small opaque blobs (e.g. the API
	// auth secret) alongside the records.
	GetMetadata(ctx context.Context, key string) ([]byte, error)
	SetMetadata(ctx context.Context, key string, value []byte) error

	Close() error
}
