package queries

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type queries1Fixture struct {
	nc1          *NamedCategory
	t1, t2, t3   *Tag
	t4, t5       *Tag
	n1, n2, n3   *Note
	ann1, ann2   *Annotation
	e1, e2       *ExtraInfo
	a1, a2, a3   *Author
	a4           *Author
	time1, time2 time.Time
	time3, time4 time.Time
	i1, i2, i3   *Item
	i4           *Item
	r1, r2, r3   *Report
	rank1        *Ranking
	c1, c2       *Cover
}

func seedQueries1(t *testing.T, ctx context.Context, db *conn.DB) *queries1Fixture {
	t.Helper()
	f := &queries1Fixture{}

	var err error
	f.nc1, err = NamedCategoryObjects(db).Create(ctx, orm.KV{"name": "Generic"})
	ormtest.AssertNoError(t, err)
	f.t1, err = TagObjects(db).Create(ctx, orm.KV{"name": "t1", "category": f.nc1})
	ormtest.AssertNoError(t, err)
	f.t2, err = TagObjects(db).Create(ctx, orm.KV{"name": "t2", "parent": f.t1, "category": f.nc1})
	ormtest.AssertNoError(t, err)
	f.t3, err = TagObjects(db).Create(ctx, orm.KV{"name": "t3", "parent": f.t1})
	ormtest.AssertNoError(t, err)
	f.t4, err = TagObjects(db).Create(ctx, orm.KV{"name": "t4", "parent": f.t3})
	ormtest.AssertNoError(t, err)
	f.t5, err = TagObjects(db).Create(ctx, orm.KV{"name": "t5", "parent": f.t3})
	ormtest.AssertNoError(t, err)

	f.n1, err = NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo", "id": int64(1)})
	ormtest.AssertNoError(t, err)
	f.n2, err = NoteObjects(db).Create(ctx, orm.KV{"note": "n2", "misc": "bar", "id": int64(2)})
	ormtest.AssertNoError(t, err)
	f.n3, err = NoteObjects(db).Create(ctx, orm.KV{"note": "n3", "misc": "foo", "id": int64(3), "negate": false})
	ormtest.AssertNoError(t, err)

	f.ann1, err = AnnotationObjects(db).Create(ctx, orm.KV{"name": "a1", "tag": f.t1})
	ormtest.AssertNoError(t, err)
	m2m, err := f.ann1.Notes(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, m2m.Add(ctx, f.n1))

	f.ann2, err = AnnotationObjects(db).Create(ctx, orm.KV{"name": "a2", "tag": f.t4})
	ormtest.AssertNoError(t, err)
	m2m2, err := f.ann2.Notes(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, m2m2.Add(ctx, f.n2, f.n3))

	f.e2, err = ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e2", "note": f.n2, "value": int64(41), "filterable": false})
	ormtest.AssertNoError(t, err)
	f.e1, err = ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e1", "note": f.n1, "value": int64(42)})
	ormtest.AssertNoError(t, err)

	f.a1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": int64(1001), "extra": f.e1})
	ormtest.AssertNoError(t, err)
	f.a2, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "num": int64(2002), "extra": f.e1})
	ormtest.AssertNoError(t, err)
	f.a3, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "num": int64(3003), "extra": f.e2})
	ormtest.AssertNoError(t, err)
	f.a4, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "num": int64(4004), "extra": f.e2})
	ormtest.AssertNoError(t, err)

	f.time1 = time.Date(2007, 12, 19, 22, 25, 0, 0, time.UTC)
	f.time2 = time.Date(2007, 12, 19, 21, 0, 0, 0, time.UTC)
	f.time3 = time.Date(2007, 12, 20, 22, 25, 0, 0, time.UTC)
	f.time4 = time.Date(2007, 12, 20, 21, 0, 0, 0, time.UTC)

	f.i1, err = ItemObjects(db).Create(ctx, orm.KV{"name": "one", "created": f.time1, "modified": f.time1, "creator": f.a1, "note": f.n3})
	ormtest.AssertNoError(t, err)
	tags1, err := f.i1.Tags(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, tags1.Set(ctx, []any{f.t1, f.t2}))

	f.i2, err = ItemObjects(db).Create(ctx, orm.KV{"name": "two", "created": f.time2, "creator": f.a2, "note": f.n2})
	ormtest.AssertNoError(t, err)
	tags2, err := f.i2.Tags(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, tags2.Set(ctx, []any{f.t1, f.t3}))

	f.i3, err = ItemObjects(db).Create(ctx, orm.KV{"name": "three", "created": f.time3, "creator": f.a2, "note": f.n3})
	ormtest.AssertNoError(t, err)
	f.i4, err = ItemObjects(db).Create(ctx, orm.KV{"name": "four", "created": f.time4, "creator": f.a4, "note": f.n3})
	ormtest.AssertNoError(t, err)
	tags4, err := f.i4.Tags(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, tags4.Set(ctx, []any{f.t4}))

	f.r1, err = ReportObjects(db).Create(ctx, orm.KV{"name": "r1", "creator": f.a1})
	ormtest.AssertNoError(t, err)
	f.r2, err = ReportObjects(db).Create(ctx, orm.KV{"name": "r2", "creator": f.a3})
	ormtest.AssertNoError(t, err)
	f.r3, err = ReportObjects(db).Create(ctx, orm.KV{"name": "r3"})
	ormtest.AssertNoError(t, err)

	f.rank1, err = RankingObjects(db).Create(ctx, orm.KV{"rank": int64(2), "author": f.a2})
	ormtest.AssertNoError(t, err)

	f.c1, err = CoverObjects(db).Create(ctx, orm.KV{"title": "first", "item": f.i4})
	ormtest.AssertNoError(t, err)
	f.c2, err = CoverObjects(db).Create(ctx, orm.KV{"title": "second", "item": f.i2})
	ormtest.AssertNoError(t, err)

	return f
}

func compileQuerySQL(t *testing.T, db *conn.DB, q *orm.Query) string {
	t.Helper()
	sc := orm.NewSQLCompiler(q, db.Backend())
	sqlStr, _, err := sc.AsSQL(true, false)
	ormtest.AssertNoError(t, err)
	return sqlStr
}

