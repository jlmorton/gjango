package orm

import (
	"fmt"
	"hash/fnv"
	"math"
	"reflect"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// LookupConstructor creates a Lookup Expression for (lhs, rhs).
type LookupConstructor func(lhs Expression, rhs any) Lookup

// TransformConstructor creates a Transform Expression wrapping lhs.
type TransformConstructor func(lhs Expression) *Transform

// Lookup is a conditional expression comparing LHS against RHS (e.g. col = ?).
type Lookup interface {
	Expression
	LookupName() string
	LHS() Expression
	RHS() any
}

var (
	builtinLookups    = map[string]LookupConstructor{}
	builtinTransforms = map[string]TransformConstructor{}
)

func init() {
	RegisterLookup("exact", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("exact", lhs, rhs) })
	RegisterLookup("iexact", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("iexact", lhs, rhs) })
	RegisterLookup("contains", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("contains", lhs, rhs) })
	RegisterLookup("icontains", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("icontains", lhs, rhs) })
	RegisterLookup("startswith", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("startswith", lhs, rhs) })
	RegisterLookup("istartswith", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("istartswith", lhs, rhs) })
	RegisterLookup("endswith", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("endswith", lhs, rhs) })
	RegisterLookup("iendswith", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("iendswith", lhs, rhs) })
	RegisterLookup("gt", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("gt", lhs, rhs) })
	RegisterLookup("gte", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("gte", lhs, rhs) })
	RegisterLookup("lt", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("lt", lhs, rhs) })
	RegisterLookup("lte", func(lhs Expression, rhs any) Lookup { return newBuiltinLookup("lte", lhs, rhs) })
	RegisterLookup("in", func(lhs Expression, rhs any) Lookup { return newInLookup(lhs, rhs) })
	RegisterLookup("range", func(lhs Expression, rhs any) Lookup { return newRangeLookup(lhs, rhs) })
	RegisterLookup("isnull", func(lhs Expression, rhs any) Lookup { return newIsNullLookup(lhs, rhs) })
	RegisterLookup("regex", func(lhs Expression, rhs any) Lookup { return newRegexLookup("regex", lhs, rhs) })
	RegisterLookup("iregex", func(lhs Expression, rhs any) Lookup { return newRegexLookup("iregex", lhs, rhs) })

	for _, name := range []string{
		"year", "iso_year", "month", "day", "week", "week_day", "iso_week_day", "quarter",
		"hour", "minute", "second", "date", "time",
		"lower", "upper", "trim", "length", "abs",
	} {
		n := name
		RegisterTransform(n, func(lhs Expression) *Transform {
			return NewTransform(n, lhs)
		})
	}
}

// RegisterLookup registers a lookup constructor globally by name.
func RegisterLookup(name string, ctor LookupConstructor) {
	builtinLookups[name] = ctor
}

// RegisterTransform registers a transform constructor globally by name.
func RegisterTransform(name string, ctor TransformConstructor) {
	builtinTransforms[name] = ctor
}

func lookupRegistryLookup(name string) (LookupConstructor, bool) {
	c, ok := builtinLookups[name]
	return c, ok
}

func transformRegistryLookup(name string) (TransformConstructor, bool) {
	c, ok := builtinTransforms[name]
	return c, ok
}

// --- BuiltinLookup ---

type BuiltinLookup struct {
	BaseExpression
	Name             string
	Lhs              Expression
	Rhs              any
	RhsIsExpr        bool
	BilateralApplied bool
	TypeTag          string
}

func newBuiltinLookup(name string, lhs Expression, rhs any) *BuiltinLookup {
	_, isExpr := rhs.(Expression)
	return &BuiltinLookup{
		BaseExpression: BaseExpression{OutputField: NewBooleanField("")},
		Name:           name,
		Lhs:            lhs,
		Rhs:            rhs,
		RhsIsExpr:      isExpr,
	}
}

func wrapLookupLHS(lhs any) Expression {
	if lhs == nil {
		return NewValue(nil)
	}
	if expr, ok := lhs.(Expression); ok {
		return expr
	}
	return NewValue(lhs)
}

func wrapLookupRHS(rhs any) any {
	return rhs
}

// NewLookup constructs a generic Lookup(lhs, rhs) expression (for equality/repr/hash tests).
func NewLookup(lhs, rhs any) *BuiltinLookup {
	return &BuiltinLookup{
		BaseExpression: BaseExpression{OutputField: NewBooleanField("")},
		Name:           "lookup",
		Lhs:            wrapLookupLHS(lhs),
		Rhs:            wrapLookupRHS(rhs),
		RhsIsExpr:      isExpression(rhs),
		TypeTag:        "Lookup",
	}
}

func isExpression(v any) bool {
	_, ok := v.(Expression)
	return ok
}

