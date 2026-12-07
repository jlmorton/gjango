package gdal_tests

import (
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestSpatialRef(t *testing.T) {
	t.Run("SpatialRefTest/test01_wkt", func(t *testing.T) {
		srs, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		if srs.WKT() == "" {
			t.Fatal("empty WKT")
		}
		srs2, err := gis.NewSpatialReference(srs.WKT())
		testutil.AssertNoError(t, err)
		if !srs2.Geographic() {
			t.Fatal("expected geographic")
		}
	})

	t.Run("SpatialRefTest/test02_bad_wkt", func(t *testing.T) {
		if _, err := gis.NewSpatialReference("FOOBAR"); !errors.Is(err, gis.ErrSRS) {
			t.Fatalf("expected ErrSRS, got %v", err)
		}
		if _, err := gis.NewSpatialReference("GEOGCS[]"); !errors.Is(err, gis.ErrSRS) {
			t.Fatalf("expected ErrSRS, got %v", err)
		}
	})

	t.Run("SpatialRefTest/test03_get_wkt", func(t *testing.T) {
		srs, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		if !strings.Contains(srs.PrettyWKT(), "\n") || !strings.Contains(srs.XML(), "<") {
			t.Fatalf("unexpected PrettyWKT/XML")
		}
	})

	t.Run("SpatialRefTest/test04_proj", func(t *testing.T) {
		srs, err := gis.NewSpatialReference("+proj=longlat +datum=WGS84 +no_defs")
		testutil.AssertNoError(t, err)
		if !strings.Contains(srs.PROJ(), "+proj=longlat") {
			t.Fatalf("got PROJ %q", srs.PROJ())
		}
	})

	t.Run("SpatialRefTest/test05_epsg", func(t *testing.T) {
		for _, code := range []any{4326, "4326", "EPSG:4326", 32140, 3857, 27700} {
			s, err := gis.NewSpatialReference(code)
			testutil.AssertNoError(t, err)
			if s.WKT() == "" {
				t.Fatalf("empty WKT for %v", code)
			}
		}
	})

	t.Run("SpatialRefTest/test07_boolean_props", func(t *testing.T) {
		g, _ := gis.NewSpatialReference(4326)
		p, _ := gis.NewSpatialReference(32140)
		if !g.Geographic() || g.Projected() || g.Local() {
			t.Fatal("4326 boolean props mismatch")
		}
		if p.Geographic() || !p.Projected() || p.Local() {
			t.Fatal("32140 boolean props mismatch")
		}
	})

	t.Run("SpatialRefTest/test08_angular_linear", func(t *testing.T) {
		g, _ := gis.NewSpatialReference(4326)
		p, _ := gis.NewSpatialReference(32140)
		if !strings.EqualFold(g.AngularName(), "degree") {
			t.Fatalf("got angular %q", g.AngularName())
		}
		testutil.AssertAlmostEqual(t, g.AngularUnits(), 0.01745329251994328, 6)
		testutil.AssertAlmostEqual(t, p.LinearUnits(), 1.0, 6)
	})

	t.Run("SpatialRefTest/test09_authority", func(t *testing.T) {
		g, _ := gis.NewSpatialReference(4326)
		if g.AuthName("GEOGCS") != "EPSG" || g.AuthCode("GEOGCS") != "4326" {
			t.Fatalf("got %s:%s", g.AuthName("GEOGCS"), g.AuthCode("GEOGCS"))
		}
	})

	t.Run("SpatialRefTest/test10_attributes", func(t *testing.T) {
		g, _ := gis.NewSpatialReference(4326)
		if !strings.Contains(g.Name(), "WGS") {
			t.Fatalf("got name %q", g.Name())
		}
		a, b, rf := g.Ellipsoid()
		testutil.AssertAlmostEqual(t, a, 6378137.0, 4)
		testutil.AssertAlmostEqual(t, rf, 298.257223563, 4)
		if b >= a {
			t.Fatal("expected semi_minor < semi_major")
		}
	})

	t.Run("SpatialRefTest/test11_wellknown", func(t *testing.T) {
		for _, wk := range []string{"WGS84", "WGS72", "NAD27", "NAD83"} {
			s, err := gis.NewSpatialReference(wk)
			testutil.AssertNoError(t, err)
			if !s.Geographic() {
				t.Fatalf("%s should be geographic", wk)
			}
		}
	})

	t.Run("SpatialRefTest/test12_coordtransform", func(t *testing.T) {
		src, _ := gis.NewSpatialReference(4326)
		dst, _ := gis.NewSpatialReference(32140)
		ct, err := gis.NewCoordTransform(src, dst)
		testutil.AssertNoError(t, err)
		x, y, _, err := ct.TransformPoint(-95.363151, 29.763374, 0)
		testutil.AssertNoError(t, err)
		if x < 900000 || y < 4000000 {
			t.Fatalf("unexpected 32140 transform (%v, %v)", x, y)
		}
	})

	t.Run("SpatialRefTest/test13_attr_value", func(t *testing.T) {
		s, _ := gis.NewSpatialReference(4326)
		if v := s.AttrValue("GEOGCS", 0); !strings.Contains(v, "WGS") {
			t.Fatalf("got %q", v)
		}
		if v := s.AttrValue("DATUM", 0); !strings.Contains(v, "WGS") {
			t.Fatalf("got datum %q", v)
		}
	})

	t.Run("SpatialRefTest/test_unicode", func(t *testing.T) {
		s, err := gis.NewSpatialReference(4326)
		testutil.AssertNoError(t, err)
		wkt := strings.Replace(s.WKT(), "WGS 84", "WüGS 84", 1)
		s2, err := gis.NewSpatialReference(wkt)
		testutil.AssertNoError(t, err)
		if !strings.Contains(s2.Name(), "WüGS") {
			t.Fatalf("got %q", s2.Name())
		}
	})

	t.Run("SpatialRefTest/test_axis_order", func(t *testing.T) {
		s1, _ := gis.NewSpatialReference(4326, gis.AxisOrderTraditional)
		s2, _ := gis.NewSpatialReference(4326, gis.AxisOrderAuthority)
		if s1.AxisOrder() != gis.AxisOrderTraditional || s2.AxisOrder() != gis.AxisOrderAuthority {
			t.Fatal("axis order mismatch")
		}
	})

	t.Run("SpatialRefTest/test_axis_order_invalid", func(t *testing.T) {
		if _, err := gis.NewSpatialReference(4326, gis.AxisOrder(99)); !errors.Is(err, gis.ErrSRS) {
			t.Fatalf("expected ErrSRS for invalid axis order, got %v", err)
		}
	})

	t.Run("SpatialRefTest/test_esri", func(t *testing.T) {
		s, _ := gis.NewSpatialReference(4326)
		cp := s.Clone()
		cp.ToESRI()
		if !strings.Contains(cp.WKT(), "D_WGS_1984") {
			t.Fatalf("expected ESRI WKT, got %s", cp.WKT())
		}
		cp.FromESRI()
	})

	t.Run("SpatialRefTest/test_srid", func(t *testing.T) {
		s, _ := gis.NewSpatialReference(4326)
		srid, ok := s.SRID()
		if !ok || srid != 4326 {
			t.Fatalf("got %d %v", srid, ok)
		}
	})

	t.Run("SpatialRefTest/test_no_dictionary_access", func(t *testing.T) {
		s, _ := gis.NewSpatialReference(4326)
		if s.AttrValue("NONEXISTENT_NODE", 0) != "" {
			t.Fatal("expected empty attr value")
		}
	})

	t.Run("SpatialRefTest/test_esri_prefixed_wkt", func(t *testing.T) {
		s, err := gis.NewSpatialReference(`ESRI::GEOGCS["GCS_WGS_1984",DATUM["D_WGS_1984",SPHEROID["WGS_1984",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["Degree",0.017453292519943295]]`)
		testutil.AssertNoError(t, err)
		if !s.Geographic() {
			t.Fatal("expected geographic from ESRI:: prefixed WKT")
		}
	})

	t.Run("SpatialRefTest/test_no_file_access", func(t *testing.T) {
		if _, err := gis.NewSpatialReference("/etc/passwd"); !errors.Is(err, gis.ErrSRS) {
			t.Fatalf("expected ErrSRS blocking file access, got %v", err)
		}
	})

	t.Run("SpatialRefTest/test_no_network_access", func(t *testing.T) {
		if _, err := gis.NewSpatialReference("http://example.com/4326.wkt"); !errors.Is(err, gis.ErrSRS) {
			t.Fatalf("expected ErrSRS blocking network access, got %v", err)
		}
	})
}
