package db_utils

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/ormtest"
)

func TestConnectionHandlerTests(t *testing.T) {
	assertImproperlyConfigured := func(t *testing.T, databases map[string]map[string]any) {
		t.Helper()
		conns := conn.NewConnectionHandler(databases)
		entry, err := conns.Get(conn.DefaultAlias)
		ormtest.AssertNoError(t, err)
		if got := entry.SettingsDict["ENGINE"]; got != "django.db.backends.dummy" {
			t.Fatalf("ENGINE = %v, want django.db.backends.dummy", got)
		}
		wantMsg := "settings.DATABASES is improperly configured. Please supply the ENGINE value. Check settings documentation for more details."
		err = entry.EnsureConnection()
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		if !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("got error %q, want substring %q", err.Error(), wantMsg)
		}
	}

	t.Run("ConnectionHandlerTests/test_connection_handler_no_databases", func(t *testing.T) {
		for _, dbs := range []map[string]map[string]any{
			{},
			{conn.DefaultAlias: {}},
		} {
			assertImproperlyConfigured(t, dbs)
		}
	})

	t.Run("ConnectionHandlerTests/test_no_default_database", func(t *testing.T) {
		conns := conn.NewConnectionHandler(map[string]map[string]any{
			"other": {},
		})
		_, err := conns.Get("other")
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		if !strings.Contains(err.Error(), "You must define a 'default' database.") {
			t.Fatalf("got %q", err.Error())
		}
	})

	t.Run("ConnectionHandlerTests/test_databases_property", func(t *testing.T) {
		conns := conn.NewConnectionHandler(map[string]map[string]any{})
		settings, err := conns.Settings()
		ormtest.AssertNoError(t, err)
		databases, err := conns.Databases()
		ormtest.AssertNoError(t, err)
		if len(settings) == 0 {
			t.Fatal("expected non-empty settings")
		}
		if !reflect.DeepEqual(settings, databases) {
			t.Fatalf("settings %v != databases %v", settings, databases)
		}
	})

	t.Run("ConnectionHandlerTests/test_nonexistent_alias", func(t *testing.T) {
		conns := conn.NewConnectionHandler(map[string]map[string]any{
			conn.DefaultAlias: {"ENGINE": "django.db.backends.dummy"},
		})
		_, err := conns.Get("nonexistent")
		ormtest.AssertErrorIs(t, err, dberr.ErrConnectionDoesNotExist)
		if !strings.Contains(err.Error(), "The connection 'nonexistent' doesn't exist.") {
			t.Fatalf("got %q", err.Error())
		}
	})
}

func TestDatabaseErrorWrapperTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{})
	suite.RunTestCase("DatabaseErrorWrapperTests/test_reraising_backend_specific_database_exception", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL test")
		}
		_, err := tc.DB().ExecContext(tc.Ctx(), `DROP TABLE "X"`)
		ormtest.AssertErrorIs(t, err, dberr.ErrProgramming)
		if !strings.Contains(err.Error(), `table "X" does not exist`) {
			t.Fatalf("got error %q, want substring 'table \"X\" does not exist'", err.Error())
		}
		cause := errors.Unwrap(err)
		if cause == nil {
			t.Fatal("expected non-nil cause")
		}
		if reflect.TypeOf(err) == reflect.TypeOf(cause) {
			t.Fatalf("expected different wrapper type and cause type, both %T", err)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("expected *pgconn.PgError cause, got %T", cause)
		}
		if pgErr.SQLState() == "" {
			t.Fatal("expected non-empty sqlstate")
		}
		if pgErr.Message == "" {
			t.Fatal("expected non-empty message_primary")
		}
	})
}

func TestLoadBackendTests(t *testing.T) {
	t.Run("LoadBackendTests/test_load_backend_invalid_name", func(t *testing.T) {
		wantMsg := "'foo' isn't an available database backend or couldn't be imported. Check the above exception. To use one of the built-in backends, use 'django.db.backends.XXX', where XXX is one of:\n    'mysql', 'oracle', 'postgresql', 'sqlite3'"
		_, err := conn.LoadBackend("foo")
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		if err.Error() != wantMsg {
			t.Fatalf("got:\n%s\nwant:\n%s", err.Error(), wantMsg)
		}
		cause := errors.Unwrap(err)
		if cause == nil || cause.Error() != "No module named 'foo'" {
			t.Fatalf("got cause %v, want \"No module named 'foo'\"", cause)
		}
	})
}
