package gis

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jlmorton/gjango/db/backends/sqlite3"
)

func init() {
	registerSQLiteSpatialFunctions()
}

func registerSQLiteSpatialFunctions() {
	// Scalar predicates (2 args)
	reg := sqlite3.RegisterCustomFunc
	regAgg := sqlite3.RegisterCustomAggregator

	reg("st_contains", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Contains(b) }), true)
	reg("contains", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Contains(b) }), true)
	reg("st_containsproperly", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.ContainsProperly(b) }), true)
	reg("containsproperly", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.ContainsProperly(b) }), true)
	reg("st_within", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Within(b) }), true)
	reg("within", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Within(b) }), true)
	reg("st_intersects", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Intersects(b) }), true)
	reg("intersects", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Intersects(b) }), true)
	reg("st_touches", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Touches(b) }), true)
	reg("touches", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Touches(b) }), true)
	reg("st_crosses", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Crosses(b) }), true)
	reg("crosses", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Crosses(b) }), true)
	reg("st_disjoint", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Disjoint(b) }), true)
	reg("disjoint", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Disjoint(b) }), true)
	reg("st_overlaps", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Overlaps(b) }), true)
	reg("overlaps", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Overlaps(b) }), true)
	reg("st_covers", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Covers(b) }), true)
	reg("covers", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Covers(b) }), true)
	reg("st_coveredby", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.CoveredBy(b) }), true)
	reg("coveredby", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.CoveredBy(b) }), true)
	reg("st_equals", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Equals(b) }), true)
	reg("equals", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Equals(b) }), true)
	reg("st_exact", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Equals(b) }), true)
	reg("st_orderingequals", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.EqualsExact(b, 0) }), true)
	reg("st_equalsidentical", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.EqualsIdentical(b) }), true)

	// Relate
	reg("st_relate", sqlRelate, true)
	reg("relate", sqlRelate, true)

	// BBox predicates
	reg("mbrcontains", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.BBContains(b) }), true)
	reg("mbrwithin", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Contained(b) }), true)
	reg("mbroverlaps", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.BBOverlaps(b) }), true)
	reg("mbrequal", sqlGeomPred2(func(a, b *GEOSGeometry) bool {
		return a.Extent() == b.Extent()
	}), true)
	reg("mbrdisjoint", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return !a.BBOverlaps(b) }), true)
	reg("mbrtouches", sqlGeomPred2(func(a, b *GEOSGeometry) bool {
		ea, eb := a.Extent(), b.Extent()
		return a.BBOverlaps(b) && !(ea[2] > eb[0] && ea[0] < eb[2] && ea[3] > eb[1] && ea[1] < eb[3])
	}), true)
	reg("geo_bb_left", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[2] < b.Extent()[0] }), true)
	reg("geo_bb_right", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[0] > b.Extent()[2] }), true)
	reg("geo_bb_overlaps_left", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[2] <= b.Extent()[2] }), true)
	reg("geo_bb_overlaps_right", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[0] >= b.Extent()[0] }), true)
	reg("geo_bb_overlaps_below", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[3] <= b.Extent()[3] }), true)
	reg("geo_bb_overlaps_above", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[1] >= b.Extent()[1] }), true)
	reg("geo_bb_strictly_below", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[3] < b.Extent()[1] }), true)
	reg("geo_bb_strictly_above", sqlGeomPred2(func(a, b *GEOSGeometry) bool { return a.Extent()[1] > b.Extent()[3] }), true)

	// Unary properties
	reg("st_isempty", sqlGeomBool1(func(g *GEOSGeometry) bool { return g.Empty() }), true)
	reg("isempty", sqlGeomBool1(func(g *GEOSGeometry) bool { return g.Empty() }), true)
	reg("st_isvalid", sqlGeomBool1(func(g *GEOSGeometry) bool { return g.Valid() }), true)
	reg("isvalid", sqlGeomBool1(func(g *GEOSGeometry) bool { return g.Valid() }), true)
	reg("st_numgeometries", sqlGeomInt1(func(g *GEOSGeometry) int { return g.NumGeometries() }), true)
	reg("numgeometries", sqlGeomInt1(func(g *GEOSGeometry) int { return g.NumGeometries() }), true)
	reg("st_numpoints", sqlGeomInt1(func(g *GEOSGeometry) int { return g.NumCoords() }), true)
	reg("numpoints", sqlGeomInt1(func(g *GEOSGeometry) int { return g.NumCoords() }), true)
	reg("st_memsize", sqlGeomInt1(func(g *GEOSGeometry) int { return g.MemSize() }), true)
	reg("st_srid", sqlGeomInt1(func(g *GEOSGeometry) int { return g.SRID() }), true)
	reg("srid", sqlGeomInt1(func(g *GEOSGeometry) int { return g.SRID() }), true)
	reg("st_setsrid", sqlSetSRID, true)

	// Measurement functions
	reg("st_area", sqlArea, true)
	reg("area", sqlArea, true)
	reg("geo_area_geodetic", sqlAreaGeodetic, true)
	reg("st_length", sqlLength, true)
	reg("glength", sqlLength, true)
	reg("st_length3d", sqlLength3D, true)
	reg("st_3dlength", sqlLength3D, true)
	reg("st_perimeter", sqlPerimeter, true)
	reg("st_perimeter2d", sqlPerimeter, true)
	reg("st_distance", sqlDistance, true)
	reg("distance", sqlDistance, true)
	reg("st_distancesphere", sqlDistanceSphere, true)
	reg("st_distancespheroid", sqlDistanceSpheroid, true)
	reg("st_dwithin", sqlDWithin, true)
	reg("geo_dwithin", sqlDWithin, true)
	reg("geo_distance_geodetic", sqlDistanceGeodetic, true)
	reg("geo_dwithin_geodetic", sqlDWithinGeodetic, true)
	reg("st_azimuth", sqlAzimuth, true)
	reg("azimuth", sqlAzimuth, true)
	reg("st_linelocatepoint", sqlLineLocatePoint, true)
	reg("line_locate_point", sqlLineLocatePoint, true)

	// Constructive geometry functions
	reg("st_centroid", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.Centroid(), nil }), true)
	reg("centroid", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.Centroid(), nil }), true)
	reg("st_pointonsurface", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.PointOnSurface(), nil }), true)
	reg("pointonsurface", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.PointOnSurface(), nil }), true)
	reg("st_envelope", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.Envelope(), nil }), true)
	reg("envelope", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.Envelope(), nil }), true)
	reg("st_convexhull", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.ConvexHull(), nil }), true)
	reg("st_minimumboundingcircle", sqlBoundingCircle, true)
	reg("st_makevalid", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.MakeValid(), nil }), true)
	reg("makevalid", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.MakeValid(), nil }), true)
	reg("st_reverse", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.Reverse(true) }), true)
	reg("st_forcerhr", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.ForcePolygonCW(), nil }), true)
	reg("st_forcepolygoncw", sqlGeomTransform1(func(g *GEOSGeometry) (*GEOSGeometry, error) { return g.ForcePolygonCW(), nil }), true)
	reg("st_buffer", sqlBuffer, true)
	reg("st_intersection", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.Intersection(b), nil }), true)
	reg("intersection", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.Intersection(b), nil }), true)
	reg("st_difference", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.Difference(b), nil }), true)
	reg("difference", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.Difference(b), nil }), true)
	reg("st_symdifference", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.SymDifference(b), nil }), true)
	reg("symdifference", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.SymDifference(b), nil }), true)
	reg("st_union", sqlGeomBinary(func(a, b *GEOSGeometry) (*GEOSGeometry, error) { return a.Union(b), nil }), true)
	reg("st_scale", sqlScale, true)
	reg("scale", sqlScale, true)
	reg("st_translate", sqlTranslate, true)
	reg("translate", sqlTranslate, true)
	reg("st_snaptogrid", sqlSnapToGrid, true)
	reg("snaptogrid", sqlSnapToGrid, true)
	reg("st_transform", sqlTransform, true)
	reg("transform", sqlTransform, true)

	// Formatting / Constructors
	reg("st_astext", sqlAsText, true)
	reg("astext", sqlAsText, true)
	reg("st_asewkt", sqlAsEWKT, true)
	reg("st_asbinary", sqlAsBinary, true)
	reg("asbinary", sqlAsBinary, true)
	reg("st_asgeojson", sqlAsGeoJSON, true)
	reg("asgeojson", sqlAsGeoJSON, true)
	reg("st_asgml", sqlAsGML, true)
	reg("asgml", sqlAsGML, true)
	reg("st_askml", sqlAsKML, true)
	reg("askml", sqlAsKML, true)
	reg("st_assvg", sqlAsSVG, true)
	reg("assvg", sqlAsSVG, true)
	reg("st_geohash", sqlGeoHash, true)
	reg("geohash", sqlGeoHash, true)
	reg("st_geomfromtext", sqlGeomFromText, true)
	reg("geomfromtext", sqlGeomFromText, true)
	reg("st_geomfromwkb", sqlGeomFromWKB, true)
	reg("geomfromwkb", sqlGeomFromWKB, true)

	// Raster predicates
	reg("geo_raster_lookup", sqlRasterLookup, true)

	// Spatial aggregates
	regAgg("extent", newExtentAgg(false), true)
	regAgg("st_extent", newExtentAgg(false), true)
	regAgg("extent3d", newExtentAgg(true), true)
	regAgg("st_3dextent", newExtentAgg(true), true)
	regAgg("collect", newCollectAgg(), true)
	regAgg("st_collect", newCollectAgg(), true)
	regAgg("makeline", newMakeLineAgg(), true)
	regAgg("st_makeline", newMakeLineAgg(), true)
	regAgg("geo_unionagg", newUnionAgg(), true)
	regAgg("gunion", newUnionAgg(), true)
}

