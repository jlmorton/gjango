package basic

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	sqlite3 "github.com/mattn/go-sqlite3"

	"github.com/go-django-orm/go-django-orm/db/backend"
	bsqlite "github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type lazyText string

func (l lazyText) String() string { return string(l) }

func dt(year int, month time.Month, day, hour, min, sec, usec int) time.Time {
	return time.Date(year, month, day, hour, min, sec, usec*1000, time.UTC)
}

func dtDay(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// lyingUpdateBackend wraps SQLiteBackend so UPDATE statements execute normally
// in SQLite while reporting 0 RowsAffected, reproducing Django's
// SelectOnSaveTests.test_select_on_save_lying_update.
type lyingUpdateBackend struct {
	*bsqlite.SQLiteBackend
}

func (b *lyingUpdateBackend) Open(dsn string) (*sql.DB, error) {
	bsqlite.EnsureDriverRegistered()
	if dsn == "" {
		dsn = ":memory:"
	}
	db := sql.OpenDB(&lyingConnector{dsn: dsn})
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, b.TranslateError(err)
	}
	return db, nil
}

type lyingConnector struct {
	dsn string
}

func (c *lyingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	d := &sqlite3.SQLiteDriver{}
	raw, err := d.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return &lyingConn{Conn: raw}, nil
}

func (c *lyingConnector) Driver() driver.Driver { return &sqlite3.SQLiteDriver{} }

type lyingConn struct {
	driver.Conn
}

func (c *lyingConn) Prepare(query string) (driver.Stmt, error) {
	return c.Conn.Prepare(query)
}

func (c *lyingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if pc, ok := c.Conn.(driver.ConnPrepareContext); ok {
		st, err := pc.PrepareContext(ctx, query)
		if err != nil {
			return nil, err
		}
		return &lyingStmt{Stmt: st, query: query}, nil
	}
	st, err := c.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	return &lyingStmt{Stmt: st, query: query}, nil
}

func (c *lyingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if ec, ok := c.Conn.(driver.ExecerContext); ok {
		res, err := ec.ExecContext(ctx, query, args)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(strings.TrimSpace(strings.ToUpper(query)), "UPDATE ") {
			return lyingResult{Result: res}, nil
		}
		return res, nil
	}
	return nil, driver.ErrSkip
}

