package gis

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// CoordTransform performs coordinate transformations between two SpatialReferences,
// mirroring django.contrib.gis.gdal.CoordTransform.
type CoordTransform struct {
	Source *SpatialReference
	Target *SpatialReference
}

// NewCoordTransform creates a CoordTransform from source to target SRS.
func NewCoordTransform(source, target *SpatialReference) (*CoordTransform, error) {
	if source == nil || target == nil {
		return nil, newSRSException("CoordTransform requires non-nil source and target SpatialReference")
	}
	if err := source.Validate(); err != nil {
		return nil, err
	}
	if err := target.Validate(); err != nil {
		return nil, err
	}
	return &CoordTransform{
		Source: source,
		Target: target,
	}, nil
}

type projSpec struct {
	proj        string
	a           float64
	b           float64
	f           float64
	e           float64
	e2          float64
	lat0        float64 // radians
	lon0        float64 // radians (relative to Greenwich)
	lat1        float64 // radians
	lat2        float64 // radians
	k0          float64
	x0          float64 // meters
	y0          float64 // meters
	toMeter     float64
	pmDeg       float64 // prime meridian offset in degrees
	towgs84     [7]float64
	hasTowgs84  bool
	isWebMerc   bool
	utmZone     int
	utmSouth    bool
	axisOrder   AxisOrder
	isGeo       bool
}

func parseProjParams(proj4 string) map[string]string {
	out := make(map[string]string)
	for _, tok := range strings.Fields(proj4) {
		tok = strings.TrimPrefix(tok, "+")
		if idx := strings.IndexByte(tok, '='); idx >= 0 {
			out[tok[:idx]] = tok[idx+1:]
		} else if tok != "" {
			out[tok] = "true"
		}
	}
	return out
}