func sqlArgToGeom(v any) (*GEOSGeometry, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case *GEOSGeometry:
		return x, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		return NewGEOSGeometry(x)
	case []byte:
		if len(x) == 0 {
			return nil, nil
		}
		return NewGEOSGeometry(x)
	default:
		return NewGEOSGeometry(fmt.Sprintf("%v", v))
	}
}

func alignSRIDPair(a, b *GEOSGeometry) (*GEOSGeometry, *GEOSGeometry) {
	if a == nil || b == nil {
		return a, b
	}
	if a.HasSRID() && b.HasSRID() && a.SRID() != b.SRID() && a.SRID() > 0 && b.SRID() > 0 {
		if tb, err := b.Transform(a.SRID(), true); err == nil {
			return a, tb
		}
	}
	return a, b
}

func sqlGeomPred2(fn func(a, b *GEOSGeometry) bool) func(args ...any) (any, error) {
	return func(args ...any) (any, error) {
		if len(args) < 2 || args[0] == nil || args[1] == nil {
			return nil, nil
		}
		a, err := sqlArgToGeom(args[0])
		if err != nil || a == nil {
			return nil, err
		}
		b, err := sqlArgToGeom(args[1])
		if err != nil || b == nil {
			return nil, err
		}
		a, b = alignSRIDPair(a, b)
		if fn(a, b) {
			return int64(1), nil
		}
		return int64(0), nil
	}
}

