package orm_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
)

func openTestDB(t *testing.T) *conn.DB {
	t.Helper()
	b := sqlite3.New()
	db, err := conn.Open("default", b, ":memory:")
	if err != nil {
		t.Fatalf("conn.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// --- Test Models ---

type Reporter struct {
	orm.BaseModel
	ID        int64
	FirstName string
	LastName  string
	Email     string
}

var reporterMeta *orm.ModelMeta

func init() {
	reporterMeta = &orm.ModelMeta{
		AppLabel:   "blog",
		ObjectName: "Reporter",
		ModelName:  "reporter",
		DBTable:    "blog_reporter",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("first_name", orm.WithMaxLength(50)),
			orm.NewCharField("last_name", orm.WithMaxLength(50)),
			orm.NewEmailField("email", orm.WithBlank()),
		},
		New: func() orm.Model { return &Reporter{} },
	}
	reporterMeta.Normalize()
}

func (r *Reporter) ModelMeta() *orm.ModelMeta { return reporterMeta }
func (r *Reporter) PK() any                  { return r.ID }
func (r *Reporter) SetPK(v any) error        { return r.SetFieldValue("id", v) }
func (r *Reporter) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return r.ID, nil
	case "first_name":
		return r.FirstName, nil
	case "last_name":
		return r.LastName, nil
	case "email":
		return r.Email, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Reporter", attname, "", nil)
}
func (r *Reporter) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			r.ID = 0
		} else {
			r.ID = toInt64(val)
		}
		return nil
	case "first_name":
		r.FirstName = toString(val)
		return nil
	case "last_name":
		r.LastName = toString(val)
		return nil
	case "email":
		r.Email = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Reporter", attname, "", nil)
}

type Tag struct {
	orm.BaseModel
	ID   int64
	Name string
}

var tagMeta *orm.ModelMeta

func init() {
	tagMeta = &orm.ModelMeta{
		AppLabel:   "blog",
		ObjectName: "Tag",
		ModelName:  "tag",
		DBTable:    "blog_tag",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(50), orm.WithUnique()),
		},
		New: func() orm.Model { return &Tag{} },
	}
	tagMeta.Normalize()
}

func (tg *Tag) ModelMeta() *orm.ModelMeta { return tagMeta }
func (tg *Tag) PK() any                  { return tg.ID }
func (tg *Tag) SetPK(v any) error        { return tg.SetFieldValue("id", v) }
func (tg *Tag) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return tg.ID, nil
	case "name":
		return tg.Name, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Tag", attname, "", nil)
}
func (tg *Tag) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			tg.ID = 0
		} else {
			tg.ID = toInt64(val)
		}
		return nil
	case "name":
		tg.Name = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Tag", attname, "", nil)
}

type Article struct {
	orm.BaseModel
	ID        int64
	Headline  string
	Views     int64
	PubDate   types.Date
	CreatedAt time.Time
	UpdatedAt time.Time
	Status    string
	ReporterID types.Null[int64]
}

var articleMeta *orm.ModelMeta

func init() {
	articleMeta = &orm.ModelMeta{
		AppLabel:   "blog",
		ObjectName: "Article",
		ModelName:  "article",
		DBTable:    "blog_article",
		Ordering:   []string{"-pub_date", "headline"},
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("headline", orm.WithMaxLength(200), orm.WithDBIndex()),
			orm.NewIntegerField("views", orm.WithDefault(0)),
			orm.NewDateField("pub_date", orm.WithNull()),
			orm.NewDateTimeField("created_at", orm.WithAutoNowAdd()),
			orm.NewDateTimeField("updated_at", orm.WithAutoNow()),
			orm.NewCharField("status", orm.WithMaxLength(20), orm.WithDBDefault("'draft'")),
			orm.NewForeignKey("reporter", "blog.Reporter",
				orm.WithRelFieldOption(orm.WithNull()),
				orm.WithRelatedName("articles"),
				orm.WithOnDelete(types.CASCADE),
			),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("tags", "blog.Tag", orm.WithRelatedName("articles")),
		},
		New: func() orm.Model { return &Article{} },
	}
	articleMeta.Normalize()
}

func (a *Article) ModelMeta() *orm.ModelMeta { return articleMeta }
func (a *Article) PK() any                  { return a.ID }
func (a *Article) SetPK(v any) error        { return a.SetFieldValue("id", v) }
func (a *Article) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return a.ID, nil
	case "headline":
		return a.Headline, nil
	case "views":
		return a.Views, nil
	case "pub_date":
		return a.PubDate, nil
	case "created_at":
		return a.CreatedAt, nil
	case "updated_at":
		return a.UpdatedAt, nil
	case "status":
		if a.Status == "" {
			return nil, nil
		}
		return a.Status, nil
	case "reporter_id":
		return a.ReporterID, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Article", attname, "", nil)
}
func (a *Article) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			a.ID = 0
		} else {
			a.ID = toInt64(val)
		}
		return nil
	case "headline":
		a.Headline = toString(val)
		return nil
	case "views":
		a.Views = toInt64(val)
		return nil
	case "pub_date":
		if val == nil {
			a.PubDate = types.Date{}
		} else if d, ok := val.(types.Date); ok {
			a.PubDate = d
		} else if s, ok := val.(string); ok {
			d, err := types.ParseDate(s)
			if err != nil {
				return err
			}
			a.PubDate = d
		}
		return nil
	case "created_at":
		if val == nil {
			a.CreatedAt = time.Time{}
		} else if tm, ok := val.(time.Time); ok {
			a.CreatedAt = tm
		}
		return nil
	case "updated_at":
		if val == nil {
			a.UpdatedAt = time.Time{}
		} else if tm, ok := val.(time.Time); ok {
			a.UpdatedAt = tm
		}
		return nil
	case "status":
		a.Status = toString(val)
		return nil
	case "reporter_id":
		if val == nil {
			a.ReporterID = types.None[int64]()
		} else if n, ok := val.(types.Null[int64]); ok {
			a.ReporterID = n
		} else {
			a.ReporterID = types.Some(toInt64(val))
		}
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Article", attname, "", nil)
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	}
	return 0
}

