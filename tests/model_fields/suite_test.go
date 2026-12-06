package model_fields

import (
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func shouldIncludeModel(b backend.Backend, m *orm.ModelMeta) bool {
	if m.AppLabel != "model_fields" && m.AppLabel != "contenttypes" {
		return false
	}
	for _, f := range m.LocalFields {
		if gf, ok := f.(*orm.GeneratedField); ok {
			if !b.Features().SupportsGeneratedColumns() {
				return false
			}
			if gf.DBPersist && !b.Features().SupportsStoredGeneratedColumns() {
				return false
			}
			if !gf.DBPersist && !b.Features().SupportsVirtualGeneratedColumns() {
				return false
			}
		}
		if f.InternalType() == "JSONField" && !b.Features().SupportsJSONField() {
			return false
		}
	}
	return true
}

func newModelFieldsSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	return ormtest.NewSuite(t, ormtest.Config{
		Registry:    orm.DefaultRegistry,
		ModelFilter: shouldIncludeModel,
	})
}
