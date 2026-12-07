package core_tests

import (
	"testing"

	"github.com/jlmorton/gjango/gis"
)

func TestGISChecks(t *testing.T) {
	t.Run("GISChecksTests/test_gdal_39_warning", func(t *testing.T) {
		warnings := gis.CheckGDAL39([3]int{3, 8, 5})
		if len(warnings) != 1 || warnings[0].ID != "gis.W001" {
			t.Fatalf("expected gis.W001 warning for GDAL 3.8.5, got %v", warnings)
		}
		if w := gis.CheckGDAL39([3]int{3, 9, 0}); len(w) != 0 {
			t.Fatalf("expected no warning for GDAL 3.9.0, got %v", w)
		}
		if w := gis.CheckGDAL39([3]int{3, 9, 1}); len(w) != 0 {
			t.Fatalf("expected no warning for GDAL 3.9.1, got %v", w)
		}
	})
}
