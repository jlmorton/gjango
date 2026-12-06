package orm

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// CompositePrimaryKey represents Django 5.2's models.CompositePrimaryKey virtual primary key field.
type CompositePrimaryKey struct {
	BaseField
	FieldNames []string
	Fields     []Field
}

// CompositePKOption configures NewCompositePrimaryKey.
type CompositePKOption func(*compositePKConfig)

type compositePKConfig struct {
	name          string
	hasDefault    bool
	hasDBDefault  bool
	hasDBColumn   bool
	editable      *bool
	primaryKey    *bool
	blank         *bool
}

// WithCompositePKName overrides the field name (must be "pk" to pass model checks).
func WithCompositePKName(name string) CompositePKOption {
	return func(c *compositePKConfig) { c.name = name }
}

// WithCompositePKDefault marks a default as supplied (invalid for CompositePrimaryKey).
func WithCompositePKDefault() CompositePKOption {
	return func(c *compositePKConfig) { c.hasDefault = true }
}

// WithCompositePKDBDefault marks a db_default as supplied (invalid for CompositePrimaryKey).
func WithCompositePKDBDefault() CompositePKOption {
	return func(c *compositePKConfig) { c.hasDBDefault = true }
}

// WithCompositePKDBColumn marks a db_column as supplied (invalid for CompositePrimaryKey).
func WithCompositePKDBColumn() CompositePKOption {
	return func(c *compositePKConfig) { c.hasDBColumn = true }
}

// WithCompositePKEditable sets editable (must be false or unset).
func WithCompositePKEditable(editable bool) CompositePKOption {
	return func(c *compositePKConfig) { c.editable = &editable }
}

// WithCompositePKPrimaryKey sets primary_key (must be true or unset).
func WithCompositePKPrimaryKey(pk bool) CompositePKOption {
	return func(c *compositePKConfig) { c.primaryKey = &pk }
}

// WithCompositePKBlank sets blank (must be true or unset).
func WithCompositePKBlank(blank bool) CompositePKOption {
	return func(c *compositePKConfig) { c.blank = &blank }
}

