package orm

import "strings"

// SwappableModelRef represents a deconstructed relation target (e.g. "auth.user")
// that may reference a swappable setting such as "AUTH_USER_MODEL".
type SwappableModelRef struct {
	Target      string
	SettingName string
}

func (s SwappableModelRef) String() string { return s.Target }

// DeconstructOption customizes DeconstructField behavior (e.g. AUTH_USER_MODEL).
type DeconstructOption func(*deconstructConfig)

type deconstructConfig struct {
	authUserModel string
}

// WithAuthUserModel overrides the swappable AUTH_USER_MODEL target for deconstruction.
func WithAuthUserModel(target string) DeconstructOption {
	return func(c *deconstructConfig) {
		c.authUserModel = strings.ToLower(strings.TrimSpace(target))
	}
}

// DeconstructField returns (name, path, args, kwargs) matching Django 5.2's Field.deconstruct().
func DeconstructField(f Field, opts ...DeconstructOption) (string, string, []any, map[string]any) {
	cfg := deconstructConfig{authUserModel: "auth.user"}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if d, ok := f.(interface {
		deconstructWithConfig(deconstructConfig) (string, string, []any, map[string]any)
	}); ok {
		return d.deconstructWithConfig(cfg)
	}
	if d, ok := f.(interface {
		Deconstruct() (string, string, []any, map[string]any)
	}); ok {
		return d.Deconstruct()
	}
	return f.Name(), "django.db.models.Field", nil, map[string]any{}
}

func (f *BaseField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(f, "django.db.models.Field", true, nil)
}

func deconstructBaseField(bf *BaseField, path string, defaultEditable bool, defaults map[string]any) (string, string, []any, map[string]any) {
	if bf == nil {
		return "", path, nil, map[string]any{}
	}
	kwargs := make(map[string]any)

	emit := func(key string, val any, defVal any, present bool) {
		if !present {
			return
		}
		if d, hasOverride := defaults[key]; hasOverride {
			defVal = d
		}
		if val != defVal {
			kwargs[key] = val
		}
	}

	emit("null", bf.Null, false, bf.Null)
	emit("blank", bf.Blank, false, bf.Blank)
	emit("primary_key", bf.PrimaryKey, false, bf.PrimaryKey)
	emit("unique", bf.Unique, false, bf.Unique && !bf.PrimaryKey)
	if bf.Unique && bf.PrimaryKey {
		// In Django, AutoField(primary_key=True) does not emit unique=True; only explicit unique=True on non-PK emits it.
	}
	if bf.DBIndexSet {
		emit("db_index", bf.DBIndex, false, true)
	} else {
		emit("db_index", bf.DBIndex, false, bf.DBIndex)
	}
	emit("editable", bf.Editable, defaultEditable, bf.EditableSet || bf.Editable != defaultEditable)
	if bf.MaxLength > 0 {
		defML := 0
		if d, ok := defaults["max_length"].(int); ok {
			defML = d
		}
		if bf.MaxLength != defML {
			kwargs["max_length"] = bf.MaxLength
		}
	}
	if bf.DBTablespace != "" {
		kwargs["db_tablespace"] = bf.DBTablespace
	}
	if bf.DBColumn != "" && bf.DBColumn != bf.FieldAttname {
		kwargs["db_column"] = bf.DBColumn
	}
	if bf.DBComment != "" {
		kwargs["db_comment"] = bf.DBComment
	}
	if bf.DBCollation != "" {
		kwargs["db_collation"] = bf.DBCollation
	}
	if bf.HasDefaultVal {
		if bf.DefaultFunc != nil {
			kwargs["default"] = bf.DefaultFunc
		} else {
			kwargs["default"] = bf.Default
		}
	}
	if bf.HasDBDefaultVal {
		kwargs["db_default"] = bf.DBDefault
	}
	if bf.ChoicesFunc != nil {
		kwargs["choices"] = bf.ChoicesFunc
	} else if len(bf.Choices) > 0 {
		kwargs["choices"] = append([]Choice(nil), bf.Choices...)
	}

	return bf.FieldName, path, nil, kwargs
}

