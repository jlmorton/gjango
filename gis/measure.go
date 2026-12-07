package gis

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Distance represents a physical length with unit conversion, arithmetic, and comparison,
// mirroring django.contrib.gis.measure.Distance (alias D).
type Distance struct {
	Meters      float64
	DefaultUnit string
}

// Area represents a physical area with unit conversion, arithmetic, and comparison,
// mirroring django.contrib.gis.measure.Area (alias A).
type Area struct {
	SqMeters    float64
	DefaultUnit string
}

var distanceUnits = map[string]float64{
	"chain":                         20.1168,
	"chain_benoit":                  20.116782,
	"chain_sears":                   20.1167645,
	"british_chain_benoit":          20.1167824944,
	"british_chain_sears":           20.1167651216,
	"british_chain_sears_truncated": 20.116756,
	"cm":                            0.01,
	"british_ft":                    0.304799471539,
	"british_yd":                    0.914398414616,
	"clarke_ft":                     0.3047972654,
	"clarke_link":                   0.201166195164,
	"fathom":                        1.8288,
	"ft":                            0.3048,
	"furlong":                       201.168,
	"german_m":                      1.0000135965,
	"gold_coast_ft":                 0.304799710181508,
	"indian_yd":                     0.914398530744,
	"inch":                          0.0254,
	"km":                            1000.0,
	"link":                          0.201168,
	"link_benoit":                   0.20116782,
	"link_sears":                    0.20116765,
	"m":                             1.0,
	"mi":                            1609.344,
	"mm":                            0.001,
	"nm":                            1852.0,
	"nm_uk":                         1853.184,
	"rod":                           5.0292,
	"sears_yd":                      0.91439841,
	"survey_ft":                     0.304800609601,
	"um":                            0.000001,
	"yd":                            0.9144,
}

var distanceAliases = map[string]string{
	"centimeter":                        "cm",
	"centimetre":                        "cm",
	"foot":                              "ft",
	"inches":                            "inch",
	"kilometer":                         "km",
	"kilometre":                         "km",
	"meter":                             "m",
	"metre":                             "m",
	"micrometer":                        "um",
	"micrometre":                        "um",
	"millimeter":                        "mm",
	"millimetre":                        "mm",
	"mile":                              "mi",
	"yard":                              "yd",
	"british chain (benoit 1895 b)":     "british_chain_benoit",
	"british chain (sears 1922)":        "british_chain_sears",
	"british chain (sears 1922 truncated)": "british_chain_sears_truncated",
	"british foot (sears 1922)":         "british_ft",
	"british foot":                      "british_ft",
	"british yard (sears 1922)":         "british_yd",
	"british yard":                      "british_yd",
	"clarke's foot":                     "clarke_ft",
	"clarke's link":                     "clarke_link",
	"chain (benoit)":                    "chain_benoit",
	"chain (sears)":                     "chain_sears",
	"foot (international)":              "ft",
	"furrow long":                       "furlong",
	"german legal metre":                "german_m",
	"gold coast foot":                   "gold_coast_ft",
	"indian yard":                       "indian_yd",
	"link (benoit)":                     "link_benoit",
	"link (sears)":                      "link_sears",
	"nautical mile":                     "nm",
	"nautical mile (uk)":                "nm_uk",
	"us survey foot":                    "survey_ft",
	"u.s. foot":                         "survey_ft",
	"yard (indian)":                     "indian_yd",
	"yard (sears)":                      "sears_yd",
}

var areaUnits map[string]float64
var areaAliases map[string]string

func init() {
	areaUnits = make(map[string]float64, len(distanceUnits)+1)
	for k, v := range distanceUnits {
		areaUnits["sq_"+k] = v * v
	}
	areaUnits["ha"] = 10000.0

	areaAliases = make(map[string]string, len(distanceAliases)+1)
	for k, v := range distanceAliases {
		areaAliases["sq_"+k] = "sq_" + v
	}
	areaAliases["hectare"] = "ha"
}

