package db

import (
	"errors"
)

// ErrDatabaseMaintenance indicates writes are gated after a structured
// database-integrity anomaly.
var ErrDatabaseMaintenance = errors.New("db: database is in maintenance mode")

type numericErrorCoder interface {
	Code() int
}

// IsDatabaseAnomaly classifies only typed SQLite primary result codes listed
// by AI.md. Error text and query parameter values are never inspected.
func IsDatabaseAnomaly(err error) bool {
	var coded numericErrorCoder
	if !errors.As(err, &coded) {
		return false
	}
	switch coded.Code() & 0xff {
	case 10, 11, 26:
		return true
	default:
		return false
	}
}
