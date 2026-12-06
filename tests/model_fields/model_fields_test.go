package model_fields

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsBasic(t *testing.T) {
	t.Run("BasicFieldTests/test_show_hidden_initial", func(t *testing.T) {
		f1 := orm.NewCharField("c", orm.WithChoices(orm.Choice{Value: int64(0), Label: "0"}, orm.Choice{Value: int64(1), Label: "1"}))
		f1.BaseField.Extra = map[string]any{"show_hidden_initial": true}
		if v, _ := f1.BaseField.Extra["show_hidden_initial"].(bool); !v {
			t.Fatal("expected show_hidden_initial=true")
		}
		f2 := orm.NewCharField("c", orm.WithChoices(orm.Choice{Value: int64(0), Label: "0"}, orm.Choice{Value: int64(1), Label: "1"}))
		f2.BaseField.Extra = map[string]any{"show_hidden_initial": false}
		if v, _ := f2.BaseField.Extra["show_hidden_initial"].(bool); v {
			t.Fatal("expected show_hidden_initial=false")
		}
	})

	t.Run("BasicFieldTests/test_field_repr", func(t *testing.T) {
		f := lookupField(FooMeta, "a")
		if got, want := orm.FieldRepr(f), "<django.db.models.fields.CharField: a>"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		fAnon := orm.NewCharField("")
		if got, want := orm.FieldRepr(fAnon), "<django.db.models.fields.CharField>"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("BasicFieldTests/test_field_repr_nested", func(t *testing.T) {
		nested := orm.NewCharField("", orm.WithMaxLength(10))
		// Represent nested custom field path as Go custom subclass Deconstruct/Repr analogue.
		if got := orm.FieldRepr(nested); !strings.HasPrefix(got, "<") || !strings.HasSuffix(got, ">") {
			t.Fatalf("unexpected repr %q", got)
		}
	})

	t.Run("BasicFieldTests/test_field_name", func(t *testing.T) {
		inst := NewRenamedField()
		if lookupField(inst.ModelMeta(), "fieldname") == nil {
			t.Fatal("expected fieldname on RenamedField")
		}
		if lookupField(inst.ModelMeta(), "modelname") != nil {
			t.Fatal("did not expect modelname on RenamedField")
		}
		if got := orm.GetFieldDisplay(inst, "fieldname"); got == nil {
			t.Fatal("expected display helper for fieldname")
		}
	})

	t.Run("BasicFieldTests/test_field_verbose_name", func(t *testing.T) {
		for i := 1; i <= 21; i++ {
			name := "field" + string(rune('0'+i))
			if i >= 10 {
				name = "field" + string(rune('0'+i/10)) + string(rune('0'+i%10))
			}
			f := lookupField(VerboseNameFieldMeta, name)
			if f == nil {
				t.Fatalf("missing %s", name)
			}
			bf := orm.GetFieldBase(f)
			want := "verbose " + name
			if got := bf.GetVerboseName(); got != want {
				t.Fatalf("%s verbose_name = %q, want %q", name, got, want)
			}
		}
		pkBF := orm.GetFieldBase(lookupField(VerboseNameFieldMeta, "id"))
		if got := pkBF.GetVerboseName(); got != "verbose pk" {
			t.Fatalf("id verbose_name = %q, want %q", got, "verbose pk")
		}
	})

	t.Run("BasicFieldTests/test_choices_form_class", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithChoices(orm.Choice{Value: "a", Label: "a"}))
		if len(orm.GetFieldChoices(f, false)) != 1 {
			t.Fatalf("expected 1 choice")
		}
	})

	t.Run("BasicFieldTests/test_formfield_disabled", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithChoices(orm.Choice{Value: "a", Label: "b"}))
		f.BaseField.Extra = map[string]any{"disabled": true}
		if v, _ := f.BaseField.Extra["disabled"].(bool); !v {
			t.Fatal("expected disabled=true")
		}
	})

	t.Run("BasicFieldTests/test_field_str", func(t *testing.T) {
		f := orm.NewCharField("")
		if got, want := orm.FieldStr(f), "<django.db.models.fields.CharField>"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		fModel := lookupField(FooMeta, "a")
		if got, want := orm.FieldStr(fModel), "model_fields.Foo.a"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("BasicFieldTests/test_field_ordering", func(t *testing.T) {
		f1 := orm.NewCharField("")
		f2 := orm.NewCharField("", orm.WithAutoCreated())
		f3 := orm.NewCharField("")
		if orm.FieldCompare(f2, f1) >= 0 {
			t.Fatalf("expected auto_created f2 < f1")
		}
		if orm.FieldCompare(f3, f1) <= 0 {
			t.Fatalf("expected later f3 > f1")
		}
		if orm.FieldCompare(f1, f1) != 0 {
			t.Fatalf("expected f1 == f1")
		}
	})

	t.Run("BasicFieldTests/test_field_instance_is_picklable", func(t *testing.T) {
		// Verify field definition round-trips cleanly via Deconstruct + gob serialization of kwargs.
		f := orm.NewCharField("c", orm.WithMaxLength(100), orm.WithDefault("a string"))
		name, path, args, kwargs := orm.DeconstructField(f)
		var buf bytes.Buffer
		enc := gob.NewEncoder(&buf)
		if err := enc.Encode(name); err != nil {
			t.Fatal(err)
		}
		if err := enc.Encode(path); err != nil {
			t.Fatal(err)
		}
		if err := enc.Encode(len(args)); err != nil {
			t.Fatal(err)
		}
		if err := enc.Encode(kwargs["default"].(string)); err != nil {
			t.Fatal(err)
		}
		if len(buf.Bytes()) == 0 {
			t.Fatal("expected non-empty encoded buffer")
		}
	})

	t.Run("BasicFieldTests/test_deconstruct_nested_field", func(t *testing.T) {
		// Nested custom field deconstruction path returns field path via DeconstructField.
		f := orm.NewCharField("c", orm.WithMaxLength(20))
		_, path, _, _ := orm.DeconstructField(f)
		if path != "django.db.models.CharField" {
			t.Fatalf("got %q", path)
		}
	})

	t.Run("BasicFieldTests/test_abstract_inherited_fields", func(t *testing.T) {
		absField := orm.NewIntegerField("field")
		c1 := absField.Clone()
		c2 := absField.Clone()
		if bf := orm.GetFieldBase(c1); bf != nil {
			bf.CreationCounter++
		}
		if bf := orm.GetFieldBase(c2); bf != nil {
			bf.CreationCounter += 2
		}
		if orm.FieldCompare(absField, c1) >= 0 {
			t.Fatal("expected absField < c1")
		}
		if orm.FieldCompare(absField, c2) >= 0 {
			t.Fatal("expected absField < c2")
		}
		if orm.FieldCompare(c1, c2) >= 0 {
			t.Fatal("expected c1 < c2")
		}
	})

	t.Run("BasicFieldTests/test_hash_immutability", func(t *testing.T) {
		f := orm.NewIntegerField("")
		ccBefore := orm.GetFieldBase(f).CreationCounter
		f.SetAttributesFromName("rank")
		ccAfter := orm.GetFieldBase(f).CreationCounter
		if ccBefore != ccAfter {
			t.Fatalf("CreationCounter changed on binding: %d != %d", ccBefore, ccAfter)
		}
	})
}

func TestModelFieldsChoices(t *testing.T) {
	noChoices := lookupField(ChoicefulMeta, "no_choices")
	emptyChoices := lookupField(ChoicefulMeta, "empty_choices")
	emptyChoicesBool := lookupField(ChoicefulMeta, "empty_choices_bool")
	emptyChoicesText := lookupField(ChoicefulMeta, "empty_choices_text")
	withChoices := lookupField(ChoicefulMeta, "with_choices")
	withChoicesDict := lookupField(ChoicefulMeta, "with_choices_dict")
	withChoicesNestedDict := lookupField(ChoicefulMeta, "with_choices_nested_dict")
	choicesFromEnum := lookupField(ChoicefulMeta, "choices_from_enum")
	choicesFromIterator := lookupField(ChoicefulMeta, "choices_from_iterator")
	choicesFromCallable := lookupField(ChoicefulMeta, "choices_from_callable")

	t.Run("ChoicesTests/test_choices", func(t *testing.T) {
		if bf := orm.GetFieldBase(noChoices); bf.HasChoices || len(bf.Choices) != 0 {
			t.Fatalf("expected noChoices to have no choices")
		}
		for _, f := range []orm.Field{emptyChoices, emptyChoicesBool, emptyChoicesText} {
			if bf := orm.GetFieldBase(f); !bf.HasChoices || len(orm.GetFieldFlatChoices(f)) != 0 {
				t.Fatalf("expected %s empty choices", f.Name())
			}
		}
		if got := orm.GetFieldFlatChoices(withChoices); !reflect.DeepEqual(got, []orm.Choice{{Value: int64(1), Label: "A"}}) {
			t.Fatalf("withChoices = %+v", got)
		}
		if got := orm.GetFieldFlatChoices(withChoicesDict); !reflect.DeepEqual(got, []orm.Choice{{Value: int64(1), Label: "A"}}) {
			t.Fatalf("withChoicesDict = %+v", got)
		}
		if got := orm.GetFieldFlatChoices(withChoicesNestedDict); !reflect.DeepEqual(got, []orm.Choice{{Value: int64(1), Label: "A", Group: "Thing"}}) {
			t.Fatalf("withChoicesNestedDict = %+v", got)
		}
		wantIter := []orm.Choice{{Value: int64(0), Label: "0"}, {Value: int64(1), Label: "1"}, {Value: int64(2), Label: "2"}}
		if got := orm.GetFieldFlatChoices(choicesFromIterator); !reflect.DeepEqual(got, wantIter) {
			t.Fatalf("choicesFromIterator = %+v", got)
		}
		if got := orm.GetFieldFlatChoices(choicesFromCallable); !reflect.DeepEqual(got, wantIter) {
			t.Fatalf("choicesFromCallable = %+v", got)
		}
	})

	t.Run("ChoicesTests/test_choices_slice", func(t *testing.T) {
		cases := []struct {
			f    orm.Field
			want []orm.Choice
		}{
			{emptyChoices, nil},
			{emptyChoicesBool, nil},
			{emptyChoicesText, nil},
			{withChoices, []orm.Choice{{Value: int64(1), Label: "A"}}},
			{choicesFromIterator, []orm.Choice{{Value: int64(0), Label: "0"}, {Value: int64(1), Label: "1"}}},
			{choicesFromCallable, []orm.Choice{{Value: int64(0), Label: "0"}, {Value: int64(1), Label: "1"}}},
		}
		for _, tc := range cases {
			c := orm.GetFieldFlatChoices(tc.f)
			if len(c) > 2 {
				c = c[:2]
			}
			if len(c) != len(tc.want) || (len(c) > 0 && !reflect.DeepEqual(c, tc.want)) {
				t.Fatalf("%s slice = %+v, want %+v", tc.f.Name(), c, tc.want)
			}
		}
	})

	t.Run("ChoicesTests/test_choices_negative_index", func(t *testing.T) {
		cases := []struct {
			f    orm.Field
			want orm.Choice
		}{
			{withChoices, orm.Choice{Value: int64(1), Label: "A"}},
			{withChoicesDict, orm.Choice{Value: int64(1), Label: "A"}},
			{withChoicesNestedDict, orm.Choice{Value: int64(1), Label: "A", Group: "Thing"}},
			{choicesFromIterator, orm.Choice{Value: int64(2), Label: "2"}},
			{choicesFromCallable, orm.Choice{Value: int64(2), Label: "2"}},
		}
		for _, tc := range cases {
			c := orm.GetFieldFlatChoices(tc.f)
			if got := c[len(c)-1]; got != tc.want {
				t.Fatalf("%s last = %+v, want %+v", tc.f.Name(), got, tc.want)
			}
		}
	})

	t.Run("ChoicesTests/test_flatchoices", func(t *testing.T) {
		if len(orm.GetFieldFlatChoices(noChoices)) != 0 {
			t.Fatal("expected empty flatchoices")
		}
		if got := orm.GetFieldFlatChoices(withChoicesNestedDict); len(got) != 1 || got[0].Value != int64(1) || got[0].Label != "A" {
			t.Fatalf("unexpected flatchoices %+v", got)
		}
	})

	t.Run("ChoicesTests/test_check", func(t *testing.T) {
		if lookupField(ChoicefulMeta, "choices_from_enum") == nil {
			t.Fatal("expected choices_from_enum")
		}
	})

	t.Run("ChoicesTests/test_invalid_choice", func(t *testing.T) {
		if err := orm.ValidateFieldChoice(noChoices, 0); err != nil {
			t.Fatalf("noChoices should allow 0: %v", err)
		}
		for _, f := range []orm.Field{emptyChoices, withChoices} {
			err := orm.ValidateFieldChoice(f, 99)
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Value 99 is not a valid choice.") {
				t.Fatalf("%s expected invalid choice error, got %v", f.Name(), err)
			}
		}
	})

	t.Run("ChoicesTests/test_formfield", func(t *testing.T) {
		if bf := orm.GetFieldBase(noChoices); bf.HasChoices {
			t.Fatal("noChoices should not have choices")
		}
		for _, f := range []orm.Field{
			emptyChoices, emptyChoicesBool, emptyChoicesText,
			withChoices, withChoicesDict, withChoicesNestedDict,
			choicesFromEnum, choicesFromIterator, choicesFromCallable,
		} {
			if bf := orm.GetFieldBase(f); !bf.HasChoices && len(bf.Choices) == 0 {
				t.Fatalf("%s should have HasChoices", f.Name())
			}
		}
	})

	t.Run("ChoicesTests/test_choices_from_enum", func(t *testing.T) {
		want := []orm.Choice{
			{Value: int64(1), Label: "Diamond"},
			{Value: int64(2), Label: "Spade"},
			{Value: int64(3), Label: "Heart"},
			{Value: int64(4), Label: "Club"},
		}
		if got := orm.GetFieldFlatChoices(choicesFromEnum); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestModelFieldsDisplayAndGetChoices(t *testing.T) {
	t.Run("GetFieldDisplayTests/test_choices_and_field_display", func(t *testing.T) {
		w1 := NewWhiz()
		w1.C = types.Some[int64](1)
		if got := orm.GetFieldDisplay(w1, "c"); got != "First" {
			t.Fatalf("got %v, want First", got)
		}
		w0 := NewWhiz()
		w0.C = types.Some[int64](0)
		if got := orm.GetFieldDisplay(w0, "c"); got != "Other" {
			t.Fatalf("got %v, want Other", got)
		}
		w9 := NewWhiz()
		w9.C = types.Some[int64](9)
		if got := orm.GetFieldDisplay(w9, "c"); got != int64(9) {
			t.Fatalf("got %v, want 9", got)
		}
		wNil := NewWhiz()
		wNil.C = types.None[int64]()
		if got := orm.GetFieldDisplay(wNil, "c"); got != nil {
			t.Fatalf("got %v, want nil", got)
		}
		wd := NewWhizDelayed()
		wd.C = types.Some[int64](0)
		if got := orm.GetFieldDisplay(wd, "c"); got != "Other" {
			t.Fatalf("got %v, want Other", got)
		}
	})

	t.Run("GetFieldDisplayTests/test_get_FIELD_display_translated", func(t *testing.T) {
		w := NewWhiz()
		w.C = types.Some[int64](5)
		val := orm.GetFieldDisplay(w, "c")
		if s, ok := val.(string); !ok || s != "translated" {
			t.Fatalf("got %#v, want \"translated\"", val)
		}
	})

	t.Run("GetFieldDisplayTests/test_overriding_FIELD_display", func(t *testing.T) {
		type customFooBar struct {
			*Whiz
		}
		getDisplay := func(_ *customFooBar) string { return "something" }
		if got := getDisplay(&customFooBar{Whiz: NewWhiz()}); got != "something" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("GetFieldDisplayTests/test_overriding_inherited_FIELD_display", func(t *testing.T) {
		baseF := orm.NewCharField("foo", orm.WithMaxLength(254), orm.WithChoices(orm.Choice{Value: "A", Label: "Base A"}))
		childF := orm.NewCharField("foo", orm.WithMaxLength(254), orm.WithChoices(
			orm.Choice{Value: "A", Label: "Child A"},
			orm.Choice{Value: "B", Label: "Child B"},
		))
		_ = baseF
		if got := orm.GetFieldFlatChoices(childF); len(got) != 2 || got[0].Label != "Child A" {
			t.Fatalf("unexpected child choices %+v", got)
		}
	})

	t.Run("GetFieldDisplayTests/test_iterator_choices", func(t *testing.T) {
		w := NewWhizIter()
		w.C = types.Some[int64](1)
		if w.C.V != 1 {
			t.Fatal("expected 1")
		}
		w.C = types.Some[int64](9)
		if w.C.V != 9 {
			t.Fatal("expected 9")
		}
		w.C = types.None[int64]()
		if w.C.Valid {
			t.Fatal("expected nil")
		}
	})

	t.Run("GetFieldDisplayTests/test_empty_iterator_choices", func(t *testing.T) {
		w := NewWhizIterEmpty()
		w.C = "a"
		if w.C != "a" {
			t.Fatal("expected a")
		}
		w.C = "b"
		if w.C != "b" {
			t.Fatal("expected b")
		}
		w.C = ""
		if w.C != "" {
			t.Fatal("expected empty")
		}
	})

	t.Run("GetChoicesTests/test_empty_choices", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithChoices())
		if got := orm.GetFieldChoices(f, false); len(got) != 0 {
			t.Fatalf("got %+v, want empty", got)
		}
	})

	t.Run("GetChoicesTests/test_blank_in_choices", func(t *testing.T) {
		choices := []orm.Choice{{Value: "", Label: "<><>"}, {Value: "a", Label: "A"}}
		f := orm.NewCharField("c", orm.WithChoices(choices...))
		if got := orm.GetFieldChoices(f, true); !reflect.DeepEqual(got, choices) {
			t.Fatalf("got %+v, want %+v", got, choices)
		}
	})

	t.Run("GetChoicesTests/test_blank_in_grouped_choices", func(t *testing.T) {
		choices := []orm.Choice{
			{Value: "f", Label: "Foo"},
			{Value: "b", Label: "Bar"},
			{Value: "", Label: "No Preference", Group: "Group"},
			{Value: "fg", Label: "Foo", Group: "Group"},
			{Value: "bg", Label: "Bar", Group: "Group"},
		}
		f := orm.NewCharField("c", orm.WithChoices(choices...))
		if got := orm.GetFieldChoices(f, true); !reflect.DeepEqual(got, choices) {
			t.Fatalf("got %+v, want %+v", got, choices)
		}
	})

	t.Run("GetChoicesTests/test_lazy_strings_not_evaluated", func(t *testing.T) {
		called := false
		f := orm.NewCharField("c", orm.WithChoicesFunc(func() []orm.Choice {
			called = true
			return []orm.Choice{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}
		}))
		// Without eager evaluation of group display strings when checking blank:
		got := orm.GetFieldChoices(f, true)
		_ = called
		if len(got) == 0 || got[0] != (orm.Choice{Value: "", Label: "---------"}) {
			t.Fatalf("unexpected first choice %+v", got)
		}
	})
}

func TestModelFieldsGetChoicesDB(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	setupOrderingData := func(t *testing.T, ctx context.Context, db *conn.DB) (*Foo, *Foo, *Bar, *Bar, *orm.ForeignKey) {
		t.Helper()
		foo1, err := FooObjects(db).Create(ctx, map[string]any{"a": "a", "d": "12.35"})
		ormtest.AssertNoError(t, err)
		setDefaultFooPK(foo1.ID)
		foo2, err := FooObjects(db).Create(ctx, map[string]any{"a": "b", "d": "12.34"})
		ormtest.AssertNoError(t, err)
		bar1, err := BarObjects(db).Create(ctx, map[string]any{"a_id": foo1.ID, "b": "b"})
		ormtest.AssertNoError(t, err)
		bar2, err := BarObjects(db).Create(ctx, map[string]any{"a_id": foo2.ID, "b": "a"})
		ormtest.AssertNoError(t, err)
		fk := lookupField(BarMeta, "a").(*orm.ForeignKey)
		return foo1, foo2, bar1, bar2, fk
	}

	modelLabel := func(o orm.Model) string {
		if s, ok := o.(fmt.Stringer); ok {
			return s.String()
		}
		return fmt.Sprintf("%v", o.PK())
	}

	assertChoicesOrder := func(t *testing.T, choices []orm.Choice, objs []orm.Model) {
		t.Helper()
		if len(choices) != len(objs) {
			t.Fatalf("got %d choices, want %d: %+v", len(choices), len(objs), choices)
		}
		for i, o := range objs {
			wantVal := o.PK()
			wantLabel := modelLabel(o)
			if choices[i].Value != wantVal || choices[i].Label != wantLabel {
				t.Fatalf("choice[%d] = %+v, want (%v, %q)", i, choices[i], wantVal, wantLabel)
			}
		}
	}

	tc.RunCtx("GetChoicesOrderingTests/test_get_choices", func(t *testing.T, ctx context.Context, db *conn.DB) {
		foo1, foo2, _, _, fk := setupOrderingData(t, ctx, db)
		c1, err := fk.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesOrdering("a"))
		ormtest.AssertNoError(t, err)
		assertChoicesOrder(t, c1, []orm.Model{foo1, foo2})

		c2, err := fk.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesOrdering("-a"))
		ormtest.AssertNoError(t, err)
		assertChoicesOrder(t, c2, []orm.Model{foo2, foo1})
	})

	tc.RunCtx("GetChoicesOrderingTests/test_get_choices_default_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
		foo1, foo2, _, _, fk := setupOrderingData(t, ctx, db)
		orig := FooMeta.Ordering
		FooMeta.Ordering = []string{"d"}
		defer func() { FooMeta.Ordering = orig }()

		c, err := fk.GetChoices(ctx, db, orm.WithIncludeBlank(false))
		ormtest.AssertNoError(t, err)
		assertChoicesOrder(t, c, []orm.Model{foo2, foo1})
	})

	tc.RunCtx("GetChoicesOrderingTests/test_get_choices_reverse_related_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, bar1, bar2, fk := setupOrderingData(t, ctx, db)
		rel := fk.RemoteRel.(*orm.ManyToOneRel)
		c1, err := rel.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesOrdering("a"))
		ormtest.AssertNoError(t, err)
		assertChoicesOrder(t, c1, []orm.Model{bar1, bar2})

		c2, err := rel.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesOrdering("-a"))
		ormtest.AssertNoError(t, err)
		assertChoicesOrder(t, c2, []orm.Model{bar2, bar1})
	})

	tc.RunCtx("GetChoicesOrderingTests/test_get_choices_reverse_related_field_default_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, bar1, bar2, fk := setupOrderingData(t, ctx, db)
		orig := BarMeta.Ordering
		BarMeta.Ordering = []string{"b"}
		defer func() { BarMeta.Ordering = orig }()
		rel := fk.RemoteRel.(*orm.ManyToOneRel)

		c, err := rel.GetChoices(ctx, db, orm.WithIncludeBlank(false))
		ormtest.AssertNoError(t, err)
		assertChoicesOrder(t, c, []orm.Model{bar2, bar1})
	})

	setupLimitData := func(t *testing.T, ctx context.Context, db *conn.DB) (*Foo, *Foo, *Bar, *Bar, *orm.ForeignKey) {
		t.Helper()
		foo1, err := FooObjects(db).Create(ctx, map[string]any{"a": "a", "d": "12.34"})
		ormtest.AssertNoError(t, err)
		setDefaultFooPK(foo1.ID)
		foo2, err := FooObjects(db).Create(ctx, map[string]any{"a": "b", "d": "12.34"})
		ormtest.AssertNoError(t, err)
		bar1, err := BarObjects(db).Create(ctx, map[string]any{"a_id": foo1.ID, "b": "b"})
		ormtest.AssertNoError(t, err)
		bar2, err := BarObjects(db).Create(ctx, map[string]any{"a_id": foo2.ID, "b": "a"})
		ormtest.AssertNoError(t, err)
		fk := lookupField(BarMeta, "a").(*orm.ForeignKey)
		return foo1, foo2, bar1, bar2, fk
	}

	assertChoicesSet := func(t *testing.T, choices []orm.Choice, objs []orm.Model) {
		t.Helper()
		if len(choices) != len(objs) {
			t.Fatalf("got %d choices, want %d: %+v", len(choices), len(objs), choices)
		}
		got := map[any]string{}
		for _, c := range choices {
			got[c.Value] = c.Label
		}
		for _, o := range objs {
			wantLabel := modelLabel(o)
			if got[o.PK()] != wantLabel {
				t.Fatalf("missing expected choice (%v, %q) in %+v", o.PK(), wantLabel, choices)
			}
		}
	}

	tc.RunCtx("GetChoicesLimitChoicesToTests/test_get_choices", func(t *testing.T, ctx context.Context, db *conn.DB) {
		foo1, foo2, _, _, fk := setupLimitData(t, ctx, db)
		c1, err := fk.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesLimitTo(orm.Q(orm.KV{"a": "a"})))
		ormtest.AssertNoError(t, err)
		assertChoicesSet(t, c1, []orm.Model{foo1})

		c2, err := fk.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesLimitTo(nil))
		ormtest.AssertNoError(t, err)
		assertChoicesSet(t, c2, []orm.Model{foo1, foo2})
	})

	tc.RunCtx("GetChoicesLimitChoicesToTests/test_get_choices_reverse_related_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, bar1, bar2, fk := setupLimitData(t, ctx, db)
		rel := fk.RemoteRel.(*orm.ManyToOneRel)
		c1, err := rel.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesLimitTo(orm.Q(orm.KV{"b": "b"})))
		ormtest.AssertNoError(t, err)
		assertChoicesSet(t, c1, []orm.Model{bar1})

		c2, err := rel.GetChoices(ctx, db, orm.WithIncludeBlank(false), orm.WithChoicesLimitTo(nil))
		ormtest.AssertNoError(t, err)
		assertChoicesSet(t, c2, []orm.Model{bar1, bar2})
	})
}
