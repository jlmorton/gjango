package orm

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

type deleteSignalEntry struct {
	id     uint64
	sender *ModelMeta
	fn     DeleteHook
}

var (
	deleteSignalsMu      sync.RWMutex
	nextDeleteSignalID   uint64
	preDeleteReceivers   []deleteSignalEntry
	postDeleteReceivers  []deleteSignalEntry
)

// ConnectPreDelete registers a global or per-sender pre-delete signal receiver
// and returns a function that disconnects it.
func ConnectPreDelete(sender *ModelMeta, fn DeleteHook) func() {
	if fn == nil {
		return func() {}
	}
	deleteSignalsMu.Lock()
	nextDeleteSignalID++
	id := nextDeleteSignalID
	preDeleteReceivers = append(preDeleteReceivers, deleteSignalEntry{id: id, sender: sender, fn: fn})
	deleteSignalsMu.Unlock()
	return func() {
		deleteSignalsMu.Lock()
		defer deleteSignalsMu.Unlock()
		for i, e := range preDeleteReceivers {
			if e.id == id {
				preDeleteReceivers = append(preDeleteReceivers[:i], preDeleteReceivers[i+1:]...)
				break
			}
		}
	}
}

// ConnectPostDelete registers a global or per-sender post-delete signal receiver
// and returns a function that disconnects it.
func ConnectPostDelete(sender *ModelMeta, fn DeleteHook) func() {
	if fn == nil {
		return func() {}
	}
	deleteSignalsMu.Lock()
	nextDeleteSignalID++
	id := nextDeleteSignalID
	postDeleteReceivers = append(postDeleteReceivers, deleteSignalEntry{id: id, sender: sender, fn: fn})
	deleteSignalsMu.Unlock()
	return func() {
		deleteSignalsMu.Lock()
		defer deleteSignalsMu.Unlock()
		for i, e := range postDeleteReceivers {
			if e.id == id {
				postDeleteReceivers = append(postDeleteReceivers[:i], postDeleteReceivers[i+1:]...)
				break
			}
		}
	}
}

func hasRegisteredDeleteSignals(meta *ModelMeta) bool {
	deleteSignalsMu.RLock()
	defer deleteSignalsMu.RUnlock()
	concrete := meta
	if meta != nil {
		concrete = meta.GetConcreteModel()
	}
	for _, e := range preDeleteReceivers {
		if e.sender == nil || e.sender == meta || (concrete != nil && e.sender.GetConcreteModel() == concrete) {
			return true
		}
	}
	for _, e := range postDeleteReceivers {
		if e.sender == nil || e.sender == meta || (concrete != nil && e.sender.GetConcreteModel() == concrete) {
			return true
		}
	}
	return hasRegisteredDeleteEventSignals(meta)
}

func matchingDeleteReceivers(list []deleteSignalEntry, meta *ModelMeta) []DeleteHook {
	deleteSignalsMu.RLock()
	defer deleteSignalsMu.RUnlock()
	if len(list) == 0 {
		return nil
	}
	concrete := meta
	if meta != nil {
		concrete = meta.GetConcreteModel()
	}
	var out []DeleteHook
	for _, e := range list {
		if e.sender == nil || e.sender == meta || (concrete != nil && e.sender.GetConcreteModel() == concrete) {
			out = append(out, e.fn)
		}
	}
	return out
}

// DeleteOption configures Collector / Delete behavior.
type DeleteOption func(*deleteConfig)

type deleteConfig struct {
	keepParents bool
	origin      any
	using       string
}

// WithKeepParents preserves multi-table inheritance parent records when deleting a child model.
func WithKeepParents() DeleteOption {
	return func(c *deleteConfig) { c.keepParents = true }
}

// WithDeleteOrigin records the originating object or QuerySet on Collector.
func WithDeleteOrigin(origin any) DeleteOption {
	return func(c *deleteConfig) { c.origin = origin }
}

// WithDeleteUsing specifies the database alias for deletion.
func WithDeleteUsing(alias string) DeleteOption {
	return func(c *deleteConfig) { c.using = alias }
}

// DeleteHook is an optional pre/post delete callback invoked by Collector.
type DeleteHook func(ctx context.Context, meta *ModelMeta, instance Model) error

type fieldUpdateEntry struct {
	field     *ForeignKey
	val       any
	queries   []*Query
	instances []Model
}

type collectOptions struct {
	source            *ModelMeta
	nullable          bool
	collectRelated    bool
	reverseDependency bool
	keepParents       bool
	failOnRestricted  bool
}

// Collector discovers all related objects affected by deleting a set of model
// instances or a QuerySet, enforces PROTECT/RESTRICT, schedules SET_NULL/SET_DEFAULT/SET
// field updates, orders table deletions topologically, and executes inside an atomic block.
type Collector struct {
	DB                *conn.DB
	Using             string
	Origin            any
	Data              map[*ModelMeta][]Model
	dataOrder         []*ModelMeta
	seenPKs           map[*ModelMeta]map[string]struct{}
	FieldUpdates      []*fieldUpdateEntry
	RestrictedObjects map[*ModelMeta]map[*ForeignKey]map[string]Model
	FastDeletes       []*Query
	Dependencies      map[*ModelMeta]map[*ModelMeta]struct{}
	softDeps          map[*ModelMeta]map[*ModelMeta]struct{}

	PreDeleteHook  DeleteHook
	PostDeleteHook DeleteHook
	keepParents    bool
}

// NewCollector constructs a Collector bound to db.
func NewCollector(db *conn.DB, opts ...DeleteOption) *Collector {
	var cfg deleteConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	using := dbAliasOrDefault(db)
	return &Collector{
		DB:                db,
		Using:             using,
		Origin:            cfg.origin,
		Data:              make(map[*ModelMeta][]Model),
		seenPKs:           make(map[*ModelMeta]map[string]struct{}),
		RestrictedObjects: make(map[*ModelMeta]map[*ForeignKey]map[string]Model),
		Dependencies:      make(map[*ModelMeta]map[*ModelMeta]struct{}),
		softDeps:          make(map[*ModelMeta]map[*ModelMeta]struct{}),
		keepParents:       cfg.keepParents,
	}
}

// Delete collects and deletes models (and all cascading dependents) in a single
// atomic transaction, returning (totalDeleted, perModelCounts, error) matching Django 5.2.
func Delete(ctx context.Context, db *conn.DB, models ...Model) (int64, map[string]int64, error) {
	return DeleteWithOptions(ctx, db, models)
}