func (f *AutoField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.AutoField", false, map[string]any{"blank": true})
}
func (f *BigAutoField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.BigAutoField", false, map[string]any{"blank": true})
}
func (f *SmallAutoField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.SmallAutoField", false, map[string]any{"blank": true})
}
func (f *IntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.IntegerField", true, nil)
}
func (f *BigIntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.BigIntegerField", true, nil)
}
func (f *SmallIntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.SmallIntegerField", true, nil)
}
func (f *PositiveIntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.PositiveIntegerField", true, nil)
}
func (f *PositiveSmallIntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.PositiveSmallIntegerField", true, nil)
}
func (f *PositiveBigIntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.PositiveBigIntegerField", true, nil)
}
func (f *FloatField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.FloatField", true, nil)
}
func (f *BooleanField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.BooleanField", true, nil)
}
func (f *CharField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.CharField", true, nil)
}
func (f *TextField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.TextField", true, nil)
}
func (f *CommaSeparatedIntegerField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.CommaSeparatedIntegerField", true, nil)
}
func (f *EmailField) Deconstruct() (string, string, []any, map[string]any) {
	// EmailField always emits max_length (Django's EmailField.__init__ defaults max_length=254 and deconstructs it).
	return deconstructBaseField(&f.BaseField, "django.db.models.EmailField", true, nil)
}
func (f *URLField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.URLField", true, map[string]any{"max_length": 200})
}
func (f *SlugField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.SlugField", true, map[string]any{
		"max_length": 50,
		"db_index":   true,
	})
}
func (f *DecimalField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.DecimalField", true, nil)
	kwargs["max_digits"] = f.MaxDigits
	kwargs["decimal_places"] = f.DecimalPlaces
	return name, path, args, kwargs
}
func (f *DateField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.DateField", true, nil)
	if f.AutoNow || f.AutoNowAdd {
		delete(kwargs, "editable")
		delete(kwargs, "blank")
	}
	if f.AutoNow {
		kwargs["auto_now"] = true
	}
	if f.AutoNowAdd {
		kwargs["auto_now_add"] = true
	}
	return name, path, args, kwargs
}
func (f *DateTimeField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.DateTimeField", true, nil)
	if f.AutoNow || f.AutoNowAdd {
		delete(kwargs, "editable")
		delete(kwargs, "blank")
	}
	if f.AutoNow {
		kwargs["auto_now"] = true
	}
	if f.AutoNowAdd {
		kwargs["auto_now_add"] = true
	}
	return name, path, args, kwargs
}
func (f *TimeField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.TimeField", true, nil)
	if f.AutoNow || f.AutoNowAdd {
		delete(kwargs, "editable")
		delete(kwargs, "blank")
	}
	if f.AutoNow {
		kwargs["auto_now"] = true
	}
	if f.AutoNowAdd {
		kwargs["auto_now_add"] = true
	}
	return name, path, args, kwargs
}
func (f *BinaryField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.BinaryField", false, nil)
	// BinaryField sets editable=False by default; only emit editable if True.
	if f.Editable {
		kwargs["editable"] = true
	} else {
		delete(kwargs, "editable")
	}
	return name, path, args, kwargs
}
func (f *FileField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.FileField", true, map[string]any{"max_length": 100})
	if f.UploadTo != "" {
		kwargs["upload_to"] = f.UploadTo
	}
	return name, path, args, kwargs
}
func (f *ImageField) Deconstruct() (string, string, []any, map[string]any) {
	name, _, args, kwargs := f.FileField.Deconstruct()
	if f.WidthField != "" {
		kwargs["width_field"] = f.WidthField
	}
	if f.HeightField != "" {
		kwargs["height_field"] = f.HeightField
	}
	return name, "django.db.models.ImageField", args, kwargs
}
func (f *FilePathField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.FilePathField", true, map[string]any{"max_length": 100})
	if f.Path != "" {
		kwargs["path"] = f.Path
	}
	if f.Match != "" {
		kwargs["match"] = f.Match
	}
	if f.Recursive {
		kwargs["recursive"] = true
	}
	if !f.AllowFiles {
		kwargs["allow_files"] = false
	}
	if f.AllowFolders {
		kwargs["allow_folders"] = true
	}
	return name, path, args, kwargs
}
func (f *IPAddressField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.IPAddressField", true, nil)
}
func (f *GenericIPAddressField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.GenericIPAddressField", true, nil)
	if f.Protocol != "" && strings.ToLower(f.Protocol) != "both" {
		kwargs["protocol"] = f.Protocol
	}
	if f.UnpackIPv4 {
		kwargs["unpack_ipv4"] = true
	}
	return name, path, args, kwargs
}
func (f *DurationField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.DurationField", true, nil)
}
func (f *UUIDField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.db.models.UUIDField", true, nil)
}
func (f *JSONField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.JSONField", true, nil)
	if f.EncoderName != "" {
		kwargs["encoder"] = f.EncoderName
	} else if f.Encoder != nil {
		kwargs["encoder"] = f.Encoder
	}
	if f.DecoderName != "" {
		kwargs["decoder"] = f.DecoderName
	} else if f.Decoder != nil {
		kwargs["decoder"] = f.Decoder
	}
	return name, path, args, kwargs
}
func (f *GeneratedField) Deconstruct() (string, string, []any, map[string]any) {
	name, path, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.GeneratedField", true, nil)
	if f.Editable {
		kwargs["editable"] = true
	} else {
		delete(kwargs, "editable")
	}
	if f.Expression != nil {
		kwargs["expression"] = f.Expression
	}
	if f.OutputField != nil {
		kwargs["output_field"] = f.OutputField
	}
	kwargs["db_persist"] = f.DBPersist
	return name, path, args, kwargs
}