func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return ""
}

func setupTestRegistry(t *testing.T) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	if err := reg.Register(reporterMeta, tagMeta, articleMeta); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := reg.Finalize(); err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}
	return reg
}

// --- Tests ---

func TestRegistryFinalizeAndRelations(t *testing.T) {
	reg := setupTestRegistry(t)

	m, ok := reg.GetModel("blog", "article")
	if !ok || m != articleMeta {
		t.Fatalf("GetModel failed")
	}
	m2, ok := reg.GetModelByLabel("blog.Article")
	if !ok || m2 != articleMeta {
		t.Fatalf("GetModelByLabel failed")
	}

	// Reverse FK on Reporter
	foundArticles := false
	for _, rel := range reporterMeta.RelatedObjects {
		if rel.AccessorName() == "articles" && !rel.IsManyToMany() {
			foundArticles = true
		}
	}
	if !foundArticles {
		t.Fatalf("expected reverse FK 'articles' on Reporter.RelatedObjects")
	}

	// Auto-created M2M through model
	m2m := articleMeta.ManyToMany[0]
	if m2m.Through == nil || !m2m.Through.AutoCreated {
		t.Fatalf("expected auto-created M2M through model")
	}
	if m2m.Through.DBTable != "blog_article_tags" {
		t.Fatalf("unexpected through DBTable: %s", m2m.Through.DBTable)
	}
	dyn := m2m.Through.New()
	if dyn.ModelMeta() != m2m.Through {
		t.Fatalf("DynamicModel meta mismatch")
	}

	// Reverse M2M on Tag
	if len(tagMeta.ReverseManyToMany) != 1 || tagMeta.ReverseManyToMany[0].AccessorName() != "articles" {
		t.Fatalf("expected reverse M2M 'articles' on Tag")
	}

	// Zero-value BaseModel defaults to Adding: true
	var fresh Article
	if !fresh.State().Adding {
		t.Fatalf("expected zero-value BaseModel State().Adding == true")
	}
}

func TestRegisterDefaultAndEqual(t *testing.T) {
	orm.RegisterDefault("blog.Item", "code", func() any { return "GEN-123" })
	defer orm.RegisterDefault("blog.Item", "code", nil)

	codeField := orm.NewCharField("code", orm.WithMaxLength(20))
	itemMeta := &orm.ModelMeta{
		AppLabel:    "blog",
		ObjectName:  "Item",
		LocalFields: []orm.Field{orm.NewAutoField("id"), codeField},
	}
	itemMeta.Normalize()

	if !codeField.HasDefault() || codeField.GetDefault() != "GEN-123" {
		t.Fatalf("expected registered default 'GEN-123', got %v", codeField.GetDefault())
	}

	r1 := &Reporter{ID: 1, FirstName: "A"}
	r2 := &Reporter{ID: 1, FirstName: "B"}
	r3 := &Reporter{ID: 2, FirstName: "A"}
	u1 := &Reporter{}
	u2 := &Reporter{}

	if !orm.Equal(r1, r2) {
		t.Fatalf("expected r1 and r2 with same PK to be Equal")
	}
	if orm.Equal(r1, r3) {
		t.Fatalf("expected r1 and r3 with different PK not to be Equal")
	}
	if orm.Equal(u1, u2) {
		t.Fatalf("expected two distinct unsaved instances not to be Equal")
	}
	if !orm.Equal(u1, u1) {
		t.Fatalf("expected unsaved instance to Equal itself")
	}
}

