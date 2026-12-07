package orm

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Deferrable specifies constraint deferrability (matching Django 5.2's models.Deferrable).
type Deferrable = backend.DeferrableMode

const (
	DeferrableNone      Deferrable = backend.DeferrableNone
	DeferrableDeferred  Deferrable = backend.DeferrableDeferred
	DeferrableImmediate Deferrable = backend.DeferrableImmediate
)

// BaseConstraint represents Django 5.2's abstract models.BaseConstraint base type.
type BaseConstraint struct {
	Name                  string
	ViolationErrorCode    string
	ViolationErrorMessage string
}

// NewBaseConstraint constructs a BaseConstraint, requiring a non-empty name.
func NewBaseConstraint(name string, opts ...ConstraintOption) (*BaseConstraint, error) {
	if strings.TrimSpace(name) == "" {
		return nil, dberr.NewFieldError("BaseConstraint.__init__() missing 1 required keyword-only argument: 'name'", nil)
	}
	var c ConstraintDef
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	return &BaseConstraint{
		Name:                  name,
		ViolationErrorCode:    c.ViolationErrorCode,
		ViolationErrorMessage: c.ViolationErrorMessage,
	}, nil
}

// ContainsExpressions reports whether the base constraint contains expressions (always false).
func (b *BaseConstraint) ContainsExpressions() bool { return false }

// ConstraintSQL raises ErrNotSupported (matching Django's NotImplementedError).
func (b *BaseConstraint) ConstraintSQL(backend.Backend, *ModelMeta) (string, error) {
	return "", dberr.NewNotSupportedError("This method must be implemented by a subclass.", nil)
}

// CreateSQL raises ErrNotSupported (matching Django's NotImplementedError).
func (b *BaseConstraint) CreateSQL(backend.Backend, *ModelMeta) (string, error) {
	return "", dberr.NewNotSupportedError("This method must be implemented by a subclass.", nil)
}

// RemoveSQL raises ErrNotSupported (matching Django's NotImplementedError).
func (b *BaseConstraint) RemoveSQL(backend.Backend, *ModelMeta) (string, error) {
	return "", dberr.NewNotSupportedError("This method must be implemented by a subclass.", nil)
}

// Validate raises ErrNotSupported (matching Django's NotImplementedError).
func (b *BaseConstraint) Validate(context.Context, *conn.DB, *ModelMeta, Model, ...string) error {
	return dberr.NewNotSupportedError("This method must be implemented by a subclass.", nil)
}

// GetViolationErrorMessage returns the formatted violation error message.
func (b *BaseConstraint) GetViolationErrorMessage() string {
	msg := b.ViolationErrorMessage
	if msg == "" {
		msg = "Constraint \u201c%(name)s\u201d is violated."
	}
	return strings.ReplaceAll(msg, "%(name)s", b.Name)
}

// Clone returns a copy of b.
func (b *BaseConstraint) Clone() *BaseConstraint {
	if b == nil {
		return nil
	}
	cp := *b
	return &cp
}

// Deconstruct returns ("django.db.models.BaseConstraint", nil, kwargs).
func (b *BaseConstraint) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{"name": b.Name}
	if b.ViolationErrorMessage != "" {
		kwargs["violation_error_message"] = b.ViolationErrorMessage
	}
	if b.ViolationErrorCode != "" {
		kwargs["violation_error_code"] = b.ViolationErrorCode
	}
	return "django.db.models.BaseConstraint", nil, kwargs
}

// ExclusionExpression represents a PostgreSQL/SQL exclusion operator pair (e.g. Op="&&", Expr=F("during")).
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

// CheckConstraintExpr constructs a ConstraintDef for a CHECK constraint from a boolean Expression.
func CheckConstraintExpr(name string, expr Expression, opts ...ConstraintOption) ConstraintDef {
	c := ConstraintDef{
		Kind:      backend.ConstraintCheck,
		Name:      name,
		CheckExpr: expr,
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
			if fExpr, ok := ex.Expr.(*FExpr); ok {
				fn := NewFunc("", fExpr)
				fn.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
					s, p, err := compiler.Compile(fn.Expressions[0])
					if err != nil {
						return "", nil, err
					}
					if ex.OpClass != "" {
						s = s + " " + ex.OpClass
					}
					return fmt.Sprintf("%s WITH %s", s, ex.Op), p, nil
				}
				target = fn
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
		Kind:           backend.ConstraintExclusion,
		Name:           name,
		Expressions:    rawExprs,
		ExclusionExprs: append([]ExclusionExpression(nil), exprs...),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	if c.IndexType == "" {
		c.IndexType = "GIST"
	}
	return c
}

// ContainsExpressions reports whether c has expression terms.
func (c ConstraintDef) ContainsExpressions() bool {
	return len(c.Expressions) > 0
}

// GetViolationErrorMessage returns the formatted violation message for c.
func (c ConstraintDef) GetViolationErrorMessage() string {
	return formatViolationMessage(c)
}

// Clone returns a deep copy of c.
func (c ConstraintDef) Clone() ConstraintDef {
	cp := c
	if c.Fields != nil {
		cp.Fields = append([]string(nil), c.Fields...)
	}
	if c.Include != nil {
		cp.Include = append([]string(nil), c.Include...)
	}
	if c.OpClasses != nil {
		cp.OpClasses = append([]string(nil), c.OpClasses...)
	}
	if c.Expressions != nil {
		cp.Expressions = make([]Expression, len(c.Expressions))
		for i, e := range c.Expressions {
			if e != nil {
				cp.Expressions[i] = e.Clone()
			}
		}
	}
	if c.ExclusionExprs != nil {
		cp.ExclusionExprs = make([]ExclusionExpression, len(c.ExclusionExprs))
		for i, ex := range c.ExclusionExprs {
			if ex.Expr != nil {
				ex.Expr = ex.Expr.Clone()
			}
			cp.ExclusionExprs[i] = ex
		}
	}
	if c.Check != nil {
		cp.Check = c.Check.Clone()
	}
	if c.CheckExpr != nil {
		cp.CheckExpr = c.CheckExpr.Clone()
	}
	if c.Condition != nil {
		cp.Condition = c.Condition.Clone()
	}
	if c.NullsDistinct != nil {
		v := *c.NullsDistinct
		cp.NullsDistinct = &v
	}
	return cp
}

// Equal reports whether c and other define the same constraint.
func (c ConstraintDef) Equal(other ConstraintDef) bool {
	if c.Kind != other.Kind ||
		c.Name != other.Name ||
		c.CheckSQL != other.CheckSQL ||
		c.Deferrable != other.Deferrable ||
		c.IndexType != other.IndexType ||
		c.ViolationErrorCode != other.ViolationErrorCode ||
		c.ViolationErrorMessage != other.ViolationErrorMessage {
		return false
	}
	if (c.NullsDistinct == nil) != (other.NullsDistinct == nil) {
		return false
	}
	if c.NullsDistinct != nil && *c.NullsDistinct != *other.NullsDistinct {
		return false
	}
	if !reflect.DeepEqual(c.Fields, other.Fields) ||
		!reflect.DeepEqual(c.Include, other.Include) ||
		!reflect.DeepEqual(c.OpClasses, other.OpClasses) ||
		!reflect.DeepEqual(c.Check, other.Check) ||
		!reflect.DeepEqual(c.CheckExpr, other.CheckExpr) ||
		!reflect.DeepEqual(c.Condition, other.Condition) {
		return false
	}
	if c.Kind == backend.ConstraintExclusion && (len(c.ExclusionExprs) > 0 || len(other.ExclusionExprs) > 0) {
		return exclusionExprsEqual(c.ExclusionExprs, other.ExclusionExprs)
	}
	return expressionsEqual(c.Expressions, other.Expressions)
}

func exclusionExprsEqual(a, b []ExclusionExpression) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Field != b[i].Field || a[i].Op != b[i].Op || a[i].OpClass != b[i].OpClass {
			return false
		}
		if !expressionEqual(a[i].Expr, b[i].Expr) {
			return false
		}
	}
	return true
}

