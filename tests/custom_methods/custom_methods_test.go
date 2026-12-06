package custom_methods

import (
	"testing"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestMethodsTests ports Django's MethodsTests (1 test).
func TestMethodsTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{ArticleMeta},
	})

	suite.RunTestCase("MethodsTests/test_custom_methods", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		pubDate := types.Date{Year: 2005, Month: 7, Day: 27}
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Parrot programs in Python", "pub_date": pubDate})
		ormtest.AssertNoError(t, err)
		b, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Beatles reunite", "pub_date": pubDate})
		ormtest.AssertNoError(t, err)

		if a.WasPublishedToday() {
			t.Fatalf("expected WasPublishedToday() == false")
		}

		headline := func(art *Article) string { return art.Headline }
		ormtest.AssertQuerySetEqualTransform(t, ctx, a.ArticlesFromSameDay1(db), []string{"Beatles reunite"}, headline)

		aSame2, err := a.ArticlesFromSameDay2(ctx, db)
		ormtest.AssertNoError(t, err)
		if len(aSame2) != 1 || aSame2[0].Headline != "Beatles reunite" {
			t.Fatalf("expected [Beatles reunite], got %v", aSame2)
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx, b.ArticlesFromSameDay1(db), []string{"Parrot programs in Python"}, headline)

		bSame2, err := b.ArticlesFromSameDay2(ctx, db)
		ormtest.AssertNoError(t, err)
		if len(bSame2) != 1 || bSame2[0].Headline != "Parrot programs in Python" {
			t.Fatalf("expected [Parrot programs in Python], got %v", bSame2)
		}
	})
}
