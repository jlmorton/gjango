// Package migrations implements Django 5.2-compatible schema migrations,
// migration state, graph resolution, operations, executor, optimizer, and autodetector.
package migrations

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ir"
	"github.com/jlmorton/gjango/orm"
)

// Bool returns a pointer to v. Useful for optional boolean fields in migration structs.
func Bool(v bool) *bool {
	return &v
}

// ModelKey uniquely identifies a model within a ProjectState by lowercase app label and model name.
type ModelKey struct {
	App   string
	Model string
}

// NewModelKey returns a normalized ModelKey (lowercased model name).
func NewModelKey(appLabel, modelName string) ModelKey {
	return ModelKey{
		App:   appLabel,
		Model: strings.ToLower(modelName),
	}
}

func (k ModelKey) String() string {
	return k.App + "." + k.Model
}

// RelationState describes a relational field's target and behavior in migration state.
type RelationState struct {
	Kind             string // "fk", "o2o", "m2m"
	TargetApp        string
	TargetModel      string // "app.Model", "Model", or "self"
	ToField          string
	ToFields         []string
	FromFields       []string
	OnDelete         types.OnDelete
	OnDeleteSetVal   any
	RelatedName      string
	RelatedQueryName string
	DBConstraint     *bool // nil defaults to true
	ParentLink       bool
	Through          string
	ThroughFields    [2]string
	Symmetrical      *bool // nil defaults to true
	DBTable          string
	Swappable        *bool // nil defaults to true
}

// HasDBConstraint reports whether a database foreign key constraint should be created.
func (r *RelationState) HasDBConstraint() bool {
	if r == nil || r.DBConstraint == nil {
		return true
	}
	return *r.DBConstraint
}

// IsSymmetrical reports whether an M2M relation is symmetrical (defaults to true).
func (r *RelationState) IsSymmetrical() bool {
	if r == nil || r.Symmetrical == nil {
		return true
	}
	return *r.Symmetrical
}

// HasSwappable reports whether this relation resolves swappable settings (defaults to true).
func (r *RelationState) HasSwappable() bool {
	if r == nil || r.Swappable == nil {
		return true
	}
	return *r.Swappable
}

// Clone returns a deep copy of RelationState.
func (r *RelationState) Clone() *RelationState {
	if r == nil {
		return nil
	}
	cp := *r
	cp.ToFields = append([]string(nil), r.ToFields...)
	cp.FromFields = append([]string(nil), r.FromFields...)
	if r.DBConstraint != nil {
		v := *r.DBConstraint
		cp.DBConstraint = &v
	}
	if r.Symmetrical != nil {
		v := *r.Symmetrical
		cp.Symmetrical = &v
	}
	if r.Swappable != nil {
		v := *r.Swappable
		cp.Swappable = &v
	}
	return &cp
}

// FieldState represents a field definition inside a ModelState.
type FieldState struct {
	Name                string
	Attname             string
	Column              string
	DBColumnSet         bool // true when db_column was explicitly preserved/specified even if equal to Attname
	Type                string // Django internal type e.g. "AutoField", "CharField", "ForeignKey"
	DBType              string
	Null                bool
	Blank               bool
	PrimaryKey          bool
	AutoCreated         bool
	Unique              bool
	DBIndex             bool
	Editable            *bool // nil defaults to true
	MaxLength           int
	MaxDigits           int
	DecimalPlaces       int
	ArraySize           int
	AutoNow             bool
	AutoNowAdd          bool
	HasDefault          bool
	Default             any
	DefaultCallableName string
	HasDBDefault        bool
	DBDefaultSQL        string
	DBCollation         string
	DBComment           string
	Generated           bool
	GeneratedSQL        string
	GeneratedPersist    bool
	GeneratedExprFields []string
	BaseField           *FieldState
	CompositeFields     []string
	Choices             []orm.Choice
	Validators          []any
	VerboseName         string
	UploadTo            any
	SwappableSetting    string
	Relation            *RelationState
	ORMField            orm.Field // optional cached/source orm.Field
}

// EmptyStringsAllowed reports whether blank=True implies an empty string default without prompting.
func (f FieldState) EmptyStringsAllowed() bool {
	switch f.Type {
	case "CharField", "TextField", "SlugField", "EmailField", "URLField",
		"FileField", "FilePathField", "ImageField", "GenericIPAddressField", "Field":
		return true
	default:
		return false
	}
}

var sqlIdentRE = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// ReferencedBaseFields returns base field/attnames referenced by a GeneratedField expression or SQL.
func (f FieldState) ReferencedBaseFields() []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(name string) {
		if name == "" {
			return
		}
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}
	for _, fn := range f.GeneratedExprFields {
		add(fn)
	}
	if f.GeneratedSQL != "" {
		for _, tok := range sqlIdentRE.FindAllString(f.GeneratedSQL, -1) {
			add(tok)
		}
	}
	return out
}

// IsEditable reports whether the field is editable (defaults to true).
func (f FieldState) IsEditable() bool {
	if f.Editable == nil {
		return !f.AutoNow && !f.AutoNowAdd
	}
	return *f.Editable
}

// IsAutoField reports whether f is an auto-increment primary key field.
func (f FieldState) IsAutoField() bool {
	switch f.Type {
	case "AutoField", "BigAutoField", "SmallAutoField":
		return true
	default:
		return false
	}
}

// IsRelation reports whether f is a relational field.
func (f FieldState) IsRelation() bool {
	if f.Relation != nil {
		return true
	}
	switch f.Type {
	case "ForeignKey", "OneToOneField", "ManyToManyField", "ForeignObject":
		return true
	default:
		return false
	}
}

// IsManyToMany reports whether f is a ManyToManyField.
func (f FieldState) IsManyToMany() bool {
	if f.Type == "ManyToManyField" {
		return true
	}
	return f.Relation != nil && f.Relation.Kind == "m2m"
}

// IsConcrete reports whether f corresponds to a database column on the model's own table.
func (f FieldState) IsConcrete() bool {
	if f.IsManyToMany() {
		return false
	}
	if f.Type == "ForeignObject" || f.Type == "CompositePrimaryKey" {
		return false
	}
	return true
}

// EffectiveAttname returns the Go/Django attribute name (e.g. "author_id" for FK).
func (f FieldState) EffectiveAttname() string {
	if f.Attname != "" {
		return f.Attname
	}
	if f.Type == "ForeignKey" || f.Type == "OneToOneField" ||
		(f.Relation != nil && (f.Relation.Kind == "fk" || f.Relation.Kind == "o2o")) {
		return f.Name + "_id"
	}
	return f.Name
}

// EffectiveColumn returns the database column name for f.
func (f FieldState) EffectiveColumn() string {
	if f.Column != "" {
		return f.Column
	}
	return f.EffectiveAttname()
}

// ResolvedTargetKey resolves the target ModelKey for a relational field given the source app label.
func (f FieldState) ResolvedTargetKey(sourceApp, sourceModel string) (ModelKey, bool) {
	if f.Relation == nil {
		return ModelKey{}, false
	}
	target := f.Relation.TargetModel
	if strings.EqualFold(target, "self") {
		return NewModelKey(sourceApp, sourceModel), true
	}
	if strings.Contains(target, ".") {
		parts := strings.SplitN(target, ".", 2)
		return NewModelKey(parts[0], parts[1]), true
	}
	app := f.Relation.TargetApp
	if app == "" {
		app = sourceApp
	}
	if target == "" {
		return ModelKey{}, false
	}
	return NewModelKey(app, target), true
}

// Clone returns a deep copy of FieldState.
func (f FieldState) Clone() FieldState {
	cp := f
	if f.Editable != nil {
		v := *f.Editable
		cp.Editable = &v
	}
	if f.BaseField != nil {
		bf := f.BaseField.Clone()
		cp.BaseField = &bf
	}
	cp.CompositeFields = append([]string(nil), f.CompositeFields...)
	if len(f.GeneratedExprFields) > 0 {
		cp.GeneratedExprFields = append([]string(nil), f.GeneratedExprFields...)
	}
	if len(f.Choices) > 0 {
		cp.Choices = append([]orm.Choice(nil), f.Choices...)
	}
	if len(f.Validators) > 0 {
		cp.Validators = append([]any(nil), f.Validators...)
	}
	if f.Relation != nil {
		cp.Relation = f.Relation.Clone()
	}
	if f.ORMField != nil {
		cp.ORMField = f.ORMField.Clone()
	}
	return cp
}

// ColumnSpec converts f into a backend.ColumnSpec using state for foreign key target resolution.
func (f FieldState) ColumnSpec(state *ProjectState, model *ModelState, b backend.Backend) (backend.ColumnSpec, error) {
	if !f.IsConcrete() {
		return backend.ColumnSpec{}, dberr.NewFieldError(fmt.Sprintf("non-concrete field %q has no ColumnSpec", f.Name), nil)
	}
	if f.ORMField == nil && f.DBType == "" {
		switch f.Type {
		case "ArrayField", "HStoreField",
			"IntegerRangeField", "BigIntegerRangeField", "DecimalRangeField", "DateTimeRangeField", "DateRangeField",
			"CICharField", "CIEmailField", "CITextField", "SearchVectorField":
			if ormF, err := f.ToORMField(); err == nil {
				return ormF.ColumnSpec(nil, b)
			}
		}
	}
	colName := f.EffectiveColumn()
	spec := backend.ColumnSpec{
		Name:               colName,
		Type:               f.Type,
		DBType:             f.DBType,
		MaxLength:          f.MaxLength,
		MaxDigits:          f.MaxDigits,
		DecimalPlaces:      f.DecimalPlaces,
		Nullable:           f.Null,
		PrimaryKey:         f.PrimaryKey,
		AutoIncrement:      f.IsAutoField(),
		Unique:             f.Unique && !f.PrimaryKey,
		Collation:          f.DBCollation,
		Comment:            f.DBComment,
		GeneratedSQL:       f.GeneratedSQL,
		GeneratedPersisted: f.GeneratedPersist,
	}
	if spec.DBType == "" && b != nil && f.ORMField != nil && !f.IsRelation() {
		if ormSpec, err := f.ORMField.ColumnSpec(nil, b); err == nil && ormSpec.DBType != "" {
			spec.DBType = ormSpec.DBType
		}
	}

	if f.HasDBDefault || f.DBDefaultSQL != "" {
		spec.DBDefaultSQL = f.DBDefaultSQL
	} else if f.HasDefault {
		defVal := f.Default
		if defVal == nil && f.DefaultCallableName != "" && model != nil {
			if fn, ok := orm.GetRegisteredDefault(model.Label(), f.Name); ok {
				defVal = fn()
			} else if fn, ok := orm.GetRegisteredDefault(f.DefaultCallableName, ""); ok {
				defVal = fn()
			}
		}
		if b != nil && f.ORMField != nil {
			if prep, err := f.ORMField.GetDBPrepSave(defVal, b); err == nil {
				defVal = prep
			}
		} else if b != nil {
			defVal = adaptDefaultForBackend(f.Type, defVal, f.MaxDigits, f.DecimalPlaces, b)
		}
		spec.HasDefault = true
		spec.Default = defVal
	}

	// Resolve FK/O2O target column type & reference.
	if f.Relation != nil && (f.Relation.Kind == "fk" || f.Relation.Kind == "o2o" || f.Type == "ForeignKey" || f.Type == "OneToOneField") {
		if f.Type == "OneToOneField" || f.Relation.Kind == "o2o" {
			spec.Unique = !f.PrimaryKey
		}
		spec.Type = "IntegerField"
		if model != nil && state != nil {
			if targetKey, ok := f.ResolvedTargetKey(model.AppLabel, model.Name); ok {
				if targetModel, found := state.Models[targetKey]; found {
					var targetField *FieldState
					if f.Relation.ToField != "" {
						targetField, _ = targetModel.GetField(f.Relation.ToField)
					} else if len(f.Relation.ToFields) > 0 {
						targetField, _ = targetModel.GetField(f.Relation.ToFields[0])
					} else {
						targetField = targetModel.PrimaryKeyField()
					}
					if targetField != nil {
						spec.Type = relTargetColumnType(targetField.Type)
						spec.MaxLength = targetField.MaxLength
						spec.MaxDigits = targetField.MaxDigits
						spec.DecimalPlaces = targetField.DecimalPlaces
						onDel := f.Relation.OnDelete
						if onDel == "" {
							onDel = types.CASCADE
						}
						spec.References = &backend.ForeignKeySpec{
							ToTable:          targetModel.EffectiveDBTable(),
							ToColumn:         targetField.EffectiveColumn(),
							OnDelete:         onDel,
							CreateConstraint: f.Relation.HasDBConstraint(),
						}
					}
				}
			}
		}
	}

	return spec, nil
}

func relTargetColumnType(internalType string) string {
	switch internalType {
	case "AutoField":
		return "IntegerField"
	case "BigAutoField":
		return "BigIntegerField"
	case "SmallAutoField":
		return "SmallIntegerField"
	case "":
		return "IntegerField"
	default:
		return internalType
	}
}

func adaptDefaultForBackend(fieldType string, val any, maxDigits, decimalPlaces int, b backend.Backend) any {
	if val == nil || b == nil {
		return val
	}
	ops := b.Operations()
	switch v := val.(type) {
	case types.Date:
		if a, err := ops.AdaptDateValue(v); err == nil {
			return a
		}
	case types.Time:
		if a, err := ops.AdaptTimeValue(v); err == nil {
			return a
		}
	case types.Duration:
		if a, err := ops.AdaptDurationValue(v); err == nil {
			return a
		}
	case types.UUID:
		if a, err := ops.AdaptUUIDValue(v); err == nil {
			return a
		}
	case types.Decimal:
		if a, err := ops.AdaptDecimalValue(v, maxDigits, decimalPlaces); err == nil {
			return a
		}
	}
	_ = fieldType
	return val
}

