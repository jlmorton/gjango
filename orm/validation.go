package orm

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/shopspring/decimal"
)

// Validator validates a cleaned field value, returning *dberr.ValidationError on failure.
type Validator interface {
	Validate(val any) error
}

// ValidatorFunc adapts a function to the Validator interface.
type ValidatorFunc func(val any) error

func (f ValidatorFunc) Validate(val any) error { return f(val) }

// MinValueValidator constructs a Validator enforcing val >= limit (supports int, int64, *big.Int, or callables).
type MinValueValidator struct {
	Limit     int64
	LimitBig  *big.Int
	LimitFunc func() any
}

func NewMinValueValidator(limit any) *MinValueValidator {
	switch v := limit.(type) {
	case func() int64:
		return &MinValueValidator{LimitFunc: func() any { return v() }}
	case func() *big.Int:
		return &MinValueValidator{LimitFunc: func() any { return v() }}
	case func() any:
		return &MinValueValidator{LimitFunc: v}
	case *big.Int:
		if v != nil {
			return &MinValueValidator{LimitBig: new(big.Int).Set(v)}
		}
		return &MinValueValidator{}
	case int:
		return &MinValueValidator{Limit: int64(v)}
	case int64:
		return &MinValueValidator{Limit: v}
	default:
		return &MinValueValidator{}
	}
}

func (v *MinValueValidator) EffectiveBigLimit() *big.Int {
	if v.LimitFunc != nil {
		if bi, err := toBigInt(v.LimitFunc()); err == nil {
			return bi
		}
	}
	if v.LimitBig != nil {
		return new(big.Int).Set(v.LimitBig)
	}
	return big.NewInt(v.Limit)
}

func (v *MinValueValidator) EffectiveLimit() int64 {
	if bi := v.EffectiveBigLimit(); bi != nil && bi.IsInt64() {
		return bi.Int64()
	}
	return v.Limit
}

func (v *MinValueValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	n, err := toBigInt(val)
	if err != nil {
		return nil
	}
	lim := v.EffectiveBigLimit()
	if n.Cmp(lim) < 0 {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure this value is greater than or equal to %s.", lim.String()),
			"min_value",
			nil,
		)
	}
	return nil
}

// MaxValueValidator constructs a Validator enforcing val <= limit (supports int, int64, *big.Int, or callables).
type MaxValueValidator struct {
	Limit     int64
	LimitBig  *big.Int
	LimitFunc func() any
}

func NewMaxValueValidator(limit any) *MaxValueValidator {
	switch v := limit.(type) {
	case func() int64:
		return &MaxValueValidator{LimitFunc: func() any { return v() }}
	case func() *big.Int:
		return &MaxValueValidator{LimitFunc: func() any { return v() }}
	case func() any:
		return &MaxValueValidator{LimitFunc: v}
	case *big.Int:
		if v != nil {
			return &MaxValueValidator{LimitBig: new(big.Int).Set(v)}
		}
		return &MaxValueValidator{}
	case int:
		return &MaxValueValidator{Limit: int64(v)}
	case int64:
		return &MaxValueValidator{Limit: v}
	default:
		return &MaxValueValidator{}
	}
}

func (v *MaxValueValidator) EffectiveBigLimit() *big.Int {
	if v.LimitFunc != nil {
		if bi, err := toBigInt(v.LimitFunc()); err == nil {
			return bi
		}
	}
	if v.LimitBig != nil {
		return new(big.Int).Set(v.LimitBig)
	}
	return big.NewInt(v.Limit)
}

func (v *MaxValueValidator) EffectiveLimit() int64 {
	if bi := v.EffectiveBigLimit(); bi != nil && bi.IsInt64() {
		return bi.Int64()
	}
	return v.Limit
}

func (v *MaxValueValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	n, err := toBigInt(val)
	if err != nil {
		return nil
	}
	lim := v.EffectiveBigLimit()
	if n.Cmp(lim) > 0 {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure this value is less than or equal to %s.", lim.String()),
			"max_value",
			nil,
		)
	}
	return nil
}

// MaxLengthValidator enforces len(val) <= Limit for strings or byte slices.
type MaxLengthValidator struct {
	Limit int
}

func NewMaxLengthValidator(limit int) *MaxLengthValidator {
	return &MaxLengthValidator{Limit: limit}
}

