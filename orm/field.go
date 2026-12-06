package orm

import (
	"database/sql/driver"
	"math/big"
	"reflect"
	"strings"
	"sync/atomic"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
)

var fieldCreationCounter atomic.Int64

// LookupSep is Django's lookup path separator ("__").
const LookupSep = "__"

// Field is the runtime representation of a Django 5.2 model field.
type Field interface {
	Name() string
	Attname() string
	Column() string
	InternalType() string
	ModelMeta() *ModelMeta
	SetModelMeta(meta *ModelMeta)

	IsPrimaryKey() bool
	IsAutoField() bool
	IsNull() bool
	IsBlank() bool
	IsUnique() bool
	IsDBIndex() bool
	IsEditable() bool
	IsConcrete() bool
	IsGenerated() bool
	IsRelation() bool
	IsManyToMany() bool
	IsAutoCreated() bool

	HasDefault() bool
	GetDefault() any
	HasDBDefault() bool
	DBDefaultSQL() string

	GetPrepValue(val any) (any, error)
	GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error)
	GetDBPrepSave(val any, b backend.Backend) (any, error)
	FromDBValue(val any, expr Expression, b backend.Backend) (any, error)
	PreSave(model Model, add bool) (any, error)
	GetPKValueOnSave(model Model) any

	DBType(b backend.Backend) string
	ColumnSpec(reg *Registry, b backend.Backend) (backend.ColumnSpec, error)

	GetCol(alias string) *Col
	GetLookup(name string) (LookupConstructor, bool)
	GetTransform(name string) (TransformConstructor, bool)
	Clone() Field
}

// FieldOption mutates a BaseField during field construction.
type FieldOption func(*BaseField)

// BaseField provides shared state and Django 5.2 default implementations for all Field types.
type BaseField struct {
	FieldName     string
	FieldAttname  string
	DBColumn      string
	PrimaryKey    bool
	AutoCreated   bool
	Null          bool
	Blank         bool
	Unique        bool
	DBIndex       bool
	DBIndexSet    bool
	Editable      bool
	EditableSet   bool
	HasDefaultVal bool
	Default       any
	DefaultFunc   func() any
	HasDBDefaultVal bool
	DBDefault     string
	DBDefaultExpr Expression
	DBCollation   string
	DBComment     string
	DBTablespace  string
	Choices       []Choice
	ChoicesFunc   func() []Choice
	HasChoices    bool
	VerboseName   string
	Validators    []Validator
	CreationCounter int64
	MaxLength     int
	MaxDigits     int
	DecimalPlaces int
	ArraySize        int
	AutoNow          bool
	AutoNowAdd       bool
	Meta             *ModelMeta
	CustomLookups    map[string]LookupConstructor
	CustomTransforms map[string]TransformConstructor
	Extra            map[string]any
}

func newBaseField(name string, opts ...FieldOption) BaseField {
	bf := BaseField{
		FieldName:       name,
		FieldAttname:    name,
		DBColumn:        name,
		Editable:        true,
		CreationCounter: fieldCreationCounter.Add(1),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&bf)
		}
	}
	if bf.FieldAttname == "" {
		bf.FieldAttname = bf.FieldName
	}
	if bf.DBColumn == "" {
		bf.DBColumn = bf.FieldAttname
	}
	return bf
}

func WithAttname(attname string) FieldOption {
	return func(f *BaseField) { f.FieldAttname = attname }
}

func WithColumn(col string) FieldOption {
	return func(f *BaseField) { f.DBColumn = col }
}

func WithPrimaryKey() FieldOption {
	return func(f *BaseField) { f.PrimaryKey = true }
}

func WithAutoCreated() FieldOption {
	return func(f *BaseField) { f.AutoCreated = true }
}

func WithNull() FieldOption {
	return func(f *BaseField) { f.Null = true }
}

func WithBlank() FieldOption {
	return func(f *BaseField) { f.Blank = true }
}

func WithUnique() FieldOption {
	return func(f *BaseField) { f.Unique = true }
}

func WithDBIndex() FieldOption {
	return func(f *BaseField) {
		f.DBIndex = true
		f.DBIndexSet = true
	}
}

func WithDBIndexBool(enabled bool) FieldOption {
	return func(f *BaseField) {
		f.DBIndex = enabled
		f.DBIndexSet = true
	}
}

func WithDBTablespace(ts string) FieldOption {
	return func(f *BaseField) { f.DBTablespace = ts }
}

