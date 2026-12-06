package filtered_relation

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type frSeed struct {
	author1, author2 *Author
	editorA, editorB *Editor
	book1, book2     *Book
	book3, book4     *Book
}

func seedFilteredRelationData(t *testing.T, ctx context.Context, db *conn.DB) frSeed {
	t.Helper()
	var s frSeed
	var err error
	s.author1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Alice"})
	ormtest.AssertNoError(t, err)
	s.author2, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Jane"})
	ormtest.AssertNoError(t, err)
	s.editorA, err = EditorObjects(db).Create(ctx, orm.KV{"name": "a"})
	ormtest.AssertNoError(t, err)
	s.editorB, err = EditorObjects(db).Create(ctx, orm.KV{"name": "b"})
	ormtest.AssertNoError(t, err)

	s.book1, err = BookObjects(db).Create(ctx, orm.KV{"title": "Poem by Alice", "editor": s.editorA, "author": s.author1})
	ormtest.AssertNoError(t, err)
	ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookMeta)
	ormtest.AssertNoError(t, err)
	s.author2.ContentTypeID = types.Null[int64]{V: ct.ID, Valid: true}
	s.author2.ObjectID = types.Null[int64]{V: s.book1.ID, Valid: true}
	ormtest.AssertNoError(t, s.author2.Save(ctx, db))

	s.book2, err = BookObjects(db).Create(ctx, orm.KV{"title": "The book by Jane A", "editor": s.editorB, "author": s.author2})
	ormtest.AssertNoError(t, err)
	s.book3, err = BookObjects(db).Create(ctx, orm.KV{"title": "The book by Jane B", "editor": s.editorB, "author": s.author2})
	ormtest.AssertNoError(t, err)
	s.book4, err = BookObjects(db).Create(ctx, orm.KV{"title": "The book by Alice", "editor": s.editorA, "author": s.author1})
	ormtest.AssertNoError(t, err)

	favRel, err := s.author1.FavoriteBooks(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, favRel.Add(ctx, s.book2, s.book3))
	return s
}

type aggFRSeed struct {
	author1   *Author
	editorA   *Editor
	book1     *Book
	borrower1 *Borrower
	borrower2 *Borrower
}

func seedFilteredRelationAggData(t *testing.T, ctx context.Context, db *conn.DB) aggFRSeed {
	t.Helper()
	var s aggFRSeed
	var err error
	s.author1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Alice"})
	ormtest.AssertNoError(t, err)
	s.editorA, err = EditorObjects(db).Create(ctx, orm.KV{"name": "a"})
	ormtest.AssertNoError(t, err)
	s.book1, err = BookObjects(db).Create(ctx, orm.KV{"title": "Poem by Alice", "editor": s.editorA, "author": s.author1})
	ormtest.AssertNoError(t, err)
	s.borrower1, err = BorrowerObjects(db).Create(ctx, orm.KV{"name": "Jenny"})
	ormtest.AssertNoError(t, err)
	s.borrower2, err = BorrowerObjects(db).Create(ctx, orm.KV{"name": "Kevin"})
	ormtest.AssertNoError(t, err)

	_, err = ReservationObjects(db).Create(ctx, orm.KV{"borrower": s.borrower1, "book": s.book1, "state": "stopped"})
	ormtest.AssertNoError(t, err)
	_, err = RentalSessionObjects(db).Create(ctx, orm.KV{"borrower": s.borrower1, "book": s.book1, "state": "stopped"})
	ormtest.AssertNoError(t, err)
	_, err = ReservationObjects(db).Create(ctx, orm.KV{"borrower": s.borrower2, "book": s.book1, "state": "stopped"})
	ormtest.AssertNoError(t, err)
	_, err = RentalSessionObjects(db).Create(ctx, orm.KV{"borrower": s.borrower2, "book": s.book1, "state": "stopped"})
	ormtest.AssertNoError(t, err)
	return s
}

