package orm

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/shopspring/decimal"
)

// ErrDTDForbidden is returned when XML input contains a DOCTYPE declaration.
var ErrDTDForbidden = errors.New("DTDForbidden: XML DTDs are not permitted")

// NaturalKeyModel can be implemented by models supporting Django's natural_key() method.
type NaturalKeyModel interface {
	NaturalKey() ([]any, error)
}

// NaturalKeyDBModel can be implemented by models whose natural_key() needs DB access (e.g. via FK).
type NaturalKeyDBModel interface {
	NaturalKeyWithDB(ctx context.Context, db *conn.DB) ([]any, error)
}

func callNaturalKey(obj Model, ctx context.Context, db *conn.DB) ([]any, bool, error) {
	if obj == nil {
		return nil, false, nil
	}
	if nkDB, ok := obj.(NaturalKeyDBModel); ok {
		vals, err := nkDB.NaturalKeyWithDB(ctx, db)
		return vals, true, err
	}
	if nk, ok := obj.(NaturalKeyModel); ok {
		vals, err := nk.NaturalKey()
		return vals, true, err
	}
	return nil, false, nil
}

// SerializerImpl defines an abstract serializer/deserializer implementation registered by format name.
type SerializerImpl interface {
	Format() string
	IsPublic() bool
	SerializeToWriter(w io.Writer, objs []Model, cfg SerializerConfig) error
	DeserializeFromReader(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error)
}

type StreamDeserializer interface {
	DeserializeStreamFromReader(r io.Reader, cfg SerializerConfig, onObj func(*DeserializedObject) error) error
}

type funcSerializer struct {
	format      string
	public      bool
	ser         func(w io.Writer, objs []Model, cfg SerializerConfig) error
	deser       func(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error)
	streamDeser func(r io.Reader, cfg SerializerConfig, onObj func(*DeserializedObject) error) error
}

func (f *funcSerializer) Format() string { return f.format }
func (f *funcSerializer) IsPublic() bool { return f.public }
func (f *funcSerializer) SerializeToWriter(w io.Writer, objs []Model, cfg SerializerConfig) error {
	if f.ser == nil {
		return dberr.NewSerializerDoesNotExistError(f.format, nil)
	}
	return f.ser(w, objs, cfg)
}
func (f *funcSerializer) DeserializeFromReader(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	if f.deser == nil {
		return nil, dberr.NewSerializerDoesNotExistError(f.format, nil)
	}
	return f.deser(r, cfg)
}
func (f *funcSerializer) DeserializeStreamFromReader(r io.Reader, cfg SerializerConfig, onObj func(*DeserializedObject) error) error {
	if f.streamDeser != nil {
		return f.streamDeser(r, cfg, onObj)
	}
	objs, err := f.DeserializeFromReader(r, cfg)
	if err != nil {
		return err
	}
	for _, obj := range objs {
		if err := onObj(obj); err != nil {
			return err
		}
	}
	return nil
}

// NewFuncSerializer wraps serialize/deserialize functions as a SerializerImpl.
func NewFuncSerializer(
	format string,
	public bool,
	ser func(w io.Writer, objs []Model, cfg SerializerConfig) error,
	deser func(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error),
) SerializerImpl {
	return &funcSerializer{
		format: format,
		public: public,
		ser:    ser,
		deser:  deser,
	}
}

var (
	serializerMu       sync.RWMutex
	serializerRegistry = map[string]SerializerImpl{}
)

func init() {
	registerBuiltinSerializers()
}

func registerBuiltinSerializers() {
	serializerRegistry["json"] = &funcSerializer{format: "json", public: true, ser: serializeJSON, deser: deserializeJSON, streamDeser: deserializeJSONStream}
	serializerRegistry["jsonl"] = &funcSerializer{format: "jsonl", public: true, ser: serializeJSONL, deser: deserializeJSONL, streamDeser: deserializeJSONLStream}
	serializerRegistry["xml"] = &funcSerializer{format: "xml", public: true, ser: serializeXML, deser: deserializeXML, streamDeser: deserializeXMLStream}
	serializerRegistry["python"] = NewFuncSerializer("python", false, nil, nil)
}

// RegisterSerializer registers a SerializerImpl for format.
func RegisterSerializer(format string, impl SerializerImpl) {
	serializerMu.Lock()
	defer serializerMu.Unlock()
	serializerRegistry[strings.ToLower(strings.TrimSpace(format))] = impl
}

// UnregisterSerializer removes a registered serializer format, returning SerializerDoesNotExistError if absent.
func UnregisterSerializer(format string) error {
	key := strings.ToLower(strings.TrimSpace(format))
	serializerMu.Lock()
	defer serializerMu.Unlock()
	if _, ok := serializerRegistry[key]; !ok {
		return dberr.NewSerializerDoesNotExistError(format, nil)
	}
	delete(serializerRegistry, key)
	return nil
}

// GetSerializer returns the registered SerializerImpl for format or SerializerDoesNotExistError.
func GetSerializer(format string) (SerializerImpl, error) {
	key := strings.ToLower(strings.TrimSpace(format))
	serializerMu.RLock()
	defer serializerMu.RUnlock()
	impl, ok := serializerRegistry[key]
	if !ok || impl == nil {
		return nil, dberr.NewSerializerDoesNotExistError(format, nil)
	}
	return impl, nil
}

