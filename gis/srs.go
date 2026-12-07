package gis

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// AxisOrder controls coordinate axis ordering in SpatialReference and CoordTransform.
type AxisOrder int

const (
	AxisOrderTraditional AxisOrder = iota
	AxisOrderAuthority
)

// wktNode represents a parsed node in OGC WKT1 (e.g. PROJCS["name", ...]).
type wktNode struct {
	Tag      string
	Name     string
	Children []*wktNode
	Values   []string
	// ordered holds children/values in original order for faithful WKT reconstruction
	Items []wktItem
}

type wktItem struct {
	IsNode bool
	Node   *wktNode
	Val    string
	Quoted bool
}

func parseWKT1(input string) (*wktNode, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return nil, newSRSException("empty WKT string")
	}
	pos := 0
	n, err := parseWKT1Node(s, &pos)
	if err != nil {
		return nil, err
	}
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r') {
		pos++
	}
	if pos != len(s) {
		return nil, newSRSException(fmt.Sprintf("unexpected trailing WKT characters at %d", pos))
	}
	switch strings.ToUpper(n.Tag) {
	case "GEOGCS", "PROJCS", "LOCAL_CS", "GEOCCS", "VERT_CS", "COMPD_CS", "FITTED_CS":
		if len(n.Items) == 0 && len(n.Children) == 0 {
			return nil, newSRSException(fmt.Sprintf("empty WKT node %q", n.Tag))
		}
		return n, nil
	default:
		return nil, newSRSException(fmt.Sprintf("invalid WKT root tag %q", n.Tag))
	}
}

func parseWKT1Node(s string, pos *int) (*wktNode, error) {
	skipWS(s, pos)
	start := *pos
	for *pos < len(s) && s[*pos] != '[' && s[*pos] != ',' && s[*pos] != ']' {
		*pos++
	}
	tag := strings.TrimSpace(s[start:*pos])
	if tag == "" || *pos >= len(s) || s[*pos] != '[' {
		return nil, newSRSException(fmt.Sprintf("expected '[' after tag %q", tag))
	}
	*pos++ // consume '['
	node := &wktNode{Tag: tag}
	first := true
	for {
		skipWS(s, pos)
		if *pos >= len(s) {
			return nil, newSRSException("unterminated WKT '['")
		}
		if s[*pos] == ']' {
			*pos++
			break
		}
		if s[*pos] == '"' {
			val, err := parseWKTQuoted(s, pos)
			if err != nil {
				return nil, err
			}
			if first {
				node.Name = val
			}
			node.Values = append(node.Values, val)
			node.Items = append(node.Items, wktItem{Val: val, Quoted: true})
		} else {
			// Peek ahead to see if this is a sub-node (has '[') or plain scalar value.
			p := *pos
			isSub := false
			for p < len(s) && s[p] != ',' && s[p] != ']' && s[p] != '"' {
				if s[p] == '[' {
					isSub = true
					break
				}
				p++
			}
			if isSub {
				child, err := parseWKT1Node(s, pos)
				if err != nil {
					return nil, err
				}
				node.Children = append(node.Children, child)
				node.Items = append(node.Items, wktItem{IsNode: true, Node: child})
			} else {
				vStart := *pos
				for *pos < len(s) && s[*pos] != ',' && s[*pos] != ']' {
					*pos++
				}
				val := strings.TrimSpace(s[vStart:*pos])
				if val == "" {
					return nil, newSRSException("empty WKT value")
				}
				if first {
					node.Name = val
				}
				node.Values = append(node.Values, val)
				node.Items = append(node.Items, wktItem{Val: val, Quoted: false})
			}
		}
		first = false
		skipWS(s, pos)
		if *pos < len(s) && s[*pos] == ',' {
			*pos++
			continue
		}
		if *pos < len(s) && s[*pos] == ']' {
			*pos++
			break
		}
		return nil, newSRSException(fmt.Sprintf("unexpected WKT token at %d", *pos))
	}
	return node, nil
}

func parseWKTQuoted(s string, pos *int) (string, error) {
	*pos++ // consume opening '"'
	var b strings.Builder
	for *pos < len(s) {
		ch := s[*pos]
		*pos++
		if ch == '"' {
			if *pos < len(s) && s[*pos] == '"' {
				b.WriteByte('"')
				*pos++
				continue
			}
			return b.String(), nil
		}
		b.WriteByte(ch)
	}
	return "", newSRSException("unterminated WKT string literal")
}

func skipWS(s string, pos *int) {
	for *pos < len(s) && (s[*pos] == ' ' || s[*pos] == '\t' || s[*pos] == '\n' || s[*pos] == '\r') {
		*pos++
	}
}

func (n *wktNode) format(pretty bool, indent int) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(n.Tag)
	b.WriteByte('[')
	for i, it := range n.Items {
		if i > 0 {
			b.WriteByte(',')
			if pretty {
				b.WriteByte('\n')
				b.WriteString(strings.Repeat("    ", indent+1))
			}
		}
		if it.IsNode {
			b.WriteString(it.Node.format(pretty, indent+1))
		} else if it.Quoted {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(it.Val, `"`, `""`))
			b.WriteByte('"')
		} else {
			b.WriteString(it.Val)
		}
	}
	b.WriteByte(']')
	return b.String()
}

func (n *wktNode) clone() *wktNode {
	if n == nil {
		return nil
	}
	cp := &wktNode{
		Tag:    n.Tag,
		Name:   n.Name,
		Values: append([]string(nil), n.Values...),
	}
	for _, it := range n.Items {
		if it.IsNode {
			c := it.Node.clone()
			cp.Children = append(cp.Children, c)
			cp.Items = append(cp.Items, wktItem{IsNode: true, Node: c})
		} else {
			cp.Items = append(cp.Items, it)
		}
	}
	return cp
}