func extractProjSpec(s *SpatialReference) projSpec {
	spec := projSpec{
		a:         6378137.0,
		f:         1.0 / 298.257223563,
		k0:        1.0,
		toMeter:   1.0,
		axisOrder: s.AxisOrder(),
		isGeo:     s.Geographic(),
	}
	a, rf := s.EllipsoidParams()
	if a > 0 {
		spec.a = a
		if rf == 0 {
			spec.f = 0
		} else {
			spec.f = 1.0 / rf
		}
	}

	// Check prime meridian from WKT
	if pm := s.root.findChild("PRIMEM"); pm != nil && len(pm.Values) >= 2 {
		if pmVal, err := strconv.ParseFloat(pm.Values[1], 64); err == nil {
			spec.pmDeg = pmVal
		}
	}
	// Check TOWGS84 from WKT
	if tw := s.root.findChild("TOWGS84"); tw != nil && len(tw.Values) >= 3 {
		spec.hasTowgs84 = true
		for i := 0; i < len(tw.Values) && i < 7; i++ {
			spec.towgs84[i], _ = strconv.ParseFloat(tw.Values[i], 64)
		}
	}

	p4 := s.PROJ()
	params := parseProjParams(p4)
	if v, ok := params["proj"]; ok {
		spec.proj = v
	}
	if spec.proj == "" {
		if spec.isGeo {
			spec.proj = "longlat"
		} else {
			spec.proj = "tmerc"
		}
	}
	if params["nadgrids"] == "@null" || (spec.proj == "merc" && params["a"] == "6378137" && params["b"] == "6378137") {
		spec.isWebMerc = true
		spec.a = 6378137.0
		spec.f = 0
	}
	if ellps, ok := params["ellps"]; ok && a <= 0 {
		switch strings.ToLower(ellps) {
		case "wgs84":
			spec.a, spec.f = 6378137.0, 1.0/298.257223563
		case "grs80":
			spec.a, spec.f = 6378137.0, 1.0/298.257222101
		case "intl":
			spec.a, spec.f = 6378388.0, 1.0/297.0
		case "bessel":
			spec.a, spec.f = 6377397.155, 1.0/299.1528128
		case "airy":
			spec.a, spec.f = 6377563.396, 1.0/299.3249646
		}
	}
	if datum, ok := params["datum"]; ok {
		switch strings.ToUpper(datum) {
		case "NAD27":
			if !spec.hasTowgs84 {
				spec.hasTowgs84 = true
				spec.towgs84 = [7]float64{-8, 160, 176, 0, 0, 0, 0}
			}
		case "WGS84", "NAD83":
			// GRS80 and WGS84 are sub-millimeter identical for GIS purposes
		}
	}
	if twStr, ok := params["towgs84"]; ok {
		parts := strings.Split(twStr, ",")
		if len(parts) >= 3 {
			spec.hasTowgs84 = true
			for i := 0; i < len(parts) && i < 7; i++ {
				spec.towgs84[i], _ = strconv.ParseFloat(parts[i], 64)
			}
		}
	}

	deg2rad := math.Pi / 180.0
	wktParams := s.wktParameters()
	if v, ok := wktParams["latitude_of_origin"]; ok {
		spec.lat0 = v * deg2rad
	} else if v, ok := wktParams["latitude_of_center"]; ok {
		spec.lat0 = v * deg2rad
	} else if v, ok := parseFloatParam(params, "lat_0"); ok {
		spec.lat0 = v * deg2rad
	}
	if v, ok := wktParams["central_meridian"]; ok {
		spec.lon0 = (v + spec.pmDeg) * deg2rad
	} else if v, ok := wktParams["longitude_of_center"]; ok {
		spec.lon0 = (v + spec.pmDeg) * deg2rad
	} else if v, ok := parseFloatParam(params, "lon_0"); ok {
		spec.lon0 = (v + spec.pmDeg) * deg2rad
	}
	if v, ok := wktParams["standard_parallel_1"]; ok {
		spec.lat1 = v * deg2rad
	} else if v, ok := parseFloatParam(params, "lat_1"); ok {
		spec.lat1 = v * deg2rad
	}
	if v, ok := wktParams["standard_parallel_2"]; ok {
		spec.lat2 = v * deg2rad
	} else if v, ok := parseFloatParam(params, "lat_2"); ok {
		spec.lat2 = v * deg2rad
	}
	if v, ok := wktParams["scale_factor"]; ok {
		spec.k0 = v
	} else if v, ok := parseFloatParam(params, "k"); ok {
		spec.k0 = v
	} else if v, ok := parseFloatParam(params, "k_0"); ok {
		spec.k0 = v
	}

	lu := s.LinearUnits()
	if lu > 0 {
		spec.toMeter = lu
	}
	if v, ok := parseFloatParam(params, "to_meter"); ok && v > 0 {
		spec.toMeter = v
	} else if u, ok := params["units"]; ok {
		switch u {
		case "us-ft":
			spec.toMeter = 0.3048006096012192
		case "ft":
			spec.toMeter = 0.3048
		case "m":
			spec.toMeter = 1.0
		}
	}

	if v, ok := wktParams["false_easting"]; ok {
		spec.x0 = v * spec.toMeter
	} else if v, ok := parseFloatParam(params, "x_0"); ok {
		spec.x0 = v
	}
	if v, ok := wktParams["false_northing"]; ok {
		spec.y0 = v * spec.toMeter
	} else if v, ok := parseFloatParam(params, "y_0"); ok {
		spec.y0 = v
	}

	if spec.proj == "utm" {
		if z, ok := parseFloatParam(params, "zone"); ok {
			spec.utmZone = int(z)
			spec.lon0 = float64((spec.utmZone-1)*6-180+3) * deg2rad
			spec.k0 = 0.9996
			spec.x0 = 500000.0
			if params["south"] == "true" {
				spec.utmSouth = true
				spec.y0 = 10000000.0
			} else {
				spec.y0 = 0.0
			}
		}
	}

	spec.b = spec.a * (1.0 - spec.f)
	if spec.f == 0 {
		spec.e2 = 0
		spec.e = 0
	} else {
		spec.e2 = 2*spec.f - spec.f*spec.f
		spec.e = math.Sqrt(spec.e2)
	}
	return spec
}

