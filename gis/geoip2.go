package gis

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// GeoIP2 cache mode constants matching Django's GeoIP2.
const (
	GeoIP2ModeAuto    = 0
	GeoIP2ModeMmapExt = 1
	GeoIP2ModeMmap    = 2
	GeoIP2ModeFile    = 4
	GeoIP2ModeMemory  = 8
)

var supportedGeoIP2DatabaseTypes = map[string]bool{
	"DBIP-City-Lite":    true,
	"DBIP-Country-Lite": true,
	"GeoIP2-City":       true,
	"GeoIP2-Country":    true,
	"GeoLite2-City":     true,
	"GeoLite2-Country":  true,
}

var mmdbMetadataMarker = []byte("\xab\xcd\xefMaxMind.com")

// GeoIP2Options configures NewGeoIP2.
type GeoIP2Options struct {
	Cache   int
	Country string
	City    string
}

// GeoIP2 provides pure-Go MaxMind DB (.mmdb) lookups matching django.contrib.gis.geoip2.GeoIP2.
type GeoIP2 struct {
	path     string
	raw      []byte
	meta     mmdbMetadata
	dataBase int
	nodeSize int
}

type mmdbMetadata struct {
	NodeCount              uint64
	RecordSize             uint64
	IPVersion              uint64
	DatabaseType           string
	BinaryFormatMajor      uint64
	BinaryFormatMinor      uint64
	BuildEpoch             uint64
	Languages              []string
}

// GeoIP2Open is the deprecated GeoIP2.open helper matching Django.
func GeoIP2Open(fullPath string, cache int) (*GeoIP2, error) {
	return NewGeoIP2(fullPath, GeoIP2Options{Cache: cache})
}

// NewGeoIP2 opens a MaxMind GeoLite2/GeoIP2/DBIP .mmdb database file or directory.
func NewGeoIP2(path string, opts ...GeoIP2Options) (*GeoIP2, error) {
	var o GeoIP2Options
	if len(opts) > 0 {
		o = opts[0]
	}
	switch o.Cache {
	case GeoIP2ModeAuto, GeoIP2ModeMmapExt, GeoIP2ModeMmap, GeoIP2ModeFile, GeoIP2ModeMemory:
	default:
		return nil, fmt.Errorf("%w: Invalid GeoIP caching option: %d", ErrGeoIP2, o.Cache)
	}
	if path == "" {
		return nil, fmt.Errorf("%w: GeoIP path must be provided via parameter or the GEOIP_PATH setting", ErrGeoIP2)
	}
	cityFile := o.City
	if cityFile == "" {
		cityFile = "GeoLite2-City.mmdb"
	}
	countryFile := o.Country
	if countryFile == "" {
		countryFile = "GeoLite2-Country.mmdb"
	}

	candidates := []string{
		path,
		filepath.Join(path, cityFile),
		filepath.Join(path, countryFile),
	}
	var resolved string
	for _, cand := range candidates {
		info, err := os.Stat(cand)
		if err == nil && !info.IsDir() {
			resolved = cand
			break
		}
	}
	if resolved == "" {
		return nil, fmt.Errorf("%w: Path must be a valid database or directory containing databases", ErrGeoIP2)
	}

	raw, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGeoIP2, err)
	}

	g := &GeoIP2{
		path: resolved,
		raw:  raw,
	}
	if err := g.parseMetadata(); err != nil {
		return nil, err
	}
	if !supportedGeoIP2DatabaseTypes[g.meta.DatabaseType] {
		return nil, fmt.Errorf("%w: Unable to handle database edition: %s", ErrGeoIP2, g.meta.DatabaseType)
	}
	return g, nil
}

func (g *GeoIP2) Path() string   { return g.path }
func (g *GeoIP2) Close() error   { return nil }
func (g *GeoIP2) IsCity() bool   { return strings.Contains(g.meta.DatabaseType, "City") }
func (g *GeoIP2) IsCountry() bool { return strings.Contains(g.meta.DatabaseType, "Country") }
func (g *GeoIP2) String() string {
	return fmt.Sprintf("<GeoIP2 [v%d.%d] _path='%s'>", g.meta.BinaryFormatMajor, g.meta.BinaryFormatMinor, g.path)
}

