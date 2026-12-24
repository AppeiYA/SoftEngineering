// Package user holds the internal user identity and the role rules.
//
// A user is the stable internal identity of a person. An authentication
// provider subject is mapped to one user. Roles are stored per user and
// checked by the application layer.
//
// The package imports only the standard library, strings, time and
// internal/shared/customerrors. It has no JSON or database tags and no
// framework or provider code.
package user

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes          = 100
	maxProviderRunes    = 100
	maxSubjectRunes     = 255
	maxEmailRunes       = 320
	maxDisplayNameRunes = 200
)

// Role is one application role. The set is closed.
type Role string

const (
	// RoleStudent is the default role of every new user.
	RoleStudent Role = "student"
	// RoleAuthor can create and manage own courses and lessons.
	RoleAuthor Role = "author"
	// RoleAdmin is reserved for later moderation and user management.
	RoleAdmin Role = "admin"
)

// Valid reports whether the role is a known value.
func (r Role) Valid() bool {
	return r == RoleStudent || r == RoleAuthor || r == RoleAdmin
}

// Status is the state of the account.
type Status string

const (
	// StatusActive means the user may use the application.
	StatusActive Status = "active"
	// StatusDisabled means the user is blocked.
	StatusDisabled Status = "disabled"
)

// Valid reports whether the status is a known value.
func (s Status) Valid() bool {
	return s == StatusActive || s == StatusDisabled
}

// User is one internal user with the roles stored for that user.
type User struct {
	id          string
	provider    string
	subject     string
	email       string
	displayName string
	status      Status
	roles       []Role
	createdAt   time.Time
	updatedAt   time.Time
}

// New builds a new active user. The provider subject is trimmed and must be
// set. Every new user gets the student role; any other valid role is added
// once. Unknown role values are refused.
func New(id, provider, subject, email, displayName string, roles []Role, now time.Time) (User, error) {
	id, err := normalizeID(id)
	if err != nil {
		return User{}, err
	}
	provider = strings.TrimSpace(provider)
	if provider == "" || utf8.RuneCountInString(provider) > maxProviderRunes {
		return User{}, customerrors.Invalid("user_provider_invalid", "user provider must be 1 to 100 characters")
	}
	subject = strings.TrimSpace(subject)
	if subject == "" || utf8.RuneCountInString(subject) > maxSubjectRunes {
		return User{}, customerrors.Invalid("user_subject_invalid", "user subject must be 1 to 255 characters")
	}
	email = strings.TrimSpace(email)
	if utf8.RuneCountInString(email) > maxEmailRunes {
		return User{}, customerrors.Invalid("user_email_invalid", "user email must be at most 320 characters")
	}
	displayName = strings.TrimSpace(displayName)
	if utf8.RuneCountInString(displayName) > maxDisplayNameRunes {
		return User{}, customerrors.Invalid("user_display_name_invalid", "user display name must be at most 200 characters")
	}
	if now.IsZero() {
		return User{}, customerrors.Invalid("user_timestamp_invalid", "user create time must be set")
	}

	normalized, err := normalizeRoles(roles)
	if err != nil {
		return User{}, err
	}
	if !hasRole(normalized, RoleStudent) {
		normalized = append([]Role{RoleStudent}, normalized...)
	}

	return User{
		id:          id,
		provider:    provider,
		subject:     subject,
		email:       email,
		displayName: displayName,
		status:      StatusActive,
		roles:       normalized,
		createdAt:   now.UTC(),
		updatedAt:   now.UTC(),
	}, nil
}

// Restore rebuilds a stored user and checks every rule. Bad stored data is
// rejected with an internal error.
func Restore(id, provider, subject, email, displayName string, status Status, roles []Role, createdAt, updatedAt time.Time) (User, error) {
	if _, err := normalizeID(id); err != nil {
		return User{}, customerrors.Internal("user_invalid_state", "stored user has an invalid id")
	}
	if strings.TrimSpace(provider) == "" || strings.TrimSpace(subject) == "" {
		return User{}, customerrors.Internal("user_invalid_state", "stored user has no provider subject")
	}
	if !status.Valid() {
		return User{}, customerrors.Internal("user_invalid_state", "stored user has an unknown status")
	}
	if createdAt.IsZero() || updatedAt.IsZero() || updatedAt.Before(createdAt) {
		return User{}, customerrors.Internal("user_invalid_state", "stored user has invalid times")
	}

	normalized, err := normalizeRoles(roles)
	if err != nil {
		return User{}, customerrors.Internal("user_invalid_state", "stored user has an unknown role")
	}

	return User{
		id:          strings.TrimSpace(id),
		provider:    strings.TrimSpace(provider),
		subject:     strings.TrimSpace(subject),
		email:       strings.TrimSpace(email),
		displayName: strings.TrimSpace(displayName),
		status:      status,
		roles:       normalized,
		createdAt:   createdAt.UTC(),
		updatedAt:   updatedAt.UTC(),
	}, nil
}

func normalizeID(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return "", customerrors.Invalid("user_id_invalid", "user id must be 1 to 100 characters")
	}
	return value, nil
}

func normalizeRoles(roles []Role) ([]Role, error) {
	out := make([]Role, 0, len(roles))
	for _, role := range roles {
		if !role.Valid() {
			return nil, customerrors.Invalid("user_role_invalid", "user role is not known")
		}
		if hasRole(out, role) {
			continue
		}
		out = append(out, role)
	}
	return out, nil
}

func hasRole(roles []Role, want Role) bool {
	for _, role := range roles {
		if role == want {
			return true
		}
	}
	return false
}

// ID returns the internal user ID.
func (u User) ID() string { return u.id }

// Provider returns the authentication provider name.
func (u User) Provider() string { return u.provider }

// Subject returns the provider subject.
func (u User) Subject() string { return u.subject }

// Email returns the stored email.
func (u User) Email() string { return u.email }

// DisplayName returns the stored display name.
func (u User) DisplayName() string { return u.displayName }

// Status returns the account status.
func (u User) Status() Status { return u.status }

// IsActive reports whether the account may use the application.
func (u User) IsActive() bool { return u.status == StatusActive }

// Roles returns a copy of the stored roles.
func (u User) Roles() []Role {
	out := make([]Role, len(u.roles))
	copy(out, u.roles)
	return out
}

// HasRole reports whether the user holds the role.
func (u User) HasRole(role Role) bool { return hasRole(u.roles, role) }

// CreatedAt returns the create time.
func (u User) CreatedAt() time.Time { return u.createdAt }

// UpdatedAt returns the last change time.
func (u User) UpdatedAt() time.Time { return u.updatedAt }
