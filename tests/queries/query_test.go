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

func TestQueryPackage(t *testing.T) {
	reg := newQueriesRegistry()
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: reg})

	t.Run("TestQuery/test_simple_query", func(t *testing.T) {
		query := orm.NewQuery(AuthorMeta)
		where, err := query.BuildWhere(orm.Q(orm.KV{"num__gt": 2}))
		ormtest.AssertNoError(t, err)
		lookup, ok := where.Children[0].(*orm.BuiltinLookup)
		if !ok || lookup.Name != "gt" {
			t.Fatalf("expected BuiltinLookup(gt), got %T(%v)", where.Children[0], where.Children[0])
		}
		if lookup.Rhs != 2 {
			t.Fatalf("expected Rhs=2, got %v", lookup.Rhs)
		}
		numField, _ := AuthorMeta.GetField("num")
		if col, ok := lookup.Lhs.(*orm.Col); !ok || col.Target != numField {
			t.Fatalf("expected Col targeting Author.num, got %v", lookup.Lhs)
		}
	})

	t.Run("TestQuery/test_non_alias_cols_query", func(t *testing.T) {
		query := orm.NewQuery(AuthorMeta)
		query.AliasCols = false
		where, err := query.BuildWhere(orm.Q(orm.KV{"num__gt": 2, "name__isnull": false}).Or(orm.Q(orm.KV{"num__lt": orm.F("id")})))
		ormtest.AssertNoError(t, err)
		if len(where.Children) != 2 {
			t.Fatalf("expected 2 children, got %d", len(where.Children))
		}
		sub := where.Children[0].(*orm.WhereNode)
		if len(sub.Children) != 2 {
			t.Fatalf("expected 2 sub-children, got %d", len(sub.Children))
		}
		nameIsNull := sub.Children[0].(*orm.IsNullLookup)
		if col := nameIsNull.Lhs.(*orm.Col); col.Alias != "" {
			t.Fatalf("expected empty alias, got %q", col.Alias)
		}
		numGt := sub.Children[1].(*orm.BuiltinLookup)
		if col := numGt.Lhs.(*orm.Col); col.Alias != "" {
			t.Fatalf("expected empty alias, got %q", col.Alias)
		}
		numLt := where.Children[1].(*orm.BuiltinLookup)
		if numLt.Name != "lt" {
			t.Fatalf("expected lt, got %q", numLt.Name)
		}
		if col := numLt.Lhs.(*orm.Col); col.Alias != "" {
			t.Fatalf("expected empty alias on lhs, got %q", col.Alias)
		}
		if col := numLt.Rhs.(*orm.Col); col.Alias != "" {
			t.Fatalf("expected empty alias on rhs, got %q", col.Alias)
		}
	})

	t.Run("TestQuery/test_complex_query", func(t *testing.T) {
		query := orm.NewQuery(AuthorMeta)
		where, err := query.BuildWhere(orm.Q(orm.KV{"num__gt": 2}).Or(orm.Q(orm.KV{"num__lt": 0})))
		ormtest.AssertNoError(t, err)
		if where.Connector != types.OR {
			t.Fatalf("expected OR connector, got %s", where.Connector)
		}
		numField, _ := AuthorMeta.GetField("num")
		l0 := where.Children[0].(*orm.BuiltinLookup)
		if l0.Name != "gt" || l0.Rhs != 2 || l0.Lhs.(*orm.Col).Target != numField {
			t.Fatalf("unexpected first lookup: %+v", l0)
		}
		l1 := where.Children[1].(*orm.BuiltinLookup)
		if l1.Name != "lt" || l1.Rhs != 0 || l1.Lhs.(*orm.Col).Target != numField {
			t.Fatalf("unexpected second lookup: %+v", l1)
		}
	})

	t.Run("TestQuery/test_multiple_fields", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		query.AliasCols = false
		where, err := query.BuildWhere(orm.Q(orm.KV{"modified__gt": orm.F("created")}))
		ormtest.AssertNoError(t, err)
		l := where.Children[0].(*orm.BuiltinLookup)
		if l.Name != "gt" {
			t.Fatalf("expected gt, got %q", l.Name)
		}
		lhs := l.Lhs.(*orm.Col)
		rhs := l.Rhs.(*orm.Col)
		createdField, _ := ItemMeta.GetField("created")
		modifiedField, _ := ItemMeta.GetField("modified")
		if lhs.Alias != "" || rhs.Alias != "" || lhs.Target != modifiedField || rhs.Target != createdField {
			t.Fatalf("unexpected lhs/rhs: %+v / %+v", lhs, rhs)
		}
	})

	t.Run("TestQuery/test_transform", func(t *testing.T) {
		query := orm.NewQuery(AuthorMeta)
		query.AliasCols = false
		where, err := query.BuildWhere(orm.Not(orm.KV{"name__lower": "foo"}))
		ormtest.AssertNoError(t, err)
		l := where.Children[0].(*orm.BuiltinLookup)
		if l.Name != "exact" {
			t.Fatalf("expected exact, got %q", l.Name)
		}
		tr := l.Lhs.(*orm.Transform)
		if tr.LookupName != "lower" {
			t.Fatalf("expected lower transform, got %q", tr.LookupName)
		}
		col := tr.Lhs.(*orm.Col)
		nameField, _ := AuthorMeta.GetField("name")
		if col.Alias != "" || col.Target != nameField {
			t.Fatalf("unexpected transform lhs col: %+v", col)
		}
	})

	t.Run("TestQuery/test_negated_nullable", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		where, err := query.BuildWhere(orm.Not(orm.KV{"modified__lt": time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC)}))
		ormtest.AssertNoError(t, err)
		if !where.Negated {
			t.Fatal("expected negated WhereNode")
		}
		modField, _ := ItemMeta.GetField("modified")
		l0 := where.Children[0].(*orm.BuiltinLookup)
		if l0.Name != "lt" || l0.Lhs.(*orm.Col).Target != modField {
			t.Fatalf("unexpected child[0]: %+v", l0)
		}
		l1 := where.Children[1].(*orm.IsNullLookup)
		if l1.Lhs.(*orm.Col).Target != modField {
			t.Fatalf("unexpected child[1]: %+v", l1)
		}
	})

	t.Run("TestQuery/test_foreign_key", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		_, err := query.BuildWhere(orm.Q(orm.KV{"creator__num__gt": 2}))
		if !errors.Is(err, dberr.ErrFieldError) || !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("expected FieldError for joined field, got %v", err)
		}
	})

	t.Run("TestQuery/test_foreign_key_f", func(t *testing.T) {
		query := orm.NewQuery(RankingMeta)
		_, err := query.BuildWhere(orm.Q(orm.KV{"rank__gt": orm.F("author__num")}))
		if !errors.Is(err, dberr.ErrFieldError) {
			t.Fatalf("expected FieldError for F with join, got %v", err)
		}
	})

	t.Run("TestQuery/test_foreign_key_exclusive", func(t *testing.T) {
		query := orm.NewQuery(ObjectCMeta)
		query.AliasCols = false
		where, err := query.BuildWhere(orm.Q(orm.KV{"objecta": nil}).Or(orm.Q(orm.KV{"objectb": nil})))
		ormtest.AssertNoError(t, err)
		objAField, _ := ObjectCMeta.GetField("objecta")
		objBField, _ := ObjectCMeta.GetField("objectb")
		aIsNull := where.Children[0].(*orm.IsNullLookup)
		bIsNull := where.Children[1].(*orm.IsNullLookup)
		if aIsNull.Lhs.(*orm.Col).Alias != "" || aIsNull.Lhs.(*orm.Col).Target != objAField {
			t.Fatalf("unexpected objecta isnull: %+v", aIsNull)
		}
		if bIsNull.Lhs.(*orm.Col).Alias != "" || bIsNull.Lhs.(*orm.Col).Target != objBField {
			t.Fatalf("unexpected objectb isnull: %+v", bIsNull)
		}
	})

	t.Run("TestQuery/test_clone_select_related", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		query.AddSelectRelated("creator")
		clone := query.Clone()
		clone.AddSelectRelated("note", "creator__extra")
		if len(query.SelectRelated) != 1 {
			t.Fatalf("expected original SelectRelated untouched, got %v", query.SelectRelated)
		}
		if _, ok := query.SelectRelated["creator"]; !ok {
			t.Fatalf("expected creator in original SelectRelated, got %v", query.SelectRelated)
		}
	})

	t.Run("TestQuery/test_iterable_lookup_value", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		where, err := query.BuildWhere(orm.Q(orm.KV{"name": []string{"a", "b"}}))
		ormtest.AssertNoError(t, err)
		exact := where.Children[0].(*orm.BuiltinLookup)
		if exact.Name != "exact" {
			t.Fatalf("expected exact lookup, got %q", exact.Name)
		}
	})

	t.Run("TestQuery/test_filter_conditional", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		f := orm.NewFunc("COALESCE", orm.NewValue(true), orm.NewValue(false))
		f.OutputField = orm.NewBooleanField("")
		where, err := query.BuildWhere(f)
		ormtest.AssertNoError(t, err)
		exact, ok := where.Children[0].(*orm.BuiltinLookup)
		if !ok || exact.Name != "exact" || exact.Rhs != true {
			t.Fatalf("expected Exact(Func, true), got %T(%+v)", where.Children[0], where.Children[0])
		}
		if _, ok := exact.Lhs.(*orm.Func); !ok {
			t.Fatalf("expected *orm.Func LHS, got %T", exact.Lhs)
		}
	})

	t.Run("TestQuery/test_filter_conditional_join", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		f := orm.NewFunc("LOWER", "note__note")
		f.OutputField = orm.NewBooleanField("")
		_, err := query.BuildWhere(f)
		if !errors.Is(err, dberr.ErrFieldError) || !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("expected FieldError for joined ref in Func, got %v", err)
		}
	})

	t.Run("TestQuery/test_filter_non_conditional", func(t *testing.T) {
		query := orm.NewQuery(ItemMeta)
		f := orm.NewFunc("LOWER", orm.NewValue("a"))
		f.OutputField = orm.NewCharField("")
		_, err := query.BuildWhere(f)
		if err == nil || !strings.Contains(err.Error(), "Cannot filter against a non-conditional expression.") {
			t.Fatalf("expected non-conditional expression error, got %v", err)
		}
	})

	// --- TestQueryNoModel ---

	suite.RunTestCase("TestQueryNoModel/test_rawsql_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		query := orm.NewQuery(nil)
		ph := db.Backend().Operations().Placeholder(1)
		sqlExpr := ph + " = 1"
		if db.Backend().Vendor() == "sqlite" {
			sqlExpr = "CASE WHEN " + sqlExpr + " THEN 1 ELSE 0 END"
		}
		query.AddAnnotation("_check", orm.NewRawSQL(sqlExpr, []any{1}, orm.NewBooleanField("")))
		sqlStr, args, err := orm.NewSQLCompiler(query, db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		var got any
		err = db.QueryRowContext(ctx, sqlStr, args...).Scan(&got)
		ormtest.AssertNoError(t, err)
		if got != int64(1) && got != true {
			t.Fatalf("expected 1/true, got %#v", got)
		}
	})

	suite.RunTestCase("TestQueryNoModel/test_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		query := orm.NewQuery(nil)
		query.AddAnnotation("_check", orm.NewExists(ItemObjects(db).All().RawQuery()))
		sqlStr, args, err := orm.NewSQLCompiler(query, db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		var got any
		err = db.QueryRowContext(ctx, sqlStr, args...).Scan(&got)
		ormtest.AssertNoError(t, err)
		if got != int64(0) && got != false {
			t.Fatalf("expected 0/false, got %#v", got)
		}
	})

	suite.RunTestCase("TestQueryNoModel/test_q_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() != "postgresql" {
			t.Skip("backend does not support boolean expr in select clause")
		}
		query := orm.NewQuery(nil)
		ph := db.Backend().Operations().Placeholder(1)
		check := orm.NewExpressionWrapper(
			orm.Q(orm.NewRawSQL(ph+" = 1", []any{1}, orm.NewBooleanField(""))).
				Or(orm.Q(orm.NewExists(ItemObjects(db).All().RawQuery()))),
			orm.NewBooleanField(""),
		)
		query.AddAnnotation("_check", check)
		sqlStr, args, err := orm.NewSQLCompiler(query, db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		var got bool
		err = db.QueryRowContext(ctx, sqlStr, args...).Scan(&got)
		ormtest.AssertNoError(t, err)
		if !got {
			t.Fatal("expected true")
		}
	})

	t.Run("TestQueryNoModel/test_names_to_path_field", func(t *testing.T) {
		query := orm.NewQuery(nil)
		query.AddAnnotation("value", orm.NewValue(true, orm.NewBooleanField("")))
		path, finalField, targets, names, err := query.NamesToPath([]string{"value"}, nil, true, true)
		ormtest.AssertNoError(t, err)
		if len(path) != 0 || finalField == nil || finalField.InternalType() != "BooleanField" || len(targets) != 1 || len(names) != 0 {
			t.Fatalf("unexpected NamesToPath result: path=%v final=%v targets=%v names=%v", path, finalField, targets, names)
		}
	})

	t.Run("TestQueryNoModel/test_names_to_path_field_error", func(t *testing.T) {
		query := orm.NewQuery(nil)
		_, _, _, _, err := query.NamesToPath([]string{"nonexistent"}, nil, true, true)
		if !errors.Is(err, dberr.ErrFieldError) || !strings.Contains(err.Error(), "Cannot resolve keyword 'nonexistent' into field.") {
			t.Fatalf("expected FieldError, got %v", err)
		}
	})

	t.Run("TestQueryNoModel/test_get_field_names_from_opts", func(t *testing.T) {
		if got := orm.GetFieldNamesFromOpts(nil); len(got) != 0 {
			t.Fatalf("expected empty set, got %v", got)
		}
	})

	// --- JoinPromoterTest ---

	t.Run("JoinPromoterTest/test_repr", func(t *testing.T) {
		jp := orm.NewJoinPromoter(types.AND, 3, true)
		expected := "JoinPromoter(connector='AND', num_children=3, negated=True)"
		if got := jp.String(); got != expected {
			t.Fatalf("got %q, want %q", got, expected)
		}
	})
}
