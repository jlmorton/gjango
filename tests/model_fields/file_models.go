package model_fields

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

var errSuspiciousFileOp = errors.New("suspicious file operation")

// testStorage is a minimal Django FileSystemStorage-like helper rooted in dir.
type testStorage struct {
	root        string
	allowRead   bool
}

func newTestStorage(root string) *testStorage {
	return &testStorage{root: root, allowRead: true}
}

func (s *testStorage) getValidPath(name string) (string, error) {
	if filepath.IsAbs(name) || strings.Contains(name, "..") {
		return "", fmt.Errorf("%w: Detected path traversal attempt in '%s'", errSuspiciousFileOp, name)
	}
	joined := filepath.Join(s.root, name)
	cleanRoot := filepath.Clean(s.root)
	cleanTarget := filepath.Clean(joined)
	if cleanTarget != cleanRoot && !strings.HasPrefix(cleanTarget, cleanRoot+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: Detected path traversal attempt in '%s'", errSuspiciousFileOp, name)
	}
	return cleanTarget, nil
}

func (s *testStorage) getAvailableName(name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	cur := name
	for {
		p, err := s.getValidPath(cur)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return cur, nil
		}
		var rnd [4]byte
		_, _ = rand.Read(rnd[:])
		cur = fmt.Sprintf("%s_%s%s", stem, hex.EncodeToString(rnd[:]), ext)
	}
}

func (s *testStorage) save(uploadTo, name string, data []byte) (string, error) {
	if name == "" {
		return "", dberr.NewFieldError("File must have the name attribute specified to be saved.", nil)
	}
	if filepath.IsAbs(name) || strings.Contains(name, "..") {
		return "", fmt.Errorf("%w: Detected path traversal attempt in '%s'", errSuspiciousFileOp, name)
	}
	rel := name
	if uploadTo != "" && !strings.HasPrefix(name, uploadTo+string(filepath.Separator)) && !strings.HasPrefix(name, uploadTo+"/") {
		rel = filepath.Join(uploadTo, filepath.Base(name))
	}
	avail, err := s.getAvailableName(rel)
	if err != nil {
		return "", err
	}
	full, err := s.getValidPath(avail)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(avail), nil
}

