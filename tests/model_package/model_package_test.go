package model_package

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelPackageTests(t *testing.T) {
	advertisementMeta := &orm.ModelMeta{
		AppLabel:   "model_package",
		ModelName:  "advertisement",
		ObjectName: "Advertisement",
		DBTable:    "model_package_advertisement",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("customer", orm.WithMaxLength(100)),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("publications", "model_package.Publication", orm.WithRelFieldOption(orm.WithBlank())),
		},
	}
	advertisementMeta.New = func() orm.Model { return orm.NewDynamicModel(advertisementMeta) }

	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			SiteMeta, PublicationMeta, ArticleMeta, ArticlePublicationsMeta, ArticleSitesMeta,
			advertisementMeta,
		},
	})

	suite.RunTestCase("ModelPackageTests/test_m2m_tables_in_subpackage_models", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		p, err := PublicationObjects(db).Create(ctx, orm.KV{"title": "FooBar"})
		ormtest.AssertNoError(t, err)
		site, err := SiteObjects(db).Create(ctx, orm.KV{"name": "example.com"})
		ormtest.AssertNoError(t, err)
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "a foo headline"})
		ormtest.AssertNoError(t, err)

		pubs, err := a.Publications(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, pubs.Add(ctx, p))
		sites, err := a.Sites(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, sites.Add(ctx, site))

		got, err := ArticleObjects(db).Get(ctx, orm.KV{"id": a.PK()})
		ormtest.AssertNoError(t, err)
		if got.ID != a.PK() {
			t.Fatalf("got ID %v, want %v", got.ID, a.PK())
		}
		gotSites, err := got.Sites(db)
		ormtest.AssertNoError(t, err)
		cnt, err := gotSites.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("sites count = %d, want 1", cnt)
		}
	})

	suite.RunTestCase("ModelPackageTests/test_models_in_the_test_package", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		p, err := PublicationObjects(db).Create(ctx, orm.KV{"title": "FooBar"})
		ormtest.AssertNoError(t, err)
		adMgr := orm.NewManager[orm.Model](db, advertisementMeta)
		ad, err := adMgr.Create(ctx, orm.KV{"customer": "Lawrence Journal-World"})
		ormtest.AssertNoError(t, err)

		m2m := advertisementMeta.ManyToMany[0]
		rel, err := orm.NewManyRelatedManager(db, ad, m2m)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(ctx, p))

		got, err := adMgr.Get(ctx, orm.KV{"id": ad.PK()})
		ormtest.AssertNoError(t, err)
		gotRel, err := orm.NewManyRelatedManager(db, got, m2m)
		ormtest.AssertNoError(t, err)
		cnt, err := gotRel.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("publications count = %d, want 1", cnt)
		}
	})

	suite.RunTestCase("ModelPackageTests/test_automatic_m2m_column_names", func(t *testing.T, tc *ormtest.TestCase) {
		f, err := ArticleMeta.GetField("publications")
		ormtest.AssertNoError(t, err)
		m2m := f.(*orm.ManyToManyField)

		through := m2m.Through
		if through == nil || len(through.Fields) < 3 {
			t.Fatalf("unexpected through fields: %#v", through)
		}
		if through.Fields[1].Name() != "article" {
			t.Fatalf("fields[1].Name() = %q, want article", through.Fields[1].Name())
		}
		if through.Fields[1].Attname() != "article_id" || through.Fields[1].Column() != "article_id" {
			t.Fatalf("fields[1] attname/column = (%q, %q)", through.Fields[1].Attname(), through.Fields[1].Column())
		}
		if through.Fields[2].Name() != "publication" {
			t.Fatalf("fields[2].Name() = %q, want publication", through.Fields[2].Name())
		}
		if through.Fields[2].Attname() != "publication_id" || through.Fields[2].Column() != "publication_id" {
			t.Fatalf("fields[2] attname/column = (%q, %q)", through.Fields[2].Attname(), through.Fields[2].Column())
		}
		wantTable := tc.DB().Operations().TruncateName("model_package_article_publications", tc.DB().Operations().MaxNameLength())
		if gotTable := m2m.M2MDBTable(); gotTable != wantTable {
			t.Fatalf("M2MDBTable = %q, want %q", gotTable, wantTable)
		}
		if m2m.M2MColumnName() != "article_id" {
			t.Fatalf("M2MColumnName = %q, want article_id", m2m.M2MColumnName())
		}
		if m2m.M2MReverseName() != "publication_id" {
			t.Fatalf("M2MReverseName = %q, want publication_id", m2m.M2MReverseName())
		}
	})
}
