package orm

import (
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Expression is the core SQL AST node interface modeled on Django 5.2's Expression.
type Expression interface {
	QItem
	ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error)
	AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error)
	GetSourceExpressions() []Expression
	SetSourceExpressions(exprs []Expression)
	GetOutputField() (Field, error)
	ContainsAggregate() bool
	ContainsOverClause() bool
	ContainsColumnReferences() bool
	IsSummary() bool
	Conditional() bool
	RelabeledClone(changeMap map[string]string) Expression
	Clone() Expression
	GetGroupByCols() []*Col
	SelectFormat(compiler *SQLCompiler, sql string, params []any) (string, []any)
}

// BaseExpression provides default implementations for Expression methods.
type BaseExpression struct {
	OutputField Field
}

func (BaseExpression) isQItem() {}

func (b *BaseExpression) GetSourceExpressions() []Expression { return nil }
func (b *BaseExpression) SetSourceExpressions([]Expression)  {}
func (b *BaseExpression) GetOutputField() (Field, error)     { return b.OutputField, nil }
func (b *BaseExpression) ContainsAggregate() bool            { return false }
func (b *BaseExpression) ContainsOverClause() bool           { return false }
func (b *BaseExpression) ContainsColumnReferences() bool     { return false }
func (b *BaseExpression) IsSummary() bool                    { return false }
func (b *BaseExpression) Conditional() bool {
	return b != nil && b.OutputField != nil && b.OutputField.InternalType() == "BooleanField"
}
func (b *BaseExpression) GetGroupByCols() []*Col             { return nil }
func (b *BaseExpression) AllowedDefault() bool               { return false }
func (b *BaseExpression) SelectFormat(_ *SQLCompiler, sql string, params []any) (string, []any) {
	return sql, params
}

// IsAllowedDefault reports whether expr is permitted as a database default expression.
func IsAllowedDefault(expr Expression) bool {
	if expr == nil {
		return false
	}
	if chk, ok := expr.(interface{ AllowedDefault() bool }); ok {
		return chk.AllowedDefault()
	}
	return false
}

func allSourcesAllowedDefault(exprs []Expression) bool {
	for _, e := range exprs {
		if !IsAllowedDefault(e) {
			return false
		}
	}
	return true
}

func anySourceContainsAggregate(exprs []Expression) bool {
	for _, e := range exprs {
		if e != nil && e.ContainsAggregate() {
			return true
		}
	}
	return false
}

func anySourceContainsOver(exprs []Expression) bool {
	for _, e := range exprs {
		if e != nil && e.ContainsOverClause() {
			return true
		}
	}
	return false
}

func anySourceContainsCols(exprs []Expression) bool {
	for _, e := range exprs {
		if e != nil && e.ContainsColumnReferences() {
			return true
		}
	}
	return false
}

func anySourceIsSummary(exprs []Expression) bool {
	for _, e := range exprs {
		if e != nil && e.IsSummary() {
			return true
		}
	}
	return false
}

func collectGroupByCols(exprs []Expression) []*Col {
	var cols []*Col
	for _, e := range exprs {
		if e != nil {
			cols = append(cols, e.GetGroupByCols()...)
		}
	}
	return cols
}

// asExpression converts a Go value or Expression into an Expression.
func asExpression(v any) Expression {
	if e, ok := v.(Expression); ok {
		return e
	}
	return NewValue(v)
}

// --- Col ---

// Col represents a database column reference (alias.column).
type Col struct {
	BaseExpression
	Alias  string
	Target Field
}

// NewCol constructs a Col referencing target on table alias.
func NewCol(alias string, target, outputField Field) *Col {
	if outputField == nil {
		outputField = target
	}
	return &Col{
		BaseExpression: BaseExpression{OutputField: outputField},
		Alias:          alias,
		Target:         target,
	}
}

func (c *Col) ContainsColumnReferences() bool { return true }
func (c *Col) GetGroupByCols() []*Col         { return []*Col{c} }
func (c *Col) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	return c.Clone(), nil
}
func (c *Col) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	colName := b.Operations().QuoteName(c.Target.Column())
	if c.Alias != "" {
		return fmt.Sprintf("%s.%s", compiler.QuoteNameUnlessAlias(c.Alias), colName), nil, nil
	}
	return colName, nil, nil
}
func (c *Col) RelabeledClone(changeMap map[string]string) Expression {
	cp := *c
	if mapped, ok := changeMap[c.Alias]; ok {
		cp.Alias = mapped
	}
	return &cp
}
func (c *Col) Clone() Expression {
	cp := *c
	return &cp
}

// --- Value ---

// Value represents a literal SQL parameter value.
type Value struct {
	BaseExpression
	Val     any
	ForSave bool
	SQLNull bool
}

// NewValue constructs a Value expression wrapping val and optional outputField.
func NewValue(val any, outputField ...Field) *Value {
	var out Field
	if len(outputField) > 0 {
		out = outputField[0]
	}
	return &Value{
		BaseExpression: BaseExpression{OutputField: out},
		Val:            val,
	}
}

func (v *Value) GetOutputField() (Field, error) {
	if v.OutputField != nil {
		return v.OutputField, nil
	}
	return inferOutputField(v.Val), nil
}

func (v *Value) Conditional() bool {
	if f, err := v.GetOutputField(); err == nil && f != nil && f.InternalType() == "BooleanField" {
		return true
	}
	return false
}

func inferOutputField(val any) Field {
	if val == nil {
		return nil
	}
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil
	}
	switch u.(type) {
	case bool:
		return NewBooleanField("")
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return NewIntegerField("")
	case float32, float64:
		return NewFloatField("")
	case types.Decimal:
		return NewDecimalField("", 20, 6)
	case types.Date:
		return NewDateField("")
	case types.Time:
		return NewTimeField("")
	case types.Duration, time.Duration:
		return NewDurationField("")
	case time.Time:
		return NewDateTimeField("")
	case types.UUID:
		return NewUUIDField("")
	case string:
		return NewCharField("")
	case []byte:
		return NewBinaryField("")
	default:
		return nil
	}
}

func (v *Value) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *v
	cp.ForSave = forSave
	return &cp, nil
}

func pgNullSQL(f Field, b backend.Backend) string {
	if b == nil || b.Vendor() != "postgresql" || f == nil {
		return "NULL"
	}
	switch f.InternalType() {
	case "DateField":
		return "NULL::date"
	case "DateTimeField":
		return "NULL::timestamptz"
	case "TimeField":
		return "NULL::time"
	case "DurationField":
		return "NULL::interval"
	case "DecimalField":
		return "NULL::numeric"
	case "UUIDField":
		return "NULL::uuid"
	case "IntegerField", "AutoField", "PositiveIntegerField":
		return "NULL::integer"
	case "BigIntegerField", "BigAutoField", "PositiveBigIntegerField":
		return "NULL::bigint"
	case "SmallIntegerField", "SmallAutoField", "PositiveSmallIntegerField":
		return "NULL::smallint"
	case "BooleanField":
		return "NULL::boolean"
	case "FloatField":
		return "NULL::double precision"
	case "JSONField":
		return "NULL::jsonb"
	case "ArrayField", "HStoreField", "IntegerRangeField", "BigIntegerRangeField",
		"DecimalRangeField", "DateTimeRangeField", "DateRangeField", "SearchVectorField":
		if dt := f.DBType(b); dt != "" {
			return "NULL::" + dt
		}
	case "ForeignKey", "OneToOneField":
		if dbType := f.DBType(b); dbType != "" {
			if idx := strings.IndexByte(dbType, '('); idx >= 0 {
				dbType = dbType[:idx]
			}
			return "NULL::" + dbType
		}
	}
	return "NULL"
}

func (v *Value) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	val := v.Val
	if val == nil && (v.OutputField == nil || v.OutputField.InternalType() != "JSONField" || v.SQLNull) {
		return pgNullSQL(v.OutputField, b), nil, nil
	}
	outField := v.OutputField
	if outField == nil {
		outField = inferOutputField(val)
	}
	if outField != nil {
		if v.ForSave {
			prep, err := outField.GetDBPrepSave(val, b)
			if err != nil {
				return "", nil, err
			}
			val = prep
		} else {
			prep, err := outField.GetDBPrepValue(val, b, false)
			if err != nil {
				return "", nil, err
			}
			val = prep
		}
	}
	if val == nil {
		if outField != nil && outField.InternalType() == "JSONField" && !v.SQLNull {
			val = "null"
		} else {
			return pgNullSQL(v.OutputField, b), nil, nil
		}
	}
	var castSuffix string
	if b != nil && b.Vendor() == "postgresql" {
		if v.OutputField != nil {
			switch v.OutputField.InternalType() {
			case "BinaryField":
				castSuffix = "::bytea"
			case "DateField":
				castSuffix = "::date"
			case "DateTimeField":
				castSuffix = "::timestamptz"
			case "TimeField":
				castSuffix = "::time"
			case "DurationField":
				castSuffix = "::interval"
			case "DecimalField":
				castSuffix = "::numeric"
			case "FloatField":
				castSuffix = "::double precision"
			case "JSONField":
				castSuffix = "::jsonb"
			case "UUIDField":
				castSuffix = "::uuid"
			case "GenericIPAddressField", "IPAddressField":
				castSuffix = "::inet"
			case "ArrayField", "HStoreField", "IntegerRangeField", "BigIntegerRangeField",
				"DecimalRangeField", "DateTimeRangeField", "DateRangeField", "SearchVectorField":
				if dt := v.OutputField.DBType(b); dt != "" {
					castSuffix = "::" + dt
				}
			}
		}
		if castSuffix == "" {
			switch n := val.(type) {
			case bool:
				castSuffix = "::boolean"
			case int8, int16, int32, uint8, uint16:
				castSuffix = "::integer"
			case int:
				if n >= math.MinInt32 && n <= math.MaxInt32 {
					castSuffix = "::integer"
				} else {
					castSuffix = "::bigint"
				}
			case int64:
				if n >= math.MinInt32 && n <= math.MaxInt32 {
					castSuffix = "::integer"
				} else {
					castSuffix = "::bigint"
				}
			case uint, uint32, uint64:
				castSuffix = "::bigint"
			case float32, float64:
				castSuffix = "::double precision"
			case []byte:
				castSuffix = "::bytea"
			case time.Time:
				castSuffix = "::timestamptz"
			default:
				if outField != nil {
					switch outField.InternalType() {
					case "BinaryField":
						castSuffix = "::bytea"
					case "DateField":
						castSuffix = "::date"
					case "DateTimeField":
						castSuffix = "::timestamptz"
					case "TimeField":
						castSuffix = "::time"
					case "DurationField":
						castSuffix = "::interval"
					case "DecimalField":
						castSuffix = "::numeric"
					case "UUIDField":
						castSuffix = "::uuid"
					case "GenericIPAddressField", "IPAddressField":
						castSuffix = "::inet"
					case "JSONField":
						castSuffix = "::jsonb"
					case "ArrayField", "HStoreField", "IntegerRangeField", "BigIntegerRangeField",
						"DecimalRangeField", "DateTimeRangeField", "DateRangeField", "SearchVectorField":
						if dt := outField.DBType(b); dt != "" {
							castSuffix = "::" + dt
						}
					}
				}
			}
		}
	}
	if castSuffix != "" && compiler != nil {
		if _, isBytes := val.([]byte); !isBytes {
			cacheKey := castSuffix + "|" + fmt.Sprintf("%T:%v", val, val)
			if compiler.reuseSelectParams && compiler.selectParamMap != nil {
				if existingPH, ok := compiler.selectParamMap[cacheKey]; ok {
					return existingPH, nil, nil
				}
			}
			ph := compiler.NextPlaceholder() + castSuffix
			if compiler.recordSelectParams {
				if compiler.selectParamMap == nil {
					compiler.selectParamMap = make(map[string]string)
				}
				if _, exists := compiler.selectParamMap[cacheKey]; !exists {
					compiler.selectParamMap[cacheKey] = ph
				}
			}
			return ph, []any{val}, nil
		}
	}
	ph := compiler.NextPlaceholder() + castSuffix
	if !v.ForSave && b != nil && b.Vendor() == "sqlite" && outField != nil && outField.InternalType() == "DecimalField" {
		ph = fmt.Sprintf("(CAST(%s AS NUMERIC))", ph)
	}
	return ph, []any{val}, nil
}