func TestSchemaBridgeAndSaveLifecycle(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	reg := setupTestRegistry(t)

	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema failed: %v", err)
	}

	intro := db.Introspection()
	tables, err := intro.TableNames(ctx, false)
	if err != nil {
		t.Fatalf("TableNames failed: %v", err)
	}
	tableSet := map[string]bool{}
	for _, tbl := range tables {
		tableSet[tbl] = true
	}
	for _, want := range []string{"blog_reporter", "blog_tag", "blog_article", "blog_article_tags"} {
		if !tableSet[want] {
			t.Fatalf("expected table %q in %v", want, tables)
		}
	}

	// Save Reporter (AutoField RETURNING)
	rep := &Reporter{FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com"}
	if err := orm.Save(ctx, db, rep); err != nil {
		t.Fatalf("Save reporter failed: %v", err)
	}
	if rep.ID <= 0 || rep.State().Adding {
		t.Fatalf("expected positive ID and Adding=false after Save, got id=%d adding=%v", rep.ID, rep.State().Adding)
	}

	// Save Article (db_default RETURNING, auto_now_add, auto_now)
	art := &Article{
		Headline:   "First Article",
		Views:      10,
		PubDate:    types.NewDate(2025, 5, 1),
		ReporterID: types.Some(rep.ID),
	}
	if err := orm.Save(ctx, db, art); err != nil {
		t.Fatalf("Save article failed: %v", err)
	}
	if art.ID <= 0 {
		t.Fatalf("expected article ID > 0")
	}
	if art.Status != "draft" {
		t.Fatalf("expected db_default status='draft' returned via RETURNING, got %q", art.Status)
	}
	if art.CreatedAt.IsZero() || art.UpdatedAt.IsZero() {
		t.Fatalf("expected auto_now_add and auto_now timestamps populated")
	}
	origCreated := art.CreatedAt

	// PendingExpr F() on Save (UPDATE)
	time.Sleep(5 * time.Millisecond)
	art.State().SetPendingExpr("views", orm.F("views").Add(5))
	if err := orm.Save(ctx, db, art, orm.WithUpdateFields("views", "updated_at")); err != nil {
		t.Fatalf("Save with F() and UpdateFields failed: %v", err)
	}
	if err := orm.RefreshFromDB(ctx, db, art); err != nil {
		t.Fatalf("RefreshFromDB failed: %v", err)
	}
	if art.Views != 15 {
		t.Fatalf("expected views=15 after F()+5, got %d", art.Views)
	}
	if !art.CreatedAt.Equal(origCreated) {
		t.Fatalf("expected created_at unchanged, got %v vs %v", art.CreatedAt, origCreated)
	}
	if !art.UpdatedAt.After(origCreated) {
		t.Fatalf("expected updated_at to advance on update")
	}

	// F() referencing a column during INSERT must fail
	badArt := &Article{Headline: "Bad"}
	badArt.State().SetPendingExpr("views", orm.F("views").Add(1))
	if err := orm.Save(ctx, db, badArt); err == nil {
		t.Fatalf("expected error when using column F() expression on INSERT")
	}

	// ForceInsert + ForceUpdate error
	if err := orm.Save(ctx, db, art, orm.WithForceInsert(), orm.WithForceUpdate()); err == nil {
		t.Fatalf("expected error when both ForceInsert and ForceUpdate are set")
	}

	// ForceUpdate with missing row -> dberr.ErrDatabase
	missing := &Reporter{ID: 99999, FirstName: "Ghost"}
	missing.State().Adding = false
	err = orm.Save(ctx, db, missing, orm.WithForceUpdate())
	if !errors.Is(err, dberr.ErrDatabase) {
		t.Fatalf("expected dberr.ErrDatabase on ForceUpdate missing row, got %v", err)
	}

	// UpdateFields validation: reject PK, M2M, unknown
	if err := orm.Save(ctx, db, art, orm.WithUpdateFields("id")); err == nil {
		t.Fatalf("expected error updating PK in UpdateFields")
	}
	if err := orm.Save(ctx, db, art, orm.WithUpdateFields("tags")); err == nil {
		t.Fatalf("expected error updating M2M in UpdateFields")
	}
	if err := orm.Save(ctx, db, art, orm.WithUpdateFields("nonexistent")); err == nil {
		t.Fatalf("expected error updating unknown field in UpdateFields")
	}

	// Empty UpdateFields -> no-op
	if err := orm.Save(ctx, db, art, orm.WithUpdateFields()); err != nil {
		t.Fatalf("empty UpdateFields should be a no-op, got %v", err)
	}

	// RefreshFromDB with specific fields and nonexistent lookup
	art.Headline = "Stale Local"
	if err := orm.RefreshFromDB(ctx, db, art, orm.WithRefreshFields("headline")); err != nil {
		t.Fatalf("RefreshFromDB(headline) failed: %v", err)
	}
	if art.Headline != "First Article" {
		t.Fatalf("expected headline refreshed to 'First Article', got %q", art.Headline)
	}
	if err := orm.RefreshFromDB(ctx, db, art, orm.WithRefreshFields("reporter__first_name")); err == nil {
		t.Fatalf("expected error on lookup separator '__' in RefreshFromDB")
	}
	if err := orm.RefreshFromDB(ctx, db, missing); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
		t.Fatalf("expected ErrObjectDoesNotExist on missing RefreshFromDB, got %v", err)
	}

	// DropSchema
	if err := orm.DropSchema(ctx, db, reg); err != nil {
		t.Fatalf("DropSchema failed: %v", err)
	}
	tablesAfter, _ := intro.TableNames(ctx, false)
	if len(tablesAfter) != 0 {
		t.Fatalf("expected all tables dropped, remaining: %v", tablesAfter)
	}
}