// DeleteWithOptions deletes models with optional DeleteOptions (such as WithKeepParents()).
// If a single model is passed and its ModelMeta defines CustomDelete, CustomDelete is invoked.
func DeleteWithOptions(ctx context.Context, db *conn.DB, models []Model, opts ...DeleteOption) (int64, map[string]int64, error) {
	if len(models) == 1 && models[0] != nil {
		if meta := models[0].ModelMeta(); meta != nil && meta.CustomDelete != nil {
			return meta.CustomDelete(ctx, db, models[0], opts...)
		}
	}
	return DeleteBase(ctx, db, models, opts...)
}

// DeleteBase executes Django's collector-based deletion directly (bypassing CustomDelete).
func DeleteBase(ctx context.Context, db *conn.DB, models []Model, opts ...DeleteOption) (int64, map[string]int64, error) {
	if len(models) == 0 {
		return 0, map[string]int64{}, nil
	}
	var cfg deleteConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	var hintModel Model
	var meta *ModelMeta
	for _, m := range models {
		if m != nil {
			hintModel = m
			meta = m.ModelMeta()
			break
		}
	}
	var conns *conn.Connections
	if db != nil {
		conns = db.Connections()
	}
	resolvedDB, err := resolveRoutedDB(db, conns, cfg.using, meta, true, hintModel)
	if err != nil {
		return 0, nil, err
	}
	c := NewCollector(resolvedDB, opts...)
	if c.Origin == nil && len(models) == 1 {
		c.Origin = models[0]
	}
	if err := c.Collect(ctx, models...); err != nil {
		return 0, nil, err
	}
	return c.Delete(ctx)
}

// Collect gathers objs and all related dependents according to each ForeignKey's OnDelete rule.
func (c *Collector) Collect(ctx context.Context, objs ...Model) error {
	if c.DB == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if len(objs) == 0 {
		return nil
	}

	// Group by ModelMeta preserving input order.
	var metaOrder []*ModelMeta
	groups := make(map[*ModelMeta][]Model)
	for _, obj := range objs {
		if obj == nil {
			continue
		}
		meta := obj.ModelMeta()
		if meta == nil {
			return dberr.NewFieldError("cannot delete model with nil ModelMeta", nil)
		}
		if !isModelPKSet(obj, meta) {
			pkName := "pk"
			if !meta.IsCompositePK() && meta.PK != nil {
				pkName = meta.PK.Attname()
			}
			return dberr.NewFieldError(fmt.Sprintf("%s object can't be deleted because its %s attribute is set to None.", meta.ObjectName, pkName), nil)
		}
		if _, exists := groups[meta]; !exists {
			metaOrder = append(metaOrder, meta)
		}
		groups[meta] = append(groups[meta], obj)
	}

	for i, meta := range metaOrder {
		// Defer RESTRICT validation until the final group if multiple heterogeneous models were passed.
		isLast := i == len(metaOrder)-1
		if err := c.collect(ctx, groups[meta], collectOptions{
			collectRelated:   true,
			keepParents:      c.keepParents,
			failOnRestricted: isLast,
		}); err != nil {
			return err
		}
	}
	return nil
}

// CollectQuery gathers all rows matching q (using fast-delete when safe, or collecting dependents).
func (c *Collector) CollectQuery(ctx context.Context, q *Query) error {
	if c.DB == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if q == nil || q.Model == nil {
		return dberr.NewFieldError("cannot collect nil Query", nil)
	}
	delQ := q.Clone()
	delQ.SelectForUpdate = false
	delQ.ClearSelectRelated()
	delQ.ClearOrdering(true, true)

	if c.CanFastDelete(delQ, nil) {
		c.FastDeletes = append(c.FastDeletes, delQ)
		return nil
	}

	objs, _, err := materializeQueryModels(ctx, c.DB, delQ)
	if err != nil {
		return err
	}
	if len(objs) == 0 {
		return nil
	}
	return c.collect(ctx, objs, collectOptions{
		collectRelated:   true,
		keepParents:      c.keepParents,
		failOnRestricted: true,
	})
}

func (c *Collector) hasSignalListeners(meta *ModelMeta) bool {
	return c.PreDeleteHook != nil || c.PostDeleteHook != nil || hasRegisteredDeleteSignals(meta) || PreDelete.HasListeners(meta) || PostDelete.HasListeners(meta)
}

// CanFastDelete reports whether target (*ModelMeta, Model, *Query, or AnyQuerySet)
// can be deleted with a single direct DELETE without collecting dependents or sending signals.
func asDeleteRelationField(f Field) (*ForeignKey, *ForeignObject, bool) {
	if fk, ok := asFK(f); ok {
		return fk, nil, true
	}
	if fo, ok := f.(*ForeignObject); ok {
		return &fo.ForeignKey, fo, true
	}
	return nil, nil, false
}

func (c *Collector) CanFastDelete(target any, fromField Field) bool {
	fromFK, _, _ := asDeleteRelationField(fromField)
	if fromFK != nil && fromFK.OnDelete != types.CASCADE {
		return false
	}
	var meta *ModelMeta
	switch v := target.(type) {
	case *ModelMeta:
		meta = v
	case Model:
		if v == nil {
			return false
		}
		meta = v.ModelMeta()
	case *Query:
		if v == nil {
			return false
		}
		meta = v.Model
	case interface{ RawQuery() *Query }:
		if v.RawQuery() != nil {
			meta = v.RawQuery().Model
		}
	default:
		return false
	}
	if meta == nil {
		return false
	}
	if c.hasSignalListeners(meta) {
		return false
	}
	concrete := meta.GetConcreteModel()
	if len(concrete.GenericRelations) > 0 {
		return false
	}
	for _, link := range concrete.Parents {
		if link == nil || fromFK == nil || &link.ForeignKey != fromFK {
			return false
		}
	}
	for _, rel := range getCandidateRelationsToDelete(meta, false) {
		fk, _, ok := asDeleteRelationField(rel.Field())
		if !ok {
			continue
		}
		if fk.OnDelete != types.DO_NOTHING {
			return false
		}
	}
	return true
}

func getCandidateRelationsToDelete(meta *ModelMeta, keepParents bool) []ReverseRelation {
	if meta == nil {
		return nil
	}
	selfAndAncestors := map[*ModelMeta]bool{meta.GetConcreteModel(): true}
	for _, p := range meta.GetParentList() {
		if p != nil {
			selfAndAncestors[p.GetConcreteModel()] = true
		}
	}
	var out []ReverseRelation
	seen := make(map[ReverseRelation]struct{})
	addRels := func(m *ModelMeta, isParent bool) {
		if m == nil {
			return
		}
		target := m.GetConcreteModel()
		if target == nil {
			target = m
		}
		for _, rel := range target.RelatedObjects {
			if rel == nil || rel.IsManyToMany() {
				continue
			}
			if fk, ok := asFK(rel.Field()); ok && fk.ParentLink {
				relModel := rel.RelatedModel()
				if relModel != nil && selfAndAncestors[relModel.GetConcreteModel()] {
					continue
				}
			}
			if _, ok := seen[rel]; !ok {
				seen[rel] = struct{}{}
				out = append(out, rel)
			}
		}
	}
	addRels(meta, false)
	if !keepParents {
		for _, p := range meta.GetParentList() {
			addRels(p, true)
		}
	}
	return out
}