func (s *testStorage) exists(name string) bool {
	if name == "" {
		return false
	}
	full, err := s.getValidPath(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(full)
	return err == nil
}

func (s *testStorage) delete(name string) {
	if name == "" {
		return
	}
	full, err := s.getValidPath(name)
	if err != nil {
		return
	}
	_ = os.Remove(full)
}

func (s *testStorage) openBytes(name string) ([]byte, error) {
	if !s.allowRead {
		return nil, errors.New("storage does not support reading")
	}
	full, err := s.getValidPath(name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

func (s *testStorage) path(name string) string {
	full, _ := s.getValidPath(name)
	return full
}

func (s *testStorage) url(name string) string {
	return "/media/" + name
}

// testMemFile represents ContentFile / UploadedFile / File.
type testMemFile struct {
	name          string
	data          []byte
	tempPath      string
	closed        bool
	removeOnSave  bool
}

func makePNGBytes(width, height int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// testFieldFile models Django's FieldFile / ImageFieldFile descriptor wrapper for tests.
type testFieldFile struct {
	instance    orm.Model
	field       orm.Field
	storage     *testStorage
	name        string
	hasName     bool
	memFile     *testMemFile
	closed      bool
	wasOpened   bool
	cachedW     *int
	cachedH     *int
}

func newFieldFile(instance orm.Model, field orm.Field, storage *testStorage, name string, hasName bool) *testFieldFile {
	return &testFieldFile{
		instance: instance,
		field:    field,
		storage:  storage,
		name:     name,
		hasName:  hasName,
		closed:   true,
	}
}

func (ff *testFieldFile) path() string { return ff.storage.path(ff.name) }
func (ff *testFieldFile) url() string  { return ff.storage.url(ff.name) }

func (ff *testFieldFile) open() (*testFieldFile, error) {
	if !ff.hasName || ff.name == "" {
		return nil, fmt.Errorf("The '%s' attribute has no file associated with it.", ff.field.Name())
	}
	if ff.memFile != nil {
		ff.wasOpened = true
		ff.closed = false
		return ff, nil
	}
	if _, err := ff.storage.openBytes(ff.name); err != nil {
		return nil, err
	}
	ff.wasOpened = true
	ff.closed = false
	return ff, nil
}

func (ff *testFieldFile) size() (int64, error) {
	if ff.memFile != nil {
		return int64(len(ff.memFile.data)), nil
	}
	b, err := ff.storage.openBytes(ff.name)
	if err != nil {
		return 0, err
	}
	return int64(len(b)), nil
}

func (ff *testFieldFile) equal(other *testFieldFile) bool {
	if ff == nil || other == nil {
		return ff == other
	}
	return ff.name == other.name && ff.hasName == other.hasName && ff.storage == other.storage
}

func (ff *testFieldFile) hashCode() uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(ff.name))
	return h.Sum64()
}

func (ff *testFieldFile) readImageDimensions() (int, int, error) {
	if ff.cachedW != nil && ff.cachedH != nil {
		return *ff.cachedW, *ff.cachedH, nil
	}
	var data []byte
	if ff.memFile != nil {
		ff.wasOpened = true
		data = ff.memFile.data
	} else {
		if !ff.hasName || ff.name == "" {
			return 0, 0, fmt.Errorf("The '%s' attribute has no file associated with it.", ff.field.Name())
		}
		var err error
		ff.wasOpened = true
		data, err = ff.storage.openBytes(ff.name)
		if err != nil {
			return 0, 0, err
		}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	w, h := cfg.Width, cfg.Height
	ff.cachedW, ff.cachedH = &w, &h
	return w, h, nil
}

func (ff *testFieldFile) updateModelDimensions(w, h *int64) {
	if ff.instance == nil || ff.field == nil {
		return
	}
	if imgF, ok := ff.field.(*orm.ImageField); ok {
		if imgF.WidthField != "" {
			if w == nil {
				_ = ff.instance.SetFieldValue(imgF.WidthField, nil)
			} else {
				_ = ff.instance.SetFieldValue(imgF.WidthField, *w)
			}
		}
		if imgF.HeightField != "" {
			if h == nil {
				_ = ff.instance.SetFieldValue(imgF.HeightField, nil)
			} else {
				_ = ff.instance.SetFieldValue(imgF.HeightField, *h)
			}
		}
	}
}

func (ff *testFieldFile) assignFile(mf *testMemFile) error {
	ff.memFile = mf
	ff.cachedW = nil
	ff.cachedH = nil
	if mf == nil {
		ff.name = ""
		ff.hasName = false
		_ = ff.instance.SetFieldValue(ff.field.Attname(), nil)
		ff.updateModelDimensions(nil, nil)
		return nil
	}
	ff.name = mf.name
	ff.hasName = mf.name != ""
	_ = ff.instance.SetFieldValue(ff.field.Attname(), ff.name)
	if _, isImg := ff.field.(*orm.ImageField); isImg {
		w, h, err := ff.readImageDimensions()
		if err == nil {
			w64, h64 := int64(w), int64(h)
			ff.updateModelDimensions(&w64, &h64)
		}
	}
	return nil
}

func (ff *testFieldFile) save(ctx context.Context, db *conn.DB, name string, mf *testMemFile, saveModel bool) error {
	uploadTo := ""
	if fField, ok := ff.field.(*orm.FileField); ok {
		uploadTo = fField.UploadTo
	} else if iField, ok := ff.field.(*orm.ImageField); ok {
		uploadTo = iField.UploadTo
	}
	if name == "" && mf != nil && mf.tempPath != "" {
		return fmt.Errorf("%w: Detected path traversal attempt in '%s'", errSuspiciousFileOp, mf.tempPath)
	}
	if name == "" {
		return dberr.NewFieldError(fmt.Sprintf("File for %s must have the name attribute specified to be saved.", ff.field.Name()), nil)
	}
	ff.memFile = mf
	ff.cachedW = nil
	ff.cachedH = nil
	if _, isImg := ff.field.(*orm.ImageField); isImg && mf != nil {
		if w, h, err := ff.readImageDimensions(); err == nil {
			w64, h64 := int64(w), int64(h)
			ff.updateModelDimensions(&w64, &h64)
		}
	}
	savedName, err := ff.storage.save(uploadTo, name, mf.data)
	if err != nil {
		return err
	}
	if mf.removeOnSave && mf.tempPath != "" {
		_ = os.Remove(mf.tempPath)
	}
	ff.name = savedName
	ff.hasName = true
	ff.memFile = nil
	if err := ff.instance.SetFieldValue(ff.field.Attname(), savedName); err != nil {
		return err
	}
	if saveModel && db != nil {
		return orm.Save(ctx, db, ff.instance)
	}
	return nil
}

func (ff *testFieldFile) delete(ctx context.Context, db *conn.DB, saveModel bool) error {
	if !ff.hasName || ff.name == "" {
		return nil
	}
	ff.storage.delete(ff.name)
	ff.name = ""
	ff.hasName = false
	ff.memFile = nil
	ff.cachedW = nil
	ff.cachedH = nil
	_ = ff.instance.SetFieldValue(ff.field.Attname(), nil)
	ff.updateModelDimensions(nil, nil)
	if saveModel && db != nil {
		return orm.Save(ctx, db, ff.instance)
	}
	return nil
}

// --- Person* ImageField models matching models.py ---

type PersonImage struct {
	orm.BaseModel
	ID      int64
	Name    string
	Mugshot string
}

func (m *PersonImage) ModelMeta() *orm.ModelMeta { return PersonImageMeta }
func (m *PersonImage) PK() any                  { return m.ID }
func (m *PersonImage) SetPK(v any) error        { return m.SetFieldValue("id", v) }
func (m *PersonImage) GetFieldValue(a string) (any, error) {
	switch a {
	case "id":
		return m.ID, nil
	case "name":
		return m.Name, nil
	case "mugshot":
		return m.Mugshot, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Person", a, "", nil)
}
func (m *PersonImage) SetFieldValue(a string, val any) error {
	switch a {
	case "id":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.ID = v
	case "name":
		if val == nil {
			m.Name = ""
		} else {
			m.Name = fmt.Sprint(val)
		}
	case "mugshot":
		if val == nil {
			m.Mugshot = ""
		} else {
			m.Mugshot = fmt.Sprint(val)
		}
	default:
		return dberr.NewFieldDoesNotExistError("Person", a, "", nil)
	}
	return nil
}

var PersonImageMeta = &orm.ModelMeta{
	AppLabel: "model_fields", ModelName: "personimage", ObjectName: "Person", DBTable: "model_fields_personimage",
	Managed: true, ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(50)),
		orm.NewImageField("mugshot", orm.WithUploadTo("tests"), orm.WithMaxLength(100)),
	},
	New: func() orm.Model { return &PersonImage{BaseModel: orm.BaseModel{}} },
}

type PersonWithHeight struct {
	orm.BaseModel
	ID            int64
	Name          string
	Mugshot       string
	MugshotHeight int64
}

func (m *PersonWithHeight) ModelMeta() *orm.ModelMeta { return PersonWithHeightMeta }
func (m *PersonWithHeight) PK() any                  { return m.ID }
func (m *PersonWithHeight) SetPK(v any) error        { return m.SetFieldValue("id", v) }
func (m *PersonWithHeight) GetFieldValue(a string) (any, error) {
	switch a {
	case "id":
		return m.ID, nil
	case "name":
		return m.Name, nil
	case "mugshot":
		return m.Mugshot, nil
	case "mugshot_height":
		return m.MugshotHeight, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("PersonWithHeight", a, "", nil)
}
func (m *PersonWithHeight) SetFieldValue(a string, val any) error {
	switch a {
	case "id":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.ID = v
	case "name":
		m.Name = strOrEmpty(val)
	case "mugshot":
		m.Mugshot = strOrEmpty(val)
	case "mugshot_height":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.MugshotHeight = v
	default:
		return dberr.NewFieldDoesNotExistError("PersonWithHeight", a, "", nil)
	}
	return nil
}

var PersonWithHeightMeta = &orm.ModelMeta{
	AppLabel: "model_fields", ModelName: "personwithheight", ObjectName: "PersonWithHeight", DBTable: "model_fields_personwithheight",
	Managed: true, ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewImageField("mugshot", orm.WithUploadTo("tests"), orm.WithHeightField("mugshot_height"), orm.WithMaxLength(100)),
		orm.NewPositiveSmallIntegerField("mugshot_height"),
		orm.NewCharField("name", orm.WithMaxLength(50)),
	},
	New: func() orm.Model { return &PersonWithHeight{} },
}

type PersonWithHeightAndWidth struct {
	orm.BaseModel
	ID            int64
	Name          string
	Mugshot       string
	MugshotHeight int64
	MugshotWidth  int64
}

func (m *PersonWithHeightAndWidth) ModelMeta() *orm.ModelMeta { return PersonWithHeightAndWidthMeta }
func (m *PersonWithHeightAndWidth) PK() any                  { return m.ID }
func (m *PersonWithHeightAndWidth) SetPK(v any) error        { return m.SetFieldValue("id", v) }
func (m *PersonWithHeightAndWidth) GetFieldValue(a string) (any, error) {
	switch a {
	case "id":
		return m.ID, nil
	case "name":
		return m.Name, nil
	case "mugshot":
		return m.Mugshot, nil
	case "mugshot_height":
		return m.MugshotHeight, nil
	case "mugshot_width":
		return m.MugshotWidth, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("PersonWithHeightAndWidth", a, "", nil)
}
func (m *PersonWithHeightAndWidth) SetFieldValue(a string, val any) error {
	switch a {
	case "id":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.ID = v
	case "name":
		m.Name = strOrEmpty(val)
	case "mugshot":
		m.Mugshot = strOrEmpty(val)
	case "mugshot_height":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.MugshotHeight = v
	case "mugshot_width":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.MugshotWidth = v
	default:
		return dberr.NewFieldDoesNotExistError("PersonWithHeightAndWidth", a, "", nil)
	}
	return nil
}

var PersonWithHeightAndWidthMeta = &orm.ModelMeta{
	AppLabel: "model_fields", ModelName: "personwithheightandwidth", ObjectName: "PersonWithHeightAndWidth", DBTable: "model_fields_personwithheightandwidth",
	Managed: true, ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(50)),
		orm.NewImageField("mugshot", orm.WithUploadTo("tests"), orm.WithHeightField("mugshot_height"), orm.WithWidthField("mugshot_width"), orm.WithMaxLength(100)),
		orm.NewPositiveSmallIntegerField("mugshot_height"),
		orm.NewPositiveSmallIntegerField("mugshot_width"),
	},
	New: func() orm.Model { return &PersonWithHeightAndWidth{} },
}

type PersonDimensionsFirst struct {
	PersonWithHeightAndWidth
}

func (m *PersonDimensionsFirst) ModelMeta() *orm.ModelMeta { return PersonDimensionsFirstMeta }

var PersonDimensionsFirstMeta = &orm.ModelMeta{
	AppLabel: "model_fields", ModelName: "persondimensionsfirst", ObjectName: "PersonDimensionsFirst", DBTable: "model_fields_persondimensionsfirst",
	Managed: true, ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(50)),
		orm.NewPositiveSmallIntegerField("mugshot_height"),
		orm.NewPositiveSmallIntegerField("mugshot_width"),
		orm.NewImageField("mugshot", orm.WithUploadTo("tests"), orm.WithHeightField("mugshot_height"), orm.WithWidthField("mugshot_width"), orm.WithMaxLength(100)),
	},
	New: func() orm.Model { return &PersonDimensionsFirst{} },
}

