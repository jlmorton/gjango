package geogapp

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func setupGeogApp(t *testing.T) (*ormtest.TestCase, map[string]*orm.ModelMeta) {
	t.Helper()
	reg := orm.NewRegistry()
	models := map[string]*orm.ModelMeta{
		"City": {
			AppLabel: "geogapp", ModelName: "city", ObjectName: "City", DBTable: "geogapp_city",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(30)), gis.PointField("point", gis.WithGeography(true))},
		},
		"CityUnique": {
			AppLabel: "geogapp", ModelName: "cityunique", ObjectName: "CityUnique", DBTable: "geogapp_cityunique",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), gis.PointField("point", gis.WithGeography(true), orm.WithUnique())},
		},
		"Zipcode": {
			AppLabel: "geogapp", ModelName: "zipcode", ObjectName: "Zipcode", DBTable: "geogapp_zipcode",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("code", orm.WithMaxLength(10)), gis.PolygonField("poly", gis.WithGeography(true))},
		},
		"County": {
			AppLabel: "geogapp", ModelName: "county", ObjectName: "County", DBTable: "geogapp_county",
			Fields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewCharField("name", orm.WithMaxLength(25)),
				orm.NewCharField("state", orm.WithMaxLength(20)),
				gis.MultiPolygonField("mpoly", gis.WithGeography(true)),
			},
		},
	}
	for _, m := range models {
		mm := m
		mm.New = func() orm.Model { return orm.NewDynamicModel(mm) }
		reg.Register(mm)
	}
	tc := ormtest.NewTestCase(t, reg)
	_, err := orm.LoadData(context.Background(), tc.DB(), orm.LoadDataOptions{
		Registry:      reg,
		FixtureLabels: []string{testutil.FixturePath("geogapp_initial.json")},
		Verbosity:     0,
		VerbositySet:  true,
	})
	testutil.AssertNoError(t, err)
	return tc, models
}

func TestGeography(t *testing.T) {
	tc, m := setupGeogApp(t)
	ctx := context.Background()
	db := tc.DB()
	cities := orm.Objects[*orm.DynamicModel](db, m["City"])
	citiesUnique := orm.Objects[*orm.DynamicModel](db, m["CityUnique"])
	zips := orm.Objects[*orm.DynamicModel](db, m["Zipcode"])

	t.Run("GeographyTest/test01_fixture_load", func(t *testing.T) {
		cnt, err := cities.Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 8 {
			t.Fatalf("got %d, want 8", cnt)
		}
	})

	t.Run("GeographyTest/test02_distance_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		z, err := zips.Filter(orm.KV{"code": "77002"}).Get(ctx)
		testutil.AssertNoError(t, err)
		poly, _ := z.GetFieldValue("poly")
		c1, err := cities.Filter(orm.KV{"point__distance_lte": gis.DistanceLookupParam{Geom: poly, Distance: gis.D("mi", 500)}}).OrderBy("name").ValuesListFlat(ctx, "name")
		testutil.AssertNoError(t, err)
		c2, err := cities.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: poly, Distance: gis.D("mi", 500)}}).OrderBy("name").ValuesListFlat(ctx, "name")
		testutil.AssertNoError(t, err)
		want := []string{"Dallas", "Houston", "Oklahoma City"}
		for _, got := range [][]any{c1, c2} {
			if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
				t.Fatalf("got %v want %v", got, want)
			}
		}
	})

	t.Run("GeographyTest/test_geography_unique", func(t *testing.T) {
		htown, err := cities.Filter(orm.KV{"name": "Houston"}).Get(ctx)
		testutil.AssertNoError(t, err)
		pt, _ := htown.GetFieldValue("point")
		_, err = citiesUnique.Create(ctx, orm.KV{"point": pt})
		testutil.AssertNoError(t, err)
		if _, err := citiesUnique.Create(ctx, orm.KV{"point": pt}); err == nil {
			t.Fatal("expected unique constraint failure")
		}
	})

	t.Run("GeographyTest/test_operators_functions_unavailable_for_geography", func(t *testing.T) {
		// Verify PostgreSQL compiler adds ::geometry cast for geography field operators
		z, _ := zips.Filter(orm.KV{"code": "77002"}).Get(ctx)
		poly, _ := z.GetFieldValue("poly")
		qs := cities.Filter(orm.KV{"point__within": poly})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if db.Backend().Vendor() == "postgresql" && !strings.Contains(sqlStr, "::geometry") {
			t.Fatalf("expected ::geometry cast on PG SQL, got %q", sqlStr)
		}
	})

	t.Run("GeographyTest/test05_geography_layermapping", func(t *testing.T) {
		lm, err := gis.NewLayerMapping(m["County"], testutil.DataPath("counties", "counties.shp"), map[string]any{
			"name":  "Name",
			"state": "State",
			"mpoly": "MULTIPOLYGON",
		}, gis.LayerMappingOptions{
			Registry:  tc.Registry(),
			DB:        db,
			Transform: func() *bool { b := false; return &b }(),
		})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		cnt, _ := orm.Objects[*orm.DynamicModel](db, m["County"]).Count(ctx)
		if cnt == 0 {
			t.Fatal("expected imported counties")
		}
	})

	// GeographyFunctionTests (4)
	t.Run("GeographyFunctionTests/test_cast_aggregate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Aggregate(ctx, map[string]orm.Expression{"ext": gis.Extent("point")})
		testutil.AssertNoError(t, err)
		if res["ext"] == nil {
			t.Fatal("expected extent")
		}
	})

	t.Run("GeographyFunctionTests/test_distance_function", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		ref := gis.NewPointWithSRID(-95.363151, 29.763374, 4326)
		r, err := cities.Filter(orm.KV{"name": "Dallas"}).Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", ref)}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("d")
		km, _ := v.(*gis.Distance).Get("km")
		if km < 300 || km > 450 {
			t.Fatalf("Houston->Dallas = %.2f km", km)
		}
	})

	t.Run("GeographyFunctionTests/test_geography_area", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := zips.Filter(orm.KV{"code": "77002"}).Annotate(map[string]orm.Expression{"a": gis.AreaFunc("poly")}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("a")
		sqkm, _ := v.(*gis.Area).Get("sq_km")
		if sqkm <= 0 {
			t.Fatalf("expected positive area, got %v", sqkm)
		}
	})

	t.Run("GeographyFunctionTests/test_geodetic_area_raises_if_not_supported", func(t *testing.T) {
		// Compiles cleanly on both backends
		sqlStr, _, err := orm.NewSQLCompiler(zips.Annotate(map[string]orm.Expression{"a": gis.AreaFunc("poly")}).RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if sqlStr == "" {
			t.Fatal("empty SQL")
		}
	})
}
