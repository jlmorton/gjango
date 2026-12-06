package fixtures

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// AuthPermission mirrors django.contrib.auth.models.Permission for fixture tests.
type AuthPermission struct {
	orm.BaseModel
	ID            int64
	Name          string
	ContentTypeID int64
	Codename      string
}

var AuthPermissionMeta = &orm.ModelMeta{
	AppLabel:       "auth",
	ModelName:      "permission",
	ObjectName:     "Permission",
	DBTable:        "auth_permission",
	Managed:        true,
	ManagedSet:     true,
	UniqueTogether: [][]string{{"content_type", "codename"}},
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(255)),
		orm.NewForeignKey("content_type", "contenttypes.ContentType", orm.WithToField("id")),
		orm.NewCharField("codename", orm.WithMaxLength(100)),
	},
	New: func() orm.Model {
		m := &AuthPermission{}
		m.State().Adding = true
		return m
	},
}

func init() {
	AuthPermissionMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 3 {
			return nil, fmt.Errorf("expected 3 args for Permission natural key, got %d", len(args))
		}
		codename := fmt.Sprint(args[0])
		appLabel := fmt.Sprint(args[1])
		modelName := fmt.Sprint(args[2])
		ct, err := orm.NewQuerySet[*orm.ContentType](db, orm.ContentTypeMeta).Get(ctx, orm.KV{
			"app_label": appLabel,
			"model":     modelName,
		})
		if err != nil {
			return nil, err
		}
		return orm.NewQuerySet[*AuthPermission](db, AuthPermissionMeta).Get(ctx, orm.KV{
			"codename":        codename,
			"content_type_id": ct.ID,
		})
	}
}

func (m *AuthPermission) ModelMeta() *orm.ModelMeta { return AuthPermissionMeta }
func (m *AuthPermission) PK() any               { return m.ID }
func (m *AuthPermission) SetPK(val any) error   { return m.SetFieldValue("id", val) }

func (m *AuthPermission) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "name":
		return m.Name, nil
	case "content_type_id", "content_type":
		return m.ContentTypeID, nil
	case "codename":
		return m.Codename, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Permission", attname, "", nil)
}

func (m *AuthPermission) SetFieldValue(attname string, val any) error {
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
	case "name":
		if val == nil {
			m.Name = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.Name = v
		return nil
	case "content_type_id", "content_type":
		if val == nil {
			m.ContentTypeID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		m.ContentTypeID = v
		return nil
	case "codename":
		if val == nil {
			m.Codename = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		m.Codename = v
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Permission", attname, "", nil)
}

func (m *AuthPermission) NaturalKeyWithDB(ctx context.Context, db *conn.DB) ([]any, error) {
	ct, err := orm.NewContentTypeManager(db, nil).GetForID(ctx, m.ContentTypeID)
	if err != nil {
		return nil, err
	}
	return []any{m.Codename, ct.AppLabel, ct.Model}, nil
}

// NaturalKey implementations for fixtures models.
func (m *Person) NaturalKey() ([]any, error)          { return []any{m.Name}, nil }
func (m *NaturalKeyThing) NaturalKey() ([]any, error) { return []any{m.Key}, nil }
func (m *CircularA) NaturalKey() ([]any, error)       { return []any{m.Key}, nil }
func (m *CircularB) NaturalKey() ([]any, error)       { return []any{m.Key}, nil }

func setupFixtureMetas() {
	PersonMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("expected 1 arg, got %d", len(args))
		}
		return PersonObjects(db).Get(ctx, orm.KV{"name": args[0]})
	}
	SpyMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"cover_blown": false})
	}
	SpyMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("expected 1 arg, got %d", len(args))
		}
		return SpyObjects(db).Get(ctx, orm.KV{"name": args[0]})
	}
	VisaMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.PrefetchRelated("permissions")
	}
	NaturalKeyThingMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("expected 1 arg, got %d", len(args))
		}
		return NaturalKeyThingObjects(db).Get(ctx, orm.KV{"key": args[0]})
	}
	CircularAMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("expected 1 arg, got %d", len(args))
		}
		return CircularAObjects(db).Get(ctx, orm.KV{"key": args[0]})
	}
	CircularBMeta.GetByNaturalKeyFunc = func(ctx context.Context, db *conn.DB, args ...any) (orm.Model, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("expected 1 arg, got %d", len(args))
		}
		return CircularBObjects(db).Get(ctx, orm.KV{"key": args[0]})
	}
}

func newFixturesSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	setupFixtureMetas()
	reg := orm.NewRegistry()
	if err := orm.RegisterContentType(reg); err != nil {
		t.Fatalf("RegisterContentType: %v", err)
	}
	if err := orm.RegisterSite(reg); err != nil {
		t.Fatalf("RegisterSite: %v", err)
	}
	if err := reg.Register(AuthPermissionMeta); err != nil {
		t.Fatalf("Register AuthPermission: %v", err)
	}
	ProxySpyMeta.ProxyForModel = SpyMeta
	ProxySpyMeta.Parents = map[*orm.ModelMeta]*orm.OneToOneField{SpyMeta: nil}
	ProxySpyMeta.ParentOrder = []*orm.ModelMeta{SpyMeta}
	SpyMeta.Parents = map[*orm.ModelMeta]*orm.OneToOneField{PersonMeta: _dgoFindO2O(SpyMeta, "person_ptr")}
	SpyMeta.ParentOrder = []*orm.ModelMeta{PersonMeta}
	// Register in Django models.py definition order for dumpdata / sort_dependencies parity.
	if err := reg.Register(
		CategoryMeta,
		ArticleMeta,
		BlogMeta,
		BlogArticlesMeta,
		TagMeta,
		PersonMeta,
		SpyMeta,
		ProxySpyMeta,
		VisaMeta,
		VisaPermissionsMeta,
		BookMeta,
		BookAuthorsMeta,
		PrimaryKeyUUIDModelMeta,
		NaturalKeyThingMeta,
		NaturalKeyThingOtherThingsMeta,
		CircularAMeta,
		CircularBMeta,
	); err != nil {
		t.Fatalf("Register fixture models: %v", err)
	}
	if err := reg.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	return ormtest.NewSuite(t, ormtest.Config{Registry: reg})
}

func seedContribData(t *testing.T, ctx context.Context, db *conn.DB) {
	t.Helper()
	ctMgr := orm.NewContentTypeManager(db, nil)
	ctMgr.ClearCache()
	ctArticle, err := ctMgr.GetForModel(ctx, ArticleMeta, true)
	ormtest.AssertNoError(t, err)
	_ = ctArticle

	ctUser, _, err := orm.ContentTypeObjects(db).GetOrCreate(ctx, orm.KV{
		"app_label": "auth",
		"model":     "user",
	})
	ormtest.AssertNoError(t, err)

	for _, p := range []struct{ codename, name string }{
		{"add_user", "Can add user"},
		{"change_user", "Can change user"},
		{"delete_user", "Can delete user"},
	} {
		perm := &AuthPermission{
			Name:          p.name,
			ContentTypeID: ctUser.ID,
			Codename:      p.codename,
		}
		perm.State().Adding = true
		ormtest.AssertNoError(t, orm.Save(ctx, db, perm))
	}

	site := &orm.Site{ID: 1, Domain: "example.com", Name: "example.com"}
	site.State().Adding = true
	ormtest.AssertNoError(t, orm.Save(ctx, db, site))
	ctMgr.ClearCache()
}

