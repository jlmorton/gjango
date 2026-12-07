package orm

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// AggregateOption configures an Aggregate expression.
type AggregateOption func(*Aggregate)

// WithDistinct enables DISTINCT inside the aggregate call (e.g. COUNT(DISTINCT col)).
func WithDistinct() AggregateOption {
	return func(a *Aggregate) { a.Distinct = true }
}

// WithFilter attaches a conditional FILTER (WHERE ...) predicate to the aggregate.
func WithFilter(q *QNode) AggregateOption {
	return func(a *Aggregate) { a.Filter = q }
}

// WithAggDefault specifies a fallback value (via COALESCE) when the aggregate returns NULL.
func WithAggDefault(val any) AggregateOption {
	return func(a *Aggregate) {
		a.Default = asExpression(val)
		a.HasAggDefault = true
	}
}

// WithAggOutputField overrides the OutputField of an Aggregate expression.
func WithAggOutputField(f Field) AggregateOption {
	return func(a *Aggregate) { a.OutputField = f }
}

// WithSample switches StdDev / Variance from population to sample mode (STDDEV_SAMP / VAR_SAMP).
func WithSample() AggregateOption {
	return func(a *Aggregate) { a.Sample = true }
}

// WithOrderBy attaches an ORDER BY clause inside the aggregate call (e.g. STRING_AGG(x, ',' ORDER BY y DESC)).
func WithOrderBy(exprs ...any) AggregateOption {
	return func(a *Aggregate) {
		for _, e := range exprs {
			if e == nil {
				continue
			}
			switch v := e.(type) {
			case *OrderBy:
				a.OrderBy = append(a.OrderBy, v)
			case string:
				if v == "" {
					continue
				}
				if strings.HasPrefix(v, "-") {
					a.OrderBy = append(a.OrderBy, NewOrderBy(F(v[1:]), true))
				} else if strings.HasPrefix(v, "+") {
					a.OrderBy = append(a.OrderBy, NewOrderBy(F(v[1:]), false))
				} else {
					a.OrderBy = append(a.OrderBy, NewOrderBy(F(v), false))
				}
			case Expression:
				a.OrderBy = append(a.OrderBy, NewOrderBy(v, false))
			default:
				a.Err = dberr.NewFieldError("Aggregate order_by must be a field name string or Expression", nil)
			}
		}
	}
}

// Aggregate represents a SQL aggregate function (Count, Sum, Avg, Min, Max, StdDev, Variance, StringAgg).
type Aggregate struct {
	Func
	Distinct      bool
	Filter        *QNode
	FilterExpr    Expression
	Default       Expression
	HasAggDefault bool
	Sample        bool
	AllowDistinct bool
	OrderBy       []*OrderBy
}

func newAggregate(function string, expr any, outputField Field, allowDistinct bool, opts ...AggregateOption) *Aggregate {
	var arg Expression
	if s, ok := expr.(string); ok {
		if s == "*" {
			arg = &Star{}
		} else {
			arg = F(s)
		}
	} else {
		arg = asExpression(expr)
	}
	agg := &Aggregate{
		Func: Func{
			BaseExpression: BaseExpression{OutputField: outputField},
			Function:       function,
			Expressions:    []Expression{arg},
		},
		AllowDistinct: allowDistinct,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(agg)
		}
	}
	if function == "COUNT" && agg.HasAggDefault {
		agg.Err = dberr.NewFieldError("Count does not allow default.", nil)
	}
	if _, isStar := arg.(*Star); isStar && agg.Filter != nil {
		agg.Err = dberr.NewFieldError("Star cannot be used with filter. Please specify a field.", nil)
	}
	return agg
}

func aggFuncTitle(fn string) string {
	switch strings.ToUpper(fn) {
	case "COUNT":
		return "Count"
	case "SUM":
		return "Sum"
	case "AVG":
		return "Avg"
	case "MIN":
		return "Min"
	case "MAX":
		return "Max"
	case "STDDEV_POP", "STDDEV_SAMP":
		return "StdDev"
	case "VAR_POP", "VAR_SAMP":
		return "Variance"
	case "STRING_AGG":
		return "StringAgg"
	default:
		return fn
	}
}

