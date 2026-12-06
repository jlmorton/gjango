package orm

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// WhereNode represents a boolean tree of SQL WHERE / HAVING / QUALIFY conditions.
type WhereNode struct {
	BaseExpression
	Connector types.Connector
	Negated   bool
	Children  []Expression
	Resolved  bool
}

// NewWhereNode constructs an empty AND WhereNode.
func NewWhereNode(children ...Expression) *WhereNode {
	return &WhereNode{
		BaseExpression: BaseExpression{OutputField: NewBooleanField("")},
		Connector:      types.AND,
		Children:       children,
	}
}

func NewWhereNodeWith(children []Expression, conn types.Connector, negated bool) *WhereNode {
	if conn == "" {
		conn = types.AND
	}
	return &WhereNode{
		BaseExpression: BaseExpression{OutputField: NewBooleanField("")},
		Connector:      conn,
		Negated:        negated,
		Children:       children,
	}
}

func (w *WhereNode) Conditional() bool                { return true }
func (w *WhereNode) GetSourceExpressions() []Expression { return w.Children }
func (w *WhereNode) SetSourceExpressions(exprs []Expression) {
	w.Children = exprs
}
func (w *WhereNode) ContainsAggregate() bool        { return anySourceContainsAggregate(w.Children) }
func (w *WhereNode) ContainsOverClause() bool       { return anySourceContainsOver(w.Children) }
func (w *WhereNode) ContainsColumnReferences() bool { return anySourceContainsCols(w.Children) }
func (w *WhereNode) IsSummary() bool                { return anySourceIsSummary(w.Children) }
func (w *WhereNode) GetGroupByCols() []*Col         { return collectGroupByCols(w.Children) }

// Add appends child to w using connector conn (wrapping if conn differs).
func (w *WhereNode) Add(child Expression, conn types.Connector) {
	if child == nil {
		return
	}
	if conn == "" {
		conn = types.AND
	}
	if sub, ok := child.(*WhereNode); ok && !sub.Negated && (sub.Connector == conn || len(sub.Children) == 1) && len(sub.Children) > 0 && (w.Connector == conn || len(w.Children) == 0) {
		w.Connector = conn
		w.Children = append(w.Children, sub.Children...)
		return
	}
	if len(w.Children) == 0 && !w.Negated && w.Connector == conn {
		w.Children = append(w.Children, child)
		return
	}
	if w.Connector == conn {
		w.Children = append(w.Children, child)
		return
	}
	// Connector differs: wrap existing children in a sub-node.
	prev := NewWhereNodeWith(w.Children, w.Connector, w.Negated)
	w.Connector = conn
	w.Negated = false
	w.Children = []Expression{prev, child}
}

// SplitHavingQualify splits w into WHERE, HAVING, and QUALIFY subtrees matching Django 5.2.
func (w *WhereNode) SplitHavingQualify(negated bool, mustGroupBy bool) (whereNode, havingNode, qualifyNode *WhereNode, err error) {
	if w == nil || len(w.Children) == 0 {
		return w, nil, nil, nil
	}
	if !w.ContainsAggregate() && !w.ContainsOverClause() {
		return w, nil, nil, nil
	}
	inNegated := negated != w.Negated
	mustRemainConnected := (inNegated && w.Connector == types.AND) ||
		(!inNegated && w.Connector == types.OR) ||
		w.Connector == types.XOR

	if mustRemainConnected && w.ContainsAggregate() && !w.ContainsOverClause() {
		return nil, w, nil, nil
	}

	var whereParts, havingParts, qualifyParts []Expression
	for _, c := range w.Children {
		if sub, ok := c.(*WhereNode); ok {
			wp, hp, qp, err := sub.SplitHavingQualify(inNegated, mustGroupBy)
			if err != nil {
				return nil, nil, nil, err
			}
			if wp != nil && len(wp.Children) > 0 {
				whereParts = append(whereParts, wp)
			}
			if hp != nil && len(hp.Children) > 0 {
				havingParts = append(havingParts, hp)
			}
			if qp != nil && len(qp.Children) > 0 {
				qualifyParts = append(qualifyParts, qp)
			}
		} else if c.ContainsOverClause() {
			qualifyParts = append(qualifyParts, c)
		} else if c.ContainsAggregate() {
			havingParts = append(havingParts, c)
		} else {
			whereParts = append(whereParts, c)
		}
	}

	if mustRemainConnected && len(qualifyParts) > 0 {
		if len(whereParts) == 0 || !mustGroupBy {
			return nil, nil, w, nil
		}
		return nil, nil, nil, dberr.NewNotSupportedError("Heterogeneous disjunctive predicates against window functions are not supported when performing conditional aggregation.", nil)
	}

	if len(whereParts) > 0 {
		whereNode = NewWhereNodeWith(whereParts, w.Connector, w.Negated)
	}
	if len(havingParts) > 0 {
		havingNode = NewWhereNodeWith(havingParts, w.Connector, w.Negated)
	}
	if len(qualifyParts) > 0 {
		qualifyNode = NewWhereNodeWith(qualifyParts, w.Connector, w.Negated)
	}
	return whereNode, havingNode, qualifyNode, nil
}

