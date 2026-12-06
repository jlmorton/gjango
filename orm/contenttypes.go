package orm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// ContentType mirrors django.contrib.contenttypes.models.ContentType.
type ContentType struct {
	BaseModel
	ID       int64
	AppLabel string
	Model    string
}

// ContentTypeMeta holds the runtime ORM metadata for ContentType.
var ContentTypeMeta = newContentTypeMeta()

func newContentTypeMeta() *ModelMeta {
	var meta *ModelMeta
	meta = &ModelMeta{
		AppLabel:       "contenttypes",
		ModelName:      "contenttype",
		ObjectName:     "ContentType",
		DBTable:        "django_content_type",
		Managed:        true,
		ManagedSet:     true,
		UniqueTogether: [][]string{{"app_label", "model"}},
		LocalFields: []Field{
			NewAutoField("id", WithPrimaryKey(), WithAutoCreated(), WithBlank(), WithUnique()),
			NewCharField("app_label", WithMaxLength(100)),
			NewCharField("model", WithMaxLength(100)),
		},
		New: func() Model {
			m := &ContentType{}
			m.State().Adding = true
			return m
		},
		GetByNaturalKeyFunc: func(ctx context.Context, db *conn.DB, args ...any) (Model, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("expected 2 args for ContentType natural key, got %d", len(args))
			}
			appLabel := fmt.Sprint(args[0])
			modelName := fmt.Sprint(args[1])
			return NewQuerySet[*ContentType](db, meta).Get(ctx, KV{"app_label": appLabel, "model": modelName})
		},
	}
	meta.Normalize()
	return meta
}

// RegisterContentType registers ContentTypeMeta into reg (or DefaultRegistry if nil).
func RegisterContentType(reg *Registry) error {
	if reg == nil {
		reg = DefaultRegistry
	}
	if _, ok := reg.GetModel("contenttypes", "contenttype"); ok {
		return nil
	}
	if reg == DefaultRegistry {
		return reg.Register(ContentTypeMeta)
	}
	return reg.Register(newContentTypeMeta())
}

// ContentTypeObjects returns a Manager for ContentType bound to db.
func ContentTypeObjects(db *conn.DB) *Manager[*ContentType] {
	return NewManager[*ContentType](db, ContentTypeMeta)
}

type ctCacheKey struct {
	db   *conn.DB
	txID uint64
}

type ctNameKey struct {
	appLabel string
	model    string
}

var (
	ctCacheMu     sync.RWMutex
	ctByIDCache   = make(map[ctCacheKey]map[int64]*ContentType)
	ctByNameCache = make(map[ctCacheKey]map[ctNameKey]*ContentType)
)

// ClearContentTypeCache clears the in-memory ContentType lookup caches.
func ClearContentTypeCache() {
	ctCacheMu.Lock()
	defer ctCacheMu.Unlock()
	ctByIDCache = make(map[ctCacheKey]map[int64]*ContentType)
	ctByNameCache = make(map[ctCacheKey]map[ctNameKey]*ContentType)
}

// GetAllObjectsForThisType returns a QuerySet for the model represented by ct.
func (ct *ContentType) GetAllObjectsForThisType(ctx context.Context, db *conn.DB, reg *Registry) *QuerySet[Model] {
	if reg == nil {
		reg = DefaultRegistry
	}
	targetMeta, ok := reg.GetModel(ct.AppLabel, ct.Model)
	if !ok || targetMeta == nil {
		qs := NewQuerySet[Model](db, nil)
		qs.err = dberr.NewFieldError(fmt.Sprintf("unknown ContentType %s.%s", ct.AppLabel, ct.Model), nil)
		return qs
	}
	return NewManager[Model](db, targetMeta).GetQuerySet()
}

// GetObjectForThisType fetches a single object of the model represented by ct matching filterArgs.
func (ct *ContentType) GetObjectForThisType(ctx context.Context, db *conn.DB, reg *Registry, args ...any) (Model, error) {
	return ct.GetAllObjectsForThisType(ctx, db, reg).Get(ctx, args...)
}

// GetObjectForThisTypeUsing fetches a single object on the specified database alias.
func (ct *ContentType) GetObjectForThisTypeUsing(ctx context.Context, db *conn.DB, reg *Registry, using string, args ...any) (Model, error) {
	qs := ct.GetAllObjectsForThisType(ctx, db, reg)
	if using != "" {
		qs = qs.Using(using)
	}
	return qs.Get(ctx, args...)
}

// SyncContentTypes creates missing ContentType entries for all models in reg on db
// for which DefaultRouter().AllowMigrateModel permits migrating ContentType and the model.
func SyncContentTypes(ctx context.Context, db *conn.DB, reg *Registry) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	alias := dbAliasOrDefault(db)
	ctMeta := ContentTypeMeta
	if m, ok := reg.GetModel("contenttypes", "contenttype"); ok && m != nil {
		ctMeta = m
	}
	allowedCT, err := DefaultRouter().AllowMigrateModel(alias, ctMeta)
	if err != nil {
		return err
	}
	if !allowedCT {
		return nil
	}
	for _, meta := range reg.AllModels() {
		if meta == nil || !meta.Managed || meta.Abstract || meta.Proxy {
			continue
		}
		allowed, err := DefaultRouter().AllowMigrateModel(alias, meta)
		if err != nil {
			return err
		}
		if !allowed {
			continue
		}
		qs := NewQuerySet[*ContentType](db, ctMeta).Using(alias)
		ct, _, err := qs.GetOrCreate(ctx, KV{
			"app_label": meta.AppLabel,
			"model":     meta.ModelName,
		})
		if err != nil {
			return err
		}
		cacheContentType(ctx, db, ct)
	}
	return nil
}

func cacheContentType(ctx context.Context, db *conn.DB, ct *ContentType) {
	if db == nil || ct == nil || ct.ID == 0 {
		return
	}
	scope := ctCacheKey{db: db, txID: db.ActiveTxID(ctx)}
	ctCacheMu.Lock()
	defer ctCacheMu.Unlock()
	byID := ctByIDCache[scope]
	if byID == nil {
		byID = make(map[int64]*ContentType)
		ctByIDCache[scope] = byID
	}
	byID[ct.ID] = ct
	byName := ctByNameCache[scope]
	if byName == nil {
		byName = make(map[ctNameKey]*ContentType)
		ctByNameCache[scope] = byName
	}
	byName[ctNameKey{appLabel: ct.AppLabel, model: ct.Model}] = ct
}