func (v *MaxLengthValidator) Validate(val any) error {
	if val == nil || v.Limit <= 0 {
		return nil
	}
	var length int
	switch x := val.(type) {
	case string:
		length = len([]rune(x))
	case []byte:
		length = len(x)
	default:
		return nil
	}
	if length > v.Limit {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure this value has at most %d characters (it has %d).", v.Limit, length),
			"max_length",
			nil,
		)
	}
	return nil
}

// DecimalValidator enforces max_digits and decimal_places on Decimal values.
type DecimalValidator struct {
	MaxDigits     int
	DecimalPlaces int
}

func NewDecimalValidator(maxDigits, decimalPlaces int) *DecimalValidator {
	return &DecimalValidator{MaxDigits: maxDigits, DecimalPlaces: decimalPlaces}
}

func (v *DecimalValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	d, ok := val.(types.Decimal)
	if !ok {
		return nil
	}
	digits, decimals := decimalDigitCounts(d)
	if v.MaxDigits > 0 && digits > v.MaxDigits {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure that there are no more than %d digits in total.", v.MaxDigits),
			"max_digits",
			nil,
		)
	}
	if v.DecimalPlaces >= 0 && decimals > v.DecimalPlaces {
		noun := "decimal places"
		if v.DecimalPlaces == 1 {
			noun = "decimal place"
		}
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure that there are no more than %d %s.", v.DecimalPlaces, noun),
			"max_decimal_places",
			nil,
		)
	}
	if v.MaxDigits > 0 && v.DecimalPlaces >= 0 {
		maxWhole := v.MaxDigits - v.DecimalPlaces
		whole := digits - decimals
		if whole > maxWhole {
			return dberr.NewValidationError(
				fmt.Sprintf("Ensure that there are no more than %d digits before the decimal point.", maxWhole),
				"max_whole_digits",
				nil,
			)
		}
	}
	return nil
}

func decimalDigitCounts(d decimal.Decimal) (totalDigits int, decimals int) {
	exp := d.Exponent()
	coeff := d.Coefficient()
	if coeff.Sign() < 0 {
		coeff = new(big.Int).Neg(coeff)
	}
	s := coeff.String()
	if s == "0" {
		if exp < 0 {
			return int(-exp), int(-exp)
		}
		return 1, 0
	}
	if exp >= 0 {
		return len(s) + int(exp), 0
	}
	dec := int(-exp)
	if len(s) <= dec {
		return dec, dec
	}
	return len(s), dec
}

func toBigInt(val any) (*big.Int, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, fmt.Errorf("nil value")
	}
	switch v := u.(type) {
	case big.Int:
		return new(big.Int).Set(&v), nil
	case *big.Int:
		if v == nil {
			return nil, fmt.Errorf("nil big.Int")
		}
		return new(big.Int).Set(v), nil
	case int:
		return big.NewInt(int64(v)), nil
	case int8:
		return big.NewInt(int64(v)), nil
	case int16:
		return big.NewInt(int64(v)), nil
	case int32:
		return big.NewInt(int64(v)), nil
	case int64:
		return big.NewInt(v), nil
	case uint:
		return new(big.Int).SetUint64(uint64(v)), nil
	case uint8:
		return new(big.Int).SetUint64(uint64(v)), nil
	case uint16:
		return new(big.Int).SetUint64(uint64(v)), nil
	case uint32:
		return new(big.Int).SetUint64(uint64(v)), nil
	case uint64:
		return new(big.Int).SetUint64(v), nil
	case string:
		bi, ok := new(big.Int).SetString(strings.TrimSpace(v), 10)
		if !ok {
			return nil, fmt.Errorf("invalid integer %q", v)
		}
		return bi, nil
	default:
		return nil, fmt.Errorf("cannot convert %T to big.Int", val)
	}
}

// GetFieldBase returns the underlying *BaseField for f if accessible.
func GetFieldBase(f Field) *BaseField {
	return fieldBase(f)
}

