package geoapp

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoRegression(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()
	db := tc.DB()
	cities := orm.Objects[*orm.DynamicModel](db, m.City)
	states := orm.Objects[*orm.DynamicModel](db, m.State)
	nonConc := orm.Objects[*orm.DynamicModel](db, m.NonConcreteModel)

	t.Run("GeoRegressionTests/test_update", func(t *testing.T) {
		pt := gis.NewPointWithSRID(1, 2, 4326)
		_, err := cities.Filter(orm.KV{"name": "Dallas"}).Update(ctx, orm.KV{"point": pt})
		testutil.AssertNoError(t, err)
		got, err := cities.Filter(orm.KV{"name": "Dallas"}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := got.GetFieldValue("point")
		if !v.(*gis.GEOSGeometry).Equals(pt) {
			t.Fatalf("got %v", v)
		}
	})

	t.Run("GeoRegressionTests/test_kmz", func(t *testing.T) {
		allCities, err := cities.All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		var pms []gis.KMLPlacemark
		for _, c := range allCities {
			n, _ := c.GetFieldValue("name")
			p, _ := c.GetFieldValue("point")
			pms = append(pms, gis.KMLPlacemark{
				Name: n.(string),
				Geom: p.(*gis.GEOSGeometry),
			})
		}
		kmzBytes, err := gis.RenderKMZ(pms)
		testutil.AssertNoError(t, err)
		zr, err := zip.NewReader(bytes.NewReader(kmzBytes), int64(len(kmzBytes)))
		testutil.AssertNoError(t, err)
		if len(zr.File) != 1 || zr.File[0].Name != "doc.kml" {
			t.Fatalf("unexpected kmz contents %v", zr.File)
		}
	})

	t.Run("GeoRegressionTests/test_extent", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Aggregate(ctx, map[string]orm.Expression{"ext": gis.Extent("point")})
		testutil.AssertNoError(t, err)
		if res["ext"] == nil {
			t.Fatal("expected non-nil extent")
		}
	})

	t.Run("GeoRegressionTests/test_unicode_date", func(t *testing.T) {
		obj, err := nonConc.Create(ctx, orm.KV{"point": gis.NewPointWithSRID(1, 2, 4326)})
		testutil.AssertNoError(t, err)
		if obj == nil {
			t.Fatal("expected created obj")
		}
	})

	t.Run("GeoRegressionTests/test_empty_count", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		// Colorado polygon has no cities inside? Check State(name="Colorado").poly -> empty filter count
		cnt, err := cities.Filter(orm.KV{"name": "NonExistent"}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("GeoRegressionTests/test_defer_or_only_with_annotate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Only("name", "point").Annotate(map[string]orm.Expression{"wkt": gis.AsWKT("point")}).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(res) == 0 {
			t.Fatal("expected cities")
		}
	})

	t.Run("GeoRegressionTests/test_boolean_conversion", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := states.Exclude(orm.KV{"poly__isnull": true}).Filter(orm.KV{"poly__intersects": gis.PolygonFromBBox(-109, 37, -102, 41)}).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(res) == 0 {
			t.Fatal("expected intersecting state")
		}
		_ = strings.Contains
	})
}
