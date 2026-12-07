package migrations

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

// IndexExpression wraps an expression for use inside ddl_references.Expressions,
// matching django.db.models.indexes.IndexExpression.
type IndexExpression struct {
	orm.BaseExpression
	Inner orm.Expression
}

// NewIndexExpression wraps expr as an IndexExpression.
func NewIndexExpression(expr orm.Expression) *IndexExpression {
	return &IndexExpression{Inner: expr}
}

func (ie *IndexExpression) GetSourceExpressions() []orm.Expression {
	if ie.Inner == nil {
		return nil
	}
	return []orm.Expression{ie.Inner}
}

func (ie *IndexExpression) SetSourceExpressions(exprs []orm.Expression) {
	if len(exprs) > 0 {
		ie.Inner = exprs[0]
	} else {
		ie.Inner = nil
	}
}

func (ie *IndexExpression) ResolveExpression(q *orm.Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (orm.Expression, error) {
	if ie.Inner == nil {
		return &IndexExpression{}, nil
	}
	resolved, err := ie.Inner.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &IndexExpression{BaseExpression: ie.BaseExpression, Inner: resolved}, nil
}

func (ie *IndexExpression) AsSQL(compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
	if ie.Inner == nil {
		return "", nil, nil
	}
	sqlStr, params, err := compiler.Compile(ie.Inner)
	if err != nil {
		return "", nil, err
	}
	// Wrap non-Col, non-OrderBy expressions in parentheses, matching Django IndexExpression.
	switch ie.Inner.(type) {
	case *orm.Col, *orm.OrderBy:
		return sqlStr, params, nil
	default:
		if strings.HasPrefix(sqlStr, "(") && strings.HasSuffix(sqlStr, ")") {
			return sqlStr, params, nil
		}
		return "(" + sqlStr + ")", params, nil
	}
}

func (ie *IndexExpression) RelabeledClone(changeMap map[string]string) orm.Expression {
	if ie.Inner == nil {
		return &IndexExpression{BaseExpression: ie.BaseExpression}
	}
	return &IndexExpression{
		BaseExpression: ie.BaseExpression,
		Inner:          ie.Inner.RelabeledClone(changeMap),
	}
}

func (ie *IndexExpression) Clone() orm.Expression {
	if ie.Inner == nil {
		return &IndexExpression{BaseExpression: ie.BaseExpression}
	}
	return &IndexExpression{
		BaseExpression: ie.BaseExpression,
		Inner:          ie.Inner.Clone(),
	}
}

// Expressions holds a reference to index expressions for deferred DDL statements,
// matching django.db.backends.ddl_references.Expressions.
type Expressions struct {
	*backend.TableColumns
	Compiler    *orm.SQLCompiler
	Backend     backend.Backend
	Expressions orm.Expression
	QuoteValue  func(any) (string, error)
}

// NewExpressions constructs an Expressions reference by collecting referenced columns from expressions.
func NewExpressions(
	table string,
	expressions orm.Expression,
	compiler *orm.SQLCompiler,
	b backend.Backend,
	quoteValue func(any) (string, error),
) *Expressions {
	cols := collectExpressionColumns(expressions)
	return &Expressions{
		TableColumns: backend.NewTableColumns(table, cols),
		Compiler:     compiler,
		Backend:      b,
		Expressions:  expressions,
		QuoteValue:   quoteValue,
	}
}

func collectExpressionColumns(expr orm.Expression) []string {
	var cols []string
	walkExpression(expr, func(e orm.Expression) {
		if c, ok := e.(*orm.Col); ok && c.Target != nil {
			cols = append(cols, c.Target.Column())
		}
	})
	return cols
}

func walkExpression(expr orm.Expression, visit func(orm.Expression)) {
	if expr == nil {
		return
	}
	visit(expr)
	if src, ok := expr.(interface{ GetSourceExpressions() []orm.Expression }); ok {
		for _, child := range src.GetSourceExpressions() {
			walkExpression(child, visit)
		}
	}
}

type renamedColField struct {
	orm.Field
	colName string
}

func (r *renamedColField) Column() string { return r.colName }

func (r *renamedColField) Clone() orm.Field {
	return &renamedColField{Field: r.Field.Clone(), colName: r.colName}
}

func renameColumnInExpression(expr orm.Expression, oldColumn, newColumn string) (orm.Expression, []string) {
	if expr == nil {
		return nil, nil
	}
	cloned := expr.Clone()
	var cols []string
	var rewrite func(e orm.Expression) orm.Expression
	rewrite = func(e orm.Expression) orm.Expression {
		if e == nil {
			return nil
		}
		if c, ok := e.(*orm.Col); ok && c.Target != nil {
			colName := c.Target.Column()
			if colName == oldColumn {
				cp := *c
				cp.Target = &renamedColField{Field: c.Target.Clone(), colName: newColumn}
				cols = append(cols, newColumn)
				return &cp
			}
			cols = append(cols, colName)
			return c
		}
		if src, ok := e.(interface {
			GetSourceExpressions() []orm.Expression
			SetSourceExpressions([]orm.Expression)
		}); ok {
			children := src.GetSourceExpressions()
			if len(children) > 0 {
				updated := make([]orm.Expression, len(children))
				for i, child := range children {
					updated[i] = rewrite(child)
				}
				src.SetSourceExpressions(updated)
			}
		}
		return e
	}
	res := rewrite(cloned)
	return res, cols
}

// RenameTableReferences renames references from oldTable to newTable.
func (e *Expressions) RenameTableReferences(oldTable, newTable string) {
	if e.TableName != oldTable {
		return
	}
	if e.Expressions != nil {
		e.Expressions = e.Expressions.RelabeledClone(map[string]string{oldTable: newTable})
	}
	e.TableColumns.RenameTableReferences(oldTable, newTable)
}

// RenameColumnReferences renames references to oldColumn on table to newColumn.
func (e *Expressions) RenameColumnReferences(table, oldColumn, newColumn string) {
	if e.TableName != table {
		return
	}
	exprs, cols := renameColumnInExpression(e.Expressions, oldColumn, newColumn)
	e.Expressions = exprs
	e.Cols = cols
}

// String compiles the expressions and quotes any bound parameter values.
func (e *Expressions) String() string {
	if e.Expressions == nil || e.Compiler == nil {
		return ""
	}
	sqlStr, params, err := e.Compiler.Compile(e.Expressions)
	if err != nil {
		return fmt.Sprintf("/* compile error: %v */", err)
	}
	if len(params) == 0 {
		return sqlStr
	}
	out := sqlStr
	for idx, p := range params {
		qVal := fmt.Sprint(p)
		if e.QuoteValue != nil {
			if quoted, qErr := e.QuoteValue(p); qErr == nil {
				qVal = quoted
			}
		}
		ph := "?"
		if e.Backend != nil && e.Backend.Operations() != nil {
			ph = e.Backend.Operations().Placeholder(idx + 1)
		}
		out = strings.Replace(out, ph, qVal, 1)
	}
	return out
}

// EffectiveDefault preserves callable defaults without invoking them, matching
// Django's BaseDatabaseSchemaEditor._effective_default.
func EffectiveDefault(hasDefault bool, defaultVal any) any {
	if !hasDefault {
		return nil
	}
	return defaultVal
}
