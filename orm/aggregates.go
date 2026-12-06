package orm

import (
	"fmt"
	"strings"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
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

// WithSample switches StdDev / Variance from population to sample mode (STDDEV_SAMP / VAR_SAMP).
func WithSample() AggregateOption {
	return func(a *Aggregate) { a.Sample = true }
}

// Aggregate represents a SQL aggregate function (Count, Sum, Avg, Min, Max, StdDev, Variance).
type Aggregate struct {
	Func
	Distinct      bool
	Filter        *QNode
	FilterExpr    Expression
	Default       Expression
	HasAggDefault bool
	Sample        bool
	AllowDistinct bool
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
	return agg
}

func (a *Aggregate) ContainsAggregate() bool { return true }
func (a *Aggregate) IsSummary() bool         { return true }
func (a *Aggregate) GetGroupByCols() []*Col  { return nil }

func (a *Aggregate) GetSourceExpressions() []Expression {
	out := append([]Expression(nil), a.Expressions...)
	if a.FilterExpr != nil {
		out = append(out, a.FilterExpr)
	}
	return out
}

func (a *Aggregate) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *a
	cp.Expressions = make([]Expression, len(a.Expressions))
	for i, e := range a.Expressions {
		res, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		if res.ContainsAggregate() {
			return nil, dberr.NewFieldError(fmt.Sprintf("Cannot compute %s('%s'): aggregate expressions cannot be nested", a.Function, e), nil)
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
	if a.HasAggDefault && a.Default != nil {
		resDef, err := a.Default.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Default = resDef
	}
	return &cp, nil
}

func (a *Aggregate) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if len(a.Expressions) == 0 {
		return "", nil, dberr.NewFieldError("aggregate has no source expression", nil)
	}
	innerExpr := a.Expressions[0]

	var filterSQL string
	var filterParams []any
	if a.FilterExpr != nil {
		fs, fp, err := compiler.Compile(a.FilterExpr)
		if err != nil {
			if err == dberr.ErrEmptyResultSet {
				// Empty filter: aggregate evaluates over 0 rows.
				if a.Function == "COUNT" {
					if a.HasAggDefault && a.Default != nil {
						return compiler.Compile(a.Default)
					}
					return "0", nil, nil
				}
				if a.HasAggDefault && a.Default != nil {
					return compiler.Compile(a.Default)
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

	innerSQL, params, err := compiler.Compile(innerExpr)
	if err != nil {
		return "", nil, err
	}

	distinctPrefix := ""
	if a.Distinct {
		if !a.AllowDistinct {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("%s does not support distinct=True", a.Function), nil)
		}
		distinctPrefix = "DISTINCT "
	}

	var aggSQL string
	if filterSQL != "" {
		if b != nil && b.Features().SupportsAggregateFilterClause() {
			aggSQL = fmt.Sprintf("%s(%s%s) FILTER (WHERE %s)", a.Function, distinctPrefix, innerSQL, filterSQL)
			params = append(params, filterParams...)
		} else {
			// Fallback using CASE WHEN ... THEN expr END
			if _, isStar := innerExpr.(*Star); isStar {
				innerSQL = "1"
				params = nil
			}
			aggSQL = fmt.Sprintf("%s(%sCASE WHEN %s THEN %s ELSE NULL END)", a.Function, distinctPrefix, filterSQL, innerSQL)
			params = append(filterParams, params...)
		}
	} else {
		aggSQL = fmt.Sprintf("%s(%s%s)", a.Function, distinctPrefix, innerSQL)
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
	if a.Default != nil {
		cp.Default = a.Default.Clone()
	}
	return &cp
}

// Count returns a COUNT(expr) aggregate (supports Count("*") and WithDistinct()).
func Count(expr any, opts ...AggregateOption) *Aggregate {
	agg := newAggregate("COUNT", expr, NewIntegerField(""), true, opts...)
	if !agg.HasAggDefault {
		// Note: COUNT naturally returns 0 when 0 rows match unless grouped empty, matching SQL.
		_ = strings.ToLower
	}
	return agg
}

// Sum returns a SUM(expr) aggregate.
func Sum(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("SUM", expr, nil, true, opts...)
}

// Avg returns an AVG(expr) aggregate.
func Avg(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("AVG", expr, NewFloatField(""), true, opts...)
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
