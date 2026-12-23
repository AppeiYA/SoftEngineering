package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/seplatform/backend/internal/domain/user"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// UserRepository is the PostgreSQL implementation of outbound.UserRepository.
// A user row and its role rows are written in one transaction and loaded from
// one read-only REPEATABLE READ snapshot.
type UserRepository struct {
	db DB
}

var _ outbound.UserRepository = (*UserRepository)(nil)

// NewUserRepository builds the adapter around a database handle.
func NewUserRepository(db DB) *UserRepository {
	return &UserRepository{db: db}
}

const insertUserSQL = `
INSERT INTO users (id, provider, subject, email, display_name, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

const insertUserRoleSQL = `
INSERT INTO user_roles (user_id, role)
VALUES ($1, $2)`

const selectUserBySubjectSQL = `
SELECT id, provider, subject, email, display_name, status, created_at, updated_at
  FROM users
 WHERE provider = $1 AND subject = $2`

const selectUserByIDSQL = `
SELECT id, provider, subject, email, display_name, status, created_at, updated_at
  FROM users
 WHERE id = $1`

const selectUserRolesSQL = `
SELECT role
  FROM user_roles
 WHERE user_id = $1
 ORDER BY role`

// Create inserts the user and its roles in one transaction. A duplicate
// provider subject or ID returns outbound.ErrUserConflict.
func (r *UserRepository) Create(ctx context.Context, u user.User) error {
	return r.writeTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertUserSQL,
			u.ID(),
			u.Provider(),
			u.Subject(),
			u.Email(),
			u.DisplayName(),
			string(u.Status()),
			u.CreatedAt(),
			u.UpdatedAt(),
		)
		if err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("postgres: insert user %q: %w", u.ID(), outbound.ErrUserConflict)
			}
			return fmt.Errorf("postgres: insert user %q: %w", u.ID(), err)
		}

		for _, role := range u.Roles() {
			if _, err := tx.Exec(ctx, insertUserRoleSQL, u.ID(), string(role)); err != nil {
				if isUniqueViolation(err) {
					return fmt.Errorf("postgres: insert role %q of user %q: %w", role, u.ID(), outbound.ErrUserConflict)
				}
				return fmt.Errorf("postgres: insert role %q of user %q: %w", role, u.ID(), err)
			}
		}
		return nil
	})
}

// FindByProviderSubject loads the user linked to a provider subject. A
// missing row returns outbound.ErrUserNotFound.
func (r *UserRepository) FindByProviderSubject(ctx context.Context, provider, subject string) (user.User, error) {
	return r.findOne(ctx, selectUserBySubjectSQL, provider, subject)
}

// FindByID loads one user by internal ID. A missing row returns
// outbound.ErrUserNotFound.
func (r *UserRepository) FindByID(ctx context.Context, id string) (user.User, error) {
	return r.findOne(ctx, selectUserByIDSQL, id)
}

func (r *UserRepository) findOne(ctx context.Context, query string, args ...any) (user.User, error) {
	var found user.User

	err := readTx(ctx, r.db, func(tx pgx.Tx) error {
		var row userRow
		row, err := scanUser(tx.QueryRow(ctx, query, args...))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrUserNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select user: %w", err)
		}

		roles, err := queryUserRoles(ctx, tx, row.id)
		if err != nil {
			return err
		}

		u, err := user.Restore(
			row.id,
			row.provider,
			row.subject,
			row.email,
			row.displayName,
			user.Status(row.status),
			roles,
			row.createdAt,
			row.updatedAt,
		)
		if err != nil {
			return fmt.Errorf("postgres: user %q: %w", row.id, err)
		}
		found = u
		return nil
	})
	if err != nil {
		return user.User{}, err
	}
	return found, nil
}

type userRow struct {
	id          string
	provider    string
	subject     string
	email       string
	displayName string
	status      string
	createdAt   time.Time
	updatedAt   time.Time
}

func scanUser(row rowScanner) (userRow, error) {
	var u userRow
	err := row.Scan(&u.id, &u.provider, &u.subject, &u.email, &u.displayName, &u.status, &u.createdAt, &u.updatedAt)
	return u, err
}

func queryUserRoles(ctx context.Context, tx pgx.Tx, userID string) ([]user.Role, error) {
	rows, err := tx.Query(ctx, selectUserRolesSQL, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select roles of user %q: %w", userID, err)
	}
	defer rows.Close()

	roles := make([]user.Role, 0, 2)
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, fmt.Errorf("postgres: scan role of user %q: %w", userID, err)
		}
		roles = append(roles, user.Role(role))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read roles of user %q: %w", userID, err)
	}
	return roles, nil
}

func (r *UserRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