func (v *Value) RelabeledClone(map[string]string) Expression { return v.Clone() }
func (v *Value) Clone() Expression {
	cp := *v
	return &cp
}

func (v *Value) Equal(other any) bool {
	o, ok := other.(*Value)
	if !ok || o == nil {
		return v == nil
	}
	if v == nil {
		return false
	}
	if fmt.Sprintf("%T:%v", v.Val, v.Val) != fmt.Sprintf("%T:%v", o.Val, o.Val) {
		return false
	}
	if (v.OutputField == nil) != (o.OutputField == nil) {
		return false
	}
	if v.OutputField != nil && o.OutputField != nil {
		return v.OutputField.InternalType() == o.OutputField.InternalType()
	}
	return true
}

func (v *Value) Hash() uint64 {
	h := fnv.New64a()
	outType := ""
	if v.OutputField != nil {
		outType = v.OutputField.InternalType()
	}
	_, _ = fmt.Fprintf(h, "Value(%T:%v|%s)", v.Val, v.Val, outType)
	return h.Sum64()
}

func (v *Value) String() string {
	return fmt.Sprintf("Value(%s)", formatExprValueRepr(v.Val))
}

// ResolveOutputField resolves the output field for v, returning an error if Val is nil or of unknown type.
func (v *Value) ResolveOutputField() (Field, error) {
	if v.OutputField != nil {
		return v.OutputField, nil
	}
	if v.Val == nil {
		return nil, dberr.NewFieldError("Cannot resolve expression type, output_field is None", nil)
	}
	if f := inferOutputField(v.Val); f != nil {
		return f, nil
	}
	return nil, dberr.NewFieldError("Cannot resolve expression type, unknown output_field", nil)
}

func (v *Value) AllowedDefault() bool { return true }

func (v *Value) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "+", asExpression(rhs))
}
func (v *Value) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "-", asExpression(rhs))
}
func (v *Value) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "*", asExpression(rhs))
}
func (v *Value) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "/", asExpression(rhs))
}
func (v *Value) Mod(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "%%", asExpression(rhs))
}
func (v *Value) Pow(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "**", asExpression(rhs))
}
func (v *Value) BitAnd(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "&", asExpression(rhs))
}
func (v *Value) BitOr(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "|", asExpression(rhs))
}
func (v *Value) BitXor(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "^", asExpression(rhs))
}
func (v *Value) BitLeftShift(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, "<<", asExpression(rhs))
}
func (v *Value) BitRightShift(rhs any) *CombinedExpression {
	return NewCombinedExpression(v, ">>", asExpression(rhs))
}
func (v *Value) Negate() *NegatedExpression { return NotExpr(v) }

func formatExprValueRepr(val any) string {
	switch x := val.(type) {
	case nil:
		return "None"
	case string:
		return fmt.Sprintf("'%s'", x)
	case time.Time:
		return fmt.Sprintf("datetime.datetime(%d, %d, %d, %d, %d)", x.Year(), int(x.Month()), x.Day(), x.Hour(), x.Minute())
	default:
		return fmt.Sprint(x)
	}
}

// --- F() Expression ---

// FExpr represents a reference to a model field or annotation (Django's F()).
type FExpr struct {
	BaseExpression
	Name string
}

// F constructs a field reference expression (e.g. F("views").Add(1)).
func F(name string) *FExpr {
	return &FExpr{Name: name}
}

func (f *FExpr) ContainsColumnReferences() bool { return true }
func (f *FExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if q == nil {
		return nil, dberr.NewFieldError("cannot resolve F() without Query", nil)
	}
	return q.ResolveRef(f.Name, allowJoins, reuse, summarize)
}
func (f *FExpr) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return "", nil, dberr.NewFieldError(fmt.Sprintf("unresolved F(%q)", f.Name), nil)
}
func (f *FExpr) RelabeledClone(map[string]string) Expression { return f.Clone() }
func (f *FExpr) Clone() Expression {
	cp := *f
	return &cp
}

func (f *FExpr) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "+", asExpression(rhs))
}
func (f *FExpr) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "-", asExpression(rhs))
}
func (f *FExpr) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "*", asExpression(rhs))
}
func (f *FExpr) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "/", asExpression(rhs))
}
func (f *FExpr) Mod(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "%%", asExpression(rhs))
}
func (f *FExpr) Pow(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "**", asExpression(rhs))
}
func (f *FExpr) BitAnd(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "&", asExpression(rhs))
}
func (f *FExpr) BitOr(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "|", asExpression(rhs))
}
func (f *FExpr) BitXor(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "^", asExpression(rhs))
}
func (f *FExpr) BitLeftShift(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "<<", asExpression(rhs))
}
func (f *FExpr) BitRightShift(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, ">>", asExpression(rhs))
}
func (f *FExpr) Asc(opts ...OrderOption) *OrderBy  { return NewOrderBy(f, false, opts...) }
func (f *FExpr) Desc(opts ...OrderOption) *OrderBy { return NewOrderBy(f, true, opts...) }
func (f *FExpr) Negate() *NegatedExpression        { return NotExpr(f) }
func (f *FExpr) String() string                    { return fmt.Sprintf("F(%s)", f.Name) }

func (f *FExpr) Equal(other any) bool {
	o, ok := other.(*FExpr)
	if !ok || o == nil {
		return f == nil
	}
	return f != nil && f.Name == o.Name
}

func (f *FExpr) Hash() uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "F(%s)", f.Name)
	return h.Sum64()
}

func (f *FExpr) Index(idx int) *SliceExpr { return newSliceIndexExpr(f, idx) }
func (f *FExpr) Slice(start, stop int) *SliceExpr {
	var sPtr, ePtr *int
	s := start
	sPtr = &s
	if stop >= 0 {
		e := stop
		ePtr = &e
	}
	return newSliceRangeExpr(f, sPtr, ePtr, nil)
}
func (f *FExpr) SliceChecked(start, stop, step *int) *SliceExpr {
	return newSliceRangeExpr(f, start, stop, step)
}

func (f *FExpr) ReplaceExpressions(replacements map[string]Expression) Expression {
	if f == nil || len(replacements) == 0 {
		return f
	}
	if rep, ok := replacements[f.Name]; ok && rep != nil {
		return rep
	}
	parts := strings.Split(f.Name, LookupSep)
	if len(parts) <= 1 {
		return f
	}
	rep, ok := replacements[parts[0]]
	if !ok || rep == nil {
		return f
	}
	expr := rep.Clone()
	for _, trName := range parts[1:] {
		trCtor, found := transformRegistryLookup(trName)
		if !found {
			return f
		}
		expr = trCtor(expr)
	}
	return expr
}

// SliceExpr represents a substring slice on an expression (Django's Sliced(F(...), slice(...))).
type SliceExpr struct {
	BaseExpression
	LHS     Expression
	Start   int
	Stop    int
	HasStop bool
	Err     error
}

func newSliceIndexExpr(lhs Expression, idx int) *SliceExpr {
	if idx < 0 {
		return &SliceExpr{LHS: lhs, Err: dberr.NewFieldError("Negative indexing is not supported.", nil)}
	}
	return &SliceExpr{LHS: lhs, Start: idx, Stop: idx + 1, HasStop: true}
}

func newSliceRangeExpr(lhs Expression, start, stop, step *int) *SliceExpr {
	if step != nil {
		return &SliceExpr{LHS: lhs, Err: dberr.NewFieldError("Step argument is not supported.", nil)}
	}
	if (start != nil && *start < 0) || (stop != nil && *stop < 0) {
		return &SliceExpr{LHS: lhs, Err: dberr.NewFieldError("Negative indexing is not supported.", nil)}
	}
	sVal := 0
	if start != nil {
		sVal = *start
	}
	if stop != nil {
		if *stop < sVal {
			return &SliceExpr{LHS: lhs, Err: dberr.NewFieldError("Slice stop must be greater than slice start.", nil)}
		}
		return &SliceExpr{LHS: lhs, Start: sVal, Stop: *stop, HasStop: true}
	}
	return &SliceExpr{LHS: lhs, Start: sVal, HasStop: false}
}

func (s *SliceExpr) Index(idx int) *SliceExpr { return newSliceIndexExpr(s, idx) }
func (s *SliceExpr) Slice(start, stop int) *SliceExpr {
	var ePtr *int
	st := start
	if stop >= 0 {
		e := stop
		ePtr = &e
	}
	return newSliceRangeExpr(s, &st, ePtr, nil)
}
func (s *SliceExpr) SliceChecked(start, stop, step *int) *SliceExpr {
	return newSliceRangeExpr(s, start, stop, step)
}

func (s *SliceExpr) GetSourceExpressions() []Expression {
	if s.LHS == nil {
		return nil
	}
	return []Expression{s.LHS}
}
func (s *SliceExpr) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		s.LHS = exprs[0]
	}
}
func (s *SliceExpr) ContainsAggregate() bool  { return s.LHS != nil && s.LHS.ContainsAggregate() }
func (s *SliceExpr) ContainsOverClause() bool { return s.LHS != nil && s.LHS.ContainsOverClause() }
func (s *SliceExpr) ContainsColumnReferences() bool {
	return s.LHS != nil && s.LHS.ContainsColumnReferences()
}
func (s *SliceExpr) IsSummary() bool { return s.LHS != nil && s.LHS.IsSummary() }
func (s *SliceExpr) GetGroupByCols() []*Col {
	if s.LHS == nil {
		return nil
	}
	return s.LHS.GetGroupByCols()
}
func (s *SliceExpr) GetOutputField() (Field, error) {
	if s.OutputField != nil {
		return s.OutputField, nil
	}
	if s.LHS != nil {
		return s.LHS.GetOutputField()
	}
	return nil, nil
}
func (s *SliceExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	if s.LHS == nil {
		return nil, dberr.NewFieldError("Sliced expression has nil LHS", nil)
	}
	res, err := s.LHS.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	outF, err := res.GetOutputField()
	if err != nil {
		return nil, err
	}
	if outF != nil {
		if slicer, ok := outF.(interface {
			SliceExpression(Expression, int, *int) Expression
		}); ok {
			var length *int
			if s.HasStop {
				l := s.Stop - s.Start
				length = &l
			}
			sliced := slicer.SliceExpression(res, s.Start+1, length)
			if sliced != nil {
				return sliced.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
			}
		}
		switch outF.InternalType() {
		case "CharField", "TextField", "SlugField", "EmailField", "URLField":
		default:
			return nil, dberr.NewNotSupportedError("This field does not support slicing.", nil)
		}
	}
	cp := *s
	cp.LHS = res
	if outF != nil {
		cp.OutputField = outF
	}
	return &cp, nil
}
func (s *SliceExpr) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if s.Err != nil {
		return "", nil, s.Err
	}
	lhsSQL, params, err := compiler.Compile(s.LHS)
	if err != nil {
		return "", nil, err
	}
	start1 := s.Start + 1
	if s.HasStop {
		length := s.Stop - s.Start
		return fmt.Sprintf("SUBSTR(%s, %d, %d)", lhsSQL, start1, length), params, nil
	}
	return fmt.Sprintf("SUBSTR(%s, %d)", lhsSQL, start1), params, nil
}
func (s *SliceExpr) RelabeledClone(changeMap map[string]string) Expression {
	cp := *s
	if s.LHS != nil {
		cp.LHS = s.LHS.RelabeledClone(changeMap)
	}
	return &cp
}
func (s *SliceExpr) Clone() Expression {
	cp := *s
	if s.LHS != nil {
		cp.LHS = s.LHS.Clone()
	}
	return &cp
}

