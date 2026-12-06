package multiple_database

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

func TestAuthTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_auth_manager", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(AuthRouter{})
		defer restore()

		if _, err := CreateUser(ctx, db, "", "alice", "alice@example.com", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateUser(ctx, db, "default", "bob", "bob@example.com", ""); err != nil {
			t.Fatal(err)
		}

		alice, err := AuthUserObjects(db).Using("other").Get(ctx, orm.KV{"username": "alice"})
		if err != nil {
			t.Fatal(err)
		}
		if alice.Username != "alice" || alice.State().DB != "other" {
			t.Fatalf("alice = %v (db=%q), want alice on other", alice, alice.State().DB)
		}
		if _, err := AuthUserObjects(db).Using("default").Get(ctx, orm.KV{"username": "alice"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("alice on default = %v, want DoesNotExist", err)
		}

		bob, err := AuthUserObjects(db).Using("default").Get(ctx, orm.KV{"username": "bob"})
		if err != nil {
			t.Fatal(err)
		}
		if bob.Username != "bob" || bob.State().DB != "default" {
			t.Fatalf("bob = %v (db=%q), want bob on default", bob, bob.State().DB)
		}
		if _, err := AuthUserObjects(db).Using("other").Get(ctx, orm.KV{"username": "bob"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("bob on other = %v, want DoesNotExist", err)
		}

		assertCount(t, ctx, AuthUserObjects(db).Using("default"), 1)
		assertCount(t, ctx, AuthUserObjects(db).Using("other"), 1)
	})

	t.Run("test_dumpdata", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		reg := buildMultiDBRegistry(t)
		restore := orm.OverrideDatabaseRouters(AuthRouter{})
		defer restore()

		if _, err := CreateUser(ctx, db, "", "alice", "alice@example.com", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateUser(ctx, db, "default", "bob", "bob@example.com", ""); err != nil {
			t.Fatal(err)
		}

		defaultOut, err := dumpAppJSON(ctx, db, reg, "auth")
		if err != nil {
			t.Fatal(err)
		}
		if defaultOut != "[]" {
			t.Fatalf("dumpdata(auth, default) = %s, want []", defaultOut)
		}

		otherOut, err := dumpAppJSON(ctx, tc.OtherDB(), reg, "auth")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(otherOut, `"email":"alice@example.com"`) {
			t.Fatalf("dumpdata(auth, other) = %s, want alice@example.com", otherOut)
		}
	})
}

const (
	fixtureMultidbCommonJSON = `[
		{
			"pk": 1,
			"model": "multiple_database.book",
			"fields": {
				"title": "The Definitive Guide to Django",
				"published": "2009-7-8"
			}
		}
	]`
	fixtureMultidbDefaultJSON = `[
		{"pk": 1, "model": "multiple_database.person", "fields": {"name": "Marty Alchin"}},
		{"pk": 2, "model": "multiple_database.person", "fields": {"name": "George Vilches"}},
		{
			"pk": 2,
			"model": "multiple_database.book",
			"fields": {
				"title": "Pro Django",
				"published": "2008-12-16",
				"authors": [["Marty Alchin"]],
				"editor": ["George Vilches"]
			}
		}
	]`
	fixtureMultidbOtherJSON = `[
		{"pk": 1, "model": "multiple_database.person", "fields": {"name": "Mark Pilgrim"}},
		{"pk": 2, "model": "multiple_database.person", "fields": {"name": "Chris Mills"}},
		{
			"pk": 2,
			"model": "multiple_database.book",
			"fields": {
				"title": "Dive into Python",
				"published": "2009-5-4",
				"authors": [["Mark Pilgrim"]],
				"editor": ["Chris Mills"]
			}
		}
	]`
	fixturePetsJSON = `[
		{"pk": 1, "model": "multiple_database.pet", "fields": {"name": "Mr Bigglesworth", "owner": 1}},
		{"pk": 2, "model": "multiple_database.pet", "fields": {"name": "Spot", "owner": 2}}
	]`
)

func TestFixtureTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_fixture_loading", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		reg := buildMultiDBRegistry(t)

		if _, _, err := loadFixtureJSON(ctx, db, reg, fixtureMultidbCommonJSON); err != nil {
			t.Fatal(err)
		}
		if _, _, err := loadFixtureJSON(ctx, tc.OtherDB(), reg, fixtureMultidbCommonJSON); err != nil {
			t.Fatal(err)
		}
		if _, _, err := loadFixtureJSON(ctx, db, reg, fixtureMultidbDefaultJSON); err != nil {
			t.Fatal(err)
		}
		if _, _, err := loadFixtureJSON(ctx, tc.OtherDB(), reg, fixtureMultidbOtherJSON); err != nil {
			t.Fatal(err)
		}

		restore := orm.OverrideDatabaseRouters(AntiPetRouter{})
		defer restore()

		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Pro Django"}); err != nil {
			t.Fatalf("Pro Django on default: %v", err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Pro Django"}); err != nil {
			t.Fatalf("Pro Django using(default): %v", err)
		}
		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Pro Django"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Pro Django on other = %v, want DoesNotExist", err)
		}

		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "Dive into Python"}); err != nil {
			t.Fatalf("Dive into Python on other: %v", err)
		}
		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "Dive into Python"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Dive into Python on default = %v, want DoesNotExist", err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "Dive into Python"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("Dive into Python using(default) = %v, want DoesNotExist", err)
		}

		if _, err := BookObjects(db).Get(ctx, orm.KV{"title": "The Definitive Guide to Django"}); err != nil {
			t.Fatal(err)
		}
		if _, err := BookObjects(db).Using("default").Get(ctx, orm.KV{"title": "The Definitive Guide to Django"}); err != nil {
			t.Fatal(err)
		}
		if _, err := BookObjects(db).Using("other").Get(ctx, orm.KV{"title": "The Definitive Guide to Django"}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("test_pseudo_empty_fixtures", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		reg := buildMultiDBRegistry(t)
		restore := orm.OverrideDatabaseRouters(AntiPetRouter{})
		defer restore()

		loaded, total, err := loadFixtureJSON(ctx, db, reg, fixturePetsJSON)
		if err != nil {
			t.Fatal(err)
		}
		if loaded != 0 || total != 2 {
			t.Fatalf("loaded=%d total=%d, want loaded=0 total=2", loaded, total)
		}
	})
}

func TestPickleQuerySetTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_pickling", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		for _, alias := range []string{"default", "other"} {
			if _, err := BookObjects(db).Using(alias).Create(ctx, orm.KV{
				"title":     "Dive into Python",
				"published": d(2009, 5, 4),
			}); err != nil {
				t.Fatal(err)
			}
			qs := BookObjects(db).All()
			cloned := qs.All()
			origDB, err := qs.DBAlias()
			if err != nil {
				t.Fatal(err)
			}
			clonedDB, err := cloned.DBAlias()
			if err != nil {
				t.Fatal(err)
			}
			if origDB != clonedDB {
				t.Fatalf("cloned DBAlias = %q, want %q", clonedDB, origDB)
			}
		}
	})
}

