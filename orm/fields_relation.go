package orm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// RelatedField is implemented by forward relational fields (ForeignKey, OneToOneField, ManyToManyField).
type RelatedField interface {
	Field
	TargetModelMeta() *ModelMeta
	RemoteFieldRel() ReverseRelation
	GetJoiningFields(reverseJoin bool) [][2]Field
	GetPathInfo(filteredRelation *FilteredRelation) []PathInfo
	GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo
	ForeignRelatedFields() []Field
	RelatedFields() [][2]Field
}

// ReverseRelation is implemented by reverse relation descriptors attached to target ModelMeta.RelatedObjects.
type ReverseRelation interface {
	Name() string
	AccessorName() string
	QueryName() string
	Field() RelatedField
	Model() *ModelMeta        // Target model (the model holding this ReverseRelation)
	RelatedModel() *ModelMeta // Source model that declares the forward field
	IsOneToOne() bool
	IsManyToMany() bool
	IsMultiple() bool
	IsHidden() bool
	GetJoiningFields() [][2]Field
	GetPathInfo(filteredRelation *FilteredRelation) []PathInfo
	TargetField() Field
}

// RelationOption configures ForeignKey, OneToOneField, or ManyToManyField.
type RelationOption func(any)

func WithOnDelete(od types.OnDelete) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.OnDelete = od
		case *OneToOneField:
			f.OnDelete = od
		}
	}
}

// WithOnDeleteSet configures ON DELETE SET(valOrFn), accepting either a static
// value or a func() any factory.
func WithOnDeleteSet(valOrFn any) RelationOption {
	return func(v any) {
		apply := func(fk *ForeignKey) {
			fk.OnDelete = types.SET
			if fn, ok := valOrFn.(func() any); ok {
				fk.OnDeleteSetFunc = fn
				fk.OnDeleteSetVal = nil
			} else {
				fk.OnDeleteSetVal = valOrFn
				fk.OnDeleteSetFunc = nil
			}
		}
		switch f := v.(type) {
		case *ForeignKey:
			apply(f)
		case *OneToOneField:
			apply(&f.ForeignKey)
		}
	}
}

func WithToField(name string) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.ToField = name
		case *OneToOneField:
			f.ToField = name
		}
	}
}

func WithRelatedName(name string) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.RelatedName = name
		case *OneToOneField:
			f.RelatedName = name
		case *ManyToManyField:
			f.RelatedName = name
		}
	}
}

func WithRelatedQueryName(name string) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.RelatedQueryName = name
		case *OneToOneField:
			f.RelatedQueryName = name
		case *ManyToManyField:
			f.RelatedQueryName = name
		}
	}
}

func WithDBConstraint(enabled bool) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.DBConstraint = enabled
		case *OneToOneField:
			f.DBConstraint = enabled
		case *ManyToManyField:
			f.DBConstraint = enabled
		}
	}
}

func WithParentLink() RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.ParentLink = true
		case *OneToOneField:
			f.ParentLink = true
		}
	}
}

func WithThrough(through string) RelationOption {
	return func(v any) {
		if f, ok := v.(*ManyToManyField); ok {
			f.ThroughModel = through
		}
	}
}

func WithThroughMeta(meta *ModelMeta) RelationOption {
	return func(v any) {
		if f, ok := v.(*ManyToManyField); ok {
			f.Through = meta
		}
	}
}

func WithThroughFields(fromField, toField string) RelationOption {
	return func(v any) {
		if f, ok := v.(*ManyToManyField); ok {
			f.ThroughFields = [2]string{fromField, toField}
		}
	}
}

func WithSymmetrical(sym bool) RelationOption {
	return func(v any) {
		if f, ok := v.(*ManyToManyField); ok {
			f.Symmetrical = sym
		}
	}
}

func WithM2MDBTable(table string) RelationOption {
	return func(v any) {
		if f, ok := v.(*ManyToManyField); ok {
			f.DBTable = table
		}
	}
}

func WithTargetMeta(meta *ModelMeta) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.TargetMeta = meta
		case *OneToOneField:
			f.TargetMeta = meta
		case *ManyToManyField:
			f.TargetMeta = meta
		}
	}
}

func WithRelFieldOption(opt FieldOption) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			opt(&f.BaseField)
		case *OneToOneField:
			opt(&f.BaseField)
		case *ManyToManyField:
			opt(&f.BaseField)
		}
	}
}

func WithLimitChoicesTo(q *QNode) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.LimitChoicesTo = q
		case *OneToOneField:
			f.LimitChoicesTo = q
		case *ManyToManyField:
			f.LimitChoicesTo = q
		}
	}
}

func WithSwappable(enabled bool) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.Swappable = enabled
		case *OneToOneField:
			f.Swappable = enabled
		case *ManyToManyField:
			f.Swappable = enabled
		}
	}
}

// --- ForeignKey ---

// ForeignKey represents Django's ForeignKey (many-to-one relation).
type ForeignKey struct {
	BaseField
	TargetModel      string
	TargetMeta       *ModelMeta
	TargetField      Field
	ToField          string
	OnDelete         types.OnDelete
	OnDeleteSetVal   any
	OnDeleteSetFunc  func() any
	RelatedName      string
	RelatedQueryName string
	DBConstraint     bool
	ParentLink       bool
	Swappable        bool
	LimitChoicesTo   *QNode
	RemoteRel        ReverseRelation
}

var (
	onDeleteSetMu        sync.RWMutex
	onDeleteSetCallbacks = make(map[string]func() any)
)

// RegisterOnDeleteSet registers a callable factory for ON DELETE SET(<name>) or "<ModelLabel>::<field>".
func RegisterOnDeleteSet(name string, fn func() any) {
	key := strings.TrimSpace(name)
	onDeleteSetMu.Lock()
	defer onDeleteSetMu.Unlock()
	if fn == nil {
		delete(onDeleteSetCallbacks, key)
		return
	}
	onDeleteSetCallbacks[key] = fn
}