func sqlRelate(args ...any) (any, error) {
	if len(args) < 2 || args[0] == nil || args[1] == nil {
		return nil, nil
	}
	a, err := sqlArgToGeom(args[0])
	if err != nil || a == nil {
		return nil, err
	}
	b, err := sqlArgToGeom(args[1])
	if err != nil || b == nil {
		return nil, err
	}
	a, b = alignSRIDPair(a, b)
	if len(args) >= 3 && args[2] != nil {
		pat := asStringVal(args[2])
		if a.RelatePattern(b, pat) {
			return int64(1), nil
		}
		return int64(0), nil
	}
	return a.Relate(b), nil
}

func sqlGeomBool1(fn func(g *GEOSGeometry) bool) func(a any) (any, error) {
	return func(a any) (any, error) {
		if a == nil {
			return nil, nil
		}
		g, err := sqlArgToGeom(a)
		if err != nil || g == nil {
			return nil, err
		}
		if fn(g) {
			return int64(1), nil
		}
		return int64(0), nil
	}
}

func sqlGeomInt1(fn func(g *GEOSGeometry) int) func(a any) (any, error) {
	return func(a any) (any, error) {
		if a == nil {
			return nil, nil
		}
		g, err := sqlArgToGeom(a)
		if err != nil || g == nil {
			return nil, err
		}
		return int64(fn(g)), nil
	}
}

func sqlSetSRID(a any, srid any) (any, error) {
	if a == nil || srid == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(a)
	if err != nil || g == nil {
		return nil, err
	}
	c := g.Clone()
	c.SetSRID(intFromAny(srid, 0))
	return c.EWKT(), nil
}

func sqlGeomTransform1(fn func(g *GEOSGeometry) (*GEOSGeometry, error)) func(a any) (any, error) {
	return func(a any) (any, error) {
		if a == nil {
			return nil, nil
		}
		g, err := sqlArgToGeom(a)
		if err != nil || g == nil {
			return nil, err
		}
		res, err := fn(g)
		if err != nil || res == nil {
			return nil, err
		}
		if !res.HasSRID() && g.HasSRID() {
			res.SetSRID(g.SRID())
		}
		return res.EWKT(), nil
	}
}

func sqlGeomBinary(fn func(a, b *GEOSGeometry) (*GEOSGeometry, error)) func(a, b any) (any, error) {
	return func(a, b any) (any, error) {
		if a == nil || b == nil {
			return nil, nil
		}
		ga, err := sqlArgToGeom(a)
		if err != nil || ga == nil {
			return nil, err
		}
		gb, err := sqlArgToGeom(b)
		if err != nil || gb == nil {
			return nil, err
		}
		ga, gb = alignSRIDPair(ga, gb)
		res, err := fn(ga, gb)
		if err != nil || res == nil {
			return nil, err
		}
		if !res.HasSRID() && ga.HasSRID() {
			res.SetSRID(ga.SRID())
		}
		return res.EWKT(), nil
	}
}

func sqlArea(a any) (any, error) {
	if a == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(a)
	if err != nil || g == nil {
		return nil, err
	}
	return g.Area(), nil
}

func sqlAreaGeodetic(a any) (any, error) {
	if a == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(a)
	if err != nil || g == nil {
		return nil, err
	}
	return geodeticArea(g), nil
}

func sqlLength(a any) (any, error) {
	if a == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(a)
	if err != nil || g == nil {
		return nil, err
	}
	if g.HasSRID() && isGeographicSRID(g.SRID()) {
		return geodeticLength(g), nil
	}
	return g.Length(), nil
}

func sqlLength3D(a any) (any, error) {
	if a == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(a)
	if err != nil || g == nil {
		return nil, err
	}
	return g.Length3D(), nil
}

func sqlPerimeter(a any) (any, error) {
	if a == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(a)
	if err != nil || g == nil {
		return nil, err
	}
	return g.Perimeter(), nil
}

func sqlDistance(args ...any) (any, error) {
	if len(args) < 2 || args[0] == nil || args[1] == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(args[0])
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(args[1])
	if err != nil || gb == nil {
		return nil, err
	}
	ga, gb = alignSRIDPair(ga, gb)
	useSpheroid := len(args) >= 3 && intFromAny(args[2], 0) != 0
	if ga.HasSRID() && isGeographicSRID(ga.SRID()) {
		return geodeticDistance(ga, gb, useSpheroid), nil
	}
	return ga.Distance(gb), nil
}

