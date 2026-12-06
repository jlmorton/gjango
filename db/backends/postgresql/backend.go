// Package postgresql implements the Django 5.2 PostgreSQL database backend for gjango
// using github.com/jackc/pgx/v5/stdlib.
package postgresql

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// Compile-time interface satisfaction check.
var _ backend.Backend = (*PostgresBackend)(nil)

// PostgresBackend implements backend.Backend for PostgreSQL via jackc/pgx/v5/stdlib.
type PostgresBackend struct{}

// New returns a new PostgresBackend instance.
func New() *PostgresBackend {
	return &PostgresBackend{}
}

// Vendor returns "postgresql".
func (*PostgresBackend) Vendor() string {
	return "postgresql"
}

// DisplayName returns "PostgreSQL".
func (*PostgresBackend) DisplayName() string {
	return "PostgreSQL"
}

// Open opens and configures a *sql.DB pool for the given PostgreSQL DSN.
// If the DSN does not explicitly specify a TimeZone runtime parameter, UTC is configured
// by default to match Django's USE_TZ behavior.
func (b *PostgresBackend) Open(dsn string) (*sql.DB, error) {
	if strings.HasPrefix(dsn, "registeredConnConfig") {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, b.TranslateError(err)
		}
		return db, nil
	}

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, b.TranslateError(err)
	}
	if !strings.Contains(strings.ToLower(dsn), "default_query_exec_mode") {
		cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	}
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = make(map[string]string)
	}
	if !hasTimeZoneParam(cfg.RuntimeParams) {
		cfg.RuntimeParams["TimeZone"] = "UTC"
	}
	return stdlib.OpenDB(*cfg), nil
}

func hasTimeZoneParam(params map[string]string) bool {
	for k, v := range params {
		if strings.EqualFold(k, "TimeZone") && v != "" {
			return true
		}
	}
	return false
}

// Operations returns the PostgreSQL SQL generation and value adaptation operations.
func (*PostgresBackend) Operations() backend.Operations {
	return PostgresOperations{}
}

// Features returns the PostgreSQL backend capability flags.
func (*PostgresBackend) Features() backend.Features {
	return NewFeatures()
}

// SchemaEditor constructs a PostgreSQL SchemaEditor bound to exec.
func (*PostgresBackend) SchemaEditor(exec backend.Executor) backend.SchemaEditor {
	return NewSchemaEditor(exec)
}

// Introspection constructs a PostgreSQL Introspection helper bound to exec.
func (*PostgresBackend) Introspection(exec backend.Executor) backend.Introspection {
	return NewIntrospection(exec)
}

// TranslateError maps a pgx/pgconn error into the dberr exception hierarchy.
func (*PostgresBackend) TranslateError(err error) error {
	return translatePostgresError(err)
}

func translatePostgresError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, dberr.ErrError) {
		return err
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return dberr.NewDatabaseError(err.Error(), err)
	}

	msg := pgErr.Error()
	if msg == "" {
		msg = err.Error()
	}

	code := pgErr.SQLState()
	if code == "" {
		code = pgErr.Code
	}
	class := ""
	if len(code) >= 2 {
		class = strings.ToUpper(code[:2])
	}

	switch class {
	case "23":
		return dberr.NewIntegrityError(msg, err)
	case "22":
		return dberr.NewDataError(msg, err)
	case "42":
		return dberr.NewProgrammingError(msg, err)
	case "08", "57", "40", "53", "55":
		return dberr.NewOperationalError(msg, err)
	case "0A":
		return dberr.NewNotSupportedError(msg, err)
	default:
		return dberr.NewDatabaseError(msg, err)
	}
}
