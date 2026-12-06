package db_functions

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestText(t *testing.T) {
	suite := newDBFunctionsSuite(t)

	// --- ChrTests (4) ---

	suite.RunTestCase("ChrTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		rhonda, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"first_initial": orm.Left("name", 1)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Filter(orm.KV{"first_initial": orm.Chr(int('J'))}), []int64{john.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Exclude(orm.KV{"first_initial": orm.Chr(int('J'))}), []int64{elena.ID, rhonda.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	suite.RunTestCase("ChrTests/test_non_ascii", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		rhonda, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"first_initial": orm.Left("name", 1)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Filter(orm.KV{"first_initial": orm.Chr(int('É'))}), []int64{elena.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Exclude(orm.KV{"first_initial": orm.Chr(int('É'))}), []int64{john.ID, rhonda.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	suite.RunTestCase("ChrTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		rhonda, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_code_point": orm.Ord("name")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Filter(orm.KV{"name_code_point__chr": orm.Chr(int('J'))}), []int64{john.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Exclude(orm.KV{"name_code_point__chr": orm.Chr(int('J'))}), []int64{elena.ID, rhonda.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	suite.RunTestCase("ChrTests/test_annotate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"first_initial": orm.Left("name", 1),
			"initial_chr":   orm.Chr(int('J')),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Filter(orm.KV{"first_initial": orm.F("initial_chr")}), []int64{john.ID}, func(a *Author) int64 { return a.ID })
	})

	// --- ConcatTests (8) ---

	suite.RunTestCase("ConcatTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Jayden"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj", "goes_by": "John"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Margaret", "goes_by": "Maggie"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "adnohR"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"joined": orm.Concat("alias", "goes_by")}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"", "smithjJohn", "Maggie", "adnohR"}, func(a *Author) string {
			return annStr(t, a, "joined")
		})
	})

	suite.RunTestCase("ConcatTests/test_gt_two_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"joined": orm.Concat("alias")}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		assertErrorContains(t, err, "Concat must take at least two expressions")
	})

	suite.RunTestCase("ConcatTests/test_many", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Jayden"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj", "goes_by": "John"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Margaret", "goes_by": "Maggie"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "adnohR"})
		ormtest.AssertNoError(t, err)

		c := orm.Concat("name", orm.NewValue(" ("), "goes_by", orm.NewValue(")"))
		c.OutputField = orm.NewCharField("")
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"joined": c}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{
			"Jayden ()",
			"John Smith (John)",
			"Margaret (Maggie)",
			"Rhonda ()",
		}, func(a *Author) string { return annStr(t, a, "joined") })
	})

	suite.RunTestCase("ConcatTests/test_mixed_char_text", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		lorem := "\n    Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod\n    tempor incididunt ut labore et dolore magna aliqua."
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "The Title", "text": lorem, "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		c1 := orm.Concat("title", orm.NewValue(" - "), "text")
		c1.OutputField = orm.NewTextField("")
		ar1, err := ArticleObjects(db).Annotate(map[string]orm.Expression{"title_text": c1}).Get(ctx, orm.KV{"title": "The Title"})
		ormtest.AssertNoError(t, err)
		if got := annStr(t, ar1, "title_text"); got != ar1.Title+" - "+ar1.Text {
			t.Fatalf("title_text = %q, want %q", got, ar1.Title+" - "+ar1.Text)
		}

		c2 := orm.Concat("title", orm.NewValue(" - "), "text")
		c2.OutputField = orm.NewTextField("")
		ar2, err := ArticleObjects(db).Annotate(map[string]orm.Expression{"title_text": orm.Upper(c2)}).Get(ctx, orm.KV{"title": "The Title"})
		ormtest.AssertNoError(t, err)
		want := strings.ToUpper(ar2.Title + " - " + ar2.Text)
		if got := annStr(t, ar2, "title_text"); got != want {
			t.Fatalf("upper(title_text) = %q, want %q", got, want)
		}
	})

	suite.RunTestCase("ConcatTests/test_coalesce_idempotent", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		v := db.Backend().Vendor()
		if v != "sqlite" && v != "postgresql" {
			t.Skip("SQLite and PostgreSQL specific implementation detail.")
		}
		pair := orm.ConcatPair(orm.NewValue("a"), orm.NewValue("b"))
		if len(pair.Expressions) != 2 {
			t.Fatalf("len(pair.Expressions) = %d, want 2", len(pair.Expressions))
		}
		q := orm.NewQuery(AuthorMeta)
		_ = q.AddAnnotation("p", pair)
		sql1, p1, err := orm.NewSQLCompiler(q, db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		sql2, p2, err := orm.NewSQLCompiler(q, db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if sql1 != sql2 || len(p1) != len(p2) || len(pair.Expressions) != 2 {
			t.Fatalf("ConcatPair compilation not idempotent: %q vs %q", sql1, sql2)
		}
	})

	suite.RunTestCase("ConcatTests/test_sql_generation_idempotency", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"description": orm.Concat("title", orm.NewValue(": "), "summary"),
		})
		sql1, p1, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		sql2, p2, err := orm.NewSQLCompiler(qs.All().RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if sql1 != sql2 || len(p1) != len(p2) {
			t.Fatalf("SQL generation not idempotent:\n%s\nvs\n%s", sql1, sql2)
		}
	})

	suite.RunTestCase("ConcatTests/test_concat_non_str", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "The Name", "age": 42})
		ormtest.AssertNoError(t, err)

		c := orm.Concat("name", orm.NewValue(":"), "alias", orm.NewValue(":"), "age")
		c.OutputField = orm.NewTextField("")
		var author *Author
		var getErr error
		queries := ormtest.CaptureQueries(t, db, func() {
			author, getErr = AuthorObjects(db).Annotate(map[string]orm.Expression{"name_text": c}).Get(ctx)
		})
		ormtest.AssertNoError(t, getErr)
		if got := annStr(t, author, "name_text"); got != "The Name::42" {
			t.Fatalf("name_text = %q, want \"The Name::42\"", got)
		}
		if len(queries) != 1 {
			t.Fatalf("num queries = %d, want 1", len(queries))
		}
		wantCasts := 0
		if db.Backend().Vendor() == "postgresql" {
			wantCasts = 1
		}
		if gotCasts := strings.Count(queries[0].SQL, "::text"); gotCasts != wantCasts {
			t.Fatalf("count(::text) = %d, want %d; SQL=%s", gotCasts, wantCasts, queries[0].SQL)
		}
	})

	suite.RunTestCase("ConcatTests/test_equal", func(t *testing.T, tc *ormtest.TestCase) {
		c1 := orm.Concat("foo", "bar")
		c1.OutputField = orm.NewTextField("")
		c2 := orm.Concat("foo", "bar")
		c2.OutputField = orm.NewTextField("")
		c3 := orm.Concat("foo", "bar")
		c3.OutputField = orm.NewCharField("")
		c4 := orm.Concat("bar", "foo")
		c4.OutputField = orm.NewTextField("")

		if !c1.Equal(c2) {
			t.Fatal("expected c1 == c2")
		}
		if c1.Equal(c3) {
			t.Fatal("expected c1 != c3 (TextField vs CharField)")
		}
		if c1.Equal(c4) {
			t.Fatal("expected c1 != c4 (foo, bar vs bar, foo)")
		}
	})

	// --- LeftTests (3) ---

	suite.RunTestCase("LeftTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Left("name", 5)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"John ", "Rhond"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
		_, err = AuthorObjects(db).Filter(orm.KV{"alias__isnull": true}).Update(ctx, orm.KV{"alias": orm.Lower(orm.Left("name", 2))})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"smithj", "rh"}, func(a *Author) string {
			return a.Alias.V
		})
	})

	suite.RunTestCase("LeftTests/test_invalid_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"raises": orm.Left("name", 0)}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		assertErrorContains(t, err, "'length' must be greater than 0")
	})

	suite.RunTestCase("LeftTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		v := orm.NewValue(3)
		v.OutputField = orm.NewIntegerField("")
		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Left("name", v)}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, []string{"Joh", "Rho"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
	})

	// --- LengthTests (3) ---

	suite.RunTestCase("LengthTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"name_length":  orm.Length("name"),
			"alias_length": orm.Length("alias"),
		}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, [][2]any{{int64(10), int64(6)}, {int64(6), nil}}, func(a *Author) [2]any {
			return [2]any{annRaw(a, "name_length"), annRaw(a, "alias_length")}
		})
		cnt, err := authors.Filter(orm.KV{"alias_length__lte": orm.Length("name")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("count = %d, want 1", cnt)
		}
	})

	suite.RunTestCase("LengthTests/test_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj1"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "ronny"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).OrderBy(orm.Length("name"), orm.Length("alias"))
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]string{
			{"Rhonda", "ronny"},
			{"John Smith", "smithj"},
			{"John Smith", "smithj1"},
		}, func(a *Author) [2]string { return [2]string{a.Name, a.Alias.V} })
	})

	suite.RunTestCase("LengthTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Filter(orm.KV{"name__length__gt": 7}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"John Smith"}, func(a *Author) string { return a.Name })
	})

	// --- LowerTests (3) ---

	suite.RunTestCase("LowerTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"lower_name": orm.Lower("name")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"john smith", "rhonda"}, func(a *Author) string {
			return annStr(t, a, "lower_name")
		})
		_, err = AuthorObjects(db).Update(ctx, orm.KV{"name": orm.Lower("name")})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), [][2]string{
			{"john smith", "john smith"},
			{"rhonda", "rhonda"},
		}, func(a *Author) [2]string { return [2]string{annStr(t, a, "lower_name"), a.Name} })
	})

	suite.RunTestCase("LowerTests/test_num_args", func(t *testing.T, tc *ormtest.TestCase) {
		// In Go, Lower(expr) takes exactly 1 argument at compile time.
		fn := orm.Lower("name")
		if len(fn.Expressions) != 1 {
			t.Fatalf("len(Lower.Expressions) = %d, want 1", len(fn.Expressions))
		}
	})

	suite.RunTestCase("LowerTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Filter(orm.KV{"name__lower__exact": "john smith"}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"John Smith"}, func(a *Author) string { return a.Name })
	})

	// --- Hash Tests Helper (MD5, SHA1, SHA224, SHA256, SHA384, SHA512) ---

	runHashTests := func(name string, fn func(any) *orm.Func, lookup string, expected [5]string) {
		suite.RunTestCase(name+"/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			for _, alias := range []any{"John Smith", "Jordan Élena", "皇帝", "", nil} {
				_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a", "alias": alias})
				ormtest.AssertNoError(t, err)
			}
			got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"h": fn("alias")}).OrderBy("pk").ValuesListFlat(ctx, "h")
			ormtest.AssertNoError(t, err)
			var last any = nil
			if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
				last = expected[4]
			}
			ormtest.AssertValuesEqual(t, got, []any{expected[0], expected[1], expected[2], expected[3], last})
		})

		suite.RunTestCase(name+"/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			for _, alias := range []any{"John Smith", "Jordan Élena", "皇帝", "", nil} {
				_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a", "alias": alias})
				ormtest.AssertNoError(t, err)
			}
			got, err := AuthorObjects(db).Filter(orm.KV{"alias__" + lookup: expected[0]}).ValuesListFlat(ctx, "alias")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, got, []any{"John Smith"})
		})
	}

	runHashTests("MD5Tests", orm.MD5, "md5", [5]string{
		"6117323d2cabbc17d44c2b44587f682c",
		"ca6d48f6772000141e66591aee49d56c",
		"bf2c13bc1154e3d2e7df848cbc8be73d",
		"d41d8cd98f00b204e9800998ecf8427e",
		"d41d8cd98f00b204e9800998ecf8427e",
	})

	runHashTests("SHA1Tests", orm.SHA1, "sha1", [5]string{
		"e61a3587b3f7a142b8c7b9263c82f8119398ecb7",
		"0781e0745a2503e6ded05ed5bc554c421d781b0c",
		"198d15ea139de04060caf95bc3e0ec5883cba881",
		"da39a3ee5e6b4b0d3255bfef95601890afd80709",
		"da39a3ee5e6b4b0d3255bfef95601890afd80709",
	})

	runHashTests("SHA224Tests", orm.SHA224, "sha224", [5]string{
		"a61303c220731168452cb6acf3759438b1523e768f464e3704e12f70",
		"2297904883e78183cb118fc3dc21a610d60daada7b6ebdbc85139f4d",
		"eba942746e5855121d9d8f79e27dfdebed81adc85b6bf41591203080",
		"d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f",
		"d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f",
	})

	suite.RunTestCase("SHA224Tests/test_unsupported", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "oracle" {
			t.Skip("Oracle doesn't support SHA224.")
		}
	})

	runHashTests("SHA256Tests", orm.SHA256, "sha256", [5]string{
		"ef61a579c907bbed674c0dbcbcf7f7af8f851538eef7b8e58c5bee0b8cfdac4a",
		"6e4cce20cd83fc7c202f21a8b2452a68509cf24d1c272a045b5e0cfc43f0d94e",
		"3ad2039e3ec0c88973ae1c0fce5a3dbafdd5a1627da0a92312c54ebfcf43988e",
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	})

	runHashTests("SHA384Tests", orm.SHA384, "sha384", [5]string{
		"9df976bfbcf96c66fbe5cba866cd4deaa8248806f15b69c4010a404112906e4ca7b57e53b9967b80d77d4f5c2982cbc8",
		"72202c8005492016cc670219cce82d47d6d2d4273464c742ab5811d691b1e82a7489549e3a73ffa119694f90678ba2e3",
		"eda87fae41e59692c36c49e43279c8111a00d79122a282a944e8ba9a403218f049a48326676a43c7ba378621175853b0",
		"38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b",
		"38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b",
	})

	runHashTests("SHA512Tests", orm.SHA512, "sha512", [5]string{
		"ed014a19bb67a85f9c8b1d81e04a0e7101725be8627d79d02ca4f3bd803f33cf3b8fed53e80d2a12c0d0e426824d99d110f0919298a5055efff040a3fc091518",
		"b09c449f3ba49a32ab44754982d4749ac938af293e4af2de28858858080a16112b719514b5e48cb6ce54687e843a4b3e69a04cdb2a9dc99c3b99bdee419fa7d0",
		"b554d182e25fb487a3f2b4285bb8672f98956b5369138e681b467d1f079af116172d88798345a3a7666faf5f35a144c60812d3234dcd35f444624f2faee16857",
		"cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
		"cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
	})

	// --- OrdTests (2) ---

	suite.RunTestCase("OrdTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		rhonda, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Ord("name")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Filter(orm.KV{"name_part__gt": orm.Ord(orm.NewValue("John"))}), []int64{elena.ID, rhonda.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Exclude(orm.KV{"name_part__gt": orm.Ord(orm.NewValue("John"))}), []int64{john.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	suite.RunTestCase("OrdTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		rhonda, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"first_initial": orm.Left("name", 1)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Filter(orm.KV{"first_initial__ord": int('J')}), []int64{john.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.Exclude(orm.KV{"first_initial__ord": int('J')}), []int64{elena.ID, rhonda.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	// --- PadTests (3) ---

	suite.RunTestCase("PadTests/test_pad", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John", "alias": "j"})
		ormtest.AssertNoError(t, err)
		var noneVal any = nil
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			noneVal = ""
		}
		cases := []struct {
			fn   *orm.Func
			want any
		}{
			{orm.LPad("name", 7, orm.NewValue("xy")), "xyxJohn"},
			{orm.RPad("name", 7, orm.NewValue("xy")), "Johnxyx"},
			{orm.LPad("name", 6, orm.NewValue("x")), "xxJohn"},
			{orm.RPad("name", 6, orm.NewValue("x")), "Johnxx"},
			{orm.LPad("name", 6), "  John"},
			{orm.RPad("name", 6), "John  "},
			{orm.LPad("name", 2), "Jo"},
			{orm.RPad("name", 2), "Jo"},
			{orm.LPad("name", 0), ""},
			{orm.RPad("name", 0), ""},
			{orm.LPad("name", orm.NewValue(nil)), noneVal},
			{orm.RPad("name", orm.NewValue(nil)), noneVal},
			{orm.LPad(orm.NewValue(nil), 1), noneVal},
			{orm.RPad(orm.NewValue(nil), 1), noneVal},
			{orm.LPad("goes_by", 1), noneVal},
			{orm.RPad("goes_by", 1), noneVal},
		}
		for i, c := range cases {
			got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"padded_name": c.fn}).First(ctx)
			ormtest.AssertNoError(t, err)
			if v := annRaw(got, "padded_name"); v != c.want {
				t.Fatalf("case %d: padded_name = %#v, want %#v", i, v, c.want)
			}
		}
	})

	suite.RunTestCase("PadTests/test_pad_negative_length", func(t *testing.T, tc *ormtest.TestCase) {
		f1 := orm.LPad("name", -1)
		ormtest.AssertErrorIs(t, f1.Err, dberr.ErrFieldError)
		assertErrorContains(t, f1.Err, "'length' must be greater or equal to 0.")
		f2 := orm.RPad("name", -1)
		ormtest.AssertErrorIs(t, f2.Err, dberr.ErrFieldError)
		assertErrorContains(t, f2.Err, "'length' must be greater or equal to 0.")
	})

	suite.RunTestCase("PadTests/test_combined_with_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "john_smith"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "♥♣♠", "alias": "bytes"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"filled": orm.LPad("name", orm.Length("alias")),
		}).OrderBy("alias")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"  ♥♣♠", "    Rhonda"}, func(a *Author) string {
			return annStr(t, a, "filled")
		})
	})

	// --- RepeatTests (2) ---

	suite.RunTestCase("RepeatTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John", "alias": "xyz"})
		ormtest.AssertNoError(t, err)
		var noneVal any = nil
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			noneVal = ""
		}
		cases := []struct {
			fn   *orm.Func
			want any
		}{
			{orm.Repeat("name", 0), ""},
			{orm.Repeat("name", 2), "JohnJohn"},
			{orm.Repeat("name", orm.Length("alias")), "JohnJohnJohn"},
			{orm.Repeat(orm.NewValue("x"), 3), "xxx"},
			{orm.Repeat("name", orm.NewValue(nil)), noneVal},
			{orm.Repeat(orm.NewValue(nil), 4), noneVal},
			{orm.Repeat("goes_by", 1), noneVal},
		}
		for i, c := range cases {
			got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"repeated_text": c.fn}).First(ctx)
			ormtest.AssertNoError(t, err)
			if v := annRaw(got, "repeated_text"); v != c.want {
				t.Fatalf("case %d: repeated_text = %#v, want %#v", i, v, c.want)
			}
		}
	})

	suite.RunTestCase("RepeatTests/test_negative_number", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.Repeat("name", -1)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "'number' must be greater or equal to 0.")
	})

	// --- ReplaceTests (5) ---

	suite.RunTestCase("ReplaceTests/test_replace_with_empty_string", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"without_middlename": orm.Replace(orm.F("name"), orm.NewValue("R. R. "), orm.NewValue("")),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]string{
			{"George R. R. Martin", "George Martin"},
			{"J. R. R. Tolkien", "J. Tolkien"},
		}, func(a *Author) [2]string { return [2]string{a.Name, annStr(t, a, "without_middlename")} }, false)
	})

	suite.RunTestCase("ReplaceTests/test_case_sensitive", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"same_name": orm.Replace(orm.F("name"), orm.NewValue("r. r."), orm.NewValue("")),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]string{
			{"George R. R. Martin", "George R. R. Martin"},
			{"J. R. R. Tolkien", "J. R. R. Tolkien"},
		}, func(a *Author) [2]string { return [2]string{a.Name, annStr(t, a, "same_name")} }, false)
	})

	suite.RunTestCase("ReplaceTests/test_replace_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"same_name": orm.Replace(orm.Concat(orm.NewValue("Author: "), orm.F("name")), orm.NewValue("Author: "), orm.NewValue("")),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]string{
			{"George R. R. Martin", "George R. R. Martin"},
			{"J. R. R. Tolkien", "J. R. R. Tolkien"},
		}, func(a *Author) [2]string { return [2]string{a.Name, annStr(t, a, "same_name")} }, false)
	})

	suite.RunTestCase("ReplaceTests/test_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)

		_, err = AuthorObjects(db).Update(ctx, orm.KV{
			"name": orm.Replace(orm.F("name"), orm.NewValue("R. R. "), orm.NewValue("")),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, AuthorObjects(db).All(), []string{"George Martin", "J. Tolkien"}, func(a *Author) string {
			return a.Name
		}, false)
	})

	suite.RunTestCase("ReplaceTests/test_replace_with_default_arg", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"same_name": orm.Replace(orm.F("name"), orm.NewValue("R. R. ")),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]string{
			{"George R. R. Martin", "George Martin"},
			{"J. R. R. Tolkien", "J. Tolkien"},
		}, func(a *Author) [2]string { return [2]string{a.Name, annStr(t, a, "same_name")} }, false)
	})

	// --- ReverseTests (4) ---

	suite.RunTestCase("ReverseTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		pythonAuthor, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "パイソン"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"backward": orm.Reverse("alias")}).Get(ctx, orm.KV{"pk": pythonAuthor.ID})
		ormtest.AssertNoError(t, err)
		var want any = nil
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			want = ""
		}
		if v := annRaw(got, "backward"); v != want {
			t.Fatalf("backward = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("ReverseTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "パイソン"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"backward": orm.Reverse("name"),
			"constant": orm.Reverse(orm.NewValue("static string")),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][3]string{
			{"John Smith", "htimS nhoJ", "gnirts citats"},
			{"Élena Jordan", "nadroJ anelÉ", "gnirts citats"},
			{"パイソン", "ンソイパ", "gnirts citats"},
		}, func(a *Author) [3]string {
			return [3]string{a.Name, annStr(t, a, "backward"), annStr(t, a, "constant")}
		}, false)
	})

	suite.RunTestCase("ReverseTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		pythonAuthor, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "パイソン"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, AuthorObjects(db).Filter(orm.KV{"name__reverse": "htimS nhoJ"}), []int64{john.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, AuthorObjects(db).Exclude(orm.KV{"name__reverse": "htimS nhoJ"}), []int64{elena.ID, pythonAuthor.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	suite.RunTestCase("ReverseTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		john, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		elena, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Élena Jordan", "alias": "elena"})
		ormtest.AssertNoError(t, err)
		pythonAuthor, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "パイソン"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"backward": orm.Reverse(orm.Trim("name"))}).Get(ctx, orm.KV{"pk": john.ID})
		ormtest.AssertNoError(t, err)
		if v := annStr(t, got, "backward"); v != "htimS nhoJ" {
			t.Fatalf("backward = %q, want \"htimS nhoJ\"", v)
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx, AuthorObjects(db).Filter(orm.KV{"name__reverse__length__gt": 7}), []int64{john.ID, elena.ID}, func(a *Author) int64 { return a.ID }, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, AuthorObjects(db).Exclude(orm.KV{"name__reverse__length__gt": 7}), []int64{pythonAuthor.ID}, func(a *Author) int64 { return a.ID }, false)
	})

	// --- RightTests (4) ---

	suite.RunTestCase("RightTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Right("name", 5)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"Smith", "honda"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
		_, err = AuthorObjects(db).Filter(orm.KV{"alias__isnull": true}).Update(ctx, orm.KV{"alias": orm.Lower(orm.Right("name", 2))})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"smithj", "da"}, func(a *Author) string {
			return a.Alias.V
		})
	})

	suite.RunTestCase("RightTests/test_invalid_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"raises": orm.Right("name", 0)}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		assertErrorContains(t, err, "'length' must be greater than 0")
	})

	suite.RunTestCase("RightTests/test_zero_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Tom", "alias": "tom"})
		ormtest.AssertNoError(t, err)

		var wantNull any = nil
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			wantNull = ""
		}
		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"name_part": orm.Right("name", orm.Length("name").Sub(orm.Length("alias"))),
		}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, []any{"mith", wantNull, ""}, func(a *Author) any {
			return annRaw(a, "name_part")
		})
	})

	suite.RunTestCase("RightTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		v := orm.NewValue(3)
		v.OutputField = orm.NewIntegerField("")
		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Right("name", v)}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, []string{"ith", "nda"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
	})

	// --- StrIndexTests (5) ---

	suite.RunTestCase("StrIndexTests/test_annotate_charfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George. R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Terry Pratchett"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"fullstop": orm.StrIndex("name", orm.NewValue("R."))}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{9, 4, 0}, func(a *Author) int64 {
			return annInt(t, a, "fullstop")
		})
	})

	suite.RunTestCase("StrIndexTests/test_annotate_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "How to Django", "text": "This is about How to Django.", "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"title": "How to Tango", "text": "Won't find anything here.", "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		qs := ArticleObjects(db).Annotate(map[string]orm.Expression{"title_pos": orm.StrIndex("text", "title")}).OrderBy("title")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{15, 0}, func(a *Article) int64 {
			return annInt(t, a, "title_pos")
		})
	})

	suite.RunTestCase("StrIndexTests/test_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Terry Pratchett"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "George. R. R. Martin"})
		ormtest.AssertNoError(t, err)

		qsAsc := AuthorObjects(db).OrderBy(orm.StrIndex("name", orm.NewValue("R.")).Asc())
		ormtest.AssertQuerySetEqualTransform(t, ctx, qsAsc, []string{"Terry Pratchett", "J. R. R. Tolkien", "George. R. R. Martin"}, func(a *Author) string {
			return a.Name
		})
		qsDesc := AuthorObjects(db).OrderBy(orm.StrIndex("name", orm.NewValue("R.")).Desc())
		ormtest.AssertQuerySetEqualTransform(t, ctx, qsDesc, []string{"George. R. R. Martin", "J. R. R. Tolkien", "Terry Pratchett"}, func(a *Author) string {
			return a.Name
		})
	})

	suite.RunTestCase("StrIndexTests/test_unicode_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "ツリー"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "皇帝"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "皇帝 ツリー"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"sb": orm.StrIndex("name", orm.NewValue("リ"))}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{2, 0, 5}, func(a *Author) int64 {
			return annInt(t, a, "sb")
		})
	})

	suite.RunTestCase("StrIndexTests/test_filtering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "George. R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Terry Pratchett"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"middle_name": orm.StrIndex("name", orm.NewValue("R."))}).Filter(orm.KV{"middle_name__gt": 0})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"George. R. R. Martin"}, func(a *Author) string { return a.Name })
	})

	// --- SubstrTests (4) ---

	suite.RunTestCase("SubstrTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		qs1 := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Substr("name", 5, 3)}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs1, []string{" Sm", "da"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
		qs2 := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": orm.Substr("name", 2)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs2.OrderBy("name"), []string{"ohn Smith", "honda"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
		_, err = AuthorObjects(db).Filter(orm.KV{"alias__isnull": true}).Update(ctx, orm.KV{"alias": orm.Lower(orm.Substr("name", 1, 5))})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs2.OrderBy("name"), []string{"smithj", "rhond"}, func(a *Author) string {
			return a.Alias.V
		})
	})

	suite.RunTestCase("SubstrTests/test_start", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"name_part_1": orm.Substr("name", 1),
			"name_part_2": orm.Substr("name", 2),
		}).Get(ctx, orm.KV{"alias": "smithj"})
		ormtest.AssertNoError(t, err)
		p1 := annStr(t, got, "name_part_1")
		p2 := annStr(t, got, "name_part_2")
		if p1[1:] != p2 {
			t.Fatalf("%q[1:] != %q", p1, p2)
		}
	})

	suite.RunTestCase("SubstrTests/test_pos_gt_zero", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"raises": orm.Substr("name", 0)}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		assertErrorContains(t, err, "'pos' must be greater than 0")
	})

	suite.RunTestCase("SubstrTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		substr := orm.Substr(orm.Upper("name"), orm.StrIndex("name", orm.NewValue("h")), 5)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"name_part": substr}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"HN SM", "HONDA"}, func(a *Author) string {
			return annStr(t, a, "name_part")
		})
	})

	// --- TrimTests (2) ---

	suite.RunTestCase("TrimTests/test_trim", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "  John ", "alias": "j"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "r"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"ltrim": orm.LTrim("name"),
			"rtrim": orm.RTrim("name"),
			"trim":  orm.Trim("name"),
		}).OrderBy("alias")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][3]string{
			{"John ", "  John", "John"},
			{"Rhonda", "Rhonda", "Rhonda"},
		}, func(a *Author) [3]string {
			return [3]string{annStr(t, a, "ltrim"), annStr(t, a, "rtrim"), annStr(t, a, "trim")}
		})
	})

	suite.RunTestCase("TrimTests/test_trim_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": " John  "})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		for _, tcCase := range []struct {
			lookup string
			val    string
		}{
			{"ltrim", "John  "},
			{"rtrim", " John"},
			{"trim", "John"},
		} {
			qs := AuthorObjects(db).Filter(orm.KV{fmt.Sprintf("name__%s", tcCase.lookup): tcCase.val})
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{" John  "}, func(a *Author) string { return a.Name })
		}
	})

	// --- UpperTests (2) ---

	suite.RunTestCase("UpperTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Annotate(map[string]orm.Expression{"upper_name": orm.Upper("name")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"JOHN SMITH", "RHONDA"}, func(a *Author) string {
			return annStr(t, a, "upper_name")
		})
		_, err = AuthorObjects(db).Update(ctx, orm.KV{"name": orm.Upper("name")})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), [][2]string{
			{"JOHN SMITH", "JOHN SMITH"},
			{"RHONDA", "RHONDA"},
		}, func(a *Author) [2]string { return [2]string{annStr(t, a, "upper_name"), a.Name} })
	})

	suite.RunTestCase("UpperTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Filter(orm.KV{"name__upper__exact": "JOHN SMITH"}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"John Smith"}, func(a *Author) string { return a.Name })
	})
}