type PersonTwoImages struct {
	orm.BaseModel
	ID             int64
	Name           string
	MugshotHeight  int64
	MugshotWidth   int64
	Mugshot        string
	HeadshotHeight types.Null[int64]
	HeadshotWidth  types.Null[int64]
	Headshot       types.Null[string]
}

func (m *PersonTwoImages) ModelMeta() *orm.ModelMeta { return PersonTwoImagesMeta }
func (m *PersonTwoImages) PK() any                  { return m.ID }
func (m *PersonTwoImages) SetPK(v any) error        { return m.SetFieldValue("id", v) }
func (m *PersonTwoImages) GetFieldValue(a string) (any, error) {
	switch a {
	case "id":
		return m.ID, nil
	case "name":
		return m.Name, nil
	case "mugshot_height":
		return m.MugshotHeight, nil
	case "mugshot_width":
		return m.MugshotWidth, nil
	case "mugshot":
		return m.Mugshot, nil
	case "headshot_height":
		return m.HeadshotHeight, nil
	case "headshot_width":
		return m.HeadshotWidth, nil
	case "headshot":
		return m.Headshot, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("PersonTwoImages", a, "", nil)
}
func (m *PersonTwoImages) SetFieldValue(a string, val any) error {
	switch a {
	case "id":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.ID = v
	case "name":
		m.Name = strOrEmpty(val)
	case "mugshot_height":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.MugshotHeight = v
	case "mugshot_width":
		v, err := toInt64Val(val)
		if err != nil {
			return err
		}
		m.MugshotWidth = v
	case "mugshot":
		m.Mugshot = strOrEmpty(val)
	case "headshot_height":
		if val == nil {
			m.HeadshotHeight = types.None[int64]()
		} else {
			v, err := toInt64Val(val)
			if err != nil {
				return err
			}
			m.HeadshotHeight = types.Some(v)
		}
	case "headshot_width":
		if val == nil {
			m.HeadshotWidth = types.None[int64]()
		} else {
			v, err := toInt64Val(val)
			if err != nil {
				return err
			}
			m.HeadshotWidth = types.Some(v)
		}
	case "headshot":
		if val == nil {
			m.Headshot = types.None[string]()
		} else {
			m.Headshot = types.Some(fmt.Sprint(val))
		}
	default:
		return dberr.NewFieldDoesNotExistError("PersonTwoImages", a, "", nil)
	}
	return nil
}

var PersonTwoImagesMeta = &orm.ModelMeta{
	AppLabel: "model_fields", ModelName: "persontwoimages", ObjectName: "PersonTwoImages", DBTable: "model_fields_persontwoimages",
	Managed: true, ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(50)),
		orm.NewPositiveSmallIntegerField("mugshot_height"),
		orm.NewPositiveSmallIntegerField("mugshot_width"),
		orm.NewImageField("mugshot", orm.WithUploadTo("tests"), orm.WithHeightField("mugshot_height"), orm.WithWidthField("mugshot_width"), orm.WithMaxLength(100)),
		orm.NewPositiveSmallIntegerField("headshot_height", orm.WithNull(), orm.WithBlank()),
		orm.NewPositiveSmallIntegerField("headshot_width", orm.WithNull(), orm.WithBlank()),
		orm.NewImageField("headshot", orm.WithUploadTo("tests"), orm.WithHeightField("headshot_height"), orm.WithWidthField("headshot_width"), orm.WithNull(), orm.WithBlank(), orm.WithMaxLength(100)),
	},
	New: func() orm.Model { return &PersonTwoImages{} },
}