func sqlDistanceSphere(a, b any) (any, error) {
	if a == nil || b == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(a)
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(b)
	if err != nil || gb == nil {
		return nil, err
	}
	ga, gb = alignSRIDPair(ga, gb)
	return geodeticDistance(ga, gb, false), nil
}

func sqlDistanceSpheroid(a, b any, _ ...any) (any, error) {
	if a == nil || b == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(a)
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(b)
	if err != nil || gb == nil {
		return nil, err
	}
	ga, gb = alignSRIDPair(ga, gb)
	return geodeticDistance(ga, gb, true), nil
}

func sqlDistanceGeodetic(args ...any) (any, error) {
	if len(args) < 2 || args[0] == nil || args[1] == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(args[0])
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(args[1])
	if err != nil || gb == nil {
		return nil, err
	}
	ga, gb = alignSRIDPair(ga, gb)
	spheroid := true
	if len(args) >= 3 {
		spheroid = intFromAny(args[2], 1) != 0
	}
	return geodeticDistance(ga, gb, spheroid), nil
}

func sqlDWithin(args ...any) (any, error) {
	if len(args) < 3 || args[0] == nil || args[1] == nil || args[2] == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(args[0])
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(args[1])
	if err != nil || gb == nil {
		return nil, err
	}
	tol, ok := floatFromAny(args[2])
	if !ok {
		return nil, fmt.Errorf("invalid DWithin distance")
	}
	ga, gb = alignSRIDPair(ga, gb)
	var d float64
	if ga.HasSRID() && isGeographicSRID(ga.SRID()) {
		d = geodeticDistance(ga, gb, true)
	} else {
		d = ga.Distance(gb)
	}
	if d <= tol {
		return int64(1), nil
	}
	return int64(0), nil
}

func sqlDWithinGeodetic(args ...any) (any, error) {
	if len(args) < 3 || args[0] == nil || args[1] == nil || args[2] == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(args[0])
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(args[1])
	if err != nil || gb == nil {
		return nil, err
	}
	tol, ok := floatFromAny(args[2])
	if !ok {
		return nil, fmt.Errorf("invalid DWithin distance")
	}
	ga, gb = alignSRIDPair(ga, gb)
	if geodeticDistance(ga, gb, true) <= tol {
		return int64(1), nil
	}
	return int64(0), nil
}

func sqlAzimuth(a, b any) (any, error) {
	if a == nil || b == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(a)
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(b)
	if err != nil || gb == nil {
		return nil, err
	}
	ga, gb = alignSRIDPair(ga, gb)
	ca, cb := flatCoords(ga), flatCoords(gb)
	if len(ca) == 0 || len(cb) == 0 {
		return nil, nil
	}
	dx := cb[0].X - ca[0].X
	dy := cb[0].Y - ca[0].Y
	if dx == 0 && dy == 0 {
		return nil, nil
	}
	ang := math.Atan2(dx, dy)
	if ang < 0 {
		ang += 2 * math.Pi
	}
	return ang, nil
}

func sqlLineLocatePoint(a, b any) (any, error) {
	if a == nil || b == nil {
		return nil, nil
	}
	ga, err := sqlArgToGeom(a)
	if err != nil || ga == nil {
		return nil, err
	}
	gb, err := sqlArgToGeom(b)
	if err != nil || gb == nil {
		return nil, err
	}
	ga, gb = alignSRIDPair(ga, gb)
	return ga.ProjectNormalized(gb)
}

func sqlBoundingCircle(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	segs := 48
	if len(args) >= 2 && args[1] != nil {
		segs = intFromAny(args[1], 48) * 4
		if segs < 8 {
			segs = 8
		}
	}
	c, _, _ := g.BoundingCircle(segs)
	if c == nil {
		return nil, nil
	}
	if !c.HasSRID() && g.HasSRID() {
		c.SetSRID(g.SRID())
	}
	return c.EWKT(), nil
}

func sqlBuffer(args ...any) (any, error) {
	if len(args) < 2 || args[0] == nil || args[1] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	w, _ := floatFromAny(args[1])
	quad := 8
	if len(args) >= 3 && args[2] != nil {
		quad = intFromAny(args[2], 8)
	}
	res := g.Buffer(w, quad)
	if res == nil {
		return nil, nil
	}
	if !res.HasSRID() && g.HasSRID() {
		res.SetSRID(g.SRID())
	}
	return res.EWKT(), nil
}

func sqlScale(args ...any) (any, error) {
	if len(args) < 3 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	xf, _ := floatFromAny(args[1])
	yf, _ := floatFromAny(args[2])
	zf := 1.0
	if len(args) >= 4 && args[3] != nil {
		if zv, ok := floatFromAny(args[3]); ok {
			zf = zv
		}
	}
	res := g.Scale(xf, yf, zf)
	return res.EWKT(), nil
}

func sqlTranslate(args ...any) (any, error) {
	if len(args) < 3 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	xd, _ := floatFromAny(args[1])
	yd, _ := floatFromAny(args[2])
	zd := 0.0
	if len(args) >= 4 && args[3] != nil {
		zd, _ = floatFromAny(args[3])
	}
	res := g.Translate(xd, yd, zd)
	return res.EWKT(), nil
}