// DeconstructMap returns a canonical map representation of FieldState for comparison and Deconstruct.
func (f FieldState) DeconstructMap(ignoreNameAndTarget bool) map[string]any {
	m := map[string]any{
		"type": f.Type,
	}
	if !ignoreNameAndTarget {
		m["name"] = f.Name
		if col := f.EffectiveColumn(); col != f.EffectiveAttname() {
			m["db_column"] = col
		}
	} else if f.Column != "" && f.Column != f.EffectiveAttname() {
		m["db_column"] = f.Column
	}
	if f.DBType != "" {
		m["db_type"] = f.DBType
	}
	if f.Null {
		m["null"] = true
	}
	if f.Blank {
		m["blank"] = true
	}
	if f.PrimaryKey {
		m["primary_key"] = true
	}
	if f.Unique && f.Type != "OneToOneField" && !f.PrimaryKey {
		m["unique"] = true
	}
	if f.DBIndex && f.Type != "ForeignKey" && f.Type != "OneToOneField" {
		m["db_index"] = true
	}
	if f.Type == "ForeignKey" && !f.DBIndex {
		m["db_index"] = false
	}
	if f.MaxLength > 0 {
		m["max_length"] = f.MaxLength
	}
	if f.MaxDigits > 0 {
		m["max_digits"] = f.MaxDigits
	}
	if f.DecimalPlaces > 0 {
		m["decimal_places"] = f.DecimalPlaces
	}
	if f.ArraySize > 0 {
		m["array_size"] = f.ArraySize
	}
	if f.AutoNow {
		m["auto_now"] = true
	}
	if f.AutoNowAdd {
		m["auto_now_add"] = true
	}
	if f.Editable != nil && *f.Editable != (!f.AutoNow && !f.AutoNowAdd) {
		m["editable"] = *f.Editable
	}
	if f.HasDefault {
		m["has_default"] = true
		m["default"] = DeepDeconstruct(f.Default)
		if f.DefaultCallableName != "" {
			m["default_callable"] = f.DefaultCallableName
		}
	}
	if f.HasDBDefault || f.DBDefaultSQL != "" {
		m["db_default"] = f.DBDefaultSQL
	}
	if f.DBCollation != "" {
		m["db_collation"] = f.DBCollation
	}
	if f.DBComment != "" {
		m["db_comment"] = f.DBComment
	}
	if f.Generated {
		m["generated"] = true
		m["generated_sql"] = f.GeneratedSQL
		m["generated_persist"] = f.GeneratedPersist
		if len(f.GeneratedExprFields) > 0 {
			m["generated_expr_fields"] = append([]string(nil), f.GeneratedExprFields...)
		}
	}
	if len(f.CompositeFields) > 0 {
		m["composite_fields"] = append([]string(nil), f.CompositeFields...)
	}
	if len(f.Choices) > 0 {
		m["choices"] = f.Choices
	}
	if len(f.Validators) > 0 {
		m["validators"] = DeepDeconstruct(f.Validators)
	}
	if f.UploadTo != nil {
		m["upload_to"] = DeepDeconstruct(f.UploadTo)
	}
	if f.Relation != nil {
		relMap := map[string]any{
			"kind":          f.Relation.Kind,
			"on_delete":     string(f.Relation.OnDelete),
			"db_constraint": f.Relation.HasDBConstraint(),
		}
		if !ignoreNameAndTarget {
			relMap["to"] = normalizeRelationTargetString(f.Relation)
		}
		if f.Relation.ToField != "" {
			relMap["to_field"] = f.Relation.ToField
		}
		if len(f.Relation.ToFields) > 0 {
			relMap["to_fields"] = f.Relation.ToFields
		}
		if len(f.Relation.FromFields) > 0 {
			relMap["from_fields"] = f.Relation.FromFields
		}
		if f.Relation.RelatedName != "" {
			relMap["related_name"] = f.Relation.RelatedName
		}
		if f.Relation.RelatedQueryName != "" {
			relMap["related_query_name"] = f.Relation.RelatedQueryName
		}
		if f.Relation.ParentLink {
			relMap["parent_link"] = true
		}
		if f.Relation.Through != "" {
			relMap["through"] = strings.ToLower(f.Relation.Through)
		}
		if f.Relation.ThroughFields != [2]string{} {
			relMap["through_fields"] = f.Relation.ThroughFields
		}
		if f.Relation.DBTable != "" {
			relMap["db_table"] = f.Relation.DBTable
		}
		if f.Relation.Kind == "m2m" {
			relMap["symmetrical"] = f.Relation.IsSymmetrical()
		}
		m["relation"] = relMap
	}
	return m
}

func normalizeRelationTargetString(r *RelationState) string {
	if r == nil {
		return ""
	}
	t := r.TargetModel
	if strings.EqualFold(t, "self") {
		return "self"
	}
	if strings.Contains(t, ".") {
		return strings.ToLower(t)
	}
	if r.TargetApp != "" {
		return strings.ToLower(r.TargetApp + "." + t)
	}
	return strings.ToLower(t)
}

// Equal reports whether two FieldStates are identical in structure.
func (f FieldState) Equal(other FieldState) bool {
	return reflect.DeepEqual(f.DeconstructMap(false), other.DeconstructMap(false))
}

// EqualIgnoreNameAndTarget reports whether two FieldStates match ignoring field name and relation target.
func (f FieldState) EqualIgnoreNameAndTarget(other FieldState) bool {
	return reflect.DeepEqual(f.DeconstructMap(true), other.DeconstructMap(true))
}

// ToORMField builds an orm.Field from f.
func (f FieldState) ToORMField() (orm.Field, error) {
	if f.ORMField != nil {
		return f.ORMField.Clone(), nil
	}
	opts := f.buildORMFieldOptions()
	switch f.Type {
	case "AutoField":
		return orm.NewAutoField(f.Name, opts...), nil
	case "BigAutoField":
		return orm.NewBigAutoField(f.Name, opts...), nil
	case "SmallAutoField":
		return orm.NewSmallAutoField(f.Name, opts...), nil
	case "IntegerField":
		return orm.NewIntegerField(f.Name, opts...), nil
	case "BigIntegerField":
		return orm.NewBigIntegerField(f.Name, opts...), nil
	case "SmallIntegerField":
		return orm.NewSmallIntegerField(f.Name, opts...), nil
	case "PositiveIntegerField":
		return orm.NewPositiveIntegerField(f.Name, opts...), nil
	case "PositiveBigIntegerField":
		return orm.NewPositiveBigIntegerField(f.Name, opts...), nil
	case "PositiveSmallIntegerField":
		return orm.NewPositiveSmallIntegerField(f.Name, opts...), nil
	case "CharField":
		return orm.NewCharField(f.Name, opts...), nil
	case "TextField":
		return orm.NewTextField(f.Name, opts...), nil
	case "SlugField":
		return orm.NewSlugField(f.Name, opts...), nil
	case "EmailField":
		return orm.NewEmailField(f.Name, opts...), nil
	case "URLField":
		return orm.NewURLField(f.Name, opts...), nil
	case "FileField":
		return orm.NewFileField(f.Name, opts...), nil
	case "ImageField":
		return orm.NewImageField(f.Name, opts...), nil
	case "FilePathField":
		return orm.NewFilePathField(f.Name, opts...), nil
	case "FloatField":
		return orm.NewFloatField(f.Name, opts...), nil
	case "DecimalField":
		return orm.NewDecimalField(f.Name, f.MaxDigits, f.DecimalPlaces, opts...), nil
	case "BooleanField":
		return orm.NewBooleanField(f.Name, opts...), nil
	case "DateField":
		return orm.NewDateField(f.Name, opts...), nil
	case "DateTimeField":
		return orm.NewDateTimeField(f.Name, opts...), nil
	case "TimeField":
		return orm.NewTimeField(f.Name, opts...), nil
	case "DurationField":
		return orm.NewDurationField(f.Name, opts...), nil
	case "BinaryField":
		return orm.NewBinaryField(f.Name, opts...), nil
	case "UUIDField":
		return orm.NewUUIDField(f.Name, opts...), nil
	case "JSONField":
		return orm.NewJSONField(f.Name, opts...), nil
	case "GenericIPAddressField", "IPAddressField":
		return orm.NewGenericIPAddressField(f.Name, opts...), nil
	case "GeneratedField":
		var output orm.Field = orm.NewTextField(f.Name)
		if f.BaseField != nil {
			if bf, err := f.BaseField.ToORMField(); err == nil {
				output = bf
			}
		}
		return orm.NewGeneratedField(f.Name, orm.NewRawSQL(f.GeneratedSQL, nil), output, f.GeneratedPersist, opts...), nil
	case "ArrayField":
		var elem orm.Field = orm.NewTextField(f.Name)
		if f.BaseField != nil {
			if bf, err := f.BaseField.ToORMField(); err == nil {
				elem = bf
			}
		}
		return orm.NewArrayField(f.Name, elem, opts...), nil
	case "ForeignKey":
		relOpts := f.buildORMRelationOptions(opts)
		target := ""
		if f.Relation != nil {
			target = f.relationTargetForORM()
		}
		return orm.NewForeignKey(f.Name, target, relOpts...), nil
	case "OneToOneField":
		relOpts := f.buildORMRelationOptions(opts)
		target := ""
		if f.Relation != nil {
			target = f.relationTargetForORM()
		}
		return orm.NewOneToOneField(f.Name, target, relOpts...), nil
	case "ManyToManyField":
		relOpts := f.buildORMRelationOptions(opts)
		target := ""
		if f.Relation != nil {
			target = f.relationTargetForORM()
		}
		return orm.NewManyToManyField(f.Name, target, relOpts...), nil
	case "ForeignObject":
		relOpts := f.buildORMRelationOptions(opts)
		var fromFields, toFields []string
		target := ""
		if f.Relation != nil {
			target = f.relationTargetForORM()
			fromFields = f.Relation.FromFields
			toFields = f.Relation.ToFields
		}
		return orm.NewForeignObject(f.Name, target, fromFields, toFields, relOpts...), nil
	default:
		// Fallback to CharField or TextField when an unknown custom internal type is supplied.
		if f.MaxLength > 0 {
			return orm.NewCharField(f.Name, opts...), nil
		}
		return orm.NewTextField(f.Name, opts...), nil
	}
}

func (f FieldState) relationTargetForORM() string {
	if f.Relation == nil {
		return ""
	}
	if strings.EqualFold(f.Relation.TargetModel, "self") {
		return "self"
	}
	if strings.Contains(f.Relation.TargetModel, ".") || f.Relation.TargetApp == "" {
		return f.Relation.TargetModel
	}
	return f.Relation.TargetApp + "." + f.Relation.TargetModel
}

func (f FieldState) buildORMFieldOptions() []orm.FieldOption {
	var opts []orm.FieldOption
	if f.Attname != "" {
		opts = append(opts, orm.WithAttname(f.Attname))
	}
	if f.Column != "" {
		opts = append(opts, orm.WithColumn(f.Column))
	}
	if f.PrimaryKey {
		opts = append(opts, orm.WithPrimaryKey())
	}
	if f.AutoCreated {
		opts = append(opts, orm.WithAutoCreated())
	}
	if f.Null {
		opts = append(opts, orm.WithNull())
	}
	if f.Blank {
		opts = append(opts, orm.WithBlank())
	}
	if f.Unique {
		opts = append(opts, orm.WithUnique())
	}
	if f.DBIndex {
		opts = append(opts, orm.WithDBIndex())
	}
	if f.Editable != nil {
		opts = append(opts, orm.WithEditable(*f.Editable))
	}
	if f.HasDefault {
		opts = append(opts, orm.WithDefault(f.Default))
	}
	if f.HasDBDefault || f.DBDefaultSQL != "" {
		opts = append(opts, orm.WithDBDefault(f.DBDefaultSQL))
	}
	if f.DBCollation != "" {
		opts = append(opts, orm.WithCollation(f.DBCollation))
	}
	if f.DBComment != "" {
		opts = append(opts, orm.WithComment(f.DBComment))
	}
	if f.MaxLength > 0 {
		opts = append(opts, orm.WithMaxLength(f.MaxLength))
	}
	if f.MaxDigits > 0 {
		opts = append(opts, orm.WithMaxDigits(f.MaxDigits))
	}
	if f.DecimalPlaces > 0 {
		opts = append(opts, orm.WithDecimalPlaces(f.DecimalPlaces))
	}
	if f.ArraySize > 0 {
		opts = append(opts, orm.WithArraySize(f.ArraySize))
	}
	if f.AutoNow {
		opts = append(opts, orm.WithAutoNow())
	}
	if f.AutoNowAdd {
		opts = append(opts, orm.WithAutoNowAdd())
	}
	if len(f.Choices) > 0 {
		opts = append(opts, orm.WithChoices(f.Choices...))
	}
	return opts
}

func (f FieldState) buildORMRelationOptions(fieldOpts []orm.FieldOption) []orm.RelationOption {
	var relOpts []orm.RelationOption
	for _, opt := range fieldOpts {
		relOpts = append(relOpts, orm.WithRelFieldOption(opt))
	}
	if f.Relation == nil {
		return relOpts
	}
	r := f.Relation
	if r.OnDelete != "" {
		if r.OnDelete == types.SET {
			relOpts = append(relOpts, orm.WithOnDeleteSet(r.OnDeleteSetVal))
		} else {
			relOpts = append(relOpts, orm.WithOnDelete(r.OnDelete))
		}
	}
	if r.ToField != "" {
		relOpts = append(relOpts, orm.WithToField(r.ToField))
	}
	if r.RelatedName != "" {
		relOpts = append(relOpts, orm.WithRelatedName(r.RelatedName))
	}
	if r.RelatedQueryName != "" {
		relOpts = append(relOpts, orm.WithRelatedQueryName(r.RelatedQueryName))
	}
	relOpts = append(relOpts, orm.WithDBConstraint(r.HasDBConstraint()))
	if r.ParentLink {
		relOpts = append(relOpts, orm.WithParentLink())
	}
	if r.Through != "" {
		relOpts = append(relOpts, orm.WithThrough(r.Through))
	}
	if r.ThroughFields != [2]string{} {
		relOpts = append(relOpts, orm.WithThroughFields(r.ThroughFields[0], r.ThroughFields[1]))
	}
	if r.Symmetrical != nil {
		relOpts = append(relOpts, orm.WithSymmetrical(*r.Symmetrical))
	}
	if r.DBTable != "" {
		relOpts = append(relOpts, orm.WithM2MDBTable(r.DBTable))
	}
	return relOpts
}

// FieldStateFromColumnSpec converts a backend.ColumnSpec into a FieldState.
func FieldStateFromColumnSpec(col backend.ColumnSpec) FieldState {
	fs := FieldState{
		Name:             col.Name,
		Attname:          col.Name,
		Column:           col.Name,
		Type:             col.Type,
		DBType:           col.DBType,
		MaxLength:        col.MaxLength,
		MaxDigits:        col.MaxDigits,
		DecimalPlaces:    col.DecimalPlaces,
		Null:             col.Nullable,
		PrimaryKey:       col.PrimaryKey,
		Unique:           col.Unique,
		HasDefault:       col.HasDefault,
		Default:          col.Default,
		HasDBDefault:     col.DBDefaultSQL != "",
		DBDefaultSQL:     col.DBDefaultSQL,
		DBCollation:      col.Collation,
		DBComment:        col.Comment,
		Generated:        col.GeneratedSQL != "",
		GeneratedSQL:     col.GeneratedSQL,
		GeneratedPersist: col.GeneratedPersisted,
	}
	if col.References != nil {
		fs.Type = "ForeignKey"
		dbConstraint := col.References.CreateConstraint
		fs.Relation = &RelationState{
			Kind:         "fk",
			TargetModel:  col.References.ToTable,
			ToField:      col.References.ToColumn,
			OnDelete:     col.References.OnDelete,
			DBConstraint: &dbConstraint,
		}
	}
	return fs
}

