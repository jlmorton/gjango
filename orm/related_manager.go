package orm

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// RelatedManagerOption configures RelatedManager, ManyRelatedManager, and GenericRelatedObjectManager.
type RelatedManagerOption func(*relatedManagerConfig)

type relatedManagerConfig struct {
	isBase        bool
	managerFilter func(*QuerySet[Model]) *QuerySet[Model]
}

// WithRelatedManagerBase bypasses the target model's DefaultManagerFilter.
func WithRelatedManagerBase() RelatedManagerOption {
	return func(c *relatedManagerConfig) { c.isBase = true }
}

// WithRelatedManagerFilter overrides the target model's manager queryset filter
// (mirroring Django's rel(manager="...") syntax).
func WithRelatedManagerFilter(fn func(*QuerySet[Model]) *QuerySet[Model]) RelatedManagerOption {
	return func(c *relatedManagerConfig) { c.managerFilter = fn }
}

func buildRelatedManagerTargetQS(db *conn.DB, targetMeta *ModelMeta, cfg relatedManagerConfig) *QuerySet[Model] {
	if cfg.managerFilter != nil {
		qs := NewBaseManager[Model](db, targetMeta).GetQuerySet()
		if filtered := cfg.managerFilter(qs); filtered != nil {
			return filtered
		}
		return qs
	}
	if cfg.isBase {
		return NewBaseManager[Model](db, targetMeta).GetQuerySet()
	}
	return NewManager[Model](db, targetMeta).GetQuerySet()
}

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
	usingAlias  string
	instance    Model
	rel         *ManyToOneRel
	relField    RelatedField
	fk          *ForeignKey
	fo          *ForeignObject
	targetField Field
	targetVal   any
	targetKey   string
	cacheName   string
	mgrCfg      relatedManagerConfig
}

// Using returns a copy of m bound to the specified connection alias.
func (m *RelatedManager) Using(alias string) *RelatedManager {
	cp := *m
	cp.usingAlias = alias
	return &cp
}

// UsingDB returns a copy of m bound to db.
func (m *RelatedManager) UsingDB(db *conn.DB) *RelatedManager {
	cp := *m
	cp.db = db
	if db != nil {
		cp.usingAlias = db.Alias()
	} else {
		cp.usingAlias = ""
	}
	return &cp
}

func (m *RelatedManager) resolveDB(isWrite bool) (*conn.DB, error) {
	return resolveRoutedDB(m.db, nil, m.usingAlias, m.rel.RelatedModel(), isWrite, m.instance)
}

func (m *RelatedManager) targetQS(isWrite bool) *QuerySet[Model] {
	qs := buildRelatedManagerTargetQS(m.db, m.rel.RelatedModel(), m.mgrCfg)
	qs.hintInstance = m.instance
	if m.usingAlias != "" {
		qs = qs.Using(m.usingAlias)
	} else if isWrite {
		qs.forWrite = true
	}
	return qs
}

