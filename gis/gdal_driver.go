package gis

import (
	"fmt"
	"strings"
)

// Driver represents a GDAL/OGR vector or raster driver.
type Driver struct {
	Name string
}

var validDrivers = map[string]string{
	"esri shapefile": "ESRI Shapefile",
	"mapinfo file":   "MapInfo File",
	"tiger":          "TIGER",
	"s57":            "S57",
	"dgn":            "DGN",
	"memory":         "Memory",
	"csv":            "CSV",
	"gml":            "GML",
	"kml":            "KML",
	"geojson":        "GeoJSON",
	"ogr_vrt":        "OGR_VRT",
	"gtiff":          "GTiff",
	"jpeg":           "JPEG",
	"mem":            "MEM",
	"png":            "PNG",
}

var driverAliases = map[string]string{
	"esri":       "ESRI Shapefile",
	"shape":      "ESRI Shapefile",
	"shp":        "ESRI Shapefile",
	"tiger/line": "TIGER",
	"tiff":       "GTiff",
	"tif":        "GTiff",
	"jpg":        "JPEG",
	"json":       "GeoJSON",
	"vrt":        "OGR_VRT",
}

// NewDriver resolves a GDAL/OGR driver name or alias.
func NewDriver(name string) (*Driver, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if canon, ok := validDrivers[key]; ok {
		return &Driver{Name: canon}, nil
	}
	if canon, ok := driverAliases[key]; ok {
		return &Driver{Name: canon}, nil
	}
	return nil, newGDALException(fmt.Sprintf("Could not initialize driver: %q", name))
}

func (d *Driver) String() string {
	if d == nil {
		return ""
	}
	return d.Name
}