// FieldStateFromORM converts an orm.Field into a FieldState.
func FieldStateFromORM(f orm.Field) FieldState {
	fs := FieldState{
		Name:         f.Name(),
		Attname:      f.Attname(),
		Column:       f.Column(),
		Type:         f.InternalType(),
		Null:         f.IsNull(),
		Blank:        f.IsBlank(),
		PrimaryKey:   f.IsPrimaryKey(),
		AutoCreated:  f.IsAutoCreated(),
		Unique:       f.IsUnique(),
		DBIndex:      f.IsDBIndex(),
		Editable:     Bool(f.IsEditable()),
		HasDefault:   f.HasDefault(),
		HasDBDefault: f.HasDBDefault(),
		DBDefaultSQL: f.DBDefaultSQL(),
		Generated:    f.IsGenerated(),
		ORMField:     f.Clone(),
	}
	if f.HasDefault() {
		fs.Default = f.GetDefault()
	}

	if spec, err := f.ColumnSpec(nil, nil); err == nil {
		fs.MaxLength = spec.MaxLength
		fs.MaxDigits = spec.MaxDigits
		fs.DecimalPlaces = spec.DecimalPlaces
		fs.DBCollation = spec.Collation
		fs.DBComment = spec.Comment
		fs.GeneratedSQL = spec.GeneratedSQL
		fs.GeneratedPersist = spec.GeneratedPersisted
	}

	switch rf := f.(type) {
	case *orm.ForeignKey:
		dbCon := rf.DBConstraint
		target := rf.TargetModel
		targetApp := ""
		if rf.TargetMeta != nil {
			target = rf.TargetMeta.Label()
			targetApp = rf.TargetMeta.AppLabel
		} else if parts := strings.SplitN(target, ".", 2); len(parts) == 2 {
			targetApp = parts[0]
		}
		fs.Relation = &RelationState{
			Kind:             "fk",
			TargetApp:        targetApp,
			TargetModel:      target,
			ToField:          rf.ToField,
			OnDelete:         rf.OnDelete,
			OnDeleteSetVal:   rf.OnDeleteSetVal,
			RelatedName:      rf.RelatedName,
			RelatedQueryName: rf.RelatedQueryName,
			DBConstraint:     &dbCon,
			ParentLink:       rf.ParentLink,
		}
		fs.DBCollation = rf.DBCollation
		fs.DBComment = rf.DBComment
	case *orm.OneToOneField:
		dbCon := rf.DBConstraint
		target := rf.TargetModel
		targetApp := ""
		if rf.TargetMeta != nil {
			target = rf.TargetMeta.Label()
			targetApp = rf.TargetMeta.AppLabel
		} else if parts := strings.SplitN(target, ".", 2); len(parts) == 2 {
			targetApp = parts[0]
		}
		fs.Relation = &RelationState{
			Kind:             "o2o",
			TargetApp:        targetApp,
			TargetModel:      target,
			ToField:          rf.ToField,
			OnDelete:         rf.OnDelete,
			OnDeleteSetVal:   rf.OnDeleteSetVal,
			RelatedName:      rf.RelatedName,
			RelatedQueryName: rf.RelatedQueryName,
			DBConstraint:     &dbCon,
			ParentLink:       rf.ParentLink,
		}
		fs.DBCollation = rf.DBCollation
		fs.DBComment = rf.DBComment
	case *orm.ManyToManyField:
		dbCon := rf.DBConstraint
		sym := rf.Symmetrical
		target := rf.TargetModel
		targetApp := ""
		if rf.TargetMeta != nil {
			target = rf.TargetMeta.Label()
			targetApp = rf.TargetMeta.AppLabel
		} else if parts := strings.SplitN(target, ".", 2); len(parts) == 2 {
			targetApp = parts[0]
		}
		through := rf.ThroughModel
		if through == "" && rf.Through != nil && !rf.Through.AutoCreated {
			through = rf.Through.Label()
		}
		fs.Relation = &RelationState{
			Kind:             "m2m",
			TargetApp:        targetApp,
			TargetModel:      target,
			RelatedName:      rf.RelatedName,
			RelatedQueryName: rf.RelatedQueryName,
			DBConstraint:     &dbCon,
			Through:          through,
			ThroughFields:    rf.ThroughFields,
			Symmetrical:      &sym,
			DBTable:          rf.DBTable,
		}
	case *orm.ForeignObject:
		dbCon := rf.DBConstraint
		target := rf.TargetModel
		targetApp := ""
		if rf.TargetMeta != nil {
			target = rf.TargetMeta.Label()
			targetApp = rf.TargetMeta.AppLabel
		}
		fs.Relation = &RelationState{
			Kind:         "fk",
			TargetApp:    targetApp,
			TargetModel:  target,
			FromFields:   append([]string(nil), rf.FromFields...),
			ToFields:     append([]string(nil), rf.ToFields...),
			OnDelete:     rf.OnDelete,
			DBConstraint: &dbCon,
		}
	case *orm.DateField:
		fs.AutoNow = rf.AutoNow
		fs.AutoNowAdd = rf.AutoNowAdd
	case *orm.DateTimeField:
		fs.AutoNow = rf.AutoNow
		fs.AutoNowAdd = rf.AutoNowAdd
	case *orm.TimeField:
		fs.AutoNow = rf.AutoNow
		fs.AutoNowAdd = rf.AutoNowAdd
	case *orm.ArrayField:
		fs.ArraySize = rf.ArraySize
		if rf.BaseFieldElem != nil {
			bf := FieldStateFromORM(rf.BaseFieldElem)
			fs.BaseField = &bf
		}
	case *orm.GeneratedField:
		fs.Generated = true
		fs.GeneratedPersist = rf.DBPersist
		if rf.OutputField != nil {
			bf := FieldStateFromORM(rf.OutputField)
			fs.BaseField = &bf
		}
	}
	return fs
}

// FieldStateFromIR converts an ir.FieldIR into a FieldState.
func FieldStateFromIR(f ir.FieldIR) FieldState {
	typ := f.InternalType
	if typ == "" {
		typ = f.FieldClass
	}
	editable := f.Editable
	fs := FieldState{
		Name:                f.Name,
		Attname:             f.Attname,
		Column:              f.Column,
		Type:                typ,
		Null:                f.Null,
		Blank:               f.Blank,
		PrimaryKey:          f.PrimaryKey,
		AutoCreated:         f.AutoCreated,
		Unique:              f.Unique,
		DBIndex:             f.DBIndex,
		Editable:            &editable,
		AutoNow:             f.AutoNow,
		AutoNowAdd:          f.AutoNowAdd,
		HasDefault:          f.HasDefault,
		DefaultCallableName: f.DefaultCallableName,
		HasDBDefault:        f.HasDBDefault,
		DBDefaultSQL:        f.DBDefaultSQL,
		DBCollation:         f.DBCollation,
		DBComment:           f.DBComment,
		Generated:           f.Generated,
		GeneratedSQL:        f.GeneratedSQL,
		GeneratedPersist:    f.GeneratedPersist,
	}
	if f.MaxLength != nil {
		fs.MaxLength = *f.MaxLength
	}
	if f.MaxDigits != nil {
		fs.MaxDigits = *f.MaxDigits
	}
	if f.DecimalPlaces != nil {
		fs.DecimalPlaces = *f.DecimalPlaces
	}
	if f.ArraySize != nil {
		fs.ArraySize = *f.ArraySize
	}
	if f.Default != nil {
		fs.Default = decodeDefaultIR(f.Default)
	}
	if f.BaseField != nil {
		bf := FieldStateFromIR(*f.BaseField)
		fs.BaseField = &bf
	}
	for _, c := range f.Choices {
		fs.Choices = append(fs.Choices, orm.Choice{
			Value: c.Value,
			Label: c.Label,
			Group: c.Group,
		})
	}
	if f.Relation != nil {
		dbCon := f.Relation.DBConstraint
		sym := f.Relation.Symmetrical
		target := f.Relation.TargetModel
		if f.Relation.TargetApp != "" && target != "" && !strings.Contains(target, ".") && !strings.EqualFold(target, "self") {
			target = f.Relation.TargetApp + "." + target
		}
		through := ""
		if f.Relation.ThroughModel != "" {
			if f.Relation.ThroughApp != "" && !strings.Contains(f.Relation.ThroughModel, ".") {
				through = f.Relation.ThroughApp + "." + f.Relation.ThroughModel
			} else {
				through = f.Relation.ThroughModel
			}
		}
		var throughFields [2]string
		if len(f.Relation.ThroughFields) >= 2 {
			throughFields[0] = f.Relation.ThroughFields[0]
			throughFields[1] = f.Relation.ThroughFields[1]
		}
		rs := &RelationState{
			Kind:             f.Relation.Kind,
			TargetApp:        f.Relation.TargetApp,
			TargetModel:      target,
			ToFields:         append([]string(nil), f.Relation.ToFields...),
			FromFields:       append([]string(nil), f.Relation.FromFields...),
			OnDelete:         parseOnDeleteString(f.Relation.OnDelete),
			RelatedName:      f.Relation.RelatedName,
			RelatedQueryName: f.Relation.RelatedQueryName,
			DBConstraint:     &dbCon,
			ParentLink:       f.Relation.ParentLink,
			Through:          through,
			ThroughFields:    throughFields,
			Symmetrical:      &sym,
		}
		if len(rs.ToFields) > 0 {
			rs.ToField = rs.ToFields[0]
		}
		fs.Relation = rs
	}
	return fs
}

func decodeDefaultIR(d *ir.DefaultIR) any {
	if d == nil {
		return nil
	}
	switch d.Kind {
	case "int":
		switch v := d.Value.(type) {
		case float64:
			return int64(v)
		case json.Number:
			if i, err := v.Int64(); err == nil {
				return i
			}
		}
	case "decimal":
		if s, ok := d.Value.(string); ok {
			if dec, err := types.ParseDecimal(s); err == nil {
				return dec
			}
		}
	case "uuid":
		if s, ok := d.Value.(string); ok {
			if u, err := types.ParseUUID(s); err == nil {
				return u
			}
		}
	}
	return d.Value
}

func parseOnDeleteString(s string) types.OnDelete {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "CASCADE":
		return types.CASCADE
	case "PROTECT":
		return types.PROTECT
	case "RESTRICT":
		return types.RESTRICT
	case "SET_NULL":
		return types.SET_NULL
	case "SET_DEFAULT":
		return types.SET_DEFAULT
	case "DO_NOTHING":
		return types.DO_NOTHING
	case "SET":
		return types.SET
	default:
		return types.CASCADE
	}
}

// IndexState represents a model Meta.indexes entry in migration state.
type IndexState struct {
	Name         string
	Fields       []string
	Columns      []string
	Orders       []string
	Unique       bool
	ConditionSQL string
	Condition    *orm.QNode
	Expressions  []string
	Include      []string
	Type         string
	OpClasses    []string
	With         []string
	Tablespace   string
}

// Clone returns a deep copy of IndexState.
func (idx IndexState) Clone() IndexState {
	cp := idx
	cp.Fields = append([]string(nil), idx.Fields...)
	cp.Columns = append([]string(nil), idx.Columns...)
	cp.Orders = append([]string(nil), idx.Orders...)
	cp.Expressions = append([]string(nil), idx.Expressions...)
	cp.Include = append([]string(nil), idx.Include...)
	cp.OpClasses = append([]string(nil), idx.OpClasses...)
	cp.With = append([]string(nil), idx.With...)
	return cp
}

// Equal reports whether two IndexStates are structurally equal.
func (idx IndexState) Equal(other IndexState) bool {
	return idx.Name == other.Name &&
		reflect.DeepEqual(idx.Fields, other.Fields) &&
		reflect.DeepEqual(idx.Columns, other.Columns) &&
		reflect.DeepEqual(idx.Orders, other.Orders) &&
		idx.Unique == other.Unique &&
		idx.ConditionSQL == other.ConditionSQL &&
		reflect.DeepEqual(idx.Expressions, other.Expressions) &&
		reflect.DeepEqual(idx.Include, other.Include) &&
		idx.Type == other.Type &&
		reflect.DeepEqual(idx.OpClasses, other.OpClasses) &&
		reflect.DeepEqual(idx.With, other.With) &&
		idx.Tablespace == other.Tablespace
}

// EqualIgnoreName reports whether two IndexStates represent the same index definition regardless of name.
func (idx IndexState) EqualIgnoreName(other IndexState) bool {
	a := idx.Clone()
	b := other.Clone()
	a.Name = ""
	b.Name = ""
	return a.Equal(b)
}

// ToIndexSpec converts IndexState into a backend.IndexSpec for DDL execution.
func (idx IndexState) ToIndexSpec(model *ModelState, b backend.Backend) (backend.IndexSpec, error) {
	tableName := ""
	if model != nil {
		tableName = model.EffectiveDBTable()
	}
	spec := backend.IndexSpec{
		Name:        idx.Name,
		Table:       tableName,
		Columns:     append([]string(nil), idx.Columns...),
		Orders:      append([]string(nil), idx.Orders...),
		Unique:      idx.Unique,
		Where:       idx.ConditionSQL,
		Expressions: append([]string(nil), idx.Expressions...),
		Type:        idx.Type,
		OpClasses:   append([]string(nil), idx.OpClasses...),
		With:        append([]string(nil), idx.With...),
		Tablespace:  idx.Tablespace,
	}

	if len(spec.Columns) == 0 && len(idx.Fields) > 0 {
		for _, fspec := range idx.Fields {
			desc := strings.HasPrefix(fspec, "-")
			fname := strings.TrimPrefix(fspec, "-")
			col := fname
			if model != nil {
				if fs, ok := model.GetField(fname); ok {
					col = fs.EffectiveColumn()
				}
			}
			spec.Columns = append(spec.Columns, col)
			if desc {
				spec.Orders = append(spec.Orders, "DESC")
			} else {
				spec.Orders = append(spec.Orders, "ASC")
			}
		}
	}
	for _, inc := range idx.Include {
		col := inc
		if model != nil {
			if fs, ok := model.GetField(inc); ok {
				col = fs.EffectiveColumn()
			}
		}
		spec.Include = append(spec.Include, col)
	}
	if spec.Where == "" && idx.Condition != nil && model != nil && b != nil {
		if m, err := model.ToORMModelMeta(nil); err == nil {
			if wSQL, err := orm.CompileDDLWhere(b, m, idx.Condition); err == nil {
				spec.Where = wSQL
			} else {
				return spec, err
			}
		}
	}
	if spec.Name == "" && tableName != "" && len(spec.Columns) > 0 {
		spec.Name = defaultIndexName(tableName, spec.Columns, spec.Orders, b)
	}
	return spec, nil
}

