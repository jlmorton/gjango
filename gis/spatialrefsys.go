package gis

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

var spheroidRe = regexp.MustCompile(`SPHEROID\["([^"]+)",\s*([0-9eE.+\-]+),\s*([0-9eE.+\-]+)`)

// SpatialRefSysMixin provides Django's SpatialRefSysMixin behavior for SRS records.
type SpatialRefSysMixin struct {
	SRID      int
	AuthName  string
	AuthSRID  int
	SrText    string
	Proj4Text string
}

// SRS builds a SpatialReference from SrText or Proj4Text.
func (s *SpatialRefSysMixin) SRS() (*SpatialReference, error) {
	if strings.TrimSpace(s.SrText) != "" {
		return NewSpatialReference(s.SrText)
	}
	if strings.TrimSpace(s.Proj4Text) != "" {
		return NewSpatialReference(s.Proj4Text)
	}
	if s.SRID != 0 {
		return NewSpatialReference(s.SRID)
	}
	return nil, fmt.Errorf("%w: Could not get SRS from empty SpatialRefSys", ErrSRS)
}

// Units returns linear or angular (unitValue, unitName) from this entry's SRS.
func (s *SpatialRefSysMixin) Units() (float64, string) {
	if s.SrText != "" {
		return GetUnitsFromWKT(s.SrText)
	}
	srs, err := s.SRS()
	if err != nil {
		return 0, ""
	}
	return srs.Units()
}

// Spheroid returns the spheroid string (or name if nameOnly is true).
func (s *SpatialRefSysMixin) Spheroid(nameOnly ...bool) string {
	onlyName := len(nameOnly) > 0 && nameOnly[0]
	if s.SrText != "" {
		return GetSpheroidFromWKT(s.SrText, !onlyName)
	}
	srs, err := s.SRS()
	if err != nil {
		return ""
	}
	return GetSpheroidFromWKT(srs.WKT(), !onlyName)
}

// String returns the formatted SpatialRefSys representation.
func (s *SpatialRefSysMixin) String() string {
	srs, err := s.SRS()
	if err != nil {
		return fmt.Sprintf("SpatialRefSys(srid=%d)", s.SRID)
	}
	return srs.PrettyWKT()
}

// GetUnitsFromWKT extracts (unitsValue, unitsName) from a WKT string, matching Django's SpatialRefSysMixin.get_units.
func GetUnitsFromWKT(wkt string) (float64, string) {
	srs, err := NewSpatialReference(wkt)
	if err != nil {
		return 0, ""
	}
	return srs.Units()
}

// GetSpheroidFromWKT extracts the spheroid string (or name when asString==false) from WKT.
func GetSpheroidFromWKT(wkt string, asString bool) string {
	srs, err := NewSpatialReference(wkt)
	if err == nil {
		name := srs.AttrValue("SPHEROID", 0)
		a, rf := srs.EllipsoidParams()
		if name != "" {
			if asString {
				return fmt.Sprintf(`SPHEROID["%s",%s,%s]`, name, strconv.FormatFloat(a, 'f', -1, 64), strconv.FormatFloat(rf, 'f', -1, 64))
			}
			return name
		}
	}
	m := spheroidRe.FindStringSubmatch(wkt)
	if len(m) == 4 {
		if asString {
			return fmt.Sprintf(`SPHEROID["%s",%s,%s]`, m[1], m[2], m[3])
		}
		return m[1]
	}
	return ""
}

// SRIDInfo holds cached spatial reference metadata for a SpatialField.
type SRIDInfo struct {
	Units     float64
	UnitsName string
	Spheroid  string
	Geodetic  bool
}

// GetSRIDInfo resolves unit/spheroid/geodetic metadata for an SRID.
func GetSRIDInfo(srid int, _ backend.Backend) (SRIDInfo, error) {
	srs, err := NewSpatialReference(srid)
	if err != nil {
		return SRIDInfo{}, err
	}
	uVal, uName := srs.Units()
	sphName := srs.AttrValue("SPHEROID", 0)
	a, rf := srs.EllipsoidParams()
	sph := ""
	if sphName != "" {
		sph = fmt.Sprintf(`SPHEROID["%s",%s,%s]`, sphName, strconv.FormatFloat(a, 'f', -1, 64), strconv.FormatFloat(rf, 'f', -1, 64))
	}
	return SRIDInfo{
		Units:     uVal,
		UnitsName: uName,
		Spheroid:  sph,
		Geodetic:  srs.Geographic(),
	}, nil
}

// SpatialRefSysModel builds an ORM *orm.ModelMeta representing `spatial_ref_sys`.
func SpatialRefSysModel() *orm.ModelMeta {
	return &orm.ModelMeta{
		AppLabel:   "gis",
		ModelName:  "spatialrefsys",
		ObjectName: "SpatialRefSys",
		DBTable:    "spatial_ref_sys",
		Managed:    false,
		ManagedSet: true,
		Fields: []orm.Field{
			orm.NewIntegerField("srid", orm.WithPrimaryKey()),
			orm.NewCharField("auth_name", orm.WithMaxLength(256), orm.WithNull(), orm.WithBlank()),
			orm.NewIntegerField("auth_srid", orm.WithNull(), orm.WithBlank()),
			orm.NewCharField("srtext", orm.WithMaxLength(2048), orm.WithNull(), orm.WithBlank()),
			orm.NewCharField("proj4text", orm.WithMaxLength(2048), orm.WithNull(), orm.WithBlank()),
		},
	}
}
