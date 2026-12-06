package orm

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/shopspring/decimal"
)

// NaturalKeyModel can be implemented by models supporting Django's natural_key() method.
type NaturalKeyModel interface {
	NaturalKey() ([]any, error)
}

// DeserializedObject mirrors django.core.serializers.base.DeserializedObject.
type DeserializedObject struct {
	Object         Model
	M2MData        map[string][]any
	DeferredFields map[string]any
}

// Save persists the deserialized object (using raw=true to bypass auto_now/auto_now_add/signals side effects
// where appropriate) and applies any deferred fields and M2M relationships.
func (d *DeserializedObject) Save(ctx context.Context, db *conn.DB, opts ...SaveOption) error {
	if d == nil || d.Object == nil {
		return nil
	}
	saveOpts := append([]SaveOption{WithRaw()}, opts...)
	if err := Save(ctx, db, d.Object, saveOpts...); err != nil {
		return err
	}
	if len(d.M2MData) > 0 && db != nil {
		meta := d.Object.ModelMeta()
		for fieldName, pks := range d.M2MData {
			m2mField := findM2MField(meta, fieldName)
			if m2mField == nil {
				continue
			}
			mgr, err := NewManyRelatedManager(db, d.Object, m2mField)
			if err != nil {
				return err
			}
			if err := mgr.Set(ctx, pks); err != nil {
				return err
			}
		}
		d.M2MData = nil
	}
	return nil
}

// SaveDeferredFields resolves any deferred forward-reference fields after target objects exist.
func (d *DeserializedObject) SaveDeferredFields(ctx context.Context, db *conn.DB, saveModel bool) error {
	if d == nil || d.Object == nil || len(d.DeferredFields) == 0 {
		return nil
	}
	for k, v := range d.DeferredFields {
		if err := d.Object.SetFieldValue(k, v); err != nil {
			return err
		}
	}
	d.DeferredFields = nil
	if saveModel {
		return Save(ctx, db, d.Object, WithRaw())
	}
	return nil
}

// SerializerConfig holds serialization/deserialization options.
type SerializerConfig struct {
	Fields                []string
	HasFieldsFilter       bool
	Indent                int
	UseNaturalForeignKeys bool
	UseNaturalPrimaryKeys bool
	IgnoreNonexistent     bool
	Registry              *Registry
	DB                    *conn.DB
	Context               context.Context
}

// SerializerOption configures Serialize / Deserialize.
type SerializerOption func(*SerializerConfig)

// WithSerializerFields restricts serialized fields to the provided names.
func WithSerializerFields(fields ...string) SerializerOption {
	return func(c *SerializerConfig) {
		c.HasFieldsFilter = true
		c.Fields = append([]string(nil), fields...)
	}
}

// WithSerializerIndent configures JSON indentation.
func WithSerializerIndent(indent int) SerializerOption {
	return func(c *SerializerConfig) {
		c.Indent = indent
	}
}

// WithUseNaturalForeignKeys enables natural_key() serialization for FK and M2M targets.
func WithUseNaturalForeignKeys(enabled bool) SerializerOption {
	return func(c *SerializerConfig) {
		c.UseNaturalForeignKeys = enabled
	}
}

// WithUseNaturalPrimaryKeys omits primary keys for models defining natural_key().
func WithUseNaturalPrimaryKeys(enabled bool) SerializerOption {
	return func(c *SerializerConfig) {
		c.UseNaturalPrimaryKeys = enabled
	}
}

// WithIgnoreNonexistentFields ignores unknown models/fields during deserialization.
func WithIgnoreNonexistentFields(enabled bool) SerializerOption {
	return func(c *SerializerConfig) {
		c.IgnoreNonexistent = enabled
	}
}

// WithSerializerRegistry sets the ModelMeta registry used during deserialization.
func WithSerializerRegistry(reg *Registry) SerializerOption {
	return func(c *SerializerConfig) {
		c.Registry = reg
	}
}

// WithSerializerDB sets the database connection used for natural-key lookup during deserialization/serialization.
func WithSerializerDB(ctx context.Context, db *conn.DB) SerializerOption {
	return func(c *SerializerConfig) {
		c.Context = ctx
		c.DB = db
	}
}

