package get_or_create

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertFieldErrorMessage(t *testing.T, err error, expectedSubstring string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), expectedSubstring) {
		t.Fatalf("expected error message containing %q, got %q", expectedSubstring, err.Error())
	}
}

func containsBook(t *testing.T, ctx context.Context, qs *orm.QuerySet[orm.Model], target *Book) bool {
	t.Helper()
	items, err := qs.Fetch(ctx)
	ormtest.AssertNoError(t, err)
	for _, item := range items {
		if orm.Equal(item, target) {
			return true
		}
	}
	return false
}

func containsTag(t *testing.T, ctx context.Context, qs *orm.QuerySet[orm.Model], target *Tag) bool {
	t.Helper()
	items, err := qs.Fetch(ctx)
	ormtest.AssertNoError(t, err)
	for _, item := range items {
		if orm.Equal(item, target) {
			return true
		}
	}
	return false
}

// TestGetOrCreateTests ports Django's GetOrCreateTests (11 tests).
func TestGetOrCreateTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	// setUpTestData
	_, err := PersonObjects(tc.DB()).Create(context.Background(), orm.KV{
		"first_name": "John",
		"last_name":  "Lennon",
		"birthday":   types.NewDate(1940, 10, 9),
	})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("test_get_or_create_method_with_get", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name": "John",
				"last_name":  "Lennon",
			},
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1940, 10, 9)}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		cnt, err := PersonObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected Person count=1, got %d", cnt)
		}
	})

	tc.RunCtx("test_get_or_create_method_with_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name": "George",
				"last_name":  "Harrison",
			},
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1943, 2, 25)}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		cnt, err := PersonObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected Person count=2, got %d", cnt)
		}
	})

	tc.RunCtx("test_get_or_create_redundant_instance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name": "George",
				"last_name":  "Harrison",
			},
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1943, 2, 25)}),
		)
		ormtest.AssertNoError(t, err)

		_, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name": "George",
				"last_name":  "Harrison",
			},
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1943, 2, 25)}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false on second call, got true")
		}
		cnt, err := PersonObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected Person count=2, got %d", cnt)
		}
	})

	tc.RunCtx("test_get_or_create_invalid_params", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := PersonObjects(db).GetOrCreate(ctx, orm.KV{
			"first_name": "Tom",
			"last_name":  "Smith",
		})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("test_get_or_create_with_pk_property", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).GetOrCreate(ctx, orm.KV{"pk": 1})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("test_get_or_create_with_model_property_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		thing, _, err := ThingObjects(db).GetOrCreate(
			ctx,
			orm.KV{"pk": 1},
			orm.WithDefaults(orm.KV{"capitalized_name_property": "annie"}),
		)
		ormtest.AssertNoError(t, err)
		if thing.Name != "Annie" {
			t.Fatalf("expected thing.Name=%q, got %q", "Annie", thing.Name)
		}
	})

	tc.RunCtx("test_get_or_create_on_related_manager", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Acme Publishing"})
		ormtest.AssertNoError(t, err)

		pBooks, err := p.Books(db)
		ormtest.AssertNoError(t, err)

		// Create a book through the publisher.
		bookRaw, created, err := pBooks.GetOrCreate(ctx, orm.KV{"name": "The Book of Ed & Fred"})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		book := bookRaw.(*Book)
		cnt, err := pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected publisher books count=1, got %d", cnt)
		}

		// Try get_or_create again, this time nothing should be created.
		bookRaw, created, err = pBooks.GetOrCreate(ctx, orm.KV{"name": "The Book of Ed & Fred"})
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		book = bookRaw.(*Book)
		cnt, err = pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected publisher books count=1, got %d", cnt)
		}

		// Add an author to the book.
		bookAuthors, err := book.Authors(db)
		ormtest.AssertNoError(t, err)
		edRaw, created, err := bookAuthors.GetOrCreate(ctx, orm.KV{"name": "Ed"})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		ed := edRaw.(*Author)
		cnt, err = bookAuthors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected book authors count=1, got %d", cnt)
		}

		// Try get_or_create again, this time nothing should be created.
		edRaw, created, err = bookAuthors.GetOrCreate(ctx, orm.KV{"name": "Ed"})
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		ed = edRaw.(*Author)
		cnt, err = bookAuthors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected book authors count=1, got %d", cnt)
		}

		// Add a second author to the book.
		fredRaw, created, err := bookAuthors.GetOrCreate(ctx, orm.KV{"name": "Fred"})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		fred := fredRaw.(*Author)
		cnt, err = bookAuthors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected book authors count=2, got %d", cnt)
		}

		// Create an Author not tied to any books.
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Ted"})
		ormtest.AssertNoError(t, err)

		// There should be three Authors in total. The book object should have two.
		authorCnt, err := AuthorObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if authorCnt != 3 {
			t.Fatalf("expected total Author count=3, got %d", authorCnt)
		}
		cnt, err = bookAuthors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected book authors count=2, got %d", cnt)
		}

		// Try creating a book through an author.
		edBooks, err := ed.Books(db)
		ormtest.AssertNoError(t, err)
		_, created, err = edBooks.GetOrCreate(ctx, orm.KV{"name": "Ed's Recipes", "publisher": p})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}

		// Now Ed has two Books, Fred just one.
		edCnt, err := edBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if edCnt != 2 {
			t.Fatalf("expected ed books count=2, got %d", edCnt)
		}
		fredBooks, err := fred.Books(db)
		ormtest.AssertNoError(t, err)
		fredCnt, err := fredBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if fredCnt != 1 {
			t.Fatalf("expected fred books count=1, got %d", fredCnt)
		}

		// Use the publisher's primary key value instead of a model instance.
		_, created, err = edBooks.GetOrCreate(ctx, orm.KV{
			"name":         "The Great Book of Ed",
			"publisher_id": p.ID,
		})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}

		// Try get_or_create again, this time nothing should be created.
		_, created, err = edBooks.GetOrCreate(ctx, orm.KV{
			"name":         "The Great Book of Ed",
			"publisher_id": p.ID,
		})
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}

		// The publisher should have three books.
		pubCnt, err := pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if pubCnt != 3 {
			t.Fatalf("expected publisher books count=3, got %d", pubCnt)
		}
	})

	tc.RunCtx("test_defaults_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name":      "George",
				"last_name":       "Harrison",
				"defaults__exact": "testing",
			},
			orm.WithDefaults(orm.KV{
				"birthday": types.NewDate(1943, 2, 25),
				"defaults": "testing",
			}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if obj.Defaults != "testing" {
			t.Fatalf("expected obj.Defaults=%q, got %q", "testing", obj.Defaults)
		}

		obj2, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name":      "George",
				"last_name":       "Harrison",
				"defaults__exact": "testing",
			},
			orm.WithDefaults(orm.KV{
				"birthday": types.NewDate(1943, 2, 25),
				"defaults": "testing",
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if !orm.Equal(obj, obj2) {
			t.Fatalf("expected obj == obj2, got %v vs %v", obj.PK(), obj2.PK())
		}
	})

	tc.RunCtx("test_callable_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{"first_name": "George"},
			orm.WithDefaults(orm.KV{
				"last_name": "Harrison",
				"birthday":  func() any { return types.NewDate(1943, 2, 25) },
			}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		want := types.NewDate(1943, 2, 25)
		if obj.Birthday != want {
			t.Fatalf("expected birthday=%v, got %v", want, obj.Birthday)
		}
	})

	tc.RunCtx("test_callable_defaults_not_called", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{
				"first_name": "John",
				"last_name":  "Lennon",
			},
			orm.WithDefaults(orm.KV{
				"birthday": func() any {
					t.Fatal("callable default should not be called when object exists")
					return nil
				},
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
	})

	tc.RunCtx("test_defaults_not_evaluated_unless_needed", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{"first_name": "John"},
			orm.WithLazyDefaults(func() orm.KV {
				t.Fatal("defaults should not be evaluated unless needed")
				return nil
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
	})
}

// TestGetOrCreateTestsWithManualPKs ports Django's GetOrCreateTestsWithManualPKs (3 tests).
func TestGetOrCreateTestsWithManualPKs(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	// setUpTestData
	_, err := ManualPrimaryKeyTestObjects(tc.DB()).Create(context.Background(), orm.KV{
		"id":   1,
		"data": "Original",
	})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("test_create_with_duplicate_primary_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ManualPrimaryKeyTestObjects(db).GetOrCreate(ctx, orm.KV{
			"id":   1,
			"data": "Different",
		})
		ormtest.AssertIntegrityError(t, err)

		got, err := ManualPrimaryKeyTestObjects(db).Get(ctx, orm.KV{"id": 1})
		ormtest.AssertNoError(t, err)
		if got.Data != "Original" {
			t.Fatalf("expected data=%q, got %q", "Original", got.Data)
		}
	})

	tc.RunCtx("test_savepoint_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := TagObjects(db).Create(ctx, orm.KV{"text": "foo"})
		ormtest.AssertNoError(t, err)

		_, _, err = TagObjects(db).GetOrCreate(
			ctx,
			orm.KV{"pk": 123456789},
			orm.WithDefaults(orm.KV{"text": "foo"}),
		)
		ormtest.AssertErrorIs(t, err, dberr.ErrDatabase)

		// Tag objects can be created after the error.
		_, err = TagObjects(db).Create(ctx, orm.KV{"text": "bar"})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("test_get_or_create_empty", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := DefaultPersonObjects(db).GetOrCreate(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if obj.FirstName != "Anonymous" {
			t.Fatalf("expected first_name=%q, got %q", "Anonymous", obj.FirstName)
		}
	})
}

