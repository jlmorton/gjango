package multiple_database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func init() {
	RegisterModels(orm.DefaultRegistry)
}

func (m *Book) String() string {
	return fmt.Sprintf("<Book: %s>", m.Title)
}

func (m *Person) String() string {
	return fmt.Sprintf("<Person: %s>", m.Name)
}

func (m *Pet) String() string {
	return fmt.Sprintf("<Pet: %s>", m.Name)
}

func (m *Review) String() string {
	return fmt.Sprintf("<Review: %s>", m.Source)
}

func (m *UserProfile) String() string {
	return fmt.Sprintf("<UserProfile: %s>", m.Flavor)
}

// Reviews returns a GenericRelatedObjectManager for Book.reviews.
func (m *Book) Reviews(db *conn.DB) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, m, "reviews")
}

// GetContentObject fetches the generic target object for Review.content_object.
func (m *Review) GetContentObject(ctx context.Context, db *conn.DB) (orm.Model, error) {
	gfk := ReviewMeta.GetGenericForeignKey("content_object")
	if gfk == nil {
		return nil, dberr.NewFieldError("Review missing content_object GenericForeignKey", nil)
	}
	return orm.GetGenericForeignKeyObject(ctx, db, m, gfk)
}

// SetContentObject assigns target to Review.content_object, resolving/creating ContentType if needed.
func (m *Review) SetContentObject(ctx context.Context, db *conn.DB, target orm.Model) error {
	gfk := ReviewMeta.GetGenericForeignKey("content_object")
	if gfk == nil {
		return dberr.NewFieldError("Review missing content_object GenericForeignKey", nil)
	}
	return orm.SetGenericForeignKeyObject(ctx, db, m, gfk, target)
}

// BookManagerCreate mirrors Django's BookManager.create(*args, **kwargs) that pops extra_arg.
func BookManagerCreate(ctx context.Context, db *conn.DB, title string, published types.Date, attrs orm.KV, extraArg any) (*Book, error) {
	_ = extraArg
	kv := orm.KV{
		"title":     title,
		"published": published,
	}
	for k, v := range attrs {
		if k == "extra_arg" {
			continue
		}
		kv[k] = v
	}
	return BookObjects(db).Create(ctx, kv)
}

// PersonGetByNaturalKey mirrors PersonManager.get_by_natural_key(self, name).
func PersonGetByNaturalKey(ctx context.Context, db *conn.DB, name string) (*Person, error) {
	return PersonObjects(db).Get(ctx, orm.KV{"name": name})
}

// AuthUser models Django's django.contrib.auth.models.User for multiple_database tests.
type AuthUser struct {
	orm.BaseModel
	ID          int64
	Username    string
	Password    string
	Email       string
	FirstName   string
	LastName    string
	IsStaff     bool
	IsActive    bool
	IsSuperuser bool
}

var AuthUserMeta = &orm.ModelMeta{
	AppLabel:   "auth",
	ModelName:  "user",
	ObjectName: "User",
	DBTable:    "auth_user",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("username", orm.WithMaxLength(150), orm.WithUnique()),
		orm.NewCharField("password", orm.WithMaxLength(128)),
		orm.NewCharField("email", orm.WithMaxLength(254), orm.WithBlank()),
		orm.NewCharField("first_name", orm.WithMaxLength(150), orm.WithBlank()),
		orm.NewCharField("last_name", orm.WithMaxLength(150), orm.WithBlank()),
		orm.NewBooleanField("is_staff", orm.WithDefault(false)),
		orm.NewBooleanField("is_active", orm.WithDefault(true)),
		orm.NewBooleanField("is_superuser", orm.WithDefault(false)),
	},
	New: func() orm.Model { return NewAuthUser() },
}

func NewAuthUser() *AuthUser {
	m := &AuthUser{IsActive: true}
	m.State().Adding = true
	return m
}

func (m *AuthUser) String() string {
	return fmt.Sprintf("<User: %s>", m.Username)
}

