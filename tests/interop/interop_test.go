package interop

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

const (
	unicodeHeadline  = "日本語テスト — café 🚀"
	asciiHeadline    = "Python ASCII Article"
	updatedHeadline  = "Go Updated Headline — αβγ"
	goNewHeadline    = "Go Created Article — 東京 🦀"
	deleteTargetText = "Delete Me From Go"
)

func interopPaths(t *testing.T) (pythonBin, djangoTestsDir string) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	py := filepath.Join(root, "python", ".venv", "bin", "python")
	testsDir := filepath.Join(root, "third_party", "django", "tests")
	if _, err := os.Stat(py); err != nil {
		t.Skipf("python venv not present at %s: %v", py, err)
	}
	if _, err := os.Stat(testsDir); err != nil {
		t.Skipf("third_party/django/tests not present at %s: %v", testsDir, err)
	}
	return py, testsDir
}

type stepAState struct {
	ArticleASCIIID      int64  `json:"article_ascii_id"`
	ArticleUnicodeID    int64  `json:"article_unicode_id"`
	ArticleDeleteID     int64  `json:"article_delete_id"`
	SelfRefParentID     int64  `json:"selfref_parent_id"`
	SelfRefChildID      int64  `json:"selfref_child_id"`
	FeaturedArticleID   int64  `json:"featured_article_id"`
	PKDefaultUUID       string `json:"pk_default_uuid"`
	PKDbDefaultUUID     int64  `json:"pk_db_default_uuid"`
	PKFalseyDefaultUUID int64  `json:"pk_falsey_default_uuid"`
	ChildPKDefaultUUID  string `json:"child_pk_default_uuid"`
}

type stepCExpected struct {
	UpdatedArticleID    int64  `json:"updated_article_id"`
	UpdatedHeadline     string `json:"updated_headline"`
	UpdatedPubDateISO   string `json:"updated_pub_date_iso"`
	UnicodeArticleID    int64  `json:"unicode_article_id"`
	UnicodeHeadline     string `json:"unicode_headline"`
	DeletedArticleID    int64  `json:"deleted_article_id"`
	GoArticleID         int64  `json:"go_article_id"`
	GoHeadline          string `json:"go_headline"`
	GoPubDateISO        string `json:"go_pub_date_iso"`
	GoSelfRefID         int64  `json:"go_selfref_id"`
	PySelfRefParentID   int64  `json:"py_selfref_parent_id"`
	GoFeaturedID        int64  `json:"go_featured_id"`
	GoPKDefaultUUID     string `json:"go_pk_default_uuid"`
	GoChildPKDefaultUID string `json:"go_child_pk_default_uuid"`
}

