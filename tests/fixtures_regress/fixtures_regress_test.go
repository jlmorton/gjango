package fixtures_regress

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// AuthUser mirrors django.contrib.auth.models.User for Stuff.owner FK.
type AuthUser struct {
	orm.BaseModel
	ID       int64
	Username string
}

var AuthUserMeta = &orm.ModelMeta{
	AppLabel:   "auth",
	ModelName:  "user",
	ObjectName: "User",
	DBTable:    "auth_user",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("username", orm.WithMaxLength(150), orm.WithUnique()),
	},
	New: func() orm.Model {
		m := &AuthUser{}
		m.State().Adding = true
		return m
	},
}

func (m *AuthUser) ModelMeta() *orm.ModelMeta { return AuthUserMeta }
func (m *AuthUser) PK() any               { return m.ID }
func (m *AuthUser) SetPK(val any) error   { return m.SetFieldValue("id", val) }
func (m *AuthUser) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "username":
		return m.Username, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}
func (m *AuthUser) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			m.ID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		m.ID = v
		return nil
	case "username":
		if val == nil {
			m.Username = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.Username = v
		return nil
	}
	return dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}

// NaturalKey implementations matching tests/fixtures_regress/models.py.
func (m *Store) NaturalKey() ([]any, error)               { return []any{m.Name}, nil }
func (m *Person) NaturalKey() ([]any, error)              { return []any{m.Name}, nil }
func (m *NKChild) NaturalKey() ([]any, error)             { return []any{m.Data}, nil }
func (m *Circle1) NaturalKey() ([]any, error)             { return []any{m.Name}, nil }
func (m *Circle2) NaturalKey() ([]any, error)             { return []any{m.Name}, nil }
func (m *Circle3) NaturalKey() ([]any, error)             { return []any{m.Name}, nil }
func (m *Circle4) NaturalKey() ([]any, error)             { return []any{m.Name}, nil }
func (m *Circle5) NaturalKey() ([]any, error)             { return []any{m.Name}, nil }
func (m *Circle6) NaturalKey() ([]any, error)             { return []any{m.Name}, nil }
func (m *ExternalDependency) NaturalKey() ([]any, error)  { return []any{m.Name}, nil }
func (m *M2MSimpleA) NaturalKey() ([]any, error)          { return []any{m.Data}, nil }
func (m *M2MSimpleB) NaturalKey() ([]any, error)          { return []any{m.Data}, nil }
func (m *M2MSimpleCircularA) NaturalKey() ([]any, error)  { return []any{m.Data}, nil }
func (m *M2MSimpleCircularB) NaturalKey() ([]any, error)  { return []any{m.Data}, nil }
func (m *M2MComplexA) NaturalKey() ([]any, error)         { return []any{m.Data}, nil }
func (m *M2MComplexB) NaturalKey() ([]any, error)         { return []any{m.Data}, nil }
func (m *M2MThroughAB) NaturalKey() ([]any, error)        { return []any{m.Data}, nil }
func (m *M2MComplexCircular1A) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MComplexCircular1B) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MComplexCircular1C) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MCircular1ThroughAB) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MCircular1ThroughBC) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MCircular1ThroughCA) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MComplexCircular2A) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MComplexCircular2B) NaturalKey() ([]any, error) { return []any{m.Data}, nil }
func (m *M2MCircular2ThroughAB) NaturalKey() ([]any, error) { return []any{m.Data}, nil }

func (m *NaturalKeyWithFKDependency) NaturalKeyWithDB(ctx context.Context, db *conn.DB) ([]any, error) {
	a, err := m.Author(ctx, db)
	if err != nil {
		return nil, err
	}
	return []any{m.Name, a.Name}, nil
}