func referencedFieldsForDelete(meta *ModelMeta) []string {
	if meta == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var fields []string
	add := func(name string) {
		if name == "" {
			return
		}
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			fields = append(fields, name)
		}
	}
	for _, rel := range getCandidateRelationsToDelete(meta, false) {
		fk, fo, ok := asDeleteRelationField(rel.Field())
		if !ok {
			continue
		}
		rFields := fk.ForeignRelatedFields()
		if fo != nil {
			rFields = fo.ForeignRelatedFields()
		}
		for _, rf := range rFields {
			add(rf.Attname())
		}
	}
	if len(meta.GetConcreteModel().GenericRelations) > 0 {
		for _, pkf := range meta.PKFields() {
			add(pkf.Attname())
		}
	}
	return fields
}

func (c *Collector) add(objs []Model, source *ModelMeta, nullable bool, reverseDependency bool) []Model {
	if len(objs) == 0 {
		return nil
	}
	meta := objs[0].ModelMeta()
	if _, exists := c.Data[meta]; !exists {
		c.dataOrder = append(c.dataOrder, meta)
		c.seenPKs[meta] = make(map[string]struct{})
	}
	seen := c.seenPKs[meta]
	var newObjs []Model
	for _, obj := range objs {
		if obj == nil {
			continue
		}
		k := pkKey(meta, obj)
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			c.Data[meta] = append(c.Data[meta], obj)
			newObjs = append(newObjs, obj)
		}
	}
	if source != nil {
		if !nullable {
			c.addDependency(source, meta, reverseDependency)
		} else {
			c.addSoftDependency(source, meta, reverseDependency)
		}
	}
	return newObjs
}

func (c *Collector) addSoftDependency(model, dependency *ModelMeta, reverseDependency bool) {
	if reverseDependency {
		model, dependency = dependency, model
	}
	cm := model.GetConcreteModel()
	cd := dependency.GetConcreteModel()
	if cm == cd {
		return
	}
	if c.softDeps[cm] == nil {
		c.softDeps[cm] = make(map[*ModelMeta]struct{})
	}
	c.softDeps[cm][cd] = struct{}{}
}

func (c *Collector) addDependency(model, dependency *ModelMeta, reverseDependency bool) {
	if reverseDependency {
		model, dependency = dependency, model
	}
	cm := model.GetConcreteModel()
	cd := dependency.GetConcreteModel()
	if c.Dependencies[cm] == nil {
		c.Dependencies[cm] = make(map[*ModelMeta]struct{})
	}
	c.Dependencies[cm][cd] = struct{}{}
	if _, exists := c.Data[dependency]; !exists {
		c.dataOrder = append(c.dataOrder, dependency)
		c.seenPKs[dependency] = make(map[string]struct{})
		c.Data[dependency] = nil
	}
}

func (c *Collector) addFieldUpdate(field *ForeignKey, val any, q *Query, objs []Model) {
	for _, entry := range c.FieldUpdates {
		if entry.field == field && valuesEqualForUpdate(entry.val, val) {
			if q != nil {
				entry.queries = append(entry.queries, q)
			}
			if len(objs) > 0 {
				entry.instances = append(entry.instances, objs...)
			}
			return
		}
	}
	entry := &fieldUpdateEntry{
		field: field,
		val:   val,
	}
	if q != nil {
		entry.queries = []*Query{q}
	}
	if len(objs) > 0 {
		entry.instances = append([]Model(nil), objs...)
	}
	c.FieldUpdates = append(c.FieldUpdates, entry)
}

func valuesEqualForUpdate(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return fmt.Sprintf("%T:%#v", a, a) == fmt.Sprintf("%T:%#v", b, b)
}

func (c *Collector) addRestrictedObjects(field *ForeignKey, objs []Model) {
	if len(objs) == 0 {
		return
	}
	meta := objs[0].ModelMeta()
	if c.RestrictedObjects[meta] == nil {
		c.RestrictedObjects[meta] = make(map[*ForeignKey]map[string]Model)
	}
	if c.RestrictedObjects[meta][field] == nil {
		c.RestrictedObjects[meta][field] = make(map[string]Model)
	}
	for _, obj := range objs {
		c.RestrictedObjects[meta][field][pkKey(meta, obj)] = obj
	}
}

func (c *Collector) clearRestrictedObjectsFromSet(meta *ModelMeta, objs []Model) {
	fieldMap, ok := c.RestrictedObjects[meta]
	if !ok {
		return
	}
	for _, obj := range objs {
		k := pkKey(meta, obj)
		for _, set := range fieldMap {
			delete(set, k)
		}
	}
}

func (c *Collector) clearRestrictedObjectsFromQuery(ctx context.Context, q *Query) error {
	meta := q.Model
	fieldMap, ok := c.RestrictedObjects[meta]
	if !ok {
		return nil
	}
	pkSet := make(map[string]any)
	for _, set := range fieldMap {
		for k, obj := range set {
			pkSet[k] = obj.PK()
		}
	}
	if len(pkSet) == 0 {
		return nil
	}
	pkList := make([]any, 0, len(pkSet))
	for _, pk := range pkSet {
		pkList = append(pkList, pk)
	}
	checkQ := q.Clone()
	if err := checkQ.AddFilter("pk__in", pkList); err != nil {
		return err
	}
	matched, _, err := materializeQueryModels(ctx, c.DB, checkQ)
	if err != nil {
		return err
	}
	c.clearRestrictedObjectsFromSet(meta, matched)
	return nil
}

func (c *Collector) delBatchSize(fields []Field, objs []Model) int {
	maxParams := 0
	if c.DB != nil && c.DB.Features() != nil {
		maxParams = c.DB.Features().MaxQueryParams()
	}
	if maxParams <= 0 || len(fields) == 0 {
		if len(objs) == 0 {
			return 1
		}
		return len(objs)
	}
	perObj := 0
	for _, f := range fields {
		if fo, ok := f.(*ForeignObject); ok && len(fo.ToFields) > 0 {
			perObj += len(fo.ToFields)
		} else {
			perObj++
		}
	}
	if perObj < 1 {
		perObj = 1
	}
	bs := maxParams / perObj
	if bs < 1 {
		bs = 1
	}
	return bs
}

