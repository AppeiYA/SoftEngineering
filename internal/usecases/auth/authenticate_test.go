package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/user"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	authuc "github.com/seplatform/backend/internal/usecases/auth"
)

var base = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

type fakeVerifier struct {
	identity outbound.VerifiedIdentity
	err      error
}

func (v *fakeVerifier) Verify(context.Context, string) (outbound.VerifiedIdentity, error) {
	if v.err != nil {
		return outbound.VerifiedIdentity{}, v.err
	}
	return v.identity, nil
}

type fakeUsers struct {
	bySubject map[string]user.User
	byID      map[string]user.User
	findErr   error
	createErr error
	creates   int
	lastFind  [2]string
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{
		bySubject: make(map[string]user.User),
		byID:      make(map[string]user.User),
	}
}

func key(provider, subject string) string { return provider + "\x00" + subject }

func (r *fakeUsers) FindByProviderSubject(_ context.Context, provider, subject string) (user.User, error) {
	r.lastFind = [2]string{provider, subject}
	if r.findErr != nil {
		return user.User{}, r.findErr
	}
	u, ok := r.bySubject[key(provider, subject)]
	if !ok {
		return user.User{}, outbound.ErrUserNotFound
	}
	return u, nil
}

func (r *fakeUsers) FindByID(_ context.Context, id string) (user.User, error) {
	u, ok := r.byID[id]
	if !ok {
		return user.User{}, outbound.ErrUserNotFound
	}
	return u, nil
}

func (r *fakeUsers) Create(_ context.Context, u user.User) error {
	if r.createErr != nil {
		return r.createErr
	}
	k := key(u.Provider(), u.Subject())
	if _, exists := r.bySubject[k]; exists {
		return outbound.ErrUserConflict
	}
	r.creates++
	r.bySubject[k] = u
	r.byID[u.ID()] = u
	return nil
}

type fakeIDs struct {
	err error
}

func (g *fakeIDs) NewID(context.Context) (string, error) {
	if g.err != nil {
		return "", g.err
	}
	return "user-new", nil
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", code)
	}
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %s, want %s (error: %v)", got, code, err)
	}
}

func wantKind(t *testing.T, err error, kind customerrors.Kind) {
	t.Helper()
	if got := customerrors.KindOf(err); got != kind {
		t.Fatalf("kind = %s, want %s (error: %v)", got, kind, err)
	}
}

func TestAuthenticateCreatesNewUserWithClaimRoles(t *testing.T) {
	users := newFakeUsers()
	verifier := &fakeVerifier{identity: outbound.VerifiedIdentity{
		Provider:    "static",
		Subject:     "alice",
		Email:       "alice@example.com",
		DisplayName: "Alice",
		Roles:       []string{"author", "unknown-role"},
	}}
	uc := authuc.NewAuthenticate(verifier, users, &fakeIDs{}, func() time.Time { return base })

	identity, err := uc.Authenticate(context.Background(), "token")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if identity.UserID != "user-new" {
		t.Fatalf("user id = %q, want user-new", identity.UserID)
	}
	if !identity.HasRole(inbound.RoleStudent) || !identity.HasRole(inbound.RoleAuthor) {
		t.Fatalf("roles = %v, want student and author", identity.Roles)
	}
	if identity.HasRole(inbound.RoleAdmin) {
		t.Fatalf("roles = %v, unknown claim role must not be stored", identity.Roles)
	}
	if users.creates != 1 {
		t.Fatalf("create calls = %d, want 1", users.creates)
	}
	stored, err := users.FindByID(context.Background(), "user-new")
	if err != nil {
		t.Fatalf("load stored user: %v", err)
	}
	if stored.Provider() != "static" || stored.Subject() != "alice" || stored.Email() != "alice@example.com" || stored.DisplayName() != "Alice" {
		t.Fatalf("stored user = %+v, want the verified fields", stored)
	}
	if stored.CreatedAt() != base.UTC() {
		t.Fatalf("created at = %s, want %s", stored.CreatedAt(), base.UTC())
	}
}

func TestAuthenticateUsesStoredRolesForExistingUser(t *testing.T) {
	users := newFakeUsers()
	stored, err := user.New("user-stored", "static", "alice", "", "", nil, base)
	if err != nil {
		t.Fatalf("build stored user: %v", err)
	}
	users.bySubject[key("static", "alice")] = stored
	users.byID[stored.ID()] = stored

	// The token claims the author role, but the stored user only has student.
	verifier := &fakeVerifier{identity: outbound.VerifiedIdentity{Provider: "static", Subject: "alice", Roles: []string{"author"}}}
	uc := authuc.NewAuthenticate(verifier, users, &fakeIDs{}, func() time.Time { return base })

	identity, err := uc.Authenticate(context.Background(), "token")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if identity.UserID != "user-stored" {
		t.Fatalf("user id = %q, want user-stored", identity.UserID)
	}
	if identity.HasRole(inbound.RoleAuthor) {
		t.Fatalf("roles = %v, stored roles must win over token claims", identity.Roles)
	}
	if users.creates != 0 {
		t.Fatalf("create calls = %d, want 0 for an existing user", users.creates)
	}
}

