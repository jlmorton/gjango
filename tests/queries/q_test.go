package queries

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestQ(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	t.Run("QTests/test_combine_and_empty", func(t *testing.T) {
		q := orm.Q(orm.KV{"x": 1})
		if !q.And(orm.Q()).Equal(q) || !orm.Q().And(q).Equal(q) {
			t.Fatal("Q & empty Q failed")
		}
		q2 := orm.Q(orm.KV{"x__in": []any{}})
		if !q2.And(orm.Q()).Equal(q2) || !orm.Q().And(q2).Equal(q2) {
			t.Fatal("Q(in=[]) & empty Q failed")
		}
	})

	t.Run("QTests/test_combine_and_both_empty", func(t *testing.T) {
		if !orm.Q().And(orm.Q()).Equal(orm.Q()) {
			t.Fatal("Q() & Q() != Q()")
		}
	})

	t.Run("QTests/test_combine_or_empty", func(t *testing.T) {
		q := orm.Q(orm.KV{"x": 1})
		if !q.Or(orm.Q()).Equal(q) || !orm.Q().Or(q).Equal(q) {
			t.Fatal("Q | empty Q failed")
		}
		q2 := orm.Q(orm.KV{"x__in": []any{}})
		if !q2.Or(orm.Q()).Equal(q2) || !orm.Q().Or(q2).Equal(q2) {
			t.Fatal("Q(in=[]) | empty Q failed")
		}
	})

	t.Run("QTests/test_combine_xor_empty", func(t *testing.T) {
		q := orm.Q(orm.KV{"x": 1})
		if !q.Xor(orm.Q()).Equal(q) || !orm.Q().Xor(q).Equal(q) {
			t.Fatal("Q ^ empty Q failed")
		}
		q2 := orm.Q(orm.KV{"x__in": []any{}})
		if !q2.Xor(orm.Q()).Equal(q2) || !orm.Q().Xor(q2).Equal(q2) {
			t.Fatal("Q(in=[]) ^ empty Q failed")
		}
	})

	t.Run("QTests/test_combine_empty_copy", func(t *testing.T) {
		baseQ := orm.Q(orm.KV{"x": 1})
		tests := []*orm.QNode{
			baseQ.Or(orm.Q()),
			orm.Q().Or(baseQ),
			baseQ.And(orm.Q()),
			orm.Q().And(baseQ),
			baseQ.Xor(orm.Q()),
			orm.Q().Xor(baseQ),
		}
		for i, q := range tests {
			if !q.Equal(baseQ) {
				t.Fatalf("case %d: expected equal to baseQ", i)
			}
			if q == baseQ {
				t.Fatalf("case %d: expected distinct copy, got same pointer", i)
			}
		}
	})

	t.Run("QTests/test_combine_or_both_empty", func(t *testing.T) {
		if !orm.Q().Or(orm.Q()).Equal(orm.Q()) {
			t.Fatal("Q() | Q() != Q()")
		}
	})

	t.Run("QTests/test_combine_xor_both_empty", func(t *testing.T) {
		if !orm.Q().Xor(orm.Q()).Equal(orm.Q()) {
			t.Fatal("Q() ^ Q() != Q()")
		}
	})

	t.Run("QTests/test_combine_not_q_object", func(t *testing.T) {
		// Go enforces QItem at compile time; verify invalid connector raises ValueError.
		_, err := orm.QWithOptions(types.Connector("INVALID"), false)
		if !errors.Is(err, orm.ErrValueError) {
			t.Fatalf("expected ValueError for invalid connector, got %v", err)
		}
	})

	t.Run("QTests/test_combine_negated_boolean_expression", func(t *testing.T) {
		tagged := TagObjects(nil).Filter(orm.KV{"category": orm.OuterRef("pk")})
		neg := orm.NotExpr(orm.NewExists(tagged.RawQuery()))
		tests := []*orm.QNode{
			orm.Q().And(neg),
			orm.Q().Or(neg),
			orm.Q().Xor(neg),
		}
		for i, q := range tests {
			if len(q.Children) != 1 {
				t.Fatalf("case %d: expected 1 child, got %d", i, len(q.Children))
			}
			if _, ok := q.Children[0].(*orm.NegatedExpression); !ok {
				t.Fatalf("case %d: expected *NegatedExpression, got %T", i, q.Children[0])
			}
		}
	})

	t.Run("QTests/test_deconstruct", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		path, args, kwargs := q.Deconstruct()
		if path != "django.db.models.Q" || len(args) != 1 || len(kwargs) != 0 {
			t.Fatalf("unexpected deconstruct: path=%q args=%v kwargs=%v", path, args, kwargs)
		}
		if p, ok := args[0].(orm.Predicate); !ok || p.Path != "price__gt" {
			t.Fatalf("unexpected arg[0]: %#v", args[0])
		}
	})

	t.Run("QTests/test_deconstruct_negated", func(t *testing.T) {
		q := orm.Not(orm.KV{"price__gt": orm.F("discounted_price")})
		_, args, kwargs := q.Deconstruct()
		if len(args) != 1 || kwargs["_negated"] != true {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
	})

	t.Run("QTests/test_deconstruct_or", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}).Or(orm.Q(orm.KV{"price": orm.F("discounted_price")}))
		_, args, kwargs := q.Deconstruct()
		if len(args) != 2 || kwargs["_connector"] != types.OR {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
	})

	t.Run("QTests/test_deconstruct_xor", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}).Xor(orm.Q(orm.KV{"price": orm.F("discounted_price")}))
		_, args, kwargs := q.Deconstruct()
		if len(args) != 2 || kwargs["_connector"] != types.XOR {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
	})

	t.Run("QTests/test_deconstruct_and", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}).And(orm.Q(orm.KV{"price": orm.F("discounted_price")}))
		_, args, kwargs := q.Deconstruct()
		if len(args) != 2 || len(kwargs) != 0 {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
	})

	t.Run("QTests/test_deconstruct_multiple_kwargs", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price"), "price": orm.F("discounted_price")})
		_, args, kwargs := q.Deconstruct()
		if len(args) != 2 || len(kwargs) != 0 {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
		if args[0].(orm.Predicate).Path != "price" || args[1].(orm.Predicate).Path != "price__gt" {
			t.Fatalf("unexpected sorted args: %v", args)
		}
	})

	t.Run("QTests/test_deconstruct_nested", func(t *testing.T) {
		inner := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		q := orm.Q(orm.Not(inner))
		_, args, kwargs := q.Deconstruct()
		if len(args) != 1 || len(kwargs) != 0 {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
	})

	t.Run("QTests/test_deconstruct_boolean_expression", func(t *testing.T) {
		expr := orm.NewRawSQL("1 = 1", nil, orm.NewBooleanField(""))
		q := orm.Q(expr)
		_, args, kwargs := q.Deconstruct()
		if len(args) != 1 || args[0] != expr || len(kwargs) != 0 {
			t.Fatalf("unexpected deconstruct: args=%v kwargs=%v", args, kwargs)
		}
	})

	reconstruct := func(args []any, kwargs map[string]any) *orm.QNode {
		conn := types.AND
		if c, ok := kwargs["_connector"].(types.Connector); ok {
			conn = c
		}
		neg, _ := kwargs["_negated"].(bool)
		items := make([]orm.QItem, len(args))
		for i, a := range args {
			items[i] = a.(orm.QItem)
		}
		return orm.QCreate(items, conn, neg)
	}

	t.Run("QTests/test_reconstruct", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		_, args, kwargs := q.Deconstruct()
		if !reconstruct(args, kwargs).Equal(q) {
			t.Fatal("reconstruct mismatch")
		}
	})

	t.Run("QTests/test_reconstruct_negated", func(t *testing.T) {
		q := orm.Not(orm.KV{"price__gt": orm.F("discounted_price")})
		_, args, kwargs := q.Deconstruct()
		if !reconstruct(args, kwargs).Equal(q) {
			t.Fatal("reconstruct_negated mismatch")
		}
	})

	t.Run("QTests/test_reconstruct_or", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}).Or(orm.Q(orm.KV{"price": orm.F("discounted_price")}))
		_, args, kwargs := q.Deconstruct()
		if !reconstruct(args, kwargs).Equal(q) {
			t.Fatal("reconstruct_or mismatch")
		}
	})

	t.Run("QTests/test_reconstruct_xor", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}).Xor(orm.Q(orm.KV{"price": orm.F("discounted_price")}))
		_, args, kwargs := q.Deconstruct()
		if !reconstruct(args, kwargs).Equal(q) {
			t.Fatal("reconstruct_xor mismatch")
		}
	})

	t.Run("QTests/test_reconstruct_and", func(t *testing.T) {
		q := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}).And(orm.Q(orm.KV{"price": orm.F("discounted_price")}))
		_, args, kwargs := q.Deconstruct()
		if !reconstruct(args, kwargs).Equal(q) {
			t.Fatal("reconstruct_and mismatch")
		}
	})

	t.Run("QTests/test_equal", func(t *testing.T) {
		if !orm.Q().Equal(orm.Q()) {
			t.Fatal("Q() != Q()")
		}
		if !orm.Q(orm.Predicate{Path: "pk__in", Value: []int{1, 2}}).Equal(orm.Q(orm.KV{"pk__in": []any{1, 2}})) {
			t.Fatal("Q(pk__in=[1,2]) equal mismatch")
		}
		if orm.Q(orm.KV{"name__iexact": orm.F("other_name")}).Equal(orm.Q(orm.KV{"name": orm.Lower(orm.F("other_name"))})) {
			t.Fatal("expected not equal")
		}
	})

	t.Run("QTests/test_hash", func(t *testing.T) {
		q1 := orm.Q(orm.Predicate{Path: "pk__in", Value: []int{1, 2}})
		q2 := orm.Q(orm.KV{"pk__in": []any{1, 2}})
		if q1.String() != q2.String() {
			t.Fatalf("String/hash representation mismatch: %q vs %q", q1.String(), q2.String())
		}
		q3 := orm.Q(orm.KV{"name__iexact": orm.F("other_name")})
		q4 := orm.Q(orm.KV{"name": orm.Lower(orm.F("other_name"))})
		if q3.String() == q4.String() {
			t.Fatal("expected distinct String representations")
		}
	})

	t.Run("QTests/test_flatten", func(t *testing.T) {
		q := orm.Q()
		if len(q.Flatten()) != 1 {
			t.Fatalf("expected 1 flattened node, got %d", len(q.Flatten()))
		}
		qNothing := orm.Q(&orm.NothingNode{})
		if len(qNothing.Flatten()) != 2 {
			t.Fatalf("expected 2 flattened items, got %d", len(qNothing.Flatten()))
		}
		qComplex := orm.Q(orm.NewExpressionWrapper(
			orm.Q(orm.NewRawSQL("id = 0", nil, orm.NewBooleanField(""))).
				Or(orm.Q(orm.KV{"price": orm.NewValue("4.55")})).
				Or(orm.Q(orm.KV{"name": orm.Lower(orm.F("category"))})),
			orm.NewBooleanField(""),
		))
		if len(qComplex.Flatten()) != 7 {
			t.Fatalf("expected 7 flattened items, got %d", len(qComplex.Flatten()))
		}
	})

	t.Run("QTests/test_create_helper", func(t *testing.T) {
		items := []orm.QItem{
			orm.Predicate{Path: "a", Value: 1},
			orm.Predicate{Path: "b", Value: 2},
			orm.Predicate{Path: "c", Value: 3},
		}
		for _, conn := range []types.Connector{types.AND, types.OR, types.XOR} {
			qCreated := orm.QCreate(items, conn, false)
			qDirect, err := orm.QWithOptions(conn, false, items...)
			ormtest.AssertNoError(t, err)
			if !qCreated.Equal(qDirect) {
				t.Fatalf("connector %s: QCreate != QWithOptions", conn)
			}
		}
	})

	t.Run("QTests/test_connector_validation", func(t *testing.T) {
		_, err := orm.QWithOptions(types.Connector("evil"), false)
		expected := "_connector must be one of 'AND', 'OR', 'XOR', or None."
		if err == nil || !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q, got %v", expected, err)
		}
	})

	t.Run("QTests/test_referenced_base_fields", func(t *testing.T) {
		assertSetEq := func(got map[string]struct{}, want ...string) {
			t.Helper()
			if len(got) != len(want) {
				t.Fatalf("set len mismatch: got %v, want %v", got, want)
			}
			for _, w := range want {
				if _, ok := got[w]; !ok {
					t.Fatalf("missing %q in %v", w, got)
				}
			}
		}
		assertSetEq(orm.Q(orm.KV{"field_1": 1}).And(orm.Q(orm.KV{"field_2": 1})).ReferencedBaseFields(), "field_1", "field_2")
		assertSetEq(orm.Q(orm.KV{"field_2": 1}).ReferencedBaseFields(), "field_2")
		assertSetEq(orm.Q(orm.KV{"field_7__lookup": true}).ReferencedBaseFields(), "field_7")
		assertSetEq(orm.Q(orm.KV{"field_7__joined_field__lookup": true}).ReferencedBaseFields(), "field_7")
		assertSetEq(orm.Q(orm.KV{"field_5": orm.F("field_6")}).ReferencedBaseFields(), "field_5", "field_6")
	})

	t.Run("QTests/test_replace_expressions", func(t *testing.T) {
		qNil := orm.Q(orm.KV{"timestamp__date__day": 25})
		if !qNil.ReplaceExpressions(map[string]orm.Expression{"timestamp": orm.NewValue(nil)}).Equal(qNil) {
			t.Fatal("expected unchanged Q when replacement is Value(nil)")
		}
		dtVal := orm.NewValue(time.Date(2025, 10, 23, 0, 0, 0, 0, time.UTC))
		repl := map[string]orm.Expression{"timestamp": dtVal}

		res1 := orm.Q(orm.KV{"timestamp__date__day": 13}).ReplaceExpressions(repl)
		if len(res1.Children) != 1 {
			t.Fatalf("expected 1 child, got %d", len(res1.Children))
		}
		if _, ok := res1.Children[0].(orm.Lookup); !ok {
			t.Fatalf("expected Lookup after ReplaceExpressions, got %T", res1.Children[0])
		}

		res2 := orm.Q(orm.KV{"timestamp": nil}).ReplaceExpressions(repl)
		if _, ok := res2.Children[0].(*orm.IsNullLookup); !ok {
			t.Fatalf("expected *IsNullLookup, got %T", res2.Children[0])
		}

		res3 := orm.Q(orm.KV{"timestamp__date__day__invalid": 25}).ReplaceExpressions(repl)
		if !res3.Equal(orm.Q(orm.KV{"timestamp__date__day__invalid": 25})) {
			t.Fatal("expected unchanged Q for invalid transform/lookup")
		}
	})

	// --- QCheckTests ---

	suite.RunTestCase("QCheckTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := orm.Q(orm.KV{"price__gt": 20})
		ok, err := q.Check(ctx, db, map[string]any{"price": 30})
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true for price=30")
		}
		ok, err = q.Check(ctx, db, map[string]any{"price": 10})
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected false for price=10")
		}
	})

	suite.RunTestCase("QCheckTests/test_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := orm.Q(orm.KV{"name": "test"})
		ok, err := q.Check(ctx, db, map[string]any{"name": orm.Lower(orm.NewValue("TeSt"))})
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true for Lower('TeSt') == 'test'")
		}
		ok, err = q.Check(ctx, db, map[string]any{"name": orm.NewValue("other")})
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected false for 'other' == 'test'")
		}
	})

	suite.RunTestCase("QCheckTests/test_missing_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := orm.Q(orm.KV{"description__startswith": "prefix"})
		_, err := q.Check(ctx, db, map[string]any{"name": "test"})
		if !errors.Is(err, dberr.ErrFieldError) || !strings.Contains(err.Error(), "Cannot resolve keyword 'description' into field.") {
			t.Fatalf("expected FieldError for missing field, got %v", err)
		}
	})

	suite.RunTestCase("QCheckTests/test_boolean_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		q := orm.Q(orm.NewExpressionWrapper(orm.Q(orm.KV{"price__gt": 20}), orm.NewBooleanField("")))
		ok, err := q.Check(ctx, db, map[string]any{"price": 25})
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true for price=25")
		}
		ok, err = q.Check(ctx, db, map[string]any{"price": orm.NewValue(10)})
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected false for price=10")
		}
	})

	suite.RunTestCase("QCheckTests/test_rawsql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ph := db.Backend().Operations().Placeholder(1)
		q := orm.Q(orm.NewRawSQL("price > "+ph, []any{20}, orm.NewBooleanField("")))
		ok, err := q.Check(ctx, db, map[string]any{"price": 10})
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true fallback on DB error for RawSQL")
		}
		// Ensure the connection/transaction remains usable (#35712).
		_, err = TagObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
	})
}
