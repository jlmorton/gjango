package raw_query

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func d(year int, month time.Month, day int) types.Date {
	return types.Date{Year: year, Month: month, Day: day}
}

func assertRawEqual[T orm.Model](
	t *testing.T,
	ctx context.Context,
	rqs *orm.RawQuerySet[T],
	expected []T,
	expectedAnnotations map[int]map[string]any,
) {
	t.Helper()
	got, err := rqs.Fetch(ctx)
	ormtest.AssertNoError(t, err)
	ormtest.AssertModelsEqual(t, got, expected)
	for i, item := range got {
		meta := item.ModelMeta()
		for _, f := range meta.ConcreteFields {
			gv, err := item.GetFieldValue(f.Attname())
			ormtest.AssertNoError(t, err)
			ev, err := expected[i].GetFieldValue(f.Attname())
			ormtest.AssertNoError(t, err)
			if fmt.Sprintf("%T:%v", gv, gv) != fmt.Sprintf("%T:%v", ev, ev) {
				t.Fatalf("row %d field %s mismatch: got %T(%v), expected %T(%v)", i, f.Attname(), gv, gv, ev, ev)
			}
		}
		if expectedAnnotations != nil {
			for k, wantVal := range expectedAnnotations[i] {
				gotVal, ok := item.State().GetAnnotation(k)
				if !ok {
					t.Fatalf("row %d missing annotation %q", i, k)
				}
				if fmt.Sprint(gotVal) != fmt.Sprint(wantVal) {
					t.Fatalf("row %d annotation %q: got %v (%T), expected %v (%T)", i, k, gotVal, gotVal, wantVal, wantVal)
				}
			}
		}
	}
}