type PersonNoReadImage struct {
	PersonWithHeightAndWidth
}

func (m *PersonNoReadImage) ModelMeta() *orm.ModelMeta { return PersonNoReadImageMeta }

var PersonNoReadImageMeta = &orm.ModelMeta{
	AppLabel: "model_fields", ModelName: "personnoreadimage", ObjectName: "PersonNoReadImage", DBTable: "model_fields_personnoreadimage",
	Managed: true, ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewImageField("mugshot", orm.WithUploadTo("tests"), orm.WithWidthField("mugshot_width"), orm.WithHeightField("mugshot_height"), orm.WithMaxLength(100)),
		orm.NewIntegerField("mugshot_width"),
		orm.NewIntegerField("mugshot_height"),
	},
	New: func() orm.Model { return &PersonNoReadImage{} },
}

func strOrEmpty(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case types.Null[string]:
		if !x.Valid {
			return ""
		}
		return x.V
	default:
		return fmt.Sprint(v)
	}
}

func toInt64Val(v any) (int64, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case types.Null[int64]:
		if !x.Valid {
			return 0, nil
		}
		return x.V, nil
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}

func init() {
	for _, meta := range []*orm.ModelMeta{
		PersonImageMeta,
		PersonWithHeightMeta,
		PersonWithHeightAndWidthMeta,
		PersonDimensionsFirstMeta,
		PersonTwoImagesMeta,
		PersonNoReadImageMeta,
	} {
		if _, ok := orm.DefaultRegistry.GetModel(meta.AppLabel, meta.ModelName); !ok {
			_ = orm.DefaultRegistry.Register(meta)
		}
	}
}
