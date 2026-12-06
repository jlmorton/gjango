package delete_regress

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertCount[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int64, label string) {
	t.Helper()
	got, err := qs.Count(ctx)
	ormtest.AssertNoError(t, err)
	if got != want {
		t.Fatalf("%s: Count() = %d, want %d", label, got, want)
	}
}

func assertExists[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want bool, label string) {
	t.Helper()
	got, err := qs.Exists(ctx)
	ormtest.AssertNoError(t, err)
	if got != want {
		t.Fatalf("%s: Exists() = %v, want %v", label, got, want)
	}
}

// TestDeleteLockingTest ports Django's delete_regress.tests.DeleteLockingTest (1 test).
func TestDeleteLockingTest(t *testing.T) {
	tc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_concurrent_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().TestDBAllowsMultipleConnections() {
			t.Skip("backend does not support test_db_allows_multiple_connections")
		}
		_, err := BookObjects(db).Create(ctx, orm.KV{"id": 1, "pagecount": 100})
		ormtest.AssertNoError(t, err)
		_, err = BookObjects(db).Create(ctx, orm.KV{"id": 2, "pagecount": 200})
		ormtest.AssertNoError(t, err)
		_, err = BookObjects(db).Create(ctx, orm.KV{"id": 3, "pagecount": 300})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, BookObjects(db).All(), 3, "Book")
		_, _, err = BookObjects(db).Filter(orm.KV{"pagecount__lt": 250}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, BookObjects(db).All(), 1, "Book")
	})
}

// TestDeleteCascadeTests ports Django's delete_regress.tests.DeleteCascadeTests (3 tests).
func TestDeleteCascadeTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_generic_relation_cascade", func(t *testing.T, ctx context.Context, db *conn.DB) {
		person, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Nelson Mandela"})
		ormtest.AssertNoError(t, err)
		ctPerson, err := orm.GetOrCreateContentTypeForModel(ctx, db, PersonMeta)
		ormtest.AssertNoError(t, err)
		award, err := AwardObjects(db).Create(ctx, orm.KV{
			"name":         "Nobel",
			"content_type": ctPerson,
			"object_id":    person.ID,
		})
		ormtest.AssertNoError(t, err)
		_, err = AwardNoteObjects(db).Create(ctx, orm.KV{
			"note":  "a peace prize",
			"award": award,
		})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, AwardNoteObjects(db).All(), 1, "AwardNote before")
		_, _, err = person.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, AwardObjects(db).All(), 0, "Award after")
		assertCount(t, ctx, AwardNoteObjects(db).All(), 0, "AwardNote after")
	})

	tc.RunCtx("test_fk_to_m2m_through", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, cleanup := RegisterCollectorHooks(ctx, db)
		defer cleanup()
		juan, err := ChildObjects(db).Create(ctx, orm.KV{"name": "Juan"})
		ormtest.AssertNoError(t, err)
		paints, err := ToyObjects(db).Create(ctx, orm.KV{"name": "Paints"})
		ormtest.AssertNoError(t, err)
		played, err := PlayedWithObjects(db).Create(ctx, orm.KV{
			"child": juan,
			"toy":   paints,
			"date":  types.DateFromTime(time.Now()),
		})
		ormtest.AssertNoError(t, err)
		_, err = PlayedWithNoteObjects(db).Create(ctx, orm.KV{
			"played": played,
			"note":   "the next Jackson Pollock",
		})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, PlayedWithNoteObjects(db).All(), 1, "PlayedWithNote before")
		_, _, err = paints.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, PlayedWithObjects(db).All(), 0, "PlayedWith after")
		assertCount(t, ctx, PlayedWithNoteObjects(db).All(), 0, "PlayedWithNote after")
	})

	tc.RunCtx("test_15776", func(t *testing.T, ctx context.Context, db *conn.DB) {
		policy, err := PolicyObjects(db).Create(ctx, orm.KV{"pk": 1, "policy_number": "1234"})
		ormtest.AssertNoError(t, err)
		version, err := VersionObjects(db).Create(ctx, orm.KV{"policy": policy})
		ormtest.AssertNoError(t, err)
		location, err := LocationObjects(db).Create(ctx, orm.KV{"version": version})
		ormtest.AssertNoError(t, err)
		_, err = ItemObjects(db).Create(ctx, orm.KV{"version": version, "location": location})
		ormtest.AssertNoError(t, err)
		_, _, err = policy.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
	})
}

