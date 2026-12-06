package expressions

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type basicExprSeed struct {
	exampleInc *Company
	foobarLtd  *Company
	gmbh       *Company
	joe        *Employee
	frank      *Employee
	max        *Employee
}

func seedBasicExprData(t *testing.T, ctx context.Context, db *conn.DB) basicExprSeed {
	t.Helper()
	var s basicExprSeed
	var err error
	s.joe, err = EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Joe", "lastname": "Smith", "salary": int64(10)})
	ormtest.AssertNoError(t, err)
	s.frank, err = EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Frank", "lastname": "Meyer", "salary": int64(20)})
	ormtest.AssertNoError(t, err)
	s.max, err = EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Max", "lastname": "Mustermann", "salary": int64(30)})
	ormtest.AssertNoError(t, err)

	s.exampleInc, err = CompanyObjects(db).Create(ctx, orm.KV{
		"name": "Example Inc.", "num_employees": 2300, "num_chairs": 5, "ceo": s.joe,
	})
	ormtest.AssertNoError(t, err)
	s.foobarLtd, err = CompanyObjects(db).Create(ctx, orm.KV{
		"name": "Foobar Ltd.", "num_employees": 3, "num_chairs": 4, "based_in_eu": true, "ceo": s.frank,
	})
	ormtest.AssertNoError(t, err)
	s.gmbh, err = CompanyObjects(db).Create(ctx, orm.KV{
		"name": "Test GmbH", "num_employees": 32, "num_chairs": 1, "ceo": s.max,
	})
	ormtest.AssertNoError(t, err)
	return s
}

func companyBaseQuery(db *conn.DB) *orm.ValuesQuerySet {
	return CompanyObjects(db).ValuesQuery("name", "num_employees", "num_chairs").OrderBy("name", "num_employees", "num_chairs")
}