// DistanceUnitAttname returns the canonical attribute name for a distance unit string.
func DistanceUnitAttname(unitStr string) (string, error) {
	if _, ok := distanceUnits[unitStr]; ok {
		return unitStr, nil
	}
	lower := strings.ToLower(unitStr)
	if _, ok := distanceUnits[lower]; ok {
		return lower, nil
	}
	if u, ok := distanceAliases[lower]; ok {
		return u, nil
	}
	return "", fmt.Errorf("AttributeError: Unknown unit type: %s", unitStr)
}

// AreaUnitAttname returns the canonical attribute name for an area unit string.
func AreaUnitAttname(unitStr string) (string, error) {
	if _, ok := areaUnits[unitStr]; ok {
		return unitStr, nil
	}
	lower := strings.ToLower(unitStr)
	if _, ok := areaUnits[lower]; ok {
		return lower, nil
	}
	if u, ok := areaAliases[lower]; ok {
		return u, nil
	}
	return "", fmt.Errorf("AttributeError: Unknown unit type: %s", unitStr)
}

// NewDistance constructs a Distance from unit/value pairs (e.g. "m", 100).
func NewDistance(unit string, value float64) (*Distance, error) {
	att, err := DistanceUnitAttname(unit)
	if err != nil {
		return nil, err
	}
	return &Distance{
		Meters:      value * distanceUnits[att],
		DefaultUnit: att,
	}, nil
}

// D is a convenience constructor for Distance; panics if unit is invalid (use NewDistance for error handling).
func D(unit string, value float64) *Distance {
	d, err := NewDistance(unit, value)
	if err != nil {
		panic(err)
	}
	return d
}

// DFromMap constructs a Distance from multiple unit/value pairs.
func DFromMap(units map[string]float64) (*Distance, error) {
	total := 0.0
	def := "m"
	for u, val := range units {
		att, err := DistanceUnitAttname(u)
		if err != nil {
			return nil, err
		}
		total += val * distanceUnits[att]
		def = att
	}
	return &Distance{Meters: total, DefaultUnit: def}, nil
}

// Get returns the distance converted into unit.
func (d *Distance) Get(unit string) (float64, error) {
	att, err := DistanceUnitAttname(unit)
	if err != nil {
		return 0, err
	}
	return d.Meters / distanceUnits[att], nil
}

// HasUnit reports whether unit is a valid distance unit.
func (d *Distance) HasUnit(unit string) bool {
	_, err := DistanceUnitAttname(unit)
	return err == nil
}

func (d *Distance) defaultUnit() string {
	if d != nil && d.DefaultUnit != "" {
		return d.DefaultUnit
	}
	return "m"
}