// TestDeleteCascadeTransactionTests ports Django's delete_regress.tests.DeleteCascadeTransactionTests (2 tests).
func TestDeleteCascadeTransactionTests(t *testing.T) {
	tc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := ResearcherObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		email, err := EmailObjects(db).Create(ctx, orm.KV{
			"label":         "office-email",
			"email_address": "carl@science.edu",
		})
		ormtest.AssertNoError(t, err)
		contactsMgr, err := r.Contacts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, contactsMgr.Add(ctx, email))
		_, _, err = email.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("test_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		apple, err := FoodObjects(db).Create(ctx, orm.KV{"name": "apple"})
		ormtest.AssertNoError(t, err)
		_, err = EatenObjects(db).Create(ctx, orm.KV{"food": apple, "meal": "lunch"})
		ormtest.AssertNoError(t, err)
		_, _, err = apple.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertExists(t, ctx, FoodObjects(db).All(), false, "Food")
		assertExists(t, ctx, EatenObjects(db).All(), false, "Eaten")
	})
}

// TestLargeDeleteTests ports Django's delete_regress.tests.LargeDeleteTests (1 test).
func TestLargeDeleteTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_large_deletes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for x := 0; x < 300; x++ {
			_, err := BookObjects(db).Create(ctx, orm.KV{"pagecount": x + 100})
			ormtest.AssertNoError(t, err)
		}
		disconnect := orm.ConnectPostDelete(BookMeta, func(_ context.Context, _ *orm.ModelMeta, _ orm.Model) error {
			return nil
		})
		defer disconnect()

		_, _, err := BookObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, BookObjects(db).All(), 0, "Book")
	})
}

// TestProxyDeleteTest ports Django's delete_regress.tests.ProxyDeleteTest (5 tests).
func TestProxyDeleteTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	createImage := func(t *testing.T, ctx context.Context, db *conn.DB) *Image {
		t.Helper()
		testImage := NewImage()
		ormtest.AssertNoError(t, testImage.Save(ctx, db))
		fooImage := NewFooImage()
		fooImage.SetMyImage(testImage)
		ormtest.AssertNoError(t, fooImage.Save(ctx, db))

		testFile, err := FileObjects(db).Get(ctx, orm.KV{"pk": testImage.PK()})
		ormtest.AssertNoError(t, err)
		fooFile := NewFooFile()
		fooFile.SetMyFile(testFile)
		ormtest.AssertNoError(t, fooFile.Save(ctx, db))

		return testImage
	}

	tc.RunCtx("test_delete_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		createImage(t, ctx, db)

		_, _, err := ImageObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		assertCount(t, ctx, ImageObjects(db).All(), 0, "Image")
		assertCount(t, ctx, FileObjects(db).All(), 0, "File")
		assertCount(t, ctx, FooImageObjects(db).All(), 0, "FooImage")
		assertCount(t, ctx, FooFileObjects(db).All(), 0, "FooFile")
	})

	tc.RunCtx("test_delete_proxy_of_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		testImage := createImage(t, ctx, db)

		testPhoto, err := PhotoObjects(db).Get(ctx, orm.KV{"pk": testImage.PK()})
		ormtest.AssertNoError(t, err)
		fooPhoto := NewFooPhoto()
		fooPhoto.SetMyPhoto(testPhoto)
		ormtest.AssertNoError(t, fooPhoto.Save(ctx, db))

		_, _, err = PhotoObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		assertCount(t, ctx, PhotoObjects(db).All(), 0, "Photo")
		assertCount(t, ctx, ImageObjects(db).All(), 0, "Image")
		assertCount(t, ctx, FileObjects(db).All(), 0, "File")
		assertCount(t, ctx, FooPhotoObjects(db).All(), 0, "FooPhoto")
		assertCount(t, ctx, FooFileObjects(db).All(), 0, "FooFile")
		assertCount(t, ctx, FooImageObjects(db).All(), 0, "FooImage")
	})

	tc.RunCtx("test_delete_concrete_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		createImage(t, ctx, db)

		_, _, err := FileObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		assertCount(t, ctx, FileObjects(db).All(), 0, "File")
		assertCount(t, ctx, ImageObjects(db).All(), 0, "Image")
		assertCount(t, ctx, FooFileObjects(db).All(), 0, "FooFile")
		assertCount(t, ctx, FooImageObjects(db).All(), 0, "FooImage")
	})

	tc.RunCtx("test_delete_proxy_pair", func(t *testing.T, ctx context.Context, db *conn.DB) {
		image, err := ImageObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		asFile, err := FileObjects(db).Get(ctx, orm.KV{"pk": image.PK()})
		ormtest.AssertNoError(t, err)
		_, err = FooFileProxyObjects(db).Create(ctx, orm.KV{"my_file": asFile})
		ormtest.AssertNoError(t, err)

		_, _, err = ImageObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		assertCount(t, ctx, FooFileProxyObjects(db).All(), 0, "FooFileProxy")
	})

	tc.RunCtx("test_19187_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := ImageObjects(db).All().ValuesQuery().Delete(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot call delete() after .values() or .values_list()") {
			t.Fatalf("unexpected error for values().delete(): %v", err)
		}
		_, _, err = ImageObjects(db).All().ValuesListQuery().Delete(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot call delete() after .values() or .values_list()") {
			t.Fatalf("unexpected error for values_list().delete(): %v", err)
		}
	})
}

