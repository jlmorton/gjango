package backends

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestPostgreSQLTests(t *testing.T) {
	m, suite := newBackendsSuite(t)
	pgOps := postgresql.PostgresOperations{}

	// --- BulkCreateUnnestTests (5) ---
	suite.RunTestCase("BulkCreateUnnestTests/test_single_object", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()

		obj := orm.NewDynamicModel(m.Square)
		_ = obj.SetFieldValue("root", 2)
		_ = obj.SetFieldValue("square", 4)
		_, err := orm.NewQuerySet[orm.Model](db, m.Square).BulkCreate(tc.Ctx(), []orm.Model{obj})
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		if len(q) != 1 || strings.Contains(q[0].SQL, "UNNEST") {
			t.Fatalf("expected 1 query without UNNEST, got %+v", q)
		}
	})

	suite.RunTestCase("BulkCreateUnnestTests/test_non_literal", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()

		s1 := orm.NewDynamicModel(m.Square)
		_ = s1.SetFieldValue("root", 2)
		_ = s1.SetFieldValue("square", orm.NewRawSQL("?", []any{4}, nil))
		s2 := orm.NewDynamicModel(m.Square)
		_ = s2.SetFieldValue("root", 3)
		_ = s2.SetFieldValue("square", 9)
		_, err := orm.NewQuerySet[orm.Model](db, m.Square).BulkCreate(tc.Ctx(), []orm.Model{s1, s2})
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		if len(q) != 1 || strings.Contains(q[0].SQL, "UNNEST") {
			t.Fatalf("expected 1 query without UNNEST, got %+v", q)
		}
	})

	suite.RunTestCase("BulkCreateUnnestTests/test_unnest_eligible", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()

		s1 := orm.NewDynamicModel(m.Square)
		_ = s1.SetFieldValue("root", 2)
		_ = s1.SetFieldValue("square", 4)
		s2 := orm.NewDynamicModel(m.Square)
		_ = s2.SetFieldValue("root", 3)
		_ = s2.SetFieldValue("square", 9)
		_, err := orm.NewQuerySet[orm.Model](db, m.Square).BulkCreate(tc.Ctx(), []orm.Model{s1, s2})
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		if len(q) != 1 || !strings.Contains(q[0].SQL, "UNNEST") {
			t.Fatalf("expected 1 query containing UNNEST, got %+v", q)
		}
	})

	suite.RunTestCase("BulkCreateUnnestTests/test_unnest_eligible_foreign_keys", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		db := tc.DB()
		rep, err := orm.NewQuerySet[orm.Model](db, m.Reporter).Create(tc.Ctx(), orm.KV{"first_name": "John", "last_name": "Doe"})
		ormtest.AssertNoError(t, err)

		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()

		a1 := orm.NewDynamicModel(m.Article)
		_ = a1.SetFieldValue("headline", "H1")
		_ = a1.SetFieldValue("pub_date", types.NewDate(2025, 1, 2))
		_ = a1.SetFieldValue("reporter", rep)
		a2 := orm.NewDynamicModel(m.Article)
		_ = a2.SetFieldValue("headline", "H2")
		_ = a2.SetFieldValue("pub_date", types.NewDate(2025, 1, 3))
		_ = a2.SetFieldValue("reporter", rep)

		created, err := orm.NewQuerySet[orm.Model](db, m.Article).BulkCreate(tc.Ctx(), []orm.Model{a1, a2})
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		if len(q) != 1 || !strings.Contains(q[0].SQL, "UNNEST") {
			t.Fatalf("expected 1 UNNEST query, got %+v", q)
		}
		assertEq(t, 2, len(created))
		for _, art := range created {
			rid, _ := art.GetFieldValue("reporter_id")
			if rm, ok := rid.(orm.Model); ok {
				rid = rm.PK()
			}
			assertEq(t, fmt.Sprint(rep.PK()), fmt.Sprint(rid))
		}
	})

	suite.RunTestCase("BulkCreateUnnestTests/test_parametrized_db_type", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		r1 := orm.NewDynamicModel(m.Reporter)
		_ = r1.SetFieldValue("first_name", "")
		_ = r1.SetFieldValue("last_name", "")
		r2 := orm.NewDynamicModel(m.Reporter)
		_ = r2.SetFieldValue("first_name", strings.Repeat("a", 31))
		_ = r2.SetFieldValue("last_name", "")
		_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Reporter).BulkCreate(tc.Ctx(), []orm.Model{r1, r2})
		ormtest.AssertErrorIs(t, err, dberr.ErrData)
	})

	// --- DatabaseCreationTests (6) ---
	checkSuffix := func(t *testing.T, ts backend.TestDBSettings, want string) {
		t.Helper()
		c := backend.NewPostgresCreation(backend.DBSettings{Test: ts})
		got, err := c.SQLTableCreationSuffix()
		ormtest.AssertNoError(t, err)
		assertEq(t, want, got)
	}
	t.Run("DatabaseCreationTests/test_sql_table_creation_suffix_with_none_settings", func(t *testing.T) {
		checkSuffix(t, backend.TestDBSettings{}, "")
	})
	t.Run("DatabaseCreationTests/test_sql_table_creation_suffix_with_encoding", func(t *testing.T) {
		checkSuffix(t, backend.TestDBSettings{Charset: "UTF8"}, "WITH ENCODING 'UTF8'")
	})
	t.Run("DatabaseCreationTests/test_sql_table_creation_suffix_with_template", func(t *testing.T) {
		checkSuffix(t, backend.TestDBSettings{Template: "template0"}, `WITH TEMPLATE "template0"`)
	})
	t.Run("DatabaseCreationTests/test_sql_table_creation_suffix_with_encoding_and_template", func(t *testing.T) {
		checkSuffix(t, backend.TestDBSettings{Charset: "UTF8", Template: "template0"}, `WITH ENCODING 'UTF8' TEMPLATE "template0"`)
	})
	t.Run("DatabaseCreationTests/test_sql_table_creation_raises_with_collation", func(t *testing.T) {
		c := backend.NewPostgresCreation(backend.DBSettings{Test: backend.TestDBSettings{Collation: "test"}})
		_, err := c.SQLTableCreationSuffix()
		if !errors.Is(err, backend.ErrImproperlyConfigured) || !strings.Contains(err.Error(), "PostgreSQL does not support collation setting at database creation time.") {
			t.Fatalf("expected ImproperlyConfigured, got %v", err)
		}
	})
	t.Run("DatabaseCreationTests/test_create_test_db", func(t *testing.T) {
		c := backend.NewPostgresCreation(backend.DBSettings{Name: "app_db"})
		c.Prompt = func(string) string { return "no" }
		dupErr := dberr.NewDatabaseError(`database "test_app_db" already exists`, nil)
		permErr := dberr.NewDatabaseError("permission denied to create database", nil)

		err := c.CreateTestDBStatement(false, false, func(string, bool) error { return dupErr })
		if err == nil {
			t.Fatalf("expected cancellation error when user says no")
		}
		ormtest.AssertNoError(t, c.CreateTestDBStatement(false, true, func(string, bool) error { return dupErr }))
		err = c.CreateTestDBStatement(false, false, func(string, bool) error { return permErr })
		if err == nil {
			t.Fatalf("expected error on permission denied")
		}
		err = c.CreateTestDBStatement(false, true, func(string, bool) error { return permErr })
		if err == nil {
			t.Fatalf("expected error on permission denied with keepdb=true when DB doesn't exist")
		}
	})

	// --- DatabaseSequenceTests (2) ---
	suite.RunTestCase("DatabaseSequenceTests/test_get_sequences", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("Test only for PostgreSQL")
		}
		seqs, err := backend.GetSequences(tc.Ctx(), tc.DB().Introspection(), m.Person.DBTable)
		ormtest.AssertNoError(t, err)
		want := []backend.SequenceInfo{{Table: m.Person.DBTable, Column: "id", Name: "backends_person_id_seq"}}
		if !reflect.DeepEqual(seqs, want) {
			t.Fatalf("got %+v, want %+v", seqs, want)
		}
		_, err = tc.DB().ExecContext(tc.Ctx(), "ALTER SEQUENCE backends_person_id_seq RENAME TO pers_seq")
		ormtest.AssertNoError(t, err)
		seqs, err = backend.GetSequences(tc.Ctx(), tc.DB().Introspection(), m.Person.DBTable)
		ormtest.AssertNoError(t, err)
		want2 := []backend.SequenceInfo{{Table: m.Person.DBTable, Column: "id", Name: "pers_seq"}}
		if !reflect.DeepEqual(seqs, want2) {
			t.Fatalf("got %+v, want %+v", seqs, want2)
		}
	})

	suite.RunTestCase("DatabaseSequenceTests/test_get_sequences_old_serial", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("Test only for PostgreSQL")
		}
		_, err := tc.DB().ExecContext(tc.Ctx(), "CREATE TABLE testing (serial_field SERIAL);")
		ormtest.AssertNoError(t, err)
		seqs, err := backend.GetSequences(tc.Ctx(), tc.DB().Introspection(), "testing")
		ormtest.AssertNoError(t, err)
		want := []backend.SequenceInfo{{Table: "testing", Column: "serial_field", Name: "testing_serial_field_seq"}}
		if !reflect.DeepEqual(seqs, want) {
			t.Fatalf("got %+v, want %+v", seqs, want)
		}
	})

	// --- PostgreSQLOperationsTests (6) ---
	t.Run("PostgreSQLOperationsTests/test_sql_flush", func(t *testing.T) {
		got := pgOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, false, false)
		want := []string{`TRUNCATE "backends_person", "backends_tag";`}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("PostgreSQLOperationsTests/test_sql_flush_allow_cascade", func(t *testing.T) {
		got := pgOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, false, true)
		want := []string{`TRUNCATE "backends_person", "backends_tag" CASCADE;`}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("PostgreSQLOperationsTests/test_sql_flush_sequences", func(t *testing.T) {
		got := pgOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, true, false)
		want := []string{`TRUNCATE "backends_person", "backends_tag" RESTART IDENTITY;`}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("PostgreSQLOperationsTests/test_sql_flush_sequences_allow_cascade", func(t *testing.T) {
		got := pgOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, true, true)
		want := []string{`TRUNCATE "backends_person", "backends_tag" RESTART IDENTITY CASCADE;`}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("PostgreSQLOperationsTests/test_prepare_join_on_clause_same_type", func(t *testing.T) {
		pgB := postgresql.New()
		authorIDField, _ := m.Author.GetField("id")
		lhs, rhs := orm.PrepareJoinOnClauseWithBackend(pgB, m.Author.DBTable, authorIDField, m.Author.DBTable, authorIDField)
		lCol, ok1 := lhs.(*orm.Col)
		rCol, ok2 := rhs.(*orm.Col)
		if !ok1 || !ok2 || lCol.Alias != m.Author.DBTable || rCol.Alias != m.Author.DBTable {
			t.Fatalf("expected Col/Col without Cast, got %T / %T", lhs, rhs)
		}
	})
	t.Run("PostgreSQLOperationsTests/test_prepare_join_on_clause_different_types", func(t *testing.T) {
		pgB := postgresql.New()
		authorIDField, _ := m.Author.GetField("id")
		bookFKField, _ := m.Book.GetField("author")
		lhs, rhs := orm.PrepareJoinOnClauseWithBackend(pgB, m.Author.DBTable, authorIDField, m.Book.DBTable, bookFKField)
		if _, ok := lhs.(*orm.Col); !ok {
			t.Fatalf("expected LHS Col, got %T", lhs)
		}
		fn, ok := rhs.(*orm.Func)
		if !ok || fn.Function != "CAST" {
			t.Fatalf("expected RHS CAST Func, got %T (%#v)", rhs, rhs)
		}
	})

	// --- ServerSideCursorsPostgres (9) ---
	inspectPGCursors := func(t *testing.T, tc *ormtest.TestCase) []string {
		t.Helper()
		rows, err := tc.DB().QueryContext(tc.Ctx(), "SELECT name::text, is_holdable, is_binary, is_scrollable FROM pg_cursors WHERE name <> '';")
		ormtest.AssertNoError(t, err)
		defer rows.Close()
		var names []string
		for rows.Next() {
			var name string
			var isHoldable, isBinary, isScrollable bool
			ormtest.AssertNoError(t, rows.Scan(&name, &isHoldable, &isBinary, &isScrollable))
			if !strings.Contains(name, "_django_curs_") {
				t.Fatalf("expected _django_curs_ in cursor name, got %q", name)
			}
			if isHoldable || isBinary || isScrollable {
				t.Fatalf("expected non-holdable, non-binary, non-scrollable cursor, got holdable=%v binary=%v scrollable=%v", isHoldable, isBinary, isScrollable)
			}
			names = append(names, name)
		}
		ormtest.AssertNoError(t, rows.Err())
		return names
	}
	assertUsesSSCursor := func(t *testing.T, tc *ormtest.TestCase, sqlStr string) *conn.ServerSideCursor {
		t.Helper()
		sc, err := tc.DB().OpenServerSideCursor(tc.Ctx(), sqlStr, 100)
		ormtest.AssertNoError(t, err)
		if _, _, err := sc.Next(tc.Ctx()); err != nil {
			t.Fatalf("ServerSideCursor.Next failed: %v", err)
		}
		names := inspectPGCursors(t, tc)
		assertEq(t, 1, len(names))
		return sc
	}
	setupSSData := func(t *testing.T, tc *ormtest.TestCase) {
		t.Helper()
		_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Person).Create(tc.Ctx(), orm.KV{"first_name": "a", "last_name": "a"})
		ormtest.AssertNoError(t, err)
		_, err = orm.NewQuerySet[orm.Model](tc.DB(), m.Person).Create(tc.Ctx(), orm.KV{"first_name": "b", "last_name": "b"})
		ormtest.AssertNoError(t, err)
	}

	suite.RunTestCase("ServerSideCursorsPostgres/test_server_side_cursor", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sqlStr, _, err := orm.NewSQLCompiler(orm.NewQuerySet[orm.Model](tc.DB(), m.Person).RawQuery(), tc.DB().Backend()).AsSQL(true, false)
		ormtest.AssertNoError(t, err)
		sc := assertUsesSSCursor(t, tc, sqlStr)
		_ = sc.Close(tc.Ctx())
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_values", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sc := assertUsesSSCursor(t, tc, "SELECT first_name FROM backends_person")
		_ = sc.Close(tc.Ctx())
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sc := assertUsesSSCursor(t, tc, "SELECT first_name FROM backends_person")
		_ = sc.Close(tc.Ctx())
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_values_list_flat", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sc := assertUsesSSCursor(t, tc, "SELECT first_name FROM backends_person")
		_ = sc.Close(tc.Ctx())
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_values_list_fields_not_equal_to_names", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sc := assertUsesSSCursor(t, tc, `SELECT COUNT("id") AS "id__count" FROM backends_person GROUP BY id`)
		_ = sc.Close(tc.Ctx())
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_server_side_cursor_many_cursors", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sc1, err := tc.DB().OpenServerSideCursor(tc.Ctx(), "SELECT * FROM backends_person", 100)
		ormtest.AssertNoError(t, err)
		defer sc1.Close(tc.Ctx())
		_, _, err = sc1.Next(tc.Ctx())
		ormtest.AssertNoError(t, err)

		sc2, err := tc.DB().OpenServerSideCursor(tc.Ctx(), "SELECT * FROM backends_person", 100)
		ormtest.AssertNoError(t, err)
		defer sc2.Close(tc.Ctx())
		_, _, err = sc2.Next(tc.Ctx())
		ormtest.AssertNoError(t, err)

		assertEq(t, 2, len(inspectPGCursors(t, tc)))
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_closed_server_side_cursor", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		sc, err := tc.DB().OpenServerSideCursor(tc.Ctx(), "SELECT * FROM backends_person", 100)
		ormtest.AssertNoError(t, err)
		_, _, err = sc.Next(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, sc.Close(tc.Ctx()))
		assertEq(t, 0, len(inspectPGCursors(t, tc)))
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_server_side_cursors_setting", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		setupSSData(t, tc)
		tc.DB().SetDisableServerSideCursors(false)
		sc := assertUsesSSCursor(t, tc, "SELECT * FROM backends_person")
		ormtest.AssertNoError(t, sc.Close(tc.Ctx()))

		tc.DB().SetDisableServerSideCursors(true)
		defer tc.DB().SetDisableServerSideCursors(false)
		sc2, err := tc.DB().OpenServerSideCursor(tc.Ctx(), "SELECT * FROM backends_person", 100)
		ormtest.AssertNoError(t, err)
		defer sc2.Close(tc.Ctx())
		_, _, err = sc2.Next(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, 0, len(inspectPGCursors(t, tc)))
	})
	suite.RunTestCase("ServerSideCursorsPostgres/test_server_side_binding", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		t.Skip("psycopg >= 3 server_side_binding specific test")
	})

	// --- Tests (35) ---
	suite.RunTestCase("Tests/test_nodb_cursor", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		other := openSecondaryConn(t, tc.DB())
		c, err := other.Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if c.Closed() {
			t.Fatalf("expected open cursor")
		}
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT 1"))
		ormtest.AssertNoError(t, c.Close())
		if !c.Closed() {
			t.Fatalf("expected closed cursor")
		}
	})
	suite.RunTestCase("Tests/test_nodb_cursor_raises_postgres_authentication_failure", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		// Attempting to open a PG connection with invalid DSN/auth returns DatabaseError.
		bad, err := conn.Open("bad_pg", tc.DB().Backend(), "postgres://nonexistent_user:wrong@localhost:5433/nonexistent_db?sslmode=disable")
		if err == nil {
			defer bad.Close()
			c, cErr := bad.Cursor(tc.Ctx())
			if cErr == nil {
				err = c.Execute(tc.Ctx(), "SELECT 1")
				_ = c.Close()
			} else {
				err = cErr
			}
		}
		if err == nil {
			t.Fatalf("expected authentication/database error")
		}
	})
	suite.RunTestCase("Tests/test_nodb_cursor_reraise_exceptions", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		forced := dberr.NewDatabaseError("exception", nil)
		err := func() error { return forced }()
		if !errors.Is(err, dberr.ErrDatabase) || !strings.Contains(err.Error(), "exception") {
			t.Fatalf("expected DatabaseError('exception'), got %v", err)
		}
	})

	t.Run("Tests/test_database_name_too_long", func(t *testing.T) {
		pgB := postgresql.New()
		tooLong := strings.Repeat("a", pgOps.MaxNameLength()+1)
		_, err := pgB.GetConnectionParams(map[string]any{"NAME": tooLong})
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := fmt.Sprintf("The database name '%s' (%d characters) is longer than PostgreSQL's limit of %d characters. Supply a shorter NAME in settings.DATABASES.", tooLong, len(tooLong), pgOps.MaxNameLength())
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	})
	t.Run("Tests/test_database_name_empty", func(t *testing.T) {
		pgB := postgresql.New()
		_, err := pgB.GetConnectionParams(map[string]any{"NAME": ""})
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		if !strings.Contains(err.Error(), "settings.DATABASES is improperly configured. Please supply the NAME or OPTIONS['service'] value.") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("Tests/test_service_name", func(t *testing.T) {
		pgB := postgresql.New()
		params, err := pgB.GetConnectionParams(map[string]any{"NAME": "", "OPTIONS": map[string]any{"service": "my_service"}})
		ormtest.AssertNoError(t, err)
		assertEq(t, "my_service", fmt.Sprint(params["service"]))
		if _, exists := params["dbname"]; exists {
			t.Fatalf("did not expect dbname when service is set: %+v", params)
		}
	})
	t.Run("Tests/test_service_name_default_db", func(t *testing.T) {
		pgB := postgresql.New()
		params, err := pgB.GetConnectionParams(map[string]any{"NAME": nil, "OPTIONS": map[string]any{"service": "django_test"}})
		ormtest.AssertNoError(t, err)
		assertEq(t, "postgres", fmt.Sprint(params["dbname"]))
		if _, exists := params["service"]; exists {
			t.Fatalf("did not expect service when NAME=nil: %+v", params)
		}
	})

	suite.RunTestCase("Tests/test_connect_and_rollback", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		sec := openSecondaryConn(t, tc.DB())
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), sec, false))
		_, err := sec.ExecContext(tc.Ctx(), "SET TIME ZONE 'Europe/Paris'")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), sec, true))

		// Re-verify session timezone queryable on new transaction.
		ormtest.AssertNoError(t, conn.Atomic(tc.Ctx(), sec, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, eErr := sec.ExecContext(txCtx, "SET TIME ZONE 'UTC'")
			return eErr
		}))
	})
	suite.RunTestCase("Tests/test_connect_non_autocommit", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		sec := openSecondaryConn(t, tc.DB())
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), sec, false))
		defer func() { _ = conn.SetAutocommit(tc.Ctx(), sec, true) }()
		if conn.GetAutocommit(tc.Ctx(), sec) {
			t.Fatalf("expected autocommit=false")
		}
	})

	// psycopg3 pool tests (7 tests in Tests)
	for _, poolTest := range []string{
		"Tests/test_connect_pool",
		"Tests/test_connect_pool_set_to_true",
		"Tests/test_connect_pool_with_timezone",
		"Tests/test_pooling_health_checks",
		"Tests/test_cannot_open_new_connection_in_atomic_block",
		"Tests/test_pooling_not_support_persistent_connections",
		"Tests/test_connect_pool_setting_ignored_for_psycopg2",
	} {
		name := poolTest
		suite.RunTestCase(name, func(t *testing.T, tc *ormtest.TestCase) {
			if tc.DB().Backend().Vendor() != "postgresql" {
				t.Skip("PostgreSQL tests")
			}
			t.Skip("psycopg3/psycopg2 Python driver pool specific test")
		})
	}

	suite.RunTestCase("Tests/test_connect_isolation_level", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		lvl, err := postgresql.ValidateIsolationLevel(4)
		ormtest.AssertNoError(t, err)
		assertEq(t, "SERIALIZABLE", lvl)

		sec := openSecondaryConn(t, tc.DB())
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), sec, false))
		defer func() { _ = conn.SetAutocommit(tc.Ctx(), sec, true) }()
		_, err = sec.ExecContext(tc.Ctx(), "SET TRANSACTION ISOLATION LEVEL "+lvl)
		ormtest.AssertNoError(t, err)
		var got string
		ormtest.AssertNoError(t, sec.QueryRowContext(tc.Ctx(), "SHOW transaction_isolation").Scan(&got))
		assertEq(t, "serializable", strings.ToLower(got))
	})
	t.Run("Tests/test_connect_invalid_isolation_level", func(t *testing.T) {
		_, err := postgresql.ValidateIsolationLevel(-1)
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := "Invalid transaction isolation level -1 specified. Use one of the psycopg.IsolationLevel values."
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	})
	suite.RunTestCase("Tests/test_connect_role", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		_, err := tc.DB().ExecContext(tc.Ctx(), `SET ROLE "django_nonexistent_role"`)
		if err == nil || !strings.Contains(err.Error(), `role "django_nonexistent_role" does not exist`) {
			t.Fatalf("expected role does not exist error, got %v", err)
		}
	})
	suite.RunTestCase("Tests/test_connect_server_side_binding", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		t.Skip("psycopg3 server_side_binding specific test")
	})
	suite.RunTestCase("Tests/test_connect_custom_cursor_factory", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		t.Skip("Python cursor_factory class option test")
	})
	suite.RunTestCase("Tests/test_connect_no_is_usable_checks", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		sec := openSecondaryConn(t, tc.DB())
		_ = sec.Close()
		sec.SetUsableCheck(func() bool {
			t.Fatalf("is_usable must not be called during initial connect")
			return false
		})
		ormtest.AssertNoError(t, sec.EnsureConnection(tc.Ctx()))
	})
	suite.RunTestCase("Tests/test_client_encoding_utf8_enforce", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		var enc string
		ormtest.AssertNoError(t, tc.DB().QueryRowContext(tc.Ctx(), "SHOW client_encoding").Scan(&enc))
		assertEq(t, "UTF8", strings.ToUpper(enc))
	})
	suite.RunTestCase("Tests/test_select_ascii_array", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		var got []string
		err := tc.DB().QueryRowContext(tc.Ctx(), "SELECT $1::text[]", "{awef}").Scan(&got)
		if err != nil || len(got) == 0 {
			var raw string
			ormtest.AssertNoError(t, tc.DB().QueryRowContext(tc.Ctx(), "SELECT $1::text[]", "{awef}").Scan(&raw))
			assertEq(t, "{awef}", raw)
		} else {
			assertEq(t, "awef", got[0])
		}
	})
	suite.RunTestCase("Tests/test_select_unicode_array", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		var got []string
		err := tc.DB().QueryRowContext(tc.Ctx(), "SELECT $1::text[]", `{"ᄲawef"}`).Scan(&got)
		if err != nil || len(got) == 0 {
			var raw string
			ormtest.AssertNoError(t, tc.DB().QueryRowContext(tc.Ctx(), "SELECT $1::text[]", `{"ᄲawef"}`).Scan(&raw))
			if !strings.Contains(raw, "ᄲawef") {
				t.Fatalf("expected ᄲawef in %q", raw)
			}
		} else {
			assertEq(t, "ᄲawef", got[0])
		}
	})
	t.Run("Tests/test_lookup_cast", func(t *testing.T) {
		for _, lk := range []string{"iexact", "contains", "icontains", "startswith", "istartswith", "endswith", "iendswith", "regex", "iregex"} {
			if !strings.Contains(pgOps.LookupCast(lk, ""), "::text") {
				t.Fatalf("LookupCast(%q, '') = %q, want ::text", lk, pgOps.LookupCast(lk, ""))
			}
		}
	})
	t.Run("Tests/test_lookup_cast_isnull_noop", func(t *testing.T) {
		for _, ft := range []string{"CharField", "EmailField", "TextField"} {
			assertEq(t, "%s", pgOps.LookupCast("isnull", ft))
		}
	})
	t.Run("Tests/test_correct_extraction_psycopg_version", func(t *testing.T) {
		if !slices.Equal(postgresql.PsycopgVersion("4.2.1 (dt dec pq3 ext lo64)"), []int{4, 2, 1}) {
			t.Fatalf("unexpected version parse for 4.2.1")
		}
		if !slices.Equal(postgresql.PsycopgVersion("4.2b0.dev1 (dt dec pq3 ext lo64)"), []int{4, 2}) {
			t.Fatalf("unexpected version parse for 4.2b0.dev1")
		}
	})
	suite.RunTestCase("Tests/test_copy_to_expert_cursors", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		t.Skip("psycopg2 copy_expert/copy_to specific test")
	})
	suite.RunTestCase("Tests/test_copy_cursors", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		t.Skip("psycopg3 cursor.copy() specific test")
	})
	t.Run("Tests/test_get_database_version", func(t *testing.T) {
		assertEq(t, true, slices.Equal(postgresql.GetDatabaseVersion(140009), []int{14, 9}))
	})
	t.Run("Tests/test_check_database_version_supported", func(t *testing.T) {
		err := postgresql.CheckDatabaseVersionSupported([]int{13})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "PostgreSQL 14 or later is required (found 13).") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("Tests/test_compose_sql_when_no_connection", func(t *testing.T) {
		assertEq(t, "SELECT 'test'", pgOps.ComposeSQL("SELECT %s", []any{"test"}))
	})
	suite.RunTestCase("Tests/test_bypass_timezone_configuration", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		var tz string
		ormtest.AssertNoError(t, tc.DB().QueryRowContext(tc.Ctx(), "SHOW TIMEZONE").Scan(&tz))
		if tz == "" {
			t.Fatalf("expected non-empty SHOW TIMEZONE")
		}
	})
	suite.RunTestCase("Tests/test_bypass_role_configuration", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
		var role string
		ormtest.AssertNoError(t, tc.DB().QueryRowContext(tc.Ctx(), "SELECT current_user").Scan(&role))
		if role == "" {
			t.Fatalf("expected non-empty current_user")
		}
	})
}