func WithChoicesFunc(fn func() []Choice) FieldOption {
	return func(f *BaseField) {
		f.HasChoices = fn != nil
		f.ChoicesFunc = fn
	}
}

func WithEditable(editable bool) FieldOption {
	return func(f *BaseField) {
		f.Editable = editable
		f.EditableSet = true
	}
}

func WithDefault(val any) FieldOption {
	return func(f *BaseField) {
		if fn, ok := val.(func() any); ok {
			f.DefaultFunc = fn
			f.HasDefaultVal = true
			return
		}
		f.Default = val
		f.HasDefaultVal = true
	}
}

func WithDefaultFunc(fn func() any) FieldOption {
	return func(f *BaseField) {
		f.DefaultFunc = fn
		f.HasDefaultVal = fn != nil
	}
}

func WithDBDefault(sqlExpr string) FieldOption {
	return func(f *BaseField) {
		f.DBDefault = sqlExpr
		f.HasDBDefaultVal = true
	}
}

// WithDBDefaultExpr configures a backend-compiled Expression as the column's DEFAULT.
func WithDBDefaultExpr(expr Expression) FieldOption {
	return func(f *BaseField) {
		f.DBDefaultExpr = expr
		f.HasDBDefaultVal = expr != nil
	}
}

func WithCollation(collation string) FieldOption {
	return func(f *BaseField) { f.DBCollation = collation }
}

func WithComment(comment string) FieldOption {
	return func(f *BaseField) { f.DBComment = comment }
}

func WithMaxLength(n int) FieldOption {
	return func(f *BaseField) { f.MaxLength = n }
}

func WithMaxDigits(n int) FieldOption {
	return func(f *BaseField) { f.MaxDigits = n }
}

func WithDecimalPlaces(n int) FieldOption {
	return func(f *BaseField) { f.DecimalPlaces = n }
}

func WithArraySize(n int) FieldOption {
	return func(f *BaseField) { f.ArraySize = n }
}

func WithAutoNow() FieldOption {
	return func(f *BaseField) {
		f.AutoNow = true
		f.Editable = false
		f.Blank = true
	}
}

func WithAutoNowAdd() FieldOption {
	return func(f *BaseField) {
		f.AutoNowAdd = true
		f.Editable = false
		f.Blank = true
	}
}

func WithChoices(choices ...Choice) FieldOption {
	return func(f *BaseField) {
		f.HasChoices = true
		f.Choices = append(f.Choices, choices...)
	}
}

func WithHasChoices(enabled bool) FieldOption {
	return func(f *BaseField) { f.HasChoices = enabled }
}

func WithVerboseName(name string) FieldOption {
	return func(f *BaseField) { f.VerboseName = name }
}

func WithValidators(validators ...Validator) FieldOption {
	return func(f *BaseField) { f.Validators = append(f.Validators, validators...) }
}

// SetAttributesFromName assigns FieldName, FieldAttname, and DBColumn from name.
func (f *BaseField) SetAttributesFromName(name string) {
	f.FieldName = name
	f.FieldAttname = name
	if f.DBColumn == "" {
		f.DBColumn = name
	}
}

func (f *BaseField) Name() string          { return f.FieldName }
func (f *BaseField) Attname() string       { return f.FieldAttname }
func (f *BaseField) Column() string        { return f.DBColumn }
func (f *BaseField) GetVerboseName() string {
	if f.VerboseName != "" {
		return f.VerboseName
	}
	return strings.ReplaceAll(f.FieldName, "_", " ")
}
func (f *BaseField) ModelMeta() *ModelMeta { return f.Meta }
func (f *BaseField) SetModelMeta(m *ModelMeta) {
	f.Meta = m
}

func (f *BaseField) IsPrimaryKey() bool  { return f.PrimaryKey }
func (f *BaseField) IsAutoField() bool   { return false }
func (f *BaseField) IsNull() bool        { return f.Null }
func (f *BaseField) IsBlank() bool       { return f.Blank }
func (f *BaseField) IsUnique() bool      { return f.Unique }
func (f *BaseField) IsDBIndex() bool     { return f.DBIndex }
func (f *BaseField) IsEditable() bool    { return f.Editable || !f.EditableSet && !f.AutoNow && !f.AutoNowAdd }
func (f *BaseField) IsConcrete() bool    { return true }
func (f *BaseField) IsGenerated() bool   { return false }
func (f *BaseField) IsRelation() bool    { return false }
func (f *BaseField) IsManyToMany() bool  { return false }
func (f *BaseField) IsAutoCreated() bool { return f.AutoCreated }