func TestMultiTableInheritanceAndHooks(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	var events []string
	placeMeta := &orm.ModelMeta{
		AppLabel:   "geo",
		ObjectName: "Place",
		ModelName:  "place",
		DBTable:    "geo_place",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(100)),
		},
		BeforeSave: func(_ context.Context, _ orm.Model, adding bool) error {
			events = append(events, "place_before")
			return nil
		},
		AfterSave: func(_ context.Context, _ orm.Model, created bool) error {
			events = append(events, "place_after")
			return nil
		},
	}
	placeMeta.Normalize()

	parentLink := orm.NewOneToOneField("place_ptr", "geo.Place",
		orm.WithParentLink(),
		orm.WithTargetMeta(placeMeta),
		orm.WithRelFieldOption(orm.WithPrimaryKey()),
	)
	restMeta := &orm.ModelMeta{
		AppLabel:   "geo",
		ObjectName: "Restaurant",
		ModelName:  "restaurant",
		DBTable:    "geo_restaurant",
		Parents:    map[*orm.ModelMeta]*orm.OneToOneField{placeMeta: parentLink},
		ParentOrder: []*orm.ModelMeta{placeMeta},
		LocalFields: []orm.Field{
			parentLink,
			orm.NewBooleanField("serves_pizza", orm.WithDefault(false)),
		},
		BeforeSave: func(_ context.Context, _ orm.Model, adding bool) error {
			events = append(events, "rest_before")
			return nil
		},
		AfterSave: func(_ context.Context, _ orm.Model, created bool) error {
			events = append(events, "rest_after")
			return nil
		},
	}
	restMeta.Normalize()

	reg := orm.NewRegistry()
	if err := reg.Register(placeMeta, restMeta); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema failed: %v", err)
	}

	rest := orm.NewDynamicModel(restMeta)
	_ = rest.SetFieldValue("name", "Luigi's")
	_ = rest.SetFieldValue("serves_pizza", true)
	if err := orm.Save(ctx, db, rest); err != nil {
		t.Fatalf("Save MTI child failed: %v", err)
	}
	idVal, _ := rest.GetFieldValue("id")
	ptrVal, _ := rest.GetFieldValue("place_ptr_id")
	if toInt64(idVal) <= 0 || toInt64(ptrVal) != toInt64(idVal) {
		t.Fatalf("expected MTI parent PK synced to child parent_link: id=%v ptr=%v", idVal, ptrVal)
	}
	if len(events) != 2 || events[0] != "rest_before" || events[1] != "rest_after" {
		t.Fatalf("unexpected hook events: %v", events)
	}

	// Update parent field via UpdateQuery (related_updates)
	uq := orm.NewUpdateQuery(restMeta)
	if err := uq.AddUpdateValues(map[string]any{"name": "Mario's", "serves_pizza": false}); err != nil {
		t.Fatalf("AddUpdateValues MTI failed: %v", err)
	}
	if err := uq.AddFilter("pk", idVal); err != nil {
		t.Fatalf("AddFilter failed: %v", err)
	}
	affected, err := orm.NewSQLUpdateCompiler(uq, db.Backend()).ExecuteSQL(ctx, db)
	if err != nil {
		t.Fatalf("ExecuteSQL MTI update failed: %v", err)
	}
	if affected != 1 {
		t.Fatalf("expected 1 affected row, got %d", affected)
	}
	var dbName string
	if err := db.QueryRowContext(ctx, `SELECT "name" FROM "geo_place" WHERE "id" = ?`, idVal).Scan(&dbName); err != nil {
		t.Fatalf("query parent table failed: %v", err)
	}
	if dbName != "Mario's" {
		t.Fatalf("expected parent name updated to Mario's, got %q", dbName)
	}
}