func expressionsEqual(a, b []Expression) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !expressionEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func expressionEqual(a, b Expression) bool {
	if a == nil || b == nil {
		return a == b
	}
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	switch fa := a.(type) {
	case *Func:
		fb := b.(*Func)
		if fa.Function != fb.Function ||
			fa.Template != fb.Template ||
			fa.ArgJoiner != fb.ArgJoiner ||
			fa.WindowCompatible != fb.WindowCompatible ||
			fa.ForceAggregate != fb.ForceAggregate ||
			fa.DisallowedDefault != fb.DisallowedDefault ||
			!reflect.DeepEqual(fa.Extra, fb.Extra) ||
			!expressionsEqual(fa.Expressions, fb.Expressions) {
			return false
		}
		if (fa.OutputField == nil) != (fb.OutputField == nil) {
			return false
		}
		if fa.OutputField != nil {
			if reflect.TypeOf(fa.OutputField) != reflect.TypeOf(fb.OutputField) {
				return false
			}
			if fa.OutputField.Name() != fb.OutputField.Name() ||
				fa.OutputField.InternalType() != fb.OutputField.InternalType() {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a, b)
	}
}

// Deconstruct returns Django-compatible (path, args, kwargs) for c.
func (c ConstraintDef) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{"name": c.Name}
	if c.ViolationErrorMessage != "" {
		kwargs["violation_error_message"] = c.ViolationErrorMessage
	}
	if c.ViolationErrorCode != "" {
		kwargs["violation_error_code"] = c.ViolationErrorCode
	}
	switch c.Kind {
	case backend.ConstraintCheck:
		if c.Check != nil {
			kwargs["condition"] = c.Check
		} else if c.CheckExpr != nil {
			kwargs["condition"] = c.CheckExpr
		} else if c.CheckSQL != "" {
			kwargs["condition"] = c.CheckSQL
		}
		return "django.db.models.CheckConstraint", nil, kwargs
	case backend.ConstraintUnique:
		if len(c.Fields) > 0 {
			kwargs["fields"] = append([]string(nil), c.Fields...)
		}
		if c.Condition != nil {
			kwargs["condition"] = c.Condition
		}
		if c.Deferrable != DeferrableNone {
			kwargs["deferrable"] = c.Deferrable
		}
		if len(c.Include) > 0 {
			kwargs["include"] = append([]string(nil), c.Include...)
		}
		if len(c.OpClasses) > 0 {
			kwargs["opclasses"] = append([]string(nil), c.OpClasses...)
		}
		if c.NullsDistinct != nil {
			kwargs["nulls_distinct"] = *c.NullsDistinct
		}
		args := make([]any, 0, len(c.Expressions))
		for _, e := range c.Expressions {
			args = append(args, e)
		}
		return "django.db.models.UniqueConstraint", args, kwargs
	case backend.ConstraintExclusion:
		exprs := make([][]any, 0, len(c.ExclusionExprs))
		for _, ex := range c.ExclusionExprs {
			var lhs any = ex.Expr
			if lhs == nil && ex.Field != "" {
				lhs = ex.Field
			}
			if ex.OpClass != "" {
				if e, ok := lhs.(Expression); ok {
					lhs = OpClass(e, ex.OpClass)
				} else if s, ok := lhs.(string); ok {
					lhs = OpClass(s, ex.OpClass)
				}
			}
			exprs = append(exprs, []any{lhs, ex.Op})
		}
		kwargs["expressions"] = exprs
		if c.Condition != nil {
			kwargs["condition"] = c.Condition
		}
		if c.IndexType != "" && !strings.EqualFold(c.IndexType, "gist") {
			kwargs["index_type"] = c.IndexType
		}
		if c.Deferrable != DeferrableNone {
			kwargs["deferrable"] = c.Deferrable
		}
		if len(c.Include) > 0 {
			kwargs["include"] = append([]string(nil), c.Include...)
		}
		return "django.contrib.postgres.constraints.ExclusionConstraint", nil, kwargs
	default:
		return "django.db.models.BaseConstraint", nil, kwargs
	}
}

// String returns a Django-compatible repr string for c.
func (c ConstraintDef) String() string {
	var parts []string
	switch c.Kind {
	case backend.ConstraintCheck:
		if c.Check != nil {
			parts = append(parts, fmt.Sprintf("condition=%v", c.Check))
		} else if c.CheckExpr != nil {
			parts = append(parts, fmt.Sprintf("condition=%v", c.CheckExpr))
		} else if c.CheckSQL != "" {
			parts = append(parts, fmt.Sprintf("condition=%q", c.CheckSQL))
		}
		parts = append(parts, fmt.Sprintf("name='%s'", c.Name))
		if c.ViolationErrorCode != "" {
			parts = append(parts, fmt.Sprintf("violation_error_code='%s'", c.ViolationErrorCode))
		}
		if c.ViolationErrorMessage != "" {
			parts = append(parts, fmt.Sprintf("violation_error_message='%s'", c.ViolationErrorMessage))
		}
		return fmt.Sprintf("<CheckConstraint: %s>", strings.Join(parts, " "))
	case backend.ConstraintUnique:
		if len(c.Fields) > 0 {
			quoted := make([]string, len(c.Fields))
			for i, f := range c.Fields {
				quoted[i] = fmt.Sprintf("'%s'", f)
			}
			parts = append(parts, fmt.Sprintf("fields=(%s)", strings.Join(quoted, ", ")))
		}
		if len(c.Expressions) > 0 {
			parts = append(parts, fmt.Sprintf("expressions=(%d)", len(c.Expressions)))
		}
		parts = append(parts, fmt.Sprintf("name='%s'", c.Name))
		if c.Condition != nil {
			parts = append(parts, fmt.Sprintf("condition=%v", c.Condition))
		}
		if c.Deferrable != DeferrableNone {
			parts = append(parts, fmt.Sprintf("deferrable=Deferrable.%s", c.Deferrable))
		}
		if len(c.Include) > 0 {
			quoted := make([]string, len(c.Include))
			for i, f := range c.Include {
				quoted[i] = fmt.Sprintf("'%s'", f)
			}
			parts = append(parts, fmt.Sprintf("include=(%s)", strings.Join(quoted, ", ")))
		}
		if len(c.OpClasses) > 0 {
			quoted := make([]string, len(c.OpClasses))
			for i, f := range c.OpClasses {
				quoted[i] = fmt.Sprintf("'%s'", f)
			}
			parts = append(parts, fmt.Sprintf("opclasses=[%s]", strings.Join(quoted, ", ")))
		}
		if c.NullsDistinct != nil {
			if *c.NullsDistinct {
				parts = append(parts, "nulls_distinct=True")
			} else {
				parts = append(parts, "nulls_distinct=False")
			}
		}
		if c.ViolationErrorCode != "" {
			parts = append(parts, fmt.Sprintf("violation_error_code='%s'", c.ViolationErrorCode))
		}
		if c.ViolationErrorMessage != "" {
			parts = append(parts, fmt.Sprintf("violation_error_message='%s'", c.ViolationErrorMessage))
		}
		return fmt.Sprintf("<UniqueConstraint: %s>", strings.Join(parts, " "))
	case backend.ConstraintExclusion:
		idxType := c.IndexType
		if idxType == "" {
			idxType = "GIST"
		}
		parts = append(parts, fmt.Sprintf("index_type='%s'", idxType))
		parts = append(parts, fmt.Sprintf("expressions=(%d)", len(c.ExclusionExprs)))
		parts = append(parts, fmt.Sprintf("name='%s'", c.Name))
		if c.Condition != nil {
			parts = append(parts, fmt.Sprintf("condition=%v", c.Condition))
		}
		if c.Deferrable != DeferrableNone {
			parts = append(parts, fmt.Sprintf("deferrable=Deferrable.%s", c.Deferrable))
		}
		if len(c.Include) > 0 {
			quoted := make([]string, len(c.Include))
			for i, f := range c.Include {
				quoted[i] = fmt.Sprintf("'%s'", f)
			}
			parts = append(parts, fmt.Sprintf("include=(%s)", strings.Join(quoted, ", ")))
		}
		if c.ViolationErrorCode != "" {
			parts = append(parts, fmt.Sprintf("violation_error_code='%s'", c.ViolationErrorCode))
		}
		if c.ViolationErrorMessage != "" {
			parts = append(parts, fmt.Sprintf("violation_error_message='%s'", c.ViolationErrorMessage))
		}
		return fmt.Sprintf("<ExclusionConstraint: %s>", strings.Join(parts, " "))
	default:
		return fmt.Sprintf("<BaseConstraint: name='%s'>", c.Name)
	}
}

