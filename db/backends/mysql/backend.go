// Package mysql implements the go-django-orm database backend SPI for MySQL 8.0+
// via github.com/go-sql-driver/mysql, modeled on Django 5.2's mysql backend.
package mysql

import (
	"database/sql"
	"errors"
	"strings"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
)

// Compile-time interface satisfaction check.
var _ backend.Backend = (*MySQLBackend)(nil)

// MySQLBackend implements backend.Backend for MySQL via go-sql-driver/mysql.
type MySQLBackend struct{}

// New returns a new MySQLBackend instance.
func New() *MySQLBackend {
	return &MySQLBackend{}
}

// Vendor returns "mysql".
func (*MySQLBackend) Vendor() string {
	return "mysql"
}

// DisplayName returns "MySQL".
func (*MySQLBackend) DisplayName() string {
	return "MySQL"
}

// Open opens and configures a *sql.DB pool for the given MySQL DSN, ensuring
// parseTime=true is enabled unless explicitly set in the DSN.
func (b *MySQLBackend) Open(dsn string) (*sql.DB, error) {
	normalized, err := normalizeDSN(dsn)
	if err != nil {
		return nil, b.TranslateError(err)
	}
	db, err := sql.Open("mysql", normalized)
	if err != nil {
		return nil, b.TranslateError(err)
	}
	return db, nil
}

func normalizeDSN(dsn string) (string, error) {
	if hasParseTimeParam(dsn) {
		return dsn, nil
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return "", err
	}
	cfg.ParseTime = true
	return cfg.FormatDSN(), nil
}

func hasParseTimeParam(dsn string) bool {
	idx := strings.IndexByte(dsn, '?')
	if idx < 0 {
		return false
	}
	for _, kv := range strings.Split(dsn[idx+1:], "&") {
		key, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(strings.TrimSpace(key), "parseTime") {
			return true
		}
	}
	return false
}

// Operations returns the MySQL SQL generation and value adaptation operations.
func (*MySQLBackend) Operations() backend.Operations {
	return MySQLOperations{}
}

// Features returns the MySQL backend capability flags.
func (*MySQLBackend) Features() backend.Features {
	return NewFeatures()
}

// SchemaEditor constructs a MySQL SchemaEditor bound to exec.
func (*MySQLBackend) SchemaEditor(exec backend.Executor) backend.SchemaEditor {
	return NewSchemaEditor(exec)
}

// Introspection constructs a MySQL Introspection helper bound to exec.
func (*MySQLBackend) Introspection(exec backend.Executor) backend.Introspection {
	return NewIntrospection(exec)
}

// TranslateError maps a go-sql-driver/mysql error into the dberr exception hierarchy.
func (*MySQLBackend) TranslateError(err error) error {
	return translateMySQLError(err)
}

func translateMySQLError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, dberr.ErrError) {
		return err
	}

	var me *mysqldriver.MySQLError
	if !errors.As(err, &me) {
		return dberr.NewDatabaseError(err.Error(), err)
	}

	msg := me.Error()
	switch me.Number {
	case 1062, // ER_DUP_ENTRY
		1451, // ER_ROW_IS_REFERENCED_2
		1452, // ER_NO_REFERENCED_ROW_2
		1048, // ER_BAD_NULL_ERROR
		1216, // ER_NO_REFERENCED_ROW
		1217, // ER_ROW_IS_REFERENCED
		3819, // ER_CHECK_CONSTRAINT_VIOLATED
		4025: // MariaDB ER_CONSTRAINT_FAILED
		return dberr.NewIntegrityError(msg, err)

	case 1406, // ER_DATA_TOO_LONG
		1264, // ER_WARN_DATA_OUT_OF_RANGE
		1265, // WARN_DATA_TRUNCATED
		1292, // ER_TRUNCATED_WRONG_VALUE
		1366: // ER_TRUNCATED_WRONG_VALUE_FOR_FIELD
		return dberr.NewDataError(msg, err)

	case 1064, // ER_PARSE_ERROR
		1146, // ER_NO_SUCH_TABLE
		1054, // ER_BAD_FIELD_ERROR
		1051, // ER_BAD_TABLE_ERROR
		1050: // ER_TABLE_EXISTS_ERROR
		return dberr.NewProgrammingError(msg, err)

	case 1205, // ER_LOCK_WAIT_TIMEOUT
		1213, // ER_LOCK_DEADLOCK
		2006, // CR_SERVER_GONE_ERROR
		2013: // CR_SERVER_LOST
		return dberr.NewOperationalError(msg, err)

	default:
		return dberr.NewDatabaseError(msg, err)
	}
}