func formatFloatMeasure(v float64) string {
	if v == float64(int64(v)) && !math.IsInf(v, 0) && !math.IsNaN(v) && math.Abs(v) < 1e15 {
		return fmt.Sprintf("%.1f", v)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func (d *Distance) String() string {
	if d == nil {
		return "0.0 m"
	}
	u := d.defaultUnit()
	v, _ := d.Get(u)
	return fmt.Sprintf("%s %s", formatFloatMeasure(v), u)
}

func (d *Distance) Repr() string {
	if d == nil {
		return "Distance(m=0.0)"
	}
	u := d.defaultUnit()
	v, _ := d.Get(u)
	return fmt.Sprintf("Distance(%s=%s)", u, formatFloatMeasure(v))
}

func (d *Distance) Bool() bool {
	return d != nil && d.Meters != 0
}

func (d *Distance) Equal(other *Distance) bool {
	if d == nil || other == nil {
		return d == nil && other == nil
	}
	return d.Meters == other.Meters
}

func (d *Distance) Cmp(other *Distance) int {
	if d.Meters < other.Meters {
		return -1
	}
	if d.Meters > other.Meters {
		return 1
	}
	return 0
}

func (d *Distance) Hash() uint64 {
	return math.Float64bits(d.Meters)
}

func (d *Distance) Add(other *Distance) *Distance {
	return &Distance{Meters: d.Meters + other.Meters, DefaultUnit: d.defaultUnit()}
}

func (d *Distance) Sub(other *Distance) *Distance {
	return &Distance{Meters: d.Meters - other.Meters, DefaultUnit: d.defaultUnit()}
}

func (d *Distance) MulScalar(k float64) *Distance {
	return &Distance{Meters: d.Meters * k, DefaultUnit: d.defaultUnit()}
}

func (d *Distance) DivScalar(k float64) *Distance {
	return &Distance{Meters: d.Meters / k, DefaultUnit: d.defaultUnit()}
}

func (d *Distance) DivDistance(other *Distance) float64 {
	return d.Meters / other.Meters
}

func (d *Distance) MulDistance(other *Distance) *Area {
	return &Area{SqMeters: d.Meters * other.Meters, DefaultUnit: "sq_" + d.defaultUnit()}
}

// NewArea constructs an Area from unit and value.
func NewArea(unit string, value float64) (*Area, error) {
	att, err := AreaUnitAttname(unit)
	if err != nil {
		return nil, err
	}
	return &Area{
		SqMeters:    value * areaUnits[att],
		DefaultUnit: att,
	}, nil
}

// A is a convenience constructor for Area; panics if unit is invalid (use NewArea for error handling).
func A(unit string, value float64) *Area {
	a, err := NewArea(unit, value)
	if err != nil {
		panic(err)
	}
	return a
}

// Get returns the area converted into unit.
func (a *Area) Get(unit string) (float64, error) {
	att, err := AreaUnitAttname(unit)
	if err != nil {
		return 0, err
	}
	return a.SqMeters / areaUnits[att], nil
}

// HasUnit reports whether unit is a valid area unit.
func (a *Area) HasUnit(unit string) bool {
	_, err := AreaUnitAttname(unit)
	return err == nil
}

func (a *Area) defaultUnit() string {
	if a != nil && a.DefaultUnit != "" {
		return a.DefaultUnit
	}
	return "sq_m"
}

func (a *Area) String() string {
	if a == nil {
		return "0.0 sq_m"
	}
	u := a.defaultUnit()
	v, _ := a.Get(u)
	return fmt.Sprintf("%s %s", formatFloatMeasure(v), u)
}

func (a *Area) Repr() string {
	if a == nil {
		return "Area(sq_m=0.0)"
	}
	u := a.defaultUnit()
	v, _ := a.Get(u)
	return fmt.Sprintf("Area(%s=%s)", u, formatFloatMeasure(v))
}

func (a *Area) Bool() bool {
	return a != nil && a.SqMeters != 0
}

func (a *Area) Equal(other *Area) bool {
	if a == nil || other == nil {
		return a == nil && other == nil
	}
	return a.SqMeters == other.SqMeters
}

func (a *Area) Cmp(other *Area) int {
	if a.SqMeters < other.SqMeters {
		return -1
	}
	if a.SqMeters > other.SqMeters {
		return 1
	}
	return 0
}

func (a *Area) Hash() uint64 {
	return math.Float64bits(a.SqMeters)
}

func (a *Area) Add(other *Area) *Area {
	return &Area{SqMeters: a.SqMeters + other.SqMeters, DefaultUnit: a.defaultUnit()}
}

func (a *Area) Sub(other *Area) *Area {
	return &Area{SqMeters: a.SqMeters - other.SqMeters, DefaultUnit: a.defaultUnit()}
}

func (a *Area) MulScalar(k float64) *Area {
	return &Area{SqMeters: a.SqMeters * k, DefaultUnit: a.defaultUnit()}
}

func (a *Area) DivScalar(k float64) *Area {
	return &Area{SqMeters: a.SqMeters / k, DefaultUnit: a.defaultUnit()}
}
