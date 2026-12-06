package orm

import (
	"fmt"
	"strings"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
)

// WindowFrameExclusion specifies frame exclusion clauses in SQL window frames.
type WindowFrameExclusion string

const (
	WindowExcludeCurrentRow WindowFrameExclusion = "CURRENT ROW"
	WindowExcludeGroup      WindowFrameExclusion = "GROUP"
	WindowExcludeTies       WindowFrameExclusion = "TIES"
	WindowExcludeNoOthers   WindowFrameExclusion = "NO OTHERS"
)

// WindowFrame models a SQL window frame clause (ROWS BETWEEN ... AND ... / RANGE BETWEEN ... AND ...).
type WindowFrame struct {
	BaseExpression
	FrameType string // "ROWS" or "RANGE"
	Start     *int
	End       *int
	Exclusion WindowFrameExclusion
	Err       error
}

func parseFrameBound(v any, name string) (*int, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case int:
		cp := x
		return &cp, nil
	case *int:
		if x == nil {
			return nil, nil
		}
		cp := *x
		return &cp, nil
	case int64:
		cp := int(x)
		return &cp, nil
	case *Value:
		if x == nil || x.Val == nil {
			return nil, nil
		}
		return parseFrameBound(x.Val, name)
	default:
		return nil, dberr.NewFieldError(fmt.Sprintf("%s argument must be an integer, zero, or nil, but got %T.", name, v), nil)
	}
}

func isValidFrameExclusion(ex WindowFrameExclusion) bool {
	switch ex {
	case "", WindowExcludeCurrentRow, WindowExcludeGroup, WindowExcludeTies, WindowExcludeNoOthers:
		return true
	default:
		return false
	}
}

func newWindowFrame(frameType string, start, end any, exclusion ...WindowFrameExclusion) *WindowFrame {
	wf := &WindowFrame{
		FrameType: frameType,
	}
	s, err := parseFrameBound(start, "start")
	if err != nil {
		wf.Err = err
		return wf
	}
	e, err := parseFrameBound(end, "end")
	if err != nil {
		wf.Err = err
		return wf
	}
	wf.Start = s
	wf.End = e
	if len(exclusion) > 0 && exclusion[0] != "" {
		if !isValidFrameExclusion(exclusion[0]) {
			wf.Err = dberr.NewFieldError(fmt.Sprintf("invalid WindowFrameExclusion: %q", exclusion[0]), nil)
			return wf
		}
		wf.Exclusion = exclusion[0]
	}
	if frameType == "ROWS" {
		if wf.Start != nil && wf.End != nil && *wf.Start > *wf.End {
			wf.Err = dberr.NewFieldError("start cannot be greater than end.", nil)
		}
	} else if frameType == "RANGE" {
		if wf.Start != nil && *wf.Start > 0 {
			wf.Err = dberr.NewFieldError(fmt.Sprintf("start argument must be a negative integer, zero, or nil, but got %d.", *wf.Start), nil)
		} else if wf.End != nil && *wf.End < 0 {
			wf.Err = dberr.NewFieldError(fmt.Sprintf("end argument must be a positive integer, zero, or nil, but got %d.", *wf.End), nil)
		}
	}
	return wf
}

// RowRange constructs a ROWS BETWEEN start AND end window frame.
// Passing nil for start means UNBOUNDED PRECEDING; nil for end means UNBOUNDED FOLLOWING;
// 0 means CURRENT ROW; negative means N PRECEDING; positive means N FOLLOWING.
func RowRange(start, end any, exclusion ...WindowFrameExclusion) *WindowFrame {
	return newWindowFrame("ROWS", start, end, exclusion...)
}

// ValueRange constructs a RANGE BETWEEN start AND end window frame.
func ValueRange(start, end any, exclusion ...WindowFrameExclusion) *WindowFrame {
	return newWindowFrame("RANGE", start, end, exclusion...)
}

func formatFrameBound(val *int, isEnd bool) string {
	if val == nil {
		if isEnd {
			return "UNBOUNDED FOLLOWING"
		}
		return "UNBOUNDED PRECEDING"
	}
	if *val == 0 {
		return "CURRENT ROW"
	}
	if *val < 0 {
		return fmt.Sprintf("%d PRECEDING", -*val)
	}
	return fmt.Sprintf("%d FOLLOWING", *val)
}

func (f *WindowFrame) ResolveExpression(*Query, bool, map[string]struct{}, bool, bool) (Expression, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return f.Clone(), nil
}