func exprLabel(e Expression) string {
	switch v := e.(type) {
	case *FExpr:
		return v.Name
	case *Ref:
		return v.Refs
	case *Col:
		if v.Target != nil {
			return v.Target.Name()
		}
	}
	return fmt.Sprint(e)
}

func (a *Aggregate) GetOutputField() (Field, error) {
	if a.OutputField != nil {
		return a.OutputField, nil
	}
	if len(a.Expressions) > 0 && a.Expressions[0] != nil {
		srcF, err := a.Expressions[0].GetOutputField()
		if err == nil && srcF != nil {
			if a.Function == "ARRAY_AGG" {
				return NewArrayField("", srcF), nil
			}
			if a.Function == "AVG" {
				t := srcF.InternalType()
				if t == "DurationField" || t == "DecimalField" {
					return srcF, nil
				}
				return NewFloatField(""), nil
			}
			return srcF, nil
		}
	}
	if a.Function == "ARRAY_AGG" {
		return NewArrayField("", NewTextField("")), nil
	}
	if a.Function == "AVG" {
		return NewFloatField(""), nil
	}
	return nil, nil
}

func (a *Aggregate) ContainsAggregate() bool  { return true }
func (a *Aggregate) IsSummary() bool          { return true }
func (a *Aggregate) GetGroupByCols() []*Col   { return nil }
func (a *Aggregate) ContainsOverClause() bool { return anySourceContainsOver(a.GetSourceExpressions()) }
func (a *Aggregate) ContainsColumnReferences() bool {
	return anySourceContainsCols(a.GetSourceExpressions())
}

// DefaultAlias returns Django's automatic aggregate alias (e.g. "book__pages__sum").
func (a *Aggregate) DefaultAlias() string {
	suffix := strings.ToLower(a.Function)
	if len(a.Expressions) > 0 {
		switch v := a.Expressions[0].(type) {
		case *FExpr:
			return v.Name + LookupSep + suffix
		case *Col:
			if v.Target != nil {
				return v.Target.Name() + LookupSep + suffix
			}
		case *Star:
			return "star" + LookupSep + suffix
		}
	}
	return suffix
}

func (a *Aggregate) GetSourceExpressions() []Expression {
	out := append([]Expression(nil), a.Expressions...)
	if a.FilterExpr != nil {
		out = append(out, a.FilterExpr)
	}
	for _, ob := range a.OrderBy {
		out = append(out, ob)
	}
	if a.HasAggDefault && a.Default != nil {
		out = append(out, a.Default)
	}
	return out
}

func (a *Aggregate) SetSourceExpressions(exprs []Expression) {
	idx := 0
	for i := range a.Expressions {
		if idx < len(exprs) {
			a.Expressions[i] = exprs[idx]
			idx++
		}
	}
	if a.FilterExpr != nil && idx < len(exprs) {
		a.FilterExpr = exprs[idx]
		idx++
	}
	for i := range a.OrderBy {
		if idx < len(exprs) {
			if ob, ok := exprs[idx].(*OrderBy); ok {
				a.OrderBy[i] = ob
			}
			idx++
		}
	}
	if a.HasAggDefault && a.Default != nil && idx < len(exprs) {
		a.Default = exprs[idx]
	}
}