// --- OuterRef & ResolvedOuterRef ---

// OuterRefExpr references a field from an enclosing outer query inside a Subquery.
type OuterRefExpr struct {
	BaseExpression
	Name  string
	Level int
}

// OuterRef constructs an OuterRef expression for use inside Subquery/Exists.
// Accepts either a string field path or a nested *OuterRefExpr (e.g. OuterRef(OuterRef("name"))).
func OuterRef(nameOrOuter any) *OuterRefExpr {
	switch v := nameOrOuter.(type) {
	case *OuterRefExpr:
		if v == nil {
			return &OuterRefExpr{Level: 1}
		}
		lvl := v.Level
		if lvl <= 0 {
			lvl = 1
		}
		return &OuterRefExpr{Name: v.Name, Level: lvl + 1}
	case string:
		return &OuterRefExpr{Name: v, Level: 1}
	default:
		return &OuterRefExpr{Name: fmt.Sprint(v), Level: 1}
	}
}

func bumpOuterRefLevel(expr Expression) Expression {
	if expr == nil {
		return nil
	}
	switch v := expr.(type) {
	case *ColPairs:
		cp := v.Clone().(*ColPairs)
		cp.OuterLevel++
		return cp
	case *ResolvedOuterRef:
		cp := *v
		cp.Level++
		return &cp
	case *OuterRefExpr:
		cp := *v
		cp.Level++
		return &cp
	default:
		cp := expr.Clone()
		srcs := cp.GetSourceExpressions()
		if len(srcs) == 0 {
			return cp
		}
		changed := false
		updated := make([]Expression, len(srcs))
		for i, src := range srcs {
			if src == nil {
				continue
			}
			rep := bumpOuterRefLevel(src)
			updated[i] = rep
			if rep != src {
				changed = true
			}
		}
		if changed {
			cp.SetSourceExpressions(updated)
		}
		return cp
	}
}

func resolveOuterRefTarget(targetQ *Query, name string, allowJoins bool, reuse map[string]struct{}, summarize bool) (Expression, error) {
	res, err := targetQ.ResolveRef(name, allowJoins, reuse, summarize)
	if err != nil {
		return nil, err
	}
	if res != nil && res.ContainsOverClause() {
		return nil, dberr.NewNotSupportedError(fmt.Sprintf("Referencing outer query window expression is not supported: %s.", name), nil)
	}
	return bumpOuterRefLevel(res), nil
}

func (o *OuterRefExpr) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(o, "+", asExpression(rhs))
}
func (o *OuterRefExpr) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(o, "-", asExpression(rhs))
}
func (o *OuterRefExpr) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(o, "*", asExpression(rhs))
}
func (o *OuterRefExpr) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(o, "/", asExpression(rhs))
}
func (o *OuterRefExpr) Index(idx int) *SliceExpr { return newSliceIndexExpr(o, idx) }
func (o *OuterRefExpr) Slice(start, stop int) *SliceExpr {
	var ePtr *int
	st := start
	if stop >= 0 {
		e := stop
		ePtr = &e
	}
	return newSliceRangeExpr(o, &st, ePtr, nil)
}
func (o *OuterRefExpr) SliceChecked(start, stop, step *int) *SliceExpr {
	return newSliceRangeExpr(o, start, stop, step)
}
func (o *OuterRefExpr) String() string { return fmt.Sprintf("OuterRef(%s)", o.Name) }

func (o *OuterRefExpr) ContainsColumnReferences() bool { return true }
func (o *OuterRefExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	lvl := o.Level
	if lvl <= 0 {
		lvl = 1
	}
	targetQ := q
	for i := 0; i < lvl && targetQ != nil; i++ {
		targetQ = targetQ.OuterQuery
	}
	if targetQ != nil {
		return resolveOuterRefTarget(targetQ, o.Name, allowJoins, reuse, summarize)
	}
	return &ResolvedOuterRef{Name: o.Name, Level: lvl}, nil
}
func (o *OuterRefExpr) AsSQL(*SQLCompiler, backend.Backend) (string, []any, error) {
	return "", nil, dberr.NewFieldError(fmt.Sprintf("OuterRef(%q) can only be used inside a Subquery", o.Name), nil)
}
func (o *OuterRefExpr) RelabeledClone(map[string]string) Expression { return o.Clone() }
func (o *OuterRefExpr) Clone() Expression                           { cp := *o; return &cp }

// ResolvedOuterRef is an OuterRef bound to a subquery pending resolution against the outer query.
type ResolvedOuterRef struct {
	BaseExpression
	Name  string
	Level int
}

func (r *ResolvedOuterRef) ContainsColumnReferences() bool { return true }
func (r *ResolvedOuterRef) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if r.Level > 1 {
		targetQ := q
		for i := 0; i < r.Level && targetQ != nil; i++ {
			targetQ = targetQ.OuterQuery
		}
		if targetQ != nil {
			return resolveOuterRefTarget(targetQ, r.Name, allowJoins, reuse, summarize)
		}
		return r.Clone(), nil
	}
	if q != nil && q.OuterQuery != nil {
		return resolveOuterRefTarget(q.OuterQuery, r.Name, allowJoins, reuse, summarize)
	}
	if q != nil {
		return q.ResolveRef(r.Name, allowJoins, reuse, summarize)
	}
	return r.Clone(), nil
}
func (r *ResolvedOuterRef) AsSQL(*SQLCompiler, backend.Backend) (string, []any, error) {
	return "", nil, dberr.NewFieldError("This queryset contains a reference to an outer query and may only be used in a subquery.", nil)
}
func (r *ResolvedOuterRef) RelabeledClone(map[string]string) Expression { return r.Clone() }
func (r *ResolvedOuterRef) Clone() Expression                           { cp := *r; return &cp }

// --- CombinedExpression ---

// CombinedExpression combines LHS and RHS expressions with an operator (+, -, *, /, etc.).
type CombinedExpression struct {
	BaseExpression
	LHS       Expression
	Connector string
	RHS       Expression
}

// NewCombinedExpression constructs a CombinedExpression.
func NewCombinedExpression(lhs Expression, connector string, rhs Expression, outputField ...Field) *CombinedExpression {
	var out Field
	if len(outputField) > 0 {
		out = outputField[0]
	}
	return &CombinedExpression{
		BaseExpression: BaseExpression{OutputField: out},
		LHS:            lhs,
		Connector:      connector,
		RHS:            rhs,
	}
}

func (c *CombinedExpression) GetSourceExpressions() []Expression { return []Expression{c.LHS, c.RHS} }
func (c *CombinedExpression) SetSourceExpressions(exprs []Expression) {
	if len(exprs) >= 2 {
		c.LHS = exprs[0]
		c.RHS = exprs[1]
	}
}
func (c *CombinedExpression) ContainsAggregate() bool {
	return anySourceContainsAggregate(c.GetSourceExpressions())
}
func (c *CombinedExpression) ContainsOverClause() bool {
	return anySourceContainsOver(c.GetSourceExpressions())
}
func (c *CombinedExpression) ContainsColumnReferences() bool {
	return anySourceContainsCols(c.GetSourceExpressions())
}
func (c *CombinedExpression) IsSummary() bool { return anySourceIsSummary(c.GetSourceExpressions()) }
func (c *CombinedExpression) GetGroupByCols() []*Col {
	return collectGroupByCols(c.GetSourceExpressions())
}
func (c *CombinedExpression) AllowedDefault() bool {
	return allSourcesAllowedDefault(c.GetSourceExpressions())
}

func (c *CombinedExpression) GetOutputField() (Field, error) {
	if c.OutputField != nil {
		return c.OutputField, nil
	}
	var lhsField, rhsField Field
	var lhsType, rhsType string
	if c.LHS != nil {
		if f, err := c.LHS.GetOutputField(); err == nil && f != nil {
			lhsField = f
			lhsType = f.InternalType()
		}
	}
	if c.RHS != nil {
		if f, err := c.RHS.GetOutputField(); err == nil && f != nil {
			rhsField = f
			rhsType = f.InternalType()
		}
	}
	conn := c.Connector
	if conn == "%%" {
		conn = "%"
	}
	isTemporal := func(t string) bool {
		return t == "DateField" || t == "DateTimeField" || t == "TimeField"
	}
	isPosInt := func(t string) bool {
		return t == "PositiveIntegerField" || t == "PositiveBigIntegerField" || t == "PositiveSmallIntegerField"
	}
	isIntType := func(t string) bool {
		switch t {
		case "IntegerField", "BigIntegerField", "SmallIntegerField", "PositiveIntegerField", "PositiveBigIntegerField", "PositiveSmallIntegerField", "AutoField", "BigAutoField", "SmallAutoField":
			return true
		}
		return false
	}
	isNumeric := func(t string) bool {
		return isIntType(t) || t == "FloatField" || t == "DecimalField"
	}
	isNilValue := func(e Expression) bool {
		v, ok := e.(*Value)
		return ok && v != nil && v.Val == nil && v.OutputField == nil
	}

	// Temporal / Duration combinations matching Django _connector_combinations
	if conn == "-" && (lhsType == "DateField" || lhsType == "DateTimeField") && (rhsType == "DateField" || rhsType == "DateTimeField") {
		return NewDurationField(""), nil
	}
	if conn == "-" && lhsType == "TimeField" && rhsType == "TimeField" {
		return NewDurationField(""), nil
	}
	if (conn == "+" || conn == "-") && lhsType == "DurationField" && rhsType == "DurationField" {
		return NewDurationField(""), nil
	}
	if conn == "+" && ((lhsType == "DateField" || lhsType == "DateTimeField") && rhsType == "DurationField" || (rhsType == "DateField" || rhsType == "DateTimeField") && lhsType == "DurationField") {
		return NewDateTimeField(""), nil
	}
	if conn == "-" && (lhsType == "DateField" || lhsType == "DateTimeField") && rhsType == "DurationField" {
		return NewDateTimeField(""), nil
	}
	if conn == "+" && ((lhsType == "TimeField" && rhsType == "DurationField") || (rhsType == "TimeField" && lhsType == "DurationField")) {
		return NewTimeField(""), nil
	}
	if conn == "-" && lhsType == "TimeField" && rhsType == "DurationField" {
		return NewTimeField(""), nil
	}
	if (conn == "*" || conn == "/") && ((lhsType == "DurationField" && isNumeric(rhsType)) || (rhsType == "DurationField" && isNumeric(lhsType))) {
		return NewDurationField(""), nil
	}
	if isTemporal(lhsType) || isTemporal(rhsType) || lhsType == "DurationField" || rhsType == "DurationField" {
		return nil, dberr.NewFieldError(fmt.Sprintf("Cannot infer type of '%s' expression involving these types: %s, %s. You must set output_field.", conn, lhsType, rhsType), nil)
	}

	// Bitwise operators only on integers
	if conn == "&" || conn == "|" || conn == "^" || conn == "<<" || conn == ">>" {
		if isIntType(lhsType) && isIntType(rhsType) {
			return NewIntegerField(""), nil
		}
		return nil, dberr.NewFieldError(fmt.Sprintf("Cannot infer type of '%s' expression involving these types: %s, %s. You must set output_field.", conn, lhsType, rhsType), nil)
	}

	// Numeric + NULL Value(nil)
	if lhsField == nil && isNilValue(c.LHS) && isNumeric(rhsType) {
		return rhsField, nil
	}
	if rhsField == nil && isNilValue(c.RHS) && isNumeric(lhsType) {
		return lhsField, nil
	}

	if lhsType != "" && rhsType != "" {
		if isPosInt(lhsType) && isPosInt(rhsType) && conn != "-" {
			return NewPositiveIntegerField(""), nil
		}
		if isIntType(lhsType) && isIntType(rhsType) {
			return NewIntegerField(""), nil
		}
		if (lhsType == "DecimalField" && isIntType(rhsType)) || (rhsType == "DecimalField" && isIntType(lhsType)) || (lhsType == "DecimalField" && rhsType == "DecimalField") {
			return NewDecimalField("", 20, 6), nil
		}
		if (lhsType == "FloatField" && isIntType(rhsType)) || (rhsType == "FloatField" && isIntType(lhsType)) || (lhsType == "FloatField" && rhsType == "FloatField") {
			return NewFloatField(""), nil
		}
		return nil, dberr.NewFieldError(fmt.Sprintf("Cannot infer type of '%s' expression involving these types: %s, %s. You must set output_field.", conn, lhsType, rhsType), nil)
	}
	if lhsType != "" || rhsType != "" {
		return nil, dberr.NewFieldError(fmt.Sprintf("Cannot infer type of '%s' expression involving these types: %s, %s. You must set output_field.", conn, lhsType, rhsType), nil)
	}
	return nil, nil
}