func defaultIndexName(tableName string, cols, orders []string, b backend.Backend) string {
	colWithOrder := make([]string, 0, len(cols))
	for i, c := range cols {
		if i < len(orders) && strings.EqualFold(orders[i], "DESC") {
			colWithOrder = append(colWithOrder, "-"+c)
		} else {
			colWithOrder = append(colWithOrder, c)
		}
	}
	hashParts := append([]string{tableName}, colWithOrder...)
	hashParts = append(hashParts, "idx")
	digest := backend.NamesDigestLen(6, hashParts...)

	tPart := tableName
	if len(tPart) > 11 {
		tPart = tPart[:11]
	}
	cPart := cols[0]
	if len(cPart) > 7 {
		cPart = cPart[:7]
	}
	name := fmt.Sprintf("%s_%s_%s_idx", tPart, cPart, digest)
	if len(name) > 0 && (name[0] == '_' || unicode.IsDigit(rune(name[0]))) {
		name = "D" + name[1:]
	}
	return truncateName(b, name)
}

func truncateName(b backend.Backend, name string) string {
	if b != nil {
		if maxLen := b.Operations().MaxNameLength(); maxLen > 0 {
			return b.Operations().TruncateName(name, maxLen)
		}
	}
	return name
}

// IndexStateFromSpec converts a backend.IndexSpec to IndexState.
func IndexStateFromSpec(spec backend.IndexSpec) IndexState {
	return IndexState{
		Name:         spec.Name,
		Columns:      append([]string(nil), spec.Columns...),
		Orders:       append([]string(nil), spec.Orders...),
		Unique:       spec.Unique,
		ConditionSQL: spec.Where,
		Expressions:  append([]string(nil), spec.Expressions...),
		Include:      append([]string(nil), spec.Include...),
		Type:         spec.Type,
		OpClasses:    append([]string(nil), spec.OpClasses...),
		Tablespace:   spec.Tablespace,
	}
}

// IndexStateFromORM converts an orm.IndexDef to IndexState.
func IndexStateFromORM(idx orm.IndexDef) IndexState {
	return IndexState{
		Name:        idx.Name,
		Fields:      append([]string(nil), idx.Fields...),
		Unique:      idx.Unique,
		Condition:   idx.Condition,
		Include:     append([]string(nil), idx.Include...),
		Type:        idx.Type,
		OpClasses:   append([]string(nil), idx.OpClasses...),
		With:        append([]string(nil), idx.With...),
		Tablespace:  idx.DBTablespace,
	}
}

// IndexStateFromIR converts an ir.IndexIR to IndexState.
func IndexStateFromIR(idx ir.IndexIR) IndexState {
	return IndexState{
		Name:         idx.Name,
		Fields:       append([]string(nil), idx.Fields...),
		Expressions:  append([]string(nil), idx.Expressions...),
		ConditionSQL: idx.ConditionSQL,
		Include:      append([]string(nil), idx.Include...),
		OpClasses:    append([]string(nil), idx.Opclasses...),
		Tablespace:   idx.DBTablespace,
	}
}

// ConstraintState represents a model Meta.constraints entry in migration state.
type ConstraintState struct {
	Name                  string
	Kind                  backend.ConstraintType
	Fields                []string
	Columns               []string
	CheckSQL              string
	Check                 *orm.QNode
	Condition             *orm.QNode
	ConditionSQL          string
	Expressions           []string
	Deferrable            backend.DeferrableMode
	NullsDistinct         *bool
	Include               []string
	OpClasses             []string
	ForeignKey            *backend.ForeignKeySpec
	ViolationErrorCode    string
	ViolationErrorMessage string
}

// Clone returns a deep copy of ConstraintState.
func (c ConstraintState) Clone() ConstraintState {
	cp := c
	cp.Fields = append([]string(nil), c.Fields...)
	cp.Columns = append([]string(nil), c.Columns...)
	cp.Expressions = append([]string(nil), c.Expressions...)
	cp.Include = append([]string(nil), c.Include...)
	cp.OpClasses = append([]string(nil), c.OpClasses...)
	if c.NullsDistinct != nil {
		v := *c.NullsDistinct
		cp.NullsDistinct = &v
	}
	if c.ForeignKey != nil {
		fk := *c.ForeignKey
		cp.ForeignKey = &fk
	}
	return cp
}

// Equal reports whether two ConstraintStates are structurally equal.
func (c ConstraintState) Equal(other ConstraintState) bool {
	return c.Name == other.Name &&
		c.Kind == other.Kind &&
		reflect.DeepEqual(c.Fields, other.Fields) &&
		reflect.DeepEqual(c.Columns, other.Columns) &&
		c.CheckSQL == other.CheckSQL &&
		qNodeEqual(c.Check, other.Check) &&
		qNodeEqual(c.Condition, other.Condition) &&
		c.ConditionSQL == other.ConditionSQL &&
		reflect.DeepEqual(c.Expressions, other.Expressions) &&
		c.Deferrable == other.Deferrable &&
		reflect.DeepEqual(c.NullsDistinct, other.NullsDistinct) &&
		reflect.DeepEqual(c.Include, other.Include) &&
		reflect.DeepEqual(c.OpClasses, other.OpClasses) &&
		reflect.DeepEqual(c.ForeignKey, other.ForeignKey) &&
		c.ViolationErrorCode == other.ViolationErrorCode &&
		c.ViolationErrorMessage == other.ViolationErrorMessage
}

func qNodeEqual(a, b *orm.QNode) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Connector != b.Connector || a.Negated != b.Negated || len(a.Children) != len(b.Children) {
		return false
	}
	for i := range a.Children {
		ca, cb := a.Children[i], b.Children[i]
		na, oka := ca.(*orm.QNode)
		nb, okb := cb.(*orm.QNode)
		if oka || okb {
			if !oka || !okb || !qNodeEqual(na, nb) {
				return false
			}
			continue
		}
		pa, okpa := ca.(orm.Predicate)
		pb, okpb := cb.(orm.Predicate)
		if okpa && okpb {
			if pa.Path != pb.Path || !reflect.DeepEqual(DeepDeconstruct(pa.Value), DeepDeconstruct(pb.Value)) {
				return false
			}
			continue
		}
		if !reflect.DeepEqual(DeepDeconstruct(ca), DeepDeconstruct(cb)) {
			return false
		}
	}
	return true
}

func qNodeReferencedFields(q *orm.QNode) []string {
	if q == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	var walk func(n *orm.QNode)
	walk = func(n *orm.QNode) {
		if n == nil {
			return
		}
		for _, ch := range n.Children {
			switch c := ch.(type) {
			case *orm.QNode:
				walk(c)
			case orm.Predicate:
				base := strings.SplitN(c.Path, "__", 2)[0]
				if base != "" {
					if _, ok := seen[base]; !ok {
						seen[base] = struct{}{}
						out = append(out, base)
					}
				}
			}
		}
	}
	walk(q)
	return out
}

// IsUniqueIndex reports whether this ConstraintState is emitted as a UNIQUE INDEX
// rather than an ALTER TABLE ADD CONSTRAINT (i.e., partial or expression-based UniqueConstraint).
func (c ConstraintState) IsUniqueIndex() bool {
	return c.Kind == backend.ConstraintUnique &&
		(c.Condition != nil || c.ConditionSQL != "" || len(c.Expressions) > 0)
}

// SupportsOnBackend reports whether backend features support this constraint.
func (c ConstraintState) SupportsOnBackend(b backend.Backend) bool {
	if b == nil || b.Features() == nil {
		return true
	}
	f := b.Features()
	if c.NullsDistinct != nil && !f.SupportsNullsDistinctUniqueConstraints() {
		return false
	}
	if len(c.Expressions) > 0 && !f.SupportsExpressionIndexes() {
		return false
	}
	if (c.Condition != nil || c.ConditionSQL != "") && !f.SupportsPartialIndexes() {
		return false
	}
	if len(c.Include) > 0 && !f.SupportsCoveringIndexes() {
		return false
	}
	if c.Deferrable != "" && !f.SupportsDeferrableUniqueConstraints() {
		return false
	}
	return true
}

// ToUniqueIndexSpec converts a partial/functional UniqueConstraint into a backend.IndexSpec.
func (c ConstraintState) ToUniqueIndexSpec(model *ModelState, b backend.Backend) (backend.IndexSpec, error) {
	tableName := ""
	if model != nil {
		tableName = model.EffectiveDBTable()
	}
	condSQL := c.ConditionSQL
	if condSQL == "" && c.Condition != nil && model != nil && b != nil {
		if m, err := model.ToORMModelMeta(nil); err == nil {
			w, err := orm.CompileDDLWhere(b, m, c.Condition)
			if err != nil {
				return backend.IndexSpec{}, err
			}
			condSQL = w
		}
	}
	spec := backend.IndexSpec{
		Name:        c.Name,
		Table:       tableName,
		Columns:     append([]string(nil), c.Columns...),
		Unique:      true,
		Where:       condSQL,
		Expressions: append([]string(nil), c.Expressions...),
		OpClasses:   append([]string(nil), c.OpClasses...),
	}
	if len(spec.Columns) == 0 && len(c.Fields) > 0 {
		for _, fname := range c.Fields {
			col := fname
			if model != nil {
				if fs, ok := model.GetField(fname); ok {
					col = fs.EffectiveColumn()
				}
			}
			spec.Columns = append(spec.Columns, col)
		}
	}
	for _, inc := range c.Include {
		col := inc
		if model != nil {
			if fs, ok := model.GetField(inc); ok {
				col = fs.EffectiveColumn()
			}
		}
		spec.Include = append(spec.Include, col)
	}
	return spec, nil
}

// ToConstraintSpec converts ConstraintState into a backend.ConstraintSpec for DDL execution.
func (c ConstraintState) ToConstraintSpec(model *ModelState, b backend.Backend) (backend.ConstraintSpec, error) {
	checkSQL := c.CheckSQL
	if checkSQL == "" && c.Check != nil && model != nil && b != nil {
		if m, err := model.ToORMModelMeta(nil); err == nil {
			compiled, err := orm.CompileDDLWhere(b, m, c.Check)
			if err != nil {
				return backend.ConstraintSpec{}, err
			}
			checkSQL = compiled
		}
	}
	spec := backend.ConstraintSpec{
		Name:                  c.Name,
		Type:                  c.Kind,
		Columns:               append([]string(nil), c.Columns...),
		CheckSQL:              checkSQL,
		Deferrable:            c.Deferrable,
		NullsDistinct:         c.NullsDistinct,
		ViolationErrorMessage: c.ViolationErrorMessage,
	}
	if c.ForeignKey != nil {
		fk := *c.ForeignKey
		spec.ForeignKey = &fk
	}
	if len(spec.Columns) == 0 && len(c.Fields) > 0 {
		for _, fname := range c.Fields {
			col := fname
			if model != nil {
				if fs, ok := model.GetField(fname); ok {
					col = fs.EffectiveColumn()
				}
			}
			spec.Columns = append(spec.Columns, col)
		}
	}
	for _, inc := range c.Include {
		col := inc
		if model != nil {
			if fs, ok := model.GetField(inc); ok {
				col = fs.EffectiveColumn()
			}
		}
		spec.Include = append(spec.Include, col)
	}
	if spec.Name == "" && model != nil {
		table := model.EffectiveDBTable()
		spec.Name = truncateName(b, fmt.Sprintf("%s_%s_chk", table, backend.NamesDigestLen(8, table, string(c.Kind), strings.Join(spec.Columns, "_"), spec.CheckSQL)))
	}
	return spec, nil
}

// ConstraintStateFromSpec converts a backend.ConstraintSpec into a ConstraintState.
func ConstraintStateFromSpec(spec backend.ConstraintSpec) ConstraintState {
	cs := ConstraintState{
		Name:                  spec.Name,
		Kind:                  spec.Type,
		Columns:               append([]string(nil), spec.Columns...),
		CheckSQL:              spec.CheckSQL,
		Deferrable:            spec.Deferrable,
		NullsDistinct:         spec.NullsDistinct,
		Include:               append([]string(nil), spec.Include...),
		ViolationErrorMessage: spec.ViolationErrorMessage,
	}
	if spec.ForeignKey != nil {
		fk := *spec.ForeignKey
		cs.ForeignKey = &fk
	}
	return cs
}

// ConstraintStateFromORM converts an orm.ConstraintDef into a ConstraintState.
func ConstraintStateFromORM(c orm.ConstraintDef) ConstraintState {
	cs := ConstraintState{
		Name:                  c.Name,
		Kind:                  c.Kind,
		Fields:                append([]string(nil), c.Fields...),
		Check:                 c.Check,
		CheckSQL:              c.CheckSQL,
		Condition:             c.Condition,
		Deferrable:            c.Deferrable,
		NullsDistinct:         c.NullsDistinct,
		Include:               append([]string(nil), c.Include...),
		OpClasses:             append([]string(nil), c.OpClasses...),
		ViolationErrorCode:    c.ViolationErrorCode,
		ViolationErrorMessage: c.ViolationErrorMessage,
	}
	return cs
}

// ConstraintStateFromIR converts an ir.ConstraintIR into a ConstraintState.
func ConstraintStateFromIR(c ir.ConstraintIR) ConstraintState {
	var kind backend.ConstraintType
	switch strings.ToLower(c.Kind) {
	case "unique", "uniqueconstraint":
		kind = backend.ConstraintUnique
	case "check", "checkconstraint":
		kind = backend.ConstraintCheck
	case "exclude", "exclusion", "exclusionconstraint":
		kind = backend.ConstraintExclusion
	default:
		kind = backend.ConstraintType(strings.ToUpper(c.Kind))
	}
	return ConstraintState{
		Name:                  c.Name,
		Kind:                  kind,
		Fields:                append([]string(nil), c.Fields...),
		Expressions:           append([]string(nil), c.Expressions...),
		CheckSQL:              c.ConditionSQL,
		ConditionSQL:          c.ConditionSQL,
		Include:               append([]string(nil), c.Include...),
		OpClasses:             append([]string(nil), c.Opclasses...),
		NullsDistinct:         c.NullsDistinct,
		Deferrable:            backend.DeferrableMode(strings.ToUpper(c.Deferrable)),
		ViolationErrorCode:    c.ViolationErrorCode,
		ViolationErrorMessage: c.ViolationErrorMessage,
	}
}

// ModelOptions holds Django Meta options in migration state.
type ModelOptions struct {
	DBTable            string
	DBTableComment     string
	DBTablespace       string
	Abstract           bool
	Proxy              bool
	Managed            *bool // nil defaults to true
	AutoCreated        bool
	Swapped            string
	Ordering           []string
	GetLatestBy        []string
	OrderWithRespectTo string
	UniqueTogether     [][]string
	IndexTogether      [][]string
	DefaultRelatedName string
	SelectOnSave       bool
	VerboseName        string
	VerboseNamePlural  string
	Permissions        [][2]string
	DefaultPermissions []string
	BaseManagerName    string
	DefaultManagerName string
	Indexes            []IndexState
	Constraints        []ConstraintState
	Extra              map[string]any
}

