package orm

import (
	"context"
	"fmt"
	"maps"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
)

// RelatedSetOption configures RelatedManager.Set and ManyRelatedManager.Set (and Add).
type RelatedSetOption func(*relatedSetConfig)

type relatedSetConfig struct {
	clear           bool
	bulk            bool
	bulkSet         bool
	throughDefaults KV
}

// WithClear clears all existing related objects before adding the new set.
func WithClear() RelatedSetOption {
	return func(c *relatedSetConfig) { c.clear = true }
}

// WithBulk controls whether RelatedManager.Add/Remove uses a single bulk UPDATE (default true)
// or saves each instance individually.
func WithBulk(bulk bool) RelatedSetOption {
	return func(c *relatedSetConfig) {
		c.bulk = bulk
		c.bulkSet = true
	}
}

// WithSetThroughDefaults specifies extra column values for the M2M through table during Set.
func WithSetThroughDefaults(defaults KV) RelatedSetOption {
	return func(c *relatedSetConfig) { c.throughDefaults = defaults }
}

// --- Reverse ForeignKey RelatedManager ---

// RelatedManager manages the reverse side of a ForeignKey (ManyToOneRel),
// matching Django 5.2's reverse many-to-one RelatedManager.
type RelatedManager struct {
	db          *conn.DB
	instance    Model
	rel         *ManyToOneRel
	fk          *ForeignKey
	targetField Field
	targetVal   any
	cacheName   string
}

// NewRelatedManager constructs a RelatedManager for instance and reverse relation rel.
func NewRelatedManager(db *conn.DB, instance Model, rel *ManyToOneRel) (*RelatedManager, error) {
	if instance == nil {
		return nil, dberr.NewFieldError("RelatedManager requires a non-nil model instance", nil)
	}
	if rel == nil || rel.FieldRel == nil {
		return nil, dberr.NewFieldError("RelatedManager requires a non-nil ManyToOneRel", nil)
	}
	fk, ok := asFK(rel.FieldRel)
	if !ok {
		return nil, dberr.NewFieldError("ManyToOneRel field must be a ForeignKey", nil)
	}
	if !isModelPKSet(instance, instance.ModelMeta()) {
		return nil, dberr.NewFieldError(fmt.Sprintf("'%s' instance needs to have a primary key value before this relationship can be used.", instance.ModelMeta().ObjectName), nil)
	}
	tf := fk.resolveTargetField()
	var targetVal any
	if tf != nil {
		v, err := instance.GetFieldValue(tf.Attname())
		if err != nil {
			targetVal = instance.PK()
		} else if u, isNil, uerr := unwrapValue(v); uerr == nil {
			if isNil {
				targetVal = nil
			} else {
				targetVal = u
			}
		} else {
			targetVal = v
		}
	} else {
		targetVal = instance.PK()
	}
	cacheName := rel.AccessorName()
	if cacheName == "" {
		cacheName = rel.QueryName()
	}
	return &RelatedManager{
		db:          db,
		instance:    instance,
		rel:         rel,
		fk:          fk,
		targetField: tf,
		targetVal:   targetVal,
		cacheName:   cacheName,
	}, nil
}

// NewRelatedManagerByName looks up a reverse ManyToOneRel by accessor or query name on instance and builds a RelatedManager.
func NewRelatedManagerByName(db *conn.DB, instance Model, relName string) (*RelatedManager, error) {
	if instance == nil || instance.ModelMeta() == nil {
		return nil, dberr.NewFieldError("instance and ModelMeta must not be nil", nil)
	}
	meta := instance.ModelMeta()
	for _, r := range meta.RelatedObjects {
		if m2o, ok := r.(*ManyToOneRel); ok {
			if m2o.AccessorName() == relName || m2o.QueryName() == relName {
				return NewRelatedManager(db, instance, m2o)
			}
		}
	}
	return nil, dberr.NewFieldDoesNotExistError(meta.ObjectName, relName, "", nil)
}

func (m *RelatedManager) checkFKVal() error {
	if m.targetVal == nil {
		att := "pk"
		if m.targetField != nil {
			att = m.targetField.Attname()
		}
		return dberr.NewFieldError(fmt.Sprintf("%s needs to have a value for field %q before this relationship can be used.", m.instance.ModelMeta().ObjectName, att), nil)
	}
	return nil
}

func (m *RelatedManager) removePrefetchedObjects() {
	if m.instance.State().PrefetchedObjectsCache != nil {
		delete(m.instance.State().PrefetchedObjectsCache, m.cacheName)
	}
}