func (c *CombinedExpression) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	lhs, err := c.LHS.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	rhs, err := c.RHS.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	if _, isCP := lhs.(*ColPairs); isCP {
		return nil, dberr.NewFieldError("CombinedExpression expression does not support composite primary keys.", nil)
	}
	if _, isCP := rhs.(*ColPairs); isCP {
		return nil, dberr.NewFieldError("CombinedExpression expression does not support composite primary keys.", nil)
	}
	cp := *c
	cp.LHS = lhs
	cp.RHS = rhs
	return &cp, nil
}

func (c *CombinedExpression) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	lhsSQL, lhsParams, err := compiler.Compile(c.LHS)
	if err != nil {
		return "", nil, err
	}
	rhsSQL, rhsParams, err := compiler.Compile(c.RHS)
	if err != nil {
		return "", nil, err
	}
	params := append(lhsParams, rhsParams...)
	conn := c.Connector
	if conn == "%%" {
		conn = "%"
	}

	var lhsType, rhsType string
	if c.LHS != nil {
		if f, err := c.LHS.GetOutputField(); err == nil && f != nil {
			lhsType = f.InternalType()
		}
	}
	if c.RHS != nil {
		if f, err := c.RHS.GetOutputField(); err == nil && f != nil {
			rhsType = f.InternalType()
		}
	}
	isTemporal := func(t string) bool {
		return t == "DateField" || t == "DateTimeField" || t == "TimeField"
	}
	if (conn == "*" || conn == "/") && (isTemporal(lhsType) || isTemporal(rhsType)) {
		return "", nil, dberr.NewDatabaseError(fmt.Sprintf("Invalid connector for timedelta: %s.", conn), nil)
	}
	if b != nil && b.Vendor() == "sqlite" {
		if conn == "-" && isTemporal(lhsType) && isTemporal(rhsType) {
			if lhsType == "TimeField" && rhsType == "TimeField" {
				return fmt.Sprintf("django_time_diff(%s, %s)", lhsSQL, rhsSQL), params, nil
			}
			return fmt.Sprintf("django_timestamp_diff(%s, %s)", lhsSQL, rhsSQL), params, nil
		}
		if (lhsType == "DurationField" || rhsType == "DurationField") && lhsType != rhsType {
			switch conn {
			case "+", "-", "*", "/":
				return fmt.Sprintf("(django_format_dtdelta('%s', %s, %s))", conn, lhsSQL, rhsSQL), params, nil
			default:
				return "", nil, dberr.NewDatabaseError(fmt.Sprintf("Invalid connector for timedelta: %s.", conn), nil)
			}
		}
		if conn == "**" {
			return fmt.Sprintf("POWER(%s, %s)", lhsSQL, rhsSQL), params, nil
		}
		if conn == "^" {
			return fmt.Sprintf("BITXOR(%s, %s)", lhsSQL, rhsSQL), params, nil
		}
	} else if b != nil && b.Vendor() == "postgresql" {
		if conn == "-" && lhsType == "DateField" && rhsType == "DateField" {
			return fmt.Sprintf("(interval '1 day' * (%s - %s))", lhsSQL, rhsSQL), params, nil
		}
		if conn == "**" {
			return fmt.Sprintf("POWER(%s, %s)", lhsSQL, rhsSQL), params, nil
		}
		if conn == "^" {
			return fmt.Sprintf("(%s # %s)", lhsSQL, rhsSQL), params, nil
		}
	} else {
		if conn == "**" {
			return fmt.Sprintf("POWER(%s, %s)", lhsSQL, rhsSQL), params, nil
		}
		if conn == "^" {
			return fmt.Sprintf("(%s ^ %s)", lhsSQL, rhsSQL), params, nil
		}
	}

	sqlStr := fmt.Sprintf("(%s %s %s)", lhsSQL, conn, rhsSQL)
	if b != nil && b.Vendor() == "sqlite" {
		if outF, err := c.GetOutputField(); err == nil && outF != nil && outF.InternalType() == "DecimalField" {
			sqlStr = fmt.Sprintf("CAST(%s AS NUMERIC)", sqlStr)
		}
	}
	return sqlStr, params, nil
}

func (c *CombinedExpression) RelabeledClone(changeMap map[string]string) Expression {
	cp := *c
	if c.LHS != nil {
		cp.LHS = c.LHS.RelabeledClone(changeMap)
	}
	if c.RHS != nil {
		cp.RHS = c.RHS.RelabeledClone(changeMap)
	}
	return &cp
}

func (c *CombinedExpression) Clone() Expression {
	cp := *c
	if c.LHS != nil {
		cp.LHS = c.LHS.Clone()
	}
	if c.RHS != nil {
		cp.RHS = c.RHS.Clone()
	}
	return &cp
}

func (c *CombinedExpression) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "+", asExpression(rhs))
}
func (c *CombinedExpression) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "-", asExpression(rhs))
}
func (c *CombinedExpression) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "*", asExpression(rhs))
}
func (c *CombinedExpression) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "/", asExpression(rhs))
}
func (c *CombinedExpression) Mod(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "%%", asExpression(rhs))
}
func (c *CombinedExpression) Pow(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "**", asExpression(rhs))
}
func (c *CombinedExpression) BitAnd(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "&", asExpression(rhs))
}
func (c *CombinedExpression) BitOr(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "|", asExpression(rhs))
}
func (c *CombinedExpression) BitXor(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "^", asExpression(rhs))
}
func (c *CombinedExpression) BitLeftShift(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "<<", asExpression(rhs))
}
func (c *CombinedExpression) BitRightShift(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, ">>", asExpression(rhs))
}
func (c *CombinedExpression) Negate() *NegatedExpression { return NotExpr(c) }
func (c *CombinedExpression) String() string {
	return fmt.Sprintf("<CombinedExpression: %v %s %v>", c.LHS, c.Connector, c.RHS)
}

// --- ExpressionWrapper ---

// ExpressionWrapper wraps an inner Expression or QItem with an explicit OutputField.
type ExpressionWrapper struct {
	BaseExpression
	Expr Expression
	Item QItem
}

// NewExpressionWrapper constructs an ExpressionWrapper.
func NewExpressionWrapper(expr QItem, outputField Field) *ExpressionWrapper {
	ex, _ := expr.(Expression)
	return &ExpressionWrapper{
		BaseExpression: BaseExpression{OutputField: outputField},
		Expr:           ex,
		Item:           expr,
	}
}

func (e *ExpressionWrapper) GetSourceExpressions() []Expression {
	if e.Expr == nil {
		return nil
	}
	return []Expression{e.Expr}
}
func (e *ExpressionWrapper) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		e.Expr = exprs[0]
	}
}
func (e *ExpressionWrapper) Conditional() bool {
	if e.Expr != nil && e.Expr.Conditional() {
		return true
	}
	if _, ok := e.Item.(*QNode); ok {
		return true
	}
	return e.OutputField != nil && e.OutputField.InternalType() == "BooleanField"
}
func (e *ExpressionWrapper) ContainsAggregate() bool {
	return e.Expr != nil && e.Expr.ContainsAggregate()
}
func (e *ExpressionWrapper) ContainsOverClause() bool {
	return e.Expr != nil && e.Expr.ContainsOverClause()
}
func (e *ExpressionWrapper) ContainsColumnReferences() bool {
	return e.Expr != nil && e.Expr.ContainsColumnReferences()
}
func (e *ExpressionWrapper) IsSummary() bool      { return e.Expr != nil && e.Expr.IsSummary() }
func (e *ExpressionWrapper) AllowedDefault() bool { return IsAllowedDefault(e.Expr) }
func (e *ExpressionWrapper) GetGroupByCols() []*Col {
	if e.Expr == nil {
		return nil
	}
	return e.Expr.GetGroupByCols()
}
func (e *ExpressionWrapper) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	var inner Expression
	var err error
	if e.Expr != nil {
		inner, err = e.Expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	} else if qn, ok := e.Item.(*QNode); ok {
		inner, err = qn.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	} else if e.Item != nil {
		inner, err = Q(e.Item).ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	}
	if err != nil {
		return nil, err
	}
	return &ExpressionWrapper{
		BaseExpression: BaseExpression{OutputField: e.OutputField},
		Expr:           inner,
		Item:           e.Item,
	}, nil
}
func (e *ExpressionWrapper) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	sqlStr, params, err := compiler.Compile(e.Expr)
	if err != nil {
		return "", nil, err
	}
	if b != nil && b.Vendor() == "postgresql" && e.OutputField != nil {
		switch e.OutputField.InternalType() {
		case "DecimalField":
			sqlStr = b.Operations().CastSQL(sqlStr, "numeric")
		case "FloatField":
			sqlStr = b.Operations().CastSQL(sqlStr, "double precision")
		case "JSONField":
			sqlStr = b.Operations().CastSQL(sqlStr, "jsonb")
		case "UUIDField":
			sqlStr = b.Operations().CastSQL(sqlStr, "uuid")
		case "DateField":
			sqlStr = b.Operations().CastSQL(sqlStr, "date")
		case "DateTimeField":
			sqlStr = b.Operations().CastSQL(sqlStr, "timestamptz")
		case "TimeField":
			sqlStr = b.Operations().CastSQL(sqlStr, "time")
		}
	}
	return sqlStr, params, nil
}
func (e *ExpressionWrapper) RelabeledClone(changeMap map[string]string) Expression {
	var expr Expression
	if e.Expr != nil {
		expr = e.Expr.RelabeledClone(changeMap)
	}
	return &ExpressionWrapper{
		BaseExpression: BaseExpression{OutputField: e.OutputField},
		Expr:           expr,
		Item:           e.Item,
	}
}
func (e *ExpressionWrapper) Clone() Expression {
	var expr Expression
	if e.Expr != nil {
		expr = e.Expr.Clone()
	}
	var item QItem = e.Item
	if qn, ok := e.Item.(*QNode); ok && qn != nil {
		item = qn.Clone()
	}
	return &ExpressionWrapper{
		BaseExpression: BaseExpression{OutputField: e.OutputField},
		Expr:           expr,
		Item:           item,
	}
}

// --- Func ---