func TestQEquivalenceLookupsTransformsFunctionsAggregates(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	reg := setupTestRegistry(t)
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema failed: %v", err)
	}

	// Seed reporters, tags, articles
	ada := &Reporter{FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com"}
	grace := &Reporter{FirstName: "Grace", LastName: "Hopper", Email: "grace@example.com"}
	_ = orm.Save(ctx, db, ada)
	_ = orm.Save(ctx, db, grace)

	tagGo := &Tag{Name: "go"}
	tagDB := &Tag{Name: "db"}
	_ = orm.Save(ctx, db, tagGo)
	_ = orm.Save(ctx, db, tagDB)

	a1 := &Article{Headline: "This is Go", Views: 100, PubDate: types.NewDate(2024, 3, 15), ReporterID: types.Some(ada.ID)}
	a2 := &Article{Headline: "This is SQL", Views: 250, PubDate: types.NewDate(2024, 7, 20), ReporterID: types.Some(ada.ID)}
	a3 := &Article{Headline: "Other Topic", Views: 50, PubDate: types.NewDate(2025, 1, 5), ReporterID: types.Some(grace.ID)}
	_ = orm.Save(ctx, db, a1)
	_ = orm.Save(ctx, db, a2)
	_ = orm.Save(ctx, db, a3)

	// Link a1 -> tagGo, a2 -> tagDB via auto-created M2M through model
	throughMeta := articleMeta.ManyToMany[0].Through
	m1 := throughMeta.New()
	_ = m1.SetFieldValue("article_id", a1.ID)
	_ = m1.SetFieldValue("tag_id", tagGo.ID)
	_ = orm.Save(ctx, db, m1)
	m2 := throughMeta.New()
	_ = m2.SetFieldValue("article_id", a2.ID)
	_ = m2.SetFieldValue("tag_id", tagDB.ID)
	_ = orm.Save(ctx, db, m2)

	// 1. Verify KV Q vs typed FieldRef compile to IDENTICAL SQL & args
	headlineField := orm.NewFieldRef[string]("headline")
	q1 := orm.NewQuery(articleMeta)
	if err := q1.AddQ(orm.Q(orm.KV{"headline__startswith": "This"})); err != nil {
		t.Fatalf("q1.AddQ failed: %v", err)
	}
	q2 := orm.NewQuery(articleMeta)
	if err := q2.AddQ(orm.Q(headlineField.StartsWith("This"))); err != nil {
		t.Fatalf("q2.AddQ failed: %v", err)
	}
	sql1, args1, err := orm.NewSQLCompiler(q1, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("compile q1 failed: %v", err)
	}
	sql2, args2, err := orm.NewSQLCompiler(q2, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("compile q2 failed: %v", err)
	}
	if sql1 != sql2 || !reflect.DeepEqual(args1, args2) {
		t.Fatalf("expected identical SQL/args:\n  q1=%s %v\n  q2=%s %v", sql1, args1, sql2, args2)
	}

	// 2. Date transform lookup on SQLite (pub_date__year=2024)
	qYear := orm.NewQuery(articleMeta)
	_ = qYear.AddFilter("pub_date__year", 2024)
	_ = qYear.AddFields([]string{"id"}, false)
	ySQL, yArgs, err := orm.NewSQLCompiler(qYear, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qYear AsSQL failed: %v", err)
	}
	rows, err := db.QueryContext(ctx, ySQL, yArgs...)
	if err != nil {
		t.Fatalf("qYear QueryContext failed (%s): %v", ySQL, err)
	}
	var count2024 int
	for rows.Next() {
		count2024++
	}
	rows.Close()
	if count2024 != 2 {
		t.Fatalf("expected 2 articles in 2024, got %d (sql=%s)", count2024, ySQL)
	}

	// 3. XOR emulation on SQLite: (views > 150) XOR (reporter__first_name == "Ada")
	// a1: views=100(F), Ada(T) -> T
	// a2: views=250(T), Ada(T) -> F
	// a3: views=50(F), Grace(F) -> F
	qXor := orm.NewQuery(articleMeta)
	_ = qXor.AddQ(orm.Xor(orm.KV{"views__gt": 150}, orm.KV{"reporter__first_name": "Ada"}))
	_ = qXor.AddFields([]string{"id"}, false)
	xSQL, xArgs, err := orm.NewSQLCompiler(qXor, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qXor AsSQL failed: %v", err)
	}
	xRows, err := db.QueryContext(ctx, xSQL, xArgs...)
	if err != nil {
		t.Fatalf("qXor QueryContext failed (%s): %v", xSQL, err)
	}
	var xorIDs []int64
	for xRows.Next() {
		var id int64
		_ = xRows.Scan(&id)
		xorIDs = append(xorIDs, id)
	}
	xRows.Close()
	if len(xorIDs) != 1 || xorIDs[0] != a1.ID {
		t.Fatalf("expected only a1 (%d) from XOR, got %v (sql=%s)", a1.ID, xorIDs, xSQL)
	}

	// 4. split_exclude: ~Q(tags__name="go") -> NOT EXISTS (...) -> matches a2 & a3
	qExcl := orm.NewQuery(articleMeta)
	_ = qExcl.AddQ(orm.Not(orm.KV{"tags__name": "go"}))
	_ = qExcl.AddFields([]string{"id"}, false)
	eSQL, eArgs, err := orm.NewSQLCompiler(qExcl, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qExcl AsSQL failed: %v", err)
	}
	if !strings.Contains(eSQL, "NOT (EXISTS") && !strings.Contains(eSQL, "NOT EXISTS") {
		t.Fatalf("expected NOT EXISTS in split_exclude SQL, got: %s", eSQL)
	}
	eRows, err := db.QueryContext(ctx, eSQL, eArgs...)
	if err != nil {
		t.Fatalf("qExcl QueryContext failed (%s): %v", eSQL, err)
	}
	var exclCount int
	for eRows.Next() {
		exclCount++
	}
	eRows.Close()
	if exclCount != 2 {
		t.Fatalf("expected 2 articles excluding tag 'go', got %d", exclCount)
	}

	// 5. TrimJoins: reporter__id=ada.ID should NOT join blog_reporter
	qTrim := orm.NewQuery(articleMeta)
	_ = qTrim.AddFilter("reporter__id", ada.ID)
	trimSQL, _, err := orm.NewSQLCompiler(qTrim, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qTrim AsSQL failed: %v", err)
	}
	if strings.Contains(trimSQL, "JOIN") {
		t.Fatalf("expected TrimJoins to avoid JOIN for reporter__id, got: %s", trimSQL)
	}

	// 6. Functions + Case/When + AggregateQuery execution
	qFuncs := orm.NewQuery(articleMeta)
	_ = qFuncs.AddFields([]string{"id"}, false)
	_ = qFuncs.AddAnnotation("lower_hl", orm.Lower("headline"))
	_ = qFuncs.AddAnnotation("upper_hl", orm.Upper("headline"))
	_ = qFuncs.AddAnnotation("len_hl", orm.Length("headline"))
	_ = qFuncs.AddAnnotation("sub_hl", orm.Substr("headline", 1, 4))
	_ = qFuncs.AddAnnotation("concat_hl", orm.Concat("headline", orm.NewValue("!")))
	_ = qFuncs.AddAnnotation("tier", orm.NewCase(
		[]*orm.When{orm.NewWhen(orm.KV{"views__gte": 200}, orm.NewValue("hot"))},
		orm.NewValue("normal"),
		orm.NewCharField("", orm.WithMaxLength(10)),
	))
	_ = qFuncs.AddFilter("id", a2.ID)
	fSQL, fArgs, err := orm.NewSQLCompiler(qFuncs, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qFuncs AsSQL failed: %v", err)
	}
	var gotID int64
	var gotLower, gotUpper, gotSub, gotConcat, gotTier string
	var gotLen int
	if err := db.QueryRowContext(ctx, fSQL, fArgs...).Scan(&gotID, &gotLower, &gotUpper, &gotLen, &gotSub, &gotConcat, &gotTier); err != nil {
		t.Fatalf("qFuncs scan failed (%s): %v", fSQL, err)
	}
	if gotLower != "this is sql" || gotUpper != "THIS IS SQL" || gotLen != 11 || gotSub != "This" || gotConcat != "This is SQL!" || gotTier != "hot" {
		t.Fatalf("unexpected function outputs: %q %q %d %q %q %q", gotLower, gotUpper, gotLen, gotSub, gotConcat, gotTier)
	}

	// 7. SQLAggregateCompiler: Count, Sum, Avg, Min, Max, StdDev, Variance
	innerQ := orm.NewQuery(articleMeta)
	aggQ := orm.NewAggregateQuery(articleMeta, innerQ)
	_ = aggQ.AddAnnotation("total", orm.Count("*"))
	_ = aggQ.AddAnnotation("sum_views", orm.Sum("views"))
	_ = aggQ.AddAnnotation("avg_views", orm.Avg("views"))
	_ = aggQ.AddAnnotation("min_views", orm.Min("views"))
	_ = aggQ.AddAnnotation("max_views", orm.Max("views"))
	_ = aggQ.AddAnnotation("filtered_cnt", orm.Count("id", orm.WithFilter(orm.Q(orm.KV{"views__gte": 100}))))
	_ = aggQ.AddAnnotation("stddev_views", orm.StdDev("views"))
	_ = aggQ.AddAnnotation("var_views", orm.Variance("views", orm.WithSample()))

	aggRes, err := orm.NewSQLAggregateCompiler(aggQ, db.Backend()).ExecuteSQL(ctx, db)
	if err != nil {
		t.Fatalf("SQLAggregateCompiler.ExecuteSQL failed: %v", err)
	}
	if toInt64(aggRes["total"]) != 3 || toInt64(aggRes["sum_views"]) != 400 || toInt64(aggRes["filtered_cnt"]) != 2 {
		t.Fatalf("unexpected aggregate results: %v", aggRes)
	}

	// 8. SelectRelated + Only/Defer + OrderBy("?") + NullsLast + Limits
	qRel := orm.NewQuery(articleMeta)
	qRel.AddSelectRelated("reporter")
	qRel.AddDeferredLoading([]string{"headline", "reporter_id"}, false) // only
	qRel.OrderBy = nil
	_ = qRel.AddOrdering(orm.F("views").Desc(orm.WithNullsLast()))
	one := int64(2)
	qRel.SetLimits(nil, &one)
	relComp := orm.NewSQLCompiler(qRel, db.Backend())
	relSQL, _, err := relComp.AsSQL(true, false)
	if err != nil {
		t.Fatalf("qRel AsSQL failed: %v", err)
	}
	if !strings.Contains(relSQL, "LEFT OUTER JOIN") || !strings.Contains(relSQL, "NULLS LAST") || !strings.Contains(relSQL, "LIMIT 2") {
		t.Fatalf("unexpected select_related SQL: %s", relSQL)
	}
	if relComp.KlassInfo == nil || len(relComp.KlassInfo.RelatedKlasses) != 1 {
		t.Fatalf("expected KlassInfo with 1 related klass")
	}

	// 9. DeleteCompiler
	dq := orm.NewDeleteQuery(articleMeta)
	_ = dq.AddFilter("views__lt", 100)
	delCount, err := orm.NewSQLDeleteCompiler(dq, db.Backend()).ExecuteSQL(ctx, db)
	if err != nil {
		t.Fatalf("SQLDeleteCompiler failed: %v", err)
	}
	if delCount != 1 {
		t.Fatalf("expected 1 deleted row, got %d", delCount)
	}
}

