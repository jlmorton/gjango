package gdal_tests

import (
	"testing"

	"github.com/jlmorton/gjango/gis"
)

func TestGDALBase(t *testing.T) {
	t.Run("GDALTest/test_gdal_version", func(t *testing.T) {
		if len(gis.GDALVersionBytes()) == 0 {
			t.Fatal("expected non-empty GDAL version string")
		}
		if gis.GDALVersion[0] < 3 {
			t.Fatalf("unexpected GDAL version %v", gis.GDALVersion)
		}
	})

	t.Run("GDALTest/test_gdal_full_version", func(t *testing.T) {
		full := string(gis.GDALFullVersionBytes())
		if len(full) == 0 {
			t.Fatal("expected non-empty GDAL full version")
		}
	})

	t.Run("BindingsTests/test_get_wkbsize", func(t *testing.T) {
		g, err := gis.NewOGRGeometry("POINT(1 2)")
		if err != nil {
			t.Fatal(err)
		}
		if len(g.WKB()) != 21 {
			t.Fatalf("expected 21 byte Point WKB, got %d", len(g.WKB()))
		}
	})
}
