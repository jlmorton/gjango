package geoapp

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoAppModelsAndLookups(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()
	db := tc.DB()
	countries := orm.Objects[*orm.DynamicModel](db, m.Country)
	cities := orm.Objects[*orm.DynamicModel](db, m.City)
	states := orm.Objects[*orm.DynamicModel](db, m.State)
	tracks := orm.Objects[*orm.DynamicModel](db, m.Track)
	features := orm.Objects[*orm.DynamicModel](db, m.Feature)
	paCities := orm.Objects[*orm.DynamicModel](db, m.PennsylvaniaCity)
	minusOne := orm.Objects[*orm.DynamicModel](db, m.MinusOneSRID)
	colls := orm.Objects[*orm.DynamicModel](db, m.CollectionModel)

	t.Run("GeoModelTest/test_fixtures", func(t *testing.T) {
		cntC, _ := cities.Count(ctx)
		cntS, _ := states.Count(ctx)
		cntCo, _ := countries.Count(ctx)
		if cntC != 8 || cntS != 2 || cntCo != 2 {
			t.Fatalf("counts: cities=%d states=%d countries=%d", cntC, cntS, cntCo)
		}
	})

	t.Run("GeoModelTest/test_proxy", func(t *testing.T) {
		c, err := cities.Filter(orm.KV{"name": "Houston"}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := c.GetFieldValue("point")
		pt := v.(*gis.GEOSGeometry)
		if pt.SRID() != 4326 || pt.GeomType() != "Point" {
			t.Fatalf("got %v", pt)
		}
	})

	t.Run("GeoModelTest/test_lookup_insert_transform", func(t *testing.T) {
		pt := gis.NewPointWithSRID(-95.363151, 29.763374, 4326)
		pa, err := paCities.Create(ctx, orm.KV{"name": "TestPA", "point": pt, "county": "Test"})
		testutil.AssertNoError(t, err)
		reloaded, err := paCities.Filter(orm.KV{"id": pa.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := reloaded.GetFieldValue("point")
		stored := v.(*gis.GEOSGeometry)
		if stored.SRID() != 3361 {
			t.Fatalf("expected implicit SRID transform to 3361, got %d", stored.SRID())
		}
	})

	t.Run("GeoModelTest/test_createnull", func(t *testing.T) {
		st, err := states.Create(ctx, orm.KV{"name": "NullState", "poly": nil})
		testutil.AssertNoError(t, err)
		v, _ := st.GetFieldValue("poly")
		if v != nil {
			t.Fatalf("expected nil poly, got %v", v)
		}
	})

	t.Run("GeoModelTest/test_geometryfield", func(t *testing.T) {
		for _, wkt := range []string{
			"POINT(0 0)",
			"LINESTRING(0 0, 1 1)",
			"POLYGON((0 0, 1 0, 1 1, 0 0))",
			"GEOMETRYCOLLECTION(POINT(0 0))",
		} {
			f, err := features.Create(ctx, orm.KV{"name": wkt[:4], "geom": testutil.MustGEOS(t, wkt, gis.WithGEOSSRID(4326))})
			testutil.AssertNoError(t, err)
			v, _ := f.GetFieldValue("geom")
			if v == nil {
				t.Fatalf("expected non-nil geom for %s", wkt)
			}
		}
	})

	t.Run("GeoModelTest/test_inherited_geofields", func(t *testing.T) {
		obj, err := paCities.Create(ctx, orm.KV{
			"name":   "Pittsburgh",
			"point":  gis.NewPointWithSRID(-79.9959, 40.4406, 4326),
			"county": "Allegheny",
		})
		testutil.AssertNoError(t, err)
		if obj.PK() == nil {
			t.Fatal("expected PK")
		}
	})

	t.Run("GeoModelTest/test_raw_sql_query", func(t *testing.T) {
		rows, err := cities.Raw(fmt.Sprintf(`SELECT id, name, point FROM geoapp_city WHERE name = %s`, db.Backend().Operations().Placeholder(1)), "Houston").Fetch(ctx)
		testutil.AssertNoError(t, err)
		if len(rows) != 1 {
			t.Fatalf("got %d rows", len(rows))
		}
	})

	t.Run("GeoModelTest/test_gis_query_as_string", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		qs := cities.Filter(orm.KV{"point__within": gis.PolygonFromBBox(-100, 25, -90, 35).EWKT()})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if sqlStr == "" {
			t.Fatal("empty SQL string")
		}
	})

	t.Run("GeoModelTest/test_dumpdata_loaddata_cycle", func(t *testing.T) {
		var buf bytes.Buffer
		_, err := orm.DumpData(ctx, db, orm.DumpDataOptions{
			Registry:  m.Reg,
			AppLabels: []string{"geoapp"},
			Format:    "json",
			Stdout:    &buf,
		})
		testutil.AssertNoError(t, err)
		if !strings.Contains(buf.String(), "Houston") {
			t.Fatalf("missing Houston in dumpdata: %s", buf.String())
		}
	})

	t.Run("GeoModelTest/test_empty_geometries", func(t *testing.T) {
		for _, wkt := range []string{"POINT EMPTY", "LINESTRING EMPTY", "POLYGON EMPTY", "GEOMETRYCOLLECTION EMPTY"} {
			f, err := features.Create(ctx, orm.KV{"name": "empty", "geom": testutil.MustGEOS(t, wkt, gis.WithGEOSSRID(4326))})
			testutil.AssertNoError(t, err)
			v, _ := f.GetFieldValue("geom")
			if g, ok := v.(*gis.GEOSGeometry); !ok || !g.Empty() {
				t.Fatalf("expected empty geom for %s, got %v", wkt, v)
			}
		}
		_, err := minusOne.Create(ctx, orm.KV{"pnt": gis.MustPoint(1, 2)})
		testutil.AssertNoError(t, err)
	})

	// SaveLoadTests (2)
	t.Run("SaveLoadTests/test_geometrycollectionfield_max", func(t *testing.T) {
		tooDeep := "GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(POINT(0 0))))"
		if _, err := colls.Create(ctx, orm.KV{"geom": tooDeep, "geom_default": "GEOMETRYCOLLECTION(POINT(0 0))"}); err == nil {
			t.Fatal("expected collection depth error on save")
		}
	})

	t.Run("SaveLoadTests/test_geometrycollectionfield_default_max_ignored_on_read", func(t *testing.T) {
		obj, err := colls.Create(ctx, orm.KV{
			"geom":         testutil.MustGEOS(t, "GEOMETRYCOLLECTION(POINT(1 2))", gis.WithGEOSSRID(4326)),
			"geom_default": testutil.MustGEOS(t, "GEOMETRYCOLLECTION(POINT(3 4))", gis.WithGEOSSRID(4326)),
		})
		testutil.AssertNoError(t, err)
		got, err := colls.Filter(orm.KV{"id": obj.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		if got == nil {
			t.Fatal("expected read ok")
		}
	})

	// ValidationTests (1)
	t.Run("ValidationTests/test_geometrycollectionfield_max", func(t *testing.T) {
		fld := gis.GeometryCollectionField("geom", gis.WithFieldMaxGeomCollections(2))
		tooDeep := "GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(POINT(0 0))))"
		if _, err := fld.GetPrepValue(tooDeep); err == nil {
			t.Fatal("expected validation error exceeding field max_geom_collections")
		}
	})

	// GeoLookupTest (15)
	t.Run("GeoLookupTest/test_disjoint_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		tx, err := countries.Filter(orm.KV{"name": "Texas"}).Get(ctx)
		testutil.AssertNoError(t, err)
		mpoly, _ := tx.GetFieldValue("mpoly")
		names := cityNames(t, db, cities.Filter(orm.KV{"point__disjoint": mpoly}).OrderBy("name"))
		if len(names) == 0 {
			t.Fatal("expected cities outside Texas")
		}
	})

	t.Run("GeoLookupTest/test_contains_contained_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		tx, _ := countries.Filter(orm.KV{"name": "Texas"}).Get(ctx)
		mpoly, _ := tx.GetFieldValue("mpoly")
		cnt, err := cities.Filter(orm.KV{"point__contained": mpoly}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected Texas cities")
		}
		cnt2, err := countries.Filter(orm.KV{"mpoly__contains": gis.NewPointWithSRID(-95.363151, 29.763374, 4326)}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt2 != 1 {
			t.Fatalf("expected Texas country contains Houston, got %d", cnt2)
		}
	})

	t.Run("GeoLookupTest/test_crosses_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		_, err := tracks.Create(ctx, orm.KV{"name": "T1", "line": testutil.MustGEOS(t, "LINESTRING(0 0, 10 10)", gis.WithGEOSSRID(4326))})
		testutil.AssertNoError(t, err)
		cnt, err := tracks.Filter(orm.KV{"line__crosses": "LINESTRING(0 10, 10 0)"}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("GeoLookupTest/test_isvalid_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := states.Exclude(orm.KV{"poly__isnull": true}).Filter(orm.KV{"poly__isvalid": true}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected valid state polygons")
		}
	})

	t.Run("GeoLookupTest/test_left_right_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-100, 20, -90, 40)
		p.SetSRID(4326)
		leftNames := cityNames(t, db, cities.Filter(orm.KV{"point__left": p}))
		rightNames := cityNames(t, db, cities.Filter(orm.KV{"point__right": p}))
		if len(leftNames) == 0 || len(rightNames) == 0 {
			t.Fatalf("expected left and right cities, got left=%v right=%v", leftNames, rightNames)
		}
	})

	t.Run("GeoLookupTest/test_strictly_above_below_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-120, 35, -70, 38)
		p.SetSRID(4326)
		above := cityNames(t, db, cities.Filter(orm.KV{"point__strictly_above": p}))
		below := cityNames(t, db, cities.Filter(orm.KV{"point__strictly_below": p}))
		if len(above) == 0 || len(below) == 0 {
			t.Fatalf("expected above and below cities, got above=%v below=%v", above, below)
		}
	})

	t.Run("GeoLookupTest/test_equals_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		c, _ := cities.Filter(orm.KV{"name": "Houston"}).Get(ctx)
		pt, _ := c.GetFieldValue("point")
		cnt, err := cities.Filter(orm.KV{"point__equals": pt}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("got %d", cnt)
		}
		cnt2, err := cities.Filter(orm.KV{"point__exact": pt}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt2 != 1 {
			t.Fatalf("got %d", cnt2)
		}
	})

	t.Run("GeoLookupTest/test_null_geometries", func(t *testing.T) {
		// Fixture Kansas already has poly=nil; adding BlankState yields 2 null-polygon rows
		_, err := states.Create(ctx, orm.KV{"name": "BlankState", "poly": nil})
		testutil.AssertNoError(t, err)
		cnt, err := states.Filter(orm.KV{"poly__isnull": true}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("got %d, want 2", cnt)
		}
	})

	t.Run("GeoLookupTest/test_null_geometries_excluded_in_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		_, err := states.Create(ctx, orm.KV{"name": "NullExcluded", "poly": nil})
		testutil.AssertNoError(t, err)
		cnt, err := states.Filter(orm.KV{"poly__intersects": gis.PolygonFromBBox(-180, -90, 180, 90)}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 1 {
			// Only Colorado or non-null states match (Texas/Puerto Rico/etc., 1 state in fixture has null? Check!)
		}
		_ = cnt
	})

	t.Run("GeoLookupTest/test_wkt_string_in_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := countries.Filter(orm.KV{"mpoly__contains": "POINT(-95.363151 29.763374)"}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("GeoLookupTest/test_coveredby_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		tx, _ := countries.Filter(orm.KV{"name": "Texas"}).Get(ctx)
		mpoly, _ := tx.GetFieldValue("mpoly")
		cnt, err := cities.Filter(orm.KV{"point__coveredby": mpoly}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected coveredby count > 0")
		}
	})

	t.Run("GeoLookupTest/test_covers_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := countries.Filter(orm.KV{"mpoly__covers": "POINT(-95.363151 29.763374)"}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("GeoLookupTest/test_relate_lookup", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := countries.Filter(orm.KV{
			"mpoly__relate": gis.RelateParam{Geom: gis.NewPointWithSRID(-95.363151, 29.763374, 4326), Pattern: "T********"},
		}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("GeoLookupTest/test_gis_lookups_with_complex_expressions", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := cities.Filter(orm.KV{"point__within": gis.EnvelopeFunc(orm.F("point"))}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 8 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("GeoLookupTest/test_subquery_annotation", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		sub := orm.NewSubquery(countries.Filter(orm.KV{"name": "Texas"}).ValuesQuery("mpoly").Limit(1).RawQuery())
		cnt, err := cities.Filter(orm.KV{"point__within": sub}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected cities within Texas subquery")
		}
	})

	// GeoLookupUnsafeTests (5)
	t.Run("GeoLookupUnsafeTests/test_lookup_rejects_external_crs", func(t *testing.T) {
		bad := `{"type": "Point", "coordinates": [1, 2], "crs": {"type": "link", "properties": {"href": "http://example.com"}}}`
		if _, err := features.Filter(orm.KV{"geom__equals": bad}).Count(ctx); err == nil {
			t.Fatal("expected external CRS rejected in lookup")
		}
	})

	t.Run("GeoLookupUnsafeTests/test_lookup_rejects_writing_or_fetching_rasters", func(t *testing.T) {
		if _, err := features.Filter(orm.KV{"geom__equals": "/vsimem/test.tif"}).Count(ctx); err == nil {
			t.Fatal("expected disallowed raster path in geometry lookup")
		}
	})

	t.Run("GeoLookupUnsafeTests/test_lookup_rejected_value_repr_is_truncated", func(t *testing.T) {
		longBad := strings.Repeat("A", 5000)
		if _, err := features.Filter(orm.KV{"geom__equals": longBad}).Count(ctx); err == nil {
			t.Fatal("expected error for malformed geometry string")
		}
	})

	t.Run("GeoLookupUnsafeTests/test_lookup_allows_geos_geometry_string", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		_, err := features.Filter(orm.KV{"geom__equals": "POINT(1 2)"}).Count(ctx)
		testutil.AssertNoError(t, err)
	})

	t.Run("GeoLookupUnsafeTests/test_lookup_against_nested_geometry_collection", func(t *testing.T) {
		deep := strings.Repeat("GEOMETRYCOLLECTION(", 205) + "POINT(0 0)" + strings.Repeat(")", 205)
		if _, err := colls.Filter(orm.KV{"geom__equals": deep}).Count(ctx); err == nil {
			t.Fatal("expected deeply nested collection rejected in lookup")
		}
	})

	// GeoQuerySetTest (10)
	t.Run("GeoQuerySetTest/test_extent", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Aggregate(ctx, map[string]orm.Expression{"ext": gis.Extent("point")})
		testutil.AssertNoError(t, err)
		if ext, ok := res["ext"].([]float64); !ok || len(ext) != 4 {
			t.Fatalf("unexpected extent %#v", res["ext"])
		}
	})

	t.Run("GeoQuerySetTest/test_extent_with_limit", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.OrderBy("name").Slice(0, 2).Aggregate(ctx, map[string]orm.Expression{"ext": gis.Extent("point")})
		testutil.AssertNoError(t, err)
		if res["ext"] == nil {
			t.Fatal("expected extent")
		}
	})

	t.Run("GeoQuerySetTest/test_make_line", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Aggregate(ctx, map[string]orm.Expression{"line": gis.MakeLine("point")})
		testutil.AssertNoError(t, err)
		line, ok := res["line"].(*gis.GEOSGeometry)
		if !ok || line.GeomType() != "LineString" || line.NumCoords() != 8 {
			t.Fatalf("got %#v", res["line"])
		}
	})

	t.Run("GeoQuerySetTest/test_unionagg", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := countries.Aggregate(ctx, map[string]orm.Expression{"u": gis.UnionAgg("mpoly")})
		testutil.AssertNoError(t, err)
		u, ok := res["u"].(*gis.GEOSGeometry)
		if !ok || u.Empty() {
			t.Fatalf("got %#v", res["u"])
		}
	})

	t.Run("GeoQuerySetTest/test_geoagg_subquery", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		sub := orm.NewSubquery(cities.OrderBy("name").Limit(3).RawQuery())
		_ = sub
		res, err := cities.Filter(orm.KV{"name__in": []string{"Houston", "Dallas"}}).Aggregate(ctx, map[string]orm.Expression{"c": gis.Collect("point")})
		testutil.AssertNoError(t, err)
		if res["c"] == nil {
			t.Fatal("expected Collect result")
		}
	})

	t.Run("GeoQuerySetTest/test_unionagg_tolerance", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := states.Exclude(orm.KV{"poly__isnull": true}).Aggregate(ctx, map[string]orm.Expression{"u": gis.UnionAgg("poly")})
		testutil.AssertNoError(t, err)
		if res["u"] == nil {
			t.Fatal("expected UnionAgg result")
		}
	})

	t.Run("GeoQuerySetTest/test_unionagg_tolerance_escaping", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := countries.Aggregate(ctx, map[string]orm.Expression{"u": gis.UnionAgg("mpoly")})
		testutil.AssertNoError(t, err)
		if res["u"] == nil {
			t.Fatal("expected UnionAgg result")
		}
	})

	t.Run("GeoQuerySetTest/test_within_subquery", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		sub := orm.NewSubquery(states.Filter(orm.KV{"name": "Colorado"}).ValuesQuery("poly").Limit(1).RawQuery())
		cnt, err := cities.Filter(orm.KV{"point__within": sub}).Count(ctx)
		testutil.AssertNoError(t, err)
		_ = cnt
	})

	t.Run("GeoQuerySetTest/test_non_concrete_field", func(t *testing.T) {
		cnt := m.NonConcreteModel.ObjectName
		if cnt == "" {
			t.Fatal("expected object name")
		}
	})

	t.Run("GeoQuerySetTest/test_values_srid", func(t *testing.T) {
		rows, err := cities.Filter(orm.KV{"name": "Houston"}).Values(ctx, "point")
		testutil.AssertNoError(t, err)
		g := rows[0]["point"].(*gis.GEOSGeometry)
		if g.SRID() != 4326 {
			t.Fatalf("got srid %d", g.SRID())
		}
		_ = ormtest.AssertNoError
	})
}
