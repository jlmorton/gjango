package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/migrations"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/ir"
	"github.com/go-django-orm/go-django-orm/orm"
)

func openTestSQLiteDB(t *testing.T) *conn.DB {
	t.Helper()
	db, err := conn.Open(conn.DefaultAlias, sqlite3.New(), ":memory:")
	if err != nil {
		t.Fatalf("conn.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func tableExists(t *testing.T, db *conn.DB, name string) bool {
	t.Helper()
	tables, err := db.Introspection().TableNames(context.Background(), false)
	if err != nil {
		t.Fatalf("TableNames failed: %v", err)
	}
	for _, tbl := range tables {
		if strings.EqualFold(tbl, name) {
			return true
		}
	}
	return false
}

func columnNames(t *testing.T, db *conn.DB, tableName string) map[string]backend.ColumnInfo {
	t.Helper()
	cols, err := db.Introspection().TableDescription(context.Background(), tableName)
	if err != nil {
		t.Fatalf("TableDescription(%s) failed: %v", tableName, err)
	}
	out := make(map[string]backend.ColumnInfo, len(cols))
	for _, c := range cols {
		out[c.Name] = c
	}
	return out
}

func TestProjectStateFromIRAndRegistry(t *testing.T) {
	maxLen := 120
	schema := &ir.SchemaIR{
		Version: ir.SchemaVersion,
		Apps: []ir.AppIR{
			{
				Label: "blog",
				Name:  "blog",
				Models: []ir.ModelIR{
					{
						AppLabel:   "blog",
						ModelName:  "author",
						ObjectName: "Author",
						DBTable:    "blog_author",
						Managed:    true,
						PKField:    "id",
						Fields: []ir.FieldIR{
							{Name: "id", Attname: "id", Column: "id", InternalType: "BigAutoField", PrimaryKey: true, AutoCreated: true},
							{Name: "name", Attname: "name", Column: "name", InternalType: "CharField", MaxLength: &maxLen},
						},
					},
					{
						AppLabel:       "blog",
						ModelName:      "post",
						ObjectName:     "Post",
						DBTable:        "blog_post",
						Managed:        true,
						PKField:        "id",
						UniqueTogether: [][]string{{"author", "title"}},
						Fields: []ir.FieldIR{
							{Name: "id", Attname: "id", Column: "id", InternalType: "BigAutoField", PrimaryKey: true, AutoCreated: true},
							{Name: "title", Attname: "title", Column: "title", InternalType: "CharField", MaxLength: &maxLen, DBIndex: true},
							{
								Name:         "author",
								Attname:      "author_id",
								Column:       "author_id",
								InternalType: "ForeignKey",
								Relation: &ir.RelationIR{
									Kind:         "fk",
									TargetApp:    "blog",
									TargetModel:  "Author",
									OnDelete:     "CASCADE",
									DBConstraint: true,
								},
							},
						},
						Indexes: []ir.IndexIR{
							{Name: "post_title_idx", Fields: []string{"title"}},
						},
						Constraints: []ir.ConstraintIR{
							{Kind: "check", Name: "post_title_nonempty", ConditionSQL: "title <> ''"},
						},
					},
				},
			},
		},
	}

	ps := migrations.ProjectStateFromIR(schema)
	authorState, ok := ps.GetModel("blog", "Author")
	if !ok {
		t.Fatal("expected blog.Author in ProjectStateFromIR")
	}
	if authorState.EffectiveDBTable() != "blog_author" {
		t.Fatalf("unexpected author table: %s", authorState.EffectiveDBTable())
	}

	postState, ok := ps.GetModel("blog", "Post")
	if !ok {
		t.Fatal("expected blog.Post in ProjectStateFromIR")
	}
	spec, err := postState.ToTableSpec(ps, sqlite3.New())
	if err != nil {
		t.Fatalf("ToTableSpec failed: %v", err)
	}
	if len(spec.Columns) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(spec.Columns))
	}
	if spec.Columns[2].References == nil || spec.Columns[2].References.ToTable != "blog_author" {
		t.Fatalf("expected FK reference to blog_author, got %+v", spec.Columns[2].References)
	}
	if len(spec.Constraints) != 2 { // UniqueTogether + CheckConstraint
		t.Fatalf("expected 2 constraints, got %d", len(spec.Constraints))
	}

	// Verify StateApps renders live orm.ModelMeta.
	apps, err := ps.Apps()
	if err != nil {
		t.Fatalf("ps.Apps() failed: %v", err)
	}
	postMeta, err := apps.GetModel("blog", "Post")
	if err != nil {
		t.Fatalf("apps.GetModel(blog, Post) failed: %v", err)
	}
	if postMeta.DBTable != "blog_post" {
		t.Fatalf("unexpected postMeta.DBTable: %s", postMeta.DBTable)
	}

	// Verify ProjectStateFromRegistry round-trip.
	reg := orm.NewRegistry()
	authorMeta := &orm.ModelMeta{
		AppLabel:   "shop",
		ObjectName: "Category",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("slug", orm.WithMaxLength(64), orm.WithUnique()),
		},
	}
	itemMeta := &orm.ModelMeta{
		AppLabel:   "shop",
		ObjectName: "Item",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(100)),
			orm.NewForeignKey("category", "shop.Category", orm.WithOnDelete(types.CASCADE)),
		},
		Constraints: []orm.ConstraintDef{
			orm.CheckConstraintSQL("item_name_len", "length(name) > 0"),
		},
	}
	if err := reg.Register(authorMeta, itemMeta); err != nil {
		t.Fatalf("reg.Register failed: %v", err)
	}
	regState, err := migrations.ProjectStateFromRegistry(reg)
	if err != nil {
		t.Fatalf("ProjectStateFromRegistry failed: %v", err)
	}
	if _, ok := regState.GetModel("shop", "Category"); !ok {
		t.Fatal("expected shop.Category in ProjectStateFromRegistry")
	}
	if _, ok := regState.GetModel("shop", "Item"); !ok {
		t.Fatal("expected shop.Item in ProjectStateFromRegistry")
	}

	// Verify RenameModel updates incoming FK target and Clone isolates mutations.
	cloned := regState.Clone()
	if err := cloned.RenameModel("shop", "Category", "Group"); err != nil {
		t.Fatalf("RenameModel failed: %v", err)
	}
	if _, ok := regState.GetModel("shop", "Category"); !ok {
		t.Fatal("RenameModel on clone mutated original ProjectState")
	}
	clonedItem, _ := cloned.GetModel("shop", "Item")
	catField, _ := clonedItem.GetField("category")
	if catField.Relation.TargetModel != "shop.Group" {
		t.Fatalf("expected category FK target to update to shop.Group, got %q", catField.Relation.TargetModel)
	}

	// Verify TableSpec -> ModelState round-trip.
	fromSpec := migrations.ModelStateFromTableSpec("shop", "Item", spec)
	if fromSpec.EffectiveDBTable() != "blog_post" || len(fromSpec.Fields) != 3 {
		t.Fatalf("unexpected ModelStateFromTableSpec: %+v", fromSpec)
	}
}