// TestTicket19102Tests ports Django's delete_regress.tests.Ticket19102Tests (4 tests).
func TestTicket19102Tests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	o1, err := OrgUnitObjects(tc.DB()).Create(ctx, orm.KV{"name": "o1"})
	ormtest.AssertNoError(t, err)
	o2, err := OrgUnitObjects(tc.DB()).Create(ctx, orm.KV{"name": "o2"})
	ormtest.AssertNoError(t, err)
	l1, err := LoginObjects(tc.DB()).Create(ctx, orm.KV{"description": "l1", "orgunit": o1})
	ormtest.AssertNoError(t, err)
	l2, err := LoginObjects(tc.DB()).Create(ctx, orm.KV{"description": "l2", "orgunit": o2})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("test_ticket_19102_annotate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().UpdateCanSelfSelect() {
			t.Skip("backend does not support update_can_self_select")
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := LoginObjects(db).
				OrderBy("description").
				Filter(orm.KV{"orgunit__name__isnull": false}).
				Annotate(map[string]orm.Expression{"n": orm.Count("description")}).
				Filter(orm.KV{"n": 1, "pk": l1.PK()}).
				Delete(txCtx)
			return err
		})
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l1.PK()}), false, "l1")
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l2.PK()}), true, "l2")
	})

	tc.RunCtx("test_ticket_19102_extra", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().UpdateCanSelfSelect() {
			t.Skip("backend does not support update_can_self_select")
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := LoginObjects(db).
				OrderBy("description").
				Filter(orm.KV{"orgunit__name__isnull": false}).
				Extra(map[string]string{"extraf": "1"}).
				Filter(orm.KV{"pk": l1.PK()}).
				Delete(txCtx)
			return err
		})
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l1.PK()}), false, "l1")
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l2.PK()}), true, "l2")
	})

	tc.RunCtx("test_ticket_19102_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().UpdateCanSelfSelect() {
			t.Skip("backend does not support update_can_self_select")
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := LoginObjects(db).
				Filter(orm.KV{"pk": l1.PK()}).
				Filter(orm.KV{"orgunit__name__isnull": false}).
				OrderBy("description").
				SelectRelated("orgunit").
				Delete(txCtx)
			return err
		})
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l1.PK()}), false, "l1")
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l2.PK()}), true, "l2")
	})

	tc.RunCtx("test_ticket_19102_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().UpdateCanSelfSelect() {
			t.Skip("backend does not support update_can_self_select")
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := LoginObjects(db).
				Filter(orm.KV{"pk": l1.PK()}).
				Filter(orm.KV{"orgunit__name__isnull": false}).
				OrderBy("description").
				Only("id").
				Delete(txCtx)
			return err
		})
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l1.PK()}), false, "l1")
		assertExists(t, ctx, LoginObjects(db).Filter(orm.KV{"pk": l2.PK()}), true, "l2")
	})
}