// IsManaged reports whether the model table is managed by migrations (defaults to true).
func (o ModelOptions) IsManaged() bool {
	if o.Managed == nil {
		return true
	}
	return *o.Managed
}

// Clone returns a deep copy of ModelOptions.
func (o ModelOptions) Clone() ModelOptions {
	cp := o
	if o.Managed != nil {
		v := *o.Managed
		cp.Managed = &v
	}
	cp.Ordering = append([]string(nil), o.Ordering...)
	cp.GetLatestBy = append([]string(nil), o.GetLatestBy...)
	cp.DefaultPermissions = append([]string(nil), o.DefaultPermissions...)
	if len(o.UniqueTogether) > 0 {
		cp.UniqueTogether = make([][]string, len(o.UniqueTogether))
		for i, ut := range o.UniqueTogether {
			cp.UniqueTogether[i] = append([]string(nil), ut...)
		}
	}
	if len(o.IndexTogether) > 0 {
		cp.IndexTogether = make([][]string, len(o.IndexTogether))
		for i, it := range o.IndexTogether {
			cp.IndexTogether[i] = append([]string(nil), it...)
		}
	}
	if len(o.Permissions) > 0 {
		cp.Permissions = append([][2]string(nil), o.Permissions...)
	}
	if len(o.Indexes) > 0 {
		cp.Indexes = make([]IndexState, len(o.Indexes))
		for i, idx := range o.Indexes {
			cp.Indexes[i] = idx.Clone()
		}
	}
	if len(o.Constraints) > 0 {
		cp.Constraints = make([]ConstraintState, len(o.Constraints))
		for i, c := range o.Constraints {
			cp.Constraints[i] = c.Clone()
		}
	}
	if len(o.Extra) > 0 {
		cp.Extra = make(map[string]any, len(o.Extra))
		for k, v := range o.Extra {
			cp.Extra[k] = v
		}
	}
	return cp
}

// ModelState represents a single model's schema at a point in migration history.
type ModelState struct {
	AppLabel          string
	Name              string
	NameLower         string
	Fields            []FieldState
	Options           ModelOptions
	Bases             []string
	Managers          []string
	CompositePKFields []string
}

// NewModelState constructs a normalized ModelState.
func NewModelState(appLabel, name string, fields []FieldState, opts ModelOptions, bases ...string) *ModelState {
	ms := &ModelState{
		AppLabel:  appLabel,
		Name:      name,
		NameLower: strings.ToLower(name),
		Fields:    make([]FieldState, len(fields)),
		Options:   opts.Clone(),
		Bases:     append([]string(nil), bases...),
	}
	for i, f := range fields {
		ms.Fields[i] = f.Clone()
		if f.Type == "CompositePrimaryKey" && len(f.CompositeFields) > 0 {
			ms.CompositePKFields = append([]string(nil), f.CompositeFields...)
		}
	}
	return ms
}

// Key returns the normalized ModelKey for m.
func (m *ModelState) Key() ModelKey {
	if m.NameLower == "" && m.Name != "" {
		m.NameLower = strings.ToLower(m.Name)
	}
	return ModelKey{App: m.AppLabel, Model: m.NameLower}
}

// Label returns "<app_label>.<ObjectName>".
func (m *ModelState) Label() string {
	return m.AppLabel + "." + m.Name
}

// LabelLower returns "<app_label>.<model_name>".
func (m *ModelState) LabelLower() string {
	if m.NameLower == "" && m.Name != "" {
		m.NameLower = strings.ToLower(m.Name)
	}
	return m.AppLabel + "." + m.NameLower
}

// EffectiveDBTable returns Options.DBTable or the Django default "<app_label>_<model_name>".
func (m *ModelState) EffectiveDBTable() string {
	if m.Options.DBTable != "" {
		return m.Options.DBTable
	}
	if m.NameLower == "" && m.Name != "" {
		m.NameLower = strings.ToLower(m.Name)
	}
	return m.AppLabel + "_" + m.NameLower
}

// Clone returns a deep copy of ModelState.
func (m *ModelState) Clone() *ModelState {
	if m == nil {
		return nil
	}
	cp := &ModelState{
		AppLabel:          m.AppLabel,
		Name:              m.Name,
		NameLower:         m.NameLower,
		Fields:            make([]FieldState, len(m.Fields)),
		Options:           m.Options.Clone(),
		Bases:             append([]string(nil), m.Bases...),
		Managers:          append([]string(nil), m.Managers...),
		CompositePKFields: append([]string(nil), m.CompositePKFields...),
	}
	for i, f := range m.Fields {
		cp.Fields[i] = f.Clone()
	}
	return cp
}

// GetField looks up a field by Name, Attname, or "_order" (when OrderWithRespectTo is set).
func (m *ModelState) GetField(name string) (*FieldState, bool) {
	for i := range m.Fields {
		if m.Fields[i].Name == name || m.Fields[i].Attname == name {
			return &m.Fields[i], true
		}
	}
	if name == "_order" && m.Options.OrderWithRespectTo != "" {
		if targetField, ok := m.GetField(m.Options.OrderWithRespectTo); ok && targetField.Relation != nil {
			tk, hasTK := targetField.ResolvedTargetKey(m.AppLabel, m.Name)
			targetStr := targetField.Relation.TargetModel
			if hasTK {
				targetStr = tk.String()
			}
			return &FieldState{
				Name:       "_order",
				Attname:    "_order",
				Column:     "_order",
				Type:       "ForeignKey",
				HasDefault: true,
				Default:    0,
				Relation: &RelationState{
					Kind:        "fk",
					TargetModel: targetStr,
					OnDelete:    types.CASCADE,
				},
			}, true
		}
		return &FieldState{
			Name:       "_order",
			Attname:    "_order",
			Column:     "_order",
			Type:       "IntegerField",
			HasDefault: true,
			Default:    0,
		}, true
	}
	return nil, false
}

// Repr returns Django's ModelState representation "<ModelState: 'app.Name'>".
func (m *ModelState) Repr() string {
	return fmt.Sprintf("<ModelState: '%s'>", m.Label())
}

// Validate performs Django 5.2 sanity checks on ModelState fields and options.
func (m *ModelState) Validate() error {
	for _, f := range m.Fields {
		if f.ORMField != nil && f.ORMField.ModelMeta() != nil {
			return fmt.Errorf(`ModelState.fields cannot be bound to a model - "%s" is.`, f.Name)
		}
	}
	for _, idx := range m.Options.Indexes {
		if idx.Name == "" {
			return fmt.Errorf("Indexes passed to ModelState require a name attribute. <Index: fields=%v> doesn't have one.", idx.Fields)
		}
	}
	return nil
}

// Equal reports whether m and other represent equivalent model states (independent of field ordering).
func (m *ModelState) Equal(other *ModelState) bool {
	if m == nil || other == nil {
		return m == other
	}
	if m.AppLabel != other.AppLabel || m.Name != other.Name {
		return false
	}
	if !reflect.DeepEqual(m.Bases, other.Bases) || !reflect.DeepEqual(m.Managers, other.Managers) {
		return false
	}
	if !reflect.DeepEqual(m.Options, other.Options) {
		return false
	}
	if len(m.Fields) != len(other.Fields) {
		return false
	}
	otherMap := make(map[string]FieldState, len(other.Fields))
	for _, f := range other.Fields {
		otherMap[f.Name] = f
	}
	for _, f := range m.Fields {
		of, ok := otherMap[f.Name]
		if !ok || !f.Equal(of) {
			return false
		}
	}
	return true
}

// PrimaryKeyField returns the primary key FieldState (or nil if none/composite).
func (m *ModelState) PrimaryKeyField() *FieldState {
	for i := range m.Fields {
		if m.Fields[i].PrimaryKey {
			return &m.Fields[i]
		}
	}
	return nil
}

// GetIndexByName looks up an IndexState by name.
func (m *ModelState) GetIndexByName(name string) (*IndexState, bool) {
	for i := range m.Options.Indexes {
		if m.Options.Indexes[i].Name == name {
			return &m.Options.Indexes[i], true
		}
	}
	return nil, false
}

// GetConstraintByName looks up a ConstraintState by name.
func (m *ModelState) GetConstraintByName(name string) (*ConstraintState, bool) {
	for i := range m.Options.Constraints {
		if m.Options.Constraints[i].Name == name {
			return &m.Options.Constraints[i], true
		}
	}
	return nil, false
}

// SetField adds or replaces a field in m.Fields.
func (m *ModelState) SetField(field FieldState) {
	for i := range m.Fields {
		if m.Fields[i].Name == field.Name {
			m.Fields[i] = field
			return
		}
	}
	m.Fields = append(m.Fields, field)
}

// RemoveField removes a field by name from m.Fields and returns the removed field.
func (m *ModelState) RemoveField(name string) (FieldState, bool) {
	for i := range m.Fields {
		if m.Fields[i].Name == name {
			removed := m.Fields[i]
			m.Fields = append(m.Fields[:i], m.Fields[i+1:]...)
			return removed, true
		}
	}
	return FieldState{}, false
}

// ToTableSpec converts ModelState into a backend.TableSpec for DDL execution.
func (m *ModelState) ToTableSpec(state *ProjectState, b backend.Backend) (backend.TableSpec, error) {
	if m == nil {
		return backend.TableSpec{}, dberr.NewFieldError("cannot build TableSpec from nil ModelState", nil)
	}
	tableName := m.EffectiveDBTable()
	spec := backend.TableSpec{
		Name:       tableName,
		Comment:    m.Options.DBTableComment,
		Tablespace: m.Options.DBTablespace,
	}

	if len(m.CompositePKFields) > 1 {
		for _, pfName := range m.CompositePKFields {
			if pf, ok := m.GetField(pfName); ok {
				spec.PrimaryKey = append(spec.PrimaryKey, pf.EffectiveColumn())
			} else {
				spec.PrimaryKey = append(spec.PrimaryKey, pfName)
			}
		}
	}

	hasOrderCol := false
	for _, f := range m.Fields {
		if !f.IsConcrete() {
			continue
		}
		if f.EffectiveColumn() == "_order" {
			hasOrderCol = true
		}
		colSpec, err := f.ColumnSpec(state, m, b)
		if err != nil {
			return spec, fmt.Errorf("%s.%s: %w", m.Label(), f.Name, err)
		}
		spec.Columns = append(spec.Columns, colSpec)

		if f.DBIndex && !f.PrimaryKey && !f.Unique {
			if f.IsRelation() && b != nil && !b.Features().IndexesForeignKeys() {
				continue
			}
			idxDigest := backend.NamesDigestLen(8, tableName, colSpec.Name)
			spec.Indexes = append(spec.Indexes, backend.IndexSpec{
				Name:    truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, colSpec.Name, idxDigest)),
				Table:   tableName,
				Columns: []string{colSpec.Name},
			})
		}
	}

	if m.Options.OrderWithRespectTo != "" && !hasOrderCol {
		spec.Columns = append(spec.Columns, backend.ColumnSpec{
			Name:       "_order",
			Type:       "IntegerField",
			Nullable:   false,
			HasDefault: true,
			Default:    0,
		})
	}

	for _, ut := range m.Options.UniqueTogether {
		if len(ut) == 0 {
			continue
		}
		cols := m.resolveFieldColumns(ut)
		spec.Constraints = append(spec.Constraints, uniqueTogetherConstraintSpec(tableName, cols, b))
	}

	for _, it := range m.Options.IndexTogether {
		if len(it) == 0 {
			continue
		}
		cols := m.resolveFieldColumns(it)
		spec.Indexes = append(spec.Indexes, indexTogetherIndexSpec(tableName, cols, b))
	}

	for _, c := range m.Options.Constraints {
		if !c.SupportsOnBackend(b) {
			continue
		}
		if c.IsUniqueIndex() {
			is, err := c.ToUniqueIndexSpec(m, b)
			if err != nil {
				return spec, err
			}
			spec.Indexes = append(spec.Indexes, is)
			continue
		}
		cs, err := c.ToConstraintSpec(m, b)
		if err != nil {
			return spec, err
		}
		spec.Constraints = append(spec.Constraints, cs)
	}

	for _, idx := range m.Options.Indexes {
		is, err := idx.ToIndexSpec(m, b)
		if err != nil {
			return spec, err
		}
		spec.Indexes = append(spec.Indexes, is)
	}

	return spec, nil
}

func (m *ModelState) resolveFieldColumns(fieldNames []string) []string {
	cols := make([]string, 0, len(fieldNames))
	for _, fname := range fieldNames {
		if fs, ok := m.GetField(fname); ok {
			cols = append(cols, fs.EffectiveColumn())
		} else {
			cols = append(cols, fname)
		}
	}
	return cols
}

func uniqueTogetherConstraintSpec(tableName string, cols []string, b backend.Backend) backend.ConstraintSpec {
	digest := backend.NamesDigestLen(8, append([]string{tableName}, cols...)...)
	return backend.ConstraintSpec{
		Name:    truncateName(b, fmt.Sprintf("%s_%s_%s_uniq", tableName, strings.Join(cols, "_"), digest)),
		Type:    backend.ConstraintUnique,
		Columns: cols,
	}
}

func indexTogetherIndexSpec(tableName string, cols []string, b backend.Backend) backend.IndexSpec {
	digest := backend.NamesDigestLen(8, append([]string{tableName}, cols...)...)
	return backend.IndexSpec{
		Name:    truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, strings.Join(cols, "_"), digest)),
		Table:   tableName,
		Columns: cols,
	}
}