// NewCompositePrimaryKey constructs and validates a CompositePrimaryKey field matching Django 5.2 rules.
func NewCompositePrimaryKey(fieldNames []string, opts ...CompositePKOption) (*CompositePrimaryKey, error) {
	cfg := compositePKConfig{
		name: "pk",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if len(fieldNames) == 0 {
		return nil, dberr.NewFieldError("CompositePrimaryKey args must be unique strings.", nil)
	}
	seen := make(map[string]struct{}, len(fieldNames))
	for _, fn := range fieldNames {
		if fn == "" {
			return nil, dberr.NewFieldError("CompositePrimaryKey args must be unique strings.", nil)
		}
		if _, dup := seen[fn]; dup {
			return nil, dberr.NewFieldError("CompositePrimaryKey args must be unique strings.", nil)
		}
		seen[fn] = struct{}{}
	}
	if len(fieldNames) < 2 {
		return nil, dberr.NewFieldError("CompositePrimaryKey must include at least two fields.", nil)
	}
	if cfg.hasDefault {
		return nil, dberr.NewFieldError("CompositePrimaryKey cannot have a default.", nil)
	}
	if cfg.hasDBDefault {
		return nil, dberr.NewFieldError("CompositePrimaryKey cannot have a database default.", nil)
	}
	if cfg.hasDBColumn {
		return nil, dberr.NewFieldError("CompositePrimaryKey cannot have a db_column.", nil)
	}
	if cfg.editable != nil && *cfg.editable {
		return nil, dberr.NewFieldError("CompositePrimaryKey cannot be editable.", nil)
	}
	if cfg.primaryKey != nil && !*cfg.primaryKey {
		return nil, dberr.NewFieldError("CompositePrimaryKey must be a primary key.", nil)
	}
	if cfg.blank != nil && !*cfg.blank {
		return nil, dberr.NewFieldError("CompositePrimaryKey must be blank.", nil)
	}

	cpk := &CompositePrimaryKey{
		BaseField: BaseField{
			FieldName:    cfg.name,
			FieldAttname: cfg.name,
			Blank:        true,
			Editable:     false,
			PrimaryKey:   true,
			Unique:       true,
		},
		FieldNames: append([]string(nil), fieldNames...),
	}
	return cpk, nil
}

// NewCompositePrimaryKeyChecked constructs a CompositePrimaryKey from any args (checking type & uniqueness).
func NewCompositePrimaryKeyChecked(args ...any) (*CompositePrimaryKey, error) {
	if len(args) == 0 {
		return nil, dberr.NewFieldError("CompositePrimaryKey args must be unique strings.", nil)
	}
	names := make([]string, 0, len(args))
	seen := make(map[string]struct{}, len(args))
	for _, a := range args {
		s, ok := a.(string)
		if !ok {
			return nil, dberr.NewFieldError("CompositePrimaryKey args must be unique strings.", nil)
		}
		if _, dup := seen[s]; dup {
			return nil, dberr.NewFieldError("CompositePrimaryKey args must be unique strings.", nil)
		}
		seen[s] = struct{}{}
		names = append(names, s)
	}
	return NewCompositePrimaryKey(names)
}

func (c *CompositePrimaryKey) InternalType() string { return "CompositePrimaryKey" }
func (c *CompositePrimaryKey) IsConcrete() bool     { return false }
func (c *CompositePrimaryKey) DBType(backend.Backend) string {
	return ""
}
func (c *CompositePrimaryKey) ColumnSpec(_ *Registry, _ backend.Backend) (backend.ColumnSpec, error) {
	return backend.ColumnSpec{}, dberr.NewFieldError("CompositePrimaryKey has no direct column", nil)
}
func (c *CompositePrimaryKey) GetPrepValue(val any) (any, error) {
	return val, nil
}
func (c *CompositePrimaryKey) GetDBPrepValue(val any, _ backend.Backend, _ bool) (any, error) {
	return val, nil
}
func (c *CompositePrimaryKey) GetDBPrepSave(val any, _ backend.Backend) (any, error) {
	return val, nil
}
func (c *CompositePrimaryKey) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return val, nil
}
func (c *CompositePrimaryKey) PreSave(model Model, _ bool) (any, error) {
	if model != nil {
		return model.PK(), nil
	}
	return nil, nil
}
func (c *CompositePrimaryKey) GetCol(alias string) *Col {
	return NewCol(alias, c, c)
}
func (c *CompositePrimaryKey) GetLookup(name string) (LookupConstructor, bool) {
	return c.defaultLookupFor("CompositePrimaryKey", name)
}
func (c *CompositePrimaryKey) GetTransform(name string) (TransformConstructor, bool) {
	return nil, false
}
func (c *CompositePrimaryKey) Clone() Field {
	cp := *c
	cp.FieldNames = append([]string(nil), c.FieldNames...)
	cp.Fields = append([]Field(nil), c.Fields...)
	return &cp
}

// ToTupleAnySlice converts any non-[]byte slice or array into []any.
func ToTupleAnySlice(v any) ([]any, bool) {
	return toTupleAnySlice(v)
}

func (c *CompositePrimaryKey) GetCols(alias string) []*Col {
	cols := make([]*Col, len(c.Fields))
	for i, f := range c.Fields {
		cols[i] = f.GetCol(alias)
	}
	return cols
}

