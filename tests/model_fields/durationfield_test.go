package model_fields

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsDuration(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	tc.RunCtx("TestSaveLoad/test_simple_roundtrip", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dur := types.Duration(8999999999999999 * time.Microsecond)
		_, err := DurationModelObjects(db).Create(ctx, map[string]any{"field": dur})
		ormtest.AssertNoError(t, err)
		loaded, err := DurationModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field != dur {
			t.Fatalf("got %v, want %v", loaded.Field, dur)
		}
	})

	tc.RunCtx("TestSaveLoad/test_create_empty", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := NullDurationModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		loaded, err := NullDurationModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field.Valid {
			t.Fatalf("expected None, got %+v", loaded.Field)
		}
	})

	tc.RunCtx("TestSaveLoad/test_fractional_seconds", func(t *testing.T, ctx context.Context, db *conn.DB) {
		val := types.Duration(2050 * time.Millisecond)
		d, err := DurationModelObjects(db).Create(ctx, map[string]any{"field": val})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, d.RefreshFromDB(ctx, db))
		if d.Field != val {
			t.Fatalf("got %v, want %v", d.Field, val)
		}
	})

	tc.RunCtx("TestQuerying/test_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d1, err := DurationModelObjects(db).Create(ctx, map[string]any{"field": types.Duration(24 * time.Hour)})
		ormtest.AssertNoError(t, err)
		_, err = DurationModelObjects(db).Create(ctx, map[string]any{"field": types.Duration(time.Second)})
		ormtest.AssertNoError(t, err)
		_, err = DurationModelObjects(db).Create(ctx, map[string]any{"field": types.Duration(-time.Second)})
		ormtest.AssertNoError(t, err)

		rows, err := DurationModelObjects(db).Filter(orm.KV{"field": types.Duration(24 * time.Hour)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].ID != d1.ID {
			t.Fatalf("got %+v, want [%d]", rows, d1.ID)
		}
	})

	tc.RunCtx("TestQuerying/test_gt", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d1, err := DurationModelObjects(db).Create(ctx, map[string]any{"field": types.Duration(24 * time.Hour)})
		ormtest.AssertNoError(t, err)
		d2, err := DurationModelObjects(db).Create(ctx, map[string]any{"field": types.Duration(time.Second)})
		ormtest.AssertNoError(t, err)
		_, err = DurationModelObjects(db).Create(ctx, map[string]any{"field": types.Duration(-time.Second)})
		ormtest.AssertNoError(t, err)

		rows, err := DurationModelObjects(db).Filter(orm.KV{"field__gt": types.Duration(0)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || (rows[0].ID != d1.ID && rows[1].ID != d1.ID) || (rows[0].ID != d2.ID && rows[1].ID != d2.ID) {
			t.Fatalf("got %+v, want {%d, %d}", rows, d1.ID, d2.ID)
		}
	})

	t.Run("TestSerialization/test_dumping", func(t *testing.T) {
		dur := types.Duration(25 * time.Hour)
		payload := []map[string]any{
			{
				"model":  "model_fields.durationmodel",
				"pk":     nil,
				"fields": map[string]any{"field": types.FormatDurationDjango(dur)},
			},
		}
		b, err := json.Marshal(payload)
		ormtest.AssertNoError(t, err)
		var decoded []map[string]any
		ormtest.AssertNoError(t, json.Unmarshal(b, &decoded))
		fields := decoded[0]["fields"].(map[string]any)
		if fields["field"] != "1 01:00:00" {
			t.Fatalf("serialized duration = %q, want \"1 01:00:00\"", fields["field"])
		}
	})

	t.Run("TestSerialization/test_loading", func(t *testing.T) {
		const raw = `[{"fields": {"field": "1 01:00:00"}, "model": "model_fields.durationmodel", "pk": null}]`
		var decoded []struct {
			Fields struct {
				Field string `json:"field"`
			} `json:"fields"`
		}
		ormtest.AssertNoError(t, json.Unmarshal([]byte(raw), &decoded))
		var dur types.Duration
		ormtest.AssertNoError(t, dur.Scan(decoded[0].Fields.Field))
		if dur != types.Duration(25*time.Hour) {
			t.Fatalf("got %v, want %v", dur, 25*time.Hour)
		}
	})

	t.Run("TestValidation/test_invalid_string", func(t *testing.T) {
		f := orm.NewDurationField("field")
		_, err := orm.CleanField(f, "not a datetime", nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "invalid" {
			t.Fatalf("expected code=invalid, got %+v", err)
		}
		want := "“not a datetime” value has an invalid format. It must be in [DD] [[HH:]MM:]ss[.uuuuuu] format."
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("got %q, want substring %q", err.Error(), want)
		}
	})

	t.Run("TestFormField/test_formfield", func(t *testing.T) {
		f := orm.NewDurationField("field")
		if f.InternalType() != "DurationField" {
			t.Fatalf("got %q", f.InternalType())
		}
	})
}
