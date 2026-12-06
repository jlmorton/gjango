package queries

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedBulkUpdateNotes(t *testing.T, ctx context.Context, db *conn.DB) []*Note {
	t.Helper()
	notes := make([]*Note, 10)
	for i := 0; i < 10; i++ {
		n, err := NoteObjects(db).Create(ctx, orm.KV{"note": fmt.Sprint(i), "misc": fmt.Sprint(i)})
		ormtest.AssertNoError(t, err)
		notes[i] = n
	}
	return notes
}

func seedBulkUpdateTags(t *testing.T, ctx context.Context, db *conn.DB) []*Tag {
	t.Helper()
	tags := make([]*Tag, 10)
	for i := 0; i < 10; i++ {
		tg, err := TagObjects(db).Create(ctx, orm.KV{"name": fmt.Sprint(i)})
		ormtest.AssertNoError(t, err)
		tags[i] = tg
	}
	return tags
}

type writeToOtherRouter struct{}

func (writeToOtherRouter) DBForRead(model string, _ map[string]any) string  { return "" }
func (writeToOtherRouter) DBForWrite(model string, _ map[string]any) string { return "other" }
func (writeToOtherRouter) AllowRelation(obj1, obj2 string, _ map[string]any) *bool {
	return nil
}
func (writeToOtherRouter) AllowMigrate(dbAlias, appLabel, modelName string, _ map[string]any) *bool {
	return nil
}