// GetContentTypeByID retrieves a ContentType by ID, consulting the per-DB/per-tx cache first.
func GetContentTypeByID(ctx context.Context, db *conn.DB, reg *Registry, id int64) (*ContentType, error) {
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	scope := ctCacheKey{db: db, txID: db.ActiveTxID(ctx)}
	ctCacheMu.RLock()
	if m := ctByIDCache[scope]; m != nil {
		if ct, ok := m[id]; ok {
			ctCacheMu.RUnlock()
			return ct, nil
		}
	}
	if scope.txID != 0 {
		if m := ctByIDCache[ctCacheKey{db: db, txID: 0}]; m != nil {
			if ct, ok := m[id]; ok {
				ctCacheMu.RUnlock()
				return ct, nil
			}
		}
	}
	ctCacheMu.RUnlock()

	ctMeta := ContentTypeMeta
	if reg != nil {
		if m, ok := reg.GetModel("contenttypes", "contenttype"); ok {
			ctMeta = m
		}
	}
	ct, err := NewManager[*ContentType](db, ctMeta).Get(ctx, KV{"id": id})
	if err != nil {
		return nil, err
	}
	cacheContentType(ctx, db, ct)
	return ct, nil
}

// GetOrCreateContentTypeForModel fetches or creates the ContentType row for meta.
func GetOrCreateContentTypeForModel(ctx context.Context, db *conn.DB, meta *ModelMeta) (*ContentType, error) {
	if meta == nil {
		return nil, dberr.NewFieldError("GetOrCreateContentTypeForModel: meta must not be nil", nil)
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	scope := ctCacheKey{db: db, txID: db.ActiveTxID(ctx)}
	nk := ctNameKey{appLabel: meta.AppLabel, model: meta.ModelName}
	ctCacheMu.RLock()
	if m := ctByNameCache[scope]; m != nil {
		if ct, ok := m[nk]; ok {
			ctCacheMu.RUnlock()
			return ct, nil
		}
	}
	if scope.txID != 0 {
		if m := ctByNameCache[ctCacheKey{db: db, txID: 0}]; m != nil {
			if ct, ok := m[nk]; ok {
				ctCacheMu.RUnlock()
				return ct, nil
			}
		}
	}
	ctCacheMu.RUnlock()

	ctMeta := ContentTypeMeta
	if meta.registry != nil {
		if m, ok := meta.registry.GetModel("contenttypes", "contenttype"); ok {
			ctMeta = m
		}
	}
	mgr := NewManager[*ContentType](db, ctMeta)
	ct, _, err := mgr.GetOrCreate(ctx, KV{
		"app_label": meta.AppLabel,
		"model":     meta.ModelName,
	})
	if err == nil && ct != nil {
		cacheContentType(ctx, db, ct)
	}
	return ct, err
}

// UpdateContentTypes creates ContentType rows for all non-abstract, non-proxy,
// non-swapped models in reg (skipping models whose ResolvedSwapped(settings) != "").
func UpdateContentTypes(ctx context.Context, db *conn.DB, reg *Registry, settings map[string]string) error {
	if reg == nil {
		reg = DefaultRegistry
	}
	for _, m := range reg.AllModels() {
		if m.Abstract || m.Proxy || m.AutoCreated {
			continue
		}
		if m.ResolvedSwapped(settings) != "" {
			continue
		}
		if _, err := GetOrCreateContentTypeForModel(ctx, db, m); err != nil {
			return err
		}
	}
	return nil
}

func (m *ContentType) ModelMeta() *ModelMeta {
	return ContentTypeMeta
}

func (m *ContentType) PK() any {
	return m.ID
}

func (m *ContentType) SetPK(val any) error {
	return m.SetFieldValue("id", val)
}

func (m *ContentType) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "app_label":
		return m.AppLabel, nil
	case "model":
		return m.Model, nil
	default:
		return nil, dberr.NewFieldDoesNotExistError("ContentType", attname, "", nil)
	}
}

func (m *ContentType) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			m.ID = 0
			return nil
		}
		v, err := toInt64Value(val)
		if err != nil {
			return err
		}
		m.ID = v
		return nil
	case "app_label":
		if val == nil {
			m.AppLabel = ""
			return nil
		}
		m.AppLabel = fmt.Sprint(val)
		return nil
	case "model":
		if val == nil {
			m.Model = ""
			return nil
		}
		m.Model = fmt.Sprint(val)
		return nil
	default:
		return dberr.NewFieldDoesNotExistError("ContentType", attname, "", nil)
	}
}

func toInt64Value(val any) (int64, error) {
	switch v := val.(type) {
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case int:
		return int64(v), nil
	case uint64:
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint:
		return int64(v), nil
	default:
		return 0, dberr.NewFieldError(fmt.Sprintf("cannot convert %T to int64", val), nil)
	}
}

// GenericRelationOption configures a GenericRelation descriptor.
type GenericRelationOption func(*GenericRelation)

// WithGenericContentTypeField overrides the ContentType FK field name (default "content_type").
func WithGenericContentTypeField(name string) GenericRelationOption {
	return func(gr *GenericRelation) {
		if name != "" {
			gr.ContentTypeFieldName = name
		}
	}
}

// WithGenericObjectIDField overrides the object ID field name (default "object_id").
func WithGenericObjectIDField(name string) GenericRelationOption {
	return func(gr *GenericRelation) {
		if name != "" {
			gr.ObjectIDFieldName = name
		}
	}
}

// WithForConcreteModel controls whether ContentType lookup uses the concrete model (default true).
func WithForConcreteModel(enabled bool) GenericRelationOption {
	return func(gr *GenericRelation) {
		gr.ForConcreteModel = enabled
	}
}

// WithGenericRelatedQueryName sets the reverse query name on the target model.
func WithGenericRelatedQueryName(name string) GenericRelationOption {
	return func(gr *GenericRelation) {
		gr.RelatedQueryName = name
	}
}

// GenericRelation represents django.contrib.contenttypes.fields.GenericRelation.
type GenericRelation struct {
	Name                 string
	TargetModel          string
	TargetMeta           *ModelMeta
	SourceMeta           *ModelMeta
	ContentTypeFieldName string
	ObjectIDFieldName    string
	RelatedQueryName     string
	ForConcreteModel     bool
}

// GenericRel represents the reverse side of a GenericRelation on the target model.
type GenericRel struct {
	SourceMeta      *ModelMeta
	GenericRelation *GenericRelation
}

// GenericForeignKeyOption configures a GenericForeignKey descriptor.
type GenericForeignKeyOption func(*GenericForeignKey)

// WithGFKForConcreteModel controls whether GenericForeignKey uses the concrete model (default true).
func WithGFKForConcreteModel(enabled bool) GenericForeignKeyOption {
	return func(gfk *GenericForeignKey) {
		gfk.ForConcreteModel = enabled
	}
}

// GenericForeignKey represents django.contrib.contenttypes.fields.GenericForeignKey.
type GenericForeignKey struct {
	Name                 string
	ModelMeta            *ModelMeta
	ContentTypeFieldName string
	ObjectIDFieldName    string
	ForConcreteModel     bool
}

// NewGenericForeignKey constructs a GenericForeignKey descriptor.
func NewGenericForeignKey(name, ctField, fkField string, opts ...GenericForeignKeyOption) *GenericForeignKey {
	if ctField == "" {
		ctField = "content_type"
	}
	if fkField == "" {
		fkField = "object_id"
	}
	gfk := &GenericForeignKey{
		Name:                 name,
		ContentTypeFieldName: ctField,
		ObjectIDFieldName:    fkField,
		ForConcreteModel:     true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(gfk)
		}
	}
	return gfk
}

