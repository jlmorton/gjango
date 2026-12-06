package multiple_database

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

type spyReadRouter struct {
	calls [][2]any // [modelMeta, hints]
}

func (r *spyReadRouter) DBForRead(model *orm.ModelMeta, hints map[string]any) (string, error) {
	r.calls = append(r.calls, [2]any{model, hints})
	return "", nil
}

func TestQueryTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_db_selection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		db := tc.DB()

		if got := BookObjects(db).DBAlias(); got != conn.DefaultAlias {
			t.Fatalf("Book.objects.db = %q, want %q", got, conn.DefaultAlias)
		}
		if got, err := BookObjects(db).All().DBAlias(); err != nil || got != conn.DefaultAlias {
			t.Fatalf("Book.objects.all().db = %q (err=%v), want %q", got, err, conn.DefaultAlias)
		}
		if got, err := BookObjects(db).Using("other").DBAlias(); err != nil || got != "other" {
			t.Fatalf("Book.objects.using(other).db = %q (err=%v), want other", got, err)
		}
		if got := BookObjects(db).DBManager("other").DBAlias(); got != "other" {
			t.Fatalf("Book.objects.db_manager(other).db = %q, want other", got)
		}
		if got, err := BookObjects(db).DBManager("other").All().DBAlias(); err != nil || got != "other" {
			t.Fatalf("Book.objects.db_manager(other).all().db = %q (err=%v), want other", got, err)
		}
	})

	t.Run("test_default_creation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		if _, err := BookObjects(db).Create(ctx, orm.KV{
			"title":     "Pro Django",
			"published": d(2008, 12, 16),
		}); err != nil {
			t.Fatal(err)
		}

		dive := NewBook()
		dive.Title = "Dive into Python"
		dive.Published = d(2009, 5, 4)
		if err := dive.Save(ctx, db); err != nil {
			t.Fatal(err)
		}

		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Pro Django"}); err != nil {
			t.Fatalf("Pro Django should exist on default: %v", err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Pro Django"}); err != nil {
			t.Fatalf("Pro Django should exist on default via using: %v", err)
		}
		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Pro Django"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Pro Django on other = %v, want DoesNotExist", err)
		}

		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatalf("Dive into Python should exist on default: %v", err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatalf("Dive into Python should exist on default via using: %v", err)
		}
		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Dive into Python on other = %v, want DoesNotExist", err)
		}
	})

	t.Run("test_other_creation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title":     "Pro Django",
			"published": d(2008, 12, 16),
		}); err != nil {
			t.Fatal(err)
		}

		dive := NewBook()
		dive.Title = "Dive into Python"
		dive.Published = d(2009, 5, 4)
		if err := dive.Save(ctx, db, orm.WithUsing("other")); err != nil {
			t.Fatal(err)
		}

		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Pro Django"}); err != nil {
			t.Fatalf("Pro Django should exist on other: %v", err)
		}
		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Pro Django"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Pro Django on default = %v, want DoesNotExist", err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Pro Django"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Pro Django on default via using = %v, want DoesNotExist", err)
		}

		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatalf("Dive into Python should exist on other: %v", err)
		}
		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Dive into Python"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Dive into Python on default = %v, want DoesNotExist", err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Dive into Python on default via using = %v, want DoesNotExist", err)
		}
	})

	t.Run("test_refresh", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive := NewBook()
		dive.Title = "Dive into Python"
		dive.Published = d(2009, 5, 4)
		if err := dive.Save(ctx, db, orm.WithUsing("other")); err != nil {
			t.Fatal(err)
		}
		dive2, err := BookObjects(db).Using("other").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		dive2.Title = "Dive into Python (on default)"
		if err := dive2.Save(ctx, db, orm.WithUsing("default")); err != nil {
			t.Fatal(err)
		}
		if err := dive.RefreshFromDB(ctx, db); err != nil {
			t.Fatal(err)
		}
		if dive.Title != "Dive into Python" {
			t.Fatalf("dive.Title = %q, want Dive into Python", dive.Title)
		}
		if err := dive.RefreshFromDB(ctx, db, orm.WithFromDB("default")); err != nil {
			t.Fatal(err)
		}
		if dive.Title != "Dive into Python (on default)" {
			t.Fatalf("dive.Title after refresh(default) = %q", dive.Title)
		}
		if dive.State().DB != "default" {
			t.Fatalf("dive._state.db = %q, want default", dive.State().DB)
		}
	})

	t.Run("test_refresh_router_instance_hint", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		book, err := BookObjects(db).Create(ctx, orm.KV{
			"title":     "Dive Into Python",
			"published": d(1957, 10, 12),
		})
		if err != nil {
			t.Fatal(err)
		}
		spy := &spyReadRouter{}
		restore := orm.OverrideDatabaseRouters(spy)
		defer restore()

		if err := book.RefreshFromDB(ctx, db); err != nil {
			t.Fatal(err)
		}
		if len(spy.calls) != 1 {
			t.Fatalf("db_for_read calls = %d, want 1", len(spy.calls))
		}
		if spy.calls[0][0] != BookMeta {
			t.Fatalf("db_for_read model = %v, want BookMeta", spy.calls[0][0])
		}
		hints, _ := spy.calls[0][1].(map[string]any)
		if hints[orm.HintInstance] != book {
			t.Fatalf("db_for_read hints = %#v, want instance=book", hints)
		}
	})

	t.Run("test_basic_queries", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title":     "Dive into Python",
			"published": d(2009, 5, 4),
		}); err != nil {
			t.Fatal(err)
		}

		dive, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"published": d(2009, 5, 4)})
		if err != nil || dive.Title != "Dive into Python" {
			t.Fatalf("Get(published) on other = %v, err=%v", dive, err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"published": d(2009, 5, 4)}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Get(published) on default = %v, want DoesNotExist", err)
		}

		dive, err = BookObjects(db).Using("other").Get(ctx, orm.KV{"title__icontains": "dive"})
		if err != nil || dive.Title != "Dive into Python" {
			t.Fatalf("Get(icontains) on other = %v, err=%v", dive, err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title__icontains": "dive"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Get(icontains) on default = %v, want DoesNotExist", err)
		}

		dive, err = BookObjects(db).Using("other").Get(ctx, orm.KV{"title__iexact": "dive INTO python"})
		if err != nil || dive.Title != "Dive into Python" {
			t.Fatalf("Get(iexact) on other = %v, err=%v", dive, err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title__iexact": "dive INTO python"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Get(iexact) on default = %v, want DoesNotExist", err)
		}

		dive, err = BookObjects(db).Using("other").Get(ctx, orm.KV{"published__year": 2009})
		if err != nil || dive.Title != "Dive into Python" || dive.Published != d(2009, 5, 4) {
			t.Fatalf("Get(year) on other = %v, err=%v", dive, err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"published__year": 2009}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Get(year) on default = %v, want DoesNotExist", err)
		}

		years, err := BookObjects(db).Using("other").Dates(ctx, "published", "year", "ASC")
		if err != nil || len(years) != 1 || years[0].Year != 2009 {
			t.Fatalf("Dates(year) on other = %v, err=%v", years, err)
		}
		yearsDef, err := BookObjects(db).Using("default").Dates(ctx, "published", "year", "ASC")
		if err != nil || len(yearsDef) != 0 {
			t.Fatalf("Dates(year) on default = %v, err=%v", yearsDef, err)
		}

		months, err := BookObjects(db).Using("other").Dates(ctx, "published", "month", "ASC")
		if err != nil || len(months) != 1 || months[0].Month != time.May {
			t.Fatalf("Dates(month) on other = %v, err=%v", months, err)
		}
		monthsDef, err := BookObjects(db).Using("default").Dates(ctx, "published", "month", "ASC")
		if err != nil || len(monthsDef) != 0 {
			t.Fatalf("Dates(month) on default = %v, err=%v", monthsDef, err)
		}
	})

	t.Run("test_m2m_separation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		pro, err := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		if err != nil {
			t.Fatal(err)
		}
		marty, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		if err != nil {
			t.Fatal(err)
		}
		dive, err := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		if err != nil {
			t.Fatal(err)
		}
		mark, err := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		if err != nil {
			t.Fatal(err)
		}

		proAuthors, _ := pro.Authors(db)
		if err := proAuthors.Set(ctx, []any{marty}); err != nil {
			t.Fatal(err)
		}
		diveAuthors, _ := dive.Authors(db)
		if err := diveAuthors.Set(ctx, []any{mark}); err != nil {
			t.Fatal(err)
		}

		if cnt, err := BookAuthorsObjects(db).Using("default").Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("through count default = %d (err=%v), want 1", cnt, err)
		}
		if cnt, err := BookAuthorsObjects(db).Using("other").Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("through count other = %d (err=%v), want 1", cnt, err)
		}

		vals, _ := BookObjects(db).Using("default").Filter(orm.KV{"authors__name": "Marty Alchin"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Pro Django"})
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Marty Alchin"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)
		vals, _ = BookObjects(db).Using("default").Filter(orm.KV{"authors__name": "Mark Pilgrim"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Mark Pilgrim"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Dive into Python"})

		dive, err = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})
		if err != nil {
			t.Fatal(err)
		}
		mark, err = PersonObjects(db).Using("other").Get(ctx, orm.KV{"name": "Mark Pilgrim"})
		if err != nil {
			t.Fatal(err)
		}

		diveAuthors, _ = dive.Authors(db)
		vals, err = diveAuthors.All().ValuesListFlat(ctx, "name")
		if err != nil {
			t.Fatal(err)
		}
		assertFlatStrings(t, vals, []string{"Mark Pilgrim"})

		markBooks, _ := mark.BookSet(db)
		vals, err = markBooks.All().ValuesListFlat(ctx, "title")
		if err != nil {
			t.Fatal(err)
		}
		assertFlatStrings(t, vals, []string{"Dive into Python"})
	})

	t.Run("test_m2m_forward_operations", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		diveAuthors, _ := dive.Authors(db)
		if err := diveAuthors.Set(ctx, []any{mark}); err != nil {
			t.Fatal(err)
		}

		john, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "John Smith"})
		vals, _ := BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "John Smith"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)

		if err := diveAuthors.Add(ctx, john); err != nil {
			t.Fatal(err)
		}
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Mark Pilgrim"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Dive into Python"})
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "John Smith"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Dive into Python"})

		if err := diveAuthors.Remove(ctx, john); err != nil {
			t.Fatal(err)
		}
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Mark Pilgrim"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Dive into Python"})
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "John Smith"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)

		if err := diveAuthors.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Mark Pilgrim"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "John Smith"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)

		if _, err := diveAuthors.Create(ctx, orm.KV{"name": "Jane Brown"}); err != nil {
			t.Fatal(err)
		}
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Mark Pilgrim"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, nil)
		vals, _ = BookObjects(db).Using("other").Filter(orm.KV{"authors__name": "Jane Brown"}).ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Dive into Python"})
	})

	t.Run("test_m2m_reverse_operations", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		markBooks, _ := mark.BookSet(db)
		if err := markBooks.Set(ctx, []any{dive}); err != nil {
			t.Fatal(err)
		}

		html5, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into HTML5", "published": d(2010, 3, 15)})
		vals, _ := PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)

		if err := markBooks.Add(ctx, html5); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Mark Pilgrim"})
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Mark Pilgrim"})

		if err := markBooks.Remove(ctx, html5); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Mark Pilgrim"})

		if err := markBooks.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)

		if _, err := markBooks.Create(ctx, orm.KV{"title": "Dive into Water", "published": d(2010, 3, 15)}); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into Water"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Mark Pilgrim"})
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"book__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
	})

	t.Run("test_m2m_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		pro, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		marty, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})

		martyEdited, _ := marty.Edited(db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return martyEdited.Set(txCtx, []orm.Model{pro, dive})
		})
		assertErrContains(t, err, `Cannot assign "<Person: Marty Alchin>": the current database router prevents this relation.`)

		martyBooks, _ := marty.BookSet(db)
		msg := `Cannot add "<Book: Dive into Python>": instance is on database "default", value is on database "other"`
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return martyBooks.Add(txCtx, dive)
		})
		assertErrContains(t, err, msg)

		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return martyBooks.Set(txCtx, []any{pro, dive})
		})
		assertErrContains(t, err, msg)

		diveAuthors, _ := dive.Authors(db)
		msg2 := `Cannot add "<Person: Marty Alchin>": instance is on database "other", value is on database "default"`
		err = conn.Atomic(ctx, tc.OtherDB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			return diveAuthors.Add(txCtx, marty)
		})
		assertErrContains(t, err, msg2)

		err = conn.Atomic(ctx, tc.OtherDB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			return diveAuthors.Set(txCtx, []any{mark, marty})
		})
		assertErrContains(t, err, msg2)
	})

	t.Run("test_m2m_deletion", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		diveAuthors, _ := dive.Authors(db)
		if err := diveAuthors.Set(ctx, []any{mark}); err != nil {
			t.Fatal(err)
		}

		assertCount(t, ctx, PersonObjects(db).Using("default"), 0)
		assertCount(t, ctx, BookObjects(db).Using("default"), 0)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("default"), 0)
		assertCount(t, ctx, PersonObjects(db).Using("other"), 1)
		assertCount(t, ctx, BookObjects(db).Using("other"), 1)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 1)

		if _, _, err := dive.Delete(ctx, db, orm.WithDeleteUsing("other")); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, PersonObjects(db).Using("default"), 0)
		assertCount(t, ctx, BookObjects(db).Using("default"), 0)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("default"), 0)
		assertCount(t, ctx, PersonObjects(db).Using("other"), 1)
		assertCount(t, ctx, BookObjects(db).Using("other"), 0)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 0)

		dive, _ = BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		diveAuthors, _ = dive.Authors(db)
		if err := diveAuthors.Set(ctx, []any{mark}); err != nil {
			t.Fatal(err)
		}

		if _, _, err := mark.Delete(ctx, db, orm.WithDeleteUsing("other")); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, PersonObjects(db).Using("other"), 0)
		assertCount(t, ctx, BookObjects(db).Using("other"), 1)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 0)
	})

	t.Run("test_foreign_key_separation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		pro, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		george, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "George Vilches"})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		chris, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Chris Mills"})

		if err := pro.SetEditorChecked(george); err != nil {
			t.Fatal(err)
		}
		if err := pro.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if err := dive.SetEditorChecked(chris); err != nil {
			t.Fatal(err)
		}
		if err := dive.Save(ctx, db); err != nil {
			t.Fatal(err)
		}

		pro, _ = BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Pro Django"})
		ed, err := pro.Editor(ctx, db)
		if err != nil || ed.Name != "George Vilches" {
			t.Fatalf("pro.Editor = %v (err=%v), want George Vilches", ed, err)
		}
		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})
		ed2, err := dive.Editor(ctx, db)
		if err != nil || ed2.Name != "Chris Mills" {
			t.Fatalf("dive.Editor = %v (err=%v), want Chris Mills", ed2, err)
		}

		vals, _ := PersonObjects(db).Using("default").Filter(orm.KV{"edited__title": "Pro Django"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"George Vilches"})
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Pro Django"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("default").Filter(orm.KV{"edited__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Chris Mills"})

		chris, _ = PersonObjects(db).Using("other").Get(ctx, orm.KV{"name": "Chris Mills"})
		chrisEdited, _ := chris.Edited(db)
		vals, _ = chrisEdited.All().ValuesListFlat(ctx, "title")
		assertFlatStrings(t, vals, []string{"Dive into Python"})
	})

	t.Run("test_foreign_key_reverse_operations", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		chris, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Chris Mills"})
		if err := dive.SetEditorChecked(chris); err != nil {
			t.Fatal(err)
		}
		if err := dive.Save(ctx, db); err != nil {
			t.Fatal(err)
		}

		html5, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into HTML5", "published": d(2010, 3, 15)})
		vals, _ := PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)

		chrisEdited, _ := chris.Edited(db)
		if err := chrisEdited.Add(ctx, html5); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Chris Mills"})
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Chris Mills"})

		if err := chrisEdited.Remove(ctx, html5); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Chris Mills"})

		if err := chrisEdited.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)

		if _, err := chrisEdited.Create(ctx, orm.KV{"title": "Dive into Water", "published": d(2010, 3, 15)}); err != nil {
			t.Fatal(err)
		}
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into HTML5"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into Water"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, []string{"Chris Mills"})
		vals, _ = PersonObjects(db).Using("other").Filter(orm.KV{"edited__title": "Dive into Python"}).ValuesListFlat(ctx, "name")
		assertFlatStrings(t, vals, nil)
	})

	t.Run("test_foreign_key_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		pro, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		marty, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})

		err := dive.SetEditorChecked(marty)
		assertErrContains(t, err, `Cannot assign "<Person: Marty Alchin>": the current database router prevents this relation.`)

		martyEdited, _ := marty.Edited(db)
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return martyEdited.Set(txCtx, []orm.Model{pro, dive})
		})
		assertErrContains(t, err, `Cannot assign "<Person: Marty Alchin>": the current database router prevents this relation.`)

		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return martyEdited.Add(txCtx, dive)
		})
		assertErrContains(t, err, `Cannot assign "<Person: Marty Alchin>": the current database router prevents this relation.`)
	})

	t.Run("test_foreign_key_deletion", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		if _, err := PetObjects(db).Using("other").Create(ctx, orm.KV{"name": "Fido", "owner": mark}); err != nil {
			t.Fatal(err)
		}

		assertCount(t, ctx, PersonObjects(db).Using("default"), 0)
		assertCount(t, ctx, PetObjects(db).Using("default"), 0)
		assertCount(t, ctx, PersonObjects(db).Using("other"), 1)
		assertCount(t, ctx, PetObjects(db).Using("other"), 1)

		if _, _, err := mark.Delete(ctx, db, orm.WithDeleteUsing("other")); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, PersonObjects(db).Using("default"), 0)
		assertCount(t, ctx, PetObjects(db).Using("default"), 0)
		assertCount(t, ctx, PersonObjects(db).Using("other"), 0)
		assertCount(t, ctx, PetObjects(db).Using("other"), 0)
	})

	t.Run("test_foreign_key_validation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		mickey, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mickey"})
		pluto, _ := PetObjects(db).Using("other").Create(ctx, orm.KV{"name": "Pluto", "owner": mickey})
		if err := orm.FullClean(ctx, db, pluto); err != nil {
			t.Fatalf("FullClean failed: %v", err)
		}
	})

	t.Run("test_foreign_key_validation_with_router", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		restore := orm.OverrideDatabaseRouters(AuthRouter{})
		defer restore()

		mickey, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Mickey"})
		ownerField, _ := PetMeta.GetField("owner")
		ownerFK := ownerField.(*orm.ForeignKey)
		exists, err := orm.NewQuerySet[orm.Model](db, ownerFK.TargetMeta).Filter(orm.KV{"pk": mickey.PK()}).Exists(ctx)
		if err != nil || !exists {
			t.Fatalf("FK validation query with model_instance=nil failed: exists=%v err=%v", exists, err)
		}
	})

	t.Run("test_o2o_separation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		alice, err := CreateUser(ctx, db, "default", "alice", "alice@example.com", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := UserProfileObjects(db).Using("default").Create(ctx, orm.KV{"user": alice, "flavor": "chocolate"}); err != nil {
			t.Fatal(err)
		}
		bob, err := CreateUser(ctx, db, "other", "bob", "bob@example.com", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := UserProfileObjects(db).Using("other").Create(ctx, orm.KV{"user": bob, "flavor": "crunchy frog"}); err != nil {
			t.Fatal(err)
		}

		alice, _ = AuthUserObjects(db).Using("default").Get(ctx, orm.KV{"username": "alice"})
		ap, err := alice.Userprofile(ctx, db)
		if err != nil || ap.Flavor != "chocolate" {
			t.Fatalf("alice.Userprofile = %v (err=%v), want chocolate", ap, err)
		}
		bob, _ = AuthUserObjects(db).Using("other").Get(ctx, orm.KV{"username": "bob"})
		bp, err := bob.Userprofile(ctx, db)
		if err != nil || bp.Flavor != "crunchy frog" {
			t.Fatalf("bob.Userprofile = %v (err=%v), want crunchy frog", bp, err)
		}

		vals, _ := AuthUserObjects(db).Using("default").Filter(orm.KV{"userprofile__flavor": "chocolate"}).ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, []string{"alice"})
		vals, _ = AuthUserObjects(db).Using("other").Filter(orm.KV{"userprofile__flavor": "chocolate"}).ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, nil)
		vals, _ = AuthUserObjects(db).Using("default").Filter(orm.KV{"userprofile__flavor": "crunchy frog"}).ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, nil)
		vals, _ = AuthUserObjects(db).Using("other").Filter(orm.KV{"userprofile__flavor": "crunchy frog"}).ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, []string{"bob"})

		ap, _ = UserProfileObjects(db).Using("default").Get(ctx, orm.KV{"flavor": "chocolate"})
		u1, err := ap.User(ctx, db)
		if err != nil || u1.Username != "alice" {
			t.Fatalf("alice_profile.user = %v (err=%v)", u1, err)
		}
		bp, _ = UserProfileObjects(db).Using("other").Get(ctx, orm.KV{"flavor": "crunchy frog"})
		u2, err := bp.User(ctx, db)
		if err != nil || u2.Username != "bob" {
			t.Fatalf("bob_profile.user = %v (err=%v)", u2, err)
		}
	})

	t.Run("test_o2o_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		alice, _ := CreateUser(ctx, db, "default", "alice", "alice@example.com", "")
		bob, _ := CreateUser(ctx, db, "other", "bob", "bob@example.com", "")
		aliceProfile, _ := UserProfileObjects(db).Using("default").Create(ctx, orm.KV{"user": alice, "flavor": "chocolate"})

		err := bob.SetUserprofileChecked(aliceProfile)
		assertErrContains(t, err, `the current database router prevents this relation`)

		bobProfile, _ := UserProfileObjects(db).Using("other").Create(ctx, orm.KV{"user": bob, "flavor": "crunchy frog"})
		newBobProfile := NewUserProfile()
		newBobProfile.Flavor = "spring surprise"
		charlie := NewAuthUser()
		charlie.ID = 51
		charlie.Username = "charlie"
		charlie.Email = "charlie@example.com"
		charlie.Password = "!"

		if newBobProfile.State().DB != "" || charlie.State().DB != "" {
			t.Fatalf("expected empty initial _state.db")
		}
		if err := newBobProfile.SetUserChecked(bob); err != nil {
			t.Fatal(err)
		}
		if err := charlie.SetUserprofileChecked(bobProfile); err != nil {
			t.Fatal(err)
		}
		if newBobProfile.State().DB != "other" {
			t.Fatalf("new_bob_profile._state.db = %q, want other", newBobProfile.State().DB)
		}
		if charlie.State().DB != "other" {
			t.Fatalf("charlie._state.db = %q, want other", charlie.State().DB)
		}

		vals, _ := AuthUserObjects(db).Using("other").OrderBy("username").ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, []string{"bob"})
		vals, _ = UserProfileObjects(db).Using("other").ValuesListFlat(ctx, "flavor")
		assertFlatStrings(t, vals, []string{"crunchy frog"})

		if err := charlie.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if err := bobProfile.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if err := newBobProfile.Save(ctx, db); err != nil {
			t.Fatal(err)
		}

		vals, _ = AuthUserObjects(db).Using("default").OrderBy("username").ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, []string{"alice"})
		vals, _ = AuthUserObjects(db).Using("other").OrderBy("username").ValuesListFlat(ctx, "username")
		assertFlatStrings(t, vals, []string{"bob", "charlie"})
		vals, _ = UserProfileObjects(db).Using("default").ValuesListFlat(ctx, "flavor")
		assertFlatStrings(t, vals, []string{"chocolate"})
		vals, _ = UserProfileObjects(db).Using("other").OrderBy("flavor").ValuesListFlat(ctx, "flavor")
		assertFlatStrings(t, vals, []string{"crunchy frog", "spring surprise"})

		denise, _ := CreateUser(ctx, db, "other", "denise", "denise@example.com", "")
		deniseProfile := NewUserProfile()
		deniseProfile.Flavor = "tofu"
		if err := deniseProfile.SetUserChecked(denise); err != nil {
			t.Fatal(err)
		}
		if deniseProfile.State().DB != "other" {
			t.Fatalf("denise_profile._state.db = %q, want other", deniseProfile.State().DB)
		}
		vals, _ = UserProfileObjects(db).Using("other").OrderBy("flavor").ValuesListFlat(ctx, "flavor")
		assertFlatStrings(t, vals, []string{"crunchy frog", "spring surprise"})

		if err := deniseProfile.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		vals, _ = UserProfileObjects(db).Using("other").OrderBy("flavor").ValuesListFlat(ctx, "flavor")
		assertFlatStrings(t, vals, []string{"crunchy frog", "spring surprise", "tofu"})
	})

	t.Run("test_generic_key_separation", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		pro, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		if _, err := ReviewObjects(db).Create(ctx, orm.KV{"source": "Python Monthly", "content_object": pro}); err != nil {
			t.Fatal(err)
		}
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		if _, err := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Weekly", "content_object": dive}); err != nil {
			t.Fatal(err)
		}

		rev1, _ := ReviewObjects(db).Using("default").Get(ctx, orm.KV{"source": "Python Monthly"})
		co1, err := rev1.GetContentObject(ctx, db)
		if err != nil || co1.(*Book).Title != "Pro Django" {
			t.Fatalf("review1.content_object = %v (err=%v)", co1, err)
		}
		rev2, _ := ReviewObjects(db).Using("other").Get(ctx, orm.KV{"source": "Python Weekly"})
		co2, err := rev2.GetContentObject(ctx, db)
		if err != nil || co2.(*Book).Title != "Dive into Python" {
			t.Fatalf("review2.content_object = %v (err=%v)", co2, err)
		}

		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})
		revs, _ := dive.Reviews(db)
		vals, err := revs.All().ValuesListFlat(ctx, "source")
		if err != nil {
			t.Fatal(err)
		}
		assertFlatStrings(t, vals, []string{"Python Weekly"})
	})

	t.Run("test_generic_key_reverse_operations", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		temp, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Temp", "published": d(2009, 5, 4)})
		rev1, _ := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Weekly", "content_object": dive})
		rev2, _ := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Monthly", "content_object": temp})

		vals, _ := ReviewObjects(db).Using("default").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, nil)
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Weekly"})

		diveRevs, _ := dive.Reviews(db)
		if err := diveRevs.Add(ctx, rev2); err != nil {
			t.Fatal(err)
		}
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).OrderBy("source").ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Monthly", "Python Weekly"})

		if err := diveRevs.Remove(ctx, rev1); err != nil {
			t.Fatal(err)
		}
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Monthly"})

		if err := diveRevs.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, nil)

		if _, err := diveRevs.Create(ctx, orm.KV{"source": "Python Daily"}); err != nil {
			t.Fatal(err)
		}
		vals, _ = ReviewObjects(db).Using("default").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, nil)
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Daily"})
	})

	t.Run("test_generic_key_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		pro, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		rev1, _ := ReviewObjects(db).Create(ctx, orm.KV{"source": "Python Monthly", "content_object": pro})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		if _, err := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Weekly", "content_object": dive}); err != nil {
			t.Fatal(err)
		}

		err := rev1.SetContentObject(ctx, db, dive)
		assertErrContains(t, err, `the current database router prevents this relation`)

		diveRevs, _ := dive.Reviews(db)
		err = conn.Atomic(ctx, tc.OtherDB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			return diveRevs.Add(txCtx, rev1)
		})
		if err == nil {
			t.Fatal("expected error adding cross-DB review to dive.reviews")
		}

		rev3 := NewReview()
		rev3.Source = "Python Daily"
		if rev3.State().DB != "" {
			t.Fatalf("expected empty _state.db on new review")
		}
		if err := rev3.SetContentObject(ctx, db, dive); err != nil {
			t.Fatal(err)
		}
		if rev3.State().DB != "other" {
			t.Fatalf("rev3._state.db = %q, want other", rev3.State().DB)
		}
		vals, _ := ReviewObjects(db).Using("default").Filter(orm.KV{"object_id": pro.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Monthly"})
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Weekly"})

		if err := rev3.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		vals, _ = ReviewObjects(db).Using("other").Filter(orm.KV{"object_id": dive.PK()}).OrderBy("source").ValuesListFlat(ctx, "source")
		assertFlatStrings(t, vals, []string{"Python Daily", "Python Weekly"})
	})

	t.Run("test_generic_key_deletion", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		if _, err := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Weekly", "content_object": dive}); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, BookObjects(db).Using("default"), 0)
		assertCount(t, ctx, ReviewObjects(db).Using("default"), 0)
		assertCount(t, ctx, BookObjects(db).Using("other"), 1)
		assertCount(t, ctx, ReviewObjects(db).Using("other"), 1)

		if _, _, err := dive.Delete(ctx, db, orm.WithDeleteUsing("other")); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, BookObjects(db).Using("other"), 0)
		assertCount(t, ctx, ReviewObjects(db).Using("other"), 0)
	})

	t.Run("test_ordering", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		if _, err := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)}); err != nil {
			t.Fatal(err)
		}
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		learn, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Learning Python", "published": d(2008, 7, 16)})

		next, err := learn.GetNextByPublished(ctx, db)
		if err != nil || next.Title != "Dive into Python" {
			t.Fatalf("learn.GetNextByPublished = %v (err=%v)", next, err)
		}
		prev, err := dive.GetPreviousByPublished(ctx, db)
		if err != nil || prev.Title != "Learning Python" {
			t.Fatalf("dive.GetPreviousByPublished = %v (err=%v)", prev, err)
		}
	})

	t.Run("test_raw", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		rows, err := BookObjects(db).DBManager("other").Raw("SELECT id FROM multiple_database_book").Fetch(ctx)
		if err != nil || len(rows) != 1 || rows[0].ID != dive.ID {
			t.Fatalf("DBManager(other).Raw = %v (err=%v)", rows, err)
		}
		rows2, err := BookObjects(db).Raw("SELECT id FROM multiple_database_book").Using("other").Fetch(ctx)
		if err != nil || len(rows2) != 1 || rows2[0].ID != dive.ID {
			t.Fatalf("Raw.Using(other) = %v (err=%v)", rows2, err)
		}
	})

	t.Run("test_select_related", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title":     "Dive into Python",
			"published": d(2009, 5, 4),
			"editor":    mark,
		}); err != nil {
			t.Fatal(err)
		}

		book, err := BookObjects(db).Using("other").SelectRelated("editor").Get(ctx, orm.KV{"title": "Dive into Python"})
		if err != nil {
			t.Fatal(err)
		}
		ed := book.CachedEditor()
		if ed == nil || ed.State().DB != "other" {
			t.Fatalf("book.editor._state.db = %v, want other", ed)
		}
	})

	t.Run("test_subquery", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		sub := PersonObjects(db).Using("other").Filter(orm.KV{"name": "fff"})
		qs := BookObjects(db).Filter(orm.KV{"editor__in": sub})

		wantMsg := "Subqueries aren't allowed across different databases. Force the inner query to be evaluated using `list(inner_query)`."
		err := qs.Err()
		if err == nil {
			_, _, err = orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, false)
		}
		if err == nil || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("qs SQL err = %v, want %q", err, wantMsg)
		}
		if _, err := qs.Fetch(ctx); err == nil || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("qs.Fetch() err = %v, want %q", err, wantMsg)
		}
	})

	t.Run("test_related_manager", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		markBooks, err := mark.BookSet(db)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BookManagerCreate(ctx, db, "Dive into Python", d(2009, 5, 4), nil, true); err != nil {
			t.Fatal(err)
		}
		dive, _ := markBooks.Create(ctx, orm.KV{"title": "Dive into Python 2", "published": d(2009, 5, 4)})
		if dive.State().DB != "other" {
			t.Fatalf("markBooks.Create DB = %q, want other", dive.State().DB)
		}
		if _, _, err := markBooks.GetOrCreate(ctx, orm.KV{"title": "Dive into Python 2", "published": d(2009, 5, 4)}); err != nil {
			t.Fatal(err)
		}
		markEdited, err := mark.Edited(db)
		if err != nil {
			t.Fatal(err)
		}
		water, err := markEdited.Create(ctx, orm.KV{"title": "Dive into Water", "published": d(2009, 5, 4)})
		if err != nil || water.State().DB != "other" {
			t.Fatalf("markEdited.Create = %v (err=%v)", water, err)
		}
		if _, _, err := markEdited.GetOrCreate(ctx, orm.KV{"title": "Dive into Water", "published": d(2009, 5, 4)}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("test_contenttype_in_separate_db", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		reg := buildMultiDBRegistry(t)

		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		if _, _, err := orm.ContentTypeObjects(db).Using("other").All().Delete(ctx); err != nil {
			t.Fatal(err)
		}
		bookOther, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Test title other", "published": d(2009, 5, 4)})
		bookDefault, _ := BookObjects(db).Using("default").Create(ctx, orm.KV{"title": "Test title default", "published": d(2009, 5, 4)})
		if _, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookMeta); err != nil {
			t.Fatal(err)
		}
		bookType, err := orm.ContentTypeObjects(db).Using("default").Get(ctx, orm.KV{
			"app_label": "multiple_database",
			"model":     "book",
		})
		if err != nil {
			t.Fatal(err)
		}

		got, err := bookType.GetObjectForThisType(ctx, db, reg, orm.KV{"title": bookOther.Title})
		if err != nil || got.PK() != bookOther.PK() {
			t.Fatalf("GetObjectForThisType = %v (err=%v), want %v", got, err, bookOther)
		}
		got, err = bookType.GetObjectForThisTypeUsing(ctx, db, reg, "other", orm.KV{"title": bookOther.Title})
		if err != nil || got.PK() != bookOther.PK() {
			t.Fatalf("GetObjectForThisTypeUsing(other) = %v (err=%v)", got, err)
		}
		if _, err := bookType.GetObjectForThisType(ctx, db, reg, orm.KV{"title": bookDefault.Title}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected DoesNotExist for default book when TestRouter active, got %v", err)
		}
		got, err = bookType.GetObjectForThisTypeUsing(ctx, db, reg, "default", orm.KV{"title": bookDefault.Title})
		if err != nil || got.PK() != bookDefault.PK() {
			t.Fatalf("GetObjectForThisTypeUsing(default) = %v (err=%v)", got, err)
		}
		allBooks, err := bookType.GetAllObjectsForThisType(ctx, db, reg).Fetch(ctx)
		if err != nil || len(allBooks) != 1 || allBooks[0].PK() != bookOther.PK() {
			t.Fatalf("GetAllObjectsForThisType = %v (err=%v)", allBooks, err)
		}
	})
}

func assertFlatStrings(t *testing.T, got []any, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %v, want %q (all=%v)", i, got[i], want[i], got)
		}
	}
}

func assertCount[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int64) {
	t.Helper()
	cnt, err := qs.Count(ctx)
	if err != nil {
		t.Fatalf("Count() failed: %v", err)
	}
	if cnt != want {
		t.Fatalf("Count() = %d, want %d", cnt, want)
	}
}

func assertErrContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("error %q does not contain %q", err.Error(), substr)
	}
}