func fieldBase(f Field) *BaseField {
	if f == nil {
		return nil
	}
	rv := reflect.ValueOf(f)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		if bf, ok := rv.Interface().(*BaseField); ok {
			return bf
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}
	bfField := rv.FieldByName("BaseField")
	if bfField.IsValid() && bfField.CanAddr() {
		if bf, ok := bfField.Addr().Interface().(*BaseField); ok {
			return bf
		}
	}
	// Check embedded wrapper structs like CharField -> stringField -> BaseField or ImageField -> FileField -> stringField -> BaseField
	for i := 0; i < rv.NumField(); i++ {
		sf := rv.Type().Field(i)
		if sf.Anonymous && rv.Field(i).CanAddr() {
			sub := rv.Field(i).Addr().Interface()
			if subBF := fieldBaseFromAny(sub); subBF != nil {
				return subBF
			}
		}
	}
	return nil
}

func fieldBaseFromAny(v any) *BaseField {
	if bf, ok := v.(*BaseField); ok {
		return bf
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}
	if bfField := rv.FieldByName("BaseField"); bfField.IsValid() && bfField.CanAddr() {
		if bf, ok := bfField.Addr().Interface().(*BaseField); ok {
			return bf
		}
	}
	for i := 0; i < rv.NumField(); i++ {
		sf := rv.Type().Field(i)
		if sf.Anonymous && rv.Field(i).CanAddr() {
			if subBF := fieldBaseFromAny(rv.Field(i).Addr().Interface()); subBF != nil {
				return subBF
			}
		}
	}
	return nil
}

// GetFieldFlatChoices returns the flat list of Choice entries configured on f.
func GetFieldFlatChoices(f Field) []Choice {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	if bf.ChoicesFunc != nil {
		return bf.ChoicesFunc()
	}
	return append([]Choice(nil), bf.Choices...)
}

// GetFieldChoices returns choices for f, optionally prepending the Django blank choice ("", "---------")
// unless a blank/nil choice is already present (either top-level or grouped).
func GetFieldChoices(f Field, includeBlank bool, blankChoice ...Choice) []Choice {
	choices := GetFieldFlatChoices(f)
	if !includeBlank {
		return choices
	}
	hasBlank := false
	for _, c := range choices {
		if c.Value == nil || c.Value == "" {
			hasBlank = true
			break
		}
	}
	if hasBlank {
		return choices
	}
	blank := Choice{Value: "", Label: "---------"}
	if len(blankChoice) > 0 {
		blank = blankChoice[0]
	}
	out := make([]Choice, 0, len(choices)+1)
	out = append(out, blank)
	out = append(out, choices...)
	return out
}

// GetFieldDisplay returns the human-readable choice label for m's fieldName,
// matching Django's Model._get_FIELD_display(field).
func GetFieldDisplay(m Model, fieldName string) any {
	if m == nil || m.ModelMeta() == nil {
		return nil
	}
	f, err := m.ModelMeta().GetField(fieldName)
	if err != nil {
		return nil
	}
	val, err := m.GetFieldValue(f.Attname())
	if err != nil {
		return nil
	}
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil
	}
	for _, c := range GetFieldFlatChoices(f) {
		if choicesEqual(c.Value, u) {
			return c.Label
		}
	}
	return u
}

func choicesEqual(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	na, aIsInt := normalizeIntChoice(a)
	nb, bIsInt := normalizeIntChoice(b)
	if aIsInt && bIsInt {
		return na == nb
	}
	if sa, ok := a.(fmt.Stringer); ok {
		if sb, ok := b.(string); ok {
			return sa.String() == sb
		}
	}
	if sb, ok := b.(fmt.Stringer); ok {
		if sa, ok := a.(string); ok {
			return sa == sb.String()
		}
	}
	return false
}

func normalizeIntChoice(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		return int64(x), true
	case uint8:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		return int64(x), true
	default:
		return 0, false
	}
}

// ValidateFieldChoice checks whether val is permitted by f's configured choices.
func ValidateFieldChoice(f Field, val any) error {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	hasChoices := bf.HasChoices || bf.ChoicesFunc != nil || len(bf.Choices) > 0
	if !hasChoices || val == nil {
		return nil
	}
	for _, c := range GetFieldFlatChoices(f) {
		if choicesEqual(c.Value, val) {
			return nil
		}
	}
	return dberr.NewValidationError(
		fmt.Sprintf("Value %v is not a valid choice.", val),
		"invalid_choice",
		nil,
	)
}

