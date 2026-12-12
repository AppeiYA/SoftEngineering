// Package postgres will hold the PostgreSQL implementations of the outbound
// ports: repositories, transactions and database helpers.
//
// It is empty on purpose. The foundation milestone adds no database
// operations. When a repository port exists in internal/ports/outbound, its
// PostgreSQL adapter belongs here and must satisfy that interface.
package postgres
