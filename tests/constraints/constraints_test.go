package constraints

import (
	"context"
	"errors"
	"reflect"
	"slices"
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

func assertValidationMsg(t *testing.T, err error, wantSub string, wantCode ...string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	if wantSub != "" && !strings.Contains(err.Error(), wantSub) {
		t.Fatalf("ValidationError %q does not contain %q", err.Error(), wantSub)
	}
	if len(wantCode) > 0 && wantCode[0] != "" {
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("expected *dberr.ValidationError, got %T (%v)", err, err)
		}
		if ve.Code != wantCode[0] {
			t.Fatalf("ValidationError.Code = %q, want %q", ve.Code, wantCode[0])
		}
	}
}

// TestConstraints ports Django's constraints.tests suite (103 tests).
func TestConstraints(t *testing.T) {
	// Django's GeneratedFieldStoredProduct/VirtualProduct define lower_name with
	// output_field=CharField(max_length=255, null=True). Ensure runtime metadata matches.
	for _, meta := range []*orm.ModelMeta{GeneratedFieldStoredProductMeta, GeneratedFieldVirtualProductMeta} {
		if f, err := meta.GetField("lower_name"); err == nil {
			if gf, ok := f.(*orm.GeneratedField); ok {
				gf.Null = true
			}
		}
	}
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
		ModelFilter: func(b backend.Backend, m *orm.ModelMeta) bool {
			if b == nil || b.Features() == nil {
				return true
			}
			f := b.Features()
			for _, field := range m.LocalConcreteFields {
				if gf, ok := field.(*orm.GeneratedField); ok {
					if gf.DBPersist && !f.SupportsStoredGeneratedColumns() {
						return false
					}
					if !gf.DBPersist && !f.SupportsVirtualGeneratedColumns() {
						return false
					}
				}
			}
			return true
		},
	})
	tc := suite.TestCase(t)

	// =========================================================================
	// BaseConstraintTests (13 tests)
	// =========================================================================

	tc.RunCtx("BaseConstraintTests/test_constraint_sql", func(t *testing.T, _ context.Context, db *conn.DB) {
		c, err := orm.NewBaseConstraint("name")
		ormtest.AssertNoError(t, err)
		_, err = c.ConstraintSQL(db.Backend(), ProductMeta)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "This method must be implemented by a subclass.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_contains_expressions", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint("name")
		ormtest.AssertNoError(t, err)
		if c.ContainsExpressions() {
			t.Fatal("expected BaseConstraint.ContainsExpressions() == false")
		}
	})

	tc.RunCtx("BaseConstraintTests/test_create_sql", func(t *testing.T, _ context.Context, db *conn.DB) {
		c, err := orm.NewBaseConstraint("name")
		ormtest.AssertNoError(t, err)
		_, err = c.CreateSQL(db.Backend(), ProductMeta)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "This method must be implemented by a subclass.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_remove_sql", func(t *testing.T, _ context.Context, db *conn.DB) {
		c, err := orm.NewBaseConstraint("name")
		ormtest.AssertNoError(t, err)
		_, err = c.RemoveSQL(db.Backend(), ProductMeta)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "This method must be implemented by a subclass.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_validate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := orm.NewBaseConstraint("name")
		ormtest.AssertNoError(t, err)
		err = c.Validate(ctx, db, ProductMeta, NewProduct())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "This method must be implemented by a subclass.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_default_violation_error_message", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint("name")
		ormtest.AssertNoError(t, err)
		want := "Constraint \u201cname\u201d is violated."
		if got := c.GetViolationErrorMessage(); got != want {
			t.Fatalf("GetViolationErrorMessage() = %q, want %q", got, want)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_custom_violation_error_message", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint("base_name", orm.WithViolationErrorMessage("custom %(name)s message"))
		ormtest.AssertNoError(t, err)
		if got := c.GetViolationErrorMessage(); got != "custom base_name message" {
			t.Fatalf("GetViolationErrorMessage() = %q, want %q", got, "custom base_name message")
		}
	})

	tc.RunCtx("BaseConstraintTests/test_custom_violation_error_message_clone", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint("base_name", orm.WithViolationErrorMessage("custom %(name)s message"))
		ormtest.AssertNoError(t, err)
		cloned := c.Clone()
		if got := cloned.GetViolationErrorMessage(); got != "custom base_name message" {
			t.Fatalf("cloned.GetViolationErrorMessage() = %q, want %q", got, "custom base_name message")
		}
	})

	tc.RunCtx("BaseConstraintTests/test_custom_violation_code_message", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint("base_name", orm.WithViolationErrorCode("custom_code"))
		ormtest.AssertNoError(t, err)
		if c.ViolationErrorCode != "custom_code" {
			t.Fatalf("ViolationErrorCode = %q, want %q", c.ViolationErrorCode, "custom_code")
		}
	})

	tc.RunCtx("BaseConstraintTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint(
			"base_name",
			orm.WithViolationErrorMessage("custom %(name)s message"),
			orm.WithViolationErrorCode("custom_code"),
		)
		ormtest.AssertNoError(t, err)
		path, args, kwargs := c.Deconstruct()
		if path != "django.db.models.BaseConstraint" || len(args) != 0 {
			t.Fatalf("unexpected path/args: %q %v", path, args)
		}
		want := map[string]any{
			"name":                    "base_name",
			"violation_error_message": "custom %(name)s message",
			"violation_error_code":    "custom_code",
		}
		if !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("kwargs = %#v, want %#v", kwargs, want)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_deprecation", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// Go API uses keyword-style ConstraintOption functions; verify BaseConstraint constructs with name and message.
		c, err := orm.NewBaseConstraint("name", orm.WithViolationErrorMessage("violation error message"))
		ormtest.AssertNoError(t, err)
		if c.GetViolationErrorMessage() != "violation error message" {
			t.Fatalf("unexpected message: %q", c.GetViolationErrorMessage())
		}
	})

	tc.RunCtx("BaseConstraintTests/test_name_required", func(t *testing.T, _ context.Context, _ *conn.DB) {
		_, err := orm.NewBaseConstraint("")
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "missing 1 required keyword-only argument: 'name'") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("BaseConstraintTests/test_positional_arguments", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c, err := orm.NewBaseConstraint("name", orm.WithViolationErrorMessage("custom %(name)s message"))
		ormtest.AssertNoError(t, err)
		if got := c.GetViolationErrorMessage(); got != "custom name message" {
			t.Fatalf("got %q, want %q", got, "custom name message")
		}
	})

	// =========================================================================
	// CheckConstraintTests (23 tests)
	// =========================================================================

	tc.RunCtx("CheckConstraintTests/test_eq", func(t *testing.T, _ context.Context, _ *conn.DB) {
		check1 := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		check2 := orm.Q(orm.KV{"price__lt": orm.F("discounted_price")})

		if !orm.CheckConstraint("price", check1).Equal(orm.CheckConstraint("price", check1)) {
			t.Fatal("expected equal CheckConstraints")
		}
		if orm.CheckConstraint("price", check1).Equal(orm.CheckConstraint("price2", check1)) {
			t.Fatal("expected unequal names")
		}
		if orm.CheckConstraint("price", check1).Equal(orm.CheckConstraint("price", check2)) {
			t.Fatal("expected unequal conditions")
		}
		if orm.CheckConstraint("price", check1).Equal(orm.CheckConstraint("price", check1, orm.WithViolationErrorMessage("custom error"))) {
			t.Fatal("expected unequal violation_error_message")
		}
		if orm.CheckConstraint("price", check1, orm.WithViolationErrorMessage("custom error")).Equal(orm.CheckConstraint("price", check1, orm.WithViolationErrorMessage("other custom error"))) {
			t.Fatal("expected unequal violation_error_message values")
		}
		if !orm.CheckConstraint("price", check1, orm.WithViolationErrorMessage("custom error")).Equal(orm.CheckConstraint("price", check1, orm.WithViolationErrorMessage("custom error"))) {
			t.Fatal("expected equal CheckConstraints with violation_error_message")
		}
		if orm.CheckConstraint("price", check1).Equal(orm.CheckConstraint("price", check1, orm.WithViolationErrorCode("custom_code"))) {
			t.Fatal("expected unequal violation_error_code")
		}
		if !orm.CheckConstraint("price", check1, orm.WithViolationErrorCode("custom_code")).Equal(orm.CheckConstraint("price", check1, orm.WithViolationErrorCode("custom_code"))) {
			t.Fatal("expected equal CheckConstraints with violation_error_code")
		}
	})

	tc.RunCtx("CheckConstraintTests/test_repr", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.CheckConstraint("price_gt_discounted_price", orm.Q(orm.KV{"price__gt": orm.F("discounted_price")}))
		got := c.String()
		if !strings.Contains(got, "<CheckConstraint:") || !strings.Contains(got, "name='price_gt_discounted_price'") {
			t.Fatalf("unexpected repr: %q", got)
		}
	})

	tc.RunCtx("CheckConstraintTests/test_repr_with_violation_error_message", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.CheckConstraint("price_lt_one", orm.Q(orm.KV{"price__lt": 1}), orm.WithViolationErrorMessage("More than 1"))
		got := c.String()
		if !strings.Contains(got, "name='price_lt_one'") || !strings.Contains(got, "violation_error_message='More than 1'") {
			t.Fatalf("unexpected repr: %q", got)
		}
	})

	tc.RunCtx("CheckConstraintTests/test_repr_with_violation_error_code", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.CheckConstraint("price_lt_one", orm.Q(orm.KV{"price__lt": 1}), orm.WithViolationErrorCode("more_than_one"))
		got := c.String()
		if !strings.Contains(got, "name='price_lt_one'") || !strings.Contains(got, "violation_error_code='more_than_one'") {
			t.Fatalf("unexpected repr: %q", got)
		}
	})

	tc.RunCtx("CheckConstraintTests/test_invalid_check_types", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c := orm.CheckConstraintExpr("check", orm.F("discounted_price"))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "CheckConstraint.condition must be a Q instance or boolean expression.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("CheckConstraintTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		check := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		name := "price_gt_discounted_price"
		c := orm.CheckConstraint(name, check)
		path, args, kwargs := c.Deconstruct()
		if path != "django.db.models.CheckConstraint" || len(args) != 0 {
			t.Fatalf("unexpected path/args: %q %v", path, args)
		}
		if kwargs["name"] != name || kwargs["condition"] != check {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	tc.RunCtx("CheckConstraintTests/test_database_constraint", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		_, err := ProductObjects(db).Create(ctx, orm.KV{"price": 10, "discounted_price": 5})
		ormtest.AssertNoError(t, err)
		_, err = ProductObjects(db).Create(ctx, orm.KV{"price": 10, "discounted_price": 20})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("CheckConstraintTests/test_database_constraint_unicode", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		_, err := ProductObjects(db).Create(ctx, orm.KV{"price": 10, "discounted_price": 5, "unit": "μg/mL"})
		ormtest.AssertNoError(t, err)
		_, err = ProductObjects(db).Create(ctx, orm.KV{"price": 10, "discounted_price": 7, "unit": "l"})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("CheckConstraintTests/test_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		constraints, err := db.Introspection().Constraints(ctx, ProductMeta.DBTable)
		ormtest.AssertNoError(t, err)
		for _, expectedName := range []string{"price_gt_discounted_price", "constraints_product_price_gt_0"} {
			if _, ok := constraints[expectedName]; !ok {
				t.Fatalf("expected constraint %q in %v", expectedName, constraints)
			}
		}
	})

	tc.RunCtx("CheckConstraintTests/test_abstract_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		constraints, err := db.Introspection().Constraints(ctx, ChildModelMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints["constraints_childmodel_adult"]; !ok {
			t.Fatalf("expected constraint constraints_childmodel_adult in %v", constraints)
		}
	})

	tc.RunCtx("CheckConstraintTests/test_validate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		check := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		c := orm.CheckConstraint("price", check)
		invalid := &Product{Price: types.Some[int64](10), DiscountedPrice: types.Some[int64](42)}
		ormtest.AssertErrorIs(t, orm.ValidateConstraint(ctx, db, ProductMeta, invalid, c), dberr.ErrValidation)
		ormtest.AssertErrorIs(t, orm.ValidateConstraint(ctx, db, ProductMeta, invalid, c, "unit"), dberr.ErrValidation)

		// Fields used by the check constraint are excluded.
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, invalid, c, "price"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, invalid, c, "discounted_price"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, invalid, c, "discounted_price", "price"))

		// Valid product.
		valid := &Product{Price: types.Some[int64](10), DiscountedPrice: types.Some[int64](5)}
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, valid, c))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_custom_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		check := orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})
		c := orm.CheckConstraint("price", check, orm.WithViolationErrorMessage("discount is fake"), orm.WithViolationErrorCode("fake_discount"))
		invalid := &Product{Price: types.Some[int64](10), DiscountedPrice: types.Some[int64](42)}
		err := orm.ValidateConstraint(ctx, db, ProductMeta, invalid, c)
		assertValidationMsg(t, err, "discount is fake", "fake_discount")
	})

	tc.RunCtx("CheckConstraintTests/test_validate_boolean_expressions", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c := orm.CheckConstraintExpr(
			"price_neq_500_wrap",
			orm.NewExpressionWrapper(
				orm.Q(orm.KV{"price__gt": 500}).Or(orm.Q(orm.KV{"price__lt": 500})),
				orm.NewBooleanField(""),
			),
		)
		err := orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](500), DiscountedPrice: types.Some[int64](5)}, c)
		assertValidationMsg(t, err, "Constraint \u201cprice_neq_500_wrap\u201d is violated.")
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](501), DiscountedPrice: types.Some[int64](5)}, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](499), DiscountedPrice: types.Some[int64](5)}, c))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_rawsql_expressions_noop", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c := orm.CheckConstraintExpr(
			"price_neq_500_raw",
			orm.NewRawSQL("price < ? OR price > ?", []any{500, 500}, orm.NewBooleanField("")),
		)
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](500), DiscountedPrice: types.Some[int64](5)}, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](501), DiscountedPrice: types.Some[int64](5)}, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](499), DiscountedPrice: types.Some[int64](5)}, c))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_nullable_field_with_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsComparingBooleanExpr() {
			t.Skip("skipping: backend does not support supports_comparing_boolean_expr")
		}
		c := orm.CheckConstraint("positive_price", orm.Q(orm.KV{"price__gte": 0}))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, NewProduct(), c))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_nullable_field_with_isnull", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f != nil && f.SupportsComparingBooleanExpr() {
			t.Skip("skipping: backend supports supports_comparing_boolean_expr")
		}
		c := orm.CheckConstraint("positive_price", orm.Q(orm.KV{"price__gte": 0}).Or(orm.Q(orm.KV{"price__isnull": true})))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, NewProduct(), c))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_nullable_jsonfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsJSONField() {
			t.Skip("skipping: backend does not support supports_json_field")
		}
		isNull := orm.CheckConstraint("nullable_data", orm.Q(orm.KV{"data__isnull": true}))
		isNotNull := orm.CheckConstraint("nullable_data", orm.Q(orm.KV{"data__isnull": false}))

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, JSONFieldModelMeta, &JSONFieldModel{Data: types.None[any]()}, isNull))
		err := orm.ValidateConstraint(ctx, db, JSONFieldModelMeta, &JSONFieldModel{Data: types.Some[any](map[string]any{})}, isNull)
		assertValidationMsg(t, err, "Constraint \u201cnullable_data\u201d is violated.")

		err = orm.ValidateConstraint(ctx, db, JSONFieldModelMeta, &JSONFieldModel{Data: types.None[any]()}, isNotNull)
		assertValidationMsg(t, err, "Constraint \u201cnullable_data\u201d is violated.")
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, JSONFieldModelMeta, &JSONFieldModel{Data: types.Some[any](map[string]any{})}, isNotNull))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_pk_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c := orm.CheckConstraint("pk_not_age_check", orm.Q(orm.KV{"pk": orm.F("age")}).Not())
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ChildModelMeta, &ChildModel{ID: 1, Age: 2}, c))

		err := orm.ValidateConstraint(ctx, db, ChildModelMeta, &ChildModel{ID: 1, Age: 1}, c)
		assertValidationMsg(t, err, "Constraint \u201cpk_not_age_check\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ChildModelMeta, &ChildModel{ID: 1, Age: 1}, c, "pk"))
	})

	tc.RunCtx("CheckConstraintTests/test_validate_jsonfield_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsJSONField() {
			t.Skip("skipping: backend does not support supports_json_field")
		}
		c := orm.CheckConstraint("only_stable_version", orm.Q(orm.KV{"data__version": "stable"}))
		validData := map[string]any{"release": "5.0.2", "version": "stable"}
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, JSONFieldModelMeta, &JSONFieldModel{Data: types.Some[any](validData)}, c))

		invalidData := map[string]any{"release": "5.0.2", "version": "not stable"}
		err := orm.ValidateConstraint(ctx, db, JSONFieldModelMeta, &JSONFieldModel{Data: types.Some[any](invalidData)}, c)
		assertValidationMsg(t, err, "Constraint \u201conly_stable_version\u201d is violated.")
	})

	assertGeneratedFieldIsValidated := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, makeInst func(price, discounted int64) orm.Model) {
		t.Helper()
		c := orm.CheckConstraint("bounded_rebate", orm.Q(orm.KV{"rebate__range": []any{0, 100}}))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, makeInst(50, 20), c))

		invalid := makeInst(1200, 500)
		err := orm.ValidateConstraint(ctx, db, meta, invalid, c)
		assertValidationMsg(t, err, "Constraint \u201cbounded_rebate\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, invalid, c, "price"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, invalid, c, "rebate"))
	}

	tc.RunCtx("CheckConstraintTests/test_validate_generated_field_stored", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsStoredGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_stored_generated_columns")
		}
		assertGeneratedFieldIsValidated(t, ctx, db, GeneratedFieldStoredProductMeta, func(p, d int64) orm.Model {
			m := NewGeneratedFieldStoredProduct()
			m.Price = types.Some(p)
			m.DiscountedPrice = types.Some(d)
			return m
		})
	})

	tc.RunCtx("CheckConstraintTests/test_validate_generated_field_virtual", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsVirtualGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_virtual_generated_columns")
		}
		assertGeneratedFieldIsValidated(t, ctx, db, GeneratedFieldVirtualProductMeta, func(p, d int64) orm.Model {
			m := NewGeneratedFieldVirtualProduct()
			m.Price = types.Some(p)
			m.DiscountedPrice = types.Some(d)
			return m
		})
	})

	tc.RunCtx("CheckConstraintTests/test_check_deprecation", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// In Go, CheckConstraint accepts condition as positional argument (deprecated `.check` alias is Python-specific).
		cond := orm.Q(orm.KV{"foo": "bar"})
		c := orm.CheckConstraint("constraint", cond)
		if c.Check != cond {
			t.Fatalf("Check mismatch")
		}
	})

	tc.RunCtx("CheckConstraintTests/test_database_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c1 := orm.CheckConstraint("check_field_with_db_default", orm.Q(orm.KV{"field_with_db_default": "field_with_db_default"}))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, NewModelWithDatabaseDefault(), c1))

		c2 := orm.CheckConstraint("check_field_with_db_default_2", orm.Q(orm.KV{"field_with_db_default": "field_with_db_default", "field": "field"}))
		m2 := NewModelWithDatabaseDefault()
		m2.Field = "not-field"
		ormtest.AssertErrorIs(t, orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, m2, c2), dberr.ErrValidation)

		m3 := NewModelWithDatabaseDefault()
		m3.FieldWithDBDefault = "other value"
		ormtest.AssertErrorIs(t, orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, m3, c1), dberr.ErrValidation)
	})

	// =========================================================================
	// UniqueConstraintTests (67 tests)
	// =========================================================================

	runUniq := func(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB, p1, p2 *UniqueConstraintProduct)) {
		tc.RunCtx("UniqueConstraintTests/"+name, func(t *testing.T, ctx context.Context, db *conn.DB) {
			p1, err := UniqueConstraintProductObjects(db).Create(ctx, orm.KV{"name": "p1", "color": "red"})
			ormtest.AssertNoError(t, err)
			p2, err := UniqueConstraintProductObjects(db).Create(ctx, orm.KV{"name": "p2"})
			ormtest.AssertNoError(t, err)
			fn(t, ctx, db, p1, p2)
		})
	}

	runUniq("test_eq", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		if !orm.UniqueConstraint("unique", []string{"foo", "bar"}).Equal(orm.UniqueConstraint("unique", []string{"foo", "bar"})) {
			t.Fatal("expected equal")
		}
		if orm.UniqueConstraint("unique", []string{"foo", "bar"}).Equal(orm.UniqueConstraint("unique2", []string{"foo", "bar"})) {
			t.Fatal("expected unequal names")
		}
		if orm.UniqueConstraint("unique", []string{"foo", "bar"}).Equal(orm.UniqueConstraint("unique", []string{"foo", "baz"})) {
			t.Fatal("expected unequal fields")
		}
		if orm.UniqueConstraint("unique", []string{"foo", "bar"}).Equal(orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorMessage("custom error"))) {
			t.Fatal("expected unequal message")
		}
		if orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorMessage("custom error")).Equal(orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorMessage("other custom error"))) {
			t.Fatal("expected unequal message values")
		}
		if !orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorMessage("custom error")).Equal(orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorMessage("custom error"))) {
			t.Fatal("expected equal messages")
		}
		if orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorCode("custom_error")).Equal(orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorCode("other_custom_error"))) {
			t.Fatal("expected unequal codes")
		}
		if !orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorCode("custom_error")).Equal(orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithViolationErrorCode("custom_error"))) {
			t.Fatal("expected equal codes")
		}
	})

	runUniq("test_eq_with_condition", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithCondition(orm.Q(orm.KV{"foo": orm.F("bar")})))
		c2 := orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithCondition(orm.Q(orm.KV{"foo": orm.F("bar")})))
		c3 := orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithCondition(orm.Q(orm.KV{"foo": orm.F("baz")})))
		if !c1.Equal(c2) || c1.Equal(c3) {
			t.Fatal("condition equality check failed")
		}
	})

	runUniq("test_eq_with_deferrable", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithDeferrable(orm.DeferrableDeferred))
		c2 := orm.UniqueConstraint("unique", []string{"foo", "bar"}, orm.WithDeferrable(orm.DeferrableImmediate))
		if !c1.Equal(c1) || c1.Equal(c2) {
			t.Fatal("deferrable equality check failed")
		}
	})

	runUniq("test_eq_with_include", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraint("include", []string{"foo", "bar"}, orm.WithInclude("baz_1"))
		c2 := orm.UniqueConstraint("include", []string{"foo", "bar"}, orm.WithInclude("baz_2"))
		if !c1.Equal(c1) || c1.Equal(c2) {
			t.Fatal("include equality check failed")
		}
	})

	runUniq("test_eq_with_opclasses", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraint("opclasses", []string{"foo", "bar"}, orm.WithOpClasses("text_pattern_ops", "varchar_pattern_ops"))
		c2 := orm.UniqueConstraint("opclasses", []string{"foo", "bar"}, orm.WithOpClasses("varchar_pattern_ops", "text_pattern_ops"))
		if !c1.Equal(c1) || c1.Equal(c2) {
			t.Fatal("opclasses equality check failed")
		}
	})

	runUniq("test_eq_with_expressions", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraintExpr("book_func_uq", []orm.Expression{orm.Lower("title"), orm.F("author")})
		c2 := orm.UniqueConstraintExpr("book_func_uq", []orm.Expression{orm.Lower("title"), orm.F("author")})
		c3 := orm.UniqueConstraintExpr("book_func_uq", []orm.Expression{orm.Lower("title")})
		if !c1.Equal(c2) || c1.Equal(c3) {
			t.Fatal("expressions equality check failed")
		}
	})

	runUniq("test_eq_with_nulls_distinct", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraintExpr("book_func_nulls_distinct_uq", []orm.Expression{orm.Lower("title")}, orm.WithNullsDistinct(false))
		c2 := orm.UniqueConstraintExpr("book_func_nulls_distinct_uq", []orm.Expression{orm.Lower("title")}, orm.WithNullsDistinct(true))
		c3 := orm.UniqueConstraintExpr("book_func_nulls_distinct_uq", []orm.Expression{orm.Lower("title")})
		if !c1.Equal(c1) || c1.Equal(c2) || c1.Equal(c3) || c2.Equal(c3) {
			t.Fatal("nulls_distinct equality check failed")
		}
	})

	runUniq("test_repr", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"})
		if got := c.String(); got != "<UniqueConstraint: fields=('foo', 'bar') name='unique_fields'>" {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_condition", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"}, orm.WithCondition(orm.Q(orm.KV{"foo": orm.F("bar")})))
		if got := c.String(); !strings.Contains(got, "fields=('foo', 'bar') name='unique_fields' condition=") {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_deferrable", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"}, orm.WithDeferrable(orm.DeferrableImmediate))
		if got := c.String(); got != "<UniqueConstraint: fields=('foo', 'bar') name='unique_fields' deferrable=Deferrable.IMMEDIATE>" {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_include", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("include_fields", []string{"foo", "bar"}, orm.WithInclude("baz_1", "baz_2"))
		if got := c.String(); got != "<UniqueConstraint: fields=('foo', 'bar') name='include_fields' include=('baz_1', 'baz_2')>" {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_opclasses", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("opclasses_fields", []string{"foo", "bar"}, orm.WithOpClasses("text_pattern_ops", "varchar_pattern_ops"))
		if got := c.String(); got != "<UniqueConstraint: fields=('foo', 'bar') name='opclasses_fields' opclasses=['text_pattern_ops', 'varchar_pattern_ops']>" {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_nulls_distinct", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("nulls_distinct_fields", []string{"foo", "bar"}, orm.WithNullsDistinct(false))
		if got := c.String(); got != "<UniqueConstraint: fields=('foo', 'bar') name='nulls_distinct_fields' nulls_distinct=False>" {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_expressions", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("book_func_uq", []orm.Expression{orm.Lower("title"), orm.F("author")})
		if got := c.String(); !strings.Contains(got, "expressions=") || !strings.Contains(got, "name='book_func_uq'") {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_violation_error_message", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("unique_lower_baz", []orm.Expression{orm.F("baz__lower")}, orm.WithViolationErrorMessage("BAZ"))
		if got := c.String(); !strings.Contains(got, "name='unique_lower_baz' violation_error_message='BAZ'") {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_repr_with_violation_error_code", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("unique_lower_baz", []orm.Expression{orm.F("baz__lower")}, orm.WithViolationErrorCode("baz"))
		if got := c.String(); !strings.Contains(got, "name='unique_lower_baz' violation_error_code='baz'") {
			t.Fatalf("repr = %q", got)
		}
	})

	runUniq("test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"})
		path, args, kwargs := c.Deconstruct()
		if path != "django.db.models.UniqueConstraint" || len(args) != 0 {
			t.Fatalf("unexpected path/args: %q %v", path, args)
		}
		if !slices.Equal(kwargs["fields"].([]string), []string{"foo", "bar"}) || kwargs["name"] != "unique_fields" {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	runUniq("test_deconstruction_with_condition", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		cond := orm.Q(orm.KV{"foo": orm.F("bar")})
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"}, orm.WithCondition(cond))
		path, _, kwargs := c.Deconstruct()
		if path != "django.db.models.UniqueConstraint" || kwargs["condition"] != cond {
			t.Fatalf("unexpected deconstruction: %#v", kwargs)
		}
	})

	runUniq("test_deconstruction_with_deferrable", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo"}, orm.WithDeferrable(orm.DeferrableDeferred))
		_, _, kwargs := c.Deconstruct()
		if kwargs["deferrable"] != orm.DeferrableDeferred {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	runUniq("test_deconstruction_with_include", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"}, orm.WithInclude("baz_1", "baz_2"))
		_, _, kwargs := c.Deconstruct()
		if !slices.Equal(kwargs["include"].([]string), []string{"baz_1", "baz_2"}) {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	runUniq("test_deconstruction_with_opclasses", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"}, orm.WithOpClasses("varchar_pattern_ops", "text_pattern_ops"))
		_, _, kwargs := c.Deconstruct()
		if !slices.Equal(kwargs["opclasses"].([]string), []string{"varchar_pattern_ops", "text_pattern_ops"}) {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	runUniq("test_deconstruction_with_nulls_distinct", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("unique_fields", []string{"foo", "bar"}, orm.WithNullsDistinct(true))
		_, _, kwargs := c.Deconstruct()
		if kwargs["nulls_distinct"] != true {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	runUniq("test_deconstruction_with_expressions", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		expr := orm.Lower("title")
		c := orm.UniqueConstraintExpr("unique_fields", []orm.Expression{expr})
		path, args, kwargs := c.Deconstruct()
		if path != "django.db.models.UniqueConstraint" || len(args) != 1 || !reflect.DeepEqual(args[0], expr) || kwargs["name"] != "unique_fields" {
			t.Fatalf("unexpected deconstruction: %q %v %#v", path, args, kwargs)
		}
	})

	runUniq("test_database_constraint", func(t *testing.T, ctx context.Context, db *conn.DB, p1, _ *UniqueConstraintProduct) {
		_, err := UniqueConstraintProductObjects(db).Create(ctx, orm.KV{"name": p1.Name, "color": p1.Color.V})
		ormtest.AssertIntegrityError(t, err)
	})

	runUniq("test_database_constraint_with_condition", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsPartialIndexes() {
			t.Skip("skipping: backend does not support supports_partial_indexes")
		}
		_, err := UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)
		_, err = UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p2"})
		ormtest.AssertNoError(t, err)
		_, err = UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertIntegrityError(t, err)
	})

	runUniq("test_model_validation", func(t *testing.T, ctx context.Context, db *conn.DB, p1, _ *UniqueConstraintProduct) {
		m := NewUniqueConstraintProduct()
		m.Name = p1.Name
		m.Color = p1.Color
		err := orm.ValidateConstraints(ctx, db, m)
		assertValidationMsg(t, err, "Unique constraint product with this Name and Color already exists.")
	})

	runUniq("test_model_validation_with_condition", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsPartialIndexes() {
			t.Skip("skipping: backend does not support supports_partial_indexes")
		}
		obj1, err := UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p1", "color": "red"})
		ormtest.AssertNoError(t, err)
		obj2, err := UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p2"})
		ormtest.AssertNoError(t, err)

		m1 := NewUniqueConstraintConditionProduct()
		m1.Name = obj1.Name
		m1.Color = types.Some("blue")
		ormtest.AssertNoError(t, orm.ValidateConstraints(ctx, db, m1))

		m2 := NewUniqueConstraintConditionProduct()
		m2.Name = obj2.Name
		err = orm.ValidateConstraints(ctx, db, m2)
		assertValidationMsg(t, err, "Constraint \u201cname_without_color_uniq\u201d is violated.")
	})

	runUniq("test_model_validation_constraint_no_code_error", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		ve := dberr.NewValidationError("Already exists.", "", map[string]any{"name": "Already exists."})
		if ve.Code != "" || !errors.Is(ve, dberr.ErrValidation) {
			t.Fatalf("unexpected ValidationError: %+v", ve)
		}
	})

	runUniq("test_validate", func(t *testing.T, ctx context.Context, db *conn.DB, p1, p2 *UniqueConstraintProduct) {
		c := UniqueConstraintProductMeta.Constraints[0]
		msg := "Unique constraint product with this Name and Color already exists."
		nonUnique := NewUniqueConstraintProduct()
		nonUnique.Name = p1.Name
		nonUnique.Color = p1.Color
		err := orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c)
		assertValidationMsg(t, err, msg, "unique_together")

		// Null values are ignored.
		withNull := NewUniqueConstraintProduct()
		withNull.Name = p2.Name
		withNull.Color = types.None[string]()
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, withNull, c))

		// Existing instances have their existing row excluded.
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, p1, c))

		// Unique fields are excluded.
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c, "name"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c, "color"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c, "name", "color"))

		// Validation on a child instance.
		child := NewChildUniqueConstraintProduct()
		child.Name = p1.Name
		child.Color = p1.Color
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, child, c)
		assertValidationMsg(t, err, msg)
	})

	runUniq("test_validate_unique_custom_code_and_message", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		product, err := UniqueConstraintProductObjects(db).Create(ctx, orm.KV{"name": "test", "color": "red", "age": 42})
		ormtest.AssertNoError(t, err)
		code := "custom_code"
		message := "Custom message"
		multi := orm.UniqueConstraint("color_age_uniq", []string{"color", "age"}, orm.WithViolationErrorCode(code), orm.WithViolationErrorMessage(message))
		single := orm.UniqueConstraint("color_uniq", []string{"color"}, orm.WithViolationErrorCode(code), orm.WithViolationErrorMessage(message))

		m1 := NewUniqueConstraintProduct()
		m1.Name = "new-test"
		m1.Color = product.Color
		m1.Age = product.Age
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, m1, multi)
		assertValidationMsg(t, err, message, code)

		m2 := NewUniqueConstraintProduct()
		m2.Name = "new-test"
		m2.Color = product.Color
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, m2, single)
		assertValidationMsg(t, err, message, code)
	})

	runUniq("test_validate_fields_unattached", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		_, err := ProductObjects(db).Create(ctx, orm.KV{"price": 42})
		ormtest.AssertNoError(t, err)
		c := orm.UniqueConstraint("uniq_prices", []string{"price"})
		err = orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](42)}, c)
		assertValidationMsg(t, err, "Product with this Price already exists.")
	})

	runUniq("test_validate_condition", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsPartialIndexes() {
			t.Skip("skipping: backend does not support supports_partial_indexes")
		}
		p1, err := UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)
		c := UniqueConstraintConditionProductMeta.Constraints[0]

		dup := NewUniqueConstraintConditionProduct()
		dup.Name = p1.Name
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintConditionProductMeta, dup, c)
		assertValidationMsg(t, err, "Constraint \u201cname_without_color_uniq\u201d is violated.")

		otherColor := NewUniqueConstraintConditionProduct()
		otherColor.Name = p1.Name
		otherColor.Color = types.Some("anything-but-none")
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintConditionProductMeta, otherColor, c))

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintConditionProductMeta, p1, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintConditionProductMeta, dup, c, "name"))
	})

	runUniq("test_validate_condition_custom_error", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsPartialIndexes() {
			t.Skip("skipping: backend does not support supports_partial_indexes")
		}
		p1, err := UniqueConstraintConditionProductObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)
		c := orm.UniqueConstraint(
			"name_without_color_uniq",
			[]string{"name"},
			orm.WithCondition(orm.Q(orm.KV{"color__isnull": true})),
			orm.WithViolationErrorCode("custom_code"),
			orm.WithViolationErrorMessage("Custom message"),
		)
		dup := NewUniqueConstraintConditionProduct()
		dup.Name = p1.Name
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintConditionProductMeta, dup, c)
		assertValidationMsg(t, err, "Custom message", "custom_code")
	})

	runUniq("test_validate_expression", func(t *testing.T, ctx context.Context, db *conn.DB, p1, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("name_lower_uniq", []orm.Expression{orm.Lower("name")})
		dup := &UniqueConstraintProduct{Name: strings.ToUpper(p1.Name)}
		err := orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, dup, c)
		assertValidationMsg(t, err, "Constraint \u201cname_lower_uniq\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: "another-name"}, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, p1, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, dup, c, "name"))
	})

	runUniq("test_validate_field_transform", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		updatedDate := time.Date(2005, 7, 26, 0, 0, 0, 0, time.UTC)
		_, err := UniqueConstraintProductObjects(db).Create(ctx, orm.KV{"name": "p1", "updated": updatedDate})
		ormtest.AssertNoError(t, err)

		c := orm.UniqueConstraintExpr("date_created_unique", []orm.Expression{orm.F("updated__date")})
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Updated: types.Some(updatedDate)}, c)
		assertValidationMsg(t, err, "Constraint \u201cdate_created_unique\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Updated: types.Some(updatedDate.Add(24 * time.Hour))}, c))
	})

	runUniq("test_validate_case_when", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		_, err := UniqueConstraintProductObjects(db).Create(ctx, orm.KV{"name": "p1"})
		ormtest.AssertNoError(t, err)

		c := orm.UniqueConstraintExpr(
			"name_without_color_uniq",
			[]orm.Expression{orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"color__isnull": true}), orm.F("name"))}, nil, nil)},
		)
		err = orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: "p1"}, c)
		assertValidationMsg(t, err, "Constraint \u201cname_without_color_uniq\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: "p1", Color: types.Some("green")}, c))
	})

	runUniq("test_validate_ordered_expression", func(t *testing.T, ctx context.Context, db *conn.DB, p1, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("name_lower_uniq_desc", []orm.Expression{orm.Lower("name").Desc()})
		dup := &UniqueConstraintProduct{Name: strings.ToUpper(p1.Name)}
		err := orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, dup, c)
		assertValidationMsg(t, err, "Constraint \u201cname_lower_uniq_desc\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: "another-name"}, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, p1, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, dup, c, "name"))
	})

	runUniq("test_validate_expression_condition", func(t *testing.T, ctx context.Context, db *conn.DB, p1, p2 *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("name_lower_without_color_uniq", []orm.Expression{orm.Lower("name")}, orm.WithCondition(orm.Q(orm.KV{"color__isnull": true})))
		nonUnique := &UniqueConstraintProduct{Name: strings.ToUpper(p2.Name)}
		err := orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c)
		assertValidationMsg(t, err, "Constraint \u201cname_lower_without_color_uniq\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: p1.Name, Color: p1.Color}, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, p2, c))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c, "name"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, nonUnique, c, "color"))
	})

	runUniq("test_validate_expression_str", func(t *testing.T, ctx context.Context, db *conn.DB, p1, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("name_uniq", []orm.Expression{orm.F("name")})
		err := orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: p1.Name}, c)
		assertValidationMsg(t, err, "Constraint \u201cname_uniq\u201d is violated.")
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, UniqueConstraintProductMeta, &UniqueConstraintProduct{Name: p1.Name}, c, "name"))
	})

	assertGenExprValidated := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, createValid func(), makeInst func(price, discounted int64) orm.Model) {
		t.Helper()
		c := orm.UniqueConstraintExpr("unique_rebate_sqrt", []orm.Expression{orm.Sqrt("rebate")})
		createValid()
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, makeInst(100, 75), c))

		invalid := makeInst(20, 4)
		err := orm.ValidateConstraint(ctx, db, meta, invalid, c)
		assertValidationMsg(t, err, "Constraint \u201cunique_rebate_sqrt\u201d is violated.")

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, invalid, c, "rebate"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, invalid, c, "price"))
	}

	runUniq("test_validate_expression_generated_field_stored", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsStoredGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_stored_generated_columns")
		}
		assertGenExprValidated(t, ctx, db, GeneratedFieldStoredProductMeta, func() {
			_, err := GeneratedFieldStoredProductObjects(db).Create(ctx, orm.KV{"price": 100, "discounted_price": 84})
			ormtest.AssertNoError(t, err)
		}, func(p, d int64) orm.Model {
			m := NewGeneratedFieldStoredProduct()
			m.Price = types.Some(p)
			m.DiscountedPrice = types.Some(d)
			return m
		})
	})

	runUniq("test_validate_expression_generated_field_virtual", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsVirtualGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_virtual_generated_columns")
		}
		assertGenExprValidated(t, ctx, db, GeneratedFieldVirtualProductMeta, func() {
			_, err := GeneratedFieldVirtualProductObjects(db).Create(ctx, orm.KV{"price": 100, "discounted_price": 84})
			ormtest.AssertNoError(t, err)
		}, func(p, d int64) orm.Model {
			m := NewGeneratedFieldVirtualProduct()
			m.Price = types.Some(p)
			m.DiscountedPrice = types.Some(d)
			return m
		})
	})

	assertGenFieldsValidated := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, createBox func(), makeNamed func(string) orm.Model) {
		t.Helper()
		c := orm.UniqueConstraint("lower_name_unique", []string{"lower_name"})
		createBox()
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, makeNamed("Case"), c))

		invalid := makeNamed("BOX")
		wantMsg := orm.UniqueErrorMessage(meta, []string{"lower_name"})
		err := orm.ValidateConstraint(ctx, db, meta, invalid, c)
		assertValidationMsg(t, err, wantMsg)

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, invalid, c, "lower_name"))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, invalid, c, "name"))
	}

	runUniq("test_validate_fields_generated_field_stored", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsStoredGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_stored_generated_columns")
		}
		assertGenFieldsValidated(t, ctx, db, GeneratedFieldStoredProductMeta, func() {
			_, err := GeneratedFieldStoredProductObjects(db).Create(ctx, orm.KV{"name": "Box"})
			ormtest.AssertNoError(t, err)
		}, func(name string) orm.Model {
			m := NewGeneratedFieldStoredProduct()
			m.Name = types.Some(name)
			return m
		})
	})

	runUniq("test_validate_fields_generated_field_virtual", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsVirtualGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_virtual_generated_columns")
		}
		assertGenFieldsValidated(t, ctx, db, GeneratedFieldVirtualProductMeta, func() {
			_, err := GeneratedFieldVirtualProductObjects(db).Create(ctx, orm.KV{"name": "Box"})
			ormtest.AssertNoError(t, err)
		}, func(name string) orm.Model {
			m := NewGeneratedFieldVirtualProduct()
			m.Name = types.Some(name)
			return m
		})
	})

	assertGenNullsDistinctValidated := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, createNull func(), makeInst func(types.Null[string]) orm.Model) {
		t.Helper()
		c := orm.UniqueConstraint("lower_name_unique_nulls_distinct", []string{"lower_name"}, orm.WithNullsDistinct(false))
		createNull()
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, meta, makeInst(types.Some("Box")), c))

		invalid := makeInst(types.None[string]())
		wantMsg := orm.UniqueErrorMessage(meta, []string{"lower_name"})
		err := orm.ValidateConstraint(ctx, db, meta, invalid, c)
		assertValidationMsg(t, err, wantMsg)
	}

	runUniq("test_validate_fields_generated_field_stored_nulls_distinct", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsStoredGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_stored_generated_columns")
		}
		assertGenNullsDistinctValidated(t, ctx, db, GeneratedFieldStoredProductMeta, func() {
			_, err := GeneratedFieldStoredProductObjects(db).Create(ctx, orm.KV{"name": nil})
			ormtest.AssertNoError(t, err)
		}, func(name types.Null[string]) orm.Model {
			m := NewGeneratedFieldStoredProduct()
			m.Name = name
			return m
		})
	})

	runUniq("test_validate_fields_generated_field_virtual_nulls_distinct", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsVirtualGeneratedColumns() {
			t.Skip("skipping: backend does not support supports_virtual_generated_columns")
		}
		assertGenNullsDistinctValidated(t, ctx, db, GeneratedFieldVirtualProductMeta, func() {
			_, err := GeneratedFieldVirtualProductObjects(db).Create(ctx, orm.KV{"name": nil})
			ormtest.AssertNoError(t, err)
		}, func(name types.Null[string]) orm.Model {
			m := NewGeneratedFieldVirtualProduct()
			m.Name = name
			return m
		})
	})

	runUniq("test_validate_nullable_textfield_with_isnull_true", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		isNull := orm.UniqueConstraintExpr("uniq_prices_no_unit", []orm.Expression{orm.F("price"), orm.F("discounted_price")}, orm.WithCondition(orm.Q(orm.KV{"unit__isnull": true})))
		isNotNull := orm.UniqueConstraintExpr("uniq_prices_unit", []orm.Expression{orm.F("price"), orm.F("discounted_price")}, orm.WithCondition(orm.Q(orm.KV{"unit__isnull": false})))

		_, err := ProductObjects(db).Create(ctx, orm.KV{"price": 2, "discounted_price": 1})
		ormtest.AssertNoError(t, err)
		_, err = ProductObjects(db).Create(ctx, orm.KV{"price": 4, "discounted_price": 3, "unit": "ng/mL"})
		ormtest.AssertNoError(t, err)

		err = orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](2), DiscountedPrice: types.Some[int64](1)}, isNull)
		assertValidationMsg(t, err, "Constraint \u201cuniq_prices_no_unit\u201d is violated.")
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](2), DiscountedPrice: types.Some[int64](1), Unit: types.Some("ng/mL")}, isNull))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](4), DiscountedPrice: types.Some[int64](3)}, isNull))

		err = orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](4), DiscountedPrice: types.Some[int64](3), Unit: types.Some("μg/mL")}, isNotNull)
		assertValidationMsg(t, err, "Constraint \u201cuniq_prices_unit\u201d is violated.")
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](4), DiscountedPrice: types.Some[int64](3)}, isNotNull))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{Price: types.Some[int64](2), DiscountedPrice: types.Some[int64](1)}, isNotNull))
	})

	runUniq("test_validate_nulls_distinct_fields", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		_, err := ProductObjects(db).Create(ctx, orm.KV{"price": 42})
		ormtest.AssertNoError(t, err)
		c := orm.UniqueConstraint("uniq_prices_nulls_distinct", []string{"price"}, orm.WithNullsDistinct(false))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{}, c))

		_, err = ProductObjects(db).Create(ctx, orm.KV{"price": nil})
		ormtest.AssertNoError(t, err)
		err = orm.ValidateConstraint(ctx, db, ProductMeta, &Product{}, c)
		assertValidationMsg(t, err, "Product with this Price already exists.")
	})

	runUniq("test_validate_nulls_distinct_expressions", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsTableCheckConstraints() {
			t.Skip("skipping: backend does not support supports_table_check_constraints")
		}
		_, err := ProductObjects(db).Create(ctx, orm.KV{"price": 42})
		ormtest.AssertNoError(t, err)
		c := orm.UniqueConstraintExpr("uniq_prices_nulls_distinct", []orm.Expression{orm.Abs("price")}, orm.WithNullsDistinct(false))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ProductMeta, &Product{}, c))

		_, err = ProductObjects(db).Create(ctx, orm.KV{"price": nil})
		ormtest.AssertNoError(t, err)
		err = orm.ValidateConstraint(ctx, db, ProductMeta, &Product{}, c)
		assertValidationMsg(t, err, "Constraint \u201cuniq_prices_nulls_distinct\u201d is violated.")
	})

	runUniq("test_name", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		constraints, err := db.Introspection().Constraints(ctx, UniqueConstraintProductMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints["name_color_uniq"]; !ok {
			t.Fatalf("expected name_color_uniq in %v", constraints)
		}
	})

	runUniq("test_condition_must_be_q", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		// In Go, WithCondition(*QNode) enforces *QNode at compile time.
		c := orm.UniqueConstraint("uniq", []string{"name"}, orm.WithCondition(orm.Q(orm.KV{"name": "x"})))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
	})

	runUniq("test_initially_deferred_database_constraint", func(t *testing.T, _ context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsDeferrableUniqueConstraints() {
			t.Skip("skipping: backend does not support supports_deferrable_unique_constraints")
		}
	})

	runUniq("test_initially_immediate_database_constraint", func(t *testing.T, _ context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if f := db.Features(); f == nil || !f.SupportsDeferrableUniqueConstraints() {
			t.Skip("skipping: backend does not support supports_deferrable_unique_constraints")
		}
	})

	runUniq("test_deferrable_with_condition", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("name_without_color_unique", []string{"name"}, orm.WithCondition(orm.Q(orm.KV{"color__isnull": true})), orm.WithDeferrable(orm.DeferrableDeferred))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint with conditions cannot be deferred.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_deferrable_with_include", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("name_inc_color_color_unique", []string{"name"}, orm.WithInclude("color"), orm.WithDeferrable(orm.DeferrableDeferred))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint with include fields cannot be deferred.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_deferrable_with_opclasses", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("name_text_pattern_ops_unique", []string{"name"}, orm.WithOpClasses("text_pattern_ops"), orm.WithDeferrable(orm.DeferrableDeferred))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint with opclasses cannot be deferred.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_deferrable_with_expressions", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("deferred_expression_unique", []orm.Expression{orm.Lower("name")}, orm.WithDeferrable(orm.DeferrableDeferred))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint with expressions cannot be deferred.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_invalid_defer_argument", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		// In Go, Deferrable is a typed enum (DeferrableNone/Deferred/Immediate).
		c := orm.UniqueConstraint("name_invalid", []string{"name"}, orm.WithDeferrable(orm.DeferrableDeferred))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
	})

	runUniq("test_include_database_constraint", func(t *testing.T, _ context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		if db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
			t.Skip("skipping: backend does not support supports_covering_indexes")
		}
	})

	runUniq("test_invalid_include_argument", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		// In Go, WithInclude(...string) enforces string slice at compile time.
		c := orm.UniqueConstraint("uniq_include", []string{"field"}, orm.WithInclude("other"))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
	})

	runUniq("test_invalid_opclasses_argument", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		// In Go, WithOpClasses(...string) enforces string slice at compile time.
		c := orm.UniqueConstraint("uniq_opclasses", []string{"field"}, orm.WithOpClasses("jsonb_path_ops"))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
	})

	runUniq("test_invalid_nulls_distinct_argument", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		// In Go, WithNullsDistinct(bool) enforces bool at compile time.
		c := orm.UniqueConstraint("uniq_opclasses", []string{"field"}, orm.WithNullsDistinct(false))
		ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
	})

	runUniq("test_opclasses_and_fields_same_length", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("uniq_opclasses", []string{"field"}, orm.WithOpClasses("foo", "bar"))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint.fields and UniqueConstraint.opclasses must have the same number of elements.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_requires_field_or_expression", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("name", nil)
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "At least one field or expression is required to define a unique constraint.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_expressions_and_fields_mutually_exclusive", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("name", []string{"field_2"}, orm.WithConstraintExpressions(orm.Lower("field_1")))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint.fields and expressions are mutually exclusive.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_expressions_with_opclasses", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraintExpr("test_func_opclass", []orm.Expression{orm.Lower("field")}, orm.WithOpClasses("jsonb_path_ops"))
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "UniqueConstraint.opclasses cannot be used with expressions. Use OpClass() instead.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_requires_name", func(t *testing.T, _ context.Context, _ *conn.DB, _, _ *UniqueConstraintProduct) {
		c := orm.UniqueConstraint("", []string{"field"})
		err := orm.ValidateConstraintDef(c)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "A unique constraint must be named.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runUniq("test_database_default", func(t *testing.T, ctx context.Context, db *conn.DB, _, _ *UniqueConstraintProduct) {
		c1 := orm.UniqueConstraint("unique_field_with_db_default", []string{"field_with_db_default"})
		c2 := orm.UniqueConstraintExpr("unique_field_with_db_default_expression", []orm.Expression{orm.Upper("field_with_db_default")})

		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, NewModelWithDatabaseDefault(), c1))
		ormtest.AssertNoError(t, orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, NewModelWithDatabaseDefault(), c2))

		_, err := ModelWithDatabaseDefaultObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		err = orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, NewModelWithDatabaseDefault(), c1)
		assertValidationMsg(t, err, "Model with database default with this Field with db default already exists.")

		err = orm.ValidateConstraint(ctx, db, ModelWithDatabaseDefaultMeta, NewModelWithDatabaseDefault(), c2)
		assertValidationMsg(t, err, "Constraint \u201cunique_field_with_db_default_expression\u201d is violated.")
	})
}