// GetQuerySet returns a QuerySet[Model] scoped to instances pointing at m.instance,
// reusing PrefetchedObjectsCache if already prefetched (0 extra SQL queries).
func (m *RelatedManager) GetQuerySet() *QuerySet[Model] {
	qs := NewManager[Model](m.db, m.rel.RelatedModel()).GetQuerySet()
	if cached, ok := m.instance.State().Prefetched(m.cacheName); ok {
		qs.resultCache = append([]Model(nil), cached...)
		qs.hasResultCache = true
		qs.prefetchDone = true
		return qs
	}
	if m.targetVal == nil {
		return qs.None()
	}
	qs = qs.Filter(KV{m.fk.Name(): m.instance})
	if m.targetVal != nil && m.db != nil && m.db.Features() != nil && m.db.Features().InterpretsEmptyStringsAsNulls() {
		if s, ok := m.targetVal.(string); ok && s == "" {
			return qs.None()
		}
	}
	qs.knownRelatedObjects = map[Field]map[any]Model{
		m.fk: {normalizePKForCompare(m.targetVal): m.instance},
	}
	return qs
}

func (m *RelatedManager) All() *QuerySet[Model]                  { return m.GetQuerySet() }
func (m *RelatedManager) Fetch(ctx context.Context) ([]Model, error) {
	return m.GetQuerySet().Fetch(ctx)
}
func (m *RelatedManager) Filter(args ...any) *QuerySet[Model]    { return m.GetQuerySet().Filter(args...) }
func (m *RelatedManager) Exclude(args ...any) *QuerySet[Model]   { return m.GetQuerySet().Exclude(args...) }
func (m *RelatedManager) OrderBy(fields ...any) *QuerySet[Model] { return m.GetQuerySet().OrderBy(fields...) }
func (m *RelatedManager) Count(ctx context.Context) (int64, error) {
	return m.GetQuerySet().Count(ctx)
}
func (m *RelatedManager) Exists(ctx context.Context) (bool, error) {
	return m.GetQuerySet().Exists(ctx)
}

// Add associates objs with m.instance by setting their ForeignKey and updating the database.
func (m *RelatedManager) Add(ctx context.Context, objs ...Model) error {
	return m.AddWithOptions(ctx, objs, true)
}

// AddWithOptions associates objs with m.instance using bulk UPDATE (bulk=true) or per-object Save (bulk=false).
func (m *RelatedManager) AddWithOptions(ctx context.Context, objs []Model, bulk bool) error {
	if len(objs) == 0 {
		return nil
	}
	if err := m.checkFKVal(); err != nil {
		return err
	}
	m.removePrefetchedObjects()

	expectedConcrete := m.rel.RelatedModel().GetConcreteModel()
	checkAndSet := func(obj Model) error {
		if obj == nil || !isModelOrSubclass(obj.ModelMeta(), expectedConcrete) {
			return dberr.NewFieldError(fmt.Sprintf("%q instance expected, got %T", m.rel.RelatedModel().ObjectName, obj), nil)
		}
		if err := obj.SetFieldValue(m.fk.Attname(), m.targetVal); err != nil {
			return err
		}
		obj.State().SetCachedField(m.fk.Name(), m.instance)
		return nil
	}

	if bulk {
		pks := make([]any, 0, len(objs))
		for _, obj := range objs {
			if err := checkAndSet(obj); err != nil {
				return err
			}
			if obj.State().Adding || !isModelPKSet(obj, obj.ModelMeta()) {
				return dberr.NewFieldError("instance isn't saved. Use bulk=false or save the object first.", nil)
			}
			pks = append(pks, obj.PK())
		}
		_, err := NewQuerySet[Model](m.db, m.rel.RelatedModel()).
			Filter(KV{"pk__in": pks}).
			Update(ctx, KV{m.fk.Name(): m.instance})
		return err
	}

	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for _, obj := range objs {
			if err := checkAndSet(obj); err != nil {
				return err
			}
			if err := Save(txCtx, m.db, obj); err != nil {
				return err
			}
		}
		return nil
	})
}

// Remove disassociates objs from m.instance by setting their ForeignKey to NULL (only valid for nullable FKs).
func (m *RelatedManager) Remove(ctx context.Context, objs ...Model) error {
	return m.RemoveWithOptions(ctx, objs, true)
}

