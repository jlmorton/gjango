package orm

import (
	"context"
	"fmt"
	"strings"
	"sync"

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
