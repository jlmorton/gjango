package orm

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
)

// IndexOption configures an IndexDef built by Index or IndexExpr.
type IndexOption func(*IndexDef)

// WithIndexName sets the explicit index name.
func WithIndexName(name string) IndexOption {
	return func(i *IndexDef) { i.Name = name }
}

// WithIndexUnique marks the index as UNIQUE.
func WithIndexUnique(unique bool) IndexOption {
	return func(i *IndexDef) { i.Unique = unique }
}

// WithIndexType sets the index access method (e.g. "btree", "hash", "gin").
func WithIndexType(idxType string) IndexOption {
	return func(i *IndexDef) { i.Type = idxType }
}

// WithIndexCondition sets a partial index WHERE condition (*QNode).
func WithIndexCondition(q *QNode) IndexOption {
	return func(i *IndexDef) { i.Condition = q }
}

// WithIndexInclude sets covering index INCLUDE columns.
func WithIndexInclude(fields ...string) IndexOption {
	return func(i *IndexDef) { i.Include = append(i.Include, fields...) }
}

// WithIndexOpClasses sets PostgreSQL operator classes corresponding to Index Fields.
func WithIndexOpClasses(opClasses ...string) IndexOption {
	return func(i *IndexDef) { i.OpClasses = append(i.OpClasses, opClasses...) }
}

// WithIndexTablespace sets the database tablespace for the index.
func WithIndexTablespace(tablespace string) IndexOption {
	return func(i *IndexDef) { i.DBTablespace = tablespace }
}

// WithIndexExpressions sets functional expressions for an expression index.
func WithIndexExpressions(exprs ...Expression) IndexOption {
	return func(i *IndexDef) { i.Expressions = append(i.Expressions, exprs...) }
}

// Index constructs an IndexDef over fields (supporting "-" prefix for DESC), matching Django 5.2's models.Index.
func Index(fields []string, opts ...IndexOption) IndexDef {
	idx := IndexDef{
		Fields: append([]string(nil), fields...),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&idx)
		}
	}
	return idx
}

// IndexExpr constructs an expression-based IndexDef (requiring a name).
func IndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	idx := IndexDef{
		Name:        name,
		Expressions: append([]Expression(nil), exprs...),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&idx)
		}
	}
	return idx
}

// ValidateIndexDef validates structural invariants matching Django 5.2's models.Index.__init__.
func ValidateIndexDef(idx IndexDef) error {
	if len(idx.OpClasses) > 0 && idx.Name == "" {
		return dberr.NewFieldError("An index must be named to use opclasses.", nil)
	}
	if idx.Condition != nil && idx.Name == "" {
		return dberr.NewFieldError("An index must be named to use condition.", nil)
	}
	if len(idx.Expressions) == 0 && len(idx.Fields) == 0 {
		return dberr.NewFieldError("At least one field or expression is required to define an index.", nil)
	}
	if len(idx.Expressions) > 0 && len(idx.Fields) > 0 {
		return dberr.NewFieldError("Index.fields and expressions are mutually exclusive.", nil)
	}
	if len(idx.Expressions) > 0 && idx.Name == "" {
		return dberr.NewFieldError("An index must be named to use expressions.", nil)
	}
	if len(idx.Expressions) > 0 && len(idx.OpClasses) > 0 {
		return dberr.NewFieldError("Index.opclasses cannot be used with expressions. Use OpClass() instead.", nil)
	}
	if len(idx.OpClasses) > 0 && len(idx.Fields) != len(idx.OpClasses) {
		return dberr.NewFieldError("Index.fields and Index.opclasses must have the same number of elements.", nil)
	}
	if len(idx.Include) > 0 && idx.Name == "" {
		return dberr.NewFieldError("A covering index must be named.", nil)
	}
	return nil
}

// SetIndexName generates a deterministic <= 30-character index name matching Django's Index.set_name_with_model.
func SetIndexName(meta *ModelMeta, idx *IndexDef) error {
	if meta == nil || idx == nil {
		return dberr.NewFieldError("SetIndexName requires non-nil ModelMeta and IndexDef", nil)
	}
	if len(idx.Fields) == 0 {
		return nil
	}
	tableName := meta.DBTable
	colNames := make([]string, 0, len(idx.Fields))
	colWithOrder := make([]string, 0, len(idx.Fields))
	for _, spec := range idx.Fields {
		desc := strings.HasPrefix(spec, "-")
		fname := strings.TrimPrefix(spec, "-")
		col := fname
		if f, err := meta.GetField(fname); err == nil {
			col = f.Column()
		}
		colNames = append(colNames, col)
		if desc {
			colWithOrder = append(colWithOrder, "-"+col)
		} else {
			colWithOrder = append(colWithOrder, col)
		}
	}
	hashParts := append([]string{tableName}, colWithOrder...)
	hashParts = append(hashParts, "idx")
	digest := backend.NamesDigestLen(6, hashParts...)

	tPart := tableName
	if len(tPart) > 11 {
		tPart = tPart[:11]
	}
	cPart := colNames[0]
	if len(cPart) > 7 {
		cPart = cPart[:7]
	}
	name := fmt.Sprintf("%s_%s_%s_idx", tPart, cPart, digest)
	if len(name) > 0 && (name[0] == '_' || unicode.IsDigit(rune(name[0]))) {
		name = "D" + name[1:]
	}
	idx.Name = name
	return nil
}

// OpClassExpr wraps an Expression or field with a PostgreSQL operator class (e.g. text_pattern_ops)
// for use in expression indexes and exclusion constraints.
type OpClassExpr struct {
	BaseExpression
	Expr Expression
	Name string
}

// OpClass constructs an *OpClassExpr wrapping exprOrField (string field name or Expression) with opClassName.
func OpClass(exprOrField any, opClassName string) *OpClassExpr {
	return &OpClassExpr{
		Expr: argToExpr(exprOrField),
		Name: opClassName,
	}
}

func (o *OpClassExpr) GetSourceExpressions() []Expression {
	if o.Expr == nil {
		return nil
	}
	return []Expression{o.Expr}
}

func (o *OpClassExpr) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		o.Expr = exprs[0]
	}
}

func (o *OpClassExpr) ContainsColumnReferences() bool {
	return o.Expr != nil && o.Expr.ContainsColumnReferences()
}

func (o *OpClassExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *o
	if o.Expr != nil {
		res, err := o.Expr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Expr = res
	}
	return &cp, nil
}

func (o *OpClassExpr) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if o.Expr == nil {
		return "", nil, dberr.NewFieldError("OpClass requires an inner expression", nil)
	}
	innerSQL, params, err := compiler.Compile(o.Expr)
	if err != nil {
		return "", nil, err
	}
	if o.Name == "" {
		return innerSQL, params, nil
	}
	return fmt.Sprintf("%s %s", innerSQL, o.Name), params, nil
}

func (o *OpClassExpr) RelabeledClone(changeMap map[string]string) Expression {
	cp := *o
	if o.Expr != nil {
		cp.Expr = o.Expr.RelabeledClone(changeMap)
	}
	return &cp
}

func (o *OpClassExpr) Clone() Expression {
	cp := *o
	if o.Expr != nil {
		cp.Expr = o.Expr.Clone()
	}
	return &cp
}