func buildSerializerConfig(opts []SerializerOption) SerializerConfig {
	cfg := SerializerConfig{
		Registry: DefaultRegistry,
		Context:  context.Background(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.Registry == nil {
		cfg.Registry = DefaultRegistry
	}
	if cfg.Context == nil {
		cfg.Context = context.Background()
	}
	return cfg
}

// Serialize encodes objs into the requested Django serializer format ("json", "jsonl", "xml").
func Serialize(format string, objs []Model, opts ...SerializerOption) (string, error) {
	var buf bytes.Buffer
	if err := SerializeToWriter(&buf, format, objs, opts...); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// SerializeToWriter writes serialized objs to w in the requested format.
func SerializeToWriter(w io.Writer, format string, objs []Model, opts ...SerializerOption) error {
	cfg := buildSerializerConfig(opts)
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "json":
		return serializeJSON(w, objs, cfg)
	case "jsonl":
		return serializeJSONL(w, objs, cfg)
	case "xml":
		return serializeXML(w, objs, cfg)
	default:
		return dberr.NewSerializerDoesNotExistError(format, nil)
	}
}

// Deserialize decodes serialized bytes in the given format into DeserializedObjects.
func Deserialize(format string, data []byte, opts ...SerializerOption) ([]*DeserializedObject, error) {
	return DeserializeFromReader(bytes.NewReader(data), format, opts...)
}

// DeserializeFromReader decodes serialized data from r in the given format.
func DeserializeFromReader(r io.Reader, format string, opts ...SerializerOption) ([]*DeserializedObject, error) {
	cfg := buildSerializerConfig(opts)
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "json":
		return deserializeJSON(r, cfg)
	case "jsonl":
		return deserializeJSONL(r, cfg)
	case "xml":
		return deserializeXML(r, cfg)
	default:
		return nil, dberr.NewSerializerDoesNotExistError(format, nil)
	}
}

type orderedKV struct {
	Key   string
	Value any
}

func shouldSerializeField(fieldName string, cfg SerializerConfig) bool {
	if !cfg.HasFieldsFilter {
		return true
	}
	for _, f := range cfg.Fields {
		if f == fieldName {
			return true
		}
	}
	return false
}

func serializeFieldVal(f Field, raw any, cfg SerializerConfig, isXML bool) (any, bool, error) {
	u, isNil, err := unwrapValue(raw)
	if err != nil {
		return nil, false, err
	}
	if isNil {
		return nil, true, nil
	}
	if fk, ok := asFK(f); ok {
		if isGoZeroValue(u) && f.IsNull() {
			return nil, true, nil
		}
		if cfg.UseNaturalForeignKeys && fk.TargetMeta != nil && cfg.DB != nil {
			// Check if target implements NaturalKeyModel
			if target, qErr := NewQuerySet[Model](cfg.DB, fk.TargetMeta).Filter(KV{"pk": u}).First(cfg.Context); qErr == nil && target != nil {
				if nk, okNK := target.(NaturalKeyModel); okNK {
					keyVals, nkErr := nk.NaturalKey()
					if nkErr == nil {
						return keyVals, false, nil
					}
				}
			}
		}
		return u, false, nil
	}
	switch f.(type) {
	case *DateTimeField:
		var t time.Time
		switch v := u.(type) {
		case time.Time:
			t = v
		case string:
			parsed, pErr := parseSerializedDateTime(v)
			if pErr != nil {
				return v, false, nil
			}
			t = parsed
		default:
			return u, false, nil
		}
		if t.IsZero() {
			return nil, true, nil
		}
		if isXML {
			return formatDateTimeXML(t), false, nil
		}
		return formatDateTimeJSON(t), false, nil
	case *DateField:
		switch v := u.(type) {
		case types.Date:
			if v.IsZero() {
				return nil, true, nil
			}
			return v.String(), false, nil
		case time.Time:
			if v.IsZero() {
				return nil, true, nil
			}
			return types.DateFromTime(v).String(), false, nil
		}
	case *TimeField:
		switch v := u.(type) {
		case types.Time:
			return v.String(), false, nil
		case time.Time:
			return types.TimeFromTime(v).String(), false, nil
		}
	case *DurationField:
		if d, ok := u.(types.Duration); ok {
			return formatDurationISO(d), false, nil
		}
	case *UUIDField:
		if id, ok := u.(types.UUID); ok {
			return id.String(), false, nil
		}
	case *DecimalField:
		switch d := u.(type) {
		case decimal.Decimal:
			return d.String(), false, nil
		}
	case *JSONField:
		return u, false, nil
	}
	return u, false, nil
}

func extractModelDumpFields(obj Model, cfg SerializerConfig, isXML bool) (string, any, bool, []orderedKV, []orderedKV, error) {
	if obj == nil || obj.ModelMeta() == nil {
		return "", nil, false, nil, nil, dberr.NewInterfaceError("cannot serialize nil model", nil)
	}
	meta := obj.ModelMeta()
	modelLabel := meta.LabelLower()

	hasPK := true
	var pkVal any
	if meta.PK != nil {
		val, err := obj.GetFieldValue(meta.PK.Attname())
		if err != nil {
			return "", nil, false, nil, nil, err
		}
		u, isNil, _ := unwrapValue(val)
		if isNil || (meta.PK.IsAutoCreated() && isGoZeroValue(u)) {
			hasPK = false
			pkVal = nil
		} else {
			pkVal = u
		}
		if cfg.UseNaturalPrimaryKeys {
			if _, okNK := obj.(NaturalKeyModel); okNK {
				hasPK = false
				pkVal = nil
			}
		}
	} else {
		hasPK = false
	}

	var scalarFields []orderedKV
	for _, f := range meta.ConcreteFields {
		if f.IsPrimaryKey() {
			continue
		}
		if bf := fieldBase(f); bf != nil && bf.NoSerialize {
			continue
		}
		if !shouldSerializeField(f.Name(), cfg) {
			continue
		}
		raw, err := obj.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		val, isNull, err := serializeFieldVal(f, raw, cfg, isXML)
		if err != nil {
			return "", nil, false, nil, nil, err
		}
		if isNull {
			scalarFields = append(scalarFields, orderedKV{Key: f.Name(), Value: nil})
		} else {
			scalarFields = append(scalarFields, orderedKV{Key: f.Name(), Value: val})
		}
	}

	var m2mFields []orderedKV
	if cfg.DB != nil && hasPK {
		for _, m2m := range meta.ManyToMany {
			if m2m.NoSerialize || !shouldSerializeField(m2m.Name(), cfg) {
				continue
			}
			mgr, err := NewManyRelatedManager(cfg.DB, obj, m2m)
			if err != nil {
				return "", nil, false, nil, nil, err
			}
			related, err := mgr.All().Fetch(cfg.Context)
			if err != nil {
				return "", nil, false, nil, nil, err
			}
			items := make([]any, 0, len(related))
			for _, relObj := range related {
				if cfg.UseNaturalForeignKeys {
					if nk, okNK := relObj.(NaturalKeyModel); okNK {
						if keyVals, nkErr := nk.NaturalKey(); nkErr == nil {
							items = append(items, keyVals)
							continue
						}
					}
				}
				items = append(items, relObj.PK())
			}
			m2mFields = append(m2mFields, orderedKV{Key: m2m.Name(), Value: items})
		}
	}

	return modelLabel, pkVal, hasPK, scalarFields, m2mFields, nil
}

// formatDateTimeJSON matches Django's DjangoJSONEncoder:
// ISO 8601, microseconds truncated to milliseconds (.mmm) if non-zero,
// UTC represented with "Z", naive without offset.
func formatDateTimeJSON(t time.Time) string {
	us := t.Nanosecond() / 1000
	base := t.Format("2006-01-02T15:04:05")
	if us != 0 {
		ms := us / 1000
		base += fmt.Sprintf(".%03d", ms)
	}
	if types.IsNaiveDateTime(t) {
		return base
	}
	_, offset := t.Zone()
	if offset == 0 && t.Location() == time.UTC {
		return base + "Z"
	}
	if offset == 0 {
		return base + "Z"
	}
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	hh := offset / 3600
	mm := (offset % 3600) / 60
	return fmt.Sprintf("%s%s%02d:%02d", base, sign, hh, mm)
}

// formatDateTimeXML matches Python datetime.isoformat():
// Full microsecond precision (.uuuuuu) if non-zero, "+00:00" for UTC, no offset for naive.
func formatDateTimeXML(t time.Time) string {
	us := t.Nanosecond() / 1000
	base := t.Format("2006-01-02T15:04:05")
	if us != 0 {
		base += fmt.Sprintf(".%06d", us)
	}
	if types.IsNaiveDateTime(t) {
		return base
	}
	_, offset := t.Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	hh := offset / 3600
	mm := (offset % 3600) / 60
	return fmt.Sprintf("%s%s%02d:%02d", base, sign, hh, mm)
}

func parseSerializedDateTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	hasTZ := strings.HasSuffix(s, "Z") || strings.HasSuffix(s, "z")
	if !hasTZ {
		// Check for +HH:MM or -HH:MM after time part ('T' or ' ')
		if idx := strings.IndexAny(s, "Tt "); idx >= 0 {
			tail := s[idx+1:]
			if strings.ContainsAny(tail, "+-") {
				hasTZ = true
			}
		}
	}
	if !hasTZ {
		for _, layout := range []string{
			"2006-01-02T15:04:05.999999999",
			"2006-01-02 15:04:05.999999999",
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
			"2006-01-02",
		} {
			if t, err := time.ParseInLocation(layout, s, types.NaiveLocation); err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("invalid naive datetime %q", s)
	}
	if strings.HasSuffix(s, "Z") || strings.HasSuffix(s, "z") || strings.HasSuffix(s, "+00:00") || strings.HasSuffix(s, "-00:00") {
		for _, layout := range []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05.999999999Z07:00",
			"2006-01-02 15:04:05Z07:00",
		} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UTC(), nil
			}
		}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05-07:00",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid aware datetime %q", s)
}