// Func represents a SQL function call (Django's Func).
type Func struct {
	BaseExpression
	Function           string
	Template           string // default "%(function)s(%(expressions)s)"
	ArgJoiner          string // default ", "
	Expressions        []Expression
	Extra              map[string]string
	WindowCompatible   bool
	ForceAggregate     bool
	DisallowedDefault  bool
	Err                error
	CustomSQL          func(f *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error)
	ResolveOutputField func(f *Func) (Field, error)
}

// NewFunc constructs a Func expression.
func NewFunc(function string, args ...any) *Func {
	exprs := make([]Expression, len(args))
	for i, a := range args {
		if s, ok := a.(string); ok {
			exprs[i] = F(s)
		} else {
			exprs[i] = asExpression(a)
		}
	}
	return &Func{
		Function:    function,
		Template:    "%(function)s(%(expressions)s)",
		ArgJoiner:   ", ",
		Expressions: exprs,
	}
}

func (f *Func) Asc(opts ...OrderOption) *OrderBy  { return NewOrderBy(f, false, opts...) }
func (f *Func) Desc(opts ...OrderOption) *OrderBy { return NewOrderBy(f, true, opts...) }
func (f *Func) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "+", asExpression(rhs))
}
func (f *Func) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "-", asExpression(rhs))
}
func (f *Func) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "*", asExpression(rhs))
}
func (f *Func) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "/", asExpression(rhs))
}
func (f *Func) Mod(rhs any) *CombinedExpression {
	return NewCombinedExpression(f, "%%", asExpression(rhs))
}

func (f *Func) GetSourceExpressions() []Expression      { return f.Expressions }
func (f *Func) SetSourceExpressions(exprs []Expression) { f.Expressions = exprs }
func (f *Func) ContainsAggregate() bool {
	return f.ForceAggregate || anySourceContainsAggregate(f.Expressions)
}
func (f *Func) ContainsOverClause() bool       { return anySourceContainsOver(f.Expressions) }
func (f *Func) ContainsColumnReferences() bool { return anySourceContainsCols(f.Expressions) }
func (f *Func) IsSummary() bool                { return anySourceIsSummary(f.Expressions) }
func (f *Func) GetGroupByCols() []*Col         { return collectGroupByCols(f.Expressions) }
func (f *Func) AllowedDefault() bool {
	return !f.DisallowedDefault && allSourcesAllowedDefault(f.Expressions)
}
func (f *Func) GetOutputField() (Field, error) {
	if f.OutputField != nil {
		return f.OutputField, nil
	}
	if f.ResolveOutputField != nil {
		return f.ResolveOutputField(f)
	}
	if len(f.Expressions) > 0 && f.Expressions[0] != nil {
		return f.Expressions[0].GetOutputField()
	}
	return nil, nil
}

func (f *Func) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	cp := *f
	cp.Expressions = make([]Expression, len(f.Expressions))
	for i, e := range f.Expressions {
		res, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if _, isCP := res.(*ColPairs); isCP {
			name := f.Function
			if strings.EqualFold(name, "CAST") {
				name = "Cast"
			}
			return nil, dberr.NewFieldError(fmt.Sprintf("%s expression does not support composite primary keys.", name), nil)
		}
		cp.Expressions[i] = res
	}
	return &cp, nil
}

func emptyResultSetValue(expr Expression) (any, bool) {
	switch e := expr.(type) {
	case *Ref:
		if e != nil && e.Source != nil {
			return emptyResultSetValue(e.Source)
		}
	case *Subquery:
		return nil, true
	case *Exists:
		return false, true
	case *Aggregate:
		if e.Function == "COUNT" {
			return int64(0), true
		}
		return nil, true
	case *Func:
		if strings.EqualFold(e.Function, "COALESCE") {
			for _, arg := range e.Expressions {
				v, ok := emptyResultSetValue(arg)
				if !ok || v != nil {
					return v, ok
				}
			}
			return nil, true
		}
	case *ExpressionWrapper:
		return emptyResultSetValue(e.Expr)
	}
	return nil, false
}

func compileFuncArg(compiler *SQLCompiler, e Expression) (string, []any, error) {
	sqlStr, params, err := compiler.Compile(e)
	if err == dberr.ErrEmptyResultSet {
		if val, ok := emptyResultSetValue(e); ok {
			return compiler.Compile(NewValue(val))
		}
		return "", nil, dberr.ErrEmptyResultSet
	}
	if err == dberr.ErrFullResultSet {
		return compiler.Compile(NewValue(true))
	}
	return sqlStr, params, err
}

func (f *Func) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if f.Err != nil {
		return "", nil, f.Err
	}
	if f.CustomSQL != nil {
		return f.CustomSQL(f, compiler, b)
	}
	argSQLs := make([]string, 0, len(f.Expressions))
	var params []any
	for _, e := range f.Expressions {
		sqlStr, p, err := compileFuncArg(compiler, e)
		if err != nil {
			return "", nil, err
		}
		argSQLs = append(argSQLs, sqlStr)
		params = append(params, p...)
	}
	joiner := f.ArgJoiner
	if joiner == "" {
		joiner = ", "
	}
	tmpl := f.Template
	if tmpl == "" {
		tmpl = "%(function)s(%(expressions)s)"
	}
	rendered := strings.ReplaceAll(tmpl, "%(function)s", f.Function)
	rendered = strings.ReplaceAll(rendered, "%(expressions)s", strings.Join(argSQLs, joiner))
	for k, v := range f.Extra {
		rendered = strings.ReplaceAll(rendered, "%("+k+")s", v)
	}
	return rendered, params, nil
}

func (f *Func) RelabeledClone(changeMap map[string]string) Expression {
	cp := *f
	cp.Expressions = make([]Expression, len(f.Expressions))
	for i, e := range f.Expressions {
		cp.Expressions[i] = e.RelabeledClone(changeMap)
	}
	return &cp
}

func (f *Func) Clone() Expression {
	cp := *f
	cp.Expressions = make([]Expression, len(f.Expressions))
	for i, e := range f.Expressions {
		cp.Expressions[i] = e.Clone()
	}
	return &cp
}

// --- Case & When ---

// When represents a single WHEN ... THEN ... branch inside Case.
type When struct {
	BaseExpression
	Condition QItem
	CondExpr  Expression
	Then      Expression
	Err       error
}

// NewWhen constructs a When branch.
func NewWhen(condition QItem, thenVal any) *When {
	w := &When{
		Condition: condition,
		Then:      asExpression(thenVal),
	}
	switch c := condition.(type) {
	case nil:
		w.Err = dberr.NewFieldError("When() supports a Q object, a boolean expression, or lookups as a condition.", nil)
	case *QNode:
		if c == nil || (!c.Negated && len(c.Children) == 0) {
			w.Err = dberr.NewFieldError("An empty Q() can't be used as a When() condition.", nil)
		}
	case KV:
		if len(c) == 0 {
			w.Err = dberr.NewFieldError("An empty Q() can't be used as a When() condition.", nil)
		}
	case Expression:
		if !c.Conditional() {
			w.Err = dberr.NewFieldError("When() supports a Q object, a boolean expression, or lookups as a condition.", nil)
		}
	}
	return w
}

func (w *When) GetSourceExpressions() []Expression {
	return []Expression{w.CondExpr, w.Then}
}
func (w *When) SetSourceExpressions(exprs []Expression) {
	if len(exprs) >= 2 {
		w.Condition = nil
		w.CondExpr = exprs[0]
		w.Then = exprs[1]
	}
}
func (w *When) ContainsAggregate() bool  { return anySourceContainsAggregate(w.GetSourceExpressions()) }
func (w *When) ContainsOverClause() bool { return anySourceContainsOver(w.GetSourceExpressions()) }
func (w *When) ContainsColumnReferences() bool {
	return anySourceContainsCols(w.GetSourceExpressions())
}
func (w *When) IsSummary() bool        { return anySourceIsSummary(w.GetSourceExpressions()) }
func (w *When) GetGroupByCols() []*Col { return collectGroupByCols(w.GetSourceExpressions()) }
func (w *When) AllowedDefault() bool {
	if !IsAllowedDefault(w.Then) {
		return false
	}
	if w.CondExpr != nil {
		return IsAllowedDefault(w.CondExpr)
	}
	if expr, ok := w.Condition.(Expression); ok {
		return IsAllowedDefault(expr)
	}
	if qn, ok := w.Condition.(*QNode); ok {
		return qNodeAllowedDefault(qn)
	}
	return false
}

func qNodeAllowedDefault(qn *QNode) bool {
	if qn == nil {
		return false
	}
	for _, ch := range qn.Children {
		switch v := ch.(type) {
		case *QNode:
			if !qNodeAllowedDefault(v) {
				return false
			}
		case Expression:
			if !IsAllowedDefault(v) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (w *When) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if w.Err != nil {
		return nil, w.Err
	}
	cp := *w
	switch cond := w.Condition.(type) {
	case *QNode:
		res, err := cond.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.CondExpr = res
	case KV:
		res, err := Q(cond).ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.CondExpr = res
	case Predicate:
		res, err := Q(cond).ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.CondExpr = res
	case Expression:
		res, err := cond.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.CondExpr = res
	default:
		if w.CondExpr != nil {
			res, err := w.CondExpr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
			if err != nil {
				return nil, err
			}
			cp.CondExpr = res
		}
	}
	if w.Then != nil {
		resThen, err := w.Then.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if _, isCP := resThen.(*ColPairs); isCP {
			return nil, dberr.NewFieldError("When expression does not support composite primary keys.", nil)
		}
		cp.Then = resThen
	}
	return &cp, nil
}

func (w *When) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	condSQL, condParams, err := compiler.Compile(w.CondExpr)
	if err == dberr.ErrFullResultSet {
		condSQL = "1 = 1"
		condParams = nil
		err = nil
	} else if err == dberr.ErrEmptyResultSet {
		condSQL = "1 = 0"
		condParams = nil
		err = nil
	}
	if err != nil {
		return "", nil, err
	}
	thenSQL, thenParams, err := compiler.Compile(w.Then)
	if err != nil {
		return "", nil, err
	}
	params := append(condParams, thenParams...)
	return fmt.Sprintf("WHEN %s THEN %s", condSQL, thenSQL), params, nil
}

func (w *When) RelabeledClone(changeMap map[string]string) Expression {
	cp := *w
	if w.CondExpr != nil {
		cp.CondExpr = w.CondExpr.RelabeledClone(changeMap)
	}
	if w.Then != nil {
		cp.Then = w.Then.RelabeledClone(changeMap)
	}
	return &cp
}

func (w *When) Clone() Expression {
	cp := *w
	if w.CondExpr != nil {
		cp.CondExpr = w.CondExpr.Clone()
	}
	if w.Then != nil {
		cp.Then = w.Then.Clone()
	}
	return &cp
}

// Case represents a SQL CASE WHEN ... ELSE ... END expression.
type Case struct {
	BaseExpression
	Cases   []*When
	Default Expression
}

// NewCase constructs a Case expression.
func NewCase(cases []*When, defaultVal any, outputField Field) *Case {
	var def Expression
	if defaultVal != nil {
		def = asExpression(defaultVal)
	}
	return &Case{
		BaseExpression: BaseExpression{OutputField: outputField},
		Cases:          cases,
		Default:        def,
	}
}

func (c *Case) GetSourceExpressions() []Expression {
	out := make([]Expression, 0, len(c.Cases)+1)
	for _, w := range c.Cases {
		out = append(out, w)
	}
	if c.Default != nil {
		out = append(out, c.Default)
	}
	return out
}

func (c *Case) SetSourceExpressions(exprs []Expression) {
	var cases []*When
	var def Expression
	for _, e := range exprs {
		if w, ok := e.(*When); ok {
			cases = append(cases, w)
		} else {
			def = e
		}
	}
	c.Cases = cases
	c.Default = def
}

func (c *Case) ContainsAggregate() bool  { return anySourceContainsAggregate(c.GetSourceExpressions()) }
func (c *Case) ContainsOverClause() bool { return anySourceContainsOver(c.GetSourceExpressions()) }
func (c *Case) ContainsColumnReferences() bool {
	return anySourceContainsCols(c.GetSourceExpressions())
}
func (c *Case) AllowedDefault() bool { return allSourcesAllowedDefault(c.GetSourceExpressions()) }
func (c *Case) IsSummary() bool      { return anySourceIsSummary(c.GetSourceExpressions()) }
func (c *Case) GetGroupByCols() []*Col {
	if len(c.Cases) == 0 {
		if c.Default == nil {
			return nil
		}
		return c.Default.GetGroupByCols()
	}
	return collectGroupByCols(c.GetSourceExpressions())
}

func (c *Case) GetOutputField() (Field, error) {
	if c.OutputField != nil {
		return c.OutputField, nil
	}
	for _, w := range c.Cases {
		if w != nil && w.Then != nil {
			if f, err := w.Then.GetOutputField(); err == nil && f != nil {
				return f, nil
			}
		}
	}
	if c.Default != nil {
		return c.Default.GetOutputField()
	}
	return nil, nil
}

func (c *Case) Conditional() bool {
	if f, err := c.GetOutputField(); err == nil && f != nil && f.InternalType() == "BooleanField" {
		return true
	}
	return false
}

func (c *Case) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *c
	cp.Cases = make([]*When, len(c.Cases))
	for i, w := range c.Cases {
		res, err := w.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Cases[i] = res.(*When)
	}
	if c.Default != nil {
		resDef, err := c.Default.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if _, isCP := resDef.(*ColPairs); isCP {
			return nil, dberr.NewFieldError("Case expression does not support composite primary keys.", nil)
		}
		cp.Default = resDef
	}
	return &cp, nil
}

