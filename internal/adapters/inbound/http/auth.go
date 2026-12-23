package http

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// identityLocalKey is the Fiber local that holds the verified caller. Only
// this middleware writes it and only the handlers behind it read it.
const identityLocalKey = "auth.identity"

// authenticate requires an Authorization Bearer token on the route, turns the
// token into a verified identity through the inbound Authenticator port and
// stores that identity on the request. A missing or malformed header returns
// 401 authentication_required; an invalid token returns 401 invalid_token.
func authenticate(authenticator inbound.Authenticator) fiber.Handler {
	return func(c fiber.Ctx) error {
		header := strings.TrimSpace(c.Get(fiber.HeaderAuthorization))
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			return customerrors.Unauthorized("authentication_required", "send an Authorization Bearer token")
		}

		identity, err := authenticator.Authenticate(c.Context(), parts[1])
		if err != nil {
			return err
		}
		c.Locals(identityLocalKey, identity)
		return c.Next()
	}
}

// callerIdentity returns the verified caller that the middleware stored. A
// route behind the middleware always has one; a missing value is a
// programming error, so it is refused as unauthorized instead of falling
// through with an empty identity.
func callerIdentity(c fiber.Ctx) (inbound.Identity, error) {
	identity, ok := c.Locals(identityLocalKey).(inbound.Identity)
	if !ok || identity.UserID == "" {
		return inbound.Identity{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	return identity, nil
}
