package orm

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Model is the runtime interface implemented by generated and dynamic ORM models.
type Model interface {
	ModelMeta() *ModelMeta
	State() *ModelState
	GetFieldValue(attname string) (any, error)
	SetFieldValue(attname string, val any) error
	PK() any
	SetPK(val any) error
}

// ModelState tracks persistence state, deferred fields, relation caches,
// and pending F()/Expression assignments for a model instance.
type ModelState struct {
	Adding                 bool
	DB                     string
	DeferredFields         map[string]struct{}
	FieldsCache            map[string]any
	CachedFKVals           map[string]any
	PrefetchedObjectsCache map[string]any
	PendingExprs           map[string]Expression
	Annotations            map[string]any
	Extra                  map[string]any
	UpdateFields           []string
	UnsetFields            map[string]struct{}
	AutoParentCache        map[string]struct{}
	FromDBValues           map[string]any
}

// SetFromDBValue stores the raw value returned by Field.FromDBValue for attname.
func (s *ModelState) SetFromDBValue(attname string, val any) {
	if s.FromDBValues == nil {
		s.FromDBValues = make(map[string]any)
	}
	s.FromDBValues[attname] = val
}

// GetFromDBValue retrieves the value returned by Field.FromDBValue for attname.
func (s *ModelState) GetFromDBValue(attname string) (any, bool) {
	if s.FromDBValues == nil {
		return nil, false
	}
	v, ok := s.FromDBValues[attname]
	return v, ok
}

// MarkFieldUnset marks attname as explicitly unset on creation.
func (s *ModelState) MarkFieldUnset(attname string) {
	if s.UnsetFields == nil {
		s.UnsetFields = make(map[string]struct{})
	}
	s.UnsetFields[attname] = struct{}{}
}

// IsFieldUnset reports whether attname was explicitly marked unset.
func (s *ModelState) IsFieldUnset(attname string) bool {
	if s.UnsetFields == nil {
		return false
	}
	_, ok := s.UnsetFields[attname]
	return ok
}

// ClearFieldUnset clears attname from UnsetFields.
func (s *ModelState) ClearFieldUnset(attname string) {
	if s.UnsetFields != nil {
		delete(s.UnsetFields, attname)
	}
}

// ClearUnsetFields clears UnsetFields after persistence.
func (s *ModelState) ClearUnsetFields() {
	s.UnsetFields = nil
}

// SetExtra stores an extra() select value on the instance state.
func (s *ModelState) SetExtra(name string, val any) {
	if s.Extra == nil {
		s.Extra = make(map[string]any)
	}
	s.Extra[name] = val
}

// GetExtra retrieves an extra() select value from the instance state.
func (s *ModelState) GetExtra(name string) (any, bool) {
	if s.Extra == nil {
		return nil, false
	}
	v, ok := s.Extra[name]
	return v, ok
}

// SetAnnotation stores a query annotation value on the instance state.
func (s *ModelState) SetAnnotation(name string, val any) {
	if s.Annotations == nil {
		s.Annotations = make(map[string]any)
	}
	s.Annotations[name] = val
}

// GetAnnotation retrieves a query annotation value from the instance state.
func (s *ModelState) GetAnnotation(name string) (any, bool) {
	if s.Annotations == nil {
		return nil, false
	}
	v, ok := s.Annotations[name]
	return v, ok
}

// SetPrefetched stores prefetched related model instances for lookup name.
func (s *ModelState) SetPrefetched(name string, objs []Model) {
	if s.PrefetchedObjectsCache == nil {
		s.PrefetchedObjectsCache = make(map[string]any)
	}
	s.PrefetchedObjectsCache[name] = objs
}

// Prefetched retrieves prefetched related model instances for lookup name.
func (s *ModelState) Prefetched(name string) ([]Model, bool) {
	if s.PrefetchedObjectsCache == nil {
		return nil, false
	}
	raw, ok := s.PrefetchedObjectsCache[name]
	if !ok {
		return nil, false
	}
	if list, ok := raw.([]Model); ok {
		return list, true
	}
	return nil, false
}

// SetPendingExpr stores an Expression (such as F("count").Add(1)) to be evaluated
// in SQL on the next Save for fieldName.
func (s *ModelState) SetPendingExpr(fieldName string, expr Expression) {
	if s.PendingExprs == nil {
		s.PendingExprs = make(map[string]Expression)
	}
	if expr == nil {
		delete(s.PendingExprs, fieldName)
		return
	}
	s.PendingExprs[fieldName] = expr
}

// GetPendingExpr retrieves any pending Expression for fieldName or attname.
func (s *ModelState) GetPendingExpr(name, attname string) (Expression, bool) {
	if len(s.PendingExprs) == 0 {
		return nil, false
	}
	if expr, ok := s.PendingExprs[name]; ok {
		return expr, true
	}
	if attname != "" {
		if expr, ok := s.PendingExprs[attname]; ok {
			return expr, true
		}
	}
	return nil, false
}

// ClearPendingExprs clears all pending expressions after a successful Save or Refresh.
func (s *ModelState) ClearPendingExprs() {
	s.PendingExprs = nil
}

// SetCachedField caches a related model instance for fieldName.
func (s *ModelState) SetCachedField(fieldName string, val any) {
	if s.FieldsCache == nil {
		s.FieldsCache = make(map[string]any)
	}
	s.FieldsCache[fieldName] = val
	if s.AutoParentCache != nil {
		delete(s.AutoParentCache, fieldName)
	}
}

// MarkAutoParentCached marks fieldName as implicitly populated by MTI parent instantiation
// (not an explicit select_related/prefetch_related fetch).
func (s *ModelState) MarkAutoParentCached(fieldName string) {
	if s.AutoParentCache == nil {
		s.AutoParentCache = make(map[string]struct{})
	}
	s.AutoParentCache[fieldName] = struct{}{}
}

// IsAutoParentCached reports whether fieldName was implicitly populated from MTI parent columns.
func (s *ModelState) IsAutoParentCached(fieldName string) bool {
	if s.AutoParentCache == nil {
		return false
	}
	_, ok := s.AutoParentCache[fieldName]
	return ok
}

// GetCachedField returns a cached related model instance if present.
func (s *ModelState) GetCachedField(fieldName string) (any, bool) {
	if s.FieldsCache == nil {
		return nil, false
	}
	v, ok := s.FieldsCache[fieldName]
	return v, ok
}

// DeleteCachedField removes a cached related model instance.
func (s *ModelState) DeleteCachedField(fieldName string) {
	if s.FieldsCache != nil {
		delete(s.FieldsCache, fieldName)
	}
	if s.AutoParentCache != nil {
		delete(s.AutoParentCache, fieldName)
	}
}

// SetCachedFKVal records the FK attname value corresponding to a cached related model.
func (s *ModelState) SetCachedFKVal(fieldName string, val any) {
	if s.CachedFKVals == nil {
		s.CachedFKVals = make(map[string]any)
	}
	s.CachedFKVals[fieldName] = val
}

// GetCachedFKVal returns the recorded FK attname value when the related model was cached.
func (s *ModelState) GetCachedFKVal(fieldName string) (any, bool) {
	if s.CachedFKVals == nil {
		return nil, false
	}
	v, ok := s.CachedFKVals[fieldName]
	return v, ok
}

// DeleteCachedFKVal removes a recorded FK attname value for fieldName.
func (s *ModelState) DeleteCachedFKVal(fieldName string) {
	if s.CachedFKVals != nil {
		delete(s.CachedFKVals, fieldName)
	}
}

// IsDeferred reports whether attname is currently deferred.
func (s *ModelState) IsDeferred(attname string) bool {
	if s.DeferredFields == nil {
		return false
	}
	_, ok := s.DeferredFields[attname]
	return ok
}

// MarkDeferred marks the given field attnames as deferred.
func (s *ModelState) MarkDeferred(attnames ...string) {
	if s.DeferredFields == nil {
		s.DeferredFields = make(map[string]struct{})
	}
	for _, a := range attnames {
		s.DeferredFields[a] = struct{}{}
	}
}