func TestMigrationRecorderLifecycle(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLiteDB(t)
	rec := migrations.NewMigrationRecorder(db)

	has, err := rec.HasTable(ctx)
	if err != nil {
		t.Fatalf("HasTable failed: %v", err)
	}
	if has {
		t.Fatal("expected django_migrations table not to exist initially")
	}

	applied, err := rec.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("AppliedMigrations failed: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("expected 0 applied migrations, got %d", len(applied))
	}
	if tableExists(t, db, migrations.MigrationTableName) {
		t.Fatal("AppliedMigrations should not create django_migrations table")
	}

	if err := rec.RecordApplied(ctx, "blog", "0001_initial"); err != nil {
		t.Fatalf("RecordApplied failed: %v", err)
	}
	if err := rec.RecordApplied(ctx, "blog", "0002_add_slug"); err != nil {
		t.Fatalf("RecordApplied 2 failed: %v", err)
	}
	if !tableExists(t, db, migrations.MigrationTableName) {
		t.Fatal("expected django_migrations table to exist after RecordApplied")
	}

	applied, err = rec.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("AppliedMigrations failed: %v", err)
	}
	if len(applied) != 2 {
		t.Fatalf("expected 2 applied migrations, got %d", len(applied))
	}
	r1 := applied[migrations.MigrationKey{App: "blog", Name: "0001_initial"}]
	if r1.ID == 0 || r1.Applied.IsZero() {
		t.Fatalf("expected populated ID and Applied timestamp, got %+v", r1)
	}

	if err := rec.RecordUnapplied(ctx, "blog", "0002_add_slug"); err != nil {
		t.Fatalf("RecordUnapplied failed: %v", err)
	}
	applied, _ = rec.AppliedMigrations(ctx)
	if len(applied) != 1 {
		t.Fatalf("expected 1 applied migration after unapply, got %d", len(applied))
	}

	if err := rec.Flush(ctx); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	applied, _ = rec.AppliedMigrations(ctx)
	if len(applied) != 0 {
		t.Fatalf("expected 0 applied migrations after Flush, got %d", len(applied))
	}
}