func (c *Case) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	var parts []string
	var params []any
	for _, w := range c.Cases {
		sqlStr, p, err := w.AsSQL(compiler, b)
		if err != nil {
			if err == dberr.ErrEmptyResultSet {
				continue
			}
			if err == dberr.ErrFullResultSet {
				thenSQL, thenParams, err2 := compiler.Compile(w.Then)
				if err2 != nil {
					return "", nil, err2
				}
				return thenSQL, append(params, thenParams...), nil
			}
			return "", nil, err
		}
		parts = append(parts, sqlStr)
		params = append(params, p...)
	}
	if len(parts) == 0 {
		if c.Default == nil {
			return "NULL", nil, nil
		}
		return compiler.Compile(c.Default)
	}
	var sb strings.Builder
	sb.WriteString("CASE ")
	sb.WriteString(strings.Join(parts, " "))
	if c.Default != nil {
		defSQL, defParams, err := compiler.Compile(c.Default)
		if err != nil {
			return "", nil, err
		}
		sb.WriteString(" ELSE ")
		sb.WriteString(defSQL)
		params = append(params, defParams...)
	}
	sb.WriteString(" END")
	sqlOut := sb.String()
	if b != nil && b.Vendor() == "sqlite" {
		if outF, err := c.GetOutputField(); err == nil && outF != nil && outF.InternalType() == "DecimalField" {
			sqlOut = fmt.Sprintf("(CAST(%s AS NUMERIC))", sqlOut)
		}
	} else if b != nil && b.Vendor() == "postgresql" {
		outF := c.OutputField
		if outF == nil {
			outF, _ = c.GetOutputField()
		}
		if outF != nil {
			switch outF.InternalType() {
			case "GenericIPAddressField", "IPAddressField", "TimeField", "UUIDField", "JSONField":
				dbType := outF.DBType(b)
				if idx := strings.IndexByte(dbType, '('); idx >= 0 {
					dbType = dbType[:idx]
				}
				if dbType != "" {
					sqlOut = b.Operations().CastSQL(sqlOut, dbType)
				}
			}
		}
	}
	return sqlOut, params, nil
}

func (c *Case) RelabeledClone(changeMap map[string]string) Expression {
	cp := *c
	cp.Cases = make([]*When, len(c.Cases))
	for i, w := range c.Cases {
		cp.Cases[i] = w.RelabeledClone(changeMap).(*When)
	}
	if c.Default != nil {
		cp.Default = c.Default.RelabeledClone(changeMap)
	}
	return &cp
}

func (c *Case) Clone() Expression {
	cp := *c
	cp.Cases = make([]*When, len(c.Cases))
	for i, w := range c.Cases {
		cp.Cases[i] = w.Clone().(*When)
	}
	if c.Default != nil {
		cp.Default = c.Default.Clone()
	}
	return &cp
}

func (c *Case) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "+", asExpression(rhs))
}
func (c *Case) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "-", asExpression(rhs))
}
func (c *Case) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "*", asExpression(rhs))
}
func (c *Case) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "/", asExpression(rhs))
}
func (c *Case) Mod(rhs any) *CombinedExpression {
	return NewCombinedExpression(c, "%%", asExpression(rhs))
}

func hashQItem(h io.Writer, item QItem) {
	switch v := item.(type) {
	case nil:
		_, _ = fmt.Fprint(h, "nil")
	case *QNode:
		if v == nil {
			_, _ = fmt.Fprint(h, "Q(nil)")
			return
		}
		_, _ = fmt.Fprintf(h, "Q(%s,%v,[", v.Connector, v.Negated)
		for i, ch := range v.Children {
			if i > 0 {
				_, _ = fmt.Fprint(h, ",")
			}
			hashQItem(h, ch)
		}
		_, _ = fmt.Fprint(h, "])")
	case KV:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		_, _ = fmt.Fprint(h, "KV{")
		for i, k := range keys {
			if i > 0 {
				_, _ = fmt.Fprint(h, ",")
			}
			_, _ = fmt.Fprintf(h, "%s=", k)
			hashAnyVal(h, v[k])
		}
		_, _ = fmt.Fprint(h, "}")
	case Predicate:
		_, _ = fmt.Fprintf(h, "Pred(%s=", v.Path)
		hashAnyVal(h, v.Value)
		_, _ = fmt.Fprint(h, ")")
	default:
		hashAnyVal(h, v)
	}
}

func hashAnyVal(h io.Writer, v any) {
	switch x := v.(type) {
	case interface{ Hash() uint64 }:
		_, _ = fmt.Fprintf(h, "#%d", x.Hash())
	case []string:
		_, _ = fmt.Fprint(h, "[")
		for i, elem := range x {
			if i > 0 {
				_, _ = fmt.Fprint(h, ",")
			}
			hashAnyVal(h, elem)
		}
		_, _ = fmt.Fprint(h, "]")
	case []any:
		_, _ = fmt.Fprint(h, "[")
		for i, elem := range x {
			if i > 0 {
				_, _ = fmt.Fprint(h, ",")
			}
			hashAnyVal(h, elem)
		}
		_, _ = fmt.Fprint(h, "]")
	default:
		_, _ = fmt.Fprintf(h, "%T:%v", v, v)
	}
}

// Hash returns a structural hash of When for expression identity comparison.
func (w *When) Hash() uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprint(h, "When(")
	hashQItem(h, w.Condition)
	_, _ = fmt.Fprint(h, ",")
	hashAnyVal(h, w.Then)
	_, _ = fmt.Fprint(h, ")")
	return h.Sum64()
}

// Hash returns a structural hash of Case for expression identity comparison.
func (c *Case) Hash() uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprint(h, "Case([")
	for i, w := range c.Cases {
		if i > 0 {
			_, _ = fmt.Fprint(h, ",")
		}
		if w != nil {
			_, _ = fmt.Fprintf(h, "%d", w.Hash())
		}
	}
	_, _ = fmt.Fprint(h, "],")
	hashAnyVal(h, c.Default)
	_, _ = fmt.Fprint(h, ",")
	if c.OutputField != nil {
		_, _ = fmt.Fprint(h, c.OutputField.InternalType())
	} else {
		_, _ = fmt.Fprint(h, "nil")
	}
	_, _ = fmt.Fprint(h, ")")
	return h.Sum64()
}

// --- Subquery & Exists ---

// Subquery wraps a Query for use inside an outer query expression.
type Subquery struct {
	BaseExpression
	Query    *Query
	Template string
}

// NewSubquery constructs a Subquery expression.
func NewSubquery(q *Query, outputField ...Field) *Subquery {
	var out Field
	if len(outputField) > 0 {
		out = outputField[0]
	}
	return &Subquery{
		BaseExpression: BaseExpression{OutputField: out},
		Query:          q,
		Template:       "(%(subquery)s)",
	}
}

func (s *Subquery) GetOutputField() (Field, error) {
	if s.OutputField != nil {
		return s.OutputField, nil
	}
	if s.Query != nil && len(s.Query.Select) == 1 {
		return s.Query.Select[0].GetOutputField()
	}
	return nil, nil
}

func (s *Subquery) Conditional() bool {
	if f, err := s.GetOutputField(); err == nil && f != nil && f.InternalType() == "BooleanField" {
		return true
	}
	return false
}

func subqueryHasOuterAliasCollision(sub *Query, outer *Query) bool {
	if sub == nil || outer == nil {
		return false
	}
	for a := range sub.AliasMap {
		if _, col := outer.AliasMap[a]; col {
			return true
		}
		if _, col := outer.ExternalAliases[a]; col {
			return true
		}
	}
	for _, cq := range sub.CombinedQueries {
		if subqueryHasOuterAliasCollision(cq, outer) {
			return true
		}
	}
	return false
}

func subqueryHasChangeCollision(sub *Query, changeMap map[string]string) bool {
	if sub == nil || len(changeMap) == 0 {
		return false
	}
	for oldA, newA := range changeMap {
		if _, isInternal := sub.AliasMap[newA]; isInternal {
			if _, renamedSelf := changeMap[newA]; !renamedSelf || oldA != newA {
				return true
			}
		}
	}
	for _, cq := range sub.CombinedQueries {
		if subqueryHasChangeCollision(cq, changeMap) {
			return true
		}
	}
	return false
}

func (s *Subquery) ResolveExpression(outer *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if s.Query == nil {
		return nil, dberr.NewFieldError("Subquery has nil Query", nil)
	}
	cp := *s
	sub := s.Query.Clone()
	sub.Subquery = true
	sub.OuterQuery = outer
	if outer != nil {
		needsBump := sub.AliasPrefix == "" || sub.AliasPrefix == "T"
		if !needsBump {
			needsBump = subqueryHasOuterAliasCollision(sub, outer)
		}
		if needsBump {
			sub.BumpPrefix(outer)
		} else {
			sub.addExternalAliasesFrom(outer)
		}
	}
	// Resolve any pending OuterRef filters/expressions inside sub.
	if err := sub.ResolveDeferredOuterRefs(); err != nil {
		return nil, err
	}
	cp.Query = sub
	return &cp, nil
}

func (s *Subquery) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if compiler != nil {
		if err := checkSubqueryDB(s.Query, compiler.Query); err != nil {
			return "", nil, err
		}
	}
	subCompiler := NewSQLCompiler(s.Query, b)
	subCompiler.ParamOffset = compiler.ParamCount
	subCompiler.ParamCount = compiler.ParamCount
	sqlStr, params, err := subCompiler.AsSQL(true, false)
	if err != nil {
		return "", nil, err
	}
	compiler.ParamCount = subCompiler.ParamCount
	tmpl := s.Template
	if tmpl == "" {
		tmpl = "(%(subquery)s)"
	}
	return strings.ReplaceAll(tmpl, "%(subquery)s", sqlStr), params, nil
}

