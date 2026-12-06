package custom_columns

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestCustomColumns(t *testing.T) {
	t.Run("CustomColumnsTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		ctx := context.Background()
		db := tc.DB()

		// setUpTestData
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"first_name": "Peter", "last_name": "Jones"})
		ormtest.AssertNoError(t, err)
		authors := []any{a1, a2}

		article, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":       "Django lets you build web apps easily",
			"primary_author": a1,
		})
		ormtest.AssertNoError(t, err)
		authorsM2M, err := article.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, authorsM2M.Set(ctx, authors))

		tc.RunCtx("test_query_all_available_authors", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).All(), []any{a2, a1})
		})

		tc.RunCtx("test_get_first_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
			got, err := AuthorObjects(db).Get(ctx, orm.KV{"first_name__exact": "John"})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, a1) {
				t.Fatalf("expected %v, got %v", a1, got)
			}
		})

		tc.RunCtx("test_filter_first_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"first_name__exact": "John"}), []any{a1})
		})

		tc.RunCtx("test_field_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
			wantMsg := "Cannot resolve keyword 'firstname' into field. Choices are: Author_ID, article, first_name, last_name, primary_set"
			_, err := AuthorObjects(db).Filter(orm.KV{"firstname__exact": "John"}).Fetch(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), wantMsg) {
				t.Fatalf("expected error containing %q, got %q", wantMsg, err.Error())
			}
		})

		tc.RunCtx("test_attribute_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := a1.GetFieldValue("firstname")
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)

			_, err = a1.GetFieldValue("last")
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		})

		tc.RunCtx("test_get_all_authors_for_an_article", func(t *testing.T, ctx context.Context, db *conn.DB) {
			mgr, err := article.Authors(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{a2, a1})
		})

		tc.RunCtx("test_get_all_articles_for_an_author", func(t *testing.T, ctx context.Context, db *conn.DB) {
			mgr, err := a1.ArticleSet(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqualTransform(t, ctx, mgr.All(), []string{
				"Django lets you build web apps easily",
			}, func(m orm.Model) string {
				return m.(*Article).Headline
			})
		})

		tc.RunCtx("test_get_author_m2m_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			mgr, err := article.Authors(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, mgr.Filter(orm.KV{"last_name": "Jones"}), []any{a2})
		})

		tc.RunCtx("test_author_querying", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).OrderBy("last_name"), []any{a2, a1})
		})

		tc.RunCtx("test_author_filtering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"first_name__exact": "John"}), []any{a1})
		})

		tc.RunCtx("test_author_get", func(t *testing.T, ctx context.Context, db *conn.DB) {
			got, err := AuthorObjects(db).Get(ctx, orm.KV{"first_name__exact": "John"})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(a1, got) {
				t.Fatalf("expected %v, got %v", a1, got)
			}
		})

		tc.RunCtx("test_filter_on_nonexistent_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			wantMsg := "Cannot resolve keyword 'firstname' into field. Choices are: Author_ID, article, first_name, last_name, primary_set"
			_, err := AuthorObjects(db).Filter(orm.KV{"firstname__exact": "John"}).Fetch(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), wantMsg) {
				t.Fatalf("expected error containing %q, got %q", wantMsg, err.Error())
			}
		})

		tc.RunCtx("test_author_get_attributes", func(t *testing.T, ctx context.Context, db *conn.DB) {
			a, err := AuthorObjects(db).Get(ctx, orm.KV{"last_name__exact": "Smith"})
			ormtest.AssertNoError(t, err)
			if a.FirstName != "John" {
				t.Fatalf("expected FirstName='John', got %q", a.FirstName)
			}
			if a.LastName != "Smith" {
				t.Fatalf("expected LastName='Smith', got %q", a.LastName)
			}
			_, err = a.GetFieldValue("firstname")
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
			_, err = a.GetFieldValue("last")
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		})

		tc.RunCtx("test_m2m_table", func(t *testing.T, ctx context.Context, db *conn.DB) {
			mgr, err := article.Authors(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, mgr.OrderBy("last_name"), []any{a2, a1})

			artMgr, err := a1.ArticleSet(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, artMgr.All(), []any{article})

			ormtest.AssertQuerySetEqual(t, ctx, mgr.Filter(orm.KV{"last_name": "Jones"}), []any{a2})
		})
	})
}