// GetRegisteredOnDeleteSet retrieves a callable registered via RegisterOnDeleteSet.
func GetRegisteredOnDeleteSet(name string) (func() any, bool) {
	key := strings.TrimSpace(name)
	onDeleteSetMu.RLock()
	defer onDeleteSetMu.RUnlock()
	fn, ok := onDeleteSetCallbacks[key]
	return fn, ok
}

// IsCallableOnDeleteSet reports whether OnDelete == types.SET has a callable factory
// without invoking the callable.
func (f *ForeignKey) IsCallableOnDeleteSet() bool {
	if f.OnDeleteSetFunc != nil {
		return true
	}
	if s, ok := f.OnDeleteSetVal.(string); ok && s != "" {
		if _, found := GetRegisteredOnDeleteSet(s); found {
			return true
		}
	}
	if f.Meta != nil {
		if _, found := GetRegisteredOnDeleteSet(f.Meta.Label() + "::" + f.FieldName); found {
			return true
		}
	}
	return false
}

// EvalOnDeleteSet evaluates the value to assign for OnDelete == types.SET,
// returning (val, isCallable).
func (f *ForeignKey) EvalOnDeleteSet() (any, bool) {
	if f.OnDeleteSetFunc != nil {
		return f.OnDeleteSetFunc(), true
	}
	if s, ok := f.OnDeleteSetVal.(string); ok && s != "" {
		if fn, found := GetRegisteredOnDeleteSet(s); found {
			return fn(), true
		}
	}
	if f.Meta != nil {
		if fn, found := GetRegisteredOnDeleteSet(f.Meta.Label() + "::" + f.FieldName); found {
			return fn(), true
		}
	}
	return f.OnDeleteSetVal, false
}

// NewForeignKey constructs a ForeignKey field.
func NewForeignKey(name, targetModel string, opts ...RelationOption) *ForeignKey {
	fk := &ForeignKey{
		BaseField: BaseField{
			FieldName:    name,
			FieldAttname: name + "_id",
			DBColumn:     name + "_id",
			Editable:     true,
			DBIndex:      true,
		},
		TargetModel:  targetModel,
		OnDelete:     types.CASCADE,
		DBConstraint: true,
		Swappable:    true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(fk)
		}
	}
	if fk.FieldAttname == "" {
		fk.FieldAttname = fk.FieldName + "_id"
	}
	if fk.DBColumn == "" {
		fk.DBColumn = fk.FieldAttname
	}
	return fk
}

func (f *ForeignKey) InternalType() string            { return "ForeignKey" }
func (f *ForeignKey) IsRelation() bool                { return true }
func (f *ForeignKey) TargetModelMeta() *ModelMeta     { return f.TargetMeta }
func (f *ForeignKey) RemoteFieldRel() ReverseRelation { return f.RemoteRel }

func (f *ForeignKey) resolveTargetField() Field {
	if f.TargetField != nil {
		return f.TargetField
	}
	if f.TargetMeta != nil {
		if f.ToField != "" {
			if tf, err := f.TargetMeta.GetField(f.ToField); err == nil {
				return tf
			}
		}
		return f.TargetMeta.PK
	}
	return nil
}

func (f *ForeignKey) resolveLeafTargetField() Field {
	tf := f.resolveTargetField()
	seen := make(map[Field]struct{})
	for tf != nil {
		if _, ok := seen[tf]; ok {
			break
		}
		seen[tf] = struct{}{}
		switch rel := tf.(type) {
		case *ForeignKey:
			tf = rel.resolveTargetField()
		case *OneToOneField:
			tf = rel.resolveTargetField()
		default:
			return tf
		}
	}
	return tf
}

func (f *ForeignKey) relTargetTypeName() string {
	tf := f.resolveLeafTargetField()
	if tf == nil {
		return "IntegerField"
	}
	switch tf.InternalType() {
	case "AutoField":
		return "IntegerField"
	case "BigAutoField":
		return "BigIntegerField"
	case "SmallAutoField":
		return "SmallIntegerField"
	default:
		return tf.InternalType()
	}
}

func (f *ForeignKey) GetPrepValue(val any) (any, error) {
	if m, ok := val.(Model); ok {
		if m == nil {
			return nil, nil
		}
		tf := f.resolveTargetField()
		if tf != nil {
			v, err := m.GetFieldValue(tf.Attname())
			if err != nil {
				return m.PK(), nil
			}
			val = v
		} else {
			val = m.PK()
		}
	}
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	if tf := f.resolveTargetField(); tf != nil {
		return tf.GetPrepValue(u)
	}
	return prepInt64(u, false)
}

func (f *ForeignKey) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if m, ok := val.(Model); ok {
		var err error
		val, err = f.GetPrepValue(m)
		if err != nil {
			return nil, err
		}
	}
	if tf := f.resolveTargetField(); tf != nil {
		return tf.GetDBPrepValue(val, b, prepared)
	}
	return f.GetPrepValue(val)
}

func (f *ForeignKey) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}

func (f *ForeignKey) FromDBValue(val any, expr Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if tf := f.resolveTargetField(); tf != nil {
		return tf.FromDBValue(val, expr, b)
	}
	return prepInt64(val, false)
}

func (f *ForeignKey) PreSave(model Model, add bool) (any, error) {
	val, err := f.PreSaveValue(model, add)
	if err != nil {
		return nil, err
	}
	if u, isNil, uerr := unwrapValue(val); uerr == nil && !isNil {
		if tf := f.resolveLeafTargetField(); tf != nil && tf.IsAutoField() && !f.HasDefault() && !f.HasDBDefault() {
			if n, ok := normalizePKForCompare(u).(int64); ok && n == 0 {
				return nil, nil
			}
		}
	}
	return val, nil
}

func (f *ForeignKey) DBType(b backend.Backend) string {
	tf := f.resolveLeafTargetField()
	maxLen, maxDig, decPlaces := 0, 0, 0
	if tf != nil {
		if spec, err := tf.ColumnSpec(nil, b); err == nil {
			maxLen = spec.MaxLength
			maxDig = spec.MaxDigits
			decPlaces = spec.DecimalPlaces
		}
	}
	return dbTypeForVendor(f.relTargetTypeName(), maxLen, maxDig, decPlaces, b)
}