// ValidateConstraintDef validates structural invariants of c matching Django 5.2's constraint constructors.
func ValidateConstraintDef(c ConstraintDef) error {
	if strings.TrimSpace(c.Name) == "" {
		if c.Kind == backend.ConstraintUnique {
			return dberr.NewFieldError("A unique constraint must be named.", nil)
		}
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
		if c.Check == nil && c.CheckExpr == nil && strings.TrimSpace(c.CheckSQL) == "" {
			return dberr.NewFieldError("CheckConstraint requires Check (*QNode) or CheckSQL.", nil)
		}
		if c.CheckExpr != nil && !c.CheckExpr.Conditional() {
			return dberr.NewFieldError("CheckConstraint.condition must be a Q instance or boolean expression.", nil)
		}
	case backend.ConstraintExclusion:
		if c.IndexType != "" {
			lowerType := strings.ToLower(c.IndexType)
			if lowerType != "gist" && lowerType != "spgist" {
				return dberr.NewFieldError("Exclusion constraints only support GiST or SP-GiST indexes.", nil)
			}
		}
		if c.Deferrable != DeferrableNone && c.Deferrable != DeferrableDeferred && c.Deferrable != DeferrableImmediate {
			return dberr.NewFieldError("ExclusionConstraint.deferrable must be a Deferrable instance.", nil)
		}
		if len(c.ExclusionExprs) == 0 && len(c.Expressions) == 0 {
			return dberr.NewFieldError("At least one expression is required to define an exclusion constraint.", nil)
		}
		for _, ex := range c.ExclusionExprs {
			if (ex.Expr == nil && ex.Field == "") || ex.Op == "" {
				return dberr.NewFieldError("The expressions must be a list of 2-tuples.", nil)
			}
		}
	}
	return nil
}

func formatViolationMessage(c ConstraintDef) string {
	msg := c.ViolationErrorMessage
	if msg == "" {
		msg = "Constraint \u201c%(name)s\u201d is violated."
	}
	return strings.ReplaceAll(msg, "%(name)s", c.Name)
}

func splitCamelWords(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	var sb strings.Builder
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || (unicode.IsUpper(prev) && nextLower) {
				sb.WriteByte(' ')
			}
		}
		sb.WriteRune(unicode.ToLower(r))
	}
	return sb.String()
}