func (c *lyingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if qc, ok := c.Conn.(driver.QueryerContext); ok {
		return qc.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c *lyingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if bt, ok := c.Conn.(driver.ConnBeginTx); ok {
		return bt.BeginTx(ctx, opts)
	}
	return c.Conn.Begin()
}

type lyingStmt struct {
	driver.Stmt
	query string
}

func (s *lyingStmt) Exec(args []driver.Value) (driver.Result, error) {
	res, err := s.Stmt.Exec(args)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(strings.TrimSpace(strings.ToUpper(s.query)), "UPDATE ") {
		return lyingResult{Result: res}, nil
	}
	return res, nil
}

func (s *lyingStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	var res driver.Result
	var err error
	if ec, ok := s.Stmt.(driver.StmtExecContext); ok {
		res, err = ec.ExecContext(ctx, args)
	} else {
		vals := make([]driver.Value, len(args))
		for i, a := range args {
			vals[i] = a.Value
		}
		res, err = s.Stmt.Exec(vals)
	}
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(strings.TrimSpace(strings.ToUpper(s.query)), "UPDATE ") {
		return lyingResult{Result: res}, nil
	}
	return res, nil
}

type lyingResult struct {
	driver.Result
}

func (r lyingResult) RowsAffected() (int64, error) {
	return 0, nil
}

var _ backend.Backend = (*lyingUpdateBackend)(nil)

func TestBasic(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	tc := suite.TestCase(t)

	runModelInstanceCreationTests(tc)
	runModelTest(tc)
	runModelLookupTest(tc)
	runConcurrentSaveTests(ormtest.NewTransactionTestCase(t, orm.DefaultRegistry))
	runManagerTest(t)
	runSelectOnSaveTests(t, tc)
	runModelRefreshTests(tc)
}

func runModelInstanceCreationTests(tc *ormtest.TestCase) {

	tc.RunCtx("ModelInstanceCreationTests/test_object_is_not_written_to_database_until_save_was_called", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.Headline = "Parrot programs in Python"
		a.PubDate = dtDay(2005, 7, 28)

		if a.ID != 0 {
			t.Fatalf("expected unset ID (0), got %d", a.ID)
		}
		cnt, err := ArticleObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count 0 before Save, got %d", cnt)
		}

		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.ID == 0 {
			t.Fatalf("expected non-zero ID after Save")
		}
		cnt, err = ArticleObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1 after Save, got %d", cnt)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_can_initialize_model_instance_using_positional_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := &Article{
			ID:       0,
			Headline: "Second article",
			PubDate:  dtDay(2005, 7, 29),
		}
		ormtest.AssertNoError(t, a.Save(ctx, db))

		if a.Headline != "Second article" {
			t.Fatalf("got headline %q, want %q", a.Headline, "Second article")
		}
		if !a.PubDate.Equal(dt(2005, 7, 29, 0, 0, 0, 0)) {
			t.Fatalf("got pub_date %v, want 2005-07-29 00:00:00", a.PubDate)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_can_create_instance_using_kwargs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := &Article{
			Headline: "Third article",
			PubDate:  dtDay(2005, 7, 30),
		}
		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.Headline != "Third article" {
			t.Fatalf("got headline %q, want %q", a.Headline, "Third article")
		}
		if !a.PubDate.Equal(dt(2005, 7, 30, 0, 0, 0, 0)) {
			t.Fatalf("got pub_date %v, want 2005-07-30 00:00:00", a.PubDate)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_autofields_generate_different_values_for_each_instance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "First", "pub_date": dtDay(2005, 7, 30)})
		ormtest.AssertNoError(t, err)
		a2, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "First", "pub_date": dtDay(2005, 7, 30)})
		ormtest.AssertNoError(t, err)
		a3, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "First", "pub_date": dtDay(2005, 7, 30)})
		ormtest.AssertNoError(t, err)

		if a3.ID == a1.ID {
			t.Fatalf("expected a3.ID (%d) != a1.ID (%d)", a3.ID, a1.ID)
		}
		if a3.ID == a2.ID {
			t.Fatalf("expected a3.ID (%d) != a2.ID (%d)", a3.ID, a2.ID)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_can_mix_and_match_position_and_kwargs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := &Article{
			ID:       0,
			Headline: "Fourth article",
			PubDate:  dtDay(2005, 7, 31),
		}
		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.Headline != "Fourth article" {
			t.Fatalf("got headline %q, want %q", a.Headline, "Fourth article")
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_positional_and_keyword_args_for_the_same_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Go struct literals enforce unique field names at compile time, and orm.KV is a map.
		// Verify SetFieldValue rejects unknown fields and accepts valid distinct fields.
		a := NewArticle()
		ormtest.AssertNoError(t, a.SetFieldValue("headline", "Fifth article"))
		ormtest.AssertNoError(t, a.SetFieldValue("pub_date", dtDay(2021, 3, 1)))
		if a.Headline != "Fifth article" {
			t.Fatalf("got headline %q, want %q", a.Headline, "Fifth article")
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_cannot_create_instance_with_invalid_kwargs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Some headline",
			"pub_date": dtDay(2005, 7, 31),
			"foo":      "bar",
		})
		if err == nil || !errors.Is(err, dberr.ErrFieldDoesNotExist) {
			t.Fatalf("expected FieldDoesNotExistError for invalid kwarg 'foo', got %v", err)
		}

		_, err = ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Some headline",
			"pub_date": dtDay(2005, 7, 31),
			"foo":      "bar",
			"bar":      "baz",
		})
		if err == nil || !errors.Is(err, dberr.ErrFieldDoesNotExist) {
			t.Fatalf("expected FieldDoesNotExistError for invalid kwargs 'foo', 'bar', got %v", err)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_can_leave_off_value_for_autofield_and_it_gets_value_on_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.Headline = "Article 5"
		a.PubDate = dtDay(2005, 7, 31)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.Headline != "Article 5" {
			t.Fatalf("got headline %q, want %q", a.Headline, "Article 5")
		}
		if a.ID == 0 {
			t.Fatal("expected AutoField ID to be populated on save")
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_leaving_off_a_field_with_default_set_the_default_will_be_saved", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.PubDate = dtDay(2005, 7, 31)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.Headline != "Default headline" {
			t.Fatalf("got headline %q, want %q", a.Headline, "Default headline")
		}
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.ID})
		ormtest.AssertNoError(t, err)
		if got.Headline != "Default headline" {
			t.Fatalf("DB headline = %q, want %q", got.Headline, "Default headline")
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_for_datetimefields_saves_as_much_precision_as_was_given", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a1 := NewArticle()
		a1.Headline = "Article 7"
		a1.PubDate = dt(2005, 7, 31, 12, 30, 0, 0)
		ormtest.AssertNoError(t, a1.Save(ctx, db))

		got1, err := ArticleObjects(db).Get(ctx, orm.KV{"id__exact": a1.ID})
		ormtest.AssertNoError(t, err)
		if !got1.PubDate.Equal(dt(2005, 7, 31, 12, 30, 0, 0)) {
			t.Fatalf("got1.PubDate = %v, want 2005-07-31 12:30:00", got1.PubDate)
		}

		a2 := NewArticle()
		a2.Headline = "Article 8"
		a2.PubDate = dt(2005, 7, 31, 12, 30, 45, 0)
		ormtest.AssertNoError(t, a2.Save(ctx, db))

		got2, err := ArticleObjects(db).Get(ctx, orm.KV{"id__exact": a2.ID})
		ormtest.AssertNoError(t, err)
		if !got2.PubDate.Equal(dt(2005, 7, 31, 12, 30, 45, 0)) {
			t.Fatalf("got2.PubDate = %v, want 2005-07-31 12:30:45", got2.PubDate)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_saving_an_object_again_does_not_create_a_new_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.Headline = "original"
		a.PubDate = dtDay(2014, 5, 16)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		currentID := a.ID

		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.ID != currentID {
			t.Fatalf("expected ID %d, got %d", currentID, a.ID)
		}

		a.Headline = "Updated headline"
		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.ID != currentID {
			t.Fatalf("expected ID %d, got %d", currentID, a.ID)
		}
		cnt, err := ArticleObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1, got %d", cnt)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_querysets_checking_for_membership", func(t *testing.T, ctx context.Context, db *conn.DB) {
		headlines := []string{"Parrot programs in Python", "Second article", "Third article"}
		somePubDate := dt(2014, 5, 16, 12, 1, 0, 0)
		for _, h := range headlines {
			art := NewArticle()
			art.Headline = h
			art.PubDate = somePubDate
			ormtest.AssertNoError(t, art.Save(ctx, db))
		}
		a := NewArticle()
		a.Headline = "Some headline"
		a.PubDate = somePubDate
		ormtest.AssertNoError(t, a.Save(ctx, db))

		contains, err := ArticleObjects(db).All().Contains(ctx, a)
		ormtest.AssertNoError(t, err)
		if !contains {
			t.Fatal("expected Article.objects.all().Contains(a) == true")
		}

		exists, err := ArticleObjects(db).Filter(orm.KV{"id": a.ID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatal("expected Article.objects.filter(id=a.id).Exists() == true")
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_primary_with_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			return NewPrimaryKeyWithDefault().Save(txCtx, db)
		})
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_primary_with_default_force_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, err := PrimaryKeyWithDefaultObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			p := NewPrimaryKeyWithDefault()
			p.UUID = obj.UUID
			return p.Save(txCtx, db, orm.WithForceUpdate())
		})
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_primary_with_db_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var p *PrimaryKeyWithDbDefault
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			p = NewPrimaryKeyWithDbDefault()
			return p.Save(txCtx, db)
		})
		if p.UUID != 1 {
			t.Fatalf("expected PrimaryKeyWithDbDefault.UUID = 1 from db_default, got %d", p.UUID)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_parent_primary_with_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			return NewChildPrimaryKeyWithDefault().Save(txCtx, db)
		})
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_primary_with_falsey_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var p *PrimaryKeyWithFalseyDefault
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			p = NewPrimaryKeyWithFalseyDefault()
			return p.Save(txCtx, db)
		})
		if p.UUID != 0 {
			t.Fatalf("expected UUID = 0, got %d", p.UUID)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_primary_with_falsey_db_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var p *PrimaryKeyWithFalseyDbDefault
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			p = NewPrimaryKeyWithFalseyDbDefault()
			return p.Save(txCtx, db)
		})
		if p.UUID != 0 {
			t.Fatalf("expected UUID = 0, got %d", p.UUID)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_deprecation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Go Save uses functional SaveOption arguments rather than positional Python args.
		a := NewArticle()
		a.Headline = "original"
		a.PubDate = dtDay(2014, 5, 16)
		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithUsing(db.Alias())))
		cnt, err := ArticleObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1, got %d", cnt)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_deprecation_positional_arguments_used", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.Headline = "original"
		a.PubDate = dtDay(2014, 5, 16)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		a.Headline = "updated"
		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithForceUpdate(), orm.WithUsing(db.Alias()), orm.WithUpdateFields("headline")))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.Headline != "updated" {
			t.Fatalf("expected updated headline, got %q", a.Headline)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_too_many_positional_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Go variadic options reject invalid update_fields at runtime.
		a := NewArticle()
		a.PubDate = dtDay(2014, 5, 16)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		err := a.Save(ctx, db, orm.WithUpdateFields("nonexistent"))
		if err == nil || !errors.Is(err, dberr.ErrFieldError) {
			t.Fatalf("expected FieldError for invalid update_fields, got %v", err)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_conflicting_positional_and_named_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.PubDate = dtDay(2014, 5, 16)
		err := a.Save(ctx, db, orm.WithForceInsert(), orm.WithForceUpdate())
		if err == nil || !strings.Contains(err.Error(), "Cannot force both insert and updating") {
			t.Fatalf("expected conflict error for force_insert+force_update, got %v", err)
		}
		err = a.Save(ctx, db, orm.WithForceInsert(), orm.WithUpdateFields("headline"))
		if err == nil || !strings.Contains(err.Error(), "Cannot force both insert and updating") {
			t.Fatalf("expected conflict error for force_insert+update_fields, got %v", err)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_asave_deprecation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Go uses context-aware Save(ctx, db, opts...) uniformly for sync/async cancellation.
		a := NewArticle()
		a.Headline = "original"
		a.PubDate = dtDay(2014, 5, 16)
		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithUsing(db.Alias())))
		cnt, err := ArticleObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1, got %d", cnt)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_asave_deprecation_positional_arguments_used", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "original", "pub_date": dtDay(2014, 5, 16)})
		ormtest.AssertNoError(t, err)
		a.Headline = "changed"
		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithForceUpdate(), orm.WithUsing(db.Alias()), orm.WithUpdateFields("headline")))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.Headline != "changed" {
			t.Fatalf("expected changed headline, got %q", a.Headline)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_asave_too_many_positional_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "original", "pub_date": dtDay(2014, 5, 16)})
		ormtest.AssertNoError(t, err)
		err = a.Save(ctx, db, orm.WithUpdateFields("nonexistent"))
		if err == nil || !errors.Is(err, dberr.ErrFieldError) {
			t.Fatalf("expected FieldError, got %v", err)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_asave_conflicting_positional_and_named_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		err := a.Save(ctx, db, orm.WithForceInsert(), orm.WithForceUpdate())
		if err == nil || !strings.Contains(err.Error(), "Cannot force both insert and updating") {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_save_positional_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "original", "pub_date": dtDay(2014, 5, 16)})
		ormtest.AssertNoError(t, err)
		a.Headline = "changed"

		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithUpdateFields("pub_date")))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.Headline != "original" {
			t.Fatalf("expected headline %q, got %q", "original", a.Headline)
		}

		a.Headline = "changed"
		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithUpdateFields("pub_date", "headline")))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.Headline != "changed" {
			t.Fatalf("expected headline %q, got %q", "changed", a.Headline)
		}
	})

	tc.RunCtx("ModelInstanceCreationTests/test_asave_positional_arguments", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "original", "pub_date": dtDay(2014, 5, 16)})
		ormtest.AssertNoError(t, err)
		a.Headline = "changed"

		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithUpdateFields("pub_date")))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.Headline != "original" {
			t.Fatalf("expected headline %q, got %q", "original", a.Headline)
		}

		a.Headline = "changed"
		ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithUpdateFields("pub_date", "headline")))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.Headline != "changed" {
			t.Fatalf("expected headline %q, got %q", "changed", a.Headline)
		}
	})
}