// RemoveWithOptions disassociates objs using bulk UPDATE (bulk=true) or per-object Save (bulk=false).
func (m *RelatedManager) RemoveWithOptions(ctx context.Context, objs []Model, bulk bool) error {
	if !m.fk.IsNull() {
		return dberr.NewFieldError(fmt.Sprintf("Cannot remove from non-nullable ForeignKey %s.%s.", m.rel.RelatedModel().ObjectName, m.fk.Name()), nil)
	}
	if len(objs) == 0 {
		return nil
	}
	if err := m.checkFKVal(); err != nil {
		return err
	}
	expectedConcrete := m.rel.RelatedModel().GetConcreteModel()
	expectedKey := normalizePKForCompare(m.targetVal)
	oldIDs := make([]any, 0, len(objs))
	for _, obj := range objs {
		if obj == nil || !isModelOrSubclass(obj.ModelMeta(), expectedConcrete) {
			return dberr.NewFieldError(fmt.Sprintf("%q instance expected, got %T", m.rel.RelatedModel().ObjectName, obj), nil)
		}
		val, err := obj.GetFieldValue(m.fk.Attname())
		if err != nil || normalizePKForCompare(val) != expectedKey {
			return dberr.NewDoesNotExistError(m.rel.RelatedModel().ObjectName, fmt.Sprintf("%v is not related to %v", obj.PK(), m.instance.PK()), nil)
		}
		oldIDs = append(oldIDs, obj.PK())
	}
	if err := m.clearQuerySet(ctx, m.GetQuerySet().Filter(KV{"pk__in": oldIDs}), bulk); err != nil {
		return err
	}
	for _, obj := range objs {
		_ = obj.SetFieldValue(m.fk.Attname(), nil)
		obj.State().DeleteCachedField(m.fk.Name())
	}
	return nil
}

// Clear disassociates all related objects from m.instance by setting their ForeignKey to NULL.
func (m *RelatedManager) Clear(ctx context.Context) error {
	return m.ClearWithOptions(ctx, true)
}

// ClearWithOptions clears all related objects using bulk UPDATE or per-object Save.
func (m *RelatedManager) ClearWithOptions(ctx context.Context, bulk bool) error {
	if !m.fk.IsNull() {
		return dberr.NewFieldError(fmt.Sprintf("Cannot clear non-nullable ForeignKey %s.%s.", m.rel.RelatedModel().ObjectName, m.fk.Name()), nil)
	}
	if err := m.checkFKVal(); err != nil {
		return err
	}
	return m.clearQuerySet(ctx, m.GetQuerySet(), bulk)
}

func (m *RelatedManager) clearQuerySet(ctx context.Context, qs *QuerySet[Model], bulk bool) error {
	m.removePrefetchedObjects()
	if bulk {
		_, err := qs.Update(ctx, KV{m.fk.Name(): nil})
		return err
	}
	objs, err := qs.Fetch(ctx)
	if err != nil {
		return err
	}
	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for _, obj := range objs {
			if err := obj.SetFieldValue(m.fk.Attname(), nil); err != nil {
				return err
			}
			obj.State().DeleteCachedField(m.fk.Name())
			if err := Save(txCtx, m.db, obj, WithUpdateFields(m.fk.Name())); err != nil {
				return err
			}
		}
		return nil
	})
}

// Set replaces the related objects with objs (using differential remove+add by default, or clear+add with WithClear()).
func (m *RelatedManager) Set(ctx context.Context, objs []Model, opts ...RelatedSetOption) error {
	if err := m.checkFKVal(); err != nil {
		return err
	}
	m.removePrefetchedObjects()
	cfg := relatedSetConfig{bulk: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	copied := append([]Model(nil), objs...)
	if !m.fk.IsNull() {
		return m.AddWithOptions(ctx, copied, cfg.bulk)
	}

	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if cfg.clear {
			if err := m.ClearWithOptions(txCtx, cfg.bulk); err != nil {
				return err
			}
			return m.AddWithOptions(txCtx, copied, cfg.bulk)
		}
		existing, err := m.All().Fetch(txCtx)
		if err != nil {
			return err
		}
		oldMap := make(map[string]Model, len(existing))
		for _, old := range existing {
			oldMap[pkKey(old.ModelMeta(), old)] = old
		}
		var newObjs []Model
		for _, obj := range copied {
			k := pkKey(obj.ModelMeta(), obj)
			if _, exists := oldMap[k]; exists {
				delete(oldMap, k)
			} else {
				newObjs = append(newObjs, obj)
			}
		}
		if len(oldMap) > 0 {
			toRemove := make([]Model, 0, len(oldMap))
			for _, old := range oldMap {
				toRemove = append(toRemove, old)
			}
			if err := m.RemoveWithOptions(txCtx, toRemove, cfg.bulk); err != nil {
				return err
			}
		}
		return m.AddWithOptions(txCtx, newObjs, cfg.bulk)
	})
}

// Create creates a new related model instance pointing to m.instance.
func (m *RelatedManager) Create(ctx context.Context, attrs KV) (Model, error) {
	if err := m.checkFKVal(); err != nil {
		return nil, err
	}
	m.removePrefetchedObjects()
	merged := make(KV, len(attrs)+1)
	maps.Copy(merged, attrs)
	merged[m.fk.Name()] = m.instance
	return NewQuerySet[Model](m.db, m.rel.RelatedModel()).Create(ctx, merged)
}