// Exact constructs an Exact(lhs, rhs) lookup expression.
func Exact(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("exact", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "Exact"
	return l
}

// GreaterThan constructs a GreaterThan(lhs, rhs) lookup expression.
func GreaterThan(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("gt", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "GreaterThan"
	return l
}

// GreaterThanOrEqual constructs a GreaterThanOrEqual(lhs, rhs) lookup expression.
func GreaterThanOrEqual(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("gte", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "GreaterThanOrEqual"
	return l
}

// LessThan constructs a LessThan(lhs, rhs) lookup expression.
func LessThan(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("lt", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "LessThan"
	return l
}

// LessThanOrEqual constructs a LessThanOrEqual(lhs, rhs) lookup expression.
func LessThanOrEqual(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("lte", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "LessThanOrEqual"
	return l
}

// In constructs an In(lhs, rhs) lookup expression.
func In(lhs, rhs any) *InLookup {
	return newInLookup(wrapLookupLHS(lhs), rhs)
}

// IsNull constructs an IsNull(lhs, rhs) lookup expression.
func IsNull(lhs Expression, rhs any) *IsNullLookup {
	return newIsNullLookup(lhs, rhs)
}

// StartsWith constructs a StartsWith(lhs, rhs) lookup expression.
func StartsWith(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("startswith", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "StartsWith"
	return l
}

// YearLookupExpr represents Django's base YearLookup class.
type YearLookupExpr struct {
	BuiltinLookup
}

// NewYearLookup constructs a YearLookup(lhs, rhs) expression.
func NewYearLookup(lhs, rhs any) *YearLookupExpr {
	l := newBuiltinLookup("year", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "YearLookup"
	return &YearLookupExpr{BuiltinLookup: *l}
}

// GetBoundParams matches Django's YearLookup.get_bound_params abstract method.
func (y *YearLookupExpr) GetBoundParams(start, finish any) ([]any, error) {
	return nil, dberr.NewNotSupportedError("subclasses of YearLookup must provide a get_bound_params() method", nil)
}

func (y *YearLookupExpr) String() string {
	return fmt.Sprintf("YearLookup(%s, %s)", formatLookupArgRepr(y.Lhs), formatLookupArgRepr(y.Rhs))
}

func formatLookupArgRepr(v any) string {
	if s, ok := v.(fmt.Stringer); ok {
		return s.String()
	}
	return formatExprValueRepr(v)
}

func lookupTypeName(l *BuiltinLookup) string {
	if l.TypeTag != "" {
		return l.TypeTag
	}
	return "Lookup:" + l.Name
}

func (l *BuiltinLookup) Equal(other any) bool {
	o, ok := other.(*BuiltinLookup)
	if !ok || o == nil {
		return l == nil
	}
	if l == nil {
		return false
	}
	if lookupTypeName(l) != lookupTypeName(o) {
		return false
	}
	return lookupArgEqual(l.Lhs, o.Lhs) && lookupArgEqual(l.Rhs, o.Rhs)
}

func (l *BuiltinLookup) Hash() uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s(%s,%s)", lookupTypeName(l), formatLookupArgRepr(l.Lhs), formatLookupArgRepr(l.Rhs))
	return h.Sum64()
}

func (l *BuiltinLookup) String() string {
	tag := l.TypeTag
	if tag == "" {
		tag = "Lookup"
	}
	return fmt.Sprintf("%s(%s, %s)", tag, formatLookupArgRepr(l.Lhs), formatLookupArgRepr(l.Rhs))
}

func lookupArgEqual(a, b any) bool {
	if eq, ok := a.(interface{ Equal(any) bool }); ok {
		return eq.Equal(b)
	}
	return reflect.DeepEqual(a, b)
}

func (l *BuiltinLookup) And(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.AND, false)
}
func (l *BuiltinLookup) Or(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.OR, false)
}
func (l *BuiltinLookup) Xor(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.XOR, false)
}
func (l *BuiltinLookup) Not() *WhereNode {
	return NewWhereNodeWith([]Expression{l}, types.AND, true)
}

func (l *BuiltinLookup) LookupName() string        { return l.Name }
func (l *BuiltinLookup) LHS() Expression           { return l.Lhs }
func (l *BuiltinLookup) RHS() any                  { return l.Rhs }
func (l *BuiltinLookup) Conditional() bool         { return true }
func (l *BuiltinLookup) ContainsAggregate() bool   { return l.Lhs != nil && l.Lhs.ContainsAggregate() || (l.RhsIsExpr && l.Rhs.(Expression).ContainsAggregate()) }
func (l *BuiltinLookup) ContainsOverClause() bool  { return l.Lhs != nil && l.Lhs.ContainsOverClause() || (l.RhsIsExpr && l.Rhs.(Expression).ContainsOverClause()) }
func (l *BuiltinLookup) ContainsColumnReferences() bool {
	return (l.Lhs != nil && l.Lhs.ContainsColumnReferences()) || (l.RhsIsExpr && l.Rhs.(Expression).ContainsColumnReferences())
}
func (l *BuiltinLookup) GetSourceExpressions() []Expression {
	if l.RhsIsExpr {
		return []Expression{l.Lhs, l.Rhs.(Expression)}
	}
	return []Expression{l.Lhs}
}
func (l *BuiltinLookup) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		l.Lhs = exprs[0]
	}
	if len(exprs) > 1 && l.RhsIsExpr {
		l.Rhs = exprs[1]
	}
}
func (l *BuiltinLookup) GetGroupByCols() []*Col {
	cols := l.Lhs.GetGroupByCols()
	if l.RhsIsExpr {
		cols = append(cols, l.Rhs.(Expression).GetGroupByCols()...)
	}
	return cols
}

func prepareSubqueryForLookup(lookupName string, subq *Query, outer *Query) (*Subquery, error) {
	if subq == nil {
		return nil, dberr.NewFieldError("Subquery has nil Query", nil)
	}
	if outer != nil && subq.UsingAlias != "" && subq.UsingAlias != outer.UsingAlias {
		return nil, dberr.NewFieldError("Subqueries aren't allowed across different databases. Force the inner query to be evaluated using `list(inner_query)`.", nil)
	}
	if lookupName == "exact" && subq.IsSliced() {
		if subq.HighMark == nil || *subq.HighMark-subq.LowMark != 1 {
			return nil, dberr.NewFieldError("The QuerySet value for an exact lookup must be limited to one result using slicing.", nil)
		}
	}
	if lookupName == "exact" || lookupName == "in" {
		numCols := len(subq.Select)
		if numCols == 0 && len(subq.ValuesSelect) > 0 {
			numCols = len(subq.ValuesSelect)
		}
		if numCols > 1 {
			label := lookupName
			if label == "in" {
				label = "'in'"
			}
			return nil, dberr.NewFieldError(fmt.Sprintf("The QuerySet value for the %s lookup must have 1 selected fields (received %d)", label, numCols), nil)
		}
	}
	cloned := subq.Clone()
	if (lookupName == "exact" || lookupName == "in") && cloned.DefaultCols && !cloned.ValuesMode && len(cloned.Select) == 0 {
		if cloned.Model != nil && cloned.Model.PK != nil {
			cloned.Select = []Expression{cloned.Model.PK.GetCol(cloned.GetInitialAlias())}
			cloned.DefaultCols = false
			cloned.AnnotationMask = make(map[string]bool)
		}
	}
	return NewSubquery(cloned), nil
}

func (l *BuiltinLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *l
	if l.Lhs != nil {
		resLHS, err := l.Lhs.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Lhs = resLHS
	}
	if sq, ok := l.Rhs.(*Subquery); ok {
		if sq.Query != nil {
			if _, err := prepareSubqueryForLookup(l.Name, sq.Query, q); err != nil {
				return nil, err
			}
		}
		resRHS, err := sq.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Rhs = resRHS
		cp.RhsIsExpr = true
	} else if expr, ok := l.Rhs.(Expression); ok {
		resRHS, err := expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Rhs = resRHS
		cp.RhsIsExpr = true
	} else if subq, ok := l.Rhs.(*Query); ok {
		sq, err := prepareSubqueryForLookup(l.Name, subq, q)
		if err != nil {
			return nil, err
		}
		resRHS, err := sq.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Rhs = resRHS
		cp.RhsIsExpr = true
	} else if qsProvider, ok := l.Rhs.(interface{ RawQuery() *Query }); ok {
		if errProvider, hasErr := l.Rhs.(interface{ Err() error }); hasErr && errProvider.Err() != nil {
			return nil, errProvider.Err()
		}
		sq, err := prepareSubqueryForLookup(l.Name, qsProvider.RawQuery(), q)
		if err != nil {
			return nil, err
		}
		resRHS, err := sq.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Rhs = resRHS
		cp.RhsIsExpr = true
	}
	return &cp, nil
}

func (l *BuiltinLookup) RelabeledClone(changeMap map[string]string) Expression {
	cp := *l
	if l.Lhs != nil {
		cp.Lhs = l.Lhs.RelabeledClone(changeMap)
	}
	if l.RhsIsExpr {
		cp.Rhs = l.Rhs.(Expression).RelabeledClone(changeMap)
	}
	return &cp
}

func (l *BuiltinLookup) Clone() Expression {
	cp := *l
	if l.Lhs != nil {
		cp.Lhs = l.Lhs.Clone()
	}
	if l.RhsIsExpr {
		cp.Rhs = l.Rhs.(Expression).Clone()
	}
	return &cp
}

func (l *BuiltinLookup) processLHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	lhsSQL, params, err := compiler.Compile(l.Lhs)
	if err != nil {
		return "", nil, err
	}
	if b != nil && l.Lhs != nil {
		if outField, ferr := l.Lhs.GetOutputField(); ferr == nil && outField != nil {
			internalType := outField.InternalType()
			if fk, ok := asFK(outField); ok {
				if tf := fk.resolveTargetField(); tf != nil {
					internalType = tf.InternalType()
				}
			}
			if castTmpl := b.Operations().LookupCast(l.Name, internalType); castTmpl != "" && castTmpl != "%s" {
				lhsSQL = fmt.Sprintf(castTmpl, lhsSQL)
			}
		}
	}
	if l.Lhs != nil && l.Lhs.Conditional() && isBinaryComparisonLookup(l.Name) {
		lhsSQL = "(" + lhsSQL + ")"
	}
	return lhsSQL, params, nil
}

func isBinaryComparisonLookup(name string) bool {
	switch name {
	case "exact", "gt", "gte", "lt", "lte":
		return true
	}
	return false
}

func (l *BuiltinLookup) prepRHSValue(b backend.Backend, val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	if l.Lhs != nil {
		outField, err := l.Lhs.GetOutputField()
		if err == nil && outField != nil {
			if fk, ok := outField.(*ForeignKey); ok {
				return fk.GetDBPrepValue(val, b, false)
			}
			if o2o, ok := outField.(*OneToOneField); ok {
				return o2o.GetDBPrepValue(val, b, false)
			}
			if m, ok := val.(Model); ok {
				val = m.PK()
			}
			if isIntegerInternalType(outField.InternalType()) {
				switch f := val.(type) {
				case float64:
					if l.Name == "lt" || l.Name == "gte" {
						val = int64(math.Ceil(f))
					} else if l.Name == "gt" || l.Name == "lte" {
						val = int64(math.Floor(f))
					}
				case float32:
					if l.Name == "lt" || l.Name == "gte" {
						val = int64(math.Ceil(float64(f)))
					} else if l.Name == "gt" || l.Name == "lte" {
						val = int64(math.Floor(float64(f)))
					}
				}
			}
			return outField.GetDBPrepValue(val, b, false)
		}
	}
	if m, ok := val.(Model); ok {
		return m.PK(), nil
	}
	return val, nil
}