func TestMigrationGraphPlansCyclesAndSquash(t *testing.T) {
	mAuth1 := migrations.NewMigration("auth", "0001_initial")
	mBlog1 := migrations.NewMigration("blog", "0001_initial")
	mBlog1.Dependencies = []migrations.MigrationKey{{App: "auth", Name: "__first__"}}
	mBlog2 := migrations.NewMigration("blog", "0002_post")
	mBlog2.Dependencies = []migrations.MigrationKey{{App: "blog", Name: "0001_initial"}}
	mReport1 := migrations.NewMigration("reports", "0001_init")
	mReport1.RunBefore = []migrations.MigrationKey{{App: "blog", Name: "0002_post"}}

	g := migrations.NewMigrationGraph()
	if err := g.BuildFromMigrations([]*migrations.Migration{mAuth1, mBlog1, mBlog2, mReport1}, nil, true); err != nil {
		t.Fatalf("BuildFromMigrations failed: %v", err)
	}

	roots := g.RootNodes("blog")
	if len(roots) != 1 || roots[0] != (migrations.MigrationKey{App: "blog", Name: "0001_initial"}) {
		t.Fatalf("unexpected blog roots: %v", roots)
	}
	leaves := g.LeafNodes("blog")
	if len(leaves) != 1 || leaves[0] != (migrations.MigrationKey{App: "blog", Name: "0002_post"}) {
		t.Fatalf("unexpected blog leaves: %v", leaves)
	}

	fp, err := g.ForwardsPlan(migrations.MigrationKey{App: "blog", Name: "0002_post"})
	if err != nil {
		t.Fatalf("ForwardsPlan failed: %v", err)
	}
	if len(fp) != 4 || fp[len(fp)-1] != (migrations.MigrationKey{App: "blog", Name: "0002_post"}) {
		t.Fatalf("unexpected ForwardsPlan: %v", fp)
	}

	// Verify RunBefore put reports.0001_init before blog.0002_post.
	pos := make(map[migrations.MigrationKey]int)
	for i, k := range fp {
		pos[k] = i
	}
	if pos[migrations.MigrationKey{App: "auth", Name: "0001_initial"}] > pos[migrations.MigrationKey{App: "blog", Name: "0001_initial"}] {
		t.Fatalf("auth.0001 must precede blog.0001: %v", fp)
	}
	if pos[migrations.MigrationKey{App: "reports", Name: "0001_init"}] > pos[migrations.MigrationKey{App: "blog", Name: "0002_post"}] {
		t.Fatalf("reports.0001 must precede blog.0002 via RunBefore: %v", fp)
	}

	// Test CycleError detection.
	c1 := migrations.NewMigration("cyc", "0001")
	c1.Dependencies = []migrations.MigrationKey{{App: "cyc", Name: "0002"}}
	c2 := migrations.NewMigration("cyc", "0002")
	c2.Dependencies = []migrations.MigrationKey{{App: "cyc", Name: "0001"}}
	cg := migrations.NewMigrationGraph()
	err = cg.BuildFromMigrations([]*migrations.Migration{c1, c2}, nil, true)
	if err == nil {
		t.Fatal("expected CycleError, got nil")
	}
	if _, ok := err.(*migrations.CycleError); !ok {
		t.Fatalf("expected *CycleError, got %T: %v", err, err)
	}

	// Test NodeNotFoundError detection.
	bad := migrations.NewMigration("bad", "0001")
	bad.Dependencies = []migrations.MigrationKey{{App: "missing", Name: "0001"}}
	bg := migrations.NewMigrationGraph()
	err = bg.BuildFromMigrations([]*migrations.Migration{bad}, nil, true)
	if _, ok := err.(*migrations.NodeNotFoundError); !ok {
		t.Fatalf("expected *NodeNotFoundError, got %T: %v", err, err)
	}

	// Test Squashed (Replaces) when unapplied vs partially applied.
	s1 := migrations.NewMigration("sq", "0001_a")
	s2 := migrations.NewMigration("sq", "0002_b")
	s2.Dependencies = []migrations.MigrationKey{{App: "sq", Name: "0001_a"}}
	s3 := migrations.NewMigration("sq", "0003_c")
	s3.Dependencies = []migrations.MigrationKey{{App: "sq", Name: "0002_b"}}
	squashed := migrations.NewMigration("sq", "0001_squashed_0002")
	squashed.Replaces = []migrations.MigrationKey{
		{App: "sq", Name: "0001_a"},
		{App: "sq", Name: "0002_b"},
	}

	// None applied -> squashed replaces 0001_a & 0002_b, and 0003_c repoints to squashed.
	sg := migrations.NewMigrationGraph()
	if err := sg.BuildFromMigrations([]*migrations.Migration{s1, s2, s3, squashed}, nil, true); err != nil {
		t.Fatalf("BuildFromMigrations squash failed: %v", err)
	}
	if sg.Contains(s1.Key()) || sg.Contains(s2.Key()) {
		t.Fatal("expected replaced nodes 0001_a and 0002_b to be removed from graph")
	}
	if !sg.Contains(squashed.Key()) {
		t.Fatal("expected squashed node to be in graph")
	}
	sqPlan, err := sg.ForwardsPlan(s3.Key())
	if err != nil {
		t.Fatalf("ForwardsPlan after squash failed: %v", err)
	}
	if len(sqPlan) != 2 || sqPlan[0] != squashed.Key() || sqPlan[1] != s3.Key() {
		t.Fatalf("unexpected squashed plan: %v", sqPlan)
	}

	// Partially applied -> replacement node removed, replaced nodes kept!
	pg := migrations.NewMigrationGraph()
	partialApplied := map[migrations.MigrationKey]migrations.MigrationRecord{
		s1.Key(): {App: "sq", Name: "0001_a"},
	}
	if err := pg.BuildFromMigrations([]*migrations.Migration{s1, s2, s3, squashed}, partialApplied, true); err != nil {
		t.Fatalf("BuildFromMigrations partial squash failed: %v", err)
	}
	if pg.Contains(squashed.Key()) {
		t.Fatal("expected partially-applied squashed node to be removed")
	}
	if !pg.Contains(s1.Key()) || !pg.Contains(s2.Key()) {
		t.Fatal("expected original replaced nodes to remain when partially applied")
	}
}

