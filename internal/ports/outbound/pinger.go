package outbound

import "context"

// Pinger checks that a dependency answers. A PostgreSQL connection pool
// implements it.
type Pinger interface {
	Ping(ctx context.Context) error
}