func mustDec(s string) types.Decimal {
	d, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestFilteredRelation(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	// FilteredRelationTests (58 tests)
	suite.RunTestCase("FilteredRelationTests/test_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_join": orm.NewFilteredRelation("book"),
		}).SelectRelated("book_join__editor").OrderBy("pk", "book_join__pk")

		type row struct {
			authorPK int64
			bookPK   int64
			editorPK int64
			bookAuPK int64
		}
		var got []row
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			rows, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range rows {
				c, ok := a.State().GetCachedField("book_join")
				if !ok || c == nil {
					return fmt.Errorf("missing cached book_join on %v", a.PK())
				}
				bj := c.(*Book)
				ed, err := bj.Editor(ctx, db)
				if err != nil {
					return err
				}
				au, err := bj.Author(ctx, db)
				if err != nil {
					return err
				}
				got = append(got, row{a.ID, bj.ID, ed.ID, au.ID})
			}
			return nil
		})
		want := []row{
			{s.author1.ID, s.book1.ID, s.editorA.ID, s.author1.ID},
			{s.author1.ID, s.book4.ID, s.editorA.ID, s.author1.ID},
			{s.author2.ID, s.book2.ID, s.editorB.ID, s.author2.ID},
			{s.author2.ID, s.book3.ID, s.editorB.ID, s.author2.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_select_related_multiple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)

		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"author_join": orm.NewFilteredRelation("author"),
			"editor_join": orm.NewFilteredRelation("editor"),
		}).SelectRelated("author_join", "editor_join").OrderBy("pk")

		type row struct {
			bookPK   int64
			authorPK int64
			editorPK int64
		}
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var got []row
		for _, b := range rows {
			aj, _ := b.State().GetCachedField("author_join")
			ej, _ := b.State().GetCachedField("editor_join")
			got = append(got, row{b.ID, aj.(*Author).ID, ej.(*Editor).ID})
		}
		want := []row{
			{s.book1.ID, s.author1.ID, s.editorA.ID},
			{s.book2.ID, s.author2.ID, s.editorB.ID},
			{s.book3.ID, s.author2.ID, s.editorB.ID},
			{s.book4.ID, s.author1.ID, s.editorA.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_select_related_with_empty_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_join": orm.NewFilteredRelation("book", orm.Q(orm.KV{"pk": -1})),
		}).SelectRelated("book_join").OrderBy("pk")
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1, s.author2})
	})

	suite.RunTestCase("FilteredRelationTests/test_select_related_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)

		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"author_join": orm.NewFilteredRelation("author"),
		}).SelectRelated("author_join").OrderBy("pk")

		type row struct {
			bookPK   int64
			authorPK int64
		}
		var got []row
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			rows, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range rows {
				aj, _ := b.State().GetCachedField("author_join")
				got = append(got, row{b.ID, aj.(*Author).ID})
			}
			return nil
		})
		want := []row{
			{s.book1.ID, s.author1.ID},
			{s.book2.ID, s.author2.ID},
			{s.book3.ID, s.author2.ID},
			{s.book4.ID, s.author1.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_select_related_foreign_key_for_update_of", func(t *testing.T, tc *ormtest.TestCase) {
		f := tc.DB().Backend().Features()
		if !f.SupportsSelectForUpdate() || !f.SupportsSelectForUpdateOf() {
			t.Skip("backend does not support SELECT FOR UPDATE OF")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)

		type row struct {
			bookPK   int64
			authorPK int64
		}
		var got []row
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			qs := BookObjects(db).Annotate(map[string]orm.Expression{
				"author_join": orm.NewFilteredRelation("author"),
			}).SelectRelated("author_join").SelectForUpdate(orm.WithOf("self")).OrderBy("pk")
			ormtest.AssertNumQueriesCtx(t, txCtx, db, 1, func(ctx context.Context) error {
				rows, err := qs.Fetch(ctx)
				if err != nil {
					return err
				}
				for _, b := range rows {
					aj, _ := b.State().GetCachedField("author_join")
					got = append(got, row{b.ID, aj.(*Author).ID})
				}
				return nil
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		want := []row{
			{s.book1.ID, s.author1.ID},
			{s.book2.ID, s.author2.ID},
			{s.book3.ID, s.author2.ID},
			{s.book4.ID, s.author1.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_without_join", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1, s.author2}, false)
	})

	suite.RunTestCase("FilteredRelationTests/test_with_join", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_with_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Exclude(orm.KV{"book_alice__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author2})
	})

	suite.RunTestCase("FilteredRelationTests/test_with_join_and_complex_condition", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"}).Or(orm.Q(orm.KV{"book__state": "rented"}))),
		}).Filter(orm.KV{"book_alice__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_internal_queryset_alias_mapping", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		qn := db.Backend().Operations().QuoteName
		expectedQuoted := fmt.Sprintf("INNER JOIN %s %s ON", qn("filtered_relation_book"), qn("book_alice"))
		expectedUnquoted := fmt.Sprintf("INNER JOIN %s book_alice ON", qn("filtered_relation_book"))
		if !strings.Contains(sqlStr, expectedQuoted) && !strings.Contains(sqlStr, expectedUnquoted) {
			t.Fatalf("expected %q in SQL: %s", expectedQuoted, sqlStr)
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_period_forbidden", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book.alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		})
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), "FilteredRelation doesn't support aliases with periods (got 'book.alice').") {
			t.Fatalf("expected period error, got: %v", qs.Err())
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_multiple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_title_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__contains": "Alice"})),
			"book_title_jane":  orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__icontains": "Jane"})),
		}).Filter(orm.KV{"name": "Jane"})
		got, err := qs.Values(ctx, "book_title_alice__title", "book_title_jane__title")
		ormtest.AssertNoError(t, err)
		var empty any
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			empty = ""
		}
		want := []map[string]any{
			{"book_title_alice__title": empty, "book_title_jane__title": "The book by Jane A"},
			{"book_title_alice__title": empty, "book_title_jane__title": "The book by Jane B"},
		}
		ormtest.AssertValuesEqual(t, got, want, false)
	})

	suite.RunTestCase("FilteredRelationTests/test_with_multiple_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_editor_a": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__icontains": "book", "book__editor_id": s.editorA.ID})),
		}).Filter(orm.KV{"book_editor_a__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_multiple_times", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_title_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__icontains": "alice"})),
		}).Filter(orm.KV{"book_title_alice__isnull": false}).Filter(orm.KV{"book_title_alice__isnull": false}).Distinct()
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_exclude_relation_with_join", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Not(orm.Q(orm.KV{"book__title__icontains": "alice"}))),
		}).Filter(orm.KV{"book_alice__isnull": false}).Distinct()
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author2})
	})

	suite.RunTestCase("FilteredRelationTests/test_with_m2m", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"favorite_books_written_by_jane": orm.NewFilteredRelation("favorite_books", orm.Q(orm.KV{"favorite_books__in": []*Book{s.book2}})),
		}).Filter(orm.KV{"favorite_books_written_by_jane__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_with_m2m_deep", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"favorite_books_written_by_jane": orm.NewFilteredRelation("favorite_books", orm.Q(orm.KV{"favorite_books__author": s.author2})),
		}).Filter(orm.KV{"favorite_books_written_by_jane__title": "The book by Jane B"})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_with_m2m_multijoin", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"favorite_books_written_by_jane": orm.NewFilteredRelation("favorite_books", orm.Q(orm.KV{"favorite_books__author": s.author2})),
		}).Filter(orm.KV{"favorite_books_written_by_jane__editor__name": "b"}).Distinct()
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false}).ValuesListFlat(ctx, "book_alice__title")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{"Poem by Alice"})
	})

	suite.RunTestCase("FilteredRelationTests/test_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false}).Values(ctx)
		ormtest.AssertNoError(t, err)
		want := []map[string]any{
			{"id": s.author1.ID, "name": "Alice", "content_type_id": nil, "object_id": nil},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_extra", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false}).Filter(&orm.ExtraWhere{SQLs: []string{"1 = 1"}})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_union", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsSelectUnion() {
			t.Skip("backend does not support union")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs1 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false})
		qs2 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_jane": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "the book by jane a"})),
		}).Filter(orm.KV{"book_jane__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Union(qs2), []any{s.author1, s.author2}, false)
	})

	suite.RunTestCase("FilteredRelationTests/test_intersection", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs1 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false})
		qs2 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_jane": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "the book by jane a"})),
		}).Filter(orm.KV{"book_jane__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Intersection(qs2), []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_difference", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs1 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false})
		qs2 := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_jane": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "the book by jane a"})),
		}).Filter(orm.KV{"book_jane__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Difference(qs2), []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_select_for_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
				"book_jane": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "the book by jane a"})),
			}).Filter(orm.KV{"book_jane__isnull": false}).SelectForUpdate()
			ormtest.AssertQuerySetEqual(t, txCtx, qs, []any{s.author2})
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("FilteredRelationTests/test_defer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false}).SelectRelated("book_alice").Defer("book_alice__title")
		var titles []string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rows, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range rows {
				c, _ := a.State().GetCachedField("book_alice")
				ba := c.(*Book)
				if ba.State().IsDeferred("title") {
					if err := ba.RefreshFromDB(ctx, db, orm.WithRefreshFields("title")); err != nil {
						return err
					}
				}
				titles = append(titles, ba.Title)
			}
			return nil
		})
		ormtest.AssertValuesEqual(t, titles, []string{"Poem by Alice"})
	})

	suite.RunTestCase("FilteredRelationTests/test_only_not_supported", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false}).SelectRelated("book_alice").Only("book_alice__state")
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), "only() is not supported with FilteredRelation.") {
			t.Fatalf("expected only() error, got: %v", qs.Err())
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_as_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		inner := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_alice": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__iexact": "poem by alice"})),
		}).Filter(orm.KV{"book_alice__isnull": false})
		qs := AuthorObjects(db).Filter(orm.KV{"id__in": inner})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_nested_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_editor_worked_with": orm.NewFilteredRelation("book__editor", orm.Q(orm.KV{"book__title__icontains": "book by"})),
		}).Filter(orm.KV{"book_editor_worked_with__isnull": false}).SelectRelated("book_editor_worked_with").OrderBy("pk", "book_editor_worked_with__pk")

		type pair struct {
			authorPK int64
			editorPK int64
		}
		var got []pair
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			rows, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range rows {
				c, _ := a.State().GetCachedField("book_editor_worked_with")
				got = append(got, pair{a.ID, c.(*Editor).ID})
			}
			return nil
		})
		want := []pair{
			{s.author1.ID, s.editorA.ID},
			{s.author2.ID, s.editorB.ID},
			{s.author2.ID, s.editorB.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_nested_foreign_key_nested_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_editor_worked_with": orm.NewFilteredRelation("book__editor", orm.Q(orm.KV{"book__title__icontains": "book by"})),
		}).Filter(orm.KV{"book_editor_worked_with__isnull": false}).OrderBy("name", "book_editor_worked_with__name").Distinct().Values(ctx, "name", "book_editor_worked_with__name")
		ormtest.AssertNoError(t, err)
		want := []map[string]any{
			{"name": s.author1.Name, "book_editor_worked_with__name": s.editorA.Name},
			{"name": s.author2.Name, "book_editor_worked_with__name": s.editorB.Name},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_nested_foreign_key_filtered_base_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"alice_editors": orm.NewFilteredRelation("book__editor", orm.Q(orm.KV{"name": "Alice"})),
		}).OrderBy("name", "alice_editors__name").Distinct().Values(ctx, "name", "alice_editors__pk")
		ormtest.AssertNoError(t, err)
		want := []map[string]any{
			{"name": s.author1.Name, "alice_editors__pk": s.editorA.ID},
			{"name": s.author2.Name, "alice_editors__pk": nil},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_nested_m2m_filtered", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		got, err := BookObjects(db).Annotate(map[string]orm.Expression{
			"favorite_book": orm.NewFilteredRelation("author__favorite_books", orm.Q(orm.KV{"author__favorite_books__title__icontains": "book by"})),
		}).OrderBy("title", "favorite_book__title").Values(ctx, "title", "favorite_book__pk")
		ormtest.AssertNoError(t, err)
		want := []map[string]any{
			{"title": s.book1.Title, "favorite_book__pk": s.book2.ID},
			{"title": s.book1.Title, "favorite_book__pk": s.book3.ID},
			{"title": s.book4.Title, "favorite_book__pk": s.book2.ID},
			{"title": s.book4.Title, "favorite_book__pk": s.book3.ID},
			{"title": s.book2.Title, "favorite_book__pk": nil},
			{"title": s.book3.Title, "favorite_book__pk": nil},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_nested_chained_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"my_books":             orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__icontains": "book by"})),
			"preferred_by_authors": orm.NewFilteredRelation("my_books__preferred_by_authors", orm.Q(orm.KV{"my_books__preferred_by_authors__name": "Alice"})),
		}).Annotate(map[string]orm.Expression{
			"author":                 orm.F("name"),
			"book_title":             orm.F("my_books__title"),
			"preferred_by_author_pk": orm.F("preferred_by_authors"),
		}).OrderBy("author", "book_title", "preferred_by_author_pk")

		type row struct {
			author string
			title  string
			pk     any
		}
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var got []row
		for _, r := range rows {
			au, _ := r.State().GetAnnotation("author")
			bt, _ := r.State().GetAnnotation("book_title")
			pk, _ := r.State().GetAnnotation("preferred_by_author_pk")
			got = append(got, row{fmt.Sprint(au), fmt.Sprint(bt), pk})
		}
		want := []row{
			{"Alice", "The book by Alice", nil},
			{"Jane", "The book by Jane A", s.author1.ID},
			{"Jane", "The book by Jane B", s.author1.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_three_level_nested_chained_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		borrower, err := BorrowerObjects(db).Create(ctx, orm.KV{"name": "Jenny"})
		ormtest.AssertNoError(t, err)
		_, err = ReservationObjects(db).Create(ctx, orm.KV{"borrower": borrower, "book": s.book1, "state": "stopped"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"my_books":          orm.NewFilteredRelation("book"),
			"my_reserved_books": orm.NewFilteredRelation("my_books__reservation", orm.Q(orm.KV{"my_books__reservation__state": "stopped"})),
			"my_readers":        orm.NewFilteredRelation("my_reserved_books__borrower", orm.Q(orm.KV{"my_reserved_books__borrower": borrower})),
		})
		got, err := qs.Filter(orm.KV{"my_readers": borrower}).ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{"Alice"})
	})

	suite.RunTestCase("FilteredRelationTests/test_deep_nested_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"author_favorite_book_editor": orm.NewFilteredRelation("author__favorite_books__editor", orm.Q(orm.KV{"author__favorite_books__title__icontains": "Jane A"})),
		}).Filter(orm.KV{"author_favorite_book_editor__isnull": false}).SelectRelated("author_favorite_book_editor").OrderBy("pk", "author_favorite_book_editor__pk")

		type pair struct {
			bookPK   int64
			editorPK int64
		}
		var got []pair
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			rows, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range rows {
				c, _ := b.State().GetCachedField("author_favorite_book_editor")
				got = append(got, pair{b.ID, c.(*Editor).ID})
			}
			return nil
		})
		want := []pair{
			{s.book1.ID, s.editorB.ID},
			{s.book4.ID, s.editorB.ID},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("FilteredRelationTests/test_relation_name_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"book_title": orm.NewFilteredRelation("book__title__icontains", orm.Q(orm.KV{"book__title": "Poem by Alice"})),
		})
		msg := "FilteredRelation's relation_name cannot contain lookups (got \"book__title__icontains\")."
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), msg) {
			t.Fatalf("expected %q, got: %v", msg, qs.Err())
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_condition_outside_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"book_editor": orm.NewFilteredRelation("book__editor", orm.Q(orm.KV{"book__author__name__icontains": "book"})),
		})
		msg := "FilteredRelation's condition doesn't support relations outside the \"book__editor\" (got \"book__author__name__icontains\")."
		msgAlt := "FilteredRelation's condition doesn't support relations outside \"book__editor\" (got \"book__author__name__icontains\")."
		if qs.Err() == nil || (!strings.Contains(qs.Err().Error(), msg) && !strings.Contains(qs.Err().Error(), msgAlt)) {
			t.Fatalf("expected outside relation error, got: %v", qs.Err())
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_condition_with_exact_lookup_outside_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_editor": orm.NewFilteredRelation("book__editor", orm.Q(orm.KV{"book__author__name": "book"})),
		}).Filter(orm.KV{"book_editor__isnull": true})
		cnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected count 4, got %d", cnt)
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_condition_with_func_and_lookup_outside_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_editor": orm.NewFilteredRelation("book__editor", orm.Q(orm.KV{
				"book__title": orm.Concat(orm.NewValue("The book by "), orm.F("book__author__name")),
			})),
		}).Filter(orm.KV{"book_editor__isnull": false})
		cnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1, got %d", cnt)
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_condition_deeper_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"book_editor": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__editor__name__icontains": "b"})),
		})
		msg := "FilteredRelation's condition doesn't support nested relations deeper than the relation_name (got \"book__editor__name__icontains\" for \"book\")."
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), msg) {
			t.Fatalf("expected %q, got: %v", msg, qs.Err())
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_condition_deeper_relation_name_implicit_exact", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"book_editor": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__editor__name": "b"})),
		})
		msg := "FilteredRelation's condition doesn't support nested relations deeper than the relation_name (got \"book__editor__name\" for \"book\")."
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), msg) {
			t.Fatalf("expected %q, got: %v", msg, qs.Err())
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_with_empty_relation_name_error", func(t *testing.T, tc *ormtest.TestCase) {
		fr := orm.NewFilteredRelationAny("", orm.Q(orm.KV{"blank": ""}))
		if fr.Err == nil || !strings.Contains(fr.Err.Error(), "relation_name cannot be empty.") {
			t.Fatalf("expected relation_name empty error, got: %v", fr.Err)
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_with_condition_as_expression_error", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"book__title__iexact": "poem by alice"}), orm.NewValue(true))}, orm.NewValue(false), nil)
		fr := orm.NewFilteredRelationAny("book", expr)
		if fr.Err == nil || !strings.Contains(fr.Err.Error(), "condition argument must be a Q() instance.") {
			t.Fatalf("expected Q() instance error, got: %v", fr.Err)
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_with_prefetch_related", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_title_contains_b": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title__icontains": "b"})),
		}).Filter(orm.KV{"book_title_contains_b__isnull": false})
		for _, path := range []string{"book_title_contains_b", "book_title_contains_b__editor"} {
			pqs := qs.PrefetchRelated(path)
			if pqs.Err() == nil || !strings.Contains(pqs.Err().Error(), "prefetch_related() is not supported with FilteredRelation.") {
				t.Fatalf("expected prefetch_related error for %q, got: %v", path, pqs.Err())
			}
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_with_generic_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"generic_authored_book": orm.NewFilteredRelation("generic_author", orm.Q(orm.KV{"generic_author__isnull": false})),
		}).Filter(orm.KV{"generic_authored_book__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.book1})
	})

	suite.RunTestCase("FilteredRelationTests/test_eq", func(t *testing.T, tc *ormtest.TestCase) {
		fr1 := orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title": "b"}))
		fr2 := orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title": "b"}))
		if !fr1.Equal(fr2) {
			t.Fatalf("expected FilteredRelation equality")
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"the_book": orm.NewFilteredRelation("book", orm.Q(orm.NewValue(false))),
		}).Filter(orm.KV{"the_book__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_expression_outside_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"book_editor": orm.NewFilteredRelation("book__editor", orm.Q(
				orm.Exact(orm.F("book__author__name"), "Alice"),
				orm.NewValue(true),
				orm.KV{"book__title__startswith": "Poem"},
			)),
		}).Filter(orm.KV{"book_editor__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_with_case", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"alice_author": orm.NewFilteredRelation("author", orm.Q(
				orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"author__name": "Alice"}), orm.NewValue(true))}, orm.NewValue(false), nil),
			)),
		}).Filter(orm.KV{"alice_author__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.book1, s.book4}, false)
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_outside_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		tests := []*orm.QNode{
			orm.Q(orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"book__author__name": "Alice"}), orm.NewValue(true))}, orm.NewValue(false), nil)),
			orm.Q(orm.NewExpressionWrapper(
				orm.Q(orm.NewValue(true), orm.Exact(orm.F("book__author__name"), "Alice")),
				orm.NewBooleanField(""),
			)),
		}
		for _, cond := range tests {
			qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
				"book_editor": orm.NewFilteredRelation("book__editor", cond),
			}).Filter(orm.KV{"book_editor__isnull": true})
			ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author2, s.author2}, false)
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_with_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		lookups := []*orm.QNode{
			orm.Q(orm.KV{"book__title__istartswith": "poem"}),
			orm.Q(orm.IStartsWith(orm.F("book__title"), "poem")),
		}
		for _, cond := range lookups {
			qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
				"poem_book": orm.NewFilteredRelation("book", cond),
			}).Filter(orm.KV{"poem_book__isnull": false})
			ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
		}
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_with_expressionwrapper", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"poem_book": orm.NewFilteredRelation("book", orm.Q(
				orm.NewExpressionWrapper(
					orm.Q(orm.Exact(orm.F("book__title"), "Poem by Alice")),
					orm.NewBooleanField(""),
				),
			)),
		}).Filter(orm.KV{"poem_book__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.author1})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_with_multiple_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"my_books": orm.NewFilteredRelation("book__author", orm.Q(
				orm.Exact(orm.F("book__author__name"), orm.F("book__author__name")),
			)),
		}).Filter(orm.KV{"my_books__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_rhs_contains_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"rel": orm.NewFilteredRelation("editor", orm.Q(orm.KV{"id": orm.NewValue(1).Mul(orm.F("number_editor"))})),
		}).Filter(orm.KV{"rel__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_rhs_startswith_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"rel": orm.NewFilteredRelation("editor", orm.Q(orm.KV{"id": orm.NewValue(1).Mul(orm.F("editor_number"))})),
		}).Filter(orm.KV{"rel__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_lhs_startswith_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"rel": orm.NewFilteredRelation("editor", orm.Q(orm.KV{"editor_number__gt": 1})),
		}).Filter(orm.KV{"rel__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_lhs_contains_relation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedFilteredRelationData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"rel": orm.NewFilteredRelation("editor", orm.Q(orm.KV{"number_editor__gt": 1})),
		}).Filter(orm.KV{"rel__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("FilteredRelationTests/test_conditional_expression_does_not_support_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"poem_book": orm.NewFilteredRelation("book", orm.Q(orm.KV{
				"book__in": BookObjects(db).Filter(orm.KV{"title__istartswith": "a"}),
			})),
		})
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), "Passing a QuerySet within a FilteredRelation is not supported.") {
			t.Fatalf("expected queryset error, got: %v", qs.Err())
		}
	})

	// FilteredRelationAggregationTests (4 tests)
	suite.RunTestCase("FilteredRelationAggregationTests/test_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationAggData(t, ctx, db)

		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"is_reserved_or_rented_by": orm.NewCase(
				[]*orm.When{
					orm.NewWhen(orm.Q(orm.KV{"reservation__state": "new"}), orm.F("reservation__borrower__pk")),
					orm.NewWhen(orm.Q(orm.KV{"rental_session__state": "new"}), orm.F("rental_session__borrower__pk")),
				},
				nil,
				nil,
			),
		}).Filter(
			orm.Q(orm.KV{"is_reserved_or_rented_by": s.borrower1.ID}).Or(orm.Q(orm.KV{"state": "available"})),
		).Distinct()
		cnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1, got %d", cnt)
		}
		vals, err := qs.Annotate(map[string]orm.Expression{"total": orm.Count("pk")}).Values(ctx, "total")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vals, []map[string]any{{"total": int64(4)}})

		qsFR := BookObjects(db).Annotate(map[string]orm.Expression{
			"active_reservations": orm.NewFilteredRelation("reservation", orm.Q(orm.KV{
				"reservation__state":    "new",
				"reservation__borrower": s.borrower1,
			})),
		}).Annotate(map[string]orm.Expression{
			"active_rental_sessions": orm.NewFilteredRelation("rental_session", orm.Q(orm.KV{
				"rental_session__state":    "new",
				"rental_session__borrower": s.borrower1,
			})),
		}).Filter(
			orm.Q(orm.KV{"active_reservations__isnull": false}).
				Or(orm.Q(orm.KV{"active_rental_sessions__isnull": false})).
				Or(orm.Q(orm.KV{"state": "available"})),
		).Distinct()
		cntFR, err := qsFR.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cntFR != 1 {
			t.Fatalf("expected count 1, got %d", cntFR)
		}
		valsFR, err := qsFR.Annotate(map[string]orm.Expression{"total": orm.Count("pk")}).Values(ctx, "total")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, valsFR, []map[string]any{{"total": int64(1)}})
	})

	suite.RunTestCase("FilteredRelationAggregationTests/test_condition_spans_join", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationAggData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"contains_editor_author": orm.NewFilteredRelation("author", orm.Q(orm.KV{"author__name__icontains": orm.F("editor__name")})),
		}).Filter(orm.KV{"contains_editor_author__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.book1})
	})

	suite.RunTestCase("FilteredRelationAggregationTests/test_condition_spans_join_chained", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationAggData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"contains_editor_author":     orm.NewFilteredRelation("author", orm.Q(orm.KV{"author__name__icontains": orm.F("editor__name")})),
			"contains_editor_author_ref": orm.NewFilteredRelation("author", orm.Q(orm.KV{"author__name": orm.F("contains_editor_author__name")})),
		}).Filter(orm.KV{"contains_editor_author_ref__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.book1})
	})

	suite.RunTestCase("FilteredRelationAggregationTests/test_condition_self_ref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedFilteredRelationAggData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{
			"contains_author": orm.NewFilteredRelation("author", orm.Q(orm.KV{"title__icontains": orm.F("author__name")})),
		}).Filter(orm.KV{"contains_author__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{s.book1})
	})

	// FilteredRelationAnalyticalAggregationTests (1 test)
	suite.RunTestCase("FilteredRelationAnalyticalAggregationTests/test_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Author"})
		ormtest.AssertNoError(t, err)
		editor, err := EditorObjects(db).Create(ctx, orm.KV{"name": "Editor"})
		ormtest.AssertNoError(t, err)
		book1, err := BookObjects(db).Create(ctx, orm.KV{"title": "Poem by Alice", "editor": editor, "author": author})
		ormtest.AssertNoError(t, err)
		book2, err := BookObjects(db).Create(ctx, orm.KV{"title": "The book by Jane A", "editor": editor, "author": author})
		ormtest.AssertNoError(t, err)
		book3, err := BookObjects(db).Create(ctx, orm.KV{"title": "The book by Jane B", "editor": editor, "author": author})
		ormtest.AssertNoError(t, err)
		seller1, err := SellerObjects(db).Create(ctx, orm.KV{"name": "Seller 1"})
		ormtest.AssertNoError(t, err)
		seller2, err := SellerObjects(db).Create(ctx, orm.KV{"name": "Seller 2"})
		ormtest.AssertNoError(t, err)
		usd, err := CurrencyObjects(db).Create(ctx, orm.KV{"currency": "USD"})
		ormtest.AssertNoError(t, err)
		eur, err := CurrencyObjects(db).Create(ctx, orm.KV{"currency": "EUR"})
		ormtest.AssertNoError(t, err)
		salesDate1 := types.Date{Year: 2020, Month: 7, Day: 6}
		salesDate2 := types.Date{Year: 2020, Month: 7, Day: 7}

		_, err = ExchangeRateObjects(db).BulkCreate(ctx, []*ExchangeRate{
			{RateDate: salesDate1, FromCurrencyID: usd.ID, ToCurrencyID: eur.ID, Rate: mustDec("0.40")},
			{RateDate: salesDate1, FromCurrencyID: eur.ID, ToCurrencyID: usd.ID, Rate: mustDec("1.60")},
			{RateDate: salesDate2, FromCurrencyID: usd.ID, ToCurrencyID: eur.ID, Rate: mustDec("0.50")},
			{RateDate: salesDate2, FromCurrencyID: eur.ID, ToCurrencyID: usd.ID, Rate: mustDec("1.50")},
			{RateDate: salesDate2, FromCurrencyID: usd.ID, ToCurrencyID: usd.ID, Rate: mustDec("1.00")},
		})
		ormtest.AssertNoError(t, err)
		_, err = BookDailySalesObjects(db).BulkCreate(ctx, []*BookDailySales{
			{BookID: book1.ID, SaleDate: salesDate1, CurrencyID: usd.ID, Sales: mustDec("100.00"), SellerID: seller1.ID},
			{BookID: book2.ID, SaleDate: salesDate1, CurrencyID: eur.ID, Sales: mustDec("200.00"), SellerID: seller1.ID},
			{BookID: book1.ID, SaleDate: salesDate2, CurrencyID: usd.ID, Sales: mustDec("50.00"), SellerID: seller2.ID},
			{BookID: book2.ID, SaleDate: salesDate2, CurrencyID: eur.ID, Sales: mustDec("100.00"), SellerID: seller2.ID},
		})
		ormtest.AssertNoError(t, err)

		tests := []*orm.QNode{
			orm.Q(orm.KV{"daily_sales__sale_date__gte": salesDate2}),
			orm.Not(orm.Q(orm.KV{"daily_sales__seller": seller1})),
		}
		for _, cond := range tests {
			qs := BookObjects(db).Annotate(map[string]orm.Expression{
				"recent_sales": orm.NewFilteredRelation("daily_sales", cond),
				"recent_sales_rates": orm.NewFilteredRelation("recent_sales__currency__rates_from", orm.Q(orm.KV{
					"recent_sales__currency__rates_from__rate_date":   orm.F("recent_sales__sale_date"),
					"recent_sales__currency__rates_from__to_currency": usd,
				})),
			}).Annotate(map[string]orm.Expression{
				"sales_sum": orm.Sum(
					orm.F("recent_sales__sales").Mul(orm.F("recent_sales_rates__rate")),
					orm.WithAggOutputField(orm.NewDecimalField("", 10, 2)),
				),
			}).OrderBy(orm.NewOrderBy(orm.F("sales_sum"), true, orm.WithNullsLast()))
			got, err := qs.Values(ctx, "title", "sales_sum")
			ormtest.AssertNoError(t, err)
			if len(got) != 3 {
				t.Fatalf("expected 3 rows, got %d: %+v", len(got), got)
			}
			d0, err0 := types.ParseDecimal(fmt.Sprint(got[0]["sales_sum"]))
			d1, err1 := types.ParseDecimal(fmt.Sprint(got[1]["sales_sum"]))
			if got[0]["title"] != book2.Title || err0 != nil || d0.Cmp(mustDec("150.00")) != 0 {
				t.Fatalf("unexpected row 0: %+v", got[0])
			}
			if got[1]["title"] != book1.Title || err1 != nil || d1.Cmp(mustDec("50.00")) != 0 {
				t.Fatalf("unexpected row 1: %+v", got[1])
			}
			if got[2]["title"] != book3.Title || got[2]["sales_sum"] != nil {
				t.Fatalf("unexpected row 2: %+v", got[2])
			}
		}
	})
}