func capFirst(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// UniqueErrorMessage formats Django's default unique_error_message for model and fieldNames.
func UniqueErrorMessage(meta *ModelMeta, fieldNames []string) string {
	if meta == nil || len(fieldNames) == 0 {
		return ""
	}
	modelName := capFirst(splitCamelWords(meta.ObjectName))
	labels := make([]string, len(fieldNames))
	for i, fname := range fieldNames {
		label := strings.ReplaceAll(fname, "_", " ")
		if f, err := meta.GetField(fname); err == nil && f.Name() != "" {
			label = strings.ReplaceAll(f.Name(), "_", " ")
		}
		labels[i] = capFirst(label)
	}
	var joined string
	switch len(labels) {
	case 1:
		joined = labels[0]
	case 2:
		joined = labels[0] + " and " + labels[1]
	default:
		joined = strings.Join(labels[:len(labels)-1], ", ") + " and " + labels[len(labels)-1]
	}
	return fmt.Sprintf("%s with this %s already exists.", modelName, joined)
}

// ValidateConstraints validates all Constraints defined on instance's ModelMeta
// and its concrete ancestors, returning a field-keyed ValidationError on failure.
func ValidateConstraints(ctx context.Context, db *conn.DB, instance Model, exclude ...string) error {
	if instance == nil || instance.ModelMeta() == nil {
		return nil
	}
	meta := instance.ModelMeta()
	modelsToCheck := append([]*ModelMeta{meta}, meta.GetParentList()...)
	seen := make(map[*ModelMeta]struct{}, len(modelsToCheck))
	errDict := make(map[string][]*dberr.ValidationError)

	for _, m := range modelsToCheck {
		if m == nil || m.Abstract {
			continue
		}
		if _, ok := seen[m]; ok {
			continue
		}
		seen[m] = struct{}{}
		for _, c := range m.Constraints {
			if err := ValidateConstraint(ctx, db, m, instance, c, exclude...); err != nil {
				ve, ok := err.(*dberr.ValidationError)
				if !ok {
					return err
				}
				key := dberr.NonFieldErrors
				if c.Kind == backend.ConstraintUnique && len(c.Fields) == 1 && c.Condition == nil && len(c.Expressions) == 0 {
					key = c.Fields[0]
				}
				errDict[key] = append(errDict[key], ve)
			}
		}
	}
	if len(errDict) > 0 {
		return dberr.NewFieldValidationError(errDict)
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
		return validateUniqueConstraint(ctx, db, meta, instance, c, exclSet)
	case backend.ConstraintCheck:
		return validateCheckConstraint(ctx, db, meta, instance, c, exclSet)
	case backend.ConstraintExclusion:
		return validateExclusionConstraint(ctx, db, meta, instance, c, exclSet)
	}
	return nil
}

func isFieldExcluded(meta *ModelMeta, f Field, exclSet map[string]struct{}) bool {
	if len(exclSet) == 0 || f == nil {
		return false
	}
	if _, ok := exclSet[f.Name()]; ok {
		return true
	}
	if _, ok := exclSet[f.Attname()]; ok {
		return true
	}
	if meta != nil && meta.PK != nil && f == meta.PK {
		if _, ok := exclSet["pk"]; ok {
			return true
		}
	}
	if gf, ok := f.(*GeneratedField); ok {
		if exprRefsExcluded(meta, gf.Expression, exclSet) {
			return true
		}
	}
	return false
}

func exprRefsExcluded(meta *ModelMeta, expr Expression, exclSet map[string]struct{}) bool {
	if expr == nil || len(exclSet) == 0 {
		return false
	}
	switch v := expr.(type) {
	case *Col:
		return isFieldExcluded(meta, v.Target, exclSet)
	case *FExpr:
		name := strings.SplitN(v.Name, LookupSep, 2)[0]
		if _, ok := exclSet[name]; ok {
			return true
		}
		if meta != nil {
			if f, err := meta.GetField(name); err == nil {
				return isFieldExcluded(meta, f, exclSet)
			}
		}
		return false
	case *RawSQL:
		if meta != nil {
			for _, f := range meta.ConcreteFields {
				if isFieldExcluded(meta, f, exclSet) {
					if strings.Contains(v.SQL, `"`+f.Column()+`"`) {
						return true
					}
				}
			}
		}
		return false
	case *When:
		if v.CondExpr != nil && exprRefsExcluded(meta, v.CondExpr, exclSet) {
			return true
		}
		if qn, ok := v.Condition.(*QNode); ok && qNodeRefsExcluded(meta, qn, exclSet) {
			return true
		}
		return exprRefsExcluded(meta, v.Then, exclSet)
	}
	for _, sub := range expr.GetSourceExpressions() {
		if exprRefsExcluded(meta, sub, exclSet) {
			return true
		}
	}
	return false
}

func qNodeRefsExcluded(meta *ModelMeta, qNode *QNode, exclSet map[string]struct{}) bool {
	if qNode == nil || len(exclSet) == 0 {
		return false
	}
	q := NewQuery(meta)
	q.AliasCols = false
	if err := q.AddQ(qNode); err != nil {
		return false
	}
	return exprRefsExcluded(meta, q.Where, exclSet)
}

func fieldDBDefaultSQL(f Field, b backend.Backend) string {
	if s := f.DBDefaultSQL(); s != "" {
		return s
	}
	if b != nil {
		if spec, err := f.ColumnSpec(nil, b); err == nil && spec.DBDefaultSQL != "" {
			return spec.DBDefaultSQL
		}
	}
	return ""
}

func instanceFieldExprMap(db *conn.DB, meta *ModelMeta, instance Model) map[string]Expression {
	res := make(map[string]Expression, len(meta.ConcreteFields))
	var b backend.Backend
	if db != nil {
		b = db.Backend()
	}
	// First pass: non-generated concrete fields.
	colSubst := make(map[string]rawColSubst)
	for _, f := range meta.ConcreteFields {
		if f.IsGenerated() {
			continue
		}
		v, err := instance.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		if f.HasDBDefault() && !f.IsNull() && !f.HasDefault() && instance.State().Adding && isGoZeroValue(v) {
			defSQL := fieldDBDefaultSQL(f, b)
			rawExpr := NewRawSQL(defSQL, nil, f)
			res[f.Name()] = rawExpr
			res[f.Attname()] = rawExpr
			colSubst[f.Column()] = rawColSubst{sql: defSQL}
			continue
		}
		prep := v
		if b != nil {
			if p, pErr := f.GetDBPrepValue(v, b, false); pErr == nil {
				prep = p
			}
		}
		valExpr := NewValue(prep, f)
		res[f.Name()] = valExpr
		res[f.Attname()] = valExpr
		colSubst[f.Column()] = rawColSubst{hasParam: true, param: prep, field: f}
	}
	// Second pass: generated fields.
	for _, f := range meta.ConcreteFields {
		if !f.IsGenerated() {
			continue
		}
		gf, ok := f.(*GeneratedField)
		if !ok || gf.Expression == nil {
			continue
		}
		genExpr := replaceRawAndColRefs(gf.Expression, res, colSubst, b)
		res[f.Name()] = genExpr
		res[f.Attname()] = genExpr
	}
	return res
}

type rawColSubst struct {
	sql      string
	hasParam bool
	param    any
	field    Field
}

type rawSubstExpr struct {
	BaseExpression
	parts      []string
	slotParams []any
	slotFields []Field
	baseParams []any
}

func (e *rawSubstExpr) AsSQL(c *SQLCompiler, b backend.Backend) (string, []any, error) {
	if len(e.slotParams) == 0 {
		sqlStr := ""
		if len(e.parts) > 0 {
			sqlStr = e.parts[0]
		}
		return fmt.Sprintf("(%s)", sqlStr), append([]any(nil), e.baseParams...), nil
	}
	var sb strings.Builder
	args := make([]any, 0, len(e.baseParams)+len(e.slotParams))
	args = append(args, e.baseParams...)
	sb.WriteByte('(')
	for i, part := range e.parts {
		sb.WriteString(part)
		if i < len(e.slotParams) {
			ph := "?"
			if c != nil {
				ph = c.NextPlaceholder()
			}
			if b != nil && b.Vendor() == "postgresql" && i < len(e.slotFields) && e.slotFields[i] != nil {
				if dt := pgCastTypeForField(e.slotFields[i], b); dt != "" {
					ph = fmt.Sprintf("CAST(%s AS %s)", ph, dt)
				}
			}
			sb.WriteString(ph)
			args = append(args, e.slotParams[i])
		}
	}
	sb.WriteByte(')')
	return sb.String(), args, nil
}

func (e *rawSubstExpr) ResolveExpression(_ *Query, _ bool, _ map[string]struct{}, _ bool, _ bool) (Expression, error) {
	return e, nil
}

func (e *rawSubstExpr) RelabeledClone(_ map[string]string) Expression {
	return e.Clone()
}

func (e *rawSubstExpr) Clone() Expression {
	return &rawSubstExpr{
		BaseExpression: BaseExpression{OutputField: e.OutputField},
		parts:          append([]string(nil), e.parts...),
		slotParams:     append([]any(nil), e.slotParams...),
		slotFields:     append([]Field(nil), e.slotFields...),
		baseParams:     append([]any(nil), e.baseParams...),
	}
}

func pgCastTypeForField(f Field, b backend.Backend) string {
	if f == nil || b == nil {
		return ""
	}
	dt := f.DBType(b)
	if strings.HasPrefix(dt, "numeric(0") {
		return "numeric"
	}
	return dt
}

func replaceRawAndColRefs(expr Expression, exprMap map[string]Expression, colSubst map[string]rawColSubst, b backend.Backend) Expression {
	if expr == nil {
		return nil
	}
	switch v := expr.(type) {
	case *Col:
		if v.Target != nil {
			if rep, ok := exprMap[v.Target.Name()]; ok {
				return rep.Clone()
			}
			if rep, ok := exprMap[v.Target.Attname()]; ok {
				return rep.Clone()
			}
		}
		return v.Clone()
	case *FExpr:
		if rep, ok := exprMap[v.Name]; ok {
			return rep.Clone()
		}
		return v.Clone()
	case *RawSQL:
		return substituteRawSQLColumns(v, colSubst)
	}
	cp := expr.Clone()
	srcs := cp.GetSourceExpressions()
	if len(srcs) > 0 {
		updated := make([]Expression, len(srcs))
		for i, s := range srcs {
			updated[i] = replaceRawAndColRefs(s, exprMap, colSubst, b)
		}
		cp.SetSourceExpressions(updated)
	}
	return cp
}

func substituteRawSQLColumns(v *RawSQL, colSubst map[string]rawColSubst) Expression {
	rawSQL := v.SQL
	if len(colSubst) == 0 || !strings.Contains(rawSQL, `"`) {
		return v.Clone()
	}
	var parts []string
	var slotParams []any
	var slotFields []Field
	var sb strings.Builder
	inSingleQuote := false
	for i := 0; i < len(rawSQL); i++ {
		ch := rawSQL[i]
		if ch == '\'' {
			inSingleQuote = !inSingleQuote
			sb.WriteByte(ch)
			continue
		}
		if !inSingleQuote && ch == '"' {
			end := strings.IndexByte(rawSQL[i+1:], '"')
			if end >= 0 {
				ident := rawSQL[i+1 : i+1+end]
				if sub, ok := colSubst[ident]; ok {
					if sub.hasParam {
						parts = append(parts, sb.String())
						sb.Reset()
						slotParams = append(slotParams, sub.param)
						slotFields = append(slotFields, sub.field)
					} else {
						sb.WriteString(sub.sql)
					}
					i = i + 1 + end
					continue
				}
			}
		}
		sb.WriteByte(ch)
	}
	parts = append(parts, sb.String())
	return &rawSubstExpr{
		BaseExpression: BaseExpression{OutputField: v.OutputField},
		parts:          parts,
		slotParams:     slotParams,
		slotFields:     slotFields,
		baseParams:     append([]any(nil), v.Params...),
	}
}

func validateUniqueConstraint(ctx context.Context, db *conn.DB, meta *ModelMeta, instance Model, c ConstraintDef, exclSet map[string]struct{}) error {
	if len(c.Fields) == 0 && len(c.Expressions) == 0 {
		return nil
	}
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if c.Condition != nil && qNodeRefsExcluded(meta, c.Condition, exclSet) {
		return nil
	}

	nullsNotDistinct := c.NullsDistinct != nil && !*c.NullsDistinct
	qs := NewQuerySet[Model](db, meta)

	if len(c.Fields) > 0 {
		filters := make(KV, len(c.Fields))
		var generatedFields []*GeneratedField
		for _, fname := range c.Fields {
			f, err := meta.GetField(fname)
			if err != nil {
				return err
			}
			if isFieldExcluded(meta, f, exclSet) {
				return nil
			}
			if gf, isGen := f.(*GeneratedField); isGen {
				generatedFields = append(generatedFields, gf)
				continue
			}
			val, err := instance.GetFieldValue(f.Attname())
			if err != nil {
				return err
			}
			if f.HasDBDefault() && !f.IsNull() && !f.HasDefault() && instance.State().Adding && isGoZeroValue(val) {
				qs = qs.Filter(Exact(F(f.Name()), NewRawSQL(fieldDBDefaultSQL(f, db.Backend()), nil, f)))
				continue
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
		if len(filters) > 0 {
			qs = qs.Filter(filters)
		}
		if len(generatedFields) > 0 {
			exprMap := instanceFieldExprMap(db, meta, instance)
			for _, gf := range generatedFields {
				valExpr := exprMap[gf.Name()]
				if valExpr == nil {
					continue
				}
				if nullsNotDistinct {
					cond := Q(Exact(F(gf.Name()), valExpr)).Or(Q(IsNull(F(gf.Name()), true), IsNull(valExpr, true)))
					qs = qs.Filter(cond)
				} else {
					qs = qs.Filter(Exact(F(gf.Name()), valExpr))
				}
			}
		}
	} else {
		for _, expr := range c.Expressions {
			if exprRefsExcluded(meta, expr, exclSet) {
				return nil
			}
		}
		exprMap := instanceFieldExprMap(db, meta, instance)
		q := NewQuery(meta)
		for _, expr := range c.Expressions {
			checkExpr := expr
			if ob, ok := checkExpr.(*OrderBy); ok {
				checkExpr = ob.Expr
			}
			if oc, ok := checkExpr.(*OpClassExpr); ok && oc.Expr != nil {
				checkExpr = oc.Expr
			}
			resolved, err := checkExpr.ResolveExpression(q, false, nil, false, false)
			if err != nil {
				return err
			}
			rhs := replaceRawAndColRefs(resolved, exprMap, nil, db.Backend())
			if nullsNotDistinct {
				cond := Q(Exact(checkExpr, rhs)).Or(Q(IsNull(checkExpr, true), IsNull(rhs, true)))
				qs = qs.Filter(cond)
			} else {
				qs = qs.Filter(Exact(checkExpr, rhs))
			}
		}
	}

	if !instance.State().Adding && isModelPKSet(instance, meta) {
		qs = qs.Exclude(KV{"pk": instance.PK()})
	}
	if c.Condition != nil {
		// Check whether instance itself satisfies the partial constraint condition.
		matchesCond, err := evaluatePredicateOnInstance(ctx, db, meta, instance, c.Condition, nil, false)
		if err != nil {
			return nil
		}
		if !matchesCond {
			return nil
		}
		qs = qs.Filter(c.Condition)
	}

	exists, err := qs.Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		if len(c.Fields) > 0 && c.Condition == nil && c.ViolationErrorMessage == "" {
			code := c.ViolationErrorCode
			if code == "" {
				code = "unique_together"
			}
			return dberr.NewValidationError(UniqueErrorMessage(meta, c.Fields), code, map[string]any{"name": c.Name})
		}
		return dberr.NewValidationError(formatViolationMessage(c), c.ViolationErrorCode, map[string]any{"name": c.Name})
	}
	return nil
}

func validateCheckConstraint(ctx context.Context, db *conn.DB, meta *ModelMeta, instance Model, c ConstraintDef, exclSet map[string]struct{}) error {
	if c.Check == nil && c.CheckExpr == nil {
		return nil
	}
	if c.CheckExpr != nil {
		if _, isRaw := c.CheckExpr.(*RawSQL); isRaw {
			return nil
		}
		if exprRefsExcluded(meta, c.CheckExpr, exclSet) {
			return nil
		}
	}
	if c.Check != nil && qNodeRefsExcluded(meta, c.Check, exclSet) {
		return nil
	}
	if db == nil {
		return nil
	}
	coalesceNull := db.Features() == nil || db.Features().SupportsComparingBooleanExpr()
	ok, err := evaluatePredicateOnInstance(ctx, db, meta, instance, c.Check, c.CheckExpr, coalesceNull)
	if err != nil {
		return nil
	}
	if !ok {
		return dberr.NewValidationError(formatViolationMessage(c), c.ViolationErrorCode, map[string]any{"name": c.Name})
	}
	return nil
}

func validateExclusionConstraint(ctx context.Context, db *conn.DB, meta *ModelMeta, instance Model, c ConstraintDef, exclSet map[string]struct{}) error {
	if db == nil || len(c.ExclusionExprs) == 0 {
		return nil
	}
	if db.Backend() != nil && db.Backend().Vendor() != "postgresql" {
		return nil
	}
	exprMap := instanceFieldExprMap(db, meta, instance)
	q := NewQuery(meta)
	qs := Objects[Model](db, meta).All()

	for _, ex := range c.ExclusionExprs {
		lhs := ex.Expr
		if lhs == nil && ex.Field != "" {
			lhs = F(ex.Field)
		}
		if lhs == nil {
			continue
		}
		if len(exclSet) > 0 && exprRefsExcluded(meta, lhs, exclSet) {
			return nil
		}
		if oc, ok := lhs.(*OpClassExpr); ok && oc.Expr != nil {
			lhs = oc.Expr
		}
		resolved, err := lhs.ResolveExpression(q, false, nil, false, false)
		if err != nil {
			return err
		}
		rhs := replaceRawAndColRefs(resolved, exprMap, nil, db.Backend())
		if oc, ok := rhs.(*OpClassExpr); ok && oc.Expr != nil {
			rhs = oc.Expr
		}
		qs = qs.Filter(NewPostgresOperatorLookup(ex.Op, lhs, rhs))
	}

	if !instance.State().Adding && isModelPKSet(instance, meta) {
		qs = qs.Exclude(KV{"pk": instance.PK()})
	}
	if c.Condition != nil {
		matchesCond, err := evaluatePredicateOnInstance(ctx, db, meta, instance, c.Condition, nil, false)
		if err != nil {
			return nil
		}
		if !matchesCond {
			return nil
		}
		qs = qs.Filter(c.Condition)
	}

	exists, err := qs.Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return dberr.NewValidationError(formatViolationMessage(c), c.ViolationErrorCode, map[string]any{"name": c.Name})
	}
	return nil
}

func evaluatePredicateOnInstance(
	ctx context.Context,
	db *conn.DB,
	meta *ModelMeta,
	instance Model,
	qNode *QNode,
	checkExpr Expression,
	coalesceNull bool,
) (bool, error) {
	q := NewQuery(meta)
	q.AliasCols = false
	if qNode != nil {
		if err := q.AddQ(qNode); err != nil {
			return true, err
		}
	} else if checkExpr != nil {
		if err := q.AddQ(Q(checkExpr)); err != nil {
			return true, err
		}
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

	qn := db.Backend().Operations().QuoteName
	var cols []string
	var vals []any
	var genCols []string
	for _, f := range meta.ConcreteFields {
		if f.IsGenerated() {
			if gf, ok := f.(*GeneratedField); ok && gf.Expression != nil {
				genSQL, genParams, gErr := compiler.Compile(gf.Expression)
				if gErr == nil && len(genParams) == 0 {
					genCols = append(genCols, fmt.Sprintf("(%s) AS %s", genSQL, qn(f.Column())))
				}
			}
			continue
		}
		v, err := instance.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		if f.HasDBDefault() && !f.IsNull() && !f.HasDefault() && instance.State().Adding && isGoZeroValue(v) {
			cols = append(cols, fmt.Sprintf("%s AS %s", fieldDBDefaultSQL(f, db.Backend()), qn(f.Column())))
			continue
		}
		prep, err := f.GetDBPrepValue(v, db.Backend(), false)
		if err != nil {
			continue
		}
		ph := db.Backend().Operations().Placeholder(len(vals) + 1)
		if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
			if dt := pgCastTypeForField(f, db.Backend()); dt != "" {
				ph = fmt.Sprintf("CAST(%s AS %s)", ph, dt)
			}
		}
		cols = append(cols, fmt.Sprintf("%s AS %s", ph, qn(f.Column())))
		vals = append(vals, prep)
	}
	if len(cols) == 0 {
		return true, nil
	}

	var allArgs []any
	allArgs = append(allArgs, vals...)
	finalWhere := whereSQL
	if db.Backend().Operations().Placeholder(1) != "?" && len(vals) > 0 {
		c2 := NewSQLCompiler(q, db.Backend())
		c2.ParamCount = len(vals)
		c2.ParamOffset = len(vals)
		finalWhere, params, err = c2.Compile(q.Where)
		if err != nil {
			return true, err
		}
	}
	allArgs = append(allArgs, params...)

	fromExpr := fmt.Sprintf("(SELECT %s)", strings.Join(cols, ", "))
	if len(genCols) > 0 {
		fromExpr = fmt.Sprintf("(SELECT *, %s FROM %s _dgo_vals)", strings.Join(genCols, ", "), fromExpr)
	}
	whereClause := finalWhere
	if coalesceNull {
		trueLit := "1"
		if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
			trueLit = "TRUE"
		}
		whereClause = fmt.Sprintf("COALESCE((%s), %s)", finalWhere, trueLit)
	}
	sqlStr := fmt.Sprintf("SELECT 1 FROM %s %s WHERE %s", fromExpr, qn(meta.DBTable), whereClause)
	var one int
	if err := db.QueryRowContext(ctx, sqlStr, allArgs...).Scan(&one); err != nil {
		return false, nil
	}
	return one == 1, nil
}

