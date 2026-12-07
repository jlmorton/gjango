package gdal_tests

import (
	"errors"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestDriver(t *testing.T) {
	t.Run("DriverTest/test01_valid_driver", func(t *testing.T) {
		for _, raw := range []string{"ESRI Shapefile", "MapInfo File", "TIGER", "S57", "DGN", "Memory", "CSV", "GML", "KML", "GeoJSON", "OGR_VRT"} {
			d, err := gis.NewDriver(raw)
			testutil.AssertNoError(t, err)
			if d.Name != raw {
				t.Fatalf("got %q, want %q", d.Name, raw)
			}
		}
	})

	t.Run("DriverTest/test02_invalid_driver", func(t *testing.T) {
		for _, bad := range []string{"Foo", "Bar", "Spatialite"} {
			if _, err := gis.NewDriver(bad); !errors.Is(err, gis.ErrGDAL) {
				t.Fatalf("expected ErrGDAL for %q, got %v", bad, err)
			}
		}
	})

	t.Run("DriverTest/test03_aliases", func(t *testing.T) {
		cases := [][2]string{
			{"esri", "ESRI Shapefile"},
			{"shape", "ESRI Shapefile"},
			{"shp", "ESRI Shapefile"},
			{"tiger/line", "TIGER"},
			{"tiff", "GTiff"},
			{"tif", "GTiff"},
			{"jpg", "JPEG"},
			{"json", "GeoJSON"},
			{"vrt", "OGR_VRT"},
		}
		for _, tc := range cases {
			d, err := gis.NewDriver(tc[0])
			testutil.AssertNoError(t, err)
			if d.Name != tc[1] {
				t.Fatalf("alias %q: got %q, want %q", tc[0], d.Name, tc[1])
			}
		}
	})

	t.Run("DriverTest/test_registered", func(t *testing.T) {
		for _, name := range []string{"GTiff", "MEM", "JPEG", "PNG"} {
			if _, err := gis.NewDriver(name); err != nil {
				t.Fatalf("expected raster driver %q registered: %v", name, err)
			}
		}
	})
}