func TestExpressionsBasic(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	suite.RunTestCase("BasicExpressionsTests/test_annotate_values_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		res, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"salaries": orm.F("ceo__salary"),
		}).ValuesQuery("num_employees", "salaries").Aggregate(ctx, map[string]orm.Expression{
			"result": orm.Sum(orm.F("salaries").Add(orm.F("num_employees")), orm.WithAggOutputField(orm.NewIntegerField(""))),
		})
		ormtest.AssertNoError(t, err)
		if res["result"] != int64(2395) {
			t.Fatalf("expected 2395, got %v", res["result"])
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_annotate_values_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		companies, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"foo": orm.NewRawSQL("?", []any{"value"}, orm.NewCharField("")),
		}).Filter(orm.KV{"foo": "value"}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, companies, []*Company{s.exampleInc, s.foobarLtd, s.gmbh})
	})

	suite.RunTestCase("BasicExpressionsTests/test_annotate_values_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cnt, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"foo": orm.NewRawSQL("?", []any{"value"}, orm.NewCharField("")),
		}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected 3, got %d", cnt)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_filtering_on_annotate_that_uses_q", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsBooleanExprInSelectClause() {
			t.Skip("backend does not support boolean expr in select clause")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cnt, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"num_employees_check": orm.NewExpressionWrapper(orm.Q(orm.KV{"num_employees__gt": 3}), orm.NewBooleanField("")),
		}).Filter(orm.KV{"num_employees_check": true}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2, got %d", cnt)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_filtering_on_q_that_is_boolean", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cnt, err := CompanyObjects(db).Filter(orm.NewExpressionWrapper(orm.Q(orm.KV{"num_employees__gt": 3}), orm.NewBooleanField(""))).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2, got %d", cnt)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_filtering_on_rawsql_that_is_boolean", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cnt, err := CompanyObjects(db).Filter(orm.NewRawSQL("num_employees > ?", []any{3}, orm.NewBooleanField(""))).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2, got %d", cnt)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_filter_inter_attribute", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		rows, err := companyBaseQuery(db).Filter(orm.KV{"num_employees__gt": orm.F("num_chairs")}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"num_chairs": int64(5), "name": "Example Inc.", "num_employees": int64(2300)},
			{"num_chairs": int64(1), "name": "Test GmbH", "num_employees": int64(32)},
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cq := companyBaseQuery(db)
		_, err := cq.Update(ctx, orm.KV{"num_chairs": orm.F("num_employees")})
		ormtest.AssertNoError(t, err)
		rows, err := cq.Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"num_chairs": int64(2300), "name": "Example Inc.", "num_employees": int64(2300)},
			{"num_chairs": int64(3), "name": "Foobar Ltd.", "num_employees": int64(3)},
			{"num_chairs": int64(32), "name": "Test GmbH", "num_employees": int64(32)},
		})
	})

	runSliceTests := func(t *testing.T, ctx context.Context, db *conn.DB, getObj func() (orm.Model, error), getName func(orm.Model) string) {
		t.Helper()
		tests := []struct {
			expr     *orm.SliceExpr
			expected string
		}{
			{orm.F("name").Slice(0, -1), "Example Inc."},
			{orm.F("name").Slice(0, 7), "Example"},
			{orm.F("name").Slice(0, 6).Slice(0, 5), "Examp"},
			{orm.F("name").Index(0), "E"},
			{orm.F("name").Index(13), ""},
			{orm.F("name").Slice(8, -1), "Inc."},
			{orm.F("name").Slice(0, 15), "Example Inc."},
			{orm.F("name").Slice(2, 7), "ample"},
			{orm.F("name").Slice(1, -1).Slice(0, 3), "xam"},
			{orm.F("name").Slice(2, 2), ""},
		}
		for _, tcItem := range tests {
			obj, err := getObj()
			ormtest.AssertNoError(t, err)
			obj.State().SetPendingExpr("name", tcItem.expr)
			err = orm.Save(ctx, db, obj, orm.WithUpdateFields("name"))
			ormtest.AssertNoError(t, err)
			err = orm.RefreshFromDB(ctx, db, obj)
			ormtest.AssertNoError(t, err)
			if got := getName(obj); got != tcItem.expected {
				t.Fatalf("expected %q, got %q", tcItem.expected, got)
			}
			_ = obj.SetFieldValue("name", "Example Inc.")
			err = orm.Save(ctx, db, obj, orm.WithUpdateFields("name"))
			ormtest.AssertNoError(t, err)
		}
	}

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_charfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		runSliceTests(t, ctx, db, func() (orm.Model, error) {
			return CompanyObjects(db).Get(ctx, orm.KV{"name": "Example Inc."})
		}, func(m orm.Model) string {
			return m.(*Company).Name
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		allComp, err := CompanyObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var objs []*Text
		for _, c := range allComp {
			tx := NewText()
			tx.Name = c.Name
			objs = append(objs, tx)
		}
		_, err = TextObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		runSliceTests(t, ctx, db, func() (orm.Model, error) {
			return TextObjects(db).Get(ctx, orm.KV{"name": "Example Inc."})
		}, func(m orm.Model) string {
			return m.(*Text).Name
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_with_annotate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		qs := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"first_three":        orm.F("name").Slice(0, 3),
			"after_three":        orm.F("name").Slice(3, -1),
			"random_four":        orm.F("name").Slice(2, 5),
			"first_letter_slice": orm.F("name").Slice(0, 1),
			"first_letter_index": orm.F("name").Index(0),
		})
		cases := []struct {
			ann  string
			want []any
		}{
			{"first_three", []any{"Exa", "Foo", "Tes"}},
			{"after_three", []any{"mple Inc.", "bar Ltd.", "t GmbH"}},
			{"random_four", []any{"amp", "oba", "st "}},
			{"first_letter_slice", []any{"E", "F", "T"}},
			{"first_letter_index", []any{"E", "F", "T"}},
		}
		for _, item := range cases {
			vals, err := qs.ValuesListFlat(ctx, item.ann)
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, vals, item.want, false)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expression_with_annotated_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		vals, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"new_name": orm.NewCase(
				[]*orm.When{orm.NewWhen(orm.KV{"based_in_eu": true}, orm.Concat(orm.NewValue("EU:"), orm.F("name")))},
				orm.F("name"),
				orm.NewCharField(""),
			),
			"first_two": orm.F("new_name").Slice(0, 3),
		}).ValuesListFlat(ctx, "first_two")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vals, []any{"Exa", "EU:", "Tes"}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_with_negative_index", func(t *testing.T, tc *ormtest.TestCase) {
		z := 0
		neg4 := -4
		checks := []*orm.SliceExpr{
			orm.F("name").SliceChecked(&z, &neg4, nil),
			orm.F("name").SliceChecked(&neg4, &z, nil),
			orm.F("name").SliceChecked(nil, &neg4, nil),
			orm.F("name").Index(-5),
		}
		for _, sExpr := range checks {
			if sExpr.Err == nil || !strings.Contains(sExpr.Err.Error(), "Negative indexing is not supported.") {
				t.Fatalf("expected negative indexing error, got %v", sExpr.Err)
			}
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_with_slice_stop_less_than_slice_start", func(t *testing.T, tc *ormtest.TestCase) {
		sExpr := orm.F("name").Slice(4, 2)
		if sExpr.Err == nil || !strings.Contains(sExpr.Err.Error(), "Slice stop must be greater than slice start.") {
			t.Fatalf("expected slice stop error, got %v", sExpr.Err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_with_invalid_type", func(t *testing.T, tc *ormtest.TestCase) {
		// Static typing in Go enforces int indices for Index()/Slice()/SliceChecked(); verify SliceChecked rejects step.
		step := 1
		sExpr := orm.F("name").SliceChecked(nil, nil, &step)
		if sExpr.Err == nil {
			t.Fatalf("expected slice error")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_expressions_with_step", func(t *testing.T, tc *ormtest.TestCase) {
		step := 4
		sExpr := orm.F("name").SliceChecked(nil, nil, &step)
		if sExpr.Err == nil || !strings.Contains(sExpr.Err.Error(), "Step argument is not supported.") {
			t.Fatalf("expected step error, got %v", sExpr.Err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_f_unsupported_field", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CompanyObjects(tc.DB()).Update(tc.Ctx(), orm.KV{"num_chairs": orm.F("num_chairs").Slice(0, 4)})
		if err == nil || !strings.Contains(err.Error(), "This field does not support slicing.") {
			t.Fatalf("expected unsupported slicing error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_slicing_of_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{"name__startswith": orm.OuterRef("ceo__firstname").Index(0)}).RawQuery()
		outer, err := CompanyObjects(db).Filter(orm.NewExists(inner)).ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, outer, []any{"Foobar Ltd."})
	})

	suite.RunTestCase("BasicExpressionsTests/test_arithmetic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cq := companyBaseQuery(db)
		_, err := cq.Update(ctx, orm.KV{"num_chairs": orm.F("num_employees").Add(2)})
		ormtest.AssertNoError(t, err)
		rows, err := cq.Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"num_chairs": int64(2302), "name": "Example Inc.", "num_employees": int64(2300)},
			{"num_chairs": int64(5), "name": "Foobar Ltd.", "num_employees": int64(3)},
			{"num_chairs": int64(34), "name": "Test GmbH", "num_employees": int64(32)},
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_order_of_operations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cq := companyBaseQuery(db)
		_, err := cq.Update(ctx, orm.KV{"num_chairs": orm.F("num_employees").Add(orm.NewValue(2).Mul(orm.F("num_employees")))})
		ormtest.AssertNoError(t, err)
		rows, err := cq.Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"num_chairs": int64(6900), "name": "Example Inc.", "num_employees": int64(2300)},
			{"num_chairs": int64(9), "name": "Foobar Ltd.", "num_employees": int64(3)},
			{"num_chairs": int64(96), "name": "Test GmbH", "num_employees": int64(32)},
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_parenthesis_priority", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		cq := companyBaseQuery(db)
		_, err := cq.Update(ctx, orm.KV{"num_chairs": orm.F("num_employees").Add(2).Mul(orm.F("num_employees"))})
		ormtest.AssertNoError(t, err)
		rows, err := cq.Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"num_chairs": int64(5294600), "name": "Example Inc.", "num_employees": int64(2300)},
			{"num_chairs": int64(15), "name": "Foobar Ltd.", "num_employees": int64(3)},
			{"num_chairs": int64(1088), "name": "Test GmbH", "num_employees": int64(32)},
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_update_with_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		n, err := CompanyObjects(db).Update(ctx, orm.KV{"point_of_contact": orm.F("ceo")})
		ormtest.AssertNoError(t, err)
		if n != 3 {
			t.Fatalf("expected 3 updated, got %d", n)
		}
		all, err := CompanyObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		got := make(map[string]bool)
		for _, c := range all {
			poc, err := c.PointOfContact(ctx, db)
			ormtest.AssertNoError(t, err)
			got[poc.Firstname+" "+poc.Lastname] = true
		}
		for _, want := range []string{"Joe Smith", "Frank Meyer", "Max Mustermann"} {
			if !got[want] {
				t.Fatalf("missing %q in %+v", want, got)
			}
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_update_with_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"integer": 1, "float": 1.0})
		ormtest.AssertNoError(t, err)
		_, err = NumberObjects(db).Create(ctx, orm.KV{"integer": 2})
		ormtest.AssertNoError(t, err)
		_, err = NumberObjects(db).Filter(orm.KV{"float__isnull": false}).Update(ctx, orm.KV{"float": orm.NewValue(nil)})
		ormtest.AssertNoError(t, err)
		all, err := NumberObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, num := range all {
			if num.Float.Valid {
				t.Fatalf("expected null float, got %v", num.Float.V)
			}
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_update_jsonfield_case_when_key_is_null", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsJSONField() {
			t.Skip("backend does not support JSONField")
		}
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := JSONFieldModelObjects(db).Create(ctx, orm.KV{"data": map[string]any{"key": nil}})
		ormtest.AssertNoError(t, err)
		updated, err := JSONFieldModelObjects(db).Update(ctx, orm.KV{
			"data": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"data__key": orm.NewValue(nil, orm.NewJSONField(""))}, orm.NewValue(map[string]any{"key": "something"}, orm.NewJSONField(""))),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		if updated != 1 {
			t.Fatalf("expected 1 updated, got %d", updated)
		}
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, obj))
		m, ok := obj.Data.V.(map[string]any)
		if !ok || m["key"] != "something" {
			t.Fatalf("expected map{key: something}, got %#v", obj.Data.V)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_filter_with_join", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		_, err := CompanyObjects(db).Update(ctx, orm.KV{"point_of_contact": orm.F("ceo")})
		ormtest.AssertNoError(t, err)
		c, err := CompanyObjects(db).OrderBy("id").First(ctx)
		ormtest.AssertNoError(t, err)
		guido, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Guido", "lastname": "van Rossum"})
		ormtest.AssertNoError(t, err)
		c.PointOfContactID = types.Some(guido.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, c))

		matched, err := CompanyObjects(db).Filter(orm.KV{"ceo__firstname": orm.F("point_of_contact__firstname")}).ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, matched, []any{"Foobar Ltd.", "Test GmbH"}, false)

		_, err = CompanyObjects(db).Exclude(orm.KV{"ceo__firstname": orm.F("point_of_contact__firstname")}).Update(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		cGot, err := CompanyObjects(db).Exclude(orm.KV{"ceo__firstname": orm.F("point_of_contact__firstname")}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if cGot.Name != "foo" {
			t.Fatalf("expected foo, got %s", cGot.Name)
		}

		_, err = CompanyObjects(db).Exclude(orm.KV{"ceo__firstname": orm.F("point_of_contact__firstname")}).Update(ctx, orm.KV{"name": orm.F("point_of_contact__lastname")})
		if err == nil || !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("expected joined field references error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_object_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		s.gmbh.State().SetPendingExpr("num_employees", orm.F("num_employees").Add(4))
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.gmbh))
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, s.gmbh))
		if s.gmbh.NumEmployees != 36 {
			t.Fatalf("expected 36, got %d", s.gmbh.NumEmployees)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_new_object_save", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		co := NewCompany()
		co.NumEmployees = 32
		co.NumChairs = 1
		co.CeoID = s.max.ID
		co.State().SetPendingExpr("name", orm.Lower(orm.NewValue("UPPER")))
		ormtest.AssertNoError(t, orm.Save(ctx, db, co))
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, co))
		if co.Name != "upper" {
			t.Fatalf("expected 'upper', got %q", co.Name)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_new_object_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		co, err := CompanyObjects(db).Create(ctx, orm.KV{
			"name": orm.Lower(orm.NewValue("UPPER")), "num_employees": 32, "num_chairs": 1, "ceo": s.max,
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, co))
		if co.Name != "upper" {
			t.Fatalf("expected 'upper', got %q", co.Name)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_object_create_with_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		emp, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Just", "lastname": "Doit", "salary": int64(30)})
		ormtest.AssertNoError(t, err)
		_, err = CompanyObjects(db).Create(ctx, orm.KV{
			"name": "Company", "num_employees": orm.Max(orm.NewValue(1)), "num_chairs": 1, "ceo": emp,
		})
		if err == nil || !strings.Contains(err.Error(), "Aggregate functions are not allowed") {
			t.Fatalf("expected aggregate insert error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_object_update_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		testGmbh, err := CompanyObjects(db).Get(ctx, orm.KV{"pk": s.gmbh.ID})
		ormtest.AssertNoError(t, err)
		if err := testGmbh.SetFieldValue("point_of_contact", orm.F("ceo")); err == nil {
			t.Fatalf("expected error assigning F() to FK via SetFieldValue")
		}
		testGmbh.PointOfContactID = types.Some(s.gmbh.CeoID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, testGmbh))
		testGmbh.State().SetPendingExpr("name", orm.F("ceo__lastname"))
		err = orm.Save(ctx, db, testGmbh)
		if err == nil || !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("expected joined field reference error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_update_inherited_field_value", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := RemoteEmployeeObjects(tc.DB()).Update(tc.Ctx(), orm.KV{"adjusted_salary": orm.F("salary").Mul(5)})
		if err == nil || !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("expected joined field reference error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_object_update_unsaved_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		acme := NewCompany()
		acme.Name = "The Acme Widget Co."
		acme.NumChairs = 5
		acme.CeoID = s.max.ID
		acme.State().SetPendingExpr("num_employees", orm.F("num_employees").Add(16))
		err := orm.Save(ctx, db, acme)
		if err == nil || !strings.Contains(err.Error(), "F() expressions can only be used to update, not to insert.") {
			t.Fatalf("expected insert F() error, got %v", err)
		}

		acme.NumEmployees = 12
		acme.State().SetPendingExpr("num_employees", nil)
		acme.State().SetPendingExpr("name", orm.Lower(orm.F("name")))
		err = orm.Save(ctx, db, acme)
		if err == nil || !strings.Contains(err.Error(), "F() expressions can only be used to update, not to insert.") {
			t.Fatalf("expected insert F() error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_ticket_11722_iexact_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "John", "lastname": "Doe"})
		ormtest.AssertNoError(t, err)
		testEmp, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Test", "lastname": "test"})
		ormtest.AssertNoError(t, err)
		got, err := EmployeeObjects(db).Filter(orm.KV{"firstname__iexact": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Employee{testEmp})
	})

	suite.RunTestCase("BasicExpressionsTests/test_ticket_16731_startswith_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "John", "lastname": "Doe"})
		ormtest.AssertNoError(t, err)
		e2, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Jack", "lastname": "Jackson"})
		ormtest.AssertNoError(t, err)
		e3, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Jack", "lastname": "jackson"})
		ormtest.AssertNoError(t, err)

		got1, err := EmployeeObjects(db).Filter(orm.KV{"lastname__startswith": orm.F("firstname")}).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if db.Backend().Features().HasCaseInsensitiveLike() {
			ormtest.AssertModelsEqual(t, got1, []*Employee{e2, e3})
		} else {
			ormtest.AssertModelsEqual(t, got1, []*Employee{e2})
		}

		got2, err := EmployeeObjects(db).Filter(orm.KV{"lastname__istartswith": orm.F("firstname")}).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []*Employee{e2, e3})
	})

	suite.RunTestCase("BasicExpressionsTests/test_ticket_18375_join_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Filter(orm.KV{"company_ceo_set__num_chairs": orm.F("company_ceo_set__num_employees")})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if c := strings.Count(sqlStr, "JOIN"); c != 1 {
			t.Fatalf("expected 1 JOIN, got %d in %s", c, sqlStr)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_ticket_18375_kwarg_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Filter(orm.KV{
			"company_ceo_set__num_chairs":      orm.F("company_ceo_set__num_employees"),
			"company_ceo_set__num_chairs__gte": 1,
		})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if c := strings.Count(sqlStr, "JOIN"); c != 1 {
			t.Fatalf("expected 1 JOIN, got %d in %s", c, sqlStr)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_ticket_18375_kwarg_ordering_2", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Filter(orm.KV{
			"company_ceo_set__num_employees": orm.F("pk"),
			"pk":                             orm.F("company_ceo_set__num_employees"),
		})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if c := strings.Count(sqlStr, "JOIN"); c != 1 {
			t.Fatalf("expected 1 JOIN, got %d in %s", c, sqlStr)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_ticket_18375_chained_filters", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Filter(orm.KV{"company_ceo_set__num_employees": orm.F("pk")}).
			Filter(orm.KV{"company_ceo_set__num_employees": orm.F("company_ceo_set__num_employees")})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if c := strings.Count(sqlStr, "JOIN"); c != 2 {
			t.Fatalf("expected 2 JOINs, got %d in %s", c, sqlStr)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_order_by_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		mary, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Mary", "lastname": "Mustermann", "salary": int64(20)})
		ormtest.AssertNoError(t, err)
		sub := CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).RawQuery()
		rows, err := EmployeeObjects(db).Filter(orm.KV{"lastname": "Mustermann"}).
			OrderBy(orm.NewOrderBy(orm.NewExists(sub), true)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []*Employee{s.max, mary})
	})

	suite.RunTestCase("BasicExpressionsTests/test_order_by_multiline_sql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		ob1 := orm.NewOrderBy(orm.NewRawSQL(`
			CASE WHEN num_employees > 1000
				 THEN num_chairs
				 ELSE 0 END
		`, nil), true)
		ob2 := orm.NewOrderBy(orm.NewRawSQL(`
			CASE WHEN num_chairs > 1
				 THEN 1
				 ELSE 0 END
		`, nil), false)
		for _, qs := range []*orm.QuerySet[*Company]{CompanyObjects(db).All(), CompanyObjects(db).Distinct()} {
			rows, err := qs.OrderBy(ob1, ob2).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, rows, []*Company{s.exampleInc, s.gmbh, s.foobarLtd})
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")})
		_, err := inner.Exists(ctx)
		if err == nil || !strings.Contains(err.Error(), "This queryset contains a reference to an outer query and may only be used in a subquery.") {
			t.Fatalf("expected outerref error, got %v", err)
		}
		exists, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"is_point_of_contact": orm.NewExists(inner.RawQuery()),
		}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatalf("expected true")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_exist_single_field_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CompanyObjects(tc.DB()).ValuesQuery("pk")
		outF, err := orm.NewExists(qs.RawQuery()).GetOutputField()
		ormtest.AssertNoError(t, err)
		if outF == nil || outF.InternalType() != "BooleanField" {
			t.Fatalf("expected BooleanField, got %v", outF)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		_, err := CompanyObjects(db).Filter(orm.KV{"name": "Example Inc."}).Update(ctx, orm.KV{
			"point_of_contact": s.joe, "ceo": s.max,
		})
		ormtest.AssertNoError(t, err)
		_, err = EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Bob", "lastname": "Brown", "salary": int64(40)})
		ormtest.AssertNoError(t, err)

		exPOC := orm.NewExists(CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery())
		exSmall := orm.NewExists(CompanyObjects(db).Filter(orm.KV{"num_employees__lt": 200, "ceo": orm.OuterRef("pk")}).RawQuery())
		subLargest := orm.NewSubquery(
			CompanyObjects(db).OrderBy("-num_employees").
				Filter(orm.Q(orm.KV{"ceo": orm.OuterRef("pk")}).Or(orm.Q(orm.KV{"point_of_contact": orm.OuterRef("pk")}))).
				ValuesQuery("name").Slice(0, 1).RawQuery(),
			orm.NewCharField(""),
		)
		qs := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"is_point_of_contact":     exPOC,
			"is_not_point_of_contact": exPOC.Negate(),
			"is_ceo_of_small_company": exSmall,
			"is_ceo_small_2":          exSmall.Negate().Negate(),
			"largest_company":         subLargest,
		}).ValuesQuery(
			"firstname", "is_point_of_contact", "is_not_point_of_contact",
			"is_ceo_of_small_company", "is_ceo_small_2", "largest_company",
		).OrderBy("firstname")
		rows, err := qs.Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"firstname": "Bob", "is_point_of_contact": false, "is_not_point_of_contact": true, "is_ceo_of_small_company": false, "is_ceo_small_2": false, "largest_company": nil},
			{"firstname": "Frank", "is_point_of_contact": false, "is_not_point_of_contact": true, "is_ceo_of_small_company": true, "is_ceo_small_2": true, "largest_company": "Foobar Ltd."},
			{"firstname": "Joe", "is_point_of_contact": true, "is_not_point_of_contact": false, "is_ceo_of_small_company": false, "is_ceo_small_2": false, "largest_company": "Example Inc."},
			{"firstname": "Max", "is_point_of_contact": false, "is_not_point_of_contact": true, "is_ceo_of_small_company": true, "is_ceo_small_2": true, "largest_company": "Example Inc."},
		})

		got1, err := qs.Filter(orm.KV{"is_point_of_contact": true}).ValuesQuery("pk").Maps(ctx)
		ormtest.AssertNoError(t, err)
		got2, err := EmployeeObjects(db).Exclude(orm.KV{"company_point_of_contact_set": nil}).ValuesQuery("pk").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, got2, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_eq", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"is_ceo":              orm.NewExists(CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).RawQuery()),
			"is_point_of_contact": orm.NewExists(CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery()),
			"small_company":       orm.NewExists(CompanyObjects(db).Filter(orm.KV{"num_employees__lt": 200}).RawQuery()),
		}).Filter(orm.KV{"is_ceo": true, "is_point_of_contact": false, "small_company": true})
		anns := qs.RawQuery().Annotations
		if anns["is_ceo"].(*orm.Exists).Equal(anns["is_point_of_contact"]) {
			t.Fatalf("expected is_ceo != is_point_of_contact")
		}
		if anns["is_ceo"].(*orm.Exists).Equal(anns["small_company"]) {
			t.Fatalf("expected is_ceo != small_company")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_sql", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		employees := EmployeeObjects(db).All()
		sub := orm.NewSubquery(employees.RawQuery())
		res, err := sub.ResolveExpression(orm.NewQuery(EmployeeMeta), true, nil, false, false)
		ormtest.AssertNoError(t, err)
		resSub := res.(*orm.Subquery)
		if !resSub.Query.Subquery || employees.RawQuery().Subquery {
			t.Fatalf("expected subquery flag true on resolved subquery, false on original")
		}
		sqlStr, _, err := resSub.AsSQL(orm.NewSQLCompiler(resSub.Query, db.Backend()), db.Backend())
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "(SELECT ") {
			t.Fatalf("expected '(SELECT ' in %s", sqlStr)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		small := CompanyObjects(db).Filter(orm.KV{"num_employees__lt": 200}).ValuesQuery("pk")
		got1, err := CompanyObjects(db).Filter(orm.KV{"pk__in": orm.NewSubquery(small.RawQuery())}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got1, []*Company{s.foobarLtd, s.gmbh}, false)

		got2, err := CompanyObjects(db).Filter(orm.KV{"pk": orm.NewSubquery(small.Filter(orm.KV{"num_employees": 3}).RawQuery())}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []*Company{s.foobarLtd}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_uuid_pk_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		u, err := UUIDPKObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = UUIDObjects(db).Create(ctx, orm.KV{"uuid_fk": u})
		ormtest.AssertNoError(t, err)
		got, err := UUIDPKObjects(db).Filter(orm.KV{"id__in": orm.NewSubquery(UUIDObjects(db).ValuesQuery("uuid_fk__id").RawQuery())}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*UUIDPK{u}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_nested_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery()
		outer := EmployeeObjects(db).Annotate(map[string]orm.Expression{"is_point_of_contact": orm.NewExists(inner)})
		contrived := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"is_point_of_contact": orm.NewSubquery(
				outer.Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("is_point_of_contact").RawQuery(),
				orm.NewBooleanField(""),
			),
		})
		rows1, err := contrived.ValuesList(ctx)
		ormtest.AssertNoError(t, err)
		rows2, err := outer.ValuesList(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows1, rows2, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_nested_subquery_join_outer_ref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		inner := EmployeeObjects(db).Filter(orm.KV{"pk": orm.OuterRef("ceo__pk")}).ValuesQuery("pk").RawQuery()
		vals, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"ceo_company": orm.NewSubquery(
				CompanyObjects(db).Filter(orm.KV{"ceo__in": inner, "ceo__pk": orm.OuterRef("pk")}).ValuesQuery("pk").RawQuery(),
			),
		}).OrderBy("pk").ValuesListFlat(ctx, "ceo_company")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vals, []any{s.exampleInc.ID, s.foobarLtd.ID, s.gmbh.ID})
	})

	suite.RunTestCase("BasicExpressionsTests/test_nested_subquery_outer_ref_2", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		first, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(9, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		second, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(17, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		third, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(21, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		_, err = SimulationRunObjects(db).BulkCreate(ctx, []*SimulationRun{
			{StartID: types.Some(first.ID), EndID: types.Some(second.ID), Midpoint: types.NewTime(12, 0, 0, 0)},
			{StartID: types.Some(first.ID), EndID: types.Some(third.ID), Midpoint: types.NewTime(15, 0, 0, 0)},
			{StartID: types.Some(second.ID), EndID: types.Some(first.ID), Midpoint: types.NewTime(0, 0, 0, 0)},
		})
		ormtest.AssertNoError(t, err)

		inner := TimeObjects(db).Filter(orm.KV{"time": orm.OuterRef(orm.OuterRef("time")), "pk": orm.OuterRef("start")}).ValuesQuery("time").RawQuery()
		middle := SimulationRunObjects(db).Annotate(map[string]orm.Expression{"other": orm.NewSubquery(inner)}).ValuesQuery("other").Slice(0, 1).RawQuery()
		outer, err := TimeObjects(db).Annotate(map[string]orm.Expression{"other": orm.NewSubquery(middle, orm.NewTimeField(""))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, outer, []*Time{first, second, third}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_nested_subquery_outer_ref_with_autofield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		first, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(9, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		second, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(17, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		_, err = SimulationRunObjects(db).Create(ctx, orm.KV{"start": first, "end": second, "midpoint": types.NewTime(12, 0, 0, 0)})
		ormtest.AssertNoError(t, err)

		inner := SimulationRunObjects(db).Filter(orm.KV{"start": orm.OuterRef(orm.OuterRef("pk"))}).ValuesQuery("start").RawQuery()
		middle := TimeObjects(db).Annotate(map[string]orm.Expression{"other": orm.NewSubquery(inner)}).ValuesQuery("other").Slice(0, 1).RawQuery()
		outer, err := TimeObjects(db).Annotate(map[string]orm.Expression{"other": orm.NewSubquery(middle, orm.NewIntegerField(""))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, outer, []*Time{first, second}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_annotations_within_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		_, err := CompanyObjects(db).Filter(orm.KV{"num_employees__lt": 50}).Update(ctx, orm.KV{"ceo": s.frank})
		ormtest.AssertNoError(t, err)
		inner := CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).
			ValuesQuery("ceo").Annotate(map[string]orm.Expression{"total_employees": orm.Sum("num_employees")}).
			ValuesQuery("total_employees").RawQuery()
		rows, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"total_employees": orm.NewSubquery(inner),
		}).Filter(orm.KV{"salary__lte": orm.NewSubquery(inner)}).
			OrderBy("-total_employees").Values(ctx, "salary", "total_employees")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"salary": int64(10), "total_employees": int64(2300)},
			{"salary": int64(20), "total_employees": int64(35)},
		})
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_references_joined_table_twice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{
			"num_chairs__gte":    orm.OuterRef("ceo__salary"),
			"num_employees__gte": orm.OuterRef("point_of_contact__salary"),
		}).ValuesQuery("pk").RawQuery()
		exists, err := CompanyObjects(db).Filter(orm.KV{"pk__in": orm.NewSubquery(inner)}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected false")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_filter_by_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).Create(ctx, orm.KV{"integer": 1000, "float": 1.2})
		ormtest.AssertNoError(t, err)
		_, err = EmployeeObjects(db).Create(ctx, orm.KV{"salary": int64(1000)})
		ormtest.AssertNoError(t, err)
		sub := EmployeeObjects(db).Filter(orm.KV{"salary": orm.OuterRef("integer")}).
			Annotate(map[string]orm.Expression{"cnt": orm.Count("salary")}).
			Filter(orm.KV{"cnt__gt": 0}).ValuesQuery("cnt").Slice(0, 1).RawQuery()
		got, err := NumberObjects(db).Annotate(map[string]orm.Expression{"min_valuable_count": orm.NewSubquery(sub)}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !got.Float.Valid || got.Float.V != 1.2 {
			t.Fatalf("expected 1.2, got %+v", got.Float)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_filter_by_lazy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		mgr, err := ManagerObjects(db).Create(ctx, orm.KV{"name": "Manager"})
		ormtest.AssertNoError(t, err)
		s.max.ManagerID = types.Some(mgr.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.max))

		got, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"ceo_manager": orm.NewSubquery(
				EmployeeObjects(db).Filter(orm.KV{"lastname": orm.OuterRef("ceo__lastname")}).ValuesQuery("manager").RawQuery(),
			),
		}).Filter(orm.KV{"ceo_manager": mgr}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.ID != s.gmbh.ID {
			t.Fatalf("expected gmbh (%d), got %d", s.gmbh.ID, got.ID)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_aggregate_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		sub := EmployeeObjects(db).Filter(orm.KV{"id": orm.OuterRef("ceo_id")}).ValuesQuery("salary").RawQuery()
		qs := CompanyObjects(db).Annotate(map[string]orm.Expression{"ceo_salary": orm.NewSubquery(sub)})
		var agg map[string]any
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			var err error
			agg, err = qs.Aggregate(ctx, map[string]orm.Expression{
				"ceo_salary_gt_20": orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"ceo_salary__gt": 20}))),
			})
			return err
		})
		if agg["ceo_salary_gt_20"] != int64(1) {
			t.Fatalf("expected 1, got %v", agg["ceo_salary_gt_20"])
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_object_create_with_f_expression_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		_, err := CompanyObjects(db).Create(ctx, orm.KV{
			"name": "Big company", "num_employees": 100000, "num_chairs": 1, "ceo": s.max,
		})
		ormtest.AssertNoError(t, err)
		sub := CompanyObjects(db).OrderBy("-num_employees").
			Annotate(map[string]orm.Expression{"max_num_employees": orm.Max("num_employees")}).
			Annotate(map[string]orm.Expression{"new_num_employees": orm.F("max_num_employees").Add(1)}).
			ValuesQuery("new_num_employees").Slice(0, 1).RawQuery()
		biggest, err := CompanyObjects(db).Create(ctx, orm.KV{
			"name": "Biggest company", "num_chairs": 1, "ceo": s.max, "num_employees": orm.NewSubquery(sub),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, biggest))
		if biggest.NumEmployees != 100001 {
			t.Fatalf("expected 100001, got %d", biggest.NumEmployees)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_aggregate_rawsql_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsOverClause() {
			t.Skip("backend does not support OVER clause")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		var agg map[string]any
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			var err error
			agg, err = CompanyObjects(db).Annotate(map[string]orm.Expression{
				"salary": orm.NewRawSQL("SUM(num_chairs) OVER (ORDER BY num_employees)", nil),
			}).Aggregate(ctx, map[string]orm.Expression{"count": orm.Count("pk")})
			return err
		})
		if agg["count"] != int64(3) {
			t.Fatalf("expected 3, got %v", agg["count"])
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_explicit_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		funcA := &orm.Func{BaseExpression: orm.BaseExpression{OutputField: orm.NewCharField("")}, Function: "FUNCA"}
		funcB := &orm.Func{Function: "FUNCB", Expressions: []orm.Expression{funcA}}
		outF, err := funcB.GetOutputField()
		ormtest.AssertNoError(t, err)
		if outF == nil || outF.InternalType() != "CharField" {
			t.Fatalf("expected CharField, got %v", outF)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_outerref_mixed_case_table_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		inner := ResultObjects(db).Filter(orm.KV{"result_time__gte": orm.OuterRef("experiment__assigned")}).ValuesQuery("pk").RawQuery()
		exists, err := ResultObjects(db).Filter(orm.KV{"pk__in": orm.NewSubquery(inner)}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected false")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_outerref_with_operator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{"num_employees": orm.OuterRef("ceo__salary").Add(2)}).ValuesQuery("pk").RawQuery()
		got, err := CompanyObjects(db).Filter(orm.KV{"pk__in": orm.NewSubquery(inner)}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.Name != "Test GmbH" {
			t.Fatalf("expected Test GmbH, got %s", got.Name)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_nested_outerref_with_function", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		s.gmbh.PointOfContactID = types.Some(s.frank.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.gmbh))

		inner := EmployeeObjects(db).Filter(orm.KV{
			"lastname__startswith": orm.Left(orm.OuterRef(orm.OuterRef("lastname")), 1),
		}).RawQuery()
		got, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"ceo_company": orm.NewSubquery(
				CompanyObjects(db).Filter(orm.KV{"point_of_contact__in": inner, "ceo__pk": orm.OuterRef("pk")}).ValuesQuery("name").RawQuery(),
			),
		}).Filter(orm.KV{"ceo_company__isnull": false}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := got.State().GetAnnotation("ceo_company"); v != "Test GmbH" {
			t.Fatalf("expected Test GmbH, got %v", v)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_annotation_with_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		sub := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"salary_raise": orm.OuterRef("num_employees").Add(orm.F("num_employees")),
		}).OrderBy("-salary_raise").ValuesQuery("salary_raise").Slice(0, 1).RawQuery()
		got, err := CompanyObjects(db).Annotate(map[string]orm.Expression{
			"max_ceo_salary_raise": orm.NewSubquery(sub, orm.NewIntegerField("")),
		}).Get(ctx, orm.KV{"pk": s.gmbh.ID})
		ormtest.AssertNoError(t, err)
		if v, _ := got.State().GetAnnotation("max_ceo_salary_raise"); v != int64(2332) {
			t.Fatalf("expected 2332, got %v", v)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_annotation_with_nested_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		s.gmbh.PointOfContactID = types.Some(s.frank.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.gmbh))

		inner := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"outer_lastname": orm.OuterRef(orm.OuterRef("lastname")),
		}).Filter(orm.KV{"lastname__startswith": orm.Left("outer_lastname", 1)}).RawQuery()
		got, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"ceo_company": orm.NewSubquery(
				CompanyObjects(db).Filter(orm.KV{"point_of_contact__in": inner, "ceo__pk": orm.OuterRef("pk")}).ValuesQuery("name").RawQuery(),
			),
		}).Filter(orm.KV{"ceo_company__isnull": false}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := got.State().GetAnnotation("ceo_company"); v != "Test GmbH" {
			t.Fatalf("expected Test GmbH, got %v", v)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_annotation_with_deeply_nested_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		bob, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Bob", "based_in_eu": true})
		ormtest.AssertNoError(t, err)
		mgr, err := ManagerObjects(db).Create(ctx, orm.KV{"name": "Rock", "secretary": bob})
		ormtest.AssertNoError(t, err)
		s.max.ManagerID = types.Some(mgr.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.max))

		innermost := CompanyObjects(db).Filter(orm.KV{"based_in_eu": orm.OuterRef("secretary_based_in_eu")}).RawQuery()
		mid := EmployeeObjects(db).Filter(orm.KV{"pk": orm.OuterRef("secretary__pk")}).
			Annotate(map[string]orm.Expression{"secretary_based_in_eu": orm.OuterRef(orm.OuterRef("based_in_eu"))}).
			Filter(orm.NewExists(innermost)).RawQuery()
		outerSub := ManagerObjects(db).Filter(orm.NewExists(mid), orm.KV{"secretary__pk": orm.OuterRef("pk")}).RawQuery()
		got, err := EmployeeObjects(db).Filter(orm.NewExists(outerSub)).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.ID != bob.ID {
			t.Fatalf("expected bob (%d), got %d", bob.ID, got.ID)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_pickle_expression", func(t *testing.T, tc *ormtest.TestCase) {
		v := orm.NewValue(1)
		cp := v.Clone().(*orm.Value)
		if !v.Equal(cp) {
			t.Fatalf("expected cloned Value to equal original")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_incorrect_field_in_F_expression", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Filter(orm.KV{"firstname": orm.F("nope")}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "Cannot resolve keyword") {
			t.Fatalf("expected Cannot resolve keyword error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_incorrect_joined_field_in_F_expression", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CompanyObjects(tc.DB()).Filter(orm.KV{"ceo__pk": orm.F("point_of_contact__nope")}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "Cannot resolve keyword") {
			t.Fatalf("expected Cannot resolve keyword error, got %v", err)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_exists_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).ValuesQuery("pk").RawQuery()
		qs1, err := EmployeeObjects(db).Filter(orm.NewExists(inner)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		qs2, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{"found": orm.NewExists(inner)}).Filter(orm.KV{"found": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs1, qs2, false)
		ex, err := EmployeeObjects(db).Exclude(orm.NewExists(inner)).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ex {
			t.Fatalf("expected false")
		}
		qs3, err := EmployeeObjects(db).Exclude(orm.NotExpr(orm.NewExists(inner))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs2, qs3, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).ValuesQuery("based_in_eu").RawQuery()
		got, err := EmployeeObjects(db).Filter(orm.NewSubquery(inner)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Employee{s.frank})
	})

	suite.RunTestCase("BasicExpressionsTests/test_subquery_group_by_outerref_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedBasicExprData(t, ctx, db)
		inner := CompanyObjects(db).Annotate(map[string]orm.Expression{"employee": orm.OuterRef("pk")}).
			ValuesQuery("employee").
			Annotate(map[string]orm.Expression{"min_num_chairs": orm.Min("num_chairs")}).
			ValuesQuery("ceo").RawQuery()
		exists, err := EmployeeObjects(db).Filter(orm.KV{"pk__in": orm.NewSubquery(inner)}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatalf("expected true")
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_case_in_filter_if_boolean_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		isCEO := CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).RawQuery()
		isPOC := CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery()
		got, err := EmployeeObjects(db).Filter(orm.NewCase([]*orm.When{
			orm.NewWhen(orm.NewExists(isCEO), true),
			orm.NewWhen(orm.NewExists(isPOC), true),
		}, false, orm.NewBooleanField(""))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Employee{s.joe, s.frank, s.max}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_boolean_expression_combined", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		isCEO := orm.NewExists(CompanyObjects(db).Filter(orm.KV{"ceo": orm.OuterRef("pk")}).RawQuery())
		isPOC := orm.NewExists(CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery())
		s.gmbh.PointOfContactID = types.Some(s.max.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.gmbh))

		r1, err := EmployeeObjects(db).Filter(orm.Or(isCEO, isPOC)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, []*Employee{s.joe, s.frank, s.max}, false)

		r2, err := EmployeeObjects(db).Filter(orm.Q(isCEO).And(isPOC)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, []*Employee{s.max}, false)

		r3, err := EmployeeObjects(db).Filter(orm.Q(isCEO).And(orm.Q(orm.KV{"salary__gte": 30}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r3, []*Employee{s.max}, false)

		r4, err := EmployeeObjects(db).Filter(orm.Q(isPOC).Or(orm.Q(orm.KV{"salary__lt": 15}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r4, []*Employee{s.joe, s.max}, false)

		r5, err := EmployeeObjects(db).Filter(orm.Q(orm.KV{"salary__gte": 30}).And(isCEO)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r5, []*Employee{s.max}, false)

		r6, err := EmployeeObjects(db).Filter(orm.Q(orm.KV{"salary__lt": 15}).Or(isPOC)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r6, []*Employee{s.joe, s.max}, false)
	})

	suite.RunTestCase("BasicExpressionsTests/test_boolean_expression_combined_with_empty_Q", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		isPOC := orm.NewExists(CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery())
		s.gmbh.PointOfContactID = types.Some(s.max.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.gmbh))
		tests := []*orm.QNode{
			orm.Q(isPOC).And(orm.Q()),
			orm.Q().And(isPOC),
			orm.Q(isPOC).Or(orm.Q()),
			orm.Q().Or(isPOC),
		}
		for _, cond := range tests {
			got, err := EmployeeObjects(db).Filter(cond).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, got, []*Employee{s.max}, false)
		}
	})

	suite.RunTestCase("BasicExpressionsTests/test_boolean_expression_in_Q", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := seedBasicExprData(t, ctx, db)
		isPOC := orm.NewExists(CompanyObjects(db).Filter(orm.KV{"point_of_contact": orm.OuterRef("pk")}).RawQuery())
		s.gmbh.PointOfContactID = types.Some(s.max.ID)
		ormtest.AssertNoError(t, orm.Save(ctx, db, s.gmbh))
		got, err := EmployeeObjects(db).Filter(orm.Q(isPOC)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Employee{s.max}, false)
	})

	// IterableLookupInnerExpressionsTests
	seedIterableCompanies := func(ctx context.Context, db *conn.DB) (*Company, *Company, *Company, *Company, *Company) {
		ceo, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Just", "lastname": "Doit", "salary": int64(30)})
		ormtest.AssertNoError(t, err)
		c5020, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "5020 Ltd", "num_employees": 50, "num_chairs": 20, "ceo": ceo})
		ormtest.AssertNoError(t, err)
		c5040, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "5040 Ltd", "num_employees": 50, "num_chairs": 40, "ceo": ceo})
		ormtest.AssertNoError(t, err)
		c5050, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "5050 Ltd", "num_employees": 50, "num_chairs": 50, "ceo": ceo})
		ormtest.AssertNoError(t, err)
		c5060, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "5060 Ltd", "num_employees": 50, "num_chairs": 60, "ceo": ceo})
		ormtest.AssertNoError(t, err)
		c99300, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "99300 Ltd", "num_employees": 99, "num_chairs": 300, "ceo": ceo})
		ormtest.AssertNoError(t, err)
		return c5020, c5040, c5050, c5060, c99300
	}

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_in_lookup_allows_F_expressions_and_expressions_for_integers", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, c5040, c5050, c5060, _ := seedIterableCompanies(ctx, db)
		g1, err := CompanyObjects(db).Filter(orm.KV{"num_employees__in": []any{orm.F("num_chairs").Sub(10)}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g1, []*Company{c5060})

		g2, err := CompanyObjects(db).Filter(orm.KV{"num_employees__in": []any{orm.F("num_chairs").Sub(10), orm.F("num_chairs").Add(10)}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g2, []*Company{c5040, c5060}, false)

		g3, err := CompanyObjects(db).Filter(orm.KV{"num_employees__in": []any{orm.F("num_chairs").Sub(10), orm.F("num_chairs"), orm.F("num_chairs").Add(10)}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g3, []*Company{c5040, c5050, c5060}, false)
	})

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_expressions_range_lookups_join_choice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		midpoint := types.NewTime(13, 0, 0, 0)
		t1, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(12, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		t2, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(14, 0, 0, 0)})
		ormtest.AssertNoError(t, err)
		s1, err := SimulationRunObjects(db).Create(ctx, orm.KV{"start": t1, "end": t2, "midpoint": midpoint})
		ormtest.AssertNoError(t, err)
		_, err = SimulationRunObjects(db).Create(ctx, orm.KV{"start": t1, "end": nil, "midpoint": midpoint})
		ormtest.AssertNoError(t, err)
		_, err = SimulationRunObjects(db).Create(ctx, orm.KV{"start": nil, "end": t2, "midpoint": midpoint})
		ormtest.AssertNoError(t, err)
		_, err = SimulationRunObjects(db).Create(ctx, orm.KV{"start": nil, "end": nil, "midpoint": midpoint})
		ormtest.AssertNoError(t, err)

		qs1 := SimulationRunObjects(db).Filter(orm.KV{"midpoint__range": []any{orm.F("start__time"), orm.F("end__time")}})
		res1, err := qs1.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res1, []*SimulationRun{s1})
		for _, entry := range qs1.RawQuery().AliasMap {
			if j, ok := entry.(*orm.Join); ok && j.JoinType != types.INNER {
				t.Fatalf("expected INNER join, got %v", j.JoinType)
			}
		}

		qs2 := SimulationRunObjects(db).Exclude(orm.KV{"midpoint__range": []any{orm.F("start__time"), orm.F("end__time")}})
		res2, err := qs2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res2) != 0 {
			t.Fatalf("expected empty, got %+v", res2)
		}
		for _, entry := range qs2.RawQuery().AliasMap {
			if j, ok := entry.(*orm.Join); ok && j.JoinType != types.LOUTER {
				t.Fatalf("expected LOUTER join, got %v", j.JoinType)
			}
		}
	})

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_range_lookup_allows_F_expressions_and_expressions_for_integers", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c5020, c5040, c5050, c5060, c99300 := seedIterableCompanies(ctx, db)
		g1, err := CompanyObjects(db).Filter(orm.KV{"num_employees__range": []any{orm.F("num_chairs"), 100}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g1, []*Company{c5020, c5040, c5050}, false)

		g2, err := CompanyObjects(db).Filter(orm.KV{"num_employees__range": []any{orm.F("num_chairs").Sub(10), orm.F("num_chairs").Add(10)}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g2, []*Company{c5040, c5050, c5060}, false)

		g3, err := CompanyObjects(db).Filter(orm.KV{"num_employees__range": []any{orm.F("num_chairs").Sub(10), 100}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g3, []*Company{c5020, c5040, c5050, c5060}, false)

		g4, err := CompanyObjects(db).Filter(orm.KV{"num_employees__range": []any{1, 100}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, g4, []*Company{c5020, c5040, c5050, c5060, c99300}, false)
	})

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_range_lookup_namedtuple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, c99300 := seedIterableCompanies(ctx, db)
		got, err := CompanyObjects(db).Filter(orm.KV{"num_employees__range": [2]int{51, 100}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Company{c99300})
	})

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_expressions_not_introduce_sql_injection_via_untrusted_string_inclusion", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite-only untyped parameter defensive test")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedIterableCompanies(ctx, db)
		got, err := CompanyObjects(db).Filter(orm.KV{"name__in": []any{orm.F("num_chairs").Add("1)) OR ((1==1")}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 0 {
			t.Fatalf("expected empty, got %+v", got)
		}
	})

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_range_lookup_allows_F_expressions_and_expressions_for_dates", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		start := time.Date(2016, 2, 3, 15, 0, 0, 0, time.UTC)
		end := time.Date(2016, 2, 5, 15, 0, 0, 0, time.UTC)
		exp1, err := ExperimentObjects(db).Create(ctx, orm.KV{
			"name": "Integrity testing", "assigned": types.DateFromTime(start), "start": start, "end": end,
			"completed": types.DateFromTime(end), "estimated_time": types.Duration(end.Sub(start)),
		})
		ormtest.AssertNoError(t, err)
		exp2, err := ExperimentObjects(db).Create(ctx, orm.KV{
			"name": "Taste testing", "assigned": types.DateFromTime(start), "start": start, "end": end,
			"completed": types.DateFromTime(end), "estimated_time": types.Duration(end.Sub(start)),
		})
		ormtest.AssertNoError(t, err)
		r1, err := ResultObjects(db).Create(ctx, orm.KV{"experiment": exp1, "result_time": time.Date(2016, 2, 4, 15, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		_, err = ResultObjects(db).Create(ctx, orm.KV{"experiment": exp1, "result_time": time.Date(2016, 3, 10, 2, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		_, err = ResultObjects(db).Create(ctx, orm.KV{"experiment": exp2, "result_time": time.Date(2016, 1, 8, 5, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)

		res1, err := ResultObjects(db).Filter(orm.KV{"result_time__range": []any{orm.F("experiment__start"), orm.F("experiment__end")}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res1, []*Result{r1})

		res2, err := ResultObjects(db).Filter(orm.KV{"result_time__date__range": []any{orm.F("experiment__start__date"), orm.F("experiment__end__date")}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res2, []*Result{r1})
	})

	suite.RunTestCase("IterableLookupInnerExpressionsTests/test_relabeled_clone_rhs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NumberObjects(db).BulkCreate(ctx, []*Number{{Integer: 1}, {Integer: 2}})
		ormtest.AssertNoError(t, err)
		sub := NumberObjects(db).Exclude(orm.KV{"pk": orm.OuterRef("pk")}).
			Filter(orm.KV{"integer__range": []any{orm.F("integer"), orm.F("integer")}}).RawQuery()
		exists, err := NumberObjects(db).Filter(orm.NewExists(sub)).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatalf("expected true")
		}
	})

	// ExistsTests
	suite.RunTestCase("ExistsTests/test_optimizations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		var captured []string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			qs := ExperimentObjects(db).ValuesQueryExpr(nil, map[string]orm.Expression{
				"exists": orm.NewExists(ExperimentObjects(db).OrderBy("pk").RawQuery()),
			}).OrderBy()
			sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
			if err != nil {
				return err
			}
			captured = append(captured, sqlStr)
			_, err = qs.Maps(ctx)
			return err
		})
		sqlStr := captured[0]
		if strings.Contains(sqlStr, db.Backend().Operations().QuoteName("id")) {
			t.Fatalf("did not expect pk column in EXISTS subquery SQL: %s", sqlStr)
		}
		if !strings.Contains(sqlStr, "LIMIT 1") {
			t.Fatalf("expected LIMIT 1 in EXISTS subquery SQL: %s", sqlStr)
		}
		if strings.Contains(sqlStr, "ORDER BY") {
			t.Fatalf("did not expect ORDER BY in EXISTS subquery SQL: %s", sqlStr)
		}
	})

	suite.RunTestCase("ExistsTests/test_negated_empty_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mgr, err := ManagerObjects(db).Create(ctx, orm.KV{"name": "m"})
		ormtest.AssertNoError(t, err)
		got, err := ManagerObjects(db).Filter(orm.Q(orm.NewExists(ManagerObjects(db).None().RawQuery()).Not()).And(orm.KV{"pk": mgr.ID})).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Manager{mgr})
	})

	suite.RunTestCase("ExistsTests/test_select_negated_empty_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mgr, err := ManagerObjects(db).Create(ctx, orm.KV{"name": "m"})
		ormtest.AssertNoError(t, err)
		got, err := ManagerObjects(db).Annotate(map[string]orm.Expression{
			"not_exists": orm.NewExists(ManagerObjects(db).None().RawQuery()).Not(),
		}).Filter(orm.KV{"pk": mgr.ID}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := got.State().GetAnnotation("not_exists"); v != true {
			t.Fatalf("expected true, got %#v", v)
		}
	})

	suite.RunTestCase("ExistsTests/test_filter_by_empty_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mgr, err := ManagerObjects(db).Create(ctx, orm.KV{"name": "m"})
		ormtest.AssertNoError(t, err)
		got, err := ManagerObjects(db).Annotate(map[string]orm.Expression{
			"exists": orm.NewExists(ManagerObjects(db).None().RawQuery()),
		}).Filter(orm.KV{"pk": mgr.ID, "exists": false}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := got.State().GetAnnotation("exists"); v != false {
			t.Fatalf("expected false, got %#v", v)
		}
	})

	// FieldTransformTests
	seedTransformExp := func(ctx context.Context, db *conn.DB) {
		sday := types.NewDate(2010, 6, 25)
		stime := time.Date(2010, 6, 25, 12, 15, 30, 747000000, time.UTC)
		_, err := ExperimentObjects(db).Create(ctx, orm.KV{
			"name": "Experiment 1", "assigned": sday, "completed": types.NewDate(2010, 6, 27),
			"estimated_time": types.Duration(48 * time.Hour), "start": stime, "end": stime.Add(48 * time.Hour),
		})
		if err != nil {
			panic(err)
		}
	}

	suite.RunTestCase("FieldTransformTests/test_month_aggregation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTransformExp(ctx, db)
		res, err := ExperimentObjects(db).Aggregate(ctx, map[string]orm.Expression{"month_count": orm.Count("assigned__month")})
		ormtest.AssertNoError(t, err)
		if res["month_count"] != int64(1) {
			t.Fatalf("expected 1, got %v", res["month_count"])
		}
	})

	suite.RunTestCase("FieldTransformTests/test_transform_in_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTransformExp(ctx, db)
		rows, err := ExperimentObjects(db).Values(ctx, "assigned__month")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{{"assigned__month": int64(6)}})
	})

	suite.RunTestCase("FieldTransformTests/test_multiple_transforms_in_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTransformExp(ctx, db)
		rows, err := ExperimentObjects(db).Values(ctx, "end__date__month")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{{"end__date__month": int64(6)}})
	})
}

var _ = dberr.ErrFieldError
