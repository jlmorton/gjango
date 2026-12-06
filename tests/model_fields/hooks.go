package model_fields

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

var defaultFooPK atomic.Int64

// setDefaultFooPK sets the primary key returned by Bar.a's default callable (get_foo).
func setDefaultFooPK(pk int64) {
	defaultFooPK.Store(pk)
}

// String implements fmt.Stringer matching Django Foo.__str__.
func (m *Foo) String() string {
	return m.A
}

// contentTypeStub provides the minimal contenttypes.ContentType model referenced by AllFieldsModel.
type contentTypeStub struct {
	orm.BaseModel
	ID       int64
	AppLabel string
	Model    string
}

func (m *contentTypeStub) ModelMeta() *orm.ModelMeta { return contentTypeStubMeta }
func (m *contentTypeStub) PK() any                  { return m.ID }
func (m *contentTypeStub) SetPK(val any) error {
	switch v := val.(type) {
	case int64:
		m.ID = v
	case int:
		m.ID = int64(v)
	}
	return nil
}
func (m *contentTypeStub) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "app_label":
		return m.AppLabel, nil
	case "model":
		return m.Model, nil
	}
	return nil, fmt.Errorf("unknown field %s", attname)
}
func (m *contentTypeStub) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		return m.SetPK(val)
	case "app_label":
		m.AppLabel, _ = val.(string)
		return nil
	case "model":
		m.Model, _ = val.(string)
		return nil
	}
	return fmt.Errorf("unknown field %s", attname)
}

var contentTypeStubMeta = &orm.ModelMeta{
	AppLabel:   "contenttypes",
	ModelName:  "contenttype",
	ObjectName: "ContentType",
	DBTable:    "django_content_type",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("app_label", orm.WithMaxLength(100)),
		orm.NewCharField("model", orm.WithMaxLength(100)),
	},
	New: func() orm.Model { return &contentTypeStub{} },
}

func lookupField(meta *orm.ModelMeta, name string) orm.Field {
	if f, err := meta.GetField(name); err == nil {
		return f
	}
	for _, f := range meta.LocalFields {
		if f.Name() == name {
			return f
		}
	}
	return nil
}

func init() {
	if _, ok := orm.DefaultRegistry.GetModel("contenttypes", "contenttype"); !ok {
		_ = orm.DefaultRegistry.Register(contentTypeStubMeta)
	}

	orm.RegisterDefault("model_fields.Bar", "a", func() any {
		return defaultFooPK.Load()
	})

	// Mark explicitly-empty choices fields so BaseField.HasChoices matches Django.
	for _, fname := range []string{"empty_choices", "empty_choices_bool", "empty_choices_text"} {
		if f := lookupField(ChoicefulMeta, fname); f != nil {
			if bf := orm.GetFieldBase(f); bf != nil {
				bf.HasChoices = true
			}
		}
	}
	if f := lookupField(WhizIterEmptyMeta, "c"); f != nil {
		if bf := orm.GetFieldBase(f); bf != nil {
			bf.HasChoices = true
		}
	}

	// Set verbose names for VerboseNameField as defined in Django's models.py.
	if f := lookupField(VerboseNameFieldMeta, "id"); f != nil {
		if bf := orm.GetFieldBase(f); bf != nil {
			bf.VerboseName = "verbose pk"
		}
	}
	for i := 1; i <= 21; i++ {
		name := fmt.Sprintf("field%d", i)
		if f := lookupField(VerboseNameFieldMeta, name); f != nil {
			if bf := orm.GetFieldBase(f); bf != nil {
				bf.VerboseName = fmt.Sprintf("verbose %s", name)
			}
		}
	}

	// Provide structured Q check constraint matching models.py Q(a__gt=0) for FullClean validation.
	GeneratedModelCheckConstraintMeta.Constraints = []orm.ConstraintDef{
		orm.CheckConstraint("Generated model check constraint a > 0", orm.Q(orm.KV{"a__gt": 0})),
	}
	GeneratedModelCheckConstraintVirtualMeta.Constraints = []orm.ConstraintDef{
		orm.CheckConstraint("Generated model check constraint a > 0", orm.Q(orm.KV{"a__gt": 0})),
	}

	if ff, ok := lookupField(DocumentMeta, "myfile").(*orm.FileField); ok {
		ff.UploadTo = "unused"
	}

	if jf, ok := lookupField(NullableJSONModelMeta, "value_custom").(*orm.JSONField); ok {
		jf.EncoderName = "DjangoJSONEncoder"
		jf.Encoder = djangoJSONEncoder
		jf.DecoderName = "CustomJSONDecoder"
		jf.Decoder = customJSONDecoder
	}

	if jf, ok := lookupField(CustomSerializationJSONModelMeta, "json_field").(*orm.JSONField); ok {
		wrapped := &stringifiedJSONField{JSONField: jf}
		for i, f := range CustomSerializationJSONModelMeta.LocalFields {
			if f == jf {
				CustomSerializationJSONModelMeta.LocalFields[i] = wrapped
			}
		}
		for i, f := range CustomSerializationJSONModelMeta.ConcreteFields {
			if f == jf {
				CustomSerializationJSONModelMeta.ConcreteFields[i] = wrapped
			}
		}
		for i, f := range CustomSerializationJSONModelMeta.Fields {
			if f == jf {
				CustomSerializationJSONModelMeta.Fields[i] = wrapped
			}
		}
		for i, f := range CustomSerializationJSONModelMeta.LocalConcreteFields {
			if f == jf {
				CustomSerializationJSONModelMeta.LocalConcreteFields[i] = wrapped
			}
		}
	}
}

func toJSONReadyWithDjangoEncoder(v any) any {
	switch x := v.(type) {
	case types.UUID:
		return x.String()
	case *types.UUID:
		if x == nil {
			return nil
		}
		return x.String()
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = toJSONReadyWithDjangoEncoder(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = toJSONReadyWithDjangoEncoder(val)
		}
		return out
	default:
		return v
	}
}

func djangoJSONEncoder(v any) ([]byte, error) {
	ready := toJSONReadyWithDjangoEncoder(v)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ready); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func convertCustomJSONDecoded(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if rawUUID, ok := x["uuid"]; ok {
			if s, ok := rawUUID.(string); ok {
				if parsed, err := types.ParseUUID(s); err == nil {
					x["uuid"] = parsed
				}
			}
		}
		for k, val := range x {
			if k != "uuid" {
				x[k] = convertCustomJSONDecoded(val)
			}
		}
		return x
	case []any:
		for i, val := range x {
			x[i] = convertCustomJSONDecoded(val)
		}
		return x
	default:
		return v
	}
}

func customJSONDecoder(data []byte) (any, error) {
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return convertCustomJSONDecoded(out), nil
}

type stringifiedJSONField struct {
	*orm.JSONField
}

func (f *stringifiedJSONField) Clone() orm.Field {
	return &stringifiedJSONField{JSONField: f.JSONField.Clone().(*orm.JSONField)}
}

func (f *stringifiedJSONField) GetPrepValue(val any) (any, error) {
	u, isNil, err := orm.UnwrapValue(val)
	if err != nil {
		return nil, err
	}
	if isNil {
		return "null", nil
	}
	b, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (f *stringifiedJSONField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if !prepared {
		p, err := f.GetPrepValue(val)
		if err != nil {
			return nil, err
		}
		val = p
	}
	return f.JSONField.GetDBPrepValue(val, b, false)
}

func (f *stringifiedJSONField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if _, ok := val.(orm.Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