func deleteAllSites(t *testing.T, ctx context.Context, db *conn.DB) {
	t.Helper()
	_, _, err := orm.SiteObjects(db).All().Delete(ctx)
	ormtest.AssertNoError(t, err)
}

func fixtureAppDirs() map[string]string {
	return map[string]string{
		"fixtures": filepath.Join(".", "fixtures"),
	}
}

func assertJSONEqual(t *testing.T, gotStr, wantStr string) {
	t.Helper()
	dec1 := json.NewDecoder(strings.NewReader(gotStr))
	dec1.UseNumber()
	var got any
	if err := dec1.Decode(&got); err != nil {
		t.Fatalf("invalid got JSON: %v\nraw: %s", err, gotStr)
	}
	dec2 := json.NewDecoder(strings.NewReader(wantStr))
	dec2.UseNumber()
	var want any
	if err := dec2.Decode(&want); err != nil {
		t.Fatalf("invalid want JSON: %v\nraw: %s", err, wantStr)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON mismatch:\ngot:  %s\nwant: %s", gotStr, wantStr)
	}
}

type xmlCanonNode struct {
	Name     string
	Attrs    map[string]string
	Text     string
	Children []xmlCanonNode
}

func parseCanonXML(t *testing.T, raw string) xmlCanonNode {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(raw))
	var stack []*xmlCanonNode
	var root xmlCanonNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("XML parse error: %v\nraw: %s", err, raw)
		}
		switch v := tok.(type) {
		case xml.StartElement:
			attrs := make(map[string]string, len(v.Attr))
			for _, a := range v.Attr {
				attrs[a.Name.Local] = a.Value
			}
			node := xmlCanonNode{Name: v.Name.Local, Attrs: attrs}
			stack = append(stack, &node)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(v)
			}
		case xml.EndElement:
			top := *stack[len(stack)-1]
			top.Text = strings.TrimSpace(top.Text)
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				root = top
			} else {
				stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, top)
			}
		}
	}
	return root
}

func assertXMLEqual(t *testing.T, gotStr, wantStr string) {
	t.Helper()
	g := parseCanonXML(t, gotStr)
	w := parseCanonXML(t, wantStr)
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("XML mismatch:\ngot:  %s\nwant: %s", gotStr, wantStr)
	}
}

type dumpAssertOpts struct {
	appLabels           []string
	want                string
	format              string
	filename            string
	naturalForeignKeys  bool
	naturalPrimaryKeys  bool
	useBaseManager      bool
	excludeList         []string
	primaryKeys         string
	wantWarningCategory string
	wantWarningMsg      string
}

func dumpDataAssert(t *testing.T, tc *ormtest.TestCase, reg *orm.Registry, opts dumpAssertOpts) []orm.FixtureWarning {
	t.Helper()
	format := opts.format
	if format == "" {
		format = "json"
	}
	var outPath string
	if opts.filename != "" {
		outPath = filepath.Join(t.TempDir(), opts.filename)
	}
	var pks []string
	if opts.primaryKeys != "" {
		for _, p := range strings.Split(opts.primaryKeys, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				pks = append(pks, p)
			}
		}
	}
	var outBuf bytes.Buffer
	res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
		Registry:              reg,
		AppLabels:             opts.appLabels,
		Format:                format,
		Output:                outPath,
		Stdout:                &outBuf,
		UseNaturalForeignKeys: opts.naturalForeignKeys,
		UseNaturalPrimaryKeys: opts.naturalPrimaryKeys,
		UseBaseManager:        opts.useBaseManager,
		Exclude:               opts.excludeList,
		PrimaryKeys:           pks,
	})
	ormtest.AssertNoError(t, err)

	if opts.wantWarningMsg != "" {
		found := false
		for _, w := range res.Warnings {
			if (opts.wantWarningCategory == "" || w.Category == opts.wantWarningCategory) && strings.Contains(w.Message, opts.wantWarningMsg) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected warning (%s) containing %q, got %+v", opts.wantWarningCategory, opts.wantWarningMsg, res.Warnings)
		}
	}

	var got string
	if outPath != "" {
		ext := filepath.Ext(outPath)
		root := strings.TrimSuffix(outPath, ext)
		switch strings.ToLower(ext) {
		case ".gz":
			raw, rErr := readGzipFile(outPath)
			ormtest.AssertNoError(t, rErr)
			got = raw
		case ".zip", ".bz2", ".lzma", ".xz":
			rawBytes, rErr := os.ReadFile(root)
			ormtest.AssertNoError(t, rErr)
			got = string(rawBytes)
		default:
			rawBytes, rErr := os.ReadFile(outPath)
			ormtest.AssertNoError(t, rErr)
			got = string(rawBytes)
		}
	} else {
		got = strings.TrimSpace(outBuf.String())
	}

	switch format {
	case "json":
		assertJSONEqual(t, got, opts.want)
	case "xml":
		assertXMLEqual(t, got, opts.want)
	default:
		if got != opts.want {
			t.Fatalf("output mismatch:\ngot:  %s\nwant: %s", got, opts.want)
		}
	}
	return res.Warnings
}

func assertArticleHeadlines(t *testing.T, tc *ormtest.TestCase, want []string) {
	t.Helper()
	arts, err := ArticleObjects(tc.DB()).All().Fetch(tc.Ctx())
	ormtest.AssertNoError(t, err)
	got := make([]string, len(arts))
	for i, a := range arts {
		got[i] = a.Headline
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Article headlines = %v, want %v", got, want)
	}
}