// TestGetOrCreateTransactionTests ports Django's GetOrCreateTransactionTests (1 test).
func TestGetOrCreateTransactionTests(t *testing.T) {
	ttc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)

	ttc.RunCtx("test_get_or_create_integrityerror", func(t *testing.T, ctx context.Context, db *conn.DB) {
		unsavedPerson := NewPerson()
		unsavedPerson.ID = 1
		_, _, err := ProfileObjects(db).GetOrCreate(ctx, orm.KV{"person": unsavedPerson})
		if err == nil {
			t.Skip("This backend does not support integrity checks.")
		}
		ormtest.AssertIntegrityError(t, err)
	})
}

// TestGetOrCreateThroughManyToMany ports Django's GetOrCreateThroughManyToMany (3 tests).
func TestGetOrCreateThroughManyToMany(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_get_get_or_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tag, err := TagObjects(db).Create(ctx, orm.KV{"text": "foo"})
		ormtest.AssertNoError(t, err)
		aThing, err := ThingObjects(db).Create(ctx, orm.KV{"name": "a"})
		ormtest.AssertNoError(t, err)

		tagsMgr, err := aThing.Tags(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tagsMgr.Add(ctx, tag))

		objRaw, created, err := tagsMgr.GetOrCreate(ctx, orm.KV{"text": "foo"})
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		obj := objRaw.(*Tag)
		if obj.PK() != tag.PK() {
			t.Fatalf("expected obj.PK()=%v, got %v", tag.PK(), obj.PK())
		}
	})

	tc.RunCtx("test_create_get_or_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		aThing, err := ThingObjects(db).Create(ctx, orm.KV{"name": "a"})
		ormtest.AssertNoError(t, err)

		tagsMgr, err := aThing.Tags(db)
		ormtest.AssertNoError(t, err)

		objRaw, created, err := tagsMgr.GetOrCreate(ctx, orm.KV{"text": "foo"})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		obj := objRaw.(*Tag)
		if obj.Text != "foo" {
			t.Fatalf("expected obj.Text=%q, got %q", "foo", obj.Text)
		}
		if !containsTag(t, ctx, tagsMgr.All(), obj) {
			t.Fatalf("expected created tag to be in a_thing.tags.all()")
		}
	})

	tc.RunCtx("test_something", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := TagObjects(db).Create(ctx, orm.KV{"text": "foo"})
		ormtest.AssertNoError(t, err)
		aThing, err := ThingObjects(db).Create(ctx, orm.KV{"name": "a"})
		ormtest.AssertNoError(t, err)

		tagsMgr, err := aThing.Tags(db)
		ormtest.AssertNoError(t, err)

		_, _, err = tagsMgr.GetOrCreate(ctx, orm.KV{"text": "foo"})
		ormtest.AssertIntegrityError(t, err)
	})
}

