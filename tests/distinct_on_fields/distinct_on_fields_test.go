package distinct_on_fields

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestDistinctOnTests ports Django's DistinctOnTests (7 tests).
func TestDistinctOnTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	db := suite.DB()
	if !db.Backend().Features().CanDistinctOnFields() {
		t.Skip("skipping distinct_on_fields tests: backend does not support DISTINCT ON")
	}

	ctx := context.Background()

	t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "t1"})
	ormtest.AssertNoError(t, err)
	t2, err := TagObjects(db).Create(ctx, orm.KV{"name": "t2", "parent": t1})
	ormtest.AssertNoError(t, err)
	t3, err := TagObjects(db).Create(ctx, orm.KV{"name": "t3", "parent": t1})
	ormtest.AssertNoError(t, err)
	t4, err := TagObjects(db).Create(ctx, orm.KV{"name": "t4", "parent": t3})
	ormtest.AssertNoError(t, err)
	t5, err := TagObjects(db).Create(ctx, orm.KV{"name": "t5", "parent": t3})
	ormtest.AssertNoError(t, err)

	p1o1, err := StaffObjects(db).Create(ctx, orm.KV{"id": 1, "name": "p1", "organisation": "o1"})
	ormtest.AssertNoError(t, err)
	p2o1, err := StaffObjects(db).Create(ctx, orm.KV{"id": 2, "name": "p2", "organisation": "o1"})
	ormtest.AssertNoError(t, err)
	p3o1, err := StaffObjects(db).Create(ctx, orm.KV{"id": 3, "name": "p3", "organisation": "o1"})
	ormtest.AssertNoError(t, err)
	p1o2, err := StaffObjects(db).Create(ctx, orm.KV{"id": 4, "name": "p1", "organisation": "o2"})
	ormtest.AssertNoError(t, err)
	coworkers, err := p1o1.Coworkers(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, coworkers.Add(ctx, p2o1, p3o1))
	st1, err := StaffTagObjects(db).Create(ctx, orm.KV{"staff": p1o1, "tag": t1})
	ormtest.AssertNoError(t, err)
	_, err = StaffTagObjects(db).Create(ctx, orm.KV{"staff": p1o1, "tag": t1})
	ormtest.AssertNoError(t, err)

	celeb1, err := CelebrityObjects(db).Create(ctx, orm.KV{"name": "c1"})
	ormtest.AssertNoError(t, err)
	celeb2, err := CelebrityObjects(db).Create(ctx, orm.KV{"name": "c2"})
	ormtest.AssertNoError(t, err)

	fan1, err := FanObjects(db).Create(ctx, orm.KV{"fan_of": celeb1})
	ormtest.AssertNoError(t, err)
	fan2, err := FanObjects(db).Create(ctx, orm.KV{"fan_of": celeb1})
	ormtest.AssertNoError(t, err)
	fan3, err := FanObjects(db).Create(ctx, orm.KV{"fan_of": celeb2})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("DistinctOnTests/test_basic_distinct_on", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		expectedTags := []any{t1, t2, t4}
		if db.Backend().Features().NullsOrderLargest() {
			expectedTags = []any{t2, t4, t1}
		}

		type modelCase struct {
			name string
			qs   orm.AnyQuerySet
			want []any
		}
		cases := []modelCase{
			{"staff distinct", StaffObjects(db).Distinct().OrderBy("name"), []any{p1o1, p1o2, p2o1, p3o1}},
			{"staff distinct(name)", StaffObjects(db).Distinct("name").OrderBy("name"), []any{p1o1, p2o1, p3o1}},
			{"staff distinct(org)", StaffObjects(db).Distinct("organisation").OrderBy("organisation", "name"), []any{p1o1, p1o2}},
			{"staff distinct(name, org)", StaffObjects(db).Distinct("name", "organisation").OrderBy("name", "organisation"), []any{p1o1, p1o2, p2o1, p3o1}},
			{"celebrity distinct(name)", CelebrityObjects(db).Filter(orm.KV{"fan__in": []*Fan{fan1, fan2, fan3}}).Distinct("name").OrderBy("name"), []any{celeb1, celeb2}},
			{"celebrity combined", CelebrityObjects(db).Filter(orm.KV{"fan__in": []*Fan{fan1, fan2}}).Distinct("name").OrderBy("name").Or(CelebrityObjects(db).Filter(orm.KV{"fan__in": []*Fan{fan3}}).Distinct("name").OrderBy("name")), []any{celeb1, celeb2}},
			{"stafftag distinct(staff, tag)", StaffTagObjects(db).Distinct("staff", "tag"), []any{st1}},
			{"tag distinct(parent)", TagObjects(db).OrderBy("parent__pk", "pk").Distinct("parent"), expectedTags},
			{"stafftag select_related distinct(staff__name)", StaffTagObjects(db).SelectRelated("staff").Distinct("staff__name").OrderBy("staff__name"), []any{st1}},
		}
		for _, tcCase := range cases {
			got, err := tcCase.qs.FetchModels(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != len(tcCase.want) {
				t.Fatalf("%s: expected %d rows, got %d", tcCase.name, len(tcCase.want), len(got))
			}
			for i := range got {
				if !orm.Equal(got[i], tcCase.want[i].(orm.Model)) {
					t.Fatalf("%s[%d]: expected %v, got %v", tcCase.name, i, tcCase.want[i], got[i])
				}
			}
		}

		// ValuesList: Fetch the alphabetically first coworker for each worker
		vl, err := StaffObjects(db).Distinct("id").OrderBy("id", "coworkers__name").ValuesList(ctx, "id", "coworkers__name")
		ormtest.AssertNoError(t, err)
		wantVL := [][]any{{int64(1), "p2"}, {int64(2), "p1"}, {int64(3), "p1"}, {int64(4), nil}}
		ormtest.AssertValuesEqual(t, vl, wantVL)

		// Combining queries with non-unique query or different distinct_fields is not allowed.
		baseQS := CelebrityObjects(db).All()
		_, err = baseQS.Distinct("id").And(baseQS).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot combine a unique query with a non-unique query.") {
			t.Fatalf("expected non-unique combine error, got %v", err)
		}
		_, err = baseQS.Distinct("id").And(baseQS.Distinct("name")).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot combine queries with different distinct fields.") {
			t.Fatalf("expected different distinct fields combine error, got %v", err)
		}

		// Test join unreffing
		c1 := CelebrityObjects(db).Distinct("greatest_fan__id", "greatest_fan__fan_of")
		sql1, _, err := orm.NewSQLCompiler(c1.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sql1, "OUTER JOIN") {
			t.Fatalf("expected OUTER JOIN in %s", sql1)
		}
		c2 := c1.Distinct("pk")
		sql2, _, err := orm.NewSQLCompiler(c2.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if strings.Contains(sql2, "OUTER JOIN") {
			t.Fatalf("did not expect OUTER JOIN in %s", sql2)
		}
	})

	suite.RunTestCase("DistinctOnTests/test_sliced_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := StaffObjects(db).All().Slice(0, 5).Distinct("name")
		if qs.Err() == nil || !strings.Contains(qs.Err().Error(), "Cannot create distinct fields once a slice has been taken.") {
			t.Fatalf("expected slice+distinct error, got %v", qs.Err())
		}
	})

	suite.RunTestCase("DistinctOnTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		newName := strings.ToUpper(t1.Name)
		_, err := TagObjects(db).Create(ctx, orm.KV{"name": newName})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, TagObjects(db).OrderBy().Distinct("name__lower"), []any{t1, t2, t3, t4, t5}, false)
	})

	suite.RunTestCase("DistinctOnTests/test_distinct_not_implemented_checks", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := CelebrityObjects(db).Annotate(map[string]orm.Expression{"m": orm.Max("id")}).Distinct("id").Limit(1).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "annotate() + distinct(fields) is not implemented.") {
			t.Fatalf("expected annotate+distinct error, got %v", err)
		}

		_, err = CelebrityObjects(db).Distinct("id").Annotate(map[string]orm.Expression{"m": orm.Max("id")}).Limit(1).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "annotate() + distinct(fields) is not implemented.") {
			t.Fatalf("expected distinct+annotate error, got %v", err)
		}

		// Calling distinct() clears distinct_fields before execution.
		_, err = CelebrityObjects(db).Distinct("id").Annotate(map[string]orm.Expression{"m": orm.Max("id")}).Distinct().Limit(1).Fetch(ctx)
		ormtest.AssertNoError(t, err)

		_, err = CelebrityObjects(db).Distinct("id").Aggregate(ctx, map[string]orm.Expression{"m": orm.Max("id")})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "aggregate() + distinct(fields) not implemented.") {
			t.Fatalf("expected aggregate+distinct error, got %v", err)
		}
	})

	suite.RunTestCase("DistinctOnTests/test_distinct_on_in_ordered_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		sub1 := StaffObjects(db).Distinct("name").OrderBy("name", "id")
		qs1 := StaffObjects(db).Filter(orm.KV{"pk__in": sub1}).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, qs1, []any{p1o1, p2o1, p3o1})

		sub2 := StaffObjects(db).Distinct("name").OrderBy("name", "-id")
		qs2 := StaffObjects(db).Filter(orm.KV{"pk__in": sub2}).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, qs2, []any{p1o2, p2o1, p3o1})
	})

	suite.RunTestCase("DistinctOnTests/test_distinct_on_get_ordering_preserved", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		staff, err := StaffObjects(db).Distinct("name").OrderBy("name", "-organisation").Get(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)
		if staff.Organisation != "o2" {
			t.Fatalf("expected o2, got %q", staff.Organisation)
		}
	})

	suite.RunTestCase("DistinctOnTests/test_distinct_on_mixed_case_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		qs := StaffObjects(db).Annotate(map[string]orm.Expression{
			"nAmEAlIaS": orm.F("name"),
		}).Distinct("nAmEAlIaS").OrderBy("nAmEAlIaS")
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{p1o1, p2o1, p3o1})
	})
}