func (m *AuthUser) ModelMeta() *orm.ModelMeta { return AuthUserMeta }
func (m *AuthUser) PK() any                  { return m.ID }
func (m *AuthUser) SetPK(val any) error      { return m.SetFieldValue("id", val) }

func (m *AuthUser) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "username":
		return m.Username, nil
	case "password":
		return m.Password, nil
	case "email":
		return m.Email, nil
	case "first_name":
		return m.FirstName, nil
	case "last_name":
		return m.LastName, nil
	case "is_staff":
		return m.IsStaff, nil
	case "is_active":
		return m.IsActive, nil
	case "is_superuser":
		return m.IsSuperuser, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}

func (m *AuthUser) SetFieldValue(attname string, val any) error {
	if m.State().UnsetFields != nil {
		m.State().ClearFieldUnset(attname)
	}
	switch attname {
	case "id":
		if val == nil {
			m.ID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		m.ID = v
		return nil
	case "username":
		if val == nil {
			m.Username = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.Username = v
		return nil
	case "password":
		if val == nil {
			m.Password = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.Password = v
		return nil
	case "email":
		if val == nil {
			m.Email = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.Email = v
		return nil
	case "first_name":
		if val == nil {
			m.FirstName = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.FirstName = v
		return nil
	case "last_name":
		if val == nil {
			m.LastName = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.LastName = v
		return nil
	case "is_staff":
		if val == nil {
			m.IsStaff = false
			return nil
		}
		b, ok := val.(bool)
		if !ok {
			if n, err := _dgoToInt64(val); err == nil {
				b = n != 0
			} else {
				return fmt.Errorf("expected bool for is_staff, got %T", val)
			}
		}
		m.IsStaff = b
		return nil
	case "is_active":
		if val == nil {
			m.IsActive = false
			return nil
		}
		b, ok := val.(bool)
		if !ok {
			if n, err := _dgoToInt64(val); err == nil {
				b = n != 0
			} else {
				return fmt.Errorf("expected bool for is_active, got %T", val)
			}
		}
		m.IsActive = b
		return nil
	case "is_superuser":
		if val == nil {
			m.IsSuperuser = false
			return nil
		}
		b, ok := val.(bool)
		if !ok {
			if n, err := _dgoToInt64(val); err == nil {
				b = n != 0
			} else {
				return fmt.Errorf("expected bool for is_superuser, got %T", val)
			}
		}
		m.IsSuperuser = b
		return nil
	}
	return dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}

func (m *AuthUser) Save(ctx context.Context, db *conn.DB, opts ...orm.SaveOption) error {
	return orm.Save(ctx, db, m, opts...)
}

func (m *AuthUser) Delete(ctx context.Context, db *conn.DB, opts ...orm.DeleteOption) (int64, map[string]int64, error) {
	return orm.DeleteWithOptions(ctx, db, []orm.Model{m}, opts...)
}

func AuthUserObjects(db *conn.DB, opts ...orm.QuerySetOption[*AuthUser]) *orm.Manager[*AuthUser] {
	return orm.NewManager[*AuthUser](db, AuthUserMeta, opts...)
}

// CreateUser mirrors Django's UserManager.create_user, routing writes through AuthUserObjects(db).
func CreateUser(ctx context.Context, db *conn.DB, using string, username, email, password string) (*AuthUser, error) {
	if password == "" {
		password = "!"
	}
	qs := AuthUserObjects(db).GetQuerySet()
	if using != "" {
		qs = qs.Using(using)
	}
	return qs.Create(ctx, orm.KV{
		"username": username,
		"email":    email,
		"password": password,
	})
}

// CachedUser returns the cached AuthUser on UserProfile.
func (m *UserProfile) CachedUser() *AuthUser {
	if cached, ok := m.State().GetCachedField("user"); ok {
		if typed, ok := cached.(*AuthUser); ok {
			return typed
		}
	}
	return nil
}

// SetUser sets UserProfile.User without router relation validation.
func (m *UserProfile) SetUser(obj *AuthUser) {
	if obj == nil {
		m.UserID = types.None[int64]()
		m.State().SetCachedField("user", nil)
		m.State().DeleteCachedFKVal("user")
		return
	}
	m.UserID = types.Some(obj.ID)
	m.State().SetCachedField("user", obj)
	m.State().SetCachedFKVal("user", m.UserID)
}

// SetUserChecked sets UserProfile.User after checking router.AllowRelation.
func (m *UserProfile) SetUserChecked(obj *AuthUser) error {
	if obj != nil {
		if err := orm.CheckRelationAllowed(m, obj); err != nil {
			return err
		}
	}
	m.SetUser(obj)
	return nil
}

// User fetches the related AuthUser for UserProfile via the instance-hinted QuerySet.
func (m *UserProfile) User(ctx context.Context, db *conn.DB) (*AuthUser, error) {
	if !m.UserID.Valid {
		return nil, nil
	}
	if cached, ok := m.State().GetCachedField("user"); ok {
		if cached == nil {
			return nil, nil
		}
		if typed, ok := cached.(*AuthUser); ok {
			return typed, nil
		}
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	obj, err := orm.NewBaseManager[*AuthUser](db, AuthUserMeta).GetQuerySetForInstance(m).Get(ctx, orm.KV{"id": m.UserID.V})
	if err != nil {
		return nil, err
	}
	m.State().SetCachedField("user", obj)
	m.State().SetCachedFKVal("user", m.UserID)
	return obj, nil
}

// Userprofile fetches the reverse OneToOne UserProfile for AuthUser.
func (m *AuthUser) Userprofile(ctx context.Context, db *conn.DB) (*UserProfile, error) {
	if cached, ok := m.State().GetCachedField("userprofile"); ok {
		if typed, ok := cached.(*UserProfile); ok {
			return typed, nil
		}
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	obj, err := orm.NewBaseManager[*UserProfile](db, UserProfileMeta).GetQuerySetForInstance(m).Get(ctx, orm.KV{"user_id": m.ID})
	if err != nil {
		return nil, err
	}
	m.State().SetCachedField("userprofile", obj)
	return obj, nil
}

// SetUserprofileChecked sets the reverse OneToOne UserProfile after checking AllowRelation.
func (m *AuthUser) SetUserprofileChecked(profile *UserProfile) error {
	if profile != nil {
		if err := orm.CheckRelationAllowed(m, profile); err != nil {
			return err
		}
		profile.SetUser(m)
	}
	m.State().SetCachedField("userprofile", profile)
	return nil
}

// --- Test Routers mirroring Django multiple_database/routers.py & tests.py ---

// TestRouter mirrors multiple_database/routers.py TestRouter (primary/replica simulation:
// reads from instance._state.db or "other", writes to "default", allows relations on default/other,
// allows migrating everything).
type TestRouter struct{}

func (TestRouter) DBForRead(_ *orm.ModelMeta, hints map[string]any) (string, error) {
	if hints != nil {
		if inst, ok := hints[orm.HintInstance].(orm.Model); ok && inst != nil {
			if db := inst.State().DB; db != "" {
				return db, nil
			}
		}
	}
	return "other", nil
}

func (TestRouter) DBForWrite(_ *orm.ModelMeta, _ map[string]any) (string, error) {
	return conn.DefaultAlias, nil
}

func (TestRouter) AllowRelation(obj1, obj2 orm.Model, _ map[string]any) (*bool, error) {
	inPair := func(m orm.Model) bool {
		if m == nil {
			return false
		}
		db := m.State().DB
		return db == "default" || db == "other"
	}
	return orm.BoolPtr(inPair(obj1) && inPair(obj2)), nil
}

func (TestRouter) AllowMigrate(_ string, _ string, _ *orm.ModelMeta, _ map[string]any) (*bool, error) {
	return orm.BoolPtr(true), nil
}

// AuthRouter mirrors multiple_database/routers.py AuthRouter:
// reads auth from "default", writes auth to "other", allows relations involving auth,
// and permits migrating auth only on "other".
type AuthRouter struct{}

func (AuthRouter) DBForRead(model *orm.ModelMeta, _ map[string]any) (string, error) {
	if model != nil && model.AppLabel == "auth" {
		return conn.DefaultAlias, nil
	}
	return "", nil
}

func (AuthRouter) DBForWrite(model *orm.ModelMeta, _ map[string]any) (string, error) {
	if model != nil && model.AppLabel == "auth" {
		return "other", nil
	}
	return "", nil
}

func (AuthRouter) AllowRelation(obj1, obj2 orm.Model, _ map[string]any) (*bool, error) {
	if (obj1 != nil && obj1.ModelMeta().AppLabel == "auth") ||
		(obj2 != nil && obj2.ModelMeta().AppLabel == "auth") {
		return orm.BoolPtr(true), nil
	}
	return nil, nil
}

func (AuthRouter) AllowMigrate(dbAlias, appLabel string, _ *orm.ModelMeta, _ map[string]any) (*bool, error) {
	if appLabel == "auth" {
		return orm.BoolPtr(dbAlias == "other"), nil
	}
	return nil, nil
}

// WriteRouter mirrors multiple_database/routers.py WriteRouter (implements only DBForWrite).
type WriteRouter struct{}

func (WriteRouter) DBForWrite(_ *orm.ModelMeta, _ map[string]any) (string, error) {
	return "writer", nil
}

// AntiPetRouter expresses an opinion only on migrate, assigning Pet to "other".
type AntiPetRouter struct{}

func (AntiPetRouter) AllowMigrate(dbAlias, _ string, meta *orm.ModelMeta, _ map[string]any) (*bool, error) {
	var modelName string
	if meta != nil {
		modelName = meta.ModelName
	}
	if dbAlias == "other" {
		return orm.BoolPtr(modelName == "pet"), nil
	}
	return orm.BoolPtr(modelName != "pet"), nil
}

// WriteToOtherRouter routes all writes to "other".
type WriteToOtherRouter struct{}

func (WriteToOtherRouter) DBForWrite(_ *orm.ModelMeta, _ map[string]any) (string, error) {
	return "other", nil
}

var errRouterAttribute = errors.New("router attribute error")

// AttributeErrorRouter simulates an AttributeError raised from db_for_read / db_for_write.
type AttributeErrorRouter struct{}

func (AttributeErrorRouter) DBForRead(_ *orm.ModelMeta, _ map[string]any) (string, error) {
	return "", errRouterAttribute
}

func (AttributeErrorRouter) DBForWrite(_ *orm.ModelMeta, _ map[string]any) (string, error) {
	return "", errRouterAttribute
}

// ModelMetaRouter verifies every db_for_write call receives a real ModelMeta.
type ModelMetaRouter struct{}

func (ModelMetaRouter) DBForWrite(model *orm.ModelMeta, _ map[string]any) (string, error) {
	if model == nil || model.ObjectName == "" || model.DBTable == "" {
		return "", fmt.Errorf("expected real ModelMeta, got %#v", model)
	}
	return "", nil
}

// SyncOnlyDefaultDatabaseRouter restricts migrations to "default".
type SyncOnlyDefaultDatabaseRouter struct{}

func (SyncOnlyDefaultDatabaseRouter) AllowMigrate(dbAlias, _ string, _ *orm.ModelMeta, _ map[string]any) (*bool, error) {
	return orm.BoolPtr(dbAlias == "default"), nil
}

// RouterUsedError captures db_for_write invocations in RouteForWriteTestCase.
type RouterUsedError struct {
	Mode  string
	Model *orm.ModelMeta
	Hints map[string]any
}

func (e *RouterUsedError) Error() string {
	return fmt.Sprintf("router used: mode=%s model=%v hints=%v", e.Mode, e.Model, e.Hints)
}

// WriteCheckRouter records and fails db_for_write calls with *RouterUsedError.
type WriteCheckRouter struct{}

func (WriteCheckRouter) DBForWrite(model *orm.ModelMeta, hints map[string]any) (string, error) {
	return "", &RouterUsedError{Mode: "write", Model: model, Hints: hints}
}

// NoRelationRouter disallows all relations.
type NoRelationRouter struct{}

func (NoRelationRouter) AllowRelation(_, _ orm.Model, _ map[string]any) (*bool, error) {
	return orm.BoolPtr(false), nil
}

// buildMultiDBRegistry builds a Registry with ContentType, AuthUser, and multiple_database models.
func buildMultiDBRegistry(t testing.TB) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	if err := orm.RegisterContentType(reg); err != nil {
		t.Fatalf("RegisterContentType failed: %v", err)
	}
	if err := reg.Register(AuthUserMeta); err != nil {
		t.Fatalf("Register(AuthUserMeta) failed: %v", err)
	}
	if err := RegisterModels(reg); err != nil {
		t.Fatalf("RegisterModels failed: %v", err)
	}
	return reg
}

// newMultiDBSuite creates an ormtest.Suite with "default" and "other" databases,
// resetting global router and ContentType caches around each test.
func newMultiDBSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	orm.ClearContentTypeCache()
	prevRouters := orm.DefaultRouter().Routers()
	orm.SetDatabaseRouters()
	t.Cleanup(func() {
		orm.SetDatabaseRouters(prevRouters...)
		orm.ClearContentTypeCache()
	})
	reg := buildMultiDBRegistry(t)
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry:  reg,
		Databases: []string{"default", "other"},
	})
	return suite
}

func newSubTestCase(t *testing.T, suite *ormtest.Suite) *ormtest.TestCase {
	t.Helper()
	orm.ClearContentTypeCache()
	prevRouters := orm.DefaultRouter().Routers()
	orm.SetDatabaseRouters()
	t.Cleanup(func() {
		orm.SetDatabaseRouters(prevRouters...)
		orm.ClearContentTypeCache()
	})
	tc := suite.TestCase(t)
	tc.StartTx(t)
	return tc
}

func d(year int, month time.Month, day int) types.Date {
	return types.NewDate(year, month, day)
}

func isPostgreSQL(db *conn.DB) bool {
	return db != nil && db.Backend() != nil && db.Backend().Vendor() == "postgresql"
}

// fixtureEntry mirrors Django JSON fixture format.
type fixtureEntry struct {
	PK     int64                  `json:"pk"`
	Model  string                 `json:"model"`
	Fields map[string]any         `json:"fields"`
}

func loadFixtureJSON(ctx context.Context, db *conn.DB, reg *orm.Registry, rawJSON string) (loaded int, total int, err error) {
	var entries []fixtureEntry
	if err := json.Unmarshal([]byte(rawJSON), &entries); err != nil {
		return 0, 0, err
	}
	alias := "default"
	if db != nil && db.Alias() != "" {
		alias = db.Alias()
	}
	total = len(entries)
	for _, entry := range entries {
		parts := strings.SplitN(entry.Model, ".", 2)
		if len(parts) != 2 {
			return loaded, total, fmt.Errorf("invalid model label %q", entry.Model)
		}
		meta, ok := reg.GetModel(parts[0], parts[1])
		if !ok || meta == nil {
			return loaded, total, fmt.Errorf("unknown model %q", entry.Model)
		}
		allowed, err := orm.DefaultRouter().AllowMigrateModel(alias, meta)
		if err != nil {
			return loaded, total, err
		}
		if !allowed {
			continue
		}
		inst := meta.New()
		if err := inst.SetPK(entry.PK); err != nil {
			return loaded, total, err
		}
		var m2mAuthors []string
		for k, v := range entry.Fields {
			switch {
			case meta == BookMeta && k == "published":
				parsed, err := time.Parse("2006-1-2", fmt.Sprint(v))
				if err != nil {
					return loaded, total, err
				}
				if err := inst.SetFieldValue("published", types.NewDate(parsed.Year(), parsed.Month(), parsed.Day())); err != nil {
					return loaded, total, err
				}
			case meta == BookMeta && k == "editor":
				if arr, ok := v.([]any); ok && len(arr) > 0 {
					ed, err := PersonGetByNaturalKey(ctx, db, fmt.Sprint(arr[0]))
					if err != nil {
						return loaded, total, err
					}
					if err := inst.SetFieldValue("editor_id", ed.ID); err != nil {
						return loaded, total, err
					}
				}
			case meta == BookMeta && k == "authors":
				if arr, ok := v.([]any); ok {
					for _, item := range arr {
						if inner, ok := item.([]any); ok && len(inner) > 0 {
							m2mAuthors = append(m2mAuthors, fmt.Sprint(inner[0]))
						}
					}
				}
			case meta == PetMeta && k == "owner":
				if err := inst.SetFieldValue("owner_id", v); err != nil {
					return loaded, total, err
				}
			default:
				if err := inst.SetFieldValue(k, v); err != nil {
					return loaded, total, err
				}
			}
		}
		if err := orm.Save(ctx, db, inst, orm.WithRaw(), orm.WithUsing(alias)); err != nil {
			return loaded, total, err
		}
		if len(m2mAuthors) > 0 {
			bk := inst.(*Book)
			mgr, err := bk.Authors(db)
			if err != nil {
				return loaded, total, err
			}
			var persons []any
			for _, name := range m2mAuthors {
				p, err := PersonObjects(db).GetQuerySet().Using(alias).Get(ctx, orm.KV{"name": name})
				if err != nil {
					return loaded, total, err
				}
				persons = append(persons, p)
			}
			if err := mgr.Using(alias).Add(ctx, persons...); err != nil {
				return loaded, total, err
			}
		}
		loaded++
	}
	return loaded, total, nil
}

// dumpAppJSON mirrors Django's dumpdata --format json <appLabel> --database <alias>.
func dumpAppJSON(ctx context.Context, db *conn.DB, reg *orm.Registry, appLabel string) (string, error) {
	alias := "default"
	if db != nil && db.Alias() != "" {
		alias = db.Alias()
	}
	type dumpRecord struct {
		Model  string         `json:"model"`
		PK     any            `json:"pk"`
		Fields map[string]any `json:"fields"`
	}
	var out []dumpRecord
	for _, meta := range reg.AllModels() {
		if meta == nil || meta.AppLabel != appLabel || !meta.Managed || meta.Abstract {
			continue
		}
		allowed, err := orm.DefaultRouter().AllowMigrateModel(alias, meta)
		if err != nil {
			return "", err
		}
		if !allowed {
			continue
		}
		rows, err := orm.NewQuerySet[orm.Model](db, meta).Using(alias).All().Fetch(ctx)
		if err != nil {
			return "", err
		}
		for _, row := range rows {
			fields := make(map[string]any)
			for _, f := range meta.LocalConcreteFields {
				if f.IsPrimaryKey() {
					continue
				}
				v, err := row.GetFieldValue(f.Attname())
				if err != nil {
					return "", err
				}
				fields[f.Name()] = v
			}
			out = append(out, dumpRecord{
				Model:  meta.LabelLower(),
				PK:     row.PK(),
				Fields: fields,
			})
		}
	}
	if len(out) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(out)
	return string(b), err
}

func assertRouterErrorEqual(t *testing.T, got *RouterUsedError, wantMode string, wantMeta *orm.ModelMeta, wantInstance orm.Model) {
	t.Helper()
	if got.Mode != wantMode {
		t.Fatalf("RouterUsedError.Mode = %q, want %q", got.Mode, wantMode)
	}
	if got.Model != wantMeta {
		t.Fatalf("RouterUsedError.Model = %v, want %v", got.Model, wantMeta)
	}
	if wantInstance == nil {
		if len(got.Hints) != 0 {
			t.Fatalf("RouterUsedError.Hints = %#v, want empty", got.Hints)
		}
		return
	}
	gotInst, ok := got.Hints[orm.HintInstance]
	if !ok || !reflect.DeepEqual(gotInst, wantInstance) {
		t.Fatalf("RouterUsedError.Hints = %#v, want instance=%#v", got.Hints, wantInstance)
	}
}