// TestDeleteTests ports Django's delete_regress.tests.DeleteTests (3 tests).
func TestDeleteTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_meta_ordered_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		h, err := HouseObjects(db).Create(ctx, orm.KV{"address": "Foo"})
		ormtest.AssertNoError(t, err)
		_, err = OrderedPersonObjects(db).Create(ctx, orm.KV{"name": "Jack", "lives_in": h})
		ormtest.AssertNoError(t, err)
		_, err = OrderedPersonObjects(db).Create(ctx, orm.KV{"name": "Bob", "lives_in": h})
		ormtest.AssertNoError(t, err)
		_, _, err = OrderedPersonObjects(db).Filter(orm.KV{"lives_in__address": "Foo"}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, OrderedPersonObjects(db).All(), 0, "OrderedPerson")
	})

	tc.RunCtx("test_foreign_key_delete_nullifies_correct_columns", func(t *testing.T, ctx context.Context, db *conn.DB) {
		contact1, err := ContactObjects(db).Create(ctx, orm.KV{"label": "Contact 1"})
		ormtest.AssertNoError(t, err)
		contact2, err := ContactObjects(db).Create(ctx, orm.KV{"label": "Contact 2"})
		ormtest.AssertNoError(t, err)
		researcher1, err := ResearcherObjects(db).Create(ctx, orm.KV{
			"primary_contact":   contact1,
			"secondary_contact": contact2,
		})
		ormtest.AssertNoError(t, err)
		researcher2, err := ResearcherObjects(db).Create(ctx, orm.KV{
			"primary_contact":   contact2,
			"secondary_contact": contact1,
		})
		ormtest.AssertNoError(t, err)
		_, _, err = contact1.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, researcher1.RefreshFromDB(ctx, db))
		ormtest.AssertNoError(t, researcher2.RefreshFromDB(ctx, db))

		if researcher1.PrimaryContactID.Valid {
			t.Fatalf("expected researcher1.PrimaryContactID to be null, got %v", researcher1.PrimaryContactID)
		}
		sec1, err := researcher1.SecondaryContact(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(sec1, contact2) {
			t.Fatalf("expected researcher1.SecondaryContact = contact2")
		}
		pri2, err := researcher2.PrimaryContact(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(pri2, contact2) {
			t.Fatalf("expected researcher2.PrimaryContact = contact2")
		}
		if researcher2.SecondaryContactID.Valid {
			t.Fatalf("expected researcher2.SecondaryContactID to be null, got %v", researcher2.SecondaryContactID)
		}
	})

	tc.RunCtx("test_self_reference_with_through_m2m_at_second_level", func(t *testing.T, ctx context.Context, db *conn.DB) {
		toy, err := ToyObjects(db).Create(ctx, orm.KV{"name": "Paints"})
		ormtest.AssertNoError(t, err)
		child, err := ChildObjects(db).Create(ctx, orm.KV{"name": "Juan"})
		ormtest.AssertNoError(t, err)
		_, err = BookObjects(db).Create(ctx, orm.KV{"pagecount": 500, "owner": child})
		ormtest.AssertNoError(t, err)
		_, err = PlayedWithObjects(db).Create(ctx, orm.KV{
			"child": child,
			"toy":   toy,
			"date":  types.DateFromTime(time.Now()),
		})
		ormtest.AssertNoError(t, err)

		subQ := BookObjects(db).Filter(orm.KV{
			"pk":          orm.OuterRef("pk"),
			"owner__toys": toy.PK(),
		}).RawQuery()
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(txCtx context.Context) error {
			_, _, delErr := BookObjects(db).Filter(orm.NewExists(subQ)).Delete(txCtx)
			return delErr
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		assertExists(t, ctx, BookObjects(db).All(), false, "Book")
		if db.Features().DeleteCanSelfReferenceSubquery() {
			sqlLower := strings.ToLower(queries[0].SQL)
			if cnt := strings.Count(sqlLower, "select"); cnt != 1 {
				t.Fatalf("expected 1 SELECT in SQL, got %d in %q", cnt, queries[0].SQL)
			}
		}
	})
}

// TestDeleteDistinct ports Django's delete_regress.tests.DeleteDistinct (1 test).
func TestDeleteDistinct(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_disallowed_delete_distinct_on", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := BookObjects(db).Distinct("id").Delete(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot call delete() after .distinct(*fields).") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

// TestSetQueryCountTests ports Django's delete_regress.tests.SetQueryCountTests (1 test).
func TestSetQueryCountTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_set_querycount", func(t *testing.T, ctx context.Context, db *conn.DB) {
		policy, err := PolicyObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		version, err := VersionObjects(db).Create(ctx, orm.KV{"policy": policy})
		ormtest.AssertNoError(t, err)
		location, err := LocationObjects(db).Create(ctx, orm.KV{"version": version})
		ormtest.AssertNoError(t, err)
		_, err = ItemObjects(db).Create(ctx, orm.KV{
			"version":        version,
			"location":       location,
			"location_value": location,
		})
		ormtest.AssertNoError(t, err)
		// 2 UPDATEs for SET of item values and 1 for DELETE locations.
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
			_, _, err := location.Delete(txCtx, db)
			return err
		})
	})
}

// TestSetCallableCollectorDefaultTests ports Django's delete_regress.tests.SetCallableCollectorDefaultTests (1 test).
func TestSetCallableCollectorDefaultTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bestCalls, worstCalls, cleanup := RegisterCollectorHooks(ctx, db)
		defer cleanup()

		_, err := ToyObjects(db).Create(ctx, orm.KV{"name": "test"})
		ormtest.AssertNoError(t, err)
		_, _, err = ToyObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		if bestCalls.Load() != 0 || worstCalls.Load() != 0 {
			t.Fatalf("expected SET/SET_DEFAULT callables not to be called when no Collector rows exist; got best=%d worst=%d",
				bestCalls.Load(), worstCalls.Load())
		}
		ormtest.AssertQuerySetEqual(t, ctx, ToyObjects(db).All(), nil)
	})
}