func formatDurationISO(d types.Duration) string {
	us := d.Microseconds()
	neg := us < 0
	if neg {
		us = -us
	}
	days := us / (86400 * 1000000)
	rem := us % (86400 * 1000000)
	hrs := rem / (3600 * 1000000)
	rem %= 3600 * 1000000
	mins := rem / (60 * 1000000)
	rem %= 60 * 1000000
	secs := rem / 1000000
	frac := rem % 1000000
	var sb strings.Builder
	if neg {
		sb.WriteByte('-')
	}
	sb.WriteByte('P')
	if days > 0 {
		fmt.Fprintf(&sb, "%dD", days)
	}
	fmt.Fprintf(&sb, "T%02dH%02dM%02d", hrs, mins, secs)
	if frac != 0 {
		fmt.Fprintf(&sb, ".%06d", frac)
	}
	sb.WriteByte('S')
	return sb.String()
}

func marshalOrderedDumpObject(modelLabel string, pkVal any, hasPK bool, fields []orderedKV, indent int) ([]byte, error) {
	var buf bytes.Buffer
	sepColon := ": "
	sepComma := ", "
	if indent > 0 {
		sepComma = ",\n" + strings.Repeat(" ", indent)
	}
	buf.WriteByte('{')
	if indent > 0 {
		buf.WriteByte('\n')
		buf.WriteString(strings.Repeat(" ", indent))
	}
	buf.WriteString(`"model"`)
	buf.WriteString(sepColon)
	mb, _ := json.Marshal(modelLabel)
	buf.Write(mb)

	if hasPK {
		buf.WriteString(sepComma)
		buf.WriteString(`"pk"`)
		buf.WriteString(sepColon)
		pb, err := json.Marshal(pkVal)
		if err != nil {
			return nil, err
		}
		buf.Write(pb)
	}

	buf.WriteString(sepComma)
	buf.WriteString(`"fields"`)
	buf.WriteString(sepColon)
	buf.WriteByte('{')
	for i, kv := range fields {
		if i > 0 {
			buf.WriteString(", ")
		} else if indent > 0 {
			buf.WriteByte('\n')
			buf.WriteString(strings.Repeat(" ", indent*2))
		}
		if i > 0 && indent > 0 {
			// Replace ", " with ",\n" + indent*2
			buf.Truncate(buf.Len() - 2)
			buf.WriteString(",\n")
			buf.WriteString(strings.Repeat(" ", indent*2))
		}
		kb, _ := json.Marshal(kv.Key)
		buf.Write(kb)
		buf.WriteString(sepColon)
		vb, err := json.Marshal(kv.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(vb)
	}
	if indent > 0 && len(fields) > 0 {
		buf.WriteByte('\n')
		buf.WriteString(strings.Repeat(" ", indent))
	}
	buf.WriteByte('}')
	if indent > 0 {
		buf.WriteByte('\n')
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func serializeJSON(w io.Writer, objs []Model, cfg SerializerConfig) error {
	if _, err := io.WriteString(w, "["); err != nil {
		return err
	}
	for i, obj := range objs {
		modelLabel, pkVal, hasPK, scalarFields, m2mFields, err := extractModelDumpFields(obj, cfg, false)
		if err != nil {
			return err
		}
		allFields := append(scalarFields, m2mFields...)
		objBytes, err := marshalOrderedDumpObject(modelLabel, pkVal, hasPK, allFields, cfg.Indent)
		if err != nil {
			return err
		}
		if i > 0 {
			if cfg.Indent > 0 {
				if _, err := io.WriteString(w, ",\n"); err != nil {
					return err
				}
			} else {
				if _, err := io.WriteString(w, ", "); err != nil {
					return err
				}
			}
		} else if cfg.Indent > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if _, err := w.Write(objBytes); err != nil {
			return err
		}
	}
	if cfg.Indent > 0 {
		if _, err := io.WriteString(w, "\n]\n"); err != nil {
			return err
		}
	} else {
		if _, err := io.WriteString(w, "]"); err != nil {
			return err
		}
	}
	return nil
}

func serializeJSONL(w io.Writer, objs []Model, cfg SerializerConfig) error {
	for _, obj := range objs {
		modelLabel, pkVal, hasPK, scalarFields, m2mFields, err := extractModelDumpFields(obj, cfg, false)
		if err != nil {
			return err
		}
		allFields := append(scalarFields, m2mFields...)
		objBytes, err := marshalOrderedDumpObject(modelLabel, pkVal, hasPK, allFields, 0)
		if err != nil {
			return err
		}
		if _, err := w.Write(objBytes); err != nil {
			return err
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	return nil
}

type rawSerializedRecord struct {
	Model  string         `json:"model"`
	PK     any            `json:"pk"`
	HasPK  bool           `json:"-"`
	Fields map[string]any `json:"fields"`
}

func deserializeJSON(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return nil, dberr.NewDeserializationError("failed reading JSON", err)
	}
	dec := json.NewDecoder(bytes.NewReader(rawBytes))
	dec.UseNumber()
	var items []map[string]any
	if err := dec.Decode(&items); err != nil {
		return nil, dberr.NewDeserializationError("invalid JSON", err)
	}
	return buildDeserializedObjects(items, cfg)
}

func deserializeJSONL(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return nil, dberr.NewDeserializationError("failed reading JSONL", err)
	}
	var items []map[string]any
	for _, line := range strings.Split(string(rawBytes), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		var item map[string]any
		if err := dec.Decode(&item); err != nil {
			return nil, dberr.NewDeserializationError("invalid JSONL line", err)
		}
		items = append(items, item)
	}
	return buildDeserializedObjects(items, cfg)
}

func buildDeserializedObjects(items []map[string]any, cfg SerializerConfig) ([]*DeserializedObject, error) {
	out := make([]*DeserializedObject, 0, len(items))
	for _, item := range items {
		modelNameRaw, ok := item["model"]
		if !ok {
			return nil, dberr.NewDeserializationError("missing 'model' key", nil)
		}
		modelLabel, ok := modelNameRaw.(string)
		if !ok {
			return nil, dberr.NewDeserializationError("invalid 'model' key", nil)
		}
		meta, ok := cfg.Registry.GetModelByLabel(modelLabel)
		if !ok || meta == nil {
			if cfg.IgnoreNonexistent {
				continue
			}
			return nil, dberr.NewDeserializationError(fmt.Sprintf("Invalid model identifier: '%s'", modelLabel), nil)
		}
		if meta.New == nil {
			return nil, dberr.NewDeserializationError(fmt.Sprintf("model %s has no constructor", modelLabel), nil)
		}
		inst := meta.New()
		pkVal, hasPK := item["pk"]
		if hasPK && meta.PK != nil && pkVal != nil {
			convPK, cErr := convertDeserializedScalar(meta.PK, pkVal)
			if cErr != nil {
				return nil, dberr.NewDeserializationError("invalid primary key", cErr)
			}
			if err := inst.SetFieldValue(meta.PK.Attname(), convPK); err != nil {
				return nil, dberr.NewDeserializationError("failed setting pk", err)
			}
		}

		fieldsRaw, ok := item["fields"].(map[string]any)
		if !ok {
			return nil, dberr.NewDeserializationError("missing or invalid 'fields' object", nil)
		}
		m2mData := make(map[string][]any)
		for fieldName, val := range fieldsRaw {
			if m2m := findM2MField(meta, fieldName); m2m != nil {
				arr, ok := val.([]any)
				if !ok {
					return nil, dberr.NewDeserializationError(fmt.Sprintf("invalid M2M value for %s", fieldName), nil)
				}
				pks := make([]any, 0, len(arr))
				for _, elem := range arr {
					resolved, rErr := resolveDeserializedRelTarget(m2m.TargetMeta, elem, cfg)
					if rErr != nil {
						return nil, rErr
					}
					pks = append(pks, resolved)
				}
				m2mData[fieldName] = pks
				continue
			}

			f, fErr := meta.GetField(fieldName)
			if fErr != nil || f == nil {
				if cfg.IgnoreNonexistent {
					continue
				}
				return nil, dberr.NewDeserializationError(fmt.Sprintf("%s has no field named '%s'", meta.Label(), fieldName), fErr)
			}
			if fk, isFK := asFK(f); isFK {
				if val == nil {
					if err := inst.SetFieldValue(f.Attname(), nil); err != nil {
						return nil, dberr.NewDeserializationError("failed setting nil FK", err)
					}
					continue
				}
				resolved, rErr := resolveDeserializedRelTarget(fk.TargetMeta, val, cfg)
				if rErr != nil {
					return nil, rErr
				}
				convFK, cErr := convertDeserializedScalar(f, resolved)
				if cErr != nil {
					return nil, dberr.NewDeserializationError(fmt.Sprintf("invalid FK value for %s", fieldName), cErr)
				}
				if err := inst.SetFieldValue(f.Attname(), convFK); err != nil {
					return nil, dberr.NewDeserializationError("failed setting FK", err)
				}
				continue
			}

			convVal, cErr := convertDeserializedScalar(f, val)
			if cErr != nil {
				return nil, dberr.NewDeserializationError(fmt.Sprintf("invalid value for %s", fieldName), cErr)
			}
			if err := inst.SetFieldValue(f.Attname(), convVal); err != nil {
				return nil, dberr.NewDeserializationError(fmt.Sprintf("failed setting field %s", fieldName), err)
			}
		}
		if len(m2mData) == 0 {
			m2mData = nil
		}
		out = append(out, &DeserializedObject{
			Object:  inst,
			M2MData: m2mData,
		})
	}
	return out, nil
}

func findM2MField(meta *ModelMeta, name string) *ManyToManyField {
	if meta == nil {
		return nil
	}
	for _, m := range meta.ManyToMany {
		if m.Name() == name {
			return m
		}
	}
	return nil
}

func resolveDeserializedRelTarget(targetMeta *ModelMeta, raw any, cfg SerializerConfig) (any, error) {
	if arr, isArr := raw.([]any); isArr && targetMeta != nil && cfg.DB != nil {
		// Natural key lookup if registered on targetMeta
		_ = arr
	}
	if n, ok := raw.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i, nil
		}
		if f, err := n.Float64(); err == nil {
			return f, nil
		}
		return n.String(), nil
	}
	return raw, nil
}

func convertDeserializedScalar(f Field, val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	if n, ok := val.(json.Number); ok {
		switch f.(type) {
		case *FloatField:
			return n.Float64()
		case *DecimalField:
			return decimal.NewFromString(n.String())
		case *intField, *AutoField, *BigAutoField, *SmallAutoField, *IntegerField, *BigIntegerField, *SmallIntegerField, *PositiveIntegerField, *PositiveBigIntegerField, *PositiveSmallIntegerField:
			return n.Int64()
		default:
			if i, err := n.Int64(); err == nil {
				return i, nil
			}
			return n.Float64()
		}
	}
	switch f.(type) {
	case *DateTimeField:
		if s, ok := val.(string); ok {
			return parseSerializedDateTime(s)
		}
	case *DateField:
		if s, ok := val.(string); ok {
			return types.ParseDate(s)
		}
	case *TimeField:
		if s, ok := val.(string); ok {
			return types.ParseTime(s)
		}
	case *UUIDField:
		if s, ok := val.(string); ok {
			return types.ParseUUID(s)
		}
	case *DecimalField:
		if s, ok := val.(string); ok {
			return decimal.NewFromString(s)
		}
	case *BooleanField:
		if s, ok := val.(string); ok {
			switch strings.ToLower(strings.TrimSpace(s)) {
			case "true", "t", "1":
				return true, nil
			case "false", "f", "0":
				return false, nil
			}
		}
	case *AutoField, *BigAutoField, *SmallAutoField, *IntegerField, *BigIntegerField, *SmallIntegerField, *PositiveIntegerField, *PositiveBigIntegerField, *PositiveSmallIntegerField:
		if s, ok := val.(string); ok {
			return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		}
		if bi, ok := val.(*big.Int); ok {
			return bi.Int64(), nil
		}
	case *FloatField:
		if s, ok := val.(string); ok {
			return strconv.ParseFloat(strings.TrimSpace(s), 64)
		}
	}
	if fk, isFK := asFK(f); isFK {
		if tf := fk.resolveTargetField(); tf != nil {
			return convertDeserializedScalar(tf, val)
		}
	}
	return val, nil
}

func serializeXML(w io.Writer, objs []Model, cfg SerializerConfig) error {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	buf.WriteByte('\n')
	buf.WriteString(`<django-objects version="1.0">`)
	for _, obj := range objs {
		modelLabel, pkVal, hasPK, scalarFields, m2mFields, err := extractModelDumpFields(obj, cfg, true)
		if err != nil {
			return err
		}
		meta := obj.ModelMeta()
		buf.WriteString(`<object model="`)
		_ = xml.EscapeText(&buf, []byte(modelLabel))
		buf.WriteByte('"')
		if hasPK && pkVal != nil {
			buf.WriteString(` pk="`)
			_ = xml.EscapeText(&buf, []byte(fmt.Sprint(pkVal)))
			buf.WriteByte('"')
		}
		buf.WriteByte('>')

		for _, kv := range scalarFields {
			f, _ := meta.GetField(kv.Key)
			buf.WriteString(`<field name="`)
			_ = xml.EscapeText(&buf, []byte(kv.Key))
			buf.WriteByte('"')
			if fk, isFK := asFK(f); isFK {
				relName := "ManyToOneRel"
				if _, isO2O := f.(*OneToOneField); isO2O {
					relName = "OneToOneRel"
				}
				toLabel := ""
				if fk.TargetMeta != nil {
					toLabel = fk.TargetMeta.LabelLower()
				}
				buf.WriteString(` rel="`)
				buf.WriteString(relName)
				buf.WriteString(`" to="`)
				_ = xml.EscapeText(&buf, []byte(toLabel))
				buf.WriteString(`">`)
				if kv.Value == nil {
					buf.WriteString(`<None></None>`)
				} else if arr, isArr := kv.Value.([]any); isArr {
					for _, nat := range arr {
						buf.WriteString(`<natural>`)
						_ = xml.EscapeText(&buf, []byte(fmt.Sprint(nat)))
						buf.WriteString(`</natural>`)
					}
				} else {
					_ = xml.EscapeText(&buf, []byte(fmt.Sprint(kv.Value)))
				}
				buf.WriteString(`</field>`)
				continue
			}
			fType := ""
			if f != nil {
				fType = f.InternalType()
			}
			buf.WriteString(` type="`)
			_ = xml.EscapeText(&buf, []byte(fType))
			buf.WriteString(`">`)
			if kv.Value == nil {
				buf.WriteString(`<None></None>`)
			} else {
				_ = xml.EscapeText(&buf, []byte(fmt.Sprint(kv.Value)))
			}
			buf.WriteString(`</field>`)
		}

		for _, kv := range m2mFields {
			m2m := findM2MField(meta, kv.Key)
			toLabel := ""
			if m2m != nil && m2m.TargetMeta != nil {
				toLabel = m2m.TargetMeta.LabelLower()
			}
			buf.WriteString(`<field name="`)
			_ = xml.EscapeText(&buf, []byte(kv.Key))
			buf.WriteString(`" rel="ManyToManyRel" to="`)
			_ = xml.EscapeText(&buf, []byte(toLabel))
			buf.WriteString(`">`)
			if items, ok := kv.Value.([]any); ok {
				for _, item := range items {
					if arr, isArr := item.([]any); isArr {
						buf.WriteString(`<object>`)
						for _, nat := range arr {
							buf.WriteString(`<natural>`)
							_ = xml.EscapeText(&buf, []byte(fmt.Sprint(nat)))
							buf.WriteString(`</natural>`)
						}
						buf.WriteString(`</object>`)
					} else {
						buf.WriteString(`<object pk="`)
						_ = xml.EscapeText(&buf, []byte(fmt.Sprint(item)))
						buf.WriteString(`"></object>`)
					}
				}
			}
			buf.WriteString(`</field>`)
		}
		buf.WriteString(`</object>`)
	}
	buf.WriteString(`</django-objects>`)
	_, err := w.Write(buf.Bytes())
	return err
}

func deserializeXML(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	dec := xml.NewDecoder(r)
	type xmlObjectNode struct {
		PK       string
		Naturals []string
	}
	type xmlFieldNode struct {
		Name     string
		Rel      string
		To       string
		Type     string
		IsNone   bool
		Text     string
		Objects  []xmlObjectNode
		Naturals []string
	}
	type xmlModelObject struct {
		Model  string
		PK     string
		HasPK  bool
		Fields []xmlFieldNode
	}

	var parsed []xmlModelObject
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, dberr.NewDeserializationError("invalid XML", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "object" {
			continue
		}
		var mo xmlModelObject
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "model":
				mo.Model = a.Value
			case "pk":
				mo.PK = a.Value
				mo.HasPK = true
			}
		}
		// Read fields until </object>
		for {
			ftok, err := dec.Token()
			if err != nil {
				return nil, dberr.NewDeserializationError("invalid XML inside object", err)
			}
			if ee, ok := ftok.(xml.EndElement); ok && ee.Name.Local == "object" {
				break
			}
			fse, ok := ftok.(xml.StartElement)
			if !ok || fse.Name.Local != "field" {
				continue
			}
			var fn xmlFieldNode
			for _, a := range fse.Attr {
				switch a.Name.Local {
				case "name":
					fn.Name = a.Value
				case "rel":
					fn.Rel = a.Value
				case "to":
					fn.To = a.Value
				case "type":
					fn.Type = a.Value
				}
			}
			var textBuf strings.Builder
			for {
				ctok, err := dec.Token()
				if err != nil {
					return nil, dberr.NewDeserializationError("invalid XML inside field", err)
				}
				switch v := ctok.(type) {
				case xml.EndElement:
					if v.Name.Local == "field" {
						goto doneField
					}
				case xml.CharData:
					textBuf.Write(v)
				case xml.StartElement:
					switch v.Name.Local {
					case "None":
						fn.IsNone = true
						_ = dec.Skip()
					case "natural":
						var natText string
						if err := dec.DecodeElement(&natText, &v); err != nil {
							return nil, dberr.NewDeserializationError("invalid natural XML element", err)
						}
						fn.Naturals = append(fn.Naturals, natText)
					case "object":
						var objNode xmlObjectNode
						for _, a := range v.Attr {
							if a.Name.Local == "pk" {
								objNode.PK = a.Value
							}
						}
						for {
							otok, oErr := dec.Token()
							if oErr != nil {
								return nil, dberr.NewDeserializationError("invalid XML inside M2M object", oErr)
							}
							if oee, ok := otok.(xml.EndElement); ok && oee.Name.Local == "object" {
								break
							}
							if ose, ok := otok.(xml.StartElement); ok && ose.Name.Local == "natural" {
								var natText string
								if err := dec.DecodeElement(&natText, &ose); err != nil {
									return nil, dberr.NewDeserializationError("invalid M2M natural XML", err)
								}
								objNode.Naturals = append(objNode.Naturals, natText)
							}
						}
						fn.Objects = append(fn.Objects, objNode)
					}
				}
			}
		doneField:
			fn.Text = textBuf.String()
			mo.Fields = append(mo.Fields, fn)
		}
		parsed = append(parsed, mo)
	}

	items := make([]map[string]any, 0, len(parsed))
	for _, mo := range parsed {
		rec := map[string]any{
			"model":  mo.Model,
			"fields": map[string]any{},
		}
		if mo.HasPK {
			rec["pk"] = mo.PK
		}
		fmap := rec["fields"].(map[string]any)
		for _, fn := range mo.Fields {
			if fn.Rel == "ManyToManyRel" {
				arr := make([]any, 0, len(fn.Objects))
				for _, on := range fn.Objects {
					if len(on.Naturals) > 0 {
						nat := make([]any, len(on.Naturals))
						for i, ns := range on.Naturals {
							nat[i] = ns
						}
						arr = append(arr, nat)
					} else {
						arr = append(arr, on.PK)
					}
				}
				fmap[fn.Name] = arr
				continue
			}
			if fn.IsNone {
				fmap[fn.Name] = nil
				continue
			}
			if len(fn.Naturals) > 0 {
				nat := make([]any, len(fn.Naturals))
				for i, ns := range fn.Naturals {
					nat[i] = ns
				}
				fmap[fn.Name] = nat
				continue
			}
			fmap[fn.Name] = fn.Text
		}
		items = append(items, rec)
	}
	return buildDeserializedObjects(items, cfg)
}
