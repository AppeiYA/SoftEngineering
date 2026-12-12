package outbound

import "context"

// IDGenerator makes new identifiers for courses and chapters. The domain
// checks the format of an ID; the generator only makes it.
type IDGenerator interface {
	NewID(ctx context.Context) (string, error)
}