func (c *Collector) collect(ctx context.Context, objs []Model, opts collectOptions) error {
	newObjs := c.add(objs, opts.source, opts.nullable, opts.reverseDependency)
	if len(newObjs) == 0 {
		return nil
	}

	meta := newObjs[0].ModelMeta()
	concreteMeta := meta.GetConcreteModel()

	if !opts.keepParents {
		for _, parent := range concreteMeta.orderedParents() {
			ptr := concreteMeta.Parents[parent]
			if ptr == nil {
				continue
			}
			parentPKs := make([]any, 0, len(newObjs))
			for _, obj := range newObjs {
				val, err := obj.GetFieldValue(ptr.Attname())
				if err != nil || val == nil {
					continue
				}
				parentPKs = append(parentPKs, val)
			}
			if len(parentPKs) == 0 {
				continue
			}
			var parentObjs []Model
			if len(parent.Parents) == 0 && !c.hasSignalListeners(parent) && parent.New != nil {
				parentObjs = make([]Model, 0, len(parentPKs))
				for _, pkVal := range parentPKs {
					pObj := parent.New()
					if err := pObj.SetPK(pkVal); err == nil {
						pObj.State().Adding = false
						parentObjs = append(parentObjs, pObj)
					}
				}
			} else {
				pq := NewQuery(parent)
				if err := pq.AddFilter("pk__in", parentPKs); err != nil {
					return err
				}
				var err error
				parentObjs, _, err = materializeQueryModels(ctx, c.DB, pq)
				if err != nil {
					return err
				}
			}
			if len(parentObjs) > 0 {
				if err := c.collect(ctx, parentObjs, collectOptions{
					source:            meta,
					collectRelated:    false,
					reverseDependency: true,
					failOnRestricted:  false,
				}); err != nil {
					return err
				}
			}
		}
	}

	if !opts.collectRelated {
		return nil
	}

	modelFastDeletes := make(map[*ModelMeta][]Field)
	var modelFastDeleteOrder []*ModelMeta
	protectedByKey := make(map[string][]Model)
	protectedDescsByKey := make(map[string][]string)
	var protectedKeys []string

	for _, rel := range getCandidateRelationsToDelete(meta, opts.keepParents) {
		if opts.keepParents && isParentModel(meta, rel.Model()) {
			continue
		}
		relField := rel.Field()
		fk, fo, ok := asDeleteRelationField(relField)
		if !ok {
			continue
		}
		if fk.OnDelete == types.DO_NOTHING {
			continue
		}
		relMeta := rel.RelatedModel()
		if c.CanFastDelete(relMeta, relField) {
			if _, exists := modelFastDeletes[relMeta]; !exists {
				modelFastDeleteOrder = append(modelFastDeleteOrder, relMeta)
			}
			modelFastDeletes[relMeta] = append(modelFastDeletes[relMeta], relField)
			continue
		}

		batchSize := c.delBatchSize([]Field{relField}, newObjs)
		for offset := 0; offset < len(newObjs); offset += batchSize {
			end := offset + batchSize
			if end > len(newObjs) {
				end = len(newObjs)
			}
			batch := newObjs[offset:end]
			subQ, err := relatedObjectsQuery(relMeta, []Field{relField}, batch, rel.Model(), concreteMeta)
			if err != nil {
				return err
			}

			// Lazy path for SET_NULL and static SET(val) when no signal listeners are present.
			isCallableSet := fk.IsCallableOnDeleteSet()
			isLazy := fo == nil && (fk.OnDelete == types.SET_NULL || (fk.OnDelete == types.SET && !isCallableSet)) && !c.hasSignalListeners(relMeta)
			if isLazy {
				switch fk.OnDelete {
				case types.SET_NULL:
					c.addFieldUpdate(fk, nil, subQ, nil)
				case types.SET:
					staticVal, _ := fk.EvalOnDeleteSet()
					c.addFieldUpdate(fk, staticVal, subQ, nil)
				}
				continue
			}

			if !subQ.SelectRelatedAll && len(subQ.SelectRelated) == 0 && !c.hasSignalListeners(relMeta) {
				if refFields := referencedFieldsForDelete(relMeta); len(refFields) > 0 {
					subQ.AddDeferredLoading(refFields, false)
				}
			}

			subObjs, _, err := materializeQueryModels(ctx, c.DB, subQ)
			if err != nil {
				return err
			}
			if len(subObjs) == 0 {
				continue
			}

			switch fk.OnDelete {
			case types.CASCADE:
				if err := c.collect(ctx, subObjs, collectOptions{
					source:           rel.Model(),
					nullable:         fk.IsNull(),
					collectRelated:   true,
					failOnRestricted: false,
				}); err != nil {
					var pe *dberr.ProtectedError
					if errors.As(err, &pe) {
						key := fmt.Sprintf("'%s.%s'", relMeta.ObjectName, fk.Name())
						if _, exists := protectedDescsByKey[key]; !exists {
							if _, existsM := protectedByKey[key]; !existsM {
								protectedKeys = append(protectedKeys, key)
							}
						}
						protectedDescsByKey[key] = append(protectedDescsByKey[key], pe.Descriptions...)
						continue
					}
					return err
				}
				if fk.IsNull() && (c.DB == nil || c.DB.Features() == nil || !c.DB.Features().CanDeferConstraintChecks()) {
					c.addFieldUpdate(fk, nil, nil, subObjs)
				}
			case types.PROTECT:
				key := fmt.Sprintf("'%s.%s'", relMeta.ObjectName, fk.Name())
				if _, exists := protectedByKey[key]; !exists {
					protectedKeys = append(protectedKeys, key)
				}
				protectedByKey[key] = append(protectedByKey[key], subObjs...)
			case types.RESTRICT:
				c.addRestrictedObjects(fk, subObjs)
				c.addDependency(rel.Model(), relMeta, false)
			case types.SET_NULL:
				c.addFieldUpdate(fk, nil, nil, subObjs)
			case types.SET_DEFAULT:
				c.addFieldUpdate(fk, fk.GetDefault(), nil, subObjs)
			case types.SET:
				val, _ := fk.EvalOnDeleteSet()
				c.addFieldUpdate(fk, val, nil, subObjs)
			case types.DO_NOTHING:
			}
		}
	}

	if len(protectedKeys) > 0 {
		var descriptions []string
		seenDesc := make(map[string]struct{})
		for _, k := range protectedKeys {
			for _, obj := range protectedByKey[k] {
				desc := fmt.Sprintf("%s(%v)", obj.ModelMeta().ObjectName, obj.PK())
				if _, ok := seenDesc[desc]; !ok {
					seenDesc[desc] = struct{}{}
					descriptions = append(descriptions, desc)
				}
			}
			for _, desc := range protectedDescsByKey[k] {
				if _, ok := seenDesc[desc]; !ok {
					seenDesc[desc] = struct{}{}
					descriptions = append(descriptions, desc)
				}
			}
		}
		return dberr.NewProtectedError(
			fmt.Sprintf("Cannot delete some instances of model %q because they are referenced through protected foreign keys: %s.", meta.ObjectName, strings.Join(protectedKeys, ", ")),
			len(descriptions),
			descriptions...,
		)
	}

	for _, relMeta := range modelFastDeleteOrder {
		rfields := modelFastDeletes[relMeta]
		batchSize := c.delBatchSize(rfields, newObjs)
		for offset := 0; offset < len(newObjs); offset += batchSize {
			end := offset + batchSize
			if end > len(newObjs) {
				end = len(newObjs)
			}
			batch := newObjs[offset:end]
			subQ, err := relatedObjectsQuery(relMeta, rfields, batch, meta, concreteMeta)
			if err != nil {
				return err
			}
			c.FastDeletes = append(c.FastDeletes, subQ)
		}
	}

	for _, gr := range concreteMeta.GenericRelations {
		if gr == nil {
			continue
		}
		subQ, err := gr.BulkRelatedObjectsQuery(ctx, c.DB, meta, newObjs)
		if err != nil {
			return err
		}
		subObjs, _, err := materializeQueryModels(ctx, c.DB, subQ)
		if err != nil {
			return err
		}
		if len(subObjs) > 0 {
			if err := c.collect(ctx, subObjs, collectOptions{
				source:           meta,
				nullable:         true,
				collectRelated:   true,
				failOnRestricted: false,
			}); err != nil {
				return err
			}
		}
	}

	if opts.failOnRestricted {
		for m, instances := range c.Data {
			c.clearRestrictedObjectsFromSet(m, instances)
		}
		for _, fq := range c.FastDeletes {
			if err := c.clearRestrictedObjectsFromQuery(ctx, fq); err != nil {
				return err
			}
		}
		var restrictedKeys []string
		var descriptions []string
		totalCount := 0
		for relMeta, fieldMap := range c.RestrictedObjects {
			for fk, objMap := range fieldMap {
				if len(objMap) == 0 {
					continue
				}
				key := fmt.Sprintf("'%s.%s'", relMeta.ObjectName, fk.Name())
				restrictedKeys = append(restrictedKeys, key)
				for _, obj := range objMap {
					totalCount++
					descriptions = append(descriptions, fmt.Sprintf("%s(%v)", obj.ModelMeta().ObjectName, obj.PK()))
				}
			}
		}
		if len(restrictedKeys) > 0 {
			sort.Strings(restrictedKeys)
			return dberr.NewRestrictedError(
				fmt.Sprintf("Cannot delete some instances of model %q because they are referenced through restricted foreign keys: %s.", meta.ObjectName, strings.Join(restrictedKeys, ", ")),
				totalCount,
				descriptions...,
			)
		}
	}

	return nil
}