func TestJoinPromoterSubqueriesLookupsDatesAndConstraints(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	reg := setupTestRegistry(t)
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema failed: %v", err)
	}

	ada := &Reporter{FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com"}
	grace := &Reporter{FirstName: "Grace", LastName: "Hopper", Email: "grace@example.com"}
	_ = orm.Save(ctx, db, ada)
	_ = orm.Save(ctx, db, grace)

	a1 := &Article{Headline: "Alpha 123", Views: 10, PubDate: types.NewDate(2024, 1, 15), ReporterID: types.Some(ada.ID)}
	a2 := &Article{Headline: "Beta 456", Views: 20, PubDate: types.NewDate(2024, 6, 20), ReporterID: types.None[int64]()}
	_ = orm.Save(ctx, db, a1)
	_ = orm.Save(ctx, db, a2)

	// 1. JoinPromoter: OR promotes nullable/reverse join to LEFT OUTER JOIN; AND demotes to INNER JOIN
	qOr := orm.NewQuery(articleMeta)
	_ = qOr.AddQ(orm.Or(orm.KV{"reporter__first_name": "Ada"}, orm.KV{"views": 20}))
	orSQL, _, err := orm.NewSQLCompiler(qOr, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qOr AsSQL failed: %v", err)
	}
	if !strings.Contains(orSQL, "LEFT OUTER JOIN") {
		t.Fatalf("expected LEFT OUTER JOIN from JoinPromoter on OR, got: %s", orSQL)
	}
	// Adding AND reporter__first_name="Ada" demotes back to INNER JOIN
	_ = qOr.AddQ(orm.Q(orm.KV{"reporter__first_name": "Ada"}))
	andSQL, _, err := orm.NewSQLCompiler(qOr, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qOr+AND AsSQL failed: %v", err)
	}
	if strings.Contains(andSQL, "LEFT OUTER JOIN") || !strings.Contains(andSQL, "INNER JOIN") {
		t.Fatalf("expected INNER JOIN after AND demotion, got: %s", andSQL)
	}

	// 2. EmptyResultSet on empty __in
	qEmpty := orm.NewQuery(articleMeta)
	_ = qEmpty.AddFilter("id__in", []int64{})
	_, _, err = orm.NewSQLCompiler(qEmpty, db.Backend()).AsSQL(true, false)
	if !errors.Is(err, dberr.ErrEmptyResultSet) {
		t.Fatalf("expected ErrEmptyResultSet for empty __in, got %v", err)
	}

	// 3. Lookups: range, isnull, regex, iregex, iexact, icontains, endswith, iendswith
	qRange := orm.NewQuery(articleMeta)
	_ = qRange.AddQ(orm.Q(orm.KV{
		"views__range":      []int{5, 15},
		"headline__iregex":  "^alpha [0-9]+$",
		"headline__iendswith": "123",
		"reporter__isnull":  false,
	}))
	_ = qRange.AddFields([]string{"id"}, false)
	rSQL, rArgs, err := orm.NewSQLCompiler(qRange, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qRange AsSQL failed: %v", err)
	}
	var gotID int64
	if err := db.QueryRowContext(ctx, rSQL, rArgs...).Scan(&gotID); err != nil {
		t.Fatalf("qRange query failed (%s): %v", rSQL, err)
	}
	if gotID != a1.ID {
		t.Fatalf("expected a1.ID (%d), got %d", a1.ID, gotID)
	}

	// 4. Exists + OuterRef correlated subquery on Reporter
	subArt := orm.NewQuery(articleMeta)
	_ = subArt.AddFilter("reporter_id", orm.OuterRef("id"))
	qRep := orm.NewQuery(reporterMeta)
	_ = qRep.AddAnnotation("has_article", orm.NewExists(subArt))
	_ = qRep.AddFields([]string{"first_name"}, false)
	_ = qRep.AddOrdering("id")
	repSQL, repArgs, err := orm.NewSQLCompiler(qRep, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qRep Exists AsSQL failed: %v", err)
	}
	repRows, err := db.QueryContext(ctx, repSQL, repArgs...)
	if err != nil {
		t.Fatalf("qRep Exists query failed (%s): %v", repSQL, err)
	}
	var repHas []bool
	for repRows.Next() {
		var name string
		var has bool
		_ = repRows.Scan(&name, &has)
		repHas = append(repHas, has)
	}
	repRows.Close()
	if len(repHas) != 2 || !repHas[0] || repHas[1] {
		t.Fatalf("expected [true, false] for Ada/Grace has_article, got %v", repHas)
	}

	// 5. Dates(), Distinct(), OrderBy("?"), Trim, Coalesce, Cast, Now
	dq, err := orm.NewQuery(articleMeta).Dates("pub_date", "year", "ASC")
	if err != nil {
		t.Fatalf("Dates failed: %v", err)
	}
	dSQL, dArgs, err := orm.NewSQLCompiler(dq, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("Dates AsSQL failed: %v", err)
	}
	var dateVal string
	if err := db.QueryRowContext(ctx, dSQL, dArgs...).Scan(&dateVal); err != nil {
		t.Fatalf("Dates query failed (%s): %v", dSQL, err)
	}
	if !strings.HasPrefix(dateVal, "2024-01-01") {
		t.Fatalf("expected truncated year 2024-01-01, got %q", dateVal)
	}

	qRand := orm.NewQuery(articleMeta)
	qRand.OrderBy = nil
	_ = qRand.AddOrdering("?")
	_ = qRand.AddAnnotation("trimmed", orm.Trim(orm.NewValue("  hi  ")))
	_ = qRand.AddAnnotation("coal", orm.Coalesce(orm.NewValue(nil), orm.NewValue("fallback")))
	_ = qRand.AddAnnotation("cast_views", orm.Cast("views", orm.NewTextField("")))
	_ = qRand.AddAnnotation("now_ts", orm.Now())
	randSQL, randArgs, err := orm.NewSQLCompiler(qRand, db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qRand AsSQL failed: %v", err)
	}
	if !strings.Contains(randSQL, "ORDER BY RAND()") || !strings.Contains(randSQL, "CAST(") || !strings.Contains(randSQL, "CURRENT_TIMESTAMP") {
		t.Fatalf("unexpected qRand SQL: %s", randSQL)
	}
	if rows, err := db.QueryContext(ctx, randSQL, randArgs...); err != nil {
		t.Fatalf("qRand exec failed: %v", err)
	} else {
		rows.Close()
	}

	// 6. GeneratedField + CheckConstraint DDL & CustomSave
	genMeta := &orm.ModelMeta{
		AppLabel:   "math",
		ObjectName: "Box",
		ModelName:  "box",
		DBTable:    "math_box",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewIntegerField("w"),
			orm.NewIntegerField("h"),
			orm.NewGeneratedField("area", nil, orm.NewIntegerField(""), true, orm.WithNull()),
		},
		Constraints: []orm.ConstraintDef{
			{
				Kind:  "CHECK",
				Name:  "w_positive",
				Check: orm.Q(orm.KV{"w__gt": 0}),
			},
		},
	}
	genMeta.LocalFields[3].(*orm.GeneratedField).RawSQL = `"w" * "h"`
	genMeta.Normalize()

	genReg := orm.NewRegistry()
	_ = genReg.Register(genMeta)
	if err := orm.CreateSchema(ctx, db, genReg); err != nil {
		t.Fatalf("CreateSchema with GeneratedField + CheckConstraint failed: %v", err)
	}
	box := orm.NewDynamicModel(genMeta)
	_ = box.SetFieldValue("w", 3)
	_ = box.SetFieldValue("h", 4)
	if err := orm.Save(ctx, db, box); err != nil {
		t.Fatalf("Save box failed: %v", err)
	}
	var area int64
	if err := db.QueryRowContext(ctx, `SELECT "area" FROM "math_box" WHERE "id" = ?`, box.PK()).Scan(&area); err != nil {
		t.Fatalf("query generated area failed: %v", err)
	}
	if area != 12 {
		t.Fatalf("expected generated area=12, got %d", area)
	}
	badBox := orm.NewDynamicModel(genMeta)
	_ = badBox.SetFieldValue("w", -1)
	_ = badBox.SetFieldValue("h", 4)
	if err := orm.Save(ctx, db, badBox); !errors.Is(err, dberr.ErrIntegrity) {
		t.Fatalf("expected ErrIntegrity on CHECK constraint violation, got %v", err)
	}
}