func isIntegerInternalType(t string) bool {
	switch t {
	case "IntegerField", "BigIntegerField", "SmallIntegerField",
		"PositiveIntegerField", "PositiveSmallIntegerField",
		"AutoField", "BigAutoField", "SmallAutoField":
		return true
	}
	return false
}

func (l *BuiltinLookup) processRHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if expr, ok := l.Rhs.(Expression); ok {
		rhsSQL, params, err := compiler.Compile(expr)
		if err != nil {
			return "", nil, err
		}
		if expr.Conditional() && isBinaryComparisonLookup(l.Name) {
			rhsSQL = "(" + rhsSQL + ")"
		}
		return rhsSQL, params, nil
	}
	if q, ok := l.Rhs.(*Query); ok {
		sq, err := prepareSubqueryForLookup(l.Name, q, compiler.Query)
		if err != nil {
			return "", nil, err
		}
		return sq.AsSQL(compiler, b)
	}
	if qsProvider, ok := l.Rhs.(interface{ RawQuery() *Query }); ok {
		if errProvider, hasErr := l.Rhs.(interface{ Err() error }); hasErr && errProvider.Err() != nil {
			return "", nil, errProvider.Err()
		}
		sq, err := prepareSubqueryForLookup(l.Name, qsProvider.RawQuery(), compiler.Query)
		if err != nil {
			return "", nil, err
		}
		return sq.AsSQL(compiler, b)
	}
	val := l.Rhs
	switch l.Name {
	case "exact", "gt", "gte", "lt", "lte":
		prep, err := l.prepRHSValue(b, val)
		if err != nil {
			return "", nil, err
		}
		val = prep
	case "iexact":
		s := fmt.Sprint(val)
		if b.Features().HasCaseInsensitiveLike() {
			val = b.Operations().FormatForLike(s)
		} else {
			val = s
		}
	case "contains", "icontains":
		val = "%" + b.Operations().FormatForLike(fmt.Sprint(val)) + "%"
	case "startswith", "istartswith":
		val = b.Operations().FormatForLike(fmt.Sprint(val)) + "%"
	case "endswith", "iendswith":
		val = "%" + b.Operations().FormatForLike(fmt.Sprint(val))
	}
	if val == nil {
		return "NULL", nil, nil
	}
	ph := compiler.NextPlaceholder()
	if l.Name == "exact" && b != nil && b.Vendor() == "sqlite" {
		if tr, ok := l.Lhs.(*Transform); ok && tr.IsJSONKeyTransform {
			return fmt.Sprintf("JSON_EXTRACT(%s, '$')", ph), []any{val}, nil
		}
	}
	if b != nil && b.Vendor() == "sqlite" && l.Lhs != nil && isBinaryComparisonLookup(l.Name) {
		if outField, err := l.Lhs.GetOutputField(); err == nil && outField != nil && outField.InternalType() == "DecimalField" {
			ph = fmt.Sprintf("(CAST(%s AS NUMERIC))", ph)
		}
	}
	return ph, []any{val}, nil
}

func (l *BuiltinLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if (l.Name == "exact" || l.Name == "iexact") && l.Rhs == nil {
		lhsSQL, params, err := l.processLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("%s IS NULL", lhsSQL), params, nil
	}

	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}

	if l.RhsIsExpr {
		if _, ok := l.Rhs.(Expression); ok {
			rhsSQL, rhsParams, err := l.processRHS(compiler, b)
			if err != nil {
				return "", nil, err
			}
			params = append(params, rhsParams...)
			return l.formatOpSQL(b, lhsSQL, rhsSQL, true), params, nil
		}
	}

	rhsSQL, rhsParams, err := l.processRHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	params = append(params, rhsParams...)
	return l.formatOpSQL(b, lhsSQL, rhsSQL, false), params, nil
}

func (l *BuiltinLookup) formatOpSQL(b backend.Backend, lhsSQL, rhsSQL string, rhsIsExpr bool) string {
	ciLike := b.Features().HasCaseInsensitiveLike()
	switch l.Name {
	case "exact":
		if rhsSQL == "NULL" {
			return fmt.Sprintf("%s IS NULL", lhsSQL)
		}
		return fmt.Sprintf("%s = %s", lhsSQL, rhsSQL)
	case "gt":
		return fmt.Sprintf("%s > %s", lhsSQL, rhsSQL)
	case "gte":
		return fmt.Sprintf("%s >= %s", lhsSQL, rhsSQL)
	case "lt":
		return fmt.Sprintf("%s < %s", lhsSQL, rhsSQL)
	case "lte":
		return fmt.Sprintf("%s <= %s", lhsSQL, rhsSQL)
	case "iexact":
		if ciLike {
			return fmt.Sprintf("%s LIKE %s ESCAPE '\\'", lhsSQL, rhsSQL)
		}
		return fmt.Sprintf("UPPER(%s) = UPPER(%s)", lhsSQL, rhsSQL)
	case "contains", "startswith", "endswith":
		if rhsIsExpr {
			pattern := patternExprRHS(l.Name, rhsSQL, b.Vendor())
			return fmt.Sprintf("%s LIKE %s ESCAPE '\\'", lhsSQL, pattern)
		}
		return fmt.Sprintf("%s LIKE %s ESCAPE '\\'", lhsSQL, rhsSQL)
	case "icontains", "istartswith", "iendswith":
		if ciLike {
			if rhsIsExpr {
				pattern := patternExprRHS(l.Name, rhsSQL, b.Vendor())
				return fmt.Sprintf("%s LIKE %s ESCAPE '\\'", lhsSQL, pattern)
			}
			return fmt.Sprintf("%s LIKE %s ESCAPE '\\'", lhsSQL, rhsSQL)
		}
		if rhsIsExpr {
			pattern := patternExprRHS(l.Name, fmt.Sprintf("UPPER(%s)", rhsSQL), b.Vendor())
			return fmt.Sprintf("UPPER(%s) LIKE %s ESCAPE '\\'", lhsSQL, pattern)
		}
		return fmt.Sprintf("UPPER(%s) LIKE UPPER(%s) ESCAPE '\\'", lhsSQL, rhsSQL)
	default:
		return fmt.Sprintf("%s = %s", lhsSQL, rhsSQL)
	}
}

func patternExprRHS(lookupName, rhsSQL, vendor string) string {
	switch lookupName {
	case "contains", "icontains":
		return fmt.Sprintf("('%%' || %s || '%%')", rhsSQL)
	case "startswith", "istartswith":
		return fmt.Sprintf("(%s || '%%')", rhsSQL)
	case "endswith", "iendswith":
		return fmt.Sprintf("('%%' || %s)", rhsSQL)
	default:
		return rhsSQL
	}
}

// --- In Lookup ---

type InLookup struct {
	BuiltinLookup
}

func newInLookup(lhs Expression, rhs any) *InLookup {
	return &InLookup{BuiltinLookup: *newBuiltinLookup("in", lhs, rhs)}
}

func (l *InLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	inL := &InLookup{BuiltinLookup: *res.(*BuiltinLookup)}
	if !inL.RhsIsExpr {
		if items, ok := sliceToAny(inL.Rhs); ok {
			hasExpr := false
			for _, it := range items {
				if _, isExpr := it.(Expression); isExpr {
					hasExpr = true
					break
				}
			}
			if hasExpr {
				resolved := make([]any, len(items))
				for i, it := range items {
					if expr, isExpr := it.(Expression); isExpr {
						r, err := expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
						if err != nil {
							return nil, err
						}
						resolved[i] = r
					} else {
						resolved[i] = it
					}
				}
				inL.Rhs = resolved
			}
		}
	}
	return inL, nil
}

