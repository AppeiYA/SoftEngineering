package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/domain/user"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func TestUserRepositoryCreateAndFind(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := postgres.NewUserRepository(pool)

	created, err := user.New("user-1", "static", "alice", "alice@example.com", "Alice", []user.Role{user.RoleAuthor}, testBase)
	if err != nil {
		t.Fatalf("build user: %v", err)
	}
	if err := repo.Create(ctx, created); err != nil {
		t.Fatalf("create user: %v", err)
	}

	bySubject, err := repo.FindByProviderSubject(ctx, "static", "alice")
	if err != nil {
		t.Fatalf("find by subject: %v", err)
	}
	if bySubject.ID() != "user-1" || bySubject.Email() != "alice@example.com" || bySubject.DisplayName() != "Alice" {
		t.Fatalf("found user = %+v, want alice fields", bySubject)
	}
	if !bySubject.IsActive() || !bySubject.HasRole(user.RoleStudent) || !bySubject.HasRole(user.RoleAuthor) || len(bySubject.Roles()) != 2 {
		t.Fatalf("roles = %v status = %q, want active with student and author", bySubject.Roles(), bySubject.Status())
	}
	if !bySubject.CreatedAt().Equal(testBase) || !bySubject.UpdatedAt().Equal(testBase) {
		t.Fatalf("times = %s/%s, want %s", bySubject.CreatedAt(), bySubject.UpdatedAt(), testBase)
	}

	byID, err := repo.FindByID(ctx, "user-1")
	if err != nil {
		t.Fatalf("find by id: %v", err)
	}
	if byID.Subject() != "alice" {
		t.Fatalf("subject = %q, want alice", byID.Subject())
	}
}

func TestUserRepositoryCreateRejectsDuplicates(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := postgres.NewUserRepository(pool)

	first, err := user.New("user-1", "static", "alice", "", "", nil, testBase)
	if err != nil {
		t.Fatalf("build first user: %v", err)
	}
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("create first user: %v", err)
	}

	sameSubject, err := user.New("user-2", "static", "alice", "", "", nil, testBase)
	if err != nil {
		t.Fatalf("build user with same subject: %v", err)
	}
	if err := repo.Create(ctx, sameSubject); !errors.Is(err, outbound.ErrUserConflict) {
		t.Fatalf("duplicate subject error = %v, want ErrUserConflict", err)
	}

	sameID, err := user.New("user-1", "static", "bob", "", "", nil, testBase)
	if err != nil {
		t.Fatalf("build user with same id: %v", err)
	}
	if err := repo.Create(ctx, sameID); !errors.Is(err, outbound.ErrUserConflict) {
		t.Fatalf("duplicate id error = %v, want ErrUserConflict", err)
	}

	// The failed creates must not leave role rows behind.
	var userRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE id = 'user-2'").Scan(&userRows); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if userRows != 0 {
		t.Fatalf("user-2 rows = %d, want 0 after a refused create", userRows)
	}
}

func TestUserRepositoryFindMissing(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewUserRepository(pool)
	ctx := context.Background()

	if _, err := repo.FindByID(ctx, "missing"); !errors.Is(err, outbound.ErrUserNotFound) {
		t.Fatalf("find missing id error = %v, want ErrUserNotFound", err)
	}
	if _, err := repo.FindByProviderSubject(ctx, "static", "missing"); !errors.Is(err, outbound.ErrUserNotFound) {
		t.Fatalf("find missing subject error = %v, want ErrUserNotFound", err)
	}
}

func TestUserRepositoryRestoresDisabledUser(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := postgres.NewUserRepository(pool)

	disabled, err := user.Restore("user-off", "static", "blocked", "", "", user.StatusDisabled, []user.Role{user.RoleStudent}, testBase, testBase)
	if err != nil {
		t.Fatalf("build disabled user: %v", err)
	}
	if err := repo.Create(ctx, disabled); err != nil {
		t.Fatalf("create disabled user: %v", err)
	}

	stored, err := repo.FindByID(ctx, "user-off")
	if err != nil {
		t.Fatalf("find disabled user: %v", err)
	}
	if stored.IsActive() || stored.Status() != user.StatusDisabled {
		t.Fatalf("status = %q, want disabled", stored.Status())
	}
}