// GetOrCreate looks up or creates a related object pointing to m.instance.
func (m *RelatedManager) GetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	if err := m.checkFKVal(); err != nil {
		return nil, false, err
	}
	merged := make(KV, len(params)+1)
	maps.Copy(merged, params)
	merged[m.fk.Name()] = m.instance
	obj, created, err := NewQuerySet[Model](m.db, m.rel.RelatedModel()).GetOrCreate(ctx, merged, opts...)
	if err == nil && created {
		m.removePrefetchedObjects()
	}
	return obj, created, err
}

// UpdateOrCreate looks up and updates or creates a related object pointing to m.instance.
func (m *RelatedManager) UpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	if err := m.checkFKVal(); err != nil {
		return nil, false, err
	}
	merged := make(KV, len(params)+1)
	maps.Copy(merged, params)
	merged[m.fk.Name()] = m.instance
	obj, created, err := NewQuerySet[Model](m.db, m.rel.RelatedModel()).UpdateOrCreate(ctx, merged, opts...)
	if err == nil {
		m.removePrefetchedObjects()
	}
	return obj, created, err
}

// --- ManyRelatedManager (Forward & Reverse M2M) ---

// ManyRelatedManager manages forward and reverse ManyToMany relations, including
// custom through models and symmetrical self-referential M2M relations.
type ManyRelatedManager struct {
	db                *conn.DB
	instance          Model
	rel               *ManyToManyRel
	m2m               *ManyToManyField
	reverse           bool
	targetModel       *ModelMeta
	through           *ModelMeta
	queryFieldName    string
	prefetchCacheName string
	sourceFieldName   string
	targetFieldName   string
	sourceField       *ForeignKey
	targetField       *ForeignKey
	symmetrical       bool
	coreFilters       KV
	sourceVal         any
}

// NewManyRelatedManager constructs a forward ManyRelatedManager for instance and m2m field.
func NewManyRelatedManager(db *conn.DB, instance Model, m2m *ManyToManyField) (*ManyRelatedManager, error) {
	if m2m == nil || m2m.RemoteRel == nil {
		return nil, dberr.NewFieldError("ManyToManyField must be finalized before constructing ManyRelatedManager", nil)
	}
	return newManyRelatedManager(db, instance, m2m.RemoteRel, false)
}

// NewReverseManyRelatedManager constructs a reverse ManyRelatedManager for instance and rel.
func NewReverseManyRelatedManager(db *conn.DB, instance Model, rel *ManyToManyRel) (*ManyRelatedManager, error) {
	return newManyRelatedManager(db, instance, rel, true)
}

// NewM2MManager resolves either a forward ManyToManyField or reverse ManyToManyRel by name on instance.
func NewM2MManager(db *conn.DB, instance Model, name string) (*ManyRelatedManager, error) {
	if instance == nil || instance.ModelMeta() == nil {
		return nil, dberr.NewFieldError("instance and ModelMeta must not be nil", nil)
	}
	meta := instance.ModelMeta()
	for _, mf := range meta.ManyToMany {
		if mf.Name() == name {
			return NewManyRelatedManager(db, instance, mf)
		}
	}
	for _, r := range meta.ReverseManyToMany {
		if r.AccessorName() == name || r.QueryName() == name {
			return NewReverseManyRelatedManager(db, instance, r)
		}
	}
	for _, p := range meta.GetParentList() {
		if p == nil {
			continue
		}
		for _, r := range p.ReverseManyToMany {
			if r.AccessorName() == name || r.QueryName() == name {
				return NewReverseManyRelatedManager(db, instance, r)
			}
		}
	}
	return nil, dberr.NewFieldDoesNotExistError(meta.ObjectName, name, "", nil)
}

