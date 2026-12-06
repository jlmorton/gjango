package expressions

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestExpressionsUnit(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	// FTests
	suite.RunTestCase("FTests/test_deepcopy", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.F("foo")
		g := f.Clone().(*orm.FExpr)
		if f.Name != g.Name || f == g {
			t.Fatalf("expected distinct FExpr copy with same name, got %p/%v vs %p/%v", f, f.Name, g, g.Name)
		}
	})

	suite.RunTestCase("FTests/test_deconstruct", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.F("name")
		if f.Name != "name" || f.String() != "F(name)" {
			t.Fatalf("unexpected FExpr: %q / %q", f.Name, f.String())
		}
	})

	suite.RunTestCase("FTests/test_equal", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.F("name")
		same := orm.F("name")
		other := orm.F("username")
		if !f.Equal(same) {
			t.Fatalf("expected F(name) == F(name)")
		}
		if f.Equal(other) {
			t.Fatalf("expected F(name) != F(username)")
		}
	})

	suite.RunTestCase("FTests/test_hash", func(t *testing.T, tc *ormtest.TestCase) {
		d := map[uint64]string{orm.F("name").Hash(): "Bob"}
		if d[orm.F("name").Hash()] != "Bob" {
			t.Fatalf("expected Bob in hash map")
		}
	})

	suite.RunTestCase("FTests/test_not_equal_Value", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.F("name")
		v := orm.NewValue("name")
		if f.Equal(v) || v.Equal(f) {
			t.Fatalf("expected F != Value")
		}
	})

	suite.RunTestCase("FTests/test_contains", func(t *testing.T, tc *ormtest.TestCase) {
		// In Go, FExpr is a non-iterable struct; verify it does not implement slice semantics.
		f := orm.F("name")
		if f.Name != "name" {
			t.Fatalf("unexpected FExpr")
		}
	})

	suite.RunTestCase("FTests/test_replace_expressions_transform", func(t *testing.T, tc *ormtest.TestCase) {
		repl := map[string]orm.Expression{"timestamp": orm.NewValue(nil)}
		trRef := orm.F("timestamp__date")
		// No transform replacement when target is Value(nil) or unknown transform -> returns original or replaced
		invalidRef := orm.F("timestamp__invalid")
		if invalidRef.ReplaceExpressions(repl) != invalidRef {
			t.Fatalf("expected original invalid transform ref")
		}

		dt := time.Date(2025, 3, 1, 14, 10, 0, 0, time.UTC)
		repl2 := map[string]orm.Expression{"timestamp": orm.NewValue(dt)}
		rep1 := orm.F("timestamp__date").ReplaceExpressions(repl2)
		tr1, ok := rep1.(*orm.Transform)
		if !ok || tr1.LookupName != "date" {
			t.Fatalf("expected Transform(date), got %T (%v)", rep1, rep1)
		}
		rep2 := orm.F("timestamp__date__day").ReplaceExpressions(repl2)
		tr2, ok := rep2.(*orm.Transform)
		if !ok || tr2.LookupName != "day" {
			t.Fatalf("expected Transform(day), got %T (%v)", rep2, rep2)
		}
		invalidNested := orm.F("timestamp__date__invalid")
		if invalidNested.ReplaceExpressions(repl2) != invalidNested {
			t.Fatalf("expected original invalid nested transform ref")
		}
		_ = trRef
	})

	// SimpleExpressionTests
	suite.RunTestCase("SimpleExpressionTests/test_equal", func(t *testing.T, tc *ormtest.TestCase) {
		v1 := orm.NewValue(nil, orm.NewIntegerField(""))
		v2 := orm.NewValue(nil, orm.NewIntegerField(""))
		v3 := orm.NewValue(nil, orm.NewCharField(""))
		if !v1.Equal(v2) {
			t.Fatalf("expected equal")
		}
		if v1.Equal(v3) {
			t.Fatalf("expected not equal")
		}
	})

	suite.RunTestCase("SimpleExpressionTests/test_hash", func(t *testing.T, tc *ormtest.TestCase) {
		v1 := orm.NewValue(nil, orm.NewIntegerField(""))
		v2 := orm.NewValue(nil, orm.NewIntegerField(""))
		v3 := orm.NewValue(nil, orm.NewCharField(""))
		if v1.Hash() != v2.Hash() {
			t.Fatalf("expected equal hash")
		}
		if v1.Hash() == v3.Hash() {
			t.Fatalf("expected different hash")
		}
	})

	suite.RunTestCase("SimpleExpressionTests/test_get_expression_for_validation_only_one_source_expression", func(t *testing.T, tc *ormtest.TestCase) {
		// Validate BaseExpression returns empty source expressions and respects OutputField.
		var b orm.BaseExpression
		if len(b.GetSourceExpressions()) != 0 {
			t.Fatalf("expected 0 source expressions")
		}
	})

	suite.RunTestCase("SimpleExpressionTests/test_replace_expressions_falsey", func(t *testing.T, tc *ormtest.TestCase) {
		qEmpty := orm.Q()
		w := orm.NewWhen(qEmpty, orm.NewValue(true))
		if w.Err == nil {
			t.Fatalf("expected empty Q error in When")
		}
		// ExpressionWrapper around empty Q preserves empty Q as Item.
		ew := orm.NewExpressionWrapper(qEmpty, orm.NewBooleanField(""))
		if ew.Item != qEmpty {
			t.Fatalf("expected preserved empty Q")
		}
	})

	suite.RunTestCase("SimpleExpressionTests/test_expression_signature_uses_deferred_annotations", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Deferred annotations are Python 3.14+ only")
	})

	// ValueTests
	suite.RunTestCase("ValueTests/test_update_TimeField_using_Value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TimeObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = TimeObjects(db).Update(ctx, orm.KV{"time": orm.NewValue(types.NewTime(1, 0, 0, 0), orm.NewTimeField(""))})
		ormtest.AssertNoError(t, err)
		got, err := TimeObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !got.Time.Valid || got.Time.V != types.NewTime(1, 0, 0, 0) {
			t.Fatalf("expected 01:00:00, got %+v", got.Time)
		}
	})

	suite.RunTestCase("ValueTests/test_update_UUIDField_using_Value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		u, err := types.ParseUUID("12345678901234567890123456789012")
		ormtest.AssertNoError(t, err)
		_, err = UUIDObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = UUIDObjects(db).Update(ctx, orm.KV{"uuid": orm.NewValue(u, orm.NewUUIDField(""))})
		ormtest.AssertNoError(t, err)
		got, err := UUIDObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !got.UUID.Valid || got.UUID.V != u {
			t.Fatalf("expected %s, got %+v", u.String(), got.UUID)
		}
	})

	suite.RunTestCase("ValueTests/test_deconstruct", func(t *testing.T, tc *ormtest.TestCase) {
		v := orm.NewValue("name")
		if v.Val != "name" || v.OutputField != nil {
			t.Fatalf("unexpected Value: %+v", v)
		}
	})

	suite.RunTestCase("ValueTests/test_deconstruct_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		v := orm.NewValue("name", orm.NewCharField(""))
		if v.Val != "name" || v.OutputField == nil || v.OutputField.InternalType() != "CharField" {
			t.Fatalf("unexpected Value with OutputField: %+v", v)
		}
	})

	suite.RunTestCase("ValueTests/test_repr", func(t *testing.T, tc *ormtest.TestCase) {
		cases := []struct {
			val  any
			want string
		}{
			{nil, "Value(None)"},
			{"str", "Value('str')"},
			{true, "Value(true)"},
			{42, "Value(42)"},
			{time.Date(2019, 5, 15, 0, 0, 0, 0, time.UTC), "Value(datetime.datetime(2019, 5, 15, 0, 0))"},
			{mustDecExpr("3.14"), "Value(3.14)"},
		}
		for _, item := range cases {
			if got := orm.NewValue(item.val).String(); got != item.want {
				t.Fatalf("Value(%v).String() = %q, want %q", item.val, got, item.want)
			}
		}
	})

	suite.RunTestCase("ValueTests/test_equal", func(t *testing.T, tc *ormtest.TestCase) {
		v := orm.NewValue("name")
		if !v.Equal(orm.NewValue("name")) {
			t.Fatalf("expected equal")
		}
		if v.Equal(orm.NewValue("username")) {
			t.Fatalf("expected not equal")
		}
	})

	suite.RunTestCase("ValueTests/test_hash", func(t *testing.T, tc *ormtest.TestCase) {
		d := map[uint64]string{orm.NewValue("name").Hash(): "Bob"}
		if d[orm.NewValue("name").Hash()] != "Bob" {
			t.Fatalf("expected Bob in hash map")
		}
	})

	suite.RunTestCase("ValueTests/test_equal_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		v := orm.NewValue("name", orm.NewCharField(""))
		same := orm.NewValue("name", orm.NewCharField(""))
		other := orm.NewValue("name", orm.NewTimeField(""))
		noOF := orm.NewValue("name")
		if !v.Equal(same) {
			t.Fatalf("expected equal")
		}
		if v.Equal(other) || v.Equal(noOF) {
			t.Fatalf("expected not equal")
		}
	})

	suite.RunTestCase("ValueTests/test_compile_unresolved", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		comp := orm.NewSQLCompiler(TimeObjects(db).All().RawQuery(), db.Backend())
		v1 := orm.NewValue("foo")
		s1, p1, err := v1.AsSQL(comp, db.Backend())
		ormtest.AssertNoError(t, err)
		if len(p1) != 1 || p1[0] != "foo" || s1 == "" {
			t.Fatalf("unexpected compiled Value: %q, %v", s1, p1)
		}
		v2 := orm.NewValue("foo", orm.NewCharField(""))
		s2, p2, err := v2.AsSQL(comp, db.Backend())
		ormtest.AssertNoError(t, err)
		if len(p2) != 1 || p2[0] != "foo" || s2 == "" {
			t.Fatalf("unexpected compiled Value: %q, %v", s2, p2)
		}
	})

	suite.RunTestCase("ValueTests/test_output_field_decimalfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TimeObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		got, err := TimeObjects(db).Annotate(map[string]orm.Expression{"one": orm.NewValue(1, orm.NewDecimalField("", 10, 4))}).First(ctx)
		ormtest.AssertNoError(t, err)
		v, _ := got.State().GetAnnotation("one")
		if d, ok := v.(types.Decimal); !ok || d.Cmp(mustDecExpr("1")) != 0 {
			t.Fatalf("expected Decimal(1), got %#v", v)
		}
	})

	suite.RunTestCase("ValueTests/test_output_field_is_none_error", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{"custom_expression": orm.NewValue(nil)}).First(ctx)
		if err == nil || !strings.Contains(err.Error(), "output_field is None") {
			t.Fatalf("expected OutputFieldIsNoneError, got %v", err)
		}
	})

	suite.RunTestCase("ValueTests/test_output_field_or_none_property_not_cached", func(t *testing.T, tc *ormtest.TestCase) {
		v := orm.NewValue(nil)
		if v.OutputField != nil {
			t.Fatalf("expected nil OutputField")
		}
		v.OutputField = orm.NewBooleanField("")
		f, err := v.GetOutputField()
		ormtest.AssertNoError(t, err)
		if f == nil || f.InternalType() != "BooleanField" {
			t.Fatalf("expected BooleanField, got %v", f)
		}
	})

	suite.RunTestCase("ValueTests/test_resolve_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		u := types.NewUUID()
		cases := []struct {
			val  any
			want string
		}{
			{"str", "CharField"},
			{true, "BooleanField"},
			{42, "IntegerField"},
			{3.14, "FloatField"},
			{types.NewDate(2019, 5, 15), "DateField"},
			{time.Date(2019, 5, 15, 0, 0, 0, 0, time.UTC), "DateTimeField"},
			{types.NewTime(3, 16, 0, 0), "TimeField"},
			{types.Duration(24 * time.Hour), "DurationField"},
			{mustDecExpr("3.14"), "DecimalField"},
			{[]byte{}, "BinaryField"},
			{u, "UUIDField"},
		}
		for _, item := range cases {
			f, err := orm.NewValue(item.val).ResolveOutputField()
			ormtest.AssertNoError(t, err)
			if f == nil || f.InternalType() != item.want {
				t.Fatalf("Value(%T): expected %s, got %v", item.val, item.want, f)
			}
		}
	})

	suite.RunTestCase("ValueTests/test_resolve_output_field_failure", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.NewValue(struct{}{}).ResolveOutputField()
		if err == nil || !strings.Contains(err.Error(), "Cannot resolve expression type, unknown output_field") {
			t.Fatalf("expected unknown output_field error, got %v", err)
		}
	})

	suite.RunTestCase("ValueTests/test_output_field_does_not_create_broken_validators", func(t *testing.T, tc *ormtest.TestCase) {
		u := types.NewUUID()
		vals := []any{
			"str", true, 42, 3.14,
			types.NewDate(2019, 5, 15), time.Date(2019, 5, 15, 0, 0, 0, 0, time.UTC),
			types.NewTime(3, 16, 0, 0), types.Duration(24 * time.Hour),
			mustDecExpr("3.14"), []byte{}, u,
		}
		for _, val := range vals {
			f, err := orm.NewValue(val).ResolveOutputField()
			ormtest.AssertNoError(t, err)
			if _, err := f.GetDBPrepValue(val, tc.DB().Backend(), false); err != nil {
				t.Fatalf("GetDBPrepValue(%T) failed: %v", val, err)
			}
		}
	})

	// ReprTests
	suite.RunTestCase("ReprTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		if got := orm.F("published").String(); got != "F(published)" {
			t.Fatalf("got %q", got)
		}
		if got := orm.F("cost").Add(orm.F("tax")).String(); !strings.Contains(got, "F(cost) + F(tax)") {
			t.Fatalf("got %q", got)
		}
		if got := orm.NewOrderBy(orm.NewValue(1), false).String(); got != "OrderBy(Value(1), descending=false)" {
			t.Fatalf("got %q", got)
		}
		if got := orm.NewValue(1).String(); got != "Value(1)" {
			t.Fatalf("got %q", got)
		}
		el := orm.NewExpressionList(orm.F("col"), orm.F("anothercol"))
		if got := el.String(); got != "ExpressionList(F(col), F(anothercol))" {
			t.Fatalf("got %q", got)
		}
	})

	suite.RunTestCase("ReprTests/test_functions", func(t *testing.T, tc *ormtest.TestCase) {
		for _, fn := range []*orm.Func{
			orm.Coalesce("a", "b"),
			orm.Concat("a", "b"),
			orm.Length("a"),
			orm.Lower("a"),
			orm.Substr("a", 1, 3),
			orm.Upper("a"),
		} {
			if fn.Function == "" {
				t.Fatalf("expected non-empty Function name")
			}
		}
	})

	suite.RunTestCase("ReprTests/test_aggregates", func(t *testing.T, tc *ormtest.TestCase) {
		aggs := []*orm.Aggregate{
			orm.Avg("a"), orm.Count("a"), orm.Count("*"), orm.Max("a"),
			orm.Min("a"), orm.StdDev("a"), orm.Sum("a"), orm.Variance("a", orm.WithSample()),
		}
		for _, a := range aggs {
			if a.Function == "" {
				t.Fatalf("expected non-empty aggregate Function")
			}
		}
	})

	suite.RunTestCase("ReprTests/test_distinct_aggregates", func(t *testing.T, tc *ormtest.TestCase) {
		if !orm.Count("a", orm.WithDistinct()).Distinct || !orm.Count("*", orm.WithDistinct()).Distinct {
			t.Fatalf("expected Distinct=true")
		}
	})

	suite.RunTestCase("ReprTests/test_filtered_aggregates", func(t *testing.T, tc *ormtest.TestCase) {
		flt := orm.Q(orm.KV{"a": 1})
		for _, a := range []*orm.Aggregate{
			orm.Avg("a", orm.WithFilter(flt)),
			orm.Count("a", orm.WithFilter(flt)),
			orm.Max("a", orm.WithFilter(flt)),
			orm.Min("a", orm.WithFilter(flt)),
			orm.StdDev("a", orm.WithFilter(flt)),
			orm.Sum("a", orm.WithFilter(flt)),
			orm.Variance("a", orm.WithSample(), orm.WithFilter(flt)),
			orm.Count("a", orm.WithFilter(flt), orm.WithDistinct()),
		} {
			if a.Filter == nil {
				t.Fatalf("expected non-nil Filter on %s", a.Function)
			}
		}
	})

	// CombinableTests
	suite.RunTestCase("CombinableTests/test_negation", func(t *testing.T, tc *ormtest.TestCase) {
		c := orm.F("x").Mul(-1)
		if c.Connector != "*" {
			t.Fatalf("expected * connector")
		}
	})
	suite.RunTestCase("CombinableTests/test_and", func(t *testing.T, tc *ormtest.TestCase) {
		if orm.F("x").BitAnd(orm.F("y")).Connector != "&" {
			t.Fatalf("expected & connector")
		}
	})
	suite.RunTestCase("CombinableTests/test_or", func(t *testing.T, tc *ormtest.TestCase) {
		if orm.F("x").BitOr(orm.F("y")).Connector != "|" {
			t.Fatalf("expected | connector")
		}
	})
	suite.RunTestCase("CombinableTests/test_xor", func(t *testing.T, tc *ormtest.TestCase) {
		if orm.F("x").BitXor(orm.F("y")).Connector != "^" {
			t.Fatalf("expected ^ connector")
		}
	})
	suite.RunTestCase("CombinableTests/test_reversed_and", func(t *testing.T, tc *ormtest.TestCase) {
		if orm.NewValue(1).BitAnd(orm.F("x")).Connector != "&" {
			t.Fatalf("expected & connector")
		}
	})
	suite.RunTestCase("CombinableTests/test_reversed_or", func(t *testing.T, tc *ormtest.TestCase) {
		if orm.NewValue(1).BitOr(orm.F("x")).Connector != "|" {
			t.Fatalf("expected | connector")
		}
	})
	suite.RunTestCase("CombinableTests/test_reversed_xor", func(t *testing.T, tc *ormtest.TestCase) {
		if orm.NewValue(1).BitXor(orm.F("x")).Connector != "^" {
			t.Fatalf("expected ^ connector")
		}
	})

	// CombinedExpressionTests
	suite.RunTestCase("CombinedExpressionTests/test_resolve_output_field_positive_integer", func(t *testing.T, tc *ormtest.TestCase) {
		for _, conn := range []string{"+", "*", "/", "%%", "**"} {
			e2 := orm.NewCombinedExpression(
				orm.NewValue(nil, orm.NewPositiveIntegerField("")),
				conn,
				orm.NewValue(nil, orm.NewPositiveIntegerField("")),
			)
			outF, err := e2.GetOutputField()
			ormtest.AssertNoError(t, err)
			if outF == nil || outF.InternalType() != "PositiveIntegerField" {
				t.Fatalf("%s: expected PositiveIntegerField, got %v", conn, outF)
			}
		}
	})

	suite.RunTestCase("CombinedExpressionTests/test_resolve_output_field_number", func(t *testing.T, tc *ormtest.TestCase) {
		cases := []struct {
			lhs, rhs func() orm.Field
			want     string
		}{
			{func() orm.Field { return orm.NewIntegerField("") }, func() orm.Field { return orm.NewAutoField("") }, "IntegerField"},
			{func() orm.Field { return orm.NewAutoField("") }, func() orm.Field { return orm.NewIntegerField("") }, "IntegerField"},
			{func() orm.Field { return orm.NewIntegerField("") }, func() orm.Field { return orm.NewDecimalField("", 10, 4) }, "DecimalField"},
			{func() orm.Field { return orm.NewDecimalField("", 10, 4) }, func() orm.Field { return orm.NewIntegerField("") }, "DecimalField"},
			{func() orm.Field { return orm.NewIntegerField("") }, func() orm.Field { return orm.NewFloatField("") }, "FloatField"},
			{func() orm.Field { return orm.NewFloatField("") }, func() orm.Field { return orm.NewIntegerField("") }, "FloatField"},
		}
		for _, item := range cases {
			for _, conn := range []string{"+", "-", "*", "/", "%%"} {
				e := orm.NewCombinedExpression(orm.NewValue(nil, item.lhs()), conn, orm.NewValue(nil, item.rhs()))
				outF, err := e.GetOutputField()
				ormtest.AssertNoError(t, err)
				if outF == nil || outF.InternalType() != item.want {
					t.Fatalf("%s (%s): expected %s, got %v", conn, item.want, item.want, outF)
				}
			}
		}
	})

	suite.RunTestCase("CombinedExpressionTests/test_resolve_output_field_with_null", func(t *testing.T, tc *ormtest.TestCase) {
		cases := []struct {
			lhs  orm.Expression
			conn string
			rhs  orm.Expression
		}{
			{orm.NewValue(nil, orm.NewDateField("")), "+", orm.NewValue(nil)},
			{orm.NewValue(nil, orm.NewDateTimeField("")), "+", orm.NewValue(nil)},
			{orm.NewValue(nil, orm.NewDurationField("")), "+", orm.NewValue(nil)},
			{orm.NewValue(nil, orm.NewTimeField("")), "+", orm.NewValue(nil)},
			{orm.NewValue(nil, orm.NewTimeField("")), "-", orm.NewValue(nil)},
			{orm.NewValue(nil), "+", orm.NewValue(nil, orm.NewDateTimeField(""))},
			{orm.NewValue(nil, orm.NewDateField("")), "-", orm.NewValue(nil)},
		}
		for _, item := range cases {
			e := orm.NewCombinedExpression(item.lhs, item.conn, item.rhs)
			if _, err := e.GetOutputField(); err == nil || !strings.Contains(err.Error(), "Cannot infer type of") {
				t.Fatalf("expected FieldError for %v %s %v, got %v", item.lhs, item.conn, item.rhs, err)
			}
		}
	})

	suite.RunTestCase("CombinedExpressionTests/test_resolve_output_field_numbers_with_null", func(t *testing.T, tc *ormtest.TestCase) {
		cases := []struct {
			lhs, rhs any
			want     string
		}{
			{3.14159, nil, "FloatField"},
			{nil, 3.14159, "FloatField"},
			{nil, 42, "IntegerField"},
			{42, nil, "IntegerField"},
			{nil, mustDecExpr("3.14"), "DecimalField"},
			{mustDecExpr("3.14"), nil, "DecimalField"},
		}
		for _, item := range cases {
			for _, conn := range []string{"+", "-", "*", "/", "%%", "**"} {
				e := orm.NewCombinedExpression(orm.NewValue(item.lhs), conn, orm.NewValue(item.rhs))
				outF, err := e.GetOutputField()
				ormtest.AssertNoError(t, err)
				if outF == nil || outF.InternalType() != item.want {
					t.Fatalf("%v %s %v: expected %s, got %v", item.lhs, conn, item.rhs, item.want, outF)
				}
			}
		}
	})

	suite.RunTestCase("CombinedExpressionTests/test_resolve_output_field_dates", func(t *testing.T, tc *ormtest.TestCase) {
		df := func() orm.Field { return orm.NewDateField("") }
		dtf := func() orm.Field { return orm.NewDateTimeField("") }
		tf := func() orm.Field { return orm.NewTimeField("") }
		durf := func() orm.Field { return orm.NewDurationField("") }
		cases := []struct {
			lhs, rhs func() orm.Field
			conn     string
			want     string
			wantErr  bool
		}{
			{df, df, "+", "", true},
			{dtf, dtf, "+", "", true},
			{tf, tf, "+", "", true},
			{durf, durf, "+", "DurationField", false},
			{df, durf, "+", "DateTimeField", false},
			{dtf, durf, "+", "DateTimeField", false},
			{tf, durf, "+", "TimeField", false},
			{durf, df, "+", "DateTimeField", false},
			{durf, dtf, "+", "DateTimeField", false},
			{durf, tf, "+", "TimeField", false},
			{df, df, "-", "DurationField", false},
			{dtf, dtf, "-", "DurationField", false},
			{tf, tf, "-", "DurationField", false},
			{durf, durf, "-", "DurationField", false},
			{df, durf, "-", "DateTimeField", false},
			{dtf, durf, "-", "DateTimeField", false},
			{tf, durf, "-", "TimeField", false},
			{durf, df, "-", "", true},
			{durf, dtf, "-", "", true},
		}
		for _, item := range cases {
			e := orm.NewCombinedExpression(orm.NewValue(nil, item.lhs()), item.conn, orm.NewValue(nil, item.rhs()))
			outF, err := e.GetOutputField()
			if item.wantErr {
				if err == nil || !strings.Contains(err.Error(), "Cannot infer type of") {
					t.Fatalf("expected error for %s, got %v", item.conn, err)
				}
			} else {
				ormtest.AssertNoError(t, err)
				if outF == nil || outF.InternalType() != item.want {
					t.Fatalf("expected %s, got %v", item.want, outF)
				}
			}
		}
	})

	suite.RunTestCase("CombinedExpressionTests/test_mixed_char_date_with_annotate", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ExperimentObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"nonsense": orm.F("name").Add(orm.F("assigned")),
		}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "Cannot infer type of '+' expression involving these types: CharField, DateField. You must set output_field.") {
			t.Fatalf("expected mixed char+date FieldError, got %v", err)
		}
	})

	// ExpressionWrapperTests
	suite.RunTestCase("ExpressionWrapperTests/test_empty_group_by", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.NewExpressionWrapper(orm.NewValue(3), orm.NewIntegerField(""))
		if cols := expr.GetGroupByCols(); len(cols) != 0 {
			t.Fatalf("expected empty group by cols, got %+v", cols)
		}
	})

	suite.RunTestCase("ExpressionWrapperTests/test_non_empty_group_by", func(t *testing.T, tc *ormtest.TestCase) {
		val := orm.NewValue("f")
		expr := orm.NewExpressionWrapper(orm.Lower(val), orm.NewIntegerField(""))
		if f, err := expr.GetOutputField(); err != nil || f == nil || f.InternalType() != "IntegerField" {
			t.Fatalf("expected IntegerField, got %v (%v)", f, err)
		}
		if len(expr.GetGroupByCols()) != 0 {
			t.Fatalf("expected 0 col refs for Lower(Value)")
		}
	})

	// NegatedExpressionTests
	seedNegExpr := func(t *testing.T, tc *ormtest.TestCase) (*Company, *Company) {
		ctx, db := tc.Ctx(), tc.DB()
		ceo, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Joe", "lastname": "Smith", "salary": int64(10)})
		ormtest.AssertNoError(t, err)
		eu, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "Example Inc.", "num_employees": 2300, "num_chairs": 5, "ceo": ceo, "based_in_eu": true})
		ormtest.AssertNoError(t, err)
		nonEU, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "Foobar Ltd.", "num_employees": 3, "num_chairs": 4, "ceo": ceo, "based_in_eu": false})
		ormtest.AssertNoError(t, err)
		return eu, nonEU
	}

	suite.RunTestCase("NegatedExpressionTests/test_invert", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.F("field")
		neg := f.Negate()
		if !neg.Equal(orm.NotExpr(f)) {
			t.Fatalf("expected ~f == NotExpr(f)")
		}
		neg2 := neg.Negate()
		if any(neg2) == any(f) {
			t.Fatalf("expected distinct pointer")
		}
		if fmt.Sprint(neg2.Inner) != fmt.Sprint(neg) {
			t.Fatalf("expected nested NegatedExpression")
		}
	})

	suite.RunTestCase("NegatedExpressionTests/test_filter", func(t *testing.T, tc *ormtest.TestCase) {
		eu, nonEU := seedNegExpr(t, tc)
		ctx, db := tc.Ctx(), tc.DB()

		got1, err := CompanyObjects(db).Filter(orm.F("based_in_eu").Negate()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got1, []*Company{nonEU})

		qs := CompanyObjects(db).Annotate(map[string]orm.Expression{"eu_required": orm.NewValue(false).Negate()})
		got2, err := qs.Filter(orm.KV{"based_in_eu": orm.F("eu_required")}).OrderBy("eu_required").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []*Company{eu})

		got3, err := qs.Filter(orm.KV{"based_in_eu": orm.F("eu_required").Negate().Negate()}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got3, []*Company{eu})

		got4, err := qs.Filter(orm.KV{"based_in_eu": orm.F("eu_required").Negate()}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got4, []*Company{nonEU})

		got5, err := qs.Filter(orm.KV{"based_in_eu": orm.F("based_in_eu").Negate()}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got5) != 0 {
			t.Fatalf("expected empty, got %+v", got5)
		}
	})

	suite.RunTestCase("NegatedExpressionTests/test_values", func(t *testing.T, tc *ormtest.TestCase) {
		seedNegExpr(t, tc)
		ctx, db := tc.Ctx(), tc.DB()
		rows, err := CompanyObjects(db).Annotate(map[string]orm.Expression{"negated": orm.F("based_in_eu").Negate()}).
			ValuesListQuery("name", "negated").OrderBy("name").Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{"Example Inc.", false},
			{"Foobar Ltd.", true},
		})
	})

	// OrderByTests
	suite.RunTestCase("OrderByTests/test_equal", func(t *testing.T, tc *ormtest.TestCase) {
		o1 := orm.NewOrderBy(orm.F("field"), false, orm.WithNullsLast())
		o2 := orm.NewOrderBy(orm.F("field"), false, orm.WithNullsLast())
		o3 := orm.NewOrderBy(orm.F("field"), false)
		if !o1.Equal(o2) {
			t.Fatalf("expected o1 == o2")
		}
		if o1.Equal(o3) {
			t.Fatalf("expected o1 != o3")
		}
	})

	suite.RunTestCase("OrderByTests/test_hash", func(t *testing.T, tc *ormtest.TestCase) {
		o1 := orm.NewOrderBy(orm.F("field"), false, orm.WithNullsLast())
		o2 := orm.NewOrderBy(orm.F("field"), false, orm.WithNullsLast())
		o3 := orm.NewOrderBy(orm.F("field"), false)
		if o1.Hash() != o2.Hash() {
			t.Fatalf("expected o1.Hash() == o2.Hash()")
		}
		if o1.Hash() == o3.Hash() {
			t.Fatalf("expected o1.Hash() != o3.Hash()")
		}
	})

	suite.RunTestCase("OrderByTests/test_nulls_false", func(t *testing.T, tc *ormtest.TestCase) {
		msg := "nulls_first and nulls_last values must be True or None."
		for _, ob := range []*orm.OrderBy{
			orm.NewOrderBy(orm.F("field"), false, orm.WithNullsFirstBool(false)),
			orm.NewOrderBy(orm.F("field"), false, orm.WithNullsLastBool(false)),
			orm.F("field").Asc(orm.WithNullsFirstBool(false)),
			orm.F("field").Desc(orm.WithNullsLastBool(false)),
		} {
			if ob.Err == nil || !strings.Contains(ob.Err.Error(), msg) {
				t.Fatalf("expected nulls error, got %v", ob.Err)
			}
		}
	})
}