func TestSignalTests(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_database_arg_save_and_delete", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		var preSaveDB, postSaveDB, preDeleteDB, postDeleteDB string
		d1 := orm.ConnectPreSave(PersonMeta, func(ev orm.SaveSignalEvent) error {
			preSaveDB = ev.Using
			return nil
		})
		defer d1()
		d2 := orm.ConnectPostSave(PersonMeta, func(ev orm.SaveSignalEvent) error {
			postSaveDB = ev.Using
			return nil
		})
		defer d2()
		d3 := orm.ConnectPreDeleteSignal(PersonMeta, func(ev orm.DeleteSignalEvent) error {
			preDeleteDB = ev.Using
			return nil
		})
		defer d3()
		d4 := orm.ConnectPostDeleteSignal(PersonMeta, func(ev orm.DeleteSignalEvent) error {
			postDeleteDB = ev.Using
			return nil
		})
		defer d4()

		p, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Darth Vader"})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Save(ctx, db); err != nil {
			t.Fatal(err)
		}
		if preSaveDB != conn.DefaultAlias || postSaveDB != conn.DefaultAlias {
			t.Fatalf("save signals DB = (%q, %q), want default", preSaveDB, postSaveDB)
		}
		if _, _, err := p.Delete(ctx, db); err != nil {
			t.Fatal(err)
		}
		if preDeleteDB != conn.DefaultAlias || postDeleteDB != conn.DefaultAlias {
			t.Fatalf("delete signals DB = (%q, %q), want default", preDeleteDB, postDeleteDB)
		}

		if err := p.Save(ctx, db, orm.WithUsing("other")); err != nil {
			t.Fatal(err)
		}
		if preSaveDB != "other" || postSaveDB != "other" {
			t.Fatalf("save(other) signals DB = (%q, %q), want other", preSaveDB, postSaveDB)
		}
		if _, _, err := p.Delete(ctx, db, orm.WithDeleteUsing("other")); err != nil {
			t.Fatal(err)
		}
		if preDeleteDB != "other" || postDeleteDB != "other" {
			t.Fatalf("delete(other) signals DB = (%q, %q), want other", preDeleteDB, postDeleteDB)
		}
	})

	t.Run("test_database_arg_m2m", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		var lastDB string
		disconnect := orm.ConnectM2MChanged(nil, func(ev orm.M2MChangedEvent) error {
			lastDB = ev.Using
			return nil
		})
		defer disconnect()

		b, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		p, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		if _, err := BookObjects(db).Using("other").Create(ctx, orm.KV{
			"pk": b.PK(), "title": b.Title, "published": b.Published,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := PersonObjects(db).Using("other").Create(ctx, orm.KV{
			"pk": p.PK(), "name": p.Name,
		}); err != nil {
			t.Fatal(err)
		}

		bAuthors, _ := b.Authors(db)
		if err := bAuthors.Add(ctx, p); err != nil {
			t.Fatal(err)
		}
		if lastDB != conn.DefaultAlias {
			t.Fatalf("m2m add DB = %q, want default", lastDB)
		}
		restore := orm.OverrideDatabaseRouters(WriteToOtherRouter{})
		if err := bAuthors.Add(ctx, p); err != nil {
			restore()
			t.Fatal(err)
		}
		restore()
		if lastDB != "other" {
			t.Fatalf("m2m add (with router) DB = %q, want other", lastDB)
		}

		if err := bAuthors.Remove(ctx, p); err != nil {
			t.Fatal(err)
		}
		if lastDB != conn.DefaultAlias {
			t.Fatalf("m2m remove DB = %q, want default", lastDB)
		}
		restore = orm.OverrideDatabaseRouters(WriteToOtherRouter{})
		if err := bAuthors.Remove(ctx, p); err != nil {
			restore()
			t.Fatal(err)
		}
		restore()
		if lastDB != "other" {
			t.Fatalf("m2m remove (with router) DB = %q, want other", lastDB)
		}

		pBooks, _ := p.BookSet(db)
		if err := pBooks.Add(ctx, b); err != nil {
			t.Fatal(err)
		}
		if lastDB != conn.DefaultAlias {
			t.Fatalf("reverse m2m add DB = %q, want default", lastDB)
		}
		restore = orm.OverrideDatabaseRouters(WriteToOtherRouter{})
		if err := pBooks.Add(ctx, b); err != nil {
			restore()
			t.Fatal(err)
		}
		restore()
		if lastDB != "other" {
			t.Fatalf("reverse m2m add (with router) DB = %q, want other", lastDB)
		}

		if err := bAuthors.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		if lastDB != conn.DefaultAlias {
			t.Fatalf("m2m clear DB = %q, want default", lastDB)
		}
		restore = orm.OverrideDatabaseRouters(WriteToOtherRouter{})
		if err := bAuthors.Clear(ctx); err != nil {
			restore()
			t.Fatal(err)
		}
		restore()
		if lastDB != "other" {
			t.Fatalf("m2m clear (with router) DB = %q, want other", lastDB)
		}
	})
}

func TestRouterAttributeErrorTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_attribute_error_read", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		b, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		restore := orm.OverrideDatabaseRouters(AttributeErrorRouter{})
		defer restore()

		if _, err := BookObjects(db).Get(ctx, orm.KV{"pk": b.PK()}); !errors.Is(err, errRouterAttribute) {
			t.Fatalf("Get err = %v, want errRouterAttribute", err)
		}
	})

	t.Run("test_attribute_error_save", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		dive := NewBook()
		dive.Title = "Dive into Python"
		dive.Published = d(2009, 5, 4)
		restore := orm.OverrideDatabaseRouters(AttributeErrorRouter{})
		defer restore()

		if err := dive.Save(ctx, db); !errors.Is(err, errRouterAttribute) {
			t.Fatalf("Save err = %v, want errRouterAttribute", err)
		}
	})

	t.Run("test_attribute_error_delete", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		b, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		p, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		bAuthors, _ := b.Authors(db)
		_ = bAuthors.Set(ctx, []any{p})
		_ = b.SetEditorChecked(p)

		restore := orm.OverrideDatabaseRouters(AttributeErrorRouter{})
		defer restore()

		if _, _, err := b.Delete(ctx, db); !errors.Is(err, errRouterAttribute) {
			t.Fatalf("Delete err = %v, want errRouterAttribute", err)
		}
	})

	t.Run("test_attribute_error_m2m", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()

		b, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		p, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		bAuthors, _ := b.Authors(db)

		restore := orm.OverrideDatabaseRouters(AttributeErrorRouter{})
		defer restore()

		if err := bAuthors.Set(ctx, []any{p}); !errors.Is(err, errRouterAttribute) {
			t.Fatalf("M2M Set err = %v, want errRouterAttribute", err)
		}
	})
}

func TestRouterModelArgumentTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_m2m_collection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(ModelMetaRouter{})
		defer restore()

		b, err := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		if err != nil {
			t.Fatal(err)
		}
		p, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Marty Alchin"})
		if err != nil {
			t.Fatal(err)
		}
		bAuthors, _ := b.Authors(db)
		if err := bAuthors.Add(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err := bAuthors.Remove(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err := bAuthors.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		if err := bAuthors.Set(ctx, []any{p}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := b.Delete(ctx, db); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("test_foreignkey_collection", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		restore := orm.OverrideDatabaseRouters(ModelMetaRouter{})
		defer restore()

		person, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := PetObjects(db).Create(ctx, orm.KV{"owner": person, "name": "Wart"}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := person.Delete(ctx, db); err != nil {
			t.Fatal(err)
		}
	})
}

func TestMigrateTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_migrate_to_other_database", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		reg := buildMultiDBRegistry(t)

		if err := orm.SyncContentTypes(ctx, tc.OtherDB(), reg); err != nil {
			t.Fatal(err)
		}
		cts := orm.ContentTypeObjects(db).Using("other").Filter(orm.KV{"app_label": "multiple_database"})
		count, err := cts.Count(ctx)
		if err != nil || count == 0 {
			t.Fatalf("initial ContentType count on other = %d (err=%v), want > 0", count, err)
		}
		if _, _, err := cts.Delete(ctx); err != nil {
			t.Fatal(err)
		}
		orm.ClearContentTypeCache()
		if err := orm.SyncContentTypes(ctx, tc.OtherDB(), reg); err != nil {
			t.Fatal(err)
		}
		afterCount, err := cts.Count(ctx)
		if err != nil || afterCount != count {
			t.Fatalf("ContentType count after migrate = %d (err=%v), want %d", afterCount, err, count)
		}
	})

	t.Run("test_migrate_to_other_database_with_router", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		reg := buildMultiDBRegistry(t)

		if err := orm.SyncContentTypes(ctx, tc.OtherDB(), reg); err != nil {
			t.Fatal(err)
		}
		cts := orm.ContentTypeObjects(db).Using("other").Filter(orm.KV{"app_label": "multiple_database"})
		if _, _, err := cts.Delete(ctx); err != nil {
			t.Fatal(err)
		}
		orm.ClearContentTypeCache()

		restore := orm.OverrideDatabaseRouters(SyncOnlyDefaultDatabaseRouter{})
		defer restore()
		if err := orm.SyncContentTypes(ctx, tc.OtherDB(), reg); err != nil {
			t.Fatal(err)
		}
		afterCount, err := cts.Count(ctx)
		if err != nil || afterCount != 0 {
			t.Fatalf("ContentType count with SyncOnlyDefaultDatabaseRouter = %d (err=%v), want 0", afterCount, err)
		}
	})
}

func expectRouterUsed(t *testing.T, err error, wantMeta *orm.ModelMeta, wantInst orm.Model) {
	t.Helper()
	var ru *RouterUsedError
	if !errors.As(err, &ru) {
		t.Fatalf("expected *RouterUsedError, got %v", err)
	}
	assertRouterErrorEqual(t, ru, "write", wantMeta, wantInst)
}

