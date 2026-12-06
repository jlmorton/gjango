package many_to_many

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertFieldErrorContains(t *testing.T, err error, substr string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

func m2mTargetThroughFK(m2mFieldName string) *orm.ForeignKey {
	for _, m2m := range ArticleMeta.ManyToMany {
		if m2m.Name() == m2mFieldName && m2m.Through != nil {
			for _, f := range m2m.Through.LocalFields {
				if fk, ok := f.(*orm.ForeignKey); ok && fk.TargetMeta == m2m.TargetMeta {
					return fk
				}
			}
		}
	}
	return nil
}

// TestManyToManyTests ports Django's ManyToManyTests (34 tests).
func TestManyToManyTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	p1, err := PublicationObjects(db).Create(ctx, orm.KV{"title": "The Python Journal"})
	ormtest.AssertNoError(t, err)
	p2, err := PublicationObjects(db).Create(ctx, orm.KV{"title": "Science News"})
	ormtest.AssertNoError(t, err)
	p3, err := PublicationObjects(db).Create(ctx, orm.KV{"title": "Science Weekly"})
	ormtest.AssertNoError(t, err)
	p4, err := PublicationObjects(db).Create(ctx, orm.KV{"title": "Highlights for Children"})
	ormtest.AssertNoError(t, err)

	a1, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Django lets you build web apps easily"})
	ormtest.AssertNoError(t, err)
	a1Pubs, err := a1.Publications(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, a1Pubs.Add(ctx, p1))

	a2, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "NASA uses Python"})
	ormtest.AssertNoError(t, err)
	a2Pubs, err := a2.Publications(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, a2Pubs.Add(ctx, p1, p2, p3, p4))

	a3, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "NASA finds intelligent life on Earth"})
	ormtest.AssertNoError(t, err)
	a3Pubs, err := a3.Publications(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, a3Pubs.Add(ctx, p2))

	a4, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Oxygen-free diet works wonders"})
	ormtest.AssertNoError(t, err)
	a4Pubs, err := a4.Publications(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, a4Pubs.Add(ctx, p2))

	tc.RunCtx("ManyToManyTests/test_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a5 := NewArticle()
		a5.Headline = "Django lets you create web apps easily"
		_, err := a5.Publications(db)
		assertFieldErrorContains(t, err, "Article instance needs to have a primary key value before a many-to-many relationship can be used.")

		ormtest.AssertNoError(t, a5.Save(ctx, db))
		a5Pubs, err := a5.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a5Pubs.Add(ctx, p1))
		ormtest.AssertQuerySetEqual(t, ctx, a5Pubs.All(), []any{p1})

		a6 := NewArticle()
		a6.Headline = "ESA uses Python"
		ormtest.AssertNoError(t, a6.Save(ctx, db))
		a6Pubs, err := a6.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a6Pubs.Add(ctx, p1, p2))
		ormtest.AssertNoError(t, a6Pubs.Add(ctx, p3))
		// Adding a second time is OK.
		ormtest.AssertNoError(t, a6Pubs.Add(ctx, p3))
		ormtest.AssertQuerySetEqual(t, ctx, a6Pubs.All(), []any{p2, p3, p1})

		// Wrong type raises FieldError.
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return a6Pubs.Add(txCtx, a5)
		})
		assertFieldErrorContains(t, err, `"Publication" instance expected`)

		// Create a Publication directly via publications.Create.
		p5, err := a6Pubs.Create(ctx, orm.KV{"title": "Highlights for Adults"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, a6Pubs.All(), []any{p5, p2, p3, p1})
	})

	tc.RunCtx("ManyToManyTests/test_add_remove_set_by_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a5, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Django lets you create web apps easily"})
		ormtest.AssertNoError(t, err)
		pubs, err := a5.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, pubs.Add(ctx, p1.PK()))
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p1})
		ormtest.AssertNoError(t, pubs.Set(ctx, []any{p2.PK()}))
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p2})
		ormtest.AssertNoError(t, pubs.Remove(ctx, p2.PK()))
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_add_remove_set_by_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		user1, err := UserObjects(db).Create(ctx, orm.KV{"username": "Jean"})
		ormtest.AssertNoError(t, err)
		user2, err := UserObjects(db).Create(ctx, orm.KV{"username": "Joe"})
		ormtest.AssertNoError(t, err)
		a5, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Django lets you create web apps easily"})
		ormtest.AssertNoError(t, err)
		authors, err := a5.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, authors.Add(ctx, user1.Username))
		ormtest.AssertQuerySetEqual(t, ctx, authors.All(), []any{user1})
		ormtest.AssertNoError(t, authors.Set(ctx, []any{user2.Username}))
		ormtest.AssertQuerySetEqual(t, ctx, authors.All(), []any{user2})
		ormtest.AssertNoError(t, authors.Remove(ctx, user2.Username))
		ormtest.AssertQuerySetEqual(t, ctx, authors.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_related_manager_refresh", func(t *testing.T, ctx context.Context, db *conn.DB) {
		user1, err := UserObjects(db).Create(ctx, orm.KV{"username": "Jean"})
		ormtest.AssertNoError(t, err)
		user2, err := UserObjects(db).Create(ctx, orm.KV{"username": "Joe"})
		ormtest.AssertNoError(t, err)
		a3Authors, err := a3.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a3Authors.Add(ctx, user1.Username))
		u1Arts, err := user1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, u1Arts.All(), []any{a3})

		user1FromDB, err := UserObjects(db).Get(ctx, orm.KV{"pk": user1.PK()})
		ormtest.AssertNoError(t, err)
		u1DBArts, err := user1FromDB.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, u1DBArts.All(), []any{a3})

		user1FromDB.Username = "Paul"
		ormtest.AssertNoError(t, a3Authors.Set(ctx, []any{user2.Username}))
		ormtest.AssertNoError(t, user1FromDB.Save(ctx, db))

		a4Authors, err := a4.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a4Authors.Add(ctx, user1FromDB.Username))
		u1DBArts2, err := user1FromDB.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, u1DBArts2.All(), []any{a4})

		ormtest.AssertNoError(t, user1.RefreshFromDB(ctx, db))
		if user1.Username != "Paul" {
			t.Fatalf("expected username=Paul, got %q", user1.Username)
		}
		u1ArtsRefreshed, err := user1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, u1ArtsRefreshed.All(), []any{a4})
	})

	tc.RunCtx("ManyToManyTests/test_add_remove_invalid_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pubs, err := a1.Publications(db)
		ormtest.AssertNoError(t, err)
		if err := pubs.Add(ctx, "invalid"); err == nil {
			t.Fatal("expected error when adding invalid PK string")
		}
		if err := pubs.Remove(ctx, "invalid"); err == nil {
			t.Fatal("expected error when removing invalid PK string")
		}
	})

	tc.RunCtx("ManyToManyTests/test_reverse_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a5 := NewArticle()
		a5.Headline = "NASA finds intelligent life on Mars"
		ormtest.AssertNoError(t, a5.Save(ctx, db))
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p2Arts.Add(ctx, a5))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a5, a2, a4})
		a5Pubs, err := a5.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, a5Pubs.All(), []any{p2})

		a6, err := p2Arts.Create(ctx, orm.KV{"headline": "Carbon-free diet works wonders"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a6, a3, a5, a2, a4})

		items, err := p2Arts.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		idx3 := items[3].(*Article)
		idx3Pubs, err := idx3.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, idx3Pubs.All(), []any{p4, p2, p3, p1})
	})

	tc.RunCtx("ManyToManyTests/test_fast_add_ignore_conflicts", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsIgnoreConflicts() {
			t.Skip("backend does not support ignore_conflicts")
		}
		pubs, err := a1.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			ormtest.AssertNoError(t, pubs.Add(ctx, p1, p2))
		})
	})

	tc.RunCtx("ManyToManyTests/test_add_existing_different_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().SupportsIgnoreConflicts() {
			t.Skip("Database supports feature(s): supports_ignore_conflicts")
		}
		pubs, err := a1.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			ormtest.AssertNoError(t, pubs.Add(ctx, fmt.Sprintf("%d", p1.PK())))
		})
		got, err := pubs.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, p1) {
			t.Fatalf("expected %v, got %v", p1, got)
		}
	})

	tc.RunCtx("ManyToManyTests/test_slow_add_ignore_conflicts", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsIgnoreConflicts() {
			t.Skip("backend does not support ignore_conflicts")
		}
		// Verify BulkCreate with WithIgnoreConflicts succeeds when an existing link is re-inserted,
		// and custom through manager uses slow-add deduplication without error.
		row := NewArticlePublications()
		row.ArticleID = a1.ID
		row.PublicationID = p1.ID
		_, err := ArticlePublicationsObjects(db).BulkCreate(ctx, []*ArticlePublications{row}, orm.WithIgnoreConflicts())
		ormtest.AssertNoError(t, err)

		u1, err := UserObjects(db).Create(ctx, orm.KV{"username": "slow_add_user"})
		ormtest.AssertNoError(t, err)
		authors, err := a1.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, authors.Add(ctx, u1))
		ormtest.AssertNoError(t, authors.Add(ctx, u1))
		cnt, err := authors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 author after duplicate slow add, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToManyTests/test_related_sets", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pubs1, err := a1.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, pubs1.All(), []any{p1})

		pubs2, err := a2.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, pubs2.All(), []any{p4, p2, p3, p1})

		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a2, a4})

		p1Arts, err := p1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p1Arts.All(), []any{a1, a2})

		p4Fetched, err := PublicationObjects(db).Get(ctx, orm.KV{"id": p4.ID})
		ormtest.AssertNoError(t, err)
		p4Arts, err := p4Fetched.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p4Arts.All(), []any{a2})
	})

	tc.RunCtx("ManyToManyTests/test_selects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__id__exact": p1.ID}), []any{a1, a2})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__pk": p1.ID}), []any{a1, a2})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications": p1.ID}), []any{a1, a2})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications": p1}), []any{a1, a2})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__title__startswith": "Science"}), []any{a3, a2, a2, a4})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__title__startswith": "Science"}).Distinct(), []any{a3, a2, a4})

		cnt, err := ArticleObjects(db).Filter(orm.KV{"publications__title__startswith": "Science"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected count=4, got %d", cnt)
		}
		cntDist, err := ArticleObjects(db).Filter(orm.KV{"publications__title__startswith": "Science"}).Distinct().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cntDist != 3 {
			t.Fatalf("expected distinct count=3, got %d", cntDist)
		}

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__in": []int64{p1.ID, p2.ID}}).Distinct(), []any{a1, a3, a2, a4})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__in": []any{p1.ID, p2}}).Distinct(), []any{a1, a3, a2, a4})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"publications__in": []orm.Model{p1, p2}}).Distinct(), []any{a1, a3, a2, a4})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Exclude(orm.KV{"publications": p2}), []any{a1})
	})

	tc.RunCtx("ManyToManyTests/test_reverse_selects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pythonJournal := []any{p1}
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"id__exact": p1.ID}), pythonJournal)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"pk": p1.ID}), pythonJournal)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article__headline__startswith": "NASA"}), []any{p4, p2, p2, p3, p1})
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article__id__exact": a1.ID}), pythonJournal)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article__pk": a1.ID}), pythonJournal)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article": a1.ID}), pythonJournal)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article": a1}), pythonJournal)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article__in": []int64{a1.ID, a2.ID}}).Distinct(), []any{p4, p2, p3, p1})
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article__in": []any{a1.ID, a2}}).Distinct(), []any{p4, p2, p3, p1})
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).Filter(orm.KV{"article__in": []orm.Model{a1, a2}}).Distinct(), []any{p4, p2, p3, p1})
	})

	tc.RunCtx("ManyToManyTests/test_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PublicationObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		a2Local, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a2.PK()})
		ormtest.AssertNoError(t, err)

		_, _, err = p1Local.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).All(), []any{p4, p2, p3})
		ormtest.AssertQuerySetEqual(t, ctx, a1Pubs.All(), []any{})

		_, _, err = a2Local.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).All(), []any{a1, a3, a4})
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a4})
	})

	tc.RunCtx("ManyToManyTests/test_bulk_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := PublicationObjects(db).Filter(orm.KV{"title__startswith": "Science"}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, PublicationObjects(db).All(), []any{p4, p1})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).All(), []any{a1, a3, a2, a4})
		ormtest.AssertQuerySetEqual(t, ctx, a2Pubs.All(), []any{p4, p1})

		q := ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Django"})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{a1})
		_, _, err = q.Delete(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{})
		p1Arts, err := p1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p1Arts.All(), []any{a2})
	})

	tc.RunCtx("ManyToManyTests/test_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a2, a4})

		ormtest.AssertNoError(t, a4Pubs.Remove(ctx, p2))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a2})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{})

		ormtest.AssertNoError(t, p2Arts.Remove(ctx, a3))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a2})
		ormtest.AssertQuerySetEqual(t, ctx, a3Pubs.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p2Arts.Set(ctx, []any{a4, a3}))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p2})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, []any{p3.ID}))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p3})

		ormtest.AssertNoError(t, p2Arts.Set(ctx, nil))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, nil))
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{})

		ormtest.AssertNoError(t, p2Arts.Set(ctx, []any{a4, a3}, orm.WithClear()))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p2})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, []any{p3.ID}, orm.WithClear()))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p3})

		ormtest.AssertNoError(t, p2Arts.Set(ctx, nil, orm.WithClear()))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, nil, orm.WithClear()))
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_set_existing_different_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ids, err := ArticlePublicationsObjects(db).Filter(orm.KV{
			"article__in": []orm.Model{a4, a3},
			"publication": p2,
		}).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)

		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p2Arts.Set(ctx, []any{fmt.Sprintf("%d", a4.PK()), fmt.Sprintf("%d", a3.PK())}))

		newIDs, err := ArticlePublicationsObjects(db).Filter(orm.KV{
			"publication": p2,
		}).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, newIDs, ids, false)
	})

	tc.RunCtx("ManyToManyTests/test_assign_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PublicationObjects(db).Create(ctx, orm.KV{"article_set": []orm.Model{a4, a3}})
		assertFieldErrorContains(t, err, "Direct assignment to the reverse side of a many-to-many set is prohibited. Use article_set.Set() instead.")
	})

	tc.RunCtx("ManyToManyTests/test_assign_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"publications": []orm.Model{p1, p2}})
		assertFieldErrorContains(t, err, "Direct assignment to the forward side of a many-to-many set is prohibited. Use publications.Set() instead.")
	})

	tc.RunCtx("ManyToManyTests/test_assign", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p2Arts.Set(ctx, []any{a4, a3}))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p2})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, []any{p3.ID}))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p3})

		ormtest.AssertNoError(t, p2Arts.Set(ctx, nil))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, nil))
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_assign_ids", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p2Arts.Set(ctx, []any{a4.ID, a3.ID}))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p2})
		ormtest.AssertNoError(t, a4Pubs.Set(ctx, []any{p3.ID}))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p3})
	})

	tc.RunCtx("ManyToManyTests/test_forward_assign_with_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNoError(t, a1Pubs.Set(ctx, []any{p1, p2}))
		qs := a1Pubs.Filter(orm.KV{"title": "The Python Journal"})
		items, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		objs := make([]any, len(items))
		for i, it := range items {
			objs[i] = it
		}
		ormtest.AssertNoError(t, a1Pubs.Set(ctx, objs))
		cnt, err := a1Pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		qsCnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if qsCnt != 1 {
			t.Fatalf("expected qs.Count=1, got %d", qsCnt)
		}
	})

	tc.RunCtx("ManyToManyTests/test_reverse_assign_with_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Arts, err := p1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p1Arts.Set(ctx, []any{a1, a2}))
		qs := p1Arts.Filter(orm.KV{"headline": "Django lets you build web apps easily"})
		items, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		objs := make([]any, len(items))
		for i, it := range items {
			objs[i] = it
		}
		ormtest.AssertNoError(t, p1Arts.Set(ctx, objs))
		cnt, err := p1Arts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		qsCnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if qsCnt != 1 {
			t.Fatalf("expected qs.Count=1, got %d", qsCnt)
		}
	})

	tc.RunCtx("ManyToManyTests/test_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p2Arts.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{})

		ormtest.AssertNoError(t, p2Arts.Add(ctx, a3, a4))
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{p2})
		ormtest.AssertNoError(t, a4Pubs.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, a4Pubs.All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, p2Arts.All(), []any{a3})
	})

	tc.RunCtx("ManyToManyTests/test_clear_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a4Pref, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"id": a4.ID})
		ormtest.AssertNoError(t, err)
		pubs, err := a4Pref.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p2})
		ormtest.AssertNoError(t, pubs.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_remove_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a4Pref, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"id": a4.ID})
		ormtest.AssertNoError(t, err)
		pubs, err := a4Pref.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p2})
		ormtest.AssertNoError(t, pubs.Remove(ctx, p2))
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{})
	})

	tc.RunCtx("ManyToManyTests/test_add_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a4Pref, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"id": a4.ID})
		ormtest.AssertNoError(t, err)
		pubs, err := a4Pref.Publications(db)
		ormtest.AssertNoError(t, err)
		cnt, err := pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, pubs.Add(ctx, p1))
		cnt, err = pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToManyTests/test_create_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a4Pref, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"id": a4.ID})
		ormtest.AssertNoError(t, err)
		pubs, err := a4Pref.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p2})
		p5, err := pubs.Create(ctx, orm.KV{"title": "Django beats"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p2, p5}, false)
	})

	tc.RunCtx("ManyToManyTests/test_set_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a4Pref, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"id": a4.ID})
		ormtest.AssertNoError(t, err)
		pubs, err := a4Pref.Publications(db)
		ormtest.AssertNoError(t, err)
		cnt, err := pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, pubs.Set(ctx, []any{p2, p1}))
		cnt, err = pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
		ormtest.AssertNoError(t, pubs.Set(ctx, []any{p1}))
		cnt, err = pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToManyTests/test_add_then_remove_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a4Pref, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"id": a4.ID})
		ormtest.AssertNoError(t, err)
		pubs, err := a4Pref.Publications(db)
		ormtest.AssertNoError(t, err)
		cnt, err := pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, pubs.Add(ctx, p1))
		cnt, err = pubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
		ormtest.AssertNoError(t, pubs.Remove(ctx, p1))
		ormtest.AssertQuerySetEqual(t, ctx, pubs.All(), []any{p2})
	})

	tc.RunCtx("ManyToManyTests/test_inherited_models_selects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := InheritedArticleAObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		b, err := InheritedArticleBObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)

		aPubs, err := a.Publications(db)
		ormtest.AssertNoError(t, err)
		bPubs, err := b.Publications(db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, aPubs.Add(ctx, p1, p2))
		ormtest.AssertQuerySetEqual(t, ctx, aPubs.All(), []any{p2, p1})
		ormtest.AssertQuerySetEqual(t, ctx, bPubs.All(), []any{})

		ormtest.AssertNoError(t, bPubs.Add(ctx, p3))
		ormtest.AssertQuerySetEqual(t, ctx, aPubs.All(), []any{p2, p1})
		ormtest.AssertQuerySetEqual(t, ctx, bPubs.All(), []any{p3})
	})

	tc.RunCtx("ManyToManyTests/test_custom_default_manager_exists_count", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a5, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "deleted"})
		ormtest.AssertNoError(t, err)
		a5Pubs, err := a5.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a5Pubs.Add(ctx, p2))

		p2Arts, err := p2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		queries := ormtest.CaptureQueries(t, db, func() {
			c1, err := p2Arts.Count(ctx)
			ormtest.AssertNoError(t, err)
			c2, err := p2Arts.All().Count(ctx)
			ormtest.AssertNoError(t, err)
			if c1 != c2 {
				t.Fatalf("expected %d == %d", c1, c2)
			}
		})
		if len(queries) != 2 {
			t.Fatalf("expected 2 queries, got %d", len(queries))
		}
		if !strings.Contains(queries[0].SQL, "JOIN") {
			t.Fatalf("expected JOIN in first query, got %s", queries[0].SQL)
		}

		p3Arts, err := p3.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		queries2 := ormtest.CaptureQueries(t, db, func() {
			e1, err := p3Arts.Exists(ctx)
			ormtest.AssertNoError(t, err)
			e2, err := p3Arts.All().Exists(ctx)
			ormtest.AssertNoError(t, err)
			if e1 != e2 {
				t.Fatalf("expected %v == %v", e1, e2)
			}
		})
		if len(queries2) != 2 {
			t.Fatalf("expected 2 queries, got %d", len(queries2))
		}
		if !strings.Contains(queries2[0].SQL, "JOIN") {
			t.Fatalf("expected JOIN in first query, got %s", queries2[0].SQL)
		}
	})

	tc.RunCtx("ManyToManyTests/test_get_prefetch_queryset_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		articles, err := ArticleObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		res, err := a1Pubs.GetPrefetchQueryset(articles)
		ormtest.AssertNoError(t, err)
		if res.QuerySet == nil {
			t.Fatal("expected non-nil prefetch QuerySet")
		}
	})

	tc.RunCtx("ManyToManyTests/test_get_prefetch_querysets_invalid_querysets_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		articles, err := ArticleObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		_, err = a1Pubs.GetPrefetchQuerysets(articles, PublicationObjects(db).All(), PublicationObjects(db).All())
		assertFieldErrorContains(t, err, "querysets argument of get_prefetch_querysets() should have a length of 1.")
	})
}

