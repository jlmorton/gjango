package invalid_models_tests

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/mysql"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func getTestBackend(t testing.TB) backend.Backend {
	t.Helper()
	switch strings.ToLower(strings.TrimSpace(os.Getenv(ormtest.EnvBackend))) {
	case "postgresql", "postgres":
		return postgresql.New()
	case "mysql":
		return mysql.New()
	default:
		return sqlite3.New()
	}
}

func makeModel(name string, fields ...orm.Field) *orm.ModelMeta {
	return makeModelWithApp("invalid_models_tests", name, fields...)
}

func makeModelWithApp(appLabel, name string, fields ...orm.Field) *orm.ModelMeta {
	var localFields []orm.Field
	var m2mFields []*orm.ManyToManyField
	hasPK := false
	hasID := false
	for _, f := range fields {
		if f == nil {
			continue
		}
		if f.IsPrimaryKey() {
			hasPK = true
		}
		if f.Name() == "id" {
			hasID = true
		}
		if m2m, ok := f.(*orm.ManyToManyField); ok {
			m2mFields = append(m2mFields, m2m)
		} else {
			localFields = append(localFields, f)
		}
	}
	if !hasPK && !hasID {
		autoPK := orm.NewBigAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated())
		localFields = append([]orm.Field{autoPK}, localFields...)
	}
	m := &orm.ModelMeta{
		AppLabel:    appLabel,
		ModelName:   strings.ToLower(name),
		ObjectName:  name,
		LocalFields: localFields,
		ManyToMany:  m2mFields,
	}
	m.Normalize()
	if !hasPK && hasID {
		// Mirror Django: if user defined non-PK `id`, meta.PK still points to an auto id so E004 triggers.
		m.PK = orm.NewBigAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated())
	}
	return m
}

func makeAbstractModel(name string, fields ...orm.Field) *orm.ModelMeta {
	var localFields []orm.Field
	var m2mFields []*orm.ManyToManyField
	for _, f := range fields {
		if f == nil {
			continue
		}
		if m2m, ok := f.(*orm.ManyToManyField); ok {
			m2mFields = append(m2mFields, m2m)
		} else {
			localFields = append(localFields, f)
		}
	}
	m := &orm.ModelMeta{
		AppLabel:    "invalid_models_tests",
		ModelName:   strings.ToLower(name),
		ObjectName:  name,
		Abstract:    true,
		LocalFields: localFields,
		ManyToMany:  m2mFields,
	}
	m.Normalize()
	return m
}

func registerAll(t testing.TB, models ...*orm.ModelMeta) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	if err := reg.Register(models...); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	return reg
}

func registerAndFinalize(t testing.TB, models ...*orm.ModelMeta) *orm.Registry {
	t.Helper()
	reg := registerAll(t, models...)
	if err := reg.Finalize(); err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}
	return reg
}

func mustField(t testing.TB, m *orm.ModelMeta, name string) orm.Field {
	t.Helper()
	f, err := m.GetField(name)
	if err != nil {
		t.Fatalf("GetField(%q) failed on %s: %v", name, m.ObjectName, err)
	}
	return f
}

func errMsg(id, msg string, obj any, hint ...string) orm.CheckMessage {
	var h string
	if len(hint) > 0 {
		h = hint[0]
	}
	return orm.CheckMessage{
		ID:      id,
		Message: msg,
		Hint:    h,
		Obj:     obj,
	}
}

func checkMsgEqual(a, b orm.CheckMessage) bool {
	if a.ID != b.ID || a.Message != b.Message || a.Hint != b.Hint {
		return false
	}
	if a.IsWarning() != b.IsWarning() {
		return false
	}
	if a.Obj == nil && b.Obj == nil {
		return true
	}
	if a.Obj == nil || b.Obj == nil {
		return false
	}
	return reflect.DeepEqual(a.Obj, b.Obj)
}

func formatCheckMsgs(msgs []orm.CheckMessage) string {
	if len(msgs) == 0 {
		return "[]"
	}
	var parts []string
	for _, m := range msgs {
		kind := "Error"
		if m.IsWarning() {
			kind = "Warning"
		}
		parts = append(parts, fmt.Sprintf("%s(id=%q, msg=%q, hint=%q, obj=%T)", kind, m.ID, m.Message, m.Hint, m.Obj))
	}
	return "[\n  " + strings.Join(parts, ",\n  ") + "\n]"
}

func assertChecksEqual(t testing.TB, got, want []orm.CheckMessage) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("check count mismatch: got %d %s, want %d %s", len(got), formatCheckMsgs(got), len(want), formatCheckMsgs(want))
	}
	for i := range got {
		if !checkMsgEqual(got[i], want[i]) {
			t.Fatalf("check mismatch at index %d:\n  got:  %+v\n  want: %+v\nall got: %s\nall want: %s",
				i, got[i], want[i], formatCheckMsgs(got), formatCheckMsgs(want))
		}
	}
}

func assertChecksEqualUnordered(t testing.TB, got, want []orm.CheckMessage) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("check count mismatch: got %d %s, want %d %s", len(got), formatCheckMsgs(got), len(want), formatCheckMsgs(want))
	}
	used := make([]bool, len(want))
	for _, g := range got {
		matched := false
		for j, w := range want {
			if !used[j] && checkMsgEqual(g, w) {
				used[j] = true
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("unexpected check message: %+v\nall got: %s\nall want: %s", g, formatCheckMsgs(got), formatCheckMsgs(want))
		}
	}
}

// stubBackend wraps a base backend while overriding selected feature/ops flags for isolated tests.
type stubFeatures struct {
	backend.Features
	unlimitedCharField *bool
	exprDefaults       *bool
	emptyStringsAsNull *bool
	indexOnTextField   *bool
	jsonField          *bool
}

func (s stubFeatures) SupportsUnlimitedCharField() bool {
	if s.unlimitedCharField != nil {
		return *s.unlimitedCharField
	}
	return s.Features.SupportsUnlimitedCharField()
}
func (s stubFeatures) SupportsExpressionDefaults() bool {
	if s.exprDefaults != nil {
		return *s.exprDefaults
	}
	return s.Features.SupportsExpressionDefaults()
}
func (s stubFeatures) InterpretsEmptyStringsAsNulls() bool {
	if s.emptyStringsAsNull != nil {
		return *s.emptyStringsAsNull
	}
	return s.Features.InterpretsEmptyStringsAsNulls()
}
func (s stubFeatures) SupportsIndexOnTextField() bool {
	if s.indexOnTextField != nil {
		return *s.indexOnTextField
	}
	return s.Features.SupportsIndexOnTextField()
}
func (s stubFeatures) SupportsJSONField() bool {
	if s.jsonField != nil {
		return *s.jsonField
	}
	return s.Features.SupportsJSONField()
}

type stubBackend struct {
	backend.Backend
	features backend.Features
}

func (s stubBackend) Features() backend.Features {
	return s.features
}

func boolPtr(b bool) *bool { return &b }
