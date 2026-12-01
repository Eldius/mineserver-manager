package model

import (
	"time"

	"github.com/google/uuid"
)

// User roles.
const (
	RoleAdmin    = "admin"
	RoleCustomer = "customer"
)

// User is a web UI account. PasswordHash holds a bcrypt hash and must
// never be serialized to clients — use PublicUser for that.
type User struct {
	ID           string `storm:"index"`
	Username     string `storm:"unique"`
	Name         string
	Role         string `storm:"index"`
	PasswordHash string
	// TokenVersion is bumped on password change, invalidating tokens
	// issued before.
	TokenVersion int
	// PicturePath is the profile picture file path relative to the API
	// home folder ("" when unset).
	PicturePath string
	CreatedAt   time.Time
}

func NewUser(username, name, role, passwordHash string) *User {
	return &User{
		ID:           uuid.New().String(),
		Username:     username,
		Name:         name,
		Role:         role,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now(),
	}
}

// IsAdmin reports whether the user has the admin role.
func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// PublicUser is the API representation of a User, without credentials.
type PublicUser struct {
	ID         string    `json:"id"`
	Username   string    `json:"username"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	HasPicture bool      `json:"has_picture"`
	CreatedAt  time.Time `json:"created_at"`
}

// Public returns the API representation of u.
func (u *User) Public() PublicUser {
	name := u.Name
	if name == "" {
		name = u.Username
	}
	return PublicUser{
		ID:         u.ID,
		Username:   u.Username,
		Name:       name,
		Role:       u.Role,
		HasPicture: u.PicturePath != "",
		CreatedAt:  u.CreatedAt,
	}
}

// DisplayName returns the human-friendly name, falling back to username.
func (u *User) DisplayName() string {
	if u.Name != "" {
		return u.Name
	}
	return u.Username
}