func (f *ForeignKey) ColumnSpec(reg *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.buildColumnSpec(f, b)
	tf := f.resolveTargetField()
	leaf := f.resolveLeafTargetField()
	spec.Type = f.relTargetTypeName()
	if leaf != nil {
		if tfSpec, err := leaf.ColumnSpec(reg, b); err == nil {
			spec.MaxLength = tfSpec.MaxLength
			spec.MaxDigits = tfSpec.MaxDigits
			spec.DecimalPlaces = tfSpec.DecimalPlaces
		}
	}
	targetMeta := f.TargetMeta
	if targetMeta == nil && reg != nil && f.TargetModel != "" && f.Meta != nil {
		if resolved, err := ResolveModelLabel(reg, f.Meta.AppLabel, f.TargetModel); err == nil {
			targetMeta = resolved
		}
	}
	if targetMeta != nil && tf != nil {
		spec.References = &backend.ForeignKeySpec{
			ToTable:          targetMeta.DBTable,
			ToColumn:         tf.Column(),
			OnDelete:         f.OnDelete,
			CreateConstraint: f.DBConstraint,
		}
	}
	return spec, nil
}

func (f *ForeignKey) GetCol(alias string) *Col {
	outField := Field(f)
	visited := map[*ForeignKey]struct{}{f: {}}
	cur := f
	for cur != nil {
		tf := cur.resolveTargetField()
		if tf == nil {
			break
		}
		if nextFK, ok := asFK(tf); ok {
			if _, seen := visited[nextFK]; seen {
				return NewCol(alias, f, nil)
			}
			visited[nextFK] = struct{}{}
			cur = nextFK
			continue
		}
		outField = tf
		break
	}
	return NewCol(alias, f, outField)
}
func (f *ForeignKey) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("ForeignKey", name) }
func (f *ForeignKey) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("ForeignKey", name) }
func (f *ForeignKey) Clone() Field                                      { cp := *f; return &cp }

func (f *ForeignKey) ForeignRelatedFields() []Field {
	tf := f.resolveTargetField()
	if tf == nil {
		return nil
	}
	return []Field{tf}
}

func (f *ForeignKey) RelatedFields() [][2]Field {
	tf := f.resolveTargetField()
	if tf == nil {
		return nil
	}
	return [][2]Field{{f, tf}}
}

func (f *ForeignKey) GetJoiningFields(reverseJoin bool) [][2]Field {
	tf := f.resolveTargetField()
	if tf == nil {
		return nil
	}
	if reverseJoin {
		return [][2]Field{{tf, f}}
	}
	return [][2]Field{{f, tf}}
}

// ForeignObject represents a non-concrete multi-column relation (Django's models.ForeignObject).
type ForeignObject struct {
	ForeignKey
	FromFields              []string
	ToFields                []string
	ExtraRestriction        func(tableAlias, parentAlias string) (Expression, error)
	ReverseExtraRestriction func(tableAlias, parentAlias string) (Expression, error)
	ExtraDescriptorFilter   func(Model) []any
	SkipSetLocalFields      bool
	EmptyJoiningFields      bool
	ForwardPathDirect       *bool
	ForwardTargetPK         bool
}

// NewForeignObject constructs a ForeignObject relation on a model.
func NewForeignObject(name, targetModel string, fromFields, toFields []string, opts ...RelationOption) *ForeignObject {
	fk := NewForeignKey(name, targetModel, opts...)
	fk.FieldAttname = name
	fk.DBColumn = ""
	return &ForeignObject{
		ForeignKey: *fk,
		FromFields: append([]string(nil), fromFields...),
		ToFields:   append([]string(nil), toFields...),
	}
}

func (f *ForeignObject) InternalType() string { return "ForeignObject" }
func (f *ForeignObject) IsConcrete() bool     { return false }
func (f *ForeignObject) GetLookup(name string) (LookupConstructor, bool) {
	return f.defaultLookupFor("ForeignObject", name)
}
func (f *ForeignObject) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransformFor("ForeignObject", name)
}
func (f *ForeignObject) Clone() Field {
	cp := *f
	cp.FromFields = append([]string(nil), f.FromFields...)
	cp.ToFields = append([]string(nil), f.ToFields...)
	if f.ForwardPathDirect != nil {
		d := *f.ForwardPathDirect
		cp.ForwardPathDirect = &d
	}
	return &cp
}

func (f *ForeignObject) ForeignRelatedFields() []Field {
	if f.TargetMeta == nil {
		return nil
	}
	var out []Field
	for _, tfName := range f.ToFields {
		if tf, err := f.TargetMeta.GetField(tfName); err == nil {
			out = append(out, tf)
		}
	}
	return out
}

func (f *ForeignObject) RelatedFields() [][2]Field {
	if f.Meta == nil || f.TargetMeta == nil {
		return nil
	}
	var out [][2]Field
	for i := 0; i < len(f.FromFields) && i < len(f.ToFields); i++ {
		ff, err1 := f.Meta.GetField(f.FromFields[i])
		tf, err2 := f.TargetMeta.GetField(f.ToFields[i])
		if err1 == nil && err2 == nil {
			out = append(out, [2]Field{ff, tf})
		}
	}
	return out
}

func (f *ForeignObject) GetJoiningFields(reverseJoin bool) [][2]Field {
	if f.EmptyJoiningFields {
		return nil
	}
	pairs := f.RelatedFields()
	if !reverseJoin {
		return pairs
	}
	rev := make([][2]Field, len(pairs))
	for i, p := range pairs {
		rev[i] = [2]Field{p[1], p[0]}
	}
	return rev
}

func (f *ForeignObject) ExtraJoinCondition(_ *Query, tableAlias, parentAlias string) (Expression, error) {
	if f.ExtraRestriction == nil {
		return nil, nil
	}
	return f.ExtraRestriction(tableAlias, parentAlias)
}

