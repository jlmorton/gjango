package orm

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// PickleVersion identifies the serialization format version (mirroring Django's DJANGO_VERSION_PICKLE_KEY).
const PickleVersion = "5.2"

// ErrUnpickleWarning is a sentinel error type for non-fatal version warnings during unpickling.
var ErrUnpickleWarning = errors.New("unpickle runtime warning")

// PickleOption configures PickleQuerySet / PickleValuesQuerySet / PickleQuery.
type PickleOption func(*pickleConfig)

type pickleConfig struct {
	version    string
	hasVersion bool
	noEvaluate bool
}

func defaultPickleConfig() pickleConfig {
	return pickleConfig{
		version:    PickleVersion,
		hasVersion: true,
	}
}

// WithPickleVersion overrides the version stored in the pickle header (used to test version mismatches).
func WithPickleVersion(version string) PickleOption {
	return func(c *pickleConfig) {
		c.version = version
		c.hasVersion = true
	}
}

// WithOmitPickleVersion omits the version header from the pickle payload (used to test missing version warnings).
func WithOmitPickleVersion() PickleOption {
	return func(c *pickleConfig) {
		c.version = ""
		c.hasVersion = false
	}
}

// WithPickleNoEvaluate disables automatic QuerySet evaluation during pickling.
func WithPickleNoEvaluate() PickleOption {
	return func(c *pickleConfig) {
		c.noEvaluate = true
	}
}

// --- Concrete gob-serializable AST structs (no interface{} fields) ---

type pickleEnvelope struct {
	Version    string
	HasVersion bool
	Kind       string // "query", "queryset", "values_queryset", "manager", "model", "error"
	Query      *pickleQuery
	QuerySet   *pickleQuerySet
	ValuesQS   *pickleValuesQuerySet
	Manager    *pickleManager
	Model      *pickleModel
	Err        *pickleError
}

type pickleMetaRef struct {
	AppLabel  string
	ModelName string
}

type pickleFieldRef struct {
	Meta      pickleMetaRef
	Attname   string
	Name      string
	FieldType string
}

type pickleKV struct {
	Key string
	Val pickleVal
}

type pickleVal struct {
	Tag      string
	B        bool
	I        int64
	U        uint64
	F        float64
	S        string
	Bytes    []byte
	Time     time.Time
	Valid    bool
	Slice    []pickleVal
	Map      []pickleKV
	MetaRef  *pickleMetaRef
	FieldRef *pickleFieldRef
	Expr     *pickleExpr
	QNode    *pickleQNode
	Query    *pickleQuery
	Model    *pickleModel
	Prefetch *picklePrefetch
	KV       []pickleKV
}

type pickleModel struct {
	Meta         pickleMetaRef
	Fields       []pickleKV
	Adding       bool
	DB           string
	Deferred     []string
	UnsetFields  []string
	Annotations  []pickleKV
	Extra        []pickleKV
	CachedFields []pickleKV
}

type pickleError struct {
	Kind    string // "DoesNotExist", "MultipleObjectsReturned", "FieldError", "NotSupportedError", "DatabaseError", "IntegrityError", "InterfaceError", "ValueError", "Generic"
	Model   string
	Message string
	Count   int
}

type pickleManager struct {
	Meta   pickleMetaRef
	IsBase bool
}

type picklePrefetch struct {
	PrefetchThrough string
	PrefetchTo      string
	ToAttr          string
	Queryset        *pickleQuerySet
	Querysets       []*pickleQuerySet
}

type pickleQuerySet struct {
	Meta            pickleMetaRef
	UsingAlias      string
	Query           *pickleQuery
	ResultCache     []*pickleModel
	HasResultCache  bool
	PrefetchLookups []*picklePrefetch
	PrefetchDone    bool
	StickyFilter    bool
	ForWrite        bool
}

type pickleValuesQuerySet struct {
	Base           *pickleQuerySet
	Fields         []string
	ExplicitFields bool
}

type pickleExtraSelectItem struct {
	Key    string
	SQL    string
	Params []pickleVal
}

type pickleTableOrJoin struct {
	Kind             string // "base", "join"
	TableName        string
	TableAlias       string
	ParentAlias      string
	JoinType         string
	JoinFieldMeta    pickleMetaRef
	JoinFieldName    string
	JoinFieldReverse bool
	JoinFields       [][2]pickleFieldRef
	Direct           bool
	Nullable         bool
	FilteredRelation *pickleFilteredRelation
	ExtraCond        *pickleExpr
}

type pickleFilteredRelation struct {
	RelationName string
	Condition    *pickleQNode
	Alias        string
}

type pickleQuery struct {
	Model                             pickleMetaRef
	HasModel                          bool
	AliasMap                          []pickleTableOrJoinAlias
	AliasOrder                        []string
	AliasRefcount                     []pickleKeyInt
	AliasPrefix                       string
	AliasSeq                          int
	TableMap                          []pickleKeyStrings
	UsedAliases                       []string
	ExternalAliases                   []pickleKeyBool
	Where                             *pickleExpr
	Annotations                       []pickleKeyExpr
	AnnotationOrder                   []string
	AnnotationMask                    []pickleKeyBool
	HasAnnotationMask                 bool
	ExtraSelect                       []pickleExtraSelectItem
	ExtraSelectOrder                  []string
	ExtraTables                       []string
	ExtraOrderBy                      []string
	Select                            []*pickleExpr
	DefaultCols                       bool
	AliasCols                         bool
	Distinct                          bool
	DistinctFields                    []string
	AllowsGroupBySelectedPKsUnmanaged bool
	OrderBy                           []pickleVal
	DefaultOrdering                   bool
	Reversed                          bool
	LowMark                           int64
	HasHighMark                       bool
	HighMark                          int64
	GroupBy                           []*pickleExpr
	GroupByAll                        bool
	SelectRelated                     []pickleKV
	HasSelectRelated                  bool
	SelectRelatedAll                  bool
	MaxDepth                          int
	DeferredFields                    []string
	DeferredExistingIsDefer           bool
	ValuesSelect                      []string
	ValuesMode                        bool
	FilteredRelations                 []pickleKeyFilteredRel
	SelectForUpdate                   bool
	ForUpdateNowait                   bool
	ForUpdateSkipLock                 bool
	ForUpdateOf                       []string
	ForUpdateNoKey                    bool
	CombinedQueries                   []*pickleQuery
	Combinator                        string
	CombinatorAll                     bool
	Subquery                          bool
	IsSummaryOnly                     bool
	BaseTable                         string
	UsingAlias                        string
	FilterIsSticky                    bool
}

type pickleTableOrJoinAlias struct {
	Alias string
	Entry pickleTableOrJoin
}

type pickleKeyInt struct {
	Key string
	Val int
}

type pickleKeyBool struct {
	Key string
	Val bool
}

type pickleKeyStrings struct {
	Key  string
	Vals []string
}

type pickleKeyExpr struct {
	Key  string
	Expr *pickleExpr
}

type pickleKeyFilteredRel struct {
	Key string
	Rel *pickleFilteredRelation
}

type pickleQNode struct {
	Connector string
	Negated   bool
	Children  []pickleVal
}

type pickleExpr struct {
	Kind string
	Out  *pickleFieldRef

	// WhereNode
	Connector string
	Negated   bool
	Children  []*pickleExpr
	Resolved  bool

	// ExtraWhere / RawSQL
	SQL    string
	SQLs   []string
	Params []pickleVal

	// Col
	Alias  string
	Target *pickleFieldRef

	// Value
	Val     pickleVal
	ForSave bool

	// FExpr / OuterRefExpr / ResolvedOuterRef / Ref
	Name   string
	Level  int
	Source *pickleExpr

	// SliceExpr
	LHS     *pickleExpr
	RHS     *pickleExpr
	Start   int
	Stop    int
	HasStop bool

	// CombinedExpression
	Op string

	// ExpressionWrapper
	Item pickleVal

	// Func / Aggregate
	Function          string
	Template          string
	ArgJoiner         string
	Expressions       []*pickleExpr
	Extra             map[string]string
	WindowCompatible  bool
	ForceAggregate    bool
	DisallowedDefault bool
	Distinct          bool
	Filter            *pickleQNode
	FilterExpr        *pickleExpr
	Default           *pickleExpr
	HasAggDefault     bool
	Sample            bool
	AllowDistinct     bool
	AggOrderBy        []*pickleExpr

	// When / Case
	Condition pickleVal
	CondExpr  *pickleExpr
	Then      *pickleExpr
	Cases     []*pickleExpr

	// Subquery / Exists
	SubQuery *pickleQuery

	// OrderBy
	Descending bool
	NullsFirst bool
	NullsLast  bool

	// BuiltinLookup & subclasses
	LookupName      string
	RhsVal          pickleVal
	RhsIsExpr       bool
	Bilateral       bool
	CanUseNoneAsRHS bool
	TypeTag         string

	// Transform
	ClassName          string
	TZName             string
	IsJSONKeyTransform bool

	// TupleLookup
	LHSExprs     []*pickleExpr
	RHSTuple     []pickleVal
	RHSTuples    [][]pickleVal
	RHSSubquery  *pickleExpr
	RHSIsNull    bool
	LHSStr       string
	TargetFields []pickleFieldRef
	TargetMeta   *pickleMetaRef
	FromRelation bool

	// Window / WindowFrame
	PartitionBy []*pickleExpr
	Frame       *pickleExpr
	FrameType   string
	FrameStart  pickleVal
	FrameEnd    pickleVal
	Exclusion   string
}

// --- Public Pickle / Unpickle APIs ---

// PickleQuery serializes q without evaluating any nested QuerySets.
func PickleQuery(q *Query, opts ...PickleOption) ([]byte, error) {
	if q == nil {
		return nil, dberr.NewInterfaceError("cannot pickle nil Query", nil)
	}
	cfg := defaultPickleConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	env := pickleEnvelope{
		Version:    cfg.version,
		HasVersion: cfg.hasVersion,
		Kind:       "query",
		Query:      encodeQuery(q),
	}
	return encodeEnvelope(env)
}