func newManyRelatedManager(db *conn.DB, instance Model, rel *ManyToManyRel, reverse bool) (*ManyRelatedManager, error) {
	if instance == nil {
		return nil, dberr.NewFieldError("ManyRelatedManager requires a non-nil model instance", nil)
	}
	if rel == nil || rel.FieldRel == nil || rel.Through == nil {
		return nil, dberr.NewFieldError("ManyToManyRel must be finalized before constructing ManyRelatedManager", nil)
	}
	if !isModelPKSet(instance, instance.ModelMeta()) {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s instance needs to have a primary key value before a many-to-many relationship can be used.", instance.ModelMeta().ObjectName), nil)
	}

	m2m := rel.FieldRel
	fromFK, toFK := m2m.throughLinkFields()
	if fromFK == nil || toFK == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("could not resolve through link fields for %s", m2m.Name()), nil)
	}

	mgr := &ManyRelatedManager{
		db:       db,
		instance: instance,
		rel:      rel,
		m2m:      m2m,
		reverse:  reverse,
		through:  rel.Through,
	}

	if !reverse {
		mgr.targetModel = rel.ModelMeta
		mgr.queryFieldName = rel.QueryName()
		mgr.prefetchCacheName = m2m.Name()
		mgr.sourceFieldName = fromFK.Name()
		mgr.targetFieldName = toFK.Name()
		mgr.sourceField = fromFK
		mgr.targetField = toFK
		mgr.symmetrical = rel.Symmetrical && (m2m.ModelMeta() == m2m.TargetMeta)
	} else {
		mgr.targetModel = rel.RelatedModelMeta
		mgr.queryFieldName = m2m.Name()
		mgr.prefetchCacheName = rel.AccessorName()
		if mgr.prefetchCacheName == "" {
			mgr.prefetchCacheName = rel.QueryName()
		}
		mgr.sourceFieldName = toFK.Name()
		mgr.targetFieldName = fromFK.Name()
		mgr.sourceField = toFK
		mgr.targetField = fromFK
		mgr.symmetrical = false
	}

	tf := mgr.sourceField.resolveTargetField()
	var sourceVal any
	if tf != nil {
		v, err := instance.GetFieldValue(tf.Attname())
		if err == nil {
			if u, isNil, uerr := unwrapValue(v); uerr == nil {
				if isNil {
					sourceVal = nil
				} else {
					sourceVal = u
				}
			} else {
				sourceVal = v
			}
		} else {
			sourceVal = instance.PK()
		}
	} else {
		sourceVal = instance.PK()
	}
	if sourceVal == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("%s needs a value for %q before using M2M relation", instance.ModelMeta().ObjectName, mgr.sourceFieldName), nil)
	}
	mgr.sourceVal = sourceVal
	targetRHName := "pk"
	if tf != nil {
		targetRHName = tf.Name()
	}
	mgr.coreFilters = KV{mgr.queryFieldName + LookupSep + targetRHName: sourceVal}
	return mgr, nil
}

// Through returns the intermediary through ModelMeta.
func (m *ManyRelatedManager) Through() *ModelMeta {
	return m.through
}

func (m *ManyRelatedManager) removePrefetchedObjects() {
	if m.instance.State().PrefetchedObjectsCache != nil {
		delete(m.instance.State().PrefetchedObjectsCache, m.prefetchCacheName)
	}
}

func (m *ManyRelatedManager) hasPrefetchCache() bool {
	_, ok := m.instance.State().Prefetched(m.prefetchCacheName)
	return ok
}

// GetQuerySet returns a QuerySet[Model] scoped to related target objects,
// reusing PrefetchedObjectsCache if already prefetched (0 extra SQL queries).
func (m *ManyRelatedManager) GetQuerySet() *QuerySet[Model] {
	qs := NewManager[Model](m.db, m.targetModel).GetQuerySet()
	if cached, ok := m.instance.State().Prefetched(m.prefetchCacheName); ok {
		qs.resultCache = append([]Model(nil), cached...)
		qs.hasResultCache = true
		qs.prefetchDone = true
		return qs
	}
	return qs.nextIsSticky().Filter(m.coreFilters)
}

func (m *ManyRelatedManager) All() *QuerySet[Model]                  { return m.GetQuerySet() }
func (m *ManyRelatedManager) Fetch(ctx context.Context) ([]Model, error) {
	return m.GetQuerySet().Fetch(ctx)
}
func (m *ManyRelatedManager) Filter(args ...any) *QuerySet[Model]    { return m.GetQuerySet().Filter(args...) }
func (m *ManyRelatedManager) Exclude(args ...any) *QuerySet[Model]   { return m.GetQuerySet().Exclude(args...) }
func (m *ManyRelatedManager) OrderBy(fields ...any) *QuerySet[Model] { return m.GetQuerySet().OrderBy(fields...) }

func (m *ManyRelatedManager) constrainedTarget() *QuerySet[Model] {
	if m.targetModel != nil && m.targetModel.DefaultManagerFilter != nil {
		return nil
	}
	if !m.targetField.DBConstraint || m.db == nil || m.db.Features() == nil || !m.db.Features().SupportsForeignKeys() {
		return nil
	}
	qs := NewQuerySet[Model](m.db, m.through).Filter(KV{m.sourceFieldName: m.sourceVal})
	if m.targetField.IsNull() {
		qs = qs.Filter(KV{m.targetFieldName + LookupSep + "isnull": false})
	}
	return qs
}