// TestUpdateOrCreateTests ports Django's UpdateOrCreateTests (20 tests).
func TestUpdateOrCreateTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{
			"first_name": "John",
			"last_name":  "Lennon",
			"birthday":   types.NewDate(1940, 10, 9),
		})
		ormtest.AssertNoError(t, err)

		p, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "John", "last_name": "Lennon"},
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1940, 10, 10)}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if p.FirstName != "John" || p.LastName != "Lennon" || p.Birthday != types.NewDate(1940, 10, 10) {
			t.Fatalf("unexpected person after update: %+v", p)
		}
	})

	tc.RunCtx("test_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "John", "last_name": "Lennon"},
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1940, 10, 10)}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if p.FirstName != "John" || p.LastName != "Lennon" || p.Birthday != types.NewDate(1940, 10, 10) {
			t.Fatalf("unexpected person after create: %+v", p)
		}
	})

	tc.RunCtx("test_create_twice", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "John", "last_name": "Lennon"},
			orm.WithCreateDefaults(orm.KV{"birthday": types.NewDate(1940, 10, 10)}),
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1950, 2, 2)}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if p.Birthday != types.NewDate(1940, 10, 10) {
			t.Fatalf("expected birthday=1940-10-10, got %v", p.Birthday)
		}

		// Second call updates birthday using defaults.
		p, created, err = PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "John", "last_name": "Lennon"},
			orm.WithCreateDefaults(orm.KV{"birthday": types.NewDate(1940, 10, 10)}),
			orm.WithDefaults(orm.KV{"birthday": types.NewDate(1950, 2, 2)}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if p.Birthday != types.NewDate(1950, 2, 2) {
			t.Fatalf("expected birthday=1950-02-02, got %v", p.Birthday)
		}
	})

	tc.RunCtx("test_integrity", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := PersonObjects(db).UpdateOrCreate(ctx, orm.KV{
			"first_name": "Tom",
			"last_name":  "Smith",
		})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("test_manual_primary_key_test", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ManualPrimaryKeyTestObjects(db).Create(ctx, orm.KV{
			"id":   1,
			"data": "Original",
		})
		ormtest.AssertNoError(t, err)

		_, _, err = ManualPrimaryKeyTestObjects(db).UpdateOrCreate(ctx, orm.KV{
			"id":   1,
			"data": "Different",
		})
		ormtest.AssertIntegrityError(t, err)

		got, err := ManualPrimaryKeyTestObjects(db).Get(ctx, orm.KV{"id": 1})
		ormtest.AssertNoError(t, err)
		if got.Data != "Original" {
			t.Fatalf("expected data=%q, got %q", "Original", got.Data)
		}
	})

	tc.RunCtx("test_with_pk_property", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).UpdateOrCreate(ctx, orm.KV{"pk": 1})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("test_update_or_create_with_model_property_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		thing, _, err := ThingObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"pk": 1},
			orm.WithDefaults(orm.KV{"capitalized_name_property": "annie"}),
		)
		ormtest.AssertNoError(t, err)
		if thing.Name != "Annie" {
			t.Fatalf("expected thing.Name=%q, got %q", "Annie", thing.Name)
		}
	})

	tc.RunCtx("test_error_contains_full_traceback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Mirror Django's test_error_contains_full_traceback:
		// If ManualPrimaryKeyTest(id=1) doesn't exist, UpdateOrCreate creates it;
		// if an IntegrityError occurs during Save/Create inside UpdateOrCreate, the
		// returned error preserves the underlying IntegrityError cause.
		_, _, err := ManualPrimaryKeyTestObjects(db).UpdateOrCreate(ctx, orm.KV{"id": 1, "data": "Different"})
		if err != nil {
			ormtest.AssertIntegrityError(t, err)
		}
		_, _, err = ManualPrimaryKeyTestObjects(db).UpdateOrCreate(ctx, orm.KV{"id": 1, "data": "Other"})
		ormtest.AssertIntegrityError(t, err)
		if errors.Unwrap(err) == nil {
			t.Fatalf("expected wrapped cause on IntegrityError, got %v", err)
		}
	})

	tc.RunCtx("test_create_with_related_manager", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Acme Publishing"})
		ormtest.AssertNoError(t, err)

		pBooks, err := p.Books(db)
		ormtest.AssertNoError(t, err)

		bookRaw, created, err := pBooks.UpdateOrCreate(ctx, orm.KV{"name": "The Book of Ed & Fred"})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		_ = bookRaw.(*Book)
		cnt, err := pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected publisher books count=1, got %d", cnt)
		}

		bookRaw, created, err = pBooks.UpdateOrCreate(
			ctx,
			orm.KV{"name": "Basics of Django"},
			orm.WithCreateDefaults(orm.KV{"name": "Advanced Django"}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		book := bookRaw.(*Book)
		if book.Name != "Advanced Django" {
			t.Fatalf("expected book.Name=%q, got %q", "Advanced Django", book.Name)
		}
		cnt, err = pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected publisher books count=2, got %d", cnt)
		}
	})

	tc.RunCtx("test_update_with_related_manager", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Acme Publishing"})
		ormtest.AssertNoError(t, err)
		book, err := BookObjects(db).Create(ctx, orm.KV{"name": "The Book of Ed & Fred", "publisher": p})
		ormtest.AssertNoError(t, err)

		pBooks, err := p.Books(db)
		ormtest.AssertNoError(t, err)
		cnt, err := pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected publisher books count=1, got %d", cnt)
		}

		name := "The Book of Django"
		bookRaw, created, err := pBooks.UpdateOrCreate(
			ctx,
			orm.KV{"id": book.ID},
			orm.WithDefaults(orm.KV{"name": name}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		book = bookRaw.(*Book)
		if book.Name != name {
			t.Fatalf("expected book.Name=%q, got %q", name, book.Name)
		}

		// create_defaults should be ignored.
		bookRaw, created, err = pBooks.UpdateOrCreate(
			ctx,
			orm.KV{"id": book.ID},
			orm.WithCreateDefaults(orm.KV{"name": "Basics of Django"}),
			orm.WithDefaults(orm.KV{"name": name}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		book = bookRaw.(*Book)
		if book.Name != name {
			t.Fatalf("expected book.Name=%q, got %q", name, book.Name)
		}
		cnt, err = pBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected publisher books count=1, got %d", cnt)
		}
	})

	tc.RunCtx("test_create_with_many", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Acme Publishing"})
		ormtest.AssertNoError(t, err)
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ted"})
		ormtest.AssertNoError(t, err)

		authorBooks, err := author.Books(db)
		ormtest.AssertNoError(t, err)

		bookRaw, created, err := authorBooks.UpdateOrCreate(ctx, orm.KV{
			"name":      "The Book of Ed & Fred",
			"publisher": p,
		})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		_ = bookRaw.(*Book)
		cnt, err := authorBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected author books count=1, got %d", cnt)
		}

		bookRaw, created, err = authorBooks.UpdateOrCreate(
			ctx,
			orm.KV{
				"name":      "Basics of Django",
				"publisher": p,
			},
			orm.WithCreateDefaults(orm.KV{"name": "Advanced Django"}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		book := bookRaw.(*Book)
		if book.Name != "Advanced Django" {
			t.Fatalf("expected book.Name=%q, got %q", "Advanced Django", book.Name)
		}
		if !containsBook(t, ctx, authorBooks.All(), book) {
			t.Fatalf("expected created book to be linked to author")
		}
		cnt, err = authorBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected author books count=2, got %d", cnt)
		}
	})

	tc.RunCtx("test_update_with_many", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Acme Publishing"})
		ormtest.AssertNoError(t, err)
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ted"})
		ormtest.AssertNoError(t, err)
		book, err := BookObjects(db).Create(ctx, orm.KV{"name": "The Book of Ed & Fred", "publisher": p})
		ormtest.AssertNoError(t, err)

		bookAuthors, err := book.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bookAuthors.Add(ctx, author))

		authorBooks, err := author.Books(db)
		ormtest.AssertNoError(t, err)
		cnt, err := authorBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected author books count=1, got %d", cnt)
		}

		name := "The Book of Django"
		bookRaw, created, err := authorBooks.UpdateOrCreate(
			ctx,
			orm.KV{"id": book.ID},
			orm.WithDefaults(orm.KV{"name": name}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		book = bookRaw.(*Book)
		if book.Name != name {
			t.Fatalf("expected book.Name=%q, got %q", name, book.Name)
		}

		// create_defaults should be ignored.
		bookRaw, created, err = authorBooks.UpdateOrCreate(
			ctx,
			orm.KV{"id": book.ID},
			orm.WithCreateDefaults(orm.KV{"name": "Basics of Django"}),
			orm.WithDefaults(orm.KV{"name": name}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		book = bookRaw.(*Book)
		if book.Name != name {
			t.Fatalf("expected book.Name=%q, got %q", name, book.Name)
		}
		cnt, err = authorBooks.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected author books count=1, got %d", cnt)
		}
	})

	tc.RunCtx("test_defaults_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{
				"first_name":      "George",
				"last_name":       "Harrison",
				"defaults__exact": "testing",
			},
			orm.WithDefaults(orm.KV{
				"birthday": types.NewDate(1943, 2, 25),
				"defaults": "testing",
			}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if obj.Defaults != "testing" {
			t.Fatalf("expected obj.Defaults=%q, got %q", "testing", obj.Defaults)
		}

		obj, created, err = PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{
				"first_name":      "George",
				"last_name":       "Harrison",
				"defaults__exact": "testing",
			},
			orm.WithDefaults(orm.KV{
				"birthday": types.NewDate(1943, 2, 25),
				"defaults": "another testing",
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if obj.Defaults != "another testing" {
			t.Fatalf("expected obj.Defaults=%q, got %q", "another testing", obj.Defaults)
		}
	})

	tc.RunCtx("test_create_defaults_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{
				"first_name":             "George",
				"last_name":              "Harrison",
				"create_defaults__exact": "testing",
			},
			orm.WithCreateDefaults(orm.KV{
				"birthday":        types.NewDate(1943, 2, 25),
				"create_defaults": "testing",
			}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if obj.CreateDefaults != "testing" {
			t.Fatalf("expected obj.CreateDefaults=%q, got %q", "testing", obj.CreateDefaults)
		}

		obj, created, err = PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{
				"first_name":             "George",
				"last_name":              "Harrison",
				"create_defaults__exact": "testing",
			},
			orm.WithCreateDefaults(orm.KV{
				"birthday":        types.NewDate(1943, 2, 25),
				"create_defaults": "another testing",
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if obj.CreateDefaults != "testing" {
			t.Fatalf("expected obj.CreateDefaults=%q, got %q", "testing", obj.CreateDefaults)
		}
	})

	tc.RunCtx("test_create_callable_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "George", "last_name": "Harrison"},
			orm.WithDefaults(orm.KV{
				"birthday": func() any { return types.NewDate(1943, 2, 25) },
			}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if obj.Birthday != types.NewDate(1943, 2, 25) {
			t.Fatalf("expected birthday=1943-02-25, got %v", obj.Birthday)
		}
	})

	tc.RunCtx("test_create_callable_create_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "George", "last_name": "Harrison"},
			orm.WithDefaults(orm.KV{}),
			orm.WithCreateDefaults(orm.KV{
				"birthday": func() any { return types.NewDate(1943, 2, 25) },
			}),
		)
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatalf("expected created=true, got false")
		}
		if obj.Birthday != types.NewDate(1943, 2, 25) {
			t.Fatalf("expected birthday=1943-02-25, got %v", obj.Birthday)
		}
	})

	tc.RunCtx("test_update_callable_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := PersonObjects(db).UpdateOrCreate(ctx, orm.KV{
			"first_name": "George",
			"last_name":  "Harrison",
			"birthday":   types.NewDate(1942, 2, 25),
		})
		ormtest.AssertNoError(t, err)

		obj, created, err := PersonObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"first_name": "George"},
			orm.WithDefaults(orm.KV{
				"last_name": func() any { return "NotHarrison" },
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if obj.LastName != "NotHarrison" {
			t.Fatalf("expected last_name=%q, got %q", "NotHarrison", obj.LastName)
		}
	})

	tc.RunCtx("test_defaults_not_evaluated_unless_needed", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{
			"first_name": "John",
			"last_name":  "Lennon",
			"birthday":   types.NewDate(1940, 10, 9),
		})
		ormtest.AssertNoError(t, err)

		_, created, err := PersonObjects(db).GetOrCreate(
			ctx,
			orm.KV{"first_name": "John"},
			orm.WithLazyDefaults(func() orm.KV {
				t.Fatal("defaults should not be evaluated unless needed")
				return nil
			}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
	})

	tc.RunCtx("test_mti_update_non_local_concrete_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		journalist, err := JournalistObjects(db).Create(ctx, orm.KV{
			"name":      "Jane",
			"specialty": "Politics",
		})
		ormtest.AssertNoError(t, err)

		journalist, created, err := JournalistObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"pk": journalist.PK()},
			orm.WithDefaults(orm.KV{"name": "John"}),
		)
		ormtest.AssertNoError(t, err)
		if created {
			t.Fatalf("expected created=false, got true")
		}
		if journalist.Name != "John" {
			t.Fatalf("expected journalist.Name=%q, got %q", "John", journalist.Name)
		}
	})

	tc.RunCtx("test_update_only_defaults_and_pre_save_fields_when_local_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		publisher, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Acme Publishing"})
		ormtest.AssertNoError(t, err)
		book, err := BookObjects(db).Create(ctx, orm.KV{"publisher": publisher, "name": "The Book of Ed & Fred"})
		ormtest.AssertNoError(t, err)

		cases := []struct {
			name     string
			defaults orm.KV
		}{
			{name: "publisher", defaults: orm.KV{"publisher": publisher}},
			{name: "publisher_id", defaults: orm.KV{"publisher_id": publisher}},
		}

		for _, tcCase := range cases {
			t.Run(tcCase.name, func(t *testing.T) {
				var created bool
				var uErr error
				queries := ormtest.CaptureQueries(t, db, func() {
					book, created, uErr = BookObjects(db).UpdateOrCreate(
						ctx,
						orm.KV{"pk": book.PK()},
						orm.WithDefaults(tcCase.defaults),
					)
				})
				ormtest.AssertNoError(t, uErr)
				if created {
					t.Fatalf("expected created=false, got true")
				}

				var updateSQLs []string
				for _, q := range queries {
					if strings.HasPrefix(q.SQL, "UPDATE") {
						updateSQLs = append(updateSQLs, q.SQL)
					}
				}
				if len(updateSQLs) != 1 {
					t.Fatalf("expected 1 UPDATE query, got %d: %v", len(updateSQLs), updateSQLs)
				}
				updateSQL := updateSQLs[0]
				quotedPubCol := db.Operations().QuoteName("publisher_id_column")
				quotedUpdated := db.Operations().QuoteName("updated")
				quotedName := db.Operations().QuoteName("name")
				if !strings.Contains(updateSQL, quotedPubCol) {
					t.Fatalf("expected UPDATE SQL %q to contain %q", updateSQL, quotedPubCol)
				}
				if !strings.Contains(updateSQL, quotedUpdated) {
					t.Fatalf("expected UPDATE SQL %q to contain %q", updateSQL, quotedUpdated)
				}
				if strings.Contains(updateSQL, quotedName) {
					t.Fatalf("expected UPDATE SQL %q NOT to contain %q", updateSQL, quotedName)
				}
			})
		}
	})
}