func (n *wktNode) findChild(tag string) *wktNode {
	if n == nil {
		return nil
	}
	upper := strings.ToUpper(tag)
	if strings.ToUpper(n.Tag) == upper {
		return n
	}
	for _, ch := range n.Children {
		if res := ch.findChild(upper); res != nil {
			return res
		}
	}
	return nil
}

func (n *wktNode) directChild(tag string) *wktNode {
	if n == nil {
		return nil
	}
	upper := strings.ToUpper(tag)
	for _, ch := range n.Children {
		if strings.ToUpper(ch.Tag) == upper {
			return ch
		}
	}
	return nil
}

func (n *wktNode) directChildren(tag string) []*wktNode {
	if n == nil {
		return nil
	}
	upper := strings.ToUpper(tag)
	var out []*wktNode
	for _, ch := range n.Children {
		if strings.ToUpper(ch.Tag) == upper {
			out = append(out, ch)
		}
	}
	return out
}

// SpatialReference represents an OGR Spatial Reference System (SRS).
type SpatialReference struct {
	root      *wktNode
	rawWKT    string
	proj4     string
	srid      int
	hasSRID   bool
	axisOrder AxisOrder
}

type epsgDef struct {
	srid  int
	name  string
	wkt   string
	proj4 string
}

var epsgRegistry = map[int]epsgDef{}
var wellKnownSRS = map[string]int{
	"WGS84":  4326,
	"WGS 84": 4326,
	"WGS72":  4322,
	"WGS 72": 4322,
	"NAD27":  4267,
	"NAD83":  4269,
}