// GetDeserializer returns the registered deserializer for format or SerializerDoesNotExistError.
func GetDeserializer(format string) (SerializerImpl, error) {
	return GetSerializer(format)
}

// GetSerializerFormats returns all registered serializer format names (including internal ones).
func GetSerializerFormats() []string {
	serializerMu.RLock()
	defer serializerMu.RUnlock()
	out := make([]string, 0, len(serializerRegistry))
	for k := range serializerRegistry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// GetPublicSerializerFormats returns public serializer format names.
func GetPublicSerializerFormats() []string {
	serializerMu.RLock()
	defer serializerMu.RUnlock()
	out := make([]string, 0, len(serializerRegistry))
	for k, impl := range serializerRegistry {
		if impl != nil && impl.IsPublic() {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// ResetBuiltinSerializers restores the default built-in serializer registry (for test cleanup).
func ResetBuiltinSerializers() {
	serializerMu.Lock()
	defer serializerMu.Unlock()
	serializerRegistry = map[string]SerializerImpl{}
	registerBuiltinSerializers()
}

// DeserializedObject mirrors django.core.serializers.base.DeserializedObject.
type DeserializedObject struct {
	Object         Model
	M2MData        map[string][]any
	DeferredFields map[string]any
	RawFields      map[string]any
	Registry       *Registry
}

// String implements fmt.Stringer matching Django's "<DeserializedObject: app.Model(pk=...)>".
func (d *DeserializedObject) String() string {
	if d == nil || d.Object == nil || d.Object.ModelMeta() == nil {
		return "<DeserializedObject: nil>"
	}
	return fmt.Sprintf("<DeserializedObject: %s(pk=%v)>", d.Object.ModelMeta().Label(), d.Object.PK())
}

// Save persists the deserialized object (using raw=true to bypass auto_now/auto_now_add/signals side effects
// where appropriate) and applies any non-deferred M2M relationships.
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
	meta := d.Object.ModelMeta()
	cfg := SerializerConfig{Registry: d.Registry, DB: db, Context: ctx}
	saveScalar := false
	for k, rawVal := range d.DeferredFields {
		if m2m := findM2MField(meta, k); m2m != nil {
			arr, ok := rawVal.([]any)
			if !ok {
				continue
			}
			pks := make([]any, 0, len(arr))
			for _, elem := range arr {
				resolved, rErr := resolveDeserializedRelTarget(m2m.TargetMeta, elem, cfg)
				if rErr != nil {
					return rErr
				}
				if m2m.TargetMeta != nil && m2m.TargetMeta.PK != nil {
					conv, cErr := convertDeserializedScalar(m2m.TargetMeta.PK, resolved)
					if cErr != nil {
						return cErr
					}
					resolved = conv
				}
				pks = append(pks, resolved)
			}
			mgr, err := NewManyRelatedManager(db, d.Object, m2m)
			if err != nil {
				return err
			}
			if err := mgr.Set(ctx, pks); err != nil {
				return err
			}
			continue
		}
		if f, fErr := meta.GetField(k); fErr == nil && f != nil {
			if fk, isFK := asFK(f); isFK {
				resolved, rErr := resolveDeserializedRelTarget(fk.TargetMeta, rawVal, cfg)
				if rErr != nil {
					return rErr
				}
				convFK, cErr := convertDeserializedScalar(f, resolved)
				if cErr != nil {
					return cErr
				}
				if err := d.Object.SetFieldValue(f.Attname(), convFK); err != nil {
					return err
				}
				saveScalar = true
				continue
			}
		}
		if err := d.Object.SetFieldValue(k, rawVal); err != nil {
			return err
		}
		saveScalar = true
	}
	d.DeferredFields = nil
	if saveModel && saveScalar {
		return Save(ctx, db, d.Object, WithRaw())
	}
	return nil
}

// SerializerConfig holds serialization/deserialization options.
type SerializerConfig struct {
	Fields                  []string
	HasFieldsFilter         bool
	Indent                  int
	UseNaturalForeignKeys   bool
	UseNaturalPrimaryKeys   bool
	IgnoreNonexistent       bool
	HandleForwardReferences bool
	ProgressOutput          io.Writer
	ObjectCount             int
	Registry                *Registry
	DB                      *conn.DB
	Context                 context.Context
	Extra                   map[string]any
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

// WithSerializerIndent configures JSON/XML indentation.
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

// WithHandleForwardReferences defers unresolved FK/M2M natural keys during deserialization.
func WithHandleForwardReferences(enabled bool) SerializerOption {
	return func(c *SerializerConfig) {
		c.HandleForwardReferences = enabled
	}
}

// WithSerializerProgressOutput configures progress bar output during serialization.
func WithSerializerProgressOutput(w io.Writer, objectCount int) SerializerOption {
	return func(c *SerializerConfig) {
		c.ProgressOutput = w
		c.ObjectCount = objectCount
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

// WithSerializerExtra sets an arbitrary serializer option key/value (e.g. geojson options).
func WithSerializerExtra(key string, val any) SerializerOption {
	return func(c *SerializerConfig) {
		if c.Extra == nil {
			c.Extra = make(map[string]any)
		}
		c.Extra[key] = val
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

// ProgressBar writes Django-compatible 50-dot serialization progress output.
type ProgressBar struct {
	output     io.Writer
	totalCount int
	prevDone   int
}

const progressBarWidth = 50

func newProgressBar(output io.Writer, totalCount int) *ProgressBar {
	return &ProgressBar{output: output, totalCount: totalCount}
}

func (p *ProgressBar) Update(count int) {
	if p == nil || p.output == nil {
		return
	}
	if count == 0 && p.totalCount > 0 {
		return
	}
	perc := 0
	if p.totalCount > 0 {
		perc = count * 100 / p.totalCount
		if perc > 100 {
			perc = 100
		}
	} else {
		perc = 100
	}
	done := perc * progressBarWidth / 100
	if p.prevDone == 0 && count <= 1 {
		_, _ = io.WriteString(p.output, "\n    [")
	}
	if done > p.prevDone {
		_, _ = io.WriteString(p.output, strings.Repeat(".", done-p.prevDone))
		p.prevDone = done
	}
	if count >= p.totalCount {
		if p.prevDone < progressBarWidth {
			_, _ = io.WriteString(p.output, strings.Repeat(".", progressBarWidth-p.prevDone))
		}
		_, _ = io.WriteString(p.output, "]\n")
	}
}

// Serialize encodes objs into the requested Django serializer format ("json", "jsonl", "xml", or custom).
func Serialize(format string, objs []Model, opts ...SerializerOption) (string, error) {
	var buf bytes.Buffer
	if err := SerializeToWriter(&buf, format, objs, opts...); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// SerializeToWriter writes serialized objs to w in the requested format.
func SerializeToWriter(w io.Writer, format string, objs []Model, opts ...SerializerOption) error {
	impl, err := GetSerializer(format)
	if err != nil {
		return err
	}
	cfg := buildSerializerConfig(opts)
	return impl.SerializeToWriter(w, objs, cfg)
}

// Deserialize decodes serialized bytes in the given format into DeserializedObjects.
func Deserialize(format string, data []byte, opts ...SerializerOption) ([]*DeserializedObject, error) {
	return DeserializeFromReader(bytes.NewReader(data), format, opts...)
}

// DeserializeFromReader decodes serialized data from r in the given format.
func DeserializeFromReader(r io.Reader, format string, opts ...SerializerOption) ([]*DeserializedObject, error) {
	impl, err := GetDeserializer(format)
	if err != nil {
		return nil, err
	}
	cfg := buildSerializerConfig(opts)
	return impl.DeserializeFromReader(r, cfg)
}

// DeserializeStreamFromReader decodes serialized objects from r one at a time,
// invoking onObj after each object is constructed so earlier objects can be saved
// before subsequent objects resolve natural keys.
func DeserializeStreamFromReader(r io.Reader, format string, onObj func(*DeserializedObject) error, opts ...SerializerOption) error {
	impl, err := GetDeserializer(format)
	if err != nil {
		return err
	}
	cfg := buildSerializerConfig(opts)
	if sd, ok := impl.(StreamDeserializer); ok {
		return sd.DeserializeStreamFromReader(r, cfg, onObj)
	}
	objs, err := impl.DeserializeFromReader(r, cfg)
	if err != nil {
		return err
	}
	for _, obj := range objs {
		if err := onObj(obj); err != nil {
			return err
		}
	}
	return nil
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

func serializeFieldVal(obj Model, f Field, raw any, cfg SerializerConfig, isXML bool) (any, bool, error) {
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
		if cfg.UseNaturalForeignKeys && targetMetaHasNaturalKey(fk.TargetMeta) {
			// Check cached object on state first (avoids superfluous queries).
			if cached, okCached := obj.State().GetCachedField(f.Name()); okCached {
				if targetObj, isModel := cached.(Model); isModel && !isNilModel(targetObj) {
					if keyVals, okNK, nkErr := callNaturalKey(targetObj, cfg.Context, cfg.DB); okNK && nkErr == nil {
						return keyVals, false, nil
					}
				}
			}
			if cfg.DB != nil {
				if target, qErr := NewQuerySet[Model](cfg.DB, fk.TargetMeta).Filter(KV{"pk": u}).First(cfg.Context); qErr == nil && target != nil {
					if keyVals, okNK, nkErr := callNaturalKey(target, cfg.Context, cfg.DB); okNK && nkErr == nil {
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
		if !obj.State().Adding && !ActiveConfig().UseTZ && ActiveConfig().Location().String() == "UTC" && t.Location() == time.UTC {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), types.NaiveLocation)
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
	if ser, ok := f.(interface{ SerializeValue(any) (any, error) }); ok {
		sv, err := ser.SerializeValue(u)
		if err != nil {
			return nil, false, err
		}
		return sv, sv == nil, nil
	}
	if vs, ok := f.(interface{ ValueToStringVal(val any) (string, bool) }); ok {
		if s, okStr := vs.ValueToStringVal(u); okStr {
			return s, false, nil
		}
	}
	return u, false, nil
}

func modelHasNaturalKey(m Model) bool {
	if m == nil {
		return false
	}
	if _, ok := m.(NaturalKeyModel); ok {
		return true
	}
	_, ok := m.(NaturalKeyDBModel)
	return ok
}

func targetMetaHasNaturalKey(meta *ModelMeta) bool {
	if meta == nil || meta.New == nil {
		return false
	}
	return modelHasNaturalKey(meta.New())
}

func extractModelDumpFields(obj Model, cfg SerializerConfig, isXML bool) (string, any, bool, []orderedKV, []orderedKV, error) {
	if obj == nil || obj.ModelMeta() == nil {
		return "", nil, false, nil, nil, dberr.NewInterfaceError("cannot serialize nil model", nil)
	}
	meta := obj.ModelMeta()
	modelLabel := meta.LabelLower()
	concrete := meta.GetConcreteModel()
	if concrete == nil {
		concrete = meta
	}

	hasPK := true
	hasSavedPK := false
	var pkVal any
	pkField := concrete.PK
	if pkField == nil {
		pkField = meta.PK
	}
	if pkField != nil {
		val, err := obj.GetFieldValue(pkField.Attname())
		if err != nil {
			return "", nil, false, nil, nil, err
		}
		u, isNil, _ := unwrapValue(val)
		if isNil || (pkField.IsAutoCreated() && isGoZeroValue(u)) {
			pkVal = nil
		} else {
			pkVal = u
			hasSavedPK = true
		}
		if cfg.UseNaturalPrimaryKeys {
			hasParentLink := false
			if fk, isFK := asFK(pkField); isFK && fk.ParentLink {
				hasParentLink = true
			}
			if !hasParentLink {
				if modelHasNaturalKey(obj) {
					hasPK = false
					pkVal = nil
				}
			}
		}
	} else {
		hasPK = false
	}

	var scalarFields []orderedKV
	for _, f := range concrete.LocalConcreteFields {
		if f.IsPrimaryKey() {
			continue
		}
		if bf := fieldBase(f); bf != nil && bf.NoSerialize {
			continue
		}
		if !shouldSerializeField(f.Name(), cfg) {
			continue
		}
		if obj.State().IsDeferred(f.Attname()) {
			continue
		}
		raw, err := obj.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		val, isNull, err := serializeFieldVal(obj, f, raw, cfg, isXML)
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
	for _, m2m := range concrete.LocalManyToMany {
		if m2m == nil {
			continue
		}
		if m2m.NoSerialize || !shouldSerializeField(m2m.Name(), cfg) {
			continue
		}
		if prefetched, okPref := obj.State().Prefetched(m2m.Name()); okPref {
			items := make([]any, 0, len(prefetched))
			for _, relObj := range prefetched {
				if cfg.UseNaturalForeignKeys {
					if keyVals, okNK, nkErr := callNaturalKey(relObj, cfg.Context, cfg.DB); okNK && nkErr == nil {
						items = append(items, keyVals)
						continue
					}
				}
				items = append(items, relObj.PK())
			}
			m2mFields = append(m2mFields, orderedKV{Key: m2m.Name(), Value: items})
			continue
		}
		if cfg.DB != nil && hasSavedPK {
			mgr, err := NewManyRelatedManager(cfg.DB, obj, m2m)
			if err != nil {
				return "", nil, false, nil, nil, err
			}
			qs := mgr.All()
			if !cfg.UseNaturalForeignKeys || !targetMetaHasNaturalKey(m2m.TargetMeta) {
				qs = qs.Only("pk")
			}
			related, err := qs.Fetch(cfg.Context)
			if err != nil {
				return "", nil, false, nil, nil, err
			}
			items := make([]any, 0, len(related))
			for _, relObj := range related {
				if cfg.UseNaturalForeignKeys {
					if keyVals, okNK, nkErr := callNaturalKey(relObj, cfg.Context, cfg.DB); okNK && nkErr == nil {
						items = append(items, keyVals)
						continue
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
	base := fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d", t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second())
	if us != 0 {
		ms := us / 1000
		base += fmt.Sprintf(".%03d", ms)
	}
	if types.IsNaiveDateTime(t) {
		return base
	}
	_, offset := t.Zone()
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
	base := fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d", t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second())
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

func marshalJSONNoEscape(v any, indentPrefix string, indent int) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent > 0 {
		if arr, ok := v.([]any); ok {
			if len(arr) == 0 {
				return []byte("[]"), nil
			}
			var ab bytes.Buffer
			ab.WriteString("[\n")
			elemPad := indentPrefix + strings.Repeat(" ", indent)
			for i, elem := range arr {
				if i > 0 {
					ab.WriteString(",\n")
				}
				ab.WriteString(elemPad)
				eb, err := marshalJSONNoEscape(elem, elemPad, indent)
				if err != nil {
					return nil, err
				}
				ab.Write(eb)
			}
			ab.WriteByte('\n')
			ab.WriteString(indentPrefix)
			ab.WriteByte(']')
			return ab.Bytes(), nil
		}
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	return b, nil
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
	mb, _ := marshalJSONNoEscape(modelLabel, "", 0)
	buf.Write(mb)

	if hasPK {
		buf.WriteString(sepComma)
		buf.WriteString(`"pk"`)
		buf.WriteString(sepColon)
		pb, err := marshalJSONNoEscape(pkVal, "", 0)
		if err != nil {
			return nil, err
		}
		buf.Write(pb)
	}

	buf.WriteString(sepComma)
	buf.WriteString(`"fields"`)
	buf.WriteString(sepColon)
	buf.WriteByte('{')
	fieldPad := strings.Repeat(" ", indent*2)
	for i, kv := range fields {
		if i > 0 {
			if indent > 0 {
				buf.WriteString(",\n")
				buf.WriteString(fieldPad)
			} else {
				buf.WriteString(", ")
			}
		} else if indent > 0 {
			buf.WriteByte('\n')
			buf.WriteString(fieldPad)
		}
		kb, _ := marshalJSONNoEscape(kv.Key, "", 0)
		buf.Write(kb)
		buf.WriteString(sepColon)
		vb, err := marshalJSONNoEscape(kv.Value, fieldPad, indent)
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
	var pb *ProgressBar
	if cfg.ProgressOutput != nil {
		total := cfg.ObjectCount
		if total == 0 {
			total = len(objs)
		}
		pb = newProgressBar(cfg.ProgressOutput, total)
	}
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
		if pb != nil {
			pb.Update(i + 1)
		}
	}
	if pb != nil && len(objs) == 0 {
		pb.Update(0)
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
	var pb *ProgressBar
	if cfg.ProgressOutput != nil {
		total := cfg.ObjectCount
		if total == 0 {
			total = len(objs)
		}
		pb = newProgressBar(cfg.ProgressOutput, total)
	}
	for i, obj := range objs {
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
		if pb != nil {
			pb.Update(i + 1)
		}
	}
	if pb != nil && len(objs) == 0 {
		pb.Update(0)
	}
	return nil
}

func decodeJSONItems(r io.Reader) ([]map[string]any, error) {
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
	return items, nil
}

func deserializeJSON(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	items, err := decodeJSONItems(r)
	if err != nil {
		return nil, err
	}
	return buildDeserializedObjects(items, cfg)
}

func deserializeJSONStream(r io.Reader, cfg SerializerConfig, onObj func(*DeserializedObject) error) error {
	items, err := decodeJSONItems(r)
	if err != nil {
		return err
	}
	for _, item := range items {
		d, skip, err := buildDeserializedObject(item, cfg)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		if err := onObj(d); err != nil {
			return err
		}
	}
	return nil
}

func deserializeJSONL(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	var out []*DeserializedObject
	if err := deserializeJSONLStream(r, cfg, func(d *DeserializedObject) error {
		out = append(out, d)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func deserializeJSONLStream(r io.Reader, cfg SerializerConfig, onObj func(*DeserializedObject) error) error {
	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return dberr.NewDeserializationError("failed reading JSONL", err)
	}
	for _, line := range strings.Split(string(rawBytes), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		var item map[string]any
		if err := dec.Decode(&item); err != nil {
			return dberr.NewDeserializationError("invalid JSONL line", err)
		}
		d, skip, err := buildDeserializedObject(item, cfg)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		if err := onObj(d); err != nil {
			return err
		}
	}
	return nil
}

func formatDeserValueRepr(val any) string {
	switch v := val.(type) {
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = fmt.Sprintf("'%v'", item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return fmt.Sprintf("%v", val)
	}
}

func withDeserData(modelLabel string, pk any, fieldVal any, cause error) error {
	msg := fmt.Sprintf("(%s:pk=%v)", modelLabel, pk)
	if fieldVal != nil {
		msg = fmt.Sprintf("(%s:pk=%v) field_value was '%s'", modelLabel, pk, formatDeserValueRepr(fieldVal))
	}
	return dberr.NewDeserializationError(msg, cause)
}

func syncParentLinkPKOnDeserialize(inst Model, meta *ModelMeta, pkVal any) {
	if inst == nil || meta == nil || pkVal == nil {
		return
	}
	for parent, link := range meta.Parents {
		if parent == nil || link == nil || parent.PK == nil {
			continue
		}
		if fk, ok := asFK(link); ok && fk.ParentLink {
			if meta.PK != nil && meta.PK.Attname() == link.Attname() {
				_ = inst.SetFieldValue(parent.PK.Attname(), pkVal)
				syncParentLinkPKOnDeserialize(inst, parent, pkVal)
			}
		}
	}
}

func buildDeserializedObjects(items []map[string]any, cfg SerializerConfig) ([]*DeserializedObject, error) {
	out := make([]*DeserializedObject, 0, len(items))
	for _, item := range items {
		d, skip, err := buildDeserializedObject(item, cfg)
		if err != nil {
			return nil, err
		}
		if skip {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func buildDeserializedObject(item map[string]any, cfg SerializerConfig) (*DeserializedObject, bool, error) {
	modelNameRaw, ok := item["model"]
	if !ok {
		return nil, false, dberr.NewDeserializationError("missing 'model' key", nil)
	}
	modelLabel, ok := modelNameRaw.(string)
	if !ok {
		return nil, false, dberr.NewDeserializationError("invalid 'model' key", nil)
	}
	meta, ok := cfg.Registry.GetModelByLabel(modelLabel)
	if !ok || meta == nil {
		if cfg.IgnoreNonexistent {
			return nil, true, nil
		}
		return nil, false, dberr.NewDeserializationError(fmt.Sprintf("Invalid model identifier: '%s'", modelLabel), nil)
	}
	if meta.New == nil {
		return nil, false, dberr.NewDeserializationError(fmt.Sprintf("model %s has no constructor", modelLabel), nil)
	}
	inst := meta.New()
	pkVal, hasPK := item["pk"]
	if hasPK && meta.PK != nil && pkVal != nil {
		convPK, cErr := convertDeserializedScalar(meta.PK, pkVal)
		if cErr != nil {
			return nil, false, withDeserData(modelLabel, pkVal, nil, cErr)
		}
		if err := inst.SetFieldValue(meta.PK.Attname(), convPK); err != nil {
			return nil, false, withDeserData(modelLabel, pkVal, nil, err)
		}
		syncParentLinkPKOnDeserialize(inst, meta, convPK)
	}

	fieldsRaw, ok := item["fields"].(map[string]any)
	if !ok {
		return nil, false, dberr.NewDeserializationError("missing or invalid 'fields' object", nil)
	}
	m2mData := make(map[string][]any)
	deferredFields := make(map[string]any)
	for fieldName, val := range fieldsRaw {
		if m2m := findM2MField(meta, fieldName); m2m != nil {
			arr, ok := val.([]any)
			if !ok {
				return nil, false, withDeserData(modelLabel, pkVal, val, fmt.Errorf("M2M value for %s is not iterable", fieldName))
			}
			pks := make([]any, 0, len(arr))
			deferred := false
			for _, elem := range arr {
				resolved, rErr := resolveDeserializedRelTarget(m2m.TargetMeta, elem, cfg)
				if rErr != nil {
					if cfg.HandleForwardReferences {
						deferred = true
						break
					}
					return nil, false, withDeserData(modelLabel, pkVal, elem, rErr)
				}
				if m2m.TargetMeta != nil && m2m.TargetMeta.PK != nil {
					convElem, cErr := convertDeserializedScalar(m2m.TargetMeta.PK, resolved)
					if cErr != nil {
						return nil, false, withDeserData(modelLabel, pkVal, elem, cErr)
					}
					resolved = convElem
				}
				pks = append(pks, resolved)
			}
			if deferred {
				deferredFields[fieldName] = val
			} else {
				m2mData[fieldName] = pks
			}
			continue
		}

		f, fErr := meta.GetField(fieldName)
		if fErr != nil || f == nil {
			if cfg.IgnoreNonexistent {
				continue
			}
			return nil, false, dberr.NewDeserializationError(fmt.Sprintf("%s has no field named '%s'", meta.Label(), fieldName), fErr)
		}
		if fk, isFK := asFK(f); isFK {
			if nt, isNT := val.(xmlNaturalOrText); isNT {
				val = nt.naturals
			}
			if val == nil {
				if err := inst.SetFieldValue(f.Attname(), nil); err != nil {
					return nil, false, withDeserData(modelLabel, pkVal, val, err)
				}
				continue
			}
			resolved, rErr := resolveDeserializedRelTarget(fk.TargetMeta, val, cfg)
			if rErr != nil {
				if cfg.HandleForwardReferences {
					deferredFields[fieldName] = val
					continue
				}
				return nil, false, withDeserData(modelLabel, pkVal, val, rErr)
			}
			convFK, cErr := convertDeserializedScalar(f, resolved)
			if cErr != nil {
				return nil, false, withDeserData(modelLabel, pkVal, val, cErr)
			}
			if err := inst.SetFieldValue(f.Attname(), convFK); err != nil {
				return nil, false, withDeserData(modelLabel, pkVal, val, err)
			}
			continue
		}
		if nt, isNT := val.(xmlNaturalOrText); isNT {
			val = nt.text
		}

		convVal, cErr := convertDeserializedScalar(f, val)
		if cErr != nil {
			return nil, false, withDeserData(modelLabel, pkVal, val, cErr)
		}
		if err := inst.SetFieldValue(f.Attname(), convVal); err != nil {
			return nil, false, withDeserData(modelLabel, pkVal, val, err)
		}
	}

	// Match Django serializers.base.build_instance: if PK was omitted/nil and the
	// model supports natural keys, try resolving an existing row via get_by_natural_key.
	if (!hasPK || pkVal == nil) && meta.PK != nil && meta.GetByNaturalKeyFunc != nil && cfg.DB != nil {
		if nkArgs, okNK, nkErr := callNaturalKey(inst, cfg.Context, cfg.DB); okNK && nkErr == nil {
			if existing, gErr := meta.GetByNaturalKeyFunc(cfg.Context, cfg.DB, nkArgs...); gErr == nil && existing != nil {
				if existingPK := existing.PK(); existingPK != nil {
					if convPK, cErr := convertDeserializedScalar(meta.PK, existingPK); cErr == nil {
						_ = inst.SetFieldValue(meta.PK.Attname(), convPK)
						syncParentLinkPKOnDeserialize(inst, meta, convPK)
					}
				}
			}
		}
	}

	if len(m2mData) == 0 {
		m2mData = nil
	}
	if len(deferredFields) == 0 {
		deferredFields = nil
	}
	return &DeserializedObject{
		Object:         inst,
		M2MData:        m2mData,
		DeferredFields: deferredFields,
		RawFields:      fieldsRaw,
		Registry:       cfg.Registry,
	}, false, nil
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
	if arr, isArr := raw.([]any); isArr {
		if targetMeta == nil || targetMeta.GetByNaturalKeyFunc == nil || cfg.DB == nil {
			return nil, fmt.Errorf("cannot resolve natural key %v for %v", arr, targetMeta)
		}
		target, err := targetMeta.GetByNaturalKeyFunc(cfg.Context, cfg.DB, arr...)
		if err != nil || target == nil {
			if err == nil {
				err = dberr.NewDoesNotExistError(targetMeta.ObjectName, "matching natural key does not exist", nil)
			}
			return nil, err
		}
		return target.PK(), nil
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
			return nil, fmt.Errorf("invalid boolean %q", s)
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
	if deser, ok := f.(interface{ DeserializeValue(any) (any, error) }); ok {
		return deser.DeserializeValue(val)
	}
	if fk, isFK := asFK(f); isFK {
		if tf := fk.resolveTargetField(); tf != nil {
			return convertDeserializedScalar(tf, val)
		}
	}
	if tp, ok := f.(interface{ ToPython(any) (any, error) }); ok {
		return tp.ToPython(val)
	}
	return val, nil
}

func validateXMLControlChars(s string, meta *ModelMeta, fieldName string, pkVal any) error {
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRuneInString(s[i:])
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			objName := ""
			if meta != nil {
				objName = meta.ObjectName
			}
			return fmt.Errorf("%s.%s (pk:%v) contains unserializable characters", objName, fieldName, pkVal)
		}
		i += width
	}
	return nil
}

func serializeXML(w io.Writer, objs []Model, cfg SerializerConfig) error {
	var pb *ProgressBar
	if cfg.ProgressOutput != nil {
		total := cfg.ObjectCount
		if total == 0 {
			total = len(objs)
		}
		pb = newProgressBar(cfg.ProgressOutput, total)
	}
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	buf.WriteByte('\n')
	buf.WriteString(`<django-objects version="1.0">`)
	if cfg.Indent > 0 && len(objs) > 0 {
		buf.WriteByte('\n')
	}
	ind1 := strings.Repeat(" ", cfg.Indent)
	ind2 := strings.Repeat(" ", cfg.Indent*2)
	for i, obj := range objs {
		modelLabel, pkVal, hasPK, scalarFields, m2mFields, err := extractModelDumpFields(obj, cfg, true)
		if err != nil {
			return err
		}
		meta := obj.ModelMeta()
		if cfg.Indent > 0 {
			buf.WriteString(ind1)
		}
		buf.WriteString(`<object model="`)
		_ = xml.EscapeText(&buf, []byte(modelLabel))
		buf.WriteByte('"')
		if hasPK && pkVal != nil {
			buf.WriteString(` pk="`)
			_ = xml.EscapeText(&buf, []byte(fmt.Sprint(pkVal)))
			buf.WriteByte('"')
		}
		buf.WriteByte('>')
		if cfg.Indent > 0 && (len(scalarFields) > 0 || len(m2mFields) > 0) {
			buf.WriteByte('\n')
		}

		for _, kv := range scalarFields {
			f, _ := meta.GetField(kv.Key)
			if cfg.Indent > 0 {
				buf.WriteString(ind2)
			}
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
						strVal := fmt.Sprint(nat)
						if err := validateXMLControlChars(strVal, meta, kv.Key, pkVal); err != nil {
							return err
						}
						buf.WriteString(`<natural>`)
						_ = xml.EscapeText(&buf, []byte(strVal))
						buf.WriteString(`</natural>`)
					}
				} else {
					strVal := fmt.Sprint(kv.Value)
					if err := validateXMLControlChars(strVal, meta, kv.Key, pkVal); err != nil {
						return err
					}
					_ = xml.EscapeText(&buf, []byte(strVal))
				}
				buf.WriteString(`</field>`)
				if cfg.Indent > 0 {
					buf.WriteByte('\n')
				}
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
				strVal := fmt.Sprint(kv.Value)
				if err := validateXMLControlChars(strVal, meta, kv.Key, pkVal); err != nil {
					return err
				}
				_ = xml.EscapeText(&buf, []byte(strVal))
			}
			buf.WriteString(`</field>`)
			if cfg.Indent > 0 {
				buf.WriteByte('\n')
			}
		}

		for _, kv := range m2mFields {
			m2m := findM2MField(meta, kv.Key)
			toLabel := ""
			if m2m != nil && m2m.TargetMeta != nil {
				toLabel = m2m.TargetMeta.LabelLower()
			}
			if cfg.Indent > 0 {
				buf.WriteString(ind2)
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
			if cfg.Indent > 0 {
				buf.WriteByte('\n')
			}
		}
		if cfg.Indent > 0 {
			buf.WriteString(ind1)
		}
		buf.WriteString(`</object>`)
		if cfg.Indent > 0 {
			buf.WriteByte('\n')
		}
		if pb != nil {
			pb.Update(i + 1)
		}
	}
	if pb != nil && len(objs) == 0 {
		pb.Update(0)
	}
	buf.WriteString(`</django-objects>`)
	if cfg.Indent > 0 {
		buf.WriteByte('\n')
	}
	_, err := w.Write(buf.Bytes())
	return err
}

func deserializeXML(r io.Reader, cfg SerializerConfig) ([]*DeserializedObject, error) {
	items, err := decodeXMLItems(r)
	if err != nil {
		return nil, err
	}
	return buildDeserializedObjects(items, cfg)
}

func deserializeXMLStream(r io.Reader, cfg SerializerConfig, onObj func(*DeserializedObject) error) error {
	items, err := decodeXMLItems(r)
	if err != nil {
		return err
	}
	for _, item := range items {
		d, skip, err := buildDeserializedObject(item, cfg)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		if err := onObj(d); err != nil {
			return err
		}
	}
	return nil
}

type xmlNaturalOrText struct {
	text     string
	naturals []any
}

func decodeXMLItems(r io.Reader) ([]map[string]any, error) {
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
		if dir, ok := tok.(xml.Directive); ok {
			upper := strings.ToUpper(strings.TrimSpace(string(dir)))
			if strings.HasPrefix(upper, "DOCTYPE") {
				return nil, dberr.NewDeserializationError("DTD forbidden", ErrDTDForbidden)
			}
			continue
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
						textBuf.WriteString(natText)
						fn.Naturals = append(fn.Naturals, strings.TrimSpace(natText))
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
								objNode.Naturals = append(objNode.Naturals, strings.TrimSpace(natText))
							}
						}
						fn.Objects = append(fn.Objects, objNode)
					}
				}
			}
		doneField:
			fn.Text = strings.TrimSpace(textBuf.String())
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
				fmap[fn.Name] = xmlNaturalOrText{
					text:     fn.Text,
					naturals: nat,
				}
				continue
			}
			fmap[fn.Name] = fn.Text
		}
		items = append(items, rec)
	}
	return items, nil
}

// AppModelGroup pairs an app label with an optional list of models for SortDependencies.
// When Models is nil, all registered non-abstract models for AppLabel are included.
type AppModelGroup struct {
	AppLabel string
	Models   []*ModelMeta
}

func modelsForApp(reg *Registry, appLabel string) []*ModelMeta {
	var out []*ModelMeta
	for _, m := range reg.AllModels() {
		if m != nil && m.AppLabel == appLabel && !m.Abstract && !m.AutoCreated {
			out = append(out, m)
		}
	}
	return out
}

// SortDependencies orders models so that any model defining natural keys is serialized
// before models depending on it, matching django.core.serializers.sort_dependencies.
func SortDependencies(reg *Registry, groups []AppModelGroup, allowCycles bool) ([]*ModelMeta, error) {
	if reg == nil {
		reg = DefaultRegistry
	}
	type modelDep struct {
		model *ModelMeta
		deps  []*ModelMeta
	}
	var modelDependencies []modelDep
	models := make(map[*ModelMeta]bool)

	for _, g := range groups {
		modelList := g.Models
		if modelList == nil {
			modelList = modelsForApp(reg, g.AppLabel)
		}
		for _, model := range modelList {
			if model == nil {
				continue
			}
			models[model] = true
			var deps []*ModelMeta
			if targetMetaHasNaturalKey(model) {
				for _, depLabel := range model.NaturalKeyDependencies {
					if depMeta, ok := reg.GetModelByLabel(depLabel); ok && depMeta != nil {
						deps = append(deps, depMeta)
					}
				}
			}
			for _, f := range model.Fields {
				if fk, ok := asFK(f); ok && fk.TargetMeta != nil {
					if targetMetaHasNaturalKey(fk.TargetMeta) && fk.TargetMeta != model {
						deps = append(deps, fk.TargetMeta)
					}
				}
			}
			for _, m2m := range model.ManyToMany {
				if m2m != nil && m2m.RemoteRel != nil && m2m.RemoteRel.Through != nil && m2m.RemoteRel.Through.AutoCreated && m2m.TargetMeta != nil {
					if targetMetaHasNaturalKey(m2m.TargetMeta) && m2m.TargetMeta != model {
						deps = append(deps, m2m.TargetMeta)
					}
				}
			}
			modelDependencies = append(modelDependencies, modelDep{model: model, deps: deps})
		}
	}

	// Reverse modelDependencies to match Python's model_dependencies.reverse() + pop().
	for i, j := 0, len(modelDependencies)-1; i < j; i, j = i+1, j-1 {
		modelDependencies[i], modelDependencies[j] = modelDependencies[j], modelDependencies[i]
	}

	var modelList []*ModelMeta
	inModelList := make(map[*ModelMeta]bool)
	for len(modelDependencies) > 0 {
		var skipped []modelDep
		changed := false
		for len(modelDependencies) > 0 {
			last := modelDependencies[len(modelDependencies)-1]
			modelDependencies = modelDependencies[:len(modelDependencies)-1]
			satisfied := true
			for _, d := range last.deps {
				if models[d] && !inModelList[d] {
					satisfied = false
					break
				}
			}
			if satisfied {
				modelList = append(modelList, last.model)
				inModelList[last.model] = true
				changed = true
			} else {
				skipped = append(skipped, last)
			}
		}
		if !changed {
			if allowCycles {
				last := skipped[len(skipped)-1]
				skipped = skipped[:len(skipped)-1]
				modelList = append(modelList, last.model)
				inModelList[last.model] = true
			} else {
				sort.Slice(skipped, func(i, j int) bool {
					return skipped[i].model.ObjectName < skipped[j].model.ObjectName
				})
				labels := make([]string, len(skipped))
				for i, s := range skipped {
					labels[i] = s.model.Label()
				}
				return nil, fmt.Errorf("Can't resolve dependencies for %s in serialized app list.", strings.Join(labels, ", "))
			}
		}
		modelDependencies = skipped
	}
	return modelList, nil
}