// NewGenericRelation constructs a GenericRelation descriptor.
func NewGenericRelation(name, targetModel string, opts ...GenericRelationOption) *GenericRelation {
	gr := &GenericRelation{
		Name:                 name,
		TargetModel:          targetModel,
		ContentTypeFieldName: "content_type",
		ObjectIDFieldName:    "object_id",
		ForConcreteModel:     true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(gr)
		}
	}
	return gr
}

// GetPathInfo returns PathInfo for traversing from sourceMeta to gr.TargetMeta.
func (gr *GenericRelation) GetPathInfo(sourceMeta *ModelMeta, filteredRelation *FilteredRelation) ([]PathInfo, error) {
	if gr == nil {
		return nil, dberr.NewFieldError("nil GenericRelation", nil)
	}
	if sourceMeta == nil {
		return nil, dberr.NewFieldError("nil source ModelMeta for GenericRelation", nil)
	}
	targetMeta := gr.TargetMeta
	if targetMeta == nil && sourceMeta.registry != nil {
		if resolved, err := sourceMeta.registry.resolveTargetLocked(sourceMeta.AppLabel, sourceMeta, gr.TargetModel); err == nil {
			targetMeta = resolved
			gr.TargetMeta = resolved
		}
	}
	if targetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("GenericRelation %q target %q is not resolved", gr.Name, gr.TargetModel), nil)
	}
	concreteSrc := sourceMeta.GetConcreteModel()
	srcPK := concreteSrc.PK
	objIDName := gr.ObjectIDFieldName
	if objIDName == "" {
		objIDName = "object_id"
	}
	objIDField, err := targetMeta.GetField(objIDName)
	if err != nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("GenericRelation %q missing object_id field %q on %s", gr.Name, objIDName, targetMeta.ObjectName), err)
	}
	return []PathInfo{{
		FromOpts:          sourceMeta,
		ToOpts:            targetMeta,
		TargetFields:      []Field{targetMeta.PK},
		JoinFields:        [][2]Field{{srcPK, objIDField}},
		M2M:               true,
		Direct:            false,
		FilteredRelation:  filteredRelation,
		GenericRel:        gr,
		GenericSourceMeta: sourceMeta,
	}}, nil
}

// BulkRelatedObjectsQuery returns a Query matching all target instances related to objs
// via this GenericRelation.
func (gr *GenericRelation) BulkRelatedObjectsQuery(ctx context.Context, db *conn.DB, sourceMeta *ModelMeta, objs []Model) (*Query, error) {
	if gr == nil {
		return nil, dberr.NewFieldError("nil GenericRelation", nil)
	}
	if sourceMeta == nil {
		return nil, dberr.NewFieldError("nil source ModelMeta for GenericRelation", nil)
	}
	targetMeta := gr.TargetMeta
	if targetMeta == nil && sourceMeta.registry != nil {
		if resolved, err := sourceMeta.registry.resolveTargetLocked(sourceMeta.AppLabel, sourceMeta, gr.TargetModel); err == nil {
			targetMeta = resolved
			gr.TargetMeta = resolved
		}
	}
	if targetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("GenericRelation %q target %q is not resolved", gr.Name, gr.TargetModel), nil)
	}

	ctSource := sourceMeta
	if gr.ForConcreteModel {
		ctSource = sourceMeta.GetConcreteModel()
	}
	ct, err := GetOrCreateContentTypeForModel(ctx, db, ctSource)
	if err != nil {
		return nil, err
	}

	pks := make([]any, 0, len(objs))
	for _, obj := range objs {
		if obj != nil {
			pks = append(pks, obj.PK())
		}
	}

	q := NewQuery(targetMeta)
	q.DefaultOrdering = false
	ctLookup := strings.TrimSuffix(gr.ContentTypeFieldName, "_id") + "__pk"
	if err := q.AddFilter(ctLookup, ct.ID); err != nil {
		return nil, err
	}
	if err := q.AddFilter(gr.ObjectIDFieldName+"__in", pks); err != nil {
		return nil, err
	}
	return q, nil
}

// SetGenericForeignKey assigns a target Model (or nil) to the named GenericForeignKey on inst.
// If db is non-nil, content_type_id is populated immediately; if db is nil (e.g. unsaved in-memory
// construction), Save will populate content_type_id when persisting.
func SetGenericForeignKey(ctx context.Context, db *conn.DB, inst Model, name string, target Model) error {
	if inst == nil || inst.ModelMeta() == nil {
		return dberr.NewFieldError("SetGenericForeignKey: instance and ModelMeta must not be nil", nil)
	}
	gfk := inst.ModelMeta().GetGenericForeignKey(name)
	if gfk == nil {
		return dberr.NewFieldDoesNotExistError(inst.ModelMeta().ObjectName, name, "", nil)
	}
	return SetGenericForeignKeyObject(ctx, db, inst, gfk, target)
}

// SetGenericForeignKeyObject assigns target to gfk on inst.
func SetGenericForeignKeyObject(ctx context.Context, db *conn.DB, inst Model, gfk *GenericForeignKey, target Model) error {
	if inst == nil {
		return dberr.NewFieldError("SetGenericForeignKeyObject: instance must not be nil", nil)
	}
	if gfk == nil {
		return dberr.NewFieldError("SetGenericForeignKeyObject: gfk must not be nil", nil)
	}
	if target == nil || isNilModel(target) {
		_ = inst.SetFieldValue(gfk.ContentTypeFieldName, nil)
		_ = inst.SetFieldValue(gfk.ObjectIDFieldName, nil)
		inst.State().SetCachedField(gfk.Name, nil)
		return nil
	}
	targetMeta := target.ModelMeta()
	if targetMeta == nil {
		return dberr.NewFieldError("SetGenericForeignKeyObject: target has nil ModelMeta", nil)
	}
	if err := CheckRelationAllowed(inst, target); err != nil {
		return err
	}
	ctMeta := targetMeta
	if gfk.ForConcreteModel {
		ctMeta = targetMeta.GetConcreteModel()
	}
	if db != nil {
		ctDB, err := resolveRoutedDB(db, nil, "", ContentTypeMeta, true, inst)
		if err != nil {
			return err
		}
		ct, err := GetOrCreateContentTypeForModel(ctx, ctDB, ctMeta)
		if err != nil {
			return err
		}
		if err := inst.SetFieldValue(gfk.ContentTypeFieldName, ct.ID); err != nil {
			return err
		}
	} else {
		_ = inst.SetFieldValue(gfk.ContentTypeFieldName, nil)
	}
	if isModelPKSetForRelation(target, targetMeta) {
		if err := inst.SetFieldValue(gfk.ObjectIDFieldName, target.PK()); err != nil {
			return err
		}
	} else {
		_ = inst.SetFieldValue(gfk.ObjectIDFieldName, nil)
	}
	inst.State().SetCachedField(gfk.Name, target)
	return nil
}