func (f *ForeignObject) HasExtraRestriction() bool {
	return f.ExtraRestriction != nil
}

func (f *ForeignObject) PathInfos() []PathInfo {
	return f.GetPathInfo(nil)
}

func (f *ForeignObject) ReversePathInfos() []PathInfo {
	return f.GetReversePathInfo(nil)
}

func (f *ForeignObject) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	direct := true
	if f.ForwardPathDirect != nil {
		direct = *f.ForwardPathDirect
	}
	targets := f.ForeignRelatedFields()
	if f.ForwardTargetPK && f.TargetMeta != nil && f.TargetMeta.PK != nil {
		targets = []Field{f.TargetMeta.PK}
	}
	return []PathInfo{{
		FromOpts:         f.Meta,
		ToOpts:           f.TargetMeta,
		TargetFields:     targets,
		JoinField:        f,
		M2M:              false,
		Direct:           direct,
		FilteredRelation: filteredRelation,
	}}
}

func (f *ForeignObject) GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo {
	var targetFields []Field
	if f.Meta != nil && f.Meta.PK != nil {
		targetFields = []Field{f.Meta.PK}
	}
	var jf RelatedField = f
	if f.ReverseExtraRestriction != nil || f.EmptyJoiningFields {
		jf = &reverseForeignObjectJoinField{fo: f}
	}
	return []PathInfo{{
		FromOpts:         f.TargetMeta,
		ToOpts:           f.Meta,
		TargetFields:     targetFields,
		JoinField:        jf,
		M2M:              false,
		Direct:           false,
		FilteredRelation: filteredRelation,
	}}
}

type reverseForeignObjectJoinField struct {
	ForeignObject
	fo *ForeignObject
}

func (r *reverseForeignObjectJoinField) Name() string        { return r.fo.Name() }
func (r *reverseForeignObjectJoinField) Attname() string     { return r.fo.Attname() }
func (r *reverseForeignObjectJoinField) TargetModelMeta() *ModelMeta { return r.fo.Meta }
func (r *reverseForeignObjectJoinField) GetJoiningFields(reverseJoin bool) [][2]Field {
	if r.fo.EmptyJoiningFields {
		return nil
	}
	return r.fo.GetJoiningFields(reverseJoin)
}
func (r *reverseForeignObjectJoinField) ExtraJoinCondition(_ *Query, tableAlias, parentAlias string) (Expression, error) {
	if r.fo.ReverseExtraRestriction == nil {
		return nil, nil
	}
	return r.fo.ReverseExtraRestriction(tableAlias, parentAlias)
}
func (r *reverseForeignObjectJoinField) HasExtraRestriction() bool {
	return r.fo.ReverseExtraRestriction != nil
}
func (r *reverseForeignObjectJoinField) ForeignRelatedFields() []Field {
	pairs := r.fo.RelatedFields()
	out := make([]Field, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, p[0])
	}
	return out
}

// GetForeignObject returns the cached or DB-fetched related model for a ForeignObject field.
func GetForeignObject(ctx context.Context, db *conn.DB, inst Model, fieldName string) (Model, error) {
	if inst == nil || inst.ModelMeta() == nil {
		return nil, dberr.NewFieldError("GetForeignObject requires a non-nil model instance", nil)
	}
	meta := inst.ModelMeta()
	f, err := meta.GetField(fieldName)
	if err != nil {
		return nil, err
	}
	fo, ok := f.(*ForeignObject)
	if !ok {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s.%s is not a ForeignObject", meta.ObjectName, fieldName), nil)
	}
	if cached, hasCached := inst.State().GetCachedField(fo.Name()); hasCached {
		if cached == nil {
			if fo.IsNull() {
				return nil, nil
			}
			return nil, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s has no %s.", meta.ObjectName, fo.Name()), nil)
		}
		if cm, isModel := cached.(Model); isModel {
			if isNilModel(cm) {
				if fo.IsNull() {
					return nil, nil
				}
				return nil, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s has no %s.", meta.ObjectName, fo.Name()), nil)
			}
			return cm, nil
		}
	}
	if fo.TargetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s.%s has unresolved TargetMeta", meta.ObjectName, fo.Name()), nil)
	}

	pairs := fo.RelatedFields()
	if len(pairs) == 0 {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s.%s has no related field pairs", meta.ObjectName, fo.Name()), nil)
	}
	filterKV := make(KV, len(pairs))
	for _, p := range pairs {
		ff, tf := p[0], p[1]
		raw, gErr := inst.GetFieldValue(ff.Attname())
		if gErr != nil || raw == nil {
			if fo.IsNull() {
				return nil, nil
			}
			return nil, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s has no %s.", meta.ObjectName, fo.Name()), nil)
		}
		u, isNil, uErr := unwrapValue(raw)
		if uErr == nil {
			if isNil {
				if fo.IsNull() {
					return nil, nil
				}
				return nil, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s has no %s.", meta.ObjectName, fo.Name()), nil)
			}
			raw = u
		}
		if strings.HasSuffix(tf.InternalType(), "AutoField") && isZeroNumeric(raw) {
			if fo.IsNull() {
				return nil, nil
			}
			return nil, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s has no %s.", meta.ObjectName, fo.Name()), nil)
		}
		filterKV[tf.Name()] = raw
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	qs := NewBaseManager[Model](db, fo.TargetMeta).Filter(filterKV)
	if fo.ExtraDescriptorFilter != nil {
		for _, extra := range fo.ExtraDescriptorFilter(inst) {
			qs = qs.Filter(extra)
		}
	}
	res, gErr := qs.Get(ctx)
	if gErr != nil {
		if errors.Is(gErr, dberr.ErrObjectDoesNotExist) {
			inst.State().SetCachedField(fo.Name(), nil)
			if fo.IsNull() {
				return nil, nil
			}
			return nil, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s has no %s.", meta.ObjectName, fo.Name()), gErr)
		}
		return nil, gErr
	}
	inst.State().SetCachedField(fo.Name(), res)
	return res, nil
}