func (f *WindowFrame) AsSQL(_ *SQLCompiler, b backend.Backend) (string, []any, error) {
	if f.Err != nil {
		return "", nil, f.Err
	}
	if f.FrameType == "RANGE" && b != nil && b.Features().OnlySupportsUnboundedWithPrecedingAndFollowing() {
		if (f.Start != nil && *f.Start < 0) || (f.End != nil && *f.End > 0) {
			return "", nil, dberr.NewNotSupportedError(
				fmt.Sprintf("%s only supports UNBOUNDED together with PRECEDING and FOLLOWING.", b.DisplayName()),
				nil,
			)
		}
	}
	if f.Exclusion != "" && b != nil && !b.Features().SupportsFrameExclusion() {
		return "", nil, dberr.NewNotSupportedError("This backend does not support window frame exclusions.", nil)
	}
	return f.String(), nil, nil
}

func (f *WindowFrame) RelabeledClone(map[string]string) Expression { return f.Clone() }

func (f *WindowFrame) Clone() Expression {
	if f == nil {
		return nil
	}
	cp := *f
	if f.Start != nil {
		s := *f.Start
		cp.Start = &s
	}
	if f.End != nil {
		e := *f.End
		cp.End = &e
	}
	return &cp
}

func (f *WindowFrame) String() string {
	startSQL := formatFrameBound(f.Start, false)
	endSQL := formatFrameBound(f.End, true)
	excl := ""
	if f.Exclusion != "" {
		excl = fmt.Sprintf(" EXCLUDE %s", f.Exclusion)
	}
	return fmt.Sprintf("%s BETWEEN %s AND %s%s", f.FrameType, startSQL, endSQL, excl)
}

// --- Window ---

// WindowOption configures a Window expression.
type WindowOption func(*Window)

// WithPartitionBy sets the PARTITION BY expressions on a Window.
func WithPartitionBy(exprs ...any) WindowOption {
	return func(w *Window) {
		for _, e := range exprs {
			if e == nil {
				continue
			}
			w.PartitionBy = append(w.PartitionBy, argToExpr(e))
		}
	}
}

// WithWindowOrderBy sets the ORDER BY expressions on a Window.
func WithWindowOrderBy(exprs ...any) WindowOption {
	return func(w *Window) {
		for _, e := range exprs {
			if e == nil {
				continue
			}
			switch v := e.(type) {
			case *OrderBy:
				w.OrderBy = append(w.OrderBy, v)
			case string:
				if v == "" {
					continue
				}
				if strings.HasPrefix(v, "-") {
					w.OrderBy = append(w.OrderBy, NewOrderBy(F(v[1:]), true))
				} else if strings.HasPrefix(v, "+") {
					w.OrderBy = append(w.OrderBy, NewOrderBy(F(v[1:]), false))
				} else {
					w.OrderBy = append(w.OrderBy, NewOrderBy(F(v), false))
				}
			case Expression:
				w.OrderBy = append(w.OrderBy, NewOrderBy(v, false))
			default:
				w.err = dberr.NewFieldError("Window order_by must be a field name string or Expression", nil)
			}
		}
	}
}

// WithFrame attaches a WindowFrame (RowRange / ValueRange) to a Window.
func WithFrame(frame *WindowFrame) WindowOption {
	return func(w *Window) {
		w.Frame = frame
	}
}

// WithWindowOutputField overrides the OutputField on a Window.
func WithWindowOutputField(f Field) WindowOption {
	return func(w *Window) {
		w.OutputField = f
	}
}

// Window represents a SQL window expression: <expr> OVER (<partition> <order> <frame>).
type Window struct {
	BaseExpression
	Expr        Expression
	PartitionBy []Expression
	OrderBy     []*OrderBy
	Frame       *WindowFrame
	err         error
}

func isWindowCompatible(expr Expression) bool {
	if expr == nil {
		return false
	}
	switch v := expr.(type) {
	case *Aggregate:
		return true
	case *Func:
		return v.WindowCompatible
	case *RawSQL:
		return true
	default:
		return false
	}
}

// NewWindow constructs a Window expression wrapping expr with OVER (...) options.
func NewWindow(expr Expression, opts ...WindowOption) *Window {
	w := &Window{
		Expr: expr,
	}
	if !isWindowCompatible(expr) {
		w.err = dberr.NewFieldError(fmt.Sprintf("Expression %T isn't compatible with OVER clauses.", expr), nil)
	}
	for _, opt := range opts {
		if opt != nil {
			opt(w)
		}
	}
	return w
}

