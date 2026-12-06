package get_earliest_or_latest

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestGetEarliestOrLatest(t *testing.T) {
	t.Run("EarliestOrLatestTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		origGetLatestBy := append([]string(nil), ArticleMeta.GetLatestBy...)

		tc.RunCtx("test_earliest", func(t *testing.T, ctx context.Context, db *conn.DB) {
			t.Cleanup(func() { ArticleMeta.GetLatestBy = append([]string(nil), origGetLatestBy...) })

			_, err := ArticleObjects(db).Earliest(ctx)
			ormtest.AssertDoesNotExist(t, err)

			a1, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 1",
				"pub_date":    types.NewDate(2005, 7, 26),
				"expire_date": types.NewDate(2005, 9, 1),
			})
			ormtest.AssertNoError(t, err)
			a2, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 2",
				"pub_date":    types.NewDate(2005, 7, 27),
				"expire_date": types.NewDate(2005, 7, 28),
			})
			ormtest.AssertNoError(t, err)
			a3, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 3",
				"pub_date":    types.NewDate(2005, 7, 28),
				"expire_date": types.NewDate(2005, 8, 27),
			})
			ormtest.AssertNoError(t, err)
			a4, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 4",
				"pub_date":    types.NewDate(2005, 7, 28),
				"expire_date": types.NewDate(2005, 7, 30),
			})
			ormtest.AssertNoError(t, err)

			got, err := ArticleObjects(db).Earliest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a1) {
				t.Fatalf("expected %v, got %v", a1, got)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date__gt": types.NewDate(2005, 7, 26)}).Earliest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a2) {
				t.Fatalf("expected %v, got %v", a2, got)
			}

			got, err = ArticleObjects(db).Earliest(ctx, "expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a2) {
				t.Fatalf("expected %v, got %v", a2, got)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date__gt": types.NewDate(2005, 7, 26)}).Earliest(ctx, "expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a2) {
				t.Fatalf("expected %v, got %v", a2, got)
			}

			got, err = ArticleObjects(db).OrderBy("id").Earliest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a1) {
				t.Fatalf("expected %v, got %v", a1, got)
			}

			ArticleMeta.GetLatestBy = nil
			_, err = ArticleObjects(db).Earliest(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Earliest() and Latest() require either fields") {
				t.Fatalf("unexpected error message: %v", err)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date": types.NewDate(2005, 7, 28)}).Earliest(ctx, "pub_date", "expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a4) {
				t.Fatalf("expected %v, got %v", a4, got)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date": types.NewDate(2005, 7, 28)}).Earliest(ctx, "pub_date", "-expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a3) {
				t.Fatalf("expected %v, got %v", a3, got)
			}

			ArticleMeta.GetLatestBy = []string{"pub_date", "expire_date"}
			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date": types.NewDate(2005, 7, 28)}).Earliest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a4) {
				t.Fatalf("expected %v, got %v", a4, got)
			}
		})

		tc.RunCtx("test_earliest_sliced_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).All().Slice(0, 5).Earliest(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot change a query once a slice has been taken.") {
				t.Fatalf("unexpected error message: %v", err)
			}
		})

		tc.RunCtx("test_latest", func(t *testing.T, ctx context.Context, db *conn.DB) {
			t.Cleanup(func() { ArticleMeta.GetLatestBy = append([]string(nil), origGetLatestBy...) })

			_, err := ArticleObjects(db).Latest(ctx)
			ormtest.AssertDoesNotExist(t, err)

			a1, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 1",
				"pub_date":    types.NewDate(2005, 7, 26),
				"expire_date": types.NewDate(2005, 9, 1),
			})
			ormtest.AssertNoError(t, err)
			a2, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 2",
				"pub_date":    types.NewDate(2005, 7, 27),
				"expire_date": types.NewDate(2005, 7, 28),
			})
			ormtest.AssertNoError(t, err)
			a3, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 3",
				"pub_date":    types.NewDate(2005, 7, 27),
				"expire_date": types.NewDate(2005, 8, 27),
			})
			ormtest.AssertNoError(t, err)
			a4, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 4",
				"pub_date":    types.NewDate(2005, 7, 28),
				"expire_date": types.NewDate(2005, 7, 30),
			})
			ormtest.AssertNoError(t, err)

			got, err := ArticleObjects(db).Latest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a4) {
				t.Fatalf("expected %v, got %v", a4, got)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date__lt": types.NewDate(2005, 7, 27)}).Latest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a1) {
				t.Fatalf("expected %v, got %v", a1, got)
			}

			got, err = ArticleObjects(db).Latest(ctx, "expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a1) {
				t.Fatalf("expected %v, got %v", a1, got)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date__gt": types.NewDate(2005, 7, 26)}).Latest(ctx, "expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a3) {
				t.Fatalf("expected %v, got %v", a3, got)
			}

			got, err = ArticleObjects(db).OrderBy("id").Latest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a4) {
				t.Fatalf("expected %v, got %v", a4, got)
			}

			ArticleMeta.GetLatestBy = nil
			_, err = ArticleObjects(db).Latest(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Earliest() and Latest() require either fields") {
				t.Fatalf("unexpected error message: %v", err)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date": types.NewDate(2005, 7, 27)}).Latest(ctx, "pub_date", "expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a3) {
				t.Fatalf("expected %v, got %v", a3, got)
			}

			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date": types.NewDate(2005, 7, 27)}).Latest(ctx, "pub_date", "-expire_date")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a2) {
				t.Fatalf("expected %v, got %v", a2, got)
			}

			ArticleMeta.GetLatestBy = []string{"pub_date", "expire_date"}
			got, err = ArticleObjects(db).Filter(orm.KV{"pub_date": types.NewDate(2005, 7, 27)}).Latest(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a3) {
				t.Fatalf("expected %v, got %v", a3, got)
			}
		})

		tc.RunCtx("test_latest_sliced_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).All().Slice(0, 5).Latest(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot change a query once a slice has been taken.") {
				t.Fatalf("unexpected error message: %v", err)
			}
		})

		tc.RunCtx("test_latest_manual", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Ralph", "birthday": types.NewDate(1950, 1, 1)})
			ormtest.AssertNoError(t, err)
			p2, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Stephanie", "birthday": types.NewDate(1960, 2, 3)})
			ormtest.AssertNoError(t, err)

			_, err = PersonObjects(db).Latest(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Earliest() and Latest() require either fields") {
				t.Fatalf("unexpected error message: %v", err)
			}

			got, err := PersonObjects(db).Latest(ctx, "birthday")
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p2) {
				t.Fatalf("expected %v, got %v", p2, got)
			}
		})
	})

	t.Run("TestFirstLast", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

		tc.RunCtx("test_first", func(t *testing.T, ctx context.Context, db *conn.DB) {
			p1, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob", "birthday": types.NewDate(1950, 1, 1)})
			ormtest.AssertNoError(t, err)
			p2, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Alice", "birthday": types.NewDate(1961, 2, 3)})
			ormtest.AssertNoError(t, err)

			got, err := PersonObjects(db).First(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p1) {
				t.Fatalf("expected %v, got %v", p1, got)
			}

			got, err = PersonObjects(db).OrderBy("name").First(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p2) {
				t.Fatalf("expected %v, got %v", p2, got)
			}

			got, err = PersonObjects(db).Filter(orm.KV{"birthday__lte": types.NewDate(1955, 1, 1)}).First(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p1) {
				t.Fatalf("expected %v, got %v", p1, got)
			}

			got, err = PersonObjects(db).Filter(orm.KV{"birthday__lte": types.NewDate(1940, 1, 1)}).First(ctx)
			ormtest.AssertNoError(t, err)
			if got != nil {
				t.Fatalf("expected nil, got %v", got)
			}
		})

		tc.RunCtx("test_last", func(t *testing.T, ctx context.Context, db *conn.DB) {
			p1, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Alice", "birthday": types.NewDate(1950, 1, 1)})
			ormtest.AssertNoError(t, err)
			p2, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob", "birthday": types.NewDate(1960, 2, 3)})
			ormtest.AssertNoError(t, err)

			got, err := PersonObjects(db).Last(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p2) {
				t.Fatalf("expected %v, got %v", p2, got)
			}

			got, err = PersonObjects(db).OrderBy("-name").Last(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p1) {
				t.Fatalf("expected %v, got %v", p1, got)
			}

			got, err = PersonObjects(db).Filter(orm.KV{"birthday__lte": types.NewDate(1955, 1, 1)}).Last(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, p1) {
				t.Fatalf("expected %v, got %v", p1, got)
			}

			got, err = PersonObjects(db).Filter(orm.KV{"birthday__lte": types.NewDate(1940, 1, 1)}).Last(ctx)
			ormtest.AssertNoError(t, err)
			if got != nil {
				t.Fatalf("expected nil, got %v", got)
			}
		})

		tc.RunCtx("test_index_error_not_suppressed", func(t *testing.T, ctx context.Context, db *conn.DB) {
			// Verify unexpected query errors during Slice/First/Last are not suppressed,
			// both with an empty table and with rows present.
			check := func() {
				broken := IndexErrorArticleObjects(db).Filter(orm.KV{"nonexistent_field": 1})
				if _, err := broken.Slice(0, 10).Fetch(ctx); err == nil {
					t.Fatal("expected error from broken QuerySet.Slice().Fetch(), got nil")
				}
				if _, err := broken.First(ctx); err == nil {
					t.Fatal("expected error from broken QuerySet.First(), got nil")
				}
				if _, err := broken.Last(ctx); err == nil {
					t.Fatal("expected error from broken QuerySet.Last(), got nil")
				}
			}

			check()

			_, err := IndexErrorArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 1",
				"pub_date":    types.NewDate(2005, 7, 26),
				"expire_date": types.NewDate(2005, 9, 1),
			})
			ormtest.AssertNoError(t, err)

			check()
		})

		tc.RunCtx("test_first_last_unordered_qs_aggregation_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
			a1, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":    "Article 1",
				"pub_date":    types.NewDate(2005, 7, 26),
				"expire_date": types.NewDate(2005, 9, 1),
			})
			ormtest.AssertNoError(t, err)
			_, err = CommentObjects(db).Create(ctx, orm.KV{
				"article":     a1,
				"likes_count": 5,
			})
			ormtest.AssertNoError(t, err)

			qs := CommentObjects(db).ValuesQuery("article").Annotate(map[string]orm.Expression{
				"avg_likes": orm.Avg("likes_count"),
			})

			_, err = qs.First(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot use QuerySet.First() on an unordered queryset performing aggregation.") {
				t.Fatalf("unexpected error for First(): %v", err)
			}

			_, err = qs.Last(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot use QuerySet.Last() on an unordered queryset performing aggregation.") {
				t.Fatalf("unexpected error for Last(): %v", err)
			}
		})
	})
}