func (a *Aggregate) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if a.Err != nil {
		return nil, a.Err
	}
	if a.Function == "COUNT" && a.HasAggDefault {
		return nil, dberr.NewFieldError("Count does not allow default.", nil)
	}
	if len(a.Expressions) > 0 {
		if _, isStar := a.Expressions[0].(*Star); isStar && a.Filter != nil {
			return nil, dberr.NewFieldError("Star cannot be used with filter. Please specify a field.", nil)
		}
	}
	if a.CustomSQL == nil && a.Function != "STRING_AGG" && !isTwoArgAggregate(a.Function) && len(a.Expressions) != 1 {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s takes exactly 1 argument (%d given)", aggFuncTitle(a.Function), len(a.Expressions)), nil)
	}
	if isTwoArgAggregate(a.Function) && len(a.Expressions) != 2 {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s requires 2 arguments (y, x)", aggFuncTitle(a.Function)), nil)
	}
	cp := *a
	cp.Expressions = make([]Expression, len(a.Expressions))
	for i, e := range a.Expressions {
		res, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if colPairs, isCP := res.(*ColPairs); isCP {
			if a.Function == "COUNT" {
				if a.Distinct {
					return nil, dberr.NewFieldError("COUNT(DISTINCT) doesn't support composite primary keys", nil)
				}
				cols := colPairs.GetCols()
				if len(cols) > 0 {
					res = cols[0]
				}
			} else {
				return nil, dberr.NewFieldError(fmt.Sprintf("%s expression does not support composite primary keys.", aggFuncTitle(a.Function)), nil)
			}
		}
		if res.ContainsAggregate() {
			lbl := exprLabel(e)
			return nil, dberr.NewFieldError(fmt.Sprintf("Cannot compute %s('%s'): '%s' is an aggregate", aggFuncTitle(a.Function), lbl, lbl), nil)
		}
		cp.Expressions[i] = res
	}
	if a.Filter != nil {
		resFilter, err := a.Filter.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.FilterExpr = resFilter
	}
	if len(a.OrderBy) > 0 {
		cp.OrderBy = make([]*OrderBy, len(a.OrderBy))
		for i, ob := range a.OrderBy {
			resOB, err := ob.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
			if err != nil {
				return nil, err
			}
			cp.OrderBy[i] = resOB.(*OrderBy)
		}
	}
	if a.HasAggDefault && a.Default != nil {
		resDef, err := a.Default.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if a.Function == "ARRAY_AGG" {
			if v, ok := resDef.(*Value); ok && v.OutputField == nil {
				if outF, err := cp.GetOutputField(); err == nil && outF != nil {
					vCopy := *v
					vCopy.OutputField = outF
					resDef = &vCopy
				}
			}
		} else if a.Function == "JSONB_AGG" {
			if v, ok := resDef.(*Value); ok && v.OutputField == nil {
				vCopy := *v
				vCopy.OutputField = NewJSONField("")
				resDef = &vCopy
			}
		}
		cp.Default = resDef
	}
	return &cp, nil
}