func sqlSnapToGrid(args ...any) (any, error) {
	if len(args) < 2 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	if len(args) == 2 {
		s, _ := floatFromAny(args[1])
		return g.SnapToGrid(s, s).EWKT(), nil
	}
	if len(args) >= 5 {
		ox, _ := floatFromAny(args[1])
		oy, _ := floatFromAny(args[2])
		sx, _ := floatFromAny(args[3])
		sy, _ := floatFromAny(args[4])
		return g.Translate(-ox, -oy, 0).SnapToGrid(sx, sy).Translate(ox, oy, 0).EWKT(), nil
	}
	sx, _ := floatFromAny(args[1])
	sy, _ := floatFromAny(args[2])
	return g.SnapToGrid(sx, sy).EWKT(), nil
}

func sqlTransform(args ...any) (any, error) {
	if len(args) < 2 || args[0] == nil || args[1] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	srid := intFromAny(args[1], 0)
	if srid <= 0 {
		return nil, fmt.Errorf("invalid SRID %v for Transform", args[1])
	}
	res, err := g.Transform(srid, true)
	if err != nil {
		return nil, err
	}
	return res.EWKT(), nil
}

func sqlAsText(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	return g.WKT(), nil
}

func sqlAsEWKT(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	return g.EWKT(), nil
}

func sqlAsBinary(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	return g.WKB(), nil
}

func sqlAsGeoJSON(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	precision := 8
	options := 0
	if len(args) >= 2 && args[1] != nil {
		precision = intFromAny(args[1], 8)
	}
	if len(args) >= 3 && args[2] != nil {
		options = intFromAny(args[2], 0)
	}
	bbox := (options & 1) != 0
	crs := (options&2) != 0 || (options&4) != 0
	return g.GeoJSONWithOptions(bbox, crs, precision), nil
}

func sqlAsGML(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	version := 2
	if len(args) >= 2 && args[1] != nil {
		version = intFromAny(args[1], 2)
	}
	return g.GML(version), nil
}

func sqlAsKML(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	return g.KML(), nil
}

func sqlAsSVG(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	rel := false
	precision := 8
	if len(args) >= 2 && args[1] != nil {
		rel = intFromAny(args[1], 0) != 0
	}
	if len(args) >= 3 && args[2] != nil {
		precision = intFromAny(args[2], 8)
	}
	return g.SVG(rel, precision), nil
}

func sqlGeoHash(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	g, err := sqlArgToGeom(args[0])
	if err != nil || g == nil {
		return nil, err
	}
	prec := 0
	if len(args) >= 2 && args[1] != nil {
		prec = intFromAny(args[1], 0)
	}
	if prec <= 0 {
		prec = 20
	}
	return g.GeoHash(prec), nil
}

func sqlGeomFromText(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	srid := 0
	if len(args) >= 2 && args[1] != nil {
		srid = intFromAny(args[1], 0)
	}
	g, err := NewGEOSGeometry(asStringVal(args[0]), WithGEOSSRID(srid))
	if err != nil {
		return nil, err
	}
	return g.EWKT(), nil
}

func sqlGeomFromWKB(args ...any) (any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, nil
	}
	srid := 0
	if len(args) >= 2 && args[1] != nil {
		srid = intFromAny(args[1], 0)
	}
	g, err := NewGEOSGeometry(args[0], WithGEOSSRID(srid))
	if err != nil {
		return nil, err
	}
	return g.EWKT(), nil
}

