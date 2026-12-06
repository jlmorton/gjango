package ordering

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func dt(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func assertQuerySetEqualReversible[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], expected []any) {
	t.Helper()
	ormtest.AssertQuerySetEqual(t, ctx, qs, expected)
	rev := make([]any, len(expected))
	for i := range expected {
		rev[i] = expected[len(expected)-1-i]
	}
	ormtest.AssertQuerySetEqual(t, ctx, qs.Reverse(), rev)
}

func TestOrdering(t *testing.T) {
	t.Run("OrderingTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		ctx := context.Background()
		db := tc.DB()

		// setUpTestData
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 1", "pub_date": dt(2005, 7, 26)})
		ormtest.AssertNoError(t, err)
		a2, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 2", "pub_date": dt(2005, 7, 27)})
		ormtest.AssertNoError(t, err)
		a3, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 3", "pub_date": dt(2005, 7, 27)})
		ormtest.AssertNoError(t, err)
		a4, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Article 4", "pub_date": dt(2005, 7, 28)})
		ormtest.AssertNoError(t, err)
		author1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Name 1"})
		ormtest.AssertNoError(t, err)
		author2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Name 2"})
		ormtest.AssertNoError(t, err)
		for i := 0; i < 2; i++ {
			_, err := AuthorObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
		}

		tc.RunCtx("test_default_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).All(), []string{
				"Article 4",
				"Article 2",
				"Article 3",
				"Article 1",
			}, func(a *Article) string { return a.Headline })

			// Getting a single item should work too:
			items, err := ArticleObjects(db).All().Slice(0, 1).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(items) != 1 || !orm.Equal(items[0], a4) {
				t.Fatalf("expected [a4], got %v", items)
			}
		})

		tc.RunCtx("test_default_ordering_override", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("headline"), []string{
				"Article 1",
				"Article 2",
				"Article 3",
				"Article 4",
			}, func(a *Article) string { return a.Headline })

			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("pub_date", "-headline"), []string{
				"Article 1",
				"Article 3",
				"Article 2",
				"Article 4",
			}, func(a *Article) string { return a.Headline })
		})

		tc.RunCtx("test_default_ordering_override_unknown_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			wantMsg := "Cannot resolve keyword 'unknown_field' into field. Choices are: article, author, editor, editor_id, id, name"
			_, err := ArticleObjects(db).OrderBy("author__unknown_field").Fetch(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), wantMsg) {
				t.Fatalf("expected error containing %q, got %q", wantMsg, err.Error())
			}
		})

		tc.RunCtx("test_order_by_override", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("id"), []string{
				"Article 1",
				"Article 2",
				"Article 3",
				"Article 4",
			}, func(a *Article) string { return a.Headline })

			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("id").OrderBy("-headline"), []string{
				"Article 4",
				"Article 3",
				"Article 2",
				"Article 1",
			}, func(a *Article) string { return a.Headline })
		})

		tc.RunCtx("test_order_by_nulls_first_and_last", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).OrderBy(
				orm.F("author").Desc(orm.WithNullsLast(), orm.WithNullsFirst()),
			).Fetch(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "nulls_first and nulls_last are mutually exclusive") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_order_by_nulls_last", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).Filter(orm.KV{"headline": "Article 3"}).Update(ctx, orm.KV{"author": author1})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Filter(orm.KV{"headline": "Article 4"}).Update(ctx, orm.KV{"author": author2})
			ormtest.AssertNoError(t, err)

			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("author").Desc(orm.WithNullsLast()), "headline"),
				[]any{a4, a3, a1, a2},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("author").Asc(orm.WithNullsLast()), "headline"),
				[]any{a3, a4, a1, a2},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.Upper("author__name").Desc(orm.WithNullsLast()), "headline"),
				[]any{a4, a3, a1, a2},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.Upper("author__name").Asc(orm.WithNullsLast()), "headline"),
				[]any{a3, a4, a1, a2},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).Annotate(map[string]orm.Expression{
					"upper_name": orm.Upper("author__name"),
				}).OrderBy(orm.F("upper_name").Asc(orm.WithNullsLast()), "headline"),
				[]any{a3, a4, a1, a2},
			)
		})

		tc.RunCtx("test_order_by_nulls_first", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).Filter(orm.KV{"headline": "Article 3"}).Update(ctx, orm.KV{"author": author1})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Filter(orm.KV{"headline": "Article 4"}).Update(ctx, orm.KV{"author": author2})
			ormtest.AssertNoError(t, err)

			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("author").Asc(orm.WithNullsFirst()), "headline"),
				[]any{a1, a2, a3, a4},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("author").Desc(orm.WithNullsFirst()), "headline"),
				[]any{a1, a2, a4, a3},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.Upper("author__name").Asc(orm.WithNullsFirst()), "headline"),
				[]any{a1, a2, a3, a4},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).OrderBy(orm.Upper("author__name").Desc(orm.WithNullsFirst()), "headline"),
				[]any{a1, a2, a4, a3},
			)
			assertQuerySetEqualReversible(t, ctx,
				ArticleObjects(db).Annotate(map[string]orm.Expression{
					"upper_name": orm.Upper("author__name"),
				}).OrderBy(orm.F("upper_name").Desc(orm.WithNullsFirst()), "headline"),
				[]any{a1, a2, a4, a3},
			)
		})

		tc.RunCtx("test_orders_nulls_first_on_filtered_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).Filter(orm.KV{"headline": "Article 1"}).Update(ctx, orm.KV{"author": author1})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Filter(orm.KV{"headline": "Article 2"}).Update(ctx, orm.KV{"author": author1})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Filter(orm.KV{"headline": "Article 4"}).Update(ctx, orm.KV{"author": author2})
			ormtest.AssertNoError(t, err)
			_, _, err = AuthorObjects(db).Filter(orm.KV{"name__isnull": true}).Delete(ctx)
			ormtest.AssertNoError(t, err)
			author3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Name 3"})
			ormtest.AssertNoError(t, err)

			articleSubquery := ArticleObjects(db).Filter(orm.KV{
				"author":             orm.OuterRef("pk"),
				"headline__icontains": "Article",
			}).OrderBy().ValuesQuery("author").Annotate(map[string]orm.Expression{
				"last_date": orm.Max("pub_date"),
			}).ValuesQuery("last_date")

			assertQuerySetEqualReversible(t, ctx,
				AuthorObjects(db).Annotate(map[string]orm.Expression{
					"last_date": orm.NewSubquery(articleSubquery.RawQuery(), orm.NewDateTimeField("")),
				}).OrderBy(orm.F("last_date").Asc(orm.WithNullsFirst())).Distinct(),
				[]any{author3, author1, author2},
			)
		})

		tc.RunCtx("test_stop_slicing", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("headline").Slice(0, 2), []string{
				"Article 1",
				"Article 2",
			}, func(a *Article) string { return a.Headline })
		})

		tc.RunCtx("test_stop_start_slicing", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("headline").Slice(1, 3), []string{
				"Article 2",
				"Article 3",
			}, func(a *Article) string { return a.Headline })
		})

		tc.RunCtx("test_random_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			items, err := ArticleObjects(db).OrderBy("?").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(items) != 4 {
				t.Fatalf("expected 4 items, got %d", len(items))
			}
		})

		tc.RunCtx("test_reversed_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).All().Reverse().Slice(0, 2), []string{
				"Article 1",
				"Article 3",
			}, func(a *Article) string { return a.Headline })
		})

		tc.RunCtx("test_reverse_ordering_pure", func(t *testing.T, ctx context.Context, db *conn.DB) {
			qs1 := ArticleObjects(db).OrderBy(orm.F("headline").Asc())
			qs2 := qs1.Reverse()
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs2, []string{
				"Article 4",
				"Article 3",
				"Article 2",
				"Article 1",
			}, func(a *Article) string { return a.Headline })
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs1, []string{
				"Article 1",
				"Article 2",
				"Article 3",
				"Article 4",
			}, func(a *Article) string { return a.Headline })
		})

		tc.RunCtx("test_reverse_meta_ordering_pure", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).Create(ctx, orm.KV{
				"headline":      "Article 5",
				"pub_date":      dt(2005, 7, 30),
				"author":        author1,
				"second_author": author2,
			})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Create(ctx, orm.KV{
				"headline":      "Article 5",
				"pub_date":      dt(2005, 7, 30),
				"author":        author2,
				"second_author": author1,
			})
			ormtest.AssertNoError(t, err)

			getAuthorName := func(a *Article) string {
				au, err := a.Author(ctx, db)
				ormtest.AssertNoError(t, err)
				return au.Name.V
			}

			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).Filter(orm.KV{"headline": "Article 5"}).Reverse(),
				[]string{"Name 2", "Name 1"},
				getAuthorName,
			)
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).Filter(orm.KV{"headline": "Article 5"}),
				[]string{"Name 1", "Name 2"},
				getAuthorName,
			)
		})

		tc.RunCtx("test_no_reordering_after_slicing", func(t *testing.T, ctx context.Context, db *conn.DB) {
			msg := "Cannot reverse a query once a slice has been taken."
			qs := ArticleObjects(db).All().Slice(0, 2)
			_, err := qs.Reverse().Fetch(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), msg) {
				t.Fatalf("expected %q, got %v", msg, err)
			}
			_, err = qs.Last(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), msg) {
				t.Fatalf("expected %q, got %v", msg, err)
			}
		})

		tc.RunCtx("test_extra_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).ExtraWithOrderBy(map[string]string{"foo": "pub_date"}, []string{"foo", "headline"}),
				[]string{"Article 1", "Article 2", "Article 3", "Article 4"},
				func(a *Article) string { return a.Headline },
			)
		})

		tc.RunCtx("test_extra_ordering_quoting", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).ExtraWithOrderBy(map[string]string{"order": "pub_date"}, []string{"order", "headline"}),
				[]string{"Article 1", "Article 2", "Article 3", "Article 4"},
				func(a *Article) string { return a.Headline },
			)
		})

		tc.RunCtx("test_extra_ordering_with_table_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).ExtraWithOrderBy(nil, []string{"ordering_article.headline"}),
				[]string{"Article 1", "Article 2", "Article 3", "Article 4"},
				func(a *Article) string { return a.Headline },
			)
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).ExtraWithOrderBy(nil, []string{"-ordering_article.headline"}),
				[]string{"Article 4", "Article 3", "Article 2", "Article 1"},
				func(a *Article) string { return a.Headline },
			)
		})

		tc.RunCtx("test_alias_with_period_shadows_table_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).All().Update(ctx, orm.KV{"author": author2})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Create(ctx, orm.KV{
				"headline": "Backdated",
				"pub_date": dt(1900, 1, 1),
				"author":   author1,
			})
			ormtest.AssertNoError(t, err)

			crafted := "ordering_article.pub_date"
			qs := ArticleObjects(db).Annotate(map[string]orm.Expression{
				crafted: orm.F("author"),
			}).OrderBy("-" + crafted)
			items, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(items) == 0 || items[0].Headline == "Backdated" {
				t.Fatalf("expected items[0].Headline != 'Backdated', got %v", items[0])
			}

			relation := orm.NewFilteredRelation("author")
			wantMsg := "FilteredRelation doesn't support aliases with periods (got 'ordering_article.pub_date')."
			_, err = ArticleObjects(db).Annotate(map[string]orm.Expression{
				crafted: relation,
			}).OrderBy(crafted).Fetch(ctx)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), wantMsg) {
				t.Fatalf("expected %q, got %v", wantMsg, err)
			}
		})

		tc.RunCtx("test_order_by_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			allAuthors, err := AuthorObjects(db).All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			orderedAuthors, err := AuthorObjects(db).OrderBy("-pk").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, allAuthors, orderedAuthors)
		})

		tc.RunCtx("test_order_by_fk_attname", func(t *testing.T, ctx context.Context, db *conn.DB) {
			authors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			articles := []*Article{a4, a3, a2, a1}
			for i := 0; i < 4; i++ {
				articles[i].SetAuthor(authors[i])
				ormtest.AssertNoError(t, articles[i].Save(ctx, db, orm.WithUpdateFields("author")))
			}

			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).OrderBy("author_id"),
				[]string{"Article 4", "Article 3", "Article 2", "Article 1"},
				func(a *Article) string { return a.Headline },
			)
		})

		tc.RunCtx("test_order_by_self_referential_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ed1, err := AuthorObjects(db).Create(ctx, orm.KV{"editor": author1})
			ormtest.AssertNoError(t, err)
			a1.SetAuthor(ed1)
			ormtest.AssertNoError(t, a1.Save(ctx, db))

			ed2, err := AuthorObjects(db).Create(ctx, orm.KV{"editor": author2})
			ormtest.AssertNoError(t, err)
			a2.SetAuthor(ed2)
			ormtest.AssertNoError(t, a2.Save(ctx, db))

			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).Filter(orm.KV{"author__isnull": false}).OrderBy("author__editor"),
				[]string{"Article 2", "Article 1"},
				func(a *Article) string { return a.Headline },
			)
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).Filter(orm.KV{"author__isnull": false}).OrderBy("author__editor_id"),
				[]string{"Article 1", "Article 2"},
				func(a *Article) string { return a.Headline },
			)
		})

		tc.RunCtx("test_order_by_f_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("headline")),
				[]string{"Article 1", "Article 2", "Article 3", "Article 4"},
				func(a *Article) string { return a.Headline },
			)
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("headline").Asc()),
				[]string{"Article 1", "Article 2", "Article 3", "Article 4"},
				func(a *Article) string { return a.Headline },
			)
			ormtest.AssertQuerySetEqualTransform(t, ctx,
				ArticleObjects(db).OrderBy(orm.F("headline").Desc()),
				[]string{"Article 4", "Article 3", "Article 2", "Article 1"},
				func(a *Article) string { return a.Headline },
			)
		})

		tc.RunCtx("test_order_by_f_expression_duplicates", func(t *testing.T, ctx context.Context, db *conn.DB) {
			qs := ArticleObjects(db).OrderBy(orm.F("headline").Asc(), orm.F("headline").Desc())
			queries := ormtest.CaptureQueries(t, db, func() {
				ormtest.AssertQuerySetEqualTransform(t, ctx, qs,
					[]string{"Article 1", "Article 2", "Article 3", "Article 4"},
					func(a *Article) string { return a.Headline },
				)
			})
			sqlUpper := strings.ToUpper(queries[0].SQL)
			idx := strings.Index(sqlUpper, "ORDER BY")
			if idx < 0 || strings.Count(sqlUpper[idx:], "HEADLINE") != 1 {
				t.Fatalf("expected HEADLINE once in ORDER BY, got SQL: %s", queries[0].SQL)
			}

			qs2 := ArticleObjects(db).OrderBy(orm.F("headline").Desc(), orm.F("headline").Asc())
			queries2 := ormtest.CaptureQueries(t, db, func() {
				ormtest.AssertQuerySetEqualTransform(t, ctx, qs2,
					[]string{"Article 4", "Article 3", "Article 2", "Article 1"},
					func(a *Article) string { return a.Headline },
				)
			})
			sqlUpper2 := strings.ToUpper(queries2[0].SQL)
			idx2 := strings.Index(sqlUpper2, "ORDER BY")
			if idx2 < 0 || strings.Count(sqlUpper2[idx2:], "HEADLINE") != 1 {
				t.Fatalf("expected HEADLINE once in ORDER BY, got SQL: %s", queries2[0].SQL)
			}
		})

		tc.RunCtx("test_order_by_constant_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
			qs := ArticleObjects(db).Annotate(map[string]orm.Expression{
				"constant": orm.NewValue("1", orm.NewCharField("")),
			}).OrderBy("constant", "-headline")
			ormtest.AssertQuerySetEqual(t, ctx, qs, []any{a4, a3, a2, a1})

			vals, err := qs.ValuesListFlat(ctx, "headline")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, vals, []any{"Article 4", "Article 3", "Article 2", "Article 1"})

			qs2 := ArticleObjects(db).OrderBy(orm.NewValue("1", orm.NewCharField("")), "-headline")
			ormtest.AssertQuerySetEqual(t, ctx, qs2, []any{a4, a3, a2, a1})
		})

		tc.RunCtx("test_related_ordering_duplicate_table_reference", func(t *testing.T, ctx context.Context, db *conn.DB) {
			firstAuthor, err := AuthorObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			secondAuthor, err := AuthorObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)

			a1.SetAuthor(firstAuthor)
			a1.SetSecondAuthor(secondAuthor)
			ormtest.AssertNoError(t, a1.Save(ctx, db))

			a2.SetAuthor(secondAuthor)
			a2.SetSecondAuthor(firstAuthor)
			ormtest.AssertNoError(t, a2.Save(ctx, db))

			r1, err := ReferenceObjects(db).Create(ctx, orm.KV{"article_id": a1.PK()})
			ormtest.AssertNoError(t, err)
			r2, err := ReferenceObjects(db).Create(ctx, orm.KV{"article_id": a2.PK()})
			ormtest.AssertNoError(t, err)

			ormtest.AssertQuerySetEqual(t, ctx, ReferenceObjects(db).All(), []any{r2, r1})
		})

		tc.RunCtx("test_default_ordering_by_f_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
			articles := OrderedByFArticleObjects(db).All()
			_, err := articles.Filter(orm.KV{"headline": "Article 2"}).Update(ctx, orm.KV{"author": author2})
			ormtest.AssertNoError(t, err)
			_, err = articles.Filter(orm.KV{"headline": "Article 3"}).Update(ctx, orm.KV{"author": author1})
			ormtest.AssertNoError(t, err)

			ormtest.AssertQuerySetEqualTransform(t, ctx, articles,
				[]string{"Article 1", "Article 4", "Article 3", "Article 2"},
				func(a *OrderedByFArticle) string { return a.Headline },
			)
		})

		tc.RunCtx("test_order_by_ptr_field_with_default_ordering_by_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ca1, err := ChildArticleObjects(db).Create(ctx, orm.KV{
				"headline": "h2",
				"pub_date": dt(2005, 7, 27),
				"author":   author2,
			})
			ormtest.AssertNoError(t, err)
			ca2, err := ChildArticleObjects(db).Create(ctx, orm.KV{
				"headline": "h2",
				"pub_date": dt(2005, 7, 27),
				"author":   author1,
			})
			ormtest.AssertNoError(t, err)
			ca3, err := ChildArticleObjects(db).Create(ctx, orm.KV{
				"headline": "h3",
				"pub_date": dt(2005, 7, 27),
				"author":   author1,
			})
			ormtest.AssertNoError(t, err)
			ca4, err := ChildArticleObjects(db).Create(ctx, orm.KV{
				"headline": "h1",
				"pub_date": dt(2005, 7, 28),
			})
			ormtest.AssertNoError(t, err)

			ormtest.AssertQuerySetEqual(t, ctx, ChildArticleObjects(db).OrderBy("article_ptr"), []any{ca4, ca2, ca1, ca3})
		})

		tc.RunCtx("test_default_ordering_does_not_affect_group_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := ArticleObjects(db).Exclude(orm.KV{"headline": "Article 4"}).Update(ctx, orm.KV{"author": author1})
			ormtest.AssertNoError(t, err)
			_, err = ArticleObjects(db).Filter(orm.KV{"headline": "Article 4"}).Update(ctx, orm.KV{"author": author2})
			ormtest.AssertNoError(t, err)

			articles, err := ArticleObjects(db).ValuesQuery("author").Annotate(map[string]orm.Expression{
				"count": orm.Count("author"),
			}).Maps(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, articles, []map[string]any{
				{"author": author1.PK(), "count": int64(3)},
				{"author": author2.PK(), "count": int64(1)},
			}, false)
		})

		tc.RunCtx("test_order_by_parent_fk_with_expression_in_default_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			p3, err := OrderedByExpressionObjects(db).Create(ctx, orm.KV{"name": "oBJ 3"})
			ormtest.AssertNoError(t, err)
			p2, err := OrderedByExpressionObjects(db).Create(ctx, orm.KV{"name": "OBJ 2"})
			ormtest.AssertNoError(t, err)
			p1, err := OrderedByExpressionObjects(db).Create(ctx, orm.KV{"name": "obj 1"})
			ormtest.AssertNoError(t, err)
			c3, err := OrderedByExpressionChildObjects(db).Create(ctx, orm.KV{"parent": p3})
			ormtest.AssertNoError(t, err)
			c2, err := OrderedByExpressionChildObjects(db).Create(ctx, orm.KV{"parent": p2})
			ormtest.AssertNoError(t, err)
			c1, err := OrderedByExpressionChildObjects(db).Create(ctx, orm.KV{"parent": p1})
			ormtest.AssertNoError(t, err)

			ormtest.AssertQuerySetEqual(t, ctx, OrderedByExpressionChildObjects(db).OrderBy("parent"), []any{c1, c2, c3})
		})

		tc.RunCtx("test_order_by_grandparent_fk_with_expression_in_default_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
			p3, err := OrderedByExpressionObjects(db).Create(ctx, orm.KV{"name": "oBJ 3"})
			ormtest.AssertNoError(t, err)
			p2, err := OrderedByExpressionObjects(db).Create(ctx, orm.KV{"name": "OBJ 2"})
			ormtest.AssertNoError(t, err)
			p1, err := OrderedByExpressionObjects(db).Create(ctx, orm.KV{"name": "obj 1"})
			ormtest.AssertNoError(t, err)
			c3, err := OrderedByExpressionChildObjects(db).Create(ctx, orm.KV{"parent": p3})
			ormtest.AssertNoError(t, err)
			c2, err := OrderedByExpressionChildObjects(db).Create(ctx, orm.KV{"parent": p2})
			ormtest.AssertNoError(t, err)
			c1, err := OrderedByExpressionChildObjects(db).Create(ctx, orm.KV{"parent": p1})
			ormtest.AssertNoError(t, err)
			g3, err := OrderedByExpressionGrandChildObjects(db).Create(ctx, orm.KV{"parent": c3})
			ormtest.AssertNoError(t, err)
			g2, err := OrderedByExpressionGrandChildObjects(db).Create(ctx, orm.KV{"parent": c2})
			ormtest.AssertNoError(t, err)
			g1, err := OrderedByExpressionGrandChildObjects(db).Create(ctx, orm.KV{"parent": c1})
			ormtest.AssertNoError(t, err)

			ormtest.AssertQuerySetEqual(t, ctx, OrderedByExpressionGrandChildObjects(db).OrderBy("parent"), []any{g1, g2, g3})
		})

		tc.RunCtx("test_order_by_expression_ref", func(t *testing.T, ctx context.Context, db *conn.DB) {
			expected, err := AuthorObjects(db).OrderBy(orm.Length(orm.Upper("name"))).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
				"upper_name": orm.Upper("name"),
			}).OrderBy(orm.Length("upper_name")).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, got, expected)
		})

		tc.RunCtx("test_ordering_select_related_collision", func(t *testing.T, ctx context.Context, db *conn.DB) {
			got1, err := ArticleObjects(db).SelectRelated("author").Annotate(map[string]orm.Expression{
				"name": orm.Upper("author__name"),
			}).Filter(orm.KV{"pk": a1.PK()}).OrderBy(orm.NewOrderBy(orm.F("name"), false)).First(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got1, a1) {
				t.Fatalf("expected %v, got %v", a1, got1)
			}

			got2, err := ArticleObjects(db).SelectRelated("author").Annotate(map[string]orm.Expression{
				"name": orm.Upper("author__name"),
			}).Filter(orm.KV{"pk": a1.PK()}).OrderBy("name").First(ctx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got2, a1) {
				t.Fatalf("expected %v, got %v", a1, got2)
			}
		})

		tc.RunCtx("test_order_by_expr_query_reuse", func(t *testing.T, ctx context.Context, db *conn.DB) {
			qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
				"num": orm.Count("article"),
			}).OrderBy(orm.F("num").Desc(), "pk")
			first, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			second, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, first, second, false)
		})
	})
}