func init() {
	defs := []epsgDef{
		{
			srid:  4326,
			name:  "WGS 84",
			wkt:   `GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563,AUTHORITY["EPSG","7030"]],TOWGS84[0,0,0,0,0,0,0],AUTHORITY["EPSG","6326"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AXIS["Latitude",NORTH],AXIS["Longitude",EAST],AUTHORITY["EPSG","4326"]]`,
			proj4: "+proj=longlat +datum=WGS84 +no_defs",
		},
		{
			srid:  4322,
			name:  "WGS 72",
			wkt:   `GEOGCS["WGS 72",DATUM["WGS_1972",SPHEROID["WGS 72",6378135,298.26,AUTHORITY["EPSG","7043"]],AUTHORITY["EPSG","6322"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.01745329251994328,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4322"]]`,
			proj4: "+proj=longlat +ellps=WGS72 +no_defs",
		},
		{
			srid:  4267,
			name:  "NAD27",
			wkt:   `GEOGCS["NAD27",DATUM["North_American_Datum_1927",SPHEROID["Clarke 1866",6378206.4,294.9786982138982,AUTHORITY["EPSG","7008"]],AUTHORITY["EPSG","6267"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.01745329251994328,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4267"]]`,
			proj4: "+proj=longlat +datum=NAD27 +no_defs",
		},
		{
			srid:  4269,
			name:  "NAD83",
			wkt:   `GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.01745329251994328,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]]`,
			proj4: "+proj=longlat +datum=NAD83 +no_defs",
		},
		{
			srid:  3857,
			name:  "WGS 84 / Pseudo-Mercator",
			wkt:   `PROJCS["WGS 84 / Pseudo-Mercator",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563,AUTHORITY["EPSG","7030"]],AUTHORITY["EPSG","6326"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4326"]],PROJECTION["Mercator_1SP"],PARAMETER["central_meridian",0],PARAMETER["scale_factor",1],PARAMETER["false_easting",0],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],EXTENSION["PROJ4","+proj=merc +a=6378137 +b=6378137 +lat_ts=0 +lon_0=0 +x_0=0 +y_0=0 +k=1 +units=m +nadgrids=@null +wktext +no_defs"],AUTHORITY["EPSG","3857"]]`,
			proj4: "+proj=merc +a=6378137 +b=6378137 +lat_ts=0 +lon_0=0 +x_0=0 +y_0=0 +k=1 +units=m +nadgrids=@null +wktext +no_defs",
		},
		{
			srid:  900913,
			name:  "Google Maps Global Mercator",
			wkt:   `PROJCS["Google Maps Global Mercator",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563,AUTHORITY["EPSG","7030"]],AUTHORITY["EPSG","6326"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4326"]],PROJECTION["Mercator_1SP"],PARAMETER["central_meridian",0],PARAMETER["scale_factor",1],PARAMETER["false_easting",0],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","900913"]]`,
			proj4: "+proj=merc +a=6378137 +b=6378137 +lat_ts=0 +lon_0=0 +x_0=0 +y_0=0 +k=1 +units=m +nadgrids=@null +wktext +no_defs",
		},
		{
			srid:  32140,
			name:  "NAD83 / Texas South Central",
			wkt:   `PROJCS["NAD83 / Texas South Central",GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",30.2833333333333],PARAMETER["standard_parallel_2",28.3833333333333],PARAMETER["latitude_of_origin",27.8333333333333],PARAMETER["central_meridian",-99],PARAMETER["false_easting",600000],PARAMETER["false_northing",4000000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","32140"]]`,
			proj4: "+proj=lcc +lat_0=27.8333333333333 +lon_0=-99 +lat_1=30.2833333333333 +lat_2=28.3833333333333 +x_0=600000 +y_0=4000000 +datum=NAD83 +units=m +no_defs",
		},
		{
			srid:  2276,
			name:  "NAD83 / Texas North Central (ftUS)",
			wkt:   `PROJCS["NAD83 / Texas North Central (ftUS)",GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",33.9666666666667],PARAMETER["standard_parallel_2",32.1333333333333],PARAMETER["latitude_of_origin",31.6666666666667],PARAMETER["central_meridian",-98.5],PARAMETER["false_easting",1968500],PARAMETER["false_northing",6561666.667],UNIT["US survey foot",0.3048006096012192,AUTHORITY["EPSG","9003"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","2276"]]`,
			proj4: "+proj=lcc +lat_0=31.6666666666667 +lon_0=-98.5 +lat_1=33.9666666666667 +lat_2=32.1333333333333 +x_0=600000 +y_0=2000000 +datum=NAD83 +units=us-ft +no_defs",
		},
		{
			srid:  2278,
			name:  "NAD83 / Texas South Central (ftUS)",
			wkt:   `PROJCS["NAD83 / Texas South Central (ftUS)",GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",30.2833333333333],PARAMETER["standard_parallel_2",28.3833333333333],PARAMETER["latitude_of_origin",27.8333333333333],PARAMETER["central_meridian",-99],PARAMETER["false_easting",1968500],PARAMETER["false_northing",13123333.333],UNIT["US survey foot",0.3048006096012192,AUTHORITY["EPSG","9003"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","2278"]]`,
			proj4: "+proj=lcc +lat_0=27.8333333333333 +lon_0=-99 +lat_1=30.2833333333333 +lat_2=28.3833333333333 +x_0=600000 +y_0=4000000 +datum=NAD83 +units=us-ft +no_defs",
		},
		{
			srid:  2774,
			name:  "NAD83(HARN) / Colorado South",
			wkt:   `PROJCS["NAD83(HARN) / Colorado South",GEOGCS["NAD83(HARN)",DATUM["NAD83_High_Accuracy_Reference_Network",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6152"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4152"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",38.4333333333333],PARAMETER["standard_parallel_2",37.2333333333333],PARAMETER["latitude_of_origin",36.6666666666667],PARAMETER["central_meridian",-105.5],PARAMETER["false_easting",914401.8289],PARAMETER["false_northing",304800.6096],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","2774"]]`,
			proj4: "+proj=lcc +lat_0=36.6666666666667 +lon_0=-105.5 +lat_1=38.4333333333333 +lat_2=37.2333333333333 +x_0=914401.8289 +y_0=304800.6096 +ellps=GRS80 +units=m +no_defs",
		},
		{
			srid:  2847,
			name:  "NAD83(HARN) / Texas South Central",
			wkt:   `PROJCS["NAD83(HARN) / Texas South Central",GEOGCS["NAD83(HARN)",DATUM["NAD83_High_Accuracy_Reference_Network",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6152"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4152"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",30.2833333333333],PARAMETER["standard_parallel_2",28.3833333333333],PARAMETER["latitude_of_origin",27.8333333333333],PARAMETER["central_meridian",-99],PARAMETER["false_easting",600000],PARAMETER["false_northing",4000000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","2847"]]`,
			proj4: "+proj=lcc +lat_0=27.8333333333333 +lon_0=-99 +lat_1=30.2833333333333 +lat_2=28.3833333333333 +x_0=600000 +y_0=4000000 +ellps=GRS80 +units=m +no_defs",
		},
		{
			srid:  3084,
			name:  "NAD83 / Texas Centric Mapping System Albers",
			wkt:   `PROJCS["NAD83 / Texas Centric Mapping System Albers",GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]],PROJECTION["Albers_Conic_Equal_Area"],PARAMETER["standard_parallel_1",27.5],PARAMETER["standard_parallel_2",35],PARAMETER["latitude_of_center",18],PARAMETER["longitude_of_center",-100],PARAMETER["false_easting",1500000],PARAMETER["false_northing",6000000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","3084"]]`,
			proj4: "+proj=aea +lat_0=18 +lon_0=-100 +lat_1=27.5 +lat_2=35 +x_0=1500000 +y_0=6000000 +datum=NAD83 +units=m +no_defs",
		},
		{
			srid:  3086,
			name:  "NAD83 / Florida GDL Albers",
			wkt:   `PROJCS["NAD83 / Florida GDL Albers",GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]],PROJECTION["Albers_Conic_Equal_Area"],PARAMETER["standard_parallel_1",24],PARAMETER["standard_parallel_2",31.5],PARAMETER["latitude_of_center",24],PARAMETER["longitude_of_center",-84],PARAMETER["false_easting",400000],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","3086"]]`,
			proj4: "+proj=aea +lat_0=24 +lon_0=-84 +lat_1=24 +lat_2=31.5 +x_0=400000 +y_0=0 +datum=NAD83 +units=m +no_defs",
		},
		{
			srid:  4067,
			name:  "RGF93 v1 / CC47",
			wkt:   `PROJCS["RGF93 v1 / CC47",GEOGCS["RGF93 v1",DATUM["Reseau_Geodesique_Francais_1993_v1",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6171"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4171"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",46.25],PARAMETER["standard_parallel_2",47.75],PARAMETER["latitude_of_origin",47],PARAMETER["central_meridian",3],PARAMETER["false_easting",1700000],PARAMETER["false_northing",6200000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","4067"]]`,
			proj4: "+proj=lcc +lat_0=47 +lon_0=3 +lat_1=46.25 +lat_2=47.75 +x_0=1700000 +y_0=6200000 +ellps=GRS80 +units=m +no_defs",
		},
		{
			srid:  27216,
			name:  "NZGD49 / Karamea Circuit",
			wkt:   `PROJCS["NZGD49 / Karamea Circuit",GEOGCS["NZGD49",DATUM["New_Zealand_Geodetic_Datum_1949",SPHEROID["International 1924",6378388,297,AUTHORITY["EPSG","7022"]],TOWGS84[59.47,-5.04,187.44,0.47,-0.1,1.024,-4.5993],AUTHORITY["EPSG","6272"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.01745329251994328,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4272"]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",-41.28991152777778],PARAMETER["central_meridian",172.1090281944444],PARAMETER["scale_factor",1],PARAMETER["false_easting",300000],PARAMETER["false_northing",700000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","27216"]]`,
			proj4: "+proj=tmerc +lat_0=-41.2899115277778 +lon_0=172.109028194444 +k=1 +x_0=300000 +y_0=700000 +ellps=intl +towgs84=59.47,-5.04,187.44,0.47,-0.1,1.024,-4.5993 +units=m +no_defs",
		},
		{
			srid:  27700,
			name:  "OSGB36 / British National Grid",
			wkt:   `PROJCS["OSGB36 / British National Grid",GEOGCS["OSGB36",DATUM["Ordnance_Survey_of_Great_Britain_1936",SPHEROID["Airy 1830",6377563.396,299.3249646,AUTHORITY["EPSG","7001"]],AUTHORITY["EPSG","6277"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4277"]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",49],PARAMETER["central_meridian",-2],PARAMETER["scale_factor",0.9996012717],PARAMETER["false_easting",400000],PARAMETER["false_northing",-100000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","27700"]]`,
			proj4: "+proj=tmerc +lat_0=49 +lon_0=-2 +k=0.9996012717 +x_0=400000 +y_0=-100000 +ellps=airy +units=m +no_defs",
		},
		{
			srid:  31253,
			name:  "MGI / Austria GK East",
			wkt:   `PROJCS["MGI / Austria GK East",GEOGCS["MGI",DATUM["Militar-Geographische_Institut",SPHEROID["Bessel 1841",6377397.155,299.1528128,AUTHORITY["EPSG","7004"]],AUTHORITY["EPSG","6312"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4312"]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",16.3333333333333],PARAMETER["scale_factor",1],PARAMETER["false_easting",0],PARAMETER["false_northing",-5000000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","31253"]]`,
			proj4: "+proj=tmerc +lat_0=0 +lon_0=16.3333333333333 +k=1 +x_0=0 +y_0=-5000000 +ellps=bessel +towgs84=577.326,90.129,463.919,5.137,1.474,5.297,2.4232 +units=m +no_defs",
		},
		{
			srid:  32021,
			name:  "NAD27 / North Dakota South",
			wkt:   `PROJCS["NAD27 / North Dakota South",GEOGCS["NAD27",DATUM["North_American_Datum_1927",SPHEROID["Clarke 1866",6378206.4,294.9786982138982,AUTHORITY["EPSG","7008"]],AUTHORITY["EPSG","6267"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4267"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",46.1833333333333],PARAMETER["standard_parallel_2",47.4833333333333],PARAMETER["latitude_of_origin",45.6666666666667],PARAMETER["central_meridian",-100.5],PARAMETER["false_easting",2000000],PARAMETER["false_northing",0],UNIT["US survey foot",0.3048006096012192,AUTHORITY["EPSG","9003"]],AUTHORITY["EPSG","32021"]]`,
			proj4: "+proj=lcc +lat_0=45.6666666666667 +lon_0=-100.5 +lat_1=46.1833333333333 +lat_2=47.4833333333333 +x_0=609601.219202438 +y_0=0 +datum=NAD27 +units=us-ft +no_defs",
		},
		{
			srid:  32128,
			name:  "NAD83 / Pennsylvania North",
			wkt:   `PROJCS["NAD83 / Pennsylvania North",GEOGCS["NAD83",DATUM["North_American_Datum_1983",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6269"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4269"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",41.95],PARAMETER["standard_parallel_2",40.8833333333333],PARAMETER["latitude_of_origin",40.1666666666667],PARAMETER["central_meridian",-77.75],PARAMETER["false_easting",600000],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","32128"]]`,
			proj4: "+proj=lcc +lat_0=40.1666666666667 +lon_0=-77.75 +lat_1=41.95 +lat_2=40.8833333333333 +x_0=600000 +y_0=0 +datum=NAD83 +units=m +no_defs",
		},
		{
			srid:  32632,
			name:  "WGS 84 / UTM zone 32N",
			wkt:   `PROJCS["WGS 84 / UTM zone 32N",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563,AUTHORITY["EPSG","7030"]],AUTHORITY["EPSG","6326"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4326"]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",9],PARAMETER["scale_factor",0.9996],PARAMETER["false_easting",500000],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","32632"]]`,
			proj4: "+proj=utm +zone=32 +datum=WGS84 +units=m +no_defs",
		},
		{
			srid:  3361,
			name:  "NAD83(HARN) / Pennsylvania South (ftUS)",
			wkt:   `PROJCS["NAD83(HARN) / Pennsylvania South (ftUS)",GEOGCS["NAD83(HARN)",DATUM["NAD83_High_Accuracy_Reference_Network",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","6152"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4152"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",40.96666666666667],PARAMETER["standard_parallel_2",39.93333333333333],PARAMETER["latitude_of_origin",39.33333333333334],PARAMETER["central_meridian",-77.75],PARAMETER["false_easting",1968500],PARAMETER["false_northing",0],UNIT["US survey foot",0.3048006096012192,AUTHORITY["EPSG","9003"]],AUTHORITY["EPSG","3361"]]`,
			proj4: "+proj=lcc +lat_1=40.96666666666667 +lat_2=39.93333333333333 +lat_0=39.33333333333334 +lon_0=-77.75 +x_0=600000 +y_0=0 +datum=NAD83 +units=us-ft +no_defs",
		},
		{
			srid:  2163,
			name:  "US National Atlas Equal Area",
			wkt:   `PROJCS["US National Atlas Equal Area",GEOGCS["Unspecified datum based upon the Clarke 1866 Authalic Sphere",DATUM["Not_specified_based_on_Clarke_1866_Authalic_Sphere",SPHEROID["Clarke 1866 Authalic Sphere",6370997,0,AUTHORITY["EPSG","7052"]],AUTHORITY["EPSG","6052"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4052"]],PROJECTION["Lambert_Azimuthal_Equal_Area"],PARAMETER["latitude_of_center",45],PARAMETER["longitude_of_center",-100],PARAMETER["false_easting",0],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AUTHORITY["EPSG","2163"]]`,
			proj4: "+proj=laea +lat_0=45 +lon_0=-100 +x_0=0 +y_0=0 +a=6370997 +b=6370997 +units=m +no_defs",
		},
	}
	for _, d := range defs {
		epsgRegistry[d.srid] = d
	}
}