func runPythonScript(t *testing.T, script string, args ...string) string {
	t.Helper()
	pythonBin, djangoTestsDir := interopPaths(t)
	cmdArgs := append([]string{"-c", script}, args...)
	cmd := exec.Command(pythonBin, cmdArgs...)
	cmd.Env = append(os.Environ(), "GJANGO_DJANGO_TESTS_DIR="+djangoTestsDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("python failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

const pythonBootstrap = `
import json, os, sys, uuid
from datetime import datetime

sys.path.insert(0, os.environ["GJANGO_DJANGO_TESTS_DIR"])

from django.conf import settings
db_path = sys.argv[1]
settings.configure(
    DATABASES={"default": {"ENGINE": "django.db.backends.sqlite3", "NAME": db_path}},
    INSTALLED_APPS=["basic"],
    SECRET_KEY="interop-test-secret-key",
    DEFAULT_AUTO_FIELD="django.db.models.AutoField",
    USE_TZ=False,
)
import django
django.setup()

from django.db import connection
from basic.models import (
    Article,
    ChildPrimaryKeyWithDefault,
    FeaturedArticle,
    PrimaryKeyWithDbDefault,
    PrimaryKeyWithDefault,
    PrimaryKeyWithFalseyDbDefault,
    PrimaryKeyWithFalseyDefault,
    SelfRef,
)
`

func runStepAPythonSeed(t *testing.T, dbPath string) stepAState {
	t.Helper()
	script := pythonBootstrap + `
with connection.schema_editor() as editor:
    for model in (
        Article,
        FeaturedArticle,
        SelfRef,
        PrimaryKeyWithDefault,
        PrimaryKeyWithDbDefault,
        PrimaryKeyWithFalseyDefault,
        PrimaryKeyWithFalseyDbDefault,
        ChildPrimaryKeyWithDefault,
    ):
        editor.create_model(model)

art_ascii = Article.objects.create(
    headline=` + `"` + asciiHeadline + `"` + `,
    pub_date=datetime(2005, 7, 28, 0, 0, 0),
)
art_unicode = Article.objects.create(
    headline=` + `"` + unicodeHeadline + `"` + `,
    pub_date=datetime(2005, 7, 28, 12, 34, 56, 123456),
)
art_delete = Article.objects.create(
    headline=` + `"` + deleteTargetText + `"` + `,
    pub_date=datetime(2006, 1, 2, 3, 4, 5),
)

sr_parent = SelfRef.objects.create(selfref=None, article=art_ascii, article_cited=None)
sr_child = SelfRef.objects.create(selfref=sr_parent, article=art_unicode, article_cited=art_ascii)

featured = FeaturedArticle.objects.create(article=art_unicode)
pk_default = PrimaryKeyWithDefault.objects.create()
pk_db_default = PrimaryKeyWithDbDefault.objects.create()
pk_falsey_default = PrimaryKeyWithFalseyDefault.objects.create()
child_pk_default = ChildPrimaryKeyWithDefault.objects.create()

print(json.dumps({
    "article_ascii_id": art_ascii.id,
    "article_unicode_id": art_unicode.id,
    "article_delete_id": art_delete.id,
    "selfref_parent_id": sr_parent.id,
    "selfref_child_id": sr_child.id,
    "featured_article_id": featured.id,
    "pk_default_uuid": str(pk_default.uuid),
    "pk_db_default_uuid": pk_db_default.uuid,
    "pk_falsey_default_uuid": pk_falsey_default.uuid,
    "child_pk_default_uuid": str(child_pk_default.pk),
}))
`
	out := runPythonScript(t, script, dbPath)
	var st stepAState
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &st); err != nil {
		t.Fatalf("unmarshal Step A JSON (%q): %v", out, err)
	}
	return st
}

func assertStepAReadback(t *testing.T, ctx context.Context, db *conn.DB, st stepAState) (*Article, *Article, *SelfRef) {
	t.Helper()

	artASCII, err := ArticleObjects(db).Get(ctx, orm.KV{"id": st.ArticleASCIIID})
	if err != nil {
		t.Fatalf("get ASCII article: %v", err)
	}
	if artASCII.Headline != asciiHeadline {
		t.Fatalf("ASCII headline mismatch: got %q, want %q", artASCII.Headline, asciiHeadline)
	}
	wantZeroUS := time.Date(2005, 7, 28, 0, 0, 0, 0, time.UTC)
	if !artASCII.PubDate.Equal(wantZeroUS) || artASCII.PubDate.Nanosecond() != 0 {
		t.Fatalf("zero-us pub_date mismatch: got %v (ns=%d), want %v", artASCII.PubDate, artASCII.PubDate.Nanosecond(), wantZeroUS)
	}

	artUnicode, err := ArticleObjects(db).Get(ctx, orm.KV{"id": st.ArticleUnicodeID})
	if err != nil {
		t.Fatalf("get Unicode article: %v", err)
	}
	if artUnicode.Headline != unicodeHeadline {
		t.Fatalf("Unicode headline mismatch: got %q, want %q", artUnicode.Headline, unicodeHeadline)
	}
	wantNonZeroUS := time.Date(2005, 7, 28, 12, 34, 56, 123456000, time.UTC)
	if !artUnicode.PubDate.Equal(wantNonZeroUS) || artUnicode.PubDate.Nanosecond() != 123456000 {
		t.Fatalf("non-zero-us pub_date mismatch: got %v (ns=%d), want %v", artUnicode.PubDate, artUnicode.PubDate.Nanosecond(), wantNonZeroUS)
	}

	artDel, err := ArticleObjects(db).Get(ctx, orm.KV{"id": st.ArticleDeleteID})
	if err != nil {
		t.Fatalf("get delete-target article: %v", err)
	}

	srParent, err := SelfRefObjects(db).Get(ctx, orm.KV{"id": st.SelfRefParentID})
	if err != nil {
		t.Fatalf("get SelfRef parent: %v", err)
	}
	if srParent.SelfrefID.Valid {
		t.Fatalf("expected NULL selfref on parent, got %v", srParent.SelfrefID)
	}
	if !srParent.ArticleID.Valid || srParent.ArticleID.V != st.ArticleASCIIID {
		t.Fatalf("parent SelfRef article_id mismatch: got %+v, want %d", srParent.ArticleID, st.ArticleASCIIID)
	}
	if srParent.ArticleCitedID.Valid {
		t.Fatalf("expected NULL article_cited on parent, got %+v", srParent.ArticleCitedID)
	}

	srChild, err := SelfRefObjects(db).Get(ctx, orm.KV{"id": st.SelfRefChildID})
	if err != nil {
		t.Fatalf("get SelfRef child: %v", err)
	}
	if !srChild.SelfrefID.Valid || srChild.SelfrefID.V != st.SelfRefParentID {
		t.Fatalf("child SelfRef selfref_id mismatch: got %+v, want %d", srChild.SelfrefID, st.SelfRefParentID)
	}
	if !srChild.ArticleID.Valid || srChild.ArticleID.V != st.ArticleUnicodeID {
		t.Fatalf("child SelfRef article_id mismatch: got %+v, want %d", srChild.ArticleID, st.ArticleUnicodeID)
	}
	if !srChild.ArticleCitedID.Valid || srChild.ArticleCitedID.V != st.ArticleASCIIID {
		t.Fatalf("child SelfRef article_cited_id mismatch: got %+v, want %d", srChild.ArticleCitedID, st.ArticleASCIIID)
	}

	feat, err := FeaturedArticleObjects(db).Get(ctx, orm.KV{"id": st.FeaturedArticleID})
	if err != nil {
		t.Fatalf("get FeaturedArticle: %v", err)
	}
	if feat.ArticleID != st.ArticleUnicodeID {
		t.Fatalf("FeaturedArticle.ArticleID mismatch: got %d, want %d", feat.ArticleID, st.ArticleUnicodeID)
	}

	wantPKUUID, err := types.ParseUUID(st.PKDefaultUUID)
	if err != nil {
		t.Fatalf("parse PKDefaultUUID %q: %v", st.PKDefaultUUID, err)
	}
	pkDef, err := PrimaryKeyWithDefaultObjects(db).Get(ctx, orm.KV{"uuid": wantPKUUID})
	if err != nil {
		t.Fatalf("get PrimaryKeyWithDefault: %v", err)
	}
	if pkDef.UUID != wantPKUUID {
		t.Fatalf("PrimaryKeyWithDefault UUID mismatch: got %s, want %s", pkDef.UUID, wantPKUUID)
	}

	pkDbDef, err := PrimaryKeyWithDbDefaultObjects(db).Get(ctx, orm.KV{"uuid": st.PKDbDefaultUUID})
	if err != nil {
		t.Fatalf("get PrimaryKeyWithDbDefault: %v", err)
	}
	if pkDbDef.UUID != st.PKDbDefaultUUID {
		t.Fatalf("PrimaryKeyWithDbDefault UUID mismatch: got %d, want %d", pkDbDef.UUID, st.PKDbDefaultUUID)
	}

	pkFalsey, err := PrimaryKeyWithFalseyDefaultObjects(db).Get(ctx, orm.KV{"uuid": st.PKFalseyDefaultUUID})
	if err != nil {
		t.Fatalf("get PrimaryKeyWithFalseyDefault: %v", err)
	}
	if pkFalsey.UUID != st.PKFalseyDefaultUUID {
		t.Fatalf("PrimaryKeyWithFalseyDefault UUID mismatch: got %d, want %d", pkFalsey.UUID, st.PKFalseyDefaultUUID)
	}

	wantChildUUID, err := types.ParseUUID(st.ChildPKDefaultUUID)
	if err != nil {
		t.Fatalf("parse ChildPKDefaultUUID %q: %v", st.ChildPKDefaultUUID, err)
	}
	childPK, err := ChildPrimaryKeyWithDefaultObjects(db).Get(ctx, orm.KV{"primarykeywithdefault_ptr_id": wantChildUUID})
	if err != nil {
		t.Fatalf("get ChildPrimaryKeyWithDefault: %v", err)
	}
	if childPK.PrimarykeywithdefaultPtrID != wantChildUUID {
		t.Fatalf("ChildPrimaryKeyWithDefault PK mismatch: got %s, want %s", childPK.PrimarykeywithdefaultPtrID, wantChildUUID)
	}

	return artASCII, artDel, srParent
}

func verifyFiltersAndSelectRelated(t *testing.T, ctx context.Context, db *conn.DB, st stepAState) {
	t.Helper()

	startsRows, err := ArticleObjects(db).Filter(ArticleFields.Headline.StartsWith("日本語")).Fetch(ctx)
	if err != nil {
		t.Fatalf("StartsWith filter failed: %v", err)
	}
	if len(startsRows) != 1 || startsRows[0].ID != st.ArticleUnicodeID {
		t.Fatalf("StartsWith expected [%d], got %+v", st.ArticleUnicodeID, startsRows)
	}

	icontainsRows, err := ArticleObjects(db).Filter(ArticleFields.Headline.IContains("café")).Fetch(ctx)
	if err != nil {
		t.Fatalf("IContains filter failed: %v", err)
	}
	if len(icontainsRows) != 1 || icontainsRows[0].ID != st.ArticleUnicodeID {
		t.Fatalf("IContains(café) expected [%d], got %+v", st.ArticleUnicodeID, icontainsRows)
	}

	icontainsASCII, err := ArticleObjects(db).Filter(ArticleFields.Headline.IContains("ascii")).Fetch(ctx)
	if err != nil {
		t.Fatalf("IContains(ascii) filter failed: %v", err)
	}
	if len(icontainsASCII) != 1 || icontainsASCII[0].ID != st.ArticleASCIIID {
		t.Fatalf("IContains(ascii) expected [%d], got %+v", st.ArticleASCIIID, icontainsASCII)
	}

	yearRows, err := ArticleObjects(db).Filter(ArticleFields.PubDate.Year().Exact(2005)).OrderBy(ArticleFields.ID.Asc()).Fetch(ctx)
	if err != nil {
		t.Fatalf("Year filter failed: %v", err)
	}
	if len(yearRows) != 2 || yearRows[0].ID != st.ArticleASCIIID || yearRows[1].ID != st.ArticleUnicodeID {
		t.Fatalf("Year(2005) expected [%d, %d], got %+v", st.ArticleASCIIID, st.ArticleUnicodeID, yearRows)
	}

	nullSelfRef, err := SelfRefObjects(db).Filter(SelfRefFields.Selfref.IsNull(true)).Fetch(ctx)
	if err != nil {
		t.Fatalf("SelfRef IsNull(true) failed: %v", err)
	}
	if len(nullSelfRef) != 1 || nullSelfRef[0].ID != st.SelfRefParentID {
		t.Fatalf("IsNull(true) expected [%d], got %+v", st.SelfRefParentID, nullSelfRef)
	}

	nonNullSelfRef, err := SelfRefObjects(db).
		Filter(SelfRefFields.Selfref.IsNull(false)).
		SelectRelated("selfref", "article", "article_cited").
		Fetch(ctx)
	if err != nil {
		t.Fatalf("SelfRef IsNull(false).SelectRelated failed: %v", err)
	}
	if len(nonNullSelfRef) != 1 || nonNullSelfRef[0].ID != st.SelfRefChildID {
		t.Fatalf("IsNull(false) expected [%d], got %+v", st.SelfRefChildID, nonNullSelfRef)
	}
	gotChild := nonNullSelfRef[0]
	if gotChild.CachedSelfref() == nil || gotChild.CachedSelfref().ID != st.SelfRefParentID {
		t.Fatalf("SelectRelated CachedSelfref mismatch: %+v", gotChild.CachedSelfref())
	}
	if gotChild.CachedArticle() == nil || gotChild.CachedArticle().Headline != unicodeHeadline {
		t.Fatalf("SelectRelated CachedArticle mismatch: %+v", gotChild.CachedArticle())
	}
	if gotChild.CachedArticleCited() == nil || gotChild.CachedArticleCited().Headline != asciiHeadline {
		t.Fatalf("SelectRelated CachedArticleCited mismatch: %+v", gotChild.CachedArticleCited())
	}

	featuredSR, err := FeaturedArticleObjects(db).
		Filter(FeaturedArticleFields.ID.Exact(st.FeaturedArticleID)).
		SelectRelated("article").
		Fetch(ctx)
	if err != nil {
		t.Fatalf("FeaturedArticle SelectRelated failed: %v", err)
	}
	if len(featuredSR) != 1 || featuredSR[0].CachedArticle() == nil || featuredSR[0].CachedArticle().ID != st.ArticleUnicodeID {
		t.Fatalf("FeaturedArticle CachedArticle mismatch: %+v", featuredSR)
	}
}

func applyGoMutations(
	t *testing.T,
	ctx context.Context,
	db *conn.DB,
	st stepAState,
	artASCII *Article,
	artDel *Article,
	srParent *SelfRef,
) stepCExpected {
	t.Helper()

	updatedPubDate := time.Date(2024, 2, 29, 23, 59, 58, 654321000, time.UTC)
	artASCII.Headline = updatedHeadline
	artASCII.PubDate = updatedPubDate
	if err := artASCII.Save(ctx, db); err != nil {
		t.Fatalf("update artASCII.Save failed: %v", err)
	}

	deletedCount, _, err := artDel.Delete(ctx, db)
	if err != nil {
		t.Fatalf("artDel.Delete failed: %v", err)
	}
	if deletedCount != 1 {
		t.Fatalf("expected 1 deleted row, got %d", deletedCount)
	}

	goPubDate := time.Date(2025, 11, 12, 8, 9, 10, 987654000, time.UTC)
	goArt := NewArticle()
	goArt.Headline = goNewHeadline
	goArt.PubDate = goPubDate
	if err := goArt.Save(ctx, db); err != nil {
		t.Fatalf("insert goArt.Save failed: %v", err)
	}
	if goArt.ID == 0 {
		t.Fatal("expected non-zero ID after goArt.Save")
	}

	goSR := NewSelfRef()
	goSR.SetSelfref(srParent)
	goSR.SetArticle(goArt)
	if err := goSR.Save(ctx, db); err != nil {
		t.Fatalf("insert goSR.Save failed: %v", err)
	}

	goFeat := NewFeaturedArticle()
	goFeat.SetArticle(goArt)
	if err := goFeat.Save(ctx, db); err != nil {
		t.Fatalf("insert goFeat.Save failed: %v", err)
	}

	goPKDef := NewPrimaryKeyWithDefault()
	if goPKDef.UUID == (types.UUID{}) {
		t.Fatal("expected NewPrimaryKeyWithDefault to populate UUID default")
	}
	if err := goPKDef.Save(ctx, db); err != nil {
		t.Fatalf("insert goPKDef.Save failed: %v", err)
	}

	goChildPK := NewChildPrimaryKeyWithDefault()
	goChildPK.PrimarykeywithdefaultPtrID = goChildPK.UUID
	if err := goChildPK.Save(ctx, db); err != nil {
		t.Fatalf("insert goChildPK.Save failed: %v", err)
	}

	return stepCExpected{
		UpdatedArticleID:    artASCII.ID,
		UpdatedHeadline:     updatedHeadline,
		UpdatedPubDateISO:   updatedPubDate.Format("2006-01-02T15:04:05.000000"),
		UnicodeArticleID:    st.ArticleUnicodeID,
		UnicodeHeadline:     unicodeHeadline,
		DeletedArticleID:    st.ArticleDeleteID,
		GoArticleID:         goArt.ID,
		GoHeadline:          goNewHeadline,
		GoPubDateISO:        goPubDate.Format("2006-01-02T15:04:05.000000"),
		GoSelfRefID:         goSR.ID,
		PySelfRefParentID:   st.SelfRefParentID,
		GoFeaturedID:        goFeat.ID,
		GoPKDefaultUUID:     goPKDef.UUID.String(),
		GoChildPKDefaultUID: goChildPK.PrimarykeywithdefaultPtrID.String(),
	}
}

func verifyStepCPython(t *testing.T, dbPath string, exp stepCExpected) {
	t.Helper()
	expJSON, err := json.Marshal(exp)
	if err != nil {
		t.Fatalf("marshal Step C expected JSON: %v", err)
	}

	script := pythonBootstrap + `
exp = json.loads(sys.argv[2])

updated = Article.objects.get(id=exp["updated_article_id"])
assert updated.headline == exp["updated_headline"], f"headline {updated.headline!r}"
assert updated.pub_date.isoformat(timespec="microseconds") == exp["updated_pub_date_iso"], (
    f"updated pub_date {updated.pub_date.isoformat(timespec='microseconds')!r} != {exp['updated_pub_date_iso']!r}"
)

uni = Article.objects.get(id=exp["unicode_article_id"])
assert uni.headline == exp["unicode_headline"], f"unicode headline {uni.headline!r}"
assert uni.pub_date == datetime(2005, 7, 28, 12, 34, 56, 123456), f"unicode pub_date {uni.pub_date!r}"

assert not Article.objects.filter(id=exp["deleted_article_id"]).exists(), "deleted article still exists"

go_art = Article.objects.get(id=exp["go_article_id"])
assert go_art.headline == exp["go_headline"], f"go headline {go_art.headline!r}"
assert go_art.pub_date.isoformat(timespec="microseconds") == exp["go_pub_date_iso"], (
    f"go pub_date {go_art.pub_date.isoformat(timespec='microseconds')!r} != {exp['go_pub_date_iso']!r}"
)

go_sr = SelfRef.objects.select_related("selfref", "article").get(id=exp["go_selfref_id"])
assert go_sr.selfref_id == exp["py_selfref_parent_id"], f"go_sr.selfref_id={go_sr.selfref_id}"
assert go_sr.article_id == exp["go_article_id"], f"go_sr.article_id={go_sr.article_id}"
assert go_sr.article_cited_id is None, f"go_sr.article_cited_id={go_sr.article_cited_id}"
assert go_sr.article.headline == exp["go_headline"]

go_feat = FeaturedArticle.objects.select_related("article").get(id=exp["go_featured_id"])
assert go_feat.article_id == exp["go_article_id"]
assert go_art.featured.id == go_feat.id

want_uuid = uuid.UUID(exp["go_pk_default_uuid"])
go_pk = PrimaryKeyWithDefault.objects.get(uuid=want_uuid)
assert go_pk.uuid == want_uuid

want_child_uuid = uuid.UUID(exp["go_child_pk_default_uuid"])
go_child = ChildPrimaryKeyWithDefault.objects.get(pk=want_child_uuid)
assert isinstance(go_child.uuid, uuid.UUID) and go_child.uuid == want_child_uuid
assert PrimaryKeyWithDefault.objects.filter(uuid=want_child_uuid).exists()

print("STEP_C_OK")
`
	out := runPythonScript(t, script, dbPath, string(expJSON))
	if strings.TrimSpace(out) != "STEP_C_OK" {
		t.Fatalf("unexpected Step C output: %q", out)
	}
}

func TestPythonGoSQLiteInterop(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "shared.sqlite3")

	// Step A: Python creates schema & inserts rows.
	st := runStepAPythonSeed(t, dbPath)

	// Step B: Go opens the same SQLite database, verifies Python rows, runs filters/select_related, mutates.
	db, err := conn.Open(conn.DefaultAlias, sqlite3.New(), dbPath)
	if err != nil {
		t.Fatalf("conn.Open(%q) failed: %v", dbPath, err)
	}
	defer db.Close()

	artASCII, artDel, srParent := assertStepAReadback(t, ctx, db, st)
	verifyFiltersAndSelectRelated(t, ctx, db, st)
	exp := applyGoMutations(t, ctx, db, st, artASCII, artDel, srParent)

	// Step C: Python reads back and verifies all Go mutations.
	verifyStepCPython(t, dbPath, exp)
}