func (g *GeoIP2) parseMetadata() error {
	idx := bytes.LastIndex(g.raw, mmdbMetadataMarker)
	if idx < 0 {
		return fmt.Errorf("%w: invalid MaxMind DB metadata marker", ErrGeoIP2)
	}
	metaStart := idx + len(mmdbMetadataMarker)
	val, _, err := decodeMMDBValue(g.raw, metaStart, metaStart)
	if err != nil {
		return fmt.Errorf("%w: failed to decode metadata: %v", ErrGeoIP2, err)
	}
	m, ok := val.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: MMDB metadata is not a map", ErrGeoIP2)
	}
	g.meta.NodeCount = uint64FromMMDB(m["node_count"])
	g.meta.RecordSize = uint64FromMMDB(m["record_size"])
	g.meta.IPVersion = uint64FromMMDB(m["ip_version"])
	g.meta.DatabaseType, _ = m["database_type"].(string)
	g.meta.BinaryFormatMajor = uint64FromMMDB(m["binary_format_major_version"])
	g.meta.BinaryFormatMinor = uint64FromMMDB(m["binary_format_minor_version"])
	g.meta.BuildEpoch = uint64FromMMDB(m["build_epoch"])

	g.nodeSize = int((g.meta.RecordSize * 2) / 8)
	// Data section starts after search tree + 16-byte separator
	g.dataBase = int(g.meta.NodeCount)*g.nodeSize + 16
	return nil
}

// LookupCity returns a dictionary of city attributes matching GeoIP2.city().
func (g *GeoIP2) City(query any) (map[string]any, error) {
	rec, err := g.queryRecord(query, true)
	if err != nil {
		return nil, err
	}
	continent := mmdbMap(rec["continent"])
	country := mmdbMap(rec["country"])
	city := mmdbMap(rec["city"])
	location := mmdbMap(rec["location"])
	postal := mmdbMap(rec["postal"])

	var firstSub map[string]any
	if subs, ok := rec["subdivisions"].([]any); ok && len(subs) > 0 {
		firstSub = mmdbMap(subs[0])
	}

	var metroCode any
	if v, ok := location["metro_code"]; ok {
		metroCode = intFromMMDB(v)
	}
	var accRadius any
	if v, ok := location["accuracy_radius"]; ok {
		accRadius = intFromMMDB(v)
	}
	var lat, lon any
	if v, ok := location["latitude"]; ok {
		lat = v
	}
	if v, ok := location["longitude"]; ok {
		lon = v
	}
	inEU := false
	if v, ok := country["is_in_european_union"].(bool); ok {
		inEU = v
	}

	return map[string]any{
		"accuracy_radius":     accRadius,
		"city":                mmdbName(city["names"]),
		"continent_code":      mmdbStr(continent["code"]),
		"continent_name":      mmdbName(continent["names"]),
		"country_code":        mmdbStr(country["iso_code"]),
		"country_name":        mmdbName(country["names"]),
		"is_in_european_union": inEU,
		"latitude":            lat,
		"longitude":           lon,
		"metro_code":          metroCode,
		"postal_code":         mmdbStr(postal["code"]),
		"region_code":         mmdbStr(firstSub["iso_code"]),
		"region_name":         mmdbName(firstSub["names"]),
		"time_zone":           mmdbStr(location["time_zone"]),
		"dma_code":            metroCode,
		"region":              mmdbStr(firstSub["iso_code"]),
	}, nil
}

// Country returns country attributes matching GeoIP2.country().
func (g *GeoIP2) Country(query any) (map[string]any, error) {
	rec, err := g.queryRecord(query, false)
	if err != nil {
		return nil, err
	}
	continent := mmdbMap(rec["continent"])
	country := mmdbMap(rec["country"])
	inEU := false
	if v, ok := country["is_in_european_union"].(bool); ok {
		inEU = v
	}
	return map[string]any{
		"continent_code":      mmdbStr(continent["code"]),
		"continent_name":      mmdbName(continent["names"]),
		"country_code":        mmdbStr(country["iso_code"]),
		"country_name":        mmdbName(country["names"]),
		"is_in_european_union": inEU,
	}, nil
}

func (g *GeoIP2) CountryCode(query any) (any, error) {
	c, err := g.Country(query)
	if err != nil {
		return nil, err
	}
	return c["country_code"], nil
}

func (g *GeoIP2) CountryName(query any) (any, error) {
	c, err := g.Country(query)
	if err != nil {
		return nil, err
	}
	return c["country_name"], nil
}