func (a *Aggregate) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if a.Err != nil {
		return "", nil, a.Err
	}
	if a.CustomSQL != nil {
		aggSQL, params, err := a.CustomSQL(&a.Func, compiler, b)
		if err != nil {
			return "", nil, err
		}
		if a.FilterExpr != nil && b != nil && b.Features().SupportsAggregateFilterClause() {
			fs, fp, fErr := compiler.Compile(a.FilterExpr)
			if fErr != nil {
				if fErr == dberr.ErrEmptyResultSet {
					if a.HasAggDefault && a.Default != nil {
						return compiler.Compile(a.Default)
					}
					return "NULL", nil, nil
				}
				if fErr != dberr.ErrFullResultSet {
					return "", nil, fErr
				}
			} else if fs != "" {
				aggSQL = fmt.Sprintf("%s FILTER (WHERE %s)", aggSQL, fs)
				params = append(params, fp...)
			}
		}
		return aggSQL, params, nil
	}
	if len(a.Expressions) == 0 {
		return "", nil, dberr.NewFieldError("aggregate has no source expression", nil)
	}
	innerExpr := a.Expressions[0]

	supportsFilter := b != nil && b.Features().SupportsAggregateFilterClause()

	var filterSQL string
	var filterParams []any
	hasFilter := false
	if a.FilterExpr != nil {
		if supportsFilter {
			probe := NewSQLCompiler(compiler.Query, b)
			fs, _, err := probe.Compile(a.FilterExpr)
			if err != nil {
				if err == dberr.ErrEmptyResultSet {
					if a.HasAggDefault && a.Default != nil {
						return compiler.Compile(a.Default)
					}
					if a.Function == "COUNT" {
						return "0", nil, nil
					}
					return "NULL", nil, nil
				}
				if err != dberr.ErrFullResultSet {
					return "", nil, err
				}
			} else if fs != "" {
				hasFilter = true
			}
		} else {
			fs, fp, err := compiler.Compile(a.FilterExpr)
			if err != nil {
				if err == dberr.ErrEmptyResultSet {
					if a.HasAggDefault && a.Default != nil {
						return compiler.Compile(a.Default)
					}
					if a.Function == "COUNT" {
						return "0", nil, nil
					}
					return "NULL", nil, nil
				}
				if err != dberr.ErrFullResultSet {
					return "", nil, err
				}
			} else {
				filterSQL = fs
				filterParams = fp
			}
		}
	}

	distinctPrefix := ""
	if a.Distinct {
		if !a.AllowDistinct {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("%s does not support distinct=True", a.Function), nil)
		}
		if b != nil && b.Vendor() == "sqlite" && len(a.Expressions) > 1 {
			return "", nil, dberr.NewNotSupportedError("SQLite doesn't support DISTINCT on aggregate functions accepting multiple arguments.", nil)
		}
		distinctPrefix = "DISTINCT "
	}
	if b != nil && b.Vendor() == "sqlite" && len(a.Expressions) > 0 {
		switch a.Function {
		case "SUM", "AVG", "STDDEV_POP", "STDDEV_SAMP", "VAR_POP", "VAR_SAMP":
			if of, err := a.Expressions[0].GetOutputField(); err == nil && of != nil {
				switch of.InternalType() {
				case "DateField", "TimeField", "DateTimeField":
					return "", nil, dberr.NewNotSupportedError(
						fmt.Sprintf("%s is not supported on %s fields on SQLite.", a.Function, of.InternalType()),
						nil,
					)
				}
			}
		}
	}

	compileOrderBy := func() (string, []any, error) {
		if len(a.OrderBy) == 0 {
			return "", nil, nil
		}
		obSQLs := make([]string, 0, len(a.OrderBy))
		var obParams []any
		for _, ob := range a.OrderBy {
			s, p, err := compiler.Compile(ob)
			if err != nil {
				return "", nil, err
			}
			obSQLs = append(obSQLs, s)
			obParams = append(obParams, p...)
		}
		return " ORDER BY " + strings.Join(obSQLs, ", "), obParams, nil
	}

	var aggSQL string
	var params []any

	if a.Function == "STRING_AGG" && len(a.Expressions) >= 2 {
		delimExpr := a.Expressions[1]
		isMySQL := b != nil && b.Vendor() == "mysql"
		if filterSQL != "" && !supportsFilter {
			innerSQL, innerParams, err := compiler.Compile(innerExpr)
			if err != nil {
				return "", nil, err
			}
			wrappedInner := fmt.Sprintf("CASE WHEN %s THEN %s ELSE NULL END", filterSQL, innerSQL)
			params = append(params, filterParams...)
			params = append(params, innerParams...)
			if isMySQL {
				obSQL, obParams, err := compileOrderBy()
				if err != nil {
					return "", nil, err
				}
				params = append(params, obParams...)
				delimSQL, delimParams, err := compiler.Compile(delimExpr)
				if err != nil {
					return "", nil, err
				}
				params = append(params, delimParams...)
				aggSQL = fmt.Sprintf("GROUP_CONCAT(%s%s%s SEPARATOR %s)", distinctPrefix, wrappedInner, obSQL, delimSQL)
			} else {
				delimSQL, delimParams, err := compiler.Compile(delimExpr)
				if err != nil {
					return "", nil, err
				}
				params = append(params, delimParams...)
				obSQL, obParams, err := compileOrderBy()
				if err != nil {
					return "", nil, err
				}
				params = append(params, obParams...)
				aggSQL = fmt.Sprintf("STRING_AGG(%s%s, %s%s)", distinctPrefix, wrappedInner, delimSQL, obSQL)
			}
		} else {
			innerSQL, innerParams, err := compiler.Compile(innerExpr)
			if err != nil {
				return "", nil, err
			}
			params = append(params, innerParams...)
			if isMySQL {
				obSQL, obParams, err := compileOrderBy()
				if err != nil {
					return "", nil, err
				}
				params = append(params, obParams...)
				delimSQL, delimParams, err := compiler.Compile(delimExpr)
				if err != nil {
					return "", nil, err
				}
				params = append(params, delimParams...)
				aggSQL = fmt.Sprintf("GROUP_CONCAT(%s%s%s SEPARATOR %s)", distinctPrefix, innerSQL, obSQL, delimSQL)
			} else {
				delimSQL, delimParams, err := compiler.Compile(delimExpr)
				if err != nil {
					return "", nil, err
				}
				params = append(params, delimParams...)
				obSQL, obParams, err := compileOrderBy()
				if err != nil {
					return "", nil, err
				}
				params = append(params, obParams...)
				aggSQL = fmt.Sprintf("STRING_AGG(%s%s, %s%s)", distinctPrefix, innerSQL, delimSQL, obSQL)
			}
			if hasFilter {
				fs, fp, err := compiler.Compile(a.FilterExpr)
				if err != nil {
					return "", nil, err
				}
				if fs != "" {
					aggSQL = fmt.Sprintf("%s FILTER (WHERE %s)", aggSQL, fs)
					params = append(params, fp...)
				}
			}
		}
	} else if filterSQL != "" && !supportsFilter {
		innerSQL, innerParams, err := compiler.Compile(innerExpr)
		if err != nil {
			return "", nil, err
		}
		if _, isStar := innerExpr.(*Star); isStar {
			innerSQL = "1"
			innerParams = nil
		}
		params = append(params, filterParams...)
		params = append(params, innerParams...)
		obSQL, obParams, err := compileOrderBy()
		if err != nil {
			return "", nil, err
		}
		params = append(params, obParams...)
		aggSQL = fmt.Sprintf("%s(%sCASE WHEN %s THEN %s ELSE NULL END%s)", a.Function, distinctPrefix, filterSQL, innerSQL, obSQL)
	} else {
		innerSQL, innerParams, err := compiler.Compile(innerExpr)
		if err != nil {
			return "", nil, err
		}
		params = append(params, innerParams...)
		if isTwoArgAggregate(a.Function) && len(a.Expressions) >= 2 {
			arg2SQL, arg2Params, err := compiler.Compile(a.Expressions[1])
			if err != nil {
				return "", nil, err
			}
			innerSQL = innerSQL + ", " + arg2SQL
			params = append(params, arg2Params...)
		}
		obSQL, obParams, err := compileOrderBy()
		if err != nil {
			return "", nil, err
		}
		params = append(params, obParams...)
		aggSQL = fmt.Sprintf("%s(%s%s%s)", a.Function, distinctPrefix, innerSQL, obSQL)
		if hasFilter {
			fs, fp, err := compiler.Compile(a.FilterExpr)
			if err != nil {
				return "", nil, err
			}
			if fs != "" {
				aggSQL = fmt.Sprintf("%s FILTER (WHERE %s)", aggSQL, fs)
				params = append(params, fp...)
			}
		}
	}

	if a.HasAggDefault && a.Default != nil {
		defSQL, defParams, err := compiler.Compile(a.Default)
		if err != nil {
			return "", nil, err
		}
		aggSQL = fmt.Sprintf("COALESCE(%s, %s)", aggSQL, defSQL)
		params = append(params, defParams...)
	}

	if b != nil && b.Vendor() == "sqlite" {
		if outF, err := a.GetOutputField(); err == nil && outF != nil && outF.InternalType() == "DecimalField" {
			aggSQL = fmt.Sprintf("CAST(%s AS NUMERIC)", aggSQL)
		}
	}

	return aggSQL, params, nil
}