// GetGenericForeignKey retrieves the target Model referenced by the named GenericForeignKey on inst.
func GetGenericForeignKey(ctx context.Context, db *conn.DB, inst Model, name string) (Model, error) {
	if inst == nil || inst.ModelMeta() == nil {
		return nil, dberr.NewFieldError("GetGenericForeignKey: instance and ModelMeta must not be nil", nil)
	}
	gfk := inst.ModelMeta().GetGenericForeignKey(name)
	if gfk == nil {
		return nil, dberr.NewFieldDoesNotExistError(inst.ModelMeta().ObjectName, name, "", nil)
	}
	return GetGenericForeignKeyObject(ctx, db, inst, gfk)
}

func gfkPKMatches(targetMeta *ModelMeta, fkVal any, targetPK any) bool {
	if targetMeta != nil && targetMeta.PK != nil {
		if prep, err := targetMeta.PK.GetPrepValue(fkVal); err == nil {
			fkVal = prep
		}
		if prepPK, err := targetMeta.PK.GetPrepValue(targetPK); err == nil {
			targetPK = prepPK
		}
	}
	return normalizePKForCompare(fkVal) == normalizePKForCompare(targetPK)
}

type gfkMissingCache struct {
	ctID  int64
	fkVal any
}

// GetGenericForeignKeyObject retrieves the target Model referenced by gfk on inst,
// validating the cached entry against current content_type_id and object_id values.
func GetGenericForeignKeyObject(ctx context.Context, db *conn.DB, inst Model, gfk *GenericForeignKey) (Model, error) {
	if inst == nil {
		return nil, dberr.NewFieldError("GetGenericForeignKeyObject: instance must not be nil", nil)
	}
	if gfk == nil {
		return nil, dberr.NewFieldError("GetGenericForeignKeyObject: gfk must not be nil", nil)
	}

	ctRaw, err := inst.GetFieldValue(gfk.ContentTypeFieldName)
	if err != nil {
		return nil, err
	}
	fkRaw, err := inst.GetFieldValue(gfk.ObjectIDFieldName)
	if err != nil {
		return nil, err
	}

	ctUnwrapped, ctNil, _ := unwrapValue(ctRaw)
	var ctID int64
	if !ctNil && ctUnwrapped != nil {
		if id, err := toInt64Value(ctUnwrapped); err == nil {
			ctID = id
		}
	}
	fkUnwrapped, fkNil, _ := unwrapValue(fkRaw)

	if cached, isCached := inst.State().GetCachedField(gfk.Name); isCached {
		if miss, isMiss := cached.(gfkMissingCache); isMiss {
			if miss.ctID == ctID && !fkNil && fkUnwrapped != nil && fmt.Sprint(miss.fkVal) == fmt.Sprint(fkUnwrapped) {
				return nil, nil
			}
		} else if cached == nil {
			if ctNil || ctID == 0 {
				return nil, nil
			}
		} else if relModel, ok := cached.(Model); ok && !isNilModel(relModel) {
			relMeta := relModel.ModelMeta()
			if relModel.State().Adding && !isModelPKSetForRelation(relModel, relMeta) {
				return relModel, nil
			}
			ctMatch := false
			if !ctNil && ctID != 0 && db != nil && relMeta != nil {
				ctMeta := relMeta
				if gfk.ForConcreteModel {
					ctMeta = relMeta.GetConcreteModel()
				}
				if ct, err := GetOrCreateContentTypeForModel(ctx, db, ctMeta); err == nil && ct.ID == ctID {
					ctMatch = true
				}
			}
			if ctMatch && !fkNil && fkUnwrapped != nil && gfkPKMatches(relMeta, fkUnwrapped, relModel.PK()) {
				return relModel, nil
			}
		}
	}

	if ctNil || ctID == 0 || fkNil || fkUnwrapped == nil {
		return nil, nil
	}
	if s, ok := fkUnwrapped.(string); ok && s == "" && db != nil && db.Features() != nil && db.Features().InterpretsEmptyStringsAsNulls() {
		return nil, nil
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}

	var reg *Registry
	if inst.ModelMeta() != nil {
		reg = inst.ModelMeta().registry
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	ctDB, err := resolveRoutedDB(db, nil, "", ContentTypeMeta, false, inst)
	if err != nil {
		return nil, err
	}
	ct, err := GetContentTypeByID(ctx, ctDB, reg, ctID)
	if err != nil {
		return nil, err
	}
	targetMeta, ok := reg.GetModel(ct.AppLabel, ct.Model)
	if !ok || targetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("unknown ContentType %s.%s", ct.AppLabel, ct.Model), nil)
	}
	pkArg := fkUnwrapped
	if targetMeta.PK != nil {
		if prep, pErr := targetMeta.PK.GetPrepValue(fkUnwrapped); pErr == nil {
			pkArg = prep
		}
	}
	relObj, err := NewBaseManager[Model](db, targetMeta).GetQuerySetForInstance(inst).Get(ctx, KV{"pk": pkArg})
	if err != nil {
		if errors.Is(err, dberr.ErrObjectDoesNotExist) {
			inst.State().SetCachedField(gfk.Name, gfkMissingCache{ctID: ctID, fkVal: fkUnwrapped})
			return nil, nil
		}
		return nil, err
	}
	inst.State().SetCachedField(gfk.Name, relObj)
	return relObj, nil
}

// ExtraJoinConditionProvider is optionally implemented by JoinField adapters (such as
// GenericRelation and GenericRel) that attach extra ON restrictions (e.g. content_type_id = ct_id).
type ExtraJoinConditionProvider interface {
	ExtraJoinCondition(q *Query, tableAlias, parentAlias string) (Expression, error)
}

type genericRelationJoinField struct {
	BaseField
	gr             *GenericRelation
	sourceMeta     *ModelMeta
	targetMeta     *ModelMeta
	targetJoinMeta *ModelMeta
	objIDField     Field
	ctField        Field
}

func newGenericRelationJoinField(gr *GenericRelation, sourceMeta *ModelMeta) (*genericRelationJoinField, error) {
	if gr == nil {
		return nil, dberr.NewFieldError("nil GenericRelation", nil)
	}
	targetMeta := gr.TargetMeta
	if targetMeta == nil && sourceMeta != nil && sourceMeta.registry != nil {
		if resolved, err := sourceMeta.registry.resolveTargetLocked(sourceMeta.AppLabel, sourceMeta, gr.TargetModel); err == nil {
			targetMeta = resolved
			gr.TargetMeta = resolved
		}
	}
	if targetMeta == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("GenericRelation %q target %q is not resolved", gr.Name, gr.TargetModel), nil)
	}
	objIDField, err := targetMeta.GetField(gr.ObjectIDFieldName)
	if err != nil {
		return nil, err
	}
	ctField, err := targetMeta.GetField(gr.ContentTypeFieldName)
	if err != nil {
		return nil, err
	}
	targetJoinMeta := targetMeta.GetConcreteModel()
	if objIDField.ModelMeta() != nil {
		targetJoinMeta = objIDField.ModelMeta().GetConcreteModel()
	}
	return &genericRelationJoinField{
		BaseField:      BaseField{FieldName: gr.Name, FieldAttname: gr.Name, Null: true, Blank: true},
		gr:             gr,
		sourceMeta:     sourceMeta,
		targetMeta:     targetMeta,
		targetJoinMeta: targetJoinMeta,
		objIDField:     objIDField,
		ctField:        ctField,
	}, nil
}