// SetForeignObject assigns val to a ForeignObject field on inst, updating local concrete fields
// (unless fo.SkipSetLocalFields is true) and caching the related model.
func SetForeignObject(inst Model, fieldName string, val Model) error {
	if inst == nil || inst.ModelMeta() == nil {
		return dberr.NewFieldError("SetForeignObject requires a non-nil model instance", nil)
	}
	meta := inst.ModelMeta()
	f, err := meta.GetField(fieldName)
	if err != nil {
		return err
	}
	fo, ok := f.(*ForeignObject)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("%s.%s is not a ForeignObject", meta.ObjectName, fieldName), nil)
	}
	return setForeignObjectField(inst, fo, val)
}

func setForeignObjectField(inst Model, fo *ForeignObject, val Model) error {
	if val == nil || isNilModel(val) {
		inst.State().SetCachedField(fo.Name(), nil)
		if !fo.SkipSetLocalFields {
			for _, p := range fo.RelatedFields() {
				ff := p[0]
				if ff.Attname() == fo.Name() {
					continue
				}
				_ = inst.SetFieldValue(ff.Attname(), nil)
			}
		}
		return nil
	}
	if fo.TargetMeta != nil {
		rmMeta := val.ModelMeta()
		if rmMeta == nil || !rmMeta.IsSubclass(fo.TargetMeta) {
			return dberr.NewFieldError(fmt.Sprintf("Cannot assign %v: \"%s.%s\" must be a %q instance.", val, inst.ModelMeta().ObjectName, fo.Name(), fo.TargetMeta.ObjectName), nil)
		}
	}
	inst.State().SetCachedField(fo.Name(), val)
	if !fo.SkipSetLocalFields {
		for _, p := range fo.RelatedFields() {
			ff, tf := p[0], p[1]
			v, err := val.GetFieldValue(tf.Attname())
			if err != nil {
				v = val.PK()
			} else if u, isNil, uerr := unwrapValue(v); uerr == nil {
				if isNil {
					v = nil
				} else {
					v = u
				}
			}
			if err := inst.SetFieldValue(ff.Attname(), v); err != nil {
				return err
			}
		}
	}
	return nil
}

func isZeroNumeric(v any) bool {
	switch x := v.(type) {
	case int:
		return x == 0
	case int64:
		return x == 0
	case int32:
		return x == 0
	case uint64:
		return x == 0
	case uint:
		return x == 0
	default:
		return false
	}
}

func (f *ForeignKey) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	tf := f.resolveTargetField()
	var targets []Field
	if tf != nil {
		targets = []Field{tf}
	}
	return []PathInfo{{
		FromOpts:         f.Meta,
		ToOpts:           f.TargetMeta,
		TargetFields:     targets,
		JoinField:        f,
		M2M:              false,
		Direct:           true,
		FilteredRelation: filteredRelation,
	}}
}

func (f *ForeignKey) GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo {
	if f.Meta == nil {
		return nil
	}
	return []PathInfo{{
		FromOpts:         f.TargetMeta,
		ToOpts:           f.Meta,
		TargetFields:     []Field{f.Meta.PK},
		JoinField:        f,
		M2M:              false,
		Direct:           false,
		FilteredRelation: filteredRelation,
	}}
}

type choicesOptions struct {
	includeBlank   bool
	blankChoices   []Choice
	limitChoicesTo *QNode
	hasLimit       bool
	ordering       []string
}

// GetChoicesOption configures ForeignKey/ReverseRelation.GetChoices.
type GetChoicesOption func(*choicesOptions)

// WithIncludeBlank toggles prepending blank choices (default true).
func WithIncludeBlank(include bool) GetChoicesOption {
	return func(o *choicesOptions) { o.includeBlank = include }
}

// WithBlankChoices overrides the blank choice entries prepended when includeBlank is true.
func WithBlankChoices(choices ...Choice) GetChoicesOption {
	return func(o *choicesOptions) { o.blankChoices = choices }
}

// WithChoicesLimitTo sets or clears limit_choices_to filtering.
func WithChoicesLimitTo(q *QNode) GetChoicesOption {
	return func(o *choicesOptions) {
		o.limitChoicesTo = q
		o.hasLimit = true
	}
}

// WithChoicesOrdering sets explicit ORDER BY fields for relation GetChoices.
func WithChoicesOrdering(fields ...string) GetChoicesOption {
	return func(o *choicesOptions) {
		o.ordering = append([]string(nil), fields...)
	}
}

func resolveChoiceLabel(obj Model) string {
	if s, ok := obj.(fmt.Stringer); ok {
		return s.String()
	}
	return fmt.Sprintf("%v", obj.PK())
}

func buildQueryChoices(
	ctx context.Context,
	db *conn.DB,
	targetMeta *ModelMeta,
	targetField Field,
	defaultLimit *QNode,
	opts ...GetChoicesOption,
) ([]Choice, error) {
	cfg := choicesOptions{
		includeBlank: true,
		blankChoices: []Choice{{Value: "", Label: "---------"}},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if targetMeta == nil {
		return nil, dberr.NewFieldError("relation has no target ModelMeta", nil)
	}
	qs := NewManager[Model](db, targetMeta).All()
	limit := defaultLimit
	if cfg.hasLimit {
		limit = cfg.limitChoicesTo
	}
	if limit != nil {
		qs = qs.Filter(limit)
	}
	if len(cfg.ordering) > 0 {
		orderArgs := make([]any, len(cfg.ordering))
		for i, o := range cfg.ordering {
			orderArgs[i] = o
		}
		qs = qs.OrderBy(orderArgs...)
	}
	objs, err := qs.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, 0, len(objs)+len(cfg.blankChoices))
	if cfg.includeBlank {
		out = append(out, cfg.blankChoices...)
	}
	for _, obj := range objs {
		val := obj.PK()
		if targetField != nil {
			if fv, ferr := obj.GetFieldValue(targetField.Attname()); ferr == nil {
				if u, isNil, uerr := unwrapValue(fv); uerr == nil && !isNil {
					val = u
				} else if !isNil {
					val = fv
				}
			}
		}
		out = append(out, Choice{Value: val, Label: resolveChoiceLabel(obj)})
	}
	return out, nil
}

