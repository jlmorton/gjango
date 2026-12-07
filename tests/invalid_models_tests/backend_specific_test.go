package invalid_models_tests

import (
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

func TestBackendSpecificChecks(t *testing.T) {
	b := getTestBackend(t)

	t.Run("BackendSpecificChecksTests/test_check_field", func(t *testing.T) {
		customErr := orm.CheckMessage{ID: "backend.E001", Message: "an error"}

		field := orm.NewIntegerField("field")
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		validator := func(dbBackend backend.Backend, f orm.Field, m *orm.ModelMeta) []orm.CheckMessage {
			if f == field {
				return []orm.CheckMessage{customErr}
			}
			return nil
		}
		allowDefaultOnly := func(alias string, m *orm.ModelMeta) bool {
			return alias == "default"
		}

		got := orm.CheckField(
			field,
			model,
			reg,
			b,
			orm.WithCheckDatabase("default", b),
			orm.WithCheckDatabase("other", b),
			orm.WithCheckAllowMigrate(allowDefaultOnly),
			orm.WithCheckFieldValidator(validator),
		)
		assertChecksEqual(t, got, []orm.CheckMessage{customErr})
	})
}