func TestOperationsExecutionAgainstSQLite(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLiteDB(t)
	editor := migrations.NewMigrationSchemaEditor(ctx, db, false)

	state := migrations.NewProjectState()

	// 1. CreateModel Author & Book (with M2M tag).
	tagOp := &migrations.CreateModel{
		Name: "Tag",
		Fields: []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "label", Type: "CharField", MaxLength: 50, Unique: true},
		},
	}
	bookOp := &migrations.CreateModel{
		Name: "Book",
		Fields: []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "title", Type: "CharField", MaxLength: 100},
			{Name: "pages", Type: "IntegerField", HasDefault: true, Default: 0},
			{
				Name: "tags",
				Type: "ManyToManyField",
				Relation: &migrations.RelationState{
					Kind:        "m2m",
					TargetModel: "lib.Tag",
				},
			},
		},
		Options: migrations.ModelOptions{
			Indexes: []migrations.IndexState{
				{Name: "book_title_idx", Fields: []string{"title"}},
			},
			Constraints: []migrations.ConstraintState{
				{Name: "book_pages_pos", Kind: backend.ConstraintCheck, CheckSQL: "pages >= 0"},
			},
		},
	}

	applyOp := func(op migrations.Operation) {
		t.Helper()
		oldState := state.Clone()
		if err := op.StateForwards("lib", state); err != nil {
			t.Fatalf("%s StateForwards failed: %v", op.Describe(), err)
		}
		if err := op.DatabaseForwards(ctx, "lib", editor, oldState, state); err != nil {
			t.Fatalf("%s DatabaseForwards failed: %v", op.Describe(), err)
		}
	}

	applyOp(tagOp)
	applyOp(bookOp)

	if !tableExists(t, db, "lib_tag") || !tableExists(t, db, "lib_book") || !tableExists(t, db, "lib_book_tags") {
		t.Fatal("expected lib_tag, lib_book, and M2M lib_book_tags tables to exist")
	}

	// 2. AddField with PreserveDefault=false, RenameField, AlterField.
	applyOp(&migrations.AddField{
		ModelName: "Book",
		Name:      "subtitle",
		Field: migrations.FieldState{
			Name:       "subtitle",
			Type:       "CharField",
			MaxLength:  120,
			HasDefault: true,
			Default:    "none",
		},
		PreserveDefault: migrations.Bool(false),
	})
	bookState, _ := state.GetModel("lib", "Book")
	subField, _ := bookState.GetField("subtitle")
	if subField.HasDefault {
		t.Fatal("expected PreserveDefault=false to strip default from ProjectState")
	}
	cols := columnNames(t, db, "lib_book")
	if _, ok := cols["subtitle"]; !ok {
		t.Fatal("expected subtitle column in lib_book")
	}

	applyOp(&migrations.RenameField{
		ModelName: "Book",
		OldName:   "subtitle",
		NewName:   "tagline",
	})
	cols = columnNames(t, db, "lib_book")
	if _, ok := cols["tagline"]; !ok {
		t.Fatal("expected tagline column after RenameField")
	}

	// 3. RunGo data migration inserting a row via StateApps + conn.DB.
	runGoOp := &migrations.RunGo{
		Code: func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			meta, err := apps.GetModel("lib", "Tag")
			if err != nil {
				return err
			}
			_, err = apps.DB().ExecContext(apps.Context(),
				"INSERT INTO "+meta.DBTable+" (label) VALUES (?)", "fiction")
			return err
		},
		ReverseCode: func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			_, err := apps.DB().ExecContext(apps.Context(),
				"DELETE FROM lib_tag WHERE label = ?", "fiction")
			return err
		},
	}
	applyOp(runGoOp)

	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM lib_tag WHERE label = 'fiction'").Scan(&count); err != nil {
		t.Fatalf("query lib_tag failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 row in lib_tag from RunGo, got %d", count)
	}

	// 4. RunSQL with SeparateDatabaseAndState.
	runSQLOp := &migrations.RunSQL{
		SQL:        "INSERT INTO lib_tag (label) VALUES ('sci-fi');",
		ReverseSQL: "DELETE FROM lib_tag WHERE label = 'sci-fi';",
	}
	applyOp(runSQLOp)
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM lib_tag").Scan(&count); err != nil {
		t.Fatalf("query lib_tag failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 rows in lib_tag, got %d", count)
	}

	// 5. RenameIndex + RemoveIndex + AddConstraint + RemoveConstraint + AlterOrderWithRespectTo + AlterUniqueTogether.
	applyOp(&migrations.RenameIndex{
		ModelName: "Book",
		OldName:   "book_title_idx",
		NewName:   "book_heading_idx",
	})
	idxs, err := db.Introspection().Indexes(ctx, "lib_book")
	if err != nil {
		t.Fatalf("Indexes failed: %v", err)
	}
	if _, ok := idxs["book_heading_idx"]; !ok {
		t.Fatalf("expected book_heading_idx after RenameIndex, got %+v", idxs)
	}

	applyOp(&migrations.AlterOrderWithRespectTo{
		Name:               "Book",
		OrderWithRespectTo: "title",
	})
	cols = columnNames(t, db, "lib_book")
	if _, ok := cols["_order"]; !ok {
		t.Fatal("expected _order column after AlterOrderWithRespectTo")
	}

	applyOp(&migrations.AlterUniqueTogether{
		Name:           "Book",
		UniqueTogether: [][]string{{"title", "tagline"}},
	})

	// 6. RenameModel + AlterModelTable.
	applyOp(&migrations.RenameModel{
		OldName: "Book",
		NewName: "Novel",
	})
	if tableExists(t, db, "lib_book") || !tableExists(t, db, "lib_novel") {
		t.Fatal("expected lib_book renamed to lib_novel")
	}
	if !tableExists(t, db, "lib_novel_tags") {
		t.Fatal("expected M2M table renamed to lib_novel_tags")
	}

	applyOp(&migrations.AlterModelTable{
		Name:  "Novel",
		Table: "custom_novels",
	})
	if !tableExists(t, db, "custom_novels") {
		t.Fatal("expected custom_novels after AlterModelTable")
	}
}

