package orm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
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
	Name                string
	Lhs                 Expression
	Rhs                 any
	RhsIsExpr           bool
	BilateralApplied    bool
	CanUseNoneAsRHSFlag bool
	TypeTag             string
	CustomSQL           func(l *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error)
}

func (l *BuiltinLookup) CanUseNoneAsRHS() bool { return l.CanUseNoneAsRHSFlag }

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

// IExact constructs an IExact(lhs, rhs) lookup expression.
func IExact(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("iexact", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "IExact"
	return l
}

// Contains constructs a Contains(lhs, rhs) lookup expression.
func Contains(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("contains", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "Contains"
	return l
}

// IContains constructs an IContains(lhs, rhs) lookup expression.
func IContains(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("icontains", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "IContains"
	return l
}

// StartsWith constructs a StartsWith(lhs, rhs) lookup expression.
func StartsWith(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("startswith", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "StartsWith"
	return l
}

// IStartsWith constructs an IStartsWith(lhs, rhs) lookup expression.
func IStartsWith(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("istartswith", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "IStartsWith"
	return l
}

// EndsWith constructs an EndsWith(lhs, rhs) lookup expression.
func EndsWith(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("endswith", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "EndsWith"
	return l
}

// IEndsWith constructs an IEndsWith(lhs, rhs) lookup expression.
func IEndsWith(lhs, rhs any) *BuiltinLookup {
	l := newBuiltinLookup("iendswith", wrapLookupLHS(lhs), rhs)
	l.TypeTag = "IEndsWith"
	return l
}

// Range constructs a Range(lhs, rhs) lookup expression.
func Range(lhs, rhs any) *RangeLookup {
	return newRangeLookup(wrapLookupLHS(lhs), rhs)
}

// Regex constructs a Regex(lhs, rhs) lookup expression.
func Regex(lhs, rhs any) *RegexLookup {
	return newRegexLookup("regex", wrapLookupLHS(lhs), rhs)
}

// IRegex constructs an IRegex(lhs, rhs) lookup expression.
func IRegex(lhs, rhs any) *RegexLookup {
	return newRegexLookup("iregex", wrapLookupLHS(lhs), rhs)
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
func (l *BuiltinLookup) AllowedDefault() bool {
	if !IsAllowedDefault(l.Lhs) {
		return false
	}
	if l.RhsIsExpr {
		if rhsExpr, ok := l.Rhs.(Expression); ok {
			return IsAllowedDefault(rhsExpr)
		}
		return false
	}
	return true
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

func effectiveDBAlias(q *Query) string {
	if q != nil && q.UsingAlias != "" {
		return q.UsingAlias
	}
	if q != nil && DefaultRouter().HasRouters() {
		if alias, err := DefaultRouter().DBForRead(q.Model, nil); err == nil && alias != "" {
			return alias
		}
	}
	if q != nil && q.DB != nil && q.DB.Alias() != "" {
		return q.DB.Alias()
	}
	return conn.DefaultAlias
}

func checkSubqueryDB(subq, outer *Query) error {
	if subq == nil || subq.UsingAlias == "" {
		return nil
	}
	if subq.UsingAlias != effectiveDBAlias(outer) {
		return dberr.NewFieldError("Subqueries aren't allowed across different databases. Force the inner query to be evaluated using `list(inner_query)`.", nil)
	}
	return nil
}

func prepareSubqueryForLookup(lookupName string, subq *Query, outer *Query) (*Subquery, error) {
	if subq == nil {
		return nil, dberr.NewFieldError("Subquery has nil Query", nil)
	}
	if err := checkSubqueryDB(subq, outer); err != nil {
		return nil, err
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
		if numCols == 0 && subq.DefaultCols && !subq.ValuesMode && subq.Model != nil {
			if pkFields := subq.Model.PKFields(); len(pkFields) > 1 {
				numCols = len(pkFields)
			}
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
	if lookupName == "in" && !cloned.IsSliced() && len(cloned.DistinctFields) == 0 && !cloned.SelectForUpdate {
		cloned.ClearOrdering(true, true)
	}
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
		if _, isCP := resRHS.(*ColPairs); isCP {
			return nil, dberr.NewFieldError("CompositePrimaryKey cannot be used as a lookup value.", nil)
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

// ProcessLHS compiles the lookup's LHS (or overrideLHS if provided) and applies backend LookupCast.
func (l *BuiltinLookup) ProcessLHS(compiler *SQLCompiler, b backend.Backend, overrideLHS ...Expression) (string, []any, error) {
	targetLHS := l.Lhs
	if len(overrideLHS) > 0 && overrideLHS[0] != nil {
		targetLHS = overrideLHS[0]
	}
	if isKeyTextLookupName(l.Name) {
		if tr, ok := isJSONKeyTransform(targetLHS); ok && !tr.JSONAsText {
			targetLHS = asTextKeyTransform(tr)
		}
	}
	lhsSQL, params, err := compiler.Compile(targetLHS)
	if err == dberr.ErrEmptyResultSet {
		if val, ok := emptyResultSetValue(targetLHS); ok {
			lhsSQL, params, err = compiler.Compile(NewValue(val))
		}
	} else if err == dberr.ErrFullResultSet {
		lhsSQL, params, err = compiler.Compile(NewValue(true))
	}
	if err != nil {
		return "", nil, err
	}
	if b != nil && targetLHS != nil {
		if outField, ferr := targetLHS.GetOutputField(); ferr == nil && outField != nil {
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
	if targetLHS != nil && needsConditionalParens(targetLHS) && isBinaryComparisonLookup(l.Name) {
		lhsSQL = "(" + lhsSQL + ")"
	}
	return lhsSQL, params, nil
}

func (l *BuiltinLookup) processLHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return l.ProcessLHS(compiler, b)
}

func needsConditionalParens(expr Expression) bool {
	if expr == nil || !expr.Conditional() {
		return false
	}
	switch expr.(type) {
	case *Col, *Value, *Ref, *Subquery, *Exists, *Func, *Case:
		return false
	}
	return true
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
		if col, isCol := l.Lhs.(*Col); isCol && col.Target != nil {
			if fk, ok := col.Target.(*ForeignKey); ok {
				return fk.GetDBPrepValue(val, b, false)
			}
			if o2o, ok := col.Target.(*OneToOneField); ok {
				return o2o.GetDBPrepValue(val, b, false)
			}
		}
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
				case *big.Int:
					if minLim, maxLim := IntegerFieldRange(b, outField.InternalType()); minLim != nil || maxLim != nil {
						if err := checkIntegerRangeLookup(l.Name, f, minLim, maxLim); err != nil {
							return nil, err
						}
					}
					if f.IsInt64() {
						val = f.Int64()
					}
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
				if bi, err := toBigInt(val); err == nil {
					if minLim, maxLim := IntegerFieldRange(b, outField.InternalType()); minLim != nil || maxLim != nil {
						if err := checkIntegerRangeLookup(l.Name, bi, minLim, maxLim); err != nil {
							return nil, err
						}
					}
				}
			}
			if _, ok := isJSONKeyTransform(l.Lhs); ok && isKeyNumericLookupName(l.Name) {
				if b != nil && !b.Features().HasNativeJSONField() {
					return val, nil
				}
				return marshalJSONLookupValue(val)
			}
			return outField.GetDBPrepValue(val, b, false)
		}
	}
	if m, ok := val.(Model); ok {
		return m.PK(), nil
	}
	return val, nil
}

func checkIntegerRangeLookup(lookupName string, n *big.Int, minLim, maxLim *int64) error {
	if n == nil {
		return nil
	}
	switch lookupName {
	case "exact":
		if (minLim != nil && n.Cmp(big.NewInt(*minLim)) < 0) || (maxLim != nil && n.Cmp(big.NewInt(*maxLim)) > 0) {
			return dberr.ErrEmptyResultSet
		}
	case "gt":
		if maxLim != nil && n.Cmp(big.NewInt(*maxLim)) >= 0 {
			return dberr.ErrEmptyResultSet
		}
		if minLim != nil && n.Cmp(big.NewInt(*minLim)) < 0 {
			return dberr.ErrFullResultSet
		}
	case "gte":
		if maxLim != nil && n.Cmp(big.NewInt(*maxLim)) > 0 {
			return dberr.ErrEmptyResultSet
		}
		if minLim != nil && n.Cmp(big.NewInt(*minLim)) < 0 {
			return dberr.ErrFullResultSet
		}
	case "lt":
		if minLim != nil && n.Cmp(big.NewInt(*minLim)) <= 0 {
			return dberr.ErrEmptyResultSet
		}
		if maxLim != nil && n.Cmp(big.NewInt(*maxLim)) > 0 {
			return dberr.ErrFullResultSet
		}
	case "lte":
		if minLim != nil && n.Cmp(big.NewInt(*minLim)) < 0 {
			return dberr.ErrEmptyResultSet
		}
		if maxLim != nil && n.Cmp(big.NewInt(*maxLim)) > 0 {
			return dberr.ErrFullResultSet
		}
	}
	return nil
}

func isIntegerInternalType(t string) bool {
	switch t {
	case "IntegerField", "BigIntegerField", "SmallIntegerField",
		"PositiveIntegerField", "PositiveBigIntegerField", "PositiveSmallIntegerField",
		"AutoField", "BigAutoField", "SmallAutoField":
		return true
	}
	return false
}

func bilateralTransformsFor(lhs Expression) []TransformConstructor {
	if lhs == nil {
		return nil
	}
	if bt, ok := lhs.(interface{ GetBilateralTransforms() []TransformConstructor }); ok {
		return bt.GetBilateralTransforms()
	}
	return nil
}

func applyBilateralTransformsToValue(transforms []TransformConstructor, lhs Expression, val any) Expression {
	var cur Expression
	if expr, ok := val.(Expression); ok {
		cur = expr
	} else {
		var outF Field
		if inferOutputField(val) == nil && lhs != nil {
			outF, _ = lhs.GetOutputField()
		}
		if outF != nil {
			cur = NewValue(val, outF)
		} else {
			cur = NewValue(val)
		}
	}
	for _, tr := range transforms {
		cur = tr(cur)
	}
	return cur
}

func (l *BuiltinLookup) isUUIDTextTarget() bool {
	if l.Lhs == nil {
		return false
	}
	outField, err := l.Lhs.GetOutputField()
	if err != nil || outField == nil {
		return false
	}
	if outField.InternalType() == "UUIDField" {
		return true
	}
	if fk, ok := asFK(outField); ok {
		if tf := fk.resolveTargetField(); tf != nil && tf.InternalType() == "UUIDField" {
			return true
		}
	}
	return false
}

// ProcessRHS compiles or prepares the lookup's RHS value/expression (applying bilateral transforms if any).
func (l *BuiltinLookup) ProcessRHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return l.processRHS(compiler, b)
}

func (l *BuiltinLookup) processRHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	bilateral := bilateralTransformsFor(l.Lhs)
	if len(bilateral) > 0 {
		if q, ok := l.Rhs.(*Query); ok {
			_ = q
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		if _, ok := l.Rhs.(AnyQuerySet); ok {
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		if _, ok := l.Rhs.(*ValuesQuerySet); ok {
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		if _, ok := l.Rhs.(*Subquery); ok {
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		transformed := applyBilateralTransformsToValue(bilateral, l.Lhs, l.Rhs)
		rhsSQL, params, err := compiler.Compile(transformed)
		if err != nil {
			return "", nil, err
		}
		if needsConditionalParens(transformed) && isBinaryComparisonLookup(l.Name) {
			rhsSQL = "(" + rhsSQL + ")"
		}
		return rhsSQL, params, nil
	}
	stripUUIDHyphens := b != nil && !b.Features().HasNativeUUIDField() && l.isUUIDTextTarget() && !isBinaryComparisonLookup(l.Name)
	if expr, ok := l.Rhs.(Expression); ok {
		if _, isCP := expr.(*ColPairs); isCP {
			return "", nil, dberr.NewFieldError("CompositePrimaryKey cannot be used as a lookup value.", nil)
		}
		if b != nil && b.Vendor() == "postgresql" && l.Name == "exact" {
			if tr, ok := l.Lhs.(*Transform); ok && tr.IsJSONKeyTransform {
				if v, isVal := expr.(*Value); isVal && v != nil && v.Val == nil && v.OutputField != nil && v.OutputField.InternalType() == "JSONField" {
					ph := compiler.NextPlaceholder() + "::jsonb"
					return ph, []any{"null"}, nil
				}
			}
		}
		if isKeyTextLookupName(l.Name) {
			if rhsTr, ok := isJSONKeyTransform(expr); ok && !rhsTr.JSONAsText {
				expr = asTextKeyTransform(rhsTr)
			}
		}
		rhsSQL, params, err := compiler.Compile(expr)
		if err != nil {
			return "", nil, err
		}
		if stripUUIDHyphens {
			rhsSQL = fmt.Sprintf("REPLACE(%s, '-', '')", rhsSQL)
		}
		if needsConditionalParens(expr) && isBinaryComparisonLookup(l.Name) {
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
	if stripUUIDHyphens && val != nil {
		val = strings.ReplaceAll(fmt.Sprint(val), "-", "")
	}
	switch l.Name {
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
	case "regex", "iregex":
		val = fmt.Sprint(val)
	default:
		prep, err := l.prepRHSValue(b, val)
		if err != nil {
			return "", nil, err
		}
		val = prep
	}
	if val == nil {
		return "NULL", nil, nil
	}
	ph := compiler.NextPlaceholder()
	if b != nil && b.Vendor() == "postgresql" && isJSONFieldExpr(l.Lhs) && isKeyNumericLookupName(l.Name) {
		ph = ph + "::jsonb"
	}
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
	if l.CustomSQL != nil {
		return l.CustomSQL(l, compiler, b)
	}
	if (l.Name == "exact" || l.Name == "iexact") && l.Rhs == nil {
		lhsSQL, params, err := l.processLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("%s IS NULL", lhsSQL), params, nil
	}

	if sqlStr, params, handled, err := l.tryYearLookupSQL(compiler, b); handled {
		return sqlStr, params, err
	}

	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}

	bilateral := bilateralTransformsFor(l.Lhs)
	if (l.RhsIsExpr && isExpression(l.Rhs)) || len(bilateral) > 0 {
		rhsSQL, rhsParams, err := l.processRHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, rhsParams...)
		return l.formatOpSQL(b, lhsSQL, rhsSQL, true), params, nil
	}

	rhsSQL, rhsParams, err := l.processRHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	params = append(params, rhsParams...)
	return l.formatOpSQL(b, lhsSQL, rhsSQL, false), params, nil
}

func firstMondayOfISOYear(year int, loc *time.Location) time.Time {
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, loc)
	isoWD := int(jan4.Weekday())
	if isoWD == 0 {
		isoWD = 7
	}
	return jan4.AddDate(0, 0, -(isoWD - 1))
}

func toIntYear(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case int32:
		return int(x), true
	case int16:
		return int(x), true
	case int8:
		return int(x), true
	case uint:
		return int(x), true
	case uint64:
		return int(x), true
	case uint32:
		return int(x), true
	}
	return 0, false
}

func (l *BuiltinLookup) tryYearLookupSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, bool, error) {
	if l.RhsIsExpr || l.Rhs == nil {
		return "", nil, false, nil
	}
	tr, ok := l.Lhs.(*Transform)
	if !ok || tr == nil || tr.Lhs == nil {
		return "", nil, false, nil
	}
	if tr.LookupName != "year" && tr.LookupName != "iso_year" {
		return "", nil, false, nil
	}
	switch l.Name {
	case "exact", "gt", "gte", "lt", "lte":
	default:
		return "", nil, false, nil
	}
	yearVal, ok := toIntYear(l.Rhs)
	if !ok {
		return "", nil, false, nil
	}
	outField, err := tr.Lhs.GetOutputField()
	if err != nil || outField == nil {
		return "", nil, false, nil
	}
	internalType := outField.InternalType()
	if internalType != "DateField" && internalType != "DateTimeField" {
		return "", nil, false, nil
	}

	tzName := tr.TZName
	if tzName == "" && compiler != nil && compiler.Query != nil && compiler.Query.Config != nil {
		tzName = compiler.Query.Config.TZName()
	}
	loc := time.UTC
	if tzName != "" {
		if loaded, lerr := time.LoadLocation(tzName); lerr == nil {
			loc = loaded
		}
	}

	var startVal, finishVal any
	if internalType == "DateField" {
		if tr.LookupName == "year" {
			startVal = types.Date{Year: yearVal, Month: time.January, Day: 1}
			finishVal = types.Date{Year: yearVal, Month: time.December, Day: 31}
		} else {
			isoStart := firstMondayOfISOYear(yearVal, time.UTC)
			isoFinish := firstMondayOfISOYear(yearVal+1, time.UTC).AddDate(0, 0, -1)
			startVal = types.DateFromTime(isoStart)
			finishVal = types.DateFromTime(isoFinish)
		}
	} else {
		var startDT, finishDT time.Time
		if tzName == "" {
			if tr.LookupName == "year" {
				startDT = time.Date(yearVal, time.January, 1, 0, 0, 0, 0, types.NaiveLocation)
				finishDT = time.Date(yearVal, time.December, 31, 23, 59, 59, 999999000, types.NaiveLocation)
			} else {
				startDT = firstMondayOfISOYear(yearVal, types.NaiveLocation)
				finishDay := firstMondayOfISOYear(yearVal+1, types.NaiveLocation).AddDate(0, 0, -1)
				finishDT = time.Date(finishDay.Year(), finishDay.Month(), finishDay.Day(), 23, 59, 59, 999999000, types.NaiveLocation)
			}
			startVal = startDT
			finishVal = finishDT
		} else {
			if tr.LookupName == "year" {
				startDT = time.Date(yearVal, time.January, 1, 0, 0, 0, 0, loc)
				finishDT = time.Date(yearVal, time.December, 31, 23, 59, 59, 999999000, loc)
			} else {
				startDT = firstMondayOfISOYear(yearVal, loc)
				finishDay := firstMondayOfISOYear(yearVal+1, loc).AddDate(0, 0, -1)
				finishDT = time.Date(finishDay.Year(), finishDay.Month(), finishDay.Day(), 23, 59, 59, 999999000, loc)
			}
			startVal = startDT.UTC()
			finishVal = finishDT.UTC()
		}
	}

	startPrep, err := outField.GetDBPrepValue(startVal, b, false)
	if err != nil {
		return "", nil, true, err
	}
	finishPrep, err := outField.GetDBPrepValue(finishVal, b, false)
	if err != nil {
		return "", nil, true, err
	}

	lhsSQL, params, err := compiler.Compile(tr.Lhs)
	if err != nil {
		return "", nil, true, err
	}
	switch l.Name {
	case "exact":
		ph1 := compiler.NextPlaceholder()
		ph2 := compiler.NextPlaceholder()
		params = append(params, startPrep, finishPrep)
		return fmt.Sprintf("%s BETWEEN %s AND %s", lhsSQL, ph1, ph2), params, true, nil
	case "gt":
		ph := compiler.NextPlaceholder()
		params = append(params, finishPrep)
		return fmt.Sprintf("%s > %s", lhsSQL, ph), params, true, nil
	case "gte":
		ph := compiler.NextPlaceholder()
		params = append(params, startPrep)
		return fmt.Sprintf("%s >= %s", lhsSQL, ph), params, true, nil
	case "lt":
		ph := compiler.NextPlaceholder()
		params = append(params, startPrep)
		return fmt.Sprintf("%s < %s", lhsSQL, ph), params, true, nil
	case "lte":
		ph := compiler.NextPlaceholder()
		params = append(params, finishPrep)
		return fmt.Sprintf("%s <= %s", lhsSQL, ph), params, true, nil
	}
	return "", nil, false, nil
}

func (l *BuiltinLookup) formatOpSQL(b backend.Backend, lhsSQL, rhsSQL string, rhsIsExpr bool) string {
	ciLike := b.Features().HasCaseInsensitiveLike()
	escapeClause := " ESCAPE '\\'"
	if b != nil && b.Vendor() == "postgresql" {
		escapeClause = ""
	}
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
			return fmt.Sprintf("%s LIKE %s%s", lhsSQL, rhsSQL, escapeClause)
		}
		return fmt.Sprintf("UPPER(%s) = UPPER(%s)", lhsSQL, rhsSQL)
	case "contains", "startswith", "endswith":
		if rhsIsExpr {
			pattern := patternExprRHS(l.Name, rhsSQL, b.Vendor())
			return fmt.Sprintf("%s LIKE %s%s", lhsSQL, pattern, escapeClause)
		}
		return fmt.Sprintf("%s LIKE %s%s", lhsSQL, rhsSQL, escapeClause)
	case "icontains", "istartswith", "iendswith":
		if ciLike {
			if rhsIsExpr {
				pattern := patternExprRHS(l.Name, rhsSQL, b.Vendor())
				return fmt.Sprintf("%s LIKE %s%s", lhsSQL, pattern, escapeClause)
			}
			return fmt.Sprintf("%s LIKE %s%s", lhsSQL, rhsSQL, escapeClause)
		}
		if rhsIsExpr {
			pattern := patternExprRHS(l.Name, fmt.Sprintf("UPPER(%s)", rhsSQL), b.Vendor())
			return fmt.Sprintf("UPPER(%s) LIKE %s%s", lhsSQL, pattern, escapeClause)
		}
		return fmt.Sprintf("UPPER(%s) LIKE UPPER(%s)%s", lhsSQL, rhsSQL, escapeClause)
	default:
		return fmt.Sprintf("%s = %s", lhsSQL, rhsSQL)
	}
}

func patternExprRHS(lookupName, rhsSQL, vendor string) string {
	escaped := fmt.Sprintf("REPLACE(REPLACE(REPLACE(%s, '\\', '\\\\'), '%%', '\\%%'), '_', '\\_')", rhsSQL)
	if vendor == "mysql" {
		escaped = fmt.Sprintf("REPLACE(REPLACE(REPLACE(%s, '\\\\', '\\\\\\\\'), '%%', '\\%%'), '_', '\\_')", rhsSQL)
	} else if vendor == "postgresql" {
		escaped = fmt.Sprintf("REPLACE(REPLACE(REPLACE(%s, CHR(92), CHR(92)||CHR(92)), '%%', CHR(92)||'%%'), '_', CHR(92)||'_')", rhsSQL)
	}
	switch lookupName {
	case "contains", "icontains":
		return fmt.Sprintf("('%%' || %s || '%%')", escaped)
	case "startswith", "istartswith":
		return fmt.Sprintf("(%s || '%%')", escaped)
	case "endswith", "iendswith":
		return fmt.Sprintf("('%%' || %s)", escaped)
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

func compileInSubquerySQL(sq *Subquery, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if sq == nil || sq.Query == nil {
		return sq.AsSQL(compiler, b)
	}
	subCompiler := NewSQLCompiler(sq.Query, b)
	subCompiler.ParamOffset = compiler.ParamCount
	subCompiler.ParamCount = compiler.ParamCount
	sqlStr, params, err := subCompiler.AsSQL(true, false)
	if err != nil {
		return "", nil, err
	}
	hasHidden := false
	visibleCount := 0
	var visibleCol string
	for _, si := range subCompiler.Select {
		if si.Hidden {
			hasHidden = true
			continue
		}
		visibleCount++
		if si.ColAlias != "" {
			visibleCol = si.ColAlias
		} else if si.Target != nil {
			visibleCol = si.Target.Column()
		}
	}
	if hasHidden && visibleCount == 1 && len(subCompiler.Select) > 1 {
		if visibleCol == "" {
			aliased := NewSQLCompiler(sq.Query, b)
			aliased.ParamOffset = compiler.ParamCount
			aliased.ParamCount = compiler.ParamCount
			aliased.ForceAllColAliases = true
			var aErr error
			sqlStr, params, aErr = aliased.AsSQL(true, true)
			if aErr != nil {
				return "", nil, aErr
			}
			for _, si := range aliased.Select {
				if !si.Hidden {
					visibleCol = si.ColAlias
					break
				}
			}
			compiler.ParamCount = aliased.ParamCount
		} else {
			compiler.ParamCount = subCompiler.ParamCount
		}
		return fmt.Sprintf("(SELECT %s FROM (%s) AS __sub)", b.Operations().QuoteName(visibleCol), sqlStr), params, nil
	}
	compiler.ParamCount = subCompiler.ParamCount
	tmpl := sq.Template
	if tmpl == "" {
		tmpl = "(%(subquery)s)"
	}
	return strings.ReplaceAll(tmpl, "%(subquery)s", sqlStr), params, nil
}

func (l *InLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	bilateral := bilateralTransformsFor(l.Lhs)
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
		if len(bilateral) > 0 {
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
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
					subQ.AnnotationMask = make(map[string]bool)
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
		subSQL, subParams, err := compileInSubquerySQL(sub, compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, subParams...)
		return fmt.Sprintf("%s IN %s", lhsSQL, subSQL), params, nil
	}
	if sq, ok := rhs.(*Subquery); ok {
		if len(bilateral) > 0 {
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		lhsSQL, params, err := l.processLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		subSQL, subParams, err := compileInSubquerySQL(sq, compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, subParams...)
		return fmt.Sprintf("%s IN %s", lhsSQL, subSQL), params, nil
	}
	if rhsExpr, ok := rhs.(Expression); ok {
		lhsSQL, params, err := l.processLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		rhsSQL, rhsParams, err := compiler.Compile(rhsExpr)
		if err != nil {
			return "", nil, err
		}
		params = append(params, rhsParams...)
		return fmt.Sprintf("%s IN (%s)", lhsSQL, rhsSQL), params, nil
	}

	items, ok := sliceToAny(l.Rhs)
	if !ok {
		return "", nil, dberr.NewFieldError(fmt.Sprintf("__in lookup expects a slice or Query, got %T", l.Rhs), nil)
	}
	if len(items) == 0 {
		return "", nil, dberr.ErrEmptyResultSet
	}

	_, isJSONKeyTr := isJSONKeyTransform(l.Lhs)
	isTopJSON := !isJSONKeyTr && isJSONFieldExpr(l.Lhs)

	type inPart struct {
		isExpr bool
		expr   Expression
		scalar any
	}
	var parts []inPart
	for _, item := range items {
		if item == nil {
			if isJSONKeyTr || isTopJSON {
				parts = append(parts, inPart{scalar: "null"})
			}
			continue
		}
		if len(bilateral) > 0 {
			trExpr := applyBilateralTransformsToValue(bilateral, l.Lhs, item)
			parts = append(parts, inPart{isExpr: true, expr: trExpr})
			continue
		}
		if expr, ok := item.(Expression); ok {
			parts = append(parts, inPart{isExpr: true, expr: expr})
			continue
		}
		if isJSONKeyTr || isTopJSON {
			rawJSON, err := marshalJSONLookupValue(item)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, inPart{scalar: rawJSON})
			continue
		}
		prep, err := l.prepRHSValue(b, item)
		if err != nil {
			return "", nil, err
		}
		if prep == nil {
			continue
		}
		parts = append(parts, inPart{scalar: prep})
	}
	if len(parts) == 0 {
		return "", nil, dberr.ErrEmptyResultSet
	}

	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	if isTopJSON && b != nil && b.Vendor() == "sqlite" {
		lhsSQL = fmt.Sprintf("JSON(%s)", lhsSQL)
	}
	placeholders := make([]string, 0, len(parts))
	for _, pt := range parts {
		if pt.isExpr {
			esql, ep, err := compiler.Compile(pt.expr)
			if err != nil {
				return "", nil, err
			}
			placeholders = append(placeholders, esql)
			params = append(params, ep...)
			continue
		}
		ph := compiler.NextPlaceholder()
		if isJSONKeyTr || isTopJSON {
			if b != nil && b.Features() != nil && b.Features().SupportsTupleLookups() {
				placeholders = append(placeholders, ph+"::jsonb")
			} else if isTopJSON && (b == nil || b.Vendor() == "sqlite") {
				placeholders = append(placeholders, fmt.Sprintf("JSON(%s)", ph))
			} else if isJSONKeyTr && (b == nil || b.Vendor() == "sqlite") {
				s, _ := pt.scalar.(string)
				if s == "null" || s == "true" || s == "false" {
					placeholders = append(placeholders, ph)
				} else {
					placeholders = append(placeholders, fmt.Sprintf("JSON_EXTRACT(%s, '$')", ph))
				}
			} else {
				placeholders = append(placeholders, ph)
			}
		} else {
			placeholders = append(placeholders, ph)
		}
		params = append(params, pt.scalar)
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
	rl := &RangeLookup{BuiltinLookup: *res.(*BuiltinLookup)}
	if items, ok := sliceToAny(rl.Rhs); ok {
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
			rl.Rhs = resolved
		}
	}
	return rl, nil
}

func (l *RangeLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	rl := &RangeLookup{BuiltinLookup: *res.(*BuiltinLookup)}
	if items, ok := sliceToAny(rl.Rhs); ok {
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
			rl.Rhs = cloned
		}
	}
	return rl
}

func (l *RangeLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	rl := &RangeLookup{BuiltinLookup: *res.(*BuiltinLookup)}
	if items, ok := sliceToAny(rl.Rhs); ok {
		cloned := make([]any, len(items))
		for i, it := range items {
			if expr, isExpr := it.(Expression); isExpr {
				cloned[i] = expr.Clone()
			} else {
				cloned[i] = it
			}
		}
		rl.Rhs = cloned
	}
	return rl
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
	bilateral := bilateralTransformsFor(l.Lhs)
	var boundSQLs [2]string
	for i, bound := range bounds {
		if len(bilateral) > 0 {
			trExpr := applyBilateralTransformsToValue(bilateral, l.Lhs, bound)
			s, p, err := compiler.Compile(trExpr)
			if err != nil {
				return "", nil, err
			}
			boundSQLs[i] = s
			params = append(params, p...)
		} else if expr, ok := bound.(Expression); ok {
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
	if tr, ok := isJSONKeyTransform(l.Lhs); ok && (b == nil || b.Vendor() == "sqlite") {
		root, keys := collectJSONKeyChain(tr)
		lhsSQL, params, err := compiler.Compile(root)
		if err != nil {
			return "", nil, err
		}
		jsonPath := compileJSONPath(keys)
		ph := compiler.NextPlaceholder()
		if isNull {
			return fmt.Sprintf("JSON_TYPE(%s, %s) IS NULL", lhsSQL, ph), append(params, jsonPath), nil
		}
		return fmt.Sprintf("JSON_TYPE(%s, %s) IS NOT NULL", lhsSQL, ph), append(params, jsonPath), nil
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

var (
	transformClassRegMu      sync.RWMutex
	transformClassLookups    = map[string]map[string]LookupConstructor{}
	transformClassTransforms = map[string]map[string]TransformConstructor{}
)

// RegisterTransformClassLookup registers a lookup constructor for a Transform ClassName.
func RegisterTransformClassLookup(className, lookupName string, ctor LookupConstructor) {
	transformClassRegMu.Lock()
	defer transformClassRegMu.Unlock()
	if transformClassLookups[className] == nil {
		transformClassLookups[className] = make(map[string]LookupConstructor)
	}
	transformClassLookups[className][lookupName] = ctor
}

// UnregisterTransformClassLookup removes a lookup constructor from a Transform ClassName.
func UnregisterTransformClassLookup(className, lookupName string) {
	transformClassRegMu.Lock()
	defer transformClassRegMu.Unlock()
	if m := transformClassLookups[className]; m != nil {
		delete(m, lookupName)
	}
}

// RegisterTransformClassTransform registers a transform constructor for a Transform ClassName.
func RegisterTransformClassTransform(className, lookupName string, ctor TransformConstructor) {
	transformClassRegMu.Lock()
	defer transformClassRegMu.Unlock()
	if transformClassTransforms[className] == nil {
		transformClassTransforms[className] = make(map[string]TransformConstructor)
	}
	transformClassTransforms[className][lookupName] = ctor
}

// UnregisterTransformClassTransform removes a transform constructor from a Transform ClassName.
func UnregisterTransformClassTransform(className, lookupName string) {
	transformClassRegMu.Lock()
	defer transformClassRegMu.Unlock()
	if m := transformClassTransforms[className]; m != nil {
		delete(m, lookupName)
	}
}

// GetTransformClassLookups returns the lookup map registered directly on a Transform ClassName.
func GetTransformClassLookups(className string) map[string]LookupConstructor {
	transformClassRegMu.RLock()
	defer transformClassRegMu.RUnlock()
	src := transformClassLookups[className]
	out := make(map[string]LookupConstructor, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// Transform wraps an LHS expression for lookup/extract transforms (e.g. year, month, date, time).
type Transform struct {
	BaseExpression
	LookupName         string
	ClassName          string
	Lhs                Expression
	TZName             string
	Template           string
	IsJSONKeyTransform bool
	Bilateral          bool
	CustomLookups      map[string]LookupConstructor
	CustomTransforms   map[string]TransformConstructor
	GetLookupHook      func(t *Transform, name string) (LookupConstructor, bool)
	GetTransformHook   func(t *Transform, name string) (TransformConstructor, bool)
	JSONAsText         bool
	Err                error
	CustomSQL          func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error)
	ResolveOutputField func(t *Transform) (Field, error)
}

// DefaultGetLookup looks up name on the Transform instance, its ClassName registry, and then OutputField.
func (t *Transform) DefaultGetLookup(name string) (LookupConstructor, bool) {
	if t.CustomLookups != nil {
		if c, ok := t.CustomLookups[name]; ok {
			return c, true
		}
	}
	if t.ClassName != "" {
		transformClassRegMu.RLock()
		m := transformClassLookups[t.ClassName]
		var c LookupConstructor
		var ok bool
		if m != nil {
			c, ok = m[name]
		}
		transformClassRegMu.RUnlock()
		if ok {
			return c, true
		}
	}
	if outF, err := t.GetOutputField(); err == nil && outF != nil {
		return outF.GetLookup(name)
	}
	return lookupRegistryLookup(name)
}

// DefaultGetTransform looks up transform name on the Transform instance, its ClassName registry, and then OutputField.
func (t *Transform) DefaultGetTransform(name string) (TransformConstructor, bool) {
	if t.CustomTransforms != nil {
		if c, ok := t.CustomTransforms[name]; ok {
			return c, true
		}
	}
	if t.ClassName != "" {
		transformClassRegMu.RLock()
		m := transformClassTransforms[t.ClassName]
		var c TransformConstructor
		var ok bool
		if m != nil {
			c, ok = m[name]
		}
		transformClassRegMu.RUnlock()
		if ok {
			return c, true
		}
	}
	if outF, err := t.GetOutputField(); err == nil && outF != nil {
		return outF.GetTransform(name)
	}
	return transformRegistryLookup(name)
}

// GetLookup resolves a lookup constructor on this Transform (invoking GetLookupHook if set).
func (t *Transform) GetLookup(name string) (LookupConstructor, bool) {
	if t.GetLookupHook != nil {
		return t.GetLookupHook(t, name)
	}
	return t.DefaultGetLookup(name)
}

// GetTransform resolves a transform constructor on this Transform (invoking GetTransformHook if set).
func (t *Transform) GetTransform(name string) (TransformConstructor, bool) {
	if t.GetTransformHook != nil {
		return t.GetTransformHook(t, name)
	}
	return t.DefaultGetTransform(name)
}

// GetBilateralTransforms returns the ordered chain of bilateral transforms ending at t.
func (t *Transform) GetBilateralTransforms() []TransformConstructor {
	var list []TransformConstructor
	if t.Lhs != nil {
		if bt, ok := t.Lhs.(interface{ GetBilateralTransforms() []TransformConstructor }); ok {
			list = bt.GetBilateralTransforms()
		}
	}
	if t.Bilateral {
		tmpl := t
		list = append(list, func(lhs Expression) *Transform {
			cp := *tmpl
			cp.Lhs = lhs
			return &cp
		})
	}
	return list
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

func (t *Transform) GetOutputField() (Field, error) {
	if t.OutputField != nil {
		return t.OutputField, nil
	}
	if t.ResolveOutputField != nil {
		return t.ResolveOutputField(t)
	}
	return nil, nil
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
	if t.Err != nil {
		return nil, t.Err
	}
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
	if t.Err != nil {
		return "", nil, t.Err
	}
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
	tzArg := t.TZName
	if tzArg == "" && compiler != nil && compiler.Query != nil && compiler.Query.Config != nil {
		tzArg = compiler.Query.Config.TZName()
	}
	if tzArg == "" && b != nil && b.Features().SupportsTimezones() && compiler != nil && compiler.Query != nil && compiler.Query.Config != nil && !compiler.Query.Config.UseTZ && compiler.Query.Config.Location().String() != "UTC" {
		tzArg = compiler.Query.Config.Location().String()
	}
	if tzArg != "" && b != nil && !b.Features().SupportsTimezones() && compiler != nil && compiler.Query != nil && compiler.Query.Config != nil && compiler.Query.Config.ConnTimeZone != nil {
		tzArg = tzArg + "@" + compiler.Query.Config.ConnTimeZone.String()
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
		sqlStr, params, err = ops.DatetimeCastDateSQL(lhsSQL, lhsParams, tzArg)
	case "time":
		sqlStr, params, err = ops.DatetimeCastTimeSQL(lhsSQL, lhsParams, tzArg)
	default:
		switch outFieldType {
		case "TimeField":
			sqlStr, params, err = ops.TimeExtractSQL(t.LookupName, lhsSQL, lhsParams)
		case "DateField":
			sqlStr, params, err = ops.DateExtractSQL(t.LookupName, lhsSQL, lhsParams)
		default:
			// DateTimeField or unknown temporal expression
			sqlStr, params, err = ops.DatetimeExtractSQL(t.LookupName, lhsSQL, lhsParams, tzArg)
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

// --- JSONField Lookups ---

func isJSONFieldExpr(e Expression) bool {
	if e == nil {
		return false
	}
	outF, err := e.GetOutputField()
	return err == nil && outF != nil && outF.InternalType() == "JSONField"
}

func isJSONKeyTransform(v any) (*Transform, bool) {
	tr, ok := v.(*Transform)
	if !ok || !tr.IsJSONKeyTransform {
		return nil, false
	}
	return tr, true
}

func isKeyTextLookupName(name string) bool {
	switch name {
	case "iexact", "icontains", "startswith", "istartswith", "endswith", "iendswith", "regex", "iregex":
		return true
	}
	return false
}

func isKeyNumericLookupName(name string) bool {
	switch name {
	case "gt", "gte", "lt", "lte":
		return true
	}
	return false
}

func marshalJSONLookupValue(v any) (string, error) {
	u, isNil, err := unwrapValue(v)
	if err != nil {
		return "", err
	}
	if isNil {
		return "null", nil
	}
	if raw, ok := u.(json.RawMessage); ok {
		return string(raw), nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(u); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// JSONExactLookup implements Django's JSONExact / KeyTransformExact (treating nil RHS as JSON 'null').
type JSONExactLookup struct {
	BuiltinLookup
}

func newJSONExactLookup(lhs Expression, rhs any) Lookup {
	return &JSONExactLookup{BuiltinLookup: *newBuiltinLookup("exact", lhs, rhs)}
}

func (l *JSONExactLookup) CanUseNoneAsRHS() bool { return true }

func (l *JSONExactLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &JSONExactLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *JSONExactLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &JSONExactLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *JSONExactLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &JSONExactLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *JSONExactLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if b != nil && !b.Features().SupportsJSONField() {
		return "", nil, dberr.NewNotSupportedError("JSONFields are not supported on this database backend.", nil)
	}
	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	_, isKeyTr := isJSONKeyTransform(l.Lhs)

	if expr, ok := l.Rhs.(Expression); ok {
		rhsSQL, rhsParams, err := compiler.Compile(expr)
		if err != nil {
			return "", nil, err
		}
		if !isKeyTr && (b == nil || b.Vendor() == "sqlite") {
			if _, isSubq := expr.(*Subquery); !isSubq {
				lhsSQL = fmt.Sprintf("JSON(%s)", lhsSQL)
				rhsSQL = fmt.Sprintf("JSON(%s)", rhsSQL)
			}
		}
		return fmt.Sprintf("%s = %s", lhsSQL, rhsSQL), append(params, rhsParams...), nil
	}

	rawJSON, err := marshalJSONLookupValue(l.Rhs)
	if err != nil {
		return "", nil, err
	}
	ph := compiler.NextPlaceholder()
	if b != nil && b.Vendor() == "postgresql" {
		return fmt.Sprintf("%s = %s::jsonb", lhsSQL, ph), append(params, rawJSON), nil
	}
	if !isKeyTr && (b == nil || b.Vendor() == "sqlite") {
		return fmt.Sprintf("JSON(%s) = JSON(%s)", lhsSQL, ph), append(params, rawJSON), nil
	}
	if b == nil || b.Vendor() == "sqlite" {
		if rawJSON == "null" || rawJSON == "true" || rawJSON == "false" {
			return fmt.Sprintf("%s = %s", lhsSQL, ph), append(params, rawJSON), nil
		}
		return fmt.Sprintf("%s = JSON_EXTRACT(%s, '$')", lhsSQL, ph), append(params, rawJSON), nil
	}
	return fmt.Sprintf("%s = JSON_EXTRACT(%s, '$')", lhsSQL, ph), append(params, rawJSON), nil
}

// JSONHasKeyLookup implements has_key, has_keys, and has_any_keys lookups for JSONField.
type JSONHasKeyLookup struct {
	BuiltinLookup
}

func newJSONHasKeyLookup(name string, lhs Expression, rhs any) *JSONHasKeyLookup {
	return &JSONHasKeyLookup{BuiltinLookup: *newBuiltinLookup(name, lhs, rhs)}
}

func (l *JSONHasKeyLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &JSONHasKeyLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *JSONHasKeyLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &JSONHasKeyLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *JSONHasKeyLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &JSONHasKeyLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *JSONHasKeyLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if b != nil && !b.Features().SupportsJSONField() {
		return "", nil, dberr.NewNotSupportedError("JSONFields are not supported on this database backend.", nil)
	}
	root := l.Lhs
	var prefixKeys []string
	if tr, ok := isJSONKeyTransform(l.Lhs); ok {
		root, prefixKeys = collectJSONKeyChain(tr)
	}

	var targetKeys []string
	switch l.Name {
	case "has_key":
		if rhsTr, ok := isJSONKeyTransform(l.Rhs); ok {
			_, rhsKeys := collectJSONKeyChain(rhsTr)
			if len(rhsKeys) > 1 {
				prefixKeys = append(prefixKeys, rhsKeys[:len(rhsKeys)-1]...)
			}
			if len(rhsKeys) > 0 {
				targetKeys = []string{rhsKeys[len(rhsKeys)-1]}
			}
		} else if expr, ok := l.Rhs.(Expression); ok {
			if b != nil && b.Features() != nil && b.Features().SupportsTupleLookups() {
				baseExpr := root
				for _, k := range prefixKeys {
					baseExpr = KeyTransform(k, baseExpr)
				}
				lhsSQL, params, err := compiler.Compile(baseExpr)
				if err != nil {
					return "", nil, err
				}
				rhsSQL, rhsParams, err := compiler.Compile(expr)
				if err != nil {
					return "", nil, err
				}
				return fmt.Sprintf("jsonb_exists((%s)::jsonb, (%s)::text)", lhsSQL, rhsSQL), append(params, rhsParams...), nil
			}
			targetKeys = []string{fmt.Sprint(l.Rhs)}
		} else {
			targetKeys = []string{fmt.Sprint(l.Rhs)}
		}
	case "has_keys", "has_any_keys":
		items, ok := sliceToAny(l.Rhs)
		if !ok {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("%s expects a slice of key strings", l.Name), nil)
		}
		if len(items) == 0 {
			if l.Name == "has_any_keys" {
				return "", nil, dberr.ErrEmptyResultSet
			}
			return "", nil, dberr.ErrFullResultSet
		}
		targetKeys = make([]string, len(items))
		for i, it := range items {
			targetKeys[i] = fmt.Sprint(it)
		}
	}

	if b != nil && b.Vendor() == "postgresql" {
		baseExpr := root
		for _, k := range prefixKeys {
			baseExpr = KeyTransform(k, baseExpr)
		}
		lhsSQL, params, err := compiler.Compile(baseExpr)
		if err != nil {
			return "", nil, err
		}
		ph := compiler.NextPlaceholder()
		switch l.Name {
		case "has_key":
			return fmt.Sprintf("jsonb_exists((%s)::jsonb, %s)", lhsSQL, ph), append(params, targetKeys[0]), nil
		case "has_keys":
			return fmt.Sprintf("jsonb_exists_all((%s)::jsonb, %s::text[])", lhsSQL, ph), append(params, formatPGTextArray(targetKeys)), nil
		case "has_any_keys":
			return fmt.Sprintf("jsonb_exists_any((%s)::jsonb, %s::text[])", lhsSQL, ph), append(params, formatPGTextArray(targetKeys)), nil
		}
	}

	var parts []string
	var allParams []any
	for _, k := range targetKeys {
		fullKeys := append(append([]string(nil), prefixKeys...), k)
		jsonPath := compileJSONPathObjectKeys(fullKeys)
		lhsSQL, params, err := compiler.Compile(root)
		if err != nil {
			return "", nil, err
		}
		ph := compiler.NextPlaceholder()
		if b != nil && b.Vendor() == "mysql" {
			parts = append(parts, fmt.Sprintf("JSON_CONTAINS_PATH(%s, 'one', %s)", lhsSQL, ph))
		} else {
			parts = append(parts, fmt.Sprintf("JSON_TYPE(%s, %s) IS NOT NULL", lhsSQL, ph))
		}
		allParams = append(allParams, params...)
		allParams = append(allParams, jsonPath)
	}
	joinOp := " AND "
	if l.Name == "has_any_keys" {
		joinOp = " OR "
	}
	if len(parts) == 1 {
		return parts[0], allParams, nil
	}
	return "(" + strings.Join(parts, joinOp) + ")", allParams, nil
}

// JSONContainsLookup implements JSONField contains (@>) and contained_by (<@) lookups.
type JSONContainsLookup struct {
	BuiltinLookup
}

func newJSONContainsLookup(name string, lhs Expression, rhs any) Lookup {
	return &JSONContainsLookup{BuiltinLookup: *newBuiltinLookup(name, lhs, rhs)}
}

func (l *JSONContainsLookup) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := l.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &JSONContainsLookup{BuiltinLookup: *res.(*BuiltinLookup)}, nil
}

func (l *JSONContainsLookup) RelabeledClone(changeMap map[string]string) Expression {
	res := l.BuiltinLookup.RelabeledClone(changeMap)
	return &JSONContainsLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *JSONContainsLookup) Clone() Expression {
	res := l.BuiltinLookup.Clone()
	return &JSONContainsLookup{BuiltinLookup: *res.(*BuiltinLookup)}
}

func (l *JSONContainsLookup) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if b != nil && !b.Features().SupportsJSONFieldContains() {
		return "", nil, dberr.NewNotSupportedError(fmt.Sprintf("%s lookup is not supported on this database backend.", l.Name), nil)
	}
	lhsSQL, params, err := l.processLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	var rhsSQL string
	var rhsParams []any
	if expr, ok := l.Rhs.(Expression); ok {
		rhsSQL, rhsParams, err = compiler.Compile(expr)
		if err != nil {
			return "", nil, err
		}
	} else {
		rawJSON, err := marshalJSONLookupValue(l.Rhs)
		if err != nil {
			return "", nil, err
		}
		ph := compiler.NextPlaceholder()
		if b != nil && b.Features() != nil && b.Features().SupportsTupleLookups() {
			rhsSQL = ph + "::jsonb"
		} else {
			rhsSQL = ph
		}
		rhsParams = []any{rawJSON}
	}
	params = append(params, rhsParams...)
	if b != nil && b.Vendor() == "postgresql" {
		op := "@>"
		if l.Name == "contained_by" {
			op = "<@"
		}
		return fmt.Sprintf("(%s %s %s)", lhsSQL, op, rhsSQL), params, nil
	}
	if l.Name == "contained_by" {
		return fmt.Sprintf("JSON_CONTAINS(%s, %s)", rhsSQL, lhsSQL), params, nil
	}
	return fmt.Sprintf("JSON_CONTAINS(%s, %s)", lhsSQL, rhsSQL), params, nil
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
		if v.Name != "" {
			return strings.ToUpper(v.Name[:1]) + v.Name[1:]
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
		if err := checkSubqueryDB(subq, outer); err != nil {
			l.err = err
			return
		}
		if l.Name != "in" && l.Name != "exact" {
			l.err = dberr.NewFieldError(fmt.Sprintf("'%s' doesn't support multi-column subqueries.", l.Name), nil)
			return
		}
		cloned := subq.Clone()
		if !cloned.IsSliced() && len(cloned.DistinctFields) == 0 && !cloned.SelectForUpdate {
			cloned.ClearOrdering(true, true)
		}
		if l.Name == "in" && l.FromRelation && !cloned.ValuesMode && cloned.DefaultCols && len(cloned.Select) == 0 &&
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
		} else if !cloned.ValuesMode && cloned.DefaultCols && len(cloned.Select) == 0 &&
			cloned.Model != nil && len(cloned.Model.PKFields()) == nLHS {
			pkFields := cloned.Model.PKFields()
			sel := make([]Expression, nLHS)
			initAlias := cloned.GetInitialAlias()
			for i, pf := range pkFields {
				sel[i] = pf.GetCol(initAlias)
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
				if cloned.Model != nil && len(cloned.Model.PKFields()) > 0 {
					numCols = len(cloned.Model.PKFields())
				} else {
					numCols = 1
				}
			}
			if numCols != nLHS {
				lookupLabel := l.Name
				if l.Name == "in" {
					lookupLabel = "'in'"
				}
				l.err = dberr.NewFieldError(fmt.Sprintf("The QuerySet value for the %s lookup must have %d selected fields (received %d)", lookupLabel, nLHS, numCols), nil)
				return
			}
		}
		l.RHSSubquery = NewSubquery(cloned)
		return
	}

	if expr, isExpr := l.RHSRaw.(Expression); isExpr {
		switch ev := expr.(type) {
		case *ColPairs:
			switch l.Name {
			case "exact", "gt", "gte", "lt", "lte":
				if len(ev.Targets) != nLHS {
					l.err = dberr.NewFieldError("Composite field lookups only work with composite expressions.", nil)
					return
				}
				cols := ev.GetCols()
				l.RHSTuple = make([]any, len(cols))
				for i, c := range cols {
					l.RHSTuple[i] = c
				}
				l.RHSRaw = nil
				return
			}
		case *ResolvedOuterRef, *OuterRefExpr:
			switch l.Name {
			case "exact", "gt", "gte", "lt", "lte":
				return
			}
		}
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
	if len(l.RHSTuples) > 0 {
		cp.RHSTuples = make([][]any, len(l.RHSTuples))
		for ti, tup := range l.RHSTuples {
			cpTup := make([]any, len(tup))
			for ci, rv := range tup {
				if re, ok := rv.(Expression); ok {
					res, err := re.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
					if err != nil {
						return nil, err
					}
					cpTup[ci] = res
				} else {
					cpTup[ci] = rv
				}
			}
			cp.RHSTuples[ti] = cpTup
		}
	}
	if len(cp.RHSTuple) == 0 && cp.RHSSubquery == nil && cp.RHSRaw != nil {
		if expr, ok := cp.RHSRaw.(Expression); ok {
			if ror, isROR := expr.(*ResolvedOuterRef); isROR && q != nil && q.OuterQuery == nil {
				cp.RHSRaw = ror.Clone()
			} else {
				res, err := expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
				if err != nil {
					return nil, err
				}
				if cpRHS, isCP := res.(*ColPairs); isCP {
					if len(cpRHS.Targets) != len(cp.LHSExprs) {
						return nil, dberr.NewFieldError("Composite field lookups only work with composite expressions.", nil)
					}
					cols := cpRHS.GetCols()
					cp.RHSTuple = make([]any, len(cols))
					for i, c := range cols {
						cp.RHSTuple[i] = c
					}
					cp.RHSRaw = nil
				} else if resROR, stillROR := res.(*ResolvedOuterRef); stillROR {
					cp.RHSRaw = resROR
				} else {
					return nil, dberr.NewFieldError("Composite field lookups only work with composite expressions.", nil)
				}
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
	if len(l.RHSTuple) > 0 {
		cp.RHSTuple = make([]any, len(l.RHSTuple))
		for i, rv := range l.RHSTuple {
			if re, ok := rv.(Expression); ok {
				cp.RHSTuple[i] = re.RelabeledClone(changeMap)
			} else {
				cp.RHSTuple[i] = rv
			}
		}
	}
	if len(l.RHSTuples) > 0 {
		cp.RHSTuples = make([][]any, len(l.RHSTuples))
		for ti, tup := range l.RHSTuples {
			cpTup := make([]any, len(tup))
			for ci, rv := range tup {
				if re, ok := rv.(Expression); ok {
					cpTup[ci] = re.RelabeledClone(changeMap)
				} else {
					cpTup[ci] = rv
				}
			}
			cp.RHSTuples[ti] = cpTup
		}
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
		if b != nil && b.Features() != nil && b.Features().SupportsTupleLookups() {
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
	if l.Name == "exact" && l.RHSSubquery != nil {
		subSQL, subParams, err := l.RHSSubquery.AsSQL(compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, subParams...)
		return fmt.Sprintf("(%s) = %s", strings.Join(lhsSQLs, ", "), subSQL), params, nil
	}
	if len(l.RHSTuple) == 0 && l.RHSRaw != nil {
		if expr, ok := l.RHSRaw.(Expression); ok {
			if _, _, err := compiler.Compile(expr); err != nil {
				return "", nil, err
			}
		}
		return "", nil, dberr.NewFieldError("Composite field lookups only work with composite expressions.", nil)
	}
	if b != nil && b.Features() != nil && b.Features().SupportsTupleLookups() {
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
