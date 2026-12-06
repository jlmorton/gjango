package orm

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
)

// Deferrable specifies constraint deferrability (matching Django 5.2's models.Deferrable).
type Deferrable = backend.DeferrableMode

const (
	DeferrableNone      Deferrable = backend.DeferrableNone
	DeferrableDeferred  Deferrable = backend.DeferrableDeferred
	DeferrableImmediate Deferrable = backend.DeferrableImmediate
)

// ExclusionOp represents a PostgreSQL/SQL exclusion operator pair (e.g. Op="&&", Expr=F("during")).
type ExclusionExpression struct {
	Expr    Expression
	Field   string
	Op      string
	OpClass string
}

// ConstraintOption configures a ConstraintDef built by UniqueConstraint, CheckConstraint, or ExclusionConstraint.
type ConstraintOption func(*ConstraintDef)

// WithCondition attaches a partial constraint condition (*QNode).
func WithCondition(q *QNode) ConstraintOption {
	return func(c *ConstraintDef) { c.Condition = q }
}

// WithDeferrable sets the constraint's Deferrable mode.
func WithDeferrable(mode Deferrable) ConstraintOption {
	return func(c *ConstraintDef) { c.Deferrable = mode }
}

// WithInclude specifies covering index INCLUDE columns for a UniqueConstraint.
func WithInclude(fields ...string) ConstraintOption {
	return func(c *ConstraintDef) { c.Include = append(c.Include, fields...) }
}

// WithOpClasses specifies PostgreSQL operator classes corresponding to constraint Fields.
func WithOpClasses(opClasses ...string) ConstraintOption {
	return func(c *ConstraintDef) { c.OpClasses = append(c.OpClasses, opClasses...) }
}

// WithNullsDistinct sets NULLS [NOT] DISTINCT on a UniqueConstraint.
func WithNullsDistinct(distinct bool) ConstraintOption {
	return func(c *ConstraintDef) {
		v := distinct
		c.NullsDistinct = &v
	}
}

// WithViolationErrorCode sets the ValidationError code raised on constraint violation.
func WithViolationErrorCode(code string) ConstraintOption {
	return func(c *ConstraintDef) { c.ViolationErrorCode = code }
}

// WithViolationErrorMessage sets the ValidationError message raised on constraint violation.
func WithViolationErrorMessage(msg string) ConstraintOption {
	return func(c *ConstraintDef) { c.ViolationErrorMessage = msg }
}

// WithConstraintExpressions sets expressions on a UniqueConstraint or ExclusionConstraint.
func WithConstraintExpressions(exprs ...Expression) ConstraintOption {
	return func(c *ConstraintDef) { c.Expressions = append(c.Expressions, exprs...) }
}