func (g *GeoIP2) LonLat(query any) ([2]float64, error) {
	c, err := g.City(query)
	if err != nil {
		return [2]float64{}, err
	}
	lon, _ := floatFromAny(c["longitude"])
	lat, _ := floatFromAny(c["latitude"])
	return [2]float64{lon, lat}, nil
}

func (g *GeoIP2) LatLon(query any) ([2]float64, error) {
	c, err := g.City(query)
	if err != nil {
		return [2]float64{}, err
	}
	lon, _ := floatFromAny(c["longitude"])
	lat, _ := floatFromAny(c["latitude"])
	return [2]float64{lat, lon}, nil
}

func (g *GeoIP2) Coords(query any, ordering ...[2]string) ([2]float64, error) {
	ord := [2]string{"longitude", "latitude"}
	if len(ordering) > 0 {
		ord = ordering[0]
	}
	c, err := g.City(query)
	if err != nil {
		return [2]float64{}, err
	}
	v0, _ := floatFromAny(c[ord[0]])
	v1, _ := floatFromAny(c[ord[1]])
	return [2]float64{v0, v1}, nil
}

func (g *GeoIP2) GEOS(query any) (*GEOSGeometry, error) {
	ll, err := g.LonLat(query)
	if err != nil {
		return nil, err
	}
	return NewPointWithSRID(ll[0], ll[1], 4326), nil
}

func (g *GeoIP2) queryRecord(query any, requireCity bool) (map[string]any, error) {
	var ip net.IP
	switch q := query.(type) {
	case net.IP:
		ip = q
	case string:
		ip = net.ParseIP(q)
		if ip == nil {
			addrs, err := net.LookupIP(q)
			if err != nil || len(addrs) == 0 {
				return nil, fmt.Errorf("%w: could not resolve %q: %v", ErrGeoIP2, q, err)
			}
			ip = addrs[0]
		}
	default:
		return nil, fmt.Errorf("GeoIP query must be a string or IP address, not type %T", query)
	}
	if requireCity && !g.IsCity() {
		return nil, fmt.Errorf("%w: Invalid GeoIP city data file: %s", ErrGeoIP2, g.path)
	}

	var addrBytes []byte
	if g.meta.IPVersion == 4 {
		v4 := ip.To4()
		if v4 == nil {
			return nil, fmt.Errorf("%w: IPv6 address not supported by IPv4 database", ErrAddressNotFound)
		}
		addrBytes = v4
	} else {
		v16 := ip.To16()
		if v16 == nil {
			return nil, fmt.Errorf("%w: invalid IP address", ErrGeoIP2)
		}
		if ip.To4() != nil {
			// MaxMind stores IPv4 addresses at ::/96 (96 zero bits followed by 32 IPv4 bits)
			addrBytes = make([]byte, 16)
			copy(addrBytes[12:], ip.To4())
		} else {
			addrBytes = v16
		}
	}

	node := uint64(0)
	bitCount := len(addrBytes) * 8
	for i := 0; i < bitCount && node < g.meta.NodeCount; i++ {
		bit := (addrBytes[i/8] >> uint(7-(i%8))) & 1
		node = g.readNodeRecord(node, int(bit))
	}
	if node == g.meta.NodeCount {
		return nil, fmt.Errorf("%w: The address %s is not in the database", ErrAddressNotFound, ip.String())
	}
	if node < g.meta.NodeCount {
		return nil, fmt.Errorf("%w: corrupt search tree", ErrGeoIP2)
	}
	resolved := int(node) - int(g.meta.NodeCount) + int(g.meta.NodeCount)*g.nodeSize
	val, _, err := decodeMMDBValue(g.raw, g.dataBase, resolved)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGeoIP2, err)
	}
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: unexpected MMDB record type %T", ErrGeoIP2, val)
	}
	return m, nil
}

func (g *GeoIP2) readNodeRecord(node uint64, idx int) uint64 {
	off := int(node) * g.nodeSize
	switch g.meta.RecordSize {
	case 24:
		pos := off + idx*3
		return uint64(g.raw[pos])<<16 | uint64(g.raw[pos+1])<<8 | uint64(g.raw[pos+2])
	case 28:
		mid := g.raw[off+3]
		if idx == 0 {
			return uint64(mid>>4)<<24 | uint64(g.raw[off])<<16 | uint64(g.raw[off+1])<<8 | uint64(g.raw[off+2])
		}
		return uint64(mid&0x0F)<<24 | uint64(g.raw[off+4])<<16 | uint64(g.raw[off+5])<<8 | uint64(g.raw[off+6])
	case 32:
		pos := off + idx*4
		return uint64(binary.BigEndian.Uint32(g.raw[pos : pos+4]))
	}
	return 0
}

