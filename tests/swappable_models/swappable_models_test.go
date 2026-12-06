package swappable_models

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestSwappableModelTests(t *testing.T) {
	articleMeta := *ArticleMeta
	articleMeta.Swappable = "TEST_ARTICLE_MODEL"
	altMeta := *AlternateArticleMeta

	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{orm.ContentTypeMeta, &articleMeta, &altMeta},
	})

	suite.RunTestCase("SwappableModelTests/test_generated_data", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := tc.Registry()

		_, _, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "swappable_models"}).Delete(ctx)
		ormtest.AssertNoError(t, err)

		settings := map[string]string{
			"TEST_ARTICLE_MODEL": "swappable_models.AlternateArticle",
		}
		ormtest.AssertNoError(t, orm.UpdateContentTypes(ctx, db, reg, settings))

		cts, err := orm.ContentTypeObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var pairs [][2]string
		for _, ct := range cts {
			pairs = append(pairs, [2]string{ct.AppLabel, ct.Model})
		}
		containsPair := func(app, model string) bool {
			for _, p := range pairs {
				if p[0] == app && p[1] == model {
					return true
				}
			}
			return false
		}
		if !containsPair("swappable_models", "alternatearticle") {
			t.Fatalf("expected (swappable_models, alternatearticle) in %v", pairs)
		}
		if containsPair("swappable_models", "article") {
			t.Fatalf("did not expect (swappable_models, article) in %v", pairs)
		}
	})

	suite.RunTestCase("SwappableModelTests/test_case_insensitive", func(t *testing.T, tc *ormtest.TestCase) {
		settings := map[string]string{
			"TEST_ARTICLE_MODEL": "swappable_models.article",
		}
		if got := articleMeta.ResolvedSwapped(settings); got != "" {
			t.Fatalf("ResolvedSwapped = %q, want empty", got)
		}
	})
}