// TestUpdateOrCreateTestsWithManualPKs ports Django's UpdateOrCreateTestsWithManualPKs (1 test).
func TestUpdateOrCreateTestsWithManualPKs(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_create_with_duplicate_primary_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ManualPrimaryKeyTestObjects(db).Create(ctx, orm.KV{
			"id":   1,
			"data": "Original",
		})
		ormtest.AssertNoError(t, err)

		_, _, err = ManualPrimaryKeyTestObjects(db).UpdateOrCreate(ctx, orm.KV{
			"id":   1,
			"data": "Different",
		})
		ormtest.AssertIntegrityError(t, err)

		got, err := ManualPrimaryKeyTestObjects(db).Get(ctx, orm.KV{"id": 1})
		ormtest.AssertNoError(t, err)
		if got.Data != "Original" {
			t.Fatalf("expected data=%q, got %q", "Original", got.Data)
		}
	})
}

// TestUpdateOrCreateTransactionTests ports Django's UpdateOrCreateTransactionTests (2 tests).
func TestUpdateOrCreateTransactionTests(t *testing.T) {
	ttc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)

	ttc.RunCtx("test_updates_in_transaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsSelectForUpdate() {
			t.Skip("Database doesn't support feature(s): has_select_for_update")
		}
		if !db.Features().SupportsTransactions() {
			t.Skip("Database doesn't support feature(s): supports_transactions")
		}

		var hasGrabbedLock atomic.Bool
		birthdaySleep := func() any {
			hasGrabbedLock.Store(true)
			time.Sleep(500 * time.Millisecond)
			return types.NewDate(1940, 10, 10)
		}

		_, err := PersonObjects(db).Create(ctx, orm.KV{
			"first_name": "John",
			"last_name":  "Lennon",
			"birthday":   types.NewDate(1940, 10, 9),
		})
		ormtest.AssertNoError(t, err)

		var wg sync.WaitGroup
		wg.Add(1)
		beforeStart := time.Now()
		go func() {
			defer wg.Done()
			_, _, _ = PersonObjects(db).UpdateOrCreate(
				context.Background(),
				orm.KV{"first_name": "John"},
				orm.WithDefaults(orm.KV{"birthday": birthdaySleep}),
			)
		}()

		locked := false
		for i := 0; i < 20; i++ {
			time.Sleep(25 * time.Millisecond)
			if hasGrabbedLock.Load() {
				locked = true
				break
			}
		}
		if !locked {
			wg.Wait()
			t.Skip("Database took too long to lock the row")
		}

		_, err = PersonObjects(db).Filter(orm.KV{"first_name": "John"}).Update(ctx, orm.KV{"last_name": "NotLennon"})
		ormtest.AssertNoError(t, err)
		afterUpdate := time.Now()
		wg.Wait()

		updatedPerson, err := PersonObjects(db).Get(ctx, orm.KV{"first_name": "John"})
		ormtest.AssertNoError(t, err)
		if afterUpdate.Sub(beforeStart) <= 500*time.Millisecond {
			t.Fatalf("expected update to block > 500ms, took %v", afterUpdate.Sub(beforeStart))
		}
		if updatedPerson.LastName != "NotLennon" {
			t.Fatalf("expected last_name=%q, got %q", "NotLennon", updatedPerson.LastName)
		}
	})

	ttc.RunCtx("test_creation_in_transaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsSelectForUpdate() {
			t.Skip("Database doesn't support feature(s): has_select_for_update")
		}
		if !db.Features().SupportsTransactions() {
			t.Skip("Database doesn't support feature(s): supports_transactions")
		}

		lockedForUpdate := make(chan struct{}, 2)
		saveAllowed := make(chan struct{})

		birthdayYield := func() any {
			lockedForUpdate <- struct{}{}
			<-saveAllowed
			return types.NewDate(1940, 10, 10)
		}

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = PersonObjects(db).UpdateOrCreate(
				context.Background(),
				orm.KV{"first_name": "John"},
				orm.WithDefaults(orm.KV{"last_name": "Doe", "birthday": birthdayYield}),
			)
		}()

		// Phase 1: goroutine tried SELECT FOR UPDATE (not found) and is about to insert.
		select {
		case <-lockedForUpdate:
		case <-time.After(5 * time.Second):
			close(saveAllowed)
			wg.Wait()
			t.Fatal("Database took too long to lock row (phase 1)")
		}

		_, err := PersonObjects(db).Create(ctx, orm.KV{
			"first_name": "John",
			"last_name":  "Lennon",
			"birthday":   types.NewDate(1940, 10, 9),
		})
		ormtest.AssertNoError(t, err)

		// Let phase 1 insert fail with IntegrityError, triggering SELECT FOR UPDATE retry.
		saveAllowed <- struct{}{}

		// Phase 2: goroutine now holds the Postgres FOR UPDATE row lock inside UpdateOrCreate.
		select {
		case <-lockedForUpdate:
		case <-time.After(5 * time.Second):
			close(saveAllowed)
			wg.Wait()
			t.Fatal("Database took too long to lock row (phase 2)")
		}

		beforeStart := time.Now()
		time.AfterFunc(500*time.Millisecond, func() {
			saveAllowed <- struct{}{}
		})
		_, err = PersonObjects(db).Filter(orm.KV{"first_name": "John"}).Update(ctx, orm.KV{"last_name": "NotLennon"})
		ormtest.AssertNoError(t, err)
		afterUpdate := time.Now()
		wg.Wait()

		updatedPerson, err := PersonObjects(db).Get(ctx, orm.KV{"first_name": "John"})
		ormtest.AssertNoError(t, err)
		if updatedPerson.Birthday != types.NewDate(1940, 10, 10) {
			t.Fatalf("expected birthday=1940-10-10, got %v", updatedPerson.Birthday)
		}
		if updatedPerson.LastName != "NotLennon" {
			t.Fatalf("expected last_name=%q, got %q", "NotLennon", updatedPerson.LastName)
		}
		if afterUpdate.Sub(beforeStart) <= 500*time.Millisecond {
			t.Fatalf("expected update to block > 500ms, took %v", afterUpdate.Sub(beforeStart))
		}
	})
}

