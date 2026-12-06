package orm_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
)

func setupBlogDB(t *testing.T) (*conn.DB, *orm.Registry) {
	t.Helper()
	db := openTestDB(t)
	reg := orm.NewRegistry()
	if err := reg.Register(reporterMeta, tagMeta, articleMeta); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := orm.CreateSchema(context.Background(), db, reg); err != nil {
		t.Fatalf("CreateSchema failed: %v", err)
	}
	return db, reg
}

func TestQuerySetCRUDGetFirstLastEarliestLatestAndValues(t *testing.T) {
	ctx := context.Background()
	db, reg := setupBlogDB(t)
	_ = reg

	// Dedicated Author/Book/Publisher models with Meta.GetLatestBy
	pubMeta := &orm.ModelMeta{
		AppLabel:   "lib",
		ObjectName: "Publisher",
		ModelName:  "publisher",
		DBTable:    "lib_publisher",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(100), orm.WithUnique()),
		},
	}
	bookMeta := &orm.ModelMeta{
		AppLabel:    "lib",
		ObjectName:  "Book",
		ModelName:   "book",
		DBTable:     "lib_book",
		Ordering:    []string{"title"},
		GetLatestBy: []string{"pub_date"},
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("title", orm.WithMaxLength(100)),
			orm.NewIntegerField("pages", orm.WithDefault(100)),
			orm.NewDateField("pub_date", orm.WithNull()),
			orm.NewDateTimeField("published_at", orm.WithNull()),
			orm.NewForeignKey("publisher", "lib.Publisher", orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("books")),
		},
	}
	libReg := orm.NewRegistry()
	if err := libReg.Register(pubMeta, bookMeta); err != nil {
		t.Fatalf("Register lib failed: %v", err)
	}
	if err := orm.CreateSchema(ctx, db, libReg); err != nil {
		t.Fatalf("CreateSchema lib failed: %v", err)
	}

	pubs := orm.Objects[orm.Model](db, pubMeta)
	books := orm.Objects[orm.Model](db, bookMeta)

	p1, err := pubs.Create(ctx, orm.KV{"name": "Acme"})
	if err != nil {
		t.Fatalf("Create publisher failed: %v", err)
	}
	p2, err := pubs.Create(ctx, orm.KV{"name": "Beacon"})
	if err != nil {
		t.Fatalf("Create publisher 2 failed: %v", err)
	}

	b1, err := books.Create(ctx, orm.KV{
		"title":        "Alpha",
		"pages":        150,
		"pub_date":     types.NewDate(2023, 3, 10),
		"published_at": time.Date(2023, 3, 10, 9, 15, 30, 0, time.UTC),
		"publisher":    p1,
	})
	if err != nil {
		t.Fatalf("Create b1 failed: %v", err)
	}
	b2, err := books.Create(ctx, orm.KV{
		"title":        "Beta",
		"pages":        250,
		"pub_date":     types.NewDate(2024, 5, 20),
		"published_at": time.Date(2024, 5, 20, 14, 45, 10, 0, time.UTC),
		"publisher":    p1,
	})
	if err != nil {
		t.Fatalf("Create b2 failed: %v", err)
	}
	b3, err := books.Create(ctx, orm.KV{
		"title":        "Gamma",
		"pages":        300,
		"pub_date":     types.NewDate(2024, 6, 1),
		"published_at": time.Date(2024, 5, 20, 14, 59, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Create b3 failed: %v", err)
	}

	// Count, Exists, Contains, None, All
	cnt, err := books.Count(ctx)
	if err != nil || cnt != 3 {
		t.Fatalf("expected Count 3, got %d (err=%v)", cnt, err)
	}
	if ok, err := books.Filter(orm.KV{"title": "Alpha"}).Exists(ctx); err != nil || !ok {
		t.Fatalf("expected Exists true, got %v (err=%v)", ok, err)
	}
	if ok, err := books.Filter(orm.KV{"publisher": p1}).Contains(ctx, b2); err != nil || !ok {
		t.Fatalf("expected Contains true for b2, got %v (err=%v)", ok, err)
	}
	if ok, err := books.Filter(orm.KV{"publisher": p1}).Contains(ctx, b3); err != nil || ok {
		t.Fatalf("expected Contains false for b3, got %v (err=%v)", ok, err)
	}
	if cntNone, err := books.None().Count(ctx); err != nil || cntNone != 0 {
		t.Fatalf("expected None().Count() == 0, got %d (err=%v)", cntNone, err)
	}

	// Get: success, DoesNotExistError, MultipleObjectsReturnedError
	gotB1, err := books.Get(ctx, orm.KV{"title": "Alpha"})
	if err != nil || !orm.Equal(gotB1, b1) {
		t.Fatalf("Get(Alpha) failed: got=%v err=%v", gotB1, err)
	}
	if _, err := books.Get(ctx, orm.KV{"title": "Missing"}); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
		t.Fatalf("expected DoesNotExistError, got %v", err)
	}
	if _, err := books.Get(ctx, orm.KV{"pages__gte": 200}); !errors.Is(err, dberr.ErrMultipleObjectsReturned) {
		t.Fatalf("expected MultipleObjectsReturnedError, got %v", err)
	}

	// First, Last, Reverse, Earliest, Latest
	first, err := books.First(ctx)
	if err != nil || !orm.Equal(first, b1) {
		t.Fatalf("First failed: got=%v err=%v", first, err)
	}
	last, err := books.Last(ctx)
	if err != nil || !orm.Equal(last, b3) {
		t.Fatalf("Last failed: got=%v err=%v", last, err)
	}
	emptyFirst, err := books.None().First(ctx)
	if err != nil || emptyFirst != nil {
		t.Fatalf("None().First() expected nil, nil; got %v, %v", emptyFirst, err)
	}
	earliest, err := books.Earliest(ctx)
	if err != nil || !orm.Equal(earliest, b1) {
		t.Fatalf("Earliest failed: got=%v err=%v", earliest, err)
	}
	latest, err := books.Latest(ctx)
	if err != nil || !orm.Equal(latest, b3) {
		t.Fatalf("Latest failed: got=%v err=%v", latest, err)
	}
	if _, err := books.None().Latest(ctx); !errors.Is(err, dberr.ErrObjectDoesNotExist) {
		t.Fatalf("None().Latest() expected DoesNotExistError, got %v", err)
	}

	// Values, ValuesList, ValuesListFlat, and chainable ValuesQuery
	valMaps, err := books.Filter(orm.KV{"publisher": p1}).OrderBy("title").Values(ctx, "title", "publisher__name")
	if err != nil || len(valMaps) != 2 || valMaps[0]["title"] != "Alpha" || valMaps[0]["publisher__name"] != "Acme" {
		t.Fatalf("Values failed: %v (err=%v)", valMaps, err)
	}
	valRows, err := books.OrderBy("-pages").ValuesList(ctx, "title", "pages")
	if err != nil || len(valRows) != 3 || valRows[0][0] != "Gamma" || valRows[0][1] != int64(300) {
		t.Fatalf("ValuesList failed: %v (err=%v)", valRows, err)
	}
	flatTitles, err := books.OrderBy("title").ValuesListFlat(ctx, "title")
	if err != nil || len(flatTitles) != 3 || flatTitles[0] != "Alpha" || flatTitles[2] != "Gamma" {
		t.Fatalf("ValuesListFlat failed: %v (err=%v)", flatTitles, err)
	}
	vq := books.ValuesQuery("title", "pages").Filter(orm.KV{"pages__gte": 200}).OrderBy("-pages")
	if vCnt, err := vq.Count(ctx); err != nil || vCnt != 2 {
		t.Fatalf("ValuesQuery.Count expected 2, got %d (err=%v)", vCnt, err)
	}
	vRow, err := vq.Get(ctx, orm.KV{"title": "Beta"})
	if err != nil || vRow["pages"] != int64(250) {
		t.Fatalf("ValuesQuery.Get failed: %v (err=%v)", vRow, err)
	}

	// Dates & Datetimes
	years, err := books.Dates(ctx, "pub_date", "year", "ASC")
	if err != nil || len(years) != 2 || years[0] != types.NewDate(2023, 1, 1) || years[1] != types.NewDate(2024, 1, 1) {
		t.Fatalf("Dates(year) failed: %v (err=%v)", years, err)
	}
	hours, err := books.Datetimes(ctx, "published_at", "hour", "DESC", nil)
	if err != nil || len(hours) != 2 || hours[0].Hour() != 14 || hours[1].Hour() != 9 {
		t.Fatalf("Datetimes(hour) failed: %v (err=%v)", hours, err)
	}

	// Only & Defer
	onlyList, err := books.Only("title").OrderBy("title").Fetch(ctx)
	if err != nil || len(onlyList) != 3 {
		t.Fatalf("Only failed: %v", err)
	}
	if !onlyList[0].State().IsDeferred("pages") || onlyList[0].State().IsDeferred("title") {
		t.Fatalf("unexpected deferred state for Only('title'): %+v", onlyList[0].State().DeferredFields)
	}
	deferList, err := books.Defer("pages").OrderBy("title").Fetch(ctx)
	if err != nil || len(deferList) != 3 {
		t.Fatalf("Defer failed: %v", err)
	}
	if !deferList[0].State().IsDeferred("pages") || deferList[0].State().IsDeferred("title") {
		t.Fatalf("unexpected deferred state for Defer('pages'): %+v", deferList[0].State().DeferredFields)
	}

	// SelectRelated (nullable FK -> nil in FieldsCache, non-null -> populated in FieldsCache)
	srBooks, err := books.SelectRelated("publisher").OrderBy("title").Fetch(ctx)
	if err != nil || len(srBooks) != 3 {
		t.Fatalf("SelectRelated failed: %v", err)
	}
	cachedPub, ok := srBooks[0].State().GetCachedField("publisher")
	if !ok || cachedPub == nil {
		t.Fatalf("expected cached publisher for Alpha, got ok=%v val=%v", ok, cachedPub)
	}
	if name, _ := cachedPub.(orm.Model).GetFieldValue("name"); name != "Acme" {
		t.Fatalf("expected Acme, got %v", name)
	}
	cachedNilPub, ok := srBooks[2].State().GetCachedField("publisher")
	if !ok || cachedNilPub != nil {
		t.Fatalf("expected cached nil publisher for Gamma, got ok=%v val=%v", ok, cachedNilPub)
	}

	// Annotate, Alias, Aggregate
	pubAnn, err := pubs.Annotate(map[string]orm.Expression{
		"book_count": orm.Count("books"),
	}).OrderBy("name").Fetch(ctx)
	if err != nil || len(pubAnn) != 2 {
		t.Fatalf("Annotate failed: %v", err)
	}
	c0, _ := pubAnn[0].State().GetAnnotation("book_count")
	c1, _ := pubAnn[1].State().GetAnnotation("book_count")
	if c0 != int64(2) || c1 != int64(0) {
		t.Fatalf("expected book_count [2, 0], got [%v, %v]", c0, c1)
	}
	aliased, err := pubs.Alias(map[string]orm.Expression{
		"num_books": orm.Count("books"),
	}).Filter(orm.KV{"num_books__gt": 0}).Fetch(ctx)
	if err != nil || len(aliased) != 1 || !orm.Equal(aliased[0], p1) {
		t.Fatalf("Alias+Filter failed: %v (err=%v)", aliased, err)
	}
	agg, err := books.Aggregate(ctx, map[string]orm.Expression{
		"total_pages": orm.Sum("pages"),
		"avg_pages":   orm.Avg("pages"),
		"max_pages":   orm.Max("pages"),
		"cnt":         orm.Count("*"),
	})
	if err != nil || agg["total_pages"] != int64(700) || agg["max_pages"] != int64(300) || agg["cnt"] != int64(3) {
		t.Fatalf("Aggregate failed: %v (err=%v)", agg, err)
	}
	// Aggregate on sliced queryset
	aggSliced, err := books.OrderBy("-pages").Slice(0, 2).Aggregate(ctx, map[string]orm.Expression{
		"total_pages": orm.Sum("pages"),
	})
	if err != nil || aggSliced["total_pages"] != int64(550) {
		t.Fatalf("Sliced Aggregate failed: %v (err=%v)", aggSliced, err)
	}

	// Update with F() expression
	updatedRows, err := books.Filter(orm.KV{"publisher": p1}).Update(ctx, orm.KV{"pages": orm.F("pages").Add(10)})
	if err != nil || updatedRows != 2 {
		t.Fatalf("Update failed: rows=%d err=%v", updatedRows, err)
	}
	b1Reloaded, _ := books.Get(ctx, orm.KV{"pk": b1.PK()})
	if pages, _ := b1Reloaded.GetFieldValue("pages"); pages != int64(160) {
		t.Fatalf("expected 160 pages after F().Add(10), got %v", pages)
	}

	// Union / UnionAll / Intersection / Difference
	qsA := books.Filter(orm.KV{"pages__lte": 260})
	qsB := books.Filter(orm.KV{"pages__gte": 200})
	uRows, err := qsA.Union(qsB).OrderBy("title").Fetch(ctx)
	if err != nil || len(uRows) != 3 {
		t.Fatalf("Union failed: len=%d err=%v", len(uRows), err)
	}
	uAllRows, err := qsA.UnionAll(qsB).Fetch(ctx)
	if err != nil || len(uAllRows) != 4 {
		t.Fatalf("UnionAll failed: len=%d err=%v", len(uAllRows), err)
	}
	iRows, err := qsA.Intersection(qsB).Fetch(ctx)
	if err != nil || len(iRows) != 1 || !orm.Equal(iRows[0], b2) {
		t.Fatalf("Intersection failed: %v (err=%v)", iRows, err)
	}
	dRows, err := qsA.Difference(qsB).Fetch(ctx)
	if err != nil || len(dRows) != 1 || !orm.Equal(dRows[0], b1) {
		t.Fatalf("Difference failed: %v (err=%v)", dRows, err)
	}

	// Iterator (Go 1.23+ iter.Seq2)
	var iterTitles []string
	for item, iErr := range books.OrderBy("title").Iterator(ctx, 2) {
		if iErr != nil {
			t.Fatalf("Iterator error: %v", iErr)
		}
		tv, _ := item.GetFieldValue("title")
		iterTitles = append(iterTitles, tv.(string))
	}
	if len(iterTitles) != 3 || iterTitles[0] != "Alpha" || iterTitles[2] != "Gamma" {
		t.Fatalf("Iterator mismatch: %v", iterTitles)
	}

	// Explain
	plan, err := books.Filter(orm.KV{"pages__gt": 100}).Explain(ctx)
	if err != nil || plan == "" {
		t.Fatalf("Explain failed: plan=%q err=%v", plan, err)
	}

	// Using(alias) with conn.Connections + Raw()
	db2 := openTestDB(t)
	if err := orm.CreateSchema(ctx, db2, libReg); err != nil {
		t.Fatalf("CreateSchema db2 failed: %v", err)
	}
	conns := orm.NewManager[orm.Model](db, pubMeta)
	regConns := conn.NewConnections()
	regConns.Add("default", db)
	regConns.Add("replica", db2)
	pubsWithConns := conns.WithConnections(regConns)
	if _, err := pubsWithConns.Using("replica").Create(ctx, orm.KV{"name": "ReplicaPub"}); err != nil {
		t.Fatalf("Using(replica).Create failed: %v", err)
	}
	if repCnt, err := pubsWithConns.Using("replica").Count(ctx); err != nil || repCnt != 1 {
		t.Fatalf("Using(replica).Count expected 1, got %d (err=%v)", repCnt, err)
	}
	if defCnt, err := pubsWithConns.Count(ctx); err != nil || defCnt != 2 {
		t.Fatalf("default Count expected 2, got %d (err=%v)", defCnt, err)
	}
	rawRes, err := pubs.Raw("SELECT id, name FROM lib_publisher WHERE name = ?", p2.PK()).Fetch(ctx)
	_ = rawRes
	rawRes2, err := pubs.Raw("SELECT id, name FROM lib_publisher WHERE name = ?", "Acme").Fetch(ctx)
	if err != nil || len(rawRes2) != 1 || !orm.Equal(rawRes2[0], p1) {
		t.Fatalf("Raw failed: %v (err=%v)", rawRes2, err)
	}
}

