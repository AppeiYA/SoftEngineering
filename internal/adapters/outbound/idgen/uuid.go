// Package idgen holds the identifier generators of the outbound adapters.
package idgen

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// UUIDGenerator returns random version 4 UUIDs. It holds no state.
type UUIDGenerator struct{}

var _ outbound.IDGenerator = (*UUIDGenerator)(nil)

// NewUUIDGenerator builds the generator.
func NewUUIDGenerator() *UUIDGenerator {
	return &UUIDGenerator{}
}

// NewID returns a new UUID v4 as a 36 character string, which fits the ID
// rules of the domain. A cancelled context stops the call.
func (g *UUIDGenerator) NewID(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	id, err := uuid.NewRandom()
	if err != nil {
		return "", fmt.Errorf("idgen: new uuid: %w", err)
	}
	return id.String(), nil
}
