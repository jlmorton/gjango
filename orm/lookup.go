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
	if targetLHS != nil && targetLHS.Conditional() && isBinaryComparisonLookup(l.Name) {
		lhsSQL = "(" + lhsSQL + ")"
	}
	return lhsSQL, params, nil
}

func (l *BuiltinLookup) processLHS(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return l.ProcessLHS(compiler, b)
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
		if minLim != nil && n.Cmp(big.NewInt(*minLim)) <= 0 {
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
		if maxLim != nil && n.Cmp(big.NewInt(*maxLim)) >= 0 {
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
		if transformed.Conditional() && isBinaryComparisonLookup(l.Name) {
			rhsSQL = "(" + rhsSQL + ")"
		}
		return rhsSQL, params, nil
	}
	stripUUIDHyphens := b != nil && !b.Features().HasNativeUUIDField() && l.isUUIDTextTarget() && !isBinaryComparisonLookup(l.Name)
	if expr, ok := l.Rhs.(Expression); ok {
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
		if expr.Conditional() && isBinaryComparisonLookup(l.Name) {
			rhsSQL = "(" + rhsSQL + ")"
		}
		return rhsSQL, params, nil
	}
	if q, ok := l.Rhs.(*Query); ok {
		sq := NewSubquery(q)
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

	loc := time.UTC
	if tr.TZName != "" {
		if loaded, lerr := time.LoadLocation(tr.TZName); lerr == nil {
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
	escaped := fmt.Sprintf("REPLACE(REPLACE(REPLACE(%s, '\\', '\\\\'), '%%', '\\%%'), '_', '\\_')", rhsSQL)
	if vendor == "mysql" {
		escaped = fmt.Sprintf("REPLACE(REPLACE(REPLACE(%s, '\\\\', '\\\\\\\\'), '%%', '\\%%'), '_', '\\_')", rhsSQL)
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
		if len(bilateral) > 0 {
			return "", nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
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
			if b != nil && b.Vendor() == "postgresql" {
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
			if b != nil && b.Vendor() == "postgresql" {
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
		if b != nil && b.Vendor() == "postgresql" {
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