func (l *InLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	inL := &InLookup{BuiltinLookup: *res.(*BuiltinLookup)}
	if !inL.RhsIsExpr {
		if items, ok := sliceToAny(inL.Rhs); ok {
			cloned := make([]any, len(items))
			changed := false
			for i, it := range items {
				if expr, isExpr := it.(Expression); isExpr {
					cloned[i] = expr.RelabeledClone(changeMap)
					changed = true
				} else {
					cloned[i] = it
				}
			}
			if changed {
				inL.Rhs = cloned
			}
		}
	}
	return inL
}

func (l *InLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	inL := &InLookup{BuiltinLookup: *res.(*BuiltinLookup)}
	if !inL.RhsIsExpr {
		if items, ok := sliceToAny(inL.Rhs); ok {
			cloned := make([]any, len(items))
			for i, it := range items {
				if expr, isExpr := it.(Expression); isExpr {
					cloned[i] = expr.Clone()
				} else {
					cloned[i] = it
				}
			}
			inL.Rhs = cloned
		}
	}
	return inL
}

func (l *InLookup) And(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.AND, false)
}
func (l *InLookup) Or(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.OR, false)
}
func (l *InLookup) Xor(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.XOR, false)
}
func (l *InLookup) Not() *WhereNode {
	return NewWhereNodeWith([]Expression{l}, types.AND, true)
}

func (l *InLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	rhs := l.Rhs
	switch v := rhs.(type) {
	case AnyQuerySet:
		rhs = v.RawQuery()
	case *ValuesQuerySet:
		if v != nil {
			rhs = v.RawQuery()
		}
	}
	if q, ok := rhs.(*Query); ok {
		lhsSQL, params, err := l.processLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		subQ := q
		if len(subQ.Select) == 0 && len(subQ.ValuesSelect) == 0 && subQ.DefaultCols && subQ.GetMeta() != nil && subQ.GetMeta().PK != nil {
			if col, isCol := l.Lhs.(*Col); isCol && col.Target != nil {
				if fk, isFK := asFK(col.Target); isFK && fk.ToField != "" && fk.TargetMeta == subQ.GetMeta() {
					subQ = q.Clone()
					subQ.ClearSelectClause()
					subQ.DefaultCols = false
					if err := subQ.AddFields([]string{fk.ToField}, false); err != nil {
						return "", nil, err
					}
				}
			}
		}
		sub, err := prepareSubqueryForLookup("in", subQ, nil)
		if err != nil {
			return "", nil, err
		}
		subSQL, subParams, err := sub.AsSQL(compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, subParams...)
		return fmt.Sprintf("%s IN %s", lhsSQL, subSQL), params, nil
	}
	if sq, ok := rhs.(*Subquery); ok {
		lhsSQL, params, err := l.processLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		subSQL, subParams, err := sq.AsSQL(compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, subParams...)
		return fmt.Sprintf("%s IN %s", lhsSQL, subSQL), params, nil
	}

	items, ok := sliceToAny(l.Rhs)
	if !ok {
		return "", nil, dberr.NewFieldError(fmt.Sprintf("__in lookup expects a slice or Query, got %T", l.Rhs), nil)
	}
	if len(items) == 0 {
		return "", nil, dberr.ErrEmptyResultSet
	}

	var exprPlaceholders []string
	var exprParams []any
	var scalarItems []any
	for _, item := range items {
		if item == nil {
			continue
		}
		if expr, ok := item.(Expression); ok {
			esql, ep, err := compiler.Compile(expr)
			if err != nil {
				return "", nil, err
			}
			exprPlaceholders = append(exprPlaceholders, esql)
			exprParams = append(exprParams, ep...)
			continue
		}
		prep, err := l.prepRHSValue(b, item)
		if err != nil {
			return "", nil, err
		}
		if prep == nil {
			continue
		}
		scalarItems = append(scalarItems, prep)
	}
	if len(exprPlaceholders) == 0 && len(scalarItems) == 0 {
		return "", nil, dberr.ErrEmptyResultSet
	}

	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	placeholders := make([]string, 0, len(exprPlaceholders)+len(scalarItems))
	placeholders = append(placeholders, exprPlaceholders...)
	params = append(params, exprParams...)
	for _, prep := range scalarItems {
		placeholders = append(placeholders, compiler.NextPlaceholder())
		params = append(params, prep)
	}
	return fmt.Sprintf("%s IN (%s)", lhsSQL, strings.Join(placeholders, ", ")), params, nil
}

func sliceToAny(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	if s, ok := v.([]any); ok {
		return s, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

// --- Range Lookup ---

type RangeLookup struct {
	BuiltinLookup
}

func newRangeLookup(lhs Expression, rhs any) *RangeLookup {
	return &RangeLookup{BuiltinLookup: *newBuiltinLookup("range", lhs, rhs)}
}

func (l *RangeLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &RangeLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *RangeLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &RangeLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *RangeLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &RangeLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *RangeLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	bounds, ok := sliceToAny(l.Rhs)
	if !ok || len(bounds) != 2 {
		return "", nil, dberr.NewFieldError("__range lookup expects a 2-element slice/array", nil)
	}
	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	var boundSQLs [2]string
	for i, bound := range bounds {
		if expr, ok := bound.(Expression); ok {
			s, p, err := compiler.Compile(expr)
			if err != nil {
				return "", nil, err
			}
			boundSQLs[i] = s
			params = append(params, p...)
		} else {
			prep, err := l.prepRHSValue(b, bound)
			if err != nil {
				return "", nil, err
			}
			boundSQLs[i] = compiler.NextPlaceholder()
			params = append(params, prep)
		}
	}
	return fmt.Sprintf("%s BETWEEN %s AND %s", lhsSQL, boundSQLs[0], boundSQLs[1]), params, nil
}

// --- IsNull Lookup ---

type IsNullLookup struct {
	BuiltinLookup
	CanUseNoneAsRHSFlag bool
}

func newIsNullLookup(lhs Expression, rhs any) *IsNullLookup {
	return &IsNullLookup{BuiltinLookup: *newBuiltinLookup("isnull", lhs, rhs)}
}

func (l *IsNullLookup) CanUseNoneAsRHS() bool { return l.CanUseNoneAsRHSFlag }

func (l *IsNullLookup) And(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.AND, false)
}
func (l *IsNullLookup) Or(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.OR, false)
}
func (l *IsNullLookup) Xor(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{l, other}, types.XOR, false)
}
func (l *IsNullLookup) Not() *WhereNode {
	return NewWhereNodeWith([]Expression{l}, types.AND, true)
}

func (l *IsNullLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if _, ok := l.Rhs.(bool); !ok {
		return nil, dberr.NewFieldError("The QuerySet value for an isnull lookup must be True or False.", nil)
	}
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &IsNullLookup{BuiltinLookup: *res.(*BuiltinLookup), CanUseNoneAsRHSFlag: l.CanUseNoneAsRHSFlag}, nil
}

func (l *IsNullLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &IsNullLookup{BuiltinLookup: *res.(*BuiltinLookup), CanUseNoneAsRHSFlag: l.CanUseNoneAsRHSFlag}
}

func (l *IsNullLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &IsNullLookup{BuiltinLookup: *res.(*BuiltinLookup), CanUseNoneAsRHSFlag: l.CanUseNoneAsRHSFlag}
}

func (l *IsNullLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	isNull, ok := l.Rhs.(bool)
	if !ok {
		return "", nil, dberr.NewFieldError("The QuerySet value for an isnull lookup must be True or False.", nil)
	}
	if val, isVal := l.Lhs.(*Value); isVal {
		isEmpty := val.Val == nil
		if !isEmpty && val.Val == "" && b.Features().InterpretsEmptyStringsAsNulls() {
			isEmpty = true
		}
		if isEmpty == isNull {
			return "", nil, dberr.ErrFullResultSet
		}
		return "", nil, dberr.ErrEmptyResultSet
	}
	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	if isNull {
		return fmt.Sprintf("%s IS NULL", lhsSQL), params, nil
	}
	return fmt.Sprintf("%s IS NOT NULL", lhsSQL), params, nil
}