func TestAllScalarFieldPrepsAndDBTypes(t *testing.T) {
	b := sqlite3.New()
	u := types.NewUUID()
	d := types.NewDate(2025, 12, 6)
	tm := types.NewTime(14, 30, 5, 0)
	dur := types.Duration(5 * time.Second)
	dec := types.NewDecimalFromInt(12345, -2)

	fields := []struct {
		f      orm.Field
		sample any
	}{
		{orm.NewAutoField("id"), int64(1)},
		{orm.NewBigAutoField("bid"), int64(2)},
		{orm.NewSmallAutoField("sid"), int64(3)},
		{orm.NewCharField("c", orm.WithMaxLength(20)), "hello"},
		{orm.NewTextField("txt"), "long text"},
		{orm.NewSlugField("slug"), "my-slug"},
		{orm.NewEmailField("email"), "a@b.com"},
		{orm.NewURLField("url"), "https://example.com"},
		{orm.NewUUIDField("uid"), u},
		{orm.NewIntegerField("i"), 42},
		{orm.NewBigIntegerField("bi"), int64(999999999)},
		{orm.NewSmallIntegerField("si"), 7},
		{orm.NewPositiveIntegerField("pi"), 5},
		{orm.NewPositiveBigIntegerField("pbi"), 6},
		{orm.NewPositiveSmallIntegerField("psi"), 8},
		{orm.NewFloatField("fl"), 3.14},
		{orm.NewDecimalField("dec", 10, 2), dec},
		{orm.NewBooleanField("ok"), true},
		{orm.NewDateField("dt"), d},
		{orm.NewDateTimeField("dtm"), time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)},
		{orm.NewTimeField("tm"), tm},
		{orm.NewDurationField("dur"), dur},
		{orm.NewBinaryField("bin"), []byte{1, 2, 3}},
		{orm.NewJSONField("js"), map[string]any{"k": "v"}},
		{orm.NewGenericIPAddressField("ip"), "127.0.0.1"},
		{orm.NewFileField("file"), "uploads/a.txt"},
		{orm.NewFilePathField("fpath"), "/tmp/a.txt"},
		{orm.NewGeneratedField("gen", orm.NewRawSQL("1 + 1", nil), orm.NewIntegerField(""), true), 2},
		{orm.NewArrayField("tags", orm.NewCharField("", orm.WithMaxLength(32))), []string{"a", "b,c"}},
	}

	for _, tc := range fields {
		t.Run(tc.f.InternalType(), func(t *testing.T) {
			if tc.f.DBType(b) == "" {
				t.Fatalf("empty DBType for %s", tc.f.Name())
			}
			spec, err := tc.f.ColumnSpec(nil, b)
			if err != nil {
				t.Fatalf("ColumnSpec error for %s: %v", tc.f.Name(), err)
			}
			if spec.Name == "" {
				t.Fatalf("empty ColumnSpec.Name for %s", tc.f.Name())
			}
			prep, err := tc.f.GetDBPrepSave(tc.sample, b)
			if err != nil {
				t.Fatalf("GetDBPrepSave error for %s: %v", tc.f.Name(), err)
			}
			if _, err := tc.f.FromDBValue(prep, nil, b); err != nil {
				t.Fatalf("FromDBValue error for %s: %v", tc.f.Name(), err)
			}
		})
	}
}

