package bulk_create

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func newData() []*Country {
	c1 := NewCountry()
	c1.Name = "United States of America"
	c1.IsoTwoLetter = "US"
	c2 := NewCountry()
	c2.Name = "The Netherlands"
	c2.IsoTwoLetter = "NL"
	c3 := NewCountry()
	c3.Name = "Germany"
	c3.IsoTwoLetter = "DE"
	c4 := NewCountry()
	c4.Name = "Czech Republic"
	c4.IsoTwoLetter = "CZ"
	return []*Country{c1, c2, c3, c4}
}

func assertCount[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int64, label string) {
	t.Helper()
	got, err := qs.Count(ctx)
	ormtest.AssertNoError(t, err)
	if got != want {
		t.Fatalf("%s: Count() = %d, want %d", label, got, want)
	}
}

func assertErrMsg(t *testing.T, err error, target error, substr string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, target)
	if substr != "" && !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error message containing %q, got %q", substr, err.Error())
	}
}

// TestBulkCreateTests ports Django's bulk_create.tests.BulkCreateTests (52 tests).
func TestBulkCreateTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_simple", func(t *testing.T, ctx context.Context, db *conn.DB) {
		data := newData()
		created, err := CountryObjects(db).BulkCreate(ctx, data)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, created, data, true)
		ormtest.AssertQuerySetEqualTransform(
			t,
			ctx,
			CountryObjects(db).OrderBy("-name"),
			[]string{
				"United States of America",
				"The Netherlands",
				"Germany",
				"Czech Republic",
			},
			func(c *Country) string { return c.Name },
		)

		createdEmpty, err := CountryObjects(db).BulkCreate(ctx, nil)
		ormtest.AssertNoError(t, err)
		if len(createdEmpty) != 0 {
			t.Fatalf("expected empty slice, got %v", createdEmpty)
		}
		assertCount(t, ctx, CountryObjects(db).All(), 4, "Country")
	})

	tc.RunCtx("test_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		data := newData()
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, err := CountryObjects(db).BulkCreate(txCtx, data)
			return err
		})
	})

	tc.RunCtx("test_long_non_ascii_text", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		c := NewCountry()
		c.Description = strings.Repeat("Ж", 3000)
		_, err := CountryObjects(db).BulkCreate(ctx, []*Country{c})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, CountryObjects(db).All(), 1, "Country")
	})

	tc.RunCtx("test_long_and_short_text", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		c1 := NewCountry()
		c1.Description = strings.Repeat("a", 4001)
		c1.IsoTwoLetter = "A"
		c2 := NewCountry()
		c2.Description = "a"
		c2.IsoTwoLetter = "B"
		c3 := NewCountry()
		c3.Description = strings.Repeat("Ж", 2001)
		c3.IsoTwoLetter = "C"
		c4 := NewCountry()
		c4.Description = "Ж"
		c4.IsoTwoLetter = "D"
		_, err := CountryObjects(db).BulkCreate(ctx, []*Country{c1, c2, c3, c4})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, CountryObjects(db).All(), 4, "Country")
	})

	tc.RunCtx("test_multi_table_inheritance_unsupported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		expectedMsg := "Can't bulk create a multi-table inherited model"
		p := NewPizzeria()
		p.Name = "The Art of Pizza"
		_, err := PizzeriaObjects(db).BulkCreate(ctx, []*Pizzeria{p})
		assertErrMsg(t, err, dberr.ErrFieldError, expectedMsg)

		pmc := NewProxyMultiCountry()
		pmc.Name = "Fillory"
		pmc.IsoTwoLetter = "FL"
		_, err = ProxyMultiCountryObjects(db).BulkCreate(ctx, []*ProxyMultiCountry{pmc})
		assertErrMsg(t, err, dberr.ErrFieldError, expectedMsg)

		pmpc := NewProxyMultiProxyCountry()
		pmpc.Name = "Fillory"
		pmpc.IsoTwoLetter = "FL"
		_, err = ProxyMultiProxyCountryObjects(db).BulkCreate(ctx, []*ProxyMultiProxyCountry{pmpc})
		assertErrMsg(t, err, dberr.ErrFieldError, expectedMsg)
	})

	tc.RunCtx("test_proxy_inheritance_supported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pc := NewProxyCountry()
		pc.Name = "Qwghlm"
		pc.IsoTwoLetter = "QW"
		c := NewCountry()
		c.Name = "Tortall"
		c.IsoTwoLetter = "TA"

		_, err := orm.NewManager[orm.Model](db, ProxyCountryMeta).BulkCreate(ctx, []orm.Model{pc, c})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(
			t,
			ctx,
			ProxyCountryObjects(db).All(),
			[]string{"Qwghlm", "Tortall"},
			func(p *ProxyCountry) string { return p.Name },
			false,
		)

		ppc := NewProxyProxyCountry()
		ppc.Name = "Netherlands"
		ppc.IsoTwoLetter = "NT"
		_, err = ProxyProxyCountryObjects(db).BulkCreate(ctx, []*ProxyProxyCountry{ppc})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(
			t,
			ctx,
			ProxyProxyCountryObjects(db).All(),
			[]string{"Qwghlm", "Tortall", "Netherlands"},
			func(p *ProxyProxyCountry) string { return p.Name },
			false,
		)
	})

	tc.RunCtx("test_non_auto_increment_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var states []*State
		for _, s := range []string{"IL", "NY", "CA", "ME"} {
			st := NewState()
			st.TwoLetterCode = s
			states = append(states, st)
		}
		_, err := StateObjects(db).BulkCreate(ctx, states)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(
			t,
			ctx,
			StateObjects(db).OrderBy("two_letter_code"),
			[]string{"CA", "IL", "ME", "NY"},
			func(s *State) string { return s.TwoLetterCode },
		)
	})

	tc.RunCtx("test_non_auto_increment_pk_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		var states []*State
		for _, s := range []string{"IL", "NY", "CA", "ME"} {
			st := NewState()
			st.TwoLetterCode = s
			states = append(states, st)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, err := StateObjects(db).BulkCreate(txCtx, states)
			return err
		})
		ormtest.AssertQuerySetEqualTransform(
			t,
			ctx,
			StateObjects(db).OrderBy("two_letter_code"),
			[]string{"CA", "IL", "ME", "NY"},
			func(s *State) string { return s.TwoLetterCode },
		)
	})

	tc.RunCtx("test_zero_as_autoval", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().AllowsAutoPK0() {
			t.Skip("backend allows auto_pk_0")
		}
		valid := NewCountry()
		valid.Name = "Germany"
		valid.IsoTwoLetter = "DE"
		invalid := NewCountry()
		invalid.ID = 0
		invalid.Name = "Poland"
		invalid.IsoTwoLetter = "PL"
		_, err := CountryObjects(db).BulkCreate(ctx, []*Country{valid, invalid})
		assertErrMsg(t, err, dberr.ErrFieldError, "The database backend does not accept 0 as a value for AutoField.")
	})

	tc.RunCtx("test_batch_same_vals", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r1 := NewRestaurant()
		r1.Name = "foo"
		r2 := NewRestaurant()
		r2.Name = "foo"
		_, err := RestaurantObjects(db).BulkCreate(ctx, []*Restaurant{r1, r2})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, RestaurantObjects(db).All(), 2, "Restaurant")
	})

	tc.RunCtx("test_large_batch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := make([]*TwoFields, 1001)
		for i := 0; i < 1001; i++ {
			tf := NewTwoFields()
			tf.F1 = int64(i)
			tf.F2 = int64(i + 1)
			objs[i] = tf
		}
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 1001, "TwoFields")
		assertCount(t, ctx, TwoFieldsObjects(db).Filter(orm.KV{"f1__gte": 450, "f1__lte": 550}), 101, "f1 range")
		assertCount(t, ctx, TwoFieldsObjects(db).Filter(orm.KV{"f2__gte": 901}), 101, "f2 gte")
	})

	tc.RunCtx("test_large_single_field_batch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		objs := make([]*Restaurant, 501)
		for i := range objs {
			objs[i] = NewRestaurant()
		}
		_, err := RestaurantObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("test_large_batch_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		objs := make([]*TwoFields, 1001)
		for i := 0; i < 1001; i++ {
			tf := NewTwoFields()
			tf.F1 = int64(i)
			tf.F2 = int64(i + 1)
			objs[i] = tf
		}
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(txCtx context.Context) error {
			_, err := TwoFieldsObjects(db).BulkCreate(txCtx, objs)
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) >= 10 {
			t.Fatalf("expected < 10 queries, got %d", len(queries))
		}
	})

	tc.RunCtx("test_large_batch_mixed", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := make([]*TwoFields, 0, 1000)
		var idRange []int64
		for i := 100000; i < 101000; i++ {
			tf := NewTwoFields()
			if i%2 == 0 {
				tf.ID = int64(i)
				idRange = append(idRange, int64(i))
			}
			tf.F1 = int64(i)
			tf.F2 = int64(i + 1)
			objs = append(objs, tf)
		}
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 1000, "TwoFields")
		assertCount(t, ctx, TwoFieldsObjects(db).Filter(orm.KV{"id__in": idRange}), 500, "id__in")
		assertCount(t, ctx, TwoFieldsObjects(db).Exclude(orm.KV{"id__in": idRange}), 500, "exclude id__in")
	})

	tc.RunCtx("test_large_batch_mixed_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		objs := make([]*TwoFields, 0, 1000)
		for i := 100000; i < 101000; i++ {
			tf := NewTwoFields()
			if i%2 == 0 {
				tf.ID = int64(i)
			}
			tf.F1 = int64(i)
			tf.F2 = int64(i + 1)
			objs = append(objs, tf)
		}
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(txCtx context.Context) error {
			_, err := TwoFieldsObjects(db).BulkCreate(txCtx, objs)
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) >= 10 {
			t.Fatalf("expected < 10 queries, got %d", len(queries))
		}
	})

	tc.RunCtx("test_explicit_batch_size", func(t *testing.T, ctx context.Context, db *conn.DB) {
		makeObjs := func() []*TwoFields {
			objs := make([]*TwoFields, 4)
			for i := 0; i < 4; i++ {
				tf := NewTwoFields()
				tf.F1 = int64(i)
				tf.F2 = int64(i)
				objs[i] = tf
			}
			return objs
		}
		for _, bs := range []int{1, 2, 3, 4} {
			_, err := TwoFieldsObjects(db).BulkCreate(ctx, makeObjs(), orm.WithBatchSize(bs))
			ormtest.AssertNoError(t, err)
			assertCount(t, ctx, TwoFieldsObjects(db).All(), 4, fmt.Sprintf("batch_size=%d", bs))
			_, _, err = TwoFieldsObjects(db).All().Delete(ctx)
			ormtest.AssertNoError(t, err)
		}
	})

	tc.RunCtx("test_empty_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := NoFieldsObjects(db).BulkCreate(ctx, []*NoFields{NewNoFields(), NewNoFields()})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, NoFieldsObjects(db).All(), 2, "NoFields")
	})

	tc.RunCtx("test_explicit_batch_size_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		makeObjs := func() []*TwoFields {
			objs := make([]*TwoFields, 100)
			for i := 0; i < 100; i++ {
				tf := NewTwoFields()
				tf.F1 = int64(i)
				tf.F2 = int64(i)
				objs[i] = tf
			}
			return objs
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, err := TwoFieldsObjects(db).BulkCreate(txCtx, makeObjs(), orm.WithBatchSize(50))
			return err
		})
		_, _, err := TwoFieldsObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, err := TwoFieldsObjects(db).BulkCreate(txCtx, makeObjs(), orm.WithBatchSize(100))
			return err
		})
	})

	tc.RunCtx("test_explicit_batch_size_respects_max_batch_size", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		objs := make([]*Country, 1000)
		for i := 0; i < 1000; i++ {
			c := NewCountry()
			c.Name = fmt.Sprintf("Country %d", i)
			objs[i] = c
		}
		maxBatchSize := len(objs)
		if maxP := db.Features().MaxQueryParams(); maxP > 0 {
			bs := maxP / 3 // fields = ["name", "iso_two_letter", "description"]
			if bs < 1 {
				bs = 1
			}
			if bs < maxBatchSize {
				maxBatchSize = bs
			}
		}
		expectedQueries := int(math.Ceil(float64(len(objs)) / float64(maxBatchSize)))
		ormtest.AssertNumQueriesCtx(t, ctx, db, expectedQueries, func(txCtx context.Context) error {
			_, err := CountryObjects(db).BulkCreate(txCtx, objs, orm.WithBatchSize(maxBatchSize+1))
			return err
		})
	})

	tc.RunCtx("test_bulk_insert_expressions", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		r1 := NewRestaurant()
		r1.Name = "Sam's Shake Shack"
		r2 := NewRestaurant()
		r2.State().SetPendingExpr("name", orm.Lower(orm.NewValue("Betty's Beetroot Bar")))
		_, err := RestaurantObjects(db).BulkCreate(ctx, []*Restaurant{r1, r2})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, RestaurantObjects(db).Filter(orm.KV{"name": "betty's beetroot bar"}), 1, "Lower expression")
	})

	tc.RunCtx("test_bulk_insert_now", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		n1 := NewNullableFields()
		n1.State().SetPendingExpr("datetime_field", orm.Now())
		n2 := NewNullableFields()
		n2.State().SetPendingExpr("datetime_field", orm.Now())
		_, err := NullableFieldsObjects(db).BulkCreate(ctx, []*NullableFields{n1, n2})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, NullableFieldsObjects(db).Filter(orm.KV{"datetime_field__isnull": false}), 2, "Now()")
	})

	tc.RunCtx("test_bulk_insert_nullable_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		nf, err := NoFieldsObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		saf, err := SmallAutoFieldModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		baf, err := BigAutoFieldModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		var nullableFields []orm.Field
		for _, f := range NullableFieldsMeta.ConcreteFields {
			if f.Name() != "id" {
				nullableFields = append(nullableFields, f)
			}
		}

		objs := make([]*NullableFields, 0, len(nullableFields))
		for _, f := range nullableFields {
			obj := NewNullableFields()
			obj.SetAutoField(nf)
			obj.SetSmallAutoField(saf)
			obj.SetBigAutoField(baf)
			ormtest.AssertNoError(t, obj.SetFieldValue(f.Attname(), nil))
			if f.IsRelation() {
				obj.State().DeleteCachedField(f.Name())
			}
			objs = append(objs, obj)
		}
		_, err = NullableFieldsObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, NullableFieldsObjects(db).All(), int64(len(nullableFields)), "NullableFields")

		for _, f := range nullableFields {
			var fieldVal any
			if _, isFile := f.(*orm.FileField); isFile {
				fieldVal = ""
			}
			assertCount(t, ctx, NullableFieldsObjects(db).Filter(orm.KV{f.Name(): fieldVal}), 1, "field="+f.Name())
		}
	})

	tc.RunCtx("test_set_pk_and_insert_single_item", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().CanReturnColumnsFromBulkInsert() {
			t.Skip("backend does not support can_return_rows_from_bulk_insert")
		}
		data := newData()
		var countries []*Country
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			var err error
			countries, err = CountryObjects(db).BulkCreate(txCtx, []*Country{data[0]})
			return err
		})
		if len(countries) != 1 {
			t.Fatalf("expected 1 country, got %d", len(countries))
		}
		got, err := CountryObjects(db).Get(ctx, orm.KV{"pk": countries[0].PK()})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, countries[0]) {
			t.Fatalf("expected %v == %v", got.PK(), countries[0].PK())
		}
	})

	tc.RunCtx("test_set_pk_and_query_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().CanReturnColumnsFromBulkInsert() {
			t.Skip("backend does not support can_return_rows_from_bulk_insert")
		}
		data := newData()
		var countries []*Country
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			var err error
			countries, err = CountryObjects(db).BulkCreate(txCtx, data)
			return err
		})
		if len(countries) != 4 {
			t.Fatalf("expected 4 countries, got %d", len(countries))
		}
		for _, c := range countries {
			got, err := CountryObjects(db).Get(ctx, orm.KV{"pk": c.PK()})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, c) {
				t.Fatalf("expected %v == %v", got.PK(), c.PK())
			}
		}
	})

	tc.RunCtx("test_set_state", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().CanReturnColumnsFromBulkInsert() {
			t.Skip("backend does not support can_return_rows_from_bulk_insert")
		}
		nl := NewCountry()
		nl.Name = "Netherlands"
		nl.IsoTwoLetter = "NL"
		be := NewCountry()
		be.Name = "Belgium"
		be.IsoTwoLetter = "BE"
		_, err := CountryObjects(db).BulkCreate(ctx, []*Country{nl})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, be.Save(ctx, db))
		if nl.State().Adding != be.State().Adding {
			t.Fatalf("expected Adding equal: bulk=%v save=%v", nl.State().Adding, be.State().Adding)
		}
		if nl.State().DB != be.State().DB {
			t.Fatalf("expected DB equal: bulk=%q save=%q", nl.State().DB, be.State().DB)
		}
	})

	tc.RunCtx("test_set_state_with_pk_specified", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ca := NewState()
		ca.TwoLetterCode = "CA"
		ny := NewState()
		ny.TwoLetterCode = "NY"
		_, err := StateObjects(db).BulkCreate(ctx, []*State{ca})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ny.Save(ctx, db))
		if ca.State().Adding != ny.State().Adding {
			t.Fatalf("expected Adding equal: bulk=%v save=%v", ca.State().Adding, ny.State().Adding)
		}
		if ca.State().DB != ny.State().DB {
			t.Fatalf("expected DB equal: bulk=%q save=%q", ca.State().DB, ny.State().DB)
		}
	})

	tc.RunCtx("test_ignore_conflicts_value_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().SupportsIgnoreConflicts() {
			t.Skip("backend supports supports_ignore_conflicts")
		}
		data := newData()
		_, err := CountryObjects(db).BulkCreate(ctx, data, orm.WithIgnoreConflicts())
		assertErrMsg(t, err, dberr.ErrNotSupported, "This database backend does not support ignoring conflicts.")
	})

	tc.RunCtx("test_ignore_conflicts_ignore", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsIgnoreConflicts() {
			t.Skip("backend does not support supports_ignore_conflicts")
		}
		makeTF := func(f1, f2 int64) *TwoFields {
			tf := NewTwoFields()
			tf.F1 = f1
			tf.F2 = f2
			return tf
		}
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{makeTF(1, 1), makeTF(2, 2), makeTF(3, 3)})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 3, "TwoFields")

		c1 := makeTF(2, 2)
		c2 := makeTF(3, 3)
		_, err = TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{c1}, orm.WithIgnoreConflicts())
		ormtest.AssertNoError(t, err)
		_, err = TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{c1, c2}, orm.WithIgnoreConflicts())
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 3, "TwoFields after ignore")
		if c1.ID != 0 || c2.ID != 0 {
			t.Fatalf("expected PKs unset on ignore_conflicts, got c1=%d c2=%d", c1.ID, c2.ID)
		}

		newObj := makeTF(4, 4)
		_, err = TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{c1, c2, newObj}, orm.WithIgnoreConflicts())
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 4, "TwoFields with newObj")
		if newObj.ID != 0 {
			t.Fatalf("expected PK unset on newObj with ignore_conflicts, got %d", newObj.ID)
		}

		_, err = TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{c1, c2})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("test_nullable_fk_after_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent := NewNoFields()
		child := NewNullableFields()
		child.SetAutoField(parent)
		child.IntegerField = types.Some(int64(88))
		ormtest.AssertNoError(t, parent.Save(ctx, db))
		_, err := NullableFieldsObjects(db).BulkCreate(ctx, []*NullableFields{child})
		ormtest.AssertNoError(t, err)
		got, err := NullableFieldsObjects(db).Get(ctx, orm.KV{"integer_field": 88})
		ormtest.AssertNoError(t, err)
		gotParent, err := got.AutoField(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent, parent) {
			t.Fatalf("expected got.AutoField == parent (%v vs %v)", gotParent.PK(), parent.PK())
		}
	})

	tc.RunCtx("test_nullable_fk_after_parent_bulk_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().CanReturnColumnsFromBulkInsert() {
			t.Skip("backend does not support can_return_rows_from_bulk_insert")
		}
		parent := NewNoFields()
		child := NewNullableFields()
		child.SetAutoField(parent)
		child.IntegerField = types.Some(int64(88))
		_, err := NoFieldsObjects(db).BulkCreate(ctx, []*NoFields{parent})
		ormtest.AssertNoError(t, err)
		_, err = NullableFieldsObjects(db).BulkCreate(ctx, []*NullableFields{child})
		ormtest.AssertNoError(t, err)
		got, err := NullableFieldsObjects(db).Get(ctx, orm.KV{"integer_field": 88})
		ormtest.AssertNoError(t, err)
		gotParent, err := got.AutoField(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent, parent) {
			t.Fatalf("expected got.AutoField == parent (%v vs %v)", gotParent.PK(), parent.PK())
		}
	})

	tc.RunCtx("test_unsaved_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent := NewNoFields()
		child := NewNullableFields()
		child.SetAutoField(parent)
		_, err := NullableFieldsObjects(db).BulkCreate(ctx, []*NullableFields{child})
		assertErrMsg(t, err, dberr.ErrFieldError, "bulk_create() prohibited to prevent data loss due to unsaved related object 'auto_field'.")
	})

	tc.RunCtx("test_invalid_batch_size_exception", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CountryObjects(db).BulkCreate(ctx, nil, orm.WithBatchSize(-1))
		assertErrMsg(t, err, dberr.ErrFieldError, "Batch size must be a positive integer.")
	})

	tc.RunCtx("test_update_conflicts_unsupported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().SupportsUpdateConflicts() {
			t.Skip("backend supports supports_update_conflicts")
		}
		_, err := CountryObjects(db).BulkCreate(ctx, newData(), orm.WithUpdateConflicts(nil))
		assertErrMsg(t, err, dberr.ErrNotSupported, "This database backend does not support updating conflicts.")
	})

	tc.RunCtx("test_ignore_update_conflicts_exclusive", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsIgnoreConflicts() || !db.Features().SupportsUpdateConflicts() {
			t.Skip("backend does not support ignore and update conflicts")
		}
		_, err := CountryObjects(db).BulkCreate(ctx, newData(), orm.WithIgnoreConflicts(), orm.WithUpdateConflicts(nil))
		assertErrMsg(t, err, dberr.ErrFieldError, "ignore_conflicts and update_conflicts are mutually exclusive")
	})

	tc.RunCtx("test_update_conflicts_no_update_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() {
			t.Skip("backend does not support supports_update_conflicts")
		}
		_, err := CountryObjects(db).BulkCreate(ctx, newData(), orm.WithUpdateConflicts(nil))
		assertErrMsg(t, err, dberr.ErrFieldError, "Fields that will be updated when a row insertion fails on conflicts must be provided.")
	})

	tc.RunCtx("test_update_conflicts_unique_field_unsupported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not match update_conflicts without target")
		}
		tf1, tf2 := NewTwoFields(), NewTwoFields()
		tf1.F1, tf1.F2 = 1, 1
		tf2.F1, tf2.F2 = 2, 2
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{tf1, tf2}, orm.WithUpdateConflicts([]string{"f2"}, "f1"))
		assertErrMsg(t, err, dberr.ErrNotSupported, "This database backend does not support updating conflicts with specifying unique fields that can trigger the upsert.")
	})

	tc.RunCtx("test_update_conflicts_nonexistent_update_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() {
			t.Skip("backend does not support supports_update_conflicts")
		}
		var uniqueFields []string
		if db.Features().SupportsUpdateConflictsWithTarget() {
			uniqueFields = []string{"f1"}
		}
		tf1, tf2 := NewTwoFields(), NewTwoFields()
		tf1.F1, tf1.F2 = 1, 1
		tf2.F1, tf2.F2 = 2, 2
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{tf1, tf2}, orm.WithUpdateConflicts([]string{"nonexistent"}, uniqueFields...))
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		if !strings.Contains(err.Error(), "TwoFields") || !strings.Contains(err.Error(), "nonexistent") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("test_update_conflicts_unique_fields_required", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		tf1, tf2 := NewTwoFields(), NewTwoFields()
		tf1.F1, tf1.F2 = 1, 1
		tf2.F1, tf2.F2 = 2, 2
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{tf1, tf2}, orm.WithUpdateConflicts([]string{"f1"}))
		assertErrMsg(t, err, dberr.ErrFieldError, "Unique fields that can trigger the upsert must be provided.")
	})

	tc.RunCtx("test_update_conflicts_invalid_update_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		msg := "bulk_create() can only be used with concrete fields in update_fields."
		_, err := CountryObjects(db).BulkCreate(ctx, newData(), orm.WithUpdateConflicts([]string{"relatedmodel"}, "pk"))
		assertErrMsg(t, err, dberr.ErrFieldError, msg)

		rm := NewRelatedModel()
		rm.SetCountry(newData()[0])
		_, err = RelatedModelObjects(db).BulkCreate(ctx, []*RelatedModel{rm}, orm.WithUpdateConflicts([]string{"big_auto_fields"}, "country"))
		assertErrMsg(t, err, dberr.ErrFieldError, msg)
	})

	tc.RunCtx("test_update_conflicts_pk_in_update_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		_, err := BigAutoFieldModelObjects(db).BulkCreate(ctx, []*BigAutoFieldModel{NewBigAutoFieldModel()}, orm.WithUpdateConflicts([]string{"id"}, "id"))
		assertErrMsg(t, err, dberr.ErrFieldError, "bulk_create() cannot be used with primary keys in update_fields.")
	})

	tc.RunCtx("test_update_conflicts_invalid_unique_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		msg := "bulk_create() can only be used with concrete fields in unique_fields."
		_, err := CountryObjects(db).BulkCreate(ctx, newData(), orm.WithUpdateConflicts([]string{"name"}, "relatedmodel"))
		assertErrMsg(t, err, dberr.ErrFieldError, msg)

		rm := NewRelatedModel()
		rm.SetCountry(newData()[0])
		_, err = RelatedModelObjects(db).BulkCreate(ctx, []*RelatedModel{rm}, orm.WithUpdateConflicts([]string{"name"}, "big_auto_fields"))
		assertErrMsg(t, err, dberr.ErrFieldError, msg)
	})

	runUpdateConflictsTwoFields := func(t *testing.T, ctx context.Context, db *conn.DB, uniqueFields []string) error {
		t.Helper()
		makeTF := func(f1, f2 int64, name string) *TwoFields {
			tf := NewTwoFields()
			tf.F1, tf.F2 = f1, f2
			tf.Name = types.Some(name)
			return tf
		}
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{makeTF(1, 1, "a"), makeTF(2, 2, "b")})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 2, "TwoFields before")

		conflicting := []*TwoFields{makeTF(1, 1, "c"), makeTF(2, 2, "d")}
		results, err := TwoFieldsObjects(db).BulkCreate(ctx, conflicting, orm.WithUpdateConflicts([]string{"name"}, uniqueFields...))
		if err != nil {
			return err
		}
		if len(results) != len(conflicting) {
			t.Fatalf("expected %d results, got %d", len(conflicting), len(results))
		}
		if db.Features().CanReturnColumnsFromBulkInsert() {
			for _, inst := range results {
				if inst.ID == 0 {
					t.Fatalf("expected non-zero pk on returned instance")
				}
			}
		}
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 2, "TwoFields after")
		gotVals, err := TwoFieldsObjects(db).Values(ctx, "f1", "f2", "name")
		ormtest.AssertNoError(t, err)
		wantVals := []map[string]any{
			{"f1": int64(1), "f2": int64(1), "name": "c"},
			{"f1": int64(2), "f2": int64(2), "name": "d"},
		}
		ormtest.AssertValuesEqual(t, gotVals, wantVals, false)
		return nil
	}

	tc.RunCtx("test_update_conflicts_two_fields_unique_fields_first", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		ormtest.AssertNoError(t, runUpdateConflictsTwoFields(t, ctx, db, []string{"f1"}))
	})

	tc.RunCtx("test_update_conflicts_two_fields_unique_fields_second", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		ormtest.AssertNoError(t, runUpdateConflictsTwoFields(t, ctx, db, []string{"f2"}))
	})

	tc.RunCtx("test_update_conflicts_unique_fields_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		makeTF := func(pk, f1, f2 int64, name string) *TwoFields {
			tf := NewTwoFields()
			tf.ID = pk
			tf.F1, tf.F2 = f1, f2
			tf.Name = types.Some(name)
			return tf
		}
		_, err := TwoFieldsObjects(db).BulkCreate(ctx, []*TwoFields{makeTF(0, 1, 1, "a"), makeTF(0, 2, 2, "b")})
		ormtest.AssertNoError(t, err)
		obj1, err := TwoFieldsObjects(db).Get(ctx, orm.KV{"f1": 1})
		ormtest.AssertNoError(t, err)
		obj2, err := TwoFieldsObjects(db).Get(ctx, orm.KV{"f1": 2})
		ormtest.AssertNoError(t, err)

		conflicting := []*TwoFields{makeTF(obj1.ID, 3, 3, "c"), makeTF(obj2.ID, 4, 4, "d")}
		results, err := TwoFieldsObjects(db).BulkCreate(ctx, conflicting, orm.WithUpdateConflicts([]string{"name"}, "pk"))
		ormtest.AssertNoError(t, err)
		if len(results) != len(conflicting) {
			t.Fatalf("expected %d results, got %d", len(conflicting), len(results))
		}
		if db.Features().CanReturnColumnsFromBulkInsert() {
			for _, inst := range results {
				if inst.ID == 0 {
					t.Fatalf("expected non-zero pk on returned instance")
				}
			}
		}
		assertCount(t, ctx, TwoFieldsObjects(db).All(), 2, "TwoFields")
		gotVals, err := TwoFieldsObjects(db).Values(ctx, "f1", "f2", "name")
		ormtest.AssertNoError(t, err)
		wantVals := []map[string]any{
			{"f1": int64(1), "f2": int64(1), "name": "c"},
			{"f1": int64(2), "f2": int64(2), "name": "d"},
		}
		ormtest.AssertValuesEqual(t, gotVals, wantVals, false)
	})

	tc.RunCtx("test_update_conflicts_two_fields_unique_fields_both", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		err := runUpdateConflictsTwoFields(t, ctx, db, []string{"f1", "f2"})
		if !errors.Is(err, dberr.ErrOperational) && !errors.Is(err, dberr.ErrProgramming) {
			t.Fatalf("expected OperationalError or ProgrammingError, got %v", err)
		}
	})

	tc.RunCtx("test_update_conflicts_two_fields_no_unique_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not match update_conflicts without target")
		}
		ormtest.AssertNoError(t, runUpdateConflictsTwoFields(t, ctx, db, nil))
	})

	runUpdateConflictsUniqueTwoFields := func(t *testing.T, ctx context.Context, db *conn.DB, uniqueFields []string) error {
		t.Helper()
		_, err := CountryObjects(db).BulkCreate(ctx, newData())
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, CountryObjects(db).All(), 4, "Country before")

		mkC := func(name, iso, desc string) *Country {
			c := NewCountry()
			c.Name = name
			c.IsoTwoLetter = iso
			c.Description = desc
			return c
		}
		newItems := []*Country{
			mkC("Germany", "DE", "Germany is a country in Central Europe."),
			mkC("Czech Republic", "CZ", "The Czech Republic is a landlocked country in Central Europe."),
			mkC("Australia", "AU", ""),
			mkC("Japan", "JP", "Japan is an island country in East Asia."),
		}
		results, err := CountryObjects(db).BulkCreate(ctx, newItems, orm.WithUpdateConflicts([]string{"description"}, uniqueFields...))
		if err != nil {
			return err
		}
		if len(results) != len(newItems) {
			t.Fatalf("expected %d results, got %d", len(newItems), len(results))
		}
		if db.Features().CanReturnColumnsFromBulkInsert() {
			for _, inst := range results {
				if inst.ID == 0 {
					t.Fatalf("expected non-zero pk on returned instance")
				}
			}
		}
		assertCount(t, ctx, CountryObjects(db).All(), 6, "Country after")
		gotVals, err := CountryObjects(db).Values(ctx, "iso_two_letter", "description")
		ormtest.AssertNoError(t, err)
		wantVals := []map[string]any{
			{"iso_two_letter": "US", "description": ""},
			{"iso_two_letter": "NL", "description": ""},
			{"iso_two_letter": "DE", "description": "Germany is a country in Central Europe."},
			{"iso_two_letter": "CZ", "description": "The Czech Republic is a landlocked country in Central Europe."},
			{"iso_two_letter": "AU", "description": ""},
			{"iso_two_letter": "JP", "description": "Japan is an island country in East Asia."},
		}
		ormtest.AssertValuesEqual(t, gotVals, wantVals, false)
		return nil
	}

	tc.RunCtx("test_update_conflicts_unique_two_fields_unique_fields_both", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		ormtest.AssertNoError(t, runUpdateConflictsUniqueTwoFields(t, ctx, db, []string{"iso_two_letter", "name"}))
	})

	tc.RunCtx("test_update_conflicts_unique_two_fields_unique_fields_one", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		err := runUpdateConflictsUniqueTwoFields(t, ctx, db, []string{"iso_two_letter"})
		if !errors.Is(err, dberr.ErrOperational) && !errors.Is(err, dberr.ErrProgramming) {
			t.Fatalf("expected OperationalError or ProgrammingError, got %v", err)
		}
	})

	tc.RunCtx("test_update_conflicts_unique_two_fields_unique_no_unique_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not match update_conflicts without target")
		}
		ormtest.AssertNoError(t, runUpdateConflictsUniqueTwoFields(t, ctx, db, nil))
	})

	runUpdateConflicts := func(t *testing.T, ctx context.Context, db *conn.DB, uniqueFields []string) {
		t.Helper()
		mkUC := func(num, rank int64, name string) *UpsertConflict {
			u := NewUpsertConflict()
			u.Number = num
			u.Rank = rank
			u.Name = name
			return u
		}
		_, err := UpsertConflictObjects(db).BulkCreate(ctx, []*UpsertConflict{
			mkUC(1, 1, "John"),
			mkUC(2, 2, "Mary"),
			mkUC(3, 3, "Hannah"),
		})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, UpsertConflictObjects(db).All(), 3, "UpsertConflict before")

		conflicting := []*UpsertConflict{
			mkUC(1, 4, "Steve"),
			mkUC(2, 2, "Olivia"),
			mkUC(3, 1, "Hannah"),
		}
		results, err := UpsertConflictObjects(db).BulkCreate(ctx, conflicting, orm.WithUpdateConflicts([]string{"name", "rank"}, uniqueFields...))
		ormtest.AssertNoError(t, err)
		if len(results) != len(conflicting) {
			t.Fatalf("expected %d results, got %d", len(conflicting), len(results))
		}
		if db.Features().CanReturnColumnsFromBulkInsert() {
			for _, inst := range results {
				if inst.ID == 0 {
					t.Fatalf("expected non-zero pk on returned instance")
				}
			}
		}
		assertCount(t, ctx, UpsertConflictObjects(db).All(), 3, "UpsertConflict after 1st upsert")
		gotVals, err := UpsertConflictObjects(db).Values(ctx, "number", "rank", "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotVals, []map[string]any{
			{"number": int64(1), "rank": int64(4), "name": "Steve"},
			{"number": int64(2), "rank": int64(2), "name": "Olivia"},
			{"number": int64(3), "rank": int64(1), "name": "Hannah"},
		}, false)

		results2, err := UpsertConflictObjects(db).BulkCreate(
			ctx,
			append(conflicting, mkUC(4, 4, "Mark")),
			orm.WithUpdateConflicts([]string{"name", "rank"}, uniqueFields...),
		)
		ormtest.AssertNoError(t, err)
		if len(results2) != 4 {
			t.Fatalf("expected 4 results, got %d", len(results2))
		}
		if db.Features().CanReturnColumnsFromBulkInsert() {
			for _, inst := range results2 {
				if inst.ID == 0 {
					t.Fatalf("expected non-zero pk on returned instance")
				}
			}
		}
		assertCount(t, ctx, UpsertConflictObjects(db).All(), 4, "UpsertConflict after 2nd upsert")
		gotVals2, err := UpsertConflictObjects(db).Values(ctx, "number", "rank", "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotVals2, []map[string]any{
			{"number": int64(1), "rank": int64(4), "name": "Steve"},
			{"number": int64(2), "rank": int64(2), "name": "Olivia"},
			{"number": int64(3), "rank": int64(1), "name": "Hannah"},
			{"number": int64(4), "rank": int64(4), "name": "Mark"},
		}, false)
	}

	tc.RunCtx("test_update_conflicts_unique_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		runUpdateConflicts(t, ctx, db, []string{"number"})
	})

	tc.RunCtx("test_update_conflicts_no_unique_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not match update_conflicts without target")
		}
		runUpdateConflicts(t, ctx, db, nil)
	})

	tc.RunCtx("test_update_conflicts_unique_fields_update_fields_db_column", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		mkF := func(rank int64, name string) *FieldsWithDbColumns {
			f := NewFieldsWithDbColumns()
			f.Rank = rank
			f.Name = types.Some(name)
			return f
		}
		_, err := FieldsWithDbColumnsObjects(db).BulkCreate(ctx, []*FieldsWithDbColumns{mkF(1, "a"), mkF(2, "b")})
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, FieldsWithDbColumnsObjects(db).All(), 2, "FieldsWithDbColumns before")

		conflicting := []*FieldsWithDbColumns{mkF(1, "c"), mkF(2, "d")}
		results, err := FieldsWithDbColumnsObjects(db).BulkCreate(ctx, conflicting, orm.WithUpdateConflicts([]string{"name"}, "rank"))
		ormtest.AssertNoError(t, err)
		if len(results) != len(conflicting) {
			t.Fatalf("expected %d results, got %d", len(conflicting), len(results))
		}
		if db.Features().CanReturnColumnsFromBulkInsert() {
			for _, inst := range results {
				if inst.ID == 0 {
					t.Fatalf("expected non-zero pk on returned instance")
				}
			}
		}
		assertCount(t, ctx, FieldsWithDbColumnsObjects(db).All(), 2, "FieldsWithDbColumns after")
		gotVals, err := FieldsWithDbColumnsObjects(db).Values(ctx, "rank", "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotVals, []map[string]any{
			{"rank": int64(1), "name": "c"},
			{"rank": int64(2), "name": "d"},
		}, false)
	})
}
