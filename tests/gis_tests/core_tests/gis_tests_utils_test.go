package core_tests

import (
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
)

// FuncTestMixin verifies AsSQL/Expression immutability across GIS Func expressions
// (porting django/tests/gis_tests/test_gis_tests_utils.py).
func TestGisTestsUtils(t *testing.T) {
	f := gis.PointField("point", gis.WithSRID(4326))
	meta := &orm.ModelMeta{AppLabel: "test", ModelName: "m", ObjectName: "M", DBTable: "m", Fields: []orm.Field{f}}
	reg := orm.NewRegistry()
	reg.Register(meta)

	t.Run("FuncTestMixinTests/test_mutated_attribute", func(t *testing.T) {
		fn := gis.AreaFunc("point")
		fnCopy := fn.Clone().(*orm.Func)
		fnCopy.Function = "Changed"
		if fn.Function == fnCopy.Function {
			t.Fatal("cloning Func should isolate Function attribute")
		}
	})

	t.Run("FuncTestMixinTests/test_mutated_expressions", func(t *testing.T) {
		fn := gis.Union("point", orm.F("point"))
		origLen := len(fn.Expressions)
		cp := fn.Clone().(*orm.Func)
		cp.Expressions = append(cp.Expressions, orm.F("other"))
		if len(fn.Expressions) != origLen {
			t.Fatal("cloning Func should isolate Expressions slice")
		}
	})

	t.Run("FuncTestMixinTests/test_mutated_expression", func(t *testing.T) {
		inner := gis.Centroid("point")
		outer := gis.AsWKT(inner)
		cp := outer.Clone().(*orm.Func)
		cp.Expressions[0] = gis.EnvelopeFunc("point")
		if outer.Expressions[0].(*orm.Func).Function != "Centroid" {
			t.Fatal("outer Func source expression mutated")
		}
	})

	t.Run("FuncTestMixinTests/test_mutated_expression_deep", func(t *testing.T) {
		deep := gis.Centroid("point")
		mid := gis.AsGeoJSON(deep)
		origExtra := deep.Function
		_ = mid.Clone()
		if deep.Function != origExtra {
			t.Fatal("deep expression mutated")
		}
	})

	t.Run("FuncTestMixinTests/test_not_mutated", func(t *testing.T) {
		fn := gis.DistanceFunc("point", gis.MustPoint(0, 0, 4326))
		beforeFn := fn.Function
		beforeExprs := len(fn.Expressions)
		q := orm.NewQuery(meta)
		if _, err := fn.ResolveExpression(q, true, nil, false, false); err != nil {
			t.Fatal(err)
		}
		if fn.Function != beforeFn || len(fn.Expressions) != beforeExprs {
			t.Fatal("ResolveExpression mutated original Func")
		}
	})
}