// ImplicitM2MTableSpecs returns backend.TableSpec definitions for any auto-created
// ManyToMany through tables declared on m.
func (m *ModelState) ImplicitM2MTableSpecs(state *ProjectState, b backend.Backend) ([]backend.TableSpec, error) {
	if m == nil || !m.Options.IsManaged() || m.Options.Abstract || m.Options.Proxy {
		return nil, nil
	}
	var specs []backend.TableSpec
	for _, f := range m.Fields {
		if !f.IsManyToMany() || f.Relation == nil || f.Relation.Through != "" {
			continue
		}
		spec, err := implicitM2MTableSpec(state, m, f, b)
		if err != nil {
			return nil, err
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

func implicitM2MTableSpec(state *ProjectState, source *ModelState, f FieldState, b backend.Backend) (backend.TableSpec, error) {
	tableName := f.Relation.DBTable
	if tableName == "" {
		tableName = truncateName(b, source.EffectiveDBTable()+"_"+f.Name)
	}

	targetKey, ok := f.ResolvedTargetKey(source.AppLabel, source.Name)
	var target *ModelState
	if ok && state != nil {
		target = state.Models[targetKey]
	}

	fromCol := source.NameLower + "_id"
	toCol := targetKey.Model + "_id"
	if strings.EqualFold(targetKey.Model, source.NameLower) {
		fromCol = "from_" + source.NameLower + "_id"
		toCol = "to_" + targetKey.Model + "_id"
	} else if toCol == "_id" {
		toCol = f.Name + "_id"
	}

	fromType := "IntegerField"
	var fromMaxLen, fromMaxDigits, fromDecPlaces int
	var fromCollation string
	if pk := source.PrimaryKeyField(); pk != nil {
		fromType = relTargetColumnType(pk.Type)
		fromMaxLen = pk.MaxLength
		fromMaxDigits = pk.MaxDigits
		fromDecPlaces = pk.DecimalPlaces
		fromCollation = pk.DBCollation
	}
	toType := "IntegerField"
	var toMaxLen, toMaxDigits, toDecPlaces int
	var toCollation string
	toTable := ""
	toTargetCol := "id"
	if target != nil {
		toTable = target.EffectiveDBTable()
		if pk := target.PrimaryKeyField(); pk != nil {
			toType = relTargetColumnType(pk.Type)
			toMaxLen = pk.MaxLength
			toMaxDigits = pk.MaxDigits
			toDecPlaces = pk.DecimalPlaces
			toCollation = pk.DBCollation
			toTargetCol = pk.EffectiveColumn()
		}
	}
	fromTargetCol := "id"
	if pk := source.PrimaryKeyField(); pk != nil {
		fromTargetCol = pk.EffectiveColumn()
	}

	dbCon := f.Relation.HasDBConstraint()
	fromSpec := backend.ColumnSpec{
		Name:          fromCol,
		Type:          fromType,
		MaxLength:     fromMaxLen,
		MaxDigits:     fromMaxDigits,
		DecimalPlaces: fromDecPlaces,
		Collation:     fromCollation,
		Nullable:      false,
		References: &backend.ForeignKeySpec{
			ToTable:          source.EffectiveDBTable(),
			ToColumn:         fromTargetCol,
			OnDelete:         types.CASCADE,
			CreateConstraint: dbCon,
		},
	}
	toSpec := backend.ColumnSpec{
		Name:          toCol,
		Type:          toType,
		MaxLength:     toMaxLen,
		MaxDigits:     toMaxDigits,
		DecimalPlaces: toDecPlaces,
		Collation:     toCollation,
		Nullable:      false,
	}
	if toTable != "" {
		toSpec.References = &backend.ForeignKeySpec{
			ToTable:          toTable,
			ToColumn:         toTargetCol,
			OnDelete:         types.CASCADE,
			CreateConstraint: dbCon,
		}
	}

	spec := backend.TableSpec{
		Name: tableName,
		Columns: []backend.ColumnSpec{
			{
				Name:          "id",
				Type:          "AutoField",
				PrimaryKey:    true,
				AutoIncrement: true,
			},
			fromSpec,
			toSpec,
		},
		Constraints: []backend.ConstraintSpec{
			uniqueTogetherConstraintSpec(tableName, []string{fromCol, toCol}, b),
		},
	}
	if b == nil || b.Features().IndexesForeignKeys() {
		spec.Indexes = []backend.IndexSpec{
			{
				Name:    truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, fromCol, backend.NamesDigestLen(8, tableName, fromCol))),
				Table:   tableName,
				Columns: []string{fromCol},
			},
			{
				Name:    truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, toCol, backend.NamesDigestLen(8, tableName, toCol))),
				Table:   tableName,
				Columns: []string{toCol},
			},
		}
	}
	return spec, nil
}

// ModelStateFromTableSpec converts a backend.TableSpec into a ModelState.
func ModelStateFromTableSpec(appLabel, modelName string, spec backend.TableSpec) *ModelState {
	if modelName == "" {
		modelName = spec.Name
	}
	fields := make([]FieldState, 0, len(spec.Columns))
	for _, col := range spec.Columns {
		fields = append(fields, FieldStateFromColumnSpec(col))
	}
	opts := ModelOptions{
		DBTable:        spec.Name,
		DBTableComment: spec.Comment,
		DBTablespace:   spec.Tablespace,
	}
	for _, idx := range spec.Indexes {
		opts.Indexes = append(opts.Indexes, IndexStateFromSpec(idx))
	}
	for _, c := range spec.Constraints {
		opts.Constraints = append(opts.Constraints, ConstraintStateFromSpec(c))
	}
	ms := NewModelState(appLabel, modelName, fields, opts, "models.Model")
	ms.CompositePKFields = append([]string(nil), spec.PrimaryKey...)
	return ms
}

// ToORMModelMeta converts m into an *orm.ModelMeta suitable for registration in an orm.Registry.
func (m *ModelState) ToORMModelMeta(reg *orm.Registry) (*orm.ModelMeta, error) {
	managed := m.Options.IsManaged()
	meta := &orm.ModelMeta{
		AppLabel:           m.AppLabel,
		ObjectName:         m.Name,
		ModelName:          m.NameLower,
		DBTable:            m.EffectiveDBTable(),
		Abstract:           m.Options.Abstract,
		Proxy:              m.Options.Proxy,
		Managed:            managed,
		ManagedSet:         true,
		AutoCreated:        m.Options.AutoCreated,
		Ordering:           append([]string(nil), m.Options.Ordering...),
		GetLatestBy:        append([]string(nil), m.Options.GetLatestBy...),
		OrderWithRespectTo: m.Options.OrderWithRespectTo,
		DefaultRelatedName: m.Options.DefaultRelatedName,
		SelectOnSave:       m.Options.SelectOnSave,
		DBTableComment:     m.Options.DBTableComment,
		DBTablespace:       m.Options.DBTablespace,
	}
	if len(m.Options.UniqueTogether) > 0 {
		meta.UniqueTogether = make([][]string, len(m.Options.UniqueTogether))
		for i, ut := range m.Options.UniqueTogether {
			meta.UniqueTogether[i] = append([]string(nil), ut...)
		}
	}

	for _, f := range m.Fields {
		ormField, err := f.ToORMField()
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", m.Label(), f.Name, err)
		}
		if f.IsManyToMany() {
			if m2m, ok := ormField.(*orm.ManyToManyField); ok {
				meta.ManyToMany = append(meta.ManyToMany, m2m)
			}
		} else {
			meta.LocalFields = append(meta.LocalFields, ormField)
		}
	}

	if len(m.CompositePKFields) > 1 {
		for _, fname := range m.CompositePKFields {
			if f, err := meta.GetField(fname); err == nil {
				meta.CompositePKFields = append(meta.CompositePKFields, f)
			}
		}
	}

	for _, idx := range m.Options.Indexes {
		fields := append([]string(nil), idx.Fields...)
		if len(fields) == 0 && len(idx.Columns) > 0 {
			for i, col := range idx.Columns {
				if i < len(idx.Orders) && strings.EqualFold(idx.Orders[i], "DESC") {
					fields = append(fields, "-"+col)
				} else {
					fields = append(fields, col)
				}
			}
		}
		meta.Indexes = append(meta.Indexes, orm.IndexDef{
			Name:         idx.Name,
			Fields:       fields,
			Condition:    idx.Condition,
			Include:      append([]string(nil), idx.Include...),
			OpClasses:    append([]string(nil), idx.OpClasses...),
			DBTablespace: idx.Tablespace,
			Unique:       idx.Unique,
			Type:         idx.Type,
		})
	}

	for _, c := range m.Options.Constraints {
		fields := append([]string(nil), c.Fields...)
		if len(fields) == 0 && len(c.Columns) > 0 {
			fields = append(fields, c.Columns...)
		}
		meta.Constraints = append(meta.Constraints, orm.ConstraintDef{
			Kind:                  c.Kind,
			Name:                  c.Name,
			Fields:                fields,
			Check:                 c.Check,
			CheckSQL:              c.CheckSQL,
			Condition:             c.Condition,
			Include:               append([]string(nil), c.Include...),
			OpClasses:             append([]string(nil), c.OpClasses...),
			NullsDistinct:         c.NullsDistinct,
			Deferrable:            c.Deferrable,
			ViolationErrorCode:    c.ViolationErrorCode,
			ViolationErrorMessage: c.ViolationErrorMessage,
		})
	}

	meta.New = func() orm.Model {
		return orm.NewDynamicModel(meta)
	}
	meta.Normalize()
	if reg != nil {
		if err := reg.Register(meta); err != nil {
			return nil, err
		}
	}
	return meta, nil
}

// ModelStateFromORM converts an *orm.ModelMeta into a ModelState.
func ModelStateFromORM(meta *orm.ModelMeta) *ModelState {
	if meta == nil {
		return nil
	}
	managed := meta.Managed
	opts := ModelOptions{
		DBTable:            meta.DBTable,
		DBTableComment:     meta.DBTableComment,
		DBTablespace:       meta.DBTablespace,
		Abstract:           meta.Abstract,
		Proxy:              meta.Proxy,
		Managed:            &managed,
		AutoCreated:        meta.AutoCreated,
		Ordering:           append([]string(nil), meta.Ordering...),
		GetLatestBy:        append([]string(nil), meta.GetLatestBy...),
		OrderWithRespectTo: meta.OrderWithRespectTo,
		DefaultRelatedName: meta.DefaultRelatedName,
		SelectOnSave:       meta.SelectOnSave,
	}
	if len(meta.UniqueTogether) > 0 {
		opts.UniqueTogether = make([][]string, len(meta.UniqueTogether))
		for i, ut := range meta.UniqueTogether {
			opts.UniqueTogether[i] = append([]string(nil), ut...)
		}
	}
	for _, idx := range meta.Indexes {
		if idx.Name == "" {
			cp := idx.Clone()
			_ = orm.SetIndexName(meta, &cp)
			opts.Indexes = append(opts.Indexes, IndexStateFromORM(cp))
		} else {
			opts.Indexes = append(opts.Indexes, IndexStateFromORM(idx))
		}
	}
	for _, c := range meta.Constraints {
		opts.Constraints = append(opts.Constraints, ConstraintStateFromORM(c))
	}

	var fields []FieldState
	localFields := meta.LocalFields
	if len(localFields) == 0 && !meta.Proxy {
		localFields = meta.Fields
	}
	for _, f := range localFields {
		if f.Name() == "_order" && meta.OrderWithRespectTo != "" {
			continue
		}
		fields = append(fields, FieldStateFromORM(f))
	}
	for _, m2m := range meta.ManyToMany {
		if m2m.ModelMeta() != nil && m2m.ModelMeta() != meta {
			continue
		}
		fields = append(fields, FieldStateFromORM(m2m))
	}

	var bases []string
	if len(meta.ParentOrder) > 0 {
		for _, p := range meta.ParentOrder {
			bases = append(bases, p.LabelLower())
		}
	} else if len(meta.Parents) > 0 {
		for p := range meta.Parents {
			bases = append(bases, p.LabelLower())
		}
		sort.Strings(bases)
	} else if meta.Proxy && meta.ProxyForModel != nil {
		bases = []string{meta.ProxyForModel.LabelLower()}
	} else {
		bases = []string{"models.Model"}
	}

	ms := NewModelState(meta.AppLabel, meta.ObjectName, fields, opts, bases...)
	for _, pf := range meta.CompositePKFields {
		ms.CompositePKFields = append(ms.CompositePKFields, pf.Name())
	}
	return ms
}

// ModelStateFromIR converts an ir.ModelIR into a ModelState.
func ModelStateFromIR(m ir.ModelIR) *ModelState {
	managed := m.Managed
	opts := ModelOptions{
		DBTable:            m.DBTable,
		Abstract:           m.Abstract,
		Proxy:              m.Proxy,
		Managed:            &managed,
		AutoCreated:        m.AutoCreated,
		Swapped:            m.Swapped,
		Ordering:           append([]string(nil), m.Ordering...),
		GetLatestBy:        append([]string(nil), m.GetLatestBy...),
		OrderWithRespectTo: m.OrderWithRespectTo,
		DefaultRelatedName: m.DefaultRelatedName,
		SelectOnSave:       m.SelectOnSave,
	}
	if len(m.UniqueTogether) > 0 {
		opts.UniqueTogether = make([][]string, len(m.UniqueTogether))
		for i, ut := range m.UniqueTogether {
			opts.UniqueTogether[i] = append([]string(nil), ut...)
		}
	}
	if len(m.IndexTogether) > 0 {
		opts.IndexTogether = make([][]string, len(m.IndexTogether))
		for i, it := range m.IndexTogether {
			opts.IndexTogether[i] = append([]string(nil), it...)
		}
	}
	for _, idx := range m.Indexes {
		opts.Indexes = append(opts.Indexes, IndexStateFromIR(idx))
	}
	for _, c := range m.Constraints {
		opts.Constraints = append(opts.Constraints, ConstraintStateFromIR(c))
	}

	fields := make([]FieldState, 0, len(m.Fields))
	for _, f := range m.Fields {
		if f.Virtual && f.InternalType != "ManyToManyField" && !f.Generated {
			continue
		}
		if f.Name == "_order" && m.OrderWithRespectTo != "" {
			continue
		}
		fields = append(fields, FieldStateFromIR(f))
	}

	var bases []string
	if len(m.Parents) > 0 {
		for parentLabel := range m.Parents {
			bases = append(bases, parentLabel)
		}
		sort.Strings(bases)
	} else {
		bases = []string{"models.Model"}
	}

	name := m.ObjectName
	if name == "" {
		name = m.ModelName
	}
	ms := NewModelState(m.AppLabel, name, fields, opts, bases...)
	ms.CompositePKFields = append([]string(nil), m.CompositePKFields...)
	return ms
}

// AppConfig represents a versioned Django application inside StateApps.
type AppConfig struct {
	Label  string
	Name   string
	Models map[string]*ModelState // keyed by lowercase model name
}

// GetModel retrieves a ModelState by name (case-insensitive) within this app.
func (a *AppConfig) GetModel(name string) (*ModelState, bool) {
	if a == nil {
		return nil, false
	}
	m, ok := a.Models[strings.ToLower(name)]
	return m, ok
}

// StateApps represents the versioned app/model registry available to RunGo callbacks
// and migration operations, modeled on Django's StateApps.
type StateApps struct {
	Registry   *orm.Registry
	AppConfigs map[string]*AppConfig

	db  *conn.DB
	ctx context.Context
}

// DB returns the active database connection if bound during migration execution.
func (sa *StateApps) DB() *conn.DB {
	if sa == nil {
		return nil
	}
	return sa.db
}

// Context returns the active context if bound during migration execution, or context.Background().
func (sa *StateApps) Context() context.Context {
	if sa == nil || sa.ctx == nil {
		return context.Background()
	}
	return sa.ctx
}

