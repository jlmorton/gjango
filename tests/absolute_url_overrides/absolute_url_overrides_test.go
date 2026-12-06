package absolute_url_overrides

import (
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/orm"
)

func createTestModel(name string, fn func(orm.Model) string) (*orm.ModelMeta, orm.Model) {
	meta := &orm.ModelMeta{
		AppLabel:   "absolute_url_overrides",
		ModelName:  name,
		ObjectName: name,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
		AbsoluteURLFunc: fn,
	}
	meta.Normalize()
	obj := orm.NewDynamicModel(meta)
	_ = obj.SetPK(int64(1))
	_ = obj.SetFieldValue("name", "Foo")
	return meta, obj
}

func TestAbsoluteUrlOverrideTests(t *testing.T) {
	t.Run("AbsoluteUrlOverrideTests/test_get_absolute_url", func(t *testing.T) {
		_, obj := createTestModel("testa", func(o orm.Model) string {
			return fmt.Sprintf("/test-a/%v/", o.PK())
		})
		url, ok := orm.GetAbsoluteURL(obj, nil)
		if !ok || url != "/test-a/1/" {
			t.Fatalf("GetAbsoluteURL = (%q, %v), want (/test-a/1/, true)", url, ok)
		}
	})

	t.Run("AbsoluteUrlOverrideTests/test_override_get_absolute_url", func(t *testing.T) {
		_, obj := createTestModel("testb", func(o orm.Model) string {
			return fmt.Sprintf("/test-b/%v/", o.PK())
		})
		overrides := map[string]func(orm.Model) string{
			"absolute_url_overrides.testb": func(o orm.Model) string {
				return fmt.Sprintf("/overridden-test-b/%v/", o.PK())
			},
		}
		url, ok := orm.GetAbsoluteURL(obj, overrides)
		if !ok || url != "/overridden-test-b/1/" {
			t.Fatalf("GetAbsoluteURL = (%q, %v), want (/overridden-test-b/1/, true)", url, ok)
		}
	})

	t.Run("AbsoluteUrlOverrideTests/test_insert_get_absolute_url", func(t *testing.T) {
		_, obj := createTestModel("testc", nil)
		overrides := map[string]func(orm.Model) string{
			"absolute_url_overrides.testc": func(o orm.Model) string {
				return fmt.Sprintf("/test-c/%v/", o.PK())
			},
		}
		url, ok := orm.GetAbsoluteURL(obj, overrides)
		if !ok || url != "/test-c/1/" {
			t.Fatalf("GetAbsoluteURL = (%q, %v), want (/test-c/1/, true)", url, ok)
		}
	})
}
