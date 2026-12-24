package outbound

import (
	"context"
	"errors"

	"github.com/seplatform/backend/internal/domain/user"
)

// ErrUserNotFound says that a user does not exist.
var ErrUserNotFound = errors.New("user not found")

// ErrUserConflict says that a user with the same provider subject or the same
// ID already exists.
var ErrUserConflict = errors.New("user already exists")

// UserRepository stores and loads internal users with their roles.
type UserRepository interface {
	// FindByProviderSubject returns the user linked to a provider subject, or
	// ErrUserNotFound.
	FindByProviderSubject(ctx context.Context, provider, subject string) (user.User, error)
	// FindByID returns one user by internal ID, or ErrUserNotFound.
	FindByID(ctx context.Context, id string) (user.User, error)
	// Create inserts the user and its roles in one transaction. A duplicate
	// provider subject or ID returns ErrUserConflict.
	Create(ctx context.Context, u user.User) error
}