// Check validates ModelMeta (including CompositePrimaryKey constraints) and returns any CheckErrors.
func (m *ModelMeta) Check() []CheckError {
	if m == nil || m.Proxy {
		return nil
	}
	var errs []CheckError

	// Check CompositePrimaryKey field naming (fields.E013) and model-level constraints (models.E026, models.E042).
	var cpk *CompositePrimaryKey
	for _, f := range m.LocalFields {
		if cand, ok := f.(*CompositePrimaryKey); ok {
			if cand.Name() != "pk" {
				errs = append(errs, CheckError{
					ID:  "fields.E013",
					Msg: "'CompositePrimaryKey' must be named 'pk'.",
					Obj: cand,
				})
			}
			cpk = cand
		}
	}
	if cpk == nil && m.CompositePKField != nil {
		cpk = m.CompositePKField
	}

	// Count concrete local/inherited fields with PrimaryKey=true alongside CompositePrimaryKey.
	var hasOtherPK bool
	for _, f := range m.ConcreteFields {
		if f.IsPrimaryKey() {
			hasOtherPK = true
			break
		}
	}
	if cpk != nil && hasOtherPK {
		errs = append(errs, CheckError{
			ID:  "models.E026",
			Msg: "The model cannot have more than one field with 'primary_key=True'.",
			Obj: m,
		})
	}

	if cpk != nil {
		localByName := make(map[string]Field, len(m.LocalFields)*2)
		for _, lf := range m.LocalFields {
			localByName[lf.Name()] = lf
			if lf.Attname() != "" {
				localByName[lf.Attname()] = lf
			}
		}
		allByName := make(map[string]Field, len(m.Fields)*2)
		for _, af := range m.Fields {
			allByName[af.Name()] = af
			if af.Attname() != "" {
				allByName[af.Attname()] = af
			}
		}
		seenFields := make(map[Field]string, len(cpk.FieldNames))
		for _, fname := range cpk.FieldNames {
			if fname == "pk" {
				errs = append(errs, CheckError{
					ID:   "models.E042",
					Msg:  "'pk' cannot be included in the composite primary key.",
					Hint: "'pk' field has no column.",
					Obj:  m,
				})
				continue
			}
			lf, isLocal := localByName[fname]
			if !isLocal {
				if _, existsElsewhere := allByName[fname]; existsElsewhere {
					errs = append(errs, CheckError{
						ID:   "models.E042",
						Msg:  fmt.Sprintf("'%s' cannot be included in the composite primary key.", fname),
						Hint: fmt.Sprintf("'%s' field is not a local field.", fname),
						Obj:  m,
					})
				} else {
					errs = append(errs, CheckError{
						ID:   "models.E042",
						Msg:  fmt.Sprintf("'%s' cannot be included in the composite primary key.", fname),
						Hint: fmt.Sprintf("'%s' is not a valid field.", fname),
						Obj:  m,
					})
				}
				continue
			}
			if prevName, dup := seenFields[lf]; dup {
				errs = append(errs, CheckError{
					ID:   "models.E042",
					Msg:  fmt.Sprintf("'%s' cannot be included in the composite primary key.", fname),
					Hint: fmt.Sprintf("'%s' and '%s' are the same fields.", fname, prevName),
					Obj:  m,
				})
				continue
			}
			seenFields[lf] = fname
			if lf.IsGenerated() {
				errs = append(errs, CheckError{
					ID:   "models.E042",
					Msg:  fmt.Sprintf("'%s' cannot be included in the composite primary key.", fname),
					Hint: fmt.Sprintf("'%s' field is a generated field.", fname),
					Obj:  m,
				})
				continue
			}
			if lf.IsNull() {
				errs = append(errs, CheckError{
					ID:   "models.E042",
					Msg:  fmt.Sprintf("'%s' cannot be included in the composite primary key.", fname),
					Hint: fmt.Sprintf("'%s' field may not set 'null=True'.", fname),
					Obj:  m,
				})
				continue
			}
		}
	}

	return errs
}

// ColPairs represents a multi-column composite expression (matching Django 5.2's ColPairs).
// Used when F("pk") or OuterRef("pk") or reverse composite relations resolve against a composite PK.
type ColPairs struct {
	BaseExpression
	Alias      string
	Targets    []Field
	Sources    []Field
	Cols       []*Col
	OuterLevel int
}

// NewColPairs constructs a ColPairs expression over alias and targets.
func NewColPairs(alias string, targets, sources []Field, outputField Field) *ColPairs {
	cols := make([]*Col, len(targets))
	for i, t := range targets {
		var src Field
		if i < len(sources) {
			src = sources[i]
		} else {
			src = t
		}
		cols[i] = NewCol(alias, t, src)
	}
	return &ColPairs{
		BaseExpression: BaseExpression{OutputField: outputField},
		Alias:          alias,
		Targets:        append([]Field(nil), targets...),
		Sources:        append([]Field(nil), sources...),
		Cols:           cols,
	}
}