func (a *Aggregate) RelabeledClone(changeMap map[string]string) Expression {
	cp := *a
	cp.Expressions = make([]Expression, len(a.Expressions))
	for i, e := range a.Expressions {
		cp.Expressions[i] = e.RelabeledClone(changeMap)
	}
	if a.FilterExpr != nil {
		cp.FilterExpr = a.FilterExpr.RelabeledClone(changeMap)
	}
	if len(a.OrderBy) > 0 {
		cp.OrderBy = make([]*OrderBy, len(a.OrderBy))
		for i, ob := range a.OrderBy {
			cp.OrderBy[i] = ob.RelabeledClone(changeMap).(*OrderBy)
		}
	}
	if a.Default != nil {
		cp.Default = a.Default.RelabeledClone(changeMap)
	}
	return &cp
}

func (a *Aggregate) Clone() Expression {
	cp := *a
	cp.Expressions = make([]Expression, len(a.Expressions))
	for i, e := range a.Expressions {
		cp.Expressions[i] = e.Clone()
	}
	if a.Filter != nil {
		cp.Filter = a.Filter.Clone()
	}
	if a.FilterExpr != nil {
		cp.FilterExpr = a.FilterExpr.Clone()
	}
	if len(a.OrderBy) > 0 {
		cp.OrderBy = make([]*OrderBy, len(a.OrderBy))
		for i, ob := range a.OrderBy {
			cp.OrderBy[i] = ob.Clone().(*OrderBy)
		}
	}
	if a.Default != nil {
		cp.Default = a.Default.Clone()
	}
	return &cp
}

