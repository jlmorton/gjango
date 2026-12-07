package orm

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// DefaultIndexSuffix is the default suffix for auto-generated index names, matching Django's Index.suffix.
const DefaultIndexSuffix = "idx"

// IndexOption configures an IndexDef built by Index or IndexExpr.
type IndexOption func(*IndexDef)

// WithIndexSuffix sets the index name suffix (must be <= 3 characters).
func WithIndexSuffix(suffix string) IndexOption {
	return func(i *IndexDef) { i.Suffix = suffix }
}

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
	return ValidatePostgresIndex(idx)
}

// SetIndexName generates a deterministic <= 30-character index name matching Django's Index.set_name_with_model.
func SetIndexName(meta *ModelMeta, idx *IndexDef) error {
	if meta == nil || idx == nil {
		return dberr.NewFieldError("SetIndexName requires non-nil ModelMeta and IndexDef", nil)
	}
	if len(idx.Fields) == 0 {
		return nil
	}
	suffix := idx.Suffix
	if suffix == "" {
		suffix = DefaultIndexSuffix
	}
	tableName := strings.Trim(meta.DBTable, "\"'`")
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
	hashParts = append(hashParts, suffix)
	digest := backend.NamesDigestLen(6, hashParts...)

	tPart := tableName
	if len(tPart) > 11 {
		tPart = tPart[:11]
	}
	cPart := colNames[0]
	if len(cPart) > 7 {
		cPart = cPart[:7]
	}
	name := fmt.Sprintf("%s_%s_%s_%s", tPart, cPart, digest, suffix)
	if len(name) > 0 && (name[0] == '_' || unicode.IsDigit(rune(name[0]))) {
		name = "D" + name[1:]
	}
	maxLen := 30
	if idx.CustomPath != "" || idx.Type != "" {
		maxLen = maxLen - len(DefaultIndexSuffix) + len(suffix)
	}
	if len(name) > maxLen {
		return dberr.NewFieldError("Index too long for multiple database support. Is self.suffix longer than 3 characters?", nil)
	}
	idx.Name = name
	return nil
}

// EffectiveSuffix returns idx.Suffix or DefaultIndexSuffix when empty.
func (idx IndexDef) EffectiveSuffix() string {
	if idx.Suffix == "" {
		return DefaultIndexSuffix
	}
	return idx.Suffix
}

// Clone returns a deep copy of idx.
func (idx IndexDef) Clone() IndexDef {
	cp := idx
	if idx.Fields != nil {
		cp.Fields = append([]string(nil), idx.Fields...)
	}
	if idx.Include != nil {
		cp.Include = append([]string(nil), idx.Include...)
	}
	if idx.OpClasses != nil {
		cp.OpClasses = append([]string(nil), idx.OpClasses...)
	}
	if idx.With != nil {
		cp.With = append([]string(nil), idx.With...)
	}
	if idx.CustomKwargs != nil {
		cp.CustomKwargs = make(map[string]any, len(idx.CustomKwargs))
		for k, v := range idx.CustomKwargs {
			cp.CustomKwargs[k] = v
		}
	}
	if idx.Expressions != nil {
		cp.Expressions = make([]Expression, len(idx.Expressions))
		for i, e := range idx.Expressions {
			if e != nil {
				cp.Expressions[i] = e.Clone()
			}
		}
	}
	if idx.Condition != nil {
		cp.Condition = idx.Condition.Clone()
	}
	return cp
}

// Equal reports whether idx and other define the same index specification.
func (idx IndexDef) Equal(other IndexDef) bool {
	if idx.Name != other.Name ||
		idx.DBTablespace != other.DBTablespace ||
		idx.Unique != other.Unique ||
		idx.Type != other.Type ||
		idx.CustomPath != other.CustomPath ||
		idx.EffectiveSuffix() != other.EffectiveSuffix() ||
		!reflect.DeepEqual(idx.Fields, other.Fields) ||
		!reflect.DeepEqual(idx.Include, other.Include) ||
		!reflect.DeepEqual(idx.OpClasses, other.OpClasses) ||
		!reflect.DeepEqual(idx.With, other.With) ||
		!reflect.DeepEqual(idx.CustomKwargs, other.CustomKwargs) ||
		!reflect.DeepEqual(idx.Condition, other.Condition) ||
		len(idx.Expressions) != len(other.Expressions) {
		return false
	}
	for i := range idx.Expressions {
		if !lookupArgEqual(idx.Expressions[i], other.Expressions[i]) {
			return false
		}
	}
	return true
}

// Deconstruct returns ("django.db.models.Index", args, kwargs) matching Django's Index.deconstruct.
func (idx IndexDef) Deconstruct() (string, []any, map[string]any) {
	kwargs := make(map[string]any)
	if len(idx.Fields) > 0 {
		kwargs["fields"] = append([]string(nil), idx.Fields...)
	}
	if idx.Name != "" {
		kwargs["name"] = idx.Name
	}
	if idx.DBTablespace != "" {
		kwargs["db_tablespace"] = idx.DBTablespace
	}
	for k, v := range idx.CustomKwargs {
		kwargs[k] = v
	}
	if idx.Condition != nil {
		kwargs["condition"] = idx.Condition
	}
	if len(idx.Include) > 0 {
		kwargs["include"] = append([]string(nil), idx.Include...)
	}
	if len(idx.OpClasses) > 0 {
		kwargs["opclasses"] = append([]string(nil), idx.OpClasses...)
	}
	args := make([]any, 0, len(idx.Expressions))
	for _, e := range idx.Expressions {
		args = append(args, e)
	}
	path := "django.db.models.Index"
	if idx.CustomPath != "" {
		path = idx.CustomPath
	}
	return path, args, kwargs
}

// String returns a Django-compatible repr string for idx.
func (idx IndexDef) String() string {
	var parts []string
	if len(idx.Fields) > 0 {
		quoted := make([]string, len(idx.Fields))
		for i, f := range idx.Fields {
			quoted[i] = fmt.Sprintf("'%s'", f)
		}
		parts = append(parts, fmt.Sprintf("fields=[%s]", strings.Join(quoted, ", ")))
	}
	if len(idx.Expressions) > 0 {
		parts = append(parts, fmt.Sprintf("expressions=(%d)", len(idx.Expressions)))
	}
	if idx.Name != "" {
		parts = append(parts, fmt.Sprintf("name='%s'", idx.Name))
	}
	if idx.Condition != nil {
		parts = append(parts, fmt.Sprintf("condition=%v", idx.Condition))
	}
	if len(idx.Include) > 0 {
		quoted := make([]string, len(idx.Include))
		for i, f := range idx.Include {
			quoted[i] = fmt.Sprintf("'%s'", f)
		}
		parts = append(parts, fmt.Sprintf("include=(%s)", strings.Join(quoted, ", ")))
	}
	if len(idx.OpClasses) > 0 {
		quoted := make([]string, len(idx.OpClasses))
		for i, f := range idx.OpClasses {
			quoted[i] = fmt.Sprintf("'%s'", f)
		}
		parts = append(parts, fmt.Sprintf("opclasses=[%s]", strings.Join(quoted, ", ")))
	}
	if idx.DBTablespace != "" {
		parts = append(parts, fmt.Sprintf("db_tablespace='%s'", idx.DBTablespace))
	}
	return fmt.Sprintf("<Index: %s>", strings.Join(parts, " "))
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