func (c *ColPairs) GetCols() []*Col {
	if len(c.Cols) == len(c.Targets) {
		return c.Cols
	}
	cols := make([]*Col, len(c.Targets))
	for i, t := range c.Targets {
		var src Field
		if i < len(c.Sources) {
			src = c.Sources[i]
		} else {
			src = t
		}
		cols[i] = NewCol(c.Alias, t, src)
	}
	return cols
}

func (c *ColPairs) GetSourceExpressions() []Expression {
	out := make([]Expression, len(c.Cols))
	for i, col := range c.Cols {
		out[i] = col
	}
	return out
}

func (c *ColPairs) SetSourceExpressions(exprs []Expression) {
	cols := make([]*Col, 0, len(exprs))
	for _, e := range exprs {
		if col, ok := e.(*Col); ok {
			cols = append(cols, col)
		}
	}
	c.Cols = cols
}

func (c *ColPairs) ContainsColumnReferences() bool { return true }
func (c *ColPairs) GetGroupByCols() []*Col         { return c.GetCols() }
func (c *ColPairs) GetOutputField() (Field, error) {
	return c.OutputField, nil
}
func (c *ColPairs) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	return c.Clone(), nil
}
func (c *ColPairs) RelabeledClone(changeMap map[string]string) Expression {
	cp := *c
	if c.OuterLevel == 0 {
		if newAlias, ok := changeMap[c.Alias]; ok {
			cp.Alias = newAlias
		}
	}
	cp.Cols = make([]*Col, len(c.Cols))
	for i, col := range c.Cols {
		if c.OuterLevel == 0 {
			cp.Cols[i] = col.RelabeledClone(changeMap).(*Col)
		} else {
			cp.Cols[i] = col.Clone().(*Col)
		}
	}
	return &cp
}
func (c *ColPairs) Clone() Expression {
	cp := *c
	cp.Targets = append([]Field(nil), c.Targets...)
	cp.Sources = append([]Field(nil), c.Sources...)
	cp.Cols = make([]*Col, len(c.Cols))
	for i, col := range c.Cols {
		cp.Cols[i] = col.Clone().(*Col)
	}
	return &cp
}
func (c *ColPairs) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if len(c.Cols) == 0 {
		return "", nil, dberr.NewFieldError("ColPairs has no columns", nil)
	}
	parts := make([]string, len(c.Cols))
	var params []any
	for i, col := range c.Cols {
		s, p, err := col.AsSQL(compiler, b)
		if err != nil {
			return "", nil, err
		}
		parts[i] = s
		params = append(params, p...)
	}
	return strings.Join(parts, ", "), params, nil
}
func (c *ColPairs) String() string {
	return fmt.Sprintf("ColPairs(%s)", c.Alias)
}

// TupleKey is a comparable key wrapper for composite primary key values in maps (e.g. InBulk).
type TupleKey struct {
	Key string
}

// PKKey converts any primary key value (scalar or composite slice) into a comparable map key.
// Scalar PKs are returned unchanged; slice/array PKs are normalized into a comparable TupleKey.
func PKKey(v any) any {
	if v == nil {
		return nil
	}
	if _, isBytes := v.([]byte); isBytes {
		return v
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return v
	}
	parts := make([]string, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		elem := normalizePKForCompare(rv.Index(i).Interface())
		if u, ok := elem.(types.UUID); ok {
			parts[i] = "uuid:" + u.String()
		} else {
			parts[i] = fmt.Sprintf("%T:%#v", elem, elem)
		}
	}
	return TupleKey{Key: strings.Join(parts, "|")}
}

// CompositeKey builds a comparable TupleKey from component PK values.
func CompositeKey(vals ...any) TupleKey {
	return PKKey(vals).(TupleKey)
}