// --- Regex / IRegex Lookup ---

type RegexLookup struct {
	BuiltinLookup
}

func newRegexLookup(name string, lhs Expression, rhs any) *RegexLookup {
	return &RegexLookup{BuiltinLookup: *newBuiltinLookup(name, lhs, rhs)}
}

func (l *RegexLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &RegexLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *RegexLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &RegexLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *RegexLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &RegexLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *RegexLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	rhsSQL, rhsParams, err := l.processRHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	params = append(params, rhsParams...)
	sqlExpr, err := b.Operations().RegexLookupSQL(l.Name, lhsSQL, rhsSQL)
	if err != nil {
		return "", nil, err
	}
	return sqlExpr, params, nil
}

// --- Date/Time Transforms ---

// Transform wraps an LHS expression for lookup/extract transforms (e.g. year, month, date, time).
type Transform struct {
	BaseExpression
	LookupName         string
	Lhs                Expression
	TZName             string
	Template           string
	IsJSONKeyTransform bool
	CustomSQL          func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error)
}

// NewJSONKeyTransform constructs a JSON key/index extraction transform on lhs.
func NewJSONKeyTransform(key string, lhs Expression) *Transform {
	return &Transform{
		BaseExpression:     BaseExpression{OutputField: NewJSONField("")},
		LookupName:         key,
		Lhs:                lhs,
		IsJSONKeyTransform: true,
	}
}

// NewTransform constructs a Transform for lookupName on lhs.
func NewTransform(lookupName string, lhs Expression) *Transform {
	var out Field
	switch lookupName {
	case "date":
		out = NewDateField("")
	case "time":
		out = NewTimeField("")
	case "lower", "upper", "trim":
		out = NewTextField("")
	default:
		out = NewIntegerField("")
	}
	return &Transform{
		BaseExpression: BaseExpression{OutputField: out},
		LookupName:     lookupName,
		Lhs:            lhs,
	}
}

func (t *Transform) GetSourceExpressions() []Expression { return []Expression{t.Lhs} }
func (t *Transform) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		t.Lhs = exprs[0]
	}
}
func (t *Transform) ContainsAggregate() bool        { return t.Lhs != nil && t.Lhs.ContainsAggregate() }
func (t *Transform) ContainsOverClause() bool       { return t.Lhs != nil && t.Lhs.ContainsOverClause() }
func (t *Transform) ContainsColumnReferences() bool { return t.Lhs != nil && t.Lhs.ContainsColumnReferences() }
func (t *Transform) GetGroupByCols() []*Col {
	if t.Lhs == nil {
		return nil
	}
	return t.Lhs.GetGroupByCols()
}

func (t *Transform) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *t
	if t.Lhs != nil {
		res, err := t.Lhs.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Lhs = res
	}
	if q != nil && q.Config != nil && cp.TZName == "" {
		cp.TZName = q.Config.TZName()
	}
	return &cp, nil
}

func (t *Transform) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if t.CustomSQL != nil {
		return t.CustomSQL(t, compiler, b)
	}
	if t.Template != "" {
		if strings.Contains(t.Template, "%(expressions)s") {
			lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return strings.ReplaceAll(t.Template, "%(expressions)s", lhsSQL), lhsParams, nil
		}
		return t.Template, nil, nil
	}
	lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
	if err != nil {
		return "", nil, err
	}
	var outFieldType string
	if t.Lhs != nil {
		if f, err := t.Lhs.GetOutputField(); err == nil && f != nil {
			outFieldType = f.InternalType()
		}
	}

	ops := b.Operations()
	if t.IsJSONKeyTransform {
		if b.Vendor() == "postgresql" {
			return fmt.Sprintf("(%s -> %s)", lhsSQL, compiler.NextPlaceholder()), append(lhsParams, t.LookupName), nil
		}
		path := "$." + t.LookupName
		if strings.ContainsAny(t.LookupName, ".\"' []") {
			path = fmt.Sprintf("$%q", t.LookupName)
		}
		return fmt.Sprintf("JSON_EXTRACT(%s, %s)", lhsSQL, compiler.NextPlaceholder()), append(lhsParams, path), nil
	}
	var sqlStr string
	var params []any
	switch t.LookupName {
	case "lower":
		return fmt.Sprintf("LOWER(%s)", lhsSQL), lhsParams, nil
	case "upper":
		return fmt.Sprintf("UPPER(%s)", lhsSQL), lhsParams, nil
	case "trim":
		return fmt.Sprintf("TRIM(%s)", lhsSQL), lhsParams, nil
	case "length":
		return fmt.Sprintf("LENGTH(%s)", lhsSQL), lhsParams, nil
	case "abs":
		return fmt.Sprintf("ABS(%s)", lhsSQL), lhsParams, nil
	case "date":
		sqlStr, params, err = ops.DatetimeCastDateSQL(lhsSQL, lhsParams, t.TZName)
	case "time":
		sqlStr, params, err = ops.DatetimeCastTimeSQL(lhsSQL, lhsParams, t.TZName)
	default:
		switch outFieldType {
		case "TimeField":
			sqlStr, params, err = ops.TimeExtractSQL(t.LookupName, lhsSQL, lhsParams)
		case "DateField":
			sqlStr, params, err = ops.DateExtractSQL(t.LookupName, lhsSQL, lhsParams)
		default:
			// DateTimeField or unknown temporal expression
			sqlStr, params, err = ops.DatetimeExtractSQL(t.LookupName, lhsSQL, lhsParams, t.TZName)
		}
	}
	if err != nil {
		return "", nil, err
	}
	sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(params)-len(lhsParams))
	return sqlStr, params, nil
}

func (t *Transform) RelabeledClone(changeMap map[string]string) Expression {
	cp := *t
	if t.Lhs != nil {
		cp.Lhs = t.Lhs.RelabeledClone(changeMap)
	}
	return &cp
}

func (t *Transform) Clone() Expression {
	cp := *t
	if t.Lhs != nil {
		cp.Lhs = t.Lhs.Clone()
	}
	return &cp
}

// --- Tuple Lookups (Django 5.2) ---

// TupleExpr represents a tuple of SQL expressions (Django's Tuple).
type TupleExpr struct {
	BaseExpression
	Exprs []Expression
}

// NewTuple constructs a TupleExpr from expressions.
func NewTuple(exprs ...Expression) *TupleExpr {
	return &TupleExpr{Exprs: append([]Expression(nil), exprs...)}
}

func (t *TupleExpr) GetSourceExpressions() []Expression { return t.Exprs }
func (t *TupleExpr) SetSourceExpressions(exprs []Expression) {
	t.Exprs = append([]Expression(nil), exprs...)
}
func (t *TupleExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	resolved := make([]Expression, len(t.Exprs))
	for i, e := range t.Exprs {
		r, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		resolved[i] = r
	}
	return &TupleExpr{BaseExpression: t.BaseExpression, Exprs: resolved}, nil
}
func (t *TupleExpr) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	parts := make([]string, len(t.Exprs))
	var params []any
	for i, e := range t.Exprs {
		s, p, err := compiler.Compile(e)
		if err != nil {
			return "", nil, err
		}
		parts[i] = s
		params = append(params, p...)
	}
	return "(" + strings.Join(parts, ", ") + ")", params, nil
}
func (t *TupleExpr) RelabeledClone(changeMap map[string]string) Expression {
	cp := *t
	cp.Exprs = make([]Expression, len(t.Exprs))
	for i, e := range t.Exprs {
		cp.Exprs[i] = e.RelabeledClone(changeMap)
	}
	return &cp
}
func (t *TupleExpr) Clone() Expression {
	cp := *t
	cp.Exprs = make([]Expression, len(t.Exprs))
	for i, e := range t.Exprs {
		cp.Exprs[i] = e.Clone()
	}
	return &cp
}