// NewSpatialReference parses srsInput (int SRID, "EPSG:code", WKT, PROJ4, well-known name)
// and sets axisOrder (defaults to AxisOrderTraditional).
func NewSpatialReference(srsInput any, axisOrder ...AxisOrder) (*SpatialReference, error) {
	ao := AxisOrderTraditional
	if len(axisOrder) > 0 {
		ao = axisOrder[0]
		if ao != AxisOrderTraditional && ao != AxisOrderAuthority {
			return nil, newSRSException(fmt.Sprintf("invalid axis_order %d", ao))
		}
	}
	srs := &SpatialReference{axisOrder: ao}
	switch v := srsInput.(type) {
	case int:
		if err := srs.ImportEPSG(v); err != nil {
			return nil, err
		}
		return srs, nil
	case int64:
		if err := srs.ImportEPSG(int(v)); err != nil {
			return nil, err
		}
		return srs, nil
	case string:
		if err := srs.ImportUserInput(v); err != nil {
			return nil, err
		}
		return srs, nil
	case *SpatialReference:
		if v == nil {
			return nil, newSRSException("nil SpatialReference")
		}
		cp := v.Clone()
		if len(axisOrder) > 0 {
			cp.axisOrder = ao
		}
		return cp, nil
	default:
		return nil, newSRSException(fmt.Sprintf("unsupported SpatialReference input type %T", srsInput))
	}
}

