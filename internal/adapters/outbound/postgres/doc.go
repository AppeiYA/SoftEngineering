// Package postgres holds the PostgreSQL implementations of the outbound
// ports: the course repository and the connection pool helper.
//
// The package owns all SQL. The domain, the ports and the use cases hold no
// database type, no database tag and no query.
//
// A course and its chapters live in two tables. Writes cover both tables in
// one transaction. Reads run in one read-only REPEATABLE READ transaction, so
// the course row and the chapter rows come from the same snapshot.
//
// Update keeps the stored row only while its version still equals the version
// the caller loaded. A mismatch returns outbound.ErrCourseConflict and rolls
// back the whole transaction.
package postgres
