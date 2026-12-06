package field_subclassing

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// CustomTypedField mirrors field_subclassing.fields.CustomTypedField.
type CustomTypedField struct {
	*orm.TextField
}

func NewCustomTypedField(name string, opts ...orm.FieldOption) *CustomTypedField {
	return &CustomTypedField{TextField: orm.NewTextField(name, opts...)}
}

func (f *CustomTypedField) DBType(_ backend.Backend) string {
	return "custom_field"
}

func (f *CustomTypedField) Clone() orm.Field {
	return &CustomTypedField{TextField: f.TextField.Clone().(*orm.TextField)}
}

// CustomDescriptorField mirrors field_subclassing.fields.CustomDescriptorField + CustomDeferredAttribute.
type CustomDescriptorField struct {
	*orm.CharField
}

func NewCustomDescriptorField(name string, opts ...orm.FieldOption) *CustomDescriptorField {
	return &CustomDescriptorField{CharField: orm.NewCharField(name, opts...)}
}

func (f *CustomDescriptorField) Get(m *CustomDescriptorModel) string {
	m.nameGetCount++
	return m.name
}

func (f *CustomDescriptorField) Set(m *CustomDescriptorModel, val string) {
	m.nameSetCount++
	m.name = val
}

type CustomDescriptorModel struct {
	orm.BaseModel
	desc         *CustomDescriptorField
	name         string
	nameGetCount int
	nameSetCount int
}

func NewCustomDescriptorModel(desc *CustomDescriptorField) *CustomDescriptorModel {
	m := &CustomDescriptorModel{desc: desc}
	m.State().Adding = true
	// Default value is set via descriptor in model constructor.
	desc.Set(m, "")
	return m
}

func (m *CustomDescriptorModel) Name() string        { return m.desc.Get(m) }
func (m *CustomDescriptorModel) SetName(val string)  { m.desc.Set(m, val) }
func (m *CustomDescriptorModel) ModelMeta() *orm.ModelMeta { return nil }
func (m *CustomDescriptorModel) PK() any             { return nil }
func (m *CustomDescriptorModel) SetPK(any) error     { return nil }
func (m *CustomDescriptorModel) GetFieldValue(att string) (any, error) {
	if att == "name" {
		return m.Name(), nil
	}
	return nil, nil
}
func (m *CustomDescriptorModel) SetFieldValue(att string, val any) error {
	if att == "name" {
		if s, ok := val.(string); ok {
			m.SetName(s)
		}
	}
	return nil
}

// TestFieldSubclassing ports Django's field_subclassing.tests suite (2 tests).
func TestFieldSubclassing(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.NewRegistry()})
	tc := suite.TestCase(t)

	tc.RunCtx("TestDbType/test_db_parameters_respects_db_type", func(t *testing.T, _ context.Context, db *conn.DB) {
		f := NewCustomTypedField("custom")
		params := orm.DBParameters(f, db.Backend())
		if params["type"] != "custom_field" {
			t.Fatalf("db_parameters['type'] = %q, want %q", params["type"], "custom_field")
		}
	})

	t.Run("DescriptorClassTest/test_descriptor_class", func(t *testing.T) {
		desc := NewCustomDescriptorField("name", orm.WithMaxLength(32))
		m := NewCustomDescriptorModel(desc)
		if m.nameGetCount != 0 {
			t.Fatalf("initial get count = %d, want 0", m.nameGetCount)
		}
		if m.nameSetCount != 1 {
			t.Fatalf("initial set count = %d, want 1", m.nameSetCount)
		}

		m.SetName("foo")
		if m.nameGetCount != 0 || m.nameSetCount != 2 {
			t.Fatalf("after SetName(foo): get=%d set=%d, want 0, 2", m.nameGetCount, m.nameSetCount)
		}
		if got := m.Name(); got != "foo" {
			t.Fatalf("Name() = %q, want %q", got, "foo")
		}
		if m.nameGetCount != 1 || m.nameSetCount != 2 {
			t.Fatalf("after Name(): get=%d set=%d, want 1, 2", m.nameGetCount, m.nameSetCount)
		}

		m.SetName("bar")
		if m.nameGetCount != 1 || m.nameSetCount != 3 {
			t.Fatalf("after SetName(bar): get=%d set=%d, want 1, 3", m.nameGetCount, m.nameSetCount)
		}
		if got := m.Name(); got != "bar" {
			t.Fatalf("Name() = %q, want %q", got, "bar")
		}
		if m.nameGetCount != 2 || m.nameSetCount != 3 {
			t.Fatalf("after second Name(): get=%d set=%d, want 2, 3", m.nameGetCount, m.nameSetCount)
		}
	})
}