func TestBulkUpdate(t *testing.T) {
	reg := newQueriesRegistry()
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: reg})

	// --- BulkUpdateNoteTests (8) ---

	suite.RunTestCase("BulkUpdateNoteTests/test_simple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		want := make([]any, len(notes))
		for i, n := range notes {
			n.Note = fmt.Sprintf("test-%d", n.ID)
			want[i] = n.Note
		}
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"note"})
			ormtest.AssertNoError(t, err)
		})
		got, err := NoteObjects(db).ValuesListFlat(ctx, "note")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, want, false)
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_multiple_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		wantNotes := make([]any, len(notes))
		wantMisc := make([]any, len(notes))
		for i, n := range notes {
			n.Note = fmt.Sprintf("test-%d", n.ID)
			n.Misc = fmt.Sprintf("misc-%d", n.ID)
			wantNotes[i] = n.Note
			wantMisc[i] = n.Misc
		}
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"note", "misc"})
			ormtest.AssertNoError(t, err)
		})
		gotNotes, err := NoteObjects(db).ValuesListFlat(ctx, "note")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotNotes, wantNotes, false)
		gotMisc, err := NoteObjects(db).ValuesListFlat(ctx, "misc")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotMisc, wantMisc, false)
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_batch_size", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		ormtest.AssertNumQueries(t, db, len(notes), func() {
			_, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"note"}, 1)
			ormtest.AssertNoError(t, err)
		})
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_unsaved_models", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		unsaved := NewNote()
		unsaved.Note = "test"
		unsaved.Misc = "test"
		objs := append(append([]*Note(nil), notes...), unsaved)
		_, err := NoteObjects(db).BulkUpdate(ctx, objs, []string{"note"})
		if err == nil || !strings.Contains(err.Error(), "All bulk_update() objects must have a primary key set.") {
			t.Fatalf("expected unsaved models error, got %v", err)
		}
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_foreign_keys_do_not_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		tags := seedBulkUpdateTags(t, ctx, db)
		for i, n := range notes {
			n.SetTag(tags[i])
		}
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"tag"})
			ormtest.AssertNoError(t, err)
		})
		got, err := NoteObjects(db).Filter(orm.KV{"tag__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, notes, false)
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_set_field_to_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		tags := seedBulkUpdateTags(t, ctx, db)
		_, err := NoteObjects(db).All().Update(ctx, orm.KV{"tag": tags[0]})
		ormtest.AssertNoError(t, err)
		for _, n := range notes {
			n.SetTag(nil)
		}
		_, err = NoteObjects(db).BulkUpdate(ctx, notes, []string{"tag"})
		ormtest.AssertNoError(t, err)
		got, err := NoteObjects(db).Filter(orm.KV{"tag__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, notes, false)
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_set_mixed_fields_to_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		tags := seedBulkUpdateTags(t, ctx, db)
		mid := len(notes) / 2
		top, bottom := notes[:mid], notes[mid:]
		for _, n := range top {
			n.SetTag(nil)
		}
		for _, n := range bottom {
			n.SetTag(tags[0])
		}
		_, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"tag"})
		ormtest.AssertNoError(t, err)
		gotTop, err := NoteObjects(db).Filter(orm.KV{"tag__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, gotTop, top, false)
		gotBottom, err := NoteObjects(db).Filter(orm.KV{"tag__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, gotBottom, bottom, false)
	})

	suite.RunTestCase("BulkUpdateNoteTests/test_functions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := seedBulkUpdateNotes(t, ctx, db)
		_, err := NoteObjects(db).All().Update(ctx, orm.KV{"note": "TEST"})
		ormtest.AssertNoError(t, err)
		for _, n := range notes {
			n.State().SetPendingExpr("note", orm.Lower("note"))
		}
		_, err = NoteObjects(db).BulkUpdate(ctx, notes, []string{"note"})
		ormtest.AssertNoError(t, err)
		got, err := NoteObjects(db).ValuesListFlat(ctx, "note")
		ormtest.AssertNoError(t, err)
		for _, v := range got {
			if v != "test" {
				t.Fatalf("expected 'test', got %v", v)
			}
		}
	})

	// --- BulkUpdateTests (26) ---

	suite.RunTestCase("BulkUpdateTests/test_no_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NoteObjects(db).BulkUpdate(ctx, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "Field names must be given to bulk_update().") {
			t.Fatalf("expected no fields error, got %v", err)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_invalid_batch_size", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		for _, bs := range []int{-1, 0} {
			_, err := NoteObjects(db).BulkUpdate(ctx, nil, []string{"note"}, bs)
			if err == nil || !strings.Contains(err.Error(), "Batch size must be a positive integer.") {
				t.Fatalf("bs=%d: expected invalid batch size error, got %v", bs, err)
			}
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_nonexistent_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NoteObjects(db).BulkUpdate(ctx, nil, []string{"nonexistent"})
		if !errors.Is(err, dberr.ErrFieldDoesNotExist) || !strings.Contains(err.Error(), "Note has no field") {
			t.Fatalf("expected FieldDoesNotExist, got %v", err)
		}
	})

	const pkFieldsErr = "bulk_update() cannot be used with primary key fields."

	suite.RunTestCase("BulkUpdateTests/test_update_primary_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := NoteObjects(db).BulkUpdate(ctx, nil, []string{"id"})
		if err == nil || !strings.Contains(err.Error(), pkFieldsErr) {
			t.Fatalf("expected %q, got %v", pkFieldsErr, err)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_update_custom_primary_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := CustomPkObjects(db).BulkUpdate(ctx, nil, []string{"name"})
		if err == nil || !strings.Contains(err.Error(), pkFieldsErr) {
			t.Fatalf("expected %q, got %v", pkFieldsErr, err)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_update_inherited_primary_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := SpecialCategoryObjects(db).BulkUpdate(ctx, nil, []string{"id"})
		if err == nil || !strings.Contains(err.Error(), pkFieldsErr) {
			t.Fatalf("expected %q, got %v", pkFieldsErr, err)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_empty_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNumQueries(t, db, 0, func() {
			n, err := NoteObjects(db).BulkUpdate(ctx, nil, []string{"note"})
			ormtest.AssertNoError(t, err)
			if n != 0 {
				t.Fatalf("expected 0 rows updated, got %d", n)
			}
		})
	})

	suite.RunTestCase("BulkUpdateTests/test_large_batch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		objs := make([]*Note, 2000)
		for i := 0; i < 2000; i++ {
			n := NewNote()
			n.Note = fmt.Sprint(i)
			n.Misc = fmt.Sprint(i)
			objs[i] = n
		}
		_, err := NoteObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		notes, err := NoteObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		updated, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"note"})
		ormtest.AssertNoError(t, err)
		if updated != 2000 {
			t.Fatalf("expected 2000 updated, got %d", updated)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_updated_rows_when_passing_duplicates", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		note, err := NoteObjects(db).Create(ctx, orm.KV{"note": "test-note", "misc": "test"})
		ormtest.AssertNoError(t, err)
		updated, err := NoteObjects(db).BulkUpdate(ctx, []*Note{note, note}, []string{"note"})
		ormtest.AssertNoError(t, err)
		if updated != 1 {
			t.Fatalf("expected 1 updated, got %d", updated)
		}
		updated, err = NoteObjects(db).BulkUpdate(ctx, []*Note{note, note}, []string{"note"}, 1)
		ormtest.AssertNoError(t, err)
		if updated != 2 {
			t.Fatalf("expected 2 updated with batch_size=1, got %d", updated)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_only_concrete_fields_allowed", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := ValidObjects(db).Create(ctx, orm.KV{"valid": "test"})
		ormtest.AssertNoError(t, err)
		detail, err := DetailObjects(db).Create(ctx, orm.KV{"data": "test"})
		ormtest.AssertNoError(t, err)
		paragraph, err := ParagraphObjects(db).Create(ctx, orm.KV{"text": "test"})
		ormtest.AssertNoError(t, err)
		_, err = MemberObjects(db).Create(ctx, orm.KV{"name": "test", "details": detail})
		ormtest.AssertNoError(t, err)

		const msg = "bulk_update() can only be used with concrete fields."
		_, err = DetailObjects(db).BulkUpdate(ctx, []*Detail{detail}, []string{"member"})
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected %q, got %v", msg, err)
		}
		_, err = ParagraphObjects(db).BulkUpdate(ctx, []*Paragraph{paragraph}, []string{"page"})
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected %q, got %v", msg, err)
		}
		_, err = ValidObjects(db).BulkUpdate(ctx, []*Valid{obj}, []string{"parent"})
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected %q, got %v", msg, err)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_custom_db_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		m, err := CustomDbColumnObjects(db).Create(ctx, orm.KV{"custom_column": 1})
		ormtest.AssertNoError(t, err)
		m.CustomColumn = types.Null[int64]{V: 2, Valid: true}
		_, err = CustomDbColumnObjects(db).BulkUpdate(ctx, []*CustomDbColumn{m}, []string{"custom_column"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m.RefreshFromDB(ctx, db))
		if !m.CustomColumn.Valid || m.CustomColumn.V != 2 {
			t.Fatalf("expected CustomColumn=2, got %+v", m.CustomColumn)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_custom_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		pks := make([]*CustomPk, 10)
		want := make([]any, 10)
		for i := 0; i < 10; i++ {
			m, err := CustomPkObjects(db).Create(ctx, orm.KV{"name": fmt.Sprintf("pk-%d", i), "extra": ""})
			ormtest.AssertNoError(t, err)
			m.Extra = fmt.Sprintf("extra-%s", m.Name)
			pks[i] = m
			want[i] = m.Extra
		}
		_, err := CustomPkObjects(db).BulkUpdate(ctx, pks, []string{"extra"})
		ormtest.AssertNoError(t, err)
		got, err := CustomPkObjects(db).ValuesListFlat(ctx, "extra")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, want, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_falsey_pk_value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		order, err := OrderObjects(db).Create(ctx, orm.KV{"id": 0, "name": "test"})
		ormtest.AssertNoError(t, err)
		order.Name = types.Null[string]{V: "updated", Valid: true}
		_, err = OrderObjects(db).BulkUpdate(ctx, []*Order{order}, []string{"name"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, order.RefreshFromDB(ctx, db))
		if !order.Name.Valid || order.Name.V != "updated" {
			t.Fatalf("expected Name='updated', got %+v", order.Name)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_inherited_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cats := make([]*SpecialCategory, 10)
		wantNames := make([]any, 10)
		wantSpecial := make([]any, 10)
		for i := 0; i < 10; i++ {
			c, err := SpecialCategoryObjects(db).Create(ctx, orm.KV{"name": fmt.Sprint(i), "special_name": fmt.Sprint(i)})
			ormtest.AssertNoError(t, err)
			c.Name = fmt.Sprintf("test-%d", c.ID)
			c.SpecialName = fmt.Sprintf("special-test-%s", c.SpecialName)
			cats[i] = c
			wantNames[i] = c.Name
			wantSpecial[i] = c.SpecialName
		}
		_, err := SpecialCategoryObjects(db).BulkUpdate(ctx, cats, []string{"name", "special_name"})
		ormtest.AssertNoError(t, err)
		gotNames, err := SpecialCategoryObjects(db).ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotNames, wantNames, false)
		gotSpecial, err := SpecialCategoryObjects(db).ValuesListFlat(ctx, "special_name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotSpecial, wantSpecial, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_field_references", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		nums := make([]*Number, 10)
		for i := 0; i < 10; i++ {
			n, err := NumberObjects(db).Create(ctx, orm.KV{"num": 0})
			ormtest.AssertNoError(t, err)
			n.State().SetPendingExpr("num", orm.F("num").Add(1))
			nums[i] = n
		}
		_, err := NumberObjects(db).BulkUpdate(ctx, nums, []string{"num"})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Filter(orm.KV{"num": 1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, nums, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_f_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		notes := make([]*Note, 10)
		for i := 0; i < 10; i++ {
			n, err := NoteObjects(db).Create(ctx, orm.KV{"note": "test_note", "misc": "test_misc"})
			ormtest.AssertNoError(t, err)
			n.State().SetPendingExpr("misc", orm.F("note"))
			notes[i] = n
		}
		_, err := NoteObjects(db).BulkUpdate(ctx, notes, []string{"misc"})
		ormtest.AssertNoError(t, err)
		got, err := NoteObjects(db).Filter(orm.KV{"misc": "test_note"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, notes, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_booleanfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		inds := make([]*Individual, 10)
		for i := 0; i < 10; i++ {
			ind, err := IndividualObjects(db).Create(ctx, orm.KV{"alive": false})
			ormtest.AssertNoError(t, err)
			ind.Alive = true
			inds[i] = ind
		}
		_, err := IndividualObjects(db).BulkUpdate(ctx, inds, []string{"alive"})
		ormtest.AssertNoError(t, err)
		got, err := IndividualObjects(db).Filter(orm.KV{"alive": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, inds, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_ipaddressfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		for _, ip := range []string{"2001::1", "1.2.3.4"} {
			models := make([]*CustomDbColumn, 10)
			for i := 0; i < 10; i++ {
				m, err := CustomDbColumnObjects(db).Create(ctx, orm.KV{"ip_address": "0.0.0.0"})
				ormtest.AssertNoError(t, err)
				m.IPAddress = types.Null[string]{V: ip, Valid: true}
				models[i] = m
			}
			_, err := CustomDbColumnObjects(db).BulkUpdate(ctx, models, []string{"ip_address"})
			ormtest.AssertNoError(t, err)
			got, err := CustomDbColumnObjects(db).Filter(orm.KV{"ip_address": ip}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, got, models, false)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_datetime_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		articles := make([]*Article, 10)
		now := time.Now().UTC().Truncate(time.Microsecond)
		for i := 0; i < 10; i++ {
			a, err := ArticleObjects(db).Create(ctx, orm.KV{"name": fmt.Sprint(i), "created": now})
			ormtest.AssertNoError(t, err)
			articles[i] = a
		}
		pt := time.Date(1991, 10, 31, 0, 0, 0, 0, time.UTC)
		for _, a := range articles {
			a.Created = pt
		}
		_, err := ArticleObjects(db).BulkUpdate(ctx, articles, []string{"created"})
		ormtest.AssertNoError(t, err)
		got, err := ArticleObjects(db).Filter(orm.KV{"created": pt}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, articles, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_json_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("backend does not support supports_json_field")
		}
		objs := make([]*JSONFieldNullable, 10)
		for i := 0; i < 10; i++ {
			m := NewJSONFieldNullable()
			m.JsonField = types.Null[any]{V: map[string]any{"a": i}, Valid: true}
			objs[i] = m
		}
		_, err := JSONFieldNullableObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		fetched, err := JSONFieldNullableObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, obj := range fetched {
			mp := obj.JsonField.V.(map[string]any)
			var aVal float64
			switch x := mp["a"].(type) {
			case float64:
				aVal = x
			case int64:
				aVal = float64(x)
			case int:
				aVal = float64(x)
			}
			obj.JsonField = types.Null[any]{V: map[string]any{"c": aVal + 1}, Valid: true}
		}
		_, err = JSONFieldNullableObjects(db).BulkUpdate(ctx, fetched, []string{"json_field"})
		ormtest.AssertNoError(t, err)
		got, err := JSONFieldNullableObjects(db).Filter(orm.KV{"json_field__has_key": "c"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, fetched, false)
	})

	suite.RunTestCase("BulkUpdateTests/test_json_field_sql_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("backend does not support supports_json_field")
		}
		obj, err := JSONFieldNullableObjects(db).Create(ctx, orm.KV{"json_field": map[string]any{}})
		ormtest.AssertNoError(t, err)

		for _, tcCase := range []struct {
			label string
			apply func(*JSONFieldNullable)
		}{
			{"direct_none_assignment", func(o *JSONFieldNullable) {
				o.State().ClearPendingExprs()
				o.JsonField = types.Null[any]{}
			}},
			{"value_none_assignment", func(o *JSONFieldNullable) {
				o.State().SetPendingExpr("json_field", orm.NewValue(nil))
			}},
			{"expression_none_assignment", func(o *JSONFieldNullable) {
				c := orm.Coalesce(orm.NewValue(nil), orm.NewValue(nil))
				c.OutputField = orm.NewIntegerField("")
				o.State().SetPendingExpr("json_field", c)
			}},
		} {
			_, err := JSONFieldNullableObjects(db).Filter(orm.KV{"pk": obj.ID}).Update(ctx, orm.KV{"json_field": map[string]any{}})
			ormtest.AssertNoError(t, err)
			tcCase.apply(obj)
			_, err = JSONFieldNullableObjects(db).BulkUpdate(ctx, []*JSONFieldNullable{obj}, []string{"json_field"})
			ormtest.AssertNoError(t, err)
			obj.State().ClearPendingExprs()
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			got, err := JSONFieldNullableObjects(db).Filter(orm.KV{"json_field__isnull": true}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, got, []*JSONFieldNullable{obj})
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_nullable_fk_after_related_save", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		parent, err := RelatedObjectObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		child := NewSingleObject()
		parent.SetSingle(child)
		ormtest.AssertNoError(t, child.Save(ctx, db))
		_, err = RelatedObjectObjects(db).BulkUpdate(ctx, []*RelatedObject{parent}, []string{"single"})
		ormtest.AssertNoError(t, err)
		if !parent.SingleID.Valid || parent.SingleID.V != child.ID {
			t.Fatalf("expected SingleID=%d, got %+v", child.ID, parent.SingleID)
		}
		ormtest.AssertNoError(t, parent.RefreshFromDB(ctx, db))
		loadedChild, err := parent.Single(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SingleObject{loadedChild}, []*SingleObject{child})
	})

	suite.RunTestCase("BulkUpdateTests/test_unsaved_parent", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		parent, err := RelatedObjectObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		parent.SetSingle(NewSingleObject())
		_, err = RelatedObjectObjects(db).BulkUpdate(ctx, []*RelatedObject{parent}, []string{"single"})
		expected := "bulk_update() prohibited to prevent data loss due to unsaved related object 'single'."
		if err == nil || !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q, got %v", expected, err)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_unspecified_unsaved_parent", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		parent, err := RelatedObjectObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		parent.SetSingle(NewSingleObject())
		parent.F = types.Null[int64]{V: 42, Valid: true}
		_, err = RelatedObjectObjects(db).BulkUpdate(ctx, []*RelatedObject{parent}, []string{"f"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, parent.RefreshFromDB(ctx, db))
		if !parent.F.Valid || parent.F.V != 42 {
			t.Fatalf("expected F=42, got %+v", parent.F)
		}
		single, err := parent.Single(ctx, db)
		ormtest.AssertNoError(t, err)
		if single != nil {
			t.Fatalf("expected nil Single, got %+v", single)
		}
	})

	suite.RunTestCase("BulkUpdateTests/test_database_routing", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := context.Background()
		dbDefault, err := conn.Open("default", sqlite3.New(), ":memory:")
		ormtest.AssertNoError(t, err)
		defer dbDefault.Close()
		dbOther, err := conn.Open("other", sqlite3.New(), ":memory:")
		ormtest.AssertNoError(t, err)
		defer dbOther.Close()
		ormtest.AssertNoError(t, orm.CreateSchema(ctx, dbDefault, reg))
		ormtest.AssertNoError(t, orm.CreateSchema(ctx, dbOther, reg))

		conns := conn.NewConnections()
		conns.Add("default", dbDefault)
		conns.Add("other", dbOther)

		note, err := NoteObjects(dbOther).Create(ctx, orm.KV{"note": "create"})
		ormtest.AssertNoError(t, err)
		note.Note = "bulk_update"

		txCtx, cleanup, err := dbOther.BeginTestTransaction(ctx)
		ormtest.AssertNoError(t, err)
		defer func() { _ = cleanup() }()

		mgr := orm.NewManager[*Note](dbDefault, NoteMeta, orm.WithQuerySetConnections[*Note](conns))
		ormtest.AssertNumQueries(t, dbOther, 1, func() {
			_, berr := mgr.Using("other").BulkUpdate(txCtx, []*Note{note}, []string{"note"})
			ormtest.AssertNoError(t, berr)
		})
	})

	suite.RunTestCase("BulkUpdateTests/test_database_routing_batch_atomicity", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := context.Background()
		dbDefault, err := conn.Open("default", sqlite3.New(), ":memory:")
		ormtest.AssertNoError(t, err)
		defer dbDefault.Close()
		dbOther, err := conn.Open("other", sqlite3.New(), ":memory:")
		ormtest.AssertNoError(t, err)
		defer dbOther.Close()
		ormtest.AssertNoError(t, orm.CreateSchema(ctx, dbDefault, reg))
		ormtest.AssertNoError(t, orm.CreateSchema(ctx, dbOther, reg))

		conns := conn.NewConnections()
		conns.Add("default", dbDefault)
		conns.Add("other", dbOther)

		foodMgr := orm.NewManager[*Food](dbDefault, FoodMeta, orm.WithQuerySetConnections[*Food](conns))
		f1, err := foodMgr.Using("other").Create(ctx, orm.KV{"name": "Banana"})
		ormtest.AssertNoError(t, err)
		f2, err := foodMgr.Using("other").Create(ctx, orm.KV{"name": "Apple"})
		ormtest.AssertNoError(t, err)
		f1.Name = "Kiwi"
		f2.Name = "Kiwi"
		_, err = foodMgr.Using("other").BulkUpdate(ctx, []*Food{f1, f2}, []string{"name"}, 1)
		ormtest.AssertIntegrityError(t, err)
		exists, err := FoodObjects(dbOther).Filter(orm.KV{"name": "Kiwi"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatal("expected Kiwi not to exist after batch atomicity rollback")
		}
	})
}