func deconstructRelTarget(target string, targetMeta *ModelMeta, ownerMeta *ModelMeta, swappable bool, cfg deconstructConfig) any {
	resolved := target
	if strings.EqualFold(target, "self") && ownerMeta != nil {
		resolved = ownerMeta.LabelLower()
	} else if targetMeta != nil {
		resolved = targetMeta.LabelLower()
	} else {
		resolved = strings.ToLower(target)
	}
	if swappable && targetMeta == nil && cfg.authUserModel != "" && strings.EqualFold(resolved, cfg.authUserModel) {
		return SwappableModelRef{Target: resolved, SettingName: "AUTH_USER_MODEL"}
	}
	return resolved
}

// SetAttributesFromName assigns FieldName, FieldAttname (<name>_id), and DBColumn.
func (f *ForeignKey) SetAttributesFromName(name string) {
	f.FieldName = name
	f.FieldAttname = name + "_id"
	if f.DBColumn == "" {
		f.DBColumn = f.FieldAttname
	}
}

func (f *ForeignKey) Deconstruct() (string, string, []any, map[string]any) {
	return f.deconstructWithConfig(deconstructConfig{authUserModel: "auth.user"})
}

func (f *ForeignKey) deconstructWithConfig(cfg deconstructConfig) (string, string, []any, map[string]any) {
	name, _, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.ForeignKey", true, map[string]any{
		"db_index": true,
	})
	delete(kwargs, "db_index")
	kwargs["to"] = deconstructRelTarget(f.TargetModel, f.TargetMeta, f.Meta, f.Swappable, cfg)
	kwargs["on_delete"] = f.OnDelete
	if f.ToField != "" && (f.TargetMeta == nil || f.TargetMeta.PK == nil || f.ToField != f.TargetMeta.PK.Name()) {
		kwargs["to_field"] = f.ToField
	}
	if f.RelatedName != "" {
		kwargs["related_name"] = f.RelatedName
	}
	if f.RelatedQueryName != "" {
		kwargs["related_query_name"] = f.RelatedQueryName
	}
	if f.LimitChoicesTo != nil {
		kwargs["limit_choices_to"] = f.LimitChoicesTo
	}
	if !f.DBConstraint {
		kwargs["db_constraint"] = false
	}
	return name, "django.db.models.ForeignKey", args, kwargs
}

func (f *OneToOneField) Deconstruct() (string, string, []any, map[string]any) {
	return f.deconstructWithConfig(deconstructConfig{authUserModel: "auth.user"})
}

func (f *OneToOneField) deconstructWithConfig(cfg deconstructConfig) (string, string, []any, map[string]any) {
	name, _, args, kwargs := f.ForeignKey.deconstructWithConfig(cfg)
	// OneToOneField implicitly has unique=True; Django omits unique from deconstruct kwargs.
	delete(kwargs, "unique")
	return name, "django.db.models.OneToOneField", args, kwargs
}

// SetAttributesFromName assigns FieldName and FieldAttname.
func (f *ManyToManyField) SetAttributesFromName(name string) {
	f.FieldName = name
	f.FieldAttname = name
}

func (f *ManyToManyField) Deconstruct() (string, string, []any, map[string]any) {
	return f.deconstructWithConfig(deconstructConfig{authUserModel: "auth.user"})
}

func (f *ManyToManyField) deconstructWithConfig(cfg deconstructConfig) (string, string, []any, map[string]any) {
	name, _, args, kwargs := deconstructBaseField(&f.BaseField, "django.db.models.ManyToManyField", true, nil)
	kwargs["to"] = deconstructRelTarget(f.TargetModel, f.TargetMeta, f.Meta, f.Swappable, cfg)
	if f.ThroughModel != "" {
		kwargs["through"] = f.ThroughModel
	} else if f.Through != nil && !f.Through.AutoCreated {
		kwargs["through"] = f.Through.Label()
	}
	if (f.Through == nil || !f.Through.AutoCreated) && (f.ThroughFields[0] != "" || f.ThroughFields[1] != "") {
		kwargs["through_fields"] = f.ThroughFields
	}
	if f.DBTable != "" {
		kwargs["db_table"] = f.DBTable
	}
	if f.RelatedName != "" {
		kwargs["related_name"] = f.RelatedName
	}
	if f.RelatedQueryName != "" {
		kwargs["related_query_name"] = f.RelatedQueryName
	}
	if f.LimitChoicesTo != nil {
		kwargs["limit_choices_to"] = f.LimitChoicesTo
	}
	if !f.DBConstraint {
		kwargs["db_constraint"] = false
	}
	return name, "django.db.models.ManyToManyField", args, kwargs
}
