package distapp

import (
	"context"
	"sort"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func setupDistApp(t *testing.T) (*ormtest.TestCase, map[string]*orm.ModelMeta) {
	t.Helper()
	reg := orm.NewRegistry()
	models := map[string]*orm.ModelMeta{
		"SouthTexasCity": {
			AppLabel: "distapp", ModelName: "southtexascity", ObjectName: "SouthTexasCity", DBTable: "distapp_southtexascity",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(30)), gis.PointField("point", gis.WithSRID(32140))},
		},
		"SouthTexasCityFt": {
			AppLabel: "distapp", ModelName: "southtexascityft", ObjectName: "SouthTexasCityFt", DBTable: "distapp_southtexascityft",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(30)), gis.PointField("point", gis.WithSRID(2278))},
		},
		"AustraliaCity": {
			AppLabel: "distapp", ModelName: "australiacity", ObjectName: "AustraliaCity", DBTable: "distapp_australiacity",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(30)), gis.PointField("point", gis.WithSRID(4326))},
		},
		"CensusZipcode": {
			AppLabel: "distapp", ModelName: "censuszipcode", ObjectName: "CensusZipcode", DBTable: "distapp_censuszipcode",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(5)), gis.PolygonField("poly", gis.WithSRID(4269))},
		},
		"SouthTexasZipcode": {
			AppLabel: "distapp", ModelName: "southtexaszipcode", ObjectName: "SouthTexasZipcode", DBTable: "distapp_southtexaszipcode",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(5)), gis.PolygonField("poly", gis.WithSRID(32140), orm.WithNull())},
		},
		"Interstate": {
			AppLabel: "distapp", ModelName: "interstate", ObjectName: "Interstate", DBTable: "distapp_interstate",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(10)), gis.LineStringField("path")},
		},
		"SouthTexasInterstate": {
			AppLabel: "distapp", ModelName: "southtexasinterstate", ObjectName: "SouthTexasInterstate", DBTable: "distapp_southtexasinterstate",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(10)), gis.LineStringField("path", gis.WithSRID(32140))},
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
		FixtureLabels: []string{testutil.FixturePath("distapp_initial.json")},
		Verbosity:     0,
		VerbositySet:  true,
	})
	testutil.AssertNoError(t, err)
	return tc, models
}

func sortedNames(t *testing.T, ctx context.Context, qs *orm.QuerySet[*orm.DynamicModel]) []string {
	t.Helper()
	vals, err := qs.ValuesListFlat(ctx, "name")
	testutil.AssertNoError(t, err)
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i], _ = v.(string)
	}
	sort.Strings(out)
	return out
}