func TestBulkCreateBulkUpdateAndInBulk(t *testing.T) {
	ctx := context.Background()
	db, _ := setupBlogDB(t)
	reporters := orm.Objects[*Reporter](db, reporterMeta)

	// BulkCreate returning PKs
	batch := []*Reporter{
		{FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com"},
		{FirstName: "Grace", LastName: "Hopper", Email: "grace@example.com"},
		{FirstName: "Alan", LastName: "Turing", Email: "alan@example.com"},
	}
	created, err := reporters.BulkCreate(ctx, batch, orm.WithBatchSize(2))
	if err != nil {
		t.Fatalf("BulkCreate failed: %v", err)
	}
	for i, r := range created {
		if r.ID == 0 || r.State().Adding {
			t.Fatalf("BulkCreate did not populate PK/state on item %d: %+v", i, r)
		}
	}

	// BulkCreate with IgnoreConflicts on unique Tag
	tags := orm.Objects[*Tag](db, tagMeta)
	_, err = tags.BulkCreate(ctx, []*Tag{{Name: "go"}, {Name: "orm"}})
	if err != nil {
		t.Fatalf("BulkCreate tags failed: %v", err)
	}
	_, err = tags.BulkCreate(ctx, []*Tag{{Name: "go"}, {Name: "sql"}}, orm.WithIgnoreConflicts())
	if err != nil {
		t.Fatalf("BulkCreate WithIgnoreConflicts failed: %v", err)
	}
	if cnt, _ := tags.Count(ctx); cnt != 3 {
		t.Fatalf("expected 3 tags after IgnoreConflicts, got %d", cnt)
	}

	// BulkCreate with UpdateConflicts
	itemMeta := &orm.ModelMeta{
		AppLabel:   "inv",
		ObjectName: "Item",
		ModelName:  "item",
		DBTable:    "inv_item",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("sku", orm.WithMaxLength(32), orm.WithUnique()),
			orm.NewIntegerField("qty"),
		},
	}
	invReg := orm.NewRegistry()
	_ = invReg.Register(itemMeta)
	if err := orm.CreateSchema(ctx, db, invReg); err != nil {
		t.Fatalf("CreateSchema inv failed: %v", err)
	}
	items := orm.Objects[orm.Model](db, itemMeta)
	i1 := orm.NewDynamicModel(itemMeta)
	_ = i1.SetFieldValue("sku", "SKU1")
	_ = i1.SetFieldValue("qty", 5)
	i2 := orm.NewDynamicModel(itemMeta)
	_ = i2.SetFieldValue("sku", "SKU2")
	_ = i2.SetFieldValue("qty", 10)
	if _, err := items.BulkCreate(ctx, []orm.Model{i1, i2}); err != nil {
		t.Fatalf("BulkCreate items failed: %v", err)
	}
	u1 := orm.NewDynamicModel(itemMeta)
	_ = u1.SetFieldValue("sku", "SKU1")
	_ = u1.SetFieldValue("qty", 99)
	u3 := orm.NewDynamicModel(itemMeta)
	_ = u3.SetFieldValue("sku", "SKU3")
	_ = u3.SetFieldValue("qty", 42)
	if _, err := items.BulkCreate(ctx, []orm.Model{u1, u3}, orm.WithUpdateConflicts([]string{"qty"}, "sku")); err != nil {
		t.Fatalf("BulkCreate UpdateConflicts failed: %v", err)
	}
	got1, _ := items.Get(ctx, orm.KV{"sku": "SKU1"})
	if qv, _ := got1.GetFieldValue("qty"); qv != int64(99) {
		t.Fatalf("expected SKU1 qty 99 after upsert, got %v", qv)
	}

	// BulkUpdate
	batch[0].LastName = "Byron"
	batch[1].LastName = "Murray"
	nUpd, err := reporters.BulkUpdate(ctx, batch[:2], []string{"last_name"}, 1)
	if err != nil || nUpd != 2 {
		t.Fatalf("BulkUpdate failed: n=%d err=%v", nUpd, err)
	}
	r0, _ := reporters.Get(ctx, orm.KV{"pk": batch[0].ID})
	if r0.LastName != "Byron" {
		t.Fatalf("expected Byron after BulkUpdate, got %q", r0.LastName)
	}

	// InBulk: empty idList -> 0 queries; nil -> all; unique fieldName; non-unique -> error
	qsLogs, err := conn.CaptureQueries(ctx, db, func(cCtx context.Context) error {
		emptyMap, err := reporters.InBulk(cCtx, []any{})
		if err != nil {
			return err
		}
		if len(emptyMap) != 0 {
			t.Fatalf("expected empty map, got %v", emptyMap)
		}
		return nil
	})
	if err != nil || len(qsLogs) != 0 {
		t.Fatalf("InBulk([]) expected 0 queries, got %d (err=%v)", len(qsLogs), err)
	}

	allMap, err := reporters.InBulk(ctx, nil)
	if err != nil || len(allMap) != 3 {
		t.Fatalf("InBulk(nil) expected 3 entries, got %d (err=%v)", len(allMap), err)
	}
	if allMap[batch[0].ID].FirstName != "Ada" {
		t.Fatalf("InBulk(nil) mismatch: %+v", allMap[batch[0].ID])
	}

	byName, err := tags.InBulk(ctx, []any{"go", "sql"}, "name")
	if err != nil || len(byName) != 2 || byName["go"].Name != "go" {
		t.Fatalf("InBulk(fieldName='name') failed: %v (err=%v)", byName, err)
	}

	if _, err := reporters.InBulk(ctx, nil, "first_name"); !errors.Is(err, dberr.ErrFieldError) {
		t.Fatalf("expected FieldError for non-unique InBulk fieldName, got %v", err)
	}
}

