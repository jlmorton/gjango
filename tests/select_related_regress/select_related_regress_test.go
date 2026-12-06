package select_related_regress

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func portStr(ctx context.Context, db *conn.DB, p *Port) string {
	dev, err := p.Device(ctx, db)
	if err != nil || dev == nil {
		return p.PortNumber
	}
	return fmt.Sprintf("%s/%s", dev.Name, p.PortNumber)
}

func TestSelectRelatedRegressTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("SelectRelatedRegressTests/test_regression_7110", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b, err := BuildingObjects(db).Create(ctx, orm.KV{"name": "101"})
		ormtest.AssertNoError(t, err)
		dev1, err := DeviceObjects(db).Create(ctx, orm.KV{"name": "router", "building": b})
		ormtest.AssertNoError(t, err)
		dev2, err := DeviceObjects(db).Create(ctx, orm.KV{"name": "switch", "building": b})
		ormtest.AssertNoError(t, err)
		dev3, err := DeviceObjects(db).Create(ctx, orm.KV{"name": "server", "building": b})
		ormtest.AssertNoError(t, err)
		port1, err := PortObjects(db).Create(ctx, orm.KV{"port_number": "4", "device": dev1})
		ormtest.AssertNoError(t, err)
		port2, err := PortObjects(db).Create(ctx, orm.KV{"port_number": "7", "device": dev2})
		ormtest.AssertNoError(t, err)
		port3, err := PortObjects(db).Create(ctx, orm.KV{"port_number": "1", "device": dev3})
		ormtest.AssertNoError(t, err)
		c1, err := ConnectionObjects(db).Create(ctx, orm.KV{"start": port1, "end": port2})
		ormtest.AssertNoError(t, err)
		c2, err := ConnectionObjects(db).Create(ctx, orm.KV{"start": port2, "end": port3})
		ormtest.AssertNoError(t, err)

		conns, err := ConnectionObjects(db).Filter(orm.KV{
			"start__device__building": b,
			"end__device__building":   b,
		}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(conns) != 2 {
			t.Fatalf("expected 2 connections, got %d", len(conns))
		}
		for i, want := range []struct {
			id    int64
			start string
			end   string
		}{
			{c1.ID, "router/4", "switch/7"},
			{c2.ID, "switch/7", "server/1"},
		} {
			s, err := conns[i].Start(ctx, db)
			ormtest.AssertNoError(t, err)
			e, err := conns[i].End(ctx, db)
			ormtest.AssertNoError(t, err)
			if conns[i].ID != want.id || portStr(ctx, db, s) != want.start || portStr(ctx, db, e) != want.end {
				t.Fatalf("mismatch at %d: got (%d, %s, %s), want %+v", i, conns[i].ID, portStr(ctx, db, s), portStr(ctx, db, e), want)
			}
		}

		srQS := ConnectionObjects(db).Filter(orm.KV{
			"start__device__building": b,
			"end__device__building":   b,
		}).SelectRelated().OrderBy("id")
		connsSR, err := srQS.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(connsSR) != 2 {
			t.Fatalf("expected 2 connections, got %d", len(connsSR))
		}
		for i, want := range []struct {
			id    int64
			start string
			end   string
		}{
			{c1.ID, "router/4", "switch/7"},
			{c2.ID, "switch/7", "server/1"},
		} {
			s, err := connsSR[i].Start(ctx, db)
			ormtest.AssertNoError(t, err)
			e, err := connsSR[i].End(ctx, db)
			ormtest.AssertNoError(t, err)
			if connsSR[i].ID != want.id || portStr(ctx, db, s) != want.start || portStr(ctx, db, e) != want.end {
				t.Fatalf("sr mismatch at %d: got (%d, %s, %s), want %+v", i, connsSR[i].ID, portStr(ctx, db, s), portStr(ctx, db, e), want)
			}
		}

		sqlStr, _, err := orm.NewSQLCompiler(srQS.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if cnt := strings.Count(sqlStr, " JOIN "); cnt != 6 {
			t.Fatalf("expected 6 JOINs, got %d in SQL:\n%s", cnt, sqlStr)
		}
	})

	tc.RunCtx("SelectRelatedRegressTests/test_regression_8106", func(t *testing.T, ctx context.Context, db *conn.DB) {
		us, err := TUserObjects(db).Create(ctx, orm.KV{"name": "std"})
		ormtest.AssertNoError(t, err)
		usp, err := PersonObjects(db).Create(ctx, orm.KV{"user": us})
		ormtest.AssertNoError(t, err)
		uo, err := TUserObjects(db).Create(ctx, orm.KV{"name": "org"})
		ormtest.AssertNoError(t, err)
		uop, err := PersonObjects(db).Create(ctx, orm.KV{"user": uo})
		ormtest.AssertNoError(t, err)
		s, err := StudentObjects(db).Create(ctx, orm.KV{"person": usp})
		ormtest.AssertNoError(t, err)
		o, err := OrganizerObjects(db).Create(ctx, orm.KV{"person": uop})
		ormtest.AssertNoError(t, err)
		c, err := ClassObjects(db).Create(ctx, orm.KV{"org": o})
		ormtest.AssertNoError(t, err)
		_, err = EnrollmentObjects(db).Create(ctx, orm.KV{"std": s, "cls": c})
		ormtest.AssertNoError(t, err)

		items, err := EnrollmentObjects(db).SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		eRelated := items[0]

		stdObj, err := eRelated.Std(ctx, db)
		ormtest.AssertNoError(t, err)
		stdPerson, err := stdObj.Person(ctx, db)
		ormtest.AssertNoError(t, err)
		stdUser, err := stdPerson.User(ctx, db)
		ormtest.AssertNoError(t, err)
		if stdUser.Name != "std" {
			t.Fatalf("expected 'std', got %q", stdUser.Name)
		}

		clsObj, err := eRelated.Cls(ctx, db)
		ormtest.AssertNoError(t, err)
		orgObj, err := clsObj.Org(ctx, db)
		ormtest.AssertNoError(t, err)
		orgPerson, err := orgObj.Person(ctx, db)
		ormtest.AssertNoError(t, err)
		orgUser, err := orgPerson.User(ctx, db)
		ormtest.AssertNoError(t, err)
		if orgUser.Name != "org" {
			t.Fatalf("expected 'org', got %q", orgUser.Name)
		}
	})

	tc.RunCtx("SelectRelatedRegressTests/test_regression_8036", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CountryObjects(db).Create(ctx, orm.KV{"name": "Australia"})
		ormtest.AssertNoError(t, err)
		active, err := ClientStatusObjects(db).Create(ctx, orm.KV{"name": "active"})
		ormtest.AssertNoError(t, err)
		client, err := ClientObjects(db).Create(ctx, orm.KV{"name": "client", "status": active})
		ormtest.AssertNoError(t, err)

		st, err := client.Status(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(st, active) {
			t.Fatalf("expected active status, got %v", st)
		}

		for _, qs := range []*orm.QuerySet[*Client]{
			ClientObjects(db).SelectRelated(),
			ClientObjects(db).SelectRelated("state"),
			ClientObjects(db).SelectRelated("state", "status"),
			ClientObjects(db).SelectRelated("state__country"),
			ClientObjects(db).SelectRelated("state__country", "status"),
			ClientObjects(db).SelectRelated("status"),
		} {
			items, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			gotSt, err := items[0].Status(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(gotSt, active) {
				t.Fatalf("expected active status, got %v", gotSt)
			}
		}
	})

	tc.RunCtx("SelectRelatedRegressTests/test_multi_table_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c1, err := ChildObjects(db).Create(ctx, orm.KV{"name": "child1", "value": 42})
		ormtest.AssertNoError(t, err)
		i1, err := ItemObjects(db).Create(ctx, orm.KV{"name": "item1", "child": c1})
		ormtest.AssertNoError(t, err)
		i2, err := ItemObjects(db).Create(ctx, orm.KV{"name": "item2"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, ItemObjects(db).SelectRelated("child").OrderBy("name"), []any{i1, i2})
	})

	tc.RunCtx("SelectRelatedRegressTests/test_regression_12851", func(t *testing.T, ctx context.Context, db *conn.DB) {
		australia, err := CountryObjects(db).Create(ctx, orm.KV{"name": "Australia"})
		ormtest.AssertNoError(t, err)
		active, err := ClientStatusObjects(db).Create(ctx, orm.KV{"name": "active"})
		ormtest.AssertNoError(t, err)
		wa, err := StateObjects(db).Create(ctx, orm.KV{"name": "Western Australia", "country": australia})
		ormtest.AssertNoError(t, err)
		_, err = ClientObjects(db).Create(ctx, orm.KV{"name": "Brian Burke", "state": wa, "status": active})
		ormtest.AssertNoError(t, err)

		burke, err := ClientObjects(db).SelectRelated("state").Defer("state__name").Get(ctx, orm.KV{"name": "Brian Burke"})
		ormtest.AssertNoError(t, err)
		if burke.Name != "Brian Burke" {
			t.Fatalf("expected Brian Burke, got %q", burke.Name)
		}
		burkeState, err := burke.StateField(ctx, db)
		ormtest.AssertNoError(t, err)
		if burkeState.State().IsDeferred("name") {
			ormtest.AssertNoError(t, burkeState.RefreshFromDB(ctx, db, orm.WithRefreshFields("name")))
		}
		if burkeState.Name != "Western Australia" {
			t.Fatalf("expected Western Australia, got %q", burkeState.Name)
		}

		_, err = SpecialClientObjects(db).Create(ctx, orm.KV{"name": "Troy Buswell", "state": wa, "status": active, "value": 42})
		ormtest.AssertNoError(t, err)

		troy, err := SpecialClientObjects(db).SelectRelated("state").Defer("state__name").Get(ctx, orm.KV{"name": "Troy Buswell"})
		ormtest.AssertNoError(t, err)
		if troy.Name != "Troy Buswell" || troy.Value != 42 {
			t.Fatalf("unexpected troy: %+v", troy)
		}
		troyState, err := troy.StateField(ctx, db)
		ormtest.AssertNoError(t, err)
		if troyState.State().IsDeferred("name") {
			ormtest.AssertNoError(t, troyState.RefreshFromDB(ctx, db, orm.WithRefreshFields("name")))
		}
		if troyState.Name != "Western Australia" {
			t.Fatalf("expected Western Australia, got %q", troyState.Name)
		}

		troy, err = SpecialClientObjects(db).SelectRelated("state").Defer("value", "state__name").Get(ctx, orm.KV{"name": "Troy Buswell"})
		ormtest.AssertNoError(t, err)
		if troy.Name != "Troy Buswell" {
			t.Fatalf("expected Troy Buswell, got %q", troy.Name)
		}
		if troy.State().IsDeferred("value") {
			ormtest.AssertNoError(t, troy.RefreshFromDB(ctx, db, orm.WithRefreshFields("value")))
		}
		if troy.Value != 42 {
			t.Fatalf("expected 42, got %d", troy.Value)
		}
		troyState, err = troy.StateField(ctx, db)
		ormtest.AssertNoError(t, err)
		if troyState.State().IsDeferred("name") {
			ormtest.AssertNoError(t, troyState.RefreshFromDB(ctx, db, orm.WithRefreshFields("name")))
		}
		if troyState.Name != "Western Australia" {
			t.Fatalf("expected Western Australia, got %q", troyState.Name)
		}

		troy, err = SpecialClientObjects(db).SelectRelated("state").Only("name", "state").Get(ctx, orm.KV{"name": "Troy Buswell"})
		ormtest.AssertNoError(t, err)
		if troy.Name != "Troy Buswell" {
			t.Fatalf("expected Troy Buswell, got %q", troy.Name)
		}
		if troy.State().IsDeferred("value") {
			ormtest.AssertNoError(t, troy.RefreshFromDB(ctx, db, orm.WithRefreshFields("value")))
		}
		if troy.Value != 42 {
			t.Fatalf("expected 42, got %d", troy.Value)
		}
		troyState, err = troy.StateField(ctx, db)
		ormtest.AssertNoError(t, err)
		if troyState.State().IsDeferred("name") {
			ormtest.AssertNoError(t, troyState.RefreshFromDB(ctx, db, orm.WithRefreshFields("name")))
		}
		if troyState.Name != "Western Australia" {
			t.Fatalf("expected Western Australia, got %q", troyState.Name)
		}
	})

	tc.RunCtx("SelectRelatedRegressTests/test_null_join_promotion", func(t *testing.T, ctx context.Context, db *conn.DB) {
		australia, err := CountryObjects(db).Create(ctx, orm.KV{"name": "Australia"})
		ormtest.AssertNoError(t, err)
		active, err := ClientStatusObjects(db).Create(ctx, orm.KV{"name": "active"})
		ormtest.AssertNoError(t, err)
		wa, err := StateObjects(db).Create(ctx, orm.KV{"name": "Western Australia", "country": australia})
		ormtest.AssertNoError(t, err)
		bob, err := ClientObjects(db).Create(ctx, orm.KV{"name": "Bob", "status": active})
		ormtest.AssertNoError(t, err)
		jack, err := ClientObjects(db).Create(ctx, orm.KV{"name": "Jack", "status": active, "state": wa})
		ormtest.AssertNoError(t, err)

		qs := ClientObjects(db).Filter(orm.KV{"state": wa}).SelectRelated("state")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			got, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			ormtest.AssertModelsEqual(t, got, []*Client{jack})
			st, err := got[0].StateField(ctx, db)
			if err != nil {
				return err
			}
			if !orm.Equal(st, wa) {
				return fmt.Errorf("expected %v, got %v", wa, st)
			}
			sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
			if err != nil {
				return err
			}
			if strings.Contains(sqlStr, "LEFT OUTER") {
				return fmt.Errorf("unexpected LEFT OUTER in SQL: %s", sqlStr)
			}
			return nil
		})

		qs2 := ClientObjects(db).SelectRelated("state").OrderBy("name")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			got, err := qs2.Fetch(ctx)
			if err != nil {
				return err
			}
			ormtest.AssertModelsEqual(t, got, []*Client{bob, jack})
			st0, err := got[0].StateField(ctx, db)
			if err != nil {
				return err
			}
			if st0 != nil {
				return fmt.Errorf("expected nil state for bob, got %v", st0)
			}
			st1, err := got[1].StateField(ctx, db)
			if err != nil {
				return err
			}
			if !orm.Equal(st1, wa) {
				return fmt.Errorf("expected %v, got %v", wa, st1)
			}
			sqlStr, _, err := orm.NewSQLCompiler(qs2.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
			if err != nil {
				return err
			}
			if !strings.Contains(sqlStr, "LEFT OUTER") {
				return fmt.Errorf("expected LEFT OUTER in SQL: %s", sqlStr)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedRegressTests/test_regression_19870", func(t *testing.T, ctx context.Context, db *conn.DB) {
		hen, err := HenObjects(db).Create(ctx, orm.KV{"name": "Hen"})
		ormtest.AssertNoError(t, err)
		_, err = ChickObjects(db).Create(ctx, orm.KV{"name": "Chick", "mother": hen})
		ormtest.AssertNoError(t, err)

		allChicks, err := ChickObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		m1, err := allChicks[0].Mother(ctx, db)
		ormtest.AssertNoError(t, err)
		if m1.Name != "Hen" {
			t.Fatalf("expected Hen, got %q", m1.Name)
		}

		srChicks, err := ChickObjects(db).SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		m2, err := srChicks[0].Mother(ctx, db)
		ormtest.AssertNoError(t, err)
		if m2.Name != "Hen" {
			t.Fatalf("expected Hen, got %q", m2.Name)
		}
	})

	tc.RunCtx("SelectRelatedRegressTests/test_regression_10733", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := AObjects(db).Create(ctx, orm.KV{"name": "a", "lots_of_text": "lots_of_text_a", "a_field": "a_field"})
		ormtest.AssertNoError(t, err)
		b, err := BObjects(db).Create(ctx, orm.KV{"name": "b", "lots_of_text": "lots_of_text_b", "b_field": "b_field"})
		ormtest.AssertNoError(t, err)
		c, err := CObjects(db).Create(ctx, orm.KV{
			"name":         "c",
			"lots_of_text": "lots_of_text_c",
			"is_published": true,
			"c_a":          a,
			"c_b":          b,
		})
		ormtest.AssertNoError(t, err)

		results, err := CObjects(db).Only(
			"name",
			"lots_of_text",
			"c_a",
			"c_b",
			"c_b__lots_of_text",
			"c_a__name",
			"c_b__name",
		).SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, results, []*C{c})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			qsC := results[0]
			if qsC.Name != "c" || qsC.LotsOfText != "lots_of_text_c" {
				return fmt.Errorf("unexpected qsC: %+v", qsC)
			}
			ca, err := qsC.CA(ctx, db)
			if err != nil {
				return err
			}
			cb, err := qsC.CB(ctx, db)
			if err != nil {
				return err
			}
			if cb.LotsOfText != "lots_of_text_b" || ca.Name != "a" || cb.Name != "b" {
				return fmt.Errorf("unexpected ca/cb: ca=%+v cb=%+v", ca, cb)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedRegressTests/test_regression_22508", func(t *testing.T, ctx context.Context, db *conn.DB) {
		building, err := BuildingObjects(db).Create(ctx, orm.KV{"name": "101"})
		ormtest.AssertNoError(t, err)
		device, err := DeviceObjects(db).Create(ctx, orm.KV{"name": "router", "building": building})
		ormtest.AssertNoError(t, err)
		_, err = PortObjects(db).Create(ctx, orm.KV{"port_number": "1", "device": device})
		ormtest.AssertNoError(t, err)

		dev, err := DeviceObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		portSet, err := dev.PortSet(db)
		ormtest.AssertNoError(t, err)
		portM, err := portSet.All().SelectRelated("device__building").Get(ctx)
		ormtest.AssertNoError(t, err)
		port := portM.(*Port)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			d, err := port.Device(ctx, db)
			if err != nil {
				return err
			}
			_, err = d.Building(ctx, db)
			return err
		})
	})
}