func isParentModel(child, candidate *ModelMeta) bool {
	for _, p := range child.GetParentList() {
		if p == candidate {
			return true
		}
	}
	return false
}

func relatedObjectsQuery(relMeta *ModelMeta, relFields []Field, objs []Model, targetModel *ModelMeta, childConcrete *ModelMeta) (*Query, error) {
	q := NewQuery(relMeta)
	q.DefaultOrdering = false
	var orItems []QItem
	for _, rf := range relFields {
		if fo, isFO := rf.(*ForeignObject); isFO {
			targetFields := fo.ForeignRelatedFields()
			vals := make([]any, 0, len(objs))
			for _, obj := range objs {
				tup := make([]any, len(targetFields))
				for i, tf := range targetFields {
					v, _ := obj.GetFieldValue(tf.Attname())
					tup[i] = v
				}
				vals = append(vals, tup)
			}
			orItems = append(orItems, Predicate{Path: fo.Name() + LookupSep + "in", Value: vals})
			continue
		}
		fk, ok := asFK(rf)
		if !ok {
			continue
		}
		vals := make([]any, 0, len(objs))
		targetField := fk.resolveTargetField()
		var linkAttname string
		if targetModel != nil && childConcrete != nil && targetModel != childConcrete {
			if link := childConcrete.GetAncestorLink(targetModel); link != nil {
				linkAttname = link.Attname()
			}
		}
		for _, obj := range objs {
			var v any
			var err error
			if targetField != nil {
				v, err = obj.GetFieldValue(targetField.Attname())
			}
			if (err != nil || v == nil) && linkAttname != "" {
				v, err = obj.GetFieldValue(linkAttname)
			}
			if err != nil || v == nil {
				v = obj.PK()
			}
			vals = append(vals, v)
		}
		orItems = append(orItems, Predicate{Path: fk.Name() + LookupSep + "in", Value: vals})
	}
	if len(orItems) == 1 {
		if err := q.AddQ(Q(orItems[0])); err != nil {
			return nil, err
		}
	} else if len(orItems) > 1 {
		if err := q.AddQ(Or(orItems...)); err != nil {
			return nil, err
		}
	}
	return q, nil
}

// Sort topologically orders collected models so dependent tables are deleted before referenced tables.
func (c *Collector) Sort() {
	var sorted []*ModelMeta
	concreteDone := make(map[*ModelMeta]bool)
	models := append([]*ModelMeta(nil), c.dataOrder...)

	for len(sorted) < len(models) {
		found := false
		for _, checkSoft := range []bool{true, false} {
			for _, m := range models {
				already := false
				for _, sm := range sorted {
					if sm == m {
						already = true
						break
					}
				}
				if already {
					continue
				}
				deps := c.Dependencies[m.GetConcreteModel()]
				blocked := false
				for dep := range deps {
					if dep == m.GetConcreteModel() {
						continue
					}
					if !concreteDone[dep] {
						blocked = true
						break
					}
				}
				if !blocked && checkSoft {
					for sdep := range c.softDeps[m.GetConcreteModel()] {
						if sdep == m.GetConcreteModel() {
							continue
						}
						if !concreteDone[sdep] {
							blocked = true
							break
						}
					}
				}
				if !blocked {
					sorted = append(sorted, m)
					concreteDone[m.GetConcreteModel()] = true
					found = true
				}
			}
			if found {
				break
			}
		}
		if !found {
			return
		}
	}
	c.dataOrder = sorted
}