// AsSQL compiles the WhereNode to SQL, returning dberr.ErrEmptyResultSet or dberr.ErrFullResultSet when appropriate.
func (w *WhereNode) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if w == nil || len(w.Children) == 0 {
		if w != nil && w.Negated {
			return "", nil, dberr.ErrEmptyResultSet
		}
		return "", nil, dberr.ErrFullResultSet
	}

	if w.Connector == types.XOR && b != nil && !b.Features().SupportsLogicalXOR() {
		// Emulate XOR as: (a OR b OR ...) AND MOD(sum(CASE WHEN c THEN 1 ELSE 0 END), 2) = 1
		lhs := NewWhereNodeWith(w.Children, types.OR, false)
		lit1 := NewRawSQL("1", nil, NewIntegerField(""))
		lit0 := NewRawSQL("0", nil, NewIntegerField(""))
		var sumExpr Expression
		for _, c := range w.Children {
			caseExpr := NewCase([]*When{{CondExpr: c, Then: lit1}}, lit0, NewIntegerField(""))
			if sumExpr == nil {
				sumExpr = caseExpr
			} else {
				sumExpr = NewCombinedExpression(sumExpr, "+", caseExpr, NewIntegerField(""))
			}
		}
		if len(w.Children) > 2 {
			sumExpr = Mod(sumExpr, NewRawSQL("2", nil, NewIntegerField("")))
		}
		rhs := newBuiltinLookup("exact", sumExpr, NewRawSQL("1", nil, NewIntegerField("")))
		emulated := NewWhereNodeWith([]Expression{lhs, rhs}, types.AND, w.Negated)
		return emulated.AsSQL(compiler, b)
	}

	savedParamCount := 0
	if compiler != nil {
		savedParamCount = compiler.ParamCount
	}
	var result []string
	var resultParams []any
	var fullNeeded, emptyNeeded int
	if w.Connector == types.AND {
		fullNeeded, emptyNeeded = len(w.Children), 1
	} else {
		fullNeeded, emptyNeeded = 1, len(w.Children)
	}

	for _, child := range w.Children {
		childParamCount := 0
		if compiler != nil {
			childParamCount = compiler.ParamCount
		}
		sqlStr, params, err := compiler.Compile(child)
		switch err {
		case nil:
			if sqlStr != "" {
				result = append(result, sqlStr)
				resultParams = append(resultParams, params...)
			} else {
				if compiler != nil {
					compiler.ParamCount = childParamCount
				}
				fullNeeded--
			}
		case dberr.ErrEmptyResultSet:
			if compiler != nil {
				compiler.ParamCount = childParamCount
			}
			emptyNeeded--
		case dberr.ErrFullResultSet:
			if compiler != nil {
				compiler.ParamCount = childParamCount
			}
			fullNeeded--
		default:
			if compiler != nil {
				compiler.ParamCount = childParamCount
			}
			return "", nil, err
		}

		if emptyNeeded == 0 {
			if compiler != nil {
				compiler.ParamCount = savedParamCount
			}
			if w.Negated {
				return "", nil, dberr.ErrFullResultSet
			}
			return "", nil, dberr.ErrEmptyResultSet
		}
		if fullNeeded == 0 {
			if compiler != nil {
				compiler.ParamCount = savedParamCount
			}
			if w.Negated {
				return "", nil, dberr.ErrEmptyResultSet
			}
			return "", nil, dberr.ErrFullResultSet
		}
	}

	conn := " " + w.Connector.String() + " "
	sqlString := strings.Join(result, conn)
	if sqlString == "" {
		if compiler != nil {
			compiler.ParamCount = savedParamCount
		}
		return "", nil, dberr.ErrFullResultSet
	}
	if w.Negated {
		sqlString = fmt.Sprintf("NOT (%s)", sqlString)
	} else if len(result) > 1 || w.Resolved {
		sqlString = fmt.Sprintf("(%s)", sqlString)
	}
	return sqlString, resultParams, nil
}

