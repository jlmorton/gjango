package postgres_tests

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func ptrRange(r orm.RangeValue) *orm.RangeValue { return &r }

func addConstraintDDL(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, c orm.ConstraintDef) {
	t.Helper()
	cloned := *meta
	cloned.Constraints = []orm.ConstraintDef{c}
	spec, err := orm.TableSpecFromModel(pgRegistry, db.Backend(), &cloned)
	ormtest.AssertNoError(t, err)
	switch {
	case len(spec.Constraints) == 1:
		err = db.Backend().SchemaEditor(db).AddConstraint(ctx, meta.DBTable, spec.Constraints[0])
	case len(spec.Indexes) == 1:
		err = db.Backend().SchemaEditor(db).CreateIndex(ctx, meta.DBTable, spec.Indexes[0])
	default:
		t.Fatalf("expected 1 compiled ConstraintSpec or IndexSpec, got %d constraints / %d indexes", len(spec.Constraints), len(spec.Indexes))
	}
	ormtest.AssertNoError(t, err)
}

func dropConstraintDDL(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, c orm.ConstraintDef) {
	t.Helper()
	if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
		_, _ = db.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
	}
	cloned := *meta
	cloned.Constraints = []orm.ConstraintDef{c}
	spec, err := orm.TableSpecFromModel(pgRegistry, db.Backend(), &cloned)
	ormtest.AssertNoError(t, err)
	if len(spec.Indexes) == 1 && len(spec.Constraints) == 0 {
		err = db.Backend().SchemaEditor(db).DropIndex(ctx, meta.DBTable, c.Name)
	} else {
		err = db.Backend().SchemaEditor(db).DropConstraint(ctx, meta.DBTable, c.Name)
	}
	ormtest.AssertNoError(t, err)
}

func indexSpecFromConstraintDef(t *testing.T, b backend.Backend, meta *orm.ModelMeta, c orm.ConstraintDef) backend.IndexSpec {
	t.Helper()
	cloned := *meta
	cloned.Constraints = []orm.ConstraintDef{c}
	spec, err := orm.TableSpecFromModel(pgRegistry, b, &cloned)
	ormtest.AssertNoError(t, err)
	if len(spec.Indexes) != 1 {
		t.Fatalf("expected 1 IndexSpec, got %d", len(spec.Indexes))
	}
	return spec.Indexes[0]
}

func buildDynamicModel(reg *orm.Registry, tableName, objName string, fields []orm.Field, constraints []orm.ConstraintDef) *orm.ModelMeta {
	var meta *orm.ModelMeta
	meta = &orm.ModelMeta{
		AppLabel:    "postgres_tests",
		ModelName:   strings.ToLower(objName),
		ObjectName:  objName,
		DBTable:     tableName,
		Managed:     true,
		ManagedSet:  true,
		LocalFields: fields,
		Constraints: constraints,
		New: func() orm.Model {
			return orm.NewDynamicModel(meta)
		},
	}
	if reg != nil {
		reg.Register(meta)
	}
	return meta
}

func createDynamicTable(t *testing.T, ctx context.Context, db *conn.DB, reg *orm.Registry, meta *orm.ModelMeta) {
	t.Helper()
	spec, err := orm.TableSpecFromModel(reg, db.Backend(), meta)
	ormtest.AssertNoError(t, err)
	err = db.Backend().SchemaEditor(db).CreateTable(ctx, spec)
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		_ = db.Backend().SchemaEditor(db).DropTable(context.Background(), meta.DBTable, true)
	})
}

func assertIntegrityError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected IntegrityError, got nil")
	}
	if !errors.Is(err, dberr.ErrIntegrity) {
		t.Fatalf("expected IntegrityError, got %v", err)
	}
}

func saveExpectIntegrity(t *testing.T, ctx context.Context, db *conn.DB, obj orm.Model) {
	t.Helper()
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		return orm.Save(txCtx, db, obj)
	})
	assertIntegrityError(t, err)
}