// ValidateField validates null, blank, and choices rules on f for cleaned value val.
func ValidateField(f Field, val any, _ Model) error {
	if f == nil {
		return nil
	}
	u, isNil, err := unwrapValue(val)
	if err != nil {
		return dberr.NewValidationError(err.Error(), "invalid", nil)
	}
	if isNil {
		if !f.IsNull() {
			return dberr.NewValidationError("This field cannot be null.", "null", nil)
		}
		if !f.IsBlank() {
			return dberr.NewValidationError("This field cannot be blank.", "blank", nil)
		}
		return nil
	}
	if !f.IsBlank() {
		if s, ok := u.(string); ok && s == "" {
			return dberr.NewValidationError("This field cannot be blank.", "blank", nil)
		}
		if b, ok := u.([]byte); ok && len(b) == 0 {
			return dberr.NewValidationError("This field cannot be blank.", "blank", nil)
		}
	}
	return ValidateFieldChoice(f, u)
}

// RunFieldValidators runs all validators (user-configured and intrinsic field validators) on val.
func RunFieldValidators(f Field, val any, b ...backend.Backend) error {
	if f == nil || val == nil {
		return nil
	}
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil
	}
	bf := fieldBase(f)
	var activeBackend backend.Backend
	if len(b) > 0 {
		activeBackend = b[0]
	}

	var minOverride, maxOverride *int64
	if bf != nil {
		for _, v := range bf.Validators {
			if v == nil {
				continue
			}
			if err := v.Validate(u); err != nil {
				return err
			}
			switch mv := v.(type) {
			case *MinValueValidator:
				lim := mv.EffectiveLimit()
				if minOverride == nil || lim > *minOverride {
					minOverride = &lim
				}
			case *MaxValueValidator:
				lim := mv.EffectiveLimit()
				if maxOverride == nil || lim < *maxOverride {
					maxOverride = &lim
				}
			}
		}
	}

	switch fld := f.(type) {
	case *CharField, *SlugField, *EmailField, *URLField, *FileField, *FilePathField, *BinaryField, *CommaSeparatedIntegerField:
		if bf != nil && bf.MaxLength > 0 {
			if err := NewMaxLengthValidator(bf.MaxLength).Validate(u); err != nil {
				return err
			}
		}
	case *DecimalField:
		maxDig := fld.MaxDigits
		decPl := fld.DecimalPlaces
		if maxDig == 0 && decPl == 0 {
			// Unconstrained
		} else {
			if err := (&DecimalValidator{MaxDigits: maxDig, DecimalPlaces: decPl}).Validate(u); err != nil {
				return err
			}
		}
	case *IntegerField, *BigIntegerField, *SmallIntegerField,
		*PositiveIntegerField, *PositiveBigIntegerField, *PositiveSmallIntegerField,
		*AutoField, *BigAutoField, *SmallAutoField:
		minLim, maxLim := IntegerFieldRange(activeBackend, f.InternalType())
		if minLim != nil && (minOverride == nil || *minOverride < *minLim) {
			if err := NewMinValueValidator(*minLim).Validate(u); err != nil {
				return err
			}
		}
		if maxLim != nil && (maxOverride == nil || *maxOverride > *maxLim) {
			if err := NewMaxValueValidator(*maxLim).Validate(u); err != nil {
				return err
			}
		}
	}
	return nil
}

// CleanField runs Django's Field.clean(value, model_instance): to_python -> validate -> run_validators.
func CleanField(f Field, val any, model Model, b ...backend.Backend) (any, error) {
	if f == nil {
		return val, nil
	}
	cleaned, err := toPythonField(f, val)
	if err != nil {
		return nil, err
	}
	if err := ValidateField(f, cleaned, model); err != nil {
		return nil, err
	}
	if err := RunFieldValidators(f, cleaned, b...); err != nil {
		return nil, err
	}
	return cleaned, nil
}