// ClearDeferred removes the given field attnames from DeferredFields.
func (s *ModelState) ClearDeferred(attnames ...string) {
	if s.DeferredFields == nil {
		return
	}
	for _, a := range attnames {
		delete(s.DeferredFields, a)
	}
}

// BaseModel may be embedded in model structs to provide ModelState management.
// A zero-value BaseModel lazily initializes Adding: true on first State() call.
type BaseModel struct {
	state *ModelState
}

// State returns the ModelState, initializing it with Adding: true if nil.
func (b *BaseModel) State() *ModelState {
	if b.state == nil {
		b.state = &ModelState{Adding: true}
	}
	return b.state
}

// DynamicModel is a map-backed Model implementation used for auto-created M2M
// through tables and dynamic test models.
type DynamicModel struct {
	BaseModel
	Meta   *ModelMeta
	Values map[string]any
}

// NewDynamicModel constructs a DynamicModel initialized with field defaults.
func NewDynamicModel(meta *ModelMeta) *DynamicModel {
	m := &DynamicModel{
		Meta:   meta,
		Values: make(map[string]any),
	}
	if meta != nil {
		for _, f := range meta.ConcreteFields {
			if f.HasDefault() {
				m.Values[f.Attname()] = f.GetDefault()
			}
		}
	}
	return m
}

func (d *DynamicModel) ModelMeta() *ModelMeta { return d.Meta }

func (d *DynamicModel) GetFieldValue(attname string) (any, error) {
	if d.Meta != nil {
		if f, err := d.Meta.GetField(attname); err == nil {
			if v, ok := d.Values[f.Attname()]; ok {
				return v, nil
			}
			if v, ok := d.Values[f.Name()]; ok {
				return v, nil
			}
			return nil, nil
		}
		return nil, dberr.NewFieldDoesNotExistError(d.Meta.ObjectName, attname, "", nil)
	}
	return d.Values[attname], nil
}

func (d *DynamicModel) SetFieldValue(attname string, val any) error {
	if d.Values == nil {
		d.Values = make(map[string]any)
	}
	if d.Meta != nil {
		f, err := d.Meta.GetField(attname)
		if err != nil {
			return err
		}
		d.Values[f.Attname()] = val
		return nil
	}
	d.Values[attname] = val
	return nil
}

func (d *DynamicModel) PK() any {
	if d.Meta == nil || d.Meta.PK == nil {
		return nil
	}
	if d.Meta.IsCompositePK() {
		vals := make([]any, len(d.Meta.CompositePKFields))
		for i, pkf := range d.Meta.CompositePKFields {
			vals[i] = d.Values[pkf.Attname()]
		}
		return vals
	}
	return d.Values[d.Meta.PK.Attname()]
}

func (d *DynamicModel) SetPK(val any) error {
	if d.Meta == nil || d.Meta.PK == nil {
		return dberr.NewFieldError("model has no primary key", nil)
	}
	if d.Values == nil {
		d.Values = make(map[string]any)
	}
	if d.Meta.IsCompositePK() {
		if val == nil {
			for _, pkf := range d.Meta.CompositePKFields {
				d.Values[pkf.Attname()] = nil
			}
			return nil
		}
		vals, ok := toTupleAnySlice(val)
		if !ok {
			return dberr.NewFieldError("'pk' must be a list or a tuple.", nil)
		}
		if len(vals) != len(d.Meta.CompositePKFields) {
			return dberr.NewFieldError(fmt.Sprintf("'pk' must have %d elements.", len(d.Meta.CompositePKFields)), nil)
		}
		for i, pkf := range d.Meta.CompositePKFields {
			d.Values[pkf.Attname()] = vals[i]
		}
		return nil
	}
	d.Values[d.Meta.PK.Attname()] = val
	return nil
}

// --- Save Options & Logic ---

// ModelBaseMeta is a sentinel ModelMeta representing django.db.models.Model
// for WithForceInsertParents (matching Django's force_insert=(models.Model,)).
var ModelBaseMeta = &ModelMeta{ObjectName: "Model"}

type saveConfig struct {
	forceInsertSet bool
	forceInsertVal any
	forceUpdate    bool
	updateFields   []string
	hasUpdateSet   bool
	raw            bool
	using          string
}

// SaveOption configures Save and SaveBase.
type SaveOption func(*saveConfig)

// WithForceInsert forces Save to perform an INSERT rather than attempting UPDATE.
func WithForceInsert() SaveOption {
	return func(c *saveConfig) {
		c.forceInsertSet = true
		c.forceInsertVal = true
	}
}

// WithForceInsertParents configures Django's force_insert=(Parent1, Parent2, ...) tuple semantics.
// Passing no metas corresponds to force_insert=() (do not force insert).
func WithForceInsertParents(metas ...*ModelMeta) SaveOption {
	return func(c *saveConfig) {
		c.forceInsertSet = true
		c.forceInsertVal = metas
	}
}

// WithForceInsertValue configures force_insert with an arbitrary value (bool, []*ModelMeta, or []any)
// and validates it according to Django's _validate_force_insert rules.
func WithForceInsertValue(val any) SaveOption {
	return func(c *saveConfig) {
		c.forceInsertSet = true
		c.forceInsertVal = val
	}
}

// WithForceUpdate forces Save to perform an UPDATE and error if 0 rows match.
func WithForceUpdate() SaveOption {
	return func(c *saveConfig) { c.forceUpdate = true }
}

// WithUpdateFields restricts UPDATE to the specified field names/attnames.
func WithUpdateFields(fields ...string) SaveOption {
	return func(c *saveConfig) {
		c.hasUpdateSet = true
		c.updateFields = append(c.updateFields, fields...)
	}
}

// WithRaw skips PreSave hooks (auto_now / auto_now_add) and parent saving.
func WithRaw() SaveOption {
	return func(c *saveConfig) { c.raw = true }
}

// WithUsing records the database alias for ModelState.DB.
func WithUsing(alias string) SaveOption {
	return func(c *saveConfig) { c.using = alias }
}

// Save persists model to db using Django 5.2 save / save_base semantics.
func Save(ctx context.Context, db *conn.DB, model Model, opts ...SaveOption) error {
	if model == nil {
		return dberr.NewFieldError("cannot save nil model", nil)
	}
	meta := model.ModelMeta()
	if meta == nil {
		return dberr.NewFieldError("model has nil ModelMeta", nil)
	}
	if meta.CustomSave != nil {
		return meta.CustomSave(ctx, db, model, opts...)
	}
	return SaveBase(ctx, db, model, opts...)
}