func (f *genericRelationJoinField) InternalType() string            { return "GenericRelation" }
func (f *genericRelationJoinField) IsConcrete() bool                { return false }
func (f *genericRelationJoinField) IsRelation() bool                { return true }
func (f *genericRelationJoinField) Clone() Field              { cp := *f; return &cp }
func (f *genericRelationJoinField) DBType(backend.Backend) string { return "" }
func (f *genericRelationJoinField) GetPrepValue(val any) (any, error) {
	if f.targetMeta != nil && f.targetMeta.PK != nil {
		if m, ok := val.(Model); ok {
			return m.PK(), nil
		}
		return f.targetMeta.PK.GetPrepValue(val)
	}
	return val, nil
}
func (f *genericRelationJoinField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if f.targetMeta != nil && f.targetMeta.PK != nil {
		return f.targetMeta.PK.GetDBPrepValue(val, b, prepared)
	}
	return val, nil
}
func (f *genericRelationJoinField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	return f.GetDBPrepValue(val, b, false)
}
func (f *genericRelationJoinField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return val, nil
}
func (f *genericRelationJoinField) PreSave(Model, bool) (any, error) { return nil, nil }
func (f *genericRelationJoinField) GetCol(alias string) *Col         { return NewCol(alias, f, f) }
func (f *genericRelationJoinField) GetLookup(name string) (LookupConstructor, bool) {
	return f.defaultLookup(name)
}
func (f *genericRelationJoinField) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransform(name)
}
func (f *genericRelationJoinField) ColumnSpec(_ *Registry, _ backend.Backend) (backend.ColumnSpec, error) {
	return backend.ColumnSpec{}, nil
}
func (f *genericRelationJoinField) TargetModelMeta() *ModelMeta     { return f.targetMeta }
func (f *genericRelationJoinField) RemoteFieldRel() ReverseRelation { return nil }
func (f *genericRelationJoinField) ForeignRelatedFields() []Field {
	if f.sourceMeta != nil && f.sourceMeta.PK != nil {
		return []Field{f.sourceMeta.PK}
	}
	return nil
}
func (f *genericRelationJoinField) RelatedFields() [][2]Field {
	if f.sourceMeta == nil || f.sourceMeta.PK == nil {
		return nil
	}
	return [][2]Field{{f.objIDField, f.sourceMeta.PK}}
}
func (f *genericRelationJoinField) GetJoiningFields(reverseJoin bool) [][2]Field {
	if f.sourceMeta == nil || f.sourceMeta.PK == nil {
		return nil
	}
	if reverseJoin {
		return [][2]Field{{f.sourceMeta.PK, f.objIDField}}
	}
	return [][2]Field{{f.objIDField, f.sourceMeta.PK}}
}
func (f *genericRelationJoinField) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	return nil
}
func (f *genericRelationJoinField) GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo {
	if f.sourceMeta == nil || f.targetJoinMeta == nil {
		return nil
	}
	path := []PathInfo{{
		FromOpts:         f.sourceMeta,
		ToOpts:           f.targetJoinMeta,
		TargetFields:     []Field{f.targetJoinMeta.PK},
		JoinField:        f,
		M2M:              true,
		Direct:           false,
		FilteredRelation: filteredRelation,
	}}
	if targetConcrete := f.targetMeta.GetConcreteModel(); f.targetJoinMeta != targetConcrete {
		path = append(path, targetConcrete.GetPathFromParent(f.targetJoinMeta)...)
	}
	return path
}
func (f *genericRelationJoinField) SameJoinField(other RelatedField) bool {
	o, ok := other.(*genericRelationJoinField)
	return ok && o.gr == f.gr && o.sourceMeta == f.sourceMeta
}
func (f *genericRelationJoinField) ExtraJoinCondition(q *Query, tableAlias, parentAlias string) (Expression, error) {
	if q == nil || q.DB == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil for GenericRelation join", nil)
	}
	ctSource := f.sourceMeta
	if f.gr.ForConcreteModel {
		ctSource = f.sourceMeta.GetConcreteModel()
	}
	ct, err := GetOrCreateContentTypeForModel(context.Background(), q.DB, ctSource)
	if err != nil {
		return nil, err
	}
	exactCtor, _ := lookupRegistryLookup("exact")
	return NewWhereNode(exactCtor(f.ctField.GetCol(tableAlias), ct.ID)), nil
}

type genericRelJoinField struct {
	BaseField
	rgr        *GenericRel
	linkMeta   *ModelMeta
	objIDField Field
	ctField    Field
}

func newGenericRelJoinField(rgr *GenericRel, curMeta *ModelMeta) (*genericRelJoinField, error) {
	if rgr == nil || rgr.GenericRelation == nil || rgr.SourceMeta == nil {
		return nil, dberr.NewFieldError("invalid GenericRel", nil)
	}
	gr := rgr.GenericRelation
	objIDField, err := curMeta.GetField(gr.ObjectIDFieldName)
	if err != nil {
		return nil, err
	}
	ctField, err := curMeta.GetField(gr.ContentTypeFieldName)
	if err != nil {
		return nil, err
	}
	linkMeta := curMeta.GetConcreteModel()
	if objIDField.ModelMeta() != nil {
		linkMeta = objIDField.ModelMeta().GetConcreteModel()
	}
	return &genericRelJoinField{
		BaseField:  BaseField{FieldName: gr.RelatedQueryName, FieldAttname: gr.RelatedQueryName, Null: true, Blank: true},
		rgr:        rgr,
		linkMeta:   linkMeta,
		objIDField: objIDField,
		ctField:    ctField,
	}, nil
}