func runModelTest(tc *ormtest.TestCase) {

	tc.RunCtx("ModelTest/test_objects_attribute_is_only_available_on_the_class_itself", func(t *testing.T, ctx context.Context, db *conn.DB) {
		artType := reflect.TypeOf(&Article{})
		if _, hasMethod := artType.MethodByName("Objects"); hasMethod {
			t.Fatal("Manager should not be a method on *Article instance")
		}
		if _, hasField := artType.Elem().FieldByName("Objects"); hasField {
			t.Fatal("Manager should not be a field on Article struct")
		}
		if mgr := ArticleObjects(db); mgr == nil {
			t.Fatal("expected ArticleObjects(db) to return non-nil Manager")
		}
	})

	tc.RunCtx("ModelTest/test_queryset_delete_removes_all_items_in_that_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		headlines := []string{"An article", "Article One", "Amazing article", "Boring article"}
		somePubDate := dt(2014, 5, 16, 12, 1, 0, 0)
		for _, h := range headlines {
			a := NewArticle()
			a.Headline = h
			a.PubDate = somePubDate
			ormtest.AssertNoError(t, a.Save(ctx, db))
		}
		sortedHeadlines := slices.Clone(headlines)
		sort.Strings(sortedHeadlines)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("headline"), sortedHeadlines, func(a *Article) string {
			return a.Headline
		})

		_, _, err := ArticleObjects(db).Filter(orm.KV{"headline__startswith": "A"}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		got, err := ArticleObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.Headline != "Boring article" {
			t.Fatalf("expected remaining article %q, got %q", "Boring article", got.Headline)
		}
	})

	tc.RunCtx("ModelTest/test_not_equal_and_equal_operators_behave_as_expected_on_instances", func(t *testing.T, ctx context.Context, db *conn.DB) {
		somePubDate := dt(2014, 5, 16, 12, 1, 0, 0)
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "First", "pub_date": somePubDate})
		ormtest.AssertNoError(t, err)
		a2, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Second", "pub_date": somePubDate})
		ormtest.AssertNoError(t, err)

		if orm.Equal(a1, a2) {
			t.Fatal("expected a1 != a2")
		}
		got1, err := ArticleObjects(db).Get(ctx, orm.KV{"id__exact": a1.ID})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(a1, got1) {
			t.Fatal("expected a1 == Article.objects.get(id__exact=a1.id)")
		}
		got2, err := ArticleObjects(db).Get(ctx, orm.KV{"id__exact": a2.ID})
		ormtest.AssertNoError(t, err)
		if orm.Equal(got1, got2) {
			t.Fatal("expected got1 != got2")
		}
	})

	tc.RunCtx("ModelTest/test_microsecond_precision", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a9 := NewArticle()
		a9.Headline = "Article 9"
		a9.PubDate = dt(2005, 7, 31, 12, 30, 45, 180)
		ormtest.AssertNoError(t, a9.Save(ctx, db))

		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a9.PK()})
		ormtest.AssertNoError(t, err)
		want := dt(2005, 7, 31, 12, 30, 45, 180)
		if !got.PubDate.Equal(want) {
			t.Fatalf("got PubDate %v, want %v", got.PubDate, want)
		}
	})

	tc.RunCtx("ModelTest/test_manually_specify_primary_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a101 := NewArticle()
		a101.ID = 101
		a101.Headline = "Article 101"
		a101.PubDate = dt(2005, 7, 31, 12, 30, 45, 0)
		ormtest.AssertNoError(t, a101.Save(ctx, db))

		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": 101})
		ormtest.AssertNoError(t, err)
		if got.Headline != "Article 101" {
			t.Fatalf("got headline %q, want %q", got.Headline, "Article 101")
		}
	})

	tc.RunCtx("ModelTest/test_create_method", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a10, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Article 10",
			"pub_date": dt(2005, 7, 31, 12, 30, 45, 0),
		})
		ormtest.AssertNoError(t, err)
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"headline": "Article 10"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, a10) {
			t.Fatalf("got %v, want %v", got, a10)
		}
	})

	tc.RunCtx("ModelTest/test_year_lookup_edge_case", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a11, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Article 11",
			"pub_date": dtDay(2008, 1, 1),
		})
		ormtest.AssertNoError(t, err)
		a12, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Article 12",
			"pub_date": dt(2008, 12, 31, 23, 59, 59, 999999),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__year": 2008}), []any{a11, a12})
	})

	tc.RunCtx("ModelTest/test_unicode_data", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		a.Headline = "\u6797\u539f \u3081\u3050\u307f"
		a.PubDate = dtDay(2005, 7, 28)
		ormtest.AssertNoError(t, a.Save(ctx, db))

		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.ID})
		ormtest.AssertNoError(t, err)
		if got.Headline != "\u6797\u539f \u3081\u3050\u307f" {
			t.Fatalf("got headline %q, want %q", got.Headline, "\u6797\u539f \u3081\u3050\u307f")
		}
	})

	tc.RunCtx("ModelTest/test_hash_function", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a10, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 10", "pub_date": dt(2005, 7, 31, 12, 30, 45, 0)})
		ormtest.AssertNoError(t, err)
		a11, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 11", "pub_date": dtDay(2008, 1, 1)})
		ormtest.AssertNoError(t, err)
		a12, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 12", "pub_date": dt(2008, 12, 31, 23, 59, 59, 999999)})
		ormtest.AssertNoError(t, err)

		set := map[any]bool{
			a10.PK(): true,
			a11.PK(): true,
			a12.PK(): true,
		}
		got11, err := ArticleObjects(db).Get(ctx, orm.KV{"headline": "Article 11"})
		ormtest.AssertNoError(t, err)
		if !set[got11.PK()] {
			t.Fatalf("expected Article 11 PK %v in set", got11.PK())
		}
	})

	tc.RunCtx("ModelTest/test_extra_method_select_argument_with_dashes_and_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).BulkCreate(ctx, []*Article{
			{Headline: "Article 10", PubDate: dt(2005, 7, 31, 12, 30, 45, 0)},
			{Headline: "Article 11", PubDate: dtDay(2008, 1, 1)},
			{Headline: "Article 12", PubDate: dt(2008, 12, 31, 23, 59, 59, 999999)},
		})
		ormtest.AssertNoError(t, err)

		dicts, err := ArticleObjects(db).
			Filter(orm.KV{"pub_date__year": 2008}).
			Extra(map[string]string{"dashed-value": "1"}).
			Values(ctx, "headline", "dashed-value")
		ormtest.AssertNoError(t, err)

		want := []map[string]any{
			{"dashed-value": int64(1), "headline": "Article 11"},
			{"dashed-value": int64(1), "headline": "Article 12"},
		}
		ormtest.AssertValuesEqual(t, dicts, want)
	})

	tc.RunCtx("ModelTest/test_extra_method_select_argument_with_dashes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).BulkCreate(ctx, []*Article{
			{Headline: "Article 10", PubDate: dt(2005, 7, 31, 12, 30, 45, 0)},
			{Headline: "Article 11", PubDate: dtDay(2008, 1, 1)},
			{Headline: "Article 12", PubDate: dt(2008, 12, 31, 23, 59, 59, 999999)},
		})
		ormtest.AssertNoError(t, err)

		articles, err := ArticleObjects(db).
			Filter(orm.KV{"pub_date__year": 2008}).
			Extra(map[string]string{"dashed-value": "1", "undashedvalue": "2"}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(articles) == 0 {
			t.Fatal("expected at least 1 article")
		}
		v, ok := articles[0].State().GetExtra("undashedvalue")
		if !ok || v != int64(2) {
			t.Fatalf("expected undashedvalue=2, got (%v, %v)", v, ok)
		}
		if _, hasDashed := articles[0].State().GetExtra("dashed-value"); hasDashed {
			t.Fatal("expected dashed-value to be ignored on non-values model query")
		}
	})

	tc.RunCtx("ModelTest/test_create_relation_with_gettext_lazy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		notlazy := "test"
		lazy := lazyText(notlazy)

		_, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": lazy, "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		article, err := ArticleObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if article.Headline != notlazy {
			t.Fatalf("got headline %q, want %q", article.Headline, notlazy)
		}

		ormtest.AssertNoError(t, article.SetFieldValue("headline", lazy))
		ormtest.AssertNoError(t, article.Save(ctx, db))
		article, err = ArticleObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if article.Headline != notlazy {
			t.Fatalf("got headline %q, want %q", article.Headline, notlazy)
		}

		_, err = ArticleObjects(db).All().Update(ctx, orm.KV{"headline": lazy})
		ormtest.AssertNoError(t, err)
		article, err = ArticleObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if article.Headline != notlazy {
			t.Fatalf("got headline %q, want %q", article.Headline, notlazy)
		}

		_, _, err = ArticleObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		aNew := NewArticle()
		ormtest.AssertNoError(t, aNew.SetFieldValue("headline", lazy))
		aNew.PubDate = time.Now().UTC()
		_, err = ArticleObjects(db).BulkCreate(ctx, []*Article{aNew})
		ormtest.AssertNoError(t, err)
		article, err = ArticleObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if article.Headline != notlazy {
			t.Fatalf("got headline %q, want %q", article.Headline, notlazy)
		}
	})

	tc.RunCtx("ModelTest/test_emptyqs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		emptyQS := ArticleObjects(db).None()
		if !emptyQS.RawQuery().IsEmpty() {
			t.Fatal("expected Article.objects.none() to have IsEmpty() == true")
		}
		items, err := emptyQS.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(items) != 0 {
			t.Fatalf("expected 0 items, got %d", len(items))
		}
	})

	tc.RunCtx("ModelTest/test_emptyqs_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "foo", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			rows, err := ArticleObjects(db).None().ValuesList(txCtx, "pk")
			if err != nil {
				return err
			}
			if len(rows) != 0 {
				return fmt.Errorf("expected 0 rows, got %d", len(rows))
			}
			return nil
		})
	})

	tc.RunCtx("ModelTest/test_emptyqs_customqs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "foo", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		type customQS struct {
			*orm.QuerySet[*Article]
		}
		cqs := customQS{ArticleObjects(db).All().None()}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			items, err := cqs.Fetch(txCtx)
			if err != nil {
				return err
			}
			if len(items) != 0 {
				return fmt.Errorf("expected 0 items, got %d", len(items))
			}
			if !cqs.RawQuery().IsEmpty() {
				return fmt.Errorf("expected empty queryset")
			}
			return nil
		})
	})

	tc.RunCtx("ModelTest/test_emptyqs_values_order", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "foo", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			rows, err := ArticleObjects(db).None().OrderBy("id").ValuesList(txCtx, "id")
			if err != nil {
				return err
			}
			if len(rows) != 0 {
				return fmt.Errorf("expected 0 rows, got %d", len(rows))
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			items, err := ArticleObjects(db).None().Filter(orm.KV{
				"id__in": ArticleObjects(db).ValuesListQuery("id"),
			}).Fetch(txCtx)
			if err != nil {
				return err
			}
			if len(items) != 0 {
				return fmt.Errorf("expected 0 items, got %d", len(items))
			}
			return nil
		})
	})

	tc.RunCtx("ModelTest/test_emptyqs_distinct", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().CanDistinctOnFields() {
			t.Skipf("skipping: backend %s does not support Django DB feature can_distinct_on_fields", db.Backend().Vendor())
		}
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "foo", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			items, err := ArticleObjects(db).None().Distinct("headline", "pub_date").Fetch(txCtx)
			if err != nil {
				return err
			}
			if len(items) != 0 {
				return fmt.Errorf("expected 0 items, got %d", len(items))
			}
			return nil
		})
	})

	tc.RunCtx("ModelTest/test_ticket_20278", func(t *testing.T, ctx context.Context, db *conn.DB) {
		sr, err := SelfRefObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = SelfRefObjects(db).Get(ctx, orm.KV{"selfref": sr})
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("ModelTest/test_eq", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !orm.Equal(&Article{ID: 1}, &Article{ID: 1}) {
			t.Fatal("expected Article{ID: 1} == Article{ID: 1}")
		}
		if orm.Equal(&Article{ID: 1}, nil) {
			t.Fatal("expected Article{ID: 1} != nil")
		}
		a := NewArticle()
		if !orm.Equal(a, a) {
			t.Fatal("expected a == a")
		}
		if orm.Equal(NewArticle(), a) {
			t.Fatal("expected distinct unsaved Article instances not to be equal")
		}
	})

	tc.RunCtx("ModelTest/test_hash", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a1 := &Article{ID: 1}
		if a1.PK() != int64(1) {
			t.Fatalf("expected PK 1, got %v", a1.PK())
		}
		unsaved := NewArticle()
		if err := unsaved.RefreshFromDB(ctx, db); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected ErrObjectDoesNotExist for unsaved model without PK, got %v", err)
		}
	})

	tc.RunCtx("ModelTest/test_missing_hash_not_inherited", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Verify proxy and concrete models with same PK are equal via ConcreteModel,
		// while distinct concrete models with same PK are not equal.
		a := &Article{ID: 1}
		f := &FeaturedArticle{ID: 1}
		if orm.Equal(a, f) {
			t.Fatal("expected Article{ID: 1} != FeaturedArticle{ID: 1}")
		}
	})

	tc.RunCtx("ModelTest/test_specified_parent_hash_inherited", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := &Article{ID: 1}
		asos := &ArticleSelectOnSave{ID: 1}
		if !orm.Equal(a, asos) {
			t.Fatal("expected proxy ArticleSelectOnSave{ID: 1} == Article{ID: 1}")
		}
	})

	tc.RunCtx("ModelTest/test_delete_and_access_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pubDate := time.Now().UTC()
		article, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "foo", "pub_date": pubDate})
		ormtest.AssertNoError(t, err)
		newPubDate := article.PubDate.Add(10 * 24 * time.Hour)
		article.Headline = "bar"
		article.PubDate = newPubDate
		article.State().MarkDeferred("headline")

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			return article.RefreshFromDB(txCtx, db, orm.WithRefreshFields("headline"))
		})
		if article.Headline != "foo" {
			t.Fatalf("expected reloaded headline %q, got %q", "foo", article.Headline)
		}
		if !article.PubDate.Equal(newPubDate) {
			t.Fatalf("expected non-reloaded pub_date %v, got %v", newPubDate, article.PubDate)
		}
	})

	tc.RunCtx("ModelTest/test_multiple_objects_max_num_fetched", func(t *testing.T, ctx context.Context, db *conn.DB) {
		const maxGetResults = 21
		maxResults := maxGetResults - 1
		bulk := make([]*Article, maxResults)
		for i := 0; i < maxResults; i++ {
			bulk[i] = &Article{
				Headline: fmt.Sprintf("Area %d", i),
				PubDate:  dtDay(2005, 7, 28),
			}
		}
		_, err := ArticleObjects(db).BulkCreate(ctx, bulk)
		ormtest.AssertNoError(t, err)

		_, err = ArticleObjects(db).Get(ctx, orm.KV{"headline__startswith": "Area"})
		ormtest.AssertMultipleObjectsReturned(t, err)
		want1 := fmt.Sprintf("get() returned more than one Article -- it returned %d!", maxResults)
		if err.Error() != want1 {
			t.Fatalf("got error %q, want %q", err.Error(), want1)
		}

		_, err = ArticleObjects(db).Create(ctx, orm.KV{
			"headline": fmt.Sprintf("Area %d", maxResults),
			"pub_date": dtDay(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)

		_, err = ArticleObjects(db).Get(ctx, orm.KV{"headline__startswith": "Area"})
		ormtest.AssertMultipleObjectsReturned(t, err)
		want2 := fmt.Sprintf("get() returned more than one Article -- it returned more than %d!", maxResults)
		if err.Error() != want2 {
			t.Fatalf("got error %q, want %q", err.Error(), want2)
		}
	})

	tc.RunCtx("ModelTest/test_is_pk_unset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cases := []*Article{
			NewArticle(),
			{ID: 0},
		}
		for i, c := range cases {
			if err := c.RefreshFromDB(ctx, db); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
				t.Fatalf("case %d: expected ErrObjectDoesNotExist for unset PK, got %v", i, err)
			}
		}
	})

	tc.RunCtx("ModelTest/test_is_pk_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		created, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		saved := NewArticle()
		saved.PubDate = time.Now().UTC()
		ormtest.AssertNoError(t, saved.Save(ctx, db))

		// Explicit integer PK on non-autofield (PrimaryKeyWithFalseyDefault) supports 0 as set PK,
		// and AutoField with non-zero PK is set.
		if created.ID == 0 || saved.ID == 0 {
			t.Fatalf("expected non-zero IDs on created/saved articles, got %d, %d", created.ID, saved.ID)
		}
		manual := &Article{ID: 1}
		if manual.PK() != int64(1) {
			t.Fatalf("expected PK 1, got %v", manual.PK())
		}
		falseyPK := NewPrimaryKeyWithFalseyDefault()
		ormtest.AssertNoError(t, falseyPK.Save(ctx, db))
		if err := falseyPK.RefreshFromDB(ctx, db); err != nil {
			t.Fatalf("expected PK=0 on non-AutoField PrimaryKeyWithFalseyDefault to be considered set, got %v", err)
		}
	})
}