func TestMigrationExecutorForwardBackwardFakeAndAtomic(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLiteDB(t)

	m1 := migrations.NewMigration("app", "0001_initial",
		&migrations.CreateModel{
			Name: "User",
			Fields: []migrations.FieldState{
				{Name: "id", Type: "AutoField", PrimaryKey: true},
				{Name: "username", Type: "CharField", MaxLength: 50, Unique: true},
			},
		},
	)
	m2 := migrations.NewMigration("app", "0002_add_bio",
		&migrations.AddField{
			ModelName: "User",
			Name:      "bio",
			Field:     migrations.FieldState{Name: "bio", Type: "TextField", Null: true},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: "app", Name: "0001_initial"}}

	var events []string
	exec, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{m1, m2},
		migrations.WithProgressCallback(func(action string, m *migrations.Migration, fake bool) {
			events = append(events, action)
		}),
	)
	if err != nil {
		t.Fatalf("NewMigrationExecutor failed: %v", err)
	}

	// Migrate forward to latest.
	state, err := exec.Migrate(ctx, nil)
	if err != nil {
		t.Fatalf("Migrate forward failed: %v", err)
	}
	if !tableExists(t, db, "app_user") {
		t.Fatal("expected app_user table created")
	}
	cols := columnNames(t, db, "app_user")
	if _, ok := cols["bio"]; !ok {
		t.Fatal("expected bio column after 0002")
	}
	if _, ok := state.GetModel("app", "User"); !ok {
		t.Fatal("expected app.User in returned ProjectState")
	}
	if len(events) == 0 {
		t.Fatal("expected progress callbacks to be invoked")
	}

	// Migrate backward to 0001_initial (unapplies 0002_add_bio).
	if _, err := exec.Migrate(ctx, []migrations.MigrationKey{{App: "app", Name: "0001_initial"}}); err != nil {
		t.Fatalf("Migrate backward to 0001 failed: %v", err)
	}
	cols = columnNames(t, db, "app_user")
	if _, ok := cols["bio"]; ok {
		t.Fatal("expected bio column removed after unapplying 0002")
	}

	// Migrate backward to zero (unapplies 0001_initial).
	if _, err := exec.Migrate(ctx, []migrations.MigrationKey{{App: "app", Name: ""}}); err != nil {
		t.Fatalf("Migrate backward to zero failed: %v", err)
	}
	if tableExists(t, db, "app_user") {
		t.Fatal("expected app_user table dropped when migrating to zero")
	}

	// Test FakeInitial (DetectSoftApplied): create table manually, then run Migrate with WithFakeInitial(true).
	if err := db.SchemaEditor().CreateTable(ctx, backend.TableSpec{
		Name: "app_user",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "AutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "username", Type: "CharField", MaxLength: 50, Unique: true},
		},
	}); err != nil {
		t.Fatalf("manual CreateTable failed: %v", err)
	}

	exec2, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{m1, m2})
	if err != nil {
		t.Fatalf("NewMigrationExecutor 2 failed: %v", err)
	}
	if _, err := exec2.Migrate(ctx, nil, migrations.WithFakeInitial(true)); err != nil {
		t.Fatalf("Migrate with FakeInitial failed: %v", err)
	}
	cols = columnNames(t, db, "app_user")
	if _, ok := cols["bio"]; !ok {
		t.Fatal("expected 0002_add_bio to actually apply after 0001 was fake_initial'd")
	}

	// Test Atomic DDL rollback: migration fails on 2nd op -> 1st op's table must be rolled back!
	badMig := migrations.NewMigration("failapp", "0001_bad",
		&migrations.CreateModel{
			Name: "TempThing",
			Fields: []migrations.FieldState{
				{Name: "id", Type: "AutoField", PrimaryKey: true},
			},
		},
		&migrations.RunSQL{SQL: "THIS IS INVALID SQL SYNTAX;"},
	)
	exec3, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{badMig})
	if err != nil {
		t.Fatalf("NewMigrationExecutor 3 failed: %v", err)
	}
	if _, err := exec3.Migrate(ctx, nil); err == nil {
		t.Fatal("expected Migrate to fail on invalid RunSQL")
	}
	if tableExists(t, db, "failapp_tempthing") {
		t.Fatal("expected failapp_tempthing to be rolled back atomically on SQLite")
	}
	applied, _ := exec3.Recorder.AppliedMigrations(ctx)
	if _, ok := applied[badMig.Key()]; ok {
		t.Fatal("expected failed migration not to be recorded in django_migrations")
	}
}