// ValidateUnique validates unique fields, UniqueTogether tuples, and unique_for_date/month/year
// on instance's ModelMeta and all of its concrete ancestors, matching Django's Model.validate_unique().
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
	errDict := make(map[string][]*dberr.ValidationError)

	for _, m := range modelsToCheck {
		if m == nil || m.Abstract {
			continue
		}
		if _, seen := seenModels[m]; seen {
			continue
		}
		seenModels[m] = struct{}{}

		// 0. Composite primary key uniqueness check on insert.
		if m.IsCompositePK() && instance.State().Adding {
			if _, excludedPK := exclSet["pk"]; !excludedPK {
				pkFields := m.PKFields()
				filters := make(KV, len(pkFields))
				fieldLabels := make([]string, 0, len(pkFields))
				skip := false
				for _, pf := range pkFields {
					if _, exName := exclSet[pf.Name()]; exName {
						skip = true
						break
					}
					if _, exAtt := exclSet[pf.Attname()]; exAtt {
						skip = true
						break
					}
					val, err := instance.GetFieldValue(pf.Attname())
					if err != nil || isEmptyValueForUnique(val, db) {
						skip = true
						break
					}
					filters[pf.Name()] = val
					fieldLabels = append(fieldLabels, humanizeFieldName(pf.Name()))
				}
				if !skip && len(filters) == len(pkFields) {
					pkQS := NewQuerySet[Model](db, m)
					pkQS.hintInstance = instance
					exists, err := pkQS.Filter(filters).Exists(ctx)
					if err != nil {
						return err
					}
					if exists {
						errDict[dberr.NonFieldErrors] = append(errDict[dberr.NonFieldErrors], dberr.NewValidationError(
							fmt.Sprintf("%s with this %s already exists.", humanizeModelName(m), strings.Join(fieldLabels, " and ")),
							"unique_together",
							nil,
						))
					}
				}
			}
		}

		// 1. Single-field unique checks.
		for _, f := range m.LocalConcreteFields {
			if !f.IsUnique() {
				continue
			}
			if _, excluded := exclSet[f.Name()]; excluded {
				continue
			}
			if _, excluded := exclSet[f.Attname()]; excluded {
				continue
			}
			if !instance.State().Adding && isModelPKField(m, f) {
				continue
			}
			val, err := instance.GetFieldValue(f.Attname())
			if err != nil {
				continue
			}
			if f.IsPrimaryKey() {
				if !instance.State().Adding {
					continue
				}
				if isAutoFieldOrParentLink(f) && isGoZeroValue(val) {
					continue
				}
			}
			if f.HasDBDefault() && instance.State().Adding && instance.State().IsFieldUnset(f.Attname()) && isGoZeroValue(val) {
				if defVal, ok := evalDBDefaultForValidation(f); ok {
					val = defVal
				}
			}
			if _, isIP := f.(*GenericIPAddressField); isIP {
				if prep, pErr := f.GetPrepValue(val); pErr == nil {
					val = prep
				}
			}
			if isEmptyValueForUnique(val, db) {
				continue
			}
			qs := NewQuerySet[Model](db, m).Filter(KV{f.Name(): val})
			qs.hintInstance = instance
			if !instance.State().Adding && isModelPKSet(instance, m) {
				qs = qs.Exclude(KV{"pk": instance.PK()})
			}
			exists, err := qs.Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				ve := dberr.NewValidationError(
					fmt.Sprintf("%s with this %s already exists.", humanizeModelName(m), humanizeFieldName(f.Name())),
					"unique",
					nil,
				)
				if customErr, ok := applyFieldErrorMessage(f, ve).(*dberr.ValidationError); ok {
					ve = customErr
				}
				errDict[f.Name()] = append(errDict[f.Name()], ve)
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
				if _, excluded := exclSet[f.Name()]; excluded {
					skip = true
					break
				}
				if _, excluded := exclSet[f.Attname()]; excluded {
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
			qs.hintInstance = instance
			if !instance.State().Adding && isModelPKSet(instance, m) {
				qs = qs.Exclude(KV{"pk": instance.PK()})
			}
			exists, err := qs.Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				key := dberr.NonFieldErrors
				if len(ut) == 1 {
					key = ut[0]
				}
				errDict[key] = append(errDict[key], dberr.NewValidationError(
					fmt.Sprintf("%s with this %s already exists.", humanizeModelName(m), strings.Join(fieldLabels, " and ")),
					"unique_together",
					nil,
				))
			}
		}

		// 3. unique_for_date / unique_for_year / unique_for_month checks.
		for _, f := range m.LocalConcreteFields {
			if _, excluded := exclSet[f.Name()]; excluded {
				continue
			}
			bf := fieldBase(f)
			if bf == nil {
				continue
			}
			for _, dc := range []struct {
				lookup    string
				dateField string
			}{
				{"date", bf.UniqueForDate},
				{"year", bf.UniqueForYear},
				{"month", bf.UniqueForMonth},
			} {
				if dc.dateField == "" {
					continue
				}
				if _, excluded := exclSet[dc.dateField]; excluded {
					continue
				}
				val, err := instance.GetFieldValue(f.Attname())
				if err != nil || isEmptyValueForUnique(val, db) {
					continue
				}
				df, dfErr := m.GetField(dc.dateField)
				if dfErr != nil {
					continue
				}
				dVal, dErr := instance.GetFieldValue(df.Attname())
				if dErr != nil || isEmptyFieldVal(dVal) {
					continue
				}
				yr, mo, dy, ok := extractYMDForValidation(dVal)
				if !ok {
					continue
				}
				filters := KV{f.Name(): val}
				switch dc.lookup {
				case "date":
					filters[dc.dateField+"__year"] = yr
					filters[dc.dateField+"__month"] = mo
					filters[dc.dateField+"__day"] = dy
				case "year":
					filters[dc.dateField+"__year"] = yr
				case "month":
					filters[dc.dateField+"__year"] = yr
					filters[dc.dateField+"__month"] = mo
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
					ve := dberr.NewValidationError(
						fmt.Sprintf("%s must be unique for %s %s.", humanizeFieldName(f.Name()), humanizeFieldName(dc.dateField), dc.lookup),
						"unique_for_date",
						nil,
					)
					if customErr, ok := applyFieldErrorMessage(f, ve).(*dberr.ValidationError); ok {
						ve = customErr
					}
					errDict[f.Name()] = append(errDict[f.Name()], ve)
				}
			}
		}
	}
	if len(errDict) > 0 {
		return dberr.NewFieldValidationError(errDict)
	}
	return nil
}

