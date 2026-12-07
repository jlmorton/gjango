package invalid_models_tests

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
)

func TestDeprecatedFields(t *testing.T) {
	b := getTestBackend(t)

	t.Run("DeprecatedFieldsTests/test_IPAddressField_deprecated", func(t *testing.T) {
		ip := orm.NewIPAddressField("ip")
		model := makeModel("IPAddressModel", ip)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.E900", "IPAddressField has been removed except for support in historical migrations.", ip, "Use GenericIPAddressField instead."),
		})
	})

	t.Run("DeprecatedFieldsTests/test_CommaSeparatedIntegerField_deprecated", func(t *testing.T) {
		csi := orm.NewCommaSeparatedIntegerField("csi", orm.WithMaxLength(64))
		model := makeModel("CommaSeparatedIntegerModel", csi)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.E901", "CommaSeparatedIntegerField is removed except for support in historical migrations.", csi, "Use CharField(validators=[validate_comma_separated_integer_list]) instead."),
		})
	})

	t.Run("DeprecatedFieldsTests/test_nullbooleanfield_deprecated", func(t *testing.T) {
		nb := orm.NewNullBooleanField("nb")
		model := makeModel("NullBooleanFieldModel", nb)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.E903", "NullBooleanField is removed except for support in historical migrations.", nb, "Use BooleanField(null=True, blank=True) instead."),
		})
	})

	t.Run("DeprecatedFieldsTests/test_postgres_jsonfield_deprecated", func(t *testing.T) {
		if b.Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL")
		}
		fld := orm.NewPostgresJSONField("field")
		model := makeModel("PostgresJSONFieldModel", fld)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.E904", "django.contrib.postgres.fields.JSONField is removed except for support in historical migrations.", fld, "Use django.db.models.JSONField instead."),
		})
	})

	t.Run("DeprecatedFieldsTests/test_postgres_ci_fields_deprecated", func(t *testing.T) {
		if b.Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL")
		}
		ciChar := orm.NewCICharField("ci_char", orm.WithMaxLength(255))
		ciEmail := orm.NewCIEmailField("ci_email")
		ciText := orm.NewCITextField("ci_text")
		arrCIText := orm.NewArrayField("array_ci_text", orm.NewCITextField("array_ci_text"))
		model := makeModel("PostgresCIFieldsModel", ciChar, ciEmail, ciText, arrCIText)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.E905", "django.contrib.postgres.fields.CICharField is removed except for support in historical migrations.", ciChar, `Use CharField(db_collation="…") with a case-insensitive non-deterministic collation instead.`),
			errMsg("fields.E906", "django.contrib.postgres.fields.CIEmailField is removed except for support in historical migrations.", ciEmail, `Use EmailField(db_collation="…") with a case-insensitive non-deterministic collation instead.`),
			errMsg("fields.E907", "django.contrib.postgres.fields.CITextField is removed except for support in historical migrations.", ciText, `Use TextField(db_collation="…") with a case-insensitive non-deterministic collation instead.`),
			errMsg("postgres.E001", "Base field for array has errors:\n    django.contrib.postgres.fields.CITextField is removed except for support in historical migrations. (fields.E907)", arrCIText),
		})
	})
}
