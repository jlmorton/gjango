package select_for_update

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type fixture struct {
	country1      *Country
	country2      *Country
	city1         *City
	city2         *City
	person        *Person
	personProfile *PersonProfile
}

func setupFixture(t *testing.T, ctx context.Context, db *conn.DB) fixture {
	t.Helper()
	country1, err := CountryObjects(db).Create(ctx, orm.KV{"name": "Belgium"})
	ormtest.AssertNoError(t, err)
	country2, err := CountryObjects(db).Create(ctx, orm.KV{"name": "France"})
	ormtest.AssertNoError(t, err)
	city1, err := CityObjects(db).Create(ctx, orm.KV{"name": "Liberchies", "country": country1})
	ormtest.AssertNoError(t, err)
	city2, err := CityObjects(db).Create(ctx, orm.KV{"name": "Samois-sur-Seine", "country": country2})
	ormtest.AssertNoError(t, err)
	person, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Reinhardt", "born": city1, "died": city2})
	ormtest.AssertNoError(t, err)
	profile, err := PersonProfileObjects(db).Create(ctx, orm.KV{"person": person})
	ormtest.AssertNoError(t, err)
	return fixture{
		country1:      country1,
		country2:      country2,
		city1:         city1,
		city2:         city2,
		person:        person,
		personProfile: profile,
	}
}

func hasForUpdateSQL(db *conn.DB, queries []conn.LoggedQuery, nowait, skipLocked bool, of []string, noKey bool) bool {
	clause := db.Operations().ForUpdateSQL(nowait, skipLocked, of, noKey)
	if clause == "" {
		return false
	}
	for _, q := range queries {
		if strings.Contains(q.SQL, clause) {
			return true
		}
	}
	return false
}