// NewRelatedManager constructs a RelatedManager for instance and reverse relation rel.
func NewRelatedManager(db *conn.DB, instance Model, rel *ManyToOneRel, opts ...RelatedManagerOption) (*RelatedManager, error) {
	var cfg relatedManagerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if instance == nil {
		return nil, dberr.NewFieldError("RelatedManager requires a non-nil model instance", nil)
	}
	if rel == nil || rel.FieldRel == nil {
		return nil, dberr.NewFieldError("RelatedManager requires a non-nil ManyToOneRel", nil)
	}
	if !isModelPKSet(instance, instance.ModelMeta()) {
		return nil, dberr.NewFieldError(fmt.Sprintf("'%s' instance needs to have a primary key value before this relationship can be used.", instance.ModelMeta().ObjectName), nil)
	}
	cacheName := rel.AccessorName()
	if cacheName == "" {
		cacheName = rel.QueryName()
	}

	if fo, isFO := rel.FieldRel.(*ForeignObject); isFO {
		pairs := fo.RelatedFields()
		foreignFields := make([]Field, len(pairs))
		for i, p := range pairs {
			foreignFields[i] = p[1]
		}
		vals, key, ok := extractTupleFields(instance, foreignFields)
		var targetField Field
		if len(foreignFields) > 0 {
			targetField = foreignFields[0]
		}
		var targetVal any
		if ok {
			if len(vals) == 1 {
				targetVal = vals[0]
			} else {
				targetVal = vals
			}
		}
		return &RelatedManager{
			db:          db,
			instance:    instance,
			rel:         rel,
			relField:    fo,
			fo:          fo,
			targetField: targetField,
			targetVal:   targetVal,
			targetKey:   key,
			cacheName:   cacheName,
			mgrCfg:      cfg,
		}, nil
	}

	fk, ok := asFK(rel.FieldRel)
	if !ok {
		return nil, dberr.NewFieldError("ManyToOneRel field must be a ForeignKey or ForeignObject", nil)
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
	return &RelatedManager{
		db:          db,
		instance:    instance,
		rel:         rel,
		relField:    fk,
		fk:          fk,
		targetField: tf,
		targetVal:   targetVal,
		cacheName:   cacheName,
		mgrCfg:      cfg,
	}, nil
}

// WithManagerFilter returns a copy of m applying fn instead of the default manager filter.
func (m *RelatedManager) WithManagerFilter(fn func(*QuerySet[Model]) *QuerySet[Model]) *RelatedManager {
	cp := *m
	cp.mgrCfg.managerFilter = fn
	return &cp
}

// NewRelatedManagerByName looks up a reverse ManyToOneRel by accessor or query name on instance and builds a RelatedManager.
func NewRelatedManagerByName(db *conn.DB, instance Model, relName string, opts ...RelatedManagerOption) (*RelatedManager, error) {
	if instance == nil || instance.ModelMeta() == nil {
		return nil, dberr.NewFieldError("instance and ModelMeta must not be nil", nil)
	}
	meta := instance.ModelMeta()
	for _, r := range meta.RelatedObjects {
		if m2o, ok := r.(*ManyToOneRel); ok {
			if m2o.AccessorName() == relName || m2o.QueryName() == relName {
				return NewRelatedManager(db, instance, m2o, opts...)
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
	qs := m.targetQS(false)
	if m.mgrCfg.managerFilter == nil && !m.mgrCfg.isBase {
		if cached, ok := m.instance.State().Prefetched(m.cacheName); ok {
			qs.resultCache = append([]Model(nil), cached...)
			qs.hasResultCache = true
			qs.fromPrefetch = true
			qs.prefetchDone = true
			return qs
		}
	}
	if m.targetVal == nil {
		return qs.None()
	}
	relFieldName := m.relField.Name()
	qs = qs.Filter(KV{relFieldName: m.instance})
	if m.targetVal != nil && m.db != nil && m.db.Features() != nil && m.db.Features().InterpretsEmptyStringsAsNulls() {
		if s, ok := m.targetVal.(string); ok && s == "" {
			return qs.None()
		}
	}
	if m.fo != nil {
		if m.targetKey != "" {
			qs.knownRelatedObjects = map[Field]map[any]Model{
				m.fo: {m.targetKey: m.instance},
			}
		}
	} else if m.fk != nil {
		qs.knownRelatedObjects = map[Field]map[any]Model{
			m.fk: {normalizePKForCompare(m.targetVal): m.instance},
		}
	}
	return qs
}

func (m *RelatedManager) All() *QuerySet[Model]                  { return m.GetQuerySet() }
func (m *RelatedManager) Fetch(ctx context.Context) ([]Model, error) {
	return m.GetQuerySet().Fetch(ctx)
}
func (m *RelatedManager) Get(ctx context.Context, args ...any) (Model, error) {
	return m.GetQuerySet().Get(ctx, args...)
}
func (m *RelatedManager) First(ctx context.Context) (Model, error) {
	return m.GetQuerySet().First(ctx)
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
func (m *RelatedManager) Update(ctx context.Context, updates KV) (int64, error) {
	qs := m.GetQuerySet()
	qs.forWrite = true
	return qs.Update(ctx, updates)
}
func (m *RelatedManager) Delete(ctx context.Context) (int64, map[string]int64, error) {
	qs := m.GetQuerySet()
	qs.forWrite = true
	return qs.Delete(ctx)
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
		if err := CheckRelationAllowed(obj, m.instance); err != nil {
			return err
		}
		if m.fo != nil {
			return setForeignObjectField(obj, m.fo, m.instance)
		}
		if err := obj.SetFieldValue(m.fk.Attname(), m.targetVal); err != nil {
			return err
		}
		obj.State().SetCachedField(m.fk.Name(), m.instance)
		return nil
	}

	writeDB, err := m.resolveDB(true)
	if err != nil {
		return err
	}

	if bulk {
		writeAlias := dbAliasOrDefault(writeDB)
		pks := make([]any, 0, len(objs))
		for _, obj := range objs {
			if err := checkAndSet(obj); err != nil {
				return err
			}
			if obj.State().Adding || !isModelPKSet(obj, obj.ModelMeta()) || ResolveModelDBAlias(obj) != writeAlias {
				return dberr.NewFieldError(fmt.Sprintf("%v instance isn't saved. Use bulk=False or save the object first.", obj), nil)
			}
			pks = append(pks, obj.PK())
		}
		updatesKV := KV{}
		if m.fo != nil {
			for _, p := range m.fo.RelatedFields() {
				v, err := m.instance.GetFieldValue(p[1].Attname())
				if err == nil {
					if u, isNil, uerr := unwrapValue(v); uerr == nil {
						if isNil {
							v = nil
						} else {
							v = u
						}
					}
					updatesKV[p[0].Name()] = v
				}
			}
		} else {
			updatesKV[m.fk.Name()] = m.instance
		}
		_, err := m.targetQS(true).Using(writeAlias).
			Filter(KV{"pk__in": pks}).
			Update(ctx, updatesKV)
		return err
	}

	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for _, obj := range objs {
			if err := checkAndSet(obj); err != nil {
				return err
			}
			if err := Save(txCtx, writeDB, obj); err != nil {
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
	if !m.relField.IsNull() {
		return dberr.NewFieldError(fmt.Sprintf("Cannot remove from non-nullable ForeignKey %s.%s.", m.rel.RelatedModel().ObjectName, m.relField.Name()), nil)
	}
	if len(objs) == 0 {
		return nil
	}
	if err := m.checkFKVal(); err != nil {
		return err
	}
	expectedConcrete := m.rel.RelatedModel().GetConcreteModel()
	oldIDs := make([]any, 0, len(objs))
	for _, obj := range objs {
		if obj == nil || !isModelOrSubclass(obj.ModelMeta(), expectedConcrete) {
			return dberr.NewFieldError(fmt.Sprintf("%q instance expected, got %T", m.rel.RelatedModel().ObjectName, obj), nil)
		}
		if m.fo != nil {
			pairs := m.fo.RelatedFields()
			localFields := make([]Field, len(pairs))
			for i, p := range pairs {
				localFields[i] = p[0]
			}
			_, objKey, ok := extractTupleFields(obj, localFields)
			if !ok || objKey != m.targetKey {
				return dberr.NewDoesNotExistError(m.rel.RelatedModel().ObjectName, fmt.Sprintf("%v is not related to %v", obj.PK(), m.instance.PK()), nil)
			}
		} else {
			expectedKey := normalizePKForCompare(m.targetVal)
			val, err := obj.GetFieldValue(m.fk.Attname())
			if err != nil || normalizePKForCompare(val) != expectedKey {
				return dberr.NewDoesNotExistError(m.rel.RelatedModel().ObjectName, fmt.Sprintf("%v is not related to %v", obj.PK(), m.instance.PK()), nil)
			}
		}
		oldIDs = append(oldIDs, obj.PK())
	}
	remQS := m.targetQS(true).Filter(KV{"pk__in": oldIDs})
	cleared, err := m.clearQuerySet(ctx, remQS, bulk)
	if err != nil {
		return err
	}
	for _, obj := range objs {
		if cleared != nil {
			if _, ok := cleared[pkKey(obj.ModelMeta(), obj)]; !ok {
				continue
			}
		}
		if m.fo != nil {
			_ = setForeignObjectField(obj, m.fo, nil)
		} else {
			_ = obj.SetFieldValue(m.fk.Attname(), nil)
		}
		obj.State().DeleteCachedField(m.relField.Name())
	}
	return nil
}

// Clear disassociates all related objects from m.instance by setting their ForeignKey to NULL.
func (m *RelatedManager) Clear(ctx context.Context) error {
	return m.ClearWithOptions(ctx, true)
}

func (m *RelatedManager) scopedWriteQS() *QuerySet[Model] {
	qs := m.targetQS(true)
	if m.targetVal == nil {
		return qs.None()
	}
	return qs.Filter(KV{m.relField.Name(): m.instance})
}

// ClearWithOptions clears all related objects using bulk UPDATE or per-object Save.
func (m *RelatedManager) ClearWithOptions(ctx context.Context, bulk bool) error {
	if !m.relField.IsNull() {
		return dberr.NewFieldError(fmt.Sprintf("Cannot clear non-nullable ForeignKey %s.%s.", m.rel.RelatedModel().ObjectName, m.relField.Name()), nil)
	}
	if err := m.checkFKVal(); err != nil {
		return err
	}
	_, err := m.clearQuerySet(ctx, m.scopedWriteQS(), bulk)
	return err
}

func (m *RelatedManager) clearQuerySet(ctx context.Context, qs *QuerySet[Model], bulk bool) (map[string]struct{}, error) {
	m.removePrefetchedObjects()
	hasFilter := m.mgrCfg.managerFilter != nil || (m.rel.RelatedModel() != nil && m.rel.RelatedModel().DefaultManagerFilter != nil && !m.mgrCfg.isBase)
	clearUpdates := KV{}
	if m.fo != nil {
		for _, p := range m.fo.RelatedFields() {
			clearUpdates[p[0].Name()] = nil
		}
	} else {
		clearUpdates[m.fk.Name()] = nil
	}
	if bulk {
		if !hasFilter {
			_, err := qs.Update(ctx, clearUpdates)
			return nil, err
		}
		objs, err := qs.Fetch(ctx)
		if err != nil {
			return nil, err
		}
		if len(objs) == 0 {
			return map[string]struct{}{}, nil
		}
		cleared := make(map[string]struct{}, len(objs))
		pks := make([]any, 0, len(objs))
		for _, obj := range objs {
			cleared[pkKey(obj.ModelMeta(), obj)] = struct{}{}
			pks = append(pks, obj.PK())
		}
		if _, err := NewBaseManager[Model](m.db, m.rel.RelatedModel()).Filter(KV{"pk__in": pks}).Update(ctx, clearUpdates); err != nil {
			return nil, err
		}
		return cleared, nil
	}
	objs, err := qs.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	writeDB, wErr := m.resolveDB(true)
	if wErr != nil {
		return nil, wErr
	}
	cleared := make(map[string]struct{}, len(objs))
	spFalse := false
	err = conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for _, obj := range objs {
			if m.fo != nil {
				if err := setForeignObjectField(obj, m.fo, nil); err != nil {
					return err
				}
				obj.State().DeleteCachedField(m.fo.Name())
				var uFields []string
				for _, p := range m.fo.RelatedFields() {
					uFields = append(uFields, p[0].Name())
				}
				if err := Save(txCtx, writeDB, obj, WithUpdateFields(uFields...)); err != nil {
					return err
				}
			} else {
				if err := obj.SetFieldValue(m.fk.Attname(), nil); err != nil {
					return err
				}
				obj.State().DeleteCachedField(m.fk.Name())
				if err := Save(txCtx, writeDB, obj, WithUpdateFields(m.fk.Name())); err != nil {
					return err
				}
			}
			cleared[pkKey(obj.ModelMeta(), obj)] = struct{}{}
		}
		return nil
	})
	return cleared, err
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
	if !m.relField.IsNull() {
		return m.AddWithOptions(ctx, copied, cfg.bulk)
	}

	writeDB, err := m.resolveDB(true)
	if err != nil {
		return err
	}
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if cfg.clear {
			if err := m.ClearWithOptions(txCtx, cfg.bulk); err != nil {
				return err
			}
			return m.AddWithOptions(txCtx, copied, cfg.bulk)
		}
		existing, err := m.scopedWriteQS().Fetch(txCtx)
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
	merged[m.relField.Name()] = m.instance
	return m.targetQS(true).Create(ctx, merged)
}

// GetOrCreate looks up or creates a related object pointing to m.instance.
func (m *RelatedManager) GetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	if err := m.checkFKVal(); err != nil {
		return nil, false, err
	}
	merged := make(KV, len(params)+1)
	maps.Copy(merged, params)
	merged[m.relField.Name()] = m.instance
	obj, created, err := m.targetQS(true).GetOrCreate(ctx, merged, opts...)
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
	merged[m.relField.Name()] = m.instance
	obj, created, err := m.targetQS(true).UpdateOrCreate(ctx, merged, opts...)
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
	usingAlias        string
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
	sourceField       RelatedField
	targetField       RelatedField
	symmetrical       bool
	coreFilters       KV
	sourceVal         any
	mgrCfg            relatedManagerConfig
}

// Using returns a copy of m bound to the specified connection alias.
func (m *ManyRelatedManager) Using(alias string) *ManyRelatedManager {
	cp := *m
	cp.usingAlias = alias
	return &cp
}

// UsingDB returns a copy of m bound to db.
func (m *ManyRelatedManager) UsingDB(db *conn.DB) *ManyRelatedManager {
	cp := *m
	cp.db = db
	if db != nil {
		cp.usingAlias = db.Alias()
	} else {
		cp.usingAlias = ""
	}
	return &cp
}

func (m *ManyRelatedManager) resolveThroughDB(isWrite bool) (*conn.DB, error) {
	return resolveRoutedDB(m.db, nil, m.usingAlias, m.through, isWrite, m.instance)
}

func (m *ManyRelatedManager) checkModelsAllowed(objs []any) error {
	for _, raw := range objs {
		mod, ok := raw.(Model)
		if !ok || mod == nil || isNilModel(mod) {
			continue
		}
		allowed, err := DefaultRouter().AllowRelation(m.instance, mod, nil)
		if err != nil {
			return err
		}
		if !allowed {
			return dberr.NewFieldError(
				fmt.Sprintf("Cannot add %q: instance is on database %q, value is on database %q",
					fmt.Sprint(mod), ResolveModelDBAlias(m.instance), ResolveModelDBAlias(mod)),
				nil,
			)
		}
	}
	return nil
}

// NewManyRelatedManager constructs a forward ManyRelatedManager for instance and m2m field.
func NewManyRelatedManager(db *conn.DB, instance Model, m2m *ManyToManyField, opts ...RelatedManagerOption) (*ManyRelatedManager, error) {
	if m2m == nil || m2m.RemoteRel == nil {
		return nil, dberr.NewFieldError("ManyToManyField must be finalized before constructing ManyRelatedManager", nil)
	}
	return newManyRelatedManager(db, instance, m2m.RemoteRel, false, opts...)
}

// NewReverseManyRelatedManager constructs a reverse ManyRelatedManager for instance and rel.
func NewReverseManyRelatedManager(db *conn.DB, instance Model, rel *ManyToManyRel, opts ...RelatedManagerOption) (*ManyRelatedManager, error) {
	return newManyRelatedManager(db, instance, rel, true, opts...)
}

// NewM2MManager resolves either a forward ManyToManyField or reverse ManyToManyRel by name on instance.
func NewM2MManager(db *conn.DB, instance Model, name string, opts ...RelatedManagerOption) (*ManyRelatedManager, error) {
	if instance == nil || instance.ModelMeta() == nil {
		return nil, dberr.NewFieldError("instance and ModelMeta must not be nil", nil)
	}
	meta := instance.ModelMeta()
	for _, mf := range meta.ManyToMany {
		if mf.Name() == name {
			return NewManyRelatedManager(db, instance, mf, opts...)
		}
	}
	for _, r := range meta.ReverseManyToMany {
		if r.AccessorName() == name || r.QueryName() == name {
			return NewReverseManyRelatedManager(db, instance, r, opts...)
		}
	}
	for _, p := range meta.GetParentList() {
		if p == nil {
			continue
		}
		for _, r := range p.ReverseManyToMany {
			if r.AccessorName() == name || r.QueryName() == name {
				return NewReverseManyRelatedManager(db, instance, r, opts...)
			}
		}
	}
	return nil, dberr.NewFieldDoesNotExistError(meta.ObjectName, name, "", nil)
}

func newManyRelatedManager(db *conn.DB, instance Model, rel *ManyToManyRel, reverse bool, opts ...RelatedManagerOption) (*ManyRelatedManager, error) {
	var cfg relatedManagerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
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
	mgr.mgrCfg = cfg

	pairs := mgr.sourceField.RelatedFields()
	if len(pairs) > 1 {
		foreignFields := make([]Field, len(pairs))
		for i, p := range pairs {
			foreignFields[i] = p[1]
		}
		vals, _, ok := extractTupleFields(instance, foreignFields)
		if !ok {
			return nil, dberr.NewFieldError(fmt.Sprintf("%s needs values for %q before using M2M relation", instance.ModelMeta().ObjectName, mgr.sourceFieldName), nil)
		}
		mgr.sourceVal = vals
		mgr.coreFilters = KV{mgr.queryFieldName: instance}
		return mgr, nil
	}

	var tf Field
	if len(pairs) == 1 {
		tf = pairs[0][1]
	} else if fk, ok := asFK(mgr.sourceField); ok {
		tf = fk.resolveTargetField()
	}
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

// WithManagerFilter returns a copy of m applying fn instead of the default manager filter.
func (m *ManyRelatedManager) WithManagerFilter(fn func(*QuerySet[Model]) *QuerySet[Model]) *ManyRelatedManager {
	cp := *m
	cp.mgrCfg.managerFilter = fn
	return &cp
}

// GetQuerySet returns a QuerySet[Model] scoped to related target objects,
// reusing PrefetchedObjectsCache if already prefetched (0 extra SQL queries).
func (m *ManyRelatedManager) GetQuerySet() *QuerySet[Model] {
	qs := buildRelatedManagerTargetQS(m.db, m.targetModel, m.mgrCfg)
	qs.hintInstance = m.instance
	if m.usingAlias != "" {
		qs = qs.Using(m.usingAlias)
	}
	qs = qs.nextIsSticky().Filter(m.coreFilters)
	if m.mgrCfg.managerFilter == nil && !m.mgrCfg.isBase {
		if cached, ok := m.instance.State().Prefetched(m.prefetchCacheName); ok {
			qs.resultCache = append([]Model(nil), cached...)
			qs.hasResultCache = true
			qs.fromPrefetch = true
			qs.prefetchDone = true
			return qs
		}
	}
	return qs
}

func (m *ManyRelatedManager) Update(ctx context.Context, updates KV) (int64, error) {
	qs := m.GetQuerySet()
	qs.forWrite = true
	return qs.Update(ctx, updates)
}

func (m *ManyRelatedManager) Delete(ctx context.Context) (int64, map[string]int64, error) {
	qs := m.GetQuerySet()
	qs.forWrite = true
	return qs.Delete(ctx)
}

func (m *ManyRelatedManager) All() *QuerySet[Model]                  { return m.GetQuerySet() }
func (m *ManyRelatedManager) Fetch(ctx context.Context) ([]Model, error) {
	return m.GetQuerySet().Fetch(ctx)
}
func (m *ManyRelatedManager) Get(ctx context.Context, args ...any) (Model, error) {
	return m.GetQuerySet().Get(ctx, args...)
}
func (m *ManyRelatedManager) First(ctx context.Context) (Model, error) {
	return m.GetQuerySet().First(ctx)
}
func (m *ManyRelatedManager) Filter(args ...any) *QuerySet[Model]    { return m.GetQuerySet().Filter(args...) }
func (m *ManyRelatedManager) Exclude(args ...any) *QuerySet[Model]   { return m.GetQuerySet().Exclude(args...) }
func (m *ManyRelatedManager) OrderBy(fields ...any) *QuerySet[Model] { return m.GetQuerySet().OrderBy(fields...) }

func (m *ManyRelatedManager) constrainedTarget() *QuerySet[Model] {
	if m.mgrCfg.managerFilter != nil || (m.targetModel != nil && m.targetModel.DefaultManagerFilter != nil && !m.mgrCfg.isBase) {
		return nil
	}
	tgtFK, ok := asFK(m.targetField)
	if !ok || !tgtFK.DBConstraint || m.db == nil || m.db.Features() == nil || !m.db.Features().SupportsForeignKeys() {
		return nil
	}
	if _, srcIsFK := asFK(m.sourceField); !srcIsFK {
		return nil
	}
	qs := NewQuerySet[Model](m.db, m.through).Filter(KV{m.sourceFieldName: m.sourceVal})
	qs.hintInstance = m.instance
	if m.usingAlias != "" {
		qs = qs.Using(m.usingAlias)
	}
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
	srcFK, srcOK := asFK(m.sourceField)
	tgtFK, tgtOK := asFK(m.targetField)
	if !srcOK || !tgtOK {
		return dberr.NewFieldError("Cannot use Add() on a ManyToManyField backed by ForeignObject; create through model instances directly.", nil)
	}
	if err := m.checkModelsAllowed(objs); err != nil {
		return err
	}
	if _, err := m.extractTargetIDs(tgtFK, objs); err != nil {
		return err
	}
	writeDB, err := m.resolveThroughDB(true)
	if err != nil {
		return err
	}
	m.removePrefetchedObjects()
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if err := m.addItemsToDB(txCtx, writeDB, srcFK, tgtFK, m.sourceVal, throughDefaults, objs); err != nil {
			return err
		}
		if m.symmetrical {
			if err := m.addItemsToDB(txCtx, writeDB, tgtFK, srcFK, m.sourceVal, throughDefaults, objs); err != nil {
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

func (m *ManyRelatedManager) newM2MEvent(ctx context.Context, db *conn.DB, action string, pkSet []any) M2MChangedEvent {
	if db == nil {
		db = m.db
	}
	alias := ""
	if db != nil {
		alias = dbAliasOrDefault(db)
	}
	return M2MChangedEvent{
		Ctx:      ctx,
		DB:       db,
		Sender:   m.through,
		Instance: m.instance,
		Action:   action,
		Reverse:  m.reverse,
		Model:    m.targetModel,
		PKSet:    pkSet,
		Using:    alias,
	}
}

func (m *ManyRelatedManager) addItemsToDB(ctx context.Context, db *conn.DB, srcFK, tgtFK *ForeignKey, srcVal any, throughDefaults KV, objs []any) error {
	targetIDs, err := m.extractTargetIDs(tgtFK, objs)
	if err != nil {
		return err
	}
	if len(targetIDs) == 0 {
		return nil
	}

	resolvedDefaults := resolveCallablesKV(throughDefaults)
	canIgnore := m.through.AutoCreated && db != nil && db.Features() != nil && db.Features().SupportsIgnoreConflicts() && len(resolvedDefaults) == 0
	mustSendSignals := hasM2MChangedListeners(m.through) && m.sourceFieldName == srcFK.Name()
	canFastAdd := canIgnore && !mustSendSignals

	var toInsert []any
	if canFastAdd {
		toInsert = targetIDs
	} else {
		throughQS := NewQuerySet[Model](db, m.through)
		throughQS.hintInstance = m.instance
		throughQS.forWrite = true
		existingVals, err := throughQS.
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
		if err := sendM2MChanged(m.newM2MEvent(ctx, db, "pre_add", toInsert)); err != nil {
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
		bulkQS := NewQuerySet[Model](db, m.through)
		bulkQS.hintInstance = m.instance
		bulkQS.forWrite = true
		if _, err := bulkQS.BulkCreate(ctx, rows, opts...); err != nil {
			return err
		}
	}

	if mustSendSignals {
		return sendM2MChanged(m.newM2MEvent(ctx, db, "post_add", toInsert))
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

func (m *ManyRelatedManager) hasTargetManagerFilter() bool {
	return m.mgrCfg.managerFilter != nil || (m.targetModel != nil && m.targetModel.DefaultManagerFilter != nil && !m.mgrCfg.isBase)
}

func (m *ManyRelatedManager) visibleTargetIDs(ctx context.Context, candidateIDs []any) ([]any, error) {
	tgtFK, ok := asFK(m.targetField)
	if !ok {
		return nil, dberr.NewFieldError("Cannot query visible target IDs on a ManyToManyField backed by ForeignObject.", nil)
	}
	targetRH := tgtFK.resolveTargetField()
	targetAtt := "pk"
	if targetRH != nil {
		targetAtt = targetRH.Attname()
	}
	qs := m.GetQuerySet()
	if len(candidateIDs) > 0 {
		qs = qs.Filter(KV{"pk__in": candidateIDs})
	}
	return qs.ValuesListFlat(ctx, targetAtt)
}

// Remove unlinks objs (Models or PKs) from m.instance.
func (m *ManyRelatedManager) Remove(ctx context.Context, objs ...any) error {
	if len(objs) == 0 {
		return nil
	}
	tgtFK, ok := asFK(m.targetField)
	if !ok {
		return dberr.NewFieldError("Cannot use Remove() on a ManyToManyField backed by ForeignObject.", nil)
	}
	if err := m.checkModelsAllowed(objs); err != nil {
		return err
	}
	m.removePrefetchedObjects()
	ids, err := m.extractTargetIDs(tgtFK, objs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	writeDB, err := m.resolveThroughDB(true)
	if err != nil {
		return err
	}
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if m.hasTargetManagerFilter() {
			visible, vErr := m.visibleTargetIDs(txCtx, ids)
			if vErr != nil {
				return vErr
			}
			ids = visible
			if len(ids) == 0 {
				return nil
			}
		}
		mustSendSignals := hasM2MChangedListeners(m.through)
		if mustSendSignals {
			if err := sendM2MChanged(m.newM2MEvent(txCtx, writeDB, "pre_remove", ids)); err != nil {
				return err
			}
		}
		filters := m.buildRemoveFilters(ids)
		delQS := NewQuerySet[Model](writeDB, m.through)
		delQS.hintInstance = m.instance
		delQS.forWrite = true
		if _, _, err := delQS.Filter(filters).Delete(txCtx); err != nil {
			return err
		}
		if mustSendSignals {
			return sendM2MChanged(m.newM2MEvent(txCtx, writeDB, "post_remove", ids))
		}
		return nil
	})
}

// Clear removes all M2M links for m.instance.
func (m *ManyRelatedManager) Clear(ctx context.Context) error {
	writeDB, err := m.resolveThroughDB(true)
	if err != nil {
		return err
	}
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		m.removePrefetchedObjects()
		var ids []any
		if m.hasTargetManagerFilter() {
			visible, vErr := m.visibleTargetIDs(txCtx, nil)
			if vErr != nil {
				return vErr
			}
			ids = visible
			if len(ids) == 0 {
				return nil
			}
		}
		mustSendSignals := hasM2MChangedListeners(m.through)
		if mustSendSignals {
			if err := sendM2MChanged(m.newM2MEvent(txCtx, writeDB, "pre_clear", nil)); err != nil {
				return err
			}
		}
		filters := m.buildRemoveFilters(ids)
		delQS := NewQuerySet[Model](writeDB, m.through)
		delQS.hintInstance = m.instance
		delQS.forWrite = true
		if _, _, err := delQS.Filter(filters).Delete(txCtx); err != nil {
			return err
		}
		if mustSendSignals {
			return sendM2MChanged(m.newM2MEvent(txCtx, writeDB, "post_clear", nil))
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
	tgtFK, ok := asFK(m.targetField)
	if !ok {
		return dberr.NewFieldError("Cannot use Set() on a ManyToManyField backed by ForeignObject.", nil)
	}
	if err := m.checkModelsAllowed(copied); err != nil {
		return err
	}
	newIDs, err := m.extractTargetIDs(tgtFK, copied)
	if err != nil {
		return err
	}
	writeDB, err := m.resolveThroughDB(true)
	if err != nil {
		return err
	}
	m.removePrefetchedObjects()
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if cfg.clear {
			if err := m.Clear(txCtx); err != nil {
				return err
			}
			return m.AddWithDefaults(txCtx, cfg.throughDefaults, copied...)
		}

		targetRH := tgtFK.resolveTargetField()
		targetAtt := "pk"
		if targetRH != nil {
			targetAtt = targetRH.Attname()
		}
		targetQS := m.GetQuerySet()
		targetQS.forWrite = true
		oldVals, err := targetQS.ValuesListFlat(txCtx, targetAtt)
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
	writeDB, err := resolveRoutedDB(m.db, nil, m.usingAlias, m.targetModel, true, m.instance)
	if err != nil {
		return nil, err
	}
	var newObj Model
	spFalse := false
	err = conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		var cErr error
		cQS := NewQuerySet[Model](writeDB, m.targetModel)
		cQS.hintInstance = m.instance
		cQS.forWrite = true
		newObj, cErr = cQS.Create(txCtx, attrs)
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
	writeDB, err := resolveRoutedDB(m.db, nil, m.usingAlias, m.instance.ModelMeta(), true, m.instance)
	if err != nil {
		return nil, false, err
	}
	qs := m.GetQuerySet().Using(dbAliasOrDefault(writeDB))
	qs.forWrite = true
	obj, created, err := qs.GetOrCreate(ctx, params, opts...)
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
	writeDB, err := resolveRoutedDB(m.db, nil, m.usingAlias, m.instance.ModelMeta(), true, m.instance)
	if err != nil {
		return nil, false, err
	}
	qs := m.GetQuerySet().Using(dbAliasOrDefault(writeDB))
	qs.forWrite = true
	obj, created, err := qs.UpdateOrCreate(ctx, params, opts...)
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

// --- GenericRelatedObjectManager (GenericRelation) ---

// GenericRelatedObjectManager manages the one-to-many relation created by a GenericRelation.
type GenericRelatedObjectManager struct {
	db                *conn.DB
	usingAlias        string
	instance          Model
	gr                *GenericRelation
	targetMeta        *ModelMeta
	ctSource          *ModelMeta
	prefetchCacheName string
	mgrCfg            relatedManagerConfig
}

// Using returns a copy of m bound to the specified connection alias.
func (m *GenericRelatedObjectManager) Using(alias string) *GenericRelatedObjectManager {
	cp := *m
	cp.usingAlias = alias
	return &cp
}

// UsingDB returns a copy of m bound to db.
func (m *GenericRelatedObjectManager) UsingDB(db *conn.DB) *GenericRelatedObjectManager {
	cp := *m
	cp.db = db
	if db != nil {
		cp.usingAlias = db.Alias()
	} else {
		cp.usingAlias = ""
	}
	return &cp
}

func (m *GenericRelatedObjectManager) resolveTargetDB(isWrite bool) (*conn.DB, error) {
	return resolveRoutedDB(m.db, nil, m.usingAlias, m.targetMeta, isWrite, m.instance)
}

func (m *GenericRelatedObjectManager) targetQS(isWrite bool) *QuerySet[Model] {
	qs := buildRelatedManagerTargetQS(m.db, m.targetMeta, m.mgrCfg)
	qs.hintInstance = m.instance
	if m.usingAlias != "" {
		qs = qs.Using(m.usingAlias)
	} else if isWrite {
		qs.forWrite = true
	}
	return qs
}

// NewGenericRelatedManager constructs a GenericRelatedObjectManager for instance and gr.
func NewGenericRelatedManager(db *conn.DB, instance Model, gr *GenericRelation, opts ...RelatedManagerOption) (*GenericRelatedObjectManager, error) {
	if instance == nil || instance.ModelMeta() == nil {
		return nil, dberr.NewFieldError("GenericRelatedObjectManager requires a non-nil model instance", nil)
	}
	if gr == nil {
		return nil, dberr.NewFieldError("GenericRelatedObjectManager requires a non-nil GenericRelation", nil)
	}
	srcMeta := instance.ModelMeta()
	if !isModelPKSetForRelation(instance, srcMeta) {
		return nil, dberr.NewFieldError(fmt.Sprintf("'%s' instance needs to have a primary key value before this relationship can be used.", srcMeta.ObjectName), nil)
	}
	targetMeta := gr.TargetMeta
	if targetMeta == nil && srcMeta.registry != nil {
		if resolved, err := srcMeta.registry.resolveTargetLocked(srcMeta.AppLabel, srcMeta, gr.TargetModel); err == nil {
			targetMeta = resolved
			gr.TargetMeta = resolved
		}
	}
	if targetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("GenericRelation %q target %q is not resolved", gr.Name, gr.TargetModel), nil)
	}
	var cfg relatedManagerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	ctSource := srcMeta
	if gr.ForConcreteModel {
		ctSource = srcMeta.GetConcreteModel()
	}
	return &GenericRelatedObjectManager{
		db:                db,
		instance:          instance,
		gr:                gr,
		targetMeta:        targetMeta,
		ctSource:          ctSource,
		prefetchCacheName: gr.Name,
		mgrCfg:            cfg,
	}, nil
}

// NewGenericRelatedManagerByName looks up a GenericRelation by name on instance and builds a manager.
func NewGenericRelatedManagerByName(db *conn.DB, instance Model, name string, opts ...RelatedManagerOption) (*GenericRelatedObjectManager, error) {
	if instance == nil || instance.ModelMeta() == nil {
		return nil, dberr.NewFieldError("instance and ModelMeta must not be nil", nil)
	}
	meta := instance.ModelMeta()
	gr := meta.GetGenericRelation(name)
	if gr == nil {
		return nil, dberr.NewFieldDoesNotExistError(meta.ObjectName, name, "", nil)
	}
	return NewGenericRelatedManager(db, instance, gr, opts...)
}

func (m *GenericRelatedObjectManager) String() string {
	objName := ""
	if m.instance != nil && m.instance.ModelMeta() != nil {
		objName = m.instance.ModelMeta().ObjectName
	}
	return fmt.Sprintf("GenericRelatedObjectManager(%s.%s)", objName, m.gr.Name)
}

// WithManagerFilter returns a copy of m applying fn instead of the target's default manager filter.
func (m *GenericRelatedObjectManager) WithManagerFilter(fn func(*QuerySet[Model]) *QuerySet[Model]) *GenericRelatedObjectManager {
	cp := *m
	cp.mgrCfg.managerFilter = fn
	return &cp
}

func (m *GenericRelatedObjectManager) ctRelName() string {
	return strings.TrimSuffix(m.gr.ContentTypeFieldName, "_id")
}

func (m *GenericRelatedObjectManager) ctAttname() string {
	return m.ctRelName() + "_id"
}

func (m *GenericRelatedObjectManager) removePrefetchedObjects() {
	if m.instance.State().PrefetchedObjectsCache != nil {
		delete(m.instance.State().PrefetchedObjectsCache, m.prefetchCacheName)
	}
}

func (m *GenericRelatedObjectManager) resolveCT(ctx context.Context) (*ContentType, error) {
	if m.db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	ctDB, err := resolveRoutedDB(m.db, nil, m.usingAlias, ContentTypeMeta, false, m.instance)
	if err != nil {
		return nil, err
	}
	return GetOrCreateContentTypeForModel(ctx, ctDB, m.ctSource)
}

// GetQuerySet returns a QuerySet[Model] scoped to related target objects,
// reusing PrefetchedObjectsCache if already prefetched (0 extra SQL queries).
func (m *GenericRelatedObjectManager) GetQuerySet() *QuerySet[Model] {
	qs := m.targetQS(false)
	if m.mgrCfg.managerFilter == nil && !m.mgrCfg.isBase {
		if cached, ok := m.instance.State().Prefetched(m.prefetchCacheName); ok {
			qs.resultCache = append([]Model(nil), cached...)
			qs.hasResultCache = true
			qs.fromPrefetch = true
			qs.prefetchDone = true
			return qs
		}
	}
	ct, err := m.resolveCT(context.Background())
	if err != nil {
		qs.err = err
		return qs
	}
	return qs.nextIsSticky().Filter(KV{
		m.ctRelName() + LookupSep + "pk": ct.ID,
		m.gr.ObjectIDFieldName:           m.instance.PK(),
	})
}

func (m *GenericRelatedObjectManager) All() *QuerySet[Model] { return m.GetQuerySet() }
func (m *GenericRelatedObjectManager) Fetch(ctx context.Context) ([]Model, error) {
	return m.GetQuerySet().Fetch(ctx)
}
func (m *GenericRelatedObjectManager) Get(ctx context.Context, args ...any) (Model, error) {
	return m.GetQuerySet().Get(ctx, args...)
}
func (m *GenericRelatedObjectManager) First(ctx context.Context) (Model, error) {
	return m.GetQuerySet().First(ctx)
}
func (m *GenericRelatedObjectManager) Filter(args ...any) *QuerySet[Model] {
	return m.GetQuerySet().Filter(args...)
}
func (m *GenericRelatedObjectManager) Exclude(args ...any) *QuerySet[Model] {
	return m.GetQuerySet().Exclude(args...)
}
func (m *GenericRelatedObjectManager) OrderBy(fields ...any) *QuerySet[Model] {
	return m.GetQuerySet().OrderBy(fields...)
}
func (m *GenericRelatedObjectManager) Count(ctx context.Context) (int64, error) {
	return m.GetQuerySet().Count(ctx)
}
func (m *GenericRelatedObjectManager) Exists(ctx context.Context) (bool, error) {
	return m.GetQuerySet().Exists(ctx)
}

func (m *GenericRelatedObjectManager) parseObjsAndOpts(args []any) ([]Model, relatedSetConfig, error) {
	cfg := relatedSetConfig{bulk: true}
	var objs []Model
	for _, a := range args {
		switch v := a.(type) {
		case RelatedSetOption:
			if v != nil {
				v(&cfg)
			}
		case Model:
			objs = append(objs, v)
		case nil:
			return nil, cfg, dberr.NewFieldError(fmt.Sprintf("'%s' instance expected, got <nil>", m.targetMeta.ObjectName), nil)
		default:
			return nil, cfg, dberr.NewFieldError(fmt.Sprintf("'%s' instance expected, got %T", m.targetMeta.ObjectName, a), nil)
		}
	}
	if !cfg.bulkSet {
		cfg.bulk = true
	}
	return objs, cfg, nil
}

// Add associates target objs with m.instance by setting their content_type and object_id.
func (m *GenericRelatedObjectManager) Add(ctx context.Context, args ...any) error {
	objs, cfg, err := m.parseObjsAndOpts(args)
	if err != nil {
		return err
	}
	m.removePrefetchedObjects()
	if len(objs) == 0 {
		return nil
	}
	ct, err := m.resolveCT(ctx)
	if err != nil {
		return err
	}
	expectedConcrete := m.targetMeta.GetConcreteModel()
	checkAndSet := func(obj Model) error {
		if obj == nil || isNilModel(obj) || !isModelOrSubclass(obj.ModelMeta(), expectedConcrete) {
			return dberr.NewFieldError(fmt.Sprintf("'%s' instance expected, got %T", m.targetMeta.ObjectName, obj), nil)
		}
		if err := CheckRelationAllowed(obj, m.instance); err != nil {
			return err
		}
		if err := obj.SetFieldValue(m.gr.ContentTypeFieldName, ct.ID); err != nil {
			return err
		}
		return obj.SetFieldValue(m.gr.ObjectIDFieldName, m.instance.PK())
	}

	writeDB, err := m.resolveTargetDB(true)
	if err != nil {
		return err
	}

	if cfg.bulk {
		writeAlias := dbAliasOrDefault(writeDB)
		pks := make([]any, 0, len(objs))
		for _, obj := range objs {
			if obj == nil || isNilModel(obj) || !isModelOrSubclass(obj.ModelMeta(), expectedConcrete) {
				return dberr.NewFieldError(fmt.Sprintf("'%s' instance expected, got %T", m.targetMeta.ObjectName, obj), nil)
			}
			if err := checkAndSet(obj); err != nil {
				return err
			}
			if obj.State().Adding || !isModelPKSetForRelation(obj, obj.ModelMeta()) || ResolveModelDBAlias(obj) != writeAlias {
				return dberr.NewFieldError(fmt.Sprintf("%v instance isn't saved. Use bulk=False or save the object first.", obj), nil)
			}
			pks = append(pks, obj.PK())
		}
		_, err := m.targetQS(true).Using(writeAlias).
			Filter(KV{"pk__in": pks}).
			Update(ctx, KV{
				m.ctAttname():          ct.ID,
				m.gr.ObjectIDFieldName: m.instance.PK(),
			})
		return err
	}

	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for _, obj := range objs {
			if err := checkAndSet(obj); err != nil {
				return err
			}
			if err := Save(txCtx, writeDB, obj); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m *GenericRelatedObjectManager) clearQuerySet(ctx context.Context, qs *QuerySet[Model], bulk bool) error {
	m.removePrefetchedObjects()
	qs.forWrite = true
	if bulk {
		_, _, err := qs.Delete(ctx)
		return err
	}
	objs, err := qs.Fetch(ctx)
	if err != nil {
		return err
	}
	writeDB, wErr := m.resolveTargetDB(true)
	if wErr != nil {
		return wErr
	}
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for _, obj := range objs {
			if _, _, err := Delete(txCtx, writeDB, obj); err != nil {
				return err
			}
		}
		return nil
	})
}

// Remove deletes the specified target objs from this GenericRelation (matching Django's GenericRelatedObjectManager.remove).
func (m *GenericRelatedObjectManager) Remove(ctx context.Context, args ...any) error {
	objs, cfg, err := m.parseObjsAndOpts(args)
	if err != nil {
		return err
	}
	if len(objs) == 0 {
		return nil
	}
	pks := make([]any, 0, len(objs))
	for _, obj := range objs {
		pks = append(pks, obj.PK())
	}
	m.removePrefetchedObjects()
	return m.clearQuerySet(ctx, m.Filter(KV{"pk__in": pks}), cfg.bulk)
}

// Clear deletes all target objs in this GenericRelation.
func (m *GenericRelatedObjectManager) Clear(ctx context.Context, opts ...RelatedSetOption) error {
	cfg := relatedSetConfig{bulk: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if !cfg.bulkSet {
		cfg.bulk = true
	}
	m.removePrefetchedObjects()
	return m.clearQuerySet(ctx, m.GetQuerySet(), cfg.bulk)
}

// Set replaces the related objects for m.instance with objs.
func (m *GenericRelatedObjectManager) Set(ctx context.Context, objs []Model, opts ...RelatedSetOption) error {
	cfg := relatedSetConfig{bulk: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if !cfg.bulkSet {
		cfg.bulk = true
	}
	copied := append([]Model(nil), objs...)
	m.removePrefetchedObjects()
	writeDB, wErr := m.resolveTargetDB(true)
	if wErr != nil {
		return wErr
	}
	spFalse := false
	return conn.Atomic(ctx, writeDB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if cfg.clear {
			if err := m.Clear(txCtx, WithBulk(cfg.bulk)); err != nil {
				return err
			}
			args := make([]any, 0, len(copied)+1)
			args = append(args, WithBulk(cfg.bulk))
			for _, o := range copied {
				args = append(args, o)
			}
			return m.Add(txCtx, args...)
		}

		oldObjs, err := m.GetQuerySet().Fetch(txCtx)
		if err != nil {
			return err
		}
		oldMap := make(map[string]Model, len(oldObjs))
		for _, old := range oldObjs {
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
			remArgs := make([]any, 0, len(oldMap))
			for _, old := range oldMap {
				remArgs = append(remArgs, old)
			}
			if err := m.Remove(txCtx, remArgs...); err != nil {
				return err
			}
		}
		if len(newObjs) > 0 {
			addArgs := make([]any, 0, len(newObjs)+1)
			addArgs = append(addArgs, WithBulk(cfg.bulk))
			for _, o := range newObjs {
				addArgs = append(addArgs, o)
			}
			return m.Add(txCtx, addArgs...)
		}
		return nil
	})
}

// Create creates a new target object associated with m.instance.
func (m *GenericRelatedObjectManager) Create(ctx context.Context, attrs KV) (Model, error) {
	m.removePrefetchedObjects()
	ct, err := m.resolveCT(ctx)
	if err != nil {
		return nil, err
	}
	merged := make(KV, len(attrs)+2)
	maps.Copy(merged, attrs)
	merged[m.ctAttname()] = ct.ID
	merged[m.gr.ObjectIDFieldName] = m.instance.PK()
	return m.targetQS(true).Create(ctx, merged)
}

// GetOrCreate looks up or creates a target object associated with m.instance.
func (m *GenericRelatedObjectManager) GetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	ct, err := m.resolveCT(ctx)
	if err != nil {
		return nil, false, err
	}
	merged := make(KV, len(params)+2)
	maps.Copy(merged, params)
	merged[m.ctAttname()] = ct.ID
	merged[m.gr.ObjectIDFieldName] = m.instance.PK()
	obj, created, err := m.targetQS(true).GetOrCreate(ctx, merged, opts...)
	if err == nil && created {
		m.removePrefetchedObjects()
	}
	return obj, created, err
}

// UpdateOrCreate looks up and updates or creates a target object associated with m.instance.
func (m *GenericRelatedObjectManager) UpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (Model, bool, error) {
	ct, err := m.resolveCT(ctx)
	if err != nil {
		return nil, false, err
	}
	merged := make(KV, len(params)+2)
	maps.Copy(merged, params)
	merged[m.ctAttname()] = ct.ID
	merged[m.gr.ObjectIDFieldName] = m.instance.PK()
	obj, created, err := m.targetQS(true).UpdateOrCreate(ctx, merged, opts...)
	if err == nil {
		m.removePrefetchedObjects()
	}
	return obj, created, err
}

// Ensure types import isn't unused if types.CASCADE etc. aren't referenced directly here.
var _ = types.AND