func sqlRasterLookup(args ...any) (any, error) {
	if len(args) < 4 || args[0] == nil || args[2] == nil {
		return nil, nil
	}
	if s, ok := args[0].(string); ok && strings.TrimSpace(s) == "" {
		return nil, nil
	}
	if b, ok := args[0].([]byte); ok && len(b) == 0 {
		return nil, nil
	}
	r, err := NewGDALRaster(args[0])
	if err != nil || r == nil {
		return nil, err
	}
	bandIdx := intFromAny(args[1], 0)
	lookupName := asStringVal(args[3])
	if bandIdx < 0 || bandIdx >= len(r.bands) {
		return int64(0), nil
	}
	// Construct raster footprint polygon
	ext := r.Extent()
	rPoly := PolygonFromBBox(ext[0], ext[1], ext[2], ext[3])
	if r.SRID() > 0 {
		rPoly.SetSRID(r.SRID())
	}

	// RHS can be a geometry or another raster
	var rhsGeom *GEOSGeometry
	if rhsR, err := NewGDALRaster(args[2]); err == nil && rhsR != nil {
		re := rhsR.Extent()
		rhsGeom = PolygonFromBBox(re[0], re[1], re[2], re[3])
		if rhsR.SRID() > 0 {
			rhsGeom.SetSRID(rhsR.SRID())
		}
	} else {
		rhsGeom, err = sqlArgToGeom(args[2])
		if err != nil || rhsGeom == nil {
			return int64(0), nil
		}
	}
	rPoly, rhsGeom = alignSRIDPair(rPoly, rhsGeom)

	// Check nodata-only overlap? Compute bbox intersection & verify at least one non-nodata pixel for intersects/contains/etc.
	var matched bool
	switch lookupName {
	case "contains":
		matched = rPoly.Contains(rhsGeom)
	case "contains_properly":
		matched = rPoly.ContainsProperly(rhsGeom)
	case "within":
		matched = rPoly.Within(rhsGeom)
	case "intersects", "bboverlaps":
		matched = rPoly.Intersects(rhsGeom)
	case "disjoint":
		matched = rPoly.Disjoint(rhsGeom)
	case "touches":
		matched = rPoly.Touches(rhsGeom)
	case "overlaps":
		matched = rPoly.Overlaps(rhsGeom)
	case "covers":
		matched = rPoly.Covers(rhsGeom)
	case "coveredby":
		matched = rPoly.CoveredBy(rhsGeom)
	case "equals", "exact", "same_as":
		matched = rPoly.Equals(rhsGeom)
	case "contained":
		matched = rPoly.Contained(rhsGeom)
	case "bbcontains":
		matched = rPoly.BBContains(rhsGeom)
	case "left":
		matched = rPoly.Extent()[2] < rhsGeom.Extent()[0]
	case "right":
		matched = rPoly.Extent()[0] > rhsGeom.Extent()[2]
	case "overlaps_left":
		matched = rPoly.Extent()[2] <= rhsGeom.Extent()[2]
	case "overlaps_right":
		matched = rPoly.Extent()[0] >= rhsGeom.Extent()[0]
	case "overlaps_below":
		matched = rPoly.Extent()[3] <= rhsGeom.Extent()[3]
	case "overlaps_above":
		matched = rPoly.Extent()[1] >= rhsGeom.Extent()[1]
	case "strictly_below":
		matched = rPoly.Extent()[3] < rhsGeom.Extent()[1]
	case "strictly_above":
		matched = rPoly.Extent()[1] > rhsGeom.Extent()[3]
	}
	if matched {
		return int64(1), nil
	}
	return int64(0), nil
}

// --- SQLite Spatial Aggregators ---

type extentAgg struct {
	is3D   bool
	hasAny bool
	xmin, ymin, zmin float64
	xmax, ymax, zmax float64
}

func newExtentAgg(is3D bool) func() *extentAgg {
	return func() *extentAgg {
		return &extentAgg{
			is3D: is3D,
			xmin: math.Inf(1), ymin: math.Inf(1), zmin: math.Inf(1),
			xmax: math.Inf(-1), ymax: math.Inf(-1), zmax: math.Inf(-1),
		}
	}
}

func (a *extentAgg) Step(v any) error {
	g, err := sqlArgToGeom(v)
	if err != nil || g == nil || g.Empty() {
		return err
	}
	if a.is3D {
		ex := g.Extent3D()
		a.hasAny = true
		if ex[0] < a.xmin {
			a.xmin = ex[0]
		}
		if ex[1] < a.ymin {
			a.ymin = ex[1]
		}
		if ex[2] < a.zmin {
			a.zmin = ex[2]
		}
		if ex[3] > a.xmax {
			a.xmax = ex[3]
		}
		if ex[4] > a.ymax {
			a.ymax = ex[4]
		}
		if ex[5] > a.zmax {
			a.zmax = ex[5]
		}
		return nil
	}
	ex := g.Extent()
	a.hasAny = true
	if ex[0] < a.xmin {
		a.xmin = ex[0]
	}
	if ex[1] < a.ymin {
		a.ymin = ex[1]
	}
	if ex[2] > a.xmax {
		a.xmax = ex[2]
	}
	if ex[3] > a.ymax {
		a.ymax = ex[3]
	}
	return nil
}

func (a *extentAgg) Done() (any, error) {
	if !a.hasAny {
		return nil, nil
	}
	if a.is3D && !math.IsInf(a.zmin, 1) {
		return fmt.Sprintf("BOX3D(%.15g %.15g %.15g,%.15g %.15g %.15g)", a.xmin, a.ymin, a.zmin, a.xmax, a.ymax, a.zmax), nil
	}
	return fmt.Sprintf("BOX(%.15g %.15g,%.15g %.15g)", a.xmin, a.ymin, a.xmax, a.ymax), nil
}

type collectAgg struct {
	geoms []*GEOSGeometry
}

func newCollectAgg() func() *collectAgg { return func() *collectAgg { return &collectAgg{} } }
func (a *collectAgg) Step(v any) error {
	g, err := sqlArgToGeom(v)
	if err != nil || g == nil {
		return err
	}
	a.geoms = append(a.geoms, g)
	return nil
}
func (a *collectAgg) Done() (any, error) {
	if len(a.geoms) == 0 {
		return nil, nil
	}
	allType := a.geoms[0].typeID
	sameType := true
	for _, g := range a.geoms[1:] {
		if g.typeID != allType {
			sameType = false
			break
		}
	}
	var res *GEOSGeometry
	var err error
	if sameType {
		switch allType {
		case GeomTypePoint:
			res, err = NewMultiPoint(a.geoms...)
		case GeomTypeLineString:
			res, err = NewMultiLineString(a.geoms...)
		case GeomTypePolygon:
			res, err = NewMultiPolygon(a.geoms...)
		}
	}
	if res == nil || err != nil {
		res, err = NewGeometryCollection(a.geoms...)
		if err != nil {
			return nil, err
		}
	}
	if a.geoms[0].HasSRID() {
		res.SetSRID(a.geoms[0].SRID())
	}
	return res.EWKT(), nil
}