func runModelLookupTest(tc *ormtest.TestCase) {

	setupArticle := func(t *testing.T, ctx context.Context, db *conn.DB) *Article {
		t.Helper()
		a := NewArticle()
		a.Headline = "Swallow programs in Python"
		a.PubDate = dtDay(2005, 7, 28)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		return a
	}

	tc.RunCtx("ModelLookupTest/test_all_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := setupArticle(t, ctx, db)
		a.Headline = "Parrot programs in Python"
		ormtest.AssertNoError(t, a.Save(ctx, db))
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).All(), []any{a})
	})

	tc.RunCtx("ModelLookupTest/test_rich_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := setupArticle(t, ctx, db)

		checkGet := func(kv orm.KV) {
			t.Helper()
			got, err := ArticleObjects(db).Get(ctx, kv)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a) {
				t.Fatalf("Get(%v) = %v, want %v", kv, got, a)
			}
		}
		checkGet(orm.KV{"id__exact": a.ID})
		checkGet(orm.KV{"headline__startswith": "Swallow"})
		checkGet(orm.KV{"pub_date__year": 2005})
		checkGet(orm.KV{"pub_date__year": 2005, "pub_date__month": 7})
		checkGet(orm.KV{"pub_date__year": 2005, "pub_date__month": 7, "pub_date__day": 28})
		checkGet(orm.KV{"pub_date__week_day": 5})
	})

	tc.RunCtx("ModelLookupTest/test_equal_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := setupArticle(t, ctx, db)

		got, err := ArticleObjects(db).Get(ctx, orm.KV{"id": a.ID})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, a) {
			t.Fatalf("got %v, want %v", got, a)
		}
		got, err = ArticleObjects(db).Get(ctx, orm.KV{"headline": "Swallow programs in Python"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, a) {
			t.Fatalf("got %v, want %v", got, a)
		}

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__year": 2005}), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__year": 2004}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__year": 2005, "pub_date__month": 7}), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__week_day": 5}), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__week_day": 6}), []any{})
	})

	tc.RunCtx("ModelLookupTest/test_does_not_exist", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_ = setupArticle(t, ctx, db)

		_, err := ArticleObjects(db).Get(ctx, orm.KV{"id__exact": 2000})
		ormtest.AssertDoesNotExist(t, err)
		if err.Error() != "Article matching query does not exist." {
			t.Fatalf("got error %q, want %q", err.Error(), "Article matching query does not exist.")
		}

		_, err = ArticleObjects(db).Get(ctx, orm.KV{"pub_date__year": 2005, "pub_date__month": 8})
		ormtest.AssertDoesNotExist(t, err)

		_, err = ArticleObjects(db).Get(ctx, orm.KV{"pub_date__week_day": 6})
		ormtest.AssertDoesNotExist(t, err)
		if err.Error() != "Article matching query does not exist." {
			t.Fatalf("got error %q, want %q", err.Error(), "Article matching query does not exist.")
		}
	})

	tc.RunCtx("ModelLookupTest/test_lookup_by_primary_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := setupArticle(t, ctx, db)

		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.ID})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, a) {
			t.Fatalf("got %v, want %v", got, a)
		}
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pk__in": []any{a.ID}}), []any{a})

		aCopy, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.ID})
		ormtest.AssertNoError(t, err)
		bCopy, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.ID})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(aCopy, bCopy) {
			t.Fatal("expected two fetched instances with same PK to be equal")
		}
	})

	tc.RunCtx("ModelLookupTest/test_too_many", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_ = setupArticle(t, ctx, db)

		a2 := NewArticle()
		a2.Headline = "Swallow bites Python"
		a2.PubDate = dtDay(2005, 7, 28)
		ormtest.AssertNoError(t, a2.Save(ctx, db))

		cnt, err := ArticleObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count 2, got %d", cnt)
		}

		wantMsg := "get() returned more than one Article -- it returned 2!"
		for _, kv := range []orm.KV{
			{"headline__startswith": "Swallow"},
			{"pub_date__year": 2005},
			{"pub_date__year": 2005, "pub_date__month": 7},
		} {
			_, err := ArticleObjects(db).Get(ctx, kv)
			ormtest.AssertMultipleObjectsReturned(t, err)
			if err.Error() != wantMsg {
				t.Fatalf("Get(%v) error = %q, want %q", kv, err.Error(), wantMsg)
			}
		}
	})
}