func TestAuthenticateRejectsDisabledUser(t *testing.T) {
	users := newFakeUsers()
	disabled, err := user.Restore("user-1", "static", "alice", "", "", user.StatusDisabled, []user.Role{user.RoleStudent}, base, base)
	if err != nil {
		t.Fatalf("build disabled user: %v", err)
	}
	users.bySubject[key("static", "alice")] = disabled
	verifier := &fakeVerifier{identity: outbound.VerifiedIdentity{Provider: "static", Subject: "alice"}}
	uc := authuc.NewAuthenticate(verifier, users, &fakeIDs{}, func() time.Time { return base })

	_, err = uc.Authenticate(context.Background(), "token")
	wantKind(t, err, customerrors.KindForbidden)
	wantCode(t, err, "user_disabled")
}

func TestAuthenticateRejectsInvalidCredential(t *testing.T) {
	verifier := &fakeVerifier{err: outbound.ErrInvalidCredential}
	uc := authuc.NewAuthenticate(verifier, newFakeUsers(), &fakeIDs{}, func() time.Time { return base })

	_, err := uc.Authenticate(context.Background(), "wrong")
	wantKind(t, err, customerrors.KindUnauthorized)
	wantCode(t, err, "invalid_token")
}

func TestAuthenticateRejectsEmptyCredential(t *testing.T) {
	uc := authuc.NewAuthenticate(&fakeVerifier{}, newFakeUsers(), &fakeIDs{}, func() time.Time { return base })

	_, err := uc.Authenticate(context.Background(), "   ")
	wantKind(t, err, customerrors.KindUnauthorized)
	wantCode(t, err, "authentication_required")
}

func TestAuthenticateKeepsVerifierCause(t *testing.T) {
	cause := errors.New("provider is down")
	verifier := &fakeVerifier{err: cause}
	uc := authuc.NewAuthenticate(verifier, newFakeUsers(), &fakeIDs{}, func() time.Time { return base })

	_, err := uc.Authenticate(context.Background(), "token")
	wantKind(t, err, customerrors.KindInternal)
	wantCode(t, err, "authentication_failed")
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestAuthenticateKeepsUserRepositoryCause(t *testing.T) {
	cause := errors.New("connection refused")
	users := newFakeUsers()
	users.findErr = cause
	verifier := &fakeVerifier{identity: outbound.VerifiedIdentity{Provider: "static", Subject: "alice"}}
	uc := authuc.NewAuthenticate(verifier, users, &fakeIDs{}, func() time.Time { return base })

	_, err := uc.Authenticate(context.Background(), "token")
	wantKind(t, err, customerrors.KindInternal)
	wantCode(t, err, "user_load_failed")
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestAuthenticateKeepsIDGeneratorCause(t *testing.T) {
	cause := errors.New("random source failed")
	verifier := &fakeVerifier{identity: outbound.VerifiedIdentity{Provider: "static", Subject: "alice"}}
	uc := authuc.NewAuthenticate(verifier, newFakeUsers(), &fakeIDs{err: cause}, func() time.Time { return base })

	_, err := uc.Authenticate(context.Background(), "token")
	wantKind(t, err, customerrors.KindInternal)
	wantCode(t, err, "user_id_generation_failed")
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

// TestAuthenticateReloadsAfterConcurrentCreate covers the race where two
// first requests of one user create the same row. The loser re-reads the
// stored user instead of failing.
func TestAuthenticateReloadsAfterConcurrentCreate(t *testing.T) {
	users := newFakeUsers()
	existing, err := user.New("user-winner", "static", "alice", "", "", []user.Role{user.RoleAuthor}, base)
	if err != nil {
		t.Fatalf("build existing user: %v", err)
	}

	verifier := &fakeVerifier{identity: outbound.VerifiedIdentity{Provider: "static", Subject: "alice"}}
	// The first lookup misses, the create hits the unique constraint, and the
	// second lookup finds the winner's row.
	racers := &racingUsers{fakeUsers: users, existing: existing}

	uc := authuc.NewAuthenticate(verifier, racers, &fakeIDs{}, func() time.Time { return base })
	identity, err := uc.Authenticate(context.Background(), "token")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if identity.UserID != "user-winner" {
		t.Fatalf("user id = %q, want user-winner", identity.UserID)
	}
	if !identity.HasRole(inbound.RoleAuthor) {
		t.Fatalf("roles = %v, want the winner's stored author role", identity.Roles)
	}
}

type racingUsers struct {
	*fakeUsers
	existing user.User
	finds    int
}

func (r *racingUsers) FindByProviderSubject(_ context.Context, provider, subject string) (user.User, error) {
	r.finds++
	if r.finds == 1 {
		return user.User{}, outbound.ErrUserNotFound
	}
	r.fakeUsers.bySubject[key(provider, subject)] = r.existing
	return r.existing, nil
}

func (r *racingUsers) Create(_ context.Context, _ user.User) error {
	return outbound.ErrUserConflict
}
