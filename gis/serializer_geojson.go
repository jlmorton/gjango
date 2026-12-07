package gis

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/jlmorton/gjango/orm"
)

func init() {
	orm.RegisterSerializer("geojson", geoJSONSerializer{})
}

type geoJSONSerializer struct{}

func (s geoJSONSerializer) Format() string { return "geojson" }
func (s geoJSONSerializer) IsPublic() bool { return true }

func (s geoJSONSerializer) SerializeToWriter(w io.Writer, objs []orm.Model, cfg orm.SerializerConfig) error {
	srid := 4326
	if v, ok := cfg.Extra["srid"].(int); ok && v > 0 {
		srid = v
	}
	geomField, _ := cfg.Extra["geometry_field"].(string)
	idField, _ := cfg.Extra["id_field"].(string)

	var fieldsFilter map[string]bool
	if cfg.HasFieldsFilter {
		fieldsFilter = map[string]bool{}
		for _, f := range cfg.Fields {
			fieldsFilter[f] = true
		}
	}

	features := make([]map[string]any, 0, len(objs))
	for _, obj := range objs {
		meta := obj.ModelMeta()
		if meta == nil {
			continue
		}
		targetGeomField := geomField
		var geomObj *GEOSGeometry
		props := map[string]any{}

		for _, f := range meta.LocalConcreteFields {
			name := f.Name()
			if f.IsPrimaryKey() && idField == "" {
				continue
			}
			val, _ := obj.GetFieldValue(f.Attname())
			if sf, isSF := f.(SpatialField); isSF {
				if targetGeomField == "" || name == targetGeomField {
					if targetGeomField == "" {
						targetGeomField = name
					}
					switch g := val.(type) {
					case *GEOSGeometry:
						geomObj = g
					case string:
						if g != "" {
							geomObj, _ = NewGEOSGeometry(g, WithGEOSSRID(sf.SRID()))
						}
					}
					continue
				}
				// Secondary geometry fields excluded unless serialized normally? Django excludes extra geometry fields in GeoJSON or includes string.
				continue
			}
			if fieldsFilter != nil && !fieldsFilter[name] {
				continue
			}
			if val == nil {
				props[name] = nil
			} else {
				props[name] = val
			}
		}

		var geomMap any
		if geomObj != nil {
			g := geomObj
			if srid > 0 && g.HasSRID() && g.SRID() != srid {
				if tr, err := g.Transform(srid, true); err == nil {
					g = tr
				}
			}
			var tmp map[string]any
			if err := json.Unmarshal([]byte(g.GeoJSON()), &tmp); err == nil {
				geomMap = tmp
			}
		}

		var fid any
		if idField != "" {
			fid, _ = obj.GetFieldValue(idField)
		} else {
			fid = obj.PK()
		}

		feat := map[string]any{
			"type":       "Feature",
			"geometry":   geomMap,
			"properties": props,
		}
		if fid != nil {
			feat["id"] = fid
		}
		features = append(features, feat)
	}

	root := map[string]any{
		"type": "FeatureCollection",
		"crs": map[string]any{
			"type": "name",
			"properties": map[string]any{
				"name": fmt.Sprintf("EPSG:%d", srid),
			},
		},
		"features": features,
	}

	enc := json.NewEncoder(w)
	if cfg.Indent > 0 {
		prefix := ""
		indent := ""
		for i := 0; i < cfg.Indent; i++ {
			indent += " "
		}
		enc.SetIndent(prefix, indent)
	}
	return enc.Encode(root)
}

func (s geoJSONSerializer) DeserializeFromReader(r io.Reader, cfg orm.SerializerConfig) ([]*orm.DeserializedObject, error) {
	return nil, fmt.Errorf("SerializerDoesNotExist: GeoJSON does not support deserialization")
}