func (f *BaseField) HasDefault() bool {
	if f.HasDefaultVal || f.DefaultFunc != nil {
		return true
	}
	if f.Meta != nil {
		if _, ok := GetRegisteredDefault(f.Meta.Label(), f.FieldName); ok {
			return true
		}
		if _, ok := GetRegisteredDefault(f.Meta.LabelLower(), f.FieldName); ok {
			return true
		}
	}
	return false
}

func (f *BaseField) GetDefault() any {
	if f.DefaultFunc != nil {
		return f.DefaultFunc()
	}
	if f.Meta != nil {
		if fn, ok := GetRegisteredDefault(f.Meta.Label(), f.FieldName); ok {
			return fn()
		}
		if fn, ok := GetRegisteredDefault(f.Meta.LabelLower(), f.FieldName); ok {
			return fn()
		}
	}
	return f.Default
}

func (f *BaseField) HasDBDefault() bool   { return f.HasDBDefaultVal || f.DBDefaultExpr != nil }
func (f *BaseField) DBDefaultSQL() string { return f.DBDefault }

// DBDefaultSQLForBackend returns the compiled DB default SQL for b.
func (f *BaseField) DBDefaultSQLForBackend(b backend.Backend) (string, error) {
	if f.DBDefaultExpr != nil {
		compiled, err := compileDDLExpr(b, f.Meta, f.DBDefaultExpr)
		if err != nil {
			return "", err
		}
		compiled = strings.TrimSpace(compiled)
		if compiled == "" {
			return "", nil
		}
		return "(" + compiled + ")", nil
	}
	return f.DBDefault, nil
}

func (f *BaseField) GetPKValueOnSave(model Model) any {
	if f.HasDefault() {
		return f.GetDefault()
	}
	return nil
}

func (f *BaseField) PreSaveValue(model Model, add bool) (any, error) {
	return model.GetFieldValue(f.Attname())
}

func (f *BaseField) buildColumnSpec(self Field, b backend.Backend) backend.ColumnSpec {
	spec := backend.ColumnSpec{
		Name:          f.DBColumn,
		Type:          self.InternalType(),
		MaxLength:     f.MaxLength,
		MaxDigits:     f.MaxDigits,
		DecimalPlaces: f.DecimalPlaces,
		Nullable:      f.Null,
		PrimaryKey:    f.PrimaryKey,
		AutoIncrement: self.IsAutoField(),
		Unique:        f.Unique && !f.PrimaryKey,
		Collation:     f.DBCollation,
		Comment:       f.DBComment,
	}
	if f.HasDBDefaultVal || f.DBDefaultExpr != nil {
		if sqlStr, err := f.DBDefaultSQLForBackend(b); err == nil {
			spec.DBDefaultSQL = sqlStr
		} else {
			spec.DBDefaultSQL = f.DBDefault
		}
	} else if f.HasDefault() {
		defVal := f.GetDefault()
		if b != nil {
			if prep, err := self.GetDBPrepSave(defVal, b); err == nil {
				defVal = prep
			}
		}
		spec.HasDefault = true
		spec.Default = defVal
	}
	return spec
}

// DBTypeParameters returns Django-style database type format arguments for f (such as max_length).
func DBTypeParameters(f Field) map[string]any {
	out := map[string]any{}
	if f == nil {
		return out
	}
	if gf, ok := f.(*GeneratedField); ok {
		if gf.MaxLength > 0 {
			out["max_length"] = gf.MaxLength
		} else if gf.OutputField != nil {
			for k, v := range DBTypeParameters(gf.OutputField) {
				out[k] = v
			}
		}
		return out
	}
	if bf := fieldBase(f); bf != nil {
		if bf.MaxLength > 0 {
			out["max_length"] = bf.MaxLength
		}
		if bf.MaxDigits > 0 {
			out["max_digits"] = bf.MaxDigits
		}
		if bf.DecimalPlaces > 0 {
			out["decimal_places"] = bf.DecimalPlaces
		}
	}
	return out
}