// GetChoices returns form/selection choices for this ForeignKey, matching Django's Field.get_choices.
func (f *ForeignKey) GetChoices(ctx context.Context, db *conn.DB, opts ...GetChoicesOption) ([]Choice, error) {
	cfg := choicesOptions{
		includeBlank: true,
		blankChoices: []Choice{{Value: "", Label: "---------"}},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if staticChoices := GetFieldChoices(f, false); len(staticChoices) > 0 || f.HasChoices {
		return GetFieldChoices(f, cfg.includeBlank, cfg.blankChoices...), nil
	}
	targetField := f.resolveTargetField()
	if targetField == nil && f.TargetMeta != nil {
		targetField = f.TargetMeta.PK
	}
	return buildQueryChoices(ctx, db, f.TargetMeta, targetField, f.LimitChoicesTo, opts...)
}

// --- OneToOneField ---

// OneToOneField represents Django's OneToOneField.
type OneToOneField struct {
	ForeignKey
}

// NewOneToOneField constructs a OneToOneField (Unique: true by default).
func NewOneToOneField(name, targetModel string, opts ...RelationOption) *OneToOneField {
	fk := NewForeignKey(name, targetModel)
	fk.Unique = true
	fk.DBIndex = false
	o2o := &OneToOneField{ForeignKey: *fk}
	for _, opt := range opts {
		if opt != nil {
			opt(o2o)
		}
	}
	if o2o.FieldAttname == "" {
		o2o.FieldAttname = o2o.FieldName + "_id"
	}
	if o2o.DBColumn == "" {
		o2o.DBColumn = o2o.FieldAttname
	}
	return o2o
}

func (f *OneToOneField) InternalType() string { return "OneToOneField" }
func (f *OneToOneField) GetLookup(name string) (LookupConstructor, bool) {
	return f.defaultLookupFor("OneToOneField", name)
}
func (f *OneToOneField) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransformFor("OneToOneField", name)
}
func (f *OneToOneField) Clone() Field         { cp := *f; return &cp }
func (f *OneToOneField) GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo {
	paths := f.ForeignKey.GetReversePathInfo(filteredRelation)
	for i := range paths {
		paths[i].SingleValued = true
	}
	return paths
}

// --- ManyToManyField ---

// ManyToManyField represents Django's ManyToManyField.
type ManyToManyField struct {
	BaseField
	TargetModel      string
	TargetMeta       *ModelMeta
	ThroughModel     string
	Through          *ModelMeta
	ThroughFields    [2]string
	Symmetrical      bool
	RelatedName      string
	RelatedQueryName string
	DBTable          string
	DBConstraint     bool
	Swappable        bool
	LimitChoicesTo   *QNode
	RemoteRel        *ManyToManyRel
}

// NewManyToManyField constructs a ManyToManyField.
func NewManyToManyField(name, targetModel string, opts ...RelationOption) *ManyToManyField {
	m2m := &ManyToManyField{
		BaseField: BaseField{
			FieldName:    name,
			FieldAttname: name,
			DBColumn:     "",
			Editable:     true,
		},
		TargetModel:  targetModel,
		DBConstraint: true,
		Symmetrical:  true,
		Swappable:    true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m2m)
		}
	}
	return m2m
}

func (f *ManyToManyField) InternalType() string            { return "ManyToManyField" }
func (f *ManyToManyField) IsConcrete() bool                { return false }
func (f *ManyToManyField) IsRelation() bool                { return true }
func (f *ManyToManyField) IsManyToMany() bool              { return true }
func (f *ManyToManyField) TargetModelMeta() *ModelMeta     { return f.TargetMeta }
func (f *ManyToManyField) RemoteFieldRel() ReverseRelation { return f.RemoteRel }

func (f *ManyToManyField) GetPrepValue(val any) (any, error) {
	if f.TargetMeta != nil && f.TargetMeta.PK != nil {
		if m, ok := val.(Model); ok {
			return m.PK(), nil
		}
		return f.TargetMeta.PK.GetPrepValue(val)
	}
	return val, nil
}
func (f *ManyToManyField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if f.TargetMeta != nil && f.TargetMeta.PK != nil {
		return f.TargetMeta.PK.GetDBPrepValue(val, b, prepared)
	}
	return val, nil
}
func (f *ManyToManyField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	return f.GetDBPrepValue(val, b, false)
}
func (f *ManyToManyField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return val, nil
}
func (f *ManyToManyField) PreSave(model Model, add bool) (any, error) { return nil, nil }
func (f *ManyToManyField) DBType(b backend.Backend) string            { return "" }
func (f *ManyToManyField) ColumnSpec(_ *Registry, _ backend.Backend) (backend.ColumnSpec, error) {
	return backend.ColumnSpec{}, dberr.NewFieldError("ManyToManyField has no direct column", nil)
}
func (f *ManyToManyField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *ManyToManyField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("ManyToManyField", name) }
func (f *ManyToManyField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("ManyToManyField", name) }
func (f *ManyToManyField) Clone() Field                                      { cp := *f; return &cp }

func (f *ManyToManyField) ForeignRelatedFields() []Field {
	if f.TargetMeta != nil && f.TargetMeta.PK != nil {
		return []Field{f.TargetMeta.PK}
	}
	return nil
}

func (f *ManyToManyField) RelatedFields() [][2]Field { return nil }

// ValueFromObject returns related instances for obj, returning an empty slice without querying if obj has no PK.
func (f *ManyToManyField) ValueFromObject(ctx context.Context, db *conn.DB, obj Model) ([]Model, error) {
	if obj == nil || obj.PK() == nil || isGoZeroValue(obj.PK()) {
		return []Model{}, nil
	}
	mgr, err := NewManyRelatedManager(db, obj, f)
	if err != nil {
		return nil, err
	}
	return mgr.All().Fetch(ctx)
}

