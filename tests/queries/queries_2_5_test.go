package queries

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestQueries2To5AndMisc(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	// --- Queries2Tests (3) ---
	seedQ2 := func(t *testing.T, ctx context.Context, db *conn.DB) (num4, num8, num12 *Number) {
		t.Helper()
		var err error
		num4, err = NumberObjects(db).Create(ctx, orm.KV{"num": int64(4)})
		ormtest.AssertNoError(t, err)
		num8, err = NumberObjects(db).Create(ctx, orm.KV{"num": int64(8)})
		ormtest.AssertNoError(t, err)
		num12, err = NumberObjects(db).Create(ctx, orm.KV{"num": int64(12)})
		ormtest.AssertNoError(t, err)
		return
	}

	suite.RunTestCase("Queries2Tests/test_ticket4289", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, num8, num12 := seedQ2(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lt": 4}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gt": 8, "num__lt": 12}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gt": 8, "num__lt": 13}), []any{num12})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.Q(orm.KV{"num__lt": 4}).Or(orm.Q(orm.KV{"num__gt": 8, "num__lt": 12}))), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.Q(orm.KV{"num__gt": 8, "num__lt": 12}).Or(orm.Q(orm.KV{"num__lt": 4}))), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.Q(orm.KV{"num__gt": 8}).And(orm.Q(orm.KV{"num__lt": 12})).Or(orm.Q(orm.KV{"num__lt": 4}))), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.Q(orm.KV{"num__gt": 7}).And(orm.Q(orm.KV{"num__lt": 12})).Or(orm.Q(orm.KV{"num__lt": 4}))), []any{num8})
	})

	suite.RunTestCase("Queries2Tests/test_ticket12239", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		num4, num8, num12 := seedQ2(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gt": 11.9}), []any{num12})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gt": 12}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gt": 12.0}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gt": 12.1}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lt": 12}), []any{num4, num8}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lt": 12.0}), []any{num4, num8}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lt": 12.1}), []any{num4, num8, num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gte": 11.9}), []any{num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gte": 12}), []any{num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gte": 12.0}), []any{num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gte": 12.1}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__gte": 12.9}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lte": 11.9}), []any{num4, num8}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lte": 12}), []any{num4, num8, num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lte": 12.0}), []any{num4, num8, num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lte": 12.1}), []any{num4, num8, num12}, false)
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"num__lte": 12.9}), []any{num4, num8, num12}, false)
	})

	suite.RunTestCase("Queries2Tests/test_ticket7759", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQ2(t, ctx, db)
		count, err := NumberObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		qs := NumberObjects(db).All()
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var gotMatch bool
		for range rows {
			c2, cErr := qs.Count(ctx)
			ormtest.AssertNoError(t, cErr)
			gotMatch = c2 == count
			break
		}
		if !gotMatch {
			t.Fatal("expected qs.Count() == count inside partial iteration")
		}
	})

	// --- Queries3Tests (3) ---
	suite.RunTestCase("Queries3Tests/test_ticket7107", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), ValidObjects(tc.DB()).All(), []any{})
	})

	suite.RunTestCase("Queries3Tests/test_datetimes_invalid_field", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ItemObjects(tc.DB()).Datetimes(tc.Ctx(), "name", "month", "ASC", nil)
		if err == nil || !strings.Contains(err.Error(), "'name' isn't a DateField, TimeField, or DateTimeField.") {
			t.Fatalf("expected invalid field error, got %v", err)
		}
	})

	suite.RunTestCase("Queries3Tests/test_ticket22023", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		if err := ValidObjects(db).ValuesQuery().Only("id").Err(); err == nil || !strings.Contains(err.Error(), "Cannot call only() after .values() or .values_list()") {
			t.Fatalf("expected only after values error, got %v", err)
		}
		if err := ValidObjects(db).ValuesQuery().Defer("id").Err(); err == nil || !strings.Contains(err.Error(), "Cannot call defer() after .values() or .values_list()") {
			t.Fatalf("expected defer after values error, got %v", err)
		}
	})

	// --- Queries4Tests (19) ---
	type q4Fix struct {
		t1         *Tag
		a1, a3     *Author
		r1, r2, r3 *Report
		i1, i2     *Item
	}
	seedQ4 := func(t *testing.T, ctx context.Context, db *conn.DB) q4Fix {
		t.Helper()
		var f q4Fix
		var err error
		gen, err := NamedCategoryObjects(db).Create(ctx, orm.KV{"name": "Generic"})
		ormtest.AssertNoError(t, err)
		f.t1, err = TagObjects(db).Create(ctx, orm.KV{"name": "t1", "category": gen})
		ormtest.AssertNoError(t, err)
		n1, err := NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo"})
		ormtest.AssertNoError(t, err)
		n2, err := NoteObjects(db).Create(ctx, orm.KV{"note": "n2", "misc": "bar"})
		ormtest.AssertNoError(t, err)
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e1", "note": n1})
		ormtest.AssertNoError(t, err)
		e2, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e2", "note": n2})
		ormtest.AssertNoError(t, err)
		f.a1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": int64(1001), "extra": e1})
		ormtest.AssertNoError(t, err)
		f.a3, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "num": int64(3003), "extra": e2})
		ormtest.AssertNoError(t, err)
		f.r1, err = ReportObjects(db).Create(ctx, orm.KV{"name": "r1", "creator": f.a1})
		ormtest.AssertNoError(t, err)
		f.r2, err = ReportObjects(db).Create(ctx, orm.KV{"name": "r2", "creator": f.a3})
		ormtest.AssertNoError(t, err)
		f.r3, err = ReportObjects(db).Create(ctx, orm.KV{"name": "r3"})
		ormtest.AssertNoError(t, err)
		now := time.Now().UTC()
		f.i1, err = ItemObjects(db).Create(ctx, orm.KV{"name": "i1", "created": now, "note": n1, "creator": f.a1})
		ormtest.AssertNoError(t, err)
		f.i2, err = ItemObjects(db).Create(ctx, orm.KV{"name": "i2", "created": now, "note": n1, "creator": f.a3})
		ormtest.AssertNoError(t, err)
		return f
	}

	suite.RunTestCase("Queries4Tests/test_ticket24525", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tag, err := TagObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		noteSet, err := tag.NoteSet(db)
		ormtest.AssertNoError(t, err)
		anthM, err := noteSet.Create(ctx, orm.KV{"note": "ANTH", "misc": "100"})
		ormtest.AssertNoError(t, err)
		anth100 := anthM.(*Note)
		mathM, err := noteSet.Create(ctx, orm.KV{"note": "MATH", "misc": "101"})
		ormtest.AssertNoError(t, err)
		math101 := mathM.(*Note)

		annSet, err := tag.AnnotationSet(db)
		ormtest.AssertNoError(t, err)
		s1M, err := annSet.Create(ctx, orm.KV{"name": "1"})
		ormtest.AssertNoError(t, err)
		s1 := s1M.(*Annotation)
		s2M, err := annSet.Create(ctx, orm.KV{"name": "2"})
		ormtest.AssertNoError(t, err)
		s2 := s2M.(*Annotation)

		n1m, err := s1.Notes(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, n1m.Set(ctx, []any{math101, anth100}))
		n2m, err := s2.Notes(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, n2m.Set(ctx, []any{math101}))

		mathAnns, err := math101.AnnotationSet(db)
		ormtest.AssertNoError(t, err)
		lhs := mathAnns.All()
		rhs := annSet.Exclude(orm.KV{"notes__in": []*Note{anth100}})
		// Combine via QuerySet[orm.Model]
		lhsQ := orm.NewQuerySet[orm.Model](db, AnnotationMeta)
		*lhsQ.RawQuery() = *lhs.RawQuery().Clone()
		rhsQ := orm.NewQuerySet[orm.Model](db, AnnotationMeta)
		*rhsQ.RawQuery() = *rhs.RawQuery().Clone()
		got, err := lhsQ.And(rhsQ).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{s2})
	})

	suite.RunTestCase("Queries4Tests/test_ticket11811", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQ4(t, ctx, db)
		unsavedCat := NewNamedCategory()
		unsavedCat.Name = "Other"
		_, err := TagObjects(db).Filter(orm.KV{"pk": f.t1.ID}).Update(ctx, orm.KV{"category": unsavedCat})
		if err == nil || !strings.Contains(err.Error(), "cannot be used in an ORM query") {
			t.Fatalf("expected unsaved model error, got %v", err)
		}
	})

	suite.RunTestCase("Queries4Tests/test_ticket14876", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQ4(t, ctx, db)

		q1 := ReportObjects(db).Filter(orm.Q(orm.KV{"creator__isnull": true}).Or(orm.Q(orm.KV{"creator__extra__info": "e1"})))
		q2 := ReportObjects(db).Filter(orm.Q(orm.KV{"creator__isnull": true})).Or(ReportObjects(db).Filter(orm.Q(orm.KV{"creator__extra__info": "e1"})))
		ormtest.AssertQuerySetEqual(t, ctx, q1, []any{f.r1, f.r3}, false)
		if s1, s2 := compileQuerySQL(t, db, q1.RawQuery()), compileQuerySQL(t, db, q2.RawQuery()); s1 != s2 {
			t.Fatalf("SQL mismatch:\nq1: %s\nq2: %s", s1, s2)
		}

		q1 = ReportObjects(db).Filter(orm.Q(orm.KV{"creator__extra__info": "e1"}).Or(orm.Q(orm.KV{"creator__isnull": true})))
		q2 = ReportObjects(db).Filter(orm.Q(orm.KV{"creator__extra__info": "e1"})).Or(ReportObjects(db).Filter(orm.Q(orm.KV{"creator__isnull": true})))
		ormtest.AssertQuerySetEqual(t, ctx, q1, []any{f.r1, f.r3}, false)
		if s1, s2 := compileQuerySQL(t, db, q1.RawQuery()), compileQuerySQL(t, db, q2.RawQuery()); s1 != s2 {
			t.Fatalf("SQL mismatch:\nq1: %s\nq2: %s", s1, s2)
		}

		iq1 := ItemObjects(db).Filter(orm.Q(orm.KV{"creator": f.a1}).Or(orm.Q(orm.KV{"creator__report__name": "r1"}))).OrderBy()
		iq2 := ItemObjects(db).Filter(orm.Q(orm.KV{"creator": f.a1})).OrderBy().Or(ItemObjects(db).Filter(orm.Q(orm.KV{"creator__report__name": "r1"})).OrderBy())
		ormtest.AssertQuerySetEqual(t, ctx, iq1, []any{f.i1}, false)
		if s1, s2 := compileQuerySQL(t, db, iq1.RawQuery()), compileQuerySQL(t, db, iq2.RawQuery()); s1 != s2 {
			t.Fatalf("SQL mismatch:\niq1: %s\niq2: %s", s1, s2)
		}

		iq1 = ItemObjects(db).Filter(orm.Q(orm.KV{"creator__report__name": "e1"}).Or(orm.Q(orm.KV{"creator": f.a1}))).OrderBy()
		iq2 = ItemObjects(db).Filter(orm.Q(orm.KV{"creator__report__name": "e1"})).OrderBy().Or(ItemObjects(db).Filter(orm.Q(orm.KV{"creator": f.a1})).OrderBy())
		ormtest.AssertQuerySetEqual(t, ctx, iq1, []any{f.i1}, false)
		if s1, s2 := compileQuerySQL(t, db, iq1.RawQuery()), compileQuerySQL(t, db, iq2.RawQuery()); s1 != s2 {
			t.Fatalf("SQL mismatch:\niq1: %s\niq2: %s", s1, s2)
		}
	})

	suite.RunTestCase("Queries4Tests/test_combine_join_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQ4(t, ctx, db)
		_, err := ReportObjects(db).Create(ctx, orm.KV{"name": "r4", "creator": f.a1})
		ormtest.AssertNoError(t, err)
		q1 := AuthorObjects(db).Filter(orm.KV{"report__name": "r5"})
		q2 := AuthorObjects(db).Filter(orm.KV{"report__name": "r4"}).Filter(orm.KV{"report__name": "r1"})
		combined := q1.Or(q2)
		sqlStr := compileQuerySQL(t, db, combined.RawQuery())
		if strings.Count(sqlStr, "JOIN") != 2 {
			t.Fatalf("expected 2 JOINs, got SQL: %s", sqlStr)
		}
		rows, err := combined.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].Name != "a1" {
			t.Fatalf("expected [a1], got %+v", rows)
		}
	})

	suite.RunTestCase("Queries4Tests/test_combine_or_filter_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQ4(t, ctx, db)
		combined := AuthorObjects(db).Filter(orm.KV{"name": "a1"}).Or(AuthorObjects(db).Filter(orm.KV{"name": "a3"}))
		got, err := combined.Get(ctx, orm.KV{"name": "a1"})
		ormtest.AssertNoError(t, err)
		if got.ID != f.a1.ID {
			t.Fatalf("expected a1, got %+v", got)
		}
	})

	suite.RunTestCase("Queries4Tests/test_join_reuse_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, err := SchoolObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s2, err := SchoolObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s3, err := SchoolObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		t1, err := TeacherObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		other := TeacherObjects(db).Exclude(orm.KV{"pk": t1.ID}).Exclude(orm.KV{"friends": t1})
		qs1 := other.Filter(orm.KV{"schools": s1}).Filter(orm.KV{"schools": s2})
		qs2 := other.Filter(orm.KV{"schools": s1}).Filter(orm.KV{"schools": s3})
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Or(qs2), []any{})
	})

	suite.RunTestCase("Queries4Tests/test_ticket7095", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := seedQ4(t, ctx, db)
		_, err := ManagedModelObjects(db).Create(ctx, orm.KV{"data": "mm1", "tag": f.t1, "public": true})
		ormtest.AssertNoError(t, err)
		cnt, err := ManagedModelObjects(db).Update(ctx, orm.KV{"data": "mm"})
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 updated, got %d", cnt)
		}

		var expectedNull any = nil
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			expectedNull = ""
		}
		gotVals, err := ReportObjects(db).ValuesListQuery("creator__extra__info").OrderBy("name").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotVals, []any{"e1", "e2", expectedNull})

		ormtest.AssertQuerySetEqual(t, ctx, ReportObjects(db).SelectRelated("creator", "creator__extra").OrderBy("name"), []any{f.r1, f.r2, f.r3})

		d1, err := DetailObjects(db).Create(ctx, orm.KV{"data": "d1"})
		ormtest.AssertNoError(t, err)
		d2, err := DetailObjects(db).Create(ctx, orm.KV{"data": "d2"})
		ormtest.AssertNoError(t, err)
		m1, err := MemberObjects(db).Create(ctx, orm.KV{"name": "m1", "details": d1})
		ormtest.AssertNoError(t, err)
		m2, err := MemberObjects(db).Create(ctx, orm.KV{"name": "m2", "details": d2})
		ormtest.AssertNoError(t, err)
		_, err = ChildObjects(db).Create(ctx, orm.KV{"person": m2, "parent": m1})
		ormtest.AssertNoError(t, err)
		chMgr, err := m1.Children(db)
		ormtest.AssertNoError(t, err)
		rows, err := chMgr.All().SelectRelated("person__details").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ch := rows[0].(*Child)
		person, err := ch.Person(ctx, db)
		ormtest.AssertNoError(t, err)
		details, err := person.Details(ctx, db)
		ormtest.AssertNoError(t, err)
		if details.Data != "d2" {
			t.Fatalf("expected d2, got %s", details.Data)
		}
	})

	suite.RunTestCase("Queries4Tests/test_order_by_resetting", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AuthorObjects(tc.DB()).OrderBy().OrderBy("name")
		sqlStr := compileQuerySQL(t, tc.DB(), qs.RawQuery())
		if !strings.Contains(sqlStr, "ORDER BY") {
			t.Fatalf("expected ORDER BY in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries4Tests/test_order_by_reverse_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "category1"})
		ormtest.AssertNoError(t, err)
		c2, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "category2"})
		ormtest.AssertNoError(t, err)
		_, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		_, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c2})
		ormtest.AssertNoError(t, err)
		_, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, SimpleCategoryObjects(db).OrderBy("categoryitem", "pk"), []any{c1, c2, c1})
	})

	suite.RunTestCase("Queries4Tests/test_filter_reverse_non_integer_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		dateObj, err := DateTimePKObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		extraObj, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "extra", "date": dateObj})
		ormtest.AssertNoError(t, err)
		got, err := DateTimePKObjects(db).Filter(orm.KV{"extrainfo": extraObj}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !got.Date.Equal(dateObj.Date) {
			t.Fatalf("expected %v, got %v", dateObj.Date, got.Date)
		}
	})

	suite.RunTestCase("Queries4Tests/test_ticket10181", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), TagObjects(db).Filter(orm.KV{"id__in": TagObjects(db).Filter(orm.KV{"id__in": []any{}})}), []any{})
	})

	seedCat15316 := func(t *testing.T, ctx context.Context, db *conn.DB) (ci1, ci2, ci3 *CategoryItem) {
		t.Helper()
		c1, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "category1"})
		ormtest.AssertNoError(t, err)
		c2, err := SpecialCategoryObjects(db).Create(ctx, orm.KV{"name": "named category1", "special_name": "special1"})
		ormtest.AssertNoError(t, err)
		c3, err := SpecialCategoryObjects(db).Create(ctx, orm.KV{"name": "named category2", "special_name": "special2"})
		ormtest.AssertNoError(t, err)
		ci1, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		ci2, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category_id": c2.SimplecategoryPtrID})
		ormtest.AssertNoError(t, err)
		ci3, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category_id": c3.SimplecategoryPtrID})
		ormtest.AssertNoError(t, err)
		return
	}

	suite.RunTestCase("Queries4Tests/test_ticket15316_filter_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, ci2, ci3 := seedCat15316(t, ctx, db)
		qs := CategoryItemObjects(db).Filter(orm.KV{"category__specialcategory__isnull": false})
		if cnt, err := qs.Count(ctx); err != nil || cnt != 2 {
			t.Fatalf("expected 2, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci2, ci3}, false)
	})

	suite.RunTestCase("Queries4Tests/test_ticket15316_exclude_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ci1, _, _ := seedCat15316(t, ctx, db)
		qs := CategoryItemObjects(db).Exclude(orm.KV{"category__specialcategory__isnull": false})
		if cnt, err := qs.Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("expected 1, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci1})
	})

	suite.RunTestCase("Queries4Tests/test_ticket15316_filter_true", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ci1, _, _ := seedCat15316(t, ctx, db)
		qs := CategoryItemObjects(db).Filter(orm.KV{"category__specialcategory__isnull": true})
		if cnt, err := qs.Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("expected 1, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci1})
	})

	suite.RunTestCase("Queries4Tests/test_ticket15316_exclude_true", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, ci2, ci3 := seedCat15316(t, ctx, db)
		qs := CategoryItemObjects(db).Exclude(orm.KV{"category__specialcategory__isnull": true})
		if cnt, err := qs.Count(ctx); err != nil || cnt != 2 {
			t.Fatalf("expected 2, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci2, ci3}, false)
	})

	seedO2O15316 := func(t *testing.T, ctx context.Context, db *conn.DB) (ci1, ci2, ci3 *CategoryItem) {
		t.Helper()
		c, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "cat"})
		ormtest.AssertNoError(t, err)
		c0, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "cat0"})
		ormtest.AssertNoError(t, err)
		c1, err := SimpleCategoryObjects(db).Create(ctx, orm.KV{"name": "category1"})
		ormtest.AssertNoError(t, err)
		_, err = OneToOneCategoryObjects(db).Create(ctx, orm.KV{"category": c1, "new_name": "new1"})
		ormtest.AssertNoError(t, err)
		_, err = OneToOneCategoryObjects(db).Create(ctx, orm.KV{"category": c0, "new_name": "new2"})
		ormtest.AssertNoError(t, err)
		ci1, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c})
		ormtest.AssertNoError(t, err)
		ci2, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c0})
		ormtest.AssertNoError(t, err)
		ci3, err = CategoryItemObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		return
	}

	suite.RunTestCase("Queries4Tests/test_ticket15316_one2one_filter_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, ci2, ci3 := seedO2O15316(t, ctx, db)
		qs := CategoryItemObjects(db).Filter(orm.KV{"category__onetoonecategory__isnull": false}).OrderBy("pk")
		if cnt, err := qs.Count(ctx); err != nil || cnt != 2 {
			t.Fatalf("expected 2, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci2, ci3})
	})

	suite.RunTestCase("Queries4Tests/test_ticket15316_one2one_exclude_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ci1, _, _ := seedO2O15316(t, ctx, db)
		qs := CategoryItemObjects(db).Exclude(orm.KV{"category__onetoonecategory__isnull": false})
		if cnt, err := qs.Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("expected 1, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci1})
	})

	suite.RunTestCase("Queries4Tests/test_ticket15316_one2one_filter_true", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ci1, _, _ := seedO2O15316(t, ctx, db)
		qs := CategoryItemObjects(db).Filter(orm.KV{"category__onetoonecategory__isnull": true})
		if cnt, err := qs.Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("expected 1, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci1})
	})

	suite.RunTestCase("Queries4Tests/test_ticket15316_one2one_exclude_true", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, ci2, ci3 := seedO2O15316(t, ctx, db)
		qs := CategoryItemObjects(db).Exclude(orm.KV{"category__onetoonecategory__isnull": true}).OrderBy("pk")
		if cnt, err := qs.Count(ctx); err != nil || cnt != 2 {
			t.Fatalf("expected 2, got %d err=%v", cnt, err)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{ci2, ci3})
	})

	// --- Queries5Tests (9) ---
	seedQ5 := func(t *testing.T, ctx context.Context, db *conn.DB) (n1, n2 *Note, rank1, rank2, rank3 *Ranking) {
		t.Helper()
		var err error
		n1, err = NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo", "id": int64(1)})
		ormtest.AssertNoError(t, err)
		n2, err = NoteObjects(db).Create(ctx, orm.KV{"note": "n2", "misc": "bar", "id": int64(2)})
		ormtest.AssertNoError(t, err)
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e1", "note": n1})
		ormtest.AssertNoError(t, err)
		e2, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e2", "note": n2})
		ormtest.AssertNoError(t, err)
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": int64(1001), "extra": e1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "num": int64(2002), "extra": e1})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "num": int64(3003), "extra": e2})
		ormtest.AssertNoError(t, err)
		rank2, err = RankingObjects(db).Create(ctx, orm.KV{"rank": int64(2), "author": a2})
		ormtest.AssertNoError(t, err)
		rank1, err = RankingObjects(db).Create(ctx, orm.KV{"rank": int64(1), "author": a3})
		ormtest.AssertNoError(t, err)
		rank3, err = RankingObjects(db).Create(ctx, orm.KV{"rank": int64(3), "author": a1})
		ormtest.AssertNoError(t, err)
		return
	}

	suite.RunTestCase("Queries5Tests/test_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, rank1, rank2, rank3 := seedQ5(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, RankingObjects(db).All(), []any{rank3, rank2, rank1})
		ormtest.AssertQuerySetEqual(t, ctx, RankingObjects(db).OrderBy("rank"), []any{rank1, rank2, rank3})

		_, err := DumbCategoryObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, RankingObjects(db).ExtraOpts(orm.ExtraArgs{
			Tables:  []string{"queries_dumbcategory"},
			OrderBy: []string{"-queries_dumbcategory.id", "rank"},
		}), []any{rank1, rank2, rank3})

		sqlExpr := "case when " + db.Backend().Operations().QuoteName("rank") + " > 2 then 1 else 0 end"
		qs := RankingObjects(db).Extra(map[string]string{"good": sqlExpr})
		rows, err := qs.ExtraOpts(orm.ExtraArgs{OrderBy: []string{"-good"}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 3 {
			t.Fatalf("expected 3 rows, got %d", len(rows))
		}
		g0, _ := rows[0].State().GetExtra("good")
		g1, _ := rows[1].State().GetExtra("good")
		g2, _ := rows[2].State().GetExtra("good")
		if fmt.Sprint(g0) != "1" || fmt.Sprint(g1) != "0" || fmt.Sprint(g2) != "0" {
			t.Fatalf("unexpected good flags: %v %v %v", g0, g1, g2)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs.ExtraOpts(orm.ExtraArgs{OrderBy: []string{"-good", "id"}}), []any{rank3, rank2, rank1})

		dicts, err := qs.ValuesQuery("id", "rank").OrderBy("id").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(dicts) != 3 || dicts[0]["rank"] != int64(2) || dicts[1]["rank"] != int64(1) || dicts[2]["rank"] != int64(3) {
			t.Fatalf("unexpected dicts: %+v", dicts)
		}
	})

	suite.RunTestCase("Queries5Tests/test_ticket7256", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQ5(t, ctx, db)
		sqlExpr := "case when " + db.Backend().Operations().QuoteName("rank") + " > 2 then 1 else 0 end"
		dicts, err := RankingObjects(db).Extra(map[string]string{"good": sqlExpr}).ValuesQuery().OrderBy("id").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(dicts) != 3 {
			t.Fatalf("expected 3 dicts, got %d", len(dicts))
		}
		for i, want := range [][2]int64{{0, 2}, {0, 1}, {1, 3}} {
			if dicts[i]["good"] != want[0] || dicts[i]["rank"] != want[1] {
				t.Fatalf("row %d: got %+v, want good=%d rank=%d", i, dicts[i], want[0], want[1])
			}
		}
	})

	suite.RunTestCase("Queries5Tests/test_ticket7045", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := RankingObjects(db).ExtraOpts(orm.ExtraArgs{Tables: []string{"queries_dumbcategory"}})
		_ = compileQuerySQL(t, db, qs.RawQuery())
		_ = compileQuerySQL(t, db, qs.RawQuery())
	})

	suite.RunTestCase("Queries5Tests/test_ticket9848", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, rank1, rank2, rank3 := seedQ5(t, ctx, db)
		authorStart, err := AuthorObjects(db).Get(ctx, orm.KV{"name": "a1"})
		ormtest.AssertNoError(t, err)
		rankingStart, err := RankingObjects(db).Get(ctx, orm.KV{"author__name": "a1"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, RankingObjects(db).Filter(orm.KV{"author__name": "a1"}), []any{rank3})
		cnt, err := RankingObjects(db).Filter(orm.KV{"author__name": "a1"}).Update(ctx, orm.KV{"rank": int64(4636)})
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 updated, got %d", cnt)
		}
		r, err := RankingObjects(db).Get(ctx, orm.KV{"author__name": "a1"})
		ormtest.AssertNoError(t, err)
		if r.ID != rankingStart.ID || r.AuthorID != authorStart.ID || r.Rank != 4636 {
			t.Fatalf("unexpected ranking after update: %+v", r)
		}
		r.Rank = 3
		ormtest.AssertNoError(t, r.Save(ctx, db))
		ormtest.AssertQuerySetEqual(t, ctx, RankingObjects(db).All(), []any{rank3, rank2, rank1})
	})

	suite.RunTestCase("Queries5Tests/test_ticket5261", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1, n2, _, _, _ := seedQ5(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Exclude(orm.Q()), []any{n1, n2})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.Q().Not()), []any{n1, n2})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Filter(orm.Q().Not().Or(orm.Q().Not())), []any{n1, n2})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Exclude(orm.Q().Not().And(orm.Q().Not())), []any{n1, n2})
		ormtest.AssertQuerySetEqual(t, ctx, NoteObjects(db).Exclude(orm.Q().Not().Xor(orm.Q().Not())), []any{n1, n2})
	})

	suite.RunTestCase("Queries5Tests/test_extra_select_literal_percent_s", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQ5(t, ctx, db)
		r1, err := NoteObjects(db).Extra(map[string]string{"foo": "'%s'"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := r1[0].State().GetExtra("foo"); v != "%s" {
			t.Fatalf("expected %%s, got %v", v)
		}
		r2, err := NoteObjects(db).Extra(map[string]string{"foo": "'%s bar %s'"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := r2[0].State().GetExtra("foo"); v != "%s bar %s" {
			t.Fatalf("expected '%%s bar %%s', got %v", v)
		}
		r3, err := NoteObjects(db).Extra(map[string]string{"foo": "'bar %s'"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := r3[0].State().GetExtra("foo"); v != "bar %s" {
			t.Fatalf("expected 'bar %%s', got %v", v)
		}
	})

	suite.RunTestCase("Queries5Tests/test_extra_select_alias_sql_injection", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		msg := "Column aliases cannot contain whitespace characters, hashes, control characters, quotation marks, semicolons, or SQL comments."
		badAliases := []string{`injected_name" from "queries_note"; --`}
		for c := 0; c < 32; c++ {
			badAliases = append(badAliases, fmt.Sprintf("name%c", rune(c)))
		}
		for c := 0x7f; c < 0xa0; c++ {
			badAliases = append(badAliases, fmt.Sprintf("name%c", rune(c)))
		}
		for _, alias := range badAliases {
			if err := NoteObjects(db).Extra(map[string]string{alias: "1"}).Err(); err == nil || !strings.Contains(err.Error(), msg) {
				t.Fatalf("alias=%q: expected %q, got %v", alias, msg, err)
			}
		}
	})

	suite.RunTestCase("Queries5Tests/test_queryset_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, rank3 := seedQ5(t, ctx, db)
		authors := AuthorObjects(db).Filter(orm.Q(orm.KV{"name": "a1"}).Or(orm.KV{"name": "nonexistent"}))
		got, err := RankingObjects(db).Filter(orm.KV{"author__in": authors}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.ID != rank3.ID {
			t.Fatalf("expected rank3, got %+v", got)
		}
		if cnt, err := authors.Count(ctx); err != nil || cnt != 1 {
			t.Fatalf("expected authors count 1, got %d err=%v", cnt, err)
		}
	})

	suite.RunTestCase("Queries5Tests/test_filter_unsaved_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		msg := "Model instances passed to related filters must be saved."
		company, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "Django"})
		ormtest.AssertNoError(t, err)
		unsavedComp := NewCompany()
		unsavedComp.Name = "unsaved"
		if err := EmploymentObjects(db).Filter(orm.KV{"employer": unsavedComp}).Err(); err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected unsaved error, got %v", err)
		}
		if err := EmploymentObjects(db).Filter(orm.KV{"employer__in": []*Company{company, unsavedComp}}).Err(); err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected unsaved error for slice, got %v", err)
		}
		unsavedStaff := NewStaff()
		unsavedStaff.Name = "unsaved"
		if err := StaffUserObjects(db).Filter(orm.KV{"staff": unsavedStaff}).Err(); err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected unsaved error for Staff, got %v", err)
		}
	})

	// --- SelectRelatedTests (1) ---
	suite.RunTestCase("SelectRelatedTests/test_tickets_3045_3288", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertQuerySetEqual(t, ctx, XObjects(db).All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, XObjects(db).SelectRelated(), []any{})
	})

	// --- SubclassFKTests (1) ---
	suite.RunTestCase("SubclassFKTests/test_ticket7778", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		numCelebs, err := CelebrityObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		tvc, err := TvChefObjects(db).Create(ctx, orm.KV{"name": "Huey"})
		ormtest.AssertNoError(t, err)
		cAfter, err := CelebrityObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cAfter != numCelebs+1 {
			t.Fatalf("expected %d celebs, got %d", numCelebs+1, cAfter)
		}
		_, err = FanObjects(db).Create(ctx, orm.KV{"fan_of_id": tvc.CelebrityPtrID})
		ormtest.AssertNoError(t, err)
		_, err = FanObjects(db).Create(ctx, orm.KV{"fan_of_id": tvc.CelebrityPtrID})
		ormtest.AssertNoError(t, err)
		_, _, err = tvc.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		cFinal, err := CelebrityObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cFinal != numCelebs {
			t.Fatalf("expected %d celebs after delete, got %d", numCelebs, cFinal)
		}
	})

	// --- CustomPkTests (1) ---
	suite.RunTestCase("CustomPkTests/test_ticket7371", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), RelatedObjects(tc.DB()).OrderBy("custom"), []any{})
	})

	// --- NullableRelOrderingTests (2) ---
	suite.RunTestCase("NullableRelOrderingTests/test_ticket10028", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		p1, err := PlaythingObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, PlaythingObjects(db).All(), []any{p1})
	})

	suite.RunTestCase("NullableRelOrderingTests/test_join_already_in_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PlaythingObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)
		s, err := SingleObjectObjects(db).Create(ctx, orm.KV{"name": "s"})
		ormtest.AssertNoError(t, err)
		r, err := RelatedObjectObjects(db).Create(ctx, orm.KV{"single": s, "f": int64(1)})
		ormtest.AssertNoError(t, err)
		p2, err := PlaythingObjects(db).Create(ctx, orm.KV{"name": "p2", "others": r})
		ormtest.AssertNoError(t, err)

		qs := PlaythingObjects(db).Filter(orm.KV{"others__isnull": false}).OrderBy("pk")
		if sqlStr := compileQuerySQL(t, db, qs.RawQuery()); strings.Contains(sqlStr, "JOIN") {
			t.Fatalf("did not expect JOIN in %s", sqlStr)
		}
		qs = PlaythingObjects(db).Filter(orm.KV{"others__f__isnull": false}).OrderBy("pk")
		if sqlStr := compileQuerySQL(t, db, qs.RawQuery()); !strings.Contains(sqlStr, "INNER") {
			t.Fatalf("expected INNER join in %s", sqlStr)
		}
		qs = qs.OrderBy("others__single__name")
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		if strings.Count(sqlStr, "LEFT") != 1 || strings.Count(sqlStr, "INNER") != 1 {
			t.Fatalf("expected 1 LEFT and 1 INNER join in %s", sqlStr)
		}
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{p2})
	})

	// --- DisjunctiveFilterTests (2) ---
	suite.RunTestCase("DisjunctiveFilterTests/test_ticket7872", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		l1, err := LeafAObjects(db).Create(ctx, orm.KV{"data": "first"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, LeafAObjects(db).All(), []any{l1})
		ormtest.AssertQuerySetEqual(t, ctx, LeafAObjects(db).Filter(orm.Q(orm.KV{"data": "first"}).Or(orm.Q(orm.KV{"join__b__data": "second"}))), []any{l1})
	})

	suite.RunTestCase("DisjunctiveFilterTests/test_ticket8283", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1, err := NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo", "id": int64(1)})
		ormtest.AssertNoError(t, err)
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e1", "note": n1})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ExtraInfoObjects(db).Filter(orm.KV{"note": n1}).Or(ExtraInfoObjects(db).Filter(orm.KV{"info": "e2"})).Filter(orm.KV{"note": n1}), []any{e1})
		ormtest.AssertQuerySetEqual(t, ctx, ExtraInfoObjects(db).Filter(orm.KV{"info": "e2"}).Or(ExtraInfoObjects(db).Filter(orm.KV{"note": n1})).Filter(orm.KV{"note": n1}), []any{e1})
	})

	// --- Queries6Tests (9) ---
	seedQ6 := func(t *testing.T, ctx context.Context, db *conn.DB) (t1, t2, t3, t4, t5 *Tag, ann1, ann2 *Annotation) {
		t.Helper()
		var err error
		gen, err := NamedCategoryObjects(db).Create(ctx, orm.KV{"name": "Generic"})
		ormtest.AssertNoError(t, err)
		t1, err = TagObjects(db).Create(ctx, orm.KV{"name": "t1", "category": gen})
		ormtest.AssertNoError(t, err)
		t2, err = TagObjects(db).Create(ctx, orm.KV{"name": "t2", "parent": t1, "category": gen})
		ormtest.AssertNoError(t, err)
		t3, err = TagObjects(db).Create(ctx, orm.KV{"name": "t3", "parent": t1})
		ormtest.AssertNoError(t, err)
		t4, err = TagObjects(db).Create(ctx, orm.KV{"name": "t4", "parent": t3})
		ormtest.AssertNoError(t, err)
		t5, err = TagObjects(db).Create(ctx, orm.KV{"name": "t5", "parent": t3})
		ormtest.AssertNoError(t, err)
		n1, err := NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo", "id": int64(1)})
		ormtest.AssertNoError(t, err)
		ann1, err = AnnotationObjects(db).Create(ctx, orm.KV{"name": "a1", "tag": t1})
		ormtest.AssertNoError(t, err)
		m2m, err := ann1.Notes(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2m.Add(ctx, n1))
		ann2, err = AnnotationObjects(db).Create(ctx, orm.KV{"name": "a2", "tag": t4})
		ormtest.AssertNoError(t, err)
		return
	}

	suite.RunTestCase("Queries6Tests/test_parallel_iterators", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQ6(t, ctx, db)
		qs := TagObjects(db).All()
		r1, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) < 3 || len(r2) < 3 || r1[0].Name != "t1" || r1[1].Name != "t2" || r1[2].Name != "t3" || r2[0].Name != "t1" {
			t.Fatalf("unexpected parallel results: %+v / %+v", r1, r2)
		}
		xs, err := XObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(xs) != 0 {
			t.Fatalf("expected empty X, got %+v", xs)
		}
	})

	suite.RunTestCase("Queries6Tests/test_nested_queries_sql", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := AnnotationObjects(db).Filter(orm.KV{"notes__in": NoteObjects(db).Filter(orm.KV{"note": "xyzzy"})})
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		if strings.Count(sqlStr, "SELECT") != 2 {
			t.Fatalf("expected 2 SELECTs in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries6Tests/test_tickets_8921_9188", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, t3, t4, t5, ann1, ann2 := seedQ6(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, PointerAObjects(db).Filter(orm.KV{"connection__pointerb__id": 1}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, PointerAObjects(db).Exclude(orm.KV{"connection__pointerb__id": 1}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.KV{"children": nil}), []any{t1, t3})
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Exclude(orm.KV{"parent__annotation__name": "a1"}), []any{t1, t4, t5})
		ormtest.AssertQuerySetEqual(t, ctx, AnnotationObjects(db).Exclude(orm.KV{"tag__children__name": "t2"}), []any{ann2})
		ormtest.AssertQuerySetEqual(t, ctx, AnnotationObjects(db).Filter(orm.KV{"notes__in": NoteObjects(db).Filter(orm.KV{"note": "n1"})}), []any{ann1})
	})

	suite.RunTestCase("Queries6Tests/test_ticket3739", func(t *testing.T, tc *ormtest.TestCase) {
		q1 := TagObjects(tc.DB()).OrderBy("name")
		if q1 == q1.All() {
			t.Fatal("expected All() to return a clone")
		}
	})

	suite.RunTestCase("Queries6Tests/test_ticket_11320", func(t *testing.T, tc *ormtest.TestCase) {
		qs := TagObjects(tc.DB()).Exclude(orm.KV{"category": nil}).Exclude(orm.KV{"category__name": "foo"})
		sqlStr := compileQuerySQL(t, tc.DB(), qs.RawQuery())
		if strings.Count(sqlStr, " INNER JOIN ") != 1 {
			t.Fatalf("expected 1 INNER JOIN in %s", sqlStr)
		}
	})

	suite.RunTestCase("Queries6Tests/test_distinct_ordered_sliced_subquery_aggregation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQ6(t, ctx, db)
		cnt, err := TagObjects(db).Distinct().OrderBy("category__name").Slice(0, 3).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected 3, got %d", cnt)
		}
	})

	suite.RunTestCase("Queries6Tests/test_multiple_columns_with_the_same_name_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, t2, _, t4, t5, _, _ := seedQ6(t, ctx, db)
		r1, err := TagObjects(db).OrderBy("name").ValuesListQuery("name", "category__name").Slice(0, 2).Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) != 2 || r1[0][0] != "t1" || r1[0][1] != "Generic" || r1[1][0] != "t2" || r1[1][1] != "Generic" {
			t.Fatalf("unexpected r1: %+v", r1)
		}
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).OrderBy("name").SelectRelated("category").Slice(0, 2), []any{t1, t2})
		r2, err := TagObjects(db).OrderBy("-name").ValuesListQuery("name", "parent__name").Slice(0, 2).Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(r2) != 2 || r2[0][0] != "t5" || r2[0][1] != "t3" || r2[1][0] != "t4" || r2[1][1] != "t3" {
			t.Fatalf("unexpected r2: %+v", r2)
		}
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).OrderBy("-name").SelectRelated("parent").Slice(0, 2), []any{t5, t4})
	})

	suite.RunTestCase("Queries6Tests/test_col_alias_quoted", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedQ6(t, ctx, db)
		var agg map[string]any
		queries := ormtest.CaptureQueries(t, db, func() {
			var err error
			agg, err = TagObjects(db).ValuesQuery("parent").Annotate(map[string]orm.Expression{"tag_per_parent": orm.Count("pk")}).Aggregate(ctx, map[string]orm.Expression{"tag_per_parent__max": orm.Max("tag_per_parent")})
			ormtest.AssertNoError(t, err)
		})
		if agg["tag_per_parent__max"] != int64(2) {
			t.Fatalf("expected 2, got %+v", agg)
		}
		expectedAlias := "AS " + db.Backend().Operations().QuoteName("parent")
		if !strings.Contains(queries[0].SQL, expectedAlias) {
			t.Fatalf("expected %s in %s", expectedAlias, queries[0].SQL)
		}
	})

	suite.RunTestCase("Queries6Tests/test_xor_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, t2, _, _, _, _, _ := seedQ6(t, ctx, db)
		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).Filter(
			orm.Q(orm.NewExists(TagObjects(db).Filter(orm.KV{"id": orm.OuterRef("id"), "name": "t3"}).RawQuery())).Xor(
				orm.Q(orm.NewExists(TagObjects(db).Filter(orm.KV{"id": orm.OuterRef("id"), "parent": t1}).RawQuery())),
			),
		), []any{t2})
	})

	// --- RawQueriesTests (1) ---
	suite.RunTestCase("RawQueriesTests/test_ticket14729", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo", "id": int64(1)})
		ormtest.AssertNoError(t, err)
		qs1 := NoteObjects(db).Raw("SELECT * FROM queries_note WHERE note = %s", "n1")
		if got := qs1.String(); got != "<RawQuerySet: SELECT * FROM queries_note WHERE note = n1>" {
			t.Fatalf("unexpected repr: %s", got)
		}
		qs2 := NoteObjects(db).Raw("SELECT * FROM queries_note WHERE note = %s and misc = %s", "n1", "foo")
		if got := qs2.String(); got != "<RawQuerySet: SELECT * FROM queries_note WHERE note = n1 and misc = foo>" {
			t.Fatalf("unexpected repr: %s", got)
		}
	})

	// --- GeneratorExpressionTests (1) ---
	suite.RunTestCase("GeneratorExpressionTests/test_ticket10432", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), NoteObjects(tc.DB()).Filter(orm.KV{"pk__in": []any{}}), []any{})
	})

	// --- ComparisonTests (1) ---
	suite.RunTestCase("ComparisonTests/test_ticket8597", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1, err := NoteObjects(db).Create(ctx, orm.KV{"note": "n1", "misc": "foo", "id": int64(1)})
		ormtest.AssertNoError(t, err)
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "e1", "note": n1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "num": int64(2002), "extra": e1})
		ormtest.AssertNoError(t, err)
		itemAB, err := ItemObjects(db).Create(ctx, orm.KV{"name": "a_b", "created": time.Now().UTC(), "creator": a2, "note": n1})
		ormtest.AssertNoError(t, err)
		itemXY, err := ItemObjects(db).Create(ctx, orm.KV{"name": "x%y", "created": time.Now().UTC(), "creator": a2, "note": n1})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"name__iexact": "A_b"}), []any{itemAB})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"name__iexact": "x%Y"}), []any{itemXY})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"name__istartswith": "A_b"}), []any{itemAB})
		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).Filter(orm.KV{"name__iendswith": "A_b"}), []any{itemAB})
	})

	// --- ExistsSql (5) ---
	suite.RunTestCase("ExistsSql/test_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		queries := ormtest.CaptureQueries(t, db, func() {
			ex, err := TagObjects(db).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if ex {
				t.Fatal("expected false")
			}
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		qn := db.Backend().Operations().QuoteName
		if strings.Contains(queries[0].SQL, qn("id")) || strings.Contains(queries[0].SQL, qn("name")) {
			t.Fatalf("did not expect id/name in %s", queries[0].SQL)
		}
	})

	suite.RunTestCase("ExistsSql/test_distinct_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		queries := ormtest.CaptureQueries(t, db, func() {
			ex, err := ArticleObjects(db).Distinct().Exists(ctx)
			ormtest.AssertNoError(t, err)
			if ex {
				t.Fatal("expected false")
			}
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		qn := db.Backend().Operations().QuoteName
		if strings.Contains(queries[0].SQL, qn("id")) || strings.Contains(queries[0].SQL, qn("name")) {
			t.Fatalf("did not expect id/name in %s", queries[0].SQL)
		}
	})

	suite.RunTestCase("ExistsSql/test_sliced_distinct_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		queries := ormtest.CaptureQueries(t, db, func() {
			ex, err := ArticleObjects(db).Distinct().Slice(1, 3).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if ex {
				t.Fatal("expected false")
			}
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		qn := db.Backend().Operations().QuoteName
		if !strings.Contains(queries[0].SQL, qn("id")) || !strings.Contains(queries[0].SQL, qn("name")) {
			t.Fatalf("expected id/name in %s", queries[0].SQL)
		}
	})

	suite.RunTestCase("ExistsSql/test_ticket_18414", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		now := time.Now().UTC()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "one", "created": now})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"name": "one", "created": now})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"name": "two", "created": now})
		ormtest.AssertNoError(t, err)
		if ex, err := ArticleObjects(db).Exists(ctx); err != nil || !ex {
			t.Fatalf("expected true, got %v err=%v", ex, err)
		}
		if ex, err := ArticleObjects(db).Distinct().Exists(ctx); err != nil || !ex {
			t.Fatalf("expected true, got %v err=%v", ex, err)
		}
		if ex, err := ArticleObjects(db).Distinct().Slice(1, 3).Exists(ctx); err != nil || !ex {
			t.Fatalf("expected true, got %v err=%v", ex, err)
		}
		if ex, err := ArticleObjects(db).Distinct().Slice(1, 1).Exists(ctx); err != nil || ex {
			t.Fatalf("expected false, got %v err=%v", ex, err)
		}
	})

	suite.RunTestCase("ExistsSql/test_ticket_18414_distinct_on", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().CanDistinctOnFields() {
			t.Skip("backend does not support distinct on fields")
		}
		now := time.Now().UTC()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "one", "created": now})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"name": "one", "created": now})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"name": "two", "created": now})
		ormtest.AssertNoError(t, err)
		if ex, err := ArticleObjects(db).Distinct("name").Exists(ctx); err != nil || !ex {
			t.Fatalf("expected true, got %v err=%v", ex, err)
		}
		if ex, err := ArticleObjects(db).Distinct("name").Slice(1, 2).Exists(ctx); err != nil || !ex {
			t.Fatalf("expected true, got %v err=%v", ex, err)
		}
		if ex, err := ArticleObjects(db).Distinct("name").Slice(2, 3).Exists(ctx); err != nil || ex {
			t.Fatalf("expected false, got %v err=%v", ex, err)
		}
	})

	// --- QuerysetOrderedTests (8) ---
	suite.RunTestCase("QuerysetOrderedTests/test_no_default_or_explicit_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		if AnnotationObjects(tc.DB()).All().Ordered() {
			t.Fatal("expected false")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_cleared_default_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		if !TagObjects(db).All().Ordered() {
			t.Fatal("expected true")
		}
		if TagObjects(db).OrderBy().Ordered() {
			t.Fatal("expected false")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_explicit_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		if !AnnotationObjects(tc.DB()).OrderBy("id").Ordered() {
			t.Fatal("expected true")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_empty_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		if !AnnotationObjects(tc.DB()).None().Ordered() {
			t.Fatal("expected true")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_order_by_extra", func(t *testing.T, tc *ormtest.TestCase) {
		if !AnnotationObjects(tc.DB()).ExtraOpts(orm.ExtraArgs{OrderBy: []string{"id"}}).Ordered() {
			t.Fatal("expected true")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_annotated_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AnnotationObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_notes": orm.Count("notes")})
		if qs.Ordered() {
			t.Fatal("expected false")
		}
		if !qs.OrderBy("num_notes").Ordered() {
			t.Fatal("expected true")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_annotated_default_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := TagObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_notes": orm.Count("pk")})
		if qs.Ordered() {
			t.Fatal("expected false")
		}
		if !qs.OrderBy("name").Ordered() {
			t.Fatal("expected true")
		}
	})
	suite.RunTestCase("QuerysetOrderedTests/test_annotated_values_default_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := TagObjects(tc.DB()).ValuesQuery("name").Annotate(map[string]orm.Expression{"num_notes": orm.Count("pk")})
		if qs.Ordered() {
			t.Fatal("expected false")
		}
		if !qs.OrderBy("name").Ordered() {
			t.Fatal("expected true")
		}
	})

	// --- SubqueryTests (5) ---
	seedSubq := func(t *testing.T, ctx context.Context, db *conn.DB) []int64 {
		t.Helper()
		ids := make([]int64, 4)
		for i, name := range []string{"first", "second", "third", "fourth"} {
			nc, err := NamedCategoryObjects(db).Create(ctx, orm.KV{"name": name})
			ormtest.AssertNoError(t, err)
			ids[i] = nc.DumbcategoryPtrID
		}
		return ids
	}

	suite.RunTestCase("SubqueryTests/test_ordered_subselect", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "mysql" {
			t.Skip("mysql does not support allow_sliced_subqueries_with_in")
		}
		ids := seedSubq(t, ctx, db)
		q1 := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Slice(0, 2)}).ValuesListQuery("id")
		v1, err := q1.Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v1, []any{ids[2], ids[3]}, false)

		q2 := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Limit(2)}).ValuesListQuery("id")
		v2, err := q2.Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v2, []any{ids[2], ids[3]}, false)

		q3 := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Slice(1, 2)}).ValuesListQuery("id")
		v3, err := q3.Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v3, []any{ids[2]}, false)

		q4 := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Offset(2)}).ValuesListQuery("id")
		v4, err := q4.Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v4, []any{ids[0], ids[1]}, false)
	})

	suite.RunTestCase("SubqueryTests/test_slice_subquery_and_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "mysql" {
			t.Skip("mysql does not support allow_sliced_subqueries_with_in")
		}
		ids := seedSubq(t, ctx, db)
		g1, err := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Slice(0, 2)}).OrderBy("id").Slice(0, 2).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, g1, []any{ids[2], ids[3]})

		g2, err := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Slice(1, 3)}).OrderBy("id").Slice(1, 3).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, g2, []any{ids[2]})

		g3, err := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Offset(2)}).OrderBy("id").Offset(1).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, g3, []any{ids[1]})
	})

	suite.RunTestCase("SubqueryTests/test_related_sliced_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "mysql" {
			t.Skip("mysql does not support allow_sliced_subqueries_with_in")
		}
		seedSubq(t, ctx, db)
		gen, err := NamedCategoryObjects(db).Create(ctx, orm.KV{"name": "Generic"})
		ormtest.AssertNoError(t, err)
		t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "t1", "category": gen})
		ormtest.AssertNoError(t, err)
		t2, err := TagObjects(db).Create(ctx, orm.KV{"name": "t2", "category": gen})
		ormtest.AssertNoError(t, err)
		_, err = ManagedModelObjects(db).Create(ctx, orm.KV{"data": "mm1", "tag": t1, "public": true})
		ormtest.AssertNoError(t, err)
		mm2, err := ManagedModelObjects(db).Create(ctx, orm.KV{"data": "mm2", "tag": t2, "public": true})
		ormtest.AssertNoError(t, err)
		got, err := ManagedModelNormalObjects(db).Filter(orm.KV{"tag__in": TagObjects(db).OrderBy("-id").Limit(1)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*ManagedModel{mm2})
	})

	suite.RunTestCase("SubqueryTests/test_sliced_delete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "mysql" {
			t.Skip("mysql does not support allow_sliced_subqueries_with_in")
		}
		ids := seedSubq(t, ctx, db)
		_, _, err := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Slice(0, 1)}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		v1, err := DumbCategoryObjects(db).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v1, []any{ids[0], ids[1], ids[2]}, false)

		_, _, err = DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Slice(1, 2)}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		v2, err := DumbCategoryObjects(db).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v2, []any{ids[0], ids[2]}, false)

		_, _, err = DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).OrderBy("-id").Offset(1)}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		v3, err := DumbCategoryObjects(db).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v3, []any{ids[2]}, false)
	})

	suite.RunTestCase("SubqueryTests/test_distinct_ordered_sliced_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "mysql" {
			t.Skip("mysql does not support allow_sliced_subqueries_with_in")
		}
		ids := seedSubq(t, ctx, db)
		v1, err := NamedCategoryObjects(db).Filter(orm.KV{"id__in": NamedCategoryObjects(db).Distinct().OrderBy("name").Slice(0, 2)}).OrderBy("name").ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v1, []any{"first", "fourth"})

		v2, err := NamedCategoryObjects(db).Filter(orm.KV{"id__in": NamedCategoryObjects(db).Distinct().OrderBy("-name").ValuesQuery("id").Slice(0, 2)}).OrderBy("name").ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v2, []any{"second", "third"})

		base := ids[0] - 1
		doubleExpr := orm.F("id").Sub(base).Mul(2).Add(base)
		v3, err := DumbCategoryObjects(db).Filter(orm.KV{"id__in": DumbCategoryObjects(db).Annotate(map[string]orm.Expression{"double_id": doubleExpr}).OrderBy("id").Distinct().ValuesQuery("double_id").Slice(0, 2)}).OrderBy("id").ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v3, []any{ids[1], ids[3]})
	})

	// --- QuerySetBitwiseOperationTests (10) ---
	seedBitwise := func(t *testing.T, ctx context.Context, db *conn.DB) (school *School, r1, r2, r3, r4 *Classroom, ann1 *Annotation, bu1, bu2 *BaseUser) {
		t.Helper()
		var err error
		school, err = SchoolObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		r1, err = ClassroomObjects(db).Create(ctx, orm.KV{"school": school, "has_blackboard": false, "name": "Room 1"})
		ormtest.AssertNoError(t, err)
		r2, err = ClassroomObjects(db).Create(ctx, orm.KV{"school": school, "has_blackboard": true, "name": "Room 2"})
		ormtest.AssertNoError(t, err)
		r3, err = ClassroomObjects(db).Create(ctx, orm.KV{"school": school, "has_blackboard": true, "name": "Room 3"})
		ormtest.AssertNoError(t, err)
		r4, err = ClassroomObjects(db).Create(ctx, orm.KV{"school": school, "has_blackboard": false, "name": "Room 4"})
		ormtest.AssertNoError(t, err)
		tag, err := TagObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ann1, err = AnnotationObjects(db).Create(ctx, orm.KV{"tag": tag})
		ormtest.AssertNoError(t, err)
		ann2, err := AnnotationObjects(db).Create(ctx, orm.KV{"tag": tag})
		ormtest.AssertNoError(t, err)
		nMgr, err := ann1.Notes(db)
		ormtest.AssertNoError(t, err)
		nM, err := nMgr.Create(ctx, orm.KV{"tag": tag})
		ormtest.AssertNoError(t, err)
		note := nM.(*Note)
		bu1, err = BaseUserObjects(db).Create(ctx, orm.KV{"annotation": ann1})
		ormtest.AssertNoError(t, err)
		bu2, err = BaseUserObjects(db).Create(ctx, orm.KV{"annotation": ann2})
		ormtest.AssertNoError(t, err)
		_, err = TaskObjects(db).Create(ctx, orm.KV{"owner": bu2, "creator": bu2, "note": note})
		ormtest.AssertNoError(t, err)
		return
	}

	suite.RunTestCase("QuerySetBitwiseOperationTests/test_or_with_rhs_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, r1, r2, r3, _, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true})
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false}).Slice(0, 1)
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Or(qs2), []any{r1, r2, r3}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_or_with_lhs_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, r1, r2, _, r4, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true}).Slice(0, 1)
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Or(qs2), []any{r1, r2, r4}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_or_with_both_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, r1, r2, _, _, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false}).Slice(0, 1)
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true}).Slice(0, 1)
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Or(qs2), []any{r1, r2}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_or_with_both_slice_and_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, r3, r4, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false}).OrderBy("-pk").Slice(0, 1)
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true}).OrderBy("-name").Slice(0, 1)
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Or(qs2), []any{r3, r4}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_xor_with_rhs_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, r1, r2, r3, _, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true})
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false}).Slice(0, 1)
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Xor(qs2), []any{r1, r2, r3}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_xor_with_lhs_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, r1, r2, _, r4, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true}).Slice(0, 1)
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false})
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Xor(qs2), []any{r1, r2, r4}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_xor_with_both_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, r1, r2, _, _, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false}).Slice(0, 1)
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true}).Slice(0, 1)
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Xor(qs2), []any{r1, r2}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_xor_with_both_slice_and_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, r3, r4, _, _, _ := seedBitwise(t, ctx, db)
		qs1 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": false}).OrderBy("-pk").Slice(0, 1)
		qs2 := ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true}).OrderBy("-name").Slice(0, 1)
		ormtest.AssertQuerySetEqual(t, ctx, qs1.Xor(qs2), []any{r3, r4}, false)
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_subquery_aliases", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		school, _, _, _, _, _, _, _ := seedBitwise(t, ctx, db)
		combined := SchoolObjects(db).Filter(orm.KV{"pk__isnull": false}).And(SchoolObjects(db).Filter(
			orm.Q(orm.NewExists(ClassroomObjects(db).Filter(orm.KV{"has_blackboard": true, "school": orm.OuterRef("pk")}).RawQuery())),
		))
		ormtest.AssertQuerySetEqual(t, ctx, combined, []any{school})
		ormtest.AssertQuerySetEqual(t, ctx, SchoolObjects(db).Filter(orm.KV{"pk__in": combined.ValuesQuery("pk")}), []any{school})
	})
	suite.RunTestCase("QuerySetBitwiseOperationTests/test_conflicting_aliases_during_combine", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, _, ann1, bu1, bu2 := seedBitwise(t, ctx, db)
		buMgr, err := ann1.BaseuserSet(db)
		ormtest.AssertNoError(t, err)
		qs1 := orm.NewQuerySet[*BaseUser](db, BaseUserMeta)
		*qs1.RawQuery() = *buMgr.All().RawQuery().Clone()
		notesMgr, err := ann1.Notes(db)
		ormtest.AssertNoError(t, err)
		qs2 := BaseUserObjects(db).Filter(orm.Q(orm.KV{"owner__note__in": notesMgr.All()}).Or(orm.Q(orm.KV{"creator__note__in": notesMgr.All()})))
		ormtest.AssertQuerySetEqual(t, ctx, qs1, []any{bu1})
		ormtest.AssertQuerySetEqual(t, ctx, qs2, []any{bu2})
		rA, err := qs2.Or(qs1).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		rB, err := qs1.Or(qs2).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rA, rB, false)
		ormtest.AssertModelsEqual(t, rA, []*BaseUser{bu1, bu2}, false)
	})

	// --- CloneTests (3) ---
	suite.RunTestCase("CloneTests/test_evaluated_queryset_as_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, err := NoteObjects(db).Create(ctx, orm.KV{"note": "Test1", "misc": "misc"})
		ormtest.AssertNoError(t, err)
		_, err = ExtraInfoObjects(db).Create(ctx, orm.KV{"info": "good", "note": n})
		ormtest.AssertNoError(t, err)
		nList := NoteObjects(db).All()
		_, err = nList.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ei, err := ExtraInfoObjects(db).Filter(orm.KV{"note__in": nList}).First(ctx)
		ormtest.AssertNoError(t, err)
		if ei.Info != "good" {
			t.Fatalf("expected good, got %s", ei.Info)
		}
	})
	suite.RunTestCase("CloneTests/test_no_model_options_cloning", func(t *testing.T, tc *ormtest.TestCase) {
		qs := NoteObjects(tc.DB()).Filter(orm.KV{"pk__lte": orm.F("pk").Add(1)})
		cloned := qs.All()
		if cloned.RawQuery().Model != NoteMeta {
			t.Fatal("expected ModelMeta pointer to be preserved without cloning")
		}
	})
	suite.RunTestCase("CloneTests/test_no_fields_cloning", func(t *testing.T, tc *ormtest.TestCase) {
		qs := NoteObjects(tc.DB()).Filter(orm.KV{"note": orm.F("misc")})
		cloned := qs.All()
		if cloned.RawQuery().Model != NoteMeta {
			t.Fatal("expected fields/meta pointers preserved on clone")
		}
	})

	// --- EmptyQuerySetTests (3) ---
	suite.RunTestCase("EmptyQuerySetTests/test_emptyqueryset_values", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := NumberObjects(tc.DB()).None().ValuesQuery("num").OrderBy("num").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows) != 0 {
			t.Fatalf("expected empty, got %+v", rows)
		}
	})
	suite.RunTestCase("EmptyQuerySetTests/test_values_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"pk__in": NumberObjects(db).None().ValuesQuery("pk")}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, NumberObjects(db).Filter(orm.KV{"pk__in": NumberObjects(db).None().ValuesListQuery("pk")}), []any{})
	})
	suite.RunTestCase("EmptyQuerySetTests/test_ticket_19151", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := AuthorObjects(db).None()
		m, err := q.Values(ctx)
		ormtest.AssertNoError(t, err)
		r, err := q.ValuesList(ctx)
		ormtest.AssertNoError(t, err)
		if len(m) != 0 || len(r) != 0 {
			t.Fatalf("expected empty, got %+v / %+v", m, r)
		}
	})

	// --- ValuesQuerysetTests (18) ---
	suite.RunTestCase("ValuesQuerysetTests/test_flat_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).ValuesListQuery("num").ValuesListQuery("num").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(72)})
	})
	suite.RunTestCase("ValuesQuerysetTests/test_duplicate_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).ValuesListQuery("num", "num").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != int64(72) || rows[0][1] != int64(72) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
		rows2, err := NumberObjects(db).ValuesListQueryExpr(orm.F("num"), orm.F("num")).Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows2) != 1 || rows2[0][0] != int64(72) || rows2[0][1] != int64(72) {
			t.Fatalf("unexpected rows2: %+v", rows2)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).Extra(map[string]string{"value_plus_x": "num+?", "value_minus_x": "num-?"}, 1, 2).OrderBy("value_minus_x").ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["num"] != int64(72) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_values_order_twice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).Extra(map[string]string{"value_plus_one": "num+1", "value_minus_one": "num-1"}).OrderBy("value_minus_one").OrderBy("value_plus_one").ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["num"] != int64(72) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_values_order_multiple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).Extra(map[string]string{"value_plus_one": "num+1", "value_minus_one": "num-1", "constant_value": "1"}).OrderBy("value_plus_one", "value_minus_one", "constant_value").ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["num"] != int64(72) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_values_order_in_extra", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		_, err = NumberObjects(db).ExtraOpts(orm.ExtraArgs{
			Select:  map[string]string{"value_plus_one": "num+1", "value_minus_one": "num-1"},
			OrderBy: []string{"value_minus_one"},
		}).ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_select_params_values_order_in_extra", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).ExtraOpts(orm.ExtraArgs{
			Select:       map[string]string{"value_plus_x": "num+?"},
			SelectParams: []any{1},
			OrderBy:      []string{"value_plus_x"},
		}).Filter(orm.KV{"num": 72}).ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["num"] != int64(72) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_multiple_select_params_values_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).Extra(map[string]string{"value_plus_x": "num+?", "value_minus_x": "num-?"}, 72, 72).OrderBy("value_minus_x").Filter(orm.KV{"num": 1}).ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 0 {
			t.Fatalf("expected empty, got %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_extra_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).Extra(map[string]string{"value_plus_one": "num+1"}).OrderBy("value_plus_one").ValuesListQuery("num").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != int64(72) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_flat_extra_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Extra(map[string]string{"value_plus_one": "num+1"}).OrderBy("value_plus_one").ValuesListQuery("num").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(72)})
	})
	suite.RunTestCase("ValuesQuerysetTests/test_field_error_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		err := TagObjects(tc.DB()).ValuesListQuery("name__foo").Err()
		if err == nil || !errors.Is(err, dberr.ErrFieldError) || !strings.Contains(strings.ToLower(err.Error()), "join on the field not permitted") {
			t.Fatalf("expected FieldError join not permitted, got %v", err)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_list_flat", func(t *testing.T, tc *ormtest.TestCase) {
		// Go exposes Flat() and Maps()/Rows() as distinct methods rather than kwargs flat=True, named=True.
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		flat, err := NumberObjects(db).ValuesListFlat(ctx, "num")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, flat, []any{int64(72)})
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_list_bad_field_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		rows, err := NumberObjects(db).Extra(map[string]string{"1": "num+1"}).ValuesQuery("1").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["1"] != int64(73) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_list_with_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		m, err := NumberObjects(db).Extra(map[string]string{"num2": "num+1"}).Annotate(map[string]orm.Expression{"id__count": orm.Count("id")}).ValuesQuery("num", "num2").First(ctx)
		ormtest.AssertNoError(t, err)
		if m["num"] != int64(72) || m["num2"] != int64(73) {
			t.Fatalf("unexpected map: %+v", m)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_list_without_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		m, err := NumberObjects(db).Extra(map[string]string{"num2": "num+1"}).Annotate(map[string]orm.Expression{"id__count": orm.Count("id")}).ValuesQuery().First(ctx)
		ormtest.AssertNoError(t, err)
		if m["num"] != int64(72) || m["num2"] != int64(73) || m["id__count"] != int64(1) {
			t.Fatalf("unexpected map: %+v", m)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_list_expression_with_default_alias", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		expr := orm.Count("id")
		rows, err := NumberObjects(db).Annotate(map[string]orm.Expression{"id__count1": expr}).ValuesListQueryExpr(expr, "id__count1").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != int64(1) || rows[0][1] != int64(1) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_list_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		expr := orm.F("num").Add(1)
		rows, err := NumberObjects(db).Annotate(map[string]orm.Expression{"combinedexpression1": expr}).ValuesListQueryExpr(expr, "combinedexpression1").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != int64(73) || rows[0][1] != int64(73) {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
	suite.RunTestCase("ValuesQuerysetTests/test_named_values_pickle", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"num": int64(72)})
		ormtest.AssertNoError(t, err)
		vqs := NumberObjects(db).ValuesListQuery("num", "other_num")
		data, err := orm.PickleValuesQuerySet(ctx, vqs)
		ormtest.AssertNoError(t, err)
		vqs2, _, err := orm.UnpickleValuesQuerySet(data, db, suite.Registry())
		ormtest.AssertNoError(t, err)
		rows, err := vqs2.Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != int64(72) || rows[0][1] != nil {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
}
