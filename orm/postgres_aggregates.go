package orm

import (
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

type qNodeExpr struct {
	BaseExpression
	q *QNode
}

func (e *qNodeExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	return e.q.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
}
func (e *qNodeExpr) AsSQL(*SQLCompiler, backend.Backend) (string, []any, error) {
	return "", nil, dberr.NewFieldError("unresolved QNode expression", nil)
}
func (e *qNodeExpr) RelabeledClone(map[string]string) Expression { return e.Clone() }
func (e *qNodeExpr) Clone() Expression {
	return &qNodeExpr{BaseExpression: e.BaseExpression, q: e.q.Clone()}
}

func isTwoArgAggregate(fn string) bool {
	switch fn {
	case "CORR", "COVAR_POP", "COVAR_SAMP",
		"REGR_AVGX", "REGR_AVGY", "REGR_COUNT",
		"REGR_INTERCEPT", "REGR_R2", "REGR_SLOPE",
		"REGR_SXX", "REGR_SXY", "REGR_SYY":
		return true
	}
	return false
}

// --- General PostgreSQL Aggregates ---

// ArrayAgg returns an ARRAY_AGG(expr [ORDER BY ...]) aggregate with ArrayField output.
func ArrayAgg(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("ARRAY_AGG", expr, nil, true, opts...)
}

// BitAnd returns a BIT_AND(expr) aggregate.
func BitAnd(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("BIT_AND", expr, nil, false, opts...)
}

// BitOr returns a BIT_OR(expr) aggregate.
func BitOr(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("BIT_OR", expr, nil, false, opts...)
}

// BitXor returns a BIT_XOR(expr) aggregate.
func BitXor(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("BIT_XOR", expr, nil, false, opts...)
}

// BoolAnd returns a BOOL_AND(expr) aggregate (accepts field names, expressions, or *QNode).
func BoolAnd(expr any, opts ...AggregateOption) *Aggregate {
	if qn, ok := expr.(*QNode); ok {
		expr = &qNodeExpr{BaseExpression: BaseExpression{OutputField: NewBooleanField("")}, q: qn}
	}
	return newAggregate("BOOL_AND", expr, NewBooleanField(""), false, opts...)
}

// BoolOr returns a BOOL_OR(expr) aggregate (accepts field names, expressions, or *QNode).
func BoolOr(expr any, opts ...AggregateOption) *Aggregate {
	if qn, ok := expr.(*QNode); ok {
		expr = &qNodeExpr{BaseExpression: BaseExpression{OutputField: NewBooleanField("")}, q: qn}
	}
	return newAggregate("BOOL_OR", expr, NewBooleanField(""), false, opts...)
}

// JSONBAgg returns a JSONB_AGG(expr [ORDER BY ...]) aggregate with JSONField output.
func JSONBAgg(expr any, opts ...AggregateOption) *Aggregate {
	return newAggregate("JSONB_AGG", expr, NewJSONField(""), true, opts...)
}

// --- Statistics Aggregates ---

// StatAggregate constructs a 2-argument PostgreSQL statistics aggregate (y, x).
func StatAggregate(function string, y, x any, opts ...AggregateOption) *Aggregate {
	var err error
	if y == nil || x == nil || y == "" || x == "" {
		err = dberr.NewFieldError("Both y and x must be provided.", nil)
	}
	var yExpr, xExpr Expression
	if y != nil {
		yExpr = argToExpr(y)
	}
	if x != nil {
		xExpr = argToExpr(x)
	}
	agg := &Aggregate{
		Func: Func{
			BaseExpression: BaseExpression{OutputField: NewFloatField("")},
			Function:       function,
			Expressions:    []Expression{yExpr, xExpr},
			Err:            err,
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(agg)
		}
	}
	return agg
}

func Corr(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("CORR", y, x, opts...)
}

func CovarPop(y, x any, opts ...AggregateOption) *Aggregate {
	agg := StatAggregate("COVAR_POP", y, x, opts...)
	if agg.Sample {
		agg.Function = "COVAR_SAMP"
	}
	return agg
}

func RegrAvgX(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_AVGX", y, x, opts...)
}

func RegrAvgY(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_AVGY", y, x, opts...)
}

func RegrCount(y, x any, opts ...AggregateOption) *Aggregate {
	agg := StatAggregate("REGR_COUNT", y, x, opts...)
	agg.OutputField = NewIntegerField("")
	if agg.HasAggDefault {
		agg.Err = dberr.NewFieldError("RegrCount does not allow default.", nil)
	}
	return agg
}

func RegrIntercept(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_INTERCEPT", y, x, opts...)
}

func RegrR2(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_R2", y, x, opts...)
}

func RegrSlope(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_SLOPE", y, x, opts...)
}

func RegrSXX(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_SXX", y, x, opts...)
}

func RegrSXY(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_SXY", y, x, opts...)
}

func RegrSYY(y, x any, opts ...AggregateOption) *Aggregate {
	return StatAggregate("REGR_SYY", y, x, opts...)
}

// --- PostgreSQL Functions ---

// RandomUUID returns PostgreSQL's GEN_RANDOM_UUID() expression.
func RandomUUID() *Func {
	return &Func{
		BaseExpression: BaseExpression{OutputField: NewUUIDField("")},
		Function:       "GEN_RANDOM_UUID",
		Template:       "GEN_RANDOM_UUID()",
	}
}

// TransactionNow returns PostgreSQL's CURRENT_TIMESTAMP expression.
func TransactionNow() *Func {
	return &Func{
		BaseExpression: BaseExpression{OutputField: NewDateTimeField("")},
		Function:       "CURRENT_TIMESTAMP",
		Template:       "CURRENT_TIMESTAMP",
	}
}