// UnpickleQuery deserializes a Query previously produced by PickleQuery.
func UnpickleQuery(data []byte, db *conn.DB, reg ...*Registry) (*Query, error) {
	env, err := decodeEnvelope(data)
	if err != nil {
		return nil, err
	}
	if env.Kind != "query" || env.Query == nil {
		return nil, dberr.NewInterfaceError(fmt.Sprintf("unexpected pickle kind %q for Query", env.Kind), nil)
	}
	r := resolvePickleRegistry(reg...)
	return decodeQuery(env.Query, db, r)
}

// PickleQuerySet evaluates qs (unless already cached or WithPickleNoEvaluate is set) and serializes it.
func PickleQuerySet[T Model](ctx context.Context, qs *QuerySet[T], opts ...PickleOption) ([]byte, error) {
	if qs == nil {
		return nil, dberr.NewInterfaceError("cannot pickle nil QuerySet", nil)
	}
	if qs.err != nil {
		return nil, qs.err
	}
	cfg := defaultPickleConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if !cfg.noEvaluate && !qs.hasResultCache {
		if ctx == nil {
			ctx = context.Background()
		}
		if _, err := qs.Fetch(ctx); err != nil {
			return nil, err
		}
	}
	pqs := encodeQuerySet(qs)
	env := pickleEnvelope{
		Version:    cfg.version,
		HasVersion: cfg.hasVersion,
		Kind:       "queryset",
		QuerySet:   pqs,
	}
	return encodeEnvelope(env)
}

// UnpickleQuerySet deserializes a QuerySet[T] previously produced by PickleQuerySet.
func UnpickleQuerySet[T Model](data []byte, db *conn.DB, reg ...*Registry) (*QuerySet[T], error) {
	qs, _, err := UnpickleQuerySetWithWarnings[T](data, db, reg...)
	return qs, err
}

// UnpickleQuerySetWithWarnings deserializes a QuerySet[T] and returns any Django version mismatch warnings.
func UnpickleQuerySetWithWarnings[T Model](data []byte, db *conn.DB, reg ...*Registry) (*QuerySet[T], []string, error) {
	env, err := decodeEnvelope(data)
	if err != nil {
		return nil, nil, err
	}
	if env.Kind != "queryset" || env.QuerySet == nil {
		return nil, nil, dberr.NewInterfaceError(fmt.Sprintf("unexpected pickle kind %q for QuerySet", env.Kind), nil)
	}
	warnings := checkPickleVersionWarnings(env)
	r := resolvePickleRegistry(reg...)
	qs, err := decodeQuerySet[T](env.QuerySet, db, r)
	if err != nil {
		return nil, warnings, err
	}
	return qs, warnings, nil
}

// PickleValuesQuerySet evaluates v (if needed) and serializes it.
func PickleValuesQuerySet(ctx context.Context, v *ValuesQuerySet, opts ...PickleOption) ([]byte, error) {
	if v == nil || v.base == nil {
		return nil, dberr.NewInterfaceError("cannot pickle nil ValuesQuerySet", nil)
	}
	if v.base.err != nil {
		return nil, v.base.err
	}
	cfg := defaultPickleConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if !cfg.noEvaluate && !v.base.hasResultCache {
		if ctx == nil {
			ctx = context.Background()
		}
		if _, err := v.Maps(ctx); err != nil {
			return nil, err
		}
	}
	env := pickleEnvelope{
		Version:    cfg.version,
		HasVersion: cfg.hasVersion,
		Kind:       "values_queryset",
		ValuesQS: &pickleValuesQuerySet{
			Base:           encodeQuerySet(v.base),
			Fields:         append([]string(nil), v.fields...),
			ExplicitFields: v.explicitFields,
		},
	}
	return encodeEnvelope(env)
}

// UnpickleValuesQuerySet deserializes a ValuesQuerySet previously produced by PickleValuesQuerySet.
func UnpickleValuesQuerySet(data []byte, db *conn.DB, reg ...*Registry) (*ValuesQuerySet, []string, error) {
	env, err := decodeEnvelope(data)
	if err != nil {
		return nil, nil, err
	}
	if env.Kind != "values_queryset" || env.ValuesQS == nil || env.ValuesQS.Base == nil {
		return nil, nil, dberr.NewInterfaceError(fmt.Sprintf("unexpected pickle kind %q for ValuesQuerySet", env.Kind), nil)
	}
	warnings := checkPickleVersionWarnings(env)
	r := resolvePickleRegistry(reg...)
	base, err := decodeQuerySet[Model](env.ValuesQS.Base, db, r)
	if err != nil {
		return nil, warnings, err
	}
	return &ValuesQuerySet{
		base:           base,
		fields:         append([]string(nil), env.ValuesQS.Fields...),
		explicitFields: env.ValuesQS.ExplicitFields,
	}, warnings, nil
}

// NewValuesQuerySetFromQuery wraps an unpickled Query with ValuesMode/ValuesSelect into a ValuesQuerySet
// without re-applying field selection.
func NewValuesQuerySetFromQuery(db *conn.DB, q *Query) *ValuesQuerySet {
	if q == nil {
		return &ValuesQuerySet{base: &QuerySet[Model]{err: dberr.NewInterfaceError("query must not be nil", nil)}}
	}
	base := NewQuerySet[Model](db, q.Model, WithQuery[Model](q.Clone()))
	return &ValuesQuerySet{
		base:           base,
		fields:         append([]string(nil), q.ValuesSelect...),
		explicitFields: len(q.ValuesSelect) > 0,
	}
}

// WithLoadedQuery returns a cloned QuerySet[T] whose underlying Query is replaced with q (mirroring qs.query = unpickled_query).
func (qs *QuerySet[T]) WithLoadedQuery(q *Query) *QuerySet[T] {
	cp := qs.clone()
	if q != nil {
		cloned := q.Clone()
		if cp.db != nil && cloned.DB == nil {
			cloned.DB = cp.db
		}
		if cp.meta != nil && cloned.Model == nil {
			cloned.Model = cp.meta
		}
		cp.query = cloned
	}
	return cp
}

// PickleManager serializes a Manager[T]'s metadata and configuration.
func PickleManager[T Model](m *Manager[T], opts ...PickleOption) ([]byte, error) {
	if m == nil || m.meta == nil {
		return nil, dberr.NewInterfaceError("cannot pickle nil Manager", nil)
	}
	cfg := defaultPickleConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	env := pickleEnvelope{
		Version:    cfg.version,
		HasVersion: cfg.hasVersion,
		Kind:       "manager",
		Manager: &pickleManager{
			Meta:   encodeMetaRef(m.meta),
			IsBase: m.isBase,
		},
	}
	return encodeEnvelope(env)
}

// UnpickleManager deserializes a Manager[T] and binds it to db.
func UnpickleManager[T Model](data []byte, db *conn.DB, reg ...*Registry) (*Manager[T], error) {
	env, err := decodeEnvelope(data)
	if err != nil {
		return nil, err
	}
	if env.Kind != "manager" || env.Manager == nil {
		return nil, dberr.NewInterfaceError(fmt.Sprintf("unexpected pickle kind %q for Manager", env.Kind), nil)
	}
	r := resolvePickleRegistry(reg...)
	meta, err := decodeMetaRef(env.Manager.Meta, r)
	if err != nil {
		return nil, err
	}
	if env.Manager.IsBase {
		return NewBaseManager[T](db, meta), nil
	}
	return NewManager[T](db, meta), nil
}

// PickleModel serializes a Model instance (including deferred field tracking and state).
func PickleModel(m Model, opts ...PickleOption) ([]byte, error) {
	if isNilModel(m) {
		return nil, dberr.NewInterfaceError("cannot pickle nil Model", nil)
	}
	cfg := defaultPickleConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	pm, err := encodeModel(m)
	if err != nil {
		return nil, err
	}
	env := pickleEnvelope{
		Version:    cfg.version,
		HasVersion: cfg.hasVersion,
		Kind:       "model",
		Model:      pm,
	}
	return encodeEnvelope(env)
}

// UnpickleModel deserializes a Model instance previously produced by PickleModel.
func UnpickleModel(data []byte, reg ...*Registry) (Model, error) {
	env, err := decodeEnvelope(data)
	if err != nil {
		return nil, err
	}
	if env.Kind != "model" || env.Model == nil {
		return nil, dberr.NewInterfaceError(fmt.Sprintf("unexpected pickle kind %q for Model", env.Kind), nil)
	}
	r := resolvePickleRegistry(reg...)
	return decodeModel(env.Model, r)
}

// PickleError serializes ORM error instances (DoesNotExistError, MultipleObjectsReturnedError, etc.).
func PickleError(err error) ([]byte, error) {
	if err == nil {
		return nil, dberr.NewInterfaceError("cannot pickle nil error", nil)
	}
	pe := &pickleError{Kind: "Generic", Message: err.Error()}
	var dne *dberr.DoesNotExistError
	var mor *dberr.MultipleObjectsReturnedError
	var fe *dberr.FieldError
	var nse *dberr.NotSupportedError
	var ie *dberr.IntegrityError
	var dbe *dberr.DatabaseError
	var ife *dberr.InterfaceError
	switch {
	case errors.As(err, &dne):
		pe.Kind = "DoesNotExist"
		pe.Model = dne.Model
		pe.Message = dne.Message
	case errors.As(err, &mor):
		pe.Kind = "MultipleObjectsReturned"
		pe.Model = mor.Model
		pe.Count = mor.Count
		pe.Message = mor.Message
	case errors.As(err, &fe):
		pe.Kind = "FieldError"
		pe.Message = fe.Error()
	case errors.As(err, &nse):
		pe.Kind = "NotSupportedError"
		pe.Message = nse.Error()
	case errors.As(err, &ie):
		pe.Kind = "IntegrityError"
		pe.Message = ie.Error()
	case errors.As(err, &dbe):
		pe.Kind = "DatabaseError"
		pe.Message = dbe.Error()
	case errors.As(err, &ife):
		pe.Kind = "InterfaceError"
		pe.Message = ife.Error()
	}
	env := pickleEnvelope{
		Version:    PickleVersion,
		HasVersion: true,
		Kind:       "error",
		Err:        pe,
	}
	return encodeEnvelope(env)
}

