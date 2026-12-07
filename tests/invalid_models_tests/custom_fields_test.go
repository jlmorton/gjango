package invalid_models_tests

import (
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

type noColumnAutoField struct {
	*orm.AutoField
}

func (f *noColumnAutoField) DBType(_ backend.Backend) string {
	// Empty string indicates not to create a column in the database.
	return ""
}

func (f *noColumnAutoField) Clone() orm.Field {
	return &noColumnAutoField{AutoField: f.AutoField.Clone().(*orm.AutoField)}
}

func TestCustomFields(t *testing.T) {
	b := getTestBackend(t)

	t.Run("CustomFieldTest/test_none_column", func(t *testing.T) {
		field := &noColumnAutoField{
			AutoField: orm.NewAutoField("field", orm.WithPrimaryKey(), orm.WithColumn("other_field")),
		}
		other := orm.NewIntegerField("other_field")
		model := makeModel("Model", field, other)
		reg := registerAll(t, model)

		got := orm.CheckField(field, model, reg, b)
		assertChecksEqual(t, got, nil)
	})
}