func (m *ManyRelatedManager) Exists(ctx context.Context) (bool, error) {
	if !m.hasPrefetchCache() {
		if ct := m.constrainedTarget(); ct != nil {
			return ct.Exists(ctx)
		}
	}
	return m.GetQuerySet().Exists(ctx)
}

func (m *ManyRelatedManager) Count(ctx context.Context) (int64, error) {
	if !m.hasPrefetchCache() {
		if ct := m.constrainedTarget(); ct != nil {
			return ct.Count(ctx)
		}
	}
	return m.GetQuerySet().Count(ctx)
}

// Add links one or more target Model instances or PK values to m.instance.
// Optional WithThroughDefaults(KV) / WithSetThroughDefaults(KV) may be included among args.
func (m *ManyRelatedManager) Add(ctx context.Context, args ...any) error {
	var throughDefaults KV
	var objs []any
	for _, a := range args {
		switch v := a.(type) {
		case GetOrCreateOption:
			var cfg getOrCreateConfig
			v(&cfg)
			throughDefaults = cfg.throughDefaults
		case RelatedSetOption:
			var cfg relatedSetConfig
			v(&cfg)
			throughDefaults = cfg.throughDefaults
		default:
			objs = append(objs, a)
		}
	}
	return m.AddWithDefaults(ctx, throughDefaults, objs...)
}

// AddWithDefaults links objs (Models or PKs) to m.instance with optional throughDefaults on the intermediary table.
func (m *ManyRelatedManager) AddWithDefaults(ctx context.Context, throughDefaults KV, objs ...any) error {
	if len(objs) == 0 {
		return nil
	}
	if _, err := m.extractTargetIDs(m.targetField, objs); err != nil {
		return err
	}
	m.removePrefetchedObjects()
	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if err := m.addItems(txCtx, m.sourceField, m.targetField, m.sourceVal, throughDefaults, objs); err != nil {
			return err
		}
		if m.symmetrical {
			if err := m.addItems(txCtx, m.targetField, m.sourceField, m.sourceVal, throughDefaults, objs); err != nil {
				return err
			}
		}
		return nil
	})
}

func isModelOrSubclass(actual, expected *ModelMeta) bool {
	if actual == nil || expected == nil {
		return false
	}
	actualConcrete := actual.GetConcreteModel()
	expectedConcrete := expected.GetConcreteModel()
	if actualConcrete == expectedConcrete {
		return true
	}
	for _, p := range actualConcrete.GetParentList() {
		if p != nil && p.GetConcreteModel() == expectedConcrete {
			return true
		}
	}
	return false
}