// UniqueConstraint constructs a ConstraintDef for a UNIQUE constraint matching Django 5.2.
func UniqueConstraint(name string, fields []string, opts ...ConstraintOption) ConstraintDef {
	c := ConstraintDef{
		Kind:   backend.ConstraintUnique,
		Name:   name,
		Fields: append([]string(nil), fields...),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	return c
}

// UniqueConstraintExpr constructs an expression-based UNIQUE constraint.
func UniqueConstraintExpr(name string, exprs []Expression, opts ...ConstraintOption) ConstraintDef {
	c := ConstraintDef{
		Kind:        backend.ConstraintUnique,
		Name:        name,
		Expressions: append([]Expression(nil), exprs...),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	return c
}

// CheckConstraint constructs a ConstraintDef for a CHECK constraint from a *QNode condition.
func CheckConstraint(name string, check *QNode, opts ...ConstraintOption) ConstraintDef {
	c := ConstraintDef{
		Kind:  backend.ConstraintCheck,
		Name:  name,
		Check: check,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	return c
}

// CheckConstraintSQL constructs a ConstraintDef for a CHECK constraint using raw SQL.
func CheckConstraintSQL(name, checkSQL string, opts ...ConstraintOption) ConstraintDef {
	c := ConstraintDef{
		Kind:     backend.ConstraintCheck,
		Name:     name,
		CheckSQL: checkSQL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	return c
}

// ExclusionConstraint constructs a ConstraintDef for an EXCLUDE constraint.
func ExclusionConstraint(name string, exprs []ExclusionExpression, opts ...ConstraintOption) ConstraintDef {
	rawExprs := make([]Expression, 0, len(exprs))
	for _, ex := range exprs {
		target := ex.Expr
		if target == nil && ex.Field != "" {
			target = F(ex.Field)
		}
		if target == nil {
			continue
		}
		if ex.OpClass != "" {
			target = OpClass(target, ex.OpClass)
		}
		if ex.Op != "" {
			target = NewRawSQL(fmt.Sprintf("%%s WITH %s", ex.Op), nil)
			if fExpr, ok := ex.Expr.(*FExpr); ok {
				target = NewFunc("", fExpr)
				target.(*Func).CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
					s, p, err := compiler.Compile(fn.Expressions[0])
					if err != nil {
						return "", nil, err
					}
					if ex.OpClass != "" {
						s = s + " " + ex.OpClass
					}
					return fmt.Sprintf("%s WITH %s", s, ex.Op), p, nil
				}
			} else {
				inner := ex.Expr
				if inner == nil && ex.Field != "" {
					inner = F(ex.Field)
				}
				fn := &Func{Expressions: []Expression{inner}}
				fn.CustomSQL = func(f *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
					s, p, err := compiler.Compile(f.Expressions[0])
					if err != nil {
						return "", nil, err
					}
					if ex.OpClass != "" {
						s = s + " " + ex.OpClass
					}
					return fmt.Sprintf("%s WITH %s", s, ex.Op), p, nil
				}
				target = fn
			}
		}
		rawExprs = append(rawExprs, target)
	}
	c := ConstraintDef{
		Kind:        backend.ConstraintExclusion,
		Name:        name,
		Expressions: rawExprs,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	return c
}

// ValidateConstraintDef validates structural invariants of c matching Django 5.2's constraint constructors.
func ValidateConstraintDef(c ConstraintDef) error {
	if strings.TrimSpace(c.Name) == "" {
		return dberr.NewFieldError("A constraint must be named.", nil)
	}
	switch c.Kind {
	case backend.ConstraintUnique:
		if len(c.Expressions) == 0 && len(c.Fields) == 0 {
			return dberr.NewFieldError("At least one field or expression is required to define a unique constraint.", nil)
		}
		if len(c.Expressions) > 0 && len(c.Fields) > 0 {
			return dberr.NewFieldError("UniqueConstraint.fields and expressions are mutually exclusive.", nil)
		}
		if c.Condition != nil && c.Deferrable != DeferrableNone {
			return dberr.NewFieldError("UniqueConstraint with conditions cannot be deferred.", nil)
		}
		if len(c.Include) > 0 && c.Deferrable != DeferrableNone {
			return dberr.NewFieldError("UniqueConstraint with include fields cannot be deferred.", nil)
		}
		if len(c.OpClasses) > 0 && c.Deferrable != DeferrableNone {
			return dberr.NewFieldError("UniqueConstraint with opclasses cannot be deferred.", nil)
		}
		if len(c.Expressions) > 0 && c.Deferrable != DeferrableNone {
			return dberr.NewFieldError("UniqueConstraint with expressions cannot be deferred.", nil)
		}
		if len(c.Expressions) > 0 && len(c.OpClasses) > 0 {
			return dberr.NewFieldError("UniqueConstraint.opclasses cannot be used with expressions. Use OpClass() instead.", nil)
		}
		if len(c.OpClasses) > 0 && len(c.Fields) != len(c.OpClasses) {
			return dberr.NewFieldError("UniqueConstraint.fields and UniqueConstraint.opclasses must have the same number of elements.", nil)
		}
	case backend.ConstraintCheck:
		if c.Check == nil && strings.TrimSpace(c.CheckSQL) == "" {
			return dberr.NewFieldError("CheckConstraint requires Check (*QNode) or CheckSQL.", nil)
		}
	}
	return nil
}

func formatViolationMessage(c ConstraintDef) string {
	msg := c.ViolationErrorMessage
	if msg == "" {
		msg = fmt.Sprintf("Constraint %q is violated.", c.Name)
	}
	return strings.ReplaceAll(msg, "%(name)s", c.Name)
}

// ValidateConstraints validates all Constraints defined on instance's ModelMeta.
func ValidateConstraints(ctx context.Context, db *conn.DB, instance Model, exclude ...string) error {
	if instance == nil || instance.ModelMeta() == nil {
		return nil
	}
	meta := instance.ModelMeta()
	for _, c := range meta.Constraints {
		if err := ValidateConstraint(ctx, db, meta, instance, c, exclude...); err != nil {
			return err
		}
	}
	return nil
}

// ValidateConstraint validates a single ConstraintDef against instance (for UniqueConstraint and CheckConstraint).
func ValidateConstraint(ctx context.Context, db *conn.DB, meta *ModelMeta, instance Model, c ConstraintDef, exclude ...string) error {
	if meta == nil || instance == nil {
		return nil
	}
	exclSet := make(map[string]struct{}, len(exclude))
	for _, e := range exclude {
		exclSet[e] = struct{}{}
	}

	switch c.Kind {
	case backend.ConstraintUnique:
		if len(c.Fields) == 0 {
			return nil
		}
		if db == nil {
			return dberr.NewInterfaceError("database connection must not be nil", nil)
		}
		nullsNotDistinct := c.NullsDistinct != nil && !*c.NullsDistinct
		filters := make(KV, len(c.Fields))
		for _, fname := range c.Fields {
			if _, excluded := exclSet[fname]; excluded {
				return nil
			}
			f, err := meta.GetField(fname)
			if err != nil {
				return err
			}
			val, err := instance.GetFieldValue(f.Attname())
			if err != nil {
				return err
			}
			isEmptyNull := val == nil
			if !isEmptyNull {
				if n, isWrap := isNullWrapperEmpty(val); isWrap && n {
					isEmptyNull = true
				}
			}
			if !isEmptyNull && db.Features() != nil && db.Features().InterpretsEmptyStringsAsNulls() {
				if s, ok := val.(string); ok && s == "" {
					isEmptyNull = true
				}
			}
			if isEmptyNull && !nullsNotDistinct {
				// Standard SQL treats NULL != NULL in composite UNIQUE constraints.
				return nil
			}
			if isEmptyNull && nullsNotDistinct {
				filters[f.Name()+LookupSep+"isnull"] = true
			} else {
				filters[f.Name()] = val
			}
		}

		qs := NewQuerySet[Model](db, meta).Filter(filters)
		if c.Condition != nil {
			qs = qs.Filter(c.Condition)
		}
		if !instance.State().Adding && isModelPKSet(instance, meta) {
			qs = qs.Exclude(KV{"pk": instance.PK()})
		}
		exists, err := qs.Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return dberr.NewValidationError(formatViolationMessage(c), c.ViolationErrorCode, map[string]any{"name": c.Name})
		}

	case backend.ConstraintCheck:
		if c.Check == nil {
			return nil
		}
		if db == nil {
			return nil
		}
		// Evaluate Check using a SELECT 1 WHERE <check> with field values substituted via CTE/literal check,
		// or via QNode evaluation on instance fields.
		ok, err := evaluateQOnInstance(ctx, db, meta, instance, c.Check)
		if err != nil {
			return nil
		}
		if !ok {
			return dberr.NewValidationError(formatViolationMessage(c), c.ViolationErrorCode, map[string]any{"name": c.Name})
		}
	}
	return nil
}

func evaluateQOnInstance(ctx context.Context, db *conn.DB, meta *ModelMeta, instance Model, qNode *QNode) (bool, error) {
	q := NewQuery(meta)
	q.AliasCols = false
	if err := q.AddQ(qNode); err != nil {
		return true, err
	}
	compiler := NewSQLCompiler(q, db.Backend())
	whereSQL, params, err := compiler.Compile(q.Where)
	if err == dberr.ErrFullResultSet {
		return true, nil
	}
	if err == dberr.ErrEmptyResultSet {
		return false, nil
	}
	if err != nil {
		return true, err
	}

	// Build a single-row VALUES / SELECT alias expression for all concrete fields on meta.
	qn := db.Backend().Operations().QuoteName
	var cols []string
	var vals []any
	for _, f := range meta.ConcreteFields {
		v, err := instance.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		prep, err := f.GetDBPrepValue(v, db.Backend(), false)
		if err != nil {
			continue
		}
		cols = append(cols, fmt.Sprintf("%s AS %s", db.Backend().Operations().Placeholder(len(vals)+1), qn(f.Column())))
		vals = append(vals, prep)
	}
	if len(cols) == 0 {
		return true, nil
	}
	var allArgs []any
	allArgs = append(allArgs, vals...)
	// Rewrite placeholders in whereSQL if numbered ($1, $2, ...).
	finalWhere := whereSQL
	if db.Backend().Operations().Placeholder(1) != "?" && len(vals) > 0 {
		// Recompile with ParamOffset = len(vals)
		c2 := NewSQLCompiler(q, db.Backend())
		c2.ParamCount = len(vals)
		c2.ParamOffset = len(vals)
		finalWhere, params, err = c2.Compile(q.Where)
		if err != nil {
			return true, err
		}
	}
	allArgs = append(allArgs, params...)
	sqlStr := fmt.Sprintf("SELECT 1 FROM (SELECT %s) %s WHERE %s", strings.Join(cols, ", "), qn(meta.DBTable), finalWhere)
	var one int
	if err := db.QueryRowContext(ctx, sqlStr, allArgs...).Scan(&one); err != nil {
		return false, nil
	}
	return one == 1, nil
}

// ValidateUnique validates unique fields and UniqueTogether tuples on instance's ModelMeta
// and all of its concrete ancestors, matching Django's Model.validate_unique().
func ValidateUnique(ctx context.Context, db *conn.DB, instance Model, exclude ...string) error {
	if instance == nil || instance.ModelMeta() == nil {
		return nil
	}
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	exclSet := make(map[string]struct{}, len(exclude))
	for _, e := range exclude {
		exclSet[e] = struct{}{}
	}
	meta := instance.ModelMeta()
	modelsToCheck := append([]*ModelMeta{meta}, meta.GetParentList()...)
	seenModels := make(map[*ModelMeta]struct{}, len(modelsToCheck))

	for _, m := range modelsToCheck {
		if m == nil || m.Abstract {
			continue
		}
		if _, seen := seenModels[m]; seen {
			continue
		}
		seenModels[m] = struct{}{}

		// 1. Single-field unique checks.
		for _, f := range m.LocalConcreteFields {
			if !f.IsUnique() || f.IsPrimaryKey() {
				continue
			}
			if _, excluded := exclSet[f.Name()]; excluded {
				continue
			}
			val, err := instance.GetFieldValue(f.Attname())
			if err != nil {
				continue
			}
			if isEmptyValueForUnique(val, db) {
				continue
			}
			qs := NewQuerySet[Model](db, m).Filter(KV{f.Name(): val})
			if !instance.State().Adding && isModelPKSet(instance, m) {
				if pkVal, pkErr := instance.GetFieldValue(m.PK.Attname()); pkErr == nil {
					qs = qs.Exclude(KV{"pk": pkVal})
				}
			}
			exists, err := qs.Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				return dberr.NewValidationError(
					fmt.Sprintf("%s with this %s already exists.", humanizeModelName(m), humanizeFieldName(f.Name())),
					"unique",
					nil,
				)
			}
		}

		// 2. unique_together checks.
		for _, ut := range m.UniqueTogether {
			if len(ut) == 0 {
				continue
			}
			filters := make(KV, len(ut))
			fieldLabels := make([]string, 0, len(ut))
			skip := false
			for _, fname := range ut {
				if _, excluded := exclSet[fname]; excluded {
					skip = true
					break
				}
				f, err := m.GetField(fname)
				if err != nil {
					skip = true
					break
				}
				val, err := instance.GetFieldValue(f.Attname())
				if err != nil || isEmptyValueForUnique(val, db) {
					skip = true
					break
				}
				filters[f.Name()] = val
				fieldLabels = append(fieldLabels, humanizeFieldName(f.Name()))
			}
			if skip || len(filters) == 0 {
				continue
			}
			qs := NewQuerySet[Model](db, m).Filter(filters)
			if !instance.State().Adding && isModelPKSet(instance, m) {
				if pkVal, pkErr := instance.GetFieldValue(m.PK.Attname()); pkErr == nil {
					qs = qs.Exclude(KV{"pk": pkVal})
				}
			}
			exists, err := qs.Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				return dberr.NewValidationError(
					fmt.Sprintf("%s with this %s already exists.", humanizeModelName(m), strings.Join(fieldLabels, " and ")),
					"unique_together",
					nil,
				)
			}
		}
	}
	return nil
}

// FullClean performs blank/null field validation followed by ValidateUnique and ValidateConstraints.
func FullClean(ctx context.Context, db *conn.DB, instance Model, exclude ...string) error {
	if instance == nil || instance.ModelMeta() == nil {
		return nil
	}
	exclSet := make(map[string]struct{}, len(exclude))
	for _, e := range exclude {
		exclSet[e] = struct{}{}
	}
	meta := instance.ModelMeta()
	for _, f := range meta.ConcreteFields {
		if _, excluded := exclSet[f.Name()]; excluded {
			continue
		}
		if f.IsBlank() || f.IsNull() || isAutoFieldOrParentLink(f) {
			continue
		}
		val, err := instance.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		if val == nil {
			return dberr.NewValidationError(fmt.Sprintf("%s: This field cannot be null.", f.Name()), "null", nil)
		}
		if empty, isNullWrap := isNullWrapperEmpty(val); isNullWrap && empty {
			return dberr.NewValidationError(fmt.Sprintf("%s: This field cannot be null.", f.Name()), "null", nil)
		}
		if s, ok := val.(string); ok && s == "" {
			return dberr.NewValidationError(fmt.Sprintf("%s: This field cannot be blank.", f.Name()), "blank", nil)
		}
	}
	if err := ValidateUnique(ctx, db, instance, exclude...); err != nil {
		return err
	}
	return ValidateConstraints(ctx, db, instance, exclude...)
}

func isEmptyValueForUnique(val any, db *conn.DB) bool {
	if val == nil {
		return true
	}
	if empty, isNullWrap := isNullWrapperEmpty(val); isNullWrap && empty {
		return true
	}
	if db != nil && db.Features() != nil && db.Features().InterpretsEmptyStringsAsNulls() {
		if s, ok := val.(string); ok && s == "" {
			return true
		}
	}
	return false
}

func humanizeModelName(m *ModelMeta) string {
	name := m.ObjectName
	if name == "" {
		name = m.ModelName
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if i > 0 && c >= 'A' && c <= 'Z' {
			b.WriteByte(' ')
			b.WriteByte(c + ('a' - 'A'))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func humanizeFieldName(name string) string {
	s := strings.ReplaceAll(name, "_", " ")
	if s == "" {
		return ""
	}
	if s[0] >= 'a' && s[0] <= 'z' {
		return string(s[0]-('a'-'A')) + s[1:]
	}
	return s
}