func (w *WhereNode) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := NewWhereNodeWith(make([]Expression, len(w.Children)), w.Connector, w.Negated)
	for i, c := range w.Children {
		res, err := c.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Children[i] = res
	}
	cp.Resolved = true
	return cp, nil
}

func (w *WhereNode) RelabeledClone(changeMap map[string]string) Expression {
	if w == nil {
		return nil
	}
	cp := NewWhereNodeWith(make([]Expression, len(w.Children)), w.Connector, w.Negated)
	cp.Resolved = w.Resolved
	for i, c := range w.Children {
		if c != nil {
			cp.Children[i] = c.RelabeledClone(changeMap)
		}
	}
	return cp
}

func (w *WhereNode) Clone() Expression {
	if w == nil {
		return nil
	}
	cp := NewWhereNodeWith(make([]Expression, len(w.Children)), w.Connector, w.Negated)
	cp.Resolved = w.Resolved
	for i, c := range w.Children {
		if c != nil {
			cp.Children[i] = c.Clone()
		}
	}
	return cp
}

func (w *WhereNode) SelectFormat(compiler *SQLCompiler, sql string, params []any) (string, []any) {
	if compiler != nil && compiler.Backend != nil && !compiler.Backend.Features().SupportsBooleanExprInSelectClause() {
		return fmt.Sprintf("CASE WHEN %s THEN 1 ELSE 0 END", sql), params
	}
	return sql, params
}

// And returns a new WhereNode combining w and other with AND.
func (w *WhereNode) And(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{w, other}, types.AND, false)
}

// Or returns a new WhereNode combining w and other with OR.
func (w *WhereNode) Or(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{w, other}, types.OR, false)
}

// Xor returns a new WhereNode combining w and other with XOR.
func (w *WhereNode) Xor(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{w, other}, types.XOR, false)
}

// Not returns a negated clone of w.
func (w *WhereNode) Not() *WhereNode {
	cp := w.Clone().(*WhereNode)
	cp.Negated = !cp.Negated
	return cp
}

// NothingNode matches zero rows (triggers EmptyResultSet).
type NothingNode struct {
	BaseExpression
}

func (n *NothingNode) ResolveExpression(*Query, bool, map[string]struct{}, bool, bool) (Expression, error) {
	return n, nil
}
func (n *NothingNode) AsSQL(c *SQLCompiler, _ backend.Backend) (string, []any, error) {
	if c != nil && c.IgnoreEmptyElision {
		return "0 = 1", nil, nil
	}
	return "", nil, dberr.ErrEmptyResultSet
}
func (n *NothingNode) RelabeledClone(map[string]string) Expression { return n }
func (n *NothingNode) Clone() Expression                          { return &NothingNode{} }

// ExtraWhere embeds raw SQL filter clauses.
type ExtraWhere struct {
	BaseExpression
	SQLs   []string
	Params []any
}

func (e *ExtraWhere) Conditional() bool { return true }
func (e *ExtraWhere) ResolveExpression(*Query, bool, map[string]struct{}, bool, bool) (Expression, error) {
	return e.Clone(), nil
}
func (e *ExtraWhere) AsSQL(compiler *SQLCompiler, _ backend.Backend) (string, []any, error) {
	if len(e.SQLs) == 0 {
		return "", nil, dberr.ErrFullResultSet
	}
	wrapped := make([]string, len(e.SQLs))
	for i, s := range e.SQLs {
		wrapped[i] = fmt.Sprintf("(%s)", s)
	}
	joined := strings.Join(wrapped, " AND ")
	if compiler != nil && len(e.Params) > 0 {
		joined = compiler.RewriteOperationPlaceholders(joined, len(e.Params))
	}
	return joined, append([]any(nil), e.Params...), nil
}
func (e *ExtraWhere) RelabeledClone(map[string]string) Expression { return e.Clone() }
func (e *ExtraWhere) Clone() Expression {
	return &ExtraWhere{
		SQLs:   append([]string(nil), e.SQLs...),
		Params: append([]any(nil), e.Params...),
	}
}