// ContainsAggregate returns false because Window expressions do not trigger GROUP BY.
func (w *Window) ContainsAggregate() bool  { return false }
func (w *Window) ContainsOverClause() bool { return true }
func (w *Window) IsSummary() bool          { return false }

func (w *Window) ContainsColumnReferences() bool {
	if w.Expr != nil && w.Expr.ContainsColumnReferences() {
		return true
	}
	if anySourceContainsCols(w.PartitionBy) {
		return true
	}
	for _, ob := range w.OrderBy {
		if ob != nil && ob.ContainsColumnReferences() {
			return true
		}
	}
	return false
}

func (w *Window) GetSourceExpressions() []Expression {
	out := make([]Expression, 0, 1+len(w.PartitionBy)+len(w.OrderBy)+1)
	out = append(out, w.Expr)
	out = append(out, w.PartitionBy...)
	for _, ob := range w.OrderBy {
		out = append(out, ob)
	}
	if w.Frame != nil {
		out = append(out, w.Frame)
	}
	return out
}

func (w *Window) SetSourceExpressions(exprs []Expression) {
	idx := 0
	if idx < len(exprs) {
		w.Expr = exprs[idx]
		idx++
	}
	for i := range w.PartitionBy {
		if idx < len(exprs) {
			w.PartitionBy[i] = exprs[idx]
			idx++
		}
	}
	for i := range w.OrderBy {
		if idx < len(exprs) {
			if ob, ok := exprs[idx].(*OrderBy); ok {
				w.OrderBy[i] = ob
			}
			idx++
		}
	}
	if w.Frame != nil && idx < len(exprs) {
		if wf, ok := exprs[idx].(*WindowFrame); ok {
			w.Frame = wf
		}
	}
}

func (w *Window) GetOutputField() (Field, error) {
	if w.OutputField != nil {
		return w.OutputField, nil
	}
	if w.Expr != nil {
		return w.Expr.GetOutputField()
	}
	return nil, nil
}

func (w *Window) GetGroupByCols() []*Col {
	var cols []*Col
	for _, p := range w.PartitionBy {
		if p != nil {
			cols = append(cols, p.GetGroupByCols()...)
		}
	}
	for _, ob := range w.OrderBy {
		if ob != nil {
			cols = append(cols, ob.GetGroupByCols()...)
		}
	}
	return cols
}

func (w *Window) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if w.err != nil {
		return nil, w.err
	}
	cp := *w
	if w.Expr != nil {
		res, err := w.Expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Expr = res
	}
	if len(w.PartitionBy) > 0 {
		cp.PartitionBy = make([]Expression, len(w.PartitionBy))
		for i, p := range w.PartitionBy {
			res, err := p.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
			if err != nil {
				return nil, err
			}
			cp.PartitionBy[i] = res
		}
	}
	if len(w.OrderBy) > 0 {
		cp.OrderBy = make([]*OrderBy, len(w.OrderBy))
		for i, ob := range w.OrderBy {
			res, err := ob.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
			if err != nil {
				return nil, err
			}
			cp.OrderBy[i] = res.(*OrderBy)
		}
	}
	if w.Frame != nil {
		res, err := w.Frame.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Frame = res.(*WindowFrame)
	}
	return &cp, nil
}