// UnpickleError deserializes an error previously produced by PickleError.
func UnpickleError(data []byte) (error, error) {
	env, err := decodeEnvelope(data)
	if err != nil {
		return nil, err
	}
	if env.Kind != "error" || env.Err == nil {
		return nil, dberr.NewInterfaceError(fmt.Sprintf("unexpected pickle kind %q for error", env.Kind), nil)
	}
	pe := env.Err
	switch pe.Kind {
	case "DoesNotExist":
		return dberr.NewDoesNotExistError(pe.Model, pe.Message, nil), nil
	case "MultipleObjectsReturned":
		return dberr.NewMultipleObjectsReturnedError(pe.Model, pe.Count, pe.Message, nil), nil
	case "FieldError":
		return dberr.NewFieldError(pe.Message, nil), nil
	case "NotSupportedError":
		return dberr.NewNotSupportedError(pe.Message, nil), nil
	case "IntegrityError":
		return dberr.NewIntegrityError(pe.Message, nil), nil
	case "DatabaseError":
		return dberr.NewDatabaseError(pe.Message, nil), nil
	case "InterfaceError":
		return dberr.NewInterfaceError(pe.Message, nil), nil
	default:
		return errors.New(pe.Message), nil
	}
}

func checkPickleVersionWarnings(env pickleEnvelope) []string {
	if !env.HasVersion {
		return []string{"Pickled queryset instance's Django version is not specified."}
	}
	if env.Version != PickleVersion {
		return []string{
			fmt.Sprintf(
				"Pickled queryset instance's Django version %s does not match the current version %s.",
				env.Version, PickleVersion,
			),
		}
	}
	return nil
}

func resolvePickleRegistry(reg ...*Registry) *Registry {
	if len(reg) > 0 && reg[0] != nil {
		return reg[0]
	}
	return DefaultRegistry
}

func encodeEnvelope(env pickleEnvelope) ([]byte, error) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(env); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeEnvelope(data []byte) (pickleEnvelope, error) {
	var env pickleEnvelope
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&env); err != nil {
		return env, err
	}
	return env, nil
}

// --- Encoding / Decoding Helpers ---

func encodeMetaRef(m *ModelMeta) pickleMetaRef {
	if m == nil {
		return pickleMetaRef{}
	}
	return pickleMetaRef{AppLabel: m.AppLabel, ModelName: m.ModelName}
}