func (s *Subquery) RelabeledClone(changeMap map[string]string) Expression {
	cp := *s
	if s.Query != nil {
		sub := s.Query.Clone()
		// If changeMap introduces an alias that collides with an internal alias of sub,
		// bump sub's own prefix first so external references aren't mixed with internal aliases.
		collides := subqueryHasChangeCollision(sub, changeMap)
		if collides {
			nextPrefix := "V"
			if sub.AliasPrefix == "V" || (sub.AliasPrefix != "" && sub.AliasPrefix != "U" && sub.AliasPrefix != "T") {
				nextPrefix = sub.AliasPrefix + "V"
			}
			sub.bumpPrefixWithName(nextPrefix, nil)
		}
		sub.ChangeAliases(changeMap)
		cp.Query = sub
	}
	return &cp
}

func (s *Subquery) Clone() Expression {
	cp := *s
	if s.Query != nil {
		cp.Query = s.Query.Clone()
	}
	return &cp
}

func (s *Subquery) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(s, "+", asExpression(rhs))
}
func (s *Subquery) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(s, "-", asExpression(rhs))
}
func (s *Subquery) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(s, "*", asExpression(rhs))
}
func (s *Subquery) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(s, "/", asExpression(rhs))
}

func (s *Subquery) Equal(other any) bool {
	o, ok := other.(*Subquery)
	if !ok || o == nil {
		return s == nil
	}
	return s == o || (s.Template == o.Template && s.Query == o.Query)
}

// Exists wraps a Subquery in an EXISTS(...) boolean expression.
type Exists struct {
	Subquery
	Negated bool
}

// NewExists constructs an Exists expression from a Query.
func NewExists(q *Query) *Exists {
	return &Exists{
		Subquery: Subquery{
			BaseExpression: BaseExpression{OutputField: NewBooleanField("")},
			Query:          q,
			Template:       "EXISTS(%(subquery)s)",
		},
	}
}

func (e *Exists) Conditional() bool { return true }

func (e *Exists) ResolveExpression(outer *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := e.Subquery.ResolveExpression(outer, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	sub := res.(*Subquery)
	// Optimize Exists subquery: clear ordering, select 1, and LIMIT 1.
	sub.Query.ClearOrdering(true, true)
	if len(sub.Query.Select) == 0 && len(sub.Query.Annotations) == 0 {
		sub.Query.ClearSelectClause()
		sub.Query.AddSelect(NewRawSQL("1", nil, NewIntegerField("")))
	}
	if !sub.Query.IsSliced() {
		one := int64(1)
		sub.Query.SetLimits(nil, &one)
	}
	return &Exists{Subquery: *sub, Negated: e.Negated}, nil
}

func (e *Exists) Not() *Exists {
	cp := e.Clone().(*Exists)
	cp.Negated = !cp.Negated
	return cp
}

func (e *Exists) Negate() *Exists { return e.Not() }

func (e *Exists) Equal(other any) bool {
	o, ok := other.(*Exists)
	if !ok || o == nil {
		return e == nil
	}
	return e == o
}

func (e *Exists) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	sqlStr, params, err := e.Subquery.AsSQL(compiler, b)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			if e.Negated {
				return "", nil, dberr.ErrFullResultSet
			}
			return "", nil, dberr.ErrEmptyResultSet
		}
		return "", nil, err
	}
	if e.Negated {
		return "NOT " + sqlStr, params, nil
	}
	return sqlStr, params, nil
}

func (e *Exists) RelabeledClone(changeMap map[string]string) Expression {
	sub := e.Subquery.RelabeledClone(changeMap).(*Subquery)
	return &Exists{Subquery: *sub, Negated: e.Negated}
}

func (e *Exists) Clone() Expression {
	sub := e.Subquery.Clone().(*Subquery)
	return &Exists{Subquery: *sub, Negated: e.Negated}
}

// --- RawSQL ---

// RawSQL embeds an explicit SQL fragment and parameters as an Expression.
type RawSQL struct {
	BaseExpression
	SQL    string
	Params []any
}

// NewRawSQL constructs a RawSQL expression.
func NewRawSQL(sql string, params []any, outputField ...Field) *RawSQL {
	var out Field
	if len(outputField) > 0 {
		out = outputField[0]
	}
	return &RawSQL{
		BaseExpression: BaseExpression{OutputField: out},
		SQL:            sql,
		Params:         append([]any(nil), params...),
	}
}

func (r *RawSQL) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if q != nil && q.Model != nil && len(q.Model.Parents) > 0 {
		lowerSQL := strings.ToLower(r.SQL)
		for _, parent := range q.Model.GetParentList() {
			for _, pf := range parent.LocalFields {
				if pf.Column() != "" && strings.Contains(lowerSQL, strings.ToLower(pf.Column())) {
					_, _ = q.ResolveRef(pf.Name(), allowJoins, reuse, summarize)
					break
				}
			}
		}
	}
	return r.Clone(), nil
}

func (r *RawSQL) Conditional() bool {
	return r.OutputField != nil && r.OutputField.InternalType() == "BooleanField"
}
func (r *RawSQL) AllowedDefault() bool { return true }

func (r *RawSQL) AsSQL(compiler *SQLCompiler, _ backend.Backend) (string, []any, error) {
	sqlStr := r.SQL
	if compiler != nil && len(r.Params) > 0 {
		sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(r.Params))
	}
	return fmt.Sprintf("(%s)", sqlStr), append([]any(nil), r.Params...), nil
}

func (r *RawSQL) RelabeledClone(map[string]string) Expression { return r.Clone() }
func (r *RawSQL) Clone() Expression {
	return &RawSQL{
		BaseExpression: BaseExpression{OutputField: r.OutputField},
		SQL:            r.SQL,
		Params:         append([]any(nil), r.Params...),
	}
}

// --- OrderBy ---

// OrderOption configures an OrderBy expression.
type OrderOption func(*OrderBy)

func WithNullsFirst() OrderOption {
	return func(o *OrderBy) { o.NullsFirst = true }
}

func WithNullsLast() OrderOption {
	return func(o *OrderBy) { o.NullsLast = true }
}

func WithNullsFirstBool(b bool) OrderOption {
	return func(o *OrderBy) {
		if !b {
			o.Err = dberr.NewFieldError("nulls_first and nulls_last values must be True or None.", nil)
			return
		}
		o.NullsFirst = true
	}
}

func WithNullsLastBool(b bool) OrderOption {
	return func(o *OrderBy) {
		if !b {
			o.Err = dberr.NewFieldError("nulls_first and nulls_last values must be True or None.", nil)
			return
		}
		o.NullsLast = true
	}
}

// OrderBy wraps an Expression with sort direction and NULLS FIRST/LAST ordering.
type OrderBy struct {
	BaseExpression
	Expr       Expression
	Descending bool
	NullsFirst bool
	NullsLast  bool
	Err        error
}

// NewOrderBy constructs an OrderBy expression.
func NewOrderBy(expr Expression, descending bool, opts ...OrderOption) *OrderBy {
	o := &OrderBy{
		Expr:       expr,
		Descending: descending,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}
	return o
}

func (o *OrderBy) GetSourceExpressions() []Expression { return []Expression{o.Expr} }
func (o *OrderBy) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		o.Expr = exprs[0]
	}
}
func (o *OrderBy) ContainsAggregate() bool  { return o.Expr != nil && o.Expr.ContainsAggregate() }
func (o *OrderBy) ContainsOverClause() bool { return o.Expr != nil && o.Expr.ContainsOverClause() }
func (o *OrderBy) ContainsColumnReferences() bool {
	return o.Expr != nil && o.Expr.ContainsColumnReferences()
}
func (o *OrderBy) GetGroupByCols() []*Col {
	if o.Expr == nil {
		return nil
	}
	return o.Expr.GetGroupByCols()
}

func (o *OrderBy) ReverseOrdering() *OrderBy {
	cp := *o
	cp.Descending = !cp.Descending
	if cp.NullsFirst {
		cp.NullsFirst = false
		cp.NullsLast = true
	} else if cp.NullsLast {
		cp.NullsLast = false
		cp.NullsFirst = true
	}
	return &cp
}

func (o *OrderBy) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if o.Err != nil {
		return nil, o.Err
	}
	if o.NullsFirst && o.NullsLast {
		return nil, dberr.NewFieldError("nulls_first and nulls_last are mutually exclusive", nil)
	}
	res, err := o.Expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	cp := *o
	cp.Expr = res
	return &cp, nil
}

func (o *OrderBy) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if o.Err != nil {
		return "", nil, o.Err
	}
	if o.NullsFirst && o.NullsLast {
		return "", nil, dberr.NewFieldError("nulls_first and nulls_last are mutually exclusive", nil)
	}
	exprSQL, params, err := compiler.Compile(o.Expr)
	if err != nil {
		return "", nil, err
	}
	dir := "ASC"
	if o.Descending {
		dir = "DESC"
	}
	var suffix string
	if o.NullsFirst {
		if b.Features().SupportsNullsOrder() {
			suffix = " NULLS FIRST"
		} else {
			return fmt.Sprintf("(%s IS NOT NULL), %s %s", exprSQL, exprSQL, dir), append(append([]any(nil), params...), params...), nil
		}
	} else if o.NullsLast {
		if b.Features().SupportsNullsOrder() {
			suffix = " NULLS LAST"
		} else {
			return fmt.Sprintf("(%s IS NULL), %s %s", exprSQL, exprSQL, dir), append(append([]any(nil), params...), params...), nil
		}
	}
	return fmt.Sprintf("%s %s%s", exprSQL, dir, suffix), params, nil
}

func (o *OrderBy) RelabeledClone(changeMap map[string]string) Expression {
	cp := *o
	if o.Expr != nil {
		cp.Expr = o.Expr.RelabeledClone(changeMap)
	}
	return &cp
}

func (o *OrderBy) Clone() Expression {
	cp := *o
	if o.Expr != nil {
		cp.Expr = o.Expr.Clone()
	}
	return &cp
}

func (o *OrderBy) Equal(other any) bool {
	oth, ok := other.(*OrderBy)
	if !ok || oth == nil {
		return o == nil
	}
	if o.Descending != oth.Descending || o.NullsFirst != oth.NullsFirst || o.NullsLast != oth.NullsLast {
		return false
	}
	return lookupArgEqual(o.Expr, oth.Expr)
}

func (o *OrderBy) Hash() uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "OrderBy(%s,%v,%v,%v)", formatLookupArgRepr(o.Expr), o.Descending, o.NullsFirst, o.NullsLast)
	return h.Sum64()
}

func (o *OrderBy) String() string {
	return fmt.Sprintf("OrderBy(%v, descending=%v)", o.Expr, o.Descending)
}

// --- Ref ---

// Ref references an annotated alias in the SELECT / GROUP BY / ORDER BY clause.
type Ref struct {
	BaseExpression
	Refs   string
	Source Expression
}

// NewRef constructs a Ref expression.
func NewRef(refs string, source Expression) *Ref {
	var out Field
	if source != nil {
		out, _ = source.GetOutputField()
	}
	return &Ref{
		BaseExpression: BaseExpression{OutputField: out},
		Refs:           refs,
		Source:         source,
	}
}

