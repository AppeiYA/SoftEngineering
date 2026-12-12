// Package health holds the health domain model: the states a service can
// report and the rules that make a health report valid.
//
// This package must not import web frameworks, database drivers or any other
// infrastructure. It only depends on the Go standard library.
package health

import (
	"errors"
	"strings"
	"time"
)

// Status is the state of the service.
type Status string

const (
	// StatusUp means the service can serve requests.
	StatusUp Status = "up"
	// StatusDown means the service cannot serve requests.
	StatusDown Status = "down"
)

// Valid reports whether the status is a known value.
func (s Status) Valid() bool {
	return s == StatusUp || s == StatusDown
}

var (
	// ErrEmptyServiceName is returned when a report has no service name.
	ErrEmptyServiceName = errors.New("health: service name is empty")
	// ErrInvalidStatus is returned when a report has an unknown status.
	ErrInvalidStatus = errors.New("health: invalid status")
	// ErrInvalidTime is returned when the check time is before the start time.
	ErrInvalidTime = errors.New("health: check time is before start time")
)

// Report is the result of one health check.
type Report struct {
	Status    Status
	Service   string
	Version   string
	StartedAt time.Time
	CheckedAt time.Time
}

// NewReport builds an "up" report and applies the domain rules.
func NewReport(service, version string, startedAt, checkedAt time.Time) (Report, error) {
	if strings.TrimSpace(service) == "" {
		return Report{}, ErrEmptyServiceName
	}
	if checkedAt.Before(startedAt) {
		return Report{}, ErrInvalidTime
	}

	report := Report{
		Status:    StatusUp,
		Service:   service,
		Version:   version,
		StartedAt: startedAt,
		CheckedAt: checkedAt,
	}
	if !report.Status.Valid() {
		return Report{}, ErrInvalidStatus
	}
	return report, nil
}

// Uptime is the time between the start of the service and the check.
func (r Report) Uptime() time.Duration {
	return r.CheckedAt.Sub(r.StartedAt)
}