func decodeMetaRef(ref pickleMetaRef, reg *Registry) (*ModelMeta, error) {
	if ref.AppLabel == "" && ref.ModelName == "" {
		return nil, nil
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	m, ok := reg.GetModel(ref.AppLabel, ref.ModelName)
	if !ok || m == nil {
		return nil, dberr.NewFieldError(fmt.Sprintf("model %s.%s not found in registry", ref.AppLabel, ref.ModelName), nil)
	}
	return m, nil
}

func encodeFieldRef(f Field) *pickleFieldRef {
	if f == nil {
		return nil
	}
	var meta pickleMetaRef
	if m := f.ModelMeta(); m != nil {
		meta = encodeMetaRef(m)
	}
	return &pickleFieldRef{
		Meta:      meta,
		Attname:   f.Attname(),
		Name:      f.Name(),
		FieldType: f.InternalType(),
	}
}

func decodeFieldRef(ref *pickleFieldRef, reg *Registry) Field {
	if ref == nil {
		return nil
	}
	if ref.Meta.AppLabel != "" || ref.Meta.ModelName != "" {
		if m, err := decodeMetaRef(ref.Meta, reg); err == nil && m != nil {
			if f, ferr := m.GetField(ref.Attname); ferr == nil && f != nil {
				return f
			}
			if ref.Name != "" {
				if f, ferr := m.GetField(ref.Name); ferr == nil && f != nil {
					return f
				}
			}
		}
	}
	switch ref.FieldType {
	case "BooleanField":
		return NewBooleanField(ref.Name)
	case "IntegerField":
		return NewIntegerField(ref.Name)
	case "BigIntegerField":
		return NewBigIntegerField(ref.Name)
	case "FloatField":
		return NewFloatField(ref.Name)
	case "DecimalField":
		return NewDecimalField(ref.Name, 10, 2)
	case "CharField":
		return NewCharField(ref.Name)
	case "TextField":
		return NewTextField(ref.Name)
	case "DateField":
		return NewDateField(ref.Name)
	case "DateTimeField":
		return NewDateTimeField(ref.Name)
	case "TimeField":
		return NewTimeField(ref.Name)
	case "DurationField":
		return NewDurationField(ref.Name)
	case "BinaryField":
		return NewBinaryField(ref.Name)
	case "UUIDField":
		return NewUUIDField(ref.Name)
	case "JSONField":
		return NewJSONField(ref.Name)
	default:
		if ref.FieldType == "" && ref.Name == "" {
			return nil
		}
		return NewCharField(ref.Name)
	}
}

func encodeModel(m Model) (*pickleModel, error) {
	if isNilModel(m) {
		return nil, nil
	}
	meta := m.ModelMeta()
	if meta == nil {
		return nil, dberr.NewInterfaceError("model has nil ModelMeta", nil)
	}
	st := m.State()
	pm := &pickleModel{
		Meta:   encodeMetaRef(meta),
		Adding: st.Adding,
		DB:     st.DB,
	}
	for k := range st.DeferredFields {
		pm.Deferred = append(pm.Deferred, k)
	}
	for k := range st.UnsetFields {
		pm.UnsetFields = append(pm.UnsetFields, k)
	}
	fields := meta.ConcreteFields
	if len(fields) == 0 {
		fields = meta.LocalFields
	}
	for _, f := range fields {
		if st.IsDeferred(f.Attname()) || st.IsFieldUnset(f.Attname()) {
			continue
		}
		v, err := m.GetFieldValue(f.Attname())
		if err != nil {
			continue
		}
		pm.Fields = append(pm.Fields, pickleKV{Key: f.Attname(), Val: encodeVal(v)})
	}
	for k, v := range st.Annotations {
		pm.Annotations = append(pm.Annotations, pickleKV{Key: k, Val: encodeVal(v)})
	}
	for k, v := range st.Extra {
		pm.Extra = append(pm.Extra, pickleKV{Key: k, Val: encodeVal(v)})
	}
	return pm, nil
}

func decodeModel(pm *pickleModel, reg *Registry) (Model, error) {
	if pm == nil {
		return nil, nil
	}
	meta, err := decodeMetaRef(pm.Meta, reg)
	if err != nil {
		return nil, err
	}
	inst := newModelForMeta(meta)
	if inst == nil {
		return nil, dberr.NewInterfaceError(fmt.Sprintf("cannot instantiate model %s.%s", pm.Meta.AppLabel, pm.Meta.ModelName), nil)
	}
	for _, kv := range pm.Fields {
		v := decodeVal(kv.Val, nil, reg)
		if err := inst.SetFieldValue(kv.Key, v); err != nil {
			return nil, err
		}
	}
	st := inst.State()
	st.Adding = pm.Adding
	st.DB = pm.DB
	if len(pm.Deferred) > 0 {
		st.MarkDeferred(pm.Deferred...)
	}
	for _, u := range pm.UnsetFields {
		st.MarkFieldUnset(u)
	}
	for _, kv := range pm.Annotations {
		st.SetAnnotation(kv.Key, decodeVal(kv.Val, nil, reg))
	}
	for _, kv := range pm.Extra {
		st.SetExtra(kv.Key, decodeVal(kv.Val, nil, reg))
	}
	return inst, nil
}

func encodeQuerySet[T Model](qs *QuerySet[T]) *pickleQuerySet {
	if qs == nil {
		return nil
	}
	pqs := &pickleQuerySet{
		Meta:           encodeMetaRef(qs.meta),
		UsingAlias:     qs.usingAlias,
		Query:          encodeQuery(qs.query),
		HasResultCache: qs.hasResultCache,
		PrefetchDone:   qs.prefetchDone,
		StickyFilter:   qs.stickyFilter,
		ForWrite:       qs.forWrite,
	}
	if qs.hasResultCache {
		pqs.ResultCache = make([]*pickleModel, 0, len(qs.resultCache))
		for _, item := range qs.resultCache {
			if pm, err := encodeModel(item); err == nil && pm != nil {
				pqs.ResultCache = append(pqs.ResultCache, pm)
			}
		}
	}
	if len(qs.prefetchLookups) > 0 {
		pqs.PrefetchLookups = make([]*picklePrefetch, 0, len(qs.prefetchLookups))
		for _, p := range qs.prefetchLookups {
			if p != nil {
				pqs.PrefetchLookups = append(pqs.PrefetchLookups, encodePrefetch(p))
			}
		}
	}
	return pqs
}

func encodeAnyQuerySet(aqs AnyQuerySet) *pickleQuerySet {
	if aqs == nil {
		return nil
	}
	pqs := &pickleQuerySet{
		Meta:  encodeMetaRef(aqs.ModelMeta()),
		Query: encodeQuery(aqs.RawQuery()),
	}
	if db := aqs.DB(); db != nil {
		pqs.UsingAlias = db.Alias()
	}
	for _, p := range aqs.PrefetchLookups() {
		if p != nil {
			pqs.PrefetchLookups = append(pqs.PrefetchLookups, encodePrefetch(p))
		}
	}
	return pqs
}

func decodeQuerySet[T Model](pqs *pickleQuerySet, db *conn.DB, reg *Registry) (*QuerySet[T], error) {
	if pqs == nil {
		return nil, nil
	}
	meta, err := decodeMetaRef(pqs.Meta, reg)
	if err != nil {
		return nil, err
	}
	q, err := decodeQuery(pqs.Query, db, reg)
	if err != nil {
		return nil, err
	}
	qs := &QuerySet[T]{
		meta:           meta,
		db:             db,
		usingAlias:     pqs.UsingAlias,
		query:          q,
		hasResultCache: pqs.HasResultCache,
		prefetchDone:   pqs.PrefetchDone,
		stickyFilter:   pqs.StickyFilter,
		forWrite:       pqs.ForWrite,
	}
	if db != nil && qs.usingAlias == "" {
		qs.usingAlias = db.Alias()
	}
	if pqs.HasResultCache {
		qs.resultCache = make([]T, 0, len(pqs.ResultCache))
		for _, pm := range pqs.ResultCache {
			m, err := decodeModel(pm, reg)
			if err != nil {
				return nil, err
			}
			typed, err := castModel[T](m)
			if err != nil {
				return nil, err
			}
			qs.resultCache = append(qs.resultCache, typed)
		}
	}
	if len(pqs.PrefetchLookups) > 0 {
		qs.prefetchLookups = make([]*PrefetchSpec, 0, len(pqs.PrefetchLookups))
		for _, pp := range pqs.PrefetchLookups {
			spec, err := decodePrefetch(pp, db, reg)
			if err != nil {
				return nil, err
			}
			qs.prefetchLookups = append(qs.prefetchLookups, spec)
		}
	}
	return qs, nil
}

func encodePrefetch(p *PrefetchSpec) *picklePrefetch {
	if p == nil {
		return nil
	}
	pp := &picklePrefetch{
		PrefetchThrough: p.PrefetchThrough,
		PrefetchTo:      p.PrefetchTo,
		ToAttr:          p.ToAttr,
	}
	if p.Queryset != nil {
		pp.Queryset = encodeAnyQuerySet(p.Queryset)
	}
	if len(p.Querysets) > 0 {
		pp.Querysets = make([]*pickleQuerySet, 0, len(p.Querysets))
		for _, q := range p.Querysets {
			if q != nil {
				pp.Querysets = append(pp.Querysets, encodeAnyQuerySet(q))
			}
		}
	}
	return pp
}

func decodePrefetch(pp *picklePrefetch, db *conn.DB, reg *Registry) (*PrefetchSpec, error) {
	if pp == nil {
		return nil, nil
	}
	spec := &PrefetchSpec{
		PrefetchThrough: pp.PrefetchThrough,
		PrefetchTo:      pp.PrefetchTo,
		ToAttr:          pp.ToAttr,
	}
	if pp.Queryset != nil {
		qs, err := decodeQuerySet[Model](pp.Queryset, db, reg)
		if err != nil {
			return nil, err
		}
		spec.Queryset = qs
	}
	if len(pp.Querysets) > 0 {
		spec.Querysets = make([]AnyQuerySet, 0, len(pp.Querysets))
		for _, pqs := range pp.Querysets {
			qs, err := decodeQuerySet[Model](pqs, db, reg)
			if err != nil {
				return nil, err
			}
			spec.Querysets = append(spec.Querysets, qs)
		}
	}
	return spec, nil
}

func encodeQuery(q *Query) *pickleQuery {
	if q == nil {
		return nil
	}
	pq := &pickleQuery{
		HasModel:                          q.Model != nil,
		Model:                             encodeMetaRef(q.Model),
		AliasOrder:                        append([]string(nil), q.AliasOrder...),
		AliasPrefix:                       q.AliasPrefix,
		AliasSeq:                          q.AliasSeq,
		Where:                             encodeExpr(q.Where),
		AnnotationOrder:                   append([]string(nil), q.AnnotationOrder...),
		HasAnnotationMask:                 q.AnnotationMask != nil,
		ExtraSelectOrder:                  append([]string(nil), q.ExtraSelectOrder...),
		ExtraTables:                       append([]string(nil), q.ExtraTables...),
		ExtraOrderBy:                      append([]string(nil), q.ExtraOrderBy...),
		DefaultCols:                       q.DefaultCols,
		AliasCols:                         q.AliasCols,
		Distinct:                          q.Distinct,
		DistinctFields:                    append([]string(nil), q.DistinctFields...),
		AllowsGroupBySelectedPKsUnmanaged: q.AllowsGroupBySelectedPKsUnmanaged,
		DefaultOrdering:                   q.DefaultOrdering,
		Reversed:                          q.Reversed,
		LowMark:                           q.LowMark,
		GroupByAll:                        q.GroupByAll,
		HasSelectRelated:                  q.SelectRelated != nil,
		SelectRelatedAll:                  q.SelectRelatedAll,
		MaxDepth:                          q.MaxDepth,
		DeferredExistingIsDefer:           q.DeferredLoading.ExistingIsDefer,
		ValuesSelect:                      append([]string(nil), q.ValuesSelect...),
		ValuesMode:                        q.ValuesMode,
		SelectForUpdate:                   q.SelectForUpdate,
		ForUpdateNowait:                   q.ForUpdateNowait,
		ForUpdateSkipLock:                 q.ForUpdateSkipLock,
		ForUpdateOf:                       append([]string(nil), q.ForUpdateOf...),
		ForUpdateNoKey:                    q.ForUpdateNoKey,
		Combinator:                        q.Combinator,
		CombinatorAll:                     q.CombinatorAll,
		Subquery:                          q.Subquery,
		IsSummaryOnly:                     q.IsSummaryOnly,
		BaseTable:                         q.BaseTable,
		UsingAlias:                        q.UsingAlias,
		FilterIsSticky:                    q.FilterIsSticky,
	}
	if q.HighMark != nil {
		pq.HasHighMark = true
		pq.HighMark = *q.HighMark
	}
	for k, v := range q.AliasMap {
		pq.AliasMap = append(pq.AliasMap, pickleTableOrJoinAlias{
			Alias: k,
			Entry: encodeTableOrJoin(v),
		})
	}
	for k, v := range q.AliasRefcount {
		pq.AliasRefcount = append(pq.AliasRefcount, pickleKeyInt{Key: k, Val: v})
	}
	for k, v := range q.TableMap {
		pq.TableMap = append(pq.TableMap, pickleKeyStrings{Key: k, Vals: append([]string(nil), v...)})
	}
	for k := range q.UsedAliases {
		pq.UsedAliases = append(pq.UsedAliases, k)
	}
	for k, v := range q.ExternalAliases {
		pq.ExternalAliases = append(pq.ExternalAliases, pickleKeyBool{Key: k, Val: v})
	}
	for k, v := range q.Annotations {
		pq.Annotations = append(pq.Annotations, pickleKeyExpr{Key: k, Expr: encodeExpr(v)})
	}
	for k, v := range q.AnnotationMask {
		pq.AnnotationMask = append(pq.AnnotationMask, pickleKeyBool{Key: k, Val: v})
	}
	for k, v := range q.ExtraSelect {
		params := make([]pickleVal, len(v.Params))
		for i, p := range v.Params {
			params[i] = encodeVal(p)
		}
		pq.ExtraSelect = append(pq.ExtraSelect, pickleExtraSelectItem{Key: k, SQL: v.SQL, Params: params})
	}
	for _, s := range q.Select {
		pq.Select = append(pq.Select, encodeExpr(s))
	}
	for _, o := range q.OrderBy {
		pq.OrderBy = append(pq.OrderBy, encodeVal(o))
	}
	for _, g := range q.GroupBy {
		pq.GroupBy = append(pq.GroupBy, encodeExpr(g))
	}
	for k, v := range q.SelectRelated {
		pq.SelectRelated = append(pq.SelectRelated, pickleKV{Key: k, Val: encodeVal(v)})
	}
	for k := range q.DeferredLoading.Fields {
		pq.DeferredFields = append(pq.DeferredFields, k)
	}
	for k, v := range q.FilteredRelations {
		if v != nil {
			pq.FilteredRelations = append(pq.FilteredRelations, pickleKeyFilteredRel{
				Key: k,
				Rel: encodeFilteredRelation(v),
			})
		}
	}
	for _, cq := range q.CombinedQueries {
		pq.CombinedQueries = append(pq.CombinedQueries, encodeQuery(cq))
	}
	return pq
}

func decodeQuery(pq *pickleQuery, db *conn.DB, reg *Registry) (*Query, error) {
	if pq == nil {
		return nil, nil
	}
	var meta *ModelMeta
	if pq.HasModel {
		var err error
		meta, err = decodeMetaRef(pq.Model, reg)
		if err != nil {
			return nil, err
		}
	}
	q := NewQuery(meta)
	q.Registry = reg
	if reg != nil && reg.Config != nil {
		q.Config = reg.Config
	}
	q.DB = db
	q.AliasOrder = append([]string(nil), pq.AliasOrder...)
	q.AliasPrefix = pq.AliasPrefix
	q.AliasSeq = pq.AliasSeq
	q.AnnotationOrder = append([]string(nil), pq.AnnotationOrder...)
	q.ExtraSelectOrder = append([]string(nil), pq.ExtraSelectOrder...)
	q.ExtraTables = append([]string(nil), pq.ExtraTables...)
	q.ExtraOrderBy = append([]string(nil), pq.ExtraOrderBy...)
	q.DefaultCols = pq.DefaultCols
	q.AliasCols = pq.AliasCols
	q.Distinct = pq.Distinct
	q.DistinctFields = append([]string(nil), pq.DistinctFields...)
	q.AllowsGroupBySelectedPKsUnmanaged = pq.AllowsGroupBySelectedPKsUnmanaged
	q.DefaultOrdering = pq.DefaultOrdering
	q.Reversed = pq.Reversed
	q.LowMark = pq.LowMark
	if pq.HasHighMark {
		hm := pq.HighMark
		q.HighMark = &hm
	}
	q.GroupByAll = pq.GroupByAll
	q.SelectRelatedAll = pq.SelectRelatedAll
	q.MaxDepth = pq.MaxDepth
	q.DeferredLoading.ExistingIsDefer = pq.DeferredExistingIsDefer
	q.ValuesSelect = append([]string(nil), pq.ValuesSelect...)
	q.ValuesMode = pq.ValuesMode
	q.SelectForUpdate = pq.SelectForUpdate
	q.ForUpdateNowait = pq.ForUpdateNowait
	q.ForUpdateSkipLock = pq.ForUpdateSkipLock
	q.ForUpdateOf = append([]string(nil), pq.ForUpdateOf...)
	q.ForUpdateNoKey = pq.ForUpdateNoKey
	q.Combinator = pq.Combinator
	q.CombinatorAll = pq.CombinatorAll
	q.Subquery = pq.Subquery
	q.IsSummaryOnly = pq.IsSummaryOnly
	q.BaseTable = pq.BaseTable
	q.UsingAlias = pq.UsingAlias
	q.FilterIsSticky = pq.FilterIsSticky

	for _, entry := range pq.AliasMap {
		q.AliasMap[entry.Alias] = decodeTableOrJoin(entry.Entry, db, reg)
	}
	for _, kv := range pq.AliasRefcount {
		q.AliasRefcount[kv.Key] = kv.Val
	}
	for _, kv := range pq.TableMap {
		q.TableMap[kv.Key] = append([]string(nil), kv.Vals...)
	}
	for _, a := range pq.UsedAliases {
		q.UsedAliases[a] = struct{}{}
	}
	for _, kv := range pq.ExternalAliases {
		q.ExternalAliases[kv.Key] = kv.Val
	}
	if pq.Where != nil {
		if wn, ok := decodeExpr(pq.Where, db, reg).(*WhereNode); ok {
			q.Where = wn
		}
	}
	for _, kv := range pq.Annotations {
		q.Annotations[kv.Key] = decodeExpr(kv.Expr, db, reg)
	}
	if pq.HasAnnotationMask {
		q.AnnotationMask = make(map[string]bool, len(pq.AnnotationMask))
		for _, kv := range pq.AnnotationMask {
			q.AnnotationMask[kv.Key] = kv.Val
		}
	}
	for _, item := range pq.ExtraSelect {
		params := make([]any, len(item.Params))
		for i, p := range item.Params {
			params[i] = decodeVal(p, db, reg)
		}
		q.ExtraSelect[item.Key] = ExtraSelectItem{SQL: item.SQL, Params: params}
	}
	for _, s := range pq.Select {
		q.Select = append(q.Select, decodeExpr(s, db, reg))
	}
	for _, o := range pq.OrderBy {
		q.OrderBy = append(q.OrderBy, decodeVal(o, db, reg))
	}
	for _, g := range pq.GroupBy {
		q.GroupBy = append(q.GroupBy, decodeExpr(g, db, reg))
	}
	if pq.HasSelectRelated {
		q.SelectRelated = make(map[string]any, len(pq.SelectRelated))
		for _, kv := range pq.SelectRelated {
			q.SelectRelated[kv.Key] = decodeVal(kv.Val, db, reg)
		}
	}
	if len(pq.DeferredFields) > 0 {
		q.DeferredLoading.Fields = make(map[string]struct{}, len(pq.DeferredFields))
		for _, f := range pq.DeferredFields {
			q.DeferredLoading.Fields[f] = struct{}{}
		}
	}
	for _, kr := range pq.FilteredRelations {
		q.FilteredRelations[kr.Key] = decodeFilteredRelation(kr.Rel, db, reg)
	}
	for _, cq := range pq.CombinedQueries {
		subQ, err := decodeQuery(cq, db, reg)
		if err != nil {
			return nil, err
		}
		q.CombinedQueries = append(q.CombinedQueries, subQ)
	}
	return q, nil
}

func encodeTableOrJoin(tj TableOrJoin) pickleTableOrJoin {
	switch v := tj.(type) {
	case *BaseTable:
		return pickleTableOrJoin{
			Kind:       "base",
			TableName:  v.TableName,
			TableAlias: v.TableAlias,
		}
	case *Join:
		ptj := pickleTableOrJoin{
			Kind:             "join",
			TableName:        v.TableName,
			ParentAlias:      v.ParentAlias,
			TableAlias:       v.TableAlias,
			JoinType:         string(v.JoinType),
			Direct:           v.Direct,
			Nullable:         v.Nullable,
			FilteredRelation: encodeFilteredRelation(v.FilteredRelation),
			ExtraCond:        encodeExpr(v.ExtraCond),
		}
		if v.JoinField != nil {
			ptj.JoinFieldName = v.JoinField.Name()
			if m := v.JoinField.ModelMeta(); m != nil {
				ptj.JoinFieldMeta = encodeMetaRef(m)
			}
		}
		for _, pair := range v.JoinFields {
			var p0, p1 pickleFieldRef
			if r0 := encodeFieldRef(pair[0]); r0 != nil {
				p0 = *r0
			}
			if r1 := encodeFieldRef(pair[1]); r1 != nil {
				p1 = *r1
			}
			ptj.JoinFields = append(ptj.JoinFields, [2]pickleFieldRef{p0, p1})
		}
		return ptj
	default:
		return pickleTableOrJoin{}
	}
}

func decodeTableOrJoin(ptj pickleTableOrJoin, db *conn.DB, reg *Registry) TableOrJoin {
	switch ptj.Kind {
	case "base":
		return &BaseTable{TableName: ptj.TableName, TableAlias: ptj.TableAlias}
	case "join":
		j := &Join{
			TableName:        ptj.TableName,
			ParentAlias:      ptj.ParentAlias,
			TableAlias:       ptj.TableAlias,
			JoinType:         types.JoinType(ptj.JoinType),
			Direct:           ptj.Direct,
			Nullable:         ptj.Nullable,
			FilteredRelation: decodeFilteredRelation(ptj.FilteredRelation, db, reg),
			ExtraCond:        decodeExpr(ptj.ExtraCond, db, reg),
		}
		if m, err := decodeMetaRef(ptj.JoinFieldMeta, reg); err == nil && m != nil {
			if f, ferr := m.GetField(ptj.JoinFieldName); ferr == nil && f != nil {
				if rf, ok := f.(RelatedField); ok {
					j.JoinField = rf
				}
			}
			if j.JoinField == nil {
				for _, rel := range m.RelatedObjects {
					if rel != nil && rel.Field() != nil && rel.Field().Name() == ptj.JoinFieldName {
						j.JoinField = rel.Field()
						break
					}
				}
			}
		}
		for _, pair := range ptj.JoinFields {
			j.JoinFields = append(j.JoinFields, [2]Field{
				decodeFieldRef(&pair[0], reg),
				decodeFieldRef(&pair[1], reg),
			})
		}
		return j
	default:
		return nil
	}
}

func encodeFilteredRelation(fr *FilteredRelation) *pickleFilteredRelation {
	if fr == nil {
		return nil
	}
	return &pickleFilteredRelation{
		RelationName: fr.RelationName,
		Condition:    encodeQNode(fr.Condition),
		Alias:        fr.Alias,
	}
}

func decodeFilteredRelation(pfr *pickleFilteredRelation, db *conn.DB, reg *Registry) *FilteredRelation {
	if pfr == nil {
		return nil
	}
	return &FilteredRelation{
		RelationName: pfr.RelationName,
		Condition:    decodeQNode(pfr.Condition, db, reg),
		Alias:        pfr.Alias,
	}
}

func encodeQNode(q *QNode) *pickleQNode {
	if q == nil {
		return nil
	}
	pq := &pickleQNode{
		Connector: string(q.Connector),
		Negated:   q.Negated,
	}
	for _, ch := range q.Children {
		pq.Children = append(pq.Children, encodeVal(ch))
	}
	return pq
}

func decodeQNode(pq *pickleQNode, db *conn.DB, reg *Registry) *QNode {
	if pq == nil {
		return nil
	}
	children := make([]QItem, 0, len(pq.Children))
	for _, ch := range pq.Children {
		v := decodeVal(ch, db, reg)
		if qi, ok := v.(QItem); ok {
			children = append(children, qi)
		}
	}
	return &QNode{
		Connector: types.Connector(pq.Connector),
		Negated:   pq.Negated,
		Children:  children,
	}
}

func encodeVal(v any) pickleVal {
	if v == nil {
		return pickleVal{Tag: "nil"}
	}
	switch x := v.(type) {
	case bool:
		return pickleVal{Tag: "bool", B: x}
	case int:
		return pickleVal{Tag: "int", I: int64(x)}
	case int8:
		return pickleVal{Tag: "int8", I: int64(x)}
	case int16:
		return pickleVal{Tag: "int16", I: int64(x)}
	case int32:
		return pickleVal{Tag: "int32", I: int64(x)}
	case int64:
		return pickleVal{Tag: "int64", I: x}
	case uint:
		return pickleVal{Tag: "uint", U: uint64(x)}
	case uint8:
		return pickleVal{Tag: "uint8", U: uint64(x)}
	case uint16:
		return pickleVal{Tag: "uint16", U: uint64(x)}
	case uint32:
		return pickleVal{Tag: "uint32", U: uint64(x)}
	case uint64:
		return pickleVal{Tag: "uint64", U: x}
	case float32:
		return pickleVal{Tag: "float32", F: float64(x)}
	case float64:
		return pickleVal{Tag: "float64", F: x}
	case string:
		return pickleVal{Tag: "string", S: x}
	case []byte:
		return pickleVal{Tag: "bytes", Bytes: append([]byte(nil), x...)}
	case time.Time:
		return pickleVal{Tag: "time", Time: x}
	case types.Date:
		return pickleVal{Tag: "date", Time: x.Time()}
	case types.Time:
		return pickleVal{Tag: "dtime", S: x.String()}
	case types.Duration:
		return pickleVal{Tag: "duration", I: int64(x)}
	case types.Decimal:
		return pickleVal{Tag: "decimal", S: x.String()}
	case types.UUID:
		return pickleVal{Tag: "uuid", S: x.String()}
	case types.Null[int64]:
		return pickleVal{Tag: "null_int64", Valid: x.Valid, I: x.V}
	case types.Null[string]:
		return pickleVal{Tag: "null_string", Valid: x.Valid, S: x.V}
	case types.Null[float64]:
		return pickleVal{Tag: "null_float64", Valid: x.Valid, F: x.V}
	case types.Null[bool]:
		return pickleVal{Tag: "null_bool", Valid: x.Valid, B: x.V}
	case types.Null[time.Time]:
		return pickleVal{Tag: "null_time", Valid: x.Valid, Time: x.V}
	case types.Null[types.Date]:
		return pickleVal{Tag: "null_date", Valid: x.Valid, Time: x.V.Time()}
	case types.Null[types.Time]:
		return pickleVal{Tag: "null_dtime", Valid: x.Valid, S: x.V.String()}
	case types.Null[types.Duration]:
		return pickleVal{Tag: "null_duration", Valid: x.Valid, I: int64(x.V)}
	case types.Null[types.Decimal]:
		return pickleVal{Tag: "null_decimal", Valid: x.Valid, S: x.V.String()}
	case types.Null[types.UUID]:
		return pickleVal{Tag: "null_uuid", Valid: x.Valid, S: x.V.String()}
	case types.Connector:
		return pickleVal{Tag: "connector", S: string(x)}
	case types.JoinType:
		return pickleVal{Tag: "jointype", S: string(x)}
	case Predicate:
		return pickleVal{Tag: "predicate", S: x.Path, Slice: []pickleVal{encodeVal(x.Value)}}
	case *QNode:
		return pickleVal{Tag: "qnode", QNode: encodeQNode(x)}
	case *Query:
		return pickleVal{Tag: "query", Query: encodeQuery(x)}
	case AnyQuerySet:
		return pickleVal{Tag: "anyqs", Query: encodeQuery(x.RawQuery())}
	case *ValuesQuerySet:
		if x == nil {
			return pickleVal{Tag: "nil"}
		}
		return pickleVal{Tag: "valuesqs", Query: encodeQuery(x.RawQuery())}
	case Expression:
		return pickleVal{Tag: "expr", Expr: encodeExpr(x)}
	case Model:
		if isNilModel(x) {
			return pickleVal{Tag: "nil"}
		}
		pm, err := encodeModel(x)
		if err != nil {
			return pickleVal{Tag: "nil"}
		}
		return pickleVal{Tag: "model", Model: pm}
	case *ModelMeta:
		ref := encodeMetaRef(x)
		return pickleVal{Tag: "modelmeta", MetaRef: &ref}
	case Field:
		return pickleVal{Tag: "field", FieldRef: encodeFieldRef(x)}
	case KV:
		items := make([]pickleKV, 0, len(x))
		for k, val := range x {
			items = append(items, pickleKV{Key: k, Val: encodeVal(val)})
		}
		return pickleVal{Tag: "kv", KV: items}
	case map[string]any:
		items := make([]pickleKV, 0, len(x))
		for k, val := range x {
			items = append(items, pickleKV{Key: k, Val: encodeVal(val)})
		}
		return pickleVal{Tag: "map", Map: items}
	case []any:
		items := make([]pickleVal, len(x))
		for i, item := range x {
			items[i] = encodeVal(item)
		}
		return pickleVal{Tag: "slice", Slice: items}
	case []string:
		items := make([]pickleVal, len(x))
		for i, item := range x {
			items[i] = encodeVal(item)
		}
		return pickleVal{Tag: "strings", Slice: items}
	case []int64:
		items := make([]pickleVal, len(x))
		for i, item := range x {
			items[i] = encodeVal(item)
		}
		return pickleVal{Tag: "int64s", Slice: items}
	case []int:
		items := make([]pickleVal, len(x))
		for i, item := range x {
			items[i] = encodeVal(item)
		}
		return pickleVal{Tag: "ints", Slice: items}
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice {
		items := make([]pickleVal, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			items[i] = encodeVal(rv.Index(i).Interface())
		}
		return pickleVal{Tag: "slice", Slice: items}
	}
	return pickleVal{Tag: "string", S: fmt.Sprint(v)}
}

func decodeVal(pv pickleVal, db *conn.DB, reg *Registry) any {
	switch pv.Tag {
	case "", "nil":
		return nil
	case "bool":
		return pv.B
	case "int":
		return int(pv.I)
	case "int8":
		return int8(pv.I)
	case "int16":
		return int16(pv.I)
	case "int32":
		return int32(pv.I)
	case "int64":
		return pv.I
	case "uint":
		return uint(pv.U)
	case "uint8":
		return uint8(pv.U)
	case "uint16":
		return uint16(pv.U)
	case "uint32":
		return uint32(pv.U)
	case "uint64":
		return pv.U
	case "float32":
		return float32(pv.F)
	case "float64":
		return pv.F
	case "string":
		return pv.S
	case "bytes":
		return append([]byte(nil), pv.Bytes...)
	case "time":
		return pv.Time
	case "date":
		return types.DateFromTime(pv.Time)
	case "dtime":
		t, _ := types.ParseTime(pv.S)
		return t
	case "duration":
		return types.Duration(pv.I)
	case "decimal":
		d, _ := types.ParseDecimal(pv.S)
		return d
	case "uuid":
		u, _ := types.ParseUUID(pv.S)
		return u
	case "null_int64":
		return types.Null[int64]{V: pv.I, Valid: pv.Valid}
	case "null_string":
		return types.Null[string]{V: pv.S, Valid: pv.Valid}
	case "null_float64":
		return types.Null[float64]{V: pv.F, Valid: pv.Valid}
	case "null_bool":
		return types.Null[bool]{V: pv.B, Valid: pv.Valid}
	case "null_time":
		return types.Null[time.Time]{V: pv.Time, Valid: pv.Valid}
	case "null_date":
		return types.Null[types.Date]{V: types.DateFromTime(pv.Time), Valid: pv.Valid}
	case "null_dtime":
		t, _ := types.ParseTime(pv.S)
		return types.Null[types.Time]{V: t, Valid: pv.Valid}
	case "null_duration":
		return types.Null[types.Duration]{V: types.Duration(pv.I), Valid: pv.Valid}
	case "null_decimal":
		d, _ := types.ParseDecimal(pv.S)
		return types.Null[types.Decimal]{V: d, Valid: pv.Valid}
	case "null_uuid":
		u, _ := types.ParseUUID(pv.S)
		return types.Null[types.UUID]{V: u, Valid: pv.Valid}
	case "connector":
		return types.Connector(pv.S)
	case "jointype":
		return types.JoinType(pv.S)
	case "predicate":
		var val any
		if len(pv.Slice) > 0 {
			val = decodeVal(pv.Slice[0], db, reg)
		}
		return Predicate{Path: pv.S, Value: val}
	case "qnode":
		return decodeQNode(pv.QNode, db, reg)
	case "query", "anyqs", "valuesqs":
		q, _ := decodeQuery(pv.Query, db, reg)
		return q
	case "expr":
		return decodeExpr(pv.Expr, db, reg)
	case "model":
		m, _ := decodeModel(pv.Model, reg)
		return m
	case "modelmeta":
		if pv.MetaRef != nil {
			m, _ := decodeMetaRef(*pv.MetaRef, reg)
			return m
		}
		return nil
	case "field":
		return decodeFieldRef(pv.FieldRef, reg)
	case "kv":
		kv := make(KV, len(pv.KV))
		for _, item := range pv.KV {
			kv[item.Key] = decodeVal(item.Val, db, reg)
		}
		return kv
	case "map":
		m := make(map[string]any, len(pv.Map))
		for _, item := range pv.Map {
			m[item.Key] = decodeVal(item.Val, db, reg)
		}
		return m
	case "slice":
		out := make([]any, len(pv.Slice))
		for i, item := range pv.Slice {
			out[i] = decodeVal(item, db, reg)
		}
		return out
	case "strings":
		out := make([]string, len(pv.Slice))
		for i, item := range pv.Slice {
			out[i] = fmt.Sprint(decodeVal(item, db, reg))
		}
		return out
	case "int64s":
		out := make([]int64, len(pv.Slice))
		for i, item := range pv.Slice {
			if n, ok := decodeVal(item, db, reg).(int64); ok {
				out[i] = n
			}
		}
		return out
	case "ints":
		out := make([]int, len(pv.Slice))
		for i, item := range pv.Slice {
			if n, ok := decodeVal(item, db, reg).(int); ok {
				out[i] = n
			}
		}
		return out
	default:
		return nil
	}
}

func encodeExpr(e Expression) *pickleExpr {
	if e == nil {
		return nil
	}
	outF, _ := e.GetOutputField()
	pe := &pickleExpr{Out: encodeFieldRef(outF)}
	switch x := e.(type) {
	case *WhereNode:
		pe.Kind = "WhereNode"
		pe.Connector = string(x.Connector)
		pe.Negated = x.Negated
		pe.Resolved = x.Resolved
		for _, ch := range x.Children {
			pe.Children = append(pe.Children, encodeExpr(ch))
		}
	case *NothingNode:
		pe.Kind = "NothingNode"
	case *ExtraWhere:
		pe.Kind = "ExtraWhere"
		pe.SQLs = append([]string(nil), x.SQLs...)
		for _, p := range x.Params {
			pe.Params = append(pe.Params, encodeVal(p))
		}
	case *Col:
		pe.Kind = "Col"
		pe.Alias = x.Alias
		pe.Target = encodeFieldRef(x.Target)
	case *Value:
		pe.Kind = "Value"
		pe.Val = encodeVal(x.Val)
		pe.ForSave = x.ForSave
	case *FExpr:
		pe.Kind = "FExpr"
		pe.Name = x.Name
	case *SliceExpr:
		pe.Kind = "SliceExpr"
		pe.LHS = encodeExpr(x.LHS)
		pe.Start = x.Start
		pe.Stop = x.Stop
		pe.HasStop = x.HasStop
	case *OuterRefExpr:
		pe.Kind = "OuterRefExpr"
		pe.Name = x.Name
		pe.Level = x.Level
	case *ResolvedOuterRef:
		pe.Kind = "ResolvedOuterRef"
		pe.Name = x.Name
		pe.Level = x.Level
	case *CombinedExpression:
		pe.Kind = "CombinedExpression"
		pe.LHS = encodeExpr(x.LHS)
		pe.Op = x.Connector
		pe.RHS = encodeExpr(x.RHS)
	case *ExpressionWrapper:
		pe.Kind = "ExpressionWrapper"
		pe.LHS = encodeExpr(x.Expr)
		pe.Item = encodeVal(x.Item)
	case *Aggregate:
		pe.Kind = "Aggregate"
		pe.Function = x.Function
		pe.Template = x.Template
		pe.ArgJoiner = x.ArgJoiner
		pe.Extra = copyStringMap(x.Extra)
		pe.WindowCompatible = x.WindowCompatible
		pe.ForceAggregate = x.ForceAggregate
		pe.DisallowedDefault = x.DisallowedDefault
		for _, se := range x.Expressions {
			pe.Expressions = append(pe.Expressions, encodeExpr(se))
		}
		pe.Distinct = x.Distinct
		pe.Filter = encodeQNode(x.Filter)
		pe.FilterExpr = encodeExpr(x.FilterExpr)
		pe.Default = encodeExpr(x.Default)
		pe.HasAggDefault = x.HasAggDefault
		pe.Sample = x.Sample
		pe.AllowDistinct = x.AllowDistinct
		for _, ob := range x.OrderBy {
			pe.AggOrderBy = append(pe.AggOrderBy, encodeExpr(ob))
		}
	case *Func:
		pe.Kind = "Func"
		pe.Function = x.Function
		pe.Template = x.Template
		pe.ArgJoiner = x.ArgJoiner
		pe.Extra = copyStringMap(x.Extra)
		pe.WindowCompatible = x.WindowCompatible
		pe.ForceAggregate = x.ForceAggregate
		pe.DisallowedDefault = x.DisallowedDefault
		for _, se := range x.Expressions {
			pe.Expressions = append(pe.Expressions, encodeExpr(se))
		}
	case *When:
		pe.Kind = "When"
		pe.Condition = encodeVal(x.Condition)
		pe.CondExpr = encodeExpr(x.CondExpr)
		pe.Then = encodeExpr(x.Then)
	case *Case:
		pe.Kind = "Case"
		for _, w := range x.Cases {
			pe.Cases = append(pe.Cases, encodeExpr(w))
		}
		pe.Default = encodeExpr(x.Default)
	case *Exists:
		pe.Kind = "Exists"
		pe.SubQuery = encodeQuery(x.Query)
		pe.Template = x.Template
		pe.Negated = x.Negated
	case *Subquery:
		pe.Kind = "Subquery"
		pe.SubQuery = encodeQuery(x.Query)
		pe.Template = x.Template
	case *RawSQL:
		pe.Kind = "RawSQL"
		pe.SQL = x.SQL
		for _, p := range x.Params {
			pe.Params = append(pe.Params, encodeVal(p))
		}
	case *OrderBy:
		pe.Kind = "OrderBy"
		pe.LHS = encodeExpr(x.Expr)
		pe.Descending = x.Descending
		pe.NullsFirst = x.NullsFirst
		pe.NullsLast = x.NullsLast
	case *Ref:
		pe.Kind = "Ref"
		pe.Name = x.Refs
		pe.Source = encodeExpr(x.Source)
	case *Star:
		pe.Kind = "Star"
	case *DatabaseDefault:
		pe.Kind = "DatabaseDefault"
	case *NegatedExpression:
		pe.Kind = "NegatedExpression"
		pe.LHS = encodeExpr(x.Inner)
	case *OrderByList:
		pe.Kind = "OrderByList"
		for _, se := range x.Expressions {
			pe.Expressions = append(pe.Expressions, encodeExpr(se))
		}
	case *ExpressionList:
		pe.Kind = "ExpressionList"
		for _, se := range x.Expressions {
			pe.Expressions = append(pe.Expressions, encodeExpr(se))
		}
	case *YearLookupExpr:
		pe.Kind = "YearLookupExpr"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *InLookup:
		pe.Kind = "InLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *RangeLookup:
		pe.Kind = "RangeLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *IsNullLookup:
		pe.Kind = "IsNullLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
		pe.CanUseNoneAsRHS = x.CanUseNoneAsRHSFlag
	case *RegexLookup:
		pe.Kind = "RegexLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *JSONExactLookup:
		pe.Kind = "JSONExactLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *JSONHasKeyLookup:
		pe.Kind = "JSONHasKeyLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *JSONContainsLookup:
		pe.Kind = "JSONContainsLookup"
		fillBuiltinLookup(&x.BuiltinLookup, pe)
	case *BuiltinLookup:
		pe.Kind = "BuiltinLookup"
		fillBuiltinLookup(x, pe)
	case *Transform:
		pe.Kind = "Transform"
		pe.LookupName = x.LookupName
		pe.ClassName = x.ClassName
		pe.LHS = encodeExpr(x.Lhs)
		pe.TZName = x.TZName
		pe.Template = x.Template
		pe.IsJSONKeyTransform = x.IsJSONKeyTransform
		pe.Bilateral = x.Bilateral
	case *TupleExpr:
		pe.Kind = "TupleExpr"
		for _, se := range x.Exprs {
			pe.Expressions = append(pe.Expressions, encodeExpr(se))
		}
	case *TupleLookup:
		pe.Kind = "TupleLookup"
		pe.LookupName = x.Name
		for _, lhs := range x.LHSExprs {
			pe.LHSExprs = append(pe.LHSExprs, encodeExpr(lhs))
		}
		pe.RhsVal = encodeVal(x.RHSRaw)
		for _, item := range x.RHSTuple {
			pe.RHSTuple = append(pe.RHSTuple, encodeVal(item))
		}
		for _, tup := range x.RHSTuples {
			row := make([]pickleVal, len(tup))
			for i, item := range tup {
				row[i] = encodeVal(item)
			}
			pe.RHSTuples = append(pe.RHSTuples, row)
		}
		pe.RHSSubquery = encodeExpr(x.RHSSubquery)
		pe.RHSIsNull = x.RHSIsNull
		pe.LHSStr = x.LHSStr
		for _, tf := range x.TargetFields {
			if ref := encodeFieldRef(tf); ref != nil {
				pe.TargetFields = append(pe.TargetFields, *ref)
			}
		}
		if x.TargetMeta != nil {
			mr := encodeMetaRef(x.TargetMeta)
			pe.TargetMeta = &mr
		}
		pe.FromRelation = x.FromRelation
	case *WindowFrame:
		pe.Kind = "WindowFrame"
		pe.FrameType = x.FrameType
		if x.Start != nil {
			pe.FrameStart = encodeVal(*x.Start)
		}
		if x.End != nil {
			pe.FrameEnd = encodeVal(*x.End)
		}
		pe.Exclusion = string(x.Exclusion)
	case *Window:
		pe.Kind = "Window"
		pe.LHS = encodeExpr(x.Expr)
		for _, p := range x.PartitionBy {
			pe.PartitionBy = append(pe.PartitionBy, encodeExpr(p))
		}
		for _, o := range x.OrderBy {
			pe.AggOrderBy = append(pe.AggOrderBy, encodeExpr(o))
		}
		pe.Frame = encodeExpr(x.Frame)
	}
	return pe
}

func fillBuiltinLookup(l *BuiltinLookup, pe *pickleExpr) {
	pe.LookupName = l.Name
	pe.LHS = encodeExpr(l.Lhs)
	pe.RhsVal = encodeVal(l.Rhs)
	pe.RhsIsExpr = l.RhsIsExpr
	pe.Bilateral = l.BilateralApplied
	pe.CanUseNoneAsRHS = l.CanUseNoneAsRHSFlag
	pe.TypeTag = l.TypeTag
}

func decodeBuiltinLookup(pe *pickleExpr, db *conn.DB, reg *Registry, outF Field) BuiltinLookup {
	rhs := decodeVal(pe.RhsVal, db, reg)
	return BuiltinLookup{
		BaseExpression:      BaseExpression{OutputField: outF},
		Name:                pe.LookupName,
		Lhs:                 decodeExpr(pe.LHS, db, reg),
		Rhs:                 rhs,
		RhsIsExpr:           pe.RhsIsExpr,
		BilateralApplied:    pe.Bilateral,
		CanUseNoneAsRHSFlag: pe.CanUseNoneAsRHS,
		TypeTag:             pe.TypeTag,
	}
}

func decodeExpr(pe *pickleExpr, db *conn.DB, reg *Registry) Expression {
	if pe == nil {
		return nil
	}
	outF := decodeFieldRef(pe.Out, reg)
	switch pe.Kind {
	case "WhereNode":
		children := make([]Expression, 0, len(pe.Children))
		for _, ch := range pe.Children {
			children = append(children, decodeExpr(ch, db, reg))
		}
		return &WhereNode{
			BaseExpression: BaseExpression{OutputField: outF},
			Connector:      types.Connector(pe.Connector),
			Negated:        pe.Negated,
			Children:       children,
			Resolved:       pe.Resolved,
		}
	case "NothingNode":
		return &NothingNode{BaseExpression: BaseExpression{OutputField: outF}}
	case "ExtraWhere":
		params := make([]any, len(pe.Params))
		for i, p := range pe.Params {
			params[i] = decodeVal(p, db, reg)
		}
		return &ExtraWhere{
			BaseExpression: BaseExpression{OutputField: outF},
			SQLs:           append([]string(nil), pe.SQLs...),
			Params:         params,
		}
	case "Col":
		return &Col{
			BaseExpression: BaseExpression{OutputField: outF},
			Alias:          pe.Alias,
			Target:         decodeFieldRef(pe.Target, reg),
		}
	case "Value":
		return &Value{
			BaseExpression: BaseExpression{OutputField: outF},
			Val:            decodeVal(pe.Val, db, reg),
			ForSave:        pe.ForSave,
		}
	case "FExpr":
		return &FExpr{
			BaseExpression: BaseExpression{OutputField: outF},
			Name:           pe.Name,
		}
	case "SliceExpr":
		return &SliceExpr{
			BaseExpression: BaseExpression{OutputField: outF},
			LHS:            decodeExpr(pe.LHS, db, reg),
			Start:          pe.Start,
			Stop:           pe.Stop,
			HasStop:        pe.HasStop,
		}
	case "OuterRefExpr":
		return &OuterRefExpr{
			BaseExpression: BaseExpression{OutputField: outF},
			Name:           pe.Name,
			Level:          pe.Level,
		}
	case "ResolvedOuterRef":
		return &ResolvedOuterRef{
			BaseExpression: BaseExpression{OutputField: outF},
			Name:           pe.Name,
			Level:          pe.Level,
		}
	case "CombinedExpression":
		return &CombinedExpression{
			BaseExpression: BaseExpression{OutputField: outF},
			LHS:            decodeExpr(pe.LHS, db, reg),
			Connector:      pe.Op,
			RHS:            decodeExpr(pe.RHS, db, reg),
		}
	case "ExpressionWrapper":
		ex := decodeExpr(pe.LHS, db, reg)
		it, _ := decodeVal(pe.Item, db, reg).(QItem)
		if it == nil {
			it = ex
		}
		return &ExpressionWrapper{
			BaseExpression: BaseExpression{OutputField: outF},
			Expr:           ex,
			Item:           it,
		}
	case "Func":
		exprs := make([]Expression, 0, len(pe.Expressions))
		for _, se := range pe.Expressions {
			exprs = append(exprs, decodeExpr(se, db, reg))
		}
		if kind, ok := pe.Extra["_trunc_kind"]; ok && pe.Function == "TRUNC" && len(exprs) > 0 {
			return newDateTruncFunc(exprs[0], kind, pe.Extra["_trunc_datetime"] == "true", pe.Extra["_trunc_tz"])
		}
		return &Func{
			BaseExpression:    BaseExpression{OutputField: outF},
			Function:          pe.Function,
			Template:          pe.Template,
			ArgJoiner:         pe.ArgJoiner,
			Expressions:       exprs,
			Extra:             copyStringMap(pe.Extra),
			WindowCompatible:  pe.WindowCompatible,
			ForceAggregate:    pe.ForceAggregate,
			DisallowedDefault: pe.DisallowedDefault,
		}
	case "Aggregate":
		exprs := make([]Expression, 0, len(pe.Expressions))
		for _, se := range pe.Expressions {
			exprs = append(exprs, decodeExpr(se, db, reg))
		}
		obs := make([]*OrderBy, 0, len(pe.AggOrderBy))
		for _, oe := range pe.AggOrderBy {
			if ob, ok := decodeExpr(oe, db, reg).(*OrderBy); ok {
				obs = append(obs, ob)
			}
		}
		return &Aggregate{
			Func: Func{
				BaseExpression:    BaseExpression{OutputField: outF},
				Function:          pe.Function,
				Template:          pe.Template,
				ArgJoiner:         pe.ArgJoiner,
				Expressions:       exprs,
				Extra:             copyStringMap(pe.Extra),
				WindowCompatible:  pe.WindowCompatible,
				ForceAggregate:    pe.ForceAggregate,
				DisallowedDefault: pe.DisallowedDefault,
			},
			Distinct:      pe.Distinct,
			Filter:        decodeQNode(pe.Filter, db, reg),
			FilterExpr:    decodeExpr(pe.FilterExpr, db, reg),
			Default:       decodeExpr(pe.Default, db, reg),
			HasAggDefault: pe.HasAggDefault,
			Sample:        pe.Sample,
			AllowDistinct: pe.AllowDistinct,
			OrderBy:       obs,
		}
	case "When":
		cond, _ := decodeVal(pe.Condition, db, reg).(QItem)
		return &When{
			BaseExpression: BaseExpression{OutputField: outF},
			Condition:      cond,
			CondExpr:       decodeExpr(pe.CondExpr, db, reg),
			Then:           decodeExpr(pe.Then, db, reg),
		}
	case "Case":
		cases := make([]*When, 0, len(pe.Cases))
		for _, ce := range pe.Cases {
			if w, ok := decodeExpr(ce, db, reg).(*When); ok {
				cases = append(cases, w)
			}
		}
		return &Case{
			BaseExpression: BaseExpression{OutputField: outF},
			Cases:          cases,
			Default:        decodeExpr(pe.Default, db, reg),
		}
	case "Subquery":
		subQ, _ := decodeQuery(pe.SubQuery, db, reg)
		return &Subquery{
			BaseExpression: BaseExpression{OutputField: outF},
			Query:          subQ,
			Template:       pe.Template,
		}
	case "Exists":
		subQ, _ := decodeQuery(pe.SubQuery, db, reg)
		return &Exists{
			Subquery: Subquery{
				BaseExpression: BaseExpression{OutputField: outF},
				Query:          subQ,
				Template:       pe.Template,
			},
			Negated: pe.Negated,
		}
	case "RawSQL":
		params := make([]any, len(pe.Params))
		for i, p := range pe.Params {
			params[i] = decodeVal(p, db, reg)
		}
		return &RawSQL{
			BaseExpression: BaseExpression{OutputField: outF},
			SQL:            pe.SQL,
			Params:         params,
		}
	case "OrderBy":
		return &OrderBy{
			BaseExpression: BaseExpression{OutputField: outF},
			Expr:           decodeExpr(pe.LHS, db, reg),
			Descending:     pe.Descending,
			NullsFirst:     pe.NullsFirst,
			NullsLast:      pe.NullsLast,
		}
	case "Ref":
		return &Ref{
			BaseExpression: BaseExpression{OutputField: outF},
			Refs:           pe.Name,
			Source:         decodeExpr(pe.Source, db, reg),
		}
	case "Star":
		return &Star{BaseExpression: BaseExpression{OutputField: outF}}
	case "DatabaseDefault":
		return &DatabaseDefault{BaseExpression: BaseExpression{OutputField: outF}}
	case "NegatedExpression":
		return &NegatedExpression{
			BaseExpression: BaseExpression{OutputField: outF},
			Inner:          decodeExpr(pe.LHS, db, reg),
		}
	case "ExpressionList":
		exprs := make([]Expression, 0, len(pe.Expressions))
		for _, se := range pe.Expressions {
			exprs = append(exprs, decodeExpr(se, db, reg))
		}
		return &ExpressionList{
			BaseExpression: BaseExpression{OutputField: outF},
			Expressions:    exprs,
		}
	case "OrderByList":
		exprs := make([]Expression, 0, len(pe.Expressions))
		for _, se := range pe.Expressions {
			exprs = append(exprs, decodeExpr(se, db, reg))
		}
		return &OrderByList{
			ExpressionList: ExpressionList{
				BaseExpression: BaseExpression{OutputField: outF},
				Expressions:    exprs,
			},
		}
	case "YearLookupExpr":
		return &YearLookupExpr{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "InLookup":
		return &InLookup{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "RangeLookup":
		return &RangeLookup{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "IsNullLookup":
		bl := decodeBuiltinLookup(pe, db, reg, outF)
		return &IsNullLookup{BuiltinLookup: bl, CanUseNoneAsRHSFlag: pe.CanUseNoneAsRHS}
	case "RegexLookup":
		return &RegexLookup{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "JSONExactLookup":
		return &JSONExactLookup{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "JSONHasKeyLookup":
		return &JSONHasKeyLookup{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "JSONContainsLookup":
		return &JSONContainsLookup{BuiltinLookup: decodeBuiltinLookup(pe, db, reg, outF)}
	case "BuiltinLookup":
		bl := decodeBuiltinLookup(pe, db, reg, outF)
		return &bl
	case "Transform":
		tr := &Transform{
			BaseExpression:     BaseExpression{OutputField: outF},
			LookupName:         pe.LookupName,
			ClassName:          pe.ClassName,
			Lhs:                decodeExpr(pe.LHS, db, reg),
			TZName:             pe.TZName,
			Template:           pe.Template,
			IsJSONKeyTransform: pe.IsJSONKeyTransform,
			Bilateral:          pe.Bilateral,
		}
		if tr.Template == "" && (tr.LookupName == "year" || tr.LookupName == "month" || tr.LookupName == "day" ||
			tr.LookupName == "hour" || tr.LookupName == "minute" || tr.LookupName == "second" ||
			tr.LookupName == "week" || tr.LookupName == "week_day" || tr.LookupName == "iso_week_day" ||
			tr.LookupName == "quarter" || tr.LookupName == "iso_year" ||
			tr.LookupName == "date" || tr.LookupName == "time" ||
			tr.LookupName == "lower" || tr.LookupName == "upper" || tr.LookupName == "length") {
			if rebuilt := NewTransform(tr.LookupName, tr.Lhs); rebuilt != nil {
				rebuilt.TZName = tr.TZName
				return rebuilt
			}
		}
		return tr
	case "TupleExpr":
		exprs := make([]Expression, 0, len(pe.Expressions))
		for _, se := range pe.Expressions {
			exprs = append(exprs, decodeExpr(se, db, reg))
		}
		return &TupleExpr{
			BaseExpression: BaseExpression{OutputField: outF},
			Exprs:          exprs,
		}
	case "TupleLookup":
		tl := &TupleLookup{
			BaseExpression: BaseExpression{OutputField: outF},
			Name:           pe.LookupName,
			RHSRaw:         decodeVal(pe.RhsVal, db, reg),
			RHSIsNull:      pe.RHSIsNull,
			LHSStr:         pe.LHSStr,
			FromRelation:   pe.FromRelation,
		}
		for _, lhs := range pe.LHSExprs {
			tl.LHSExprs = append(tl.LHSExprs, decodeExpr(lhs, db, reg))
		}
		for _, item := range pe.RHSTuple {
			tl.RHSTuple = append(tl.RHSTuple, decodeVal(item, db, reg))
		}
		for _, tup := range pe.RHSTuples {
			row := make([]any, len(tup))
			for i, item := range tup {
				row[i] = decodeVal(item, db, reg)
			}
			tl.RHSTuples = append(tl.RHSTuples, row)
		}
		if pe.RHSSubquery != nil {
			if sub, ok := decodeExpr(pe.RHSSubquery, db, reg).(*Subquery); ok {
				tl.RHSSubquery = sub
			}
		}
		for _, tf := range pe.TargetFields {
			tl.TargetFields = append(tl.TargetFields, decodeFieldRef(&tf, reg))
		}
		if pe.TargetMeta != nil {
			tl.TargetMeta, _ = decodeMetaRef(*pe.TargetMeta, reg)
		}
		return tl
	case "WindowFrame":
		var startPtr, endPtr *int
		if s, ok := decodeVal(pe.FrameStart, db, reg).(int); ok {
			startPtr = &s
		}
		if e, ok := decodeVal(pe.FrameEnd, db, reg).(int); ok {
			endPtr = &e
		}
		return &WindowFrame{
			BaseExpression: BaseExpression{OutputField: outF},
			FrameType:      pe.FrameType,
			Start:          startPtr,
			End:            endPtr,
			Exclusion:      WindowFrameExclusion(pe.Exclusion),
		}
	case "Window":
		partBy := make([]Expression, 0, len(pe.PartitionBy))
		for _, p := range pe.PartitionBy {
			partBy = append(partBy, decodeExpr(p, db, reg))
		}
		obs := make([]*OrderBy, 0, len(pe.AggOrderBy))
		for _, oe := range pe.AggOrderBy {
			if ob, ok := decodeExpr(oe, db, reg).(*OrderBy); ok {
				obs = append(obs, ob)
			}
		}
		var frame *WindowFrame
		if pe.Frame != nil {
			frame, _ = decodeExpr(pe.Frame, db, reg).(*WindowFrame)
		}
		return &Window{
			BaseExpression: BaseExpression{OutputField: outF},
			Expr:           decodeExpr(pe.LHS, db, reg),
			PartitionBy:    partBy,
			OrderBy:        obs,
			Frame:          frame,
		}
	default:
		return nil
	}
}

func copyStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

// isZeroValueOrNil is unused directly; kept cleanly inside pickle.go via strings import check.
var _ = strings.TrimSpace