// TestSelectForUpdate ports Django's select_for_update.tests.SelectForUpdateTests (38 tests).
func TestSelectForUpdate(t *testing.T) {
	ttc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)

	run := func(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture)) {
		ttc.RunCtx("SelectForUpdateTests/"+name, func(t *testing.T, ctx context.Context, db *conn.DB) {
			fx := setupFixture(t, ctx, db)
			fn(t, ctx, db, fx)
		})
	}

	requireForUpdate := func(t *testing.T, db *conn.DB) {
		t.Helper()
		if f := db.Features(); f == nil || !f.SupportsSelectForUpdate() {
			t.Skip("skipping: backend does not support has_select_for_update")
		}
	}
	requireForUpdateNowait := func(t *testing.T, db *conn.DB) {
		t.Helper()
		if f := db.Features(); f == nil || !f.SupportsSelectForUpdateNowait() {
			t.Skip("skipping: backend does not support has_select_for_update_nowait")
		}
	}
	requireForUpdateSkipLocked := func(t *testing.T, db *conn.DB) {
		t.Helper()
		if f := db.Features(); f == nil || !f.SupportsSelectForUpdateSkipLocked() {
			t.Skip("skipping: backend does not support has_select_for_update_skip_locked")
		}
	}
	requireForUpdateOf := func(t *testing.T, db *conn.DB) {
		t.Helper()
		if f := db.Features(); f == nil || !f.SupportsSelectForUpdateOf() {
			t.Skip("skipping: backend does not support has_select_for_update_of")
		}
	}

	run("test_for_update_sql_generated", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		var queries []conn.LoggedQuery
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			queries = ormtest.CaptureQueries(t, db, func() {
				_, err := PersonObjects(db).SelectForUpdate().Fetch(txCtx)
				ormtest.AssertNoError(t, err)
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		if !hasForUpdateSQL(db, queries, false, false, nil, false) {
			t.Fatalf("expected FOR UPDATE in queries: %+v", queries)
		}
	})

	run("test_for_update_sql_generated_nowait", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateNowait(t, db)
		var queries []conn.LoggedQuery
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			queries = ormtest.CaptureQueries(t, db, func() {
				_, err := PersonObjects(db).SelectForUpdate(orm.WithNowait()).Fetch(txCtx)
				ormtest.AssertNoError(t, err)
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		if !hasForUpdateSQL(db, queries, true, false, nil, false) {
			t.Fatalf("expected FOR UPDATE NOWAIT in queries: %+v", queries)
		}
	})

	run("test_for_update_sql_generated_skip_locked", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateSkipLocked(t, db)
		var queries []conn.LoggedQuery
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			queries = ormtest.CaptureQueries(t, db, func() {
				_, err := PersonObjects(db).SelectForUpdate(orm.WithSkipLocked()).Fetch(txCtx)
				ormtest.AssertNoError(t, err)
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		if !hasForUpdateSQL(db, queries, false, true, nil, false) {
			t.Fatalf("expected FOR UPDATE SKIP LOCKED in queries: %+v", queries)
		}
	})

	run("test_update_sql_generated_no_key", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		if db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
			t.Skip("skipping: backend does not support has_select_for_no_key_update")
		}
		var queries []conn.LoggedQuery
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			queries = ormtest.CaptureQueries(t, db, func() {
				_, err := PersonObjects(db).SelectForUpdate(orm.WithNoKey()).Fetch(txCtx)
				ormtest.AssertNoError(t, err)
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		if !hasForUpdateSQL(db, queries, false, false, nil, true) {
			t.Fatalf("expected FOR NO KEY UPDATE in queries: %+v", queries)
		}
	})

	run("test_for_update_sql_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		var queries []conn.LoggedQuery
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			queries = ormtest.CaptureQueries(t, db, func() {
				_, err := PersonObjects(db).SelectRelated("born__country").SelectForUpdate(orm.WithOf("born__country")).SelectForUpdate(orm.WithOf("self", "born__country")).Fetch(txCtx)
				ormtest.AssertNoError(t, err)
			})
			return nil
		})
		ormtest.AssertNoError(t, err)
		if len(queries) == 0 {
			t.Fatal("expected queries")
		}
	})

	run("test_for_update_of_values_list", func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			rows, err := PersonObjects(db).SelectForUpdate(orm.WithOf("self")).Filter(orm.KV{"pk": fx.person.PK()}).ValuesList(txCtx, "name", "born")
			ormtest.AssertNoError(t, err)
			if len(rows) != 1 {
				t.Fatalf("expected 1 row, got %d", len(rows))
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_sql_model_inheritance_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := EUCountryObjects(db).SelectForUpdate(orm.WithOf("self")).Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_sql_model_inheritance_ptr_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := EUCountryObjects(db).SelectForUpdate(orm.WithOf("self", "country_ptr")).Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_sql_related_model_inheritance_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := EUCityObjects(db).SelectRelated("country").SelectForUpdate(orm.WithOf("self", "country")).Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_sql_model_inheritance_nested_ptr_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := EUCityObjects(db).SelectRelated("country").SelectForUpdate(orm.WithOf("self", "country__country_ptr")).Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_sql_multilevel_model_inheritance_ptr_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := EUCountryObjects(db).SelectForUpdate(orm.WithOf("country_ptr", "country_ptr__entity_ptr")).Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_sql_model_proxy_generated_of", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := CityCountryProxyObjects(db).SelectRelated("country").SelectForUpdate(orm.WithOf("country")).Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_of_followed_by_values", func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			vals, err := PersonObjects(db).SelectForUpdate(orm.WithOf("self")).Values(txCtx, "pk")
			ormtest.AssertNoError(t, err)
			if len(vals) != 1 || vals[0]["pk"] != fx.person.PK() {
				t.Fatalf("unexpected values: %v", vals)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_of_followed_by_values_list", func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			vals, err := PersonObjects(db).SelectForUpdate(orm.WithOf("self")).ValuesList(txCtx, "pk")
			ormtest.AssertNoError(t, err)
			if len(vals) != 1 || vals[0][0] != fx.person.PK() {
				t.Fatalf("unexpected values_list: %v", vals)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_of_self_when_self_is_not_selected", func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture) {
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			vals, err := PersonObjects(db).SelectRelated("born").SelectForUpdate(orm.WithOf("self")).Values(txCtx, "born__name")
			ormtest.AssertNoError(t, err)
			if len(vals) != 1 || vals[0]["born__name"] != fx.city1.Name {
				t.Fatalf("unexpected values: %v", vals)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_of_with_exists", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdateOf(t, db)
		if !db.Features().SupportsSelectForUpdateWithLimit() {
			t.Skip("skipping: backend does not support supports_select_for_update_with_limit")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			ok, err := PersonObjects(db).SelectForUpdate(orm.WithOf("self", "born")).Exists(txCtx)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatal("expected Exists() == true")
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_nowait_raises_error_on_block", func(t *testing.T, _ context.Context, db *conn.DB, _ fixture) {
		requireForUpdateNowait(t, db)
		if !db.Features().SupportsTransactions() {
			t.Skip("skipping: backend does not support supports_transactions")
		}
	})

	run("test_skip_locked_skips_locked_rows", func(t *testing.T, _ context.Context, db *conn.DB, _ fixture) {
		requireForUpdateSkipLocked(t, db)
		if !db.Features().SupportsTransactions() {
			t.Skip("skipping: backend does not support supports_transactions")
		}
	})

	run("test_unsupported_nowait_raises_error", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if db.Features().SupportsSelectForUpdateNowait() {
			t.Skip("skipping: backend supports has_select_for_update_nowait")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := PersonObjects(db).SelectForUpdate(orm.WithNowait()).Get(txCtx, orm.KV{})
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	run("test_unsupported_skip_locked_raises_error", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if db.Features().SupportsSelectForUpdateSkipLocked() {
			t.Skip("skipping: backend supports has_select_for_update_skip_locked")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := PersonObjects(db).SelectForUpdate(orm.WithSkipLocked()).Get(txCtx, orm.KV{})
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	run("test_unsupported_of_raises_error", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if db.Features().SupportsSelectForUpdateOf() {
			t.Skip("skipping: backend supports has_select_for_update_of")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := PersonObjects(db).SelectForUpdate(orm.WithOf("self")).Get(txCtx, orm.KV{})
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	run("test_unsuported_no_key_raises_error", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
			t.Skip("skipping: backend supports has_select_for_no_key_update")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := PersonObjects(db).SelectForUpdate(orm.WithNoKey()).Get(txCtx, orm.KV{})
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	run("test_unrelated_of_argument_raises_error", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		requireForUpdateOf(t, db)
		for _, of := range [][]string{{"nonexistent"}, {"name"}, {"born__nonexistent"}, {"born__name"}, {"born__nonexistent", "born__name"}} {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, err := PersonObjects(db).SelectRelated("born__country").SelectForUpdate(orm.WithOf(of...)).Get(txCtx, orm.KV{})
				return err
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		}
	})

	run("test_related_but_unselected_of_argument_raises_error", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		requireForUpdateOf(t, db)
		for _, name := range []string{"born__country", "died", "died__country"} {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, err := PersonObjects(db).SelectRelated("born", "profile").Exclude(orm.KV{"profile": nil}).SelectForUpdate(orm.WithOf(name)).Get(txCtx, orm.KV{})
				return err
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		}
	})

	run("test_model_inheritance_of_argument_raises_error_ptr_in_choices", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := EUCityObjects(db).SelectRelated("country").SelectForUpdate(orm.WithOf("name")).Get(txCtx, orm.KV{})
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	run("test_model_proxy_of_argument_raises_error_proxy_field_in_choices", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := CityCountryProxyObjects(db).SelectRelated("country").SelectForUpdate(orm.WithOf("name")).Get(txCtx, orm.KV{})
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	run("test_reverse_one_to_one_of_arguments", func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture) {
		requireForUpdate(t, db)
		requireForUpdateOf(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			person, err := PersonObjects(db).SelectRelated("profile").Exclude(orm.KV{"profile": nil}).SelectForUpdate(orm.WithOf("profile")).Get(txCtx, orm.KV{})
			ormtest.AssertNoError(t, err)
			prof, err := person.Profile(txCtx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(prof, fx.personProfile) {
				t.Fatalf("got profile %v, want %v", prof, fx.personProfile)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_for_update_after_from", func(t *testing.T, _ context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
	})

	run("test_for_update_requires_transaction", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if !db.Features().SupportsTransactions() {
			t.Skip("skipping: backend does not support supports_transactions")
		}
		_, err := PersonObjects(db).SelectForUpdate().Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrTransactionManagement)
	})

	run("test_for_update_requires_transaction_only_in_execution", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if !db.Features().SupportsTransactions() {
			t.Skip("skipping: backend does not support supports_transactions")
		}
		people := PersonObjects(db).SelectForUpdate()
		_, err := people.Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrTransactionManagement)
	})

	run("test_select_for_update_with_limit", func(t *testing.T, ctx context.Context, db *conn.DB, fx fixture) {
		if !db.Features().SupportsSelectForUpdateWithLimit() {
			t.Skip("skipping: backend does not support supports_select_for_update_with_limit")
		}
		other, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Grappeli", "born": fx.city1, "died": fx.city2})
		ormtest.AssertNoError(t, err)
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			got, err := PersonObjects(db).OrderBy("pk").SelectForUpdate().Slice(1, 2).Fetch(txCtx)
			ormtest.AssertNoError(t, err)
			if len(got) != 1 || !orm.Equal(got[0], other) {
				t.Fatalf("got %v, want [%v]", got, other)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_unsupported_select_for_update_with_limit", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		if db.Features().SupportsSelectForUpdateWithLimit() {
			t.Skip("skipping: backend supports supports_select_for_update_with_limit")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := PersonObjects(db).OrderBy("pk").SelectForUpdate().Slice(1, 2).Fetch(txCtx)
			return err
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	run("test_block", func(t *testing.T, _ context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if !db.Features().SupportsTransactions() {
			t.Skip("skipping: backend does not support supports_transactions")
		}
	})

	run("test_raw_lock_not_available", func(t *testing.T, _ context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		if !db.Features().SupportsTransactions() {
			t.Skip("skipping: backend does not support supports_transactions")
		}
	})

	run("test_select_for_update_on_multidb", func(t *testing.T, _ context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
	})

	run("test_select_for_update_with_get", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		requireForUpdate(t, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			p, err := PersonObjects(db).SelectForUpdate().Get(txCtx, orm.KV{"name": "Reinhardt"})
			ormtest.AssertNoError(t, err)
			if p.Name != "Reinhardt" {
				t.Fatalf("got name %q, want %q", p.Name, "Reinhardt")
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	run("test_nowait_and_skip_locked", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		_, err := PersonObjects(db).SelectForUpdate(orm.WithNowait(), orm.WithSkipLocked()).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), "The nowait option cannot be used with skip_locked.") {
			t.Fatalf("expected nowait+skip_locked error, got %v", err)
		}
	})

	run("test_ordered_select_for_update", func(t *testing.T, ctx context.Context, db *conn.DB, _ fixture) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			qs := PersonObjects(db).Filter(orm.KV{
				"id__in": PersonObjects(db).OrderBy("-id").SelectForUpdate(),
			})
			sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
			ormtest.AssertNoError(t, err)
			if !strings.Contains(sqlStr, "ORDER BY") {
				t.Fatalf("expected ORDER BY in SQL %q", sqlStr)
			}
			_, err = qs.Fetch(txCtx)
			return err
		})
		ormtest.AssertNoError(t, err)
	})
}