func setupFixturesRegressMetas() {
	StoreMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		return StoreObjects(db).Get(ctx, orm.KV{"name": args[0]})
	}
	PersonMeta.NaturalKeyDependencies = []string{"fixtures_regress.store"}
	PersonMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		return PersonObjects(db).Get(ctx, orm.KV{"name": args[0]})
	}
	NaturalKeyWithFKDependencyMeta.NaturalKeyDependencies = []string{"fixtures_regress.Person"}
	NaturalKeyWithFKDependencyMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("expected 2 args, got %d", len(args))
		}
		return NaturalKeyWithFKDependencyObjects(db).Get(ctx, orm.KV{"name": args[0], "author__name": args[1]})
	}
	NKChildMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		return NKChildObjects(db).Get(ctx, orm.KV{"data": args[0]})
	}
	Circle1Meta.NaturalKeyDependencies = []string{"fixtures_regress.circle2"}
	Circle2Meta.NaturalKeyDependencies = []string{"fixtures_regress.circle1"}
	Circle3Meta.NaturalKeyDependencies = []string{"fixtures_regress.circle3"}
	Circle4Meta.NaturalKeyDependencies = []string{"fixtures_regress.circle5"}
	Circle5Meta.NaturalKeyDependencies = []string{"fixtures_regress.circle6"}
	Circle6Meta.NaturalKeyDependencies = []string{"fixtures_regress.circle4"}
	ExternalDependencyMeta.NaturalKeyDependencies = []string{"fixtures_regress.book"}
	M2MComplexCircular2BMeta.NaturalKeyDependencies = []string{"fixtures_regress.M2MComplexCircular2A"}

	M2MSimpleAMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		return M2MSimpleAObjects(db).Get(ctx, orm.KV{"data": args[0]})
	}
	M2MSimpleBMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		return M2MSimpleBObjects(db).Get(ctx, orm.KV{"data": args[0]})
	}
}

func newFixturesRegressRegistry() (*orm.Registry, error) {
	setupFixturesRegressMetas()
	reg := orm.NewRegistry()
	if err := reg.Register(AuthUserMeta); err != nil {
		return nil, err
	}
	if err := RegisterModels(reg); err != nil {
		return nil, err
	}
	return reg, nil
}

func assertJSONEqual(t *testing.T, gotStr, wantStr string) {
	t.Helper()
	dec1 := json.NewDecoder(strings.NewReader(gotStr))
	dec1.UseNumber()
	var got any
	if err := dec1.Decode(&got); err != nil {
		t.Fatalf("invalid got JSON: %v\nraw: %s", err, gotStr)
	}
	dec2 := json.NewDecoder(strings.NewReader(wantStr))
	dec2.UseNumber()
	var want any
	if err := dec2.Decode(&want); err != nil {
		t.Fatalf("invalid want JSON: %v\nraw: %s", err, wantStr)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON mismatch:\ngot:  %s\nwant: %s", gotStr, wantStr)
	}
}

