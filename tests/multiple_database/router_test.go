package multiple_database

import (
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

func TestConnectionRouterTestCase(t *testing.T) {
	t.Run("test_router_init_default", func(t *testing.T) {
		restore := orm.OverrideDatabaseRouters(TestRouter{}, WriteRouter{})
		defer restore()

		routers := orm.DefaultRouter().Routers()
		if len(routers) != 2 {
			t.Fatalf("router len = %d, want 2", len(routers))
		}
		if _, ok := routers[0].(TestRouter); !ok {
			t.Fatalf("routers[0] = %T, want TestRouter", routers[0])
		}
		if _, ok := routers[1].(WriteRouter); !ok {
			t.Fatalf("routers[1] = %T, want WriteRouter", routers[1])
		}
	})

	t.Run("test_router_init_arg", func(t *testing.T) {
		cr := orm.NewConnectionRouter(TestRouter{}, WriteRouter{})
		routers := cr.Routers()
		if len(routers) != 2 {
			t.Fatalf("router len = %d, want 2", len(routers))
		}
		if _, ok := routers[0].(TestRouter); !ok {
			t.Fatalf("routers[0] = %T, want TestRouter", routers[0])
		}
		if _, ok := routers[1].(WriteRouter); !ok {
			t.Fatalf("routers[1] = %T, want WriteRouter", routers[1])
		}
	})
}

func TestRouterTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_db_selection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		if got := BookObjects(db).DBAlias(); got != "other" {
			t.Fatalf("Book.objects.db = %q, want other", got)
		}
		if got, err := BookObjects(db).All().DBAlias(); err != nil || got != "other" {
			t.Fatalf("Book.objects.all().db = %q (err=%v), want other", got, err)
		}
		if got, err := BookObjects(db).Using("default").DBAlias(); err != nil || got != "default" {
			t.Fatalf("Book.objects.using(default).db = %q (err=%v), want default", got, err)
		}
		if got := BookObjects(db).DBManager("default").DBAlias(); got != "default" {
			t.Fatalf("Book.objects.db_manager(default).db = %q, want default", got)
		}
		if got, err := BookObjects(db).DBManager("default").All().DBAlias(); err != nil || got != "default" {
			t.Fatalf("Book.objects.db_manager(default).all().db = %q (err=%v), want default", got, err)
		}
	})

	t.Run("test_migrate_selection", func(t *testing.T) {
		_ = newSubTestCase(t, suite)
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		assertAllowedMigrate := func(dbAlias string, meta *orm.ModelMeta, want bool) {
			t.Helper()
			got, err := orm.DefaultRouter().AllowMigrateModel(dbAlias, meta)
			if err != nil || got != want {
				t.Fatalf("AllowMigrateModel(%q, %s) = %v (err=%v), want %v", dbAlias, meta.ObjectName, got, err, want)
			}
		}

		assertAllowedMigrate("default", AuthUserMeta, true)
		assertAllowedMigrate("default", BookMeta, true)
		assertAllowedMigrate("other", AuthUserMeta, true)
		assertAllowedMigrate("other", BookMeta, true)

		orm.SetDatabaseRouters(TestRouter{}, AuthRouter{})
		assertAllowedMigrate("default", AuthUserMeta, true)
		assertAllowedMigrate("default", BookMeta, true)
		assertAllowedMigrate("other", AuthUserMeta, true)
		assertAllowedMigrate("other", BookMeta, true)

		orm.SetDatabaseRouters(AuthRouter{}, TestRouter{})
		assertAllowedMigrate("default", AuthUserMeta, false)
		assertAllowedMigrate("default", BookMeta, true)
		assertAllowedMigrate("other", AuthUserMeta, true)
		assertAllowedMigrate("other", BookMeta, true)
	})

	t.Run("test_partial_router", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		dive, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title":     "Dive into Python",
			"published": d(2009, 5, 4),
		})
		if err != nil {
			t.Fatal(err)
		}

		r := orm.DefaultRouter()
		if got, _ := r.DBForRead(AuthUserMeta, nil); got != "other" {
			t.Fatalf("db_for_read(User) = %q, want other", got)
		}
		if got, _ := r.DBForRead(BookMeta, nil); got != "other" {
			t.Fatalf("db_for_read(Book) = %q, want other", got)
		}
		if got, _ := r.DBForWrite(AuthUserMeta, nil); got != "default" {
			t.Fatalf("db_for_write(User) = %q, want default", got)
		}
		if got, _ := r.DBForWrite(BookMeta, nil); got != "default" {
			t.Fatalf("db_for_write(Book) = %q, want default", got)
		}
		if ok, _ := r.AllowRelation(dive, dive, nil); !ok {
			t.Fatalf("allow_relation(dive, dive) = false, want true")
		}
		if ok, _ := r.AllowMigrateModel("default", AuthUserMeta); !ok {
			t.Fatalf("allow_migrate_model(default, User) = false, want true")
		}
		if ok, _ := r.AllowMigrateModel("default", BookMeta); !ok {
			t.Fatalf("allow_migrate_model(default, Book) = false, want true")
		}

		orm.SetDatabaseRouters(WriteRouter{}, AuthRouter{}, TestRouter{})
		if got, _ := r.DBForRead(AuthUserMeta, nil); got != "default" {
			t.Fatalf("db_for_read(User) = %q, want default", got)
		}
		if got, _ := r.DBForRead(BookMeta, nil); got != "other" {
			t.Fatalf("db_for_read(Book) = %q, want other", got)
		}
		if got, _ := r.DBForWrite(AuthUserMeta, nil); got != "writer" {
			t.Fatalf("db_for_write(User) = %q, want writer", got)
		}
		if got, _ := r.DBForWrite(BookMeta, nil); got != "writer" {
			t.Fatalf("db_for_write(Book) = %q, want writer", got)
		}
		if ok, _ := r.AllowRelation(dive, dive, nil); !ok {
			t.Fatalf("allow_relation(dive, dive) = false, want true")
		}
		if ok, _ := r.AllowMigrateModel("default", AuthUserMeta); ok {
			t.Fatalf("allow_migrate_model(default, User) = true, want false")
		}
		if ok, _ := r.AllowMigrateModel("default", BookMeta); !ok {
			t.Fatalf("allow_migrate_model(default, Book) = false, want true")
		}
	})

	t.Run("test_database_routing", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		marty, _ := PersonObjects(db).Using("default").Create(ctx, orm.KV{"name": "Marty Alchin"})
		pro, _ := BookObjects(db).Using("default").Create(ctx, orm.KV{
			"title":     "Pro Django",
			"published": d(2008, 12, 16),
			"editor":    marty,
		})
		proAuthors, _ := pro.Authors(db)
		if err := proAuthors.Set(ctx, []any{marty}); err != nil {
			t.Fatal(err)
		}

		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title":     "Dive into Python",
			"published": d(2009, 5, 4),
		}); err != nil {
			t.Fatal(err)
		}

		if _, err := BookObjects(db).Filter(orm.KV{"title": "Pro Django"}).Update(ctx, orm.KV{"pages": 200}); err != nil {
			t.Fatal(err)
		}
		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Pro Django"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Book.objects.get(Pro Django) = %v, want DoesNotExist", err)
		}

		pro, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Pro Django"})
		if err != nil || pro.Pages != 200 {
			t.Fatalf("pro.Pages = %d (err=%v), want 200", pro.Pages, err)
		}

		if _, err := BookObjects(db).Using("other").Filter(orm.KV{"title": "Dive into Python"}).Update(ctx, orm.KV{"pages": 300}); err != nil {
			t.Fatal(err)
		}
		dive, err := BookObjects(db).Get(ctx, orm.KV{"title": "Dive into Python"})
		if err != nil || dive.Pages != 300 {
			t.Fatalf("dive.Pages = %d (err=%v), want 300", dive.Pages, err)
		}

		proAuthors, _ = pro.Authors(db)
		vals, err := proAuthors.All().ValuesListFlat(ctx, "name")
		if err != nil {
			t.Fatal(err)
		}
		assertFlatStrings(t, vals, []string{"Marty Alchin"})

		ed, err := pro.Editor(ctx, db)
		if err != nil || ed.Name != "Marty Alchin" {
			t.Fatalf("pro.Editor = %v (err=%v)", ed, err)
		}

		_, created, err := BookObjects(db).GetOrCreate(ctx, orm.KV{"title": "Pro Django"})
		if err != nil || created {
			t.Fatalf("GetOrCreate(Pro Django) created=%v err=%v", created, err)
		}
		_, created, err = BookObjects(db).GetOrCreate(ctx, orm.KV{"title": "Dive Into Python"}, orm.WithDefaults(orm.KV{"published": d(2009, 5, 4)}))
		if err != nil || !created {
			t.Fatalf("GetOrCreate(Dive Into Python) created=%v err=%v", created, err)
		}

		assertCount(t, ctx, BookObjects(db).Using("default"), 2)
		assertCount(t, ctx, BookObjects(db).Using("other"), 1)
		assertCount(t, ctx, BookObjects(db).GetQuerySet(), 1)

		if _, _, err := BookObjects(db).Filter(orm.KV{"pages__gt": 150}).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, BookObjects(db).Using("default"), 1)
		assertCount(t, ctx, BookObjects(db).Using("other"), 1)
	})

	t.Run("test_invalid_set_foreign_key_assignment", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		marty, _ := PersonObjects(db).Using("default").Create(ctx, orm.KV{"name": "Marty Alchin"})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title":     "Dive into Python",
			"published": d(2009, 5, 4),
		})
		martyEdited, _ := marty.Edited(db)
		err := martyEdited.Set(ctx, []orm.Model{dive})
		assertErrContains(t, err, `<Book: Dive into Python> instance isn't saved. Use bulk=False or save the object first.`)
	})

	t.Run("test_foreign_key_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		pro, _ := BookObjects(db).Using("default").Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		marty, _ := PersonObjects(db).Using("default").Create(ctx, orm.KV{"name": "Marty Alchin"})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})

		if err := dive.SetEditorChecked(marty); err != nil {
			t.Fatal(err)
		}
		if marty.State().DB != "default" || pro.State().DB != "default" || dive.State().DB != "other" || mark.State().DB != "other" {
			t.Fatalf("unexpected _state.db before save: marty=%q pro=%q dive=%q mark=%q",
				marty.State().DB, pro.State().DB, dive.State().DB, mark.State().DB)
		}
		if err := dive.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if dive.State().DB != "default" {
			t.Fatalf("dive._state.db after save = %q, want default", dive.State().DB)
		}
		if defDive, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatal(err)
		} else if _, _, err := defDive.Delete(ctx, db); err != nil {
			t.Fatal(err)
		}

		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})
		if dive.State().DB != "other" {
			t.Fatalf("restored dive._state.db = %q, want other", dive.State().DB)
		}

		martyEdited, _ := marty.Edited(db)
		if err := martyEdited.Set(ctx, []orm.Model{pro, dive}, orm.WithBulk(false)); err != nil {
			t.Fatal(err)
		}
		if dive.State().DB != "default" {
			t.Fatalf("dive._state.db after bulk=false set = %q, want default", dive.State().DB)
		}
		if defDive, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatal(err)
		} else if _, _, err := defDive.Delete(ctx, db); err != nil {
			t.Fatal(err)
		}

		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})
		if err := martyEdited.AddWithOptions(ctx, []orm.Model{dive}, false); err != nil {
			t.Fatal(err)
		}
		if dive.State().DB != "default" {
			t.Fatalf("dive._state.db after bulk=false add = %q, want default", dive.State().DB)
		}
		if defDive, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatal(err)
		} else if _, _, err := defDive.Delete(ctx, db); err != nil {
			t.Fatal(err)
		}
		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})

		chris := NewPerson()
		chris.Name = "Chris Mills"
		html5 := NewBook()
		html5.Title = "Dive into HTML5"
		html5.Published = d(2010, 3, 15)
		if chris.State().DB != "" || html5.State().DB != "" {
			t.Fatalf("expected empty _state.db for unsaved instances")
		}
		if err := chris.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if err := dive.SetEditorChecked(chris); err != nil {
			t.Fatal(err)
		}
		if err := html5.SetEditorChecked(mark); err != nil {
			t.Fatal(err)
		}
		if dive.State().DB != "other" || mark.State().DB != "other" || chris.State().DB != "default" || html5.State().DB != "default" {
			t.Fatalf("unexpected _state.db: dive=%q mark=%q chris=%q html5=%q",
				dive.State().DB, mark.State().DB, chris.State().DB, html5.State().DB)
		}

		water := NewBook()
		water.Title = "Dive into Water"
		water.Published = d(2001, 1, 1)
		if err := water.SetEditorChecked(mark); err != nil {
			t.Fatal(err)
		}
		if water.State().DB != "default" {
			t.Fatalf("water._state.db = %q, want default", water.State().DB)
		}

		if err := mark.Save(ctx, db, orm.WithUsing("default")); err != nil {
			t.Fatal(err)
		}
		if err := mark.Save(ctx, db, orm.WithUsing("other")); err != nil {
			t.Fatal(err)
		}
		markEdited, _ := mark.Edited(db)
		cheesecake, err := markEdited.Create(ctx, orm.KV{"title": "Dive into Cheesecake", "published": d(2010, 3, 15)})
		if err != nil || cheesecake.State().DB != "default" {
			t.Fatalf("cheesecake._state.db = %v (err=%v), want default", cheesecake, err)
		}
		cheesecake2, _, err := markEdited.GetOrCreate(ctx, orm.KV{"title": "Dive into Cheesecake", "published": d(2010, 3, 15)})
		if err != nil || cheesecake2.State().DB != "default" {
			t.Fatalf("cheesecake2._state.db = %v (err=%v), want default", cheesecake2, err)
		}
		puddles, _, err := markEdited.GetOrCreate(ctx, orm.KV{"title": "Dive into Puddles", "published": d(2010, 3, 15)})
		if err != nil || puddles.State().DB != "default" {
			t.Fatalf("puddles._state.db = %v (err=%v), want default", puddles, err)
		}
	})

	t.Run("test_m2m_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		pro, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"pk": 1, "title": "Pro Django", "published": d(2008, 12, 16)})
		marty, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"pk": 1, "name": "Marty Alchin"})
		dive, _ := BookObjects(db).Using("default").Create(ctx, orm.KV{"pk": 2, "title": "Dive into Python", "published": d(2009, 5, 4)})
		mark, _ := PersonObjects(db).Using("default").Create(ctx, orm.KV{"pk": 2, "name": "Mark Pilgrim"})

		_ = pro.Save(ctx, db, orm.WithUsing("default"))
		_ = marty.Save(ctx, db, orm.WithUsing("default"))
		_ = dive.Save(ctx, db, orm.WithUsing("other"))
		_ = mark.Save(ctx, db, orm.WithUsing("other"))

		assertCount(t, ctx, BookObjects(db).Using("default"), 2)
		assertCount(t, ctx, BookObjects(db).Using("other"), 2)
		assertCount(t, ctx, PersonObjects(db).Using("default"), 2)
		assertCount(t, ctx, PersonObjects(db).Using("other"), 2)

		martyBooks, _ := marty.BookSet(db)
		if err := martyBooks.Set(ctx, []any{pro, dive}); err != nil {
			t.Fatal(err)
		}
		if marty.State().DB != "default" || pro.State().DB != "default" || dive.State().DB != "other" || mark.State().DB != "other" {
			t.Fatalf("unexpected _state.db after m2m set")
		}
		assertCount(t, ctx, BookAuthorsObjects(db).Using("default"), 2)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 0)

		_, _, _ = BookAuthorsObjects(db).Using("default").All().Delete(ctx)
		if err := martyBooks.Add(ctx, dive); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, BookAuthorsObjects(db).Using("default"), 1)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 0)

		_, _, _ = BookAuthorsObjects(db).Using("default").All().Delete(ctx)
		diveAuthors, _ := dive.Authors(db)
		if err := diveAuthors.Set(ctx, []any{mark, marty}); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, BookAuthorsObjects(db).Using("default"), 2)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 0)

		_, _, _ = BookAuthorsObjects(db).Using("default").All().Delete(ctx)
		if err := diveAuthors.Add(ctx, marty); err != nil {
			t.Fatal(err)
		}
		assertCount(t, ctx, BookAuthorsObjects(db).Using("default"), 1)
		assertCount(t, ctx, BookAuthorsObjects(db).Using("other"), 0)

		aliceModel, err := diveAuthors.Create(ctx, orm.KV{"name": "Alice", "pk": 3})
		if err != nil || aliceModel.State().DB != "default" {
			t.Fatalf("dive.authors.create DB = %v (err=%v), want default", aliceModel, err)
		}
		alice2, _, err := diveAuthors.GetOrCreate(ctx, orm.KV{"name": "Alice"})
		if err != nil || alice2.State().DB != "default" {
			t.Fatalf("dive.authors.get_or_create(Alice) DB = %v (err=%v), want default", alice2, err)
		}
		bob, _, err := diveAuthors.GetOrCreate(ctx, orm.KV{"name": "Bob"}, orm.WithDefaults(orm.KV{"pk": 4}))
		if err != nil || bob.State().DB != "default" {
			t.Fatalf("dive.authors.get_or_create(Bob) DB = %v (err=%v), want default", bob, err)
		}
	})

	t.Run("test_o2o_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		alice, _ := CreateUser(ctx, db, "default", "alice", "alice@example.com", "")
		bob, _ := CreateUser(ctx, db, "other", "bob", "bob@example.com", "")
		aliceProfile, err := UserProfileObjects(db).Create(ctx, orm.KV{"user": alice, "flavor": "chocolate"})
		if err != nil {
			t.Fatal(err)
		}
		if err := bob.SetUserprofileChecked(aliceProfile); err != nil {
			t.Fatal(err)
		}
		if alice.State().DB != "default" || aliceProfile.State().DB != "default" || bob.State().DB != "other" {
			t.Fatalf("unexpected _state.db: alice=%q profile=%q bob=%q",
				alice.State().DB, aliceProfile.State().DB, bob.State().DB)
		}
		if err := bob.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if bob.State().DB != "default" {
			t.Fatalf("bob._state.db after save = %q, want default", bob.State().DB)
		}
	})

	t.Run("test_generic_key_cross_database_protection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		pro, _ := BookObjects(db).Using("default").Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		rev1, _ := ReviewObjects(db).Using("default").Create(ctx, orm.KV{"source": "Python Monthly", "content_object": pro})
		dive, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Dive into Python", "published": d(2009, 5, 4)})
		rev2, _ := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Weekly", "content_object": dive})

		if err := rev1.SetContentObject(ctx, db, dive); err != nil {
			t.Fatal(err)
		}
		if pro.State().DB != "default" || rev1.State().DB != "default" || dive.State().DB != "other" || rev2.State().DB != "other" {
			t.Fatalf("unexpected _state.db")
		}
		if err := dive.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if rev1.State().DB != "default" || dive.State().DB != "default" {
			t.Fatalf("expected rev1/dive on default after save")
		}
		defDive, _ := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"})
		_, _, _ = defDive.Delete(ctx, db)
		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})

		diveRevs, _ := dive.Reviews(db)
		if err := diveRevs.Add(ctx, rev1); err != nil {
			t.Fatal(err)
		}
		if err := dive.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		defDive, _ = BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"})
		_, _, _ = defDive.Delete(ctx, db)
		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})

		rev3 := NewReview()
		rev3.Source = "Python Daily"
		if rev3.State().DB != "" {
			t.Fatalf("expected empty _state.db")
		}
		if err := rev3.SetContentObject(ctx, db, dive); err != nil {
			t.Fatal(err)
		}
		if rev3.State().DB != "default" {
			t.Fatalf("rev3._state.db = %q, want default", rev3.State().DB)
		}

		dive, _ = BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"})
		diveRevs, _ = dive.Reviews(db)
		nyt, err := diveRevs.Create(ctx, orm.KV{"source": "New York Times", "content_object": dive})
		if err != nil || nyt.State().DB != "default" {
			t.Fatalf("dive.reviews.create DB = %v (err=%v), want default", nyt, err)
		}
	})

	t.Run("test_m2m_managers", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		pro, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"pk": 1, "title": "Pro Django", "published": d(2008, 12, 16)})
		marty, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"pk": 1, "name": "Marty Alchin"})

		proAuthors, _ := pro.Authors(db)
		if got, err := proAuthors.All().DBAlias(); err != nil || got != "other" {
			t.Fatalf("pro.authors.db = %q (err=%v), want other", got, err)
		}
		if got, err := proAuthors.Using("default").All().DBAlias(); err != nil || got != "default" {
			t.Fatalf("pro.authors.using(default).all().db = %q (err=%v), want default", got, err)
		}

		martyBooks, _ := marty.BookSet(db)
		if got, err := martyBooks.All().DBAlias(); err != nil || got != "other" {
			t.Fatalf("marty.book_set.db = %q (err=%v), want other", got, err)
		}
		if got, err := martyBooks.Using("default").All().DBAlias(); err != nil || got != "default" {
			t.Fatalf("marty.book_set.using(default).all().db = %q (err=%v), want default", got, err)
		}
	})

	t.Run("test_foreign_key_managers", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		marty, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"pk": 1, "name": "Marty Alchin"})
		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"pk": 1, "title": "Pro Django", "published": d(2008, 12, 16), "editor": marty,
		}); err != nil {
			t.Fatal(err)
		}
		martyEdited, _ := marty.Edited(db)
		if got, err := martyEdited.All().DBAlias(); err != nil || got != "other" {
			t.Fatalf("marty.edited.db = %q (err=%v), want other", got, err)
		}
		if got, err := martyEdited.Using("default").All().DBAlias(); err != nil || got != "default" {
			t.Fatalf("marty.edited.using(default).all().db = %q (err=%v), want default", got, err)
		}
	})

	t.Run("test_generic_key_managers", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		pro, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		if _, err := ReviewObjects(db).Using("other").Create(ctx, orm.KV{"source": "Python Monthly", "content_object": pro}); err != nil {
			t.Fatal(err)
		}
		proRevs, _ := pro.Reviews(db)
		if got, err := proRevs.All().DBAlias(); err != nil || got != "other" {
			t.Fatalf("pro.reviews.db = %q (err=%v), want other", got, err)
		}
		if got, err := proRevs.Using("default").All().DBAlias(); err != nil || got != "default" {
			t.Fatalf("pro.reviews.using(default).all().db = %q (err=%v), want default", got, err)
		}
	})

	t.Run("test_subquery", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		mark, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title": "Dive into Python", "published": d(2009, 5, 4), "editor": mark,
		}); err != nil {
			t.Fatal(err)
		}

		sub := PersonObjects(db).Filter(orm.KV{"name": "Mark Pilgrim"})
		qs := BookObjects(db).Filter(orm.KV{"editor__in": sub})
		if _, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, false); err != nil {
			t.Fatalf("AsSQL(subquery) failed: %v", err)
		}
		vals, err := qs.ValuesListFlat(ctx, "title")
		if err != nil {
			t.Fatal(err)
		}
		assertFlatStrings(t, vals, []string{"Dive into Python"})
	})

	t.Run("test_deferred_models", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(TestRouter{})
		defer restore()

		markDef, _ := PersonObjects(db).Using("default").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		markOther, _ := PersonObjects(db).Using("other").Create(ctx, orm.KV{"name": "Mark Pilgrim"})
		origB, _ := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"title": "Dive into Python", "published": d(2009, 5, 4), "editor": markOther,
		})

		b, err := BookObjects(db).Using("other").Only("title").Get(ctx, orm.KV{"pk": origB.PK()})
		if err != nil {
			t.Fatal(err)
		}
		pubVal, err := orm.GetDeferredField(ctx, db, b, "published")
		if err != nil || pubVal != d(2009, 5, 4) {
			t.Fatalf("deferred published = %v (err=%v), want 2009-05-04", pubVal, err)
		}

		b, _ = BookObjects(db).Using("other").Only("title").Get(ctx, orm.KV{"pk": origB.PK()})
		if err := b.SetEditorChecked(markDef); err != nil {
			t.Fatal(err)
		}
		if err := b.Save(ctx, db, orm.WithUsing("default")); err != nil {
			t.Fatal(err)
		}
		saved, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"pk": b.PK()})
		if err != nil || saved.Published != d(2009, 5, 4) {
			t.Fatalf("saved.Published = %v (err=%v), want 2009-05-04", saved.Published, err)
		}
	})
}

func TestRelationAssignmentTests(t *testing.T) {
	suite := newMultiDBSuite(t)
	_ = suite

	t.Run("test_foreign_key_relation", func(t *testing.T) {
		restore := orm.OverrideDatabaseRouters(NoRelationRouter{})
		defer restore()

		person := NewPerson()
		person.Name = "Someone"
		pet := NewPet()
		err := pet.SetOwnerChecked(person)
		if err == nil || !strings.Contains(err.Error(), "the current database router prevents this relation") {
			t.Fatalf("SetOwnerChecked err = %v, want router prevents relation", err)
		}
	})

	t.Run("test_reverse_one_to_one_relation", func(t *testing.T) {
		restore := orm.OverrideDatabaseRouters(NoRelationRouter{})
		defer restore()

		user := NewAuthUser()
		user.Username = "Someone"
		user.Password = "fake_hash"
		profile := NewUserProfile()
		err := user.SetUserprofileChecked(profile)
		if err == nil || !strings.Contains(err.Error(), "the current database router prevents this relation") {
			t.Fatalf("SetUserprofileChecked err = %v, want router prevents relation", err)
		}
	})
}