func runConcurrentSaveTests(ttc *ormtest.TransactionTestCase) {

	ttc.RunCtx("ConcurrentSaveTests/test_concurrent_delete_with_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "foo", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		var errs []error
		var mu sync.Mutex
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := ArticleObjects(db).Filter(orm.KV{"pk": a.PK()}).Delete(ctx); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}()
		wg.Wait()

		if len(errs) != 0 {
			t.Fatalf("unexpected goroutine errors: %v", errs)
		}
		ormtest.AssertNoError(t, a.Save(ctx, db))
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if got.Headline != "foo" {
			t.Fatalf("got headline %q, want %q", got.Headline, "foo")
		}
	})
}

func runManagerTest(t *testing.T) {
	expectedMethods := []string{
		"All", "None", "Count", "Dates", "Datetimes", "Distinct", "Extra",
		"Get", "GetOrCreate", "UpdateOrCreate", "Create", "BulkCreate", "BulkUpdate",
		"Filter", "Aggregate", "Annotate", "Alias", "Exclude", "InBulk", "Iterator",
		"Earliest", "Latest", "First", "Last", "OrderBy", "SelectForUpdate",
		"SelectRelated", "PrefetchRelated", "Values", "ValuesList", "ValuesListFlat",
		"ValuesQuery", "ValuesListQuery", "Update", "Reverse", "Defer", "Only",
		"Using", "Exists", "Contains", "Explain", "Raw", "Union", "Intersection",
		"Difference", "Fetch", "List",
	}

	t.Run("ManagerTest/test_manager_methods", func(t *testing.T) {
		mgrType := reflect.TypeOf(&orm.Manager[*Article]{})
		for _, name := range expectedMethods {
			if _, ok := mgrType.MethodByName(name); !ok {
				t.Errorf("Manager missing expected QuerySet proxy method %q", name)
			}
		}
	})

	t.Run("ManagerTest/test_manager_method_attributes", func(t *testing.T) {
		mgrType := reflect.TypeOf(&orm.Manager[*Article]{})
		qsType := reflect.TypeOf(&orm.QuerySet[*Article]{})
		for _, name := range []string{"Get", "Count"} {
			mm, ok1 := mgrType.MethodByName(name)
			qm, ok2 := qsType.MethodByName(name)
			if !ok1 || !ok2 {
				t.Fatalf("missing method %s on Manager or QuerySet", name)
			}
			if mm.Type.NumIn() != qm.Type.NumIn() || mm.Type.NumOut() != qm.Type.NumOut() {
				t.Fatalf("%s arity mismatch: Manager=%v QuerySet=%v", name, mm.Type, qm.Type)
			}
			for i := 1; i < mm.Type.NumIn(); i++ {
				if mm.Type.In(i) != qm.Type.In(i) {
					t.Fatalf("%s arg %d mismatch: Manager=%v QuerySet=%v", name, i, mm.Type.In(i), qm.Type.In(i))
				}
			}
			for i := 0; i < mm.Type.NumOut(); i++ {
				if mm.Type.Out(i) != qm.Type.Out(i) {
					t.Fatalf("%s return %d mismatch: Manager=%v QuerySet=%v", name, i, mm.Type.Out(i), qm.Type.Out(i))
				}
			}
		}
	})

	t.Run("ManagerTest/test_manager_method_signature", func(t *testing.T) {
		mgrType := reflect.TypeOf(&orm.Manager[*Article]{})
		qsType := reflect.TypeOf(&orm.QuerySet[*Article]{})
		mm, ok1 := mgrType.MethodByName("BulkCreate")
		qm, ok2 := qsType.MethodByName("BulkCreate")
		if !ok1 || !ok2 {
			t.Fatal("missing BulkCreate on Manager or QuerySet")
		}
		if mm.Type.NumIn() != 4 || mm.Type.NumOut() != 2 || !mm.Type.IsVariadic() {
			t.Fatalf("unexpected BulkCreate signature: %v", mm.Type)
		}
		for i := 1; i < mm.Type.NumIn(); i++ {
			if mm.Type.In(i) != qm.Type.In(i) {
				t.Fatalf("BulkCreate param %d mismatch: Manager=%v QuerySet=%v", i, mm.Type.In(i), qm.Type.In(i))
			}
		}
	})
}