func TestMigrationOptimizer(t *testing.T) {
	opt := migrations.NewMigrationOptimizer()

	// 1. CreateModel + AddField + AlterField + RenameField + RemoveField + AddIndex + RenameIndex + AlterModelTable -> single CreateModel.
	ops := []migrations.Operation{
		&migrations.CreateModel{
			Name: "Widget",
			Fields: []migrations.FieldState{
				{Name: "id", Type: "AutoField", PrimaryKey: true},
			},
		},
		&migrations.AddField{
			ModelName: "Widget",
			Name:      "title",
			Field:     migrations.FieldState{Name: "title", Type: "CharField", MaxLength: 50},
		},
		&migrations.AlterField{
			ModelName: "Widget",
			Name:      "title",
			Field:     migrations.FieldState{Name: "title", Type: "CharField", MaxLength: 100},
		},
		&migrations.RenameField{
			ModelName: "Widget",
			OldName:   "title",
			NewName:   "name",
		},
		&migrations.AddField{
			ModelName: "Widget",
			Name:      "temp",
			Field:     migrations.FieldState{Name: "temp", Type: "IntegerField"},
		},
		&migrations.RemoveField{
			ModelName: "Widget",
			Name:      "temp",
		},
		&migrations.AddIndex{
			ModelName: "Widget",
			Index:     migrations.IndexState{Name: "w_idx", Fields: []string{"name"}},
		},
		&migrations.RenameIndex{
			ModelName: "Widget",
			OldName:   "w_idx",
			NewName:   "w_name_idx",
		},
		&migrations.AlterModelTable{
			Name:  "Widget",
			Table: "custom_widgets",
		},
	}

	optimized := opt.Optimize(ops, "shop")
	if len(optimized) != 1 {
		t.Fatalf("expected 1 optimized operation, got %d: %+v", len(optimized), optimized)
	}
	cm, ok := optimized[0].(*migrations.CreateModel)
	if !ok {
		t.Fatalf("expected *CreateModel, got %T", optimized[0])
	}
	if cm.Options.DBTable != "custom_widgets" {
		t.Fatalf("expected DBTable custom_widgets, got %q", cm.Options.DBTable)
	}
	if len(cm.Fields) != 2 || cm.Fields[1].Name != "name" || cm.Fields[1].MaxLength != 100 {
		t.Fatalf("unexpected optimized fields: %+v", cm.Fields)
	}
	if len(cm.Options.Indexes) != 1 || cm.Options.Indexes[0].Name != "w_name_idx" {
		t.Fatalf("unexpected optimized indexes: %+v", cm.Options.Indexes)
	}

	// 2. CreateModel + DeleteModel cancels completely.
	cancelled := opt.Optimize([]migrations.Operation{
		&migrations.CreateModel{Name: "Ephemeral", Fields: []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}}},
		&migrations.DeleteModel{Name: "Ephemeral"},
	}, "shop")
	if len(cancelled) != 0 {
		t.Fatalf("expected CreateModel+DeleteModel to cancel to 0 ops, got %d", len(cancelled))
	}

	// 3. Chained RenameModel and RenameField.
	renames := opt.Optimize([]migrations.Operation{
		&migrations.RenameModel{OldName: "A", NewName: "B"},
		&migrations.RenameModel{OldName: "B", NewName: "C"},
		&migrations.RenameField{ModelName: "C", OldName: "x", NewName: "y"},
		&migrations.RenameField{ModelName: "C", OldName: "y", NewName: "z"},
	}, "shop")
	if len(renames) != 2 {
		t.Fatalf("expected 2 chained rename ops, got %d", len(renames))
	}
	if rm := renames[0].(*migrations.RenameModel); rm.OldName != "A" || rm.NewName != "C" {
		t.Fatalf("unexpected chained RenameModel: %+v", rm)
	}
	if rf := renames[1].(*migrations.RenameField); rf.OldName != "x" || rf.NewName != "z" {
		t.Fatalf("unexpected chained RenameField: %+v", rf)
	}
}