func TestFixtures(t *testing.T) {
	suite := newFixturesSuite(t)
	appDirs := fixtureAppDirs()

	load := func(t *testing.T, tc *ormtest.TestCase, labels ...string) (*orm.LoadDataResult, error) {
		t.Helper()
		return orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  labels,
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
	}

	// =========================================================================
	// TestCaseFixtureLoadingTests (1)
	// =========================================================================

	suite.RunTestCase("TestCaseFixtureLoadingTests/test_class_fixtures", func(t *testing.T, tc *ormtest.TestCase) {
		seedContribData(t, tc.Ctx(), tc.DB())
		_, err := load(t, tc, "fixture1.json", "fixture2.json")
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker has no place on ESPN",
		})
	})

	// =========================================================================
	// SubclassTestCaseFixtureLoadingTests (1)
	// =========================================================================

	suite.RunTestCase("SubclassTestCaseFixtureLoadingTests/test_class_fixtures", func(t *testing.T, tc *ormtest.TestCase) {
		cnt, err := ArticleObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 articles, got %d", cnt)
		}
	})

	// =========================================================================
	// FixtureLoadingTests (37)
	// =========================================================================

	suite.RunTestCase("FixtureLoadingTests/test_loading_and_dumping", func(t *testing.T, tc *ormtest.TestCase) {
		seedContribData(t, tc.Ctx(), tc.DB())
		deleteAllSites(t, tc.Ctx(), tc.DB())
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"Time to reform copyright",
			"Poker has no place on ESPN",
		})

		fixture1FixturesJSON := `[{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}, {"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}}, {"pk": 3, "model": "fixtures.article", "fields": {"headline": "Time to reform copyright", "pub_date": "2006-06-16T13:00:00"}}]`
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures"}, want: fixture1FixturesJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures.Category"},
			want:      `[{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}]`,
		})
		articlesOnlyJSON := `[{"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}}, {"pk": 3, "model": "fixtures.article", "fields": {"headline": "Time to reform copyright", "pub_date": "2006-06-16T13:00:00"}}]`
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures.Article"}, want: articlesOnlyJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures.Category", "fixtures.Article"}, want: fixture1FixturesJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures.Article", "fixtures.Article"}, want: articlesOnlyJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures.Article", "fixtures"}, want: fixture1FixturesJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures", "fixtures.Article"}, want: fixture1FixturesJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{appLabels: []string{"fixtures"}, want: fixture1FixturesJSON})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures.Category", "sites"},
			want:      `[{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}, {"pk": 1, "model": "sites.site", "fields": {"domain": "example.com", "name": "example.com"}}]`,
		})

		_, err = load(t, tc, "fixture2.json")
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker has no place on ESPN",
		})

		_, err = load(t, tc, "fixture3.xml")
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"XML identified as leading cause of cancer",
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker on TV is great!",
		})

		_, err = load(t, tc, "fixture6.json")
		ormtest.AssertNoError(t, err)
		tags, err := TagObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		tagReprs := make([]string, len(tags))
		for i, tg := range tags {
			art, aErr := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"id": tg.TaggedID})
			ormtest.AssertNoError(t, aErr)
			tagReprs[i] = fmt.Sprintf(`<Tag: <Article: %s> tagged "%s">`, art.Headline, tg.Name)
		}
		sort.Strings(tagReprs)
		wantTags := []string{
			`<Tag: <Article: Copyright is fine the way it is> tagged "copyright">`,
			`<Tag: <Article: Copyright is fine the way it is> tagged "law">`,
		}
		if !slices.Equal(tagReprs, wantTags) {
			t.Fatalf("tags = %v, want %v", tagReprs, wantTags)
		}

		_, err = load(t, tc, "fixture7.xml")
		ormtest.AssertNoError(t, err)
		tags, err = TagObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		tagReprs = make([]string, len(tags))
		for i, tg := range tags {
			art, aErr := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"id": tg.TaggedID})
			ormtest.AssertNoError(t, aErr)
			tagReprs[i] = fmt.Sprintf(`<Tag: <Article: %s> tagged "%s">`, art.Headline, tg.Name)
		}
		sort.Strings(tagReprs)
		wantTags2 := []string{
			`<Tag: <Article: Copyright is fine the way it is> tagged "copyright">`,
			`<Tag: <Article: Copyright is fine the way it is> tagged "legal">`,
			`<Tag: <Article: Django conquers world!> tagged "django">`,
			`<Tag: <Article: Django conquers world!> tagged "world domination">`,
		}
		sort.Strings(wantTags2)
		if !slices.Equal(tagReprs, wantTags2) {
			t.Fatalf("tags = %v, want %v", tagReprs, wantTags2)
		}

		_, err = load(t, tc, "fixture8.json")
		ormtest.AssertNoError(t, err)
		visaReprs := formatVisaReprs(t, tc)
		wantVisas := []string{
			"<Visa: Django Reinhardt Can add user, Can change user, Can delete user>",
			"<Visa: Prince >",
			"<Visa: Stephane Grappelli Can add user>",
		}
		if !slices.Equal(visaReprs, wantVisas) {
			t.Fatalf("visas = %v, want %v", visaReprs, wantVisas)
		}

		_, err = load(t, tc, "fixture9.xml")
		ormtest.AssertNoError(t, err)
		visaReprs = formatVisaReprs(t, tc)
		wantVisas2 := []string{
			`<Visa: Artist formerly known as "Prince" Can change user>`,
			"<Visa: Django Reinhardt Can add user, Can change user, Can delete user>",
			"<Visa: Stephane Grappelli Can add user, Can delete user>",
		}
		if !slices.Equal(visaReprs, wantVisas2) {
			t.Fatalf("visas = %v, want %v", visaReprs, wantVisas2)
		}

		assertArticleHeadlines(t, tc, []string{
			"XML identified as leading cause of cancer",
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker on TV is great!",
		})

		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures.book"},
			want:      `[{"pk": 1, "model": "fixtures.book", "fields": {"name": "Music for all ages", "authors": [3, 1]}}]`,
		})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures.book"},
			want:               `[{"pk": 1, "model": "fixtures.book", "fields": {"name": "Music for all ages", "authors": [["Artist formerly known as \"Prince\""], ["Django Reinhardt"]]}}]`,
			naturalForeignKeys: true,
		})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures.person"},
			want:               `[{"fields": {"name": "Django Reinhardt"}, "model": "fixtures.person"}, {"fields": {"name": "Stephane Grappelli"}, "model": "fixtures.person"}, {"fields": {"name": "Artist formerly known as \"Prince\""}, "model": "fixtures.person"}]`,
			naturalPrimaryKeys: true,
		})

		fullFixturesJSON := `[
			{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}},
			{"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker on TV is great!", "pub_date": "2006-06-16T11:00:00"}},
			{"pk": 3, "model": "fixtures.article", "fields": {"headline": "Copyright is fine the way it is", "pub_date": "2006-06-16T14:00:00"}},
			{"pk": 4, "model": "fixtures.article", "fields": {"headline": "Django conquers world!", "pub_date": "2006-06-16T15:00:00"}},
			{"pk": 5, "model": "fixtures.article", "fields": {"headline": "XML identified as leading cause of cancer", "pub_date": "2006-06-16T16:00:00"}},
			{"pk": 1, "model": "fixtures.tag", "fields": {"tagged_type": ["fixtures", "article"], "name": "copyright", "tagged_id": 3}},
			{"pk": 2, "model": "fixtures.tag", "fields": {"tagged_type": ["fixtures", "article"], "name": "legal", "tagged_id": 3}},
			{"pk": 3, "model": "fixtures.tag", "fields": {"tagged_type": ["fixtures", "article"], "name": "django", "tagged_id": 4}},
			{"pk": 4, "model": "fixtures.tag", "fields": {"tagged_type": ["fixtures", "article"], "name": "world domination", "tagged_id": 4}},
			{"pk": 1, "model": "fixtures.person", "fields": {"name": "Django Reinhardt"}},
			{"pk": 2, "model": "fixtures.person", "fields": {"name": "Stephane Grappelli"}},
			{"pk": 3, "model": "fixtures.person", "fields": {"name": "Artist formerly known as \"Prince\""}},
			{"pk": 1, "model": "fixtures.visa", "fields": {"person": ["Django Reinhardt"], "permissions": [["add_user", "auth", "user"], ["change_user", "auth", "user"], ["delete_user", "auth", "user"]]}},
			{"pk": 2, "model": "fixtures.visa", "fields": {"person": ["Stephane Grappelli"], "permissions": [["add_user", "auth", "user"], ["delete_user", "auth", "user"]]}},
			{"pk": 3, "model": "fixtures.visa", "fields": {"person": ["Artist formerly known as \"Prince\""], "permissions": [["change_user", "auth", "user"]]}},
			{"pk": 1, "model": "fixtures.book", "fields": {"name": "Music for all ages", "authors": [["Artist formerly known as \"Prince\""], ["Django Reinhardt"]]}}
		]`
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               fullFixturesJSON,
			naturalForeignKeys: true,
		})

		fullFixturesXML := `<?xml version="1.0" encoding="utf-8"?><django-objects version="1.0">` +
			`<object pk="1" model="fixtures.category"><field type="CharField" name="title">News Stories</field><field type="TextField" name="description">Latest news stories</field></object>` +
			`<object pk="2" model="fixtures.article"><field type="CharField" name="headline">Poker on TV is great!</field><field type="DateTimeField" name="pub_date">2006-06-16T11:00:00</field></object>` +
			`<object pk="3" model="fixtures.article"><field type="CharField" name="headline">Copyright is fine the way it is</field><field type="DateTimeField" name="pub_date">2006-06-16T14:00:00</field></object>` +
			`<object pk="4" model="fixtures.article"><field type="CharField" name="headline">Django conquers world!</field><field type="DateTimeField" name="pub_date">2006-06-16T15:00:00</field></object>` +
			`<object pk="5" model="fixtures.article"><field type="CharField" name="headline">XML identified as leading cause of cancer</field><field type="DateTimeField" name="pub_date">2006-06-16T16:00:00</field></object>` +
			`<object pk="1" model="fixtures.tag"><field type="CharField" name="name">copyright</field><field to="contenttypes.contenttype" name="tagged_type" rel="ManyToOneRel"><natural>fixtures</natural><natural>article</natural></field><field type="PositiveIntegerField" name="tagged_id">3</field></object>` +
			`<object pk="2" model="fixtures.tag"><field type="CharField" name="name">legal</field><field to="contenttypes.contenttype" name="tagged_type" rel="ManyToOneRel"><natural>fixtures</natural><natural>article</natural></field><field type="PositiveIntegerField" name="tagged_id">3</field></object>` +
			`<object pk="3" model="fixtures.tag"><field type="CharField" name="name">django</field><field to="contenttypes.contenttype" name="tagged_type" rel="ManyToOneRel"><natural>fixtures</natural><natural>article</natural></field><field type="PositiveIntegerField" name="tagged_id">4</field></object>` +
			`<object pk="4" model="fixtures.tag"><field type="CharField" name="name">world domination</field><field to="contenttypes.contenttype" name="tagged_type" rel="ManyToOneRel"><natural>fixtures</natural><natural>article</natural></field><field type="PositiveIntegerField" name="tagged_id">4</field></object>` +
			`<object pk="1" model="fixtures.person"><field type="CharField" name="name">Django Reinhardt</field></object>` +
			`<object pk="2" model="fixtures.person"><field type="CharField" name="name">Stephane Grappelli</field></object>` +
			`<object pk="3" model="fixtures.person"><field type="CharField" name="name">Artist formerly known as "Prince"</field></object>` +
			`<object pk="1" model="fixtures.visa"><field to="fixtures.person" name="person" rel="ManyToOneRel"><natural>Django Reinhardt</natural></field><field to="auth.permission" name="permissions" rel="ManyToManyRel"><object><natural>add_user</natural><natural>auth</natural><natural>user</natural></object><object><natural>change_user</natural><natural>auth</natural><natural>user</natural></object><object><natural>delete_user</natural><natural>auth</natural><natural>user</natural></object></field></object>` +
			`<object pk="2" model="fixtures.visa"><field to="fixtures.person" name="person" rel="ManyToOneRel"><natural>Stephane Grappelli</natural></field><field to="auth.permission" name="permissions" rel="ManyToManyRel"><object><natural>add_user</natural><natural>auth</natural><natural>user</natural></object><object><natural>delete_user</natural><natural>auth</natural><natural>user</natural></object></field></object>` +
			`<object pk="3" model="fixtures.visa"><field to="fixtures.person" name="person" rel="ManyToOneRel"><natural>Artist formerly known as "Prince"</natural></field><field to="auth.permission" name="permissions" rel="ManyToManyRel"><object><natural>change_user</natural><natural>auth</natural><natural>user</natural></object></field></object>` +
			`<object pk="1" model="fixtures.book"><field type="CharField" name="name">Music for all ages</field><field to="fixtures.person" name="authors" rel="ManyToManyRel"><object><natural>Artist formerly known as "Prince"</natural></object><object><natural>Django Reinhardt</natural></object></field></object>` +
			`</django-objects>`
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               fullFixturesXML,
			format:             "xml",
			naturalForeignKeys: true,
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_excludes", func(t *testing.T, tc *ormtest.TestCase) {
		deleteAllSites(t, tc.Ctx(), tc.DB())
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)

		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:   []string{"sites", "fixtures"},
			want:        `[{"pk": 1, "model": "sites.site", "fields": {"domain": "example.com", "name": "example.com"}}]`,
			excludeList: []string{"fixtures"},
		})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:   []string{"sites", "fixtures"},
			want:        `[{"pk": 1, "model": "sites.site", "fields": {"domain": "example.com", "name": "example.com"}}, {"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}]`,
			excludeList: []string{"fixtures.Article", "fixtures.Book"},
		})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:   []string{"sites", "fixtures"},
			want:        `[{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}]`,
			excludeList: []string{"fixtures.Article", "fixtures.Book", "sites"},
		})

		_, err = orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:  suite.Registry(),
			AppLabels: []string{"fixtures", "sites"},
			Exclude:   []string{"foo_app"},
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No installed app with label 'foo_app'.") {
			t.Fatalf("expected CommandError for foo_app, got %v", err)
		}
		_, err = orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:  suite.Registry(),
			AppLabels: []string{"fixtures", "sites"},
			Exclude:   []string{"fixtures.FooModel"},
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "Unknown model: fixtures.FooModel") {
			t.Fatalf("expected CommandError for fixtures.FooModel, got %v", err)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_load_fixture_with_special_characters", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture_with[special]chars")
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "How To Deal With Special Characters" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_filtering_manager", func(t *testing.T, tc *ormtest.TestCase) {
		spy1, err := SpyObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "Paul"})
		ormtest.AssertNoError(t, err)
		spy2, err := SpyObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "Alex", "cover_blown": true})
		ormtest.AssertNoError(t, err)

		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures.Spy"},
			want:      fmt.Sprintf(`[{"pk": %d, "model": "fixtures.spy", "fields": {"cover_blown": false}}]`, spy1.PK()),
		})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:      []string{"fixtures.Spy"},
			want:           fmt.Sprintf(`[{"pk": %d, "model": "fixtures.spy", "fields": {"cover_blown": true}}, {"pk": %d, "model": "fixtures.spy", "fields": {"cover_blown": false}}]`, spy2.PK(), spy1.PK()),
			useBaseManager: true,
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_pks", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "fixture2.json")
		ormtest.AssertNoError(t, err)

		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:   []string{"fixtures.Article"},
			want:        `[{"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}}, {"pk": 3, "model": "fixtures.article", "fields": {"headline": "Copyright is fine the way it is", "pub_date": "2006-06-16T14:00:00"}}]`,
			primaryKeys: "2,3",
		})
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:   []string{"fixtures.Article"},
			want:        `[{"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}}]`,
			primaryKeys: "2",
		})

		for _, badLabels := range [][]string{{"fixtures"}, nil, {"fixtures.Article", "fixtures.category"}} {
			_, err = orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
				Registry:    suite.Registry(),
				AppLabels:   badLabels,
				PrimaryKeys: []string{"2", "3"},
			})
			if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "You can only use --pks option with one model") {
				t.Fatalf("expected CommandError for --pks with %v, got %v", badLabels, err)
			}
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_uuid_pks", func(t *testing.T, tc *ormtest.TestCase) {
		m1, err := PrimaryKeyUUIDModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		m2, err := PrimaryKeyUUIDModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)

		res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:    suite.Registry(),
			AppLabels:   []string{"fixtures.PrimaryKeyUUIDModel"},
			PrimaryKeys: []string{m1.ID.String(), m2.ID.String()},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(res.Output, fmt.Sprintf(`"pk": "%s"`, m1.ID.String())) {
			t.Fatalf("missing m1 UUID in dumpdata: %s", res.Output)
		}
		if !strings.Contains(res.Output, fmt.Sprintf(`"pk": "%s"`, m2.ID.String())) {
			t.Fatalf("missing m2 UUID in dumpdata: %s", res.Output)
		}
	})

	fixture1Want := `[{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}, {"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}}, {"pk": 3, "model": "fixtures.article", "fields": {"headline": "Time to reform copyright", "pub_date": "2006-06-16T13:00:00"}}]`

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_file_output", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures"},
			want:      fixture1Want,
			filename:  "dumpdata.json",
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_file_gzip_output", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures"},
			want:      fixture1Want,
			filename:  "dumpdata.json.gz",
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_file_bz2_output", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("No bz2 compression encoder in Go standard library")
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_file_lzma_output", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("No lzma library detected.")
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_file_xz_output", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("No lzma library detected.")
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_with_file_zip_output", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:           []string{"fixtures"},
			want:                fixture1Want,
			filename:            "dumpdata.json.zip",
			wantWarningCategory: "RuntimeWarning",
			wantWarningMsg:      "Unsupported file extension (.zip). Fixtures saved in 'dumpdata.json'.",
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_progressbar", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture1.json")
		ormtest.AssertNoError(t, err)
		outPath := filepath.Join(t.TempDir(), "pb.json")
		var outBuf bytes.Buffer
		_, err = orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:     suite.Registry(),
			AppLabels:    []string{"fixtures"},
			Format:       "json",
			Output:       outPath,
			Stdout:       &outBuf,
			IsTTY:        true,
			Verbosity:    1,
			VerbositySet: true,
		})
		ormtest.AssertNoError(t, err)
		wantSuffix := "[" + strings.Repeat(".", 50) + "]\n"
		if !strings.HasSuffix(outBuf.String(), wantSuffix) {
			t.Fatalf("expected progressbar ending with %q, got %q", wantSuffix, outBuf.String())
		}

		outBuf.Reset()
		_, err = orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:     suite.Registry(),
			AppLabels:    []string{"fixtures"},
			Format:       "json",
			Output:       outPath,
			Stdout:       &outBuf,
			IsTTY:        true,
			Verbosity:    0,
			VerbositySet: true,
		})
		ormtest.AssertNoError(t, err)
		if outBuf.String() != "" {
			t.Fatalf("expected empty progressbar output with verbosity=0, got %q", outBuf.String())
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_proxy_without_concrete", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := ProxySpyObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "Paul"})
		ormtest.AssertNoError(t, err)
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:           []string{"fixtures.ProxySpy"},
			want:                "[]",
			wantWarningCategory: "ProxyModelWarning",
			wantWarningMsg:      "fixtures.ProxySpy is a proxy model and won't be serialized.",
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_proxy_with_concrete", func(t *testing.T, tc *ormtest.TestCase) {
		spy, err := ProxySpyObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "Paul"})
		ormtest.AssertNoError(t, err)
		warnings := dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures.ProxySpy", "fixtures.Spy"},
			want:      fmt.Sprintf(`[{"pk": %d, "model": "fixtures.spy", "fields": {"cover_blown": false}}]`, spy.PK()),
		})
		if len(warnings) != 0 {
			t.Fatalf("expected 0 warnings, got %+v", warnings)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_dumpdata_objects_with_prefetch_related", func(t *testing.T, tc *ormtest.TestCase) {
		seedContribData(t, tc.Ctx(), tc.DB())
		_, err := load(t, tc, "fixture6.json", "fixture8.json")
		ormtest.AssertNoError(t, err)
		orm.NewContentTypeManager(tc.DB(), suite.Registry()).ClearCache()
		ormtest.AssertNumQueries(t, tc.DB(), 5, func() {
			dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
				appLabels:          []string{"fixtures.visa"},
				want:               `[{"fields": {"permissions": [["add_user", "auth", "user"]], "person": ["Stephane Grappelli"]}, "model": "fixtures.visa", "pk": 2}, {"fields": {"permissions": [], "person": ["Prince"]}, "model": "fixtures.visa", "pk": 3}]`,
				naturalForeignKeys: true,
				primaryKeys:        "2,3",
			})
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_compress_format_loading", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture4.json")
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "Django pets kitten" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_compressed_specified_loading", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture5.json.zip")
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "WoW subscribers now outnumber readers" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_compressed_loading", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture5.zip")
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "WoW subscribers now outnumber readers" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_compressed_loading_gzip", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture5.json.gz")
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "WoW subscribers now outnumber readers" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_compressed_loading_bz2", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture5.json.bz2")
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "WoW subscribers now outnumber readers" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_compressed_loading_lzma", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("No lzma library detected.")
	})

	suite.RunTestCase("FixtureLoadingTests/test_compressed_loading_xz", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("No lzma library detected.")
	})

	suite.RunTestCase("FixtureLoadingTests/test_ambiguous_compressed_fixture", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "fixture5")
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "Multiple fixtures named 'fixture5'") {
			t.Fatalf("expected CommandError Multiple fixtures named 'fixture5', got %v", err)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_db_loading", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "db_fixture_1")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "db_fixture_2")
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"Who needs more than one database?",
			"Who needs to use compressed data?",
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_loaddata_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "invalid.json")
		if !errors.Is(err, dberr.ErrIntegrity) || !strings.Contains(err.Error(), "Could not load fixtures.Article(pk=1):") {
			t.Fatalf("expected IntegrityError with 'Could not load fixtures.Article(pk=1):', got %v", err)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_loaddata_null_characters_on_postgresql", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("prohibits_null_characters_in_text_exception only on PostgreSQL")
		}
		_, err := load(t, tc, "null_character_in_field_value.json")
		if err == nil || !strings.Contains(err.Error(), "Could not load fixtures.Article(pk=2):") {
			t.Fatalf("expected error containing 'Could not load fixtures.Article(pk=2):', got %v", err)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_loaddata_app_option", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"db_fixture_1"},
			AppFixtureDirs: appDirs,
			AppLabel:       "someotherapp",
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No fixture named 'db_fixture_1' found.") {
			t.Fatalf("expected CommandError, got %v", err)
		}
		cnt, err := ArticleObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 articles, got %d", cnt)
		}
		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"db_fixture_1"},
			AppFixtureDirs: appDirs,
			AppLabel:       "fixtures",
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if art.Headline != "Who needs more than one database?" {
			t.Fatalf("headline = %q", art.Headline)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_loaddata_verbosity_three", func(t *testing.T, tc *ormtest.TestCase) {
		var out bytes.Buffer
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture1.json"},
			AppFixtureDirs: appDirs,
			Stdout:         &out,
			Verbosity:      3,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		want := "\rProcessed 1 object(s).\rProcessed 2 object(s).\rProcessed 3 object(s).\rProcessed 4 object(s).\n"
		if !strings.Contains(out.String(), want) {
			t.Fatalf("expected %q in %q", want, out.String())
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_loading_using", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"db_fixture_1"},
			AppFixtureDirs: appDirs,
			Database:       "default",
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"db_fixture_2"},
			AppFixtureDirs: appDirs,
			Database:       "default",
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"Who needs more than one database?",
			"Who needs to use compressed data?",
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_unmatched_identifier_loading", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "db_fixture_3")
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No fixture named 'db_fixture_3' found.") {
			t.Fatalf("expected CommandError, got %v", err)
		}
		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"db_fixture_3"},
			AppFixtureDirs: appDirs,
			Database:       "default",
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No fixture named 'db_fixture_3' found.") {
			t.Fatalf("expected CommandError, got %v", err)
		}
		cnt, err := ArticleObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 articles, got %d", cnt)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_output_formats", func(t *testing.T, tc *ormtest.TestCase) {
		seedContribData(t, tc.Ctx(), tc.DB())
		_, err := load(t, tc, "fixture1")
		ormtest.AssertNoError(t, err)
		_, err = load(t, tc, "fixture6")
		ormtest.AssertNoError(t, err)

		tags, err := TagObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		tagReprs := make([]string, len(tags))
		for i, tg := range tags {
			art, aErr := ArticleObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"id": tg.TaggedID})
			ormtest.AssertNoError(t, aErr)
			tagReprs[i] = fmt.Sprintf(`<Tag: <Article: %s> tagged "%s">`, art.Headline, tg.Name)
		}
		sort.Strings(tagReprs)
		wantTags := []string{
			`<Tag: <Article: Time to reform copyright> tagged "copyright">`,
			`<Tag: <Article: Time to reform copyright> tagged "law">`,
		}
		if !slices.Equal(tagReprs, wantTags) {
			t.Fatalf("tags = %v, want %v", tagReprs, wantTags)
		}

		wantJSON := `[
			{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}},
			{"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}},
			{"pk": 3, "model": "fixtures.article", "fields": {"headline": "Time to reform copyright", "pub_date": "2006-06-16T13:00:00"}},
			{"pk": 1, "model": "fixtures.tag", "fields": {"tagged_type": ["fixtures", "article"], "name": "copyright", "tagged_id": 3}},
			{"pk": 2, "model": "fixtures.tag", "fields": {"tagged_type": ["fixtures", "article"], "name": "law", "tagged_id": 3}},
			{"pk": 1, "model": "fixtures.person", "fields": {"name": "Django Reinhardt"}},
			{"pk": 2, "model": "fixtures.person", "fields": {"name": "Stephane Grappelli"}},
			{"pk": 3, "model": "fixtures.person", "fields": {"name": "Prince"}}
		]`
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               wantJSON,
			naturalForeignKeys: true,
		})

		wantXML := `<?xml version="1.0" encoding="utf-8"?><django-objects version="1.0">` +
			`<object pk="1" model="fixtures.category"><field type="CharField" name="title">News Stories</field><field type="TextField" name="description">Latest news stories</field></object>` +
			`<object pk="2" model="fixtures.article"><field type="CharField" name="headline">Poker has no place on ESPN</field><field type="DateTimeField" name="pub_date">2006-06-16T12:00:00</field></object>` +
			`<object pk="3" model="fixtures.article"><field type="CharField" name="headline">Time to reform copyright</field><field type="DateTimeField" name="pub_date">2006-06-16T13:00:00</field></object>` +
			`<object pk="1" model="fixtures.tag"><field type="CharField" name="name">copyright</field><field to="contenttypes.contenttype" name="tagged_type" rel="ManyToOneRel"><natural>fixtures</natural><natural>article</natural></field><field type="PositiveIntegerField" name="tagged_id">3</field></object>` +
			`<object pk="2" model="fixtures.tag"><field type="CharField" name="name">law</field><field to="contenttypes.contenttype" name="tagged_type" rel="ManyToOneRel"><natural>fixtures</natural><natural>article</natural></field><field type="PositiveIntegerField" name="tagged_id">3</field></object>` +
			`<object pk="1" model="fixtures.person"><field type="CharField" name="name">Django Reinhardt</field></object>` +
			`<object pk="2" model="fixtures.person"><field type="CharField" name="name">Stephane Grappelli</field></object>` +
			`<object pk="3" model="fixtures.person"><field type="CharField" name="name">Prince</field></object>` +
			`</django-objects>`
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               wantXML,
			format:             "xml",
			naturalForeignKeys: true,
		})
	})

	suite.RunTestCase("FixtureLoadingTests/test_loading_with_exclude_app", func(t *testing.T, tc *ormtest.TestCase) {
		deleteAllSites(t, tc.Ctx(), tc.DB())
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture1"},
			AppFixtureDirs: appDirs,
			Exclude:        []string{"fixtures"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		ac, _ := ArticleObjects(tc.DB()).All().Count(tc.Ctx())
		cc, _ := CategoryObjects(tc.DB()).All().Count(tc.Ctx())
		if ac != 0 || cc != 0 {
			t.Fatalf("expected 0 articles & categories, got %d, %d", ac, cc)
		}
		site, err := orm.SiteObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if site.Domain != "example.com" {
			t.Fatalf("site.Domain = %q", site.Domain)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_loading_with_exclude_model", func(t *testing.T, tc *ormtest.TestCase) {
		deleteAllSites(t, tc.Ctx(), tc.DB())
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture1"},
			AppFixtureDirs: appDirs,
			Exclude:        []string{"fixtures.Article"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		ac, _ := ArticleObjects(tc.DB()).All().Count(tc.Ctx())
		if ac != 0 {
			t.Fatalf("expected 0 articles, got %d", ac)
		}
		cat, err := CategoryObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if cat.Title != "News Stories" {
			t.Fatalf("cat.Title = %q", cat.Title)
		}
		site, err := orm.SiteObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if site.Domain != "example.com" {
			t.Fatalf("site.Domain = %q", site.Domain)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_exclude_option_errors", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture1"},
			AppFixtureDirs: appDirs,
			Exclude:        []string{"foo_app"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No installed app with label 'foo_app'.") {
			t.Fatalf("expected CommandError for foo_app, got %v", err)
		}
		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture1"},
			AppFixtureDirs: appDirs,
			Exclude:        []string{"fixtures.FooModel"},
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "Unknown model: fixtures.FooModel") {
			t.Fatalf("expected CommandError for fixtures.FooModel, got %v", err)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_stdin_without_format", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "-")
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "--format must be specified when reading from stdin.") {
			t.Fatalf("expected CommandError for stdin without format, got %v", err)
		}
	})

	suite.RunTestCase("FixtureLoadingTests/test_loading_stdin", func(t *testing.T, tc *ormtest.TestCase) {
		fJSON, err := os.Open(filepath.Join("fixtures", "fixture1.json"))
		ormtest.AssertNoError(t, err)
		defer fJSON.Close()
		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"-"},
			AppFixtureDirs: appDirs,
			Format:         "json",
			Stdin:          fJSON,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"Time to reform copyright",
			"Poker has no place on ESPN",
		})

		fXML, err := os.Open(filepath.Join("fixtures", "fixture3.xml"))
		ormtest.AssertNoError(t, err)
		defer fXML.Close()
		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"-"},
			AppFixtureDirs: appDirs,
			Format:         "xml",
			Stdin:          fXML,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		assertArticleHeadlines(t, tc, []string{
			"XML identified as leading cause of cancer",
			"Time to reform copyright",
			"Poker on TV is great!",
		})
	})

	// =========================================================================
	// NonexistentFixtureTests (2)
	// =========================================================================

	suite.RunTestCase("NonexistentFixtureTests/test_loaddata_not_existent_fixture_file", func(t *testing.T, tc *ormtest.TestCase) {
		var out bytes.Buffer
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"this_fixture_doesnt_exist"},
			AppFixtureDirs: appDirs,
			Stdout:         &out,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No fixture named 'this_fixture_doesnt_exist' found.") {
			t.Fatalf("expected CommandError, got %v", err)
		}
	})

	suite.RunTestCase("NonexistentFixtureTests/test_nonexistent_fixture_no_constraint_checking", func(t *testing.T, tc *ormtest.TestCase) {
		disabledCalls, enabledCalls := 0, 0
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:             suite.Registry(),
			FixtureLabels:        []string{"this_fixture_doesnt_exist"},
			AppFixtureDirs:       appDirs,
			Verbosity:            0,
			VerbositySet:         true,
			OnDisableConstraints: func() { disabledCalls++ },
			OnEnableConstraints:  func() { enabledCalls++ },
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No fixture named 'this_fixture_doesnt_exist' found.") {
			t.Fatalf("expected CommandError, got %v", err)
		}
		if disabledCalls != 0 || enabledCalls != 0 {
			t.Fatalf("expected 0 constraint check calls, got disable=%d enable=%d", disabledCalls, enabledCalls)
		}
	})

	// =========================================================================
	// FixtureTransactionTests (1)
	// =========================================================================

	suite.RunTransactionTestCase("FixtureTransactionTests/test_format_discovery", func(t *testing.T, tc *ormtest.TransactionTestCase) {
		deleteAllSites(t, tc.Ctx(), tc.DB())
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture1"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		arts, err := ArticleObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var headlines []string
		for _, a := range arts {
			headlines = append(headlines, a.Headline)
		}
		if !slices.Equal(headlines, []string{"Time to reform copyright", "Poker has no place on ESPN"}) {
			t.Fatalf("headlines = %v", headlines)
		}

		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture2"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "Multiple fixtures named 'fixture2'") {
			t.Fatalf("expected Multiple fixtures named 'fixture2', got %v", err)
		}

		res, err := orm.DumpData(tc.Ctx(), tc.DB(), orm.DumpDataOptions{
			Registry:  suite.Registry(),
			AppLabels: []string{"fixtures"},
		})
		ormtest.AssertNoError(t, err)
		assertJSONEqual(t, res.Output, `[{"pk": 1, "model": "fixtures.category", "fields": {"description": "Latest news stories", "title": "News Stories"}}, {"pk": 2, "model": "fixtures.article", "fields": {"headline": "Poker has no place on ESPN", "pub_date": "2006-06-16T12:00:00"}}, {"pk": 3, "model": "fixtures.article", "fields": {"headline": "Time to reform copyright", "pub_date": "2006-06-16T13:00:00"}}]`)

		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"fixture4"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		arts, err = ArticleObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		headlines = nil
		for _, a := range arts {
			headlines = append(headlines, a.Headline)
		}
		if !slices.Equal(headlines, []string{"Django pets kitten", "Time to reform copyright", "Poker has no place on ESPN"}) {
			t.Fatalf("headlines = %v", headlines)
		}
	})

	// =========================================================================
	// ForwardReferenceTests (4)
	// =========================================================================

	suite.RunTestCase("ForwardReferenceTests/test_forward_reference_fk", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_reference_fk.json")
		ormtest.AssertNoError(t, err)
		things, err := NaturalKeyThingObjects(tc.DB()).OrderBy("id").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(things) != 2 || !things[0].OtherThingID.Valid || things[0].OtherThingID.V != things[1].ID || !things[1].OtherThingID.Valid || things[1].OtherThingID.V != things[0].ID {
			t.Fatalf("unexpected FK forward ref state: %+v", things)
		}
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures"},
			want:      `[{"model": "fixtures.naturalkeything", "pk": 1, "fields": {"key": "t1", "other_thing": 2, "other_things": []}}, {"model": "fixtures.naturalkeything", "pk": 2, "fields": {"key": "t2", "other_thing": 1, "other_things": []}}]`,
		})
	})

	suite.RunTestCase("ForwardReferenceTests/test_forward_reference_fk_natural_key", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_reference_fk_natural_key.json")
		ormtest.AssertNoError(t, err)
		things, err := NaturalKeyThingObjects(tc.DB()).OrderBy("id").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(things) != 2 || !things[0].OtherThingID.Valid || things[0].OtherThingID.V != things[1].ID || !things[1].OtherThingID.Valid || things[1].OtherThingID.V != things[0].ID {
			t.Fatalf("unexpected FK natural key forward ref state: %+v", things)
		}
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               `[{"model": "fixtures.naturalkeything", "fields": {"key": "t1", "other_thing": ["t2"], "other_things": []}}, {"model": "fixtures.naturalkeything", "fields": {"key": "t2", "other_thing": ["t1"], "other_things": []}}]`,
			naturalPrimaryKeys: true,
			naturalForeignKeys: true,
		})
	})

	suite.RunTestCase("ForwardReferenceTests/test_forward_reference_m2m", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_reference_m2m.json")
		ormtest.AssertNoError(t, err)
		cnt, err := NaturalKeyThingObjects(tc.DB()).All().Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected 3 things, got %d", cnt)
		}
		t1, err := NaturalKeyThingObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"key": "t1"})
		ormtest.AssertNoError(t, err)
		mgr, err := t1.OtherThings(tc.DB())
		ormtest.AssertNoError(t, err)
		keys, err := mgr.All().OrderBy("key").ValuesListFlat(tc.Ctx(), "key")
		ormtest.AssertNoError(t, err)
		if len(keys) != 2 || keys[0] != "t2" || keys[1] != "t3" {
			t.Fatalf("unexpected M2M keys: %v", keys)
		}
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures"},
			want:      `[{"model": "fixtures.naturalkeything", "pk": 1, "fields": {"key": "t1", "other_thing": null, "other_things": [2, 3]}}, {"model": "fixtures.naturalkeything", "pk": 2, "fields": {"key": "t2", "other_thing": null, "other_things": []}}, {"model": "fixtures.naturalkeything", "pk": 3, "fields": {"key": "t3", "other_thing": null, "other_things": []}}]`,
		})
	})

	suite.RunTestCase("ForwardReferenceTests/test_forward_reference_m2m_natural_key", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "forward_reference_m2m_natural_key.json")
		ormtest.AssertNoError(t, err)
		t1, err := NaturalKeyThingObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"key": "t1"})
		ormtest.AssertNoError(t, err)
		mgr, err := t1.OtherThings(tc.DB())
		ormtest.AssertNoError(t, err)
		keys, err := mgr.All().OrderBy("key").ValuesListFlat(tc.Ctx(), "key")
		ormtest.AssertNoError(t, err)
		if len(keys) != 2 || keys[0] != "t2" || keys[1] != "t3" {
			t.Fatalf("unexpected M2M natural keys: %v", keys)
		}
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               `[{"model": "fixtures.naturalkeything", "fields": {"key": "t1", "other_thing": null, "other_things": [["t2"], ["t3"]]}}, {"model": "fixtures.naturalkeything", "fields": {"key": "t2", "other_thing": null, "other_things": []}}, {"model": "fixtures.naturalkeything", "fields": {"key": "t3", "other_thing": null, "other_things": []}}]`,
			naturalPrimaryKeys: true,
			naturalForeignKeys: true,
		})
	})

	// =========================================================================
	// CircularReferenceTests (2)
	// =========================================================================

	suite.RunTestCase("CircularReferenceTests/test_circular_reference", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "circular_reference.json")
		ormtest.AssertNoError(t, err)
		objA, err := CircularAObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		objB, err := CircularBObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if !objA.ObjID.Valid || objA.ObjID.V != objB.ID || !objB.ObjID.Valid || objB.ObjID.V != objA.ID {
			t.Fatalf("unexpected circular refs: %+v / %+v", objA, objB)
		}
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels: []string{"fixtures"},
			want:      `[{"model": "fixtures.circulara", "pk": 1, "fields": {"key": "x", "obj": 1}}, {"model": "fixtures.circularb", "pk": 1, "fields": {"key": "y", "obj": 1}}]`,
		})
	})

	suite.RunTestCase("CircularReferenceTests/test_circular_reference_natural_key", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := load(t, tc, "circular_reference_natural_key.json")
		ormtest.AssertNoError(t, err)
		objA, err := CircularAObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		objB, err := CircularBObjects(tc.DB()).Get(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if !objA.ObjID.Valid || objA.ObjID.V != objB.ID || !objB.ObjID.Valid || objB.ObjID.V != objA.ID {
			t.Fatalf("unexpected circular natural refs: %+v / %+v", objA, objB)
		}
		dumpDataAssert(t, tc, suite.Registry(), dumpAssertOpts{
			appLabels:          []string{"fixtures"},
			want:               `[{"model": "fixtures.circulara", "fields": {"key": "x", "obj": ["y"]}}, {"model": "fixtures.circularb", "fields": {"key": "y", "obj": ["x"]}}]`,
			naturalPrimaryKeys: true,
			naturalForeignKeys: true,
		})
	})
}

func formatVisaReprs(t *testing.T, tc *ormtest.TestCase) []string {
	t.Helper()
	visas, err := VisaObjects(tc.DB()).All().Fetch(tc.Ctx())
	ormtest.AssertNoError(t, err)
	out := make([]string, len(visas))
	for i, v := range visas {
		p, err := v.Person(tc.Ctx(), tc.DB())
		ormtest.AssertNoError(t, err)
		mgr, err := v.Permissions(tc.DB())
		ormtest.AssertNoError(t, err)
		permsRaw, err := mgr.All().OrderBy("id").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		pNames := make([]string, 0, len(permsRaw))
		for _, pr := range permsRaw {
			if ap, ok := pr.(*AuthPermission); ok {
				pNames = append(pNames, ap.Name)
			} else if n, gErr := pr.GetFieldValue("name"); gErr == nil {
				pNames = append(pNames, fmt.Sprint(n))
			}
		}
		out[i] = fmt.Sprintf("<Visa: %s %s>", p.Name, strings.Join(pNames, ", "))
	}
	sort.Strings(out)
	return out
}

func readGzipFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gr.Close()
	b, err := io.ReadAll(gr)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
