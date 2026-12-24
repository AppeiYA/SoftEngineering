package user_test

import (
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/user"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

var base = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", code)
	}
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %s, want %s (error: %v)", got, code, err)
	}
}

func TestNewUserGetsStudentRoleByDefault(t *testing.T) {
	u, err := user.New("user-1", " static ", " alice ", "alice@example.com", " Alice ", nil, base)
	if err != nil {
		t.Fatalf("new user: %v", err)
	}
	if u.ID() != "user-1" || u.Provider() != "static" || u.Subject() != "alice" {
		t.Fatalf("user = %+v, want trimmed identity", u)
	}
	if u.Status() != user.StatusActive || !u.IsActive() {
		t.Fatalf("status = %q, want active", u.Status())
	}
	if !u.HasRole(user.RoleStudent) {
		t.Fatal("new user must hold the student role")
	}
	if u.HasRole(user.RoleAuthor) {
		t.Fatal("new user must not hold the author role by default")
	}
	if len(u.Roles()) != 1 {
		t.Fatalf("roles = %v, want only student", u.Roles())
	}
}

func TestNewUserKeepsValidRolesOnce(t *testing.T) {
	u, err := user.New("user-1", "static", "alice", "", "", []user.Role{user.RoleAuthor, user.RoleAuthor}, base)
	if err != nil {
		t.Fatalf("new user: %v", err)
	}
	if len(u.Roles()) != 2 {
		t.Fatalf("roles = %v, want student and author", u.Roles())
	}
	if !u.HasRole(user.RoleStudent) || !u.HasRole(user.RoleAuthor) {
		t.Fatalf("roles = %v, want student and author", u.Roles())
	}
}

func TestNewUserRejectsBadInput(t *testing.T) {
	cases := []struct {
		name    string
		id      string
		provi   string
		subject string
		roles   []user.Role
		now     time.Time
		code    string
	}{
		{name: "empty id", provi: "static", subject: "alice", now: base, code: "user_id_invalid"},
		{name: "empty provider", id: "user-1", subject: "alice", now: base, code: "user_provider_invalid"},
		{name: "empty subject", id: "user-1", provi: "static", now: base, code: "user_subject_invalid"},
		{name: "zero time", id: "user-1", provi: "static", subject: "alice", code: "user_timestamp_invalid"},
		{name: "unknown role", id: "user-1", provi: "static", subject: "alice", roles: []user.Role{"admin2"}, now: base, code: "user_role_invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := user.New(tc.id, tc.provi, tc.subject, "", "", tc.roles, tc.now)
			wantCode(t, err, tc.code)
		})
	}
}

func TestRestoreTakesRolesAsStored(t *testing.T) {
	u, err := user.Restore("user-1", "static", "alice", "alice@example.com", "Alice", user.StatusDisabled, []user.Role{user.RoleStudent, user.RoleAuthor}, base, base)
	if err != nil {
		t.Fatalf("restore user: %v", err)
	}
	if u.IsActive() {
		t.Fatal("disabled user must not be active")
	}
	if !u.HasRole(user.RoleAuthor) || len(u.Roles()) != 2 {
		t.Fatalf("roles = %v, want student and author", u.Roles())
	}
}

func TestRestoreRejectsBadState(t *testing.T) {
	cases := []struct {
		name   string
		status user.Status
		roles  []user.Role
		code   string
	}{
		{name: "unknown status", status: user.Status("archived"), code: "user_invalid_state"},
		{name: "unknown role", status: user.StatusActive, roles: []user.Role{"root"}, code: "user_invalid_state"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := user.Restore("user-1", "static", "alice", "", "", tc.status, tc.roles, base, base)
			wantCode(t, err, tc.code)
		})
	}
}