// --- MMDB Data Section Decoder ---

func decodeMMDBValue(raw []byte, dataBase int, offset int) (any, int, error) {
	if offset >= len(raw) {
		return nil, offset, fmt.Errorf("unexpected EOF at %d", offset)
	}
	ctrl := raw[offset]
	offset++
	typ := int((ctrl & 0xE0) >> 5)
	if typ == 0 {
		if offset >= len(raw) {
			return nil, offset, fmt.Errorf("unexpected EOF for extended type")
		}
		typ = int(raw[offset]) + 7
		offset++
	}
	if typ == 1 {
		// Pointer
		ptrSize := int((ctrl>>3)&0x03) + 1
		v := uint64(0)
		baseVal := uint64(0)
		if ptrSize < 4 {
			baseVal = uint64(ctrl & 0x07)
		}
		for i := 0; i < ptrSize; i++ {
			v = (v << 8) | uint64(raw[offset])
			offset++
		}
		ptrOff := 0
		switch ptrSize {
		case 1:
			ptrOff = int((baseVal << 8) | v)
		case 2:
			ptrOff = int(((baseVal << 16) | v) + 2048)
		case 3:
			ptrOff = int(((baseVal << 24) | v) + 526336)
		case 4:
			ptrOff = int(v)
		}
		val, _, err := decodeMMDBValue(raw, dataBase, dataBase+ptrOff)
		return val, offset, err
	}

	size := int(ctrl & 0x1F)
	switch size {
	case 29:
		size = 29 + int(raw[offset])
		offset++
	case 30:
		size = 285 + int(binary.BigEndian.Uint16(raw[offset:offset+2]))
		offset += 2
	case 31:
		size = 65821 + (int(raw[offset])<<16 | int(raw[offset+1])<<8 | int(raw[offset+2]))
		offset += 3
	}

	switch typ {
	case 2: // utf8_string
		s := string(raw[offset : offset+size])
		return s, offset + size, nil
	case 3: // double
		v := math.Float64frombits(binary.BigEndian.Uint64(raw[offset : offset+8]))
		return v, offset + size, nil
	case 4: // bytes
		b := make([]byte, size)
		copy(b, raw[offset:offset+size])
		return b, offset + size, nil
	case 5, 6, 9, 10: // uint16, uint32, uint64, uint128
		var v uint64
		for i := 0; i < size; i++ {
			v = (v << 8) | uint64(raw[offset+i])
		}
		return v, offset + size, nil
	case 8: // int32
		var v int32
		for i := 0; i < size; i++ {
			v = (v << 8) | int32(raw[offset+i])
		}
		return v, offset + size, nil
	case 7: // map
		m := make(map[string]any, size)
		cur := offset
		for i := 0; i < size; i++ {
			k, next, err := decodeMMDBValue(raw, dataBase, cur)
			if err != nil {
				return nil, next, err
			}
			v, next2, err := decodeMMDBValue(raw, dataBase, next)
			if err != nil {
				return nil, next2, err
			}
			ks, _ := k.(string)
			m[ks] = v
			cur = next2
		}
		return m, cur, nil
	case 11: // array
		arr := make([]any, size)
		cur := offset
		for i := 0; i < size; i++ {
			v, next, err := decodeMMDBValue(raw, dataBase, cur)
			if err != nil {
				return nil, next, err
			}
			arr[i] = v
			cur = next
		}
		return arr, cur, nil
	case 14: // boolean
		return size != 0, offset, nil
	case 15: // float
		v := math.Float32frombits(binary.BigEndian.Uint32(raw[offset : offset+4]))
		return float64(v), offset + size, nil
	default:
		return nil, offset + size, nil
	}
}

func uint64FromMMDB(v any) uint64 {
	if u, ok := v.(uint64); ok {
		return u
	}
	return 0
}

func intFromMMDB(v any) int {
	switch x := v.(type) {
	case uint64:
		return int(x)
	case int32:
		return int(x)
	case int:
		return x
	}
	return 0
}

func mmdbMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func mmdbStr(v any) any {
	if s, ok := v.(string); ok {
		return s
	}
	return nil
}

func mmdbName(v any) any {
	m := mmdbMap(v)
	if m == nil {
		return nil
	}
	if en, ok := m["en"].(string); ok {
		return en
	}
	return nil
}
