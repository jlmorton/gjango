// Package gis provides a pure-Go implementation of Django 5.2's django.contrib.gis
// (GEOS geometry, GDAL/OGR vector & raster, SpatialReference & coordinate transforms,
// Distance/Area measures, GeoIP2, GeoForms, Spatial ORM fields/lookups/functions/aggregates,
// SQLite3 pure-Go spatial SQL evaluator, GeoJSON serializer, feeds/sitemaps, LayerMapping,
// and GIS migrations).
package gis

import (
	"errors"
	"fmt"
)

// Version constants matching Django's GDAL / GEOS metadata.
var (
	GDALVersion = [3]int{3, 9, 0}
	GEOSVersion = [3]int{3, 12, 0}
)

// GDALVersionBytes returns the dotted GDAL version string as bytes.
func GDALVersionBytes() []byte {
	return []byte(fmt.Sprintf("%d.%d.%d", GDALVersion[0], GDALVersion[1], GDALVersion[2]))
}

// GDALFullVersionBytes returns the full GDAL version banner as bytes.
func GDALFullVersionBytes() []byte {
	return []byte(fmt.Sprintf("GDAL %d.%d.%d, released 2024/05/07", GDALVersion[0], GDALVersion[1], GDALVersion[2]))
}

// Sentinel error types mirroring Django's GIS exception hierarchy.
var (
	ErrGEOS                  = errors.New("GEOSException")
	ErrGEOSIndex             = errors.New("GEOSIndexError")
	ErrGDAL                  = errors.New("GDALException")
	ErrSRS                   = errors.New("SRSException")
	ErrGeoIP2                = errors.New("GeoIP2Exception")
	ErrAddressNotFound       = errors.New("AddressNotFoundError")
	ErrLayerMap              = errors.New("LayerMapError")
	ErrInvalidString         = errors.New("InvalidString")
	ErrInvalidDecimal        = errors.New("InvalidDecimal")
	ErrMissingForeignKey     = errors.New("MissingForeignKey")
	ErrDisallowedRaster      = errors.New("DisallowedRasterLookup")
	ErrSuspiciousOperation   = errors.New("SuspiciousOperation")
	ErrValidation            = errors.New("ValidationError")
)

// GISError wraps a sentinel GIS error with a descriptive message.
type GISError struct {
	Kind    error
	Message string
	Cause   error
}

func (e *GISError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Kind != nil {
		return e.Kind.Error()
	}
	return "gis error"
}

func (e *GISError) Unwrap() error {
	if e.Cause != nil {
		return e.Cause
	}
	return e.Kind
}

func (e *GISError) Is(target error) bool {
	return target == e.Kind || (e.Cause != nil && errors.Is(e.Cause, target))
}

func newGISError(kind error, msg string) error {
	return &GISError{Kind: kind, Message: msg}
}

func newGEOSException(msg string) error    { return newGISError(ErrGEOS, msg) }
func newGEOSIndexError(msg string) error   { return newGISError(ErrGEOSIndex, msg) }
func newGDALException(msg string) error    { return newGISError(ErrGDAL, msg) }
func newSRSException(msg string) error     { return newGISError(ErrSRS, msg) }
func newGeoIP2Exception(msg string) error  { return newGISError(ErrGeoIP2, msg) }
func newLayerMapError(msg string) error    { return newGISError(ErrLayerMap, msg) }

// SystemCheckWarning represents a Django system check warning (e.g. gis.W001).
type SystemCheckWarning struct {
	ID      string
	Message string
	Hint    string
}

// CheckGDAL39 checks whether GDALVersion is at least 3.9, mirroring django.contrib.gis.checks.check_gdal_39.
func CheckGDAL39(ver [3]int) []SystemCheckWarning {
	if ver[0] > 3 || (ver[0] == 3 && ver[1] >= 9) {
		return nil
	}
	return []SystemCheckWarning{
		{
			ID: "gis.W001",
			Message: "The installed version of GDAL does not allow blocking file and " +
				"network access. Upgrade to GDAL 3.9 or higher to receive " +
				"protection against malicious spatial references.",
			Hint: fmt.Sprintf("Your version: (%d, %d, %d)", ver[0], ver[1], ver[2]),
		},
	}
}
