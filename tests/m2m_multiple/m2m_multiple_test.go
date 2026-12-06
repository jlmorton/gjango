package m2m_multiple

import (
	"context"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestM2MMultipleTests ports Django's M2MMultipleTests (1 test).
func TestM2MMultipleTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("M2MMultipleTests/test_multiple", func(t *testing.T, ctx context.Context, db *conn.DB) {
		names := []string{"Sports", "News", "Crime", "Life"}
		cats := make([]*Category, len(names))
		for i, name := range names {
			c, err := CategoryObjects(db).Create(ctx, orm.KV{"name": name})
			ormtest.AssertNoError(t, err)
			cats[i] = c
		}
		c1, c2, c3, c4 := cats[0], cats[1], cats[2], cats[3]

		a1, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Parrot steals",
			"pub_date": time.Date(2005, 11, 27, 0, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		a1Prim, err := a1.PrimaryCategories(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a1Prim.Add(ctx, c2, c3))
		a1Sec, err := a1.SecondaryCategories(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a1Sec.Add(ctx, c4))

		a2, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Parrot runs",
			"pub_date": time.Date(2005, 11, 28, 0, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		a2Prim, err := a2.PrimaryCategories(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a2Prim.Add(ctx, c1, c2))
		a2Sec, err := a2.SecondaryCategories(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, a2Sec.Add(ctx, c4))

		catName := func(m orm.Model) string { return m.(*Category).Name }
		artHeadline := func(m orm.Model) string { return m.(*Article).Headline }

		ormtest.AssertQuerySetEqualTransform(t, ctx, a1Prim.All(), []string{"Crime", "News"}, catName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, a2Prim.All(), []string{"News", "Sports"}, catName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, a1Sec.All(), []string{"Life"}, catName)

		c1Prim, err := c1.PrimaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, c1Prim.All(), []string{"Parrot runs"}, artHeadline)
		c1Sec, err := c1.SecondaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, c1Sec.All(), []any{})

		c2Prim, err := c2.PrimaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, c2Prim.All(), []string{"Parrot steals", "Parrot runs"}, artHeadline)
		c2Sec, err := c2.SecondaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, c2Sec.All(), []any{})

		c3Prim, err := c3.PrimaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, c3Prim.All(), []string{"Parrot steals"}, artHeadline)
		c3Sec, err := c3.SecondaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, c3Sec.All(), []any{})

		c4Prim, err := c4.PrimaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, c4Prim.All(), []any{})
		c4Sec, err := c4.SecondaryArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, c4Sec.All(), []string{"Parrot steals", "Parrot runs"}, artHeadline)
	})
}