// GetChoices returns form/selection choices for this ManyToManyField, matching
// Django's Field.get_choices(include_blank=...).
func (f *ManyToManyField) GetChoices(ctx context.Context, db *conn.DB, includeBlank bool) ([]Choice, error) {
	if len(f.Choices) > 0 {
		out := make([]Choice, 0, len(f.Choices)+1)
		if includeBlank {
			out = append(out, Choice{Value: "", Label: "---------"})
		}
		out = append(out, f.Choices...)
		return out, nil
	}
	if f.TargetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("ManyToManyField %q has no TargetMeta", f.FieldName), nil)
	}
	_, toRel := f.throughLinkFields()
	var targetField Field
	if toRel != nil {
		if ff := toRel.ForeignRelatedFields(); len(ff) > 0 {
			targetField = ff[0]
		}
	}
	if targetField == nil {
		targetField = f.TargetMeta.PK
	}
	objs, err := NewManager[Model](db, f.TargetMeta).All().Fetch(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, 0, len(objs)+1)
	if includeBlank {
		out = append(out, Choice{Value: "", Label: "---------"})
	}
	for _, obj := range objs {
		val := obj.PK()
		if targetField != nil {
			if fv, ferr := obj.GetFieldValue(targetField.Attname()); ferr == nil {
				if u, isNil, uerr := unwrapValue(fv); uerr == nil && !isNil {
					val = u
				} else {
					val = fv
				}
			}
		}
		out = append(out, Choice{Value: val, Label: fmt.Sprint(obj)})
	}
	return out, nil
}

func (f *ManyToManyField) throughLinkFields() (fromRel, toRel RelatedField) {
	if f.Through == nil {
		return nil, nil
	}
	if f.ThroughFields[0] != "" && f.ThroughFields[1] != "" {
		if ff, err := f.Through.GetField(f.ThroughFields[0]); err == nil {
			fromRel, _ = asRelField(ff)
		}
		if tf, err := f.Through.GetField(f.ThroughFields[1]); err == nil {
			toRel, _ = asRelField(tf)
		}
		if fromRel != nil && toRel != nil {
			return fromRel, toRel
		}
	}
	throughConcrete := f.Through.GetConcreteModel()
	if throughConcrete == nil {
		throughConcrete = f.Through
	}
	var srcConcrete, tgtConcrete *ModelMeta
	if f.Meta != nil {
		srcConcrete = f.Meta.GetConcreteModel()
	}
	if f.TargetMeta != nil {
		tgtConcrete = f.TargetMeta.GetConcreteModel()
	}
	for _, lf := range throughConcrete.Fields {
		if o2o, ok := lf.(*OneToOneField); ok && o2o.ParentLink {
			continue
		}
		rf, ok := asRelField(lf)
		if !ok {
			continue
		}
		var rfTargetConcrete *ModelMeta
		if rf.TargetModelMeta() != nil {
			rfTargetConcrete = rf.TargetModelMeta().GetConcreteModel()
		}
		if fromRel == nil && (rf.TargetModelMeta() == f.Meta || (srcConcrete != nil && rfTargetConcrete == srcConcrete)) {
			fromRel = rf
			continue
		}
		if toRel == nil && (rf.TargetModelMeta() == f.TargetMeta || (tgtConcrete != nil && rfTargetConcrete == tgtConcrete)) {
			toRel = rf
		}
	}
	return fromRel, toRel
}

func asRelField(f Field) (RelatedField, bool) {
	switch v := f.(type) {
	case *ForeignKey:
		return v, true
	case *OneToOneField:
		return v, true
	case *ForeignObject:
		return v, true
	default:
		return nil, false
	}
}

func asFK(f Field) (*ForeignKey, bool) {
	switch v := f.(type) {
	case *ForeignKey:
		return v, true
	case *OneToOneField:
		return &v.ForeignKey, true
	default:
		return nil, false
	}
}

func (f *ManyToManyField) GetJoiningFields(reverseJoin bool) [][2]Field {
	return nil
}

func (f *ManyToManyField) getPathInfo(direct bool, filteredRelation *FilteredRelation) []PathInfo {
	fromFK, toFK := f.throughLinkFields()
	if fromFK == nil || toFK == nil || f.Through == nil {
		return nil
	}
	var join1Infos, join2Infos []PathInfo
	if direct {
		join1Infos = fromFK.GetReversePathInfo(nil)
		join2Infos = toFK.GetPathInfo(filteredRelation)
	} else {
		join1Infos = toFK.GetReversePathInfo(nil)
		join2Infos = fromFK.GetPathInfo(filteredRelation)
	}
	for i := range join1Infos {
		join1Infos[i].M2M = true
	}
	for i := range join2Infos {
		join2Infos[i].M2M = true
	}
	var intermediateInfos []PathInfo
	if len(join1Infos) > 0 && len(join2Infos) > 0 {
		join1Final := join1Infos[len(join1Infos)-1].ToOpts
		join2Initial := join2Infos[0].FromOpts
		if join1Final != nil && join2Initial != nil && join1Final.GetConcreteModel() != join2Initial.GetConcreteModel() {
			if join1Final.IsSubclass(join2Initial) {
				intermediateInfos = join1Final.GetPathToParent(join2Initial)
			} else {
				intermediateInfos = join2Initial.GetPathFromParent(join1Final)
			}
		}
	}
	out := make([]PathInfo, 0, len(join1Infos)+len(intermediateInfos)+len(join2Infos))
	out = append(out, join1Infos...)
	out = append(out, intermediateInfos...)
	out = append(out, join2Infos...)
	return out
}

func (f *ManyToManyField) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	return f.getPathInfo(true, filteredRelation)
}

func (f *ManyToManyField) GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo {
	return f.getPathInfo(false, filteredRelation)
}

// M2MDBTable returns the database table name of the intermediary model.
func (f *ManyToManyField) M2MDBTable() string {
	if f.Through != nil && f.Through.DBTable != "" {
		return f.Through.DBTable
	}
	if f.DBTable != "" {
		return f.DBTable
	}
	if f.Meta != nil {
		return f.Meta.DBTable + "_" + f.Name()
	}
	return ""
}