func (w *Window) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if w.err != nil {
		return "", nil, w.err
	}
	if b != nil && !b.Features().SupportsOverClause() {
		return "", nil, dberr.NewNotSupportedError("This backend does not support window expressions.", nil)
	}
	if w.Expr == nil {
		return "", nil, dberr.NewFieldError("Window requires a source expression", nil)
	}

	// On SQLite, CAST(... AS NUMERIC) for DecimalField must wrap outside the OVER clause.
	wrapSQLiteNumeric := false
	compileExpr := w.Expr
	if b != nil && b.Vendor() == "sqlite" {
		if outF, err := w.GetOutputField(); err == nil && outF != nil && outF.InternalType() == "DecimalField" {
			if agg, ok := w.Expr.(*Aggregate); ok {
				aggCopy := agg.Clone().(*Aggregate)
				aggCopy.OutputField = NewFloatField("")
				compileExpr = aggCopy
				wrapSQLiteNumeric = true
			}
		}
	}

	exprSQL, params, err := compiler.Compile(compileExpr)
	if err != nil {
		return "", nil, err
	}

	var windowParts []string
	if len(w.PartitionBy) > 0 {
		partSQLs := make([]string, 0, len(w.PartitionBy))
		for _, p := range w.PartitionBy {
			s, pParams, err := compiler.Compile(p)
			if err != nil {
				return "", nil, err
			}
			partSQLs = append(partSQLs, s)
			params = append(params, pParams...)
		}
		windowParts = append(windowParts, "PARTITION BY "+strings.Join(partSQLs, ", "))
	}

	if len(w.OrderBy) > 0 {
		obSQLs := make([]string, 0, len(w.OrderBy))
		for _, ob := range w.OrderBy {
			s, obParams, err := compiler.Compile(ob)
			if err != nil {
				return "", nil, err
			}
			obSQLs = append(obSQLs, s)
			params = append(params, obParams...)
		}
		windowParts = append(windowParts, "ORDER BY "+strings.Join(obSQLs, ", "))
	}

	if w.Frame != nil {
		fSQL, fParams, err := compiler.Compile(w.Frame)
		if err != nil {
			return "", nil, err
		}
		windowParts = append(windowParts, fSQL)
		params = append(params, fParams...)
	}

	sqlStr := fmt.Sprintf("%s OVER (%s)", exprSQL, strings.Join(windowParts, " "))
	if wrapSQLiteNumeric {
		sqlStr = fmt.Sprintf("CAST(%s AS NUMERIC)", sqlStr)
	}
	return sqlStr, params, nil
}

func (w *Window) RelabeledClone(changeMap map[string]string) Expression {
	cp := *w
	if w.Expr != nil {
		cp.Expr = w.Expr.RelabeledClone(changeMap)
	}
	if len(w.PartitionBy) > 0 {
		cp.PartitionBy = make([]Expression, len(w.PartitionBy))
		for i, p := range w.PartitionBy {
			cp.PartitionBy[i] = p.RelabeledClone(changeMap)
		}
	}
	if len(w.OrderBy) > 0 {
		cp.OrderBy = make([]*OrderBy, len(w.OrderBy))
		for i, ob := range w.OrderBy {
			cp.OrderBy[i] = ob.RelabeledClone(changeMap).(*OrderBy)
		}
	}
	if w.Frame != nil {
		cp.Frame = w.Frame.RelabeledClone(changeMap).(*WindowFrame)
	}
	return &cp
}

func (w *Window) Clone() Expression {
	cp := *w
	if w.Expr != nil {
		cp.Expr = w.Expr.Clone()
	}
	if len(w.PartitionBy) > 0 {
		cp.PartitionBy = make([]Expression, len(w.PartitionBy))
		for i, p := range w.PartitionBy {
			cp.PartitionBy[i] = p.Clone()
		}
	}
	if len(w.OrderBy) > 0 {
		cp.OrderBy = make([]*OrderBy, len(w.OrderBy))
		for i, ob := range w.OrderBy {
			cp.OrderBy[i] = ob.Clone().(*OrderBy)
		}
	}
	if w.Frame != nil {
		cp.Frame = w.Frame.Clone().(*WindowFrame)
	}
	return &cp
}

func (w *Window) Asc(opts ...OrderOption) *OrderBy  { return NewOrderBy(w, false, opts...) }
func (w *Window) Desc(opts ...OrderOption) *OrderBy { return NewOrderBy(w, true, opts...) }
func (w *Window) Add(rhs any) *CombinedExpression   { return NewCombinedExpression(w, "+", asExpression(rhs)) }
func (w *Window) Sub(rhs any) *CombinedExpression   { return NewCombinedExpression(w, "-", asExpression(rhs)) }
func (w *Window) Mul(rhs any) *CombinedExpression   { return NewCombinedExpression(w, "*", asExpression(rhs)) }
func (w *Window) Div(rhs any) *CombinedExpression   { return NewCombinedExpression(w, "/", asExpression(rhs)) }
func (w *Window) Mod(rhs any) *CombinedExpression   { return NewCombinedExpression(w, "%%", asExpression(rhs)) }

// --- Analytic / Ranking Window Functions ---

func newWindowFunc(function string, outputField Field, args ...Expression) *Func {
	return &Func{
		BaseExpression:   BaseExpression{OutputField: outputField},
		Function:         function,
		Template:         "%(function)s(%(expressions)s)",
		ArgJoiner:        ", ",
		Expressions:      args,
		WindowCompatible: true,
	}
}