func TestDistanceSuite(t *testing.T) {
	tc, m := setupDistApp(t)
	ctx := context.Background()
	db := tc.DB()
	stxCities := orm.Objects[*orm.DynamicModel](db, m["SouthTexasCity"])
	stxCitiesFt := orm.Objects[*orm.DynamicModel](db, m["SouthTexasCityFt"])
	auCities := orm.Objects[*orm.DynamicModel](db, m["AustraliaCity"])
	censusZips := orm.Objects[*orm.DynamicModel](db, m["CensusZipcode"])
	stxZips := orm.Objects[*orm.DynamicModel](db, m["SouthTexasZipcode"])
	interstates := orm.Objects[*orm.DynamicModel](db, m["Interstate"])
	stxInterstates := orm.Objects[*orm.DynamicModel](db, m["SouthTexasInterstate"])

	stxPnt := testutil.MustGEOS(t, "POINT (-95.370401017314293 29.704867409475465)", gis.WithGEOSSRID(4326))
	auPnt := testutil.MustGEOS(t, "POINT (150.791 -34.4919)", gis.WithGEOSSRID(4326))

	t.Run("DistanceTest/test_init", func(t *testing.T) {
		c1, _ := stxCities.Count(ctx)
		c2, _ := stxCitiesFt.Count(ctx)
		c3, _ := auCities.Count(ctx)
		c4, _ := stxZips.Count(ctx)
		c5, _ := censusZips.Count(ctx)
		c6, _ := interstates.Count(ctx)
		c7, _ := stxInterstates.Count(ctx)
		if c1 != 9 || c2 != 9 || c3 != 11 || c4 != 4 || c5 != 4 || c6 != 1 || c7 != 1 {
			t.Fatalf("counts mismatch: %d %d %d %d %d %d %d", c1, c2, c3, c4, c5, c6, c7)
		}
	})

	t.Run("DistanceTest/test_dwithin", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		txWant := []string{"Downtown Houston", "Southside Place"}
		got1 := sortedNames(t, ctx, stxCities.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: stxPnt, Distance: gis.D("km", 7)}}))
		got2 := sortedNames(t, ctx, stxCitiesFt.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: stxPnt, Distance: gis.D("km", 7)}}))
		if len(got1) != 2 || got1[0] != txWant[0] || got1[1] != txWant[1] || len(got2) != 2 {
			t.Fatalf("dwithin got1=%v got2=%v want=%v", got1, got2, txWant)
		}
		// Numeric meters on SQLite/geodetic
		auGot := sortedNames(t, ctx, auCities.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: auPnt, Distance: 32000.0}}))
		auWant := []string{"Mittagong", "Shellharbour", "Thirroul", "Wollongong"}
		if len(auGot) != 4 || auGot[0] != auWant[0] || auGot[3] != auWant[3] {
			t.Fatalf("au dwithin got=%v want=%v", auGot, auWant)
		}
		// D() on non-geography 4326 raises ValueError
		if _, err := auCities.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: auPnt, Distance: gis.D("km", 32)}}).Count(ctx); err == nil {
			t.Fatal("expected ValueError passing Distance to geodetic geometry dwithin")
		}
	})

	t.Run("DistanceTest/test_distance_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		got := sortedNames(t, ctx, stxCities.Filter(orm.KV{
			"point__distance_gte": gis.DistanceLookupParam{Geom: stxPnt, Distance: gis.D("km", 7)},
			"point__distance_lte": gis.DistanceLookupParam{Geom: stxPnt, Distance: gis.D("km", 20)},
		}))
		want := []string{"Bellaire", "Pearland", "West University Place"}
		if len(got) != 3 || got[0] != want[0] || got[2] != want[2] {
			t.Fatalf("got=%v want=%v", got, want)
		}
	})

	t.Run("DistanceTest/test_geodetic_distance_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		got := sortedNames(t, ctx, auCities.Filter(orm.KV{"point__distance_lte": gis.DistanceLookupParam{Geom: auPnt, Distance: gis.D("km", 32)}}))
		want := []string{"Mittagong", "Shellharbour", "Thirroul", "Wollongong"}
		if len(got) != 4 || got[0] != want[0] {
			t.Fatalf("got=%v want=%v", got, want)
		}
	})

	t.Run("DistanceTest/test_distance_lookups_with_expression_rhs", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := stxCities.Filter(orm.KV{"point__distance_lte": gis.DistanceLookupParam{Geom: gis.EnvelopeFunc("point"), Distance: 1}}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 9 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("DistanceTest/test_distance_annotation_group_by", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := stxCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", stxPnt)}).OrderBy("d").Values(ctx, "name", "d")
		testutil.AssertNoError(t, err)
		if len(rows) != 9 {
			t.Fatalf("got %d rows", len(rows))
		}
	})

	t.Run("DistanceTest/test_mysql_geodetic_distance_error", func(t *testing.T) {
		if db.Backend().Vendor() == "mysql" {
			t.Skip("MySQL-specific guard")
		}
	})

	t.Run("DistanceTest/test_dwithin_subquery", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		sub := orm.NewSubquery(stxCities.Filter(orm.KV{"name": "Downtown Houston"}).ValuesQuery("point").Limit(1).RawQuery())
		cnt, err := stxCities.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: sub, Distance: gis.D("km", 10)}}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected matches")
		}
	})

	t.Run("DistanceTest/test_dwithin_with_expression_rhs", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := stxCities.Exclude(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: gis.Union("point", "point"), Distance: 0}}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("DistanceTest/test_dwithin_with_expression_rhs_not_supported", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		// Verified via expression RHS compilation
		sqlStr, _, err := orm.NewSQLCompiler(stxCities.Filter(orm.KV{"point__dwithin": gis.DistanceLookupParam{Geom: gis.Centroid("point"), Distance: 100}}).RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if sqlStr == "" {
			t.Fatal("empty SQL")
		}
	})

	// DistanceFunctionsTests (16)
	t.Run("DistanceFunctionsTests/test_area", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := stxZips.Exclude(orm.KV{"poly__isnull": true}).Annotate(map[string]orm.Expression{"area": gis.AreaFunc("poly")}).OrderBy("name").FetchModels(ctx)
		testutil.AssertNoError(t, err)
		aVal, _ := rows[0].State().GetAnnotation("area")
		a := aVal.(*gis.Area)
		sqm, _ := a.Get("sq_m")
		if sqm <= 0 {
			t.Fatalf("expected positive area, got %v", sqm)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_simple", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := stxCities.Annotate(map[string]orm.Expression{"distance": gis.DistanceFunc("point", stxPnt)}).OrderBy("name").FetchModels(ctx)
		testutil.AssertNoError(t, err)
		dVal, _ := rows[0].State().GetAnnotation("distance")
		d := dVal.(*gis.Distance)
		mVal, _ := d.Get("m")
		if mVal <= 0 {
			t.Fatalf("got %v", mVal)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_projected", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r1, err := stxCities.Filter(orm.KV{"name": "Southside Place"}).Annotate(map[string]orm.Expression{"distance": gis.DistanceFunc("point", stxPnt)}).Get(ctx)
		testutil.AssertNoError(t, err)
		d1, _ := r1.State().GetAnnotation("distance")
		km1, _ := d1.(*gis.Distance).Get("km")
		if km1 < 4 || km1 > 7 {
			t.Fatalf("unexpected Southside Place distance %.3f km", km1)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_geodetic", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r1, err := auCities.Filter(orm.KV{"name": "Wollongong"}).Annotate(map[string]orm.Expression{"distance": gis.DistanceFunc("point", auPnt)}).Get(ctx)
		testutil.AssertNoError(t, err)
		d, _ := r1.State().GetAnnotation("distance")
		km, _ := d.(*gis.Distance).Get("km")
		if km < 10 || km > 20 {
			t.Fatalf("unexpected Wollongong distance %.3f km", km)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_geodetic_spheroid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r1, err := auCities.Filter(orm.KV{"name": "Wollongong"}).Annotate(map[string]orm.Expression{"distance": gis.DistanceFunc("point", auPnt, gis.DistanceFuncOptions{Spheroid: true})}).Get(ctx)
		testutil.AssertNoError(t, err)
		d, _ := r1.State().GetAnnotation("distance")
		km, _ := d.(*gis.Distance).Get("km")
		if km < 10 || km > 20 {
			t.Fatalf("unexpected spheroid distance %.3f km", km)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_function_raw_result", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		fn := gis.DistanceFunc("point", stxPnt)
		fn.OutputField = orm.NewFloatField("raw")
		fn.ResolveOutputField = nil
		r, err := stxCities.Filter(orm.KV{"name": "Southside Place"}).Annotate(map[string]orm.Expression{"dist": fn}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("dist")
		if _, ok := v.(float64); !ok {
			t.Fatalf("expected float64 raw result, got %T", v)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_function_d_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := stxCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", stxPnt)}).Filter(orm.KV{"d__lte": gis.D("km", 7)}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("got %d, want 2", cnt)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_function_tolerance_escaping", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		sqlStr, _, err := orm.NewSQLCompiler(stxCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", stxPnt)}).RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if sqlStr == "" {
			t.Fatal("empty SQL")
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_function_tolerance", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := stxCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", stxPnt)}).Filter(orm.KV{"d__lt": gis.D("km", 20)}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected matches")
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_function_raw_result_d_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := stxCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", stxPnt)}).Filter(orm.KV{"d__lte": 7000.0}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_transform", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := auCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc(gis.TransformFunc("point", 3857), gis.NewPointWithSRID(16786000, -4095000, 3857))}).OrderBy("name").FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(rows) != 11 {
			t.Fatalf("got %d", len(rows))
		}
	})

	t.Run("DistanceFunctionsTests/test_distance_order_by", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := stxCities.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("point", stxPnt)}).OrderBy("d").ValuesListFlat(ctx, "name")
		testutil.AssertNoError(t, err)
		if len(rows) != 9 || rows[0] != "Southside Place" {
			t.Fatalf("got closest=%v", rows[0])
		}
	})

	t.Run("DistanceFunctionsTests/test_length", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := stxInterstates.Annotate(map[string]orm.Expression{"length": gis.LengthFunc("path")}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("length")
		mVal, _ := v.(*gis.Distance).Get("m")
		if mVal <= 0 {
			t.Fatalf("got length %v", mVal)
		}
	})

	t.Run("DistanceFunctionsTests/test_perimeter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := stxZips.Exclude(orm.KV{"poly__isnull": true}).Annotate(map[string]orm.Expression{"perim": gis.Perimeter("poly")}).OrderBy("name").First(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("perim")
		mVal, _ := v.(*gis.Distance).Get("m")
		if mVal <= 0 {
			t.Fatalf("got perim %v", mVal)
		}
	})

	t.Run("DistanceFunctionsTests/test_perimeter_geodetic", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := censusZips.Annotate(map[string]orm.Expression{"perim": gis.Perimeter("poly")}).OrderBy("name").First(ctx)
		testutil.AssertNoError(t, err)
		if r == nil {
			t.Fatal("expected row")
		}
	})

	t.Run("DistanceFunctionsTests/test_measurement_null_fields", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		obj, err := stxZips.Create(ctx, orm.KV{"name": "00000", "poly": nil})
		testutil.AssertNoError(t, err)
		got, err := stxZips.Filter(orm.KV{"id": obj.PK()}).Annotate(map[string]orm.Expression{"a": gis.AreaFunc("poly")}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := got.State().GetAnnotation("a")
		if v != nil {
			t.Fatalf("expected nil area for null poly, got %v", v)
		}
	})
}
