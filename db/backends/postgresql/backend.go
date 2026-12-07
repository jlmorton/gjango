// Package postgresql implements the Django 5.2 PostgreSQL database backend for gjango
// using github.com/jackc/pgx/v5/stdlib.
package postgresql

import (
	"database/sql"
	"errors"
	"fmt"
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

// GetConnectionParams validates Django PostgreSQL settings_dict and returns connection params,
// matching Django 5.2's postgresql/base.py get_connection_params().
func (*PostgresBackend) GetConnectionParams(settings map[string]any) (map[string]any, error) {
	connParams := make(map[string]any)
	options, _ := settings["OPTIONS"].(map[string]any)
	service, _ := options["service"].(string)

	nameRaw, hasName := settings["NAME"]
	nameStr, isStr := nameRaw.(string)

	if hasName && nameRaw == nil {
		// None connects to the default 'postgres' db.
		connParams["dbname"] = "postgres"
	} else if !isStr || nameStr == "" {
		if service == "" {
			return nil, dberr.NewImproperlyConfiguredError(
				"settings.DATABASES is improperly configured. Please supply the NAME or OPTIONS['service'] value.",
				nil,
			)
		}
		connParams["service"] = service
	} else {
		maxLen := PostgresOperations{}.MaxNameLength()
		if len(nameStr) > maxLen {
			return nil, dberr.NewImproperlyConfiguredError(
				fmt.Sprintf(
					"The database name '%s' (%d characters) is longer than PostgreSQL's limit of %d characters. Supply a shorter NAME in settings.DATABASES.",
					nameStr, len(nameStr), maxLen,
				),
				nil,
			)
		}
		connParams["dbname"] = nameStr
	}
	if user, _ := settings["USER"].(string); user != "" {
		connParams["user"] = user
	}
	if password, _ := settings["PASSWORD"].(string); password != "" {
		connParams["password"] = password
	}
	if host, _ := settings["HOST"].(string); host != "" {
		connParams["host"] = host
	}
	if port, _ := settings["PORT"].(string); port != "" {
		connParams["port"] = port
	}
	return connParams, nil
}

// GetDatabaseVersion converts PostgreSQL's integer server_version_num (e.g. 140009)
// into [major, minor] (e.g. [14, 9]).
func GetDatabaseVersion(pgVersion int) []int {
	major := pgVersion / 10000
	minor := pgVersion % 10000
	return []int{major, minor}
}

// CheckDatabaseVersionSupported validates that PostgreSQL version >= 14.
func CheckDatabaseVersionSupported(version []int) error {
	if len(version) == 0 {
		return nil
	}
	if version[0] < 14 {
		parts := make([]string, len(version))
		for i, v := range version {
			parts[i] = fmt.Sprintf("%d", v)
		}
		return dberr.NewNotSupportedError(
			fmt.Sprintf("PostgreSQL 14 or later is required (found %s).", strings.Join(parts, ".")),
			nil,
		)
	}
	return nil
}

// ValidateIsolationLevel validates Django's PostgreSQL OPTIONS['isolation_level'].
func ValidateIsolationLevel(level any) (string, error) {
	if level == nil {
		return "", nil
	}
	switch v := level.(type) {
	case int:
		switch v {
		case 1:
			return "READ UNCOMMITTED", nil
		case 2:
			return "READ COMMITTED", nil
		case 3:
			return "REPEATABLE READ", nil
		case 4:
			return "SERIALIZABLE", nil
		default:
			return "", dberr.NewImproperlyConfiguredError(
				fmt.Sprintf("Invalid transaction isolation level %d specified. Use one of the psycopg.IsolationLevel values.", v),
				nil,
			)
		}
	case string:
		upper := strings.ToUpper(strings.TrimSpace(v))
		switch upper {
		case "READ UNCOMMITTED", "READ COMMITTED", "REPEATABLE READ", "SERIALIZABLE":
			return upper, nil
		default:
			return "", dberr.NewImproperlyConfiguredError(
				fmt.Sprintf("Invalid transaction isolation level %s specified. Use one of the psycopg.IsolationLevel values.", v),
				nil,
			)
		}
	default:
		return "", dberr.NewImproperlyConfiguredError(
			fmt.Sprintf("Invalid transaction isolation level %v specified. Use one of the psycopg.IsolationLevel values.", level),
			nil,
		)
	}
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