func parseFloatParam(m map[string]string, k string) (float64, bool) {
	v, ok := m[k]
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// TransformPoint transforms (x, y, z) from Source SRS to Target SRS.
func (ct *CoordTransform) TransformPoint(x, y, z float64) (float64, float64, float64, error) {
	if ct == nil || ct.Source == nil || ct.Target == nil {
		return 0, 0, 0, newSRSException("invalid CoordTransform")
	}
	src := extractProjSpec(ct.Source)
	dst := extractProjSpec(ct.Target)

	// Fast-path identical SRS with same axis order
	sID, sOK := ct.Source.SRID()
	tID, tOK := ct.Target.SRID()
	if sOK && tOK && sID == tID && src.axisOrder == dst.axisOrder {
		return x, y, z, nil
	}

	// AxisOrderAuthority swaps lat/lon on geographic SRS (e.g. EPSG:4326)
	if src.isGeo && src.axisOrder == AxisOrderAuthority {
		x, y = y, x
	}

	// Step 1: Inverse project from source CRS to geographic (lon, lat in radians)
	lon, lat, err := src.inverse(x, y)
	if err != nil {
		return 0, 0, 0, err
	}

	// Step 2: Apply datum shift if towgs84 differs (and neither is WebMercator)
	if !src.isWebMerc && !dst.isWebMerc && (src.hasTowgs84 || dst.hasTowgs84 || math.Abs(src.a-dst.a) > 1.0 || math.Abs(src.f-dst.f) > 1e-7) {
		lon, lat, z = datumTransform(lon, lat, z, src, dst)
	}

	// Step 3: Forward project from geographic (lon, lat in radians) to target CRS
	ox, oy, err := dst.forward(lon, lat)
	if err != nil {
		return 0, 0, 0, err
	}

	if dst.isGeo && dst.axisOrder == AxisOrderAuthority {
		ox, oy = oy, ox
	}
	return ox, oy, z, nil
}

func (p projSpec) inverse(x, y float64) (lon, lat float64, err error) {
	deg2rad := math.Pi / 180.0
	if p.isGeo || p.proj == "longlat" || p.proj == "latlong" {
		return (x + p.pmDeg) * deg2rad, y * deg2rad, nil
	}
	xm := x*p.toMeter - p.x0
	ym := y*p.toMeter - p.y0

	switch p.proj {
	case "merc":
		if p.isWebMerc {
			lon = xm/p.a + p.lon0
			lat = math.Atan(math.Sinh(ym / p.a))
			return lon, lat, nil
		}
		// Ellipsoidal Mercator inverse
		t := math.Exp(-ym / (p.a * p.k0))
		lat = math.Pi/2 - 2*math.Atan(t)
		for i := 0; i < 10; i++ {
			es := p.e * math.Sin(lat)
			next := math.Pi/2 - 2*math.Atan(t*math.Pow((1-es)/(1+es), p.e/2))
			if math.Abs(next-lat) < 1e-13 {
				lat = next
				break
			}
			lat = next
		}
		lon = xm/(p.a*p.k0) + p.lon0
		return lon, lat, nil

	case "lcc":
		lon, lat = p.lccInverse(xm, ym)
		return lon, lat, nil

	case "tmerc", "utm":
		lon, lat = p.tmercInverse(xm, ym)
		return lon, lat, nil

	case "aea":
		lon, lat = p.aeaInverse(xm, ym)
		return lon, lat, nil

	case "laea":
		lon, lat = p.laeaInverse(xm, ym)
		return lon, lat, nil

	default:
		return 0, 0, newSRSException(fmt.Sprintf("unsupported source projection %q", p.proj))
	}
}

func (p projSpec) forward(lon, lat float64) (x, y float64, err error) {
	rad2deg := 180.0 / math.Pi
	if p.isGeo || p.proj == "longlat" || p.proj == "latlong" {
		return lon*rad2deg - p.pmDeg, lat * rad2deg, nil
	}
	var xm, ym float64
	switch p.proj {
	case "merc":
		if p.isWebMerc {
			// Clamp lat to avoid +/-Inf
			const maxLat = 85.05112877980659 * math.Pi / 180.0
			if lat > maxLat {
				lat = maxLat
			} else if lat < -maxLat {
				lat = -maxLat
			}
			xm = p.a * (lon - p.lon0)
			ym = p.a * math.Log(math.Tan(math.Pi/4+lat/2))
		} else {
			es := p.e * math.Sin(lat)
			xm = p.a * p.k0 * (lon - p.lon0)
			ym = p.a * p.k0 * math.Log(math.Tan(math.Pi/4+lat/2)*math.Pow((1-es)/(1+es), p.e/2))
		}
	case "lcc":
		xm, ym = p.lccForward(lon, lat)
	case "tmerc", "utm":
		xm, ym = p.tmercForward(lon, lat)
	case "aea":
		xm, ym = p.aeaForward(lon, lat)
	case "laea":
		xm, ym = p.laeaForward(lon, lat)
	default:
		return 0, 0, newSRSException(fmt.Sprintf("unsupported target projection %q", p.proj))
	}
	x = (xm + p.x0) / p.toMeter
	y = (ym + p.y0) / p.toMeter
	return x, y, nil
}

// --- Datum / Geocentric 7-parameter Helmert transform ---

func datumTransform(lon, lat, h float64, src, dst projSpec) (float64, float64, float64) {
	// Convert geodetic -> ECEF on src ellipsoid
	sinLat, cosLat := math.Sin(lat), math.Cos(lat)
	sinLon, cosLon := math.Sin(lon), math.Cos(lon)
	v := src.a / math.Sqrt(1.0-src.e2*sinLat*sinLat)
	x := (v + h) * cosLat * cosLon
	y := (v + h) * cosLat * sinLon
	z := (v*(1.0-src.e2) + h) * sinLat

	// Apply src -> WGS84 Helmert if present
	if src.hasTowgs84 {
		x, y, z = helmertForward(x, y, z, src.towgs84)
	}
	// Apply inverse dst -> WGS84 Helmert if present
	if dst.hasTowgs84 {
		x, y, z = helmertInverse(x, y, z, dst.towgs84)
	}

	// Convert ECEF -> geodetic on dst ellipsoid (Bowring / iterative)
	p := math.Hypot(x, y)
	outLon := math.Atan2(y, x)
	if p < 1e-12 {
		outLat := math.Pi / 2
		if z < 0 {
			outLat = -math.Pi / 2
		}
		return outLon, outLat, z
	}
	outLat := math.Atan2(z, p*(1.0-dst.e2))
	for i := 0; i < 10; i++ {
		s := math.Sin(outLat)
		nu := dst.a / math.Sqrt(1.0-dst.e2*s*s)
		next := math.Atan2(z+dst.e2*nu*s, p)
		if math.Abs(next-outLat) < 1e-13 {
			outLat = next
			break
		}
		outLat = next
	}
	s := math.Sin(outLat)
	nu := dst.a / math.Sqrt(1.0-dst.e2*s*s)
	outH := p/math.Cos(outLat) - nu
	return outLon, outLat, outH
}

func helmertForward(x, y, z float64, p [7]float64) (float64, float64, float64) {
	sec2rad := math.Pi / (180.0 * 3600.0)
	dx, dy, dz := p[0], p[1], p[2]
	rx, ry, rz := p[3]*sec2rad, p[4]*sec2rad, p[5]*sec2rad
	scale := 1.0 + p[6]*1e-6
	return dx + scale*(x-rz*y+ry*z),
		dy + scale*(rz*x+y-rx*z),
		dz + scale*(-ry*x+rx*y+z)
}

func helmertInverse(x, y, z float64, p [7]float64) (float64, float64, float64) {
	sec2rad := math.Pi / (180.0 * 3600.0)
	dx, dy, dz := p[0], p[1], p[2]
	rx, ry, rz := p[3]*sec2rad, p[4]*sec2rad, p[5]*sec2rad
	scale := 1.0 + p[6]*1e-6
	x1 := (x - dx) / scale
	y1 := (y - dy) / scale
	z1 := (z - dz) / scale
	return x1 + rz*y1 - ry*z1,
		-rz*x1 + y1 + rx*z1,
		ry*x1 - rx*y1 + z1
}

// --- Lambert Conformal Conic (2SP / 1SP) ---

func (p projSpec) lccConstants() (n, F, rho0 float64) {
	mFn := func(phi float64) float64 {
		s := math.Sin(phi)
		return math.Cos(phi) / math.Sqrt(1.0-p.e2*s*s)
	}
	tFn := func(phi float64) float64 {
		es := p.e * math.Sin(phi)
		return math.Tan(math.Pi/4-phi/2) / math.Pow((1-es)/(1+es), p.e/2)
	}
	m1 := mFn(p.lat1)
	m2 := mFn(p.lat2)
	t0 := tFn(p.lat0)
	t1 := tFn(p.lat1)
	t2 := tFn(p.lat2)
	if math.Abs(p.lat1-p.lat2) < 1e-10 {
		n = math.Sin(p.lat1)
	} else {
		n = (math.Log(m1) - math.Log(m2)) / (math.Log(t1) - math.Log(t2))
	}
	F = m1 / (n * math.Pow(t1, n))
	rho0 = p.a * F * math.Pow(t0, n)
	return n, F, rho0
}

func (p projSpec) lccForward(lon, lat float64) (float64, float64) {
	n, F, rho0 := p.lccConstants()
	es := p.e * math.Sin(lat)
	t := math.Tan(math.Pi/4-lat/2) / math.Pow((1-es)/(1+es), p.e/2)
	rho := p.a * F * math.Pow(t, n)
	theta := n * (lon - p.lon0)
	return rho * math.Sin(theta), rho0 - rho*math.Cos(theta)
}

func (p projSpec) lccInverse(x, y float64) (float64, float64) {
	n, F, rho0 := p.lccConstants()
	dy := rho0 - y
	rho := math.Hypot(x, dy)
	if n < 0 {
		rho = -rho
		x = -x
		dy = -dy
	}
	theta := math.Atan2(x, dy)
	lon := p.lon0 + theta/n
	t := math.Pow(rho/(p.a*F), 1.0/n)
	lat := math.Pi/2 - 2*math.Atan(t)
	for i := 0; i < 12; i++ {
		es := p.e * math.Sin(lat)
		next := math.Pi/2 - 2*math.Atan(t*math.Pow((1-es)/(1+es), p.e/2))
		if math.Abs(next-lat) < 1e-13 {
			lat = next
			break
		}
		lat = next
	}
	return lon, lat
}

// --- Transverse Mercator (Snyder ellipsoidal) ---

func (p projSpec) meridionalArc(phi float64) float64 {
	e2 := p.e2
	e4 := e2 * e2
	e6 := e4 * e2
	return p.a * ((1 - e2/4 - 3*e4/64 - 5*e6/256)*phi -
		(3*e2/8+3*e4/32+45*e6/1024)*math.Sin(2*phi) +
		(15*e4/256+45*e6/1024)*math.Sin(4*phi) -
		(35*e6/3072)*math.Sin(6*phi))
}

func (p projSpec) tmercForward(lon, lat float64) (float64, float64) {
	M0 := p.meridionalArc(p.lat0)
	M := p.meridionalArc(lat)
	ep2 := p.e2 / (1.0 - p.e2)
	sinPhi, cosPhi, tanPhi := math.Sin(lat), math.Cos(lat), math.Tan(lat)
	N := p.a / math.Sqrt(1.0-p.e2*sinPhi*sinPhi)
	T := tanPhi * tanPhi
	C := ep2 * cosPhi * cosPhi
	A := (lon - p.lon0) * cosPhi
	A2 := A * A
	A3 := A2 * A
	A4 := A3 * A
	A5 := A4 * A
	A6 := A5 * A

	x := p.k0 * N * (A + (1-T+C)*A3/6 + (5-18*T+T*T+72*C-58*ep2)*A5/120)
	y := p.k0 * (M - M0 + N*tanPhi*(A2/2+(5-T+9*C+4*C*C)*A4/24+(61-58*T+T*T+600*C-330*ep2)*A6/720))
	return x, y
}

func (p projSpec) tmercInverse(x, y float64) (float64, float64) {
	M0 := p.meridionalArc(p.lat0)
	M := M0 + y/p.k0
	e2 := p.e2
	e1 := (1 - math.Sqrt(1-e2)) / (1 + math.Sqrt(1-e2))
	mu := M / (p.a * (1 - e2/4 - 3*e2*e2/64 - 5*e2*e2*e2/256))
	phi1 := mu + (3*e1/2-27*math.Pow(e1, 3)/32)*math.Sin(2*mu) +
		(21*e1*e1/16-55*math.Pow(e1, 4)/32)*math.Sin(4*mu) +
		(151*math.Pow(e1, 3)/96)*math.Sin(6*mu) +
		(1097*math.Pow(e1, 4)/512)*math.Sin(8*mu)

	ep2 := e2 / (1.0 - e2)
	sin1, cos1, tan1 := math.Sin(phi1), math.Cos(phi1), math.Tan(phi1)
	C1 := ep2 * cos1 * cos1
	T1 := tan1 * tan1
	N1 := p.a / math.Sqrt(1.0-e2*sin1*sin1)
	R1 := p.a * (1.0 - e2) / math.Pow(1.0-e2*sin1*sin1, 1.5)
	D := x / (N1 * p.k0)
	D2 := D * D
	D3 := D2 * D
	D4 := D3 * D
	D5 := D4 * D
	D6 := D5 * D

	lat := phi1 - (N1*tan1/R1)*(D2/2-(5+3*T1+10*C1-4*C1*C1-9*ep2)*D4/24+(61+90*T1+298*C1+45*T1*T1-252*ep2-3*C1*C1)*D6/720)
	lon := p.lon0 + (D-(1+2*T1+C1)*D3/6+(5-2*C1+28*T1-3*C1*C1+8*ep2+24*T1*T1)*D5/120)/cos1
	return lon, lat
}

// --- Albers Equal Area Conic ---

func (p projSpec) aeaQ(phi float64) float64 {
	if p.e == 0 {
		return 2 * math.Sin(phi)
	}
	s := math.Sin(phi)
	es := p.e * s
	return (1 - p.e2) * (s/(1-es*es) - (1/(2*p.e))*math.Log((1-es)/(1+es)))
}

func (p projSpec) aeaConstants() (n, C, rho0 float64) {
	mFn := func(phi float64) float64 {
		s := math.Sin(phi)
		return math.Cos(phi) / math.Sqrt(1.0-p.e2*s*s)
	}
	m1 := mFn(p.lat1)
	m2 := mFn(p.lat2)
	q0 := p.aeaQ(p.lat0)
	q1 := p.aeaQ(p.lat1)
	q2 := p.aeaQ(p.lat2)
	if math.Abs(q1-q2) < 1e-12 {
		n = math.Sin(p.lat1)
	} else {
		n = (m1*m1 - m2*m2) / (q2 - q1)
	}
	C = m1*m1 + n*q1
	rho0 = p.a * math.Sqrt(math.Max(0, C-n*q0)) / n
	return n, C, rho0
}

func (p projSpec) aeaForward(lon, lat float64) (float64, float64) {
	n, C, rho0 := p.aeaConstants()
	q := p.aeaQ(lat)
	rho := p.a * math.Sqrt(math.Max(0, C-n*q)) / n
	theta := n * (lon - p.lon0)
	return rho * math.Sin(theta), rho0 - rho*math.Cos(theta)
}

func (p projSpec) aeaInverse(x, y float64) (float64, float64) {
	n, C, rho0 := p.aeaConstants()
	dy := rho0 - y
	rho := math.Hypot(x, dy)
	if n < 0 {
		rho = -rho
		x = -x
		dy = -dy
	}
	theta := math.Atan2(x, dy)
	lon := p.lon0 + theta/n
	q := (C - (rho*n/p.a)*(rho*n/p.a)) / n
	if p.e == 0 {
		return lon, math.Asin(math.Max(-1, math.Min(1, q/2)))
	}
	lat := math.Asin(math.Max(-1, math.Min(1, q/2)))
	for i := 0; i < 12; i++ {
		s := math.Sin(lat)
		es := p.e * s
		d := (1 - es*es) * (1 - es*es) / (2 * math.Cos(lat)) * (q/(1-p.e2) - s/(1-es*es) + math.Log((1-es)/(1+es))/(2*p.e))
		lat += d
		if math.Abs(d) < 1e-13 {
			break
		}
	}
	return lon, lat
}

// --- Lambert Azimuthal Equal Area (spherical / authalic) ---

func (p projSpec) laeaForward(lon, lat float64) (float64, float64) {
	dlon := lon - p.lon0
	sinLat, cosLat := math.Sin(lat), math.Cos(lat)
	sin0, cos0 := math.Sin(p.lat0), math.Cos(p.lat0)
	denom := 1 + sin0*sinLat + cos0*cosLat*math.Cos(dlon)
	if denom <= 1e-12 {
		return 0, 0
	}
	k := math.Sqrt(2.0 / denom)
	x := p.a * k * cosLat * math.Sin(dlon)
	y := p.a * k * (cos0*sinLat - sin0*cosLat*math.Cos(dlon))
	return x, y
}

func (p projSpec) laeaInverse(x, y float64) (float64, float64) {
	rho := math.Hypot(x, y)
	if rho < 1e-12 {
		return p.lon0, p.lat0
	}
	c := 2.0 * math.Asin(math.Min(1.0, rho/(2.0*p.a)))
	sinC, cosC := math.Sin(c), math.Cos(c)
	sin0, cos0 := math.Sin(p.lat0), math.Cos(p.lat0)
	lat := math.Asin(cosC*sin0 + y*sinC*cos0/rho)
	lon := p.lon0 + math.Atan2(x*sinC, rho*cos0*cosC-y*sin0*sinC)
	return lon, lat
}