// SaveBase executes Django's save_base logic directly (bypassing CustomSave).
func SaveBase(ctx context.Context, db *conn.DB, model Model, opts ...SaveOption) error {
	if model == nil {
		return dberr.NewFieldError("cannot save nil model", nil)
	}
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	var cfg saveConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	originMeta := model.ModelMeta()
	concreteMeta := originMeta.GetConcreteModel()
	state := model.State()
	resolvedDB, err := resolveRoutedDB(db, db.Connections(), cfg.using, originMeta, true, model)
	if err != nil {
		return err
	}
	db = resolvedDB
	using := cfg.using
	if using == "" {
		using = dbAliasOrDefault(db)
	}

	var forceInsertTargets []*ModelMeta
	if !cfg.raw {
		var err error
		forceInsertTargets, err = validateForceInsert(originMeta, cfg.forceInsertSet, cfg.forceInsertVal)
		if err != nil {
			return err
		}
	}

	if len(forceInsertTargets) > 0 && (cfg.forceUpdate || (cfg.hasUpdateSet && len(cfg.updateFields) > 0)) {
		return dberr.NewFieldError("Cannot force both insert and updating in model saving.", nil)
	}

	var updateFieldsSet map[string]struct{}
	if cfg.hasUpdateSet {
		if len(cfg.updateFields) == 0 {
			// Empty update_fields is a no-op in Django 5.2.
			return nil
		}
		allowed := originMeta.NonPKConcreteFieldNames()
		var bad []string
		updateFieldsSet = make(map[string]struct{}, len(cfg.updateFields))
		for _, uf := range cfg.updateFields {
			if _, ok := allowed[uf]; !ok {
				bad = append(bad, uf)
			} else {
				updateFieldsSet[uf] = struct{}{}
			}
		}
		if len(bad) > 0 {
			return dberr.NewFieldError(
				fmt.Sprintf(
					"The following fields do not exist in this model, are m2m fields, primary keys, or are non-concrete fields: %s",
					strings.Join(bad, ", "),
				),
				nil,
			)
		}
		state.UpdateFields = append([]string(nil), cfg.updateFields...)
		defer func() { state.UpdateFields = nil }()

		if !cfg.raw && len(state.DeferredFields) > 0 && using == state.DB {
			var toRefresh []string
			for _, f := range originMeta.ConcreteFields {
				if !state.IsDeferred(f.Attname()) {
					continue
				}
				_, byName := updateFieldsSet[f.Name()]
				_, byAtt := updateFieldsSet[f.Attname()]
				if !byName && !byAtt {
					continue
				}
				if val, err := model.GetFieldValue(f.Attname()); err == nil && isDeferredFieldZero(val) {
					toRefresh = append(toRefresh, f.Attname())
				}
			}
			if len(toRefresh) > 0 {
				if err := RefreshFromDB(ctx, db, model, WithRefreshFields(toRefresh...), WithFromDB(using)); err != nil {
					return err
				}
			}
		}
	} else if !cfg.raw && len(forceInsertTargets) == 0 && len(state.DeferredFields) > 0 && using == state.DB {
		pkSet := make(map[string]struct{})
		for _, pf := range originMeta.PKFields() {
			pkSet[pf.Attname()] = struct{}{}
		}
		var loaded []string
		for _, f := range originMeta.ConcreteFields {
			if f.IsPrimaryKey() || f.IsGenerated() || f.IsManyToMany() {
				continue
			}
			if _, isPK := pkSet[f.Attname()]; isPK {
				continue
			}
			if !state.IsDeferred(f.Attname()) {
				loaded = append(loaded, f.Attname())
			} else if val, err := model.GetFieldValue(f.Attname()); err == nil && !isDeferredFieldZero(val) {
				loaded = append(loaded, f.Attname())
			}
		}
		if len(loaded) > 0 {
			updateFieldsSet = make(map[string]struct{}, len(loaded))
			for _, lf := range loaded {
				updateFieldsSet[lf] = struct{}{}
			}
			state.UpdateFields = loaded
			defer func() { state.UpdateFields = nil }()
		}
	} else if !cfg.raw && len(state.DeferredFields) > 0 && using != state.DB && state.DB != "" {
		var toRefresh []string
		for _, f := range originMeta.ConcreteFields {
			if f.IsPrimaryKey() || f.IsGenerated() || f.IsManyToMany() {
				continue
			}
			if !state.IsDeferred(f.Attname()) {
				continue
			}
			if val, err := model.GetFieldValue(f.Attname()); err == nil && isDeferredFieldZero(val) {
				toRefresh = append(toRefresh, f.Attname())
			}
		}
		if len(toRefresh) > 0 {
			if err := RefreshFromDB(ctx, db, model, WithRefreshFields(toRefresh...), WithFromDB(state.DB)); err != nil {
				return err
			}
		}
	}

	if err := prepareRelatedFieldsForSave(ctx, db, model, concreteMeta, updateFieldsSet); err != nil {
		return err
	}

	if !originMeta.AutoCreated && originMeta.BeforeSave != nil {
		if err := originMeta.BeforeSave(ctx, model, state.Adding); err != nil {
			return err
		}
	}
	if !originMeta.AutoCreated {
		if err := sendPreSave(SaveSignalEvent{
			Ctx:          ctx,
			DB:           db,
			Sender:       originMeta,
			Instance:     model,
			Created:      state.Adding,
			Using:        using,
			UpdateFields: state.UpdateFields,
		}); err != nil {
			return err
		}
		if PreSave.HasListeners(originMeta) {
			if _, err := PreSave.Send(originMeta, PreSaveEvent{
				Ctx:          ctx,
				DB:           db,
				Sender:       originMeta,
				Instance:     model,
				Raw:          cfg.raw,
				Using:        using,
				UpdateFields: append([]string(nil), state.UpdateFields...),
			}); err != nil {
				return err
			}
		}
	}

	var updated bool
	runSave := func(txCtx context.Context) error {
		parentInserted := false
		if !cfg.raw && len(concreteMeta.Parents) > 0 {
			var err error
			parentInserted, err = saveParents(txCtx, db, model, concreteMeta, updateFieldsSet, forceInsertTargets, make(map[*ModelMeta]bool))
			if err != nil {
				return err
			}
		}
		var err error
		updated, err = saveTable(
			txCtx,
			db,
			model,
			concreteMeta,
			cfg.raw,
			isForceInsertFor(originMeta, forceInsertTargets) || parentInserted,
			cfg.forceUpdate,
			originMeta.SelectOnSave,
			updateFieldsSet,
		)
		return err
	}

	if len(concreteMeta.Parents) > 0 {
		sp := false
		if err := conn.Atomic(ctx, db, conn.AtomicOptions{Savepoint: &sp}, runSave); err != nil {
			return err
		}
	} else {
		if err := conn.MarkForRollbackOnError(ctx, db, func() error { return runSave(ctx) }); err != nil {
			return err
		}
	}

	state.DB = using
	state.Adding = false
	state.ClearPendingExprs()
	state.ClearUnsetFields()

	if !originMeta.AutoCreated && originMeta.AfterSave != nil {
		if err := originMeta.AfterSave(ctx, model, !updated); err != nil {
			return err
		}
	}
	if !originMeta.AutoCreated {
		if err := sendPostSave(SaveSignalEvent{
			Ctx:          ctx,
			DB:           db,
			Sender:       originMeta,
			Instance:     model,
			Created:      !updated,
			Using:        using,
			UpdateFields: state.UpdateFields,
		}); err != nil {
			return err
		}
		if PostSave.HasListeners(originMeta) {
			if _, err := PostSave.Send(originMeta, PostSaveEvent{
				Ctx:          ctx,
				DB:           db,
				Sender:       originMeta,
				Instance:     model,
				Created:      !updated,
				Raw:          cfg.raw,
				Using:        using,
				UpdateFields: append([]string(nil), state.UpdateFields...),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func prepareRelatedFieldsForSave(ctx context.Context, db *conn.DB, model Model, meta *ModelMeta, updateFields map[string]struct{}) error {
	state := model.State()
	for _, f := range meta.LocalConcreteFields {
		if updateFields != nil {
			_, byName := updateFields[f.Name()]
			_, byAtt := updateFields[f.Attname()]
			if !byName && !byAtt {
				continue
			}
		}
		fk, isFK := asFK(f)
		if !isFK {
			continue
		}
		cached, ok := state.GetCachedField(f.Name())
		if !ok || cached == nil {
			continue
		}
		relModel, isModel := cached.(Model)
		if !isModel || isNilModel(relModel) {
			continue
		}
		relMeta := relModel.ModelMeta()
		if state.DB != "" && relModel.State().DB != "" {
			if err := CheckRelationAllowed(model, relModel); err != nil {
				return err
			}
		}
		if !isModelPKSetForRelation(relModel, relMeta) {
			if fk.RemoteRel != nil && !fk.RemoteRel.IsMultiple() {
				if acc := fk.RemoteRel.AccessorName(); acc != "" {
					relModel.State().DeleteCachedField(acc)
				}
			}
			return dberr.NewFieldError(fmt.Sprintf("save() prohibited to prevent data loss due to unsaved related object '%s'.", f.Name()), nil)
		}

		tf := fk.resolveTargetField()
		var targetVal any
		if tf != nil {
			if v, err := relModel.GetFieldValue(tf.Attname()); err == nil {
				targetVal = v
			} else {
				targetVal = relModel.PK()
			}
		} else {
			targetVal = relModel.PK()
		}

		curVal, err := model.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		if cachedFKVal, hasCachedFKVal := state.GetCachedFKVal(f.Name()); hasCachedFKVal {
			if normalizePKForCompare(curVal) != normalizePKForCompare(cachedFKVal) {
				state.DeleteCachedField(f.Name())
				state.DeleteCachedFKVal(f.Name())
				continue
			}
		}
		if isFKFieldValueEmpty(tf, curVal) && !isFKFieldValueEmpty(tf, targetVal) {
			if err := model.SetFieldValue(f.Attname(), targetVal); err != nil {
				return err
			}
			state.SetCachedFKVal(f.Name(), targetVal)
			curVal = targetVal
		}
		if normalizePKForCompare(targetVal) != normalizePKForCompare(curVal) {
			state.DeleteCachedField(f.Name())
			state.DeleteCachedFKVal(f.Name())
		}
	}
	for _, f := range meta.LocalFields {
		fo, isFO := f.(*ForeignObject)
		if !isFO || fo.SkipSetLocalFields {
			continue
		}
		cached, ok := state.GetCachedField(fo.Name())
		if !ok || cached == nil {
			continue
		}
		relModel, isModel := cached.(Model)
		if !isModel || isNilModel(relModel) {
			continue
		}
		if !isModelPKSetForRelation(relModel, relModel.ModelMeta()) {
			return dberr.NewFieldError(fmt.Sprintf("save() prohibited to prevent data loss due to unsaved related object '%s'.", fo.Name()), nil)
		}
		for _, p := range fo.RelatedFields() {
			ff, tf := p[0], p[1]
			if updateFields != nil {
				_, byName := updateFields[ff.Name()]
				_, byAtt := updateFields[ff.Attname()]
				if !byName && !byAtt {
					continue
				}
			}
			curVal, err := model.GetFieldValue(ff.Attname())
			if err != nil {
				continue
			}
			targetVal, err := relModel.GetFieldValue(tf.Attname())
			if err != nil {
				targetVal = relModel.PK()
			}
			if isFKFieldValueEmpty(tf, curVal) && !isFKFieldValueEmpty(tf, targetVal) {
				if err := model.SetFieldValue(ff.Attname(), targetVal); err != nil {
					return err
				}
			}
		}
	}
	for _, gfk := range meta.GenericForeignKeys {
		if gfk == nil {
			continue
		}
		if updateFields != nil {
			ctBase := strings.TrimSuffix(gfk.ContentTypeFieldName, "_id")
			_, hasCT := updateFields[ctBase]
			_, hasCTID := updateFields[ctBase+"_id"]
			_, hasFK := updateFields[gfk.ObjectIDFieldName]
			if !hasCT && !hasCTID && !hasFK {
				continue
			}
		}
		cached, ok := state.GetCachedField(gfk.Name)
		if !ok || cached == nil {
			continue
		}
		relModel, isModel := cached.(Model)
		if !isModel || isNilModel(relModel) {
			continue
		}
		relMeta := relModel.ModelMeta()
		if state.DB != "" && relModel.State().DB != "" {
			if err := CheckRelationAllowed(model, relModel); err != nil {
				return err
			}
		}
		if !isModelPKSetForRelation(relModel, relMeta) {
			return dberr.NewFieldError(fmt.Sprintf("save() prohibited to prevent data loss due to unsaved related object '%s'.", gfk.Name), nil)
		}
		if db != nil && relMeta != nil {
			ctRaw, err := model.GetFieldValue(gfk.ContentTypeFieldName)
			if err == nil {
				ctUnwrapped, ctNil, _ := unwrapValue(ctRaw)
				var ctID int64
				if !ctNil && ctUnwrapped != nil {
					ctID, _ = toInt64Value(ctUnwrapped)
				}
				if ctNil || ctID == 0 {
					ctMeta := relMeta
					if gfk.ForConcreteModel {
						ctMeta = relMeta.GetConcreteModel()
					}
					ct, ctErr := GetOrCreateContentTypeForModel(ctx, db, ctMeta)
					if ctErr != nil {
						return ctErr
					}
					if err := model.SetFieldValue(gfk.ContentTypeFieldName, ct.ID); err != nil {
						return err
					}
				}
			}
		}
		if fkRaw, err := model.GetFieldValue(gfk.ObjectIDFieldName); err == nil {
			fkField, _ := meta.GetField(gfk.ObjectIDFieldName)
			if isFKFieldValueEmpty(fkField, fkRaw) {
				if err := model.SetFieldValue(gfk.ObjectIDFieldName, relModel.PK()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func isNilModel(m Model) bool {
	if m == nil {
		return true
	}
	rv := reflect.ValueOf(m)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

func isModelPKSetForRelation(m Model, meta *ModelMeta) bool {
	if m == nil || meta == nil {
		return false
	}
	if !m.State().Adding {
		for _, pf := range meta.PKFields() {
			val, err := m.GetFieldValue(pf.Attname())
			if err != nil || val == nil {
				return false
			}
			if _, isNil, err := unwrapValue(val); err == nil && isNil {
				return false
			}
		}
		return len(meta.PKFields()) > 0
	}
	if !isModelPKSet(m, meta) {
		return false
	}
	for _, pf := range meta.PKFields() {
		val, err := m.GetFieldValue(pf.Attname())
		if err != nil {
			return false
		}
		if u, isNil, err := unwrapValue(val); err == nil {
			if isNil {
				return false
			}
			val = u
		}
		if s, ok := val.(string); ok && s == "" {
			return false
		}
	}
	return true
}

func isFKFieldValueEmpty(tf Field, val any) bool {
	if val == nil {
		return true
	}
	if u, isNil, err := unwrapValue(val); err == nil {
		if isNil {
			return true
		}
		val = u
	}
	if tf != nil && tf.IsAutoField() {
		if x, ok := normalizePKForCompare(val).(int64); ok && x == 0 {
			return true
		}
	}
	if s, ok := val.(string); ok && s == "" {
		return true
	}
	return false
}

func validateForceInsert(originMeta *ModelMeta, set bool, val any) ([]*ModelMeta, error) {
	if !set {
		return nil, nil
	}
	switch v := val.(type) {
	case bool:
		if !v {
			return nil, nil
		}
		return []*ModelMeta{originMeta}, nil
	case []*ModelMeta:
		for _, m := range v {
			if m == nil {
				return nil, dberr.NewFieldError("Invalid force_insert member. <nil> must be a model subclass.", nil)
			}
			if !isMetaSubclass(originMeta, m) {
				return nil, dberr.NewFieldError(fmt.Sprintf("Invalid force_insert member. %s must be a base of %s.", m.ObjectName, originMeta.ObjectName), nil)
			}
		}
		return v, nil
	case []any:
		out := make([]*ModelMeta, 0, len(v))
		for _, member := range v {
			mm, ok := member.(*ModelMeta)
			if !ok || mm == nil {
				return nil, dberr.NewFieldError(fmt.Sprintf("Invalid force_insert member. %T must be a model subclass.", member), nil)
			}
			if !isMetaSubclass(originMeta, mm) {
				return nil, dberr.NewFieldError(fmt.Sprintf("Invalid force_insert member. %s must be a base of %s.", mm.ObjectName, originMeta.ObjectName), nil)
			}
			out = append(out, mm)
		}
		return out, nil
	default:
		return nil, dberr.NewFieldError("force_insert must be a bool or tuple.", nil)
	}
}

func isMetaSubclass(cls, base *ModelMeta) bool {
	if cls == nil || base == nil {
		return false
	}
	if base == ModelBaseMeta || cls == base {
		return true
	}
	if cls.Proxy && cls.ProxyForModel != nil && isMetaSubclass(cls.ProxyForModel, base) {
		return true
	}
	for p := range cls.Parents {
		if isMetaSubclass(p, base) {
			return true
		}
	}
	return false
}

func isForceInsertFor(meta *ModelMeta, targets []*ModelMeta) bool {
	for _, t := range targets {
		if isMetaSubclass(meta, t) {
			return true
		}
	}
	return false
}

func isDeferredFieldZero(val any) bool {
	if val == nil {
		return true
	}
	if empty, isNull := isNullWrapperEmpty(val); isNull {
		return empty
	}
	return reflect.ValueOf(val).IsZero()
}

func saveParents(
	ctx context.Context,
	db *conn.DB,
	model Model,
	meta *ModelMeta,
	updateFields map[string]struct{},
	forceInsertTargets []*ModelMeta,
	updatedParents map[*ModelMeta]bool,
) (bool, error) {
	inserted := false
	parents := meta.orderedParents()
	if len(parents) > 1 {
		// Process parents whose link field already carries an explicit PK value first
		// (e.g., diamond MTI where pk sets one parent link and others inherit from shared ancestor).
		var withLink, withoutLink []*ModelMeta
		for _, p := range parents {
			link := meta.Parents[p]
			if link != nil {
				linkVal, _ := model.GetFieldValue(link.Attname())
				if isValueSetForPK(link, linkVal) {
					withLink = append(withLink, p)
					continue
				}
			}
			withoutLink = append(withoutLink, p)
		}
		parents = append(withLink, withoutLink...)
	}
	for _, parent := range parents {
		link := meta.Parents[parent]
		_, alreadySavedParent := updatedParents[parent]
		if link != nil && parent.PK != nil {
			parentPK, _ := model.GetFieldValue(parent.PK.Attname())
			linkVal, _ := model.GetFieldValue(link.Attname())
			if !isValueSetForPK(parent.PK, parentPK) && isValueSetForPK(link, linkVal) {
				if err := model.SetFieldValue(parent.PK.Attname(), linkVal); err != nil {
					return false, err
				}
			} else if isValueSetForPK(parent.PK, parentPK) && !isValueSetForPK(link, linkVal) && model.State().Adding && !alreadySavedParent && isAutoFieldOrParentLink(parent.PK) {
				// When creating a new MTI instance by clearing pk / parent link (pk=None),
				// clear stale auto/parent-link PK on the parent so saveTable inserts a fresh parent row.
				if err := model.SetFieldValue(parent.PK.Attname(), nil); err != nil {
					return false, err
				}
			}
		}
		if prevUpdated, seen := updatedParents[parent]; !seen {
			parentInserted, err := saveParents(ctx, db, model, parent, updateFields, forceInsertTargets, updatedParents)
			if err != nil {
				return false, err
			}
			linkUnset := false
			if link != nil {
				linkVal, _ := model.GetFieldValue(link.Attname())
				linkUnset = !isValueSetForPK(link, linkVal)
			}
			forceParentInsert := parentInserted || isForceInsertFor(parent, forceInsertTargets) || (model.State().Adding && linkUnset)
			updated, err := saveTable(ctx, db, model, parent, false, forceParentInsert, false, parent.SelectOnSave, updateFields)
			if err != nil {
				return false, err
			}
			if !updated {
				inserted = true
			}
			updatedParents[parent] = updated
		} else if !prevUpdated {
			inserted = true
		}

		if link != nil && parent.PK != nil {
			parentPK, err := model.GetFieldValue(parent.PK.Attname())
			if err != nil {
				return false, err
			}
			if err := model.SetFieldValue(link.Attname(), parentPK); err != nil {
				return false, err
			}
			model.State().ClearFieldUnset(link.Attname())
			model.State().DeleteCachedField(link.Name())
		}
	}
	return inserted, nil
}

func saveTable(
	ctx context.Context,
	db *conn.DB,
	model Model,
	meta *ModelMeta,
	raw bool,
	forceInsert bool,
	forceUpdate bool,
	selectOnSave bool,
	updateFields map[string]struct{},
) (bool, error) {
	pkFields := meta.PKFields()
	pkSetMap := make(map[string]struct{}, len(pkFields))
	for _, pf := range pkFields {
		pkSetMap[pf.Attname()] = struct{}{}
	}

	var nonPKs []Field
	for _, f := range meta.LocalConcreteFields {
		if _, isPK := pkSetMap[f.Attname()]; isPK || f.IsGenerated() {
			continue
		}
		if updateFields != nil {
			_, byName := updateFields[f.Name()]
			_, byAtt := updateFields[f.Attname()]
			if !byName && !byAtt {
				continue
			}
		}
		nonPKs = append(nonPKs, f)
	}

	pkSet := isModelPKSet(model, meta)
	if !pkSet && meta.PK != nil {
		if generatedPK := meta.PK.GetPKValueOnSave(model); generatedPK != nil {
			if err := model.SetFieldValue(meta.PK.Attname(), generatedPK); err != nil {
				return false, err
			}
			pkSet = isModelPKSet(model, meta)
		}
	}

	if !pkSet && (forceUpdate || updateFields != nil) {
		return false, dberr.NewFieldError("Cannot force an update in save() with no primary key.", nil)
	}

	state := model.State()
	allPKsHaveDefault := len(pkFields) > 0
	for _, pf := range pkFields {
		if !pf.HasDefault() && !pf.HasDBDefault() {
			allPKsHaveDefault = false
			break
		}
	}
	if !raw && !forceInsert && !forceUpdate && state.Adding && allPKsHaveDefault {
		forceInsert = true
	}

	updated := false
	if pkSet && !forceInsert {
		values := make([]UpdateValue, 0, len(nonPKs))
		for _, f := range nonPKs {
			var val any
			if pending, ok := state.GetPendingExpr(f.Name(), f.Attname()); ok {
				val = pending
			} else if raw {
				var err error
				val, err = model.GetFieldValue(f.Attname())
				if err != nil {
					return false, err
				}
			} else {
				var err error
				val, err = f.PreSave(model, false)
				if err != nil {
					return false, err
				}
			}
			values = append(values, UpdateValue{Field: f, Val: val})
		}

		forcedUpdate := forceUpdate || updateFields != nil
		var err error
		updated, err = doUpdate(ctx, db, model, meta, values, updateFields != nil, forcedUpdate, selectOnSave)
		if err != nil {
			return false, err
		}
		if forceUpdate && !updated {
			return false, dberr.NewDatabaseError("Forced update did not affect any rows.", nil)
		}
		if updateFields != nil && !updated {
			return false, dberr.NewDatabaseError("Save with update_fields did not affect any rows.", nil)
		}
	}

	if !updated {
		if !raw && meta.OrderWithRespectTo != "" {
			orderFilter, err := orderWithRespectToFilter(model, meta)
			if err != nil {
				return false, err
			}
			aggRes, err := NewBaseManager[Model](db, meta).Filter(orderFilter).Aggregate(ctx, map[string]Expression{
				"_order__max": Coalesce(
					NewExpressionWrapper(Max("_order").Add(1), NewIntegerField("")),
					NewValue(int64(0)),
				),
			})
			if err != nil {
				return false, err
			}
			if err := model.SetFieldValue("_order", aggRes["_order__max"]); err != nil {
				return false, err
			}
		}
		var insertFields []Field
		for _, f := range meta.LocalConcreteFields {
			if f.IsGenerated() {
				continue
			}
			if !pkSet && meta.AutoField != nil && f.Attname() == meta.AutoField.Attname() {
				continue
			}
			insertFields = append(insertFields, f)
		}
		returningFields := meta.DBReturningFields()
		rows, err := doInsert(ctx, db, model, meta, insertFields, returningFields, raw)
		if err != nil {
			return false, err
		}
		if len(rows) > 0 {
			row := rows[0]
			for i, f := range returningFields {
				if i < len(row) {
					if err := model.SetFieldValue(f.Attname(), row[i]); err != nil {
						return false, err
					}
				}
			}
		}
	}

	return updated, nil
}

func doUpdate(
	ctx context.Context,
	db *conn.DB,
	model Model,
	meta *ModelMeta,
	values []UpdateValue,
	hasUpdateFields bool,
	forcedUpdate bool,
	selectOnSave bool,
) (bool, error) {
	uq := NewUpdateQuery(meta)
	if err := addPKFilterToQuery(uq.Query, model, meta); err != nil {
		return false, err
	}

	if len(values) == 0 {
		if hasUpdateFields {
			return true, nil
		}
		return queryExists(ctx, db, uq.Query)
	}

	if selectOnSave && !forcedUpdate {
		exists, err := queryExists(ctx, db, uq.Query)
		if err != nil || !exists {
			return false, err
		}
		if err := uq.AddUpdateFields(values); err != nil {
			return false, err
		}
		rowsAffected, err := NewSQLUpdateCompiler(uq, db.Backend()).ExecuteSQL(ctx, db)
		if err != nil {
			return false, err
		}
		if rowsAffected > 0 {
			return true, nil
		}
		return queryExists(ctx, db, uq.Query)
	}

	if err := uq.AddUpdateFields(values); err != nil {
		return false, err
	}
	rowsAffected, err := NewSQLUpdateCompiler(uq, db.Backend()).ExecuteSQL(ctx, db)
	if err != nil {
		return false, err
	}
	return rowsAffected > 0, nil
}

func doInsert(
	ctx context.Context,
	db *conn.DB,
	model Model,
	meta *ModelMeta,
	fields []Field,
	returningFields []Field,
	raw bool,
) ([][]any, error) {
	iq := NewInsertQuery(meta)
	iq.InsertValues(fields, []Model{model}, raw)
	return NewSQLInsertCompiler(iq, db.Backend()).ExecuteSQL(ctx, db, returningFields)
}

func addPKFilterToQuery(q *Query, model Model, meta *ModelMeta) error {
	for _, pf := range meta.PKFields() {
		v, err := model.GetFieldValue(pf.Attname())
		if err != nil {
			return err
		}
		if err := q.AddFilter(pf.Attname(), v); err != nil {
			return err
		}
	}
	return nil
}

func queryExists(ctx context.Context, db *conn.DB, base *Query) (bool, error) {
	q := base.Clone()
	if !(q.Distinct && q.IsSliced()) {
		if q.GroupByAll && len(q.GroupBy) == 0 {
			if q.ValuesMode && len(q.Select) > 0 {
				for _, sel := range q.Select {
					if sel != nil && !sel.ContainsAggregate() {
						q.GroupBy = append(q.GroupBy, sel.Clone())
					}
				}
			} else if q.Model != nil {
				for _, pkf := range q.Model.PKFields() {
					q.GroupBy = append(q.GroupBy, pkf.GetCol(q.GetInitialAlias()))
				}
			}
		}
		q.ClearSelectClause()
		q.AddSelect(NewRawSQL("1", nil, NewIntegerField("")))
	}
	q.ClearOrdering(true, true)
	one := int64(1)
	q.SetLimits(nil, &one)
	compiler := NewSQLCompiler(q, db.Backend())
	sqlStr, args, err := compiler.AsSQL(true, false)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return false, nil
		}
		return false, err
	}
	rows, err := db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	return rows.Next(), rows.Err()
}

func isModelPKSet(model Model, meta *ModelMeta) bool {
	pkFields := meta.PKFields()
	if len(pkFields) == 0 {
		return false
	}
	adding := model.State().Adding
	for _, pf := range pkFields {
		val, err := model.GetFieldValue(pf.Attname())
		if err != nil || !isValueSetForPK(pf, val) {
			return false
		}
		if adding && isGoZeroValue(val) {
			return false
		}
	}
	return true
}

func isAutoFieldOrParentLink(f Field) bool {
	seen := make(map[Field]struct{})
	for cur := f; cur != nil; {
		if cur.IsAutoField() {
			return true
		}
		if _, ok := seen[cur]; ok {
			return false
		}
		seen[cur] = struct{}{}
		o2o, ok := cur.(*OneToOneField)
		if !ok || !o2o.ParentLink {
			return false
		}
		targets := o2o.ForeignRelatedFields()
		if len(targets) != 1 {
			return false
		}
		cur = targets[0]
	}
	return false
}

func isAutoOrFKToAutoField(f Field) bool {
	seen := make(map[Field]struct{})
	for cur := f; cur != nil; {
		if cur.IsAutoField() {
			return true
		}
		if _, ok := seen[cur]; ok {
			return false
		}
		seen[cur] = struct{}{}
		if fk, ok := asFK(cur); ok {
			cur = fk.resolveTargetField()
			continue
		}
		return false
	}
	return false
}

func isValueSetForPK(f Field, val any) bool {
	if val == nil {
		return false
	}
	if n, ok := isNullWrapperEmpty(val); ok {
		return !n
	}
	rv := reflect.ValueOf(val)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	// For AutoField / parent-link / FK-to-AutoField integer PKs in Go, 0 means unset (autoincrement).
	if isAutoOrFKToAutoField(f) {
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return rv.Int() != 0
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return rv.Uint() != 0
		}
	}
	if s, ok := rv.Interface().(string); ok && f != nil && f.InternalType() == "UUIDField" {
		return s != ""
	}
	if u, ok := rv.Interface().(types.UUID); ok {
		return u != (types.UUID{})
	}
	return true
}

func isNullWrapperEmpty(val any) (isEmpty bool, isWrapper bool) {
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Struct {
		validField := rv.FieldByName("Valid")
		vField := rv.FieldByName("V")
		if validField.IsValid() && validField.Kind() == reflect.Bool && vField.IsValid() {
			return !validField.Bool(), true
		}
	}
	return false, false
}

// --- RefreshFromDB & Equal ---

type refreshConfig struct {
	fields       []string
	hasFields    bool
	fromDB       string
	fromQuerySet AnyQuerySet
}

// RefreshOption configures RefreshFromDB.
type RefreshOption func(*refreshConfig)

// WithRefreshFields specifies which fields to reload from the database.
func WithRefreshFields(fields ...string) RefreshOption {
	return func(c *refreshConfig) {
		c.hasFields = true
		c.fields = append(c.fields, fields...)
	}
}

// WithFromDB records the database alias used to refresh the instance.
func WithFromDB(alias string) RefreshOption {
	return func(c *refreshConfig) {
		c.fromDB = alias
	}
}

// WithFromQuerySet specifies a custom QuerySet (e.g. with SelectRelated, SelectForUpdate, Only, Using)
// used to reload the instance from the database.
func WithFromQuerySet(qs AnyQuerySet) RefreshOption {
	return func(c *refreshConfig) {
		c.fromQuerySet = qs
	}
}

// RefreshFromDB reloads field values from db into model, matching Django 5.2 refresh_from_db.
func RefreshFromDB(ctx context.Context, db *conn.DB, model Model, opts ...RefreshOption) error {
	if model == nil {
		return dberr.NewFieldError("cannot refresh nil model", nil)
	}
	meta := model.ModelMeta()
	if meta == nil {
		return dberr.NewFieldError("model has nil ModelMeta", nil)
	}
	if meta.CustomRefreshFromDB != nil {
		return meta.CustomRefreshFromDB(ctx, db, model, opts...)
	}
	return RefreshFromDBBase(ctx, db, model, opts...)
}

// ExtractRefreshFields returns the field names configured by opts and whether any were explicitly provided.
func ExtractRefreshFields(opts ...RefreshOption) ([]string, bool) {
	var cfg refreshConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return append([]string(nil), cfg.fields...), cfg.hasFields
}

// GetDeferredField loads fieldName from db via RefreshFromDB if it is currently deferred on model,
// then returns its value.
func GetDeferredField(ctx context.Context, db *conn.DB, model Model, fieldName string) (any, error) {
	if model == nil {
		return nil, dberr.NewFieldError("cannot load field on nil model", nil)
	}
	meta := model.ModelMeta()
	if meta == nil {
		return nil, dberr.NewFieldError("model has nil ModelMeta", nil)
	}
	f, err := meta.GetField(fieldName)
	if err != nil {
		return nil, err
	}
	if model.State().IsDeferred(f.Attname()) {
		if err := RefreshFromDB(ctx, db, model, WithRefreshFields(f.Attname())); err != nil {
			return nil, err
		}
	}
	return model.GetFieldValue(f.Attname())
}

// RefreshFromDBBase executes Django's default refresh_from_db logic (bypassing CustomRefreshFromDB).
func RefreshFromDBBase(ctx context.Context, db *conn.DB, model Model, opts ...RefreshOption) error {
	if model == nil {
		return dberr.NewFieldError("cannot refresh nil model", nil)
	}
	meta := model.ModelMeta()
	if meta == nil {
		return dberr.NewFieldError("model has nil ModelMeta", nil)
	}
	if !isModelPKSet(model, meta) {
		return dberr.NewDoesNotExistError(meta.ObjectName, "cannot refresh unsaved model without primary key", nil)
	}

	var cfg refreshConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.fromQuerySet == nil && db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}

	state := model.State()
	var fieldsSet map[string]struct{}
	var fieldsList []string
	if !cfg.hasFields {
		state.PrefetchedObjectsCache = nil
	} else {
		fieldsSet = make(map[string]struct{}, len(cfg.fields))
		for _, fname := range cfg.fields {
			if strings.Contains(fname, LookupSep) {
				return dberr.NewFieldError(fmt.Sprintf("Found %q in fields argument. Relations and transforms are not allowed in fields.", LookupSep), nil)
			}
			if state.PrefetchedObjectsCache != nil {
				if _, ok := state.PrefetchedObjectsCache[fname]; ok {
					delete(state.PrefetchedObjectsCache, fname)
					continue
				}
			}
			if _, err := meta.GetAnyField(fname); err != nil {
				return err
			}
			if _, seen := fieldsSet[fname]; !seen {
				fieldsSet[fname] = struct{}{}
				var matchedGFK *GenericForeignKey
				for _, gfk := range meta.GenericForeignKeys {
					if gfk != nil && gfk.Name == fname {
						matchedGFK = gfk
						break
					}
				}
				if matchedGFK != nil {
					if matchedGFK.ContentTypeFieldName != "" {
						fieldsList = append(fieldsList, matchedGFK.ContentTypeFieldName)
					}
					if matchedGFK.ObjectIDFieldName != "" {
						fieldsList = append(fieldsList, matchedGFK.ObjectIDFieldName)
					}
				} else {
					fieldsList = append(fieldsList, fname)
				}
			}
		}
		if len(fieldsList) == 0 {
			return nil
		}
	}

	var dbInstanceQS *QuerySet[Model]
	if cfg.fromQuerySet != nil {
		dbInstanceQS = cfg.fromQuerySet.CloneAny().toModelQS()
		if cfg.fromDB != "" {
			dbInstanceQS = dbInstanceQS.Using(cfg.fromDB)
		} else if dbInstanceQS.db == nil && db != nil {
			dbInstanceQS = dbInstanceQS.UsingDB(db)
		}
	} else {
		dbInstanceQS = NewQuerySet[Model](db, meta)
		dbInstanceQS.hintInstance = model
		if cfg.fromDB != "" {
			dbInstanceQS = dbInstanceQS.Using(cfg.fromDB)
		}
	}

	pkKV := make(KV, len(meta.PKFields()))
	for _, pf := range meta.PKFields() {
		v, err := model.GetFieldValue(pf.Attname())
		if err != nil {
			return err
		}
		pkKV[pf.Attname()] = v
	}
	dbInstanceQS = dbInstanceQS.Filter(pkKV)

	if cfg.hasFields {
		dbInstanceQS = dbInstanceQS.Only(fieldsList...)
	} else if len(state.DeferredFields) > 0 {
		var nonDeferred []string
		for _, f := range meta.ConcreteFields {
			if !state.IsDeferred(f.Attname()) {
				nonDeferred = append(nonDeferred, f.Attname())
			}
		}
		if len(nonDeferred) > 0 {
			dbInstanceQS = dbInstanceQS.Only(nonDeferred...)
		}
	}

	dbInstance, err := dbInstanceQS.Get(ctx)
	if err != nil {
		return err
	}

	dbState := dbInstance.State()
	for _, f := range meta.ConcreteFields {
		if dbState.IsDeferred(f.Attname()) {
			continue
		}
		val, err := dbInstance.GetFieldValue(f.Attname())
		if err != nil {
			return err
		}
		if err := model.SetFieldValue(f.Attname(), val); err != nil {
			return err
		}
		if dbVal, ok := dbState.GetFromDBValue(f.Attname()); ok {
			state.SetFromDBValue(f.Attname(), dbVal)
		}
		state.ClearDeferred(f.Attname(), f.Name())
		if f.IsRelation() {
			if cached, ok := dbState.GetCachedField(f.Name()); ok {
				state.SetCachedField(f.Name(), cached)
			} else {
				state.DeleteCachedField(f.Name())
			}
		}
	}
	for _, rel := range meta.RelatedObjects {
		an := rel.AccessorName()
		qn := rel.QueryName()
		if !cfg.hasFields {
			state.DeleteCachedField(an)
		} else if _, ok := fieldsSet[an]; ok {
			state.DeleteCachedField(an)
		} else if _, ok := fieldsSet[qn]; ok {
			state.DeleteCachedField(an)
		}
	}
	for _, gfk := range meta.GenericForeignKeys {
		if gfk == nil {
			continue
		}
		if !cfg.hasFields {
			state.DeleteCachedField(gfk.Name)
		} else {
			_, hitName := fieldsSet[gfk.Name]
			_, hitCT := fieldsSet[gfk.ContentTypeFieldName]
			_, hitObj := fieldsSet[gfk.ObjectIDFieldName]
			if hitName || hitCT || hitObj {
				state.DeleteCachedField(gfk.Name)
			}
		}
	}
	state.Adding = false
	if dbState.DB != "" {
		state.DB = dbState.DB
	} else if cfg.fromDB != "" {
		state.DB = cfg.fromDB
	} else if db != nil {
		state.DB = db.Alias()
	}
	state.ClearPendingExprs()
	return nil
}

// Equal compares two Model instances by concrete model type and primary key,
// falling back to pointer identity when either instance has no PK set.
func Equal(a, b Model) bool {
	aNil := a == nil || (reflect.ValueOf(a).Kind() == reflect.Pointer && reflect.ValueOf(a).IsNil())
	bNil := b == nil || (reflect.ValueOf(b).Kind() == reflect.Pointer && reflect.ValueOf(b).IsNil())
	if aNil || bNil {
		return aNil && bNil
	}
	metaA := a.ModelMeta()
	metaB := b.ModelMeta()
	if metaA == nil || metaB == nil {
		return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
	}
	if metaA.GetConcreteModel() != metaB.GetConcreteModel() {
		return false
	}
	if !isModelPKSet(a, metaA) || !isModelPKSet(b, metaB) {
		va := reflect.ValueOf(a)
		vb := reflect.ValueOf(b)
		if va.Kind() == reflect.Pointer && vb.Kind() == reflect.Pointer {
			return va.Pointer() == vb.Pointer()
		}
		return false
	}
	return reflect.DeepEqual(normalizePKForCompare(a.PK()), normalizePKForCompare(b.PK()))
}

func normalizePKForCompare(v any) any {
	if u, isNil, err := unwrapValue(v); err == nil {
		if isNil {
			return nil
		}
		v = u
	}
	if slice, ok := v.([]any); ok {
		out := make([]any, len(slice))
		for i, item := range slice {
			out[i] = normalizePKForCompare(item)
		}
		return out
	}
	switch x := v.(type) {
	case int:
		return int64(x)
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case uint:
		return int64(x)
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	default:
		return v
	}
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

// GetNextOrPreviousByField implements Django's Model.get_next_by_FIELD / get_previous_by_FIELD.
func GetNextOrPreviousByField[T Model](ctx context.Context, db *conn.DB, instance T, fieldName string, isNext bool, args ...any) (T, error) {
	var zero T
	meta := instance.ModelMeta()
	if meta == nil {
		return zero, dberr.NewFieldError("model has nil ModelMeta", nil)
	}
	if !isModelPKSet(instance, meta) {
		return zero, dberr.NewFieldError("get_next/get_previous cannot be used on unsaved objects.", nil)
	}
	field, err := meta.GetField(fieldName)
	if err != nil {
		return zero, err
	}
	param, err := instance.GetFieldValue(field.Attname())
	if err != nil {
		return zero, err
	}
	op := "gt"
	order := ""
	if !isNext {
		op = "lt"
		order = "-"
	}
	q := Or(
		And(KV{field.Name(): param}, KV{"pk__" + op: instance.PK()}),
		KV{field.Name() + "__" + op: param},
	)
	qs := NewQuerySet[T](db, meta)
	if dbAlias := instance.State().DB; dbAlias != "" {
		qs = qs.Using(dbAlias)
	}
	if len(args) > 0 {
		qs = qs.Filter(args...)
	}
	qs = qs.Filter(q).OrderBy(order+field.Name(), order+"pk")
	items, err := qs.Limit(1).Fetch(ctx)
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s matching query does not exist.", meta.ObjectName), nil)
	}
	return items[0], nil
}

func orderWithRespectToFilter(instance Model, meta *ModelMeta) (KV, error) {
	if meta == nil || meta.OrderWithRespectTo == "" {
		return nil, dberr.NewFieldError("model does not define order_with_respect_to.", nil)
	}
	orderField, err := meta.GetField(meta.OrderWithRespectTo)
	if err != nil {
		for _, gfk := range meta.GenericForeignKeys {
			if gfk != nil && gfk.Name == meta.OrderWithRespectTo {
				ctField, ctErr := meta.GetField(gfk.ContentTypeFieldName)
				if ctErr != nil {
					return nil, ctErr
				}
				objField, objErr := meta.GetField(gfk.ObjectIDFieldName)
				if objErr != nil {
					return nil, objErr
				}
				ctVal, _ := instance.GetFieldValue(ctField.Attname())
				objVal, _ := instance.GetFieldValue(objField.Attname())
				ctU, ctNull, _ := UnwrapValue(ctVal)
				objU, objNull, _ := UnwrapValue(objVal)
				kv := KV{}
				if ctNull || ctU == nil {
					kv[ctField.Attname()+"__isnull"] = true
				} else {
					kv[ctField.Attname()] = ctU
				}
				if objNull || objU == nil {
					kv[objField.Attname()+"__isnull"] = true
				} else {
					kv[objField.Attname()] = objU
				}
				return kv, nil
			}
		}
		return nil, err
	}
	fkVal, err := instance.GetFieldValue(orderField.Attname())
	if err != nil {
		return nil, err
	}
	unwrapped, isNull, err := UnwrapValue(fkVal)
	if err != nil {
		return nil, err
	}
	if isNull || unwrapped == nil {
		return KV{orderField.Attname() + "__isnull": true}, nil
	}
	return KV{orderField.Attname(): unwrapped}, nil
}

// GetNextInOrder returns the next sibling ordered by Meta.OrderWithRespectTo.
func GetNextInOrder[T Model](ctx context.Context, db *conn.DB, instance T) (T, error) {
	return getNextOrPreviousInOrder(ctx, db, instance, true)
}

// GetPreviousInOrder returns the previous sibling ordered by Meta.OrderWithRespectTo.
func GetPreviousInOrder[T Model](ctx context.Context, db *conn.DB, instance T) (T, error) {
	return getNextOrPreviousInOrder(ctx, db, instance, false)
}

func getNextOrPreviousInOrder[T Model](ctx context.Context, db *conn.DB, instance T, isNext bool) (T, error) {
	var zero T
	meta := instance.ModelMeta()
	if meta == nil {
		return zero, dberr.NewFieldError("model has nil ModelMeta", nil)
	}
	if meta.OrderWithRespectTo == "" {
		return zero, dberr.NewFieldError(fmt.Sprintf("%s does not define order_with_respect_to.", meta.ObjectName), nil)
	}
	if !isModelPKSet(instance, meta) {
		return zero, dberr.NewFieldError("get_next_in_order/get_previous_in_order cannot be used on unsaved objects.", nil)
	}
	orderFilter, err := orderWithRespectToFilter(instance, meta)
	if err != nil {
		return zero, err
	}
	op := "gt"
	order := "_order"
	if !isNext {
		op = "lt"
		order = "-_order"
	}
	subQ := NewManager[T](db, meta).Filter(KV{"pk": instance.PK()}).ValuesQuery("_order")
	items, err := NewManager[T](db, meta).
		Filter(orderFilter).
		Filter(KV{"_order__" + op: subQ}).
		OrderBy(order).
		Limit(1).
		Fetch(ctx)
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, dberr.NewDoesNotExistError(meta.ObjectName, fmt.Sprintf("%s matching query does not exist.", meta.ObjectName), nil)
	}
	return items[0], nil
}

// GetRelatedOrder implements Django's get_<ordered_model>_order on the target model of order_with_respect_to.
func GetRelatedOrder(ctx context.Context, db *conn.DB, parent Model, orderedMeta *ModelMeta) ([]any, error) {
	if orderedMeta == nil || orderedMeta.OrderWithRespectTo == "" {
		return nil, dberr.NewFieldError("ordered model does not define order_with_respect_to.", nil)
	}
	orderField, err := orderedMeta.GetField(orderedMeta.OrderWithRespectTo)
	if err != nil {
		return nil, err
	}
	pkName := "pk"
	if orderedMeta.PK != nil {
		pkName = orderedMeta.PK.Name()
	}
	return NewManager[Model](db, orderedMeta).Filter(KV{orderField.Name(): parent}).ValuesListFlat(ctx, pkName)
}

// SetRelatedOrder implements Django's set_<ordered_model>_order on the target model of order_with_respect_to.
func SetRelatedOrder(ctx context.Context, db *conn.DB, parent Model, orderedMeta *ModelMeta, idList []any) error {
	if orderedMeta == nil || orderedMeta.OrderWithRespectTo == "" {
		return dberr.NewFieldError("ordered model does not define order_with_respect_to.", nil)
	}
	orderField, err := orderedMeta.GetField(orderedMeta.OrderWithRespectTo)
	if err != nil {
		return err
	}
	if len(idList) == 0 {
		return nil
	}
	objs := make([]Model, len(idList))
	for i, pk := range idList {
		inst := newModelForMeta(orderedMeta)
		inst.State().Adding = false
		if err := inst.SetPK(pk); err != nil {
			return err
		}
		if err := inst.SetFieldValue("_order", int64(i)); err != nil {
			return err
		}
		objs[i] = inst
	}
	_, err = NewManager[Model](db, orderedMeta).Filter(KV{orderField.Name(): parent}).BulkUpdate(ctx, objs, []string{"_order"})
	return err
}

// GetCachedAncestorField walks cached MTI parent links on m to find a cached
// related object for fieldName whose FK value (if attname is provided) matches m's.
func GetCachedAncestorField(m Model, fieldName, attname string) (any, bool) {
	if m == nil {
		return nil, false
	}
	meta := m.ModelMeta()
	if meta == nil || len(meta.Parents) == 0 {
		return nil, false
	}
	var childFKVal any
	hasChildFK := false
	if attname != "" {
		if v, err := m.GetFieldValue(attname); err == nil {
			childFKVal = v
			hasChildFK = true
		}
	}
	state := m.State()
	for _, link := range meta.Parents {
		if link == nil {
			continue
		}
		cachedParent, ok := state.GetCachedField(link.Name())
		if !ok || cachedParent == nil {
			continue
		}
		pm, ok := cachedParent.(Model)
		if !ok {
			continue
		}
		if hasChildFK {
			if parentFKVal, err := pm.GetFieldValue(attname); err == nil && !reflect.DeepEqual(childFKVal, parentFKVal) {
				continue
			}
		}
		if val, found := pm.State().GetCachedField(fieldName); found {
			return val, true
		}
		if val, found := GetCachedAncestorField(pm, fieldName, attname); found {
			return val, true
		}
	}
	return nil, false
}

// Str returns m's string representation, using fmt.Stringer if implemented or DefaultStr otherwise.
func Str(m Model) string {
	if isNilModel(m) {
		return "None"
	}
	if s, ok := m.(fmt.Stringer); ok {
		return s.String()
	}
	return DefaultStr(m)
}

// DefaultStr returns Django's Model.__str__ format: "<ObjectName> object (<pk>)" or "<ObjectName> object (None)".
func DefaultStr(m Model) string {
	if isNilModel(m) {
		return "None"
	}
	meta := m.ModelMeta()
	name := "Model"
	if meta != nil && meta.ObjectName != "" {
		name = meta.ObjectName
	}
	if !isModelPKSet(m, meta) {
		return fmt.Sprintf("%s object (None)", name)
	}
	return fmt.Sprintf("%s object (%v)", name, m.PK())
}

// Repr returns Django's Model.__repr__ format: "<<ObjectName>: <Str(m)>>".
func Repr(m Model) string {
	if isNilModel(m) {
		return "<None>"
	}
	meta := m.ModelMeta()
	name := "Model"
	if meta != nil && meta.ObjectName != "" {
		name = meta.ObjectName
	}
	return fmt.Sprintf("<%s: %s>", name, Str(m))
}