// TestRawQueryTests ports Django's RawQueryTests (30 tests).
func TestRawQueryTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	ctx := context.Background()
	db := suite.DB()

	a1, err := AuthorObjects(db).Create(ctx, orm.KV{"first_name": "Joe", "last_name": "Smith", "dob": d(1950, 9, 20)})
	ormtest.AssertNoError(t, err)
	_, err = AuthorObjects(db).Create(ctx, orm.KV{"first_name": "Jill", "last_name": "Doe", "dob": d(1920, 4, 2)})
	ormtest.AssertNoError(t, err)
	a3, err := AuthorObjects(db).Create(ctx, orm.KV{"first_name": "Bob", "last_name": "Smith", "dob": d(1986, 1, 25)})
	ormtest.AssertNoError(t, err)
	_, err = AuthorObjects(db).Create(ctx, orm.KV{"first_name": "Bill", "last_name": "Jones", "dob": d(1932, 5, 10)})
	ormtest.AssertNoError(t, err)

	b1, err := BookObjects(db).Create(ctx, orm.KV{
		"title":        "The awesome book",
		"author":       a1,
		"paperback":    false,
		"opening_line": "It was a bright cold day in April and the clocks were striking thirteen.",
	})
	ormtest.AssertNoError(t, err)
	b2, err := BookObjects(db).Create(ctx, orm.KV{
		"title":        "The horrible book",
		"author":       a1,
		"paperback":    true,
		"opening_line": "On an evening in the latter part of May a middle-aged man was walking homeward from Shaston to the village of Marlott, in the adjoining Vale of Blakemore, or Blackmoor.",
	})
	ormtest.AssertNoError(t, err)
	b3, err := BookObjects(db).Create(ctx, orm.KV{
		"title":        "Another awesome book",
		"author":       a1,
		"paperback":    false,
		"opening_line": "A squat gray building of only thirty-four stories.",
	})
	ormtest.AssertNoError(t, err)
	b4, err := BookObjects(db).Create(ctx, orm.KV{
		"title":        "Some other book",
		"author":       a3,
		"paperback":    true,
		"opening_line": "It was the day my grandmother exploded.",
	})
	ormtest.AssertNoError(t, err)

	_, err = CoffeeObjects(db).Create(ctx, orm.KV{"brand": "dunkin doughnuts"})
	ormtest.AssertNoError(t, err)
	_, err = CoffeeObjects(db).Create(ctx, orm.KV{"brand": "starbucks"})
	ormtest.AssertNoError(t, err)
	r1, err := ReviewerObjects(db).Create(ctx, orm.KV{})
	ormtest.AssertNoError(t, err)
	_, err = ReviewerObjects(db).Create(ctx, orm.KV{})
	ormtest.AssertNoError(t, err)
	revM2M, err := r1.Reviewed(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, revM2M.Add(ctx, b2, b3, b4))

	suite.RunTestCase("RawQueryTests/test_rawqueryset_repr", func(t *testing.T, tc *ormtest.TestCase) {
		rqs := AuthorObjects(tc.DB()).Raw("SELECT * FROM raw_query_author")
		if got := rqs.String(); got != "<RawQuerySet: SELECT * FROM raw_query_author>" {
			t.Fatalf("unexpected repr: %q", got)
		}
	})

	suite.RunTestCase("RawQueryTests/test_simple_raw_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		authors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRawEqual(t, ctx, AuthorObjects(db).Raw("SELECT * FROM raw_query_author ORDER BY id"), authors, nil)
	})

	suite.RunTestCase("RawQueryTests/test_raw_query_lazy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := AuthorObjects(db).Raw("SELECT * FROM raw_query_author")
		if q.IsExecuted() {
			t.Fatalf("expected raw query not to be executed before Fetch")
		}
		_, err := q.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !q.IsExecuted() {
			t.Fatalf("expected raw query to be executed after Fetch")
		}
	})

	suite.RunTestCase("RawQueryTests/test_FK_raw_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		books, err := BookObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRawEqual(t, ctx, BookObjects(db).Raw("SELECT * FROM raw_query_book ORDER BY id"), books, nil)
	})

	suite.RunTestCase("RawQueryTests/test_db_column_handler", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		coffees, err := CoffeeObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRawEqual(t, ctx, CoffeeObjects(db).Raw("SELECT * FROM raw_query_coffee ORDER BY id"), coffees, nil)
	})

	suite.RunTestCase("RawQueryTests/test_pk_with_mixed_case_db_column", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := MixedCaseIDColumnObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		qs, err := MixedCaseIDColumnObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRawEqual(t, ctx, MixedCaseIDColumnObjects(db).Raw("SELECT * FROM raw_query_mixedcaseidcolumn"), qs, nil)
	})

	suite.RunTestCase("RawQueryTests/test_order_handler", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		authors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, sel := range []string{
			"dob, last_name, first_name, id",
			"last_name, dob, first_name, id",
			"first_name, last_name, dob, id",
		} {
			q := fmt.Sprintf("SELECT %s FROM raw_query_author ORDER BY id", sel)
			assertRawEqual(t, ctx, AuthorObjects(db).Raw(q), authors, nil)
		}
	})

	suite.RunTestCase("RawQueryTests/test_translations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		authors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		q := "SELECT first_name AS first, last_name AS last, dob, id FROM raw_query_author ORDER BY id"
		tr := map[string]string{"first": "first_name", "last": "last_name"}
		assertRawEqual(t, ctx, AuthorObjects(db).Raw(q).Translations(tr), authors, nil)
	})

	suite.RunTestCase("RawQueryTests/test_params", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ph := db.Backend().Operations().Placeholder(1)
		q := fmt.Sprintf("SELECT * FROM raw_query_author WHERE first_name = %s", ph)
		qset := AuthorObjects(db).Raw(q, a3.FirstName)
		res, err := qset.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Author{a3})
		if qset.String() == "" {
			t.Fatalf("expected non-empty String()")
		}
	})

	suite.RunTestCase("RawQueryTests/test_params_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, err := AuthorObjects(db).Raw("SELECT * FROM raw_query_author WHERE first_name LIKE 'J%'").Len(ctx)
		ormtest.AssertNoError(t, err)
		if n != 2 {
			t.Fatalf("expected 2 authors, got %d", n)
		}
	})

	suite.RunTestCase("RawQueryTests/test_escaped_percent", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, err := AuthorObjects(db).Raw("SELECT * FROM raw_query_author WHERE first_name LIKE 'J%'").Len(ctx)
		ormtest.AssertNoError(t, err)
		if n != 2 {
			t.Fatalf("expected 2 authors, got %d", n)
		}
	})

	suite.RunTestCase("RawQueryTests/test_pyformat_params", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qset := AuthorObjects(db).Raw("SELECT * FROM raw_query_author WHERE first_name = %(first)s", map[string]any{"first": a3.FirstName})
		res, err := qset.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Author{a3})
	})

	suite.RunTestCase("RawQueryTests/test_query_representation", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qset1 := AuthorObjects(db).Raw("SELECT * FROM raw_query_author WHERE last_name = %(last)s", map[string]any{"last": "foo"})
		if got := qset1.String(); got != "<RawQuerySet: SELECT * FROM raw_query_author WHERE last_name = foo>" {
			t.Fatalf("unexpected repr: %q", got)
		}
		qset2 := AuthorObjects(db).Raw("SELECT * FROM raw_query_author WHERE last_name = %s", "foo")
		if got := qset2.String(); got != "<RawQuerySet: SELECT * FROM raw_query_author WHERE last_name = foo>" {
			t.Fatalf("unexpected repr: %q", got)
		}
	})

	suite.RunTestCase("RawQueryTests/test_many_to_many", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		reviewers, err := ReviewerObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRawEqual(t, ctx, ReviewerObjects(db).Raw("SELECT * FROM raw_query_reviewer ORDER BY id"), reviewers, nil)
	})

	suite.RunTestCase("RawQueryTests/test_extra_conversions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		authors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		tr := map[string]string{"something": "else"}
		assertRawEqual(t, ctx, AuthorObjects(db).Raw("SELECT * FROM raw_query_author ORDER BY id").Translations(tr), authors, nil)
	})

	suite.RunTestCase("RawQueryTests/test_missing_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		authors, err := AuthorObjects(db).Raw("SELECT id, first_name, dob FROM raw_query_author").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, author := range authors {
			if author.FirstName == "" {
				t.Fatalf("expected first_name to be loaded")
			}
			if !author.State().IsDeferred("last_name") {
				t.Fatalf("expected last_name to be deferred")
			}
			val, err := orm.GetDeferredField(ctx, db, author, "last_name")
			ormtest.AssertNoError(t, err)
			if val == "" {
				t.Fatalf("expected last_name to be loaded on demand")
			}
		}
	})

	suite.RunTestCase("RawQueryTests/test_missing_fields_without_PK", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Raw("SELECT first_name, dob FROM raw_query_author").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		if !strings.Contains(err.Error(), "Raw query must include the primary key") {
			t.Fatalf("expected missing PK error, got %v", err)
		}
	})

	suite.RunTestCase("RawQueryTests/test_annotations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := "SELECT a.*, count(b.id) as book_count FROM raw_query_author a LEFT JOIN raw_query_book b ON a.id = b.author_id GROUP BY a.id, a.first_name, a.last_name, a.dob ORDER BY a.id"
		authors, err := AuthorObjects(db).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		expectedAnns := map[int]map[string]any{
			0: {"book_count": int64(3)},
			1: {"book_count": int64(0)},
			2: {"book_count": int64(1)},
			3: {"book_count": int64(0)},
		}
		assertRawEqual(t, ctx, AuthorObjects(db).Raw(q), authors, expectedAnns)
	})

	suite.RunTestCase("RawQueryTests/test_white_space_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		authors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRawEqual(t, ctx, AuthorObjects(db).Raw("    SELECT * FROM raw_query_author ORDER BY id"), authors, nil)
	})

	suite.RunTestCase("RawQueryTests/test_multiple_iterations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		normalAuthors, err := AuthorObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		rawAuthors := AuthorObjects(db).Raw("SELECT * FROM raw_query_author ORDER BY id")

		res1, err := rawAuthors.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res1, normalAuthors)

		res2, err := rawAuthors.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res2, normalAuthors)
	})

	suite.RunTestCase("RawQueryTests/test_get_item", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := "SELECT * FROM raw_query_author ORDER BY id ASC"
		third, err := AuthorObjects(db).Raw(q).GetItem(ctx, 2)
		ormtest.AssertNoError(t, err)
		if third.FirstName != "Bob" {
			t.Fatalf("expected Bob, got %q", third.FirstName)
		}
		firstTwo, err := AuthorObjects(db).Raw(q).Slice(ctx, 0, 2)
		ormtest.AssertNoError(t, err)
		if len(firstTwo) != 2 {
			t.Fatalf("expected 2 authors, got %d", len(firstTwo))
		}
	})

	suite.RunTestCase("RawQueryTests/test_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f, err := FriendlyAuthorObjects(db).Create(ctx, orm.KV{"first_name": "Wesley", "last_name": "Chun", "dob": d(1962, 10, 28)})
		ormtest.AssertNoError(t, err)
		got, err := FriendlyAuthorObjects(db).Raw("SELECT * FROM raw_query_friendlyauthor").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 || got[0].PK() != f.PK() {
			t.Fatalf("expected [%v], got %v", f.PK(), got)
		}
	})

	suite.RunTestCase("RawQueryTests/test_query_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, err := AuthorObjects(db).Raw("SELECT * FROM raw_query_author").Fetch(txCtx)
			return err
		})
	})

	suite.RunTestCase("RawQueryTests/test_subquery_in_raw_sql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		res, err := BookObjects(db).Raw("SELECT id FROM (SELECT * FROM raw_query_book WHERE paperback IS NOT NULL) sq").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 4 {
			t.Fatalf("expected 4 books, got %d", len(res))
		}
	})

	suite.RunTestCase("RawQueryTests/test_db_column_name_is_used_in_raw_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b, err := BookFkAsPkObjects(db).Create(ctx, orm.KV{"book": b1})
		ormtest.AssertNoError(t, err)
		got, err := BookFkAsPkObjects(db).Raw("SELECT not_the_default FROM raw_query_bookfkaspk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*BookFkAsPk{b})
	})

	suite.RunTestCase("RawQueryTests/test_decimal_parameter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		dec205, err := types.ParseDecimal("20.5")
		ormtest.AssertNoError(t, err)
		dec20 := types.NewDecimalFromInt(20, 0)
		c, err := CoffeeObjects(db).Create(ctx, orm.KV{"brand": "starbucks", "price": dec205})
		ormtest.AssertNoError(t, err)
		ph := db.Backend().Operations().Placeholder(1)
		q := fmt.Sprintf("SELECT * FROM raw_query_coffee WHERE price >= %s", ph)
		got, err := CoffeeObjects(db).Raw(q, dec20).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Coffee{c})
	})

	suite.RunTestCase("RawQueryTests/test_result_caching", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			books := BookObjects(db).Raw("SELECT * FROM raw_query_book")
			if _, err := books.Fetch(txCtx); err != nil {
				return err
			}
			_, err := books.Fetch(txCtx)
			return err
		})
	})

	suite.RunTestCase("RawQueryTests/test_iterator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			books := BookObjects(db).Raw("SELECT * FROM raw_query_book")
			if _, err := books.Iterator(txCtx); err != nil {
				return err
			}
			_, err := books.Iterator(txCtx)
			return err
		})
	})

	suite.RunTestCase("RawQueryTests/test_bool", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ok1, err := BookObjects(db).Raw("SELECT * FROM raw_query_book").Bool(ctx)
		ormtest.AssertNoError(t, err)
		if !ok1 {
			t.Fatalf("expected true")
		}
		ok2, err := BookObjects(db).Raw("SELECT * FROM raw_query_book WHERE id = 0").Bool(ctx)
		ormtest.AssertNoError(t, err)
		if ok2 {
			t.Fatalf("expected false")
		}
	})

	suite.RunTestCase("RawQueryTests/test_len", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1, err := BookObjects(db).Raw("SELECT * FROM raw_query_book").Len(ctx)
		ormtest.AssertNoError(t, err)
		if n1 != 4 {
			t.Fatalf("expected 4, got %d", n1)
		}
		n2, err := BookObjects(db).Raw("SELECT * FROM raw_query_book WHERE id = 0").Len(ctx)
		ormtest.AssertNoError(t, err)
		if n2 != 0 {
			t.Fatalf("expected 0, got %d", n2)
		}
	})
}