// TupleLookup implements Django 5.2's TupleExact, TupleGreaterThan, TupleGreaterThanOrEqual,
// TupleLessThan, TupleLessThanOrEqual, TupleIn, and TupleIsNull lookups.
type TupleLookup struct {
	BaseExpression
	Name         string
	LHSExprs     []Expression
	RHSRaw       any
	RHSTuple     []any
	RHSTuples    [][]any
	RHSSubquery  *Subquery
	RHSIsNull    bool
	LHSStr       string
	TargetFields []Field
	TargetMeta   *ModelMeta
	FromRelation bool
	err          error
}

// TupleExact constructs a composite exact lookup.
func TupleExact(lhs, rhs any) *TupleLookup {
	return newTupleLookup("exact", lhs, rhs)
}

// TupleGreaterThan constructs a composite gt lookup.
func TupleGreaterThan(lhs, rhs any) *TupleLookup {
	return newTupleLookup("gt", lhs, rhs)
}

// TupleGreaterThanOrEqual constructs a composite gte lookup.
func TupleGreaterThanOrEqual(lhs, rhs any) *TupleLookup {
	return newTupleLookup("gte", lhs, rhs)
}

// TupleLessThan constructs a composite lt lookup.
func TupleLessThan(lhs, rhs any) *TupleLookup {
	return newTupleLookup("lt", lhs, rhs)
}

// TupleLessThanOrEqual constructs a composite lte lookup.
func TupleLessThanOrEqual(lhs, rhs any) *TupleLookup {
	return newTupleLookup("lte", lhs, rhs)
}

// TupleIn constructs a composite in lookup.
func TupleIn(lhs, rhs any) *TupleLookup {
	return newTupleLookup("in", lhs, rhs)
}

// TupleIsNull constructs a composite isnull lookup.
func TupleIsNull(lhs, rhs any) *TupleLookup {
	return newTupleLookup("isnull", lhs, rhs)
}

func parseTupleLHS(lhs any) ([]Expression, string, error) {
	var raw []any
	switch v := lhs.(type) {
	case *TupleExpr:
		exprs := append([]Expression(nil), v.Exprs...)
		return exprs, formatTupleLHSStr(exprs), nil
	case []Expression:
		exprs := append([]Expression(nil), v...)
		return exprs, formatTupleLHSStr(exprs), nil
	case []any:
		raw = v
	default:
		rv := reflect.ValueOf(lhs)
		if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) {
			raw = make([]any, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				raw[i] = rv.Index(i).Interface()
			}
		} else {
			return nil, "", dberr.NewFieldError(fmt.Sprintf("tuple lookup LHS must be a slice of expressions, got %T", lhs), nil)
		}
	}
	exprs := make([]Expression, len(raw))
	for i, item := range raw {
		switch x := item.(type) {
		case Expression:
			exprs[i] = x
		case string:
			exprs[i] = F(x)
		default:
			return nil, "", dberr.NewFieldError(fmt.Sprintf("tuple lookup LHS element %d must be an Expression, got %T", i, item), nil)
		}
	}
	return exprs, formatTupleLHSStr(exprs), nil
}

func formatTupleLHSStr(exprs []Expression) string {
	names := make([]string, len(exprs))
	for i, e := range exprs {
		switch x := e.(type) {
		case *FExpr:
			names[i] = fmt.Sprintf("'%s'", x.Name)
		case *Col:
			if x.Target != nil {
				names[i] = fmt.Sprintf("'%s'", x.Target.Name())
			} else {
				names[i] = fmt.Sprintf("'%s'", x.Alias)
			}
		default:
			names[i] = fmt.Sprintf("'%T'", e)
		}
	}
	return "(" + strings.Join(names, ", ") + ")"
}

func extractSubqueryQuery(rhs any) (*Query, bool, error) {
	switch v := rhs.(type) {
	case *Query:
		return v, true, nil
	case *Subquery:
		return v.Query, true, nil
	case interface{ RawQuery() *Query }:
		if errP, hasErr := rhs.(interface{ Err() error }); hasErr && errP.Err() != nil {
			return nil, true, errP.Err()
		}
		return v.RawQuery(), true, nil
	default:
		return nil, false, nil
	}
}

func rhsTypeNameForError(rhs any) string {
	switch v := rhs.(type) {
	case *InLookup:
		return "In"
	case *BuiltinLookup:
		if v.TypeTag != "" {
			return v.TypeTag
		}
		return v.Name
	case *IsNullLookup:
		return "IsNull"
	case *FExpr:
		return "F"
	default:
		t := reflect.TypeOf(rhs)
		if t == nil {
			return "NoneType"
		}
		for t.Kind() == reflect.Ptr {
			t = t.Elem()
		}
		return t.Name()
	}
}

func newTupleLookup(name string, lhs, rhs any) *TupleLookup {
	tl := &TupleLookup{
		Name:   name,
		RHSRaw: rhs,
	}
	exprs, lhsStr, err := parseTupleLHS(lhs)
	if err != nil {
		tl.err = err
		return tl
	}
	tl.LHSExprs = exprs
	tl.LHSStr = lhsStr
	tl.validateAndPrep(nil)
	return tl
}

func (l *TupleLookup) Err() error      { return l.err }
func (l *TupleLookup) Validate() error { return l.err }
func (l *TupleLookup) Conditional() bool {
	return true
}
func (l *TupleLookup) LookupName() string { return l.Name }
func (l *TupleLookup) LHS() Expression {
	if len(l.LHSExprs) == 1 {
		return l.LHSExprs[0]
	}
	return &TupleExpr{Exprs: l.LHSExprs}
}
func (l *TupleLookup) RHS() any {
	if l.Name == "isnull" {
		return l.RHSIsNull
	}
	if l.RHSSubquery != nil {
		return l.RHSSubquery
	}
	return l.RHSRaw
}