func toPythonField(f Field, val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil {
		return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
	}
	if isNil {
		return nil, nil
	}
	switch fld := f.(type) {
	case *DecimalField:
		return decimalToPython(fld, u)
	case *IntegerField, *BigIntegerField, *SmallIntegerField,
		*PositiveIntegerField, *PositiveBigIntegerField, *PositiveSmallIntegerField,
		*AutoField, *BigAutoField, *SmallAutoField:
		if s, ok := u.(string); ok && strings.TrimSpace(s) == "" {
			return nil, nil
		}
		bi, err := toBigInt(u)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%v” value must be an integer.", u), "invalid", nil)
		}
		if bi.IsInt64() {
			return bi.Int64(), nil
		}
		return bi, nil
	case *DurationField:
		if d, ok := u.(types.Duration); ok {
			return d, nil
		}
		if d, ok := u.(timeDuration); ok {
			return types.Duration(d), nil
		}
		if s, ok := u.(string); ok {
			if s == "" {
				return nil, nil
			}
			var parsed types.Duration
			if err := parsed.Scan(s); err != nil {
				return nil, dberr.NewValidationError(
					fmt.Sprintf("“%s” value has an invalid format. It must be in [DD] [[HH:]MM:]ss[.uuuuuu] format.", s),
					"invalid",
					nil,
				)
			}
			return parsed, nil
		}
		return fld.GetPrepValue(u)
	case *UUIDField:
		return uuidToPython(u)
	case *JSONField:
		if err := fld.ValidateJSONValue(u); err != nil {
			return nil, dberr.NewValidationError("Value must be valid JSON.", "invalid", nil)
		}
		return u, nil
	default:
		prepped, err := f.GetPrepValue(u)
		if err != nil {
			if _, isValErr := err.(*dberr.ValidationError); isValErr {
				return nil, err
			}
			return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
		}
		return prepped, nil
	}
}

type timeDuration = int64

func decimalToPython(f *DecimalField, val any) (any, error) {
	switch v := val.(type) {
	case types.Decimal:
		return v, nil
	case int:
		return decimal.NewFromInt(int64(v)), nil
	case int64:
		return decimal.NewFromInt(v), nil
	case float64:
		if math.IsNaN(v) {
			return nil, dberr.NewValidationError("“nan” value must be a decimal number.", "invalid", nil)
		}
		if math.IsInf(v, 1) {
			return nil, dberr.NewValidationError("“inf” value must be a decimal number.", "invalid", nil)
		}
		if math.IsInf(v, -1) {
			return nil, dberr.NewValidationError("“-inf” value must be a decimal number.", "invalid", nil)
		}
		d := decimal.NewFromFloat(v)
		if f.MaxDigits > 0 {
			// Match Python's DecimalField float conversion context precision (max_digits significant digits, ROUND_HALF_EVEN).
			d = roundToSignificantDigits(d, f.MaxDigits)
		}
		return d, nil
	case string:
		s := strings.TrimSpace(v)
		lower := strings.ToLower(s)
		if lower == "nan" || lower == "inf" || lower == "+inf" || lower == "-inf" {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%s” value must be a decimal number.", s), "invalid", nil)
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%s” value must be a decimal number.", v), "invalid", nil)
		}
		return d, nil
	case []byte:
		return nil, dberr.NewValidationError(fmt.Sprintf("“%v” value must be a decimal number.", v), "invalid", nil)
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("“%v” value must be a decimal number.", val), "invalid", nil)
	}
}

func roundToSignificantDigits(d decimal.Decimal, sig int) decimal.Decimal {
	if d.IsZero() || sig <= 0 {
		return d
	}
	coeff := d.Coefficient()
	absCoeff := new(big.Int).Abs(coeff)
	digits := len(absCoeff.String())
	if digits <= sig {
		return d
	}
	shift := int32(digits - sig)
	newExp := d.Exponent() + shift
	// Round to newExp decimal places using banker's rounding (ROUND_HALF_EVEN).
	return d.RoundBank(-newExp)
}

func uuidToPython(val any) (any, error) {
	switch v := val.(type) {
	case types.UUID:
		return v, nil
	case string:
		if v == "" {
			return nil, nil
		}
		u, err := types.ParseUUID(v)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%s” is not a valid UUID.", v), "invalid", nil)
		}
		return u, nil
	case []byte:
		if len(v) == 16 {
			var u types.UUID
			copy(u[:], v)
			return u, nil
		}
		u, err := types.ParseUUID(string(v))
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%s” is not a valid UUID.", string(v)), "invalid", nil)
		}
		return u, nil
	case int:
		return intToUUID(big.NewInt(int64(v)))
	case int64:
		return intToUUID(big.NewInt(v))
	case *big.Int:
		return intToUUID(v)
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("“%v” is not a valid UUID.", val), "invalid", nil)
	}
}