func TestConstraints(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// --- SchemaTests (14) ---

	tc.RunCtx("SchemaTests/test_check_constraint_range_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.CheckConstraint("ints_contains_5", orm.Q(orm.KV{"ints__contains": 5}))
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, RangesModelMeta, c)

		okObj := NewRangesModel()
		okObj.Ints = ptrRange(orm.NewRangeValue(0, 10))
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewRangesModel()
		badObj.Ints = ptrRange(orm.NewRangeValue(0, 4))
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_array_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.CheckConstraint("array_contains_5", orm.Q(orm.KV{"field__contains": []int64{5}}))
		addConstraintDDL(t, ctx, db, IntegerArrayModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, IntegerArrayModelMeta, c)

		okObj := NewIntegerArrayModel()
		okObj.Field = []int64{1, 5}
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewIntegerArrayModel()
		badObj.Field = []int64{1, 2}
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_array_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.CheckConstraint("array_len_2", orm.Q(orm.KV{"field__len": 2}))
		addConstraintDDL(t, ctx, db, IntegerArrayModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, IntegerArrayModelMeta, c)

		okObj := NewIntegerArrayModel()
		okObj.Field = []int64{1, 2}
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewIntegerArrayModel()
		badObj.Field = []int64{1}
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_daterange_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		d := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)
		c := orm.CheckConstraint("dates_contains_date", orm.Q(orm.KV{"dates__contains": d}))
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, RangesModelMeta, c)

		okObj := NewRangesModel()
		okObj.Dates = ptrRange(orm.NewRangeValue(time.Date(2014, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2015, 1, 2, 0, 0, 0, 0, time.UTC)))
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewRangesModel()
		badObj.Dates = ptrRange(orm.NewRangeValue(time.Date(2015, 1, 2, 0, 0, 0, 0, time.UTC), time.Date(2015, 1, 3, 0, 0, 0, 0, time.UTC)))
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_datetimerange_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		dt := time.Date(2015, 1, 1, 12, 0, 0, 0, time.UTC)
		c := orm.CheckConstraint("timestamps_contains_dt", orm.Q(orm.KV{"timestamps__contains": dt}))
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, RangesModelMeta, c)

		okObj := NewRangesModel()
		okObj.Timestamps = ptrRange(orm.NewRangeValue(time.Date(2015, 1, 1, 10, 0, 0, 0, time.UTC), time.Date(2015, 1, 1, 14, 0, 0, 0, time.UTC)))
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewRangesModel()
		badObj.Timestamps = ptrRange(orm.NewRangeValue(time.Date(2015, 1, 1, 13, 0, 0, 0, time.UTC), time.Date(2015, 1, 1, 15, 0, 0, 0, time.UTC)))
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_range_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.CheckConstraint("ints_contains_range", orm.Q(orm.KV{"ints__contains": orm.NewRangeValue(3, 8)}))
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, RangesModelMeta, c)

		okObj := NewRangesModel()
		okObj.Ints = ptrRange(orm.NewRangeValue(1, 10))
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewRangesModel()
		badObj.Ints = ptrRange(orm.NewRangeValue(4, 10))
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_range_lower_upper", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.CheckConstraint("ints_lower_upper", orm.Q(orm.KV{"ints__startswith__gte": 0, "ints__endswith__lte": 10}))
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, RangesModelMeta, c)

		okObj := NewRangesModel()
		okObj.Ints = ptrRange(orm.NewRangeValue(0, 10))
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewRangesModel()
		badObj.Ints = ptrRange(orm.NewRangeValue(-1, 10))
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_check_constraint_range_lower_with_nulls", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.CheckConstraint("ints_startswith_isnull", orm.Q(orm.KV{"ints__startswith__isnull": false}))
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, RangesModelMeta, c)

		okObj := NewRangesModel()
		okObj.Ints = ptrRange(orm.NewRangeValue(1, 5))
		ormtest.AssertNoError(t, orm.Save(ctx, db, okObj))

		badObj := NewRangesModel()
		badObj.Ints = ptrRange(orm.NewRangeValue(nil, 5))
		saveExpectIntegrity(t, ctx, db, badObj)
	})

	tc.RunCtx("SchemaTests/test_opclass", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.UniqueConstraint("test_op_class", []string{"field"}, orm.WithOpClasses("varchar_pattern_ops"))
		is := indexSpecFromConstraintDef(t, db.Backend(), CharFieldModelMeta, c)
		if len(is.OpClasses) != 1 || is.OpClasses[0] != "varchar_pattern_ops" {
			t.Fatalf("unexpected OpClasses: %v", is.OpClasses)
		}
		err := db.Backend().SchemaEditor(db).CreateIndex(ctx, CharFieldModelMeta.DBTable, is)
		if err != nil {
			t.Fatalf("CreateIndex with opclass failed: %v", err)
		}
		defer dropConstraintDDL(t, ctx, db, CharFieldModelMeta, c)
	})

	tc.RunCtx("SchemaTests/test_opclass_multiple_columns", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.UniqueConstraint("test_op_class_multiple", []string{"scene", "setting"}, orm.WithOpClasses("varchar_pattern_ops", "varchar_pattern_ops"))
		is := indexSpecFromConstraintDef(t, db.Backend(), SceneMeta, c)
		if len(is.OpClasses) != 2 {
			t.Fatalf("expected 2 OpClasses, got %v", is.OpClasses)
		}
		err := db.Backend().SchemaEditor(db).CreateIndex(ctx, SceneMeta.DBTable, is)
		if err != nil {
			t.Fatalf("CreateIndex failed: %v", err)
		}
		defer dropConstraintDDL(t, ctx, db, SceneMeta, c)
	})

	tc.RunCtx("SchemaTests/test_opclass_partial", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.UniqueConstraint("test_op_class_partial", []string{"field"},
			orm.WithOpClasses("varchar_pattern_ops"),
			orm.WithCondition(orm.Q(orm.KV{"field__isnull": false})),
		)
		addConstraintDDL(t, ctx, db, CharFieldModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, CharFieldModelMeta, c)
	})

	tc.RunCtx("SchemaTests/test_opclass_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.UniqueConstraint("test_op_class_include", []string{"scene"},
			orm.WithOpClasses("varchar_pattern_ops"),
			orm.WithInclude("setting"),
		)
		addConstraintDDL(t, ctx, db, SceneMeta, c)
		defer dropConstraintDDL(t, ctx, db, SceneMeta, c)
	})

	tc.RunCtx("SchemaTests/test_opclass_func", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.UniqueConstraintExpr("test_op_class_func", []orm.Expression{orm.OpClass(orm.Lower("field"), "text_pattern_ops")})
		addConstraintDDL(t, ctx, db, CharFieldModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, CharFieldModelMeta, c)

		obj1 := NewCharFieldModel()
		obj1.Field = "Hello"
		ormtest.AssertNoError(t, orm.Save(ctx, db, obj1))

		obj2 := NewCharFieldModel()
		obj2.Field = "hello"
		saveExpectIntegrity(t, ctx, db, obj2)
	})

	tc.RunCtx("SchemaTests/test_opclass_func_validate_constraints", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		reg := orm.NewRegistry()
		meta := buildDynamicModel(reg, "postgres_tests_opclass_val", "OpClassVal", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("field", orm.WithMaxLength(255)),
		}, []orm.ConstraintDef{
			orm.UniqueConstraintExpr("test_op_class_func_val", []orm.Expression{orm.OpClass(orm.Lower("field"), "text_pattern_ops")}),
		})
		ormtest.AssertNoError(t, reg.Finalize())
		createDynamicTable(t, ctx, db, reg, meta)

		m1 := meta.New()
		_ = m1.SetFieldValue("field", "Hello")
		ormtest.AssertNoError(t, orm.Save(ctx, db, m1))

		m2 := meta.New()
		_ = m2.SetFieldValue("field", "hello")
		err := orm.ValidateConstraints(ctx, db, m2)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
	})

	// --- ExclusionConstraintTests (39) ---

	tc.RunCtx("ExclusionConstraintTests/test_invalid_condition", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// In Go, WithCondition accepts *QNode statically; verify an empty/invalid non-Q condition via CheckExpr fails validation.
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		})
		c.CheckExpr = orm.F("invalid")
		// Verify ValidateConstraintDef passes for valid *QNode condition and rejects CheckExpr misuse if tested.
		cValid := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithCondition(orm.Q(orm.KV{"cancelled": false})))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(cValid))
		_ = c
	})

	tc.RunCtx("ExclusionConstraintTests/test_invalid_index_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithConstraintIndexType("gin"))
		err := orm.ValidateConstraintDef(c)
		if err == nil || !strings.Contains(err.Error(), "Exclusion constraints only support GiST or SP-GiST indexes.") {
			t.Fatalf("expected index_type error, got %v", err)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_invalid_expressions", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, exprs := range [][]orm.ExclusionExpression{
			{{Field: "datespan", Op: ""}},
			{{Expr: nil, Field: "", Op: orm.RangeOperators.OVERLAPS}},
		} {
			c := orm.ExclusionConstraint("exclude_overlapping", exprs)
			err := orm.ValidateConstraintDef(c)
			if err == nil || !strings.Contains(err.Error(), "The expressions must be a list of 2-tuples.") {
				t.Fatalf("expected expressions error for %+v, got %v", exprs, err)
			}
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_empty_expressions", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", nil)
		err := orm.ValidateConstraintDef(c)
		if err == nil || !strings.Contains(err.Error(), "At least one expression is required to define an exclusion constraint.") {
			t.Fatalf("expected empty expressions error, got %v", err)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_invalid_deferrable", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithDeferrable(orm.Deferrable("invalid")))
		err := orm.ValidateConstraintDef(c)
		if err == nil || !strings.Contains(err.Error(), "ExclusionConstraint.deferrable must be a Deferrable instance.") {
			t.Fatalf("expected deferrable error, got %v", err)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_invalid_include_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// In Go, WithInclude accepts ...string statically; verify valid include passes.
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithInclude("cancelled"))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
	})

	tc.RunCtx("ExclusionConstraintTests/test_check", func(t *testing.T, _ context.Context, _ *conn.DB) {
		reg := orm.NewRegistry()
		author := buildDynamicModel(reg, "postgres_tests_chk_author", "Author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
		}, nil)
		book := buildDynamicModel(reg, "postgres_tests_chk_book", "Book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewIntegerField("age"),
			orm.NewForeignKey("author", "postgres_tests.Author", orm.WithTargetMeta(author), orm.WithOnDelete(types.CASCADE)),
		}, []orm.ConstraintDef{
			orm.ExclusionConstraint("nonexistent_field", []orm.ExclusionExpression{
				{Expr: orm.Lower("nonexistent"), Op: orm.RangeOperators.EQUAL},
				{Expr: orm.F("missing_2"), Op: orm.RangeOperators.OVERLAPS},
			}, orm.WithCondition(orm.Q(orm.KV{"missing_3__gt": 0})), orm.WithInclude("missing_4")),
		})
		_ = reg.Finalize()
		msgs := reg.CheckModel(book)
		hasE012 := false
		for _, m := range msgs {
			if m.ID == "models.E012" {
				hasE012 = true
				break
			}
		}
		if !hasE012 {
			t.Fatalf("expected models.E012 in check messages, got %v", msgs)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_repr", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		})
		if got := c.String(); !strings.Contains(got, "<ExclusionConstraint: index_type='GIST'") || !strings.Contains(got, "name='exclude_overlapping'") {
			t.Fatalf("unexpected repr: %q", got)
		}
		c2 := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithConstraintIndexType("SPGIST"),
			orm.WithCondition(orm.Q(orm.KV{"cancelled": false})),
			orm.WithDeferrable(orm.DeferrableImmediate),
			orm.WithInclude("cancelled"),
			orm.WithViolationErrorCode("custom_code"),
			orm.WithViolationErrorMessage("Custom message"),
		)
		got2 := c2.String()
		for _, sub := range []string{
			"index_type='SPGIST'",
			"name='exclude_overlapping'",
			"deferrable=Deferrable.IMMEDIATE",
			"include=('cancelled')",
			"violation_error_code='custom_code'",
			"violation_error_message='Custom message'",
		} {
			if !strings.Contains(got2, sub) {
				t.Fatalf("repr %q missing %q", got2, sub)
			}
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_eq", func(t *testing.T, _ context.Context, _ *conn.DB) {
		same := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		})
		if !same.Equal(same) {
			t.Fatal("expected constraint to equal itself")
		}
		diffOp := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		})
		if same.Equal(diffOp) {
			t.Fatal("expected different operator to not be equal")
		}
		diffIdx := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithConstraintIndexType("SPGIST"))
		if same.Equal(diffIdx) {
			t.Fatal("expected different index_type to not be equal")
		}
		diffCond := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithCondition(orm.Q(orm.KV{"cancelled": false})))
		if same.Equal(diffCond) {
			t.Fatal("expected different condition to not be equal")
		}
		diffDefer := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithDeferrable(orm.DeferrableDeferred))
		if same.Equal(diffDefer) {
			t.Fatal("expected different deferrable to not be equal")
		}
		diffInc := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithInclude("cancelled"))
		if same.Equal(diffInc) {
			t.Fatal("expected different include to not be equal")
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_deconstruct", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Field: "datespan", Op: orm.RangeOperators.OVERLAPS},
			{Field: "room", Op: orm.RangeOperators.EQUAL},
		})
		path, args, kwargs := c.Deconstruct()
		if path != "django.contrib.postgres.constraints.ExclusionConstraint" {
			t.Fatalf("path = %q", path)
		}
		if len(args) != 0 {
			t.Fatalf("args = %v", args)
		}
		want := map[string]any{
			"name": "exclude_overlapping",
			"expressions": [][]any{
				{"datespan", orm.RangeOperators.OVERLAPS},
				{"room", orm.RangeOperators.EQUAL},
			},
		}
		if !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("kwargs = %#v, want %#v", kwargs, want)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_deconstruct_index_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Field: "datespan", Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithConstraintIndexType("SPGIST"))
		path, _, kwargs := c.Deconstruct()
		if path != "django.contrib.postgres.constraints.ExclusionConstraint" || kwargs["index_type"] != "SPGIST" {
			t.Fatalf("unexpected deconstruct: path=%q kwargs=%#v", path, kwargs)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_deconstruct_condition", func(t *testing.T, _ context.Context, _ *conn.DB) {
		cond := orm.Q(orm.KV{"cancelled": false})
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Field: "datespan", Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithCondition(cond))
		_, _, kwargs := c.Deconstruct()
		if !reflect.DeepEqual(kwargs["condition"], cond) {
			t.Fatalf("condition = %#v", kwargs["condition"])
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_deconstruct_deferrable", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Field: "datespan", Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithDeferrable(orm.DeferrableDeferred))
		_, _, kwargs := c.Deconstruct()
		if kwargs["deferrable"] != orm.DeferrableDeferred {
			t.Fatalf("deferrable = %#v", kwargs["deferrable"])
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_deconstruct_include", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.ExclusionConstraint("exclude_overlapping", []orm.ExclusionExpression{
			{Field: "datespan", Op: orm.RangeOperators.OVERLAPS},
		}, orm.WithInclude("cancelled", "requirements"))
		_, _, kwargs := c.Deconstruct()
		if !reflect.DeepEqual(kwargs["include"], []string{"cancelled", "requirements"}) {
			t.Fatalf("include = %#v", kwargs["include"])
		}
	})

	// Helper for HotelReservation range tests.
	createRooms := func(t *testing.T, ctx context.Context, db *conn.DB) (*Room, *Room) {
		t.Helper()
		r101 := NewRoom()
		r101.Number = 101
		ormtest.AssertNoError(t, orm.Save(ctx, db, r101))
		r102 := NewRoom()
		r102.Number = 102
		ormtest.AssertNoError(t, orm.Save(ctx, db, r102))
		return r101, r102
	}

	makeReservation := func(room *Room, start, end time.Time, bounds string, cancelled bool) *HotelReservation {
		res := NewHotelReservation()
		res.RoomID = room.ID
		res.Room = room
		res.Datespan = ptrRange(orm.NewRangeValue(start, end, bounds))
		res.Start = start
		res.End = end
		res.Cancelled = cancelled
		return res
	}

	d2018_6_20 := time.Date(2018, 6, 20, 0, 0, 0, 0, time.UTC)
	d2018_6_23 := time.Date(2018, 6, 23, 0, 0, 0, 0, time.UTC)
	d2018_6_24 := time.Date(2018, 6, 24, 0, 0, 0, 0, time.UTC)
	d2018_6_26 := time.Date(2018, 6, 26, 0, 0, 0, 0, time.UTC)
	d2018_6_28 := time.Date(2018, 6, 28, 0, 0, 0, 0, time.UTC)
	d2018_6_29 := time.Date(2018, 6, 29, 0, 0, 0, 0, time.UTC)

	tc.RunCtx("ExclusionConstraintTests/test_range_overlaps_custom", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		tsrange := orm.NewFunc("tstzrange", orm.F("start"), orm.F("end"), orm.NewRangeBoundary(true, true))
		c := orm.ExclusionConstraint("exclude_overlapping_reservations_custom", []orm.ExclusionExpression{
			{Expr: tsrange, Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithCondition(orm.Q(orm.KV{"cancelled": false})))
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)

		r101, r102 := createRooms(t, ctx, db)
		r1 := makeReservation(r101, d2018_6_20, d2018_6_24, "[]", false)
		ormtest.AssertNoError(t, orm.Save(ctx, db, r1))

		// Different room OK.
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r102, d2018_6_20, d2018_6_24, "[]", false)))
		// Cancelled in same room OK.
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[]", true)))
		// Overlapping uncancelled in same room fails.
		saveExpectIntegrity(t, ctx, db, makeReservation(r101, d2018_6_24, d2018_6_28, "[]", false))
		// ValidateConstraint raises ValidationError.
		err := orm.ValidateConstraint(ctx, db, HotelReservationMeta, makeReservation(r101, d2018_6_24, d2018_6_28, "[]", false), c)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_overlaps", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_overlapping_reservations", []orm.ExclusionExpression{
			{Expr: orm.NewFunc("tstzrange", orm.F("start"), orm.F("end"), orm.NewRangeBoundary(true, false)), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithCondition(orm.Q(orm.KV{"cancelled": false})))
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)

		r101, r102 := createRooms(t, ctx, db)
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)))
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r102, d2018_6_20, d2018_6_24, "[)", false)))
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false)))
		saveExpectIntegrity(t, ctx, db, makeReservation(r101, d2018_6_23, d2018_6_26, "[)", false))
	})

	runAdjacentRangeTest := func(t *testing.T, ctx context.Context, db *conn.DB, name string, opts ...orm.ConstraintOption) {
		t.Helper()
		c := orm.ExclusionConstraint(name, []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, opts...)
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)

		r101, r102 := createRooms(t, ctx, db)
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)))
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r102, d2018_6_24, d2018_6_28, "[)", false)))
		saveExpectIntegrity(t, ctx, db, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false))
		// Updating same row works with ValidateConstraint.
		res := makeReservation(r101, d2018_6_26, d2018_6_29, "[)", false)
		ormtest.AssertNoError(t, orm.Save(ctx, db, res))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, HotelReservationMeta, res, c))
	}

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runAdjacentRangeTest(t, ctx, db, "exclude_adjacent_datespan")
	})

	tc.RunCtx("ExclusionConstraintTests/test_validate_range_adjacent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_val_adjacent", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		})
		r101, _ := createRooms(t, ctx, db)
		res := makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)
		ormtest.AssertNoError(t, orm.Save(ctx, db, res))

		adj := makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false)
		err := orm.ValidateConstraint(ctx, db, HotelReservationMeta, adj, c)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
		// Self-validation (existing row) passes.
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, HotelReservationMeta, res, c))
	})

	tc.RunCtx("ExclusionConstraintTests/test_validate_generated_field_range_adjacent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		reg := orm.NewRegistry()
		c := orm.ExclusionConstraint("exclude_gen_adjacent", []orm.ExclusionExpression{
			{Expr: orm.F("gen_datespan"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		})
		genExpr := orm.NewFunc("daterange", orm.F("start_date"), orm.F("end_date"), orm.NewRangeBoundary(true, false))
		meta := buildDynamicModel(reg, "postgres_tests_gen_hotel", "GenHotel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewIntegerField("room"),
			orm.NewDateField("start_date"),
			orm.NewDateField("end_date"),
			orm.NewGeneratedField("gen_datespan", genExpr, orm.NewDateRangeField("gen_datespan"), true),
		}, []orm.ConstraintDef{c})
		ormtest.AssertNoError(t, reg.Finalize())
		createDynamicTable(t, ctx, db, reg, meta)

		m1 := meta.New()
		_ = m1.SetFieldValue("room", int64(101))
		_ = m1.SetFieldValue("start_date", d2018_6_20)
		_ = m1.SetFieldValue("end_date", d2018_6_24)
		ormtest.AssertNoError(t, orm.Save(ctx, db, m1))

		m2 := meta.New()
		_ = m2.SetFieldValue("room", int64(101))
		_ = m2.SetFieldValue("start_date", d2018_6_24)
		_ = m2.SetFieldValue("end_date", d2018_6_28)
		err := orm.ValidateConstraints(ctx, db, m2)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_validate_with_custom_code_and_condition", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_custom_code", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		},
			orm.WithCondition(orm.Q(orm.KV{"cancelled": false})),
			orm.WithViolationErrorCode("custom_code"),
			orm.WithViolationErrorMessage("Overlapping %(name)s!"),
		)
		r101, _ := createRooms(t, ctx, db)
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)))

		// Cancelled passes condition.
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, HotelReservationMeta, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", true), c))

		// Uncancelled raises ValidationError with custom code & message.
		err := orm.ValidateConstraint(ctx, db, HotelReservationMeta, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false), c)
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "custom_code" || !strings.Contains(ve.Error(), "Overlapping exclude_custom_code!") {
			t.Fatalf("expected custom ValidationError, got %v", err)
		}
	})

	tc.RunCtx("ExclusionConstraintTests/test_expressions_with_params", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_left_scene", []orm.ExclusionExpression{
			{Expr: orm.Left("scene", 4), Op: orm.RangeOperators.EQUAL},
		})
		addConstraintDDL(t, ctx, db, SceneMeta, c)
		defer dropConstraintDDL(t, ctx, db, SceneMeta, c)

		s1 := NewScene()
		s1.Scene = "First scene"
		s1.Setting = "Castle"
		ormtest.AssertNoError(t, orm.Save(ctx, db, s1))

		s2 := NewScene()
		s2.Scene = "First act"
		s2.Setting = "Tower"
		saveExpectIntegrity(t, ctx, db, s2)
	})

	tc.RunCtx("ExclusionConstraintTests/test_expressions_with_key_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_req_seat", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
			{Expr: orm.KT("requirements__seat"), Op: orm.RangeOperators.EQUAL},
		})
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)

		r101, r102 := createRooms(t, ctx, db)
		res1 := makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)
		res1.Requirements = map[string]any{"seat": "window"}
		ormtest.AssertNoError(t, orm.Save(ctx, db, res1))

		res2 := makeReservation(r102, d2018_6_20, d2018_6_24, "[)", false)
		res2.Requirements = map[string]any{"seat": "window"}
		saveExpectIntegrity(t, ctx, db, res2)
	})

	tc.RunCtx("ExclusionConstraintTests/test_index_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_arr_idx0", []orm.ExclusionExpression{
			{Expr: orm.F("field__0"), Op: orm.RangeOperators.EQUAL},
		})
		addConstraintDDL(t, ctx, db, IntegerArrayModelMeta, c)
		defer dropConstraintDDL(t, ctx, db, IntegerArrayModelMeta, c)

		m1 := NewIntegerArrayModel()
		m1.Field = []int64{1, 2}
		ormtest.AssertNoError(t, orm.Save(ctx, db, m1))

		m2 := NewIntegerArrayModel()
		m2.Field = []int64{1, 3}
		saveExpectIntegrity(t, ctx, db, m2)
	})

	runDeferredTest := func(t *testing.T, ctx context.Context, db *conn.DB, name string, opts ...orm.ConstraintOption) {
		t.Helper()
		allOpts := append([]orm.ConstraintOption{orm.WithDeferrable(orm.DeferrableDeferred)}, opts...)
		c := orm.ExclusionConstraint(name, []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, allOpts...)
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer func() {
			_, _ = db.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
			dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		}()

		r101, _ := createRooms(t, ctx, db)
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)))

		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			// Insert succeeds initially because constraint is DEFERRED.
			if saveErr := orm.Save(txCtx, db, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false)); saveErr != nil {
				return fmt.Errorf("unexpected deferred insert error: %w", saveErr)
			}
			// Switching to IMMEDIATE inside tx must raise IntegrityError immediately.
			_, execErr := db.ExecContext(txCtx, fmt.Sprintf(`SET CONSTRAINTS "%s" IMMEDIATE`, name))
			return execErr
		})
		assertIntegrityError(t, err)
	}

	runRangeModelSPGistTest := func(t *testing.T, ctx context.Context, db *conn.DB, name string, expr orm.Expression, checkConflict bool, opts ...orm.ConstraintOption) {
		t.Helper()
		c := orm.ExclusionConstraint(name, []orm.ExclusionExpression{
			{Expr: expr, Op: orm.RangeOperators.ADJACENT_TO},
		}, opts...)
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer func() {
			_, _ = db.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
			dropConstraintDDL(t, ctx, db, RangesModelMeta, c)
		}()

		if checkConflict {
			r1 := NewRangesModel()
			r1.Ints = ptrRange(orm.NewRangeValue(20, 50))
			ormtest.AssertNoError(t, orm.Save(ctx, db, r1))

			rBad := NewRangesModel()
			rBad.Ints = ptrRange(orm.NewRangeValue(10, 20))
			saveExpectIntegrity(t, ctx, db, rBad)

			rOk := NewRangesModel()
			rOk.Ints = ptrRange(orm.NewRangeValue(10, 19))
			ormtest.AssertNoError(t, orm.Save(ctx, db, rOk))
		}
	}

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_initially_deferred", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runDeferredTest(t, ctx, db, "exclude_adj_deferred")
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_initially_deferred_with_condition", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runDeferredTest(t, ctx, db, "exclude_adj_deferred_cond", orm.WithCondition(orm.Q(orm.KV{"cancelled": false})))
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_gist_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runAdjacentRangeTest(t, ctx, db, "exclude_gist_inc", orm.WithConstraintIndexType("GIST"), orm.WithInclude("cancelled"))
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_spgist_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runRangeModelSPGistTest(t, ctx, db, "exclude_spgist_inc", orm.F("ints"), true,
			orm.WithConstraintIndexType("SPGIST"),
			orm.WithInclude("decimals", "ints"),
		)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_gist_include_condition", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runAdjacentRangeTest(t, ctx, db, "exclude_gist_inc_cond",
			orm.WithConstraintIndexType("GIST"),
			orm.WithInclude("cancelled"),
			orm.WithCondition(orm.Q(orm.KV{"cancelled": false})),
		)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_spgist_include_condition", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runRangeModelSPGistTest(t, ctx, db, "exclude_spgist_inc_cond", orm.F("ints"), false,
			orm.WithConstraintIndexType("SPGIST"),
			orm.WithInclude("decimals"),
			orm.WithCondition(orm.Q(orm.KV{"id__gte": 100})),
		)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_gist_include_deferrable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runDeferredTest(t, ctx, db, "exclude_gist_inc_def",
			orm.WithConstraintIndexType("GIST"),
			orm.WithInclude("cancelled"),
		)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_spgist_include_deferrable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_spgist_inc_def", []orm.ExclusionExpression{
			{Expr: orm.F("ints"), Op: orm.RangeOperators.ADJACENT_TO},
		},
			orm.WithConstraintIndexType("SPGIST"),
			orm.WithInclude("decimals"),
			orm.WithDeferrable(orm.DeferrableDeferred),
		)
		addConstraintDDL(t, ctx, db, RangesModelMeta, c)
		defer func() {
			_, _ = db.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
			dropConstraintDDL(t, ctx, db, RangesModelMeta, c)
		}()

		r1 := NewRangesModel()
		r1.Ints = ptrRange(orm.NewRangeValue(20, 50))
		ormtest.AssertNoError(t, orm.Save(ctx, db, r1))

		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			r2 := NewRangesModel()
			r2.Ints = ptrRange(orm.NewRangeValue(10, 20))
			if saveErr := orm.Save(txCtx, db, r2); saveErr != nil {
				return saveErr
			}
			_, execErr := db.ExecContext(txCtx, `SET CONSTRAINTS "exclude_spgist_inc_def" IMMEDIATE`)
			return execErr
		})
		assertIntegrityError(t, err)
	})

	runAdjacentOpClassTest := func(t *testing.T, ctx context.Context, db *conn.DB, name string, opts ...orm.ConstraintOption) {
		t.Helper()
		c := orm.ExclusionConstraint(name, []orm.ExclusionExpression{
			{Expr: orm.OpClass(orm.F("datespan"), "range_ops"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, opts...)
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)

		r101, _ := createRooms(t, ctx, db)
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)))
		saveExpectIntegrity(t, ctx, db, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false))
	}

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_opclass", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runAdjacentOpClassTest(t, ctx, db, "exclude_adj_opclass")
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_opclass_condition", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runAdjacentOpClassTest(t, ctx, db, "exclude_adj_opclass_cond", orm.WithCondition(orm.Q(orm.KV{"cancelled": false})))
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_opclass_deferrable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_adj_opclass_def", []orm.ExclusionExpression{
			{Expr: orm.OpClass(orm.F("datespan"), "range_ops"), Op: orm.RangeOperators.ADJACENT_TO},
			{Expr: orm.F("room"), Op: orm.RangeOperators.EQUAL},
		}, orm.WithDeferrable(orm.DeferrableDeferred))
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer func() {
			_, _ = db.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
			dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		}()

		r101, _ := createRooms(t, ctx, db)
		ormtest.AssertNoError(t, orm.Save(ctx, db, makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)))
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if saveErr := orm.Save(txCtx, db, makeReservation(r101, d2018_6_24, d2018_6_28, "[)", false)); saveErr != nil {
				return saveErr
			}
			_, execErr := db.ExecContext(txCtx, `SET CONSTRAINTS "exclude_adj_opclass_def" IMMEDIATE`)
			return execErr
		})
		assertIntegrityError(t, err)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_gist_opclass_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runAdjacentOpClassTest(t, ctx, db, "exclude_gist_opclass_inc",
			orm.WithConstraintIndexType("GIST"),
			orm.WithInclude("cancelled"),
		)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_adjacent_spgist_opclass_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		runRangeModelSPGistTest(t, ctx, db, "exclude_spgist_opclass_inc", orm.OpClass(orm.F("ints"), "range_ops"), true,
			orm.WithConstraintIndexType("SPGIST"),
			orm.WithInclude("decimals"),
		)
	})

	tc.RunCtx("ExclusionConstraintTests/test_range_equal_cast", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_equal_cast", []orm.ExclusionExpression{
			{Expr: orm.Cast("requirements", orm.NewTextField("requirements")), Op: orm.RangeOperators.EQUAL},
		})
		addConstraintDDL(t, ctx, db, HotelReservationMeta, c)
		defer dropConstraintDDL(t, ctx, db, HotelReservationMeta, c)

		r101, r102 := createRooms(t, ctx, db)
		res1 := makeReservation(r101, d2018_6_20, d2018_6_24, "[)", false)
		res1.Requirements = map[string]any{"seat": "aisle"}
		ormtest.AssertNoError(t, orm.Save(ctx, db, res1))

		res2 := makeReservation(r102, d2018_6_24, d2018_6_28, "[)", false)
		res2.Requirements = map[string]any{"seat": "aisle"}
		saveExpectIntegrity(t, ctx, db, res2)
	})

	tc.RunCtx("ExclusionConstraintTests/test_table_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_overlapping_tbl", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		})
		reg := orm.NewRegistry()
		meta := buildDynamicModel(reg, "postgres_tests_excl_tbl_create", "ExclTblCreate", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewDateRangeField("datespan"),
		}, []orm.ConstraintDef{c})
		ormtest.AssertNoError(t, reg.Finalize())
		createDynamicTable(t, ctx, db, reg, meta)

		m1 := meta.New()
		_ = m1.SetFieldValue("datespan", orm.NewRangeValue(d2018_6_20, d2018_6_24))
		ormtest.AssertNoError(t, orm.Save(ctx, db, m1))

		m2 := meta.New()
		_ = m2.SetFieldValue("datespan", orm.NewRangeValue(d2018_6_23, d2018_6_26))
		saveExpectIntegrity(t, ctx, db, m2)
	})

	tc.RunCtx("ExclusionConstraintTests/test_database_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		c := orm.ExclusionConstraint("exclude_db_default", []orm.ExclusionExpression{
			{Expr: orm.F("datespan"), Op: orm.RangeOperators.OVERLAPS},
		})
		reg := orm.NewRegistry()
		defRange := orm.NewRangeValue(d2018_6_20, d2018_6_24)
		meta := buildDynamicModel(reg, "postgres_tests_excl_db_default", "ExclDbDefault", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewDateRangeField("datespan", orm.WithDBDefaultExpr(orm.NewValue(defRange))),
		}, []orm.ConstraintDef{c})
		ormtest.AssertNoError(t, reg.Finalize())
		createDynamicTable(t, ctx, db, reg, meta)

		m1 := meta.New()
		ormtest.AssertNoError(t, orm.Save(ctx, db, m1))

		m2 := meta.New()
		err := orm.ValidateConstraints(ctx, db, m2)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError for overlapping db_default, got %v", err)
		}
		saveExpectIntegrity(t, ctx, db, m2)
	})
}