func (f *genericRelJoinField) InternalType() string            { return "GenericRel" }
func (f *genericRelJoinField) IsConcrete() bool                { return false }
func (f *genericRelJoinField) IsRelation() bool                { return true }
func (f *genericRelJoinField) Clone() Field              { cp := *f; return &cp }
func (f *genericRelJoinField) DBType(backend.Backend) string { return "" }
func (f *genericRelJoinField) GetPrepValue(val any) (any, error) {
	if f.rgr != nil && f.rgr.SourceMeta != nil && f.rgr.SourceMeta.PK != nil {
		if m, ok := val.(Model); ok {
			return m.PK(), nil
		}
		return f.rgr.SourceMeta.PK.GetPrepValue(val)
	}
	return val, nil
}
func (f *genericRelJoinField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if f.rgr != nil && f.rgr.SourceMeta != nil && f.rgr.SourceMeta.PK != nil {
		return f.rgr.SourceMeta.PK.GetDBPrepValue(val, b, prepared)
	}
	return val, nil
}
func (f *genericRelJoinField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	return f.GetDBPrepValue(val, b, false)
}
func (f *genericRelJoinField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return val, nil
}
func (f *genericRelJoinField) PreSave(Model, bool) (any, error) { return nil, nil }
func (f *genericRelJoinField) GetCol(alias string) *Col         { return NewCol(alias, f, f) }
func (f *genericRelJoinField) GetLookup(name string) (LookupConstructor, bool) {
	return f.defaultLookup(name)
}
func (f *genericRelJoinField) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransform(name)
}
func (f *genericRelJoinField) ColumnSpec(_ *Registry, _ backend.Backend) (backend.ColumnSpec, error) {
	return backend.ColumnSpec{}, nil
}
func (f *genericRelJoinField) TargetModelMeta() *ModelMeta     { return f.rgr.SourceMeta }
func (f *genericRelJoinField) RemoteFieldRel() ReverseRelation { return nil }
func (f *genericRelJoinField) ForeignRelatedFields() []Field {
	if f.rgr.SourceMeta != nil && f.rgr.SourceMeta.PK != nil {
		return []Field{f.rgr.SourceMeta.PK}
	}
	return nil
}
func (f *genericRelJoinField) RelatedFields() [][2]Field {
	if f.rgr.SourceMeta == nil || f.rgr.SourceMeta.PK == nil {
		return nil
	}
	return [][2]Field{{f.objIDField, f.rgr.SourceMeta.PK}}
}
func (f *genericRelJoinField) GetJoiningFields(reverseJoin bool) [][2]Field {
	if f.rgr.SourceMeta == nil || f.rgr.SourceMeta.PK == nil {
		return nil
	}
	if reverseJoin {
		return [][2]Field{{f.objIDField, f.rgr.SourceMeta.PK}}
	}
	return [][2]Field{{f.rgr.SourceMeta.PK, f.objIDField}}
}
func (f *genericRelJoinField) GetPathInfo(filteredRelation *FilteredRelation) []PathInfo {
	return nil
}
func (f *genericRelJoinField) GetReversePathInfo(filteredRelation *FilteredRelation) []PathInfo {
	if f.rgr.SourceMeta == nil || f.linkMeta == nil {
		return nil
	}
	return []PathInfo{{
		FromOpts:         f.linkMeta,
		ToOpts:           f.rgr.SourceMeta,
		TargetFields:     []Field{f.rgr.SourceMeta.PK},
		JoinField:        f,
		M2M:              false,
		Direct:           false,
		SingleValued:     true,
		FilteredRelation: filteredRelation,
	}}
}
func (f *genericRelJoinField) SameJoinField(other RelatedField) bool {
	o, ok := other.(*genericRelJoinField)
	return ok && o.rgr == f.rgr && o.linkMeta == f.linkMeta
}
func (f *genericRelJoinField) ExtraJoinCondition(q *Query, tableAlias, parentAlias string) (Expression, error) {
	if q == nil || q.DB == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil for GenericRel join", nil)
	}
	ctSource := f.rgr.SourceMeta
	if f.rgr.GenericRelation.ForConcreteModel {
		ctSource = f.rgr.SourceMeta.GetConcreteModel()
	}
	ct, err := GetOrCreateContentTypeForModel(context.Background(), q.DB, ctSource)
	if err != nil {
		return nil, err
	}
	exactCtor, _ := lookupRegistryLookup("exact")
	return NewWhereNode(exactCtor(f.ctField.GetCol(parentAlias), ct.ID)), nil
}

// NaturalKey returns (app_label, model) for ContentType.
func (m *ContentType) NaturalKey() ([]any, error) {
	return []any{m.AppLabel, m.Model}, nil
}

// ModelClass resolves the registered *ModelMeta for this ContentType, or nil if stale/missing.
func (m *ContentType) ModelClass(reg *Registry) *ModelMeta {
	if m == nil {
		return nil
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	if reg == nil {
		return nil
	}
	meta, ok := reg.GetModel(m.AppLabel, m.Model)
	if !ok {
		return nil
	}
	return meta
}

// Name returns the model's verbose name or raw model name if missing.
func (m *ContentType) Name(reg *Registry) string {
	if m == nil {
		return ""
	}
	if meta := m.ModelClass(reg); meta != nil {
		return meta.VerboseNameRaw()
	}
	return m.Model
}

func appVerboseName(appLabel string) string {
	if appLabel == "auth" {
		return "Authentication and Authorization"
	}
	parts := strings.Split(appLabel, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "_")
}

// AppLabeledName returns "<AppVerboseName> | <model_name>" when the model is registered,
// or m.Model when missing (matching Django's ContentType.app_labeled_name).
func (m *ContentType) AppLabeledName(reg *Registry) string {
	if m == nil {
		return ""
	}
	if meta := m.ModelClass(reg); meta != nil {
		return fmt.Sprintf("%s | %s", appVerboseName(m.AppLabel), meta.VerboseNameRaw())
	}
	return m.Model
}

// String returns AppLabeledName(reg) (matching Django's ContentType.__str__).
func (m *ContentType) String(reg *Registry) string {
	return m.AppLabeledName(reg)
}

type ctMgrCacheKey struct {
	appLabel string
	model    string
}

// ContentTypeManager provides Django ContentTypeManager caching and lookups.
type ContentTypeManager struct {
	db      *conn.DB
	reg     *Registry
	mu      sync.RWMutex
	byKey   map[ctMgrCacheKey]*ContentType
	byID    map[int64]*ContentType
	dbAlias string
}

// NewContentTypeManager constructs an isolated ContentTypeManager with its own cache.
func NewContentTypeManager(db *conn.DB, reg *Registry) *ContentTypeManager {
	if reg == nil {
		reg = DefaultRegistry
	}
	alias := "default"
	if db != nil && db.Alias() != "" {
		alias = db.Alias()
	}
	return &ContentTypeManager{
		db:      db,
		reg:     reg,
		byKey:   make(map[ctMgrCacheKey]*ContentType),
		byID:    make(map[int64]*ContentType),
		dbAlias: alias,
	}
}

// ClearCache clears the cached ContentType entries on this manager.
func (m *ContentTypeManager) ClearCache() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byKey = make(map[ctMgrCacheKey]*ContentType)
	m.byID = make(map[int64]*ContentType)
}

func (m *ContentTypeManager) addToCache(ct *ContentType) {
	if ct == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byKey[ctMgrCacheKey{appLabel: ct.AppLabel, model: ct.Model}] = ct
	if ct.ID != 0 {
		m.byID[ct.ID] = ct
	}
}

func (m *ContentTypeManager) resolveTargetMeta(meta *ModelMeta, forConcreteModel bool) *ModelMeta {
	if meta == nil {
		return nil
	}
	if forConcreteModel {
		return meta.GetConcreteModel()
	}
	return meta
}