func intToUUID(n *big.Int) (types.UUID, error) {
	var u types.UUID
	if n == nil || n.Sign() < 0 || n.BitLen() > 128 {
		return u, dberr.NewValidationError(fmt.Sprintf("“%v” is not a valid UUID.", n), "invalid", nil)
	}
	b := n.Bytes()
	copy(u[16-len(b):], b)
	return u, nil
}

// IntegerFieldRange returns (minValue, maxValue) for internalType on backend b,
// matching Django's DatabaseOperations.integer_field_range().
func IntegerFieldRange(b backend.Backend, internalType string) (*int64, *int64) {
	vendor := "sqlite"
	if b != nil && b.Vendor() != "" {
		vendor = b.Vendor()
	}
	ptr := func(v int64) *int64 { return &v }
	switch vendor {
	case "sqlite":
		switch internalType {
		case "PositiveIntegerField", "PositiveSmallIntegerField", "PositiveBigIntegerField":
			return ptr(0), ptr(math.MaxInt64)
		case "IntegerField", "BigIntegerField", "SmallIntegerField", "AutoField", "BigAutoField", "SmallAutoField":
			return ptr(math.MinInt64), ptr(math.MaxInt64)
		}
	default:
		switch internalType {
		case "SmallIntegerField", "SmallAutoField":
			return ptr(-32768), ptr(32767)
		case "IntegerField", "AutoField":
			return ptr(-2147483648), ptr(2147483647)
		case "BigIntegerField", "BigAutoField":
			return ptr(math.MinInt64), ptr(math.MaxInt64)
		case "PositiveSmallIntegerField":
			return ptr(0), ptr(32767)
		case "PositiveIntegerField":
			return ptr(0), ptr(2147483647)
		case "PositiveBigIntegerField":
			return ptr(0), ptr(math.MaxInt64)
		}
	}
	return nil, nil
}

// RelDBType returns the database column type used when another table creates a
// ForeignKey pointing to f, matching Django's Field.rel_db_type(connection).
func RelDBType(f Field, b backend.Backend) string {
	if f == nil {
		return ""
	}
	matchType := b != nil && b.Features() != nil && b.Features().RelatedFieldsMatchType()
	switch f.InternalType() {
	case "AutoField":
		return NewIntegerField("").DBType(b)
	case "BigAutoField":
		return NewBigIntegerField("").DBType(b)
	case "SmallAutoField":
		return NewSmallIntegerField("").DBType(b)
	case "PositiveSmallIntegerField":
		if !matchType {
			return NewSmallIntegerField("").DBType(b)
		}
	case "PositiveIntegerField":
		if !matchType {
			return NewIntegerField("").DBType(b)
		}
	case "PositiveBigIntegerField":
		if !matchType {
			return NewBigIntegerField("").DBType(b)
		}
	}
	return f.DBType(b)
}

// FieldRepr returns Django-style __repr__ for f (e.g. "<django.db.models.fields.CharField: a>").
func FieldRepr(f Field) string {
	if f == nil {
		return "<nil>"
	}
	path := "django.db.models.fields." + f.InternalType()
	if f.Name() != "" {
		return fmt.Sprintf("<%s: %s>", path, f.Name())
	}
	return fmt.Sprintf("<%s>", path)
}

// FieldStr returns Django-style __str__ for f (e.g. "model_fields.Foo.a" or "<django.db.models.fields.Field>").
func FieldStr(f Field) string {
	if f == nil {
		return "<nil>"
	}
	if f.ModelMeta() != nil && f.Name() != "" {
		return fmt.Sprintf("%s.%s", f.ModelMeta().Label(), f.Name())
	}
	return FieldRepr(f)
}

// FieldCompare compares two Fields by (AutoCreated, CreationCounter) matching Django's Field.__lt__.
func FieldCompare(a, b Field) int {
	aAuto := a.IsAutoCreated()
	bAuto := b.IsAutoCreated()
	if aAuto != bAuto {
		if aAuto {
			return -1
		}
		return 1
	}
	abf := fieldBase(a)
	bbf := fieldBase(b)
	var ac, bc int64
	if abf != nil {
		ac = abf.CreationCounter
	}
	if bbf != nil {
		bc = bbf.CreationCounter
	}
	if ac < bc {
		return -1
	}
	if ac > bc {
		return 1
	}
	return 0
}

// SortFields orders a slice of Fields using Django's Field ordering.
func SortFields(fields []Field) {
	slices.SortStableFunc(fields, FieldCompare)
}