// GetModel retrieves the rendered *orm.ModelMeta for (appLabel, modelName).
func (sa *StateApps) GetModel(appLabel, modelName string) (*orm.ModelMeta, error) {
	if sa == nil || sa.Registry == nil {
		return nil, dberr.NewFieldError("StateApps registry is not initialized", nil)
	}
	m, ok := sa.Registry.GetModel(appLabel, modelName)
	if !ok {
		return nil, dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in migration state", appLabel, modelName), nil)
	}
	return m, nil
}

// GetModelState retrieves the *ModelState for (appLabel, modelName).
func (sa *StateApps) GetModelState(appLabel, modelName string) (*ModelState, error) {
	if sa == nil {
		return nil, dberr.NewFieldError("StateApps is nil", nil)
	}
	ac, ok := sa.AppConfigs[appLabel]
	if !ok {
		return nil, dberr.NewFieldError(fmt.Sprintf("app %q not found in migration state", appLabel), nil)
	}
	ms, ok := ac.GetModel(modelName)
	if !ok {
		return nil, dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in migration state", appLabel, modelName), nil)
	}
	return ms, nil
}

// GetAppConfig retrieves the AppConfig for appLabel.
func (sa *StateApps) GetAppConfig(appLabel string) (*AppConfig, error) {
	if sa == nil {
		return nil, dberr.NewFieldError("StateApps is nil", nil)
	}
	ac, ok := sa.AppConfigs[appLabel]
	if !ok {
		return nil, dberr.NewFieldError(fmt.Sprintf("app %q not found in migration state", appLabel), nil)
	}
	return ac, nil
}

// GetModels returns all rendered non-auto-created models, optionally filtered to appLabel (pass "" for all apps).
func (sa *StateApps) GetModels(appLabel string) []*orm.ModelMeta {
	if sa == nil || sa.Registry == nil {
		return nil
	}
	all := sa.Registry.AllModels()
	var out []*orm.ModelMeta
	for _, m := range all {
		if m.AutoCreated {
			continue
		}
		if appLabel != "" && m.AppLabel != appLabel {
			continue
		}
		out = append(out, m)
	}
	return out
}

// InvalidBasesError indicates an unresolvable model inheritance base in ProjectState.Apps.
type InvalidBasesError struct {
	Message string
}

func (e *InvalidBasesError) Error() string { return e.Message }

func buildStateApps(state *ProjectState) (*StateApps, error) {
	reg := orm.NewRegistry()
	appConfigs := make(map[string]*AppConfig)

	keys := state.SortedModelKeys()
	metaByKey := make(map[ModelKey]*orm.ModelMeta, len(keys))

	// Validate bases exist before instantiating ORM models.
	for _, k := range keys {
		ms := state.Models[k]
		for _, base := range ms.Bases {
			if base == "" || base == "models.Model" {
				continue
			}
			bk := parseModelRef(ms.AppLabel, base)
			if _, ok := state.Models[bk]; !ok {
				return nil, &InvalidBasesError{
					Message: fmt.Sprintf("Cannot resolve bases for [%s]", ms.Repr()),
				}
			}
		}
	}

	// Validate relational lazy references against state.Models and state.RealApps.
	var danglingMsgs []string
	for _, k := range keys {
		ms := state.Models[k]
		for _, f := range ms.Fields {
			if f.Relation == nil {
				continue
			}
			if tk, ok := f.ResolvedTargetKey(ms.AppLabel, ms.Name); ok {
				if _, inState := state.Models[tk]; !inState {
					if _, inReal := state.RealApps[tk.App]; !inReal {
						danglingMsgs = append(danglingMsgs, fmt.Sprintf(
							"The field %s.%s.%s was declared with a lazy reference to '%s', but app '%s' doesn't provide model '%s'.",
							ms.AppLabel, ms.Name, f.Name, tk.String(), tk.App, tk.Model,
						))
						if f.IsManyToMany() && f.Relation.Through == "" {
							throughName := ms.Name + "_" + f.Name
							danglingMsgs = append(danglingMsgs, fmt.Sprintf(
								"The field %s.%s.%s was declared with a lazy reference to '%s', but app '%s' doesn't provide model '%s'.",
								ms.AppLabel, throughName, tk.Model, tk.String(), tk.App, tk.Model,
							))
						}
					}
				}
			}
		}
	}
	if len(danglingMsgs) > 0 {
		return nil, dberr.NewFieldError(strings.Join(danglingMsgs, "\n"), nil)
	}

	for _, k := range keys {
		ms := state.Models[k]
		ac, ok := appConfigs[ms.AppLabel]
		if !ok {
			ac = &AppConfig{
				Label:  ms.AppLabel,
				Name:   ms.AppLabel,
				Models: make(map[string]*ModelState),
			}
			appConfigs[ms.AppLabel] = ac
		}
		ac.Models[k.Model] = ms.Clone()

		meta, err := ms.ToORMModelMeta(reg)
		if err != nil {
			return nil, err
		}
		metaByKey[k] = meta
	}

	// Wire parent/proxy links before Finalize().
	for _, k := range keys {
		ms := state.Models[k]
		meta := metaByKey[k]
		if ms.Options.Proxy && len(ms.Bases) > 0 {
			if baseMeta, ok := resolveBaseMeta(metaByKey, ms.AppLabel, ms.Bases[0]); ok {
				meta.ProxyForModel = baseMeta
			}
		}
		for _, base := range ms.Bases {
			if base == "" || base == "models.Model" {
				continue
			}
			if parentMeta, ok := resolveBaseMeta(metaByKey, ms.AppLabel, base); ok && !ms.Options.Proxy {
				if meta.Parents == nil {
					meta.Parents = make(map[*orm.ModelMeta]*orm.OneToOneField)
				}
				var ptrField *orm.OneToOneField
				for _, lf := range meta.LocalFields {
					if o2o, ok := lf.(*orm.OneToOneField); ok && o2o.ParentLink {
						if strings.EqualFold(o2o.TargetModel, parentMeta.Label()) || strings.EqualFold(o2o.TargetModel, parentMeta.ModelName) {
							ptrField = o2o
							break
						}
					}
				}
				meta.Parents[parentMeta] = ptrField
				meta.ParentOrder = append(meta.ParentOrder, parentMeta)
			}
		}
	}

	if err := reg.Finalize(); err != nil {
		return nil, err
	}

	return &StateApps{
		Registry:   reg,
		AppConfigs: appConfigs,
	}, nil
}

func resolveBaseMeta(metaByKey map[ModelKey]*orm.ModelMeta, appLabel, base string) (*orm.ModelMeta, bool) {
	if strings.Contains(base, ".") {
		parts := strings.SplitN(base, ".", 2)
		m, ok := metaByKey[NewModelKey(parts[0], parts[1])]
		return m, ok
	}
	m, ok := metaByKey[NewModelKey(appLabel, base)]
	return m, ok
}

// ProjectState represents the entire project's model state across all apps.
type ProjectState struct {
	Models    map[ModelKey]*ModelState
	RealApps  map[string]struct{}
	IsDelayed bool

	apps      *StateApps
	relations map[ModelKey]map[ModelKey]map[string]FieldState
}

// NewProjectState creates an empty ProjectState.
func NewProjectState() *ProjectState {
	return &ProjectState{
		Models:   make(map[ModelKey]*ModelState),
		RealApps: make(map[string]struct{}),
	}
}

// Clone returns an exact deep copy of ProjectState.
func (s *ProjectState) Clone() *ProjectState {
	if s == nil {
		return NewProjectState()
	}
	cp := &ProjectState{
		Models:    make(map[ModelKey]*ModelState, len(s.Models)),
		RealApps:  make(map[string]struct{}, len(s.RealApps)),
		IsDelayed: s.IsDelayed,
	}
	for k, v := range s.Models {
		cp.Models[k] = v.Clone()
	}
	for app := range s.RealApps {
		cp.RealApps[app] = struct{}{}
	}
	return cp
}

// ClearAppsCache invalidates the cached StateApps registry and cached relation map.
func (s *ProjectState) ClearAppsCache() {
	if s != nil {
		s.apps = nil
		s.relations = nil
	}
}

// HasCachedRelations reports whether ProjectState.Relations has been materialized.
func (s *ProjectState) HasCachedRelations() bool {
	return s != nil && s.relations != nil
}

// ReloadModel marks delayed status and invalidates the rendered StateApps cache.
func (s *ProjectState) ReloadModel(appLabel, modelName string, delay bool) {
	if s == nil {
		return
	}
	if delay {
		s.IsDelayed = true
	}
	s.apps = nil
}

// Equal reports whether s and other contain equivalent models and real apps (ignoring cached apps).
func (s *ProjectState) Equal(other *ProjectState) bool {
	if s == nil || other == nil {
		return s == other
	}
	if len(s.RealApps) != len(other.RealApps) || len(s.Models) != len(other.Models) {
		return false
	}
	for app := range s.RealApps {
		if _, ok := other.RealApps[app]; !ok {
			return false
		}
	}
	for k, ms := range s.Models {
		oms, ok := other.Models[k]
		if !ok || !ms.Equal(oms) {
			return false
		}
	}
	return true
}

// Relations returns the reverse relation index mapping:
// target ModelKey -> source ModelKey -> source field name -> FieldState.
func (s *ProjectState) Relations() map[ModelKey]map[ModelKey]map[string]FieldState {
	if s == nil {
		return nil
	}
	if s.relations != nil {
		return s.relations
	}
	rels := make(map[ModelKey]map[ModelKey]map[string]FieldState)

	// Map proxy models to their concrete root model key.
	concreteOf := make(map[ModelKey]ModelKey, len(s.Models))
	var proxies []ModelKey
	for k, ms := range s.Models {
		if ms.Options.Proxy {
			proxies = append(proxies, k)
			cur := ms
			seen := map[ModelKey]bool{k: true}
			concreteKey := k
			for cur != nil && cur.Options.Proxy && len(cur.Bases) > 0 {
				bk := parseModelRef(cur.AppLabel, cur.Bases[0])
				if seen[bk] {
					break
				}
				seen[bk] = true
				concreteKey = bk
				cur = s.Models[bk]
			}
			concreteOf[k] = concreteKey
		} else {
			concreteOf[k] = k
		}
	}

	resolveTarget := func(sourceKey ModelKey, ref string) ModelKey {
		var tk ModelKey
		if ref == "self" {
			tk = sourceKey
		} else {
			tk = parseModelRef(sourceKey.App, ref)
		}
		if _, inReal := s.RealApps[tk.App]; !inReal {
			if c, ok := concreteOf[tk]; ok {
				return c
			}
		}
		return tk
	}

	addRel := func(targetKey, sourceKey ModelKey, fieldName string, f FieldState) {
		bySrc, ok := rels[targetKey]
		if !ok {
			bySrc = make(map[ModelKey]map[string]FieldState)
			rels[targetKey] = bySrc
		}
		byField, ok := bySrc[sourceKey]
		if !ok {
			byField = make(map[string]FieldState)
			bySrc[sourceKey] = byField
		}
		byField[fieldName] = f
	}

	for _, k := range s.SortedModelKeys() {
		ms := s.Models[k]
		if ms.Options.Proxy {
			continue
		}
		for _, f := range ms.Fields {
			if f.Relation == nil {
				continue
			}
			if f.Relation.TargetModel != "" {
				tk := resolveTarget(k, f.Relation.TargetModel)
				addRel(tk, k, f.Name, f)
			}
			if f.Relation.Through != "" {
				thk := resolveTarget(k, f.Relation.Through)
				addRel(thk, k, f.Name, f)
			}
		}
	}
	for _, pk := range proxies {
		if ck, ok := concreteOf[pk]; ok && ck != pk {
			if targetMap, exists := rels[ck]; exists {
				rels[pk] = targetMap
			}
		}
	}
	s.relations = rels
	return s.relations
}

// GetConcreteModelKey resolves ref (e.g. "app.ProxyModel") to its concrete (non-proxy) ModelKey.
func (s *ProjectState) GetConcreteModelKey(sourceApp, ref string) (ModelKey, bool) {
	if s == nil {
		return ModelKey{}, false
	}
	curKey := parseModelRef(sourceApp, ref)
	seen := map[ModelKey]bool{}
	for {
		if seen[curKey] {
			return ModelKey{}, false
		}
		seen[curKey] = true
		ms, ok := s.Models[curKey]
		if !ok {
			return curKey, false
		}
		if !ms.Options.Proxy || len(ms.Bases) == 0 {
			return curKey, true
		}
		curKey = parseModelRef(curKey.App, ms.Bases[0])
	}
}

// Apps returns a rendered StateApps registry for this ProjectState.
func (s *ProjectState) Apps() (*StateApps, error) {
	if s == nil {
		return nil, dberr.NewFieldError("ProjectState is nil", nil)
	}
	if s.apps != nil {
		return s.apps, nil
	}
	sa, err := buildStateApps(s)
	if err != nil {
		return nil, err
	}
	s.apps = sa
	return sa, nil
}

// SortedModelKeys returns all ModelKeys sorted deterministically by App then Model.
func (s *ProjectState) SortedModelKeys() []ModelKey {
	keys := make([]ModelKey, 0, len(s.Models))
	for k := range s.Models {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].App != keys[j].App {
			return keys[i].App < keys[j].App
		}
		return keys[i].Model < keys[j].Model
	})
	return keys
}

// GetModel retrieves a ModelState by appLabel and modelName (case-insensitive).
func (s *ProjectState) GetModel(appLabel, modelName string) (*ModelState, bool) {
	if s == nil {
		return nil, false
	}
	m, ok := s.Models[NewModelKey(appLabel, modelName)]
	return m, ok
}

// AddModel adds or replaces a ModelState in ProjectState.
func (s *ProjectState) AddModel(ms *ModelState) {
	if ms == nil {
		return
	}
	if s.Models == nil {
		s.Models = make(map[ModelKey]*ModelState)
	}
	s.Models[ms.Key()] = ms.Clone()
	s.ClearAppsCache()
}

// RemoveModel removes a ModelState from ProjectState.
func (s *ProjectState) RemoveModel(appLabel, modelName string) error {
	key := NewModelKey(appLabel, modelName)
	if _, ok := s.Models[key]; !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s not found in ProjectState", key), nil)
	}
	delete(s.Models, key)
	s.ClearAppsCache()
	return nil
}