func TestFixturesRegress(t *testing.T) {
	reg, err := newFixturesRegressRegistry()
	if err != nil {
		t.Fatalf("newFixturesRegressRegistry: %v", err)
	}
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: reg})

	otherReg, err := newFixturesRegressRegistry()
	if err != nil {
		t.Fatalf("newFixturesRegressRegistry(other): %v", err)
	}
	otherSuite := ormtest.NewSuite(t, ormtest.Config{Registry: otherReg, Alias: "other"})

	appDirs := map[string]string{
		"fixtures_regress": filepath.Join(".", "fixtures"),
	}

	load := func(t *testing.T, tc *ormtest.TestCase, labels ...string) (*orm.LoadDataResult, error) {
		t.Helper()
		return orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  labels,
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
	}

	// =========================================================================
	// TestFixtures (36)
	// =========================================================================

	suite.RunTestCase("TestFixtures/test_duplicate_pk", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "sequence")
		ormtest.AssertNoError(t, err)
		animal := NewAnimal()
		animal.Name = "Platypus"
		animal.LatinName = "Ornithorhynchus anatinus"
		animal.Count = 2
		animal.Weight = 2.2
		ormtest.AssertNoError(t, animal.Save(tc.Ctx(), tc.DB()))
		if animal.ID <= 1 {
			t.Fatalf("expected animal.ID > 1 after sequence reset, got %d", animal.ID)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_not_found_fields_not_ignore", func(t *testing.T, tc *ormtest.TestCase) {
		for _, ff := range []string{"sequence_extra", "sequence_extra_jsonl"} {
			_, err := load(t, tc, ff)
			if !errors.Is(err, dberr.ErrDeserialization) {
				t.Fatalf("fixture %s: expected DeserializationError, got %v", ff, err)
			}
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_not_found_fields_ignore", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:          suite.Registry(),
			FixtureLabels:     []string{"sequence_extra"},
			AppFixtureDirs:    appDirs,
			IgnoreNonexistent: true,
			Verbosity:         0,
			VerbositySet:      true,
		})
		ormtest.AssertNoError(t, err)
		animals, err := AnimalObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(animals) != 1 || animals[0].Name != "Lion" {
			t.Fatalf("animals = %+v", animals)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_not_found_fields_ignore_xml", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:          suite.Registry(),
			FixtureLabels:     []string{"sequence_extra_xml"},
			AppFixtureDirs:    appDirs,
			IgnoreNonexistent: true,
			Verbosity:         0,
			VerbositySet:      true,
		})
		ormtest.AssertNoError(t, err)
		animals, err := AnimalObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(animals) != 1 || animals[0].Name != "Wolf" {
			t.Fatalf("animals = %+v", animals)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_not_found_fields_ignore_jsonl", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:          suite.Registry(),
			FixtureLabels:     []string{"sequence_extra_jsonl"},
			AppFixtureDirs:    appDirs,
			IgnoreNonexistent: true,
			Verbosity:         0,
			VerbositySet:      true,
		})
		ormtest.AssertNoError(t, err)
		animals, err := AnimalObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(animals) != 1 || animals[0].Name != "Eagle" {
			t.Fatalf("animals = %+v", animals)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_not_found_fields_ignore_yaml", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("No yaml library detected")
	})

	suite.RunTestCase("TestFixtures/test_loaddata_empty_lines_jsonl", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "sequence_empty_lines_jsonl.jsonl")
		ormtest.AssertNoError(t, err)
		animals, err := AnimalObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(animals) != 1 || animals[0].Name != "Eagle" {
			t.Fatalf("animals = %+v", animals)
		}
	})

	suite.RunTestCase("TestFixtures/test_pretty_print_xml", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "pretty.xml")
		ormtest.AssertNoError(t, err)
		stuffs, err := StuffObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(stuffs) != 1 || stuffs[0].Name.Valid || stuffs[0].OwnerID.Valid {
			t.Fatalf("expected nil Name and nil OwnerID, got %+v", stuffs)
		}
	})

	suite.RunTestCase("TestFixtures/test_pretty_print_xml_empty_strings", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("interprets_empty_strings_as_nulls is false on SQLite and PostgreSQL")
	})

	suite.RunTestCase("TestFixtures/test_absolute_path", func(t *testing.T, tc *ormtest.TestCase) {
		absPath, err := filepath.Abs(filepath.Join("fixtures", "absolute.json"))
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, absPath)
		ormtest.AssertNoError(t, err)
		cnt, err := AbsoluteObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 Absolute, got %d", cnt)
		}
	})

	suite.RunTestCase("TestFixtures/test_relative_path", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, filepath.Join("fixtures", "absolute.json"))
		ormtest.AssertNoError(t, err)
		cnt, err := AbsoluteObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 Absolute, got %d", cnt)
		}
	})

	suite.RunTestCase("TestFixtures/test_relative_path_in_fixture_dirs", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{filepath.Join("inner", "absolute.json")},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{"fixtures_1"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		cnt, err := AbsoluteObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 Absolute, got %d", cnt)
		}
	})

	suite.RunTestCase("TestFixtures/test_path_containing_dots", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "path.containing.dots.json")
		ormtest.AssertNoError(t, err)
		cnt, err := AbsoluteObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1 Absolute, got %d", cnt)
		}
	})

	suite.RunTestCase("TestFixtures/test_unknown_format", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "bad_fix.ture1.unkn")
		want := "Problem installing fixture 'bad_fix.ture1': unkn is not a known serialization format."
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, err)
		}
	})

	suite.RunTestCase("TestFixtures/test_unimportable_serializer", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Go does not dynamically import Python SERIALIZATION_MODULES")
	})

	suite.RunTestCase("TestFixtures/test_invalid_data", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := load(t, tc, "bad_fixture2.xml")
		ormtest.AssertNoError(t, err)
		want := "No fixture data found for 'bad_fixture2'. (File format may be invalid.)"
		if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0].Message, want) {
			t.Fatalf("expected warning %q, got %+v", want, res.Warnings)
		}
	})

	suite.RunTestCase("TestFixtures/test_invalid_data_no_ext", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := load(t, tc, "bad_fixture2")
		ormtest.AssertNoError(t, err)
		want := "No fixture data found for 'bad_fixture2'. (File format may be invalid.)"
		if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0].Message, want) {
			t.Fatalf("expected warning %q, got %+v", want, res.Warnings)
		}
	})

	suite.RunTestCase("TestFixtures/test_empty", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := load(t, tc, "empty")
		ormtest.AssertNoError(t, err)
		want := "No fixture data found for 'empty'. (File format may be invalid.)"
		if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0].Message, want) {
			t.Fatalf("expected warning %q, got %+v", want, res.Warnings)
		}
	})

	suite.RunTestCase("TestFixtures/test_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := load(t, tc, "bad_fixture2", "animal")
		ormtest.AssertNoError(t, err)
		want := "No fixture data found for 'bad_fixture2'. (File format may be invalid.)"
		if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0].Message, want) {
			t.Fatalf("expected warning %q, got %+v", want, res.Warnings)
		}
	})

	suite.RunTestCase("TestFixtures/test_pg_sequence_resetting_checks", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "model-inheritance.json")
		ormtest.AssertNoError(t, err)
		parents, err := ParentObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		children, err := ChildObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(parents) != 1 || parents[0].ID != 1 || len(children) != 1 || children[0].ParentPtrID != 1 {
			t.Fatalf("parents=%+v children=%+v", parents, children)
		}
	})

	suite.RunTestCase("TestFixtures/test_close_connection_after_loaddata", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "big-fixture.json")
		ormtest.AssertNoError(t, err)
		want := []any{int64(1), int64(2), int64(3), int64(4), int64(5), int64(6), int64(7), int64(8)}
		for pass := 0; pass < 2; pass++ {
			ids, err := ArticleObjects(tc.DB()).Exclude(orm.KV{"id": 9}).ValuesListFlat(tc.Ctx(), "id")
			ormtest.AssertNoError(t, err)
			if !reflect.DeepEqual(ids, want) {
				t.Fatalf("pass %d: ids = %v, want %v", pass, ids, want)
			}
		}
	})

	suite.RunTestCase("TestFixtures/test_field_value_coerce", func(t *testing.T, tc *ormtest.TestCase) {
		var checks []string
		const rKey = "animal_pre_save_check"
		ormtest.AssertNoError(t, orm.PreSave.Connect(rKey, func(ev orm.PreSaveEvent) (any, error) {
			if a, ok := ev.Instance.(*Animal); ok {
				cntVal, _ := a.GetFieldValue("count")
				wtVal, _ := a.GetFieldValue("weight")
				checks = append(checks, fmt.Sprintf("Count = %v (%T) Weight = %v (%T)", cntVal, cntVal, wtVal, wtVal))
			}
			return nil, nil
		}, orm.WithSender(AnimalMeta)))
		defer func() {
			_ = orm.PreSave.Disconnect(rKey, orm.WithSender(AnimalMeta))
		}()

		_, err := load(t, tc, "animal.xml")
		ormtest.AssertNoError(t, err)
		want := []string{"Count = 42 (int64) Weight = 1.2 (float64)"}
		if !slices.Equal(checks, want) {
			t.Fatalf("pre_save checks = %v, want %v", checks, want)
		}
	})

	suite.RunTestCase("TestFixtures/test_dumpdata_uses_default_manager", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "animal.xml")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "sequence.json")
		ormtest.AssertNoError(t, err)
		animal := NewAnimal()
		animal.Name = "Platypus"
		animal.LatinName = "Ornithorhynchus anatinus"
		animal.Count = 2
		animal.Weight = 2.2
		ormtest.AssertNoError(t, animal.Save(tc.Ctx(), tc.DB()))

		res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:  suite.Registry(),
			AppLabels: []string{"fixtures_regress.animal"},
			Format:    "json",
		})
		ormtest.AssertNoError(t, err)
		wantJSON := fmt.Sprintf(`[
			{"pk": 1, "model": "fixtures_regress.animal", "fields": {"count": 3, "weight": 1.2, "name": "Lion", "latin_name": "Panthera leo"}},
			{"pk": 10, "model": "fixtures_regress.animal", "fields": {"count": 42, "weight": 1.2, "name": "Emu", "latin_name": "Dromaius novaehollandiae"}},
			{"pk": %d, "model": "fixtures_regress.animal", "fields": {"count": 2, "weight": 2.2, "name": "Platypus", "latin_name": "Ornithorhynchus anatinus"}}
		]`, animal.PK())
		assertJSONEqual(t, res.Output, wantJSON)
	})

	suite.RunTestCase("TestFixtures/test_proxy_model_included", func(t *testing.T, tc *ormtest.TestCase) {
		widget, err := WidgetObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "grommet"})
		ormtest.AssertNoError(t, err)
		res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:  suite.Registry(),
			AppLabels: []string{"fixtures_regress.widget", "fixtures_regress.widgetproxy"},
			Format:    "json",
		})
		ormtest.AssertNoError(t, err)
		want := fmt.Sprintf(`[{"pk": %d, "model": "fixtures_regress.widget", "fields": {"name": "grommet"}}]`, widget.PK())
		assertJSONEqual(t, res.Output, want)
	})

	suite.RunTestCase("TestFixtures/test_loaddata_works_when_fixture_has_forward_refs", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_ref.json")
		ormtest.AssertNoError(t, err)
		books, err := BookObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		persons, err := PersonObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 1 || books[0].ID != 1 || len(persons) != 1 || persons[0].ID != 4 {
			t.Fatalf("books=%+v persons=%+v", books, persons)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_raises_error_when_fixture_has_invalid_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_ref_bad_data.json")
		if !errors.Is(err, dberr.ErrIntegrity) || !strings.Contains(err.Error(), "Problem installing fixture") {
			t.Fatalf("expected IntegrityError with 'Problem installing fixture', got %v", err)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_forward_refs_split_fixtures", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"forward_ref_1.json", "forward_ref_2.json"},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{"fixtures_1", "fixtures_2"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		books, err := BookObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		persons, err := PersonObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 1 || books[0].ID != 1 || len(persons) != 1 || persons[0].ID != 4 {
			t.Fatalf("books=%+v persons=%+v", books, persons)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_no_fixture_specified", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  nil,
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		want := "No database fixture specified. Please provide the path of at least one fixture in the command line."
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, err)
		}
	})

	suite.RunTestCase("TestFixtures/test_ticket_20820", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "special-article.json")
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("TestFixtures/test_ticket_22421", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "feature.json")
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("TestFixtures/test_loaddata_with_m2m_to_self", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "m2mtoself.json")
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("TestFixtures/test_fixture_dirs_with_duplicates", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"absolute.json"},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{"fixtures_1", "fixtures_1"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, dberr.ErrImproperlyConfigured) || !strings.Contains(err.Error(), "settings.FIXTURE_DIRS contains duplicates.") {
			t.Fatalf("expected ImproperlyConfigured duplicates error, got %v", err)
		}
	})

	suite.RunTestCase("TestFixtures/test_fixture_dirs_with_default_fixture_path", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"absolute.json"},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{filepath.Join(".", "fixtures")},
			Verbosity:      0,
			VerbositySet:   true,
		})
		wantSub := "is a default fixture directory for the 'fixtures_regress' app and cannot be listed in settings.FIXTURE_DIRS."
		if !errors.Is(err, dberr.ErrImproperlyConfigured) || !strings.Contains(err.Error(), wantSub) {
			t.Fatalf("expected ImproperlyConfigured containing %q, got %v", wantSub, err)
		}
	})

	suite.RunTestCase("TestFixtures/test_fixture_dirs_with_default_fixture_path_as_pathlib", func(t *testing.T, tc *ormtest.TestCase) {
		absFix, _ := filepath.Abs("fixtures")
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"absolute.json"},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{absFix},
			Verbosity:      0,
			VerbositySet:   true,
		})
		wantSub := "is a default fixture directory for the 'fixtures_regress' app and cannot be listed in settings.FIXTURE_DIRS."
		if !errors.Is(err, dberr.ErrImproperlyConfigured) || !strings.Contains(err.Error(), wantSub) {
			t.Fatalf("expected ImproperlyConfigured containing %q, got %v", wantSub, err)
		}
	})

	suite.RunTestCase("TestFixtures/test_loaddata_with_valid_fixture_dirs", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"absolute.json"},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{"fixtures_1", "fixtures_2"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("TestFixtures/test_fixtures_dir_pathlib", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"inner/absolute.json"},
			AppFixtureDirs: appDirs,
			FixtureDirs:    []string{"fixtures_1"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		pks, err := AbsoluteObjects(tc.DB()).All().ValuesListFlat(tc.Ctx(), "pk")
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(pks, []any{int64(1)}) {
			t.Fatalf("pks = %v", pks)
		}
	})

	// =========================================================================
	// NaturalKeyFixtureTests (16)
	// =========================================================================

	suite.RunTestCase("NaturalKeyFixtureTests/test_nk_deserialize", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "model-inheritance.json")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "nk-inheritance.json")
		ormtest.AssertNoError(t, err)

		nk1, err := NKChildObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"pk": 1})
		ormtest.AssertNoError(t, err)
		if nk1.Data != "apple" {
			t.Fatalf("nk1.Data = %q", nk1.Data)
		}
		ref1, err := RefToNKChildObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"pk": 1})
		ormtest.AssertNoError(t, err)
		fkTarget, err := ref1.NkFk(tc.Ctx(), tc.DB())
		ormtest.AssertNoError(t, err)
		if fkTarget.Data != "apple" {
			t.Fatalf("ref1.NkFk.Data = %q", fkTarget.Data)
		}
	})

	suite.RunTestCase("NaturalKeyFixtureTests/test_nk_deserialize_xml", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "model-inheritance.json")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "nk-inheritance.json")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "nk-inheritance2.xml")
		ormtest.AssertNoError(t, err)

		nk2, err := NKChildObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"pk": 2})
		ormtest.AssertNoError(t, err)
		if nk2.Data != "banana" {
			t.Fatalf("nk2.Data = %q", nk2.Data)
		}
		ref2, err := RefToNKChildObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"pk": 2})
		ormtest.AssertNoError(t, err)
		fkTarget, err := ref2.NkFk(tc.Ctx(), tc.DB())
		ormtest.AssertNoError(t, err)
		if fkTarget.Data != "apple" {
			t.Fatalf("ref2.NkFk.Data = %q", fkTarget.Data)
		}
	})

	suite.RunTestCase("NaturalKeyFixtureTests/test_nk_on_serialize", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_ref_lookup.json")
		ormtest.AssertNoError(t, err)
		res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:              suite.Registry(),
			AppLabels:             []string{"fixtures_regress.book", "fixtures_regress.person", "fixtures_regress.store"},
			Format:                "json",
			UseNaturalForeignKeys: true,
			UseNaturalPrimaryKeys: true,
		})
		ormtest.AssertNoError(t, err)
		want := `[
			{"fields": {"main": null, "name": "Amazon"}, "model": "fixtures_regress.store"},
			{"fields": {"main": null, "name": "Borders"}, "model": "fixtures_regress.store"},
			{"fields": {"name": "Neal Stephenson"}, "model": "fixtures_regress.person"},
			{"pk": 1, "model": "fixtures_regress.book", "fields": {"stores": [["Amazon"], ["Borders"]], "name": "Cryptonomicon", "author": ["Neal Stephenson"]}}
		]`
		assertJSONEqual(t, res.Output, want)
	})

	assertSortOrder := func(t *testing.T, input []*orm.ModelMeta, want []*orm.ModelMeta) {
		t.Helper()
		got, err := orm.SortDependencies(suite.Registry(), []orm.AppModelGroup{{AppLabel: "fixtures_regress", Models: input}}, false)
		ormtest.AssertNoError(t, err)
		if !slices.Equal(got, want) {
			t.Fatalf("SortDependencies = %v, want %v", metaNames(got), metaNames(want))
		}
	}

	assertSortErr := func(t *testing.T, input []*orm.ModelMeta, wantMsg string) {
		t.Helper()
		_, err := orm.SortDependencies(suite.Registry(), []orm.AppModelGroup{{AppLabel: "fixtures_regress", Models: input}}, false)
		if err == nil || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("expected error containing %q, got %v", wantMsg, err)
		}
	}

	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{BookMeta, PersonMeta, StoreMeta}, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_2", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{BookMeta, StoreMeta, PersonMeta}, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_3", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{StoreMeta, BookMeta, PersonMeta}, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_4", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta}, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_5", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{PersonMeta, BookMeta, StoreMeta}, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_6", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{PersonMeta, StoreMeta, BookMeta}, []*orm.ModelMeta{StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_dangling", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{PersonMeta, Circle1Meta, StoreMeta, BookMeta}, []*orm.ModelMeta{Circle1Meta, StoreMeta, PersonMeta, BookMeta})
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_tight_circular", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortErr(t, []*orm.ModelMeta{PersonMeta, Circle2Meta, Circle1Meta, StoreMeta, BookMeta},
			"Can't resolve dependencies for fixtures_regress.Circle1, fixtures_regress.Circle2 in serialized app list.")
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_tight_circular_2", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortErr(t, []*orm.ModelMeta{Circle1Meta, BookMeta, Circle2Meta},
			"Can't resolve dependencies for fixtures_regress.Circle1, fixtures_regress.Circle2 in serialized app list.")
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_self_referential", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortErr(t, []*orm.ModelMeta{BookMeta, Circle3Meta},
			"Can't resolve dependencies for fixtures_regress.Circle3 in serialized app list.")
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_long", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortErr(t, []*orm.ModelMeta{PersonMeta, Circle2Meta, Circle1Meta, Circle3Meta, StoreMeta, BookMeta},
			"Can't resolve dependencies for fixtures_regress.Circle1, fixtures_regress.Circle2, fixtures_regress.Circle3 in serialized app list.")
	})
	suite.RunTestCase("NaturalKeyFixtureTests/test_dependency_sorting_normal", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{PersonMeta, ExternalDependencyMeta, BookMeta}, []*orm.ModelMeta{PersonMeta, BookMeta, ExternalDependencyMeta})
	})

	suite.RunTestCase("NaturalKeyFixtureTests/test_normal_pk", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "non_natural_1.json")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "forward_ref_lookup.json")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "non_natural_2.xml")
		ormtest.AssertNoError(t, err)

		books, err := BookObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		got := make([]string, len(books))
		for i, b := range books {
			a, err := b.Author(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			mgr, err := b.Stores(tc.DB())
			ormtest.AssertNoError(t, err)
			stores, err := mgr.All().Fetch(tc.Ctx())
			ormtest.AssertNoError(t, err)
			sNames := make([]string, 0, len(stores))
			for _, st := range stores {
				if s, ok := st.(*Store); ok {
					sNames = append(sNames, s.Name)
				}
			}
			got[i] = fmt.Sprintf("<Book: %s by %s (available at %s)>", b.Name, a.Name, strings.Join(sNames, ", "))
		}
		want := []string{
			"<Book: Cryptonomicon by Neal Stephenson (available at Amazon, Borders)>",
			"<Book: Ender's Game by Orson Scott Card (available at Collins Bookstore)>",
			"<Book: Permutation City by Greg Egan (available at Angus and Robertson)>",
		}
		if !slices.Equal(got, want) {
			t.Fatalf("books = %v, want %v", got, want)
		}
	})

	// =========================================================================
	// NaturalKeyFixtureOnOtherDatabaseTests (1)
	// =========================================================================

	otherSuite.RunTestCase("NaturalKeyFixtureOnOtherDatabaseTests/test_natural_key_dependencies", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       otherSuite.Registry(),
			FixtureLabels:  []string{"nk_with_foreign_key.json"},
			AppFixtureDirs: appDirs,
			Database:       "other",
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		obj, err := NaturalKeyWithFKDependencyObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if obj.Name != "The Lord of the Rings" {
			t.Fatalf("obj.Name = %q", obj.Name)
		}
		a, err := obj.Author(tc.Ctx(), tc.DB())
		ormtest.AssertNoError(t, err)
		if a.Name != "J.R.R. Tolkien" {
			t.Fatalf("obj.Author.Name = %q", a.Name)
		}
	})

	// =========================================================================
	// M2MNaturalKeyFixtureTests (6)
	// =========================================================================

	suite.RunTestCase("M2MNaturalKeyFixtureTests/test_dependency_sorting_m2m_simple", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t, []*orm.ModelMeta{M2MSimpleAMeta, M2MSimpleBMeta}, []*orm.ModelMeta{M2MSimpleBMeta, M2MSimpleAMeta})
	})

	suite.RunTestCase("M2MNaturalKeyFixtureTests/test_dependency_sorting_m2m_simple_circular", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortErr(t, []*orm.ModelMeta{M2MSimpleCircularAMeta, M2MSimpleCircularBMeta},
			"Can't resolve dependencies for fixtures_regress.M2MSimpleCircularA, fixtures_regress.M2MSimpleCircularB in serialized app list.")
	})

	suite.RunTestCase("M2MNaturalKeyFixtureTests/test_dependency_sorting_m2m_complex", func(t *testing.T, tc *ormtest.TestCase) {
		got, err := orm.SortDependencies(suite.Registry(), []orm.AppModelGroup{{
			AppLabel: "fixtures_regress",
			Models:   []*orm.ModelMeta{M2MComplexAMeta, M2MComplexBMeta, M2MThroughABMeta},
		}}, false)
		ormtest.AssertNoError(t, err)
		if got[len(got)-1] != M2MThroughABMeta {
			t.Fatalf("expected M2MThroughAB last, got %v", metaNames(got))
		}
	})

	suite.RunTestCase("M2MNaturalKeyFixtureTests/test_dependency_sorting_m2m_complex_circular_1", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t,
			[]*orm.ModelMeta{M2MComplexCircular1AMeta, M2MComplexCircular1BMeta, M2MComplexCircular1CMeta, M2MCircular1ThroughABMeta, M2MCircular1ThroughBCMeta, M2MCircular1ThroughCAMeta},
			[]*orm.ModelMeta{M2MComplexCircular1AMeta, M2MComplexCircular1BMeta, M2MComplexCircular1CMeta, M2MCircular1ThroughABMeta, M2MCircular1ThroughBCMeta, M2MCircular1ThroughCAMeta},
		)
	})

	suite.RunTestCase("M2MNaturalKeyFixtureTests/test_dependency_sorting_m2m_complex_circular_2", func(t *testing.T, tc *ormtest.TestCase) {
		assertSortOrder(t,
			[]*orm.ModelMeta{M2MComplexCircular2AMeta, M2MComplexCircular2BMeta, M2MCircular2ThroughABMeta},
			[]*orm.ModelMeta{M2MComplexCircular2AMeta, M2MComplexCircular2BMeta, M2MCircular2ThroughABMeta},
		)
	})

	suite.RunTestCase("M2MNaturalKeyFixtureTests/test_dump_and_load_m2m_simple", func(t *testing.T, tc *ormtest.TestCase) {
		a, err := M2MSimpleAObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"data": "a"})
		ormtest.AssertNoError(t, err)
		b1, err := M2MSimpleBObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"data": "b1"})
		ormtest.AssertNoError(t, err)
		b2, err := M2MSimpleBObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"data": "b2"})
		ormtest.AssertNoError(t, err)
		mgr, err := a.BSet(tc.DB())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mgr.Add(tc.Ctx(), b1, b2))

		res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:              suite.Registry(),
			AppLabels:             []string{"fixtures_regress.M2MSimpleA", "fixtures_regress.M2MSimpleB"},
			UseNaturalForeignKeys: true,
		})
		ormtest.AssertNoError(t, err)

		_, _, err = M2MSimpleAObjects(tc.DB()).All().Delete(tc.Ctx())
		ormtest.AssertNoError(t, err)
		_, _, err = M2MSimpleBObjects(tc.DB()).All().Delete(tc.Ctx())
		ormtest.AssertNoError(t, err)

		err = orm.DeserializeStreamFromReader(strings.NewReader(res.Output), "json", func(obj *orm.DeserializedObject) error {
			return obj.Save(tc.Ctx(), tc.DB())
		}, orm.WithSerializerRegistry(suite.Registry()), orm.WithSerializerDB(tc.Ctx(), tc.DB()))
		ormtest.AssertNoError(t, err)

		newA, err := M2MSimpleAObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"data": "a"})
		ormtest.AssertNoError(t, err)
		newMgr, err := newA.BSet(tc.DB())
		ormtest.AssertNoError(t, err)
		gotBs, err := newMgr.All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		gotData := make([]string, 0, len(gotBs))
		for _, gb := range gotBs {
			if tb, ok := gb.(*M2MSimpleB); ok {
				gotData = append(gotData, tb.Data)
			}
		}
		sort.Strings(gotData)
		if !slices.Equal(gotData, []string{"b1", "b2"}) {
			t.Fatalf("got M2M targets %v, want [b1 b2]", gotData)
		}
	})

	// =========================================================================
	// TestTicket11101 (1)
	// =========================================================================

	suite.RunTransactionTestCase("TestTicket11101/test_ticket_11101", func(t *testing.T, tc *ormtest.TransactionTestCase) {
		err := conn.Atomic(tc.Ctx(), tc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, lErr := orm.LoadData(txCtx, tc.DB(), orm.LoadDataOptions{
				Registry:       suite.Registry(),
				FixtureLabels:  []string{"thingy.json"},
				AppFixtureDirs: appDirs,
				Verbosity:      0,
				VerbositySet:   true,
			})
			ormtest.AssertNoError(t, lErr)
			cnt, cErr := ThingyObjects(tc.DB()).All().Count(txCtx)
			ormtest.AssertNoError(t, cErr)
			if cnt != 1 {
				t.Fatalf("expected 1 Thingy inside atomic, got %d", cnt)
			}
			return conn.SetRollback(txCtx, tc.DB(), true)
		})
		ormtest.AssertNoError(t, err)
		cnt, err := ThingyObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 Thingy after rollback, got %d", cnt)
		}
	})

	// =========================================================================
	// TestLoadFixtureFromOtherAppDirectory (1)
	// =========================================================================

	suite.RunTestCase("TestLoadFixtureFromOtherAppDirectory/test_fixtures_loaded", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixtures/absolute.json")
		ormtest.AssertNoError(t, err)
		cnt, err := AbsoluteObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt <= 0 {
			t.Fatalf("expected Absolute count > 0, got %d", cnt)
		}
	})
}

func metaNames(metas []*orm.ModelMeta) []string {
	out := make([]string, len(metas))
	for i, m := range metas {
		if m != nil {
			out[i] = m.ObjectName
		}
	}
	return out
}