// M2MColumnName returns the column name on the intermediary table pointing to the source model.
func (f *ManyToManyField) M2MColumnName() string {
	fromRel, _ := f.throughLinkFields()
	if fromRel != nil {
		return fromRel.Column()
	}
	return ""
}

// M2MReverseName returns the column name on the intermediary table pointing to the target model.
func (f *ManyToManyField) M2MReverseName() string {
	_, toRel := f.throughLinkFields()
	if toRel != nil {
		return toRel.Column()
	}
	return ""
}

// --- Reverse Relation Descriptors ---

// ManyToOneRel represents the reverse side of a ForeignKey on the target model.
type ManyToOneRel struct {
	FieldRel         RelatedField
	ModelMeta        *ModelMeta // Target model (owning this ReverseRelation)
	RelatedModelMeta *ModelMeta // Source model (declaring the forward FK)
	FieldName        string
	RelName          string
	RelQueryName     string
	Hidden           bool
}

func (r *ManyToOneRel) Name() string { return r.RelName }
func (r *ManyToOneRel) AccessorName() string {
	if r.Hidden {
		return ""
	}
	return r.RelName
}
func (r *ManyToOneRel) QueryName() string        { return r.RelQueryName }
func (r *ManyToOneRel) Field() RelatedField      { return r.FieldRel }
func (r *ManyToOneRel) Model() *ModelMeta        { return r.ModelMeta }
func (r *ManyToOneRel) RelatedModel() *ModelMeta { return r.RelatedModelMeta }
func (r *ManyToOneRel) IsOneToOne() bool         { return false }
func (r *ManyToOneRel) IsManyToMany() bool       { return false }
func (r *ManyToOneRel) IsMultiple() bool         { return true }
func (r *ManyToOneRel) IsHidden() bool           { return r.Hidden }
func (r *ManyToOneRel) TargetField() Field {
	if r.FieldRel != nil {
		if ff := r.FieldRel.ForeignRelatedFields(); len(ff) > 0 {
			return ff[0]
		}
	}
	if r.ModelMeta != nil {
		return r.ModelMeta.PK
	}
	return nil
}
func (r *ManyToOneRel) GetJoiningFields() [][2]Field {
	if r.FieldRel == nil {
		return nil
	}
	return r.FieldRel.GetJoiningFields(true)
}
func (r *ManyToOneRel) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	if r.FieldRel == nil {
		return nil
	}
	return r.FieldRel.GetReversePathInfo(filteredRelation)
}

// GetChoices returns selection choices for this reverse relation, matching Django's ForeignObjectRel.get_choices.
func (r *ManyToOneRel) GetChoices(ctx context.Context, db *conn.DB, opts ...GetChoicesOption) ([]Choice, error) {
	var targetField Field
	if r.RelatedModelMeta != nil {
		targetField = r.RelatedModelMeta.PK
	}
	return buildQueryChoices(ctx, db, r.RelatedModelMeta, targetField, nil, opts...)
}

// OneToOneRel represents the reverse side of a OneToOneField on the target model.
type OneToOneRel struct {
	ManyToOneRel
}

func (r *OneToOneRel) IsOneToOne() bool { return true }
func (r *OneToOneRel) IsMultiple() bool { return false }
func (r *OneToOneRel) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	if r.FieldRel == nil {
		return nil
	}
	paths := r.FieldRel.GetReversePathInfo(filteredRelation)
	for i := range paths {
		paths[i].SingleValued = true
	}
	return paths
}

// ManyToManyRel represents the reverse side of a ManyToManyField on the target model.
type ManyToManyRel struct {
	FieldRel         *ManyToManyField
	ModelMeta        *ModelMeta
	RelatedModelMeta *ModelMeta
	Through          *ModelMeta
	ThroughFields    [2]string
	Symmetrical      bool
	RelName          string
	RelQueryName     string
	Hidden           bool
}

func (r *ManyToManyRel) Name() string { return r.RelName }
func (r *ManyToManyRel) AccessorName() string {
	if r.Hidden {
		return ""
	}
	return r.RelName
}
func (r *ManyToManyRel) QueryName() string        { return r.RelQueryName }
func (r *ManyToManyRel) Field() RelatedField      { return r.FieldRel }
func (r *ManyToManyRel) Model() *ModelMeta        { return r.ModelMeta }
func (r *ManyToManyRel) RelatedModel() *ModelMeta { return r.RelatedModelMeta }
func (r *ManyToManyRel) IsOneToOne() bool         { return false }
func (r *ManyToManyRel) IsManyToMany() bool       { return true }
func (r *ManyToManyRel) IsMultiple() bool         { return true }
func (r *ManyToManyRel) IsHidden() bool           { return r.Hidden }
func (r *ManyToManyRel) TargetField() Field {
	if r.ModelMeta != nil {
		return r.ModelMeta.PK
	}
	return nil
}
func (r *ManyToManyRel) GetJoiningFields() [][2]Field {
	return nil
}
func (r *ManyToManyRel) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	if r.FieldRel == nil {
		return nil
	}
	return r.FieldRel.GetReversePathInfo(filteredRelation)
}

// GetChoices returns selection choices for this reverse M2M relation.
func (r *ManyToManyRel) GetChoices(ctx context.Context, db *conn.DB, opts ...GetChoicesOption) ([]Choice, error) {
	var targetField Field
	if r.RelatedModelMeta != nil {
		targetField = r.RelatedModelMeta.PK
	}
	return buildQueryChoices(ctx, db, r.RelatedModelMeta, targetField, nil, opts...)
}

// Helper for diagnostics
func fmtFieldErr(model *ModelMeta, field string) error {
	modelName := ""
	if model != nil {
		modelName = model.ObjectName
	}
	return dberr.NewFieldDoesNotExistError(modelName, field, fmt.Sprintf("%s has no field %q", modelName, field), nil)
}