func (l *TupleLookup) validateAndPrep(outer *Query) {
	if l.err != nil {
		return
	}
	nLHS := len(l.LHSExprs)
	if l.Name == "isnull" {
		if subq, isSubq, sErr := extractSubqueryQuery(l.RHSRaw); isSubq {
			if sErr != nil {
				l.err = sErr
				return
			}
			_ = subq
			if l.FromRelation {
				l.err = dberr.NewFieldError("'isnull' doesn't support multi-column subqueries.", nil)
				return
			}
			l.err = dberr.NewFieldError("The QuerySet value for an isnull lookup must be True or False.", nil)
			return
		}
		switch v := l.RHSRaw.(type) {
		case bool:
			l.RHSIsNull = v
			return
		case []bool:
			if len(v) == 1 {
				l.RHSIsNull = v[0]
				return
			}
		case []any:
			if len(v) == 1 {
				if b, ok := v[0].(bool); ok {
					l.RHSIsNull = b
					return
				}
			}
		}
		l.err = dberr.NewFieldError("The QuerySet value for an isnull lookup must be True or False.", nil)
		return
	}

	if subq, isSubq, sErr := extractSubqueryQuery(l.RHSRaw); isSubq {
		if sErr != nil {
			l.err = sErr
			return
		}
		if subq == nil {
			l.err = dberr.NewFieldError("Subquery has nil Query", nil)
			return
		}
		if outer != nil && subq.UsingAlias != "" && subq.UsingAlias != outer.UsingAlias {
			l.err = dberr.NewFieldError("Subqueries aren't allowed across different databases. Force the inner query to be evaluated using `list(inner_query)`.", nil)
			return
		}
		if l.Name != "in" && l.Name != "exact" {
			l.err = dberr.NewFieldError(fmt.Sprintf("'%s' doesn't support multi-column subqueries.", l.Name), nil)
			return
		}
		if l.Name == "exact" {
			numCols := len(subq.Select)
			if numCols == 0 && len(subq.ValuesSelect) > 0 {
				numCols = len(subq.ValuesSelect)
			}
			if numCols == 0 && subq.DefaultCols && !subq.ValuesMode {
				numCols = 1
			}
			if numCols != nLHS {
				l.err = dberr.NewFieldError(fmt.Sprintf("The QuerySet value for the exact lookup must have %d selected fields (received %d)", nLHS, numCols), nil)
				return
			}
			l.err = dberr.NewFieldError("'exact' doesn't support multi-column subqueries.", nil)
			return
		}
		// l.Name == "in"
		cloned := subq.Clone()
		if l.FromRelation && !cloned.ValuesMode && cloned.DefaultCols && len(cloned.Select) == 0 &&
			l.TargetMeta != nil && cloned.Model != nil &&
			cloned.Model.GetConcreteModel() == l.TargetMeta.GetConcreteModel() && len(l.TargetFields) == nLHS {
			sel := make([]Expression, nLHS)
			initAlias := cloned.GetInitialAlias()
			for i, tf := range l.TargetFields {
				sel[i] = tf.GetCol(initAlias)
			}
			cloned.Select = sel
			cloned.DefaultCols = false
			cloned.AnnotationMask = make(map[string]bool)
		} else {
			numCols := len(cloned.Select)
			if numCols == 0 && len(cloned.ValuesSelect) > 0 {
				numCols = len(cloned.ValuesSelect)
			}
			if numCols == 0 && cloned.DefaultCols && !cloned.ValuesMode {
				numCols = 1
			}
			if numCols != nLHS {
				l.err = dberr.NewFieldError(fmt.Sprintf("The QuerySet value for the 'in' lookup must have %d selected fields (received %d)", nLHS, numCols), nil)
				return
			}
		}
		l.RHSSubquery = NewSubquery(cloned)
		return
	}

	if expr, isExpr := l.RHSRaw.(Expression); isExpr {
		if l.Name == "in" {
			l.err = dberr.NewFieldError(fmt.Sprintf("'in' subquery lookup of %s must be a Query object (received %q)", l.LHSStr, rhsTypeNameForError(expr)), nil)
			return
		}
		l.err = dberr.NewFieldError(fmt.Sprintf("'%s' subquery lookup of %s only supports OuterRef and QuerySet objects (received %q)", l.Name, l.LHSStr, rhsTypeNameForError(expr)), nil)
		return
	}

	if l.Name == "in" {
		if l.FromRelation {
			items, ok := toTupleAnySlice(l.RHSRaw)
			if !ok {
				l.err = dberr.NewFieldError(fmt.Sprintf("'in' lookup of %s must be a tuple or a list", l.LHSStr), nil)
				return
			}
			tuples := make([][]any, 0, len(items))
			for _, item := range items {
				tVals, tErr := normalizeTupleRelationValue(item, l.TargetFields)
				if tErr != nil {
					l.err = tErr
					return
				}
				if len(tVals) != nLHS {
					l.err = dberr.NewFieldError(fmt.Sprintf("'in' lookup of %s must have %d elements each", l.LHSStr, nLHS), nil)
					return
				}
				tuples = append(tuples, tVals)
			}
			l.RHSTuples = tuples
			return
		}
		items, ok := toTupleAnySlice(l.RHSRaw)
		if !ok {
			l.err = dberr.NewFieldError(fmt.Sprintf("'in' lookup of %s must be a tuple or a list", l.LHSStr), nil)
			return
		}
		tuples := make([][]any, 0, len(items))
		for _, item := range items {
			sub, isSub := toTupleAnySlice(item)
			if !isSub {
				l.err = dberr.NewFieldError(fmt.Sprintf("'in' lookup of %s must be a collection of tuples or lists", l.LHSStr), nil)
				return
			}
			if len(sub) != nLHS {
				l.err = dberr.NewFieldError(fmt.Sprintf("'in' lookup of %s must have %d elements each", l.LHSStr, nLHS), nil)
				return
			}
			tuples = append(tuples, sub)
		}
		l.RHSTuples = tuples
		return
	}

	// exact, gt, gte, lt, lte
	if l.FromRelation {
		if _, isModel := l.RHSRaw.(Model); isModel {
			tVals, tErr := normalizeTupleRelationValue(l.RHSRaw, l.TargetFields)
			if tErr != nil {
				l.err = tErr
				return
			}
			if len(tVals) != nLHS {
				l.err = dberr.NewFieldError(fmt.Sprintf("'%s' lookup of %s must have %d elements", l.Name, l.LHSStr, nLHS), nil)
				return
			}
			l.RHSTuple = tVals
			return
		}
		vals, ok := toTupleAnySlice(l.RHSRaw)
		if !ok {
			// Scalar passed to composite relation filter (e.g. customer=1) becomes 1-tuple and fails length check.
			l.err = dberr.NewFieldError(fmt.Sprintf("'%s' lookup of %s must have %d elements", l.Name, l.LHSStr, nLHS), nil)
			return
		}
		if len(vals) != nLHS {
			l.err = dberr.NewFieldError(fmt.Sprintf("'%s' lookup of %s must have %d elements", l.Name, l.LHSStr, nLHS), nil)
			return
		}
		l.RHSTuple = vals
		return
	}

	vals, ok := toTupleAnySlice(l.RHSRaw)
	if !ok {
		l.err = dberr.NewFieldError(fmt.Sprintf("'%s' lookup of %s must be a tuple or a list", l.Name, l.LHSStr), nil)
		return
	}
	if len(vals) != nLHS {
		l.err = dberr.NewFieldError(fmt.Sprintf("'%s' lookup of %s must have %d elements", l.Name, l.LHSStr, nLHS), nil)
		return
	}
	l.RHSTuple = vals
}