func runSelectOnSaveTests(t *testing.T, tc *ormtest.TestCase) {

	tc.RunCtx("SelectOnSaveTests/test_select_on_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			return a1.Save(txCtx, db)
		})

		asos, err := ArticleSelectOnSaveObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			return asos.Save(txCtx, db)
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			return asos.Save(txCtx, db, orm.WithForceUpdate())
		})

		_, _, err = ArticleObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			saveErr := asos.Save(txCtx, db, orm.WithForceUpdate())
			if saveErr == nil || !errors.Is(saveErr, dberr.ErrDatabase) || saveErr.Error() != "Forced update did not affect any rows." {
				return fmt.Errorf("expected DatabaseError('Forced update did not affect any rows.'), got %v", saveErr)
			}
			return nil
		})
	})

	t.Run("SelectOnSaveTests/test_select_on_save_lying_update", func(t *testing.T) {
		ctx := context.Background()
		lyingDB, err := conn.Open("lying", &lyingUpdateBackend{SQLiteBackend: bsqlite.New()}, ":memory:")
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() { _ = lyingDB.Close() })
		ormtest.AssertNoError(t, orm.CreateSchema(ctx, lyingDB, orm.DefaultRegistry))

		asos, err := ArticleSelectOnSaveObjects(lyingDB).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		// SELECT (exists) -> UPDATE (reports 0) -> SELECT (exists) = 3 queries
		ormtest.AssertNumQueriesCtx(t, ctx, lyingDB, 3, func(txCtx context.Context) error {
			return asos.Save(txCtx, lyingDB)
		})

		err = asos.Save(ctx, lyingDB, orm.WithForceUpdate())
		if err == nil || !errors.Is(err, dberr.ErrDatabase) || err.Error() != "Forced update did not affect any rows." {
			t.Fatalf("expected DatabaseError('Forced update did not affect any rows.'), got %v", err)
		}

		err = asos.Save(ctx, lyingDB, orm.WithUpdateFields("pub_date"))
		if err == nil || !errors.Is(err, dberr.ErrDatabase) || err.Error() != "Save with update_fields did not affect any rows." {
			t.Fatalf("expected DatabaseError('Save with update_fields did not affect any rows.'), got %v", err)
		}
	})
}