func TestArrayFieldPostgresLiteralRoundTrip(t *testing.T) {
	strArr := orm.NewArrayField("tags", orm.NewCharField("", orm.WithMaxLength(32)))
	got, err := strArr.FromDBValue(`{alpha,"beta,gamma","quote\"here","",NULL}`, nil, nil)
	if err != nil {
		t.Fatalf("FromDBValue failed: %v", err)
	}
	elems, ok := got.([]any)
	if !ok || len(elems) != 5 {
		t.Fatalf("unexpected elements: %#v", got)
	}
	if elems[0] != "alpha" || elems[1] != "beta,gamma" || elems[2] != `quote"here` || elems[3] != "" || elems[4] != nil {
		t.Fatalf("unexpected decoded values: %#v", elems)
	}

	empty, err := strArr.FromDBValue(`{}`, nil, nil)
	if err != nil {
		t.Fatalf("FromDBValue({}) failed: %v", err)
	}
	if e, ok := empty.([]any); !ok || len(e) != 0 {
		t.Fatalf("expected empty []any, got %#v", empty)
	}

	intArr := orm.NewArrayField("nums", orm.NewIntegerField(""))
	gotInts, err := intArr.FromDBValue(`{1,2,-3}`, nil, nil)
	if err != nil {
		t.Fatalf("int FromDBValue failed: %v", err)
	}
	intElems := gotInts.([]any)
	if intElems[0] != int64(1) || intElems[1] != int64(2) || intElems[2] != int64(-3) {
		t.Fatalf("unexpected int elements: %#v", intElems)
	}
}

func TestStringTransformsInFilterAndOrderBy(t *testing.T) {
	b := sqlite3.New()
	db, err := conn.Open("default", b, ":memory:")
	if err != nil {
		t.Fatalf("conn.Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	reg := orm.NewRegistry()
	meta := &orm.ModelMeta{
		AppLabel:   "testapp",
		ModelName:  "tag",
		ObjectName: "Tag",
		DBTable:    "testapp_tag",
		Ordering:   []string{"name__lower"},
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(64)),
		},
		New: func() orm.Model { return nil },
	}
	meta.New = func() orm.Model { return orm.NewDynamicModel(meta) }
	if err := reg.Register(meta); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := reg.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	ctx := context.Background()
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema: %v", err)
	}
	for _, n := range []string{"beta", "Alpha", "  gamma  "} {
		m := meta.New()
		_ = m.SetFieldValue("name", n)
		if err := orm.Save(ctx, db, m); err != nil {
			t.Fatalf("Save %q: %v", n, err)
		}
	}
	items, err := orm.NewQuerySet[orm.Model](db, meta).List(ctx)
	if err != nil {
		t.Fatalf("List with name__lower ordering: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	first, _ := items[0].GetFieldValue("name")
	if first != "  gamma  " {
		t.Fatalf("expected '  gamma  ' first when ordered by lower, got %v", first)
	}
	trimmed, err := orm.NewQuerySet[orm.Model](db, meta).Filter(orm.KV{"name__trim": "gamma"}).Count(ctx)
	if err != nil || trimmed != 1 {
		t.Fatalf("Filter name__trim failed: count=%d err=%v", trimmed, err)
	}
}