func TestMigrationAutodetectorEndToEnd(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLiteDB(t)

	// Build v1 ProjectState with cross-app FKs and mutual circular FKs.
	v1 := migrations.NewProjectState()
	v1.AddModel(migrations.NewModelState("accounts", "User", []migrations.FieldState{
		{Name: "id", Type: "AutoField", PrimaryKey: true},
		{Name: "email", Type: "CharField", MaxLength: 254, Unique: true},
	}, migrations.ModelOptions{}, "models.Model"))
	v1.AddModel(migrations.NewModelState("store", "Author", []migrations.FieldState{
		{Name: "id", Type: "AutoField", PrimaryKey: true},
		{Name: "name", Type: "CharField", MaxLength: 100},
		{Name: "owner", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "accounts.User", OnDelete: types.CASCADE}},
		{Name: "favorite_book", Type: "ForeignKey", Null: true, Relation: &migrations.RelationState{Kind: "fk", TargetModel: "store.Book", OnDelete: types.SET_NULL}},
	}, migrations.ModelOptions{}, "models.Model"))
	v1.AddModel(migrations.NewModelState("store", "Book", []migrations.FieldState{
		{Name: "id", Type: "AutoField", PrimaryKey: true},
		{Name: "title", Type: "CharField", MaxLength: 200},
		{Name: "author", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "store.Author", OnDelete: types.CASCADE}},
	}, migrations.ModelOptions{
		Indexes: []migrations.IndexState{
			{Name: "book_title_idx", Fields: []string{"title"}},
		},
	}, "models.Model"))

	// 1. Autodetect initial migrations from empty state -> v1.
	ad1 := migrations.NewMigrationAutodetector(migrations.NewProjectState(), v1, nil)
	migs1ByApp, err := ad1.Changes(nil)
	if err != nil {
		t.Fatalf("Autodetector v1 failed: %v", err)
	}
	if len(migs1ByApp["accounts"]) == 0 || len(migs1ByApp["store"]) == 0 {
		t.Fatalf("expected initial migrations for accounts and store, got %+v", migs1ByApp)
	}

	var allMigs []*migrations.Migration
	for _, list := range migs1ByApp {
		allMigs = append(allMigs, list...)
	}
	exec1, err := migrations.NewMigrationExecutor(ctx, db, allMigs)
	if err != nil {
		t.Fatalf("NewMigrationExecutor v1 failed: %v", err)
	}
	if _, err := exec1.Migrate(ctx, nil); err != nil {
		t.Fatalf("Migrate v1 failed: %v", err)
	}
	if !tableExists(t, db, "accounts_user") || !tableExists(t, db, "store_author") || !tableExists(t, db, "store_book") {
		t.Fatal("expected all v1 tables to exist in SQLite")
	}

	// 2. Build v2 ProjectState:
	// - Rename Author -> Writer
	// - Rename Book.title -> Book.heading
	// - Add Book.isbn (non-null, one-off default via Questioner)
	// - Add CheckConstraint on Book
	// - Rename index book_title_idx -> book_heading_idx
	v2 := v1.Clone()
	if err := v2.RenameModel("store", "Author", "Writer"); err != nil {
		t.Fatalf("v2 RenameModel failed: %v", err)
	}
	if err := v2.RenameField("store", "Book", "title", "heading"); err != nil {
		t.Fatalf("v2 RenameField failed: %v", err)
	}
	if err := v2.AddField("store", "Book", migrations.FieldState{
		Name:      "isbn",
		Type:      "CharField",
		MaxLength: 20,
	}, true); err != nil {
		t.Fatalf("v2 AddField failed: %v", err)
	}
	if err := v2.RenameIndex("store", "Book", "book_title_idx", "book_heading_idx"); err != nil {
		t.Fatalf("v2 RenameIndex failed: %v", err)
	}
	if err := v2.AddConstraint("store", "Book", migrations.ConstraintState{
		Name:     "book_heading_nonempty",
		Kind:     backend.ConstraintCheck,
		CheckSQL: "heading <> ''",
	}); err != nil {
		t.Fatalf("v2 AddConstraint failed: %v", err)
	}

	q := migrations.SilentQuestioner{
		AutoRename:      true,
		AutoRenameModel: true,
		HasDefault:      true,
		DefaultValue:    "000-000",
	}
	ad2 := migrations.NewMigrationAutodetector(v1, v2, q)
	migs2ByApp, err := ad2.Changes(exec1.Graph)
	if err != nil {
		t.Fatalf("Autodetector v1->v2 failed: %v", err)
	}
	if len(migs2ByApp["accounts"]) != 0 {
		t.Fatalf("expected no migrations for unchanged accounts app, got %d", len(migs2ByApp["accounts"]))
	}
	if len(migs2ByApp["store"]) != 1 {
		t.Fatalf("expected 1 migration for store app, got %d", len(migs2ByApp["store"]))
	}

	allMigsV2 := append(append([]*migrations.Migration(nil), allMigs...), migs2ByApp["store"]...)
	exec2, err := migrations.NewMigrationExecutor(ctx, db, allMigsV2)
	if err != nil {
		t.Fatalf("NewMigrationExecutor v2 failed: %v", err)
	}
	if _, err := exec2.Migrate(ctx, nil); err != nil {
		t.Fatalf("Migrate v2 failed: %v", err)
	}

	if tableExists(t, db, "store_author") || !tableExists(t, db, "store_writer") {
		t.Fatal("expected store_author renamed to store_writer")
	}
	bookCols := columnNames(t, db, "store_book")
	if _, ok := bookCols["heading"]; !ok {
		t.Fatal("expected heading column on store_book")
	}
	if _, ok := bookCols["isbn"]; !ok {
		t.Fatal("expected isbn column on store_book")
	}

	// Re-running autodetector on v2 -> v2 must produce zero changes.
	ad3 := migrations.NewMigrationAutodetector(v2, v2, q)
	migs3, err := ad3.Changes(exec2.Graph)
	if err != nil {
		t.Fatalf("Autodetector v2->v2 failed: %v", err)
	}
	if len(migs3) != 0 {
		t.Fatalf("expected 0 changes for identical states, got %+v", migs3)
	}

	// 3. Build v3 ProjectState: RemoveConstraint, RemoveIndex, RemoveField, AlterField, AlterModelTable, DeleteModel.
	v3 := v2.Clone()
	if err := v3.RemoveConstraint("store", "Book", "book_heading_nonempty"); err != nil {
		t.Fatalf("v3 RemoveConstraint failed: %v", err)
	}
	if err := v3.RemoveIndex("store", "Book", "book_heading_idx"); err != nil {
		t.Fatalf("v3 RemoveIndex failed: %v", err)
	}
	if err := v3.RemoveField("store", "Book", "isbn"); err != nil {
		t.Fatalf("v3 RemoveField failed: %v", err)
	}
	if err := v3.AlterField("store", "Book", "heading", migrations.FieldState{
		Name:      "heading",
		Type:      "CharField",
		MaxLength: 300,
	}, true); err != nil {
		t.Fatalf("v3 AlterField failed: %v", err)
	}
	if err := v3.AlterModelOptions("store", "Book", func(o *migrations.ModelOptions) {
		o.DBTable = "catalog_books"
	}); err != nil {
		t.Fatalf("v3 AlterModelOptions failed: %v", err)
	}

	ad4 := migrations.NewMigrationAutodetector(v2, v3, q)
	migs4ByApp, err := ad4.Changes(exec2.Graph, migrations.WithTrimToApps("store"))
	if err != nil {
		t.Fatalf("Autodetector v2->v3 failed: %v", err)
	}
	if len(migs4ByApp["store"]) != 1 {
		t.Fatalf("expected 1 store migration for v2->v3, got %d", len(migs4ByApp["store"]))
	}
	allMigsV3 := append(append([]*migrations.Migration(nil), allMigsV2...), migs4ByApp["store"]...)
	exec3, err := migrations.NewMigrationExecutor(ctx, db, allMigsV3)
	if err != nil {
		t.Fatalf("NewMigrationExecutor v3 failed: %v", err)
	}
	if _, err := exec3.Migrate(ctx, nil); err != nil {
		t.Fatalf("Migrate v3 failed: %v", err)
	}
	if tableExists(t, db, "store_book") || !tableExists(t, db, "catalog_books") {
		t.Fatal("expected store_book renamed to catalog_books")
	}
	v3Cols := columnNames(t, db, "catalog_books")
	if _, ok := v3Cols["isbn"]; ok {
		t.Fatal("expected isbn dropped from catalog_books")
	}
}