// TestManyToManyQueryTests ports Django's ManyToManyQueryTests (5 tests).
func TestManyToManyQueryTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	article, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Django lets you build Web apps easily"})
	ormtest.AssertNoError(t, err)
	nullableTargetArticle, err := NullableTargetArticleObjects(db).Create(ctx, orm.KV{"headline": "The python is good"})
	ormtest.AssertNoError(t, err)
	_, err = NullablePublicationThroughObjects(db).Create(ctx, orm.KV{"article": nullableTargetArticle, "publication": nil})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("ManyToManyQueryTests/test_count_join_optimization", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsForeignKeys() {
			t.Skip("Database doesn't support feature(s): supports_foreign_keys")
		}
		pubs, err := article.Publications(db)
		ormtest.AssertNoError(t, err)
		queries := ormtest.CaptureQueries(t, db, func() {
			_, err := pubs.Count(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries) != 1 || strings.Contains(queries[0].SQL, "JOIN") {
			t.Fatalf("expected 1 query without JOIN, got %d: %v", len(queries), queries)
		}

		queries2 := ormtest.CaptureQueries(t, db, func() {
			_, err := pubs.Count(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries2) != 1 || strings.Contains(queries2[0].SQL, "JOIN") {
			t.Fatalf("expected 1 query without JOIN, got %d: %v", len(queries2), queries2)
		}

		nullPubs, err := nullableTargetArticle.Publications(db)
		ormtest.AssertNoError(t, err)
		cnt, err := nullPubs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0 for nullable through publication, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToManyQueryTests/test_count_join_optimization_disabled", func(t *testing.T, ctx context.Context, db *conn.DB) {
		toFK := m2mTargetThroughFK("publications")
		if toFK == nil {
			t.Fatal("failed to locate publications target FK")
		}
		orig := toFK.DBConstraint
		toFK.DBConstraint = false
		defer func() { toFK.DBConstraint = orig }()

		pubs, err := article.Publications(db)
		ormtest.AssertNoError(t, err)
		queries := ormtest.CaptureQueries(t, db, func() {
			_, err := pubs.Count(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "JOIN") {
			t.Fatalf("expected 1 query with JOIN, got %d: %v", len(queries), queries)
		}
	})

	tc.RunCtx("ManyToManyQueryTests/test_exists_join_optimization", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsForeignKeys() {
			t.Skip("Database doesn't support feature(s): supports_foreign_keys")
		}
		pubs, err := article.Publications(db)
		ormtest.AssertNoError(t, err)
		queries := ormtest.CaptureQueries(t, db, func() {
			_, err := pubs.Exists(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries) != 1 || strings.Contains(queries[0].SQL, "JOIN") {
			t.Fatalf("expected 1 query without JOIN, got %d: %v", len(queries), queries)
		}

		_ = pubs.All().PrefetchRelated()
		queries2 := ormtest.CaptureQueries(t, db, func() {
			_, err := pubs.Exists(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries2) != 1 || strings.Contains(queries2[0].SQL, "JOIN") {
			t.Fatalf("expected 1 query without JOIN, got %d: %v", len(queries2), queries2)
		}

		nullPubs, err := nullableTargetArticle.Publications(db)
		ormtest.AssertNoError(t, err)
		exists, err := nullPubs.Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatal("expected exists=false for nullable through publication")
		}
	})

	tc.RunCtx("ManyToManyQueryTests/test_exists_join_optimization_disabled", func(t *testing.T, ctx context.Context, db *conn.DB) {
		toFK := m2mTargetThroughFK("publications")
		if toFK == nil {
			t.Fatal("failed to locate publications target FK")
		}
		orig := toFK.DBConstraint
		toFK.DBConstraint = false
		defer func() { toFK.DBConstraint = orig }()

		pubs, err := article.Publications(db)
		ormtest.AssertNoError(t, err)
		queries := ormtest.CaptureQueries(t, db, func() {
			_, err := pubs.Exists(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "JOIN") {
			t.Fatalf("expected 1 query with JOIN, got %d: %v", len(queries), queries)
		}
	})

	tc.RunCtx("ManyToManyQueryTests/test_prefetch_related_no_queries_optimization_disabled", func(t *testing.T, ctx context.Context, db *conn.DB) {
		prefArticle, err := ArticleObjects(db).PrefetchRelated("publications").Get(ctx, orm.KV{"pk": article.PK()})
		ormtest.AssertNoError(t, err)
		pubs, err := prefArticle.Publications(db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := pubs.Count(ctx)
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := pubs.Exists(ctx)
			ormtest.AssertNoError(t, err)
		})
	})
}