func evalDBDefaultForValidation(f Field) (any, bool) {
	if f == nil || !f.HasDBDefault() {
		return nil, false
	}
	sqlStr := strings.TrimSpace(f.DBDefaultSQL())
	if sqlStr == "" {
		return nil, false
	}
	switch f.(type) {
	case *IntegerField, *BigIntegerField, *SmallIntegerField,
		*PositiveIntegerField, *PositiveBigIntegerField, *PositiveSmallIntegerField:
		if v, err := strconv.ParseInt(sqlStr, 10, 64); err == nil {
			return v, true
		}
	}
	if len(sqlStr) >= 2 && sqlStr[0] == '\'' && sqlStr[len(sqlStr)-1] == '\'' {
		return sqlStr[1 : len(sqlStr)-1], true
	}
	return sqlStr, true
}

func extractYMDForValidation(val any) (int, int, int, bool) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return 0, 0, 0, false
	}
	switch v := u.(type) {
	case types.Date:
		if v.IsZero() {
			return 0, 0, 0, false
		}
		return v.Year, int(v.Month), v.Day, true
	case time.Time:
		if v.IsZero() {
			return 0, 0, 0, false
		}
		return v.Year(), int(v.Month()), v.Day(), true
	default:
		return 0, 0, 0, false
	}
}