// ImportUserInput parses EPSG, WKT, PROJ4, well-known names, and rejects DICT:/file/network inputs.
func (s *SpatialReference) ImportUserInput(input string) error {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return newSRSException("empty spatial reference input")
	}
	lower := strings.ToLower(trimmed)
	// Reject DICT: and ESRI::DICT:
	if strings.HasPrefix(lower, "dict:") || strings.HasPrefix(lower, "esri::dict:") {
		return newGDALException("Spatial references from dictionaries are not supported.")
	}
	// Reject URLs (network access disabled)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "ftp://") {
		return newSRSException("network access disallowed due to ALLOW_NETWORK_ACCESS=NO")
	}
	// Reject file paths (e.g. .prj / existing file paths)
	if strings.HasSuffix(lower, ".prj") || strings.HasSuffix(lower, ".wkt") || (strings.Contains(trimmed, "/") && !strings.Contains(trimmed, "[") && !strings.HasPrefix(trimmed, "+")) {
		return newSRSException("file access disallowed due to ALLOW_FILE_ACCESS=NO")
	}
	// Strip ESRI:: prefix
	esriPrefixed := false
	if strings.HasPrefix(lower, "esri::") {
		esriPrefixed = true
		trimmed = strings.TrimSpace(trimmed[6:])
		lower = strings.ToLower(trimmed)
	}
	// Well-known names
	if code, ok := wellKnownSRS[strings.ToUpper(trimmed)]; ok {
		return s.ImportEPSG(code)
	}
	// EPSG:<code> or numeric string
	if strings.HasPrefix(lower, "epsg:") {
		codeStr := strings.TrimSpace(trimmed[5:])
		code, err := strconv.Atoi(codeStr)
		if err != nil {
			return newSRSException(fmt.Sprintf("invalid EPSG code %q", trimmed))
		}
		return s.ImportEPSG(code)
	}
	if code, err := strconv.Atoi(trimmed); err == nil {
		return s.ImportEPSG(code)
	}
	// PROJ4 string
	if strings.HasPrefix(trimmed, "+") {
		return s.ImportPROJ(trimmed)
	}
	// OGC / ESRI WKT
	if err := s.ImportWKT(trimmed); err != nil {
		return err
	}
	if esriPrefixed {
		s.FromESRI()
	}
	return nil
}

// ImportEPSG loads a SpatialReference from the built-in EPSG registry.
func (s *SpatialReference) ImportEPSG(epsg int) error {
	def, ok := epsgRegistry[epsg]
	if !ok {
		return newSRSException(fmt.Sprintf("unsupported EPSG code %d", epsg))
	}
	node, err := parseWKT1(def.wkt)
	if err != nil {
		return err
	}
	s.root = node
	s.rawWKT = def.wkt
	s.proj4 = def.proj4
	s.srid = epsg
	s.hasSRID = true
	return nil
}

