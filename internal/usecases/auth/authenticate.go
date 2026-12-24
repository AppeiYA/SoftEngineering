// Package auth holds the authentication use case. It verifies a credential
// through the outbound IdentityVerifier port and maps the provider subject to
// an internal user with the roles stored for that user.
//
// The use case depends only on domain/user, the ports and customerrors. It
// knows no HTTP header, token library or provider SDK.
package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/seplatform/backend/internal/domain/user"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// Authenticate turns a credential into the verified caller identity.
type Authenticate struct {
	verifier outbound.IdentityVerifier
	users    outbound.UserRepository
	ids      outbound.IDGenerator
	clock    func() time.Time
}

var _ inbound.Authenticator = (*Authenticate)(nil)

// NewAuthenticate builds the use case. No dependency may be nil.
func NewAuthenticate(
	verifier outbound.IdentityVerifier,
	users outbound.UserRepository,
	ids outbound.IDGenerator,
	clock func() time.Time,
) *Authenticate {
	return &Authenticate{verifier: verifier, users: users, ids: ids, clock: clock}
}

// Authenticate verifies the credential, loads or creates the internal user
// for the provider subject, and returns the identity with the stored roles.
//
// A missing credential returns unauthorized authentication_required. An
// invalid credential returns unauthorized invalid_token. A disabled user
// returns forbidden user_disabled.
func (u *Authenticate) Authenticate(ctx context.Context, credential string) (inbound.Identity, error) {
	if strings.TrimSpace(credential) == "" {
		return inbound.Identity{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}

	verified, err := u.verifier.Verify(ctx, credential)
	if err != nil {
		if errors.Is(err, outbound.ErrInvalidCredential) {
			return inbound.Identity{}, customerrors.Unauthorized("invalid_token", "the token is not valid")
		}
		return inbound.Identity{}, customerrors.Wrap(err, customerrors.KindInternal, "authentication_failed", "the identity could not be verified")
	}

	found, err := u.users.FindByProviderSubject(ctx, verified.Provider, verified.Subject)
	switch {
	case err == nil:
		return identityFromUser(found)

	case errors.Is(err, outbound.ErrUserNotFound):
		created, createErr := u.createUser(ctx, verified)
		if createErr == nil {
			return identityFromUser(created)
		}
		var appErr *customerrors.Error
		if errors.As(createErr, &appErr) {
			return inbound.Identity{}, createErr
		}
		if !errors.Is(createErr, outbound.ErrUserConflict) {
			return inbound.Identity{}, customerrors.Wrap(createErr, customerrors.KindInternal, "user_create_failed", "the user could not be created")
		}
		// Another request created the same user between the lookup and the
		// insert. Load the stored user and use its stored roles.
		found, err = u.users.FindByProviderSubject(ctx, verified.Provider, verified.Subject)
		if err != nil {
			return inbound.Identity{}, customerrors.Wrap(err, customerrors.KindInternal, "user_load_failed", "the user could not be loaded")
		}
		return identityFromUser(found)

	default:
		return inbound.Identity{}, customerrors.Wrap(err, customerrors.KindInternal, "user_load_failed", "the user could not be loaded")
	}
}

func (u *Authenticate) createUser(ctx context.Context, verified outbound.VerifiedIdentity) (user.User, error) {
	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return user.User{}, customerrors.Wrap(err, customerrors.KindInternal, "user_id_generation_failed", "user id could not be made")
	}

	created, err := user.New(
		rawID,
		verified.Provider,
		verified.Subject,
		verified.Email,
		verified.DisplayName,
		rolesFromClaims(verified.Roles),
		u.clock().UTC(),
	)
	if err != nil {
		return user.User{}, customerrors.Wrap(err, customerrors.KindInternal, "user_create_failed", "the user could not be created")
	}

	if err := u.users.Create(ctx, created); err != nil {
		return user.User{}, err
	}
	return created, nil
}

// rolesFromClaims keeps only known roles from the provider claims. Unknown
// claims are ignored, never stored. The default student role is added by
// user.New.
func rolesFromClaims(claims []string) []user.Role {
	roles := make([]user.Role, 0, len(claims))
	for _, claim := range claims {
		role := user.Role(strings.TrimSpace(claim))
		if role.Valid() {
			roles = append(roles, role)
		}
	}
	return roles
}

func identityFromUser(u user.User) (inbound.Identity, error) {
	if !u.IsActive() {
		return inbound.Identity{}, customerrors.Forbidden("user_disabled", "this user account is disabled")
	}

	stored := u.Roles()
	roles := make([]inbound.Role, 0, len(stored))
	for _, role := range stored {
		roles = append(roles, inbound.Role(role))
	}
	return inbound.Identity{UserID: u.ID(), Roles: roles}, nil
}