// GetForID fetches a ContentType by primary key, using the manager cache.
func (m *ContentTypeManager) GetForID(ctx context.Context, id int64) (*ContentType, error) {
	m.mu.RLock()
	if ct, ok := m.byID[id]; ok {
		m.mu.RUnlock()
		return ct, nil
	}
	m.mu.RUnlock()
	ct, err := ContentTypeObjects(m.db).Get(ctx, KV{"id": id})
	if err != nil {
		return nil, err
	}
	m.addToCache(ct)
	return ct, nil
}

// GetByNaturalKey fetches a ContentType by (app_label, model), using the manager cache.
func (m *ContentTypeManager) GetByNaturalKey(ctx context.Context, appLabel, model string) (*ContentType, error) {
	key := ctMgrCacheKey{appLabel: appLabel, model: model}
	m.mu.RLock()
	if ct, ok := m.byKey[key]; ok {
		m.mu.RUnlock()
		return ct, nil
	}
	m.mu.RUnlock()
	ct, err := ContentTypeObjects(m.db).Get(ctx, KV{"app_label": appLabel, "model": model})
	if err != nil {
		return nil, err
	}
	m.addToCache(ct)
	return ct, nil
}

// GetForModel returns the ContentType for meta (or its concrete model), creating it if absent.
func (m *ContentTypeManager) GetForModel(ctx context.Context, meta *ModelMeta, forConcreteModel bool) (*ContentType, error) {
	if meta == nil {
		return nil, dberr.NewFieldError("ContentTypeManager.GetForModel: meta must not be nil", nil)
	}
	target := m.resolveTargetMeta(meta, forConcreteModel)
	key := ctMgrCacheKey{appLabel: target.AppLabel, model: target.ModelName}
	m.mu.RLock()
	if ct, ok := m.byKey[key]; ok {
		m.mu.RUnlock()
		return ct, nil
	}
	m.mu.RUnlock()

	ct, created, err := ContentTypeObjects(m.db).GetOrCreate(ctx, KV{"app_label": target.AppLabel, "model": target.ModelName}, nil)
	_ = created
	if err != nil {
		return nil, err
	}
	m.addToCache(ct)
	return ct, nil
}

// GetForModels returns ContentTypes for all metas, performing a single batch query for uncached ones
// and creating any missing entries.
func (m *ContentTypeManager) GetForModels(ctx context.Context, metas []*ModelMeta, forConcreteModels bool) (map[*ModelMeta]*ContentType, error) {
	results := make(map[*ModelMeta]*ContentType, len(metas))
	neededKeys := make(map[ctMgrCacheKey][]*ModelMeta)
	for _, meta := range metas {
		if meta == nil {
			continue
		}
		target := m.resolveTargetMeta(meta, forConcreteModels)
		key := ctMgrCacheKey{appLabel: target.AppLabel, model: target.ModelName}
		m.mu.RLock()
		ct, cached := m.byKey[key]
		m.mu.RUnlock()
		if cached {
			results[meta] = ct
		} else {
			neededKeys[key] = append(neededKeys[key], meta)
		}
	}
	if len(neededKeys) == 0 {
		return results, nil
	}

	var cond *QNode
	for key := range neededKeys {
		pair := Q(KV{"app_label": key.appLabel, "model": key.model})
		if cond == nil {
			cond = pair
		} else {
			cond = cond.Or(pair)
		}
	}
	existing, err := ContentTypeObjects(m.db).Filter(cond).Fetch(ctx)
	if err != nil {
		return nil, err
	}
	for _, ct := range existing {
		m.addToCache(ct)
		key := ctMgrCacheKey{appLabel: ct.AppLabel, model: ct.Model}
		if waitMetas, ok := neededKeys[key]; ok {
			for _, origMeta := range waitMetas {
				results[origMeta] = ct
			}
			delete(neededKeys, key)
		}
	}
	for key, waitMetas := range neededKeys {
		ct, err := ContentTypeObjects(m.db).Create(ctx, KV{"app_label": key.appLabel, "model": key.model})
		if err != nil {
			return nil, err
		}
		m.addToCache(ct)
		for _, origMeta := range waitMetas {
			results[origMeta] = ct
		}
	}
	return results, nil
}

// String returns "<app_label>.<ObjectName>.<gfk_name>".
func (gfk *GenericForeignKey) String(owner *ModelMeta) string {
	if gfk == nil {
		return ""
	}
	if owner == nil {
		return gfk.Name
	}
	return fmt.Sprintf("%s.%s.%s", owner.AppLabel, owner.ObjectName, gfk.Name)
}

// GetContentType resolves the ContentType for an instance or id/model, returning an error if no arguments are given.
func (gfk *GenericForeignKey) GetContentType(ctx context.Context, db *conn.DB, reg *Registry, obj Model, id int64, model *ModelMeta) (*ContentType, error) {
	if obj != nil {
		meta := obj.ModelMeta()
		if gfk != nil && gfk.ForConcreteModel && meta != nil {
			meta = meta.GetConcreteModel()
		}
		return NewContentTypeManager(db, reg).GetForModel(ctx, meta, gfk == nil || gfk.ForConcreteModel)
	}
	if model != nil {
		return NewContentTypeManager(db, reg).GetForModel(ctx, model, gfk == nil || gfk.ForConcreteModel)
	}
	if id != 0 {
		return NewContentTypeManager(db, reg).GetForID(ctx, id)
	}
	return nil, dberr.NewFieldError("Impossible arguments to GFK.get_content_type!", nil)
}

// Check performs Django system checks for a GenericForeignKey on owner.
func (gfk *GenericForeignKey) Check(owner *ModelMeta) []CheckMessage {
	if gfk == nil || owner == nil {
		return nil
	}
	var errs []CheckMessage
	if strings.HasSuffix(gfk.Name, "_") {
		errs = append(errs, CheckMessage{
			ID:      "fields.E001",
			Message: "Field names must not end with an underscore.",
			Obj:     gfk,
		})
	}
	ctField, err := owner.GetField(gfk.ContentTypeFieldName)
	if err != nil || ctField == nil {
		errs = append(errs, CheckMessage{
			ID:      "contenttypes.E002",
			Message: fmt.Sprintf("The GenericForeignKey content type references the nonexistent field '%s.%s'.", owner.ObjectName, gfk.ContentTypeFieldName),
			Obj:     gfk,
		})
	} else if fk, isFK := asFK(ctField); !isFK {
		errs = append(errs, CheckMessage{
			ID:      "contenttypes.E003",
			Message: fmt.Sprintf("'%s.%s' is not a ForeignKey.", owner.ObjectName, gfk.ContentTypeFieldName),
			Hint:    "GenericForeignKeys must use a ForeignKey to 'contenttypes.ContentType' as the 'content_type' field.",
			Obj:     gfk,
		})
	} else {
		isCT := false
		if fk.TargetMeta != nil && fk.TargetMeta.LabelLower() == "contenttypes.contenttype" {
			isCT = true
		} else if strings.EqualFold(fk.TargetModel, "contenttypes.ContentType") || strings.EqualFold(fk.TargetModel, "ContentType") {
			isCT = true
		}
		if !isCT {
			errs = append(errs, CheckMessage{
				ID:      "contenttypes.E004",
				Message: fmt.Sprintf("'%s.%s' is not a ForeignKey to 'contenttypes.ContentType'.", owner.ObjectName, gfk.ContentTypeFieldName),
				Hint:    "GenericForeignKeys must use a ForeignKey to 'contenttypes.ContentType' as the 'content_type' field.",
				Obj:     gfk,
			})
		}
	}
	if objField, oErr := owner.GetField(gfk.ObjectIDFieldName); oErr != nil || objField == nil {
		errs = append(errs, CheckMessage{
			ID:      "contenttypes.E001",
			Message: fmt.Sprintf("The GenericForeignKey object ID references the nonexistent field '%s'.", gfk.ObjectIDFieldName),
			Obj:     gfk,
		})
	}
	return errs
}

