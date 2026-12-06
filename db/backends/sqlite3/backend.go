package sqlite3

import (
	"database/sql"
	"errors"
	"strings"

	sqlite3 "github.com/mattn/go-sqlite3"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
)

// Compile-time interface satisfaction check.
var _ backend.Backend = (*SQLiteBackend)(nil)

// SQLiteBackend implements backend.Backend for SQLite3 via mattn/go-sqlite3.
type SQLiteBackend struct{}

// New returns a new SQLiteBackend instance.
func New() *SQLiteBackend {
	return &SQLiteBackend{}
}

// Vendor returns "sqlite".
func (*SQLiteBackend) Vendor() string {
	return "sqlite"
}

// DisplayName returns "SQLite".
func (*SQLiteBackend) DisplayName() string {
	return "SQLite"
}

// Open opens and configures a *sql.DB pool for the given SQLite DSN.
// For unshared in-memory databases, MaxOpenConns and MaxIdleConns are pinned to 1
// so database state is never lost across pool connections.
func (b *SQLiteBackend) Open(dsn string) (*sql.DB, error) {
	EnsureDriverRegistered()
	if dsn == "" {
		dsn = ":memory:"
	}

	db, err := sql.Open(DriverName, dsn)
	if err != nil {
		return nil, b.TranslateError(err)
	}

	if isUnsharedMemoryDSN(dsn) {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxIdleTime(0)
		db.SetConnMaxLifetime(0)
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, b.TranslateError(err)
	}

	return db, nil
}

func isUnsharedMemoryDSN(dsn string) bool {
	if dsn == ":memory:" {
		return true
	}
	lower := strings.ToLower(dsn)
	if strings.Contains(lower, "cache=shared") {
		return false
	}
	return strings.HasPrefix(lower, "file::memory:") || strings.Contains(lower, "mode=memory")
}

// Operations returns the SQLite3 SQL generation and value adaptation operations.
func (*SQLiteBackend) Operations() backend.Operations {
	return SQLiteOperations{}
}

// Features returns the SQLite3 backend capability flags.
func (*SQLiteBackend) Features() backend.Features {
	return NewFeatures()
}

// SchemaEditor constructs a SQLite3 SchemaEditor bound to exec.
func (*SQLiteBackend) SchemaEditor(exec backend.Executor) backend.SchemaEditor {
	return NewSchemaEditor(exec)
}

// Introspection constructs a SQLite3 Introspection helper bound to exec.
func (*SQLiteBackend) Introspection(exec backend.Executor) backend.Introspection {
	return NewIntrospection(exec)
}

// TranslateError maps a mattn/go-sqlite3 error into the dberr exception hierarchy.
func (*SQLiteBackend) TranslateError(err error) error {
	return translateSQLiteError(err)
}

func translateSQLiteError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, dberr.ErrError) {
		return err
	}

	var se sqlite3.Error
	if !errors.As(err, &se) {
		return dberr.NewDatabaseError(err.Error(), err)
	}

	msg := se.Error()
	switch se.Code {
	case sqlite3.ErrConstraint:
		return dberr.NewIntegrityError(msg, err)
	case sqlite3.ErrBusy,
		sqlite3.ErrLocked,
		sqlite3.ErrCantOpen,
		sqlite3.ErrIoErr,
		sqlite3.ErrReadonly,
		sqlite3.ErrFull,
		sqlite3.ErrProtocol,
		sqlite3.ErrInterrupt,
		sqlite3.ErrPerm,
		sqlite3.ErrCorrupt,
		sqlite3.ErrNotADB,
		sqlite3.ErrAuth,
		sqlite3.ErrNomem:
		return dberr.NewOperationalError(msg, err)
	case sqlite3.ErrTooBig, sqlite3.ErrRange, sqlite3.ErrMismatch:
		return dberr.NewDataError(msg, err)
	case sqlite3.ErrMisuse:
		return dberr.NewProgrammingError(msg, err)
	case sqlite3.ErrInternal, sqlite3.ErrFormat, sqlite3.ErrSchema:
		return dberr.NewInternalError(msg, err)
	case sqlite3.ErrError:
		lower := strings.ToLower(msg)
		for _, kw := range []string{
			"syntax error",
			"no such table",
			"no such column",
			"no such function",
			"no such index",
			"ambiguous column",
			"has no column named",
			"wrong number of arguments",
			"incomplete input",
		} {
			if strings.Contains(lower, kw) {
				return dberr.NewProgrammingError(msg, err)
			}
		}
		return dberr.NewOperationalError(msg, err)
	default:
		return dberr.NewDatabaseError(msg, err)
	}
}