// ImportWKT parses an OGC WKT1 string.
func (s *SpatialReference) ImportWKT(wkt string) error {
	node, err := parseWKT1(wkt)
	if err != nil {
		return err
	}
	s.root = node
	s.rawWKT = wkt
	s.proj4 = ""
	s.hasSRID = false
	if auth := node.directChild("AUTHORITY"); auth != nil && len(auth.Values) >= 2 {
		if strings.EqualFold(auth.Values[0], "EPSG") {
			if code, err := strconv.Atoi(auth.Values[1]); err == nil {
				s.srid = code
				s.hasSRID = true
			}
		}
	}
	if !s.hasSRID {
		// Check well-known ESRI WKT names
		s.IdentifyEPSG()
	}
	return nil
}

// ImportPROJ parses a PROJ4 parameter string into a SpatialReference.
func (s *SpatialReference) ImportPROJ(proj string) error {
	params := parseProjParams(proj)
	projName := params["proj"]
	if projName == "" {
		return newSRSException(fmt.Sprintf("invalid PROJ4 string: %q", proj))
	}
	s.proj4 = strings.TrimSpace(proj)
	switch projName {
	case "longlat", "latlong":
		datum := strings.ToUpper(params["datum"])
		switch datum {
		case "WGS84":
			return s.ImportEPSG(4326)
		case "NAD83":
			return s.ImportEPSG(4269)
		case "NAD27":
			return s.ImportEPSG(4267)
		default:
			wkt := `GEOGCS["unnamed",DATUM["unknown",SPHEROID["unnamed",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]]`
			if err := s.ImportWKT(wkt); err != nil {
				return err
			}
			s.proj4 = strings.TrimSpace(proj)
			return nil
		}
	case "merc":
		return s.ImportEPSG(3857)
	default:
		// Build generic PROJCS WKT from proj4 params
		lat0 := params["lat_0"]
		if lat0 == "" {
			lat0 = "0"
		}
		lon0 := params["lon_0"]
		if lon0 == "" {
			lon0 = "0"
		}
		x0 := params["x_0"]
		if x0 == "" {
			x0 = "0"
		}
		y0 := params["y_0"]
		if y0 == "" {
			y0 = "0"
		}
		wkt := fmt.Sprintf(`PROJCS["unnamed",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["%s"],PARAMETER["latitude_of_origin",%s],PARAMETER["central_meridian",%s],PARAMETER["false_easting",%s],PARAMETER["false_northing",%s],UNIT["metre",1]]`,
			projName, lat0, lon0, x0, y0)
		if err := s.ImportWKT(wkt); err != nil {
			return err
		}
		s.proj4 = strings.TrimSpace(proj)
		return nil
	}
}

// Validate verifies that the SpatialReference is non-empty and valid.
func (s *SpatialReference) Validate() error {
	if s == nil || s.root == nil {
		return newSRSException("invalid spatial reference")
	}
	return nil
}

// Clone returns a deep copy of s preserving AxisOrder.
func (s *SpatialReference) Clone() *SpatialReference {
	if s == nil {
		return nil
	}
	return &SpatialReference{
		root:      s.root.clone(),
		rawWKT:    s.rawWKT,
		proj4:     s.proj4,
		srid:      s.srid,
		hasSRID:   s.hasSRID,
		axisOrder: s.axisOrder,
	}
}

// AxisOrder returns the AxisOrder of s.
func (s *SpatialReference) AxisOrder() AxisOrder {
	if s == nil {
		return AxisOrderTraditional
	}
	return s.axisOrder
}

// WKT returns the OGC WKT representation.
func (s *SpatialReference) WKT() string {
	if s == nil || s.root == nil {
		return ""
	}
	return s.root.format(false, 0)
}

// PrettyWKT returns a formatted multi-line WKT representation.
func (s *SpatialReference) PrettyWKT() string {
	if s == nil || s.root == nil {
		return ""
	}
	return s.root.format(true, 0)
}

// XML returns a GML/XML representation of the SpatialReference.
func (s *SpatialReference) XML() string {
	if s == nil || s.root == nil {
		return ""
	}
	return fmt.Sprintf(`<gml:SpatialReference name="%s"/>`, s.Name())
}

