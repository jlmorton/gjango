package lookup

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func dt(year int, month time.Month, day int, hour, min, sec int) time.Time {
	return time.Date(year, month, day, hour, min, sec, 0, time.UTC)
}

func dtDay(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func assertErrContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

type unhashableInt int64

func TestLookupTests(t *testing.T) {
	suite := newLookupSuite(t)
	ctx := context.Background()
	db := suite.DB()

	// setUpTestData
	au1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Author 1", "alias": "a1", "bio": strings.Repeat("x", 4001)})
	ormtest.AssertNoError(t, err)
	au2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Author 2", "alias": "a2"})
	ormtest.AssertNoError(t, err)

	a1, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 1", "pub_date": dtDay(2005, 7, 26), "author": au1, "slug": "a1"})
	ormtest.AssertNoError(t, err)
	a2, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 2", "pub_date": dtDay(2005, 7, 27), "author": au1, "slug": "a2"})
	ormtest.AssertNoError(t, err)
	a3, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 3", "pub_date": dtDay(2005, 7, 27), "author": au1, "slug": "a3"})
	ormtest.AssertNoError(t, err)
	a4, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 4", "pub_date": dtDay(2005, 7, 28), "author": au1, "slug": "a4"})
	ormtest.AssertNoError(t, err)
	a5, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 5", "pub_date": dt(2005, 8, 1, 9, 0, 0), "author": au2, "slug": "a5"})
	ormtest.AssertNoError(t, err)
	a6, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 6", "pub_date": dt(2005, 8, 1, 8, 0, 0), "author": au2, "slug": "a6"})
	ormtest.AssertNoError(t, err)
	a7, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 7", "pub_date": dtDay(2005, 7, 27), "author": au2, "slug": "a7"})
	ormtest.AssertNoError(t, err)

	t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "Tag 1"})
	ormtest.AssertNoError(t, err)
	t1Art, err := t1.Articles(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, t1Art.Add(ctx, a1, a2, a3))

	t2, err := TagObjects(db).Create(ctx, orm.KV{"name": "Tag 2"})
	ormtest.AssertNoError(t, err)
	t2Art, err := t2.Articles(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, t2Art.Add(ctx, a3, a4, a5))

	t3, err := TagObjects(db).Create(ctx, orm.KV{"name": "Tag 3"})
	ormtest.AssertNoError(t, err)
	t3Art, err := t3.Articles(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, t3Art.Add(ctx, a5, a6, a7))

	suite.RunTestCase("LookupTests/test_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		exists, err := ArticleObjects(db).All().Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatal("expected Article.objects.exists() == true")
		}
		all, err := ArticleObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, a := range all {
			_, _, err := a.Delete(ctx, db)
			ormtest.AssertNoError(t, err)
		}
		exists, err = ArticleObjects(db).All().Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatal("expected Article.objects.exists() == false")
		}
	})

	suite.RunTestCase("LookupTests/test_lookup_int_as_str", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			ArticleObjects(tc.DB()).Filter(orm.KV{"id__iexact": fmt.Sprint(a1.ID)}),
			[]any{a1},
		)
	})

	suite.RunTestCase("LookupTests/test_lookup_date_as_str", func(t *testing.T, tc *ormtest.TestCase) {
		// Django @skipUnlessDBFeature("supports_date_lookup_using_string") (true on SQLite).
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			ArticleObjects(tc.DB()).Filter(orm.KV{"pub_date__startswith": "2005"}),
			[]any{a5, a6, a4, a2, a3, a7, a1},
		)
	})

	suite.RunTestCase("LookupTests/test_iterator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		var got []string
		for item, err := range ArticleObjects(db).All().Iterator(ctx) {
			ormtest.AssertNoError(t, err)
			got = append(got, item.Headline)
		}
		ormtest.AssertValuesEqual(t, got, []string{
			"Article 5", "Article 6", "Article 4", "Article 2", "Article 3", "Article 7", "Article 1",
		})

		var filtered []string
		for item, err := range ArticleObjects(db).Filter(orm.KV{"headline__endswith": "4"}).Iterator(ctx) {
			ormtest.AssertNoError(t, err)
			filtered = append(filtered, item.Headline)
		}
		ormtest.AssertValuesEqual(t, filtered, []string{"Article 4"})
	})

	suite.RunTestCase("LookupTests/test_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		checkCount := func(qs *orm.QuerySet[*Article], want int64) {
			t.Helper()
			c, err := qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if c != want {
				t.Fatalf("count = %d, want %d", c, want)
			}
		}
		checkCount(ArticleObjects(db).All(), 7)
		checkCount(ArticleObjects(db).Filter(orm.KV{"pub_date__exact": dtDay(2005, 7, 27)}), 3)
		checkCount(ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Blah blah"}), 0)

		articles := ArticleObjects(db).All()
		checkCount(articles, 7)
		checkCount(articles.Slice(0, 4), 4)
		checkCount(articles.Slice(1, 100), 6)
		checkCount(articles.Slice(10, 100), 0)

		checkCount(ArticleObjects(db).Filter(orm.KV{"pub_date__exact": "2005-07-27 00:00:00"}), 3)
	})

	suite.RunTestCase("LookupTests/test_in_bulk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		arts, err := ArticleObjects(db).InBulk(ctx, []any{a1.ID, a2.ID})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(arts[a1.ID], a1) || !orm.Equal(arts[a2.ID], a2) {
			t.Fatalf("unexpected in_bulk([a1, a2]): %#v", arts)
		}

		allBulk, err := ArticleObjects(db).InBulk(ctx, nil)
		ormtest.AssertNoError(t, err)
		if len(allBulk) != 7 {
			t.Fatalf("expected 7 items in InBulk(nil), got %d", len(allBulk))
		}
		for _, exp := range []*Article{a1, a2, a3, a4, a5, a6, a7} {
			if !orm.Equal(allBulk[exp.ID], exp) {
				t.Fatalf("missing or mismatched %v in InBulk(nil)", exp)
			}
		}

		single, err := ArticleObjects(db).InBulk(ctx, []any{a3.ID})
		ormtest.AssertNoError(t, err)
		if len(single) != 1 || !orm.Equal(single[a3.ID], a3) {
			t.Fatalf("unexpected InBulk([a3]): %#v", single)
		}

		missing, err := ArticleObjects(db).InBulk(ctx, []any{int64(1000)})
		ormtest.AssertNoError(t, err)
		if len(missing) != 0 {
			t.Fatalf("expected empty map, got %#v", missing)
		}

		empty, err := ArticleObjects(db).InBulk(ctx, []any{})
		ormtest.AssertNoError(t, err)
		if len(empty) != 0 {
			t.Fatalf("expected empty map, got %#v", empty)
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_lots_of_ids", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		const testRange = 2000
		maxQueryParams := db.Features().MaxQueryParams()
		expectedQueries := 1
		if maxQueryParams > 0 {
			expectedQueries = int(math.Ceil(float64(testRange) / float64(maxQueryParams)))
		}
		existingCount, err := AuthorObjects(db).All().Count(ctx)
		ormtest.AssertNoError(t, err)
		toCreate := make([]*Author, testRange-int(existingCount))
		for i := range toCreate {
			toCreate[i] = NewAuthor()
		}
		_, err = AuthorObjects(db).BulkCreate(ctx, toCreate)
		ormtest.AssertNoError(t, err)

		allAuthors, err := AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		expected := make(map[any]*Author, len(allAuthors))
		ids := make([]any, 0, len(allAuthors))
		for _, au := range allAuthors {
			expected[au.PK()] = au
			ids = append(ids, au.PK())
		}

		var got map[any]*Author
		ormtest.AssertNumQueriesCtx(t, ctx, db, expectedQueries, func(txCtx context.Context) error {
			var err error
			got, err = AuthorObjects(db).InBulk(txCtx, ids)
			return err
		})
		if len(got) != len(expected) {
			t.Fatalf("in_bulk len = %d, want %d", len(got), len(expected))
		}
		for k, v := range expected {
			if !orm.Equal(got[k], v) {
				t.Fatalf("mismatch for pk=%v: got %v, want %v", k, got[k], v)
			}
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_with_field", func(t *testing.T, tc *ormtest.TestCase) {
		got, err := ArticleObjects(tc.DB()).InBulk(tc.Ctx(), []any{a1.Slug.V, a2.Slug.V, a3.Slug.V}, "slug")
		ormtest.AssertNoError(t, err)
		if len(got) != 3 || !orm.Equal(got[a1.Slug.V], a1) || !orm.Equal(got[a2.Slug.V], a2) || !orm.Equal(got[a3.Slug.V], a3) {
			t.Fatalf("unexpected InBulk with slug: %#v", got)
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_meta_constraint", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s2011, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2011})
		ormtest.AssertNoError(t, err)
		s2012, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2012})
		ormtest.AssertNoError(t, err)
		_, err = SeasonObjects(db).Create(ctx, orm.KV{"year": 2013})
		ormtest.AssertNoError(t, err)

		got, err := SeasonObjects(db).InBulk(ctx, []any{s2011.Year, s2012.Year}, "year")
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || !orm.Equal(got[s2011.Year], s2011) || !orm.Equal(got[s2012.Year], s2012) {
			t.Fatalf("unexpected InBulk by year constraint: %#v", got)
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_non_unique_field", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).InBulk(tc.Ctx(), []any{au1}, "author")
		assertErrContains(t, err, "in_bulk()'s field_name must be a unique field but \"author\" isn't.")
	})

	suite.RunTestCase("LookupTests/test_in_bulk_preserve_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().CanDistinctOnFields() {
			t.Skip("backend does not support DISTINCT ON fields")
		}
		got, err := ArticleObjects(tc.DB()).OrderBy("author_id", "-pub_date").Distinct("author_id").InBulk(tc.Ctx(), []any{au1.ID, au2.ID}, "author_id")
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || !orm.Equal(got[au1.ID], a4) || !orm.Equal(got[au2.ID], a5) {
			t.Fatalf("unexpected result: %#v", got)
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_preserve_ordering_with_batch_size", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().CanDistinctOnFields() {
			t.Skip("backend does not support DISTINCT ON fields")
		}
		got, err := ArticleObjects(tc.DB()).OrderBy("author_id", "-pub_date").Distinct("author_id").InBulk(tc.Ctx(), []any{au1.ID, au2.ID}, "author_id")
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || !orm.Equal(got[au1.ID], a4) || !orm.Equal(got[au2.ID], a5) {
			t.Fatalf("unexpected result: %#v", got)
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_distinct_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().CanDistinctOnFields() {
			t.Skip("backend does not support DISTINCT ON fields")
		}
		got, err := ArticleObjects(tc.DB()).OrderBy("headline").Distinct("headline").InBulk(tc.Ctx(), []any{a1.Headline, a5.Headline}, "headline")
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || !orm.Equal(got[a1.Headline], a1) || !orm.Equal(got[a5.Headline], a5) {
			t.Fatalf("unexpected result: %#v", got)
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_multiple_distinct_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().CanDistinctOnFields() {
			t.Skip("backend does not support DISTINCT ON fields")
		}
		_, err := ArticleObjects(tc.DB()).OrderBy("headline", "pub_date").Distinct("headline", "pub_date").InBulk(tc.Ctx(), nil, "pub_date")
		assertErrContains(t, err, "in_bulk()'s field_name must be a unique field but \"pub_date\" isn't.")
	})

	suite.RunTestCase("LookupTests/test_in_bulk_non_unique_meta_constaint", func(t *testing.T, tc *ormtest.TestCase) {
		isoMeta := &orm.ModelMeta{
			AppLabel:   "lookup",
			ModelName:  "isolatedmodel",
			ObjectName: "IsolatedModel",
			DBTable:    "lookup_isolatedmodel",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				orm.NewCharField("ean", orm.WithMaxLength(100)),
				orm.NewCharField("brand", orm.WithMaxLength(100)),
				orm.NewCharField("name", orm.WithMaxLength(80)),
			},
			Constraints: []orm.ConstraintDef{
				orm.UniqueConstraint("partial_ean_unique", []string{"ean"}, orm.WithCondition(orm.Q(orm.KV{"is_active": true}))),
				orm.UniqueConstraint("together_brand_name_unique", []string{"brand", "name"}),
			},
		}
		isoReg := orm.NewRegistry()
		ormtest.AssertNoError(t, isoReg.Register(isoMeta))
		ormtest.AssertNoError(t, isoReg.Finalize())
		for _, fn := range []string{"brand", "ean"} {
			_, err := orm.NewManager[*orm.DynamicModel](tc.DB(), isoMeta).GetQuerySet().InBulk(tc.Ctx(), nil, fn)
			assertErrContains(t, err, fmt.Sprintf("in_bulk()'s field_name must be a unique field but %q isn't.", fn))
		}
	})

	suite.RunTestCase("LookupTests/test_in_bulk_sliced_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).Slice(0, 5).InBulk(tc.Ctx(), []any{a1.ID, a2.ID})
		assertErrContains(t, err, "Cannot use 'limit' or 'offset' with in_bulk().")
	})

	suite.RunTestCase("LookupTests/test_in_bulk_not_model_iterable", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).ValuesQuery().InBulk(tc.Ctx(), nil)
		assertErrContains(t, err, "in_bulk() cannot be used with values() or values_list().")
		_, err = ArticleObjects(tc.DB()).ValuesListQuery().InBulk(tc.Ctx(), nil)
		assertErrContains(t, err, "in_bulk() cannot be used with values() or values_list().")
	})

	suite.RunTestCase("LookupTests/test_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		rows, err := ArticleObjects(db).Values(ctx, "headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"headline": "Article 5"},
			{"headline": "Article 6"},
			{"headline": "Article 4"},
			{"headline": "Article 2"},
			{"headline": "Article 3"},
			{"headline": "Article 7"},
			{"headline": "Article 1"},
		})

		rows, err = ArticleObjects(db).Filter(orm.KV{"pub_date__exact": dtDay(2005, 7, 27)}).Values(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"id": a2.ID}, {"id": a3.ID}, {"id": a7.ID},
		})

		rows, err = ArticleObjects(db).Values(ctx, "id", "headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"id": a5.ID, "headline": "Article 5"},
			{"id": a6.ID, "headline": "Article 6"},
			{"id": a4.ID, "headline": "Article 4"},
			{"id": a2.ID, "headline": "Article 2"},
			{"id": a3.ID, "headline": "Article 3"},
			{"id": a7.ID, "headline": "Article 7"},
			{"id": a1.ID, "headline": "Article 1"},
		})

		rows, err = ArticleObjects(db).Extra(map[string]string{"id_plus_one": "id + 1"}).Values(ctx, "id", "id_plus_one")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"id": a5.ID, "id_plus_one": a5.ID + 1},
			{"id": a6.ID, "id_plus_one": a6.ID + 1},
			{"id": a4.ID, "id_plus_one": a4.ID + 1},
			{"id": a2.ID, "id_plus_one": a2.ID + 1},
			{"id": a3.ID, "id_plus_one": a3.ID + 1},
			{"id": a7.ID, "id_plus_one": a7.ID + 1},
			{"id": a1.ID, "id_plus_one": a1.ID + 1},
		})

		data := map[string]string{
			"id_plus_one":   "id+1",
			"id_plus_two":   "id+2",
			"id_plus_three": "id+3",
			"id_plus_four":  "id+4",
			"id_plus_five":  "id+5",
			"id_plus_six":   "id+6",
			"id_plus_seven": "id+7",
			"id_plus_eight": "id+8",
		}
		dataKeys := make([]string, 0, len(data))
		for k := range data {
			dataKeys = append(dataKeys, k)
		}
		rows, err = ArticleObjects(db).Filter(orm.KV{"id": a1.ID}).Extra(data).Values(ctx, dataKeys...)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{
				"id_plus_one":   a1.ID + 1,
				"id_plus_two":   a1.ID + 2,
				"id_plus_three": a1.ID + 3,
				"id_plus_four":  a1.ID + 4,
				"id_plus_five":  a1.ID + 5,
				"id_plus_six":   a1.ID + 6,
				"id_plus_seven": a1.ID + 7,
				"id_plus_eight": a1.ID + 8,
			},
		})

		rows, err = ArticleObjects(db).Values(ctx, "headline", "author__name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"headline": a5.Headline, "author__name": au2.Name},
			{"headline": a6.Headline, "author__name": au2.Name},
			{"headline": a4.Headline, "author__name": au1.Name},
			{"headline": a2.Headline, "author__name": au1.Name},
			{"headline": a3.Headline, "author__name": au1.Name},
			{"headline": a7.Headline, "author__name": au2.Name},
			{"headline": a1.Headline, "author__name": au1.Name},
		})

		rows, err = AuthorObjects(db).OrderBy("name", "article__headline").Values(ctx, "name", "article__headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"name": au1.Name, "article__headline": a1.Headline},
			{"name": au1.Name, "article__headline": a2.Headline},
			{"name": au1.Name, "article__headline": a3.Headline},
			{"name": au1.Name, "article__headline": a4.Headline},
			{"name": au2.Name, "article__headline": a5.Headline},
			{"name": au2.Name, "article__headline": a6.Headline},
			{"name": au2.Name, "article__headline": a7.Headline},
		})

		rows, err = AuthorObjects(db).OrderBy("name", "article__headline", "article__tag__name").Values(ctx, "name", "article__headline", "article__tag__name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"name": au1.Name, "article__headline": a1.Headline, "article__tag__name": t1.Name},
			{"name": au1.Name, "article__headline": a2.Headline, "article__tag__name": t1.Name},
			{"name": au1.Name, "article__headline": a3.Headline, "article__tag__name": t1.Name},
			{"name": au1.Name, "article__headline": a3.Headline, "article__tag__name": t2.Name},
			{"name": au1.Name, "article__headline": a4.Headline, "article__tag__name": t2.Name},
			{"name": au2.Name, "article__headline": a5.Headline, "article__tag__name": t2.Name},
			{"name": au2.Name, "article__headline": a5.Headline, "article__tag__name": t3.Name},
			{"name": au2.Name, "article__headline": a6.Headline, "article__tag__name": t3.Name},
			{"name": au2.Name, "article__headline": a7.Headline, "article__tag__name": t3.Name},
		})

		_, err = ArticleObjects(db).Extra(map[string]string{"id_plus_one": "id + 1"}).Values(ctx, "id", "id_plus_two")
		assertErrContains(t, err, "Cannot resolve keyword 'id_plus_two' into field. Choices are: author, author_id, headline, id, id_plus_one, pub_date, slug, tag")

		rows, err = ArticleObjects(db).Filter(orm.KV{"id": a5.ID}).Values(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{
				"id":        a5.ID,
				"author_id": au2.ID,
				"headline":  "Article 5",
				"pub_date":  dt(2005, 8, 1, 9, 0, 0),
				"slug":      "a5",
			},
		})
	})

	suite.RunTestCase("LookupTests/test_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		rows, err := ArticleObjects(db).ValuesList(ctx, "headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{"Article 5"}, {"Article 6"}, {"Article 4"}, {"Article 2"}, {"Article 3"}, {"Article 7"}, {"Article 1"},
		})

		rows, err = ArticleObjects(db).OrderBy("id").ValuesList(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{a1.ID}, {a2.ID}, {a3.ID}, {a4.ID}, {a5.ID}, {a6.ID}, {a7.ID},
		})

		flat, err := ArticleObjects(db).OrderBy("id").ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, flat, []any{a1.ID, a2.ID, a3.ID, a4.ID, a5.ID, a6.ID, a7.ID})

		rows, err = ArticleObjects(db).Extra(map[string]string{"id_plus_one": "id+1"}).OrderBy("id").ValuesList(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{a1.ID}, {a2.ID}, {a3.ID}, {a4.ID}, {a5.ID}, {a6.ID}, {a7.ID},
		})

		rows, err = ArticleObjects(db).Extra(map[string]string{"id_plus_one": "id+1"}).OrderBy("id").ValuesList(ctx, "id_plus_one", "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{a1.ID + 1, a1.ID}, {a2.ID + 1, a2.ID}, {a3.ID + 1, a3.ID}, {a4.ID + 1, a4.ID},
			{a5.ID + 1, a5.ID}, {a6.ID + 1, a6.ID}, {a7.ID + 1, a7.ID},
		})

		rows, err = ArticleObjects(db).Extra(map[string]string{"id_plus_one": "id+1"}).OrderBy("id").ValuesList(ctx, "id", "id_plus_one")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{a1.ID, a1.ID + 1}, {a2.ID, a2.ID + 1}, {a3.ID, a3.ID + 1}, {a4.ID, a4.ID + 1},
			{a5.ID, a5.ID + 1}, {a6.ID, a6.ID + 1}, {a7.ID, a7.ID + 1},
		})

		args := []string{"name", "article__headline", "article__tag__name"}
		rows, err = AuthorObjects(db).OrderBy("name", "article__headline", "article__tag__name").ValuesList(ctx, args...)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{au1.Name, a1.Headline, t1.Name},
			{au1.Name, a2.Headline, t1.Name},
			{au1.Name, a3.Headline, t1.Name},
			{au1.Name, a3.Headline, t2.Name},
			{au1.Name, a4.Headline, t2.Name},
			{au2.Name, a5.Headline, t2.Name},
			{au2.Name, a5.Headline, t3.Name},
			{au2.Name, a6.Headline, t3.Name},
			{au2.Name, a7.Headline, t3.Name},
		})

		_, err = ArticleObjects(db).ValuesListQuery("id", "headline").Flat(ctx)
		if err == nil {
			t.Fatal("expected error when calling Flat() with multiple fields")
		}
	})

	suite.RunTestCase("LookupTests/test_get_next_previous_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		checkRepr := func(fn func() (*Article, error), want string) {
			t.Helper()
			got, err := fn()
			ormtest.AssertNoError(t, err)
			if repr := fmt.Sprintf("<Article: %s>", got.String()); repr != want {
				t.Fatalf("got %q, want %q", repr, want)
			}
		}

		checkRepr(func() (*Article, error) { return a1.GetNextByPubDate(ctx, db) }, "<Article: Article 2>")
		checkRepr(func() (*Article, error) { return a2.GetNextByPubDate(ctx, db) }, "<Article: Article 3>")
		checkRepr(func() (*Article, error) { return a2.GetNextByPubDate(ctx, db, orm.KV{"headline__endswith": "6"}) }, "<Article: Article 6>")
		checkRepr(func() (*Article, error) { return a3.GetNextByPubDate(ctx, db) }, "<Article: Article 7>")
		checkRepr(func() (*Article, error) { return a4.GetNextByPubDate(ctx, db) }, "<Article: Article 6>")

		_, err := a5.GetNextByPubDate(ctx, db)
		ormtest.AssertDoesNotExist(t, err)

		checkRepr(func() (*Article, error) { return a6.GetNextByPubDate(ctx, db) }, "<Article: Article 5>")
		checkRepr(func() (*Article, error) { return a7.GetNextByPubDate(ctx, db) }, "<Article: Article 4>")

		checkRepr(func() (*Article, error) { return a7.GetPreviousByPubDate(ctx, db) }, "<Article: Article 3>")
		checkRepr(func() (*Article, error) { return a6.GetPreviousByPubDate(ctx, db) }, "<Article: Article 4>")
		checkRepr(func() (*Article, error) { return a5.GetPreviousByPubDate(ctx, db) }, "<Article: Article 6>")
		checkRepr(func() (*Article, error) { return a4.GetPreviousByPubDate(ctx, db) }, "<Article: Article 7>")
		checkRepr(func() (*Article, error) { return a3.GetPreviousByPubDate(ctx, db) }, "<Article: Article 2>")
		checkRepr(func() (*Article, error) { return a2.GetPreviousByPubDate(ctx, db) }, "<Article: Article 1>")
	})

	suite.RunTestCase("LookupTests/test_escaping", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a8, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article_ with underscore", "pub_date": dtDay(2005, 11, 20)})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Article"}), []any{a8, a5, a6, a4, a2, a3, a7, a1})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Article_"}), []any{a8})

		a9, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article% with percent sign", "pub_date": dtDay(2005, 11, 21)})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Article"}), []any{a9, a8, a5, a6, a4, a2, a3, a7, a1})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Article%"}), []any{a9})

		a10, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article with \\ backslash", "pub_date": dtDay(2005, 11, 22)})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__contains": "\\"}), []any{a10})
	})

	suite.RunTestCase("LookupTests/test_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a8, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article_ with underscore", "pub_date": dtDay(2005, 11, 20)})
		ormtest.AssertNoError(t, err)
		a9, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article% with percent sign", "pub_date": dtDay(2005, 11, 21)})
		ormtest.AssertNoError(t, err)
		a10, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article with \\ backslash", "pub_date": dtDay(2005, 11, 22)})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"headline__contains": "Article"}).Exclude(orm.KV{"headline__contains": "with"}),
			[]any{a5, a6, a4, a2, a3, a7, a1},
		)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			ArticleObjects(db).Exclude(orm.KV{"headline__startswith": "Article_"}),
			[]any{a10, a9, a5, a6, a4, a2, a3, a7, a1},
		)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			ArticleObjects(db).Exclude(orm.KV{"headline": "Article 7"}),
			[]any{a10, a9, a8, a5, a6, a4, a2, a3, a1},
		)
	})

	suite.RunTestCase("LookupTests/test_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).None(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).None().Filter(orm.KV{"headline__startswith": "Article"}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Article"}).None(), []any{})
		c, err := ArticleObjects(db).None().Count(ctx)
		ormtest.AssertNoError(t, err)
		if c != 0 {
			t.Fatalf("none().count() = %d, want 0", c)
		}
		u, err := ArticleObjects(db).None().Update(ctx, orm.KV{"headline": "This should not take effect"})
		ormtest.AssertNoError(t, err)
		if u != 0 {
			t.Fatalf("none().update() = %d, want 0", u)
		}
		var iterItems []*Article
		for item, err := range ArticleObjects(db).None().Iterator(ctx) {
			ormtest.AssertNoError(t, err)
			iterItems = append(iterItems, item)
		}
		if len(iterItems) != 0 {
			t.Fatalf("expected 0 iterated items from None(), got %d", len(iterItems))
		}
	})

	suite.RunTestCase("LookupTests/test_in", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			ArticleObjects(tc.DB()).Exclude(orm.KV{"id__in": []any{}}),
			[]any{a5, a6, a4, a2, a3, a7, a1},
		)
	})

	suite.RunTestCase("LookupTests/test_in_empty_list", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			ArticleObjects(tc.DB()).Filter(orm.KV{"id__in": []any{}}),
			[]any{},
		)
	})

	suite.RunTestCase("LookupTests/test_range_lookup_requires_exactly_two_values", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).Filter(orm.KV{"headline__range": []string{"a", "b", "c"}}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error for 3-element range")
		}
	})

	suite.RunTestCase("LookupTests/test_in_different_database", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).Filter(orm.KV{"id__in": ArticleObjects(tc.DB()).Using("other").All()}).Fetch(tc.Ctx())
		assertErrContains(t, err, "Subqueries aren't allowed across different databases. Force the inner query to be evaluated using `list(inner_query)`.")
	})

	suite.RunTestCase("LookupTests/test_in_keeps_value_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := ArticleObjects(tc.DB()).Filter(orm.KV{"slug__in": []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7"}}).ValuesQuery("pk")
		sqlStr, args, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		phs := make([]string, 7)
		for i := range phs {
			phs[i] = tc.DB().Operations().Placeholder(i + 1)
		}
		wantIN := " IN (" + strings.Join(phs, ", ") + ")"
		if !strings.Contains(sqlStr, wantIN) {
			t.Fatalf("expected %s, got %s", wantIN, sqlStr)
		}
		ormtest.AssertValuesEqual(t, args, []any{"a1", "a2", "a3", "a4", "a5", "a6", "a7"})
	})

	suite.RunTestCase("LookupTests/test_in_ignore_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertQuerySetEqual(
				t, ctx,
				ArticleObjects(db).Filter(orm.KV{"id__in": []any{nil, a1.ID}}),
				[]any{a1},
			)
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		wantIN := "IN (" + db.Operations().Placeholder(1) + ")"
		if !strings.Contains(queries[0].SQL, wantIN) || !reflect.DeepEqual(queries[0].Args, []any{a1.ID}) {
			t.Fatalf("expected %s with [%d], got SQL=%q args=%v", wantIN, a1.ID, queries[0].SQL, queries[0].Args)
		}
	})

	suite.RunTestCase("LookupTests/test_in_ignore_solo_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertNumQueries(t, db, 0, func() {
			ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"id__in": []any{nil}}), []any{})
		})
	})

	suite.RunTestCase("LookupTests/test_in_ignore_none_with_unhashable_items", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertQuerySetEqual(
				t, ctx,
				ArticleObjects(db).Filter(orm.KV{"id__in": []any{nil, int64(unhashableInt(a1.ID))}}),
				[]any{a1},
			)
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		wantIN := "IN (" + db.Operations().Placeholder(1) + ")"
		if !strings.Contains(queries[0].SQL, wantIN) || !reflect.DeepEqual(queries[0].Args, []any{a1.ID}) {
			t.Fatalf("expected %s with [%d], got SQL=%q args=%v", wantIN, a1.ID, queries[0].SQL, queries[0].Args)
		}
	})

	suite.RunTestCase("LookupTests/test_in_select_mismatch", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).Filter(orm.KV{"id__in": ArticleObjects(tc.DB()).ValuesQuery("id", "headline")}).Fetch(tc.Ctx())
		assertErrContains(t, err, "The QuerySet value for the 'in' lookup must have 1 selected fields (received 2)")
	})

	suite.RunTestCase("LookupTests/test_error_messages", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ArticleObjects(tc.DB()).Filter(orm.KV{"pub_date_year": "2005"}).Count(tc.Ctx())
		assertErrContains(t, err, "Cannot resolve keyword 'pub_date_year' into field. Choices are: author, author_id, headline, id, pub_date, slug, tag")
	})

	suite.RunTestCase("LookupTests/test_unsupported_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		cases := []struct {
			filter orm.KV
			msg    string
		}{
			{orm.KV{"headline__starts": "Article"}, "Unsupported lookup 'starts' for CharField or join on the field not permitted, perhaps you meant startswith or istartswith?"},
			{orm.KV{"pub_date__is_null": true}, "Unsupported lookup 'is_null' for DateTimeField or join on the field not permitted, perhaps you meant isnull?"},
			{orm.KV{"pub_date__gobbledygook": "blahblah"}, "Unsupported lookup 'gobbledygook' for DateTimeField or join on the field not permitted."},
			{orm.KV{"pub_date__gt__foo": "blahblah"}, "Unsupported lookup 'gt__foo' for DateTimeField or join on the field not permitted, perhaps you meant gt or gte?"},
			{orm.KV{"pub_date__gt__": "blahblah"}, "Unsupported lookup 'gt__' for DateTimeField or join on the field not permitted, perhaps you meant gt or gte?"},
			{orm.KV{"pub_date__gt__lt": "blahblah"}, "Unsupported lookup 'gt__lt' for DateTimeField or join on the field not permitted, perhaps you meant gt or gte?"},
			{orm.KV{"pub_date__gt__lt__foo": "blahblah"}, "Unsupported lookup 'gt__lt__foo' for DateTimeField or join on the field not permitted, perhaps you meant gt or gte?"},
		}
		for _, c := range cases {
			_, err := ArticleObjects(db).Filter(c.filter).Fetch(ctx)
			assertErrContains(t, err, c.msg)
		}
	})

	suite.RunTestCase("LookupTests/test_unsupported_lookups_custom_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		slugField, err := ArticleMeta.GetField("slug")
		ormtest.AssertNoError(t, err)
		sf := slugField.(*orm.SlugField)
		sf.RegisterTransform("length", func(lhs orm.Expression) *orm.Transform {
			return orm.NewTransform("length", lhs)
		})
		defer sf.UnregisterTransform("length")

		_, err = ArticleObjects(tc.DB()).Filter(orm.KV{"slug__lengtp": 20}).Fetch(tc.Ctx())
		assertErrContains(t, err, "Unsupported lookup 'lengtp' for SlugField or join on the field not permitted, perhaps you meant length?")
	})

	suite.RunTestCase("LookupTests/test_relation_nested_lookup_error", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Filter(orm.KV{"author__editor__name": "James"}).Fetch(ctx)
		assertErrContains(t, err, "Unsupported lookup 'editor__name' for ForeignKey or join on the field not permitted.")
		_, err = TagObjects(db).Filter(orm.KV{"articles__foo": "bar"}).Fetch(ctx)
		assertErrContains(t, err, "Unsupported lookup 'foo' for ForeignKey or join on the field not permitted.")
	})

	suite.RunTestCase("LookupTests/test_unsupported_lookup_reverse_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := AuthorObjects(tc.DB()).Filter(orm.KV{"article__title": "Article 1"}).Fetch(tc.Ctx())
		assertErrContains(t, err, "Unsupported lookup 'title' for ManyToOneRel or join on the field not permitted.")
	})

	suite.RunTestCase("LookupTests/test_unsupported_lookup_reverse_foreign_key_custom_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		fkField, err := ArticleMeta.GetField("author")
		ormtest.AssertNoError(t, err)
		fk := fkField.(*orm.ForeignKey)
		fk.RegisterTransform("abspk", func(lhs orm.Expression) *orm.Transform {
			return &orm.Transform{
				BaseExpression: orm.BaseExpression{OutputField: orm.NewIntegerField("")},
				LookupName:     "abspk",
				Lhs:            lhs,
				Template:       "ABS(%(expressions)s)",
			}
		})
		defer fk.UnregisterTransform("abspk")

		_, err = AuthorObjects(tc.DB()).Filter(orm.KV{"article__abspl": 2}).Fetch(tc.Ctx())
		assertErrContains(t, err, "Unsupported lookup 'abspl' for ManyToOneRel or join on the field not permitted, perhaps you meant abspk?")
	})

	suite.RunTestCase("LookupTests/test_filter_by_reverse_related_field_transform", func(t *testing.T, tc *ormtest.TestCase) {
		fkField, err := ArticleMeta.GetField("author")
		ormtest.AssertNoError(t, err)
		fk := fkField.(*orm.ForeignKey)
		fk.RegisterTransform("abs", func(lhs orm.Expression) *orm.Transform {
			return &orm.Transform{
				BaseExpression: orm.BaseExpression{OutputField: orm.NewIntegerField("")},
				LookupName:     "abs",
				Lhs:            lhs,
				Template:       "ABS(%(expressions)s)",
			}
		})
		defer fk.UnregisterTransform("abs")

		ormtest.AssertQuerySetEqual(t, tc.Ctx(), AuthorObjects(tc.DB()).Filter(orm.KV{"article__abs": a1.PK()}), []any{au1})
	})

	suite.RunTestCase("LookupTests/test_regex", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, _, err := ArticleObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		now := time.Now().UTC()
		_, err = ArticleObjects(db).BulkCreate(ctx, []*Article{
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "f"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "fo"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foo"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "fooo"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "hey-Foo"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "bar"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "AbBa"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "baz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "baxZ"; return a }(),
		})
		ormtest.AssertNoError(t, err)

		checkRegex := func(lookup string, pattern string, headlines []string) {
			t.Helper()
			got, err := ArticleObjects(db).Filter(orm.KV{"headline__" + lookup: pattern}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			want, err := ArticleObjects(db).Filter(orm.KV{"headline__in": headlines}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, got, want, false)
		}

		checkRegex("regex", `fo*`, []string{"f", "fo", "foo", "fooo"})
		checkRegex("iregex", `fo*`, []string{"f", "fo", "foo", "fooo", "hey-Foo"})
		checkRegex("regex", `fo+`, []string{"fo", "foo", "fooo"})
		checkRegex("regex", `fooo?`, []string{"foo", "fooo"})
		checkRegex("regex", `^b`, []string{"bar", "baxZ", "baz"})
		checkRegex("iregex", `^a`, []string{"AbBa"})
		checkRegex("regex", `z$`, []string{"baz"})
		checkRegex("iregex", `z$`, []string{"baxZ", "baz"})
		checkRegex("regex", `ba[rz]`, []string{"bar", "baz"})
		checkRegex("regex", `ba.[RxZ]`, []string{"baxZ"})
		checkRegex("iregex", `ba[RxZ]`, []string{"bar", "baxZ", "baz"})

		_, err = ArticleObjects(db).BulkCreate(ctx, []*Article{
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foobar"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foobaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "ooF"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foobarbaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "zoocarfaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "barfoobaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "bazbaRFOO"; return a }(),
		})
		ormtest.AssertNoError(t, err)

		checkRegex("regex", `oo(f|b)`, []string{"barfoobaz", "foobar", "foobarbaz", "foobaz"})
		checkRegex("iregex", `oo(f|b)`, []string{"barfoobaz", "foobar", "foobarbaz", "foobaz", "ooF"})
		checkRegex("regex", `^foo(f|b)`, []string{"foobar", "foobarbaz", "foobaz"})
		checkRegex("regex", `b.*az`, []string{"barfoobaz", "baz", "bazbaRFOO", "foobarbaz", "foobaz"})
		checkRegex("iregex", `b.*ar`, []string{"bar", "barfoobaz", "bazbaRFOO", "foobar", "foobarbaz"})
	})

	suite.RunTestCase("LookupTests/test_regex_backreferencing", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsRegexBackreferencing() {
			t.Skip("backend does not support regex backreferencing")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		now := time.Now().UTC()
		_, err := ArticleObjects(db).BulkCreate(ctx, []*Article{
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foobar"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foobaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "ooF"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "foobarbaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "zoocarfaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "barfoobaz"; return a }(),
			func() *Article { a := NewArticle(); a.PubDate = now; a.Headline = "bazbaRFOO"; return a }(),
		})
		ormtest.AssertNoError(t, err)
		got, err := ArticleObjects(db).Filter(orm.KV{"headline__regex": `b(.).*b\1`}).ValuesListFlat(ctx, "headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{"barfoobaz", "bazbaRFOO", "foobarbaz"})
	})

	suite.RunTestCase("LookupTests/test_regex_null", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := SeasonObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"year": 2012, "gt": nil})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), SeasonObjects(tc.DB()).Filter(orm.KV{"gt__regex": `^$`}), []any{})
	})

	suite.RunTestCase("LookupTests/test_textfield_exact_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"bio": nil}), []any{au2})
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		bioField, err := AuthorMeta.GetField("bio")
		ormtest.AssertNoError(t, err)
		bioCol := db.Operations().QuoteName(bioField.Column())
		if !strings.Contains(queries[0].SQL, fmt.Sprintf("%s IS NULL", bioCol)) {
			t.Fatalf("expected %s IS NULL in SQL, got %q", bioCol, queries[0].SQL)
		}
	})

	suite.RunTestCase("LookupTests/test_regex_non_string", func(t *testing.T, tc *ormtest.TestCase) {
		s, err := SeasonObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"year": 2013, "gt": 444})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), SeasonObjects(tc.DB()).Filter(orm.KV{"gt__regex": `^444$`}), []any{s})
	})

	suite.RunTestCase("LookupTests/test_regex_non_ascii", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := PlayerObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "\u2660"})
		ormtest.AssertNoError(t, err)
		_, err = PlayerObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"name__regex": "\u2660"})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("LookupTests/test_nonfield_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Filter(orm.KV{"headline__blahblah": 99}).Fetch(ctx)
		assertErrContains(t, err, "Unsupported lookup 'blahblah' for CharField or join on the field not permitted.")
		_, err = ArticleObjects(db).Filter(orm.KV{"headline__blahblah__exact": 99}).Fetch(ctx)
		assertErrContains(t, err, "Unsupported lookup 'blahblah__exact' for CharField or join on the field not permitted.")
		_, err = ArticleObjects(db).Filter(orm.KV{"blahblah": 99}).Fetch(ctx)
		assertErrContains(t, err, "Cannot resolve keyword 'blahblah' into field. Choices are: author, author_id, headline, id, pub_date, slug, tag")
	})

	suite.RunTestCase("LookupTests/test_lookup_collision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		s2009, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2009, "gt": 111})
		ormtest.AssertNoError(t, err)
		s2009Games, err := s2009.Games(db)
		ormtest.AssertNoError(t, err)
		_, err = s2009Games.Create(ctx, orm.KV{"home": "Houston Astros", "away": "St. Louis Cardinals"})
		ormtest.AssertNoError(t, err)

		s2010, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2010, "gt": 222})
		ormtest.AssertNoError(t, err)
		s2010Games, err := s2010.Games(db)
		ormtest.AssertNoError(t, err)
		for _, away := range []string{"Chicago Cubs", "Milwaukee Brewers", "St. Louis Cardinals"} {
			_, err = s2010Games.Create(ctx, orm.KV{"home": "Houston Astros", "away": away})
			ormtest.AssertNoError(t, err)
		}

		s2011, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2011, "gt": 333})
		ormtest.AssertNoError(t, err)
		s2011Games, err := s2011.Games(db)
		ormtest.AssertNoError(t, err)
		for _, away := range []string{"St. Louis Cardinals", "Milwaukee Brewers"} {
			_, err = s2011Games.Create(ctx, orm.KV{"home": "Houston Astros", "away": away})
			ormtest.AssertNoError(t, err)
		}

		g2009_2010, err := GameObjects(db).Filter(orm.KV{"season__year__in": []int{2009, 2010}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		g2009, err := GameObjects(db).Filter(orm.KV{"season__year": 2009}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		g2011, err := GameObjects(db).Filter(orm.KV{"season__year__in": []int{2011}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)

		addGames := func(name string, games []*Game) {
			p, err := PlayerObjects(db).Create(ctx, orm.KV{"name": name})
			ormtest.AssertNoError(t, err)
			pm, err := p.Games(db)
			ormtest.AssertNoError(t, err)
			items := make([]any, len(games))
			for i, g := range games {
				items[i] = g
			}
			ormtest.AssertNoError(t, pm.Set(ctx, items))
		}
		addGames("Hunter Pence", g2009_2010)
		addGames("Ivan Rodriquez", g2009)
		addGames("Pedro Feliz", g2011)
		addGames("Johnson", g2011)

		checkGameCount := func(filter orm.KV, want int64) {
			t.Helper()
			c, err := GameObjects(db).Filter(filter).Count(ctx)
			ormtest.AssertNoError(t, err)
			if c != want {
				t.Fatalf("Game filter %v count = %d, want %d", filter, c, want)
			}
		}
		checkPlayerCount := func(filter orm.KV, want int64) {
			t.Helper()
			c, err := PlayerObjects(db).Filter(filter).Distinct().Count(ctx)
			ormtest.AssertNoError(t, err)
			if c != want {
				t.Fatalf("Player filter %v count = %d, want %d", filter, c, want)
			}
		}

		checkGameCount(orm.KV{"season__year": 2010}, 3)
		checkGameCount(orm.KV{"season__year__exact": 2010}, 3)
		checkGameCount(orm.KV{"season__gt": 222}, 3)
		checkGameCount(orm.KV{"season__gt__exact": 222}, 3)

		checkGameCount(orm.KV{"season__year": 2011}, 2)
		checkGameCount(orm.KV{"season__year__exact": 2011}, 2)
		checkGameCount(orm.KV{"season__gt": 333}, 2)
		checkGameCount(orm.KV{"season__gt__exact": 333}, 2)
		checkGameCount(orm.KV{"season__year__gt": 2010}, 2)
		checkGameCount(orm.KV{"season__gt__gt": 222}, 2)

		checkGameCount(orm.KV{"season__year__in": []int{2010, 2011}}, 5)
		checkGameCount(orm.KV{"season__year__gt": 2009}, 5)
		checkGameCount(orm.KV{"season__gt__in": []int{222, 333}}, 5)
		checkGameCount(orm.KV{"season__gt__gt": 111}, 5)

		checkPlayerCount(orm.KV{"games__season__year": 2009}, 2)
		checkPlayerCount(orm.KV{"games__season__year__exact": 2009}, 2)
		checkPlayerCount(orm.KV{"games__season__gt": 111}, 2)
		checkPlayerCount(orm.KV{"games__season__gt__exact": 111}, 2)

		checkPlayerCount(orm.KV{"games__season__year": 2010}, 1)
		checkPlayerCount(orm.KV{"games__season__year__exact": 2010}, 1)
		checkPlayerCount(orm.KV{"games__season__gt": 222}, 1)
		checkPlayerCount(orm.KV{"games__season__gt__exact": 222}, 1)

		checkPlayerCount(orm.KV{"games__season__year": 2011}, 2)
		checkPlayerCount(orm.KV{"games__season__year__exact": 2011}, 2)
		checkPlayerCount(orm.KV{"games__season__gt": 333}, 2)
		checkPlayerCount(orm.KV{"games__season__year__gt": 2010}, 2)
		checkPlayerCount(orm.KV{"games__season__gt__gt": 222}, 2)
	})

	suite.RunTestCase("LookupTests/test_chain_date_time_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__month__gt": 7}), []any{a5, a6}, false)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__day__gte": 27}), []any{a2, a3, a4, a7}, false)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__hour__lt": 8}), []any{a1, a2, a3, a4, a7}, false)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pub_date__minute__lte": 0}), []any{a1, a2, a3, a4, a5, a6, a7}, false)
	})

	suite.RunTestCase("LookupTests/test_exact_none_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 1, "nulled_text_field": "not null"})
		ormtest.AssertNoError(t, err)
		for _, kv := range []orm.KV{
			{"nulled_text_field__isnull": true},
		} {
			ex, err := SeasonObjects(db).Filter(kv).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if ex {
				t.Fatalf("expected false for %v", kv)
			}
		}
		for _, kv := range []orm.KV{
			{"nulled_text_field__nulled__isnull": true},
			{"nulled_text_field__nulled__exact": nil},
			{"nulled_text_field__nulled": nil},
		} {
			ex, err := SeasonObjects(db).Filter(kv).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if !ex {
				t.Fatalf("expected true for %v", kv)
			}
		}
	})

	suite.RunTestCase("LookupTests/test_exact_sliced_queryset_limit_one", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			ArticleObjects(tc.DB()).Filter(orm.KV{"author": AuthorObjects(tc.DB()).All().Slice(0, 1)}),
			[]any{a1, a2, a3, a4},
			false,
		)
	})

	suite.RunTestCase("LookupTests/test_exact_sliced_queryset_limit_one_offset", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			ArticleObjects(tc.DB()).Filter(orm.KV{"author": AuthorObjects(tc.DB()).All().Slice(1, 2)}),
			[]any{a5, a6, a7},
			false,
		)
	})

	suite.RunTestCase("LookupTests/test_exact_sliced_queryset_not_limited_to_one", func(t *testing.T, tc *ormtest.TestCase) {
		msg := "The QuerySet value for an exact lookup must be limited to one result using slicing."
		_, err := ArticleObjects(tc.DB()).Filter(orm.KV{"author": AuthorObjects(tc.DB()).All().Slice(0, 2)}).Fetch(tc.Ctx())
		assertErrContains(t, err, msg)
		_, err = ArticleObjects(tc.DB()).Filter(orm.KV{"author": AuthorObjects(tc.DB()).All().Offset(1)}).Fetch(tc.Ctx())
		assertErrContains(t, err, msg)
	})

	suite.RunTestCase("LookupTests/test_exact_booleanfield", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL-specific workaround.")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		product, err := ProductObjects(db).Create(ctx, orm.KV{"name": "Paper", "qty_target": 5000})
		ormtest.AssertNoError(t, err)
		_, err = StockObjects(db).Create(ctx, orm.KV{"product": product, "short": false, "qty_available": 5100})
		ormtest.AssertNoError(t, err)
		stock1, err := StockObjects(db).Create(ctx, orm.KV{"product": product, "short": true, "qty_available": 180})
		ormtest.AssertNoError(t, err)
		qs := StockObjects(db).Filter(orm.KV{"short": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{stock1})
	})

	suite.RunTestCase("LookupTests/test_exact_booleanfield_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL-specific workaround.")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"case": orm.NewCase(
				[]*orm.When{orm.NewWhen(orm.KV{"alias": "a1"}, true)},
				false,
				orm.NewBooleanField(""),
			),
		}).Filter(orm.KV{"case": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{au1})

		qs2 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"wrapped": orm.NewExpressionWrapper(orm.Q(orm.KV{"alias": "a1"}), orm.NewBooleanField("")),
		}).Filter(orm.KV{"wrapped": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs2, []any{au1})

		qs3 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"exists": orm.NewExists(AuthorObjects(db).Filter(orm.KV{"alias": "a1", "pk": orm.OuterRef("pk")}).RawQuery()),
		}).Filter(orm.KV{"exists": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs3, []any{au1})
	})

	suite.RunTestCase("LookupTests/test_custom_field_none_rhs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		season, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2012, "nulled_text_field": nil})
		ormtest.AssertNoError(t, err)
		ex1, err := SeasonObjects(db).Filter(orm.KV{"pk": season.PK(), "nulled_text_field__isnull": true}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex1 {
			t.Fatal("expected nulled_text_field__isnull=true to match")
		}
		ex2, err := SeasonObjects(db).Filter(orm.KV{"pk": season.PK(), "nulled_text_field": ""}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex2 {
			t.Fatal("expected nulled_text_field='' to match IS NULL")
		}
	})

	suite.RunTestCase("LookupTests/test_pattern_lookups_with_substr", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "Johx"})
		ormtest.AssertNoError(t, err)
		b, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda Simpson", "alias": "sonx"})
		ormtest.AssertNoError(t, err)

		tests := []struct {
			lookup string
			result []any
		}{
			{"startswith", []any{a}},
			{"istartswith", []any{a}},
			{"contains", []any{a, b}},
			{"icontains", []any{a, b}},
			{"endswith", []any{b}},
			{"iendswith", []any{b}},
		}
		for _, tcCase := range tests {
			qs := AuthorObjects(db).Filter(orm.KV{"name__" + tcCase.lookup: orm.Substr("alias", 1, 3)})
			ormtest.AssertQuerySetEqual(t, ctx, qs, tcCase.result, false)
		}
	})

	suite.RunTestCase("LookupTests/test_custom_lookup_none_rhs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		season, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2012, "nulled_text_field": nil})
		ormtest.AssertNoError(t, err)
		q := SeasonObjects(db).All().RawQuery()
		field, err := SeasonMeta.GetField("nulled_text_field")
		ormtest.AssertNoError(t, err)
		built, err := q.BuildLookup([]string{"isnull_none_rhs"}, field.GetCol(""), nil)
		ormtest.AssertNoError(t, err)
		if _, ok := built.(*IsNullWithNoneAsRHS); !ok {
			t.Fatalf("expected *IsNullWithNoneAsRHS, got %T", built)
		}
		ex, err := SeasonObjects(db).Filter(orm.KV{"pk": season.PK(), "nulled_text_field__isnull_none_rhs": true}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatal("expected nulled_text_field__isnull_none_rhs=true to match")
		}
	})

	suite.RunTestCase("LookupTests/test_exact_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		qs := ArticleObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).RawQuery()
		seasons := SeasonObjects(db).Annotate(map[string]orm.Expression{
			"pk_exists": orm.NewExists(qs),
		}).Filter(orm.KV{"pk_exists": orm.NewExists(qs)})
		allSeasons, err := SeasonObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want := make([]any, len(allSeasons))
		for i, s := range allSeasons {
			want[i] = s
		}
		ormtest.AssertQuerySetEqual(t, ctx, seasons, want, false)
	})

	suite.RunTestCase("LookupTests/test_nested_outerref_lhs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		tag, err := TagObjects(db).Create(ctx, orm.KV{"name": au1.Alias.V})
		ormtest.AssertNoError(t, err)
		tagArts, err := tag.Articles(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tagArts.Add(ctx, a1))

		qs := TagObjects(db).Annotate(map[string]orm.Expression{
			"has_author_alias_match": orm.NewExists(
				ArticleObjects(db).Annotate(map[string]orm.Expression{
					"author_exists": orm.NewExists(
						AuthorObjects(db).Filter(orm.KV{"alias": orm.OuterRef(orm.OuterRef("name"))}).RawQuery(),
					),
				}).Filter(orm.KV{"author_exists": true}).RawQuery(),
			),
		})
		got, err := qs.Get(ctx, orm.KV{"has_author_alias_match": true})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, tag) {
			t.Fatalf("expected tag %v, got %v", tag, got)
		}
	})

	suite.RunTestCase("LookupTests/test_exact_query_rhs_with_selected_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		newestAuthor, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Author 2"})
		ormtest.AssertNoError(t, err)
		authorsMaxIDs := AuthorObjects(db).Filter(orm.KV{"name": "Author 2"}).ValuesQuery("name").Annotate(map[string]orm.Expression{
			"max_id": orm.Max("id"),
		}).ValuesQuery("max_id")
		// Wait: apply Slice(0, 1) to authorsMaxIDs
		got, err := AuthorObjects(db).Filter(orm.KV{"id": authorsMaxIDs.Slice(0, 1)}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, newestAuthor) {
			t.Fatalf("expected %v, got %v", newestAuthor, got)
		}
	})

	suite.RunTestCase("LookupTests/test_exact_query_rhs_with_selected_columns_mismatch", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := AuthorObjects(tc.DB()).Filter(orm.KV{"id": AuthorObjects(tc.DB()).ValuesQuery("id", "name").Slice(0, 1)}).Fetch(tc.Ctx())
		assertErrContains(t, err, "The QuerySet value for the exact lookup must have 1 selected fields (received 2)")
	})

	suite.RunTestCase("LookupTests/test_isnull_non_boolean_value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		msg := "The QuerySet value for an isnull lookup must be True or False."
		queries := []*orm.QuerySet[orm.Model]{
			nil,
		}
		_ = queries
		for _, fn := range []func() (bool, error){
			func() (bool, error) { return AuthorObjects(db).Filter(orm.KV{"alias__isnull": 1}).Exists(ctx) },
			func() (bool, error) { return ArticleObjects(db).Filter(orm.KV{"author__isnull": 1}).Exists(ctx) },
			func() (bool, error) { return SeasonObjects(db).Filter(orm.KV{"games__isnull": 1}).Exists(ctx) },
			func() (bool, error) { return FreebieObjects(db).Filter(orm.KV{"stock__isnull": 1}).Exists(ctx) },
		} {
			_, err := fn()
			assertErrContains(t, err, msg)
		}
	})

	suite.RunTestCase("LookupTests/test_isnull_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), AuthorObjects(tc.DB()).Filter(orm.KV{"bio__isnull": true}), []any{au2})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), AuthorObjects(tc.DB()).Filter(orm.KV{"bio__isnull": false}), []any{au1})
	})

	suite.RunTestCase("LookupTests/test_lookup_rhs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		product, err := ProductObjects(db).Create(ctx, orm.KV{"name": "GME", "qty_target": 5000})
		ormtest.AssertNoError(t, err)
		stock1, err := StockObjects(db).Create(ctx, orm.KV{"product": product, "short": true, "qty_available": 180})
		ormtest.AssertNoError(t, err)
		stock2, err := StockObjects(db).Create(ctx, orm.KV{"product": product, "short": false, "qty_available": 5100})
		ormtest.AssertNoError(t, err)
		_, err = StockObjects(db).Create(ctx, orm.KV{"product": product, "short": false, "qty_available": 4000})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(
			t, ctx,
			StockObjects(db).Filter(orm.KV{"short": orm.Q(orm.KV{"qty_available__lt": orm.F("product__qty_target")})}),
			[]any{stock1, stock2},
			false,
		)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			StockObjects(db).Filter(orm.KV{
				"short": orm.NewExpressionWrapper(
					orm.Q(orm.KV{"qty_available__lt": orm.F("product__qty_target")}),
					orm.NewBooleanField(""),
				),
			}),
			[]any{stock1, stock2},
			false,
		)
	})

	suite.RunTestCase("LookupTests/test_lookup_direct_value_rhs_unwrapped", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		var exists bool
		queries := ormtest.CaptureQueries(t, db, func() {
			var err error
			exists, err = AuthorObjects(db).Filter(orm.GreaterThan(2, 1)).Exists(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		if !exists {
			t.Fatal("expected exists == true")
		}
		wantCmp := db.Operations().Placeholder(1) + " > " + db.Operations().Placeholder(2)
		if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
			wantCmp = db.Operations().Placeholder(1) + "::integer > " + db.Operations().Placeholder(2)
		}
		if !strings.Contains(queries[0].SQL, wantCmp) || !reflect.DeepEqual(queries[0].Args, []any{int64(2), int64(1)}) {
			t.Fatalf("expected unwrapped %q with args [2 1], got SQL=%q args=%v", wantCmp, queries[0].SQL, queries[0].Args)
		}
	})

	_ = dberr.ErrFieldError
	_ = slices.Contains([]int{}, 0)
	_ = types.Date{}
}
