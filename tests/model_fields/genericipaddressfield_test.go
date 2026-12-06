package model_fields

import (
	"context"
	"errors"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsGenericIPAddress(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	t.Run("GenericIPAddressFieldTests/test_genericipaddressfield_formfield_protocol", func(t *testing.T) {
		fV4 := orm.NewGenericIPAddressField("ip", func(bf *orm.BaseField) {
			if bf.Extra == nil {
				bf.Extra = map[string]any{}
			}
			bf.Extra["protocol"] = "IPv4"
		})
		if _, err := orm.CleanField(fV4, "::1", nil); err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected IPv4 ValidationError for ::1, got %v", err)
		}

		fV6 := orm.NewGenericIPAddressField("ip", func(bf *orm.BaseField) {
			if bf.Extra == nil {
				bf.Extra = map[string]any{}
			}
			bf.Extra["protocol"] = "IPv6"
		})
		if _, err := orm.CleanField(fV6, "127.0.0.1", nil); err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected IPv6 ValidationError for 127.0.0.1, got %v", err)
		}
	})

	tc.RunCtx("GenericIPAddressFieldTests/test_null_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := GenericIPAddressObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		o, err := GenericIPAddressObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if o.IP.Valid {
			t.Fatalf("expected nil ip, got %+v", o.IP)
		}
	})

	tc.RunCtx("GenericIPAddressFieldTests/test_blank_string_saved_as_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		o, err := GenericIPAddressObjects(db).Create(ctx, map[string]any{"ip": ""})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, o.RefreshFromDB(ctx, db))
		if o.IP.Valid {
			t.Fatalf("after Create('') expected nil ip, got %+v", o.IP)
		}
		_, err = GenericIPAddressObjects(db).Update(ctx, orm.KV{"ip": ""})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, o.RefreshFromDB(ctx, db))
		if o.IP.Valid {
			t.Fatalf("after Update('') expected nil ip, got %+v", o.IP)
		}
	})

	tc.RunCtx("GenericIPAddressFieldTests/test_save_load", func(t *testing.T, ctx context.Context, db *conn.DB) {
		inst, err := GenericIPAddressObjects(db).Create(ctx, map[string]any{"ip": "::1"})
		ormtest.AssertNoError(t, err)
		loaded, err := GenericIPAddressObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.IP != inst.IP {
			t.Fatalf("got %+v, want %+v", loaded.IP, inst.IP)
		}
	})
}
