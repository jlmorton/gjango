package sites_framework

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

const testSiteID int64 = 1

func TestSitesFrameworkTestCase(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			orm.SiteMeta,
			CustomArticleMeta,
			ExclusiveArticleMeta,
			SyndicatedArticleMeta,
			SyndicatedArticleSitesMeta,
		},
	})

	setupSites := func(t *testing.T, tc *ormtest.TestCase) {
		t.Helper()
		ctx := tc.Ctx()
		db := tc.DB()
		_, _, err := orm.SiteObjects(db).GetOrCreate(ctx, orm.KV{
			"id":     testSiteID,
			"domain": "example.com",
			"name":   "example.com",
		})
		ormtest.AssertNoError(t, err)
		_, err = orm.SiteObjects(db).Create(ctx, orm.KV{
			"id":     testSiteID + 1,
			"domain": "example2.com",
			"name":   "example2.com",
		})
		ormtest.AssertNoError(t, err)
	}

	suite.RunTestCase("SitesFrameworkTestCase/test_site_fk", func(t *testing.T, tc *ormtest.TestCase) {
		setupSites(t, tc)
		ctx := tc.Ctx()
		db := tc.DB()

		article, err := ExclusiveArticleObjects(db).Create(ctx, orm.KV{
			"title":   "Breaking News!",
			"site_id": testSiteID,
		})
		ormtest.AssertNoError(t, err)

		onSite := orm.NewCurrentSiteManager[*ExclusiveArticle](db, ExclusiveArticleMeta, testSiteID)
		got, err := onSite.GetQuerySet().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, article) {
			t.Fatalf("got %v, want %v", got, article)
		}
	})

	suite.RunTestCase("SitesFrameworkTestCase/test_sites_m2m", func(t *testing.T, tc *ormtest.TestCase) {
		setupSites(t, tc)
		ctx := tc.Ctx()
		db := tc.DB()

		site1, err := orm.SiteObjects(db).Get(ctx, orm.KV{"id": testSiteID})
		ormtest.AssertNoError(t, err)
		site2, err := orm.SiteObjects(db).Get(ctx, orm.KV{"id": testSiteID + 1})
		ormtest.AssertNoError(t, err)

		article, err := SyndicatedArticleObjects(db).Create(ctx, orm.KV{"title": "Fresh News!"})
		ormtest.AssertNoError(t, err)
		sitesMgr, err := article.Sites(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, sitesMgr.Add(ctx, site1))
		ormtest.AssertNoError(t, sitesMgr.Add(ctx, site2))

		article2, err := SyndicatedArticleObjects(db).Create(ctx, orm.KV{"title": "More News!"})
		ormtest.AssertNoError(t, err)
		sitesMgr2, err := article2.Sites(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, sitesMgr2.Add(ctx, site2))

		onSite := orm.NewCurrentSiteManager[*SyndicatedArticle](db, SyndicatedArticleMeta, testSiteID)
		got, err := onSite.GetQuerySet().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, article) {
			t.Fatalf("got %v, want %v", got, article)
		}
	})

	suite.RunTestCase("SitesFrameworkTestCase/test_custom_named_field", func(t *testing.T, tc *ormtest.TestCase) {
		setupSites(t, tc)
		ctx := tc.Ctx()
		db := tc.DB()

		article, err := CustomArticleObjects(db).Create(ctx, orm.KV{
			"title":                                "Tantalizing News!",
			"places_this_article_should_appear_id": testSiteID,
		})
		ormtest.AssertNoError(t, err)

		onSite := orm.NewCurrentSiteManager[*CustomArticle](db, CustomArticleMeta, testSiteID, "places_this_article_should_appear")
		got, err := onSite.GetQuerySet().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, article) {
			t.Fatalf("got %v, want %v", got, article)
		}
	})
}

func TestCurrentSiteManagerChecksTests(t *testing.T) {
	t.Run("CurrentSiteManagerChecksTests/test_invalid_name", func(t *testing.T) {
		invalidMeta := &orm.ModelMeta{
			AppLabel:   "sites_framework",
			ModelName:  "invalidarticle",
			ObjectName: "InvalidArticle",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			},
		}
		invalidMeta.Normalize()
		onSite := orm.NewCurrentSiteManager[orm.Model](nil, invalidMeta, testSiteID, "places_this_article_should_appear")
		errs := onSite.Check()
		if len(errs) != 1 || errs[0].ID != "sites.E001" {
			t.Fatalf("got check errors %+v, want sites.E001", errs)
		}
		want := "CurrentSiteManager could not find a field named 'places_this_article_should_appear'."
		if errs[0].Message != want {
			t.Fatalf("got %q, want %q", errs[0].Message, want)
		}
	})

	t.Run("CurrentSiteManagerChecksTests/test_invalid_field_type", func(t *testing.T) {
		confusedMeta := &orm.ModelMeta{
			AppLabel:   "sites_framework",
			ModelName:  "confusedarticle",
			ObjectName: "ConfusedArticle",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				orm.NewIntegerField("site"),
			},
		}
		confusedMeta.Normalize()
		onSite := orm.NewCurrentSiteManager[orm.Model](nil, confusedMeta, testSiteID)
		errs := onSite.Check()
		if len(errs) != 1 || errs[0].ID != "sites.E002" {
			t.Fatalf("got check errors %+v, want sites.E002", errs)
		}
		want := "CurrentSiteManager cannot use 'ConfusedArticle.site' as it is not a foreign key or a many-to-many field."
		if errs[0].Message != want {
			t.Fatalf("got %q, want %q", errs[0].Message, want)
		}
	})
}