type fullCleanConfig struct {
	exclude             []string
	validateUnique      bool
	validateConstraints bool
}

// FullCleanOption configures FullCleanWithOptions.
type FullCleanOption func(*fullCleanConfig)

// WithCleanExclude excludes field names from validation without mutating the caller's slice.
func WithCleanExclude(fields ...string) FullCleanOption {
	return func(c *fullCleanConfig) {
		c.exclude = append(c.exclude, fields...)
	}
}

// WithValidateUnique enables or disables ValidateUnique during FullCleanWithOptions (default true).
func WithValidateUnique(enabled bool) FullCleanOption {
	return func(c *fullCleanConfig) {
		c.validateUnique = enabled
	}
}

// WithValidateConstraints enables or disables ValidateConstraints during FullCleanWithOptions (default true).
func WithValidateConstraints(enabled bool) FullCleanOption {
	return func(c *fullCleanConfig) {
		c.validateConstraints = enabled
	}
}

// FullClean performs CleanFields, Clean, ValidateUnique, and ValidateConstraints.
func FullClean(ctx context.Context, db *conn.DB, instance Model, exclude ...string) error {
	return FullCleanWithOptions(ctx, db, instance, WithCleanExclude(exclude...))
}

func mergeValidationErrors(dst map[string][]*dberr.ValidationError, err error) bool {
	if err == nil {
		return false
	}
	ve, ok := err.(*dberr.ValidationError)
	if !ok {
		dst[dberr.NonFieldErrors] = append(dst[dberr.NonFieldErrors], dberr.NewValidationError(err.Error(), "invalid", nil))
		return true
	}
	if len(ve.ErrorDict) > 0 {
		for k, list := range ve.ErrorDict {
			dst[k] = append(dst[k], list...)
		}
		return true
	}
	if len(ve.ErrorList) > 0 {
		dst[dberr.NonFieldErrors] = append(dst[dberr.NonFieldErrors], ve.ErrorList...)
		return true
	}
	dst[dberr.NonFieldErrors] = append(dst[dberr.NonFieldErrors], ve)
	return true
}