// RenameModel renames a model and updates all incoming relational references and bases.
func (s *ProjectState) RenameModel(appLabel, oldName, newName string) error {
	oldKey := NewModelKey(appLabel, oldName)
	oldModel, ok := s.Models[oldKey]
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s not found in ProjectState", oldKey), nil)
	}
	newKey := NewModelKey(appLabel, newName)
	renamed := oldModel.Clone()
	renamed.Name = newName
	renamed.NameLower = newKey.Model
	if oldModel.Options.DBTable == "" {
		// Preserve default db_table transition only implicitly via EffectiveDBTable()
		// which now resolves to appLabel + "_" + newKey.Model.
	}

	delete(s.Models, oldKey)
	s.Models[newKey] = renamed

	newTargetLabel := fmt.Sprintf("%s.%s", appLabel, newName)
	for _, ms := range s.Models {
		for i := range ms.Fields {
			f := &ms.Fields[i]
			if f.Relation == nil {
				continue
			}
			targetKey, ok := f.ResolvedTargetKey(ms.AppLabel, ms.Name)
			if ok && targetKey == oldKey {
				f.Relation.TargetApp = appLabel
				f.Relation.TargetModel = newTargetLabel
				f.ORMField = nil
			}
			if f.Relation.Through != "" {
				throughKey := parseModelRef(ms.AppLabel, f.Relation.Through)
				if throughKey == oldKey {
					f.Relation.Through = newTargetLabel
					f.ORMField = nil
				}
			}
		}
		for i, base := range ms.Bases {
			if parseModelRef(ms.AppLabel, base) == oldKey {
				ms.Bases[i] = newTargetLabel
			}
		}
	}
	s.ClearAppsCache()
	return nil
}

func parseModelRef(currentApp, ref string) ModelKey {
	if strings.Contains(ref, ".") {
		parts := strings.SplitN(ref, ".", 2)
		return NewModelKey(parts[0], parts[1])
	}
	return NewModelKey(currentApp, ref)
}

// AlterModelOptions applies mutator fn to the ModelOptions of (appLabel, modelName).
func (s *ProjectState) AlterModelOptions(appLabel, modelName string, fn func(*ModelOptions)) error {
	ms, ok := s.GetModel(appLabel, modelName)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in ProjectState", appLabel, modelName), nil)
	}
	fn(&ms.Options)
	s.ClearAppsCache()
	return nil
}

// AlterModelManagers sets the managers slice on (appLabel, modelName).
func (s *ProjectState) AlterModelManagers(appLabel, modelName string, managers []string) error {
	ms, ok := s.GetModel(appLabel, modelName)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in ProjectState", appLabel, modelName), nil)
	}
	ms.Managers = append([]string(nil), managers...)
	s.ClearAppsCache()
	return nil
}

// AddField adds a field to (appLabel, modelName). If preserveDefault is false,
// the default is stripped from the stored ProjectState after adding.
func (s *ProjectState) AddField(appLabel, modelName string, field FieldState, preserveDefault bool) error {
	ms, ok := s.GetModel(appLabel, modelName)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in ProjectState", appLabel, modelName), nil)
	}
	f := field.Clone()
	if !preserveDefault {
		f.HasDefault = false
		f.Default = nil
		f.DefaultCallableName = ""
		f.ORMField = nil
	}
	ms.SetField(f)
	if f.Type == "CompositePrimaryKey" && len(f.CompositeFields) > 0 {
		ms.CompositePKFields = append([]string(nil), f.CompositeFields...)
	}
	s.ClearAppsCache()
	return nil
}

// RemoveField removes a field from (appLabel, modelName).
func (s *ProjectState) RemoveField(appLabel, modelName, fieldName string) error {
	ms, ok := s.GetModel(appLabel, modelName)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in ProjectState", appLabel, modelName), nil)
	}
	removedField, removed := ms.RemoveField(fieldName)
	if !removed {
		return dberr.NewFieldError(fmt.Sprintf("field %s.%s.%s not found in ProjectState", appLabel, modelName, fieldName), nil)
	}
	if removedField.Type == "CompositePrimaryKey" {
		ms.CompositePKFields = nil
	}
	s.ClearAppsCache()
	return nil
}

// AlterField updates an existing field on (appLabel, modelName).
func (s *ProjectState) AlterField(appLabel, modelName, fieldName string, field FieldState, preserveDefault bool) error {
	ms, ok := s.GetModel(appLabel, modelName)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in ProjectState", appLabel, modelName), nil)
	}
	f := field.Clone()
	if f.Name == "" {
		f.Name = fieldName
	}
	if !preserveDefault {
		f.HasDefault = false
		f.Default = nil
		f.DefaultCallableName = ""
		f.ORMField = nil
	}
	found := false
	for i := range ms.Fields {
		if ms.Fields[i].Name == fieldName {
			ms.Fields[i] = f
			found = true
			break
		}
	}
	if !found {
		return dberr.NewFieldError(fmt.Sprintf("field %s.%s.%s not found in ProjectState", appLabel, modelName, fieldName), nil)
	}
	s.ClearAppsCache()
	return nil
}

// RenameField renames a field on (appLabel, modelName) and updates references to it.
func (s *ProjectState) RenameField(appLabel, modelName, oldName, newName string) error {
	ms, ok := s.GetModel(appLabel, modelName)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in ProjectState", appLabel, modelName), nil)
	}
	found := false
	for i := range ms.Fields {
		if ms.Fields[i].Name == oldName {
			f := &ms.Fields[i]
			oldAtt := f.EffectiveAttname()
			f.Name = newName
			if f.Attname == "" || f.Attname == oldAtt {
				if f.Type == "ForeignKey" || f.Type == "OneToOneField" ||
					(f.Relation != nil && (f.Relation.Kind == "fk" || f.Relation.Kind == "o2o")) {
					f.Attname = newName + "_id"
				} else {
					f.Attname = newName
				}
			}
			if f.Column == "" || f.Column == oldAtt {
				f.Column = f.Attname
			}
			f.ORMField = nil
			found = true
			break
		}
	}
	if !found {
		return dberr.NewFieldError(fmt.Sprintf("field %s.%s.%s not found in ProjectState", appLabel, modelName, oldName), nil)
	}

	// Update from_fields and composite PK references on the same model.
	for i := range ms.Fields {
		if ms.Fields[i].Relation != nil {
			for j, ff := range ms.Fields[i].Relation.FromFields {
				if ff == oldName {
					ms.Fields[i].Relation.FromFields[j] = newName
				}
			}
		}
	}
	for i, pkf := range ms.CompositePKFields {
		if pkf == oldName {
			ms.CompositePKFields[i] = newName
		}
	}

	// Update unique_together, index_together, order_with_respect_to, indexes, constraints.
	for i := range ms.Options.UniqueTogether {
		for j, fn := range ms.Options.UniqueTogether[i] {
			if fn == oldName {
				ms.Options.UniqueTogether[i][j] = newName
			}
		}
	}
	for i := range ms.Options.IndexTogether {
		for j, fn := range ms.Options.IndexTogether[i] {
			if fn == oldName {
				ms.Options.IndexTogether[i][j] = newName
			}
		}
	}
	if ms.Options.OrderWithRespectTo == oldName {
		ms.Options.OrderWithRespectTo = newName
	}
	for i := range ms.Options.Indexes {
		for j, fn := range ms.Options.Indexes[i].Fields {
			if strings.TrimPrefix(fn, "-") == oldName {
				if strings.HasPrefix(fn, "-") {
					ms.Options.Indexes[i].Fields[j] = "-" + newName
				} else {
					ms.Options.Indexes[i].Fields[j] = newName
				}
			}
		}
	}
	for i := range ms.Options.Constraints {
		for j, fn := range ms.Options.Constraints[i].Fields {
			if fn == oldName {
				ms.Options.Constraints[i].Fields[j] = newName
			}
		}
	}

	// Update incoming FK to_field references across all models.
	targetKey := ms.Key()
	for _, other := range s.Models {
		for i := range other.Fields {
			f := &other.Fields[i]
			if f.Relation == nil {
				continue
			}
			tk, ok := f.ResolvedTargetKey(other.AppLabel, other.Name)
			if !ok || tk != targetKey {
				continue
			}
			if f.Relation.ToField == oldName {
				f.Relation.ToField = newName
				f.ORMField = nil
			}
			for j, tf := range f.Relation.ToFields {
				if tf == oldName {
					f.Relation.ToFields[j] = newName
					f.ORMField = nil
				}
			}
		}
	}

	s.ClearAppsCache()
	return nil
}

// AddIndex adds an index to (appLabel, modelName).
func (s *ProjectState) AddIndex(appLabel, modelName string, idx IndexState) error {
	return s.AlterModelOptions(appLabel, modelName, func(o *ModelOptions) {
		o.Indexes = append(o.Indexes, idx.Clone())
	})
}

// RemoveIndex removes an index by name from (appLabel, modelName).
func (s *ProjectState) RemoveIndex(appLabel, modelName, indexName string) error {
	return s.AlterModelOptions(appLabel, modelName, func(o *ModelOptions) {
		kept := make([]IndexState, 0, len(o.Indexes))
		for _, idx := range o.Indexes {
			if idx.Name != indexName {
				kept = append(kept, idx)
			}
		}
		o.Indexes = kept
	})
}

// RenameIndex renames an index on (appLabel, modelName).
func (s *ProjectState) RenameIndex(appLabel, modelName, oldName, newName string) error {
	return s.AlterModelOptions(appLabel, modelName, func(o *ModelOptions) {
		for i := range o.Indexes {
			if o.Indexes[i].Name == oldName {
				o.Indexes[i].Name = newName
			}
		}
	})
}

// AddConstraint adds a constraint to (appLabel, modelName).
func (s *ProjectState) AddConstraint(appLabel, modelName string, c ConstraintState) error {
	return s.AlterModelOptions(appLabel, modelName, func(o *ModelOptions) {
		o.Constraints = append(o.Constraints, c.Clone())
	})
}

// RemoveConstraint removes a constraint by name from (appLabel, modelName).
func (s *ProjectState) RemoveConstraint(appLabel, modelName, constraintName string) error {
	return s.AlterModelOptions(appLabel, modelName, func(o *ModelOptions) {
		kept := make([]ConstraintState, 0, len(o.Constraints))
		for _, c := range o.Constraints {
			if c.Name != constraintName {
				kept = append(kept, c)
			}
		}
		o.Constraints = kept
	})
}

// AlterConstraint replaces an existing constraint by name on (appLabel, modelName).
func (s *ProjectState) AlterConstraint(appLabel, modelName, constraintName string, c ConstraintState) error {
	return s.AlterModelOptions(appLabel, modelName, func(o *ModelOptions) {
		for i := range o.Constraints {
			if o.Constraints[i].Name == constraintName {
				o.Constraints[i] = c.Clone()
			}
		}
	})
}

// ProjectStateFromIR constructs a ProjectState from an ir.SchemaIR.
func ProjectStateFromIR(schema *ir.SchemaIR) *ProjectState {
	ps := NewProjectState()
	if schema == nil {
		return ps
	}
	for _, app := range schema.Apps {
		for _, m := range app.Models {
			if m.AutoCreated || m.Abstract || m.Swapped != "" {
				continue
			}
			ps.AddModel(ModelStateFromIR(m))
		}
	}
	return ps
}

// ProjectStateFromRegistry constructs a ProjectState from an orm.Registry.
func ProjectStateFromRegistry(reg *orm.Registry) (*ProjectState, error) {
	if reg == nil {
		reg = orm.DefaultRegistry
	}
	if err := reg.Finalize(); err != nil {
		return nil, err
	}
	ps := NewProjectState()
	for _, meta := range reg.AllModels() {
		if meta.AutoCreated || meta.Abstract {
			continue
		}
		ps.AddModel(ModelStateFromORM(meta))
	}
	return ps, nil
}

// GetRelatedModelsRecursive returns all ModelKeys that have a direct or indirect
// relationship to meta within reg (matching Django's get_related_models_recursive).
func GetRelatedModelsRecursive(meta *orm.ModelMeta, reg *orm.Registry) []ModelKey {
	if meta == nil {
		return nil
	}
	var all []*orm.ModelMeta
	if reg != nil {
		all = reg.AllModels()
	}

	directRelated := func(m *orm.ModelMeta) []*orm.ModelMeta {
		if m == nil {
			return nil
		}
		var out []*orm.ModelMeta
		// Direct subclasses (MTI, abstract children, proxy children).
		for _, cand := range all {
			if cand == m {
				continue
			}
			isSub := cand.ProxyForModel == m
			if !isSub {
				if _, ok := cand.Parents[m]; ok {
					isSub = true
				}
			}
			if !isSub {
				for _, p := range cand.ParentOrder {
					if p == m {
						isSub = true
						break
					}
				}
			}
			if isSub {
				out = append(out, cand)
			}
		}
		// Forward relations from m (including inherited parents).
		hasSelfField := false
		for _, f := range m.Fields {
			switch rf := f.(type) {
			case *orm.ForeignKey:
				if rf.TargetMeta != nil {
					if rf.ModelMeta() == m || rf.ModelMeta() == nil {
						hasSelfField = true
					}
					out = append(out, rf.TargetMeta)
				}
			case *orm.OneToOneField:
				if rf.TargetMeta != nil {
					if rf.ModelMeta() == m || rf.ModelMeta() == nil {
						hasSelfField = true
					}
					out = append(out, rf.TargetMeta)
				}
			}
		}
		for _, m2m := range m.ManyToMany {
			if m2m.TargetMeta != nil {
				if m2m.ModelMeta() == m || m2m.ModelMeta() == nil {
					hasSelfField = true
				}
				out = append(out, m2m.TargetMeta)
			}
			if m2m.Through != nil {
				if m2m.ModelMeta() == m || m2m.ModelMeta() == nil {
					hasSelfField = true
				}
				out = append(out, m2m.Through)
			}
		}
		// Reverse relations pointing to m.
		for _, rr := range m.RelatedObjects {
			if src := rr.RelatedModel(); src != nil {
				hasSelfField = true
				out = append(out, src)
			}
		}
		for _, rm := range m.ReverseManyToMany {
			if rm.RelatedModelMeta != nil {
				hasSelfField = true
				out = append(out, rm.RelatedModelMeta)
			}
			if rm.Through != nil {
				hasSelfField = true
				out = append(out, rm.Through)
			}
		}
		if m.Proxy && hasSelfField && m.ConcreteModel != nil {
			out = append(out, m.ConcreteModel)
		}
		return out
	}

	selfKey := NewModelKey(meta.AppLabel, meta.ModelName)
	seen := make(map[ModelKey]struct{})
	queue := directRelated(meta)
	for len(queue) > 0 {
		relMod := queue[0]
		queue = queue[1:]
		if relMod == nil {
			continue
		}
		rk := NewModelKey(relMod.AppLabel, relMod.ModelName)
		if _, ok := seen[rk]; ok {
			continue
		}
		seen[rk] = struct{}{}
		queue = append(queue, directRelated(relMod)...)
	}
	delete(seen, selfKey)
	out := make([]ModelKey, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].App != out[j].App {
			return out[i].App < out[j].App
		}
		return out[i].Model < out[j].Model
	})
	return out
}