func (m *ManyRelatedManager) extractTargetIDs(targetField *ForeignKey, objs []any) ([]any, error) {
	expectedConcrete := m.targetModel.GetConcreteModel()
	targetRH := targetField.resolveTargetField()
	seen := make(map[string]struct{}, len(objs))
	ids := make([]any, 0, len(objs))
	for _, raw := range objs {
		var id any
		if mod, ok := raw.(Model); ok {
			if mod == nil || !isModelOrSubclass(mod.ModelMeta(), expectedConcrete) {
				return nil, dberr.NewFieldError(fmt.Sprintf("%q instance expected, got %T", m.targetModel.ObjectName, raw), nil)
			}
			if targetRH != nil {
				v, err := mod.GetFieldValue(targetRH.Attname())
				if err == nil {
					if u, isNil, uerr := unwrapValue(v); uerr == nil {
						if isNil {
							id = nil
						} else {
							id = u
						}
					} else {
						id = v
					}
				} else {
					id = mod.PK()
				}
			} else {
				id = mod.PK()
			}
			if id == nil || !isModelPKSet(mod, mod.ModelMeta()) {
				return nil, dberr.NewFieldError(fmt.Sprintf("Cannot add %s: target primary key is unset", m.targetModel.ObjectName), nil)
			}
		} else {
			prep, err := targetField.GetPrepValue(raw)
			if err != nil {
				return nil, err
			}
			id = prep
		}
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(id), normalizePKForCompare(id))
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (m *ManyRelatedManager) dbAlias() string {
	if m.db != nil {
		return m.db.Alias()
	}
	return ""
}

func (m *ManyRelatedManager) newM2MEvent(ctx context.Context, action string, pkSet []any) M2MChangedEvent {
	return M2MChangedEvent{
		Ctx:      ctx,
		DB:       m.db,
		Sender:   m.through,
		Instance: m.instance,
		Action:   action,
		Reverse:  m.reverse,
		Model:    m.targetModel,
		PKSet:    pkSet,
		Using:    m.dbAlias(),
	}
}

func (m *ManyRelatedManager) addItems(ctx context.Context, srcFK, tgtFK *ForeignKey, srcVal any, throughDefaults KV, objs []any) error {
	targetIDs, err := m.extractTargetIDs(tgtFK, objs)
	if err != nil {
		return err
	}
	if len(targetIDs) == 0 {
		return nil
	}

	resolvedDefaults := resolveCallablesKV(throughDefaults)
	canIgnore := m.through.AutoCreated && m.db != nil && m.db.Features() != nil && m.db.Features().SupportsIgnoreConflicts() && len(resolvedDefaults) == 0
	mustSendSignals := hasM2MChangedListeners(m.through) && m.sourceFieldName == srcFK.Name()
	canFastAdd := canIgnore && !mustSendSignals

	var toInsert []any
	if canFastAdd {
		toInsert = targetIDs
	} else {
		existingVals, err := NewQuerySet[Model](m.db, m.through).
			Filter(KV{srcFK.Name(): srcVal, tgtFK.Name() + LookupSep + "in": targetIDs}).
			ValuesListFlat(ctx, tgtFK.Attname())
		if err != nil {
			return err
		}
		existingSet := make(map[string]struct{}, len(existingVals))
		for _, v := range existingVals {
			existingSet[fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))] = struct{}{}
		}
		for _, tid := range targetIDs {
			k := fmt.Sprintf("%T:%#v", normalizePKForCompare(tid), normalizePKForCompare(tid))
			if _, exists := existingSet[k]; !exists {
				toInsert = append(toInsert, tid)
			}
		}
	}

	if mustSendSignals {
		if err := sendM2MChanged(m.newM2MEvent(ctx, "pre_add", toInsert)); err != nil {
			return err
		}
	}

	if len(toInsert) > 0 {
		if !m.through.AutoCreated {
			for _, f := range m.through.LocalConcreteFields {
				if f == srcFK || f == tgtFK || f.IsPrimaryKey() || f.IsAutoCreated() || f.IsNull() || f.HasDefault() || f.HasDBDefault() {
					continue
				}
				if _, ok := GetRegisteredDefault(m.through.Label(), f.Name()); ok {
					continue
				}
				if _, ok := GetRegisteredDefault(m.through.LabelLower(), f.Name()); ok {
					continue
				}
				if _, ok := resolvedDefaults[f.Name()]; ok {
					continue
				}
				if _, ok := resolvedDefaults[f.Attname()]; ok {
					continue
				}
				return dberr.NewIntegrityError(fmt.Sprintf("NOT NULL constraint failed: %s.%s", m.through.DBTable, f.Column()), nil)
			}
		}
		rows := make([]Model, 0, len(toInsert))
		for _, tid := range toInsert {
			row := newModelForMeta(m.through)
			if err := applyModelAttrs(row, m.through, resolvedDefaults); err != nil {
				return err
			}
			if err := row.SetFieldValue(srcFK.Attname(), srcVal); err != nil {
				return err
			}
			if err := row.SetFieldValue(tgtFK.Attname(), tid); err != nil {
				return err
			}
			rows = append(rows, row)
		}

		var opts []BulkCreateOption
		if canIgnore {
			opts = append(opts, WithIgnoreConflicts())
		}
		if _, err := NewQuerySet[Model](m.db, m.through).BulkCreate(ctx, rows, opts...); err != nil {
			return err
		}
	}

	if mustSendSignals {
		return sendM2MChanged(m.newM2MEvent(ctx, "post_add", toInsert))
	}
	return nil
}

func (m *ManyRelatedManager) buildRemoveFilters(removedIDs []any) *QNode {
	var qNode *QNode
	if len(removedIDs) > 0 {
		qNode = Q(KV{m.sourceFieldName: m.sourceVal, m.targetFieldName + LookupSep + "in": removedIDs})
	} else {
		qNode = Q(KV{m.sourceFieldName: m.sourceVal})
	}
	if m.symmetrical {
		var sym *QNode
		if len(removedIDs) > 0 {
			sym = Q(KV{m.targetFieldName: m.sourceVal, m.sourceFieldName + LookupSep + "in": removedIDs})
		} else {
			sym = Q(KV{m.targetFieldName: m.sourceVal})
		}
		qNode = Or(qNode, sym)
	}
	return qNode
}

// Remove unlinks objs (Models or PKs) from m.instance.
func (m *ManyRelatedManager) Remove(ctx context.Context, objs ...any) error {
	if len(objs) == 0 {
		return nil
	}
	m.removePrefetchedObjects()
	ids, err := m.extractTargetIDs(m.targetField, objs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		mustSendSignals := hasM2MChangedListeners(m.through)
		if mustSendSignals {
			if err := sendM2MChanged(m.newM2MEvent(txCtx, "pre_remove", ids)); err != nil {
				return err
			}
		}
		filters := m.buildRemoveFilters(ids)
		if _, _, err := NewQuerySet[Model](m.db, m.through).Filter(filters).Delete(txCtx); err != nil {
			return err
		}
		if mustSendSignals {
			return sendM2MChanged(m.newM2MEvent(txCtx, "post_remove", ids))
		}
		return nil
	})
}