// DBParameters returns Django-style database column parameters ("type", "check", "collation") for f on backend b.
func DBParameters(f Field, b backend.Backend) map[string]string {
	if f == nil {
		return map[string]string{"type": "", "check": "", "collation": ""}
	}
	dbType := f.DBType(b)
	var check, collation string
	if col := f.Column(); col != "" && b != nil {
		qCol := b.Operations().QuoteName(col)
		switch f.InternalType() {
		case "PositiveIntegerField", "PositiveBigIntegerField", "PositiveSmallIntegerField":
			if b.Vendor() == "postgresql" || b.Vendor() == "sqlite" {
				check = qCol + " >= 0"
			}
		}
	}
	if bf := fieldBase(f); bf != nil && bf.DBCollation != "" {
		collation = bf.DBCollation
	} else if gf, ok := f.(*GeneratedField); ok && gf.OutputField != nil {
		if obf := fieldBase(gf.OutputField); obf != nil {
			collation = obf.DBCollation
		}
	}
	return map[string]string{
		"type":      dbType,
		"check":     check,
		"collation": collation,
	}
}

// RegisterLookup registers a per-field custom lookup constructor.
func (f *BaseField) RegisterLookup(name string, ctor LookupConstructor) {
	if f.CustomLookups == nil {
		f.CustomLookups = make(map[string]LookupConstructor)
	}
	f.CustomLookups[name] = ctor
}

// UnregisterLookup removes a per-field custom lookup constructor.
func (f *BaseField) UnregisterLookup(name string) {
	delete(f.CustomLookups, name)
}

// RegisterTransform registers a per-field custom transform constructor.
func (f *BaseField) RegisterTransform(name string, ctor TransformConstructor) {
	if f.CustomTransforms == nil {
		f.CustomTransforms = make(map[string]TransformConstructor)
	}
	f.CustomTransforms[name] = ctor
}

// UnregisterTransform removes a per-field custom transform constructor.
func (f *BaseField) UnregisterTransform(name string) {
	delete(f.CustomTransforms, name)
}

func (f *BaseField) defaultLookup(name string) (LookupConstructor, bool) {
	if f.CustomLookups != nil {
		if c, ok := f.CustomLookups[name]; ok {
			return c, true
		}
	}
	return lookupRegistryLookup(name)
}

func (f *BaseField) defaultTransform(name string) (TransformConstructor, bool) {
	if f.CustomTransforms != nil {
		if c, ok := f.CustomTransforms[name]; ok {
			return c, true
		}
	}
	return transformRegistryLookup(name)
}

// UnwrapValue extracts the underlying Go value from types.Null[T], pointers, or driver.Valuer.
func UnwrapValue(val any) (any, bool, error) {
	return unwrapValue(val)
}

// Promise represents a lazy value resolved on demand (mirroring django.utils.functional.Promise).
type Promise interface {
	Resolve() any
}

// LazyValue adapts a thunk function into a Promise.
type LazyValue func() any

// Resolve evaluates the lazy thunk.
func (fn LazyValue) Resolve() any {
	if fn == nil {
		return nil
	}
	return fn()
}

// unwrapValue extracts the underlying Go value from types.Null[T], Promise, pointers, or driver.Valuer.
func unwrapValue(val any) (any, bool, error) {
	if val == nil {
		return nil, true, nil
	}
	if p, ok := val.(Promise); ok {
		return unwrapValue(p.Resolve())
	}
	if bi, ok := val.(*big.Int); ok {
		return bi, bi == nil, nil
	}
	if _, ok := val.(Expression); ok {
		return val, false, nil
	}
	rv := reflect.ValueOf(val)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, true, nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Struct {
		validField := rv.FieldByName("Valid")
		vField := rv.FieldByName("V")
		if validField.IsValid() && validField.Kind() == reflect.Bool && vField.IsValid() {
			if !validField.Bool() {
				return nil, true, nil
			}
			return vField.Interface(), false, nil
		}
	}
	if valuer, ok := rv.Interface().(driver.Valuer); ok {
		// Preserve rich types (types.Date, types.Time, types.Duration, types.Decimal, types.UUID)
		// rather than collapsing them to driver primitives before field prep.
		switch rv.Interface().(type) {
		case []byte:
		default:
			if isRichORMType(rv.Interface()) {
				return rv.Interface(), false, nil
			}
			dv, err := valuer.Value()
			if err != nil {
				return nil, false, err
			}
			if dv == nil {
				return nil, true, nil
			}
			return dv, false, nil
		}
	}
	return rv.Interface(), false, nil
}

func isRichORMType(v any) bool {
	switch v.(type) {
	case types.Date, types.Time, types.Duration, types.Decimal, types.UUID:
		return true
	}
	return false
}
