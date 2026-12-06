package migrations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/conn"
)

// MigrationTableName is the Django migrations tracking table name.
const MigrationTableName = "django_migrations"

// MigrationRecord represents a row in the django_migrations table.
type MigrationRecord struct {
	ID      int64
	App     string
	Name    string
	Applied time.Time
}

// MigrationRecorder manages the django_migrations table across SQLite3, PostgreSQL, and MySQL.
type MigrationRecorder struct {
	db       *conn.DB
	hasTable bool
}

// NewMigrationRecorder constructs a MigrationRecorder for db.
func NewMigrationRecorder(db *conn.DB) *MigrationRecorder {
	return &MigrationRecorder{db: db}
}

// MigrationTableSpec returns the backend.TableSpec for django_migrations.
func MigrationTableSpec() backend.TableSpec {
	return backend.TableSpec{
		Name: MigrationTableName,
		Columns: []backend.ColumnSpec{
			{
				Name:          "id",
				Type:          "AutoField",
				PrimaryKey:    true,
				AutoIncrement: true,
			},
			{
				Name:      "app",
				Type:      "CharField",
				MaxLength: 255,
				Nullable:  false,
			},
			{
				Name:      "name",
				Type:      "CharField",
				MaxLength: 255,
				Nullable:  false,
			},
			{
				Name:     "applied",
				Type:     "DateTimeField",
				Nullable: false,
			},
		},
	}
}

// HasTable reports whether the django_migrations table currently exists.
func (r *MigrationRecorder) HasTable(ctx context.Context) (bool, error) {
	if r == nil || r.db == nil {
		return false, &MigrationSchemaMissingError{Message: "database connection is nil"}
	}
	if r.hasTable {
		return true, nil
	}
	intro := r.db.Introspection()
	if intro == nil {
		return false, &MigrationSchemaMissingError{Message: "backend introspection is nil"}
	}
	tables, err := intro.TableNames(ctx, false)
	if err != nil {
		return false, err
	}
	for _, t := range tables {
		if strings.EqualFold(t, MigrationTableName) {
			r.hasTable = true
			return true, nil
		}
	}
	return false, nil
}

// ResetCache clears the cached table-existence flag (e.g. if the table was dropped externally).
func (r *MigrationRecorder) ResetCache() {
	if r != nil {
		r.hasTable = false
	}
}

// EnsureSchema ensures the django_migrations table exists in the database.
func (r *MigrationRecorder) EnsureSchema(ctx context.Context) error {
	exists, err := r.HasTable(ctx)
	if err != nil {
		return &MigrationSchemaMissingError{
			Message: fmt.Sprintf("unable to check django_migrations table: %v", err),
			Err:     err,
		}
	}
	if exists {
		return nil
	}
	editor := r.db.SchemaEditor()
	if editor == nil {
		return &MigrationSchemaMissingError{Message: "backend SchemaEditor is nil"}
	}
	if err := editor.CreateTable(ctx, MigrationTableSpec()); err != nil {
		return &MigrationSchemaMissingError{
			Message: fmt.Sprintf("unable to create django_migrations table: %v", err),
			Err:     err,
		}
	}
	r.hasTable = true
	return nil
}

// AppliedMigrations returns a map of MigrationKey -> MigrationRecord for all applied migrations.
// If the django_migrations table does not exist, it returns an empty map without creating the table.
func (r *MigrationRecorder) AppliedMigrations(ctx context.Context) (map[MigrationKey]MigrationRecord, error) {
	result := make(map[MigrationKey]MigrationRecord)
	if r == nil || r.db == nil {
		return result, nil
	}
	exists, err := r.HasTable(ctx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return result, nil
	}

	ops := r.db.Operations()
	qTable := ops.QuoteName(MigrationTableName)
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s FROM %s ORDER BY %s",
		ops.QuoteName("id"),
		ops.QuoteName("app"),
		ops.QuoteName("name"),
		ops.QuoteName("applied"),
		qTable,
		ops.QuoteName("id"),
	)

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var rec MigrationRecord
		var rawApplied any
		if err := rows.Scan(&rec.ID, &rec.App, &rec.Name, &rawApplied); err != nil {
			return nil, err
		}
		rec.Applied = parseMigrationTimestamp(rawApplied)
		result[MigrationKey{App: rec.App, Name: rec.Name}] = rec
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// RecordApplied inserts a record marking (app, name) as applied.
func (r *MigrationRecorder) RecordApplied(ctx context.Context, app, name string) error {
	if err := r.EnsureSchema(ctx); err != nil {
		return err
	}
	ops := r.db.Operations()
	nowVal, err := ops.AdaptDatetimeValue(time.Now().UTC())
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"INSERT INTO %s (%s, %s, %s) VALUES (%s, %s, %s)",
		ops.QuoteName(MigrationTableName),
		ops.QuoteName("app"),
		ops.QuoteName("name"),
		ops.QuoteName("applied"),
		ops.Placeholder(1),
		ops.Placeholder(2),
		ops.Placeholder(3),
	)
	_, err = r.db.ExecContext(ctx, query, app, name, nowVal)
	return err
}

// RecordUnapplied deletes the applied record(s) for (app, name).
func (r *MigrationRecorder) RecordUnapplied(ctx context.Context, app, name string) error {
	if err := r.EnsureSchema(ctx); err != nil {
		return err
	}
	ops := r.db.Operations()
	query := fmt.Sprintf(
		"DELETE FROM %s WHERE %s = %s AND %s = %s",
		ops.QuoteName(MigrationTableName),
		ops.QuoteName("app"),
		ops.Placeholder(1),
		ops.QuoteName("name"),
		ops.Placeholder(2),
	)
	_, err := r.db.ExecContext(ctx, query, app, name)
	return err
}

// Flush deletes all rows from the django_migrations table (if it exists).
func (r *MigrationRecorder) Flush(ctx context.Context) error {
	exists, err := r.HasTable(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	ops := r.db.Operations()
	query := fmt.Sprintf("DELETE FROM %s", ops.QuoteName(MigrationTableName))
	_, err = r.db.ExecContext(ctx, query)
	return err
}

func parseMigrationTimestamp(raw any) time.Time {
	switch v := raw.(type) {
	case time.Time:
		return v
	case []byte:
		return parseTimeString(string(v))
	case string:
		return parseTimeString(v)
	default:
		return time.Time{}
	}
}

func parseTimeString(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