// Check performs Django system checks for a GenericRelation on owner.
func (gr *GenericRelation) Check(owner *ModelMeta, reg *Registry) []CheckMessage {
	if gr == nil {
		return nil
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	var errs []CheckMessage
	if strings.HasSuffix(gr.Name, "_") {
		errs = append(errs, CheckMessage{
			ID:      "fields.E001",
			Message: "Field names must not end with an underscore.",
			Obj:     gr,
		})
	}
	target := gr.TargetMeta
	if target == nil && reg != nil && gr.TargetModel != "" {
		if gr.TargetModel == "self" {
			target = owner
		} else if strings.Contains(gr.TargetModel, ".") {
			target, _ = reg.GetModelByLabel(gr.TargetModel)
		} else if owner != nil {
			target, _ = reg.GetModel(owner.AppLabel, strings.ToLower(gr.TargetModel))
		}
	}
	if target == nil || target.Abstract {
		errs = append(errs, CheckMessage{
			ID:      "fields.E300",
			Message: fmt.Sprintf("Field defines a relation with model '%s', which is either not installed, or is abstract.", gr.TargetModel),
			Obj:     gr,
		})
		return errs
	}
	if target.Swapped != "" {
		errs = append(errs, CheckMessage{
			ID:      "fields.E301",
			Message: fmt.Sprintf("Field defines a relation with model '%s', which has been swapped out.", target.Label()),
			Hint:    fmt.Sprintf("Update the relation to point at 'settings.%s'.", target.Swappable),
			Obj:     gr,
		})
		return errs
	}
	hasMatchingGFK := false
	for _, gfk := range target.GenericForeignKeys {
		if gfk != nil && gfk.ContentTypeFieldName == gr.ContentTypeFieldName && gfk.ObjectIDFieldName == gr.ObjectIDFieldName {
			hasMatchingGFK = true
			break
		}
	}
	if !hasMatchingGFK {
		errs = append(errs, CheckMessage{
			ID:      "contenttypes.E004",
			Message: fmt.Sprintf("The GenericRelation defines a relation with the model '%s', but that model does not have a GenericForeignKey.", target.Label()),
			Obj:     gr,
		})
	}
	return errs
}

// ValueToString serializes the related object PKs for inst as a JSON array string
// (matching Django's GenericRelation.value_to_string).
func (gr *GenericRelation) ValueToString(ctx context.Context, db *conn.DB, inst Model) (string, error) {
	if gr == nil || inst == nil || inst.ModelMeta() == nil {
		return "[]", nil
	}
	mgr, err := NewGenericRelatedManager(db, inst, gr)
	if err != nil {
		return "", err
	}
	objs, err := mgr.All().Fetch(ctx)
	if err != nil {
		return "", err
	}
	pks := make([]any, 0, len(objs))
	for _, obj := range objs {
		pks = append(pks, obj.PK())
	}
	b, err := json.Marshal(pks)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckContentTypeModelNameLengths checks that all registered model names are <= 100 characters
// (matching django.contrib.contenttypes.checks.check_model_name_lengths).
func CheckContentTypeModelNameLengths(metas []*ModelMeta) []CheckMessage {
	var errs []CheckMessage
	for _, m := range metas {
		if m != nil && len(m.ModelName) > 100 {
			errs = append(errs, CheckMessage{
				ID:      "contenttypes.E005",
				Message: fmt.Sprintf("Model names must be at most 100 characters (got %d).", len(m.ModelName)),
				Obj:     m,
			})
		}
	}
	return errs
}

// RemoveStaleContentTypes deletes ContentType records whose models are no longer registered in reg.
// If includeStaleApps is false, only apps listed in installedApps are pruned.
func RemoveStaleContentTypes(ctx context.Context, db *conn.DB, reg *Registry, includeStaleApps bool, installedApps map[string]bool) (int64, error) {
	if reg == nil {
		reg = DefaultRegistry
	}
	allCTs, err := ContentTypeObjects(db).All().Fetch(ctx)
	if err != nil {
		return 0, err
	}
	var toDelete []Model
	for _, ct := range allCTs {
		if !includeStaleApps && len(installedApps) > 0 && !installedApps[ct.AppLabel] {
			continue
		}
		if reg != nil {
			if _, ok := reg.GetModel(ct.AppLabel, ct.Model); ok {
				continue
			}
		}
		toDelete = append(toDelete, ct)
	}
	if len(toDelete) == 0 {
		return 0, nil
	}
	deleted, _, err := DeleteWithOptions(ctx, db, toDelete)
	return deleted, err
}

// RenameContentType renames an existing ContentType (appLabel, oldModel) -> (appLabel, newModel),
// ignoring missing or conflicting targets cleanly (matching Django's RenameContentType).
func RenameContentType(ctx context.Context, db *conn.DB, appLabel, oldModel, newModel string) error {
	ct, err := ContentTypeObjects(db).Filter(KV{"app_label": appLabel, "model": oldModel}).First(ctx)
	if err != nil {
		return err
	}
	if ct == nil {
		return nil
	}
	conflict, err := ContentTypeObjects(db).Filter(KV{"app_label": appLabel, "model": newModel}).Exists(ctx)
	if err != nil {
		return err
	}
	if conflict {
		return nil
	}
	_, err = ContentTypeObjects(db).Filter(KV{"id": ct.ID}).Update(ctx, KV{"model": newModel})
	return err
}

// GetPrefetchQuerySets validates querysets length for GenericRelation prefetching.
func (m *GenericRelatedObjectManager) GetPrefetchQuerySets(ctx context.Context, instances []Model, querysets ...AnyQuerySet) ([]Model, error) {
	if len(querysets) != 1 {
		return nil, dberr.NewFieldError("querysets argument of get_prefetch_querysets() should have a length of 1.", nil)
	}
	return querysets[0].toModelQS().Fetch(ctx)
}