type makeLineAgg struct {
	coords []Coord
	srid   int
}

func newMakeLineAgg() func() *makeLineAgg { return func() *makeLineAgg { return &makeLineAgg{} } }
func (a *makeLineAgg) Step(v any) error {
	g, err := sqlArgToGeom(v)
	if err != nil || g == nil {
		return err
	}
	if a.srid == 0 && g.HasSRID() {
		a.srid = g.SRID()
	}
	a.coords = append(a.coords, flatCoords(g)...)
	return nil
}
func (a *makeLineAgg) Done() (any, error) {
	if len(a.coords) < 2 {
		return nil, nil
	}
	ls, err := NewLineString(a.coords)
	if err != nil {
		return nil, err
	}
	if a.srid > 0 {
		ls.SetSRID(a.srid)
	}
	return ls.EWKT(), nil
}

type unionAgg struct {
	geoms []*GEOSGeometry
}

func newUnionAgg() func() *unionAgg { return func() *unionAgg { return &unionAgg{} } }
func (a *unionAgg) Step(v any) error {
	g, err := sqlArgToGeom(v)
	if err != nil || g == nil {
		return err
	}
	a.geoms = append(a.geoms, g)
	return nil
}
func (a *unionAgg) Done() (any, error) {
	if len(a.geoms) == 0 {
		return nil, nil
	}
	cur := a.geoms[0]
	for i := 1; i < len(a.geoms); i++ {
		cur = cur.Union(a.geoms[i])
	}
	if a.geoms[0].HasSRID() && !cur.HasSRID() {
		cur.SetSRID(a.geoms[0].SRID())
	}
	return cur.EWKT(), nil
}

// --- Geodesic calculations for WGS84 / geographic SRIDs ---

func isGeographicSRID(srid int) bool {
	if srid == 4326 || srid == 4269 || srid == 4267 || srid == 4322 {
		return true
	}
	if s, err := NewSpatialReference(srid); err == nil {
		return s.Geographic()
	}
	return false
}

func geodeticDistance(a, b *GEOSGeometry, spheroid bool) float64 {
	// For polygons/linestrings vs points, check containment/intersection first (0 distance if intersecting)
	if a.Intersects(b) {
		return 0
	}
	// Sample points/segments to find closest pair between boundaries/vertices
	ptsA := extractSampleCoords(a)
	ptsB := extractSampleCoords(b)
	minDist := math.Inf(1)
	for _, pa := range ptsA {
		for _, pb := range ptsB {
			d := pointGeodesicDistance(pa.X, pa.Y, pb.X, pb.Y, spheroid)
			if d < minDist {
				minDist = d
			}
		}
	}
	// Check point-to-edge minimum distances
	edgesA := extractEdges(a)
	edgesB := extractEdges(b)
	for _, p := range ptsA {
		for _, seg := range edgesB {
			cx, cy := closestPointOnSegment(p.X, p.Y, seg[0].X, seg[0].Y, seg[1].X, seg[1].Y)
			d := pointGeodesicDistance(p.X, p.Y, cx, cy, spheroid)
			if d < minDist {
				minDist = d
			}
		}
	}
	for _, p := range ptsB {
		for _, seg := range edgesA {
			cx, cy := closestPointOnSegment(p.X, p.Y, seg[0].X, seg[0].Y, seg[1].X, seg[1].Y)
			d := pointGeodesicDistance(p.X, p.Y, cx, cy, spheroid)
			if d < minDist {
				minDist = d
			}
		}
	}
	if math.IsInf(minDist, 1) {
		return 0
	}
	return minDist
}

func flatCoords(g *GEOSGeometry) []Coord {
	if g == nil {
		return nil
	}
	var out []Coord
	if g.coords != nil {
		out = append(out, g.coords.Coords()...)
	}
	for _, r := range g.rings {
		out = append(out, flatCoords(r)...)
	}
	for _, sub := range g.geoms {
		out = append(out, flatCoords(sub)...)
	}
	return out
}

func extractSampleCoords(g *GEOSGeometry) []Coord {
	return flatCoords(g)
}

func extractEdges(g *GEOSGeometry) [][2]Coord {
	var out [][2]Coord
	switch g.GeomType() {
	case "LineString", "LinearRing":
		cs := g.coords.Coords()
		for i := 0; i+1 < len(cs); i++ {
			out = append(out, [2]Coord{cs[i], cs[i+1]})
		}
	case "Polygon":
		for _, r := range g.rings {
			cs := r.coords.Coords()
			for i := 0; i+1 < len(cs); i++ {
				out = append(out, [2]Coord{cs[i], cs[i+1]})
			}
		}
	default:
		for _, sub := range g.Geoms() {
			out = append(out, extractEdges(sub)...)
		}
	}
	return out
}

func closestPointOnSegment(px, py, ax, ay, bx, by float64) (float64, float64) {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return ax, ay
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return ax + t*dx, ay + t*dy
}