// PROJ returns the PROJ4 representation.
func (s *SpatialReference) PROJ() string {
	if s == nil {
		return ""
	}
	if s.proj4 != "" {
		return s.proj4
	}
	if s.hasSRID {
		if def, ok := epsgRegistry[s.srid]; ok {
			return def.proj4
		}
	}
	// Derive from WKT node
	if s.Geographic() {
		datum := strings.ToUpper(s.AttrValue("DATUM", 0))
		switch {
		case strings.Contains(datum, "WGS_1984") || strings.Contains(datum, "WGS84"):
			return "+proj=longlat +datum=WGS84 +no_defs"
		case strings.Contains(datum, "NORTH_AMERICAN_DATUM_1983") || strings.Contains(datum, "NAD83"):
			return "+proj=longlat +datum=NAD83 +no_defs"
		case strings.Contains(datum, "NORTH_AMERICAN_DATUM_1927") || strings.Contains(datum, "NAD27"):
			return "+proj=longlat +datum=NAD27 +no_defs"
		default:
			a, rf := s.EllipsoidParams()
			if a > 0 {
				return fmt.Sprintf("+proj=longlat +a=%g +rf=%g +no_defs", a, rf)
			}
			return "+proj=longlat +datum=WGS84 +no_defs"
		}
	}
	if s.Projected() {
		projNode := s.root.findChild("PROJECTION")
		pName := ""
		if projNode != nil {
			pName = strings.ToLower(projNode.Name)
		}
		params := s.wktParameters()
		var parts []string
		switch {
		case strings.Contains(pName, "lambert_conformal_conic"):
			parts = append(parts, "+proj=lcc")
			if v, ok := params["latitude_of_origin"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_0=%g", v))
			}
			if v, ok := params["central_meridian"]; ok {
				parts = append(parts, fmt.Sprintf("+lon_0=%g", v))
			}
			if v, ok := params["standard_parallel_1"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_1=%g", v))
			}
			if v, ok := params["standard_parallel_2"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_2=%g", v))
			}
		case strings.Contains(pName, "transverse_mercator"):
			parts = append(parts, "+proj=tmerc")
			if v, ok := params["latitude_of_origin"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_0=%g", v))
			}
			if v, ok := params["central_meridian"]; ok {
				parts = append(parts, fmt.Sprintf("+lon_0=%g", v))
			}
			if v, ok := params["scale_factor"]; ok {
				parts = append(parts, fmt.Sprintf("+k=%g", v))
			}
		case strings.Contains(pName, "albers"):
			parts = append(parts, "+proj=aea")
			if v, ok := params["latitude_of_center"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_0=%g", v))
			}
			if v, ok := params["longitude_of_center"]; ok {
				parts = append(parts, fmt.Sprintf("+lon_0=%g", v))
			}
			if v, ok := params["standard_parallel_1"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_1=%g", v))
			}
			if v, ok := params["standard_parallel_2"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_2=%g", v))
			}
		case strings.Contains(pName, "mercator"):
			parts = append(parts, "+proj=merc")
		case strings.Contains(pName, "lambert_azimuthal"):
			parts = append(parts, "+proj=laea")
			if v, ok := params["latitude_of_center"]; ok {
				parts = append(parts, fmt.Sprintf("+lat_0=%g", v))
			}
			if v, ok := params["longitude_of_center"]; ok {
				parts = append(parts, fmt.Sprintf("+lon_0=%g", v))
			}
		default:
			parts = append(parts, "+proj=tmerc")
		}
		lu := s.LinearUnits()
		if v, ok := params["false_easting"]; ok {
			parts = append(parts, fmt.Sprintf("+x_0=%g", v*lu))
		}
		if v, ok := params["false_northing"]; ok {
			parts = append(parts, fmt.Sprintf("+y_0=%g", v*lu))
		}
		if lu == 1.0 {
			parts = append(parts, "+units=m")
		} else {
			parts = append(parts, fmt.Sprintf("+to_meter=%g", lu))
		}
		parts = append(parts, "+no_defs")
		return strings.Join(parts, " ")
	}
	return ""
}

func (s *SpatialReference) wktParameters() map[string]float64 {
	out := make(map[string]float64)
	if s == nil || s.root == nil {
		return out
	}
	for _, ch := range s.root.directChildren("PARAMETER") {
		if len(ch.Values) >= 2 {
			if f, err := strconv.ParseFloat(ch.Values[1], 64); err == nil {
				out[strings.ToLower(ch.Values[0])] = f
			}
		}
	}
	return out
}

// Name returns the top-level SRS name.
func (s *SpatialReference) Name() string {
	if s == nil || s.root == nil {
		return ""
	}
	return s.root.Name
}

// SRID returns the top-level EPSG code if available (0, false otherwise).
func (s *SpatialReference) SRID() (int, bool) {
	if s == nil {
		return 0, false
	}
	if s.hasSRID {
		return s.srid, true
	}
	code := s.AuthCode("")
	if code != "" {
		if n, err := strconv.Atoi(code); err == nil {
			return n, true
		}
	}
	return 0, false
}

// Geographic reports whether this SRS is geographic (GEOGCS at root).
func (s *SpatialReference) Geographic() bool {
	return s != nil && s.root != nil && strings.EqualFold(s.root.Tag, "GEOGCS")
}

// Projected reports whether this SRS is projected (PROJCS at root).
func (s *SpatialReference) Projected() bool {
	return s != nil && s.root != nil && strings.EqualFold(s.root.Tag, "PROJCS")
}

// Local reports whether this SRS is local (LOCAL_CS at root).
func (s *SpatialReference) Local() bool {
	return s != nil && s.root != nil && strings.EqualFold(s.root.Tag, "LOCAL_CS")
}

// AuthName returns the authority name for target ("" for root, or e.g. "GEOGCS", "PROJCS", "spheroid", "unit").
func (s *SpatialReference) AuthName(target string) string {
	node := s.targetNode(target)
	if node == nil {
		return ""
	}
	auth := node.directChild("AUTHORITY")
	if auth == nil || len(auth.Values) < 1 {
		return ""
	}
	return auth.Values[0]
}

// AuthCode returns the authority code for target.
func (s *SpatialReference) AuthCode(target string) string {
	node := s.targetNode(target)
	if node == nil {
		return ""
	}
	auth := node.directChild("AUTHORITY")
	if auth == nil || len(auth.Values) < 2 {
		return ""
	}
	return auth.Values[1]
}

func (s *SpatialReference) targetNode(target string) *wktNode {
	if s == nil || s.root == nil {
		return nil
	}
	if target == "" {
		return s.root
	}
	return s.root.findChild(target)
}

// AttrValue retrieves an attribute from the WKT tree by key (supporting "A|B|C" path and index).
func (s *SpatialReference) AttrValue(target string, index int) string {
	if s == nil || s.root == nil {
		return ""
	}
	parts := strings.Split(target, "|")
	cur := s.root
	for _, part := range parts {
		found := cur.findChild(part)
		if found == nil {
			return ""
		}
		cur = found
	}
	if index < 0 || index >= len(cur.Values) {
		return ""
	}
	return cur.Values[index]
}

// LinearName returns the linear unit name (or "unknown" for geographic SRS).
func (s *SpatialReference) LinearName() string {
	if s == nil || s.root == nil || s.Geographic() {
		return "unknown"
	}
	u := s.root.directChild("UNIT")
	if u != nil && len(u.Values) >= 1 {
		return u.Values[0]
	}
	return "unknown"
}

