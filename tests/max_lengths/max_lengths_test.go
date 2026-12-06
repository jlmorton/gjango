package max_lengths

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func verifyMaxLength(t *testing.T, meta *orm.ModelMeta, fieldName string, want int) {
	t.Helper()
	f, err := meta.GetField(fieldName)
	ormtest.AssertNoError(t, err)
	spec, err := f.ColumnSpec(nil, nil)
	ormtest.AssertNoError(t, err)
	if spec.MaxLength != want {
		t.Fatalf("%s.%s max_length = %d, want %d", meta.ObjectName, fieldName, spec.MaxLength, want)
	}
}

// TestMaxLengths ports Django's max_lengths.tests suite (3 tests).
func TestMaxLengths(t *testing.T) {
	t.Run("MaxLengthArgumentsTests/test_default_max_lengths", func(t *testing.T) {
		verifyMaxLength(t, PersonWithDefaultMaxLengthsMeta, "email", 254)
		verifyMaxLength(t, PersonWithDefaultMaxLengthsMeta, "vcard", 100)
		verifyMaxLength(t, PersonWithDefaultMaxLengthsMeta, "homepage", 200)
		verifyMaxLength(t, PersonWithDefaultMaxLengthsMeta, "avatar", 100)

		// Also verify orm scalar constructors default max_length values.
		if got := orm.NewEmailField("email").MaxLength; got != 254 {
			t.Fatalf("NewEmailField.MaxLength = %d, want 254", got)
		}
		if got := orm.NewFileField("vcard").MaxLength; got != 100 {
			t.Fatalf("NewFileField.MaxLength = %d, want 100", got)
		}
		if got := orm.NewURLField("homepage").MaxLength; got != 200 {
			t.Fatalf("NewURLField.MaxLength = %d, want 200", got)
		}
		if got := orm.NewFilePathField("avatar").MaxLength; got != 100 {
			t.Fatalf("NewFilePathField.MaxLength = %d, want 100", got)
		}
	})

	t.Run("MaxLengthArgumentsTests/test_custom_max_lengths", func(t *testing.T) {
		verifyMaxLength(t, PersonWithCustomMaxLengthsMeta, "email", 250)
		verifyMaxLength(t, PersonWithCustomMaxLengthsMeta, "vcard", 250)
		verifyMaxLength(t, PersonWithCustomMaxLengthsMeta, "homepage", 250)
		verifyMaxLength(t, PersonWithCustomMaxLengthsMeta, "avatar", 250)
	})

	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	tc := suite.TestCase(t)

	tc.RunCtx("MaxLengthORMTests/test_custom_max_lengths", func(t *testing.T, ctx context.Context, db *conn.DB) {
		baseArgs := orm.KV{
			"email":    "someone@example.com",
			"vcard":    "vcard",
			"homepage": "http://example.com/",
			"avatar":   "me.jpg",
		}
		longVal := strings.Repeat("X", 250)
		for _, field := range []string{"email", "vcard", "homepage", "avatar"} {
			args := orm.KV{}
			for k, v := range baseArgs {
				args[k] = v
			}
			args[field] = longVal
			p, err := PersonWithCustomMaxLengthsObjects(db).Create(ctx, args)
			ormtest.AssertNoError(t, err)
			got, err := p.GetFieldValue(field)
			ormtest.AssertNoError(t, err)
			if got != longVal {
				t.Fatalf("field %q = %q (len %d), want len 250", field, got, len(got.(string)))
			}
		}
	})
}