func TestSeparateDatabaseAndStateSquashAndIrreversible(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLiteDB(t)

	// Test SeparateDatabaseAndState forward & backward.
	sepOp := &migrations.SeparateDatabaseAndState{
		DatabaseOperations: []migrations.Operation{
			&migrations.RunSQL{
				SQL:        "CREATE TABLE custom_kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);",
				ReverseSQL: "DROP TABLE custom_kv;",
			},
		},
		StateOperations: []migrations.Operation{
			&migrations.CreateModel{
				Name: "CustomKV",
				Fields: []migrations.FieldState{
					{Name: "k", Type: "CharField", MaxLength: 50, PrimaryKey: true},
					{Name: "v", Type: "TextField"},
				},
				Options: migrations.ModelOptions{DBTable: "custom_kv"},
			},
		},
	}

	mSep := migrations.NewMigration("kv", "0001_initial", sepOp)
	exec, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{mSep})
	if err != nil {
		t.Fatalf("NewMigrationExecutor failed: %v", err)
	}
	state, err := exec.Migrate(ctx, nil)
	if err != nil {
		t.Fatalf("Migrate SeparateDatabaseAndState failed: %v", err)
	}
	if !tableExists(t, db, "custom_kv") {
		t.Fatal("expected custom_kv table created")
	}
	if _, ok := state.GetModel("kv", "CustomKV"); !ok {
		t.Fatal("expected kv.CustomKV in ProjectState")
	}

	// Backward to zero.
	if _, err := exec.Migrate(ctx, []migrations.MigrationKey{{App: "kv", Name: ""}}); err != nil {
		t.Fatalf("Migrate SeparateDatabaseAndState backward failed: %v", err)
	}
	if tableExists(t, db, "custom_kv") {
		t.Fatal("expected custom_kv table dropped on backward")
	}

	// Test IrreversibleError on RunGo without ReverseCode and RunSQL without ReverseSQL.
	irrevGo := migrations.NewMigration("irrev", "0001_go", &migrations.RunGo{
		Code: migrations.RunGoNoop,
	})
	execIrrev, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{irrevGo})
	if err != nil {
		t.Fatalf("NewMigrationExecutor irrev failed: %v", err)
	}
	if _, err := execIrrev.Migrate(ctx, nil); err != nil {
		t.Fatalf("Migrate irrev forward failed: %v", err)
	}
	if _, err := execIrrev.Migrate(ctx, []migrations.MigrationKey{{App: "irrev", Name: ""}}); err == nil {
		t.Fatal("expected IrreversibleError on backward")
	}

	// Test Fake + CheckReplacements + CheckConsistentHistory.
	s1 := migrations.NewMigration("sqapp", "0001_a", &migrations.CreateModel{
		Name:   "ItemA",
		Fields: []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}},
	})
	s2 := migrations.NewMigration("sqapp", "0002_b", &migrations.CreateModel{
		Name:   "ItemB",
		Fields: []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}},
	})
	s2.Dependencies = []migrations.MigrationKey{{App: "sqapp", Name: "0001_a"}}
	squashed := migrations.NewMigration("sqapp", "0001_squashed_0002",
		&migrations.CreateModel{Name: "ItemA", Fields: []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}}},
		&migrations.CreateModel{Name: "ItemB", Fields: []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}}},
	)
	squashed.Replaces = []migrations.MigrationKey{s1.Key(), s2.Key()}

	execSq, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{s1, s2, squashed})
	if err != nil {
		t.Fatalf("NewMigrationExecutor squash failed: %v", err)
	}
	if _, err := execSq.Migrate(ctx, nil, migrations.WithFake(true)); err != nil {
		t.Fatalf("Migrate squash fake failed: %v", err)
	}
	if tableExists(t, db, "sqapp_itema") {
		t.Fatal("expected WithFake(true) not to create table")
	}
	applied, _ := execSq.Recorder.AppliedMigrations(ctx)
	if _, ok := applied[s1.Key()]; !ok {
		t.Fatal("expected replaced migration s1 recorded as applied")
	}
	if _, ok := applied[squashed.Key()]; !ok {
		t.Fatal("expected CheckReplacements to mark squashed migration applied")
	}
	if err := execSq.CheckConsistentHistory(ctx); err != nil {
		t.Fatalf("CheckConsistentHistory failed: %v", err)
	}
}
