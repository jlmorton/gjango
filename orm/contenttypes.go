package orm

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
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

// GetOrCreateContentTypeForModel fetches or creates the ContentType row for meta.
func GetOrCreateContentTypeForModel(ctx context.Context, db *conn.DB, meta *ModelMeta) (*ContentType, error) {
	if meta == nil {
		return nil, dberr.NewFieldError("GetOrCreateContentTypeForModel: meta must not be nil", nil)
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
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

// GenericRelation represents django.contrib.contenttypes.fields.GenericRelation.
type GenericRelation struct {
	Name                 string
	TargetModel          string
	TargetMeta           *ModelMeta
	ContentTypeFieldName string
	ObjectIDFieldName    string
	ForConcreteModel     bool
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