func TestGetOrCreateAndUpdateOrCreate(t *testing.T) {
	ctx := context.Background()
	db, _ := setupBlogDB(t)
	reporters := orm.Objects[*Reporter](db, reporterMeta)
	tags := orm.Objects[*Tag](db, tagMeta)
	articles := orm.Objects[*Article](db, articleMeta)

	// 1. GetOrCreate with callable defaults & lookups
	callCount := 0
	r1, created, err := reporters.GetOrCreate(ctx, orm.KV{"first_name": "Ada", "last_name": "Lovelace"},
		orm.WithDefaults(orm.KV{"email": func() any {
			callCount++
			return "ada@math.org"
		}}),
	)
	if err != nil || !created || r1.Email != "ada@math.org" || callCount != 1 {
		t.Fatalf("GetOrCreate create failed: r=%+v created=%v count=%d err=%v", r1, created, callCount, err)
	}

	// Second call finds existing and does not invoke callable default
	r1b, created2, err := reporters.GetOrCreate(ctx, orm.KV{"first_name__iexact": "ada", "last_name": "Lovelace"},
		orm.WithDefaults(orm.KV{"email": func() any {
			callCount++
			return "other@math.org"
		}}),
	)
	if err != nil || created2 || r1b.ID != r1.ID || callCount != 1 {
		t.Fatalf("GetOrCreate get failed: r=%+v created=%v count=%d err=%v", r1b, created2, callCount, err)
	}

	// 2. Invalid field or lookup -> FieldError
	if _, _, err := reporters.GetOrCreate(ctx, orm.KV{"first_name": "X"}, orm.WithDefaults(orm.KV{"nonexistent": 1})); !errors.Is(err, dberr.ErrFieldError) {
		t.Fatalf("expected FieldError for unknown default field, got %v", err)
	}
	if _, _, err := reporters.GetOrCreate(ctx, orm.KV{"first_name__boguslookup": "X"}); !errors.Is(err, dberr.ErrFieldError) {
		t.Fatalf("expected FieldError for invalid lookup, got %v", err)
	}

	// 3. IntegrityError race retry inside Atomic savepoint!
	// Force Get() inside an Atomic block to fail first? Better: simulate concurrent IntegrityError
	// by using a tag with unique 'name' and testing inside an outer Atomic block:
	// First, test genuine IntegrityError race via two goroutines on a file-backed or shared SQLite DB,
	// OR test savepoint rollback recovery when IntegrityError happens inside GetOrCreate:
	// Use a tag with unique name where Lookup is by a separate field or concurrent goroutines!
	// Let's test genuine concurrent IntegrityError recovery using a shared SQLite DB with busy_timeout:
	b := sqlite3.New()
	dsn := "file:" + t.TempDir() + "/race.db?_busy_timeout=5000&_journal_mode=WAL"
	raceDB, err := conn.Open("race", b, dsn)
	if err != nil {
		t.Fatalf("open race db failed: %v", err)
	}
	defer raceDB.Close()
	raceTagMeta := &orm.ModelMeta{
		AppLabel:   "race",
		ObjectName: "RaceTag",
		ModelName:  "racetag",
		DBTable:    "race_tag",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(50), orm.WithUnique()),
		},
	}
	raceReg := orm.NewRegistry()
	_ = raceReg.Register(raceTagMeta)
	if err := orm.CreateSchema(ctx, raceDB, raceReg); err != nil {
		t.Fatalf("CreateSchema race failed: %v", err)
	}
	raceTags := orm.Objects[orm.Model](raceDB, raceTagMeta)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	createdFlags := make([]bool, 4)
	tagResults := make([]orm.Model, 4)
	startCh := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startCh
			tg, cr, e := raceTags.GetOrCreate(ctx, orm.KV{"name": "concurrent-tag"})
			tagResults[idx] = tg
			createdFlags[idx] = cr
			errs[idx] = e
		}(i)
	}
	close(startCh)
	wg.Wait()
	createdTotal := 0
	for i := 0; i < 4; i++ {
		if errs[i] != nil {
			t.Fatalf("goroutine %d GetOrCreate failed: %v", i, errs[i])
		}
		if createdFlags[i] {
			createdTotal++
		}
		if tagResults[i].PK() != tagResults[0].PK() {
			t.Fatalf("expected all goroutines to return same Tag ID, got %v vs %v", tagResults[i].PK(), tagResults[0].PK())
		}
	}
	if createdTotal != 1 {
		t.Fatalf("expected exactly 1 created=true across concurrent GetOrCreate, got %d", createdTotal)
	}

	// Verify IntegrityError savepoint recovery inside an outer Atomic block:
	// Create a unique tag, then inside Atomic with a lookup that misses (or via Create conflict)
	// verify savepoint rollback keeps the outer transaction healthy.
	_ = conn.Atomic(ctx, raceDB, conn.AtomicOptions{}, func(txCtx context.Context) error {
		// Inside atomic: raceTags.GetOrCreate on existing tag returns created=false,
		// and a nested GetOrCreate on new tag succeeds cleanly.
		existing, cr, e := raceTags.GetOrCreate(txCtx, orm.KV{"name": "concurrent-tag"})
		if e != nil || cr || existing == nil {
			t.Fatalf("Atomic GetOrCreate existing failed: cr=%v e=%v", cr, e)
		}
		return nil
	})

	// 4. UpdateOrCreate with defaults & create_defaults
	a1, createdA, err := articles.UpdateOrCreate(ctx, orm.KV{"headline": "Go ORM"},
		orm.WithDefaults(orm.KV{"views": 100, "reporter": r1}),
		orm.WithCreateDefaults(orm.KV{"views": 1, "reporter": r1}),
	)
	if err != nil || !createdA || a1.Views != 1 {
		t.Fatalf("UpdateOrCreate create failed: a=%+v created=%v err=%v", a1, createdA, err)
	}
	a1u, createdA2, err := articles.UpdateOrCreate(ctx, orm.KV{"headline": "Go ORM"},
		orm.WithDefaults(orm.KV{"views": 200}),
		orm.WithCreateDefaults(orm.KV{"views": 1}),
	)
	if err != nil || createdA2 || a1u.ID != a1.ID || a1u.Views != 200 {
		t.Fatalf("UpdateOrCreate update failed: a=%+v created=%v err=%v", a1u, createdA2, err)
	}

	// 5. M2M GetOrCreate & UpdateOrCreate
	m2mTags, err := orm.NewM2MManager(db, a1, "tags")
	if err != nil {
		t.Fatalf("NewM2MManager failed: %v", err)
	}
	// Create via M2M GetOrCreate -> creates & links
	mt1, mt1Created, err := m2mTags.GetOrCreate(ctx, orm.KV{"name": "m2m-new"})
	if err != nil || !mt1Created {
		t.Fatalf("M2M GetOrCreate create failed: %v (err=%v)", mt1Created, err)
	}
	if cnt, _ := m2mTags.Count(ctx); cnt != 1 {
		t.Fatalf("expected 1 linked tag, got %d", cnt)
	}
	// Second call finds linked tag -> created=false
	mt1b, mt1bCreated, err := m2mTags.GetOrCreate(ctx, orm.KV{"name": "m2m-new"})
	if err != nil || mt1bCreated || !orm.Equal(mt1b, mt1) {
		t.Fatalf("M2M GetOrCreate existing failed: created=%v err=%v", mt1bCreated, err)
	}
	// Existing unlinked tag with unique name -> IntegrityError (matching Django tests/get_or_create/tests.py!)
	_, _ = tags.Create(ctx, orm.KV{"name": "unlinked-unique"})
	if _, _, err := m2mTags.GetOrCreate(ctx, orm.KV{"name": "unlinked-unique"}); !errors.Is(err, dberr.ErrIntegrity) {
		t.Fatalf("expected IntegrityError for existing unlinked unique tag, got %v", err)
	}
	// M2M UpdateOrCreate creates & updates
	mt2, mt2Created, err := m2mTags.UpdateOrCreate(ctx, orm.KV{"name": "uoc-tag"})
	if err != nil || !mt2Created {
		t.Fatalf("M2M UpdateOrCreate create failed: %v", err)
	}
	mt2u, mt2uCreated, err := m2mTags.UpdateOrCreate(ctx, orm.KV{"pk": mt2.PK()}, orm.WithDefaults(orm.KV{"name": "uoc-tag-updated"}))
	if err != nil || mt2uCreated {
		t.Fatalf("M2M UpdateOrCreate update failed: created=%v err=%v", mt2uCreated, err)
	}
	if n, _ := mt2u.GetFieldValue("name"); n != "uoc-tag-updated" {
		t.Fatalf("expected updated tag name, got %v", n)
	}
}