func pointGeodesicDistance(lon1, lat1, lon2, lat2 float64, spheroid bool) float64 {
	if math.Abs(lon1-lon2) < 1e-12 && math.Abs(lat1-lat2) < 1e-12 {
		return 0
	}
	phi1 := lat1 * math.Pi / 180.0
	phi2 := lat2 * math.Pi / 180.0
	lam1 := lon1 * math.Pi / 180.0
	lam2 := lon2 * math.Pi / 180.0

	if !spheroid {
		// Haversine on WGS84 mean auth radius 6370986.0 / 6371009.0 (PostGIS ST_DistanceSphere = 6370986.0 or 6371008.7714)
		const R = 6370986.0
		dphi := phi2 - phi1
		dlam := lam2 - lam1
		h := math.Sin(dphi/2)*math.Sin(dphi/2) + math.Cos(phi1)*math.Cos(phi2)*math.Sin(dlam/2)*math.Sin(dlam/2)
		if h > 1 {
			h = 1
		}
		return 2 * R * math.Asin(math.Sqrt(h))
	}

	// Vincenty inverse on WGS84 ellipsoid
	const (
		a = 6378137.0
		f = 1.0 / 298.257223563
		b = a * (1.0 - f)
	)
	L := lam2 - lam1
	U1 := math.Atan((1 - f) * math.Tan(phi1))
	U2 := math.Atan((1 - f) * math.Tan(phi2))
	sinU1, cosU1 := math.Sin(U1), math.Cos(U1)
	sinU2, cosU2 := math.Sin(U2), math.Cos(U2)

	lambda := L
	var sinSigma, cosSigma, sigma, sinAlpha, cosSqAlpha, cos2SigmaM float64
	for iter := 0; iter < 100; iter++ {
		sinLam, cosLam := math.Sin(lambda), math.Cos(lambda)
		t1 := cosU2 * sinLam
		t2 := cosU1*sinU2 - sinU1*cosU2*cosLam
		sinSigma = math.Sqrt(t1*t1 + t2*t2)
		if sinSigma == 0 {
			return 0
		}
		cosSigma = sinU1*sinU2 + cosU1*cosU2*cosLam
		sigma = math.Atan2(sinSigma, cosSigma)
		sinAlpha = cosU1 * cosU2 * sinLam / sinSigma
		cosSqAlpha = 1 - sinAlpha*sinAlpha
		if cosSqAlpha == 0 {
			cos2SigmaM = 0
		} else {
			cos2SigmaM = cosSigma - 2*sinU1*sinU2/cosSqAlpha
		}
		C := f / 16.0 * cosSqAlpha * (4 + f*(4-3*cosSqAlpha))
		lamPrev := lambda
		lambda = L + (1-C)*f*sinAlpha*(sigma+C*sinSigma*(cos2SigmaM+C*cosSigma*(-1+2*cos2SigmaM*cos2SigmaM)))
		if math.Abs(lambda-lamPrev) < 1e-12 {
			break
		}
	}
	uSq := cosSqAlpha * (a*a - b*b) / (b * b)
	A := 1 + uSq/16384.0*(4096+uSq*(-768+uSq*(320-175*uSq)))
	B := uSq / 1024.0 * (256 + uSq*(-128+uSq*(74-47*uSq)))
	dSigma := B * sinSigma * (cos2SigmaM + B/4.0*(cosSigma*(-1+2*cos2SigmaM*cos2SigmaM)-B/6.0*cos2SigmaM*(-3+4*sinSigma*sinSigma)*(-3+4*cos2SigmaM*cos2SigmaM)))
	return b * A * (sigma - dSigma)
}

func geodeticLength(g *GEOSGeometry) float64 {
	var total float64
	for _, seg := range extractEdges(g) {
		total += pointGeodesicDistance(seg[0].X, seg[0].Y, seg[1].X, seg[1].Y, true)
	}
	return total
}

func geodeticArea(g *GEOSGeometry) float64 {
	switch g.GeomType() {
	case "Polygon":
		if len(g.rings) == 0 {
			return 0
		}
		area := ringGeodesicArea(g.rings[0].coords.Coords())
		for i := 1; i < len(g.rings); i++ {
			area -= ringGeodesicArea(g.rings[i].coords.Coords())
		}
		if area < 0 {
			return -area
		}
		return area
	case "MultiPolygon", "GeometryCollection":
		var sum float64
		for _, sub := range g.Geoms() {
			sum += geodeticArea(sub)
		}
		return sum
	default:
		return 0
	}
}

func ringGeodesicArea(cs []Coord) float64 {
	if len(cs) < 3 {
		return 0
	}
	// Spherical excess / WGS84 authalic radius 6371007.180918475
	const R = 6371007.180918475
	var sum float64
	n := len(cs)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		lon1 := cs[i].X * math.Pi / 180.0
		lat1 := cs[i].Y * math.Pi / 180.0
		lon2 := cs[j].X * math.Pi / 180.0
		lat2 := cs[j].Y * math.Pi / 180.0
		sum += (lon2 - lon1) * (2 + math.Sin(lat1) + math.Sin(lat2))
	}
	return math.Abs(sum * R * R / 2.0)
}

// avoid unused json import error if needed
var _ = json.Marshal