// CumeDist returns the SQL CUME_DIST() window function.
func CumeDist() *Func {
	return newWindowFunc("CUME_DIST", NewFloatField(""))
}

// DenseRank returns the SQL DENSE_RANK() window function.
func DenseRank() *Func {
	return newWindowFunc("DENSE_RANK", NewIntegerField(""))
}

// FirstValue returns the SQL FIRST_VALUE(expr) window function.
func FirstValue(expr any) *Func {
	if expr == nil {
		f := newWindowFunc("FIRST_VALUE", nil)
		f.Err = dberr.NewFieldError("FirstValue requires a non-nil source expression.", nil)
		return f
	}
	return newWindowFunc("FIRST_VALUE", nil, argToExpr(expr))
}

// LastValue returns the SQL LAST_VALUE(expr) window function.
func LastValue(expr any) *Func {
	if expr == nil {
		f := newWindowFunc("LAST_VALUE", nil)
		f.Err = dberr.NewFieldError("LastValue requires a non-nil source expression.", nil)
		return f
	}
	return newWindowFunc("LAST_VALUE", nil, argToExpr(expr))
}

func newLagLead(function, name string, expr any, args ...any) *Func {
	if expr == nil {
		f := newWindowFunc(function, nil)
		f.Err = dberr.NewFieldError(fmt.Sprintf("%s requires a non-null source expression.", name), nil)
		return f
	}
	offset := 1
	if len(args) > 0 && args[0] != nil {
		switch v := args[0].(type) {
		case int:
			offset = v
		case int64:
			offset = int(v)
		default:
			f := newWindowFunc(function, nil)
			f.Err = dberr.NewFieldError(fmt.Sprintf("%s requires a positive integer for the offset.", name), nil)
			return f
		}
	}
	if offset <= 0 {
		f := newWindowFunc(function, nil)
		f.Err = dberr.NewFieldError(fmt.Sprintf("%s requires a positive integer for the offset.", name), nil)
		return f
	}
	exprs := []Expression{argToExpr(expr), NewValue(offset)}
	if len(args) > 1 && args[1] != nil {
		exprs = append(exprs, asExpression(args[1]))
	}
	return newWindowFunc(function, nil, exprs...)
}

// Lag returns the SQL LAG(expr, offset[, default]) window function.
// Optional args: args[0] = offset (default 1), args[1] = default value.
func Lag(expr any, args ...any) *Func {
	return newLagLead("LAG", "Lag", expr, args...)
}

// Lead returns the SQL LEAD(expr, offset[, default]) window function.
// Optional args: args[0] = offset (default 1), args[1] = default value.
func Lead(expr any, args ...any) *Func {
	return newLagLead("LEAD", "Lead", expr, args...)
}

// NthValue returns the SQL NTH_VALUE(expr, nth) window function (default nth = 1).
func NthValue(expr any, nth ...int) *Func {
	if expr == nil {
		f := newWindowFunc("NTH_VALUE", nil)
		f.Err = dberr.NewFieldError("NthValue requires a non-null source expression.", nil)
		return f
	}
	n := 1
	if len(nth) > 0 {
		n = nth[0]
	}
	if n <= 0 {
		f := newWindowFunc("NTH_VALUE", nil)
		f.Err = dberr.NewFieldError("NthValue requires a positive integer as for nth.", nil)
		return f
	}
	return newWindowFunc("NTH_VALUE", nil, argToExpr(expr), NewValue(n))
}

// Ntile returns the SQL NTILE(num_buckets) window function (default num_buckets = 1).
func Ntile(numBuckets ...int) *Func {
	n := 1
	if len(numBuckets) > 0 {
		n = numBuckets[0]
	}
	if n <= 0 {
		f := newWindowFunc("NTILE", NewIntegerField(""))
		f.Err = dberr.NewFieldError("num_buckets must be greater than 0.", nil)
		return f
	}
	return newWindowFunc("NTILE", NewIntegerField(""), NewValue(n))
}

// PercentRank returns the SQL PERCENT_RANK() window function.
func PercentRank() *Func {
	return newWindowFunc("PERCENT_RANK", NewFloatField(""))
}

// Rank returns the SQL RANK() window function.
func Rank() *Func {
	return newWindowFunc("RANK", NewIntegerField(""))
}

// RowNumber returns the SQL ROW_NUMBER() window function.
func RowNumber() *Func {
	return newWindowFunc("ROW_NUMBER", NewIntegerField(""))
}