func TestQueries1Tests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("Queries1Tests/test_subquery_condition", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		qs1 := TagObjects(db).Filter(orm.KV{"pk__lte": 0})
		qs2 := TagObjects(db).Filter(orm.KV{"parent__in": qs1})
		qs3 := TagObjects(db).Filter(orm.KV{"parent__in": qs2})
		sql3 := strings.ToLower(compileQuerySQL(t, db, qs3.RawQuery()))
		if !strings.Contains(sql3, `"v0".`) || !strings.Contains(sql3, `"u0".`) {
			t.Fatalf("expected v0 and u0 aliases in %s", sql3)
		}
		qs4 := qs3.Filter(orm.KV{"parent__in": qs1})
		sql4 := strings.ToLower(compileQuerySQL(t, db, qs4.RawQuery()))
		if strings.Contains(sql4, `"w0".`) {
			t.Fatalf("did not expect w0 alias in %s", sql4)
		}
		if cnt := strings.Count(sql4, `"u0".`); cnt != 4 {
			t.Fatalf("expected 4 occurrences of u0., got %d in %s", cnt, sql4)
		}
		rows, err := qs4.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []*Tag{})
	})

	suite.RunTestCase("Queries1Tests/test_ticket1050", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__isnull": true}), []any{f.i3})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__id__isnull": true}), []any{f.i3})
	})

	suite.RunTestCase("Queries1Tests/test_ticket1801", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"item": f.i2}), []any{f.a2})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"item": f.i3}), []any{f.a2})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"item": f.i2}).And(AuthorObjects(db).Filter(orm.KV{"item": f.i3})), []any{f.a2})
	})

	suite.RunTestCase("Queries1Tests/test_ticket2306", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		query := ItemObjects(db).Filter(orm.KV{"tags": f.t2}).RawQuery()
		for _, entry := range query.AliasMap {
			if j, ok := entry.(*orm.Join); ok && j.JoinType == types.LOUTER {
				t.Fatalf("did not expect LOUTER join: %+v", j)
			}
		}

		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"tags": f.t1})).OrderBy("name"), []any{f.i1, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"tags": f.t1})).Filter(orm.Q(orm.KV{"tags": f.t2})), []any{f.i1})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"tags": f.t1})).Filter(orm.Q(orm.KV{"creator__name": "fred"}).Or(orm.Q(orm.KV{"tags": f.t2}))), []any{f.i1})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"tags": f.t1}).And(orm.Q(orm.KV{"tags": f.t2}))), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"tags": f.t1}), orm.Q(orm.KV{"creator__name": "fred"}).Or(orm.Q(orm.KV{"tags": f.t2}))), []any{})

		qs := AuthorObjects(db).Filter(orm.KV{"ranking__rank": 2, "ranking__id": f.rank1.ID})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{f.a2})
		if got := qs.RawQuery().CountActiveTables(); got != 2 {
			t.Fatalf("expected 2 active tables, got %d", got)
		}
		qs2 := AuthorObjects(db).Filter(orm.KV{"ranking__rank": 2}).Filter(orm.KV{"ranking__id": f.rank1.ID})
		if got := qs2.RawQuery().CountActiveTables(); got != 3 {
			t.Fatalf("expected 3 active tables, got %d", got)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket4464", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags": f.t1}).Filter(orm.KV{"tags": f.t2}), []any{f.i1})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__in": []*Tag{f.t1, f.t2}}).Distinct().OrderBy("name"), []any{f.i1, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__in": []*Tag{f.t1, f.t2}}).Filter(orm.KV{"tags": f.t3}), []any{f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__in": []*Tag{f.t1, f.t2}}).OrderBy("name").Slice(0, 3), []any{f.i1, f.i1, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__in": []*Tag{f.t1, f.t2}}).Distinct().OrderBy("name").Slice(0, 3), []any{f.i1, f.i2})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_2080_3592", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"item__name": "one"}).Or(AuthorObjects(db).Filter(orm.KV{"name": "a3"})), []any{f.a1, f.a3})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"item__name": "one"}).Or(orm.Q(orm.KV{"name": "a3"}))), []any{f.a1, f.a3})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"name": "a3"}).Or(orm.Q(orm.KV{"item__name": "one"}))), []any{f.a1, f.a3})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"item__name": "three"}).Or(orm.Q(orm.KV{"report__name": "r3"}))), []any{f.a2})
	})

	suite.RunTestCase("Queries1Tests/test_ticket6074", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"id__in": []any{}})), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"id__in": []any{}}).Or(orm.Q(orm.KV{"id__in": []any{}}))), []any{})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_1878_2939", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		cnt, err := ItemObjects(db).ValuesQuery("creator").Distinct().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected 3, got %d", cnt)
		}
		xx := NewItem()
		xx.Name = "four"
		xx.Created = f.time1
		xx.CreatorID = f.a2.ID
		xx.NoteID = f.n1.ID
		ormtest.AssertNoError(t, xx.Save(ctx, db))

		cnt, err = ItemObjects(db).Exclude(orm.KV{"name": "two"}).ValuesQuery("creator", "name").Distinct().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected 4, got %d", cnt)
		}
		cnt, err = ItemObjects(db).Exclude(orm.KV{"name": "two"}).Extra(map[string]string{"foo": "CAST(? AS BIGINT)"}, 1).ValuesQuery("creator", "name", "foo").Distinct().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected 4, got %d", cnt)
		}
		cnt, err = ItemObjects(db).Exclude(orm.KV{"name": "two"}).Extra(map[string]string{"foo": "?"}, 1).ValuesQuery("creator", "name").Distinct().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected 4, got %d", cnt)
		}
		_, _, err = xx.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("Queries1Tests/test_ticket7323", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		cnt, err := ItemObjects(db).ValuesQuery("creator", "name").Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected 4, got %d", cnt)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket2253", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q1 := ItemObjects(db).OrderBy("name")
		q2 := ItemObjects(db).Filter(orm.KV{"id": f.i1.ID})
		ormtest.AssertQuerySetEqual(t, ctx, q1, []any{f.i4, f.i1, f.i3, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, q2, []any{f.i1})
		ormtest.AssertQuerySetEqual(t, ctx, q1.Or(q2).OrderBy("name"), []any{f.i4, f.i1, f.i3, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, q1.And(q2).OrderBy("name"), []any{f.i1})

		q1 = ItemObjects(db).Filter(orm.KV{"tags": f.t1})
		q2 = ItemObjects(db).Filter(orm.KV{"note": f.n3, "tags": f.t2})
		q3 := ItemObjects(db).Filter(orm.KV{"creator": f.a4})
		ormtest.AssertQuerySetEqual(t, ctx, q1.And(q2).Or(q3).OrderBy("name"), []any{f.i4, f.i1})
	})

	suite.RunTestCase("Queries1Tests/test_order_by_tables", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q1 := ItemObjects(db).OrderBy("name")
		q2 := ItemObjects(db).Filter(orm.KV{"id": f.i1.ID})
		_, err := q2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		combined := q1.And(q2).OrderBy("name").RawQuery()
		if got := combined.CountActiveTables(); got != 1 {
			t.Fatalf("expected 1 active table, got %d", got)
		}
	})

	suite.RunTestCase("Queries1Tests/test_order_by_join_unref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		qs := CelebrityObjects(db).OrderBy("greatest_fan__fan_of")
		sql1 := compileQuerySQL(t, db, qs.RawQuery())
		if !strings.Contains(sql1, "OUTER JOIN") {
			t.Fatalf("expected OUTER JOIN in %s", sql1)
		}
		qs = qs.OrderBy("id")
		sql2 := compileQuerySQL(t, db, qs.RawQuery())
		if strings.Contains(sql2, "OUTER JOIN") {
			t.Fatalf("did not expect OUTER JOIN in %s", sql2)
		}
	})

	suite.RunTestCase("Queries1Tests/test_order_by_related_field_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		d1, err := DateTimePKObjects(db).Create(ctx, orm.KV{"date": time.Date(2021, 12, 10, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		extra12, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "extra 12", "date": d1})
		ormtest.AssertNoError(t, err)
		d2, err := DateTimePKObjects(db).Create(ctx, orm.KV{"date": time.Date(2022, 11, 10, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		extra11, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "extra 11", "date": d2})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ExtraInfoObjects(db).Filter(orm.KV{"date__isnull": false}).OrderBy("date__month"), []any{extra11, extra12})
	})

	suite.RunTestCase("Queries1Tests/test_filter_by_related_field_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		dOld, err := DateTimePKObjects(db).Create(ctx, orm.KV{"date": time.Date(2020, 12, 10, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		extraOld, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "extra 12", "date": dOld})
		ormtest.AssertNoError(t, err)
		dCur, err := DateTimePKObjects(db).Create(ctx, orm.KV{"date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "extra 11", "date": dCur})
		ormtest.AssertNoError(t, err)
		a5, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a5", "num": int64(5005), "extra": extraOld})
		ormtest.AssertNoError(t, err)

		dateField, err := ExtraInfoMeta.GetField("date")
		ormtest.AssertNoError(t, err)
		fk := dateField.(*orm.ForeignKey)
		fk.RegisterTransform("year", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("year", lhs, false, func(v any) *orm.Func {
				return orm.ExtractYear(v)
			})
		})
		defer fk.UnregisterTransform("year")

		ormtest.AssertQuerySetEqual(t, ctx, ExtraInfoObjects(db).Filter(orm.KV{"date__year": 2020}), []any{extraOld})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"extra__date__year": 2020}), []any{a5})
	})

	suite.RunTestCase("Queries1Tests/test_filter_by_related_field_nested_transforms", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		extra, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": " extra"})
		ormtest.AssertNoError(t, err)
		a5, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a5", "num": int64(5005), "extra": extra})
		ormtest.AssertNoError(t, err)

		infoField, err := ExtraInfoMeta.GetField("info")
		ormtest.AssertNoError(t, err)
		cf := infoField.(*orm.CharField)
		cf.RegisterTransform("length", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("length", lhs, false, func(v any) *orm.Func {
				return orm.Length(v)
			})
		})
		defer cf.UnregisterTransform("length")
		orm.RegisterFieldClassTransform("CharField", "ltrim", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("ltrim", lhs, false, func(v any) *orm.Func {
				return orm.LTrim(v)
			})
		})
		defer orm.UnregisterFieldClassTransform("CharField", "ltrim")

		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"extra__info__ltrim__length": 5}), []any{a5})
	})

	suite.RunTestCase("Queries1Tests/test_get_clears_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		queries := ormtest.CaptureQueries(t, db, func() {
			got, err := AuthorObjects(db).OrderBy("name").Get(ctx, orm.KV{"pk": f.a1.ID})
			ormtest.AssertNoError(t, err)
			if got.ID != f.a1.ID {
				t.Fatalf("expected a1, got %+v", got)
			}
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		if strings.Contains(strings.ToLower(queries[0].SQL), "order by") {
			t.Fatalf("expected no ORDER BY in %s", queries[0].SQL)
		}
	})

	suite.RunTestCase("Queries1Tests/test_tickets_4088_4306", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).Filter(orm.KV{"creator": int64(1001)}), []any{f.r1})
		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).Filter(orm.KV{"creator__num": int64(1001)}), []any{f.r1})
		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).Filter(orm.KV{"creator__id": int64(1001)}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).Filter(orm.KV{"creator__id": f.a1.ID}), []any{f.r1})
		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).Filter(orm.KV{"creator__name": "a1"}), []any{f.r1})
	})

	suite.RunTestCase("Queries1Tests/test_ticket4510", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"report__name": "r1"}), []any{f.a1})
	})

	suite.RunTestCase("Queries1Tests/test_ticket7378", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		rm, err := f.a1.ReportSet(db)
		ormtest.AssertNoError(t, err)
		rows, err := rm.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []orm.Model{f.r1})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_5324_6704", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__name": "t4"}), []any{f.i4})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.KV{"tags__name": "t4"}).OrderBy("name").Distinct(), []any{f.i1, f.i3, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.KV{"tags__name": "t4"}).OrderBy("name").Distinct().Reverse(), []any{f.i2, f.i3, f.i1})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Exclude(orm.KV{"item__name": "one"}).Distinct().OrderBy("name"), []any{f.a2, f.a3, f.a4})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.KV{"tags__name": "t1"}).OrderBy("name"), []any{f.i4, f.i3})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.KV{"tags__name": "t1"}).Exclude(orm.KV{"tags__name": "t4"}), []any{f.i3})

		query := ItemObjects(db).Exclude(orm.KV{"creator__in": []*Author{f.a1, f.a2}}).RawQuery()
		for _, entry := range query.AliasMap {
			if j, ok := entry.(*orm.Join); ok && j.JoinType == types.LOUTER {
				t.Fatalf("did not expect LOUTER join: %+v", j)
			}
		}

		qs := AuthorObjects(db).Filter(orm.KV{"id": f.a1.ID}).Filter(orm.Q(orm.KV{"extra__note": f.n1}).Or(orm.Q(orm.KV{"item__note": f.n3})))
		louterCount := 0
		for _, entry := range qs.RawQuery().AliasMap {
			if j, ok := entry.(*orm.Join); ok && j.JoinType == types.LOUTER && qs.RawQuery().AliasRefcount[j.TableAlias] > 0 {
				louterCount++
			}
		}
		if louterCount != 1 {
			t.Fatalf("expected 1 active LOUTER join, got %d", louterCount)
		}

		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Filter(orm.KV{"parent__isnull": true}).OrderBy("name"), []any{f.t1})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.KV{"parent__isnull": true}).OrderBy("name"), []any{f.t2, f.t3, f.t4, f.t5})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.Q(orm.KV{"parent__name": "t1"}).Or(orm.Q(orm.KV{"parent__isnull": true}))).OrderBy("name"), []any{f.t4, f.t5})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.Q(orm.KV{"parent__isnull": true}).Or(orm.Q(orm.KV{"parent__name": "t1"}))).OrderBy("name"), []any{f.t4, f.t5})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.Q(orm.KV{"parent__parent__isnull": true})).OrderBy("name"), []any{f.t4, f.t5})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Filter(orm.Q(orm.KV{"parent__parent__isnull": true}).Not()).OrderBy("name"), []any{f.t4, f.t5})
	})

	suite.RunTestCase("Queries1Tests/test_ticket2091", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		t4, err := TagObjects(db).Get(ctx, orm.KV{"name": "t4"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__in": []*Tag{t4}}), []any{f.i4})
	})

	suite.RunTestCase("Queries1Tests/test_avoid_infinite_loop_on_too_many_subqueries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		x := TagObjects(db).Filter(orm.KV{"pk": 1})
		for i := 0; i < 65; i++ {
			x = TagObjects(db).Filter(orm.KV{"pk__in": x})
		}
		if x.Err() == nil {
			// Verify either lazy error or execution succeeds/errors cleanly without infinite recursion
			_, _ = x.Fetch(ctx)
		}
	})

	suite.RunTestCase("Queries1Tests/test_reasonable_number_of_subq_aliases", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		x := TagObjects(db).Filter(orm.KV{"pk": f.t1.ID})
		for i := 0; i < 20; i++ {
			x = TagObjects(db).Filter(orm.KV{"pk__in": x})
		}
		sqlStr := compileQuerySQL(t, db, x.RawQuery())
		if !strings.Contains(sqlStr, "U0") {
			t.Fatalf("expected nested subquery aliases in SQL: %s", sqlStr)
		}
		rows, err := x.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []*Tag{f.t1})
	})

	suite.RunTestCase("Queries1Tests/test_heterogeneous_qs_combination", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		a := orm.NewQuerySet[orm.Model](db, AuthorMeta).All()
		tg := orm.NewQuerySet[orm.Model](db, TagMeta).All()
		for _, comb := range []*orm.QuerySet[orm.Model]{a.And(tg), a.Or(tg)} {
			if comb.Err() == nil || !strings.Contains(comb.Err().Error(), "Cannot combine queries on two different base models.") {
				t.Fatalf("expected heterogeneous combination error, got %v", comb.Err())
			}
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket3141", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		cnt, err := AuthorObjects(db).Extra(map[string]string{"foo": "1"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected 4, got %d", cnt)
		}
		cnt, err = AuthorObjects(db).Extra(map[string]string{"foo": "?"}, 1).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected 4, got %d", cnt)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket2400", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"item__isnull": true}), []any{f.a3})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Filter(orm.KV{"item__isnull": true}), []any{f.t5})
	})

	suite.RunTestCase("Queries1Tests/test_ticket2496", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).ExtraOpts(orm.ExtraArgs{Tables: []string{"queries_author"}}).SelectRelated().OrderBy("name").Slice(0, 1), []any{f.i4})
	})

	suite.RunTestCase("Queries1Tests/test_error_raised_on_filter_with_dictionary", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := NoteObjects(db).Filter(map[string]any{"note": "n1", "misc": "foo"})
		if qs.Err() == nil || !errors.Is(qs.Err(), dberr.ErrFieldError) {
			t.Fatalf("expected FieldError for raw map filter, got %v", qs.Err())
		}
	})

	suite.RunTestCase("Queries1Tests/test_tickets_2076_7256", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).OrderBy("note__note", "name"), []any{f.i2, f.i4, f.i1, f.i3})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).OrderBy("extra", "-name"), []any{f.a2, f.a1, f.a4, f.a3})
		ormtest.AssertQuerySetEqual(t, ctx, CoverObjects(db).All(), []any{f.c1, f.c2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).OrderBy("creator", "name"), []any{f.i1, f.i3, f.i2, f.i4})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"tags__isnull": false}).OrderBy("tags", "id"), []any{f.i1, f.i2, f.i1, f.i2, f.i4})

		qs := ItemObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{f.i4, f.i1, f.i3, f.i2})
		if len(qs.RawQuery().AliasMap) != 1 {
			t.Fatalf("expected 1 alias, got %d", len(qs.RawQuery().AliasMap))
		}
	})

	suite.RunTestCase("Queries1Tests/test_tickets_2874_3002", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		qs := ItemObjects(db).SelectRelated().OrderBy("note__note", "name")
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{f.i2, f.i4, f.i1, f.i3})
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		n, err := rows[0].Note(ctx, db)
		ormtest.AssertNoError(t, err)
		if n.Note != "n2" {
			t.Fatalf("expected n2, got %s", n.Note)
		}
		creator, err := rows[0].Creator(ctx, db)
		ormtest.AssertNoError(t, err)
		extra, err := creator.Extra(ctx, db)
		ormtest.AssertNoError(t, err)
		enote, err := extra.Note(ctx, db)
		ormtest.AssertNoError(t, err)
		if enote.Note != "n1" {
			t.Fatalf("expected n1, got %s", enote.Note)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket3037", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"creator__name": "a3", "name": "two"}).Or(orm.Q(orm.KV{"creator__name": "a4", "name": "four"}))), []any{f.i4})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_5321_7070", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		rows, err := NoteObjects(db).ValuesQuery("misc").Distinct().OrderBy("note", "-misc").Maps(ctx)
		ormtest.AssertNoError(t, err)
		want := []map[string]any{{"misc": "foo"}, {"misc": "bar"}, {"misc": "foo"}}
		if len(rows) != len(want) {
			t.Fatalf("expected %v, got %v", want, rows)
		}
		for i := range want {
			if rows[i]["misc"] != want[i]["misc"] {
				t.Fatalf("row %d: expected %v, got %v", i, want[i], rows[i])
			}
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket4358", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		allVals, err := ExtraInfoObjects(db).ValuesQuery().Maps(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := allVals[0]["note_id"]; !ok {
			t.Fatalf("expected note_id in default values(), got %+v", allVals[0])
		}
		noteIDs, err := ExtraInfoObjects(db).ValuesQuery("note_id").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(noteIDs) != 2 || noteIDs[0]["note_id"] != int64(1) || noteIDs[1]["note_id"] != int64(2) {
			t.Fatalf("unexpected note_id values: %+v", noteIDs)
		}
		notes, err := ExtraInfoObjects(db).ValuesQuery("note").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(notes) != 2 || notes[0]["note"] != int64(1) || notes[1]["note"] != int64(2) {
			t.Fatalf("unexpected note values: %+v", notes)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket6154", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"id": f.a1.ID}).Filter(orm.Q(orm.KV{"extra__note": f.n1}).Or(orm.Q(orm.KV{"item__note": f.n3}))), []any{f.a1})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"extra__note": f.n1}).Or(orm.Q(orm.KV{"item__note": f.n3}))).Filter(orm.KV{"id": f.a1.ID}), []any{f.a1})
	})

	suite.RunTestCase("Queries1Tests/test_ticket6981", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).SelectRelated("parent").OrderBy("name"), []any{f.t1, f.t2, f.t3, f.t4, f.t5})
	})

	suite.RunTestCase("Queries1Tests/test_ticket9926", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).SelectRelated("parent", "category").OrderBy("name"), []any{f.t1, f.t2, f.t3, f.t4, f.t5})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).SelectRelated("parent", "parent__category").OrderBy("name"), []any{f.t1, f.t2, f.t3, f.t4, f.t5})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_6180_6203", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		if cnt, err := ItemObjects(db).Count(ctx); err != nil || cnt != 4 {
			t.Fatalf("expected 4, got %d err=%v", cnt, err)
		}
		if cnt, err := ItemObjects(db).DatetimesQuery("created", "month", "ASC", nil).Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("expected 1 month, got %d err=%v", cnt, err)
		}
		if cnt, err := ItemObjects(db).DatetimesQuery("created", "day", "ASC", nil).Count(ctx); err != nil || cnt != 2 {
			t.Fatalf("expected 2 days, got %d err=%v", cnt, err)
		}
		days, err := ItemObjects(db).Datetimes(ctx, "created", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		if len(days) != 2 || !days[0].Equal(time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("unexpected datetimes: %+v", days)
		}
	})

	suite.RunTestCase("Queries1Tests/test_tickets_7087_12242", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		d19 := time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC)
		d20 := time.Date(2007, 12, 20, 0, 0, 0, 0, time.UTC)
		rows1, err := ItemObjects(db).DatetimesQuery("created", "day", "ASC", nil).Extra(map[string]string{"a": "1"}).Flat(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows1) != 2 || !rows1[0].(time.Time).Equal(d19) || !rows1[1].(time.Time).Equal(d20) {
			t.Fatalf("unexpected rows1: %+v", rows1)
		}
		rows2, err := ItemObjects(db).Extra(map[string]string{"a": "1"}).Datetimes(ctx, "created", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		if len(rows2) != 2 || !rows2[0].Equal(d19) || !rows2[1].Equal(d20) {
			t.Fatalf("unexpected rows2: %+v", rows2)
		}
		rows3, err := ItemObjects(db).DatetimesQuery("created", "day", "ASC", nil).ExtraOpts(orm.ExtraArgs{Where: []string{"name=?"}, Params: []any{"one"}}).Flat(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows3) != 1 || !rows3[0].(time.Time).Equal(d19) {
			t.Fatalf("unexpected rows3: %+v", rows3)
		}
		rows4, err := ItemObjects(db).ExtraOpts(orm.ExtraArgs{Where: []string{"name=?"}, Params: []any{"one"}}).Datetimes(ctx, "created", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		if len(rows4) != 1 || !rows4[0].Equal(d19) {
			t.Fatalf("unexpected rows4: %+v", rows4)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket7155", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		got, err := ItemObjects(db).Datetimes(ctx, "modified", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 || !got[0].Equal(time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("unexpected modified datetimes: %+v", got)
		}
	})

	suite.RunTestCase("Queries1Tests/test_order_by_rawsql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		rows, err := ItemObjects(db).ValuesQuery("note__note").OrderBy(orm.NewRawSQL("queries_note.note", nil), "id").Maps(ctx)
		ormtest.AssertNoError(t, err)
		want := []string{"n2", "n3", "n3", "n3"}
		if len(rows) != len(want) {
			t.Fatalf("expected %d rows, got %+v", len(want), rows)
		}
		for i, w := range want {
			if rows[i]["note__note"] != w {
				t.Fatalf("row %d: expected %s, got %+v", i, w, rows[i])
			}
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket7096", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Filter(orm.KV{"parent": f.t1, "name": "t3"}).OrderBy("name"), []any{f.t3})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.KV{"parent": f.t1, "name": "t3"}).OrderBy("name"), []any{f.t1, f.t2, f.t4, f.t5})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.KV{"tags__name": "t1", "name": "one"}).OrderBy("name").Distinct(), []any{f.i4, f.i3, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"name__in": []string{"three", "four"}}).Exclude(orm.KV{"tags__name": "t1"}).OrderBy("name"), []any{f.i4, f.i3})

		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.Q(orm.KV{"tags__name": "t1", "name": "one"}).Not()), []any{f.i1})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t1", "name": "one"}).Not(), orm.KV{"name": "two"}), []any{f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.Q(orm.KV{"tags__name": "t1", "name": "one"}).Not(), orm.KV{"name": "two"}), []any{f.i4, f.i1, f.i3})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_7204_7506", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		data, err := orm.PickleQuerySet(ctx, ItemObjects(db).All())
		ormtest.AssertNoError(t, err)
		qs2, err := orm.UnpickleQuerySet[*Item](data, db, suite.Registry())
		ormtest.AssertNoError(t, err)
		got, err := qs2.Count(ctx)
		ormtest.AssertNoError(t, err)
		if got != 4 {
			t.Fatalf("expected 4 items, got %d", got)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket7813", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := ItemObjects(db).SelectRelated()
		sql1 := compileQuerySQL(t, db, qs.RawQuery())
		data, err := orm.PickleQuery(qs.RawQuery())
		ormtest.AssertNoError(t, err)
		q2, err := orm.UnpickleQuery(data, db, suite.Registry())
		ormtest.AssertNoError(t, err)
		sql2 := compileQuerySQL(t, db, q2)
		if sql1 != sql2 {
			t.Fatalf("SQL mismatch:\nwant: %s\ngot:  %s", sql1, sql2)
		}
	})

	suite.RunTestCase("Queries1Tests/test_deferred_load_qs_pickling", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		qs := ItemObjects(db).Defer("name", "creator")
		data, err := orm.PickleQuerySet(ctx, qs)
		ormtest.AssertNoError(t, err)
		q2, err := orm.UnpickleQuerySet[*Item](data, db, suite.Registry())
		ormtest.AssertNoError(t, err)
		r1, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := q2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, r1)
	})

	suite.RunTestCase("Queries1Tests/test_ticket7277", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		annMgr, err := f.n1.AnnotationSet(db)
		ormtest.AssertNoError(t, err)
		rows, err := annMgr.All().Filter(orm.Q(orm.KV{"tag": f.t5}).Or(orm.Q(orm.KV{"tag__children": f.t5})).Or(orm.Q(orm.KV{"tag__children__children": f.t5}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []orm.Model{f.ann1})
	})

	suite.RunTestCase("Queries1Tests/test_tickets_7448_7707", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"created__in": []time.Time{f.time1, f.time2}}), []any{f.i1, f.i2})
	})

	suite.RunTestCase("Queries1Tests/test_ticket7235", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EatenObjects(db).Create(ctx, orm.KV{"meal": "m"})
		ormtest.AssertNoError(t, err)
		q := EatenObjects(db).None()
		ormtest.AssertNumQueries(t, db, 0, func() {
			ormtest.AssertQuerySetEqual(t, ctx, q.All(), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Filter(orm.KV{"meal": "m"}), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Exclude(orm.KV{"meal": "m"}), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.ComplexFilter(orm.KV{"pk": 1}), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.SelectRelated("food"), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Annotate(map[string]orm.Expression{"c": orm.Count("food")}), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.OrderBy("meal", "food"), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Distinct(), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Extra(map[string]string{"foo": "1"}), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Reverse(), []any{})
			qSliced := q.Slice(1, 10)
			if err := qSliced.Extra(map[string]string{"foo": "1"}).Err(); err == nil || !strings.Contains(err.Error(), "Cannot change a query once a slice has been taken.") {
				t.Fatalf("expected slice error, got %v", err)
			}
			ormtest.AssertQuerySetEqual(t, ctx, q.Defer("meal"), []any{})
			ormtest.AssertQuerySetEqual(t, ctx, q.Only("meal"), []any{})
		})
	})

	suite.RunTestCase("Queries1Tests/test_ticket7791", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		rows, err := NoteObjects(db).OrderBy("extrainfo__info").Distinct().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 3 {
			t.Fatalf("expected 3 notes, got %d", len(rows))
		}
		qs := ItemObjects(db).DatetimesQuery("created", "month", "ASC", nil)
		data, err := orm.PickleValuesQuerySet(ctx, qs)
		ormtest.AssertNoError(t, err)
		qs2, _, err := orm.UnpickleValuesQuerySet(data, db, suite.Registry())
		ormtest.AssertNoError(t, err)
		got, err := qs2.Flat(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 {
			t.Fatalf("expected 1 month, got %+v", got)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket9997", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Filter(orm.KV{"name__in": TagObjects(db).Filter(orm.KV{"parent": f.t1}).ValuesQuery("name")}), []any{f.t2, f.t3})
	})

	suite.RunTestCase("Queries1Tests/test_ticket9985", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		rows, err := NoteObjects(db).ValuesListQuery("note").ValuesQuery("id").OrderBy("id").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 3 || rows[0]["id"] != int64(1) || rows[1]["id"] != int64(2) || rows[2]["id"] != int64(3) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
		ormtest.AssertQuerySetEqual(t, ctx, AnnotationObjects(db).Filter(orm.KV{"notes__in": NoteObjects(db).Filter(orm.KV{"note": "n1"}).ValuesListQuery("note").ValuesQuery("id")}), []any{f.ann1})
	})

	suite.RunTestCase("Queries1Tests/test_ticket10205", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		cnt, err := TagObjects(db).Filter(orm.KV{"name__in": []string{}}).Update(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 updated, got %d", cnt)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket10432", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		nObj, err := NoteObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.KV{"pk__in": []any{}}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.KV{"pk__in": []int64{nObj.ID}}), []any{nObj})
	})

	suite.RunTestCase("Queries1Tests/test_ticket10742", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		subq := AuthorObjects(db).Filter(orm.KV{"num__lt": 3000})
		qs := AuthorObjects(db).Filter(orm.KV{"pk__in": subq})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{f.a1, f.a2})
		if subq.HasResultCache() {
			t.Fatal("subq result cache should not be populated")
		}

		subq = AuthorObjects(db).Filter(orm.KV{"num__lt": 3000})
		qs = AuthorObjects(db).Exclude(orm.KV{"pk__in": subq})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{f.a3, f.a4})
		if subq.HasResultCache() {
			t.Fatal("subq result cache should not be populated")
		}

		subq = AuthorObjects(db).Filter(orm.KV{"num__lt": 3000})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"pk__in": subq}).And(orm.Q(orm.KV{"name": "a1"}))), []any{f.a1})
		if subq.HasResultCache() {
			t.Fatal("subq result cache should not be populated")
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket7076", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Exclude(orm.KV{"modified": f.time1}).OrderBy("name"), []any{f.i4, f.i3, f.i2})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.KV{"parent__name": f.t1.Name}), []any{f.t1, f.t4, f.t5})
	})

	suite.RunTestCase("Queries1Tests/test_ticket7181", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		rows, err := TagObjects(db).OrderBy("parent__name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 5 {
			t.Fatalf("expected 5 tags, got %d", len(rows))
		}
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).None().Or(NoteObjects(db).All()), []any{f.n1, f.n2, f.n3})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).All().Or(NoteObjects(db).None()), []any{f.n1, f.n2, f.n3})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).None().And(NoteObjects(db).All()), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).All().And(NoteObjects(db).None()), []any{})
	})

	suite.RunTestCase("Queries1Tests/test_ticket8439", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"item__note__extrainfo": f.e2}).Or(orm.Q(orm.KV{"report": f.r1, "name": "xyz"}))), []any{f.a2})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.Q(orm.KV{"report": f.r1, "name": "xyz"}).Or(orm.Q(orm.KV{"item__note__extrainfo": f.e2}))), []any{f.a2})
		ormtest.AssertQuerySetEqual(t, ctx, AnnotationObjects(db).Filter(orm.Q(orm.KV{"tag__parent": f.t1}).Or(orm.Q(orm.KV{"notes__note": "n1", "name": "a1"}))), []any{f.ann1})
		xx, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "xx", "note": f.n3})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.Q(orm.KV{"extrainfo__author": f.a1}).Or(orm.Q(orm.KV{"extrainfo": xx}))), []any{f.n1, f.n3})

		q := NoteObjects(db).Filter(orm.Q(orm.KV{"extrainfo__author": f.a1}).Or(orm.Q(orm.KV{"extrainfo": xx}))).RawQuery()
		louter := 0
		for _, entry := range q.AliasMap {
			if j, ok := entry.(*orm.Join); ok && j.JoinType == types.LOUTER && q.AliasRefcount[j.TableAlias] > 0 {
				louter++
			}
		}
		if louter != 1 {
			t.Fatalf("expected 1 active LOUTER join, got %d", louter)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket17429", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		orig := TagMeta.Ordering
		TagMeta.Ordering = nil
		defer func() { TagMeta.Ordering = orig }()
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).All(), []any{f.t1, f.t2, f.t3, f.t4, f.t5}, false)
	})

	suite.RunTestCase("Queries1Tests/test_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		r1, err := ItemObjects(db).Exclude(orm.KV{"tags__name": "t4"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t4"}).Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, r2)

		r1, err = ItemObjects(db).Exclude(orm.Q(orm.KV{"tags__name": "t4"}).Or(orm.Q(orm.KV{"tags__name": "t3"}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err = ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t4"}).Or(orm.Q(orm.KV{"tags__name": "t3"})).Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, r2)

		r1, err = ItemObjects(db).Exclude(orm.Q(orm.KV{"tags__name": "t4"}).Or(orm.Q(orm.KV{"tags__name": "t3"}).Not())).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err = ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t4"}).Or(orm.Q(orm.KV{"tags__name": "t3"}).Not()).Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, r2)
	})

	suite.RunTestCase("Queries1Tests/test_nested_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		r1, err := ItemObjects(db).Exclude(orm.Q(orm.KV{"tags__name": "t4"}).Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t4"}).Not().Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, r2)
	})

	suite.RunTestCase("Queries1Tests/test_double_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		want, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t4"})).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r1, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name": "t4"}).Not().Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, want)
		r2, err := ItemObjects(db).Filter(orm.Q(orm.Q(orm.KV{"tags__name": "t4"}).Not()).Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, want)
	})

	suite.RunTestCase("Queries1Tests/test_exclude_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQueries1(t, ctx, db)
		r1, err := ItemObjects(db).Exclude(orm.Q(orm.KV{"tags__name__in": []string{"t4", "t3"}})).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name__in": []string{"t4", "t3"}}).Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, r2)

		r3, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name__in": []string{"t4", "t3"}})).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r4, err := ItemObjects(db).Filter(orm.Q(orm.KV{"tags__name__in": []string{"t4", "t3"}}).Not().Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r3, r4)
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_1", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := TagObjects(db).Filter(orm.KV{"parent__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t1})
		if sqlStr := compileQuerySQL(t, db, q.RawQuery()); strings.Contains(sqlStr, "JOIN") {
			t.Fatalf("did not expect JOIN in %s", sqlStr)
		}

		q = TagObjects(db).Filter(orm.KV{"parent__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t2, f.t3, f.t4, f.t5})
		if sqlStr := compileQuerySQL(t, db, q.RawQuery()); strings.Contains(sqlStr, "JOIN") {
			t.Fatalf("did not expect JOIN in %s", sqlStr)
		}

		q = TagObjects(db).Exclude(orm.KV{"parent__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t2, f.t3, f.t4, f.t5})
		if sqlStr := compileQuerySQL(t, db, q.RawQuery()); strings.Contains(sqlStr, "JOIN") {
			t.Fatalf("did not expect JOIN in %s", sqlStr)
		}

		q = TagObjects(db).Exclude(orm.KV{"parent__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t1})
		if sqlStr := compileQuerySQL(t, db, q.RawQuery()); strings.Contains(sqlStr, "JOIN") {
			t.Fatalf("did not expect JOIN in %s", sqlStr)
		}

		q = TagObjects(db).Exclude(orm.KV{"parent__parent__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t1, f.t2, f.t3})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 1 || strings.Contains(sqlStr, "INNER JOIN") {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_2", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := TagObjects(db).Filter(orm.KV{"parent__parent__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t4, f.t5})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 1 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q = TagObjects(db).Filter(orm.KV{"parent__parent": f.t1})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t4, f.t5})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 1 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_3", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := NamedCategoryObjects(db).Filter(orm.KV{"tag__isnull": true})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 1 || strings.Count(sqlStr, "INNER JOIN") != 1 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{})

		q = NamedCategoryObjects(db).Filter(orm.KV{"tag__parent__isnull": true})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "INNER JOIN") != 1 || strings.Count(sqlStr, "LEFT OUTER JOIN") != 1 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.nc1})
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_4", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := AuthorObjects(db).Filter(orm.KV{"item__tags__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a2, f.a3})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 2 || strings.Contains(sqlStr, "INNER JOIN") {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q = AuthorObjects(db).Filter(orm.KV{"item__tags__parent__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a1, f.a2, f.a2, f.a3})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 3 || strings.Contains(sqlStr, "INNER JOIN") {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_5", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := AuthorObjects(db).Filter(orm.KV{"item__tags__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a1, f.a1, f.a2, f.a2, f.a4})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 2 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q = AuthorObjects(db).Filter(orm.KV{"item__tags__parent__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a1, f.a2, f.a4})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 3 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q = AuthorObjects(db).Filter(orm.KV{"item__tags__parent__parent__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a4})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 4 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_6", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := AuthorObjects(db).Filter(orm.KV{"item__tags__parent__parent__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a1, f.a1, f.a2, f.a2, f.a2, f.a3})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 4 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q = AuthorObjects(db).Filter(orm.KV{"item__tags__parent__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a1, f.a2, f.a2, f.a3})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 3 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_7", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := AuthorObjects(db).Filter(orm.KV{"item__isnull": true})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a3})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 1 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q = AuthorObjects(db).Filter(orm.KV{"item__isnull": false})
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.a1, f.a2, f.a2, f.a4})
		sqlStr = compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 1 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_8", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q := TagObjects(db).Filter(orm.Q(orm.KV{"parent__isnull": true}).Or(orm.Q(orm.KV{"parent": f.t1})))
		ormtest.AssertQuerySetEqual(t, ctx, q, []any{f.t1, f.t2, f.t3})
		sqlStr := compileQuerySQL(t, db, q.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket_10790_combine", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		q1 := TagObjects(db).Filter(orm.KV{"parent__isnull": true})
		q2 := TagObjects(db).Filter(orm.KV{"parent__isnull": false})

		q3 := q1.Or(q2)
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{f.t1, f.t2, f.t3, f.t4, f.t5})
		sqlStr := compileQuerySQL(t, db, q3.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q3 = q1.And(q2)
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{})
		sqlStr = compileQuerySQL(t, db, q3.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q2 = TagObjects(db).Filter(orm.KV{"parent": f.t1})
		q3 = q1.Or(q2)
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{f.t1, f.t2, f.t3})
		sqlStr = compileQuerySQL(t, db, q3.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q3 = q2.Or(q1)
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{f.t1, f.t2, f.t3})
		sqlStr = compileQuerySQL(t, db, q3.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 0 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q1 = TagObjects(db).Filter(orm.KV{"parent__isnull": true})
		q2 = TagObjects(db).Filter(orm.KV{"parent__parent__isnull": true})

		q3 = q1.Or(q2)
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{f.t1, f.t2, f.t3})
		sqlStr = compileQuerySQL(t, db, q3.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 1 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}

		q3 = q2.Or(q1)
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{f.t1, f.t2, f.t3})
		sqlStr = compileQuerySQL(t, db, q3.RawQuery())
		if strings.Count(sqlStr, "LEFT OUTER JOIN") != 1 || strings.Count(sqlStr, "INNER JOIN") != 0 {
			t.Fatalf("unexpected joins in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries1Tests/test_ticket19672", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).Filter(orm.Q(orm.KV{"creator__isnull": false}).And(orm.Q(orm.KV{"creator__extra__value": 41}).Not())), []any{f.r1})
	})

	suite.RunTestCase("Queries1Tests/test_ticket_20250", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{"item_count": orm.Count("item")})
		qs = qs.Filter(orm.Q(orm.KV{"extra__value": 0}).Not()).OrderBy("name")
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		if !strings.Contains(sqlStr, "SELECT") {
			t.Fatalf("expected SELECT in %s", sqlStr)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{f.a1, f.a2, f.a3, f.a4})
	})

	suite.RunTestCase("Queries1Tests/test_lookup_constraint_fielderror", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := TagObjects(db).Filter(orm.KV{"unknown_field__name": "generic"})
		if qs.Err() == nil || !errors.Is(qs.Err(), dberr.ErrFieldError) || !strings.Contains(qs.Err().Error(), "Cannot resolve keyword 'unknown_field' into field. Choices are:") {
			t.Fatalf("expected FieldError with choices, got %v", qs.Err())
		}
	})

	suite.RunTestCase("Queries1Tests/test_common_mixed_case_foreign_keys", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)
		c2, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "c2"})
		ormtest.AssertNoError(t, err)
		c3, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "c3"})
		ormtest.AssertNoError(t, err)
		cat, err := CategoryItemObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		mfc, err := MixedCaseFieldCategoryItemObjects(db).Create(ctx, orm.KV{"CaTeGoRy": c2})
		ormtest.AssertNoError(t, err)
		mdc, err := MixedCaseDbColumnCategoryItemObjects(db).Create(ctx, orm.KV{"category": c3})
		ormtest.AssertNoError(t, err)
		_, err = CommonMixedCaseForeignKeysObjects(db).Create(ctx, orm.KV{
			"category":                       cat,
			"mixed_case_field_category":      mfc,
			"mixed_case_db_column_category":  mdc,
		})
		ormtest.AssertNoError(t, err)
		row, err := CommonMixedCaseForeignKeysObjects(db).ValuesQuery(
			"category",
			"mixed_case_field_category",
			"mixed_case_db_column_category",
			"category__category",
			"mixed_case_field_category__CaTeGoRy",
			"mixed_case_db_column_category__category",
		).First(ctx)
		ormtest.AssertNoError(t, err)
		if row == nil {
			t.Fatal("expected non-nil row")
		}
	})

	suite.RunTestCase("Queries1Tests/test_excluded_intermediary_m2m_table_joined", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.Q(orm.KV{"tag__annotation__name": orm.F("note")}).Not()), []any{f.n1, f.n2, f.n3})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.KV{"tag__annotation__name": "a1"}).Filter(orm.Q(orm.KV{"tag__annotation__name": orm.F("note")}).Not()), []any{})
	})

	suite.RunTestCase("Queries1Tests/test_field_with_filterable", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"extra": f.e2}), []any{f.a3, f.a4})
	})

	suite.RunTestCase("Queries1Tests/test_negate_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.KV{"negate": true}), []any{f.n1, f.n2})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Exclude(orm.KV{"negate": true}), []any{f.n3})
	})

	suite.RunTestCase("Queries1Tests/test_combining_does_not_mutate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQueries1(t, ctx, db)
		allAuthors := AuthorObjects(db).All()
		authorsWithReport := AuthorObjects(db).Filter(orm.Q(orm.NewExists(ReportObjects(db).Filter(orm.KV{"creator__pk": orm.OuterRef("id")}).RawQuery())))
		authorsWithoutReport := allAuthors.Exclude(orm.KV{"pk__in": authorsWithReport})
		itemsBefore, err := ItemObjects(db).Filter(orm.KV{"creator__in": authorsWithoutReport}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, itemsBefore, []*Item{f.i2, f.i3, f.i4}, false)

		_ = allAuthors.Or(authorsWithReport)
		_ = allAuthors.And(authorsWithReport)

		authorsWithoutReport = allAuthors.Exclude(orm.KV{"pk__in": authorsWithReport})
		itemsAfter, err := ItemObjects(db).Filter(orm.KV{"creator__in": authorsWithoutReport}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, itemsAfter, []*Item{f.i2, f.i3, f.i4}, false)
		ormtest.AssertModelsEqual(t, itemsBefore, itemsAfter, false)
	})

	suite.RunTestCase("Queries1Tests/test_union_values_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectUnion() {
			t.Skip("backend does not support union")
		}
		seedQueries1(t, ctx, db)
		items := ItemObjects(db).Filter(orm.KV{"creator": orm.OuterRef("pk")})
		itemAuthors := AuthorObjects(db).Annotate(map[string]orm.Expression{"is_creator": orm.NewExists(items.RawQuery())}).OrderBy()
		reports := ReportObjects(db).Filter(orm.KV{"creator": orm.OuterRef("pk")})
		reportAuthors := AuthorObjects(db).Annotate(map[string]orm.Expression{"is_creator": orm.NewExists(reports.RawQuery())}).OrderBy()
		allAuthors := itemAuthors.Union(reportAuthors).OrderBy("is_creator")
		got, err := allAuthors.ValuesListFlat(ctx, "is_creator")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{false, true})
	})
}