func formatPythonRepr(val any) string {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return "None"
	}
	switch v := u.(type) {
	case string:
		return fmt.Sprintf("'%s'", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// FullCleanWithOptions runs Django's Model.full_clean(exclude=..., validate_unique=..., validate_constraints=...).
func FullCleanWithOptions(ctx context.Context, db *conn.DB, instance Model, opts ...FullCleanOption) error {
	if instance == nil || instance.ModelMeta() == nil {
		return nil
	}
	cfg := fullCleanConfig{
		validateUnique:      true,
		validateConstraints: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	exclSet := make(map[string]struct{}, len(cfg.exclude))
	for _, e := range cfg.exclude {
		exclSet[e] = struct{}{}
	}
	meta := instance.ModelMeta()
	var activeBackend backend.Backend
	if db != nil {
		activeBackend = db.Backend()
	}

	errDict := make(map[string][]*dberr.ValidationError)

	// 1. clean_fields
	for _, f := range meta.ConcreteFields {
		if _, excluded := exclSet[f.Name()]; excluded {
			continue
		}
		if f.IsGenerated() {
			continue
		}
		val, err := instance.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		if isAutoFieldOrParentLink(f) && instance.State().Adding && isGoZeroValue(val) {
			continue
		}
		if f.HasDBDefault() && instance.State().Adding && instance.State().IsFieldUnset(f.Attname()) && isGoZeroValue(val) {
			continue
		}
		if instance.State().IsFieldUnset(f.Attname()) && !f.HasDefault() && !f.HasDBDefault() && isGoZeroValue(val) {
			val = nil
		}
		if f.IsBlank() && isEmptyFieldVal(val) {
			continue
		}
		if f.IsNull() && isEmptyFieldVal(val) && f.IsBlank() {
			continue
		}

		// Check FK / OneToOneField existence & limit_choices_to via base manager.
		if fk, isFK := asFK(f); isFK {
			if err := ValidateField(f, val, instance); err != nil {
				if ve, ok := applyFieldErrorMessage(f, err).(*dberr.ValidationError); ok {
					errDict[f.Name()] = append(errDict[f.Name()], ve)
				}
				continue
			}
			if !fk.ParentLink && db != nil && fk.TargetMeta != nil && !isEmptyFieldVal(val) {
				tf := fk.resolveTargetField()
				targetFieldName := "pk"
				if tf != nil {
					targetFieldName = tf.Name()
				}
				qs := NewBaseManager[Model](db, fk.TargetMeta).GetQuerySet()
				qs.hintInstance = instance
				qs = qs.Filter(KV{targetFieldName: val})
				if fk.LimitChoicesTo != nil {
					qs = qs.Filter(fk.LimitChoicesTo)
				}
				exists, qErr := qs.Exists(ctx)
				if qErr != nil {
					return qErr
				}
				if !exists {
					msg := fmt.Sprintf(
						"%s instance with %s %s is not a valid choice.",
						strings.ToLower(humanizeModelName(fk.TargetMeta)),
						targetFieldName,
						formatPythonRepr(val),
					)
					ve := dberr.NewValidationError(msg, "invalid_choice", nil)
					if custom, ok := applyFieldErrorMessage(f, ve).(*dberr.ValidationError); ok {
						ve = custom
					}
					errDict[f.Name()] = append(errDict[f.Name()], ve)
					continue
				}
			}
			if err := RunFieldValidators(f, val, activeBackend); err != nil {
				if ve, ok := applyFieldErrorMessage(f, err).(*dberr.ValidationError); ok {
					errDict[f.Name()] = append(errDict[f.Name()], ve)
				}
			}
			continue
		}

		// Support RawValues / invalid raw input stored in Extra if set via UnvalidatedInputs.
		cleaned, cleanErr := CleanField(f, val, instance, activeBackend)
		if cleanErr != nil {
			if ve, ok := cleanErr.(*dberr.ValidationError); ok {
				errDict[f.Name()] = append(errDict[f.Name()], ve)
			} else {
				errDict[f.Name()] = append(errDict[f.Name()], dberr.NewValidationError(cleanErr.Error(), "invalid", nil))
			}
			continue
		}
		if cleaned != nil {
			_ = instance.SetFieldValue(f.Attname(), cleaned)
		}
	}

	// 2. clean()
	if meta.CleanFunc != nil {
		if err := meta.CleanFunc(instance); err != nil {
			mergeValidationErrors(errDict, err)
		}
	}

	// 3. validate_unique() (skipping any fields that failed clean_fields/clean)
	if cfg.validateUnique && db != nil {
		uniqueExcl := append([]string(nil), cfg.exclude...)
		for k := range errDict {
			if k != dberr.NonFieldErrors {
				uniqueExcl = append(uniqueExcl, k)
			}
		}
		if err := ValidateUnique(ctx, db, instance, uniqueExcl...); err != nil {
			if _, ok := err.(*dberr.ValidationError); !ok {
				return err
			}
			mergeValidationErrors(errDict, err)
		}
	}

	// 4. validate_constraints()
	if cfg.validateConstraints && db != nil {
		if err := ValidateConstraints(ctx, db, instance, cfg.exclude...); err != nil {
			if _, ok := err.(*dberr.ValidationError); !ok {
				return err
			}
			mergeValidationErrors(errDict, err)
		}
	}

	if len(errDict) > 0 {
		return dberr.NewFieldValidationError(errDict)
	}
	return nil
}

func isModelPKField(m *ModelMeta, f Field) bool {
	if f == nil || m == nil {
		return false
	}
	if f.IsPrimaryKey() {
		return true
	}
	for _, pf := range m.PKFields() {
		if pf == f || (pf.Attname() != "" && pf.Attname() == f.Attname()) {
			return true
		}
	}
	return false
}

func isEmptyFieldVal(val any) bool {
	if val == nil {
		return true
	}
	if empty, isNullWrap := isNullWrapperEmpty(val); isNullWrap {
		return empty
	}
	if s, ok := val.(string); ok {
		return s == ""
	}
	if b, ok := val.([]byte); ok {
		return len(b) == 0
	}
	return false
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

func checkModelConstraints(m *ModelMeta) []CheckError {
	if m == nil || len(m.Constraints) == 0 {
		return nil
	}
	var errs []CheckError
	seen := make(map[string]bool)
	addMissing := func(name string, c ConstraintDef) {
		if name == "" || name == "pk" {
			return
		}
		if idx := strings.Index(name, LookupSep); idx >= 0 {
			name = name[:idx]
		}
		if name == "" || name == "pk" || seen[name] {
			return
		}
		if _, err := m.GetField(name); err != nil {
			seen[name] = true
			errs = append(errs, CheckError{
				ID:  "models.E012",
				Msg: fmt.Sprintf("'constraints' refers to the nonexistent field '%s'.", name),
				Obj: c,
			})
		}
	}
	var walkExpr func(e Expression, c ConstraintDef)
	walkExpr = func(e Expression, c ConstraintDef) {
		if e == nil {
			return
		}
		switch v := e.(type) {
		case *FExpr:
			addMissing(v.Name, c)
		case *Transform:
			if v.Lhs != nil {
				walkExpr(v.Lhs, c)
			}
		}
		for _, src := range e.GetSourceExpressions() {
			walkExpr(src, c)
		}
	}
	var walkQ func(q *QNode, c ConstraintDef)
	walkQ = func(q *QNode, c ConstraintDef) {
		if q == nil {
			return
		}
		for _, ch := range q.Children {
			switch item := ch.(type) {
			case Predicate:
				addMissing(item.Path, c)
			case KV:
				for k := range item {
					addMissing(k, c)
				}
			case *QNode:
				walkQ(item, c)
			case Expression:
				walkExpr(item, c)
			}
		}
	}
	for _, c := range m.Constraints {
		seen = make(map[string]bool)
		for _, f := range c.Fields {
			addMissing(f, c)
		}
		for _, f := range c.Include {
			addMissing(f, c)
		}
		walkQ(c.Condition, c)
		walkQ(c.Check, c)
		if c.CheckExpr != nil {
			walkExpr(c.CheckExpr, c)
		}
		for _, e := range c.Expressions {
			walkExpr(e, c)
		}
		for _, ex := range c.ExclusionExprs {
			if ex.Field != "" {
				addMissing(ex.Field, c)
			}
			if ex.Expr != nil {
				walkExpr(ex.Expr, c)
			}
		}
	}
	return errs
}