// Delete executes the planned fast deletes, field updates, and instance deletions
// inside an atomic transaction, clearing PKs on deleted instances and returning
// (totalDeleted, perModelCounts, error).
func (c *Collector) Delete(ctx context.Context) (int64, map[string]int64, error) {
	if c.DB == nil {
		return 0, nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if len(c.dataOrder) == 0 && len(c.FastDeletes) == 0 {
		return 0, map[string]int64{}, nil
	}

	for _, meta := range c.dataOrder {
		instances := c.Data[meta]
		sort.SliceStable(instances, func(i, j int) bool {
			return comparePKs(instances[i].PK(), instances[j].PK()) < 0
		})
	}

	c.Sort()
	deletedCounter := make(map[string]int64)

	// Single-instance fast-delete optimization
	if len(c.dataOrder) == 1 && len(c.FastDeletes) == 0 && len(c.FieldUpdates) == 0 {
		meta := c.dataOrder[0]
		instances := c.Data[meta]
		if len(instances) == 1 && c.CanFastDelete(instances[0], nil) {
			inst := instances[0]
			dq := NewDeleteQuery(meta.GetConcreteModel())
			var count int64
			err := conn.MarkForRollbackOnError(ctx, c.DB, func() error {
				var delErr error
				count, delErr = dq.DeleteBatch(ctx, c.DB, c.DB.Backend(), []any{inst.PK()})
				return delErr
			})
			if err != nil {
				return 0, nil, err
			}
			_ = inst.SetPK(nil)
			inst.State().Adding = true
			if count > 0 {
				deletedCounter[meta.Label()] = count
			}
			return count, deletedCounter, nil
		}
	}

	spFalse := false
	err := conn.Atomic(ctx, c.DB, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		// 1. PreDelete hooks & signals
		for _, meta := range c.dataOrder {
			if meta.AutoCreated {
				continue
			}
			receivers := matchingDeleteReceivers(preDeleteReceivers, meta)
			eventReceivers := matchingDeleteEventReceivers(preDeleteEventReceivers, meta)
			hasSig := PreDelete.HasListeners(meta)
			if c.PreDeleteHook == nil && len(receivers) == 0 && len(eventReceivers) == 0 && !hasSig {
				continue
			}
			using := c.Using
			if using == "" {
				using = dbAliasOrDefault(c.DB)
			}
			for _, obj := range c.Data[meta] {
				if c.PreDeleteHook != nil {
					if err := c.PreDeleteHook(txCtx, meta, obj); err != nil {
						return err
					}
				}
				for _, fn := range receivers {
					if err := fn(txCtx, meta, obj); err != nil {
						return err
					}
				}
				if len(eventReceivers) > 0 {
					ev := DeleteSignalEvent{Ctx: txCtx, DB: c.DB, Sender: meta, Instance: obj, Using: using}
					for _, fn := range eventReceivers {
						if err := fn(ev); err != nil {
							return err
						}
					}
				}
				if hasSig {
					if _, err := PreDelete.Send(meta, PreDeleteEvent{
						Ctx:      txCtx,
						DB:       c.DB,
						Sender:   meta,
						Instance: obj,
						Origin:   c.Origin,
						Using:    using,
					}); err != nil {
						return err
					}
				}
			}
		}

		// 2. Fast deletes
		for _, fq := range c.FastDeletes {
			dq := NewDeleteQuery(fq.Model)
			dq.Query = fq.Clone()
			count, err := NewSQLDeleteCompiler(dq, c.DB.Backend()).ExecuteSQL(txCtx, c.DB)
			if err != nil {
				return err
			}
			if count > 0 {
				deletedCounter[fq.Model.Label()] += count
			}
		}

		// 3. Field updates (SET_NULL, SET_DEFAULT, SET)
		for _, entry := range c.FieldUpdates {
			if len(entry.queries) > 0 {
				relMeta := entry.queries[0].Model
				uq := NewUpdateQuery(relMeta)
				if len(entry.queries) == 1 {
					uq.Query = entry.queries[0].Clone()
				} else {
					combinedWhere := NewWhereNodeWith(nil, types.OR, false)
					for _, qItem := range entry.queries {
						if qItem.Where != nil && len(qItem.Where.Children) > 0 {
							combinedWhere.Add(qItem.Where.Clone().(*WhereNode), types.OR)
						}
					}
					uq.Where = combinedWhere
				}
				if err := uq.AddUpdateFields([]UpdateValue{{Field: entry.field, Val: entry.val}}); err != nil {
					return err
				}
				if _, err := NewSQLUpdateCompiler(uq, c.DB.Backend()).ExecuteSQL(txCtx, c.DB); err != nil {
					return err
				}
			}
			if len(entry.instances) > 0 {
				relMeta := entry.instances[0].ModelMeta()
				pkSet := make(map[string]any, len(entry.instances))
				var pks []any
				for _, inst := range entry.instances {
					k := pkKey(relMeta, inst)
					if _, seen := pkSet[k]; !seen {
						pkSet[k] = inst.PK()
						pks = append(pks, inst.PK())
					}
				}
				const chunkSize = 500
				for offset := 0; offset < len(pks); offset += chunkSize {
					end := offset + chunkSize
					if end > len(pks) {
						end = len(pks)
					}
					uq := NewUpdateQuery(relMeta)
					if err := uq.AddFilter("pk__in", pks[offset:end]); err != nil {
						return err
					}
					if err := uq.AddUpdateFields([]UpdateValue{{Field: entry.field, Val: entry.val}}); err != nil {
						return err
					}
					if _, err := NewSQLUpdateCompiler(uq, c.DB.Backend()).ExecuteSQL(txCtx, c.DB); err != nil {
						return err
					}
				}
			}
		}

		// 4. Reverse instance order and delete each model's instances
		for _, meta := range c.dataOrder {
			instances := c.Data[meta]
			if len(instances) == 0 {
				continue
			}
			for i, j := 0, len(instances)-1; i < j; i, j = i+1, j-1 {
				instances[i], instances[j] = instances[j], instances[i]
			}
			pkList := make([]any, len(instances))
			for i, obj := range instances {
				pkList[i] = obj.PK()
			}
			dq := NewDeleteQuery(meta.GetConcreteModel())
			count, err := dq.DeleteBatch(txCtx, c.DB, c.DB.Backend(), pkList)
			if err != nil {
				return err
			}
			if count > 0 {
				deletedCounter[meta.Label()] += count
			}
			if !meta.AutoCreated {
				receivers := matchingDeleteReceivers(postDeleteReceivers, meta)
				eventReceivers := matchingDeleteEventReceivers(postDeleteEventReceivers, meta)
				hasSig := PostDelete.HasListeners(meta)
				if c.PostDeleteHook != nil || len(receivers) > 0 || len(eventReceivers) > 0 || hasSig {
					using := c.Using
					if using == "" {
						using = dbAliasOrDefault(c.DB)
					}
					for _, obj := range instances {
						if c.PostDeleteHook != nil {
							if err := c.PostDeleteHook(txCtx, meta, obj); err != nil {
								return err
							}
						}
						for _, fn := range receivers {
							if err := fn(txCtx, meta, obj); err != nil {
								return err
							}
						}
						if len(eventReceivers) > 0 {
							ev := DeleteSignalEvent{Ctx: txCtx, DB: c.DB, Sender: meta, Instance: obj, Using: using}
							for _, fn := range eventReceivers {
								if err := fn(ev); err != nil {
									return err
								}
							}
						}
						if hasSig {
							if _, err := PostDelete.Send(meta, PostDeleteEvent{
								Ctx:      txCtx,
								DB:       c.DB,
								Sender:   meta,
								Instance: obj,
								Origin:   c.Origin,
								Using:    using,
							}); err != nil {
								return err
							}
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}

	for _, meta := range c.dataOrder {
		for _, inst := range c.Data[meta] {
			_ = inst.SetPK(nil)
			inst.State().Adding = true
		}
	}

	var total int64
	for _, cnt := range deletedCounter {
		total += cnt
	}
	return total, deletedCounter, nil
}

func pkKey(meta *ModelMeta, obj Model) string {
	pk := obj.PK()
	if slice, ok := pk.([]any); ok {
		parts := make([]string, len(slice))
		for i, v := range slice {
			parts[i] = fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))
		}
		return strings.Join(parts, "|")
	}
	norm := normalizePKForCompare(pk)
	return fmt.Sprintf("%T:%#v", norm, norm)
}

func comparePKs(a, b any) int {
	na := normalizePKForCompare(a)
	nb := normalizePKForCompare(b)
	if sa, okA := na.([]any); okA {
		if sb, okB := nb.([]any); okB {
			minLen := len(sa)
			if len(sb) < minLen {
				minLen = len(sb)
			}
			for i := 0; i < minLen; i++ {
				if cmp := comparePKs(sa[i], sb[i]); cmp != 0 {
					return cmp
				}
			}
			if len(sa) < len(sb) {
				return -1
			}
			if len(sa) > len(sb) {
				return 1
			}
			return 0
		}
	}
	switch va := na.(type) {
	case int64:
		if vb, ok := nb.(int64); ok {
			if va < vb {
				return -1
			}
			if va > vb {
				return 1
			}
			return 0
		}
	case float64:
		if vb, ok := nb.(float64); ok {
			if va < vb {
				return -1
			}
			if va > vb {
				return 1
			}
			return 0
		}
	case string:
		if vb, ok := nb.(string); ok {
			return strings.Compare(va, vb)
		}
	}
	sa := fmt.Sprint(na)
	sb := fmt.Sprint(nb)
	return strings.Compare(sa, sb)
}

// materializeQueryModels compiles and executes a model-selecting Query, populating
// model fields, deferred field markers, select_related FieldsCache, ExtraSelect values,
// and Query Annotations.
func materializeQueryModels(ctx context.Context, db *conn.DB, q *Query) ([]Model, []map[string]any, error) {
	if db == nil {
		return nil, nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if q == nil || q.Model == nil {
		return nil, nil, dberr.NewFieldError("cannot materialize nil Query", nil)
	}
	b := db.Backend()
	compiler := NewSQLCompiler(q, b)
	sqlStr, args, err := compiler.AsSQL(true, true)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	rows, err := db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	colCount := len(compiler.Select)
	if colCount == 0 {
		return nil, nil, nil
	}

	extraIndices := make(map[string]int, len(q.ExtraSelectOrder))
	if len(q.ExtraSelectOrder) > 0 {
		// ExtraSelect items appear immediately after root + select_related columns and before Annotations.
		annCount := len(compiler.Annotations)
		extraStart := colCount - annCount - len(q.ExtraSelectOrder)
		for i, k := range q.ExtraSelectOrder {
			extraIndices[k] = extraStart + i
		}
	}

	var bufferedRows [][]any
	for rows.Next() {
		rawVals := make([]any, colCount)
		ptrs := make([]any, colCount)
		for i := range rawVals {
			ptrs[i] = &rawVals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, db.TranslateError(err)
		}
		bufferedRows = append(bufferedRows, rawVals)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, db.TranslateError(err)
	}
	_ = rows.Close()

	var results []Model
	var extraResults []map[string]any
	dbAlias := db.Alias()

	for _, rawVals := range bufferedRows {
		inst, err := instantiateFromKlassInfo(compiler.KlassInfo, compiler.Select, rawVals, b, dbAlias, true)
		if err != nil {
			return nil, nil, err
		}
		if inst == nil {
			continue
		}
		state := inst.State()
		for alias, idx := range compiler.Annotations {
			if idx >= 0 && idx < len(rawVals) {
				v := rawVals[idx]
				if v != nil && compiler.Select[idx].Expr != nil {
					if outF, err := compiler.Select[idx].Expr.GetOutputField(); err == nil && outF != nil {
						if conv, err := outF.FromDBValue(v, compiler.Select[idx].Expr, b); err == nil {
							v = conv
						}
					}
				}
				state.SetAnnotation(alias, v)
			}
		}
		results = append(results, inst)
		if len(extraIndices) > 0 {
			em := make(map[string]any, len(extraIndices))
			for k, idx := range extraIndices {
				if idx >= 0 && idx < len(rawVals) {
					em[k] = rawVals[idx]
				}
			}
			extraResults = append(extraResults, em)
		}
	}
	return results, extraResults, nil
}

func instantiateFromKlassInfo(ki *KlassInfo, sel []SelectItem, row []any, b backend.Backend, dbAlias string, isRoot bool) (Model, error) {
	if ki == nil || ki.Model == nil {
		return nil, nil
	}
	meta := ki.Model
	if !isRoot {
		// Check if any PK column is NULL (for nullable LEFT OUTER JOIN select_related)
		pkAtts := make(map[string]struct{}, len(meta.PKFields()))
		for _, pf := range meta.PKFields() {
			pkAtts[pf.Attname()] = struct{}{}
		}
		for _, idx := range ki.SelectFields {
			if idx < len(sel) && sel[idx].Target != nil {
				if _, isPK := pkAtts[sel[idx].Target.Attname()]; isPK && row[idx] == nil {
					return nil, nil
				}
			}
		}
	}

	inst := newModelForMeta(meta)
	loadedAtts := make(map[string]struct{}, len(ki.SelectFields))
	for _, idx := range ki.SelectFields {
		if idx < 0 || idx >= len(row) || idx >= len(sel) {
			continue
		}
		f := sel[idx].Target
		if f == nil {
			continue
		}
		loadedAtts[f.Attname()] = struct{}{}
		conv, err := f.FromDBValue(row[idx], sel[idx].Expr, b)
		if err != nil {
			return nil, err
		}
		if err := inst.SetFieldValue(f.Attname(), conv); err != nil {
			return nil, err
		}
		inst.State().SetFromDBValue(f.Attname(), conv)
	}

	state := inst.State()
	state.Adding = false
	state.DB = dbAlias
	for _, f := range meta.ConcreteFields {
		if _, loaded := loadedAtts[f.Attname()]; !loaded {
			state.MarkDeferred(f.Attname())
		}
	}

	syncParentLinkPKValues(inst, meta, loadedAtts)
	populateParentCaches(inst, meta, loadedAtts, dbAlias)

	for _, childKI := range ki.RelatedKlasses {
		childObj, err := instantiateFromKlassInfo(childKI, sel, row, b, dbAlias, false)
		if err != nil {
			return nil, err
		}
		if childKI.Reverse {
			acc := childKI.RemoteName
			if acc == "" && childKI.ReverseRel != nil {
				acc = childKI.ReverseRel.AccessorName()
			}
			if acc != "" {
				if childObj == nil {
					state.SetCachedField(acc, nil)
				} else {
					state.SetCachedField(acc, childObj)
				}
			}
			if childObj != nil {
				if fk, ok := asFK(childKI.Field); ok {
					childObj.State().SetCachedField(fk.Name(), inst)
					if fkVal, gErr := childObj.GetFieldValue(fk.Attname()); gErr == nil {
						childObj.State().SetCachedFKVal(fk.Name(), fkVal)
					}
					if fk.ParentLink {
						propagateParentLinkFields(inst, meta, state, childObj, childKI)
					}
				}
			}
		} else if childKI.RemoteName != "" {
			if childObj == nil {
				state.SetCachedField(childKI.RemoteName, nil)
			} else {
				state.SetCachedField(childKI.RemoteName, childObj)
				if childKI.JoinLen <= 2 {
					if o2o, ok := childKI.Field.(*OneToOneField); ok && o2o.RemoteRel != nil && !o2o.RemoteRel.IsHidden() {
						childObj.State().SetCachedField(o2o.RemoteRel.AccessorName(), inst)
					}
				}
			}
		} else if childKI.Field != nil {
			if childObj == nil {
				state.SetCachedField(childKI.Field.Name(), nil)
			} else {
				state.SetCachedField(childKI.Field.Name(), childObj)
				if o2o, ok := childKI.Field.(*OneToOneField); ok && o2o.RemoteRel != nil && !o2o.RemoteRel.IsHidden() {
					childObj.State().SetCachedField(o2o.RemoteRel.AccessorName(), inst)
				}
			}
		}
	}
	return inst, nil
}

func propagateParentLinkFields(parent Model, parentMeta *ModelMeta, parentState *ModelState, child Model, childKI *KlassInfo) {
	if parent == nil || child == nil || parentMeta == nil || childKI == nil {
		return
	}
	childState := child.State()
	for _, pf := range parentMeta.ConcreteFields {
		if parentState.IsDeferred(pf.Attname()) || !childState.IsDeferred(pf.Attname()) {
			continue
		}
		if pv, pErr := parent.GetFieldValue(pf.Attname()); pErr == nil {
			if sErr := child.SetFieldValue(pf.Attname(), pv); sErr == nil {
				childState.ClearDeferred(pf.Attname(), pf.Name())
			}
		}
	}
	for _, pf := range parentMeta.ConcreteFields {
		if !pf.IsRelation() {
			continue
		}
		if _, already := childState.GetCachedField(pf.Name()); already {
			continue
		}
		if cv, ok := parentState.GetCachedField(pf.Name()); ok {
			childState.SetCachedField(pf.Name(), cv)
		}
	}
	for _, grandKI := range childKI.RelatedKlasses {
		if !grandKI.Reverse {
			continue
		}
		grandFK, ok := asFK(grandKI.Field)
		if !ok || !grandFK.ParentLink {
			continue
		}
		acc := grandKI.RemoteName
		if acc == "" && grandKI.ReverseRel != nil {
			acc = grandKI.ReverseRel.AccessorName()
		}
		if acc == "" {
			continue
		}
		if cached, ok := childState.GetCachedField(acc); ok {
			if grandObj, ok := cached.(Model); ok && grandObj != nil {
				propagateParentLinkFields(child, childKI.Model, childState, grandObj, grandKI)
			}
		}
	}
}

func newModelForMeta(meta *ModelMeta) Model {
	if meta != nil && meta.New != nil {
		return meta.New()
	}
	return NewDynamicModel(meta)
}

func syncParentLinkPKValues(inst Model, meta *ModelMeta, loadedAtts map[string]struct{}) {
	if inst == nil || meta == nil || len(meta.Parents) == 0 {
		return
	}
	for _, parent := range meta.ParentOrder {
		link := meta.Parents[parent]
		if parent == nil || link == nil {
			continue
		}
		if _, linkLoaded := loadedAtts[link.Attname()]; !linkLoaded {
			continue
		}
		tf := link.resolveTargetField()
		if tf == nil {
			tf = parent.PK
		}
		if tf == nil {
			continue
		}
		if _, tfLoaded := loadedAtts[tf.Attname()]; !tfLoaded {
			if linkVal, err := inst.GetFieldValue(link.Attname()); err == nil {
				if _, isNil, _ := unwrapValue(linkVal); !isNil {
					_ = inst.SetFieldValue(tf.Attname(), linkVal)
					loadedAtts[tf.Attname()] = struct{}{}
				}
			}
		}
		syncParentLinkPKValues(inst, parent, loadedAtts)
	}
}

func populateParentCaches(inst Model, meta *ModelMeta, loadedAtts map[string]struct{}, dbAlias string) {
	if inst == nil || meta == nil || len(meta.Parents) == 0 {
		return
	}
	instState := inst.State()
	for parent, link := range meta.Parents {
		if parent == nil || link == nil {
			continue
		}
		if _, cached := instState.GetCachedField(link.Name()); cached {
			continue
		}
		if _, linkLoaded := loadedAtts[link.Attname()]; !linkLoaded {
			continue
		}
		linkVal, err := inst.GetFieldValue(link.Attname())
		if err != nil {
			continue
		}
		if _, isNil, _ := unwrapValue(linkVal); isNil {
			continue
		}
		allLocalLoaded := true
		for _, f := range parent.LocalConcreteFields {
			if _, loaded := loadedAtts[f.Attname()]; !loaded {
				allLocalLoaded = false
				break
			}
		}
		if !allLocalLoaded {
			continue
		}
		parentObj := newModelForMeta(parent)
		parentState := parentObj.State()
		parentState.Adding = false
		parentState.DB = dbAlias
		for _, f := range parent.ConcreteFields {
			if _, loaded := loadedAtts[f.Attname()]; loaded {
				if val, err := inst.GetFieldValue(f.Attname()); err == nil {
					_ = parentObj.SetFieldValue(f.Attname(), val)
				}
			} else {
				parentState.MarkDeferred(f.Attname())
			}
		}
		instState.SetCachedField(link.Name(), parentObj)
		instState.MarkAutoParentCached(link.Name())
		instState.SetCachedFKVal(link.Name(), linkVal)
		if link.RemoteRel != nil && !link.RemoteRel.IsHidden() {
			parentState.SetCachedField(link.RemoteRel.AccessorName(), inst)
		}
		populateParentCaches(parentObj, parent, loadedAtts, dbAlias)
	}
}