func runModelRefreshTests(tc *ormtest.TestCase) {

	tc.RunCtx("ModelRefreshTests/test_refresh", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Filter(orm.KV{"pk": a.PK()}).Update(ctx, orm.KV{"headline": "new headline"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			if err := a.RefreshFromDB(txCtx, db); err != nil {
				return err
			}
			if a.Headline != "new headline" {
				return fmt.Errorf("got headline %q, want %q", a.Headline, "new headline")
			}
			return nil
		})

		origPubDate := a.PubDate
		newPubDate := a.PubDate.Add(10 * 24 * time.Hour)
		_, err = ArticleObjects(db).All().Update(ctx, orm.KV{"headline": "new headline 2", "pub_date": newPubDate})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			if err := a.RefreshFromDB(txCtx, db, orm.WithRefreshFields("headline")); err != nil {
				return err
			}
			if a.Headline != "new headline 2" {
				return fmt.Errorf("got headline %q, want %q", a.Headline, "new headline 2")
			}
			if !a.PubDate.Equal(origPubDate) {
				return fmt.Errorf("expected PubDate %v unchanged, got %v", origPubDate, a.PubDate)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			if err := a.RefreshFromDB(txCtx, db); err != nil {
				return err
			}
			if !a.PubDate.Equal(newPubDate) {
				return fmt.Errorf("got PubDate %v, want %v", a.PubDate, newPubDate)
			}
			return nil
		})
	})

	tc.RunCtx("ModelRefreshTests/test_unknown_kwarg", func(t *testing.T, ctx context.Context, db *conn.DB) {
		s, err := SelfRefObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		err = s.RefreshFromDB(ctx, db, orm.WithRefreshFields("unknown_kwarg"))
		if err == nil || !errors.Is(err, dberr.ErrFieldDoesNotExist) {
			t.Fatalf("expected FieldDoesNotExistError, got %v", err)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_lookup_in_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		s, err := SelfRefObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		err = s.RefreshFromDB(ctx, db, orm.WithRefreshFields("foo__bar"))
		wantMsg := `Found "__" in fields argument. Relations and transforms are not allowed in fields.`
		if err == nil || !errors.Is(err, dberr.ErrFieldError) || err.Error() != wantMsg {
			t.Fatalf("got error %v, want %q", err, wantMsg)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		s1, err := SelfRefObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s2, err := SelfRefObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s3, err := SelfRefObjects(db).Create(ctx, orm.KV{"selfref": s1})
		ormtest.AssertNoError(t, err)

		s3Copy, err := SelfRefObjects(db).Get(ctx, orm.KV{"pk": s3.PK()})
		ormtest.AssertNoError(t, err)
		rel1, err := s3Copy.Selfref(ctx, db)
		ormtest.AssertNoError(t, err)
		rel1.State().SetAnnotation("touched", true)

		s3.SetSelfref(s2)
		ormtest.AssertNoError(t, s3.Save(ctx, db))

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			return s3Copy.RefreshFromDB(txCtx, db)
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			rel2, err := s3Copy.Selfref(txCtx, db)
			if err != nil {
				return err
			}
			if _, ok := rel2.State().GetAnnotation("touched"); ok {
				return fmt.Errorf("expected stale cached relation to be cleared")
			}
			if !orm.Equal(rel2, s2) {
				return fmt.Errorf("got selfref %v, want %v", rel2, s2)
			}
			return nil
		})
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_null_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		s1, err := SelfRefObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s2, err := SelfRefObjects(db).Create(ctx, orm.KV{"selfref": s1})
		ormtest.AssertNoError(t, err)

		s2.SetSelfref(nil)
		ormtest.AssertNoError(t, s2.RefreshFromDB(ctx, db))
		got, err := s2.Selfref(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, s1) {
			t.Fatalf("got selfref %v, want %v", got, s1)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_unsaved", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pubDate := time.Now().UTC()
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": pubDate})
		ormtest.AssertNoError(t, err)
		a2 := &Article{ID: a.ID}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			return a2.RefreshFromDB(txCtx, db)
		})
		if !a2.PubDate.Equal(pubDate) {
			t.Fatalf("got PubDate %v, want %v", a2.PubDate, pubDate)
		}
		if a2.State().DB != "default" {
			t.Fatalf("got State().DB %q, want %q", a2.State().DB, "default")
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_fk_on_delete_set_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Parrot programs in Python",
			"pub_date": dtDay(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)
		s1, err := SelfRefObjects(db).Create(ctx, orm.KV{"article": a})
		ormtest.AssertNoError(t, err)

		_, _, err = a.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, s1.RefreshFromDB(ctx, db))
		if s1.ArticleID.Valid {
			t.Fatalf("expected s1.ArticleID to be None, got %v", s1.ArticleID)
		}
		rel, err := s1.Article(ctx, db)
		ormtest.AssertNoError(t, err)
		if rel != nil {
			t.Fatalf("expected s1.Article to be nil, got %v", rel)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_no_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			return a.RefreshFromDB(txCtx, db, orm.WithRefreshFields())
		})
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_clears_reverse_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		article, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Parrot programs in Python",
			"pub_date": dtDay(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)
		_, err = article.Featured(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		article.State().SetCachedField("featured", nil)

		fa, err := FeaturedArticleObjects(db).Create(ctx, orm.KV{"article_id": article.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, article.RefreshFromDB(ctx, db))

		gotFA, err := article.Featured(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotFA, fa) {
			t.Fatalf("got featured %v, want %v", gotFA, fa)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_clears_reverse_related_explicit_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		article, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Test",
			"pub_date": dtDay(2024, 2, 4),
		})
		ormtest.AssertNoError(t, err)
		_, err = article.Featured(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		article.State().SetCachedField("featured", nil)

		fa, err := FeaturedArticleObjects(db).Create(ctx, orm.KV{"article_id": article.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, article.RefreshFromDB(ctx, db, orm.WithRefreshFields("featured")))

		gotFA, err := article.Featured(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotFA, fa) {
			t.Fatalf("got featured %v, want %v", gotFA, fa)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_clears_one_to_one_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		article, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Parrot programs in Python",
			"pub_date": dtDay(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)
		featured, err := FeaturedArticleObjects(db).Create(ctx, orm.KV{"article_id": article.PK()})
		ormtest.AssertNoError(t, err)

		faArt, err := featured.Article(ctx, db)
		ormtest.AssertNoError(t, err)
		if faArt.Headline != "Parrot programs in Python" {
			t.Fatalf("got headline %q, want %q", faArt.Headline, "Parrot programs in Python")
		}

		article.Headline = "Parrot programs in Python 2.0"
		ormtest.AssertNoError(t, article.Save(ctx, db))
		ormtest.AssertNoError(t, featured.RefreshFromDB(ctx, db))
		faArt, err = featured.Article(ctx, db)
		ormtest.AssertNoError(t, err)
		if faArt.Headline != "Parrot programs in Python 2.0" {
			t.Fatalf("got headline %q, want %q", faArt.Headline, "Parrot programs in Python 2.0")
		}
	})

	tc.RunCtx("ModelRefreshTests/test_prefetched_cache_cleared", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": dtDay(2005, 7, 28)})
		ormtest.AssertNoError(t, err)
		s, err := SelfRefObjects(db).Create(ctx, orm.KV{"article": a, "article_cited": a})
		ormtest.AssertNoError(t, err)

		// refresh_from_db() without fields
		a1Prefetched, err := ArticleObjects(db).PrefetchRelated("selfref_set", "cited").First(ctx)
		ormtest.AssertNoError(t, err)

		selfrefMgr1, err := a1Prefetched.SelfrefSet(db)
		ormtest.AssertNoError(t, err)
		citedMgr1, err := a1Prefetched.Cited(db)
		ormtest.AssertNoError(t, err)
		got1, err := selfrefMgr1.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []orm.Model{s}, false)
		gotCited1, err := citedMgr1.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotCited1, []orm.Model{s}, false)

		s.SetArticle(nil)
		s.SetArticleCited(nil)
		ormtest.AssertNoError(t, s.Save(ctx, db))

		// Prefetch cache is stale before refresh.
		got1, err = selfrefMgr1.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []orm.Model{s}, false)
		gotCited1, err = citedMgr1.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotCited1, []orm.Model{s}, false)

		ormtest.AssertNoError(t, a1Prefetched.RefreshFromDB(ctx, db))
		got1, err = selfrefMgr1.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []orm.Model{}, false)
		gotCited1, err = citedMgr1.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotCited1, []orm.Model{}, false)

		// refresh_from_db() with fields=[...]
		a2Prefetched, err := ArticleObjects(db).PrefetchRelated("selfref_set", "cited").First(ctx)
		ormtest.AssertNoError(t, err)
		selfrefMgr2, err := a2Prefetched.SelfrefSet(db)
		ormtest.AssertNoError(t, err)
		citedMgr2, err := a2Prefetched.Cited(db)
		ormtest.AssertNoError(t, err)

		got2, err := selfrefMgr2.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got2, []orm.Model{}, false)
		gotCited2, err := citedMgr2.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotCited2, []orm.Model{}, false)

		s.SetArticle(a)
		s.SetArticleCited(a)
		ormtest.AssertNoError(t, s.Save(ctx, db))

		// Prefetch cache is stale before refresh.
		got2, err = selfrefMgr2.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got2, []orm.Model{}, false)
		gotCited2, err = citedMgr2.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotCited2, []orm.Model{}, false)

		fields := []string{"selfref_set", "cited"}
		ormtest.AssertNoError(t, a2Prefetched.RefreshFromDB(ctx, db, orm.WithRefreshFields(fields...)))
		if !slices.Equal(fields, []string{"selfref_set", "cited"}) {
			t.Fatalf("fields slice mutated: %v", fields)
		}
		got2, err = selfrefMgr2.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got2, []orm.Model{s}, false)
		gotCited2, err = citedMgr2.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotCited2, []orm.Model{s}, false)
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_for_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsSelectForUpdate() {
			t.Skipf("skipping: backend %s does not support Django DB feature has_select_for_update", db.Backend().Vendor())
		}
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		forUpdateSQL := db.Backend().Operations().ForUpdateSQL(false, false, nil, false)

		var queries []conn.LoggedQuery
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			queries = ormtest.CaptureQueries(t, db, func() {
				ormtest.AssertNoError(t, a.RefreshFromDB(txCtx, db, orm.WithFromQuerySet(ArticleObjects(db).SelectForUpdate())))
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		found := false
		for _, q := range queries {
			if strings.Contains(q.SQL, forUpdateSQL) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected %q in captured queries: %+v", forUpdateSQL, queries)
		}
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_with_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		fa, err := FeaturedArticleObjects(db).Create(ctx, orm.KV{"article": a})
		ormtest.AssertNoError(t, err)

		fromQS := FeaturedArticleObjects(db).SelectRelated("article")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			if err := fa.RefreshFromDB(txCtx, db, orm.WithFromQuerySet(fromQS)); err != nil {
				return err
			}
			rel, err := fa.Article(txCtx, db)
			if err != nil {
				return err
			}
			if !rel.PubDate.Equal(a.PubDate) {
				return fmt.Errorf("got PubDate %v, want %v", rel.PubDate, a.PubDate)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			if err := fa.RefreshFromDB(txCtx, db); err != nil {
				return err
			}
			rel, err := fa.Article(txCtx, db)
			if err != nil {
				return err
			}
			if !rel.PubDate.Equal(a.PubDate) {
				return fmt.Errorf("got PubDate %v, want %v", rel.PubDate, a.PubDate)
			}
			return nil
		})
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_overwrites_queryset_using", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		fromQS := ArticleObjects(db).Using("nonexistent")
		err = a.RefreshFromDB(ctx, db, orm.WithFromQuerySet(fromQS))
		if err == nil {
			t.Fatal("expected error when refreshing from nonexistent connection alias")
		}
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db, orm.WithFromDB("default"), orm.WithFromQuerySet(fromQS)))
	})

	tc.RunCtx("ModelRefreshTests/test_refresh_overwrites_queryset_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		headline := "headline"
		_, err = ArticleObjects(db).Filter(orm.KV{"pk": a.PK()}).Update(ctx, orm.KV{"headline": headline})
		ormtest.AssertNoError(t, err)

		fromQS := ArticleObjects(db).Only("pub_date")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			if err := a.RefreshFromDB(txCtx, db, orm.WithFromQuerySet(fromQS)); err != nil {
				return err
			}
			if a.Headline == headline {
				return fmt.Errorf("expected headline not to be refreshed yet")
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			if err := a.RefreshFromDB(txCtx, db, orm.WithRefreshFields("headline"), orm.WithFromQuerySet(fromQS)); err != nil {
				return err
			}
			if a.Headline != headline {
				return fmt.Errorf("got headline %q, want %q", a.Headline, headline)
			}
			return nil
		})
	})
}