func TestRouteForWriteTestCase(t *testing.T) {
	suite := newMultiDBSuite(t)

	t.Run("test_fk_delete", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		owner, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		pet, _ := PetObjects(db).Create(ctx, orm.KV{"name": "fido", "owner": owner})

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		petOwner, err := pet.Owner(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		_, _, delErr := petOwner.Delete(ctx, db)
		expectRouterUsed(t, delErr, PersonMeta, owner)
	})

	t.Run("test_reverse_fk_delete", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		owner, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		ownerPets, _ := owner.PetSet(db)
		toDelQS := ownerPets.All()

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, _, err := toDelQS.Delete(ctx)
		expectRouterUsed(t, err, PetMeta, owner)
	})

	t.Run("test_reverse_fk_get_or_create", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		owner, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		ownerPets, _ := owner.PetSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, _, err := ownerPets.GetOrCreate(ctx, orm.KV{"name": "fido"})
		expectRouterUsed(t, err, PetMeta, owner)
	})

	t.Run("test_reverse_fk_update", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		owner, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		_, _ = PetObjects(db).Create(ctx, orm.KV{"name": "fido", "owner": owner})
		ownerPets, _ := owner.PetSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, err := ownerPets.All().Update(ctx, orm.KV{"name": "max"})
		expectRouterUsed(t, err, PetMeta, owner)
	})

	t.Run("test_m2m_add", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		err := bookAuthors.Add(ctx, auth)
		expectRouterUsed(t, err, BookAuthorsMeta, book)
	})

	t.Run("test_m2m_clear", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		err := bookAuthors.Clear(ctx)
		expectRouterUsed(t, err, BookAuthorsMeta, book)
	})

	t.Run("test_m2m_delete", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, _, err := bookAuthors.All().Delete(ctx)
		expectRouterUsed(t, err, PersonMeta, book)
	})

	t.Run("test_m2m_get_or_create", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		_, _ = PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, _, err := bookAuthors.GetOrCreate(ctx, orm.KV{"name": "Someone else"})
		expectRouterUsed(t, err, BookMeta, book)
	})

	t.Run("test_m2m_remove", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		err := bookAuthors.Remove(ctx, auth)
		expectRouterUsed(t, err, BookAuthorsMeta, book)
	})

	t.Run("test_m2m_update", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, err := bookAuthors.Update(ctx, orm.KV{"name": "Different"})
		expectRouterUsed(t, err, PersonMeta, book)
	})

	t.Run("test_reverse_m2m_add", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		authBooks, _ := auth.BookSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		err := authBooks.Add(ctx, book)
		expectRouterUsed(t, err, BookAuthorsMeta, auth)
	})

	t.Run("test_reverse_m2m_clear", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)
		authBooks, _ := auth.BookSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		err := authBooks.Clear(ctx)
		expectRouterUsed(t, err, BookAuthorsMeta, auth)
	})

	t.Run("test_reverse_m2m_delete", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)
		authBooks, _ := auth.BookSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, _, err := authBooks.All().Delete(ctx)
		expectRouterUsed(t, err, BookMeta, auth)
	})

	t.Run("test_reverse_m2m_get_or_create", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		_, _ = BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		authBooks, _ := auth.BookSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, _, err := authBooks.GetOrCreate(ctx, orm.KV{"title": "New Book", "published": d(2020, 1, 1)})
		expectRouterUsed(t, err, PersonMeta, auth)
	})

	t.Run("test_reverse_m2m_remove", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)
		authBooks, _ := auth.BookSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		err := authBooks.Remove(ctx, book)
		expectRouterUsed(t, err, BookAuthorsMeta, auth)
	})

	t.Run("test_reverse_m2m_update", func(t *testing.T) {
		tc := newSubTestCase(t, suite)
		ctx := tc.Ctx()
		db := tc.DB()
		auth, _ := PersonObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		book, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Pro Django", "published": d(2008, 12, 16)})
		bookAuthors, _ := book.Authors(db)
		_ = bookAuthors.Add(ctx, auth)
		authBooks, _ := auth.BookSet(db)

		restore := orm.OverrideDatabaseRouters(WriteCheckRouter{})
		defer restore()
		_, err := authBooks.Update(ctx, orm.KV{"title": "Different"})
		expectRouterUsed(t, err, BookMeta, auth)
	})
}

var _ context.Context
var _ = (*conn.DB)(nil)