func toTupleAnySlice(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	if _, isBytes := v.([]byte); isBytes {
		return nil, false
	}
	if s, ok := v.([]any); ok {
		return s, true
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil, false
	}
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

func normalizeTupleRelationValue(v any, targetFields []Field) ([]any, error) {
	if m, ok := v.(Model); ok {
		if m == nil || isNilModel(m) {
			return []any{nil}, nil
		}
		if !isModelPKSet(m, m.ModelMeta()) {
			return nil, dberr.NewFieldError("Model instances passed to related filters must be saved.", nil)
		}
		vals := make([]any, len(targetFields))
		for i, tf := range targetFields {
			fv, err := m.GetFieldValue(tf.Attname())
			if err != nil {
				vals[i] = m.PK()
				continue
			}
			if u, isNil, uerr := unwrapValue(fv); uerr == nil {
				if isNil {
					vals[i] = nil
				} else {
					vals[i] = u
				}
			} else {
				vals[i] = fv
			}
		}
		return vals, nil
	}
	if vals, ok := toTupleAnySlice(v); ok {
		return vals, nil
	}
	return []any{v}, nil
}

func (l *TupleLookup) GetSourceExpressions() []Expression {
	out := append([]Expression(nil), l.LHSExprs...)
	if l.RHSSubquery != nil {
		out = append(out, l.RHSSubquery)
	}
	return out
}

func (l *TupleLookup) SetSourceExpressions(exprs []Expression) {
	n := len(l.LHSExprs)
	if len(exprs) >= n {
		l.LHSExprs = append([]Expression(nil), exprs[:n]...)
		if l.RHSSubquery != nil && len(exprs) > n {
			if sq, ok := exprs[n].(*Subquery); ok {
				l.RHSSubquery = sq
			}
		}
	}
}

func (l *TupleLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if l.err != nil {
		return nil, l.err
	}
	cp := *l
	cp.LHSExprs = make([]Expression, len(l.LHSExprs))
	for i, e := range l.LHSExprs {
		res, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.LHSExprs[i] = res
	}
	if l.RHSSubquery != nil {
		resSQ, err := l.RHSSubquery.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if sq, ok := resSQ.(*Subquery); ok {
			cp.RHSSubquery = sq
		}
	}
	if len(l.RHSTuple) > 0 {
		cp.RHSTuple = make([]any, len(l.RHSTuple))
		for i, rv := range l.RHSTuple {
			if re, ok := rv.(Expression); ok {
				res, err := re.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
				if err != nil {
					return nil, err
				}
				cp.RHSTuple[i] = res
			} else {
				cp.RHSTuple[i] = rv
			}
		}
	}
	return &cp, nil
}

func (l *TupleLookup) RelabeledClone(changeMap map[string]string) Expression {
	cp := *l
	cp.LHSExprs = make([]Expression, len(l.LHSExprs))
	for i, e := range l.LHSExprs {
		cp.LHSExprs[i] = e.RelabeledClone(changeMap)
	}
	if l.RHSSubquery != nil {
		cp.RHSSubquery = l.RHSSubquery.RelabeledClone(changeMap).(*Subquery)
	}
	return &cp
}

func (l *TupleLookup) Clone() Expression {
	cp := *l
	cp.LHSExprs = make([]Expression, len(l.LHSExprs))
	for i, e := range l.LHSExprs {
		cp.LHSExprs[i] = e.Clone()
	}
	if l.RHSSubquery != nil {
		cp.RHSSubquery = l.RHSSubquery.Clone().(*Subquery)
	}
	if l.RHSTuple != nil {
		cp.RHSTuple = append([]any(nil), l.RHSTuple...)
	}
	if l.RHSTuples != nil {
		cp.RHSTuples = make([][]any, len(l.RHSTuples))
		for i, t := range l.RHSTuples {
			cp.RHSTuples[i] = append([]any(nil), t...)
		}
	}
	return &cp
}

func (l *TupleLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if l.err != nil {
		return "", nil, l.err
	}
	if len(l.LHSExprs) == 0 {
		return "", nil, dberr.NewFieldError("tuple lookup has empty LHS", nil)
	}

	if l.Name == "isnull" {
		parts := make([]string, len(l.LHSExprs))
		var params []any
		op := "IS NULL"
		connWord := " OR "
		if !l.RHSIsNull {
			op = "IS NOT NULL"
			connWord = " AND "
		}
		for i, e := range l.LHSExprs {
			s, p, err := compiler.Compile(e)
			if err != nil {
				return "", nil, err
			}
			parts[i] = fmt.Sprintf("%s %s", s, op)
			params = append(params, p...)
		}
		return "(" + strings.Join(parts, connWord) + ")", params, nil
	}

	compileLHS := func() ([]string, []any, error) {
		lhsSQLs := make([]string, len(l.LHSExprs))
		var params []any
		for i, e := range l.LHSExprs {
			s, p, err := compiler.Compile(e)
			if err != nil {
				return nil, nil, err
			}
			lhsSQLs[i] = s
			params = append(params, p...)
		}
		return lhsSQLs, params, nil
	}

	compileVal := func(idx int, v any) (string, []any, error) {
		if expr, ok := v.(Expression); ok {
			return compiler.Compile(expr)
		}
		prep := v
		if idx < len(l.LHSExprs) {
			if outF, fErr := l.LHSExprs[idx].GetOutputField(); fErr == nil && outF != nil {
				if pv, pErr := outF.GetDBPrepValue(v, b, false); pErr == nil {
					prep = pv
				}
			}
		}
		return compiler.NextPlaceholder(), []any{prep}, nil
	}

	if l.Name == "in" {
		if l.RHSSubquery != nil {
			lhsSQLs, params, err := compileLHS()
			if err != nil {
				return "", nil, err
			}
			subSQL, subParams, err := l.RHSSubquery.AsSQL(compiler, b)
			if err != nil {
				return "", nil, err
			}
			params = append(params, subParams...)
			return fmt.Sprintf("(%s) IN %s", strings.Join(lhsSQLs, ", "), subSQL), params, nil
		}
		if len(l.RHSTuples) == 0 {
			return "", nil, dberr.ErrEmptyResultSet
		}
		var validTuples [][]any
		for _, tup := range l.RHSTuples {
			hasNil := false
			for _, v := range tup {
				if v == nil {
					hasNil = true
					break
				}
			}
			if !hasNil {
				validTuples = append(validTuples, tup)
			}
		}
		if len(validTuples) == 0 {
			return "", nil, dberr.ErrEmptyResultSet
		}
		lhsSQLs, params, err := compileLHS()
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			tupleStrs := make([]string, len(validTuples))
			for ti, tup := range validTuples {
				elemSQLs := make([]string, len(tup))
				for ci, v := range tup {
					s, p, err := compileVal(ci, v)
					if err != nil {
						return "", nil, err
					}
					elemSQLs[ci] = s
					params = append(params, p...)
				}
				tupleStrs[ti] = "(" + strings.Join(elemSQLs, ", ") + ")"
			}
			return fmt.Sprintf("(%s) IN (%s)", strings.Join(lhsSQLs, ", "), strings.Join(tupleStrs, ", ")), params, nil
		}
		// Fallback for SQLite3: (a = ? AND b = ?) OR (a = ? AND b = ?)
		orParts := make([]string, len(validTuples))
		for ti, tup := range validTuples {
			andParts := make([]string, len(tup))
			for ci, v := range tup {
				s, p, err := compileVal(ci, v)
				if err != nil {
					return "", nil, err
				}
				andParts[ci] = fmt.Sprintf("%s = %s", lhsSQLs[ci], s)
				params = append(params, p...)
			}
			orParts[ti] = "(" + strings.Join(andParts, " AND ") + ")"
		}
		if len(orParts) == 1 {
			return orParts[0], params, nil
		}
		return "(" + strings.Join(orParts, " OR ") + ")", params, nil
	}

	lhsSQLs, params, err := compileLHS()
	if err != nil {
		return "", nil, err
	}
	if b != nil && b.Vendor() == "postgresql" {
		op := "="
		switch l.Name {
		case "gt":
			op = ">"
		case "gte":
			op = ">="
		case "lt":
			op = "<"
		case "lte":
			op = "<="
		}
		rhsSQLs := make([]string, len(l.RHSTuple))
		for ci, v := range l.RHSTuple {
			s, p, err := compileVal(ci, v)
			if err != nil {
				return "", nil, err
			}
			rhsSQLs[ci] = s
			params = append(params, p...)
		}
		return fmt.Sprintf("(%s) %s (%s)", strings.Join(lhsSQLs, ", "), op, strings.Join(rhsSQLs, ", ")), params, nil
	}

	// Fallback for SQLite3 / non-tuple-comparison backends.
	if l.Name == "exact" {
		andParts := make([]string, len(l.LHSExprs))
		for ci, v := range l.RHSTuple {
			s, p, err := compileVal(ci, v)
			if err != nil {
				return "", nil, err
			}
			andParts[ci] = fmt.Sprintf("%s = %s", lhsSQLs[ci], s)
			params = append(params, p...)
		}
		return "(" + strings.Join(andParts, " AND ") + ")", params, nil
	}

	cmpOp := ">"
	inclusive := false
	switch l.Name {
	case "gt":
		cmpOp = ">"
	case "gte":
		cmpOp = ">"
		inclusive = true
	case "lt":
		cmpOp = "<"
	case "lte":
		cmpOp = "<"
		inclusive = true
	}

	// Build recursive lexicographical comparison from right to left:
	// strict:   (a op x) OR (a = x AND (b op y))
	// inclusive:(a op x) OR (a = x AND (b op y OR b = y))
	var buildLex func(idx int) (string, error)
	buildLex = func(idx int) (string, error) {
		rhsS, rhsP, err := compileVal(idx, l.RHSTuple[idx])
		if err != nil {
			return "", err
		}
		params = append(params, rhsP...)
		if idx == len(l.LHSExprs)-1 {
			if inclusive {
				eqS, eqP, err := compileVal(idx, l.RHSTuple[idx])
				if err != nil {
					return "", err
				}
				params = append(params, eqP...)
				return fmt.Sprintf("(%s %s %s OR %s = %s)", lhsSQLs[idx], cmpOp, rhsS, lhsSQLs[idx], eqS), nil
			}
			return fmt.Sprintf("%s %s %s", lhsSQLs[idx], cmpOp, rhsS), nil
		}
		eqS, eqP, err := compileVal(idx, l.RHSTuple[idx])
		if err != nil {
			return "", err
		}
		params = append(params, eqP...)
		tailSQL, err := buildLex(idx + 1)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(%s %s %s OR (%s = %s AND %s))", lhsSQLs[idx], cmpOp, rhsS, lhsSQLs[idx], eqS, tailSQL), nil
	}
	resSQL, err := buildLex(0)
	if err != nil {
		return "", nil, err
	}
	return resSQL, params, nil
}