func (r *Ref) GetSourceExpressions() []Expression {
	if r.Source == nil {
		return nil
	}
	return []Expression{r.Source}
}
func (r *Ref) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		r.Source = exprs[0]
	}
}
func (r *Ref) ContainsAggregate() bool { return false }
func (r *Ref) Conditional() bool {
	if f, err := r.GetOutputField(); err == nil && f != nil && f.InternalType() == "BooleanField" {
		return true
	}
	return false
}
func (r *Ref) ContainsOverClause() bool {
	return r.Source != nil && r.Source.ContainsOverClause()
}
func (r *Ref) ContainsColumnReferences() bool {
	return r.Source != nil && r.Source.ContainsColumnReferences()
}
func (r *Ref) IsSummary() bool { return r.Source != nil && r.Source.IsSummary() }
func (r *Ref) GetGroupByCols() []*Col {
	if r.Source == nil {
		return nil
	}
	return r.Source.GetGroupByCols()
}
func (r *Ref) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *r
	if q != nil && r.Refs != "" {
		if ann, ok := q.Annotations[r.Refs]; ok && ann != nil {
			cp.Source = ann
			return &cp, nil
		}
	}
	if r.Source != nil && q != nil {
		res, err := r.Source.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Source = res
	}
	return &cp, nil
}
func (r *Ref) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return b.Operations().QuoteName(r.Refs), nil, nil
}
func (r *Ref) RelabeledClone(changeMap map[string]string) Expression {
	cp := *r
	if r.Source != nil {
		cp.Source = r.Source.RelabeledClone(changeMap)
	}
	return &cp
}
func (r *Ref) Clone() Expression {
	cp := *r
	if r.Source != nil {
		cp.Source = r.Source.Clone()
	}
	return &cp
}

// --- Star ---

// Star represents SQL `*` (used in COUNT(*)).
type Star struct {
	BaseExpression
}

func (s *Star) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	return s, nil
}
func (s *Star) AsSQL(_ *SQLCompiler, _ backend.Backend) (string, []any, error) {
	return "*", nil, nil
}
func (s *Star) RelabeledClone(map[string]string) Expression { return s }
func (s *Star) Clone() Expression                           { return &Star{} }

// --- DatabaseDefault ---

// DatabaseDefault represents SQL DEFAULT keyword (or the field's db_default SQL).
type DatabaseDefault struct {
	BaseExpression
	Field Field
}

func NewDatabaseDefault(f ...Field) *DatabaseDefault {
	var fld Field
	if len(f) > 0 {
		fld = f[0]
	}
	return &DatabaseDefault{
		BaseExpression: BaseExpression{OutputField: fld},
		Field:          fld,
	}
}

func (d *DatabaseDefault) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	return d.Clone(), nil
}
func (d *DatabaseDefault) AsSQL(_ *SQLCompiler, b backend.Backend) (string, []any, error) {
	if b != nil && !b.Features().SupportsDefaultKeywordInInsert() && d.Field != nil && d.Field.HasDBDefault() {
		if resolver, ok := d.Field.(interface {
			DBDefaultSQLForField(Field, backend.Backend) (string, error)
		}); ok {
			sqlStr, err := resolver.DBDefaultSQLForField(d.Field, b)
			if err != nil {
				return "", nil, err
			}
			return sqlStr, nil, nil
		}
		if resolver, ok := d.Field.(interface {
			DBDefaultSQLForBackend(backend.Backend) (string, error)
		}); ok {
			sqlStr, err := resolver.DBDefaultSQLForBackend(b)
			if err != nil {
				return "", nil, err
			}
			return sqlStr, nil, nil
		}
		return d.Field.DBDefaultSQL(), nil, nil
	}
	return "DEFAULT", nil, nil
}
func (d *DatabaseDefault) RelabeledClone(map[string]string) Expression { return d.Clone() }
func (d *DatabaseDefault) Clone() Expression {
	return &DatabaseDefault{BaseExpression: BaseExpression{OutputField: d.OutputField}, Field: d.Field}
}

// --- NegatedExpression (~expr) ---

// NegatedExpression represents Django's ~expr negation on conditional/boolean expressions.
type NegatedExpression struct {
	BaseExpression
	Inner Expression
}

// NotExpr constructs a NegatedExpression (~expr) over a conditional/boolean expression.
func NotExpr(expr any) *NegatedExpression {
	return &NegatedExpression{
		BaseExpression: BaseExpression{OutputField: NewBooleanField("")},
		Inner:          asExpression(expr),
	}
}

func (n *NegatedExpression) GetSourceExpressions() []Expression {
	if n.Inner == nil {
		return nil
	}
	return []Expression{n.Inner}
}
func (n *NegatedExpression) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		n.Inner = exprs[0]
	}
}
func (n *NegatedExpression) ContainsAggregate() bool {
	return n.Inner != nil && n.Inner.ContainsAggregate()
}
func (n *NegatedExpression) ContainsOverClause() bool {
	return n.Inner != nil && n.Inner.ContainsOverClause()
}
func (n *NegatedExpression) ContainsColumnReferences() bool {
	return n.Inner != nil && n.Inner.ContainsColumnReferences()
}
func (n *NegatedExpression) IsSummary() bool { return n.Inner != nil && n.Inner.IsSummary() }
func (n *NegatedExpression) GetGroupByCols() []*Col {
	if n.Inner == nil {
		return nil
	}
	return n.Inner.GetGroupByCols()
}

func (n *NegatedExpression) Conditional() bool { return true }

func isConditionalExpression(expr Expression) bool {
	switch expr.(type) {
	case *WhereNode, *Exists, Lookup, *NegatedExpression:
		return true
	}
	outField, err := expr.GetOutputField()
	if err == nil && outField != nil && outField.InternalType() == "BooleanField" {
		return true
	}
	return false
}

func (n *NegatedExpression) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if n.Inner == nil {
		return nil, dberr.NewFieldError("Cannot negate non-conditional expressions.", nil)
	}
	res, err := n.Inner.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	if !isConditionalExpression(res) {
		return nil, dberr.NewFieldError("Cannot negate non-conditional expressions.", nil)
	}
	cp := *n
	cp.Inner = res
	return &cp, nil
}

func (n *NegatedExpression) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	sqlStr, params, err := compiler.Compile(n.Inner)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return "", nil, dberr.ErrFullResultSet
		}
		if err == dberr.ErrFullResultSet {
			return "", nil, dberr.ErrEmptyResultSet
		}
		return "", nil, err
	}
	return fmt.Sprintf("NOT (%s)", sqlStr), params, nil
}

func (n *NegatedExpression) RelabeledClone(changeMap map[string]string) Expression {
	cp := *n
	if n.Inner != nil {
		cp.Inner = n.Inner.RelabeledClone(changeMap)
	}
	return &cp
}

func (n *NegatedExpression) Clone() Expression {
	cp := *n
	if n.Inner != nil {
		cp.Inner = n.Inner.Clone()
	}
	return &cp
}

func (n *NegatedExpression) Negate() *NegatedExpression { return NotExpr(n) }

func (n *NegatedExpression) Equal(other any) bool {
	o, ok := other.(*NegatedExpression)
	if !ok || o == nil {
		return n == nil
	}
	return lookupArgEqual(n.Inner, o.Inner)
}

func (n *NegatedExpression) String() string {
	return fmt.Sprintf("NegatedExpression(%v)", n.Inner)
}

// --- ExpressionList & OrderByList ---

// ExpressionList represents a comma-separated list of SQL expressions (Django's ExpressionList).
type ExpressionList struct {
	BaseExpression
	Expressions []Expression
}

// NewExpressionList constructs an ExpressionList from expressions or literal values.
func NewExpressionList(exprs ...any) *ExpressionList {
	list := make([]Expression, 0, len(exprs))
	for _, e := range exprs {
		if e != nil {
			list = append(list, asExpression(e))
		}
	}
	return &ExpressionList{Expressions: list}
}

func (el *ExpressionList) GetSourceExpressions() []Expression      { return el.Expressions }
func (el *ExpressionList) SetSourceExpressions(exprs []Expression) { el.Expressions = exprs }
func (el *ExpressionList) ContainsAggregate() bool                 { return anySourceContainsAggregate(el.Expressions) }
func (el *ExpressionList) ContainsOverClause() bool                { return anySourceContainsOver(el.Expressions) }
func (el *ExpressionList) ContainsColumnReferences() bool {
	return anySourceContainsCols(el.Expressions)
}
func (el *ExpressionList) IsSummary() bool        { return anySourceIsSummary(el.Expressions) }
func (el *ExpressionList) GetGroupByCols() []*Col { return collectGroupByCols(el.Expressions) }
func (el *ExpressionList) AllowedDefault() bool   { return allSourcesAllowedDefault(el.Expressions) }

func (el *ExpressionList) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	resolved := make([]Expression, len(el.Expressions))
	for i, e := range el.Expressions {
		r, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		resolved[i] = r
	}
	return &ExpressionList{BaseExpression: el.BaseExpression, Expressions: resolved}, nil
}

func (el *ExpressionList) AsSQL(compiler *SQLCompiler, _ backend.Backend) (string, []any, error) {
	parts := make([]string, 0, len(el.Expressions))
	var params []any
	for _, e := range el.Expressions {
		s, p, err := compiler.Compile(e)
		if err != nil {
			return "", nil, err
		}
		if s != "" {
			parts = append(parts, s)
			params = append(params, p...)
		}
	}
	return strings.Join(parts, ", "), params, nil
}

func (el *ExpressionList) RelabeledClone(changeMap map[string]string) Expression {
	cp := make([]Expression, len(el.Expressions))
	for i, e := range el.Expressions {
		cp[i] = e.RelabeledClone(changeMap)
	}
	return &ExpressionList{BaseExpression: el.BaseExpression, Expressions: cp}
}

func (el *ExpressionList) Clone() Expression {
	cp := make([]Expression, len(el.Expressions))
	for i, e := range el.Expressions {
		cp[i] = e.Clone()
	}
	return &ExpressionList{BaseExpression: el.BaseExpression, Expressions: cp}
}

func (el *ExpressionList) String() string {
	parts := make([]string, len(el.Expressions))
	for i, e := range el.Expressions {
		parts[i] = fmt.Sprint(e)
	}
	return fmt.Sprintf("ExpressionList(%s)", strings.Join(parts, ", "))
}

// OrderByList represents an ORDER BY list of OrderBy expressions (Django's OrderByList).
type OrderByList struct {
	ExpressionList
}

// NewOrderByList constructs an OrderByList from field name strings or OrderBy/Expression values.
func NewOrderByList(exprs ...any) *OrderByList {
	list := make([]Expression, 0, len(exprs))
	for _, e := range exprs {
		switch v := e.(type) {
		case *OrderBy:
			list = append(list, v)
		case string:
			if strings.HasPrefix(v, "-") {
				list = append(list, NewOrderBy(F(v[1:]), true))
			} else if strings.HasPrefix(v, "+") {
				list = append(list, NewOrderBy(F(v[1:]), false))
			} else {
				list = append(list, NewOrderBy(F(v), false))
			}
		case Expression:
			list = append(list, NewOrderBy(v, false))
		}
	}
	return &OrderByList{ExpressionList: ExpressionList{Expressions: list}}
}

func (ol *OrderByList) AllowedDefault() bool { return false }

func (ol *OrderByList) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := ol.ExpressionList.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &OrderByList{ExpressionList: *res.(*ExpressionList)}, nil
}

func (ol *OrderByList) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	s, p, err := ol.ExpressionList.AsSQL(compiler, b)
	if err != nil || s == "" {
		return s, p, err
	}
	return "ORDER BY " + s, p, nil
}

func (ol *OrderByList) RelabeledClone(changeMap map[string]string) Expression {
	return &OrderByList{ExpressionList: *ol.ExpressionList.RelabeledClone(changeMap).(*ExpressionList)}
}

func (ol *OrderByList) Clone() Expression {
	return &OrderByList{ExpressionList: *ol.ExpressionList.Clone().(*ExpressionList)}
}