// Clear removes all M2M links for m.instance.
func (m *ManyRelatedManager) Clear(ctx context.Context) error {
	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		mustSendSignals := hasM2MChangedListeners(m.through)
		if mustSendSignals {
			if err := sendM2MChanged(m.newM2MEvent(txCtx, "pre_clear", nil)); err != nil {
				return err
			}
		}
		m.removePrefetchedObjects()
		filters := m.buildRemoveFilters(nil)
		if _, _, err := NewQuerySet[Model](m.db, m.through).Filter(filters).Delete(txCtx); err != nil {
			return err
		}
		if mustSendSignals {
			return sendM2MChanged(m.newM2MEvent(txCtx, "post_clear", nil))
		}
		return nil
	})
}

// Set replaces the M2M set for m.instance with objs (supporting WithClear() and WithSetThroughDefaults()).
func (m *ManyRelatedManager) Set(ctx context.Context, objs []any, opts ...RelatedSetOption) error {
	var cfg relatedSetConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	copied := append([]any(nil), objs...)
	newIDs, err := m.extractTargetIDs(m.targetField, copied)
	if err != nil {
		return err
	}
	m.removePrefetchedObjects()
	spFalse := false
	return conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if cfg.clear {
			if err := m.Clear(txCtx); err != nil {
				return err
			}
			return m.AddWithDefaults(txCtx, cfg.throughDefaults, copied...)
		}

		targetRH := m.targetField.resolveTargetField()
		targetAtt := "pk"
		if targetRH != nil {
			targetAtt = targetRH.Attname()
		}
		oldVals, err := m.GetQuerySet().ValuesListFlat(txCtx, targetAtt)
		if err != nil {
			return err
		}
		oldMap := make(map[string]any, len(oldVals))
		for _, v := range oldVals {
			oldMap[fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))] = v
		}

		var toAdd []any
		for _, nid := range newIDs {
			k := fmt.Sprintf("%T:%#v", normalizePKForCompare(nid), normalizePKForCompare(nid))
			if _, exists := oldMap[k]; exists {
				delete(oldMap, k)
			} else {
				toAdd = append(toAdd, nid)
			}
		}
		if len(oldMap) > 0 {
			toRemove := make([]any, 0, len(oldMap))
			for _, oldID := range oldMap {
				toRemove = append(toRemove, oldID)
			}
			if err := m.Remove(txCtx, toRemove...); err != nil {
				return err
			}
		}
		return m.AddWithDefaults(txCtx, cfg.throughDefaults, toAdd...)
	})
}

// Create creates a new target object and adds it to this M2M relation.
func (m *ManyRelatedManager) Create(ctx context.Context, attrs KV, opts ...GetOrCreateOption) (Model, error) {
	var cfg getOrCreateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	var newObj Model
	spFalse := false
	err := conn.Atomic(ctx, m.db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		var cErr error
		newObj, cErr = NewQuerySet[Model](m.db, m.targetModel).Create(txCtx, attrs)
		if cErr != nil {
			return cErr
		}
		return m.AddWithDefaults(txCtx, cfg.throughDefaults, newObj)
	})
	if err != nil {
		return nil, err
	}
	return newObj, nil
}

// GetOrCreate looks up a target object already linked to m.instance, or creates one and links it.
func (m *ManyRelatedManager) GetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	var cfg getOrCreateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	obj, created, err := m.GetQuerySet().GetOrCreate(ctx, params, opts...)
	if err != nil {
		return nil, false, err
	}
	if created {
		if err := m.AddWithDefaults(ctx, cfg.throughDefaults, obj); err != nil {
			return nil, false, err
		}
	}
	return obj, created, nil
}

// UpdateOrCreate looks up and updates a target object already linked to m.instance, or creates one and links it.
func (m *ManyRelatedManager) UpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	var cfg getOrCreateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	obj, created, err := m.GetQuerySet().UpdateOrCreate(ctx, params, opts...)
	if err != nil {
		return nil, false, err
	}
	if created {
		if err := m.AddWithDefaults(ctx, cfg.throughDefaults, obj); err != nil {
			return nil, false, err
		}
	}
	return obj, created, nil
}

// Ensure types import isn't unused if types.CASCADE etc. aren't referenced directly here.
var _ = types.AND
