package core_tests

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestSpatialRefSys(t *testing.T) {
	t.Run("SpatialRefSysTest/test_get_units", func(t *testing.T) {
		srs4326, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		u, uName := gis.GetUnitsFromWKT(srs4326.WKT())
		testutil.AssertAlmostEqual(t, u, 0.01745329251994328, 6)
		if !strings.EqualFold(uName, "degree") {
			t.Fatalf("got %q", uName)
		}
		srs32140, err := gis.NewSpatialReference(32140)
		testutil.AssertNoError(t, err)
		u2, uName2 := gis.GetUnitsFromWKT(srs32140.WKT())
		testutil.AssertAlmostEqual(t, u2, 1.0, 6)
		if !strings.EqualFold(uName2, "metre") && !strings.EqualFold(uName2, "meter") {
			t.Fatalf("got %q", uName2)
		}
	})

	t.Run("SpatialRefSysTest/test_retrieve", func(t *testing.T) {
		srs, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		entry := gis.SpatialRefSysMixin{
			SRID:     4326,
			AuthName: "EPSG",
			AuthSRID: 4326,
			SrText:   srs.WKT(),
		}
		if entry.SRID != 4326 || entry.AuthName != "EPSG" {
			t.Fatalf("unexpected entry: %+v", entry)
		}
	})

	t.Run("SpatialRefSysTest/test_osr", func(t *testing.T) {
		srs, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		entry := gis.SpatialRefSysMixin{SRID: 4326, SrText: srs.WKT()}
		got, err := entry.SRS()
		testutil.AssertNoError(t, err)
		if srid, ok := got.SRID(); !ok || srid != 4326 || !got.Geographic() {
			t.Fatalf("unexpected SRS %v", got)
		}
	})

	t.Run("SpatialRefSysTest/test_ellipsoid", func(t *testing.T) {
		srs, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		sph := gis.GetSpheroidFromWKT(srs.WKT(), true)
		if !strings.Contains(sph, "SPHEROID[") || !strings.Contains(sph, "6378137") {
			t.Fatalf("unexpected spheroid %q", sph)
		}
		nameOnly := gis.GetSpheroidFromWKT(srs.WKT(), false)
		if !strings.Contains(nameOnly, "WGS") {
			t.Fatalf("unexpected spheroid name %q", nameOnly)
		}
	})

	t.Run("SpatialRefSysTest/test_add_entry", func(t *testing.T) {
		reg := orm.NewRegistry()
		meta := gis.SpatialRefSysModel()
		meta.Managed = true
		reg.Register(meta)
		tc := ormtest.NewTestCase(t, reg)
		ctx := context.Background()
		srs, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		mgr := orm.Objects[*orm.DynamicModel](tc.DB(), meta)
		_, err = mgr.Create(ctx, orm.KV{
			"srid":      4326,
			"auth_name": "EPSG",
			"auth_srid": 4326,
			"srtext":    srs.WKT(),
			"proj4text": srs.PROJ(),
		})
		testutil.AssertNoError(t, err)
		row, err := mgr.Filter(orm.KV{"srid": 4326}).Get(ctx)
		testutil.AssertNoError(t, err)
		if row.PK() != int64(4326) && row.PK() != 4326 {
			t.Fatalf("unexpected pk %v (%T)", row.PK(), row.PK())
		}
	})
}