func (a *Aggregate) Asc(opts ...OrderOption) *OrderBy  { return NewOrderBy(a, false, opts...) }
func (a *Aggregate) Desc(opts ...OrderOption) *OrderBy { return NewOrderBy(a, true, opts...) }
func (a *Aggregate) Add(rhs any) *CombinedExpression {
	return NewCombinedExpression(a, "+", asExpression(rhs))
}
func (a *Aggregate) Sub(rhs any) *CombinedExpression {
	return NewCombinedExpression(a, "-", asExpression(rhs))
}
func (a *Aggregate) Mul(rhs any) *CombinedExpression {
	return NewCombinedExpression(a, "*", asExpression(rhs))
}
func (a *Aggregate) Div(rhs any) *CombinedExpression {
	return NewCombinedExpression(a, "/", asExpression(rhs))
}
func (a *Aggregate) Mod(rhs any) *CombinedExpression {
	return NewCombinedExpression(a, "%%", asExpression(rhs))
}

// Count returns a COUNT(expr) aggregate (supports Count("*"), WithDistinct(), WithFilter(), WithAggDefault()).
func Count(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("COUNT", expr, NewIntegerField(""), true, opts...)
}

// Sum returns a SUM(expr) aggregate.
func Sum(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("SUM", expr, nil, true, opts...)
}

// Avg returns an AVG(expr) aggregate.
func Avg(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("AVG", expr, nil, true, opts...)
}

// Min returns a MIN(expr) aggregate.
func Min(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("MIN", expr, nil, false, opts...)
}

// Max returns a MAX(expr) aggregate.
func Max(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("MAX", expr, nil, false, opts...)
}

// StdDev returns a STDDEV_POP (or STDDEV_SAMP with WithSample()) aggregate.
func StdDev(expr any, opts ...AggregateOption) *Aggregate {
	agg := newAggregate("STDDEV_POP", expr, NewFloatField(""), false, opts...)
	if agg.Sample {
		agg.Function = "STDDEV_SAMP"
	}
	return agg
}

// Variance returns a VAR_POP (or VAR_SAMP with WithSample()) aggregate.
func Variance(expr any, opts ...AggregateOption) *Aggregate {
	agg := newAggregate("VAR_POP", expr, NewFloatField(""), false, opts...)
	if agg.Sample {
		agg.Function = "VAR_SAMP"
	}
	return agg
}

// StringAgg returns a STRING_AGG(expr, delimiter [ORDER BY ...]) aggregate
// (GROUP_CONCAT(... SEPARATOR ...) on MySQL).
func StringAgg(expr any, delimiter string, opts ...AggregateOption) *Aggregate {
	agg := newAggregate("STRING_AGG", expr, NewTextField(""), true, opts...)
	agg.Expressions = append(agg.Expressions, NewValue(delimiter))
	return agg
}