// TestInvalidCreateArgumentsTests ports Django's InvalidCreateArgumentsTests (8 tests).
func TestInvalidCreateArgumentsTests(t *testing.T) {
	ttc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)
	const (
		msg         = "Invalid field name(s) for model Thing: 'nonexistent'."
		badFieldMsg = "Cannot resolve keyword 'nonexistent' into field. Choices are: id, name, tags"
	)

	ttc.RunCtx("test_get_or_create_with_invalid_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).GetOrCreate(
			ctx,
			orm.KV{"name": "a"},
			orm.WithDefaults(orm.KV{"nonexistent": "b"}),
		)
		assertFieldErrorMessage(t, err, msg)
	})

	ttc.RunCtx("test_get_or_create_with_invalid_kwargs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).GetOrCreate(ctx, orm.KV{
			"name":        "a",
			"nonexistent": "b",
		})
		assertFieldErrorMessage(t, err, badFieldMsg)
	})

	ttc.RunCtx("test_update_or_create_with_invalid_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"name": "a"},
			orm.WithDefaults(orm.KV{"nonexistent": "b"}),
		)
		assertFieldErrorMessage(t, err, msg)
	})

	ttc.RunCtx("test_update_or_create_with_invalid_create_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"name": "a"},
			orm.WithCreateDefaults(orm.KV{"nonexistent": "b"}),
		)
		assertFieldErrorMessage(t, err, msg)
	})

	ttc.RunCtx("test_update_or_create_with_invalid_kwargs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).UpdateOrCreate(ctx, orm.KV{
			"name":        "a",
			"nonexistent": "b",
		})
		assertFieldErrorMessage(t, err, badFieldMsg)
	})

	ttc.RunCtx("test_multiple_invalid_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"name": "a", "nonexistent": "b"},
			orm.WithDefaults(orm.KV{"invalid": "c"}),
		)
		assertFieldErrorMessage(t, err, badFieldMsg)
	})

	ttc.RunCtx("test_property_attribute_without_setter_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ThingObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"name": "a"},
			orm.WithDefaults(orm.KV{"name_in_all_caps": "FRANK"}),
		)
		assertFieldErrorMessage(t, err, "Invalid field name(s) for model Thing: 'name_in_all_caps'")
	})

	ttc.RunCtx("test_property_attribute_without_setter_kwargs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		wantMsg := "Cannot resolve keyword 'name_in_all_caps' into field. Choices are: id, name, tags"
		_, _, err := ThingObjects(db).UpdateOrCreate(
			ctx,
			orm.KV{"name_in_all_caps": "FRANK"},
			orm.WithDefaults(orm.KV{"name": "Frank"}),
		)
		assertFieldErrorMessage(t, err, wantMsg)
	})
}