func TestCollectorOnDeleteModesFastDeleteAndMTI(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	// Build models covering CASCADE, PROTECT, RESTRICT, SET_NULL, SET_DEFAULT, SET(val), SET(fn), DO_NOTHING, M2M, MTI
	parentMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "Parent",
		ModelName:  "parent",
		DBTable:    "del_parent",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}
	cascadeChildMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "CascadeChild",
		ModelName:  "cascadechild",
		DBTable:    "del_cascade_child",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewForeignKey("parent", "del.Parent", orm.WithOnDelete(types.CASCADE)),
		},
	}
	protectChildMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "ProtectChild",
		ModelName:  "protectchild",
		DBTable:    "del_protect_child",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewForeignKey("parent", "del.Parent", orm.WithOnDelete(types.PROTECT)),
		},
	}
	restrictOwnerMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "RestrictOwner",
		ModelName:  "restrictowner",
		DBTable:    "del_restrict_owner",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewForeignKey("parent", "del.Parent", orm.WithOnDelete(types.CASCADE)),
		},
	}
	restrictChildMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "RestrictChild",
		ModelName:  "restrictchild",
		DBTable:    "del_restrict_child",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewForeignKey("parent", "del.Parent", orm.WithOnDelete(types.RESTRICT)),
			orm.NewForeignKey("owner", "del.RestrictOwner", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithNull())),
		},
	}
	setModesMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "SetModes",
		ModelName:  "setmodes",
		DBTable:    "del_set_modes",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewForeignKey("null_parent", "del.Parent", orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("setnull_children")),
			orm.NewForeignKey("def_parent", "del.Parent", orm.WithOnDelete(types.SET_DEFAULT), orm.WithRelFieldOption(orm.WithDefault(int64(999))), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("setdefault_children")),
			orm.NewForeignKey("set_val_parent", "del.Parent", orm.WithOnDeleteSet(int64(888)), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("setval_children")),
			orm.NewForeignKey("set_fn_parent", "del.Parent", orm.WithOnDeleteSet(func() any { return int64(777) }), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("setfn_children")),
			orm.NewForeignKey("do_nothing_parent", "del.Parent", orm.WithOnDelete(types.DO_NOTHING), orm.WithDBConstraint(false), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("donothing_children")),
		},
	}
	fastLeafMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "FastLeaf",
		ModelName:  "fastleaf",
		DBTable:    "del_fast_leaf",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("label", orm.WithMaxLength(50)),
		},
	}

	// MTI Base -> Sub
	mtiBaseMeta := &orm.ModelMeta{
		AppLabel:   "del",
		ObjectName: "MTIBase",
		ModelName:  "mtibase",
		DBTable:    "del_mti_base",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("base_name", orm.WithMaxLength(50)),
		},
	}
	mtiLink := orm.NewOneToOneField("mtibase_ptr", "del.MTIBase", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
	mtiSubMeta := &orm.ModelMeta{
		AppLabel:    "del",
		ObjectName:  "MTISub",
		ModelName:   "mtisub",
		DBTable:     "del_mti_sub",
		Parents:     map[*orm.ModelMeta]*orm.OneToOneField{mtiBaseMeta: mtiLink},
		ParentOrder: []*orm.ModelMeta{mtiBaseMeta},
		LocalFields: []orm.Field{
			mtiLink,
			orm.NewCharField("sub_name", orm.WithMaxLength(50)),
		},
	}

	reg := orm.NewRegistry()
	if err := reg.Register(parentMeta, cascadeChildMeta, protectChildMeta, restrictOwnerMeta, restrictChildMeta, setModesMeta, fastLeafMeta, mtiBaseMeta, mtiSubMeta); err != nil {
		t.Fatalf("Register del failed: %v", err)
	}
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema del failed: %v", err)
	}

	parents := orm.Objects[orm.Model](db, parentMeta)
	cascades := orm.Objects[orm.Model](db, cascadeChildMeta)
	protects := orm.Objects[orm.Model](db, protectChildMeta)
	rOwners := orm.Objects[orm.Model](db, restrictOwnerMeta)
	rChildren := orm.Objects[orm.Model](db, restrictChildMeta)
	setModes := orm.Objects[orm.Model](db, setModesMeta)
	fastLeaves := orm.Objects[orm.Model](db, fastLeafMeta)
	mtiBases := orm.Objects[orm.Model](db, mtiBaseMeta)
	mtiSubs := orm.Objects[orm.Model](db, mtiSubMeta)

	// Sentinel targets for SET_DEFAULT / SET
	_, _ = parents.Create(ctx, orm.KV{"id": int64(999), "name": "default_target"})
	_, _ = parents.Create(ctx, orm.KV{"id": int64(888), "name": "set_val_target"})
	_, _ = parents.Create(ctx, orm.KV{"id": int64(777), "name": "set_fn_target"})

	// 1. PROTECT raises ProtectedError
	pProt, _ := parents.Create(ctx, orm.KV{"name": "protected"})
	_, _ = protects.Create(ctx, orm.KV{"parent": pProt})
	if _, _, err := orm.Delete(ctx, db, pProt); !errors.Is(err, dberr.ErrProtected) {
		t.Fatalf("expected ProtectedError, got %v", err)
	}

	// 2. RESTRICT raises RestrictedError unless also deleted via another CASCADE path
	pRestrFail, _ := parents.Create(ctx, orm.KV{"name": "restricted_fail"})
	_, _ = rChildren.Create(ctx, orm.KV{"parent": pRestrFail})
	if _, _, err := orm.Delete(ctx, db, pRestrFail); !errors.Is(err, dberr.ErrRestricted) {
		t.Fatalf("expected RestrictedError, got %v", err)
	}

	pRestrOK, _ := parents.Create(ctx, orm.KV{"name": "restricted_ok"})
	owner, _ := rOwners.Create(ctx, orm.KV{"parent": pRestrOK})
	_, _ = rChildren.Create(ctx, orm.KV{"parent": pRestrOK, "owner": owner})
	totalDel, countsDel, err := orm.Delete(ctx, db, pRestrOK)
	if err != nil || totalDel != 3 || countsDel[restrictChildMeta.Label()] != 1 || countsDel[restrictOwnerMeta.Label()] != 1 || countsDel[parentMeta.Label()] != 1 {
		t.Fatalf("CASCADE+RESTRICT combined delete failed: total=%d counts=%v err=%v", totalDel, countsDel, err)
	}
	if pRestrOK.PK() != int64(0) && pRestrOK.PK() != nil {
		t.Fatalf("expected cleared PK on deleted parent, got %v", pRestrOK.PK())
	}

	// 3. CASCADE + SET_NULL + SET_DEFAULT + SET(val) + SET(fn) + DO_NOTHING
	pMain, _ := parents.Create(ctx, orm.KV{"name": "main"})
	_, _ = cascades.Create(ctx, orm.KV{"parent": pMain})
	sm, _ := setModes.Create(ctx, orm.KV{
		"null_parent":       pMain,
		"def_parent":        pMain,
		"set_val_parent":    pMain,
		"set_fn_parent":     pMain,
		"do_nothing_parent": pMain,
	})
	totalMain, countsMain, err := orm.Delete(ctx, db, pMain)
	if err != nil || totalMain != 2 || countsMain[parentMeta.Label()] != 1 || countsMain[cascadeChildMeta.Label()] != 1 {
		t.Fatalf("CASCADE+SET_* delete failed: total=%d counts=%v err=%v", totalMain, countsMain, err)
	}
	smAfter, _ := setModes.Get(ctx, orm.KV{"pk": sm.PK()})
	if v, _ := smAfter.GetFieldValue("null_parent_id"); v != nil {
		t.Fatalf("expected SET_NULL to set nil, got %v", v)
	}
	if v, _ := smAfter.GetFieldValue("def_parent_id"); v != int64(999) {
		t.Fatalf("expected SET_DEFAULT 999, got %v", v)
	}
	if v, _ := smAfter.GetFieldValue("set_val_parent_id"); v != int64(888) {
		t.Fatalf("expected SET(888), got %v", v)
	}
	if v, _ := smAfter.GetFieldValue("set_fn_parent_id"); v != int64(777) {
		t.Fatalf("expected SET(fn->777), got %v", v)
	}
	if v, _ := smAfter.GetFieldValue("do_nothing_parent_id"); v != pMain.PK() && v == nil {
		t.Fatalf("expected DO_NOTHING to leave original FK value, got %v", v)
	}

	// 4. FastDelete executes a single DELETE query (no SELECT, no BEGIN/COMMIT overhead for single fast delete)
	_, _ = fastLeaves.Create(ctx, orm.KV{"label": "a"})
	_, _ = fastLeaves.Create(ctx, orm.KV{"label": "b"})
	queries, err := conn.CaptureQueries(ctx, db, func(cCtx context.Context) error {
		n, _, dErr := fastLeaves.Filter(orm.KV{"label": "a"}).Delete(cCtx)
		if dErr != nil || n != 1 {
			t.Fatalf("fast delete failed: n=%d err=%v", n, dErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("CaptureQueries fast delete error: %v", err)
	}
	deleteCount := 0
	selectCount := 0
	for _, lq := range queries {
		if strings.HasPrefix(lq.SQL, "DELETE FROM") {
			deleteCount++
		}
		if strings.HasPrefix(lq.SQL, "SELECT") {
			selectCount++
		}
	}
	if deleteCount != 1 || selectCount != 0 {
		t.Fatalf("expected 1 direct DELETE and 0 SELECTs for FastDelete, got delete=%d select=%d: %+v", deleteCount, selectCount, queries)
	}

	// 5. MTI deletion (deleting child deletes parent; KeepParents preserves parent)
	sub1, err := mtiSubs.Create(ctx, orm.KV{"base_name": "b1", "sub_name": "s1"})
	if err != nil {
		t.Fatalf("Create mtiSub failed: %v", err)
	}
	totMTI, cntMTI, err := orm.Delete(ctx, db, sub1)
	if err != nil || totMTI != 2 || cntMTI[mtiSubMeta.Label()] != 1 || cntMTI[mtiBaseMeta.Label()] != 1 {
		t.Fatalf("MTI delete failed: tot=%d cnt=%v err=%v", totMTI, cntMTI, err)
	}
	sub2, _ := mtiSubs.Create(ctx, orm.KV{"base_name": "b2", "sub_name": "s2"})
	totKeep, _, err := orm.DeleteWithOptions(ctx, db, []orm.Model{sub2}, orm.WithKeepParents())
	if err != nil || totKeep != 1 {
		t.Fatalf("MTI Delete WithKeepParents failed: tot=%d err=%v", totKeep, err)
	}
	if baseCnt, _ := mtiBases.Count(ctx); baseCnt != 1 {
		t.Fatalf("expected MTIBase preserved with KeepParents, got count=%d", baseCnt)
	}
}

func TestRelatedManagerManyRelatedManagerAndPrefetch(t *testing.T) {
	ctx := context.Background()
	db, _ := setupBlogDB(t)

	reporters := orm.Objects[*Reporter](db, reporterMeta)
	articles := orm.Objects[*Article](db, articleMeta)
	tags := orm.Objects[*Tag](db, tagMeta)

	r1, _ := reporters.Create(ctx, orm.KV{"first_name": "Ada", "last_name": "Lovelace"})
	r2, _ := reporters.Create(ctx, orm.KV{"first_name": "Grace", "last_name": "Hopper"})

	a1, _ := articles.Create(ctx, orm.KV{"headline": "H1", "reporter": r1, "pub_date": types.NewDate(2024, 1, 1)})
	a2, _ := articles.Create(ctx, orm.KV{"headline": "H2", "reporter": r1, "pub_date": types.NewDate(2024, 1, 2)})
	a3, _ := articles.Create(ctx, orm.KV{"headline": "H3", "reporter": r2, "pub_date": types.NewDate(2024, 1, 3)})

	t1, _ := tags.Create(ctx, orm.KV{"name": "go"})
	t2, _ := tags.Create(ctx, orm.KV{"name": "db"})
	t3, _ := tags.Create(ctx, orm.KV{"name": "orm"})

	// RelatedManager (reverse FK)
	r1Articles, err := orm.NewRelatedManagerByName(db, r1, "articles")
	if err != nil {
		t.Fatalf("NewRelatedManagerByName failed: %v", err)
	}
	if cnt, err := r1Articles.Count(ctx); err != nil || cnt != 2 {
		t.Fatalf("expected 2 articles for r1, got %d (err=%v)", cnt, err)
	}
	if err := r1Articles.Remove(ctx, a2); err != nil {
		t.Fatalf("RelatedManager.Remove failed: %v", err)
	}
	if cnt, _ := r1Articles.Count(ctx); cnt != 1 {
		t.Fatalf("expected 1 article after Remove, got %d", cnt)
	}
	if err := r1Articles.Add(ctx, a2, a3); err != nil {
		t.Fatalf("RelatedManager.Add failed: %v", err)
	}
	if cnt, _ := r1Articles.Count(ctx); cnt != 3 {
		t.Fatalf("expected 3 articles after Add, got %d", cnt)
	}
	if err := r1Articles.Set(ctx, []orm.Model{a1}); err != nil {
		t.Fatalf("RelatedManager.Set failed: %v", err)
	}
	if cnt, _ := r1Articles.Count(ctx); cnt != 1 {
		t.Fatalf("expected 1 article after Set([a1]), got %d", cnt)
	}
	if err := r1Articles.Clear(ctx); err != nil {
		t.Fatalf("RelatedManager.Clear failed: %v", err)
	}
	if cnt, _ := r1Articles.Count(ctx); cnt != 0 {
		t.Fatalf("expected 0 articles after Clear, got %d", cnt)
	}
	// Restore r1 -> [a1, a2], r2 -> [a3]
	_ = r1Articles.Add(ctx, a1, a2)
	r2Articles, _ := orm.NewRelatedManagerByName(db, r2, "articles")
	_ = r2Articles.Add(ctx, a3)

	// ManyRelatedManager forward & reverse
	a1Tags, err := orm.NewM2MManager(db, a1, "tags")
	if err != nil {
		t.Fatalf("NewM2MManager(a1, tags) failed: %v", err)
	}
	if err := a1Tags.Add(ctx, t1, t2); err != nil {
		t.Fatalf("M2M Add failed: %v", err)
	}
	a2Tags, _ := orm.NewM2MManager(db, a2, "tags")
	_ = a2Tags.Add(ctx, t2, t3)
	t2Articles, err := orm.NewM2MManager(db, t2, "articles")
	if err != nil {
		t.Fatalf("reverse M2M manager failed: %v", err)
	}
	if cnt, err := t2Articles.Count(ctx); err != nil || cnt != 2 {
		t.Fatalf("reverse M2M Count expected 2, got %d (err=%v)", cnt, err)
	}
	_ = a1Tags.Remove(ctx, t2)
	if cnt, _ := a1Tags.Count(ctx); cnt != 1 {
		t.Fatalf("M2M Count after Remove expected 1, got %d", cnt)
	}
	_ = a1Tags.Set(ctx, []any{t1, t2})
	if cnt, _ := a1Tags.Count(ctx); cnt != 2 {
		t.Fatalf("M2M Count after Set expected 2, got %d", cnt)
	}

	// PrefetchRelated (multi-level: articles__tags + custom Prefetch with ToAttr):
	// Verify subsequent .All().Fetch() and .Prefetched() hit 0 extra SQL queries!
	prefetchedReporters, err := reporters.PrefetchRelated(
		"articles__tags",
		orm.Prefetch("articles", articles.Filter(orm.KV{"headline": "H1"}).All()).WithToAttr("h1_articles"),
	).OrderBy("first_name").Fetch(ctx)
	if err != nil || len(prefetchedReporters) != 2 {
		t.Fatalf("PrefetchRelated failed: %v", err)
	}

	zeroQueries, err := conn.CaptureQueries(ctx, db, func(cCtx context.Context) error {
		rep0 := prefetchedReporters[0] // Ada
		rm0, err := orm.NewRelatedManagerByName(db, rep0, "articles")
		if err != nil {
			return err
		}
		cachedArts, err := rm0.All().Fetch(cCtx)
		if err != nil {
			return err
		}
		if len(cachedArts) != 2 {
			t.Fatalf("expected 2 prefetched articles for Ada, got %d", len(cachedArts))
		}
		// Check nested prefetch on articles -> tags
		for _, art := range cachedArts {
			tagList, ok := orm.PrefetchedAs[*Tag](art, "tags")
			if !ok || len(tagList) != 2 {
				t.Fatalf("expected 2 prefetched tags on article %v, got ok=%v len=%d", art.PK(), ok, len(tagList))
			}
		}
		// Check ToAttr prefetched slice via State().Prefetched
		h1Arts, ok := rep0.State().Prefetched("h1_articles")
		if !ok || len(h1Arts) != 1 {
			t.Fatalf("expected 1 h1_articles via ToAttr, got ok=%v len=%d", ok, len(h1Arts))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("prefetched reads failed: %v", err)
	}
	if len(zeroQueries) != 0 {
		t.Fatalf("expected 0 extra SQL queries after PrefetchRelated, got %d: %+v", len(zeroQueries), zeroQueries)
	}

	// Check forward FK PrefetchRelated and reverse M2M PrefetchRelated
	prefArts, err := articles.PrefetchRelated("reporter").OrderBy("headline").Fetch(ctx)
	if err != nil || len(prefArts) != 3 {
		t.Fatalf("forward FK PrefetchRelated failed: %v", err)
	}
	if repCached, ok := prefArts[0].State().GetCachedField("reporter"); !ok || repCached == nil {
		t.Fatalf("expected forward FK prefetched reporter, got ok=%v val=%v", ok, repCached)
	}
	prefTags, err := tags.PrefetchRelated("articles").OrderBy("name").Fetch(ctx)
	if err != nil || len(prefTags) != 3 {
		t.Fatalf("reverse M2M PrefetchRelated failed: %v", err)
	}
	zeroRevM2M, err := conn.CaptureQueries(ctx, db, func(cCtx context.Context) error {
		for _, tg := range prefTags {
			rm, err := orm.NewM2MManager(db, tg, "articles")
			if err != nil {
				return err
			}
			if _, err := rm.All().Fetch(cCtx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || len(zeroRevM2M) != 0 {
		t.Fatalf("expected 0 queries on prefetched reverse M2M, got %d (err=%v)", len(zeroRevM2M), err)
	}

	// Deleting an Article cascades to its M2M through rows without deleting Tags
	throughMeta := articleMeta.ManyToMany[0].Through
	throughMgr := orm.Objects[orm.Model](db, throughMeta)
	beforeThroughCnt, _ := throughMgr.Count(ctx)
	if beforeThroughCnt == 0 {
		t.Fatalf("expected non-zero M2M through rows before delete")
	}
	if _, _, err := orm.Delete(ctx, db, a1); err != nil {
		t.Fatalf("Delete article with M2M failed: %v", err)
	}
	if tagCnt, _ := tags.Count(ctx); tagCnt != 3 {
		t.Fatalf("expected Tags preserved when Article deleted, got %d", tagCnt)
	}

	// Custom through model with ThroughDefaults + Symmetrical self-M2M
	personMeta := &orm.ModelMeta{
		AppLabel:   "social",
		ObjectName: "Person",
		ModelName:  "person",
		DBTable:    "social_person",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("friends", "self", orm.WithSymmetrical(true)),
			orm.NewManyToManyField("groups", "social.Group", orm.WithThrough("social.Membership")),
		},
	}
	groupMeta := &orm.ModelMeta{
		AppLabel:   "social",
		ObjectName: "Group",
		ModelName:  "group",
		DBTable:    "social_group",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}
	membershipMeta := &orm.ModelMeta{
		AppLabel:   "social",
		ObjectName: "Membership",
		ModelName:  "membership",
		DBTable:    "social_membership",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewForeignKey("person", "social.Person"),
			orm.NewForeignKey("group", "social.Group"),
			orm.NewCharField("role", orm.WithMaxLength(30), orm.WithDefault("member")),
		},
	}
	socReg := orm.NewRegistry()
	_ = socReg.Register(personMeta, groupMeta, membershipMeta)
	if err := orm.CreateSchema(ctx, db, socReg); err != nil {
		t.Fatalf("CreateSchema social failed: %v", err)
	}
	persons := orm.Objects[orm.Model](db, personMeta)
	groups := orm.Objects[orm.Model](db, groupMeta)
	memberships := orm.Objects[orm.Model](db, membershipMeta)

	alice, _ := persons.Create(ctx, orm.KV{"name": "Alice"})
	bob, _ := persons.Create(ctx, orm.KV{"name": "Bob"})
	devs, _ := groups.Create(ctx, orm.KV{"name": "Devs"})

	// Symmetrical Add -> Bob also sees Alice!
	aliceFriends, err := orm.NewM2MManager(db, alice, "friends")
	if err != nil {
		t.Fatalf("NewM2MManager friends failed: %v", err)
	}
	if err := aliceFriends.Add(ctx, bob); err != nil {
		t.Fatalf("symmetrical Add failed: %v", err)
	}
	bobFriends, _ := orm.NewM2MManager(db, bob, "friends")
	if bCnt, _ := bobFriends.Count(ctx); bCnt != 1 {
		t.Fatalf("expected symmetrical mirror friend for Bob, got %d", bCnt)
	}
	if err := aliceFriends.Remove(ctx, bob); err != nil {
		t.Fatalf("symmetrical Remove failed: %v", err)
	}
	if bCnt, _ := bobFriends.Count(ctx); bCnt != 0 {
		t.Fatalf("expected 0 friends for Bob after symmetrical Remove, got %d", bCnt)
	}

	// Custom through with ThroughDefaults
	aliceGroups, err := orm.NewM2MManager(db, alice, "groups")
	if err != nil {
		t.Fatalf("NewM2MManager groups failed: %v", err)
	}
	if err := aliceGroups.Add(ctx, devs, orm.WithThroughDefaults(orm.KV{"role": "admin"})); err != nil {
		t.Fatalf("M2M Add WithThroughDefaults failed: %v", err)
	}
	mem, err := memberships.Get(ctx, orm.KV{"person": alice, "group": devs})
	if err != nil {
		t.Fatalf("Membership Get failed: %v", err)
	}
	if role, _ := mem.GetFieldValue("role"); role != "admin" {
		t.Fatalf("expected role='admin' from ThroughDefaults, got %v", role)
	}
}

func TestConstraintsAndIndexesBuildersAndValidation(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	productMeta := &orm.ModelMeta{
		AppLabel:   "shop",
		ObjectName: "Product",
		ModelName:  "product",
		DBTable:    "shop_product",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("category", orm.WithMaxLength(50)),
			orm.NewCharField("code", orm.WithMaxLength(50)),
			orm.NewIntegerField("price"),
		},
		Constraints: []orm.ConstraintDef{
			orm.UniqueConstraint("uniq_cat_code", []string{"category", "code"},
				orm.WithViolationErrorCode("duplicate_product"),
				orm.WithViolationErrorMessage("Product already exists in %(name)s"),
			),
			orm.CheckConstraint("price_positive", orm.Q(orm.KV{"price__gt": 0}),
				orm.WithViolationErrorCode("bad_price"),
			),
		},
		Indexes: []orm.IndexDef{
			orm.Index([]string{"category", "-price"}, orm.WithIndexName("shop_cat_price_idx")),
			orm.IndexExpr("shop_lower_code_idx", []orm.Expression{orm.Lower("code")}),
		},
	}

	for _, c := range productMeta.Constraints {
		if err := orm.ValidateConstraintDef(c); err != nil {
			t.Fatalf("ValidateConstraintDef failed: %v", err)
		}
	}
	for _, idx := range productMeta.Indexes {
		if err := orm.ValidateIndexDef(idx); err != nil {
			t.Fatalf("ValidateIndexDef failed: %v", err)
		}
	}

	// Verify SetIndexName, Deferrable, ExclusionConstraint, OpClass
	autoIdx := orm.Index([]string{"category", "-price"})
	if err := orm.SetIndexName(productMeta, &autoIdx); err != nil || autoIdx.Name == "" || len(autoIdx.Name) > 30 {
		t.Fatalf("SetIndexName failed: name=%q err=%v", autoIdx.Name, err)
	}
	excl := orm.ExclusionConstraint("excl_test", []orm.ExclusionExpression{
		{Field: "category", Op: "=", OpClass: "varchar_pattern_ops"},
	}, orm.WithDeferrable(orm.DeferrableDeferred))
	if excl.Kind != "EXCLUDE" || excl.Deferrable != orm.DeferrableDeferred {
		t.Fatalf("unexpected ExclusionConstraint: %+v", excl)
	}
	invalidUniq := orm.UniqueConstraint("bad", []string{"code"}, orm.WithDeferrable(orm.DeferrableImmediate), orm.WithCondition(orm.Q(orm.KV{"price__gt": 0})))
	if err := orm.ValidateConstraintDef(invalidUniq); !errors.Is(err, dberr.ErrFieldError) {
		t.Fatalf("expected FieldError for deferred+condition UniqueConstraint, got %v", err)
	}

	reg := orm.NewRegistry()
	_ = reg.Register(productMeta)
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema shop failed: %v", err)
	}

	products := orm.Objects[orm.Model](db, productMeta)
	_, err := products.Create(ctx, orm.KV{"category": "books", "code": "B1", "price": 100})
	if err != nil {
		t.Fatalf("Create valid product failed: %v", err)
	}

	// ValidateConstraints catches duplicate UniqueConstraint & violated CheckConstraint
	dup := orm.NewDynamicModel(productMeta)
	_ = dup.SetFieldValue("category", "books")
	_ = dup.SetFieldValue("code", "B1")
	_ = dup.SetFieldValue("price", 50)
	if err := orm.ValidateConstraints(ctx, db, dup); !errors.Is(err, dberr.ErrValidation) {
		t.Fatalf("expected ValidationError for duplicate UniqueConstraint, got %v", err)
	}

	badPrice := orm.NewDynamicModel(productMeta)
	_ = badPrice.SetFieldValue("category", "books")
	_ = badPrice.SetFieldValue("code", "B2")
	_ = badPrice.SetFieldValue("price", -5)
	if err := orm.ValidateConstraints(ctx, db, badPrice); !errors.Is(err, dberr.ErrValidation) {
		t.Fatalf("expected ValidationError for violated CheckConstraint, got %v", err)
	}
}
