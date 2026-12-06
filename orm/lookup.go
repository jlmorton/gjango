package orm

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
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
		"lower", "upper", "trim", "length",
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

func (l *BuiltinLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *l
	if l.Lhs != nil {
		resLHS, err := l.Lhs.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Lhs = resLHS
	}
	if expr, ok := l.Rhs.(Expression); ok {
		resRHS, err := expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Rhs = resRHS
		cp.RhsIsExpr = true
	} else if subq, ok := l.Rhs.(*Query); ok {
		sq := NewSubquery(subq)
		resRHS, err := sq.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Rhs = resRHS
		cp.RhsIsExpr = true
	} else if qsProvider, ok := l.Rhs.(interface{ RawQuery() *Query }); ok {
		sq := NewSubquery(qsProvider.RawQuery())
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
	return compiler.Compile(l.Lhs)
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
			return outField.GetDBPrepValue(val, b, false)
		}
	}
	if m, ok := val.(Model); ok {
		return m.PK(), nil
	}
	return val, nil
}

func (l *BuiltinLookup) processRHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if expr, ok := l.Rhs.(Expression); ok {
		return compiler.Compile(expr)
	}
	if q, ok := l.Rhs.(*Query); ok {
		sq := NewSubquery(q)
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
	return compiler.NextPlaceholder(), []any{val}, nil
}

func (l *BuiltinLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if l.Name == "exact" && l.Rhs == nil {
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
	return &InLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *InLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &InLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *InLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &InLookup{BuiltinLookup: *res.(*BuiltinLookup)}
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
		subQ := q.Clone()
		if len(subQ.Select) == 0 && len(subQ.ValuesSelect) == 0 && subQ.DefaultCols && subQ.GetMeta() != nil && subQ.GetMeta().PK != nil {
			targetCol := "pk"
			if col, isCol := l.Lhs.(*Col); isCol && col.Target != nil {
				if fk, isFK := asFK(col.Target); isFK && fk.ToField != "" && fk.TargetMeta == subQ.GetMeta() {
					targetCol = fk.ToField
				}
			}
			subQ.ClearSelectClause()
			subQ.DefaultCols = false
			if err := subQ.AddFields([]string{targetCol}, false); err != nil {
				return "", nil, err
			}
		}
		sub := NewSubquery(subQ)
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

	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	placeholders := make([]string, 0, len(items))
	for _, item := range items {
		if expr, ok := item.(Expression); ok {
			esql, ep, err := compiler.Compile(expr)
			if err != nil {
				return "", nil, err
			}
			placeholders = append(placeholders, esql)
			params = append(params, ep...)
			continue
		}
		prep, err := l.prepRHSValue(b, item)
		if err != nil {
			return "", nil, err
		}
		if prep == nil {
			placeholders = append(placeholders, "NULL")
		} else {
			placeholders = append(placeholders, compiler.NextPlaceholder())
			params = append(params, prep)
		}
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
}

func newIsNullLookup(lhs Expression, rhs any) *IsNullLookup {
	return &IsNullLookup{BuiltinLookup: *newBuiltinLookup("isnull", lhs, rhs)}
}

func (l *IsNullLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &IsNullLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *IsNullLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &IsNullLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *IsNullLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &IsNullLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *IsNullLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	isNull, ok := l.Rhs.(bool)
	if !ok {
		return "", nil, dberr.NewFieldError("The value for an __isnull lookup must be bool", nil)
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
	LookupName string
	Lhs        Expression
	TZName     string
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