// LinearUnits returns the linear unit conversion factor to metres.
func (s *SpatialReference) LinearUnits() float64 {
	if s == nil || s.root == nil || s.Geographic() {
		return 1.0
	}
	u := s.root.directChild("UNIT")
	if u != nil && len(u.Values) >= 2 {
		if f, err := strconv.ParseFloat(u.Values[1], 64); err == nil {
			return f
		}
	}
	return 1.0
}

// AngularName returns the angular unit name.
func (s *SpatialReference) AngularName() string {
	if s == nil || s.root == nil {
		return "degree"
	}
	geog := s.root.findChild("GEOGCS")
	if geog != nil {
		u := geog.directChild("UNIT")
		if u != nil && len(u.Values) >= 1 {
			return u.Values[0]
		}
	}
	return "degree"
}

// AngularUnits returns the angular unit conversion factor to radians.
func (s *SpatialReference) AngularUnits() float64 {
	if s == nil || s.root == nil {
		return math.Pi / 180.0
	}
	geog := s.root.findChild("GEOGCS")
	if geog != nil {
		u := geog.directChild("UNIT")
		if u != nil && len(u.Values) >= 2 {
			if f, err := strconv.ParseFloat(u.Values[1], 64); err == nil {
				return f
			}
		}
	}
	return math.Pi / 180.0
}

// Units returns (factor, name) for the primary unit of s.
func (s *SpatialReference) Units() (float64, string) {
	if s.Projected() || s.Local() {
		return s.LinearUnits(), s.LinearName()
	}
	return s.AngularUnits(), s.AngularName()
}

// EllipsoidParams returns (semiMajor, inverseFlattening) from SPHEROID.
func (s *SpatialReference) EllipsoidParams() (float64, float64) {
	if s == nil || s.root == nil {
		return 6378137.0, 298.257223563
	}
	sph := s.root.findChild("SPHEROID")
	if sph != nil && len(sph.Values) >= 3 {
		a, _ := strconv.ParseFloat(sph.Values[1], 64)
		rf, _ := strconv.ParseFloat(sph.Values[2], 64)
		return a, rf
	}
	return 6378137.0, 298.257223563
}

// Ellipsoid returns (semiMajor, semiMinor, inverseFlattening).
func (s *SpatialReference) Ellipsoid() (float64, float64, float64) {
	a, rf := s.EllipsoidParams()
	var b float64
	if rf == 0 {
		b = a
	} else {
		b = a * (1.0 - 1.0/rf)
	}
	return a, b, rf
}

// ToESRI morphs WKT names to ESRI conventions (e.g. "North_American_Datum_1983" -> "D_North_American_1983").
func (s *SpatialReference) ToESRI() {
	if s == nil || s.root == nil {
		return
	}
	morphNodeToESRI(s.root)
	s.rawWKT = s.WKT()
}

func morphNodeToESRI(n *wktNode) {
	if n == nil {
		return
	}
	if strings.EqualFold(n.Tag, "DATUM") && len(n.Values) > 0 {
		name := n.Values[0]
		if !strings.HasPrefix(name, "D_") {
			name = "D_" + name
		}
		n.Name = name
		n.Values[0] = name
		for i := range n.Items {
			if !n.Items[i].IsNode && n.Items[i].Quoted {
				n.Items[i].Val = name
				break
			}
		}
	}
	for _, ch := range n.Children {
		morphNodeToESRI(ch)
	}
}

// FromESRI morphs ESRI WKT conventions back to OGC EPSG names.
func (s *SpatialReference) FromESRI() {
	if s == nil || s.root == nil {
		return
	}
	morphNodeFromESRI(s.root)
	s.IdentifyEPSG()
	s.rawWKT = s.WKT()
}

func morphNodeFromESRI(n *wktNode) {
	if n == nil {
		return
	}
	if strings.EqualFold(n.Tag, "DATUM") && len(n.Values) > 0 {
		name := n.Values[0]
		switch name {
		case "D_North_American_1983":
			name = "North_American_Datum_1983"
		case "D_North_American_1927":
			name = "North_American_Datum_1927"
		case "D_WGS_1984":
			name = "WGS_1984"
		default:
			name = strings.TrimPrefix(name, "D_")
		}
		n.Name = name
		n.Values[0] = name
		for i := range n.Items {
			if !n.Items[i].IsNode && n.Items[i].Quoted {
				n.Items[i].Val = name
				break
			}
		}
	}
	for _, ch := range n.Children {
		morphNodeFromESRI(ch)
	}
}

// IdentifyEPSG attempts to infer the EPSG SRID from WKT names/parameters.
func (s *SpatialReference) IdentifyEPSG() {
	if s == nil || s.root == nil {
		return
	}
	name := strings.ToUpper(s.Name())
	switch {
	case strings.Contains(name, "MGI") && strings.Contains(name, "AUSTRIA") && strings.Contains(name, "EAST"):
		s.srid = 31253
		s.hasSRID = true
	case strings.Contains(name, "WGS_1984") || name == "WGS 84" || name == "GCS_WGS_1984":
		s.srid = 4326
		s.hasSRID = true
	case strings.Contains(name, "NAD83") && strings.Contains(name, "TEXAS SOUTH CENTRAL"):
		s.srid = 32140
		s.hasSRID = true
	case name == "NAD83" || name == "GCS_NORTH_AMERICAN_1983":
		s.srid = 4269
		s.hasSRID = true
	case name == "NAD27" || name == "GCS_NORTH_AMERICAN_1927":
		s.srid = 4267
		s.hasSRID = true
	}
}
