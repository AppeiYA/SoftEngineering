package inbound

// Role is an application role that the use cases check.
type Role string

const (
	// RoleStudent is the default role of every new user.
	RoleStudent Role = "student"
	// RoleAuthor can create and manage own courses and lessons.
	RoleAuthor Role = "author"
	// RoleAdmin is reserved for moderation and user management.
	RoleAdmin Role = "admin"
)

// Identity is the verified caller of a use case. Handlers fill it from the
// verified credential. It holds the internal user ID and the roles stored for
// that user. It never holds credentials, tokens or provider types.
type Identity struct {
	UserID string
	Roles  []Role
}

// HasRole reports whether the caller holds the role.
func (i Identity) HasRole(role Role) bool {
	for _, have := range i.Roles {
		if have == role {
			return true
		}
	}
	return false
}
