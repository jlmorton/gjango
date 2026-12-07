package postgres_tests

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestSearch ports postgres_tests/test_search.py (59 tests).
func TestSearch(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	type grailSeed struct {
		robin, witchScene           *Scene
		minstrel                    *Character
		verse0, verse1, verse2      *Line
		verses                      []*Line
		bedemir0, bedemir1          *Line
		duck, crowd, witch, french  *Line
	}

	seedGrail := func(t *testing.T, ctx context.Context, db *conn.DB) *grailSeed {
		t.Helper()
		s := &grailSeed{}
		var err error
		s.robin, err = orm.Objects[*Scene](db, SceneMeta).Create(ctx, orm.KV{"scene": "Scene 10", "setting": "The dark forest of Ewing"})
		ormtest.AssertNoError(t, err)
		s.minstrel, err = orm.Objects[*Character](db, CharacterMeta).Create(ctx, orm.KV{"name": "Minstrel"})
		ormtest.AssertNoError(t, err)
		texts := []string{
			"Bravely bold Sir Robin, rode forth from Camelot. He was not afraid to die, o Brave Sir Robin. He was not at all afraid to be killed in nasty ways. Brave, brave, brave, brave Sir Robin",
			"He was not in the least bit scared to be mashed into a pulp, Or to have his eyes gouged out, and his elbows broken. To have his kneecaps split, and his body burned away, And his limbs all hacked and mangled, brave Sir Robin!",
			"His head smashed in and his heart cut out, And his liver removed and his bowels unplugged, And his nostrils ripped and his bottom burned off,And his --",
		}
		for _, txt := range texts {
			l, err := orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": s.robin, "character": s.minstrel, "dialogue": txt})
			ormtest.AssertNoError(t, err)
			s.verses = append(s.verses, l)
		}
		s.verse0, s.verse1, s.verse2 = s.verses[0], s.verses[1], s.verses[2]

		s.witchScene, err = orm.Objects[*Scene](db, SceneMeta).Create(ctx, orm.KV{"scene": "Scene 5", "setting": "Sir Bedemir's Castle"})
		ormtest.AssertNoError(t, err)
		bedemir, err := orm.Objects[*Character](db, CharacterMeta).Create(ctx, orm.KV{"name": "Bedemir"})
		ormtest.AssertNoError(t, err)
		crowd, err := orm.Objects[*Character](db, CharacterMeta).Create(ctx, orm.KV{"name": "Crowd"})
		ormtest.AssertNoError(t, err)
		witch, err := orm.Objects[*Character](db, CharacterMeta).Create(ctx, orm.KV{"name": "Witch"})
		ormtest.AssertNoError(t, err)
		duck, err := orm.Objects[*Character](db, CharacterMeta).Create(ctx, orm.KV{"name": "Duck"})
		ormtest.AssertNoError(t, err)

		s.bedemir0, err = orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": s.witchScene, "character": bedemir, "dialogue": "We shall use my larger scales!", "dialogue_config": "english"})
		ormtest.AssertNoError(t, err)
		s.bedemir1, err = orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": s.witchScene, "character": bedemir, "dialogue": "Right, remove the supports!", "dialogue_config": "english"})
		ormtest.AssertNoError(t, err)
		s.duck, err = orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": s.witchScene, "character": duck, "dialogue": nil})
		ormtest.AssertNoError(t, err)
		s.crowd, err = orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": s.witchScene, "character": crowd, "dialogue": "A witch! A witch!"})
		ormtest.AssertNoError(t, err)
		s.witch, err = orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": s.witchScene, "character": witch, "dialogue": "It's a fair cop."})
		ormtest.AssertNoError(t, err)

		trojan, err := orm.Objects[*Scene](db, SceneMeta).Create(ctx, orm.KV{"scene": "Scene 8", "setting": "The castle of Our Master Ruiz' de lu la Ramper"})
		ormtest.AssertNoError(t, err)
		guards, err := orm.Objects[*Character](db, CharacterMeta).Create(ctx, orm.KV{"name": "French Guards"})
		ormtest.AssertNoError(t, err)
		s.french, err = orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{"scene": trojan, "character": guards, "dialogue": "Oh. Un beau cadeau. Oui oui.", "dialogue_config": "french"})
		ormtest.AssertNoError(t, err)
		return s
	}

	assertLinesSeq := func(t *testing.T, ctx context.Context, qs *orm.QuerySet[*Line], want []*Line) {
		t.Helper()
		got, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != len(want) {
			t.Fatalf("got %d lines, want %d", len(got), len(want))
		}
		for i := range got {
			if got[i].ID != want[i].ID {
				t.Fatalf("row %d: got ID=%d, want ID=%d", i, got[i].ID, want[i].ID)
			}
		}
	}

	assertLinesCount := func(t *testing.T, ctx context.Context, qs *orm.QuerySet[*Line], want []*Line) {
		t.Helper()
		got, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		gotIDs := make([]int64, len(got))
		wantIDs := make([]int64, len(want))
		for i := range got {
			gotIDs[i] = got[i].ID
		}
		for i := range want {
			wantIDs[i] = want[i].ID
		}
		sort.Slice(gotIDs, func(i, j int) bool { return gotIDs[i] < gotIDs[j] })
		sort.Slice(wantIDs, func(i, j int) bool { return wantIDs[i] < wantIDs[j] })
		if !reflect.DeepEqual(gotIDs, wantIDs) {
			t.Fatalf("got IDs %v, want %v", gotIDs, wantIDs)
		}
	}

	// =========================================================================
	// SimpleSearchTest (6)
	// =========================================================================

	tc.RunCtx("SimpleSearchTest/test_simple", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": "elbows"}), []*Line{g.verse1})
	})

	tc.RunCtx("SimpleSearchTest/test_non_exact_match", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": "hearts"}), []*Line{g.verse2})
	})

	tc.RunCtx("SimpleSearchTest/test_search_two_terms", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": "heart bowel"}), []*Line{g.verse2})
	})

	tc.RunCtx("SimpleSearchTest/test_search_two_terms_with_partial_match", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": "Robin killed"}), []*Line{g.verse0})
	})

	tc.RunCtx("SimpleSearchTest/test_search_query_config", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": orm.SearchQuery("nostrils", orm.WithQueryConfig("simple"))}), []*Line{g.verse2})
	})

	tc.RunCtx("SimpleSearchTest/test_search_with_F_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		_, err := orm.Objects[*LineSavedSearch](db, LineSavedSearchMeta).Create(ctx, orm.KV{"line": g.verse1, "query": "hearts"})
		ormtest.AssertNoError(t, err)
		match, err := orm.Objects[*LineSavedSearch](db, LineSavedSearchMeta).Create(ctx, orm.KV{"line": g.verse1, "query": "elbows"})
		ormtest.AssertNoError(t, err)
		for _, qe := range []any{orm.F("query"), orm.SearchQuery(orm.F("query"))} {
			got, err := orm.Objects[*LineSavedSearch](db, LineSavedSearchMeta).Filter(orm.KV{"line__dialogue__search": qe}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 1 || got[0].ID != match.ID {
				t.Fatalf("qe=%T got %v, want [%v]", qe, got, match.ID)
			}
		}
	})

	// =========================================================================
	// SearchVectorFieldTest (4)
	// =========================================================================

	tc.RunCtx("SearchVectorFieldTest/test_existing_vector", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		_, err := orm.Objects[*Line](db, LineMeta).All().Update(ctx, orm.KV{"dialogue_search_vector": orm.SearchVector("dialogue")})
		ormtest.AssertNoError(t, err)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue_search_vector": orm.SearchQuery("Robin killed")}), []*Line{g.verse0})
	})

	tc.RunCtx("SearchVectorFieldTest/test_existing_vector_config_explicit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		_, err := orm.Objects[*Line](db, LineMeta).All().Update(ctx, orm.KV{"dialogue_search_vector": orm.SearchVector("dialogue")})
		ormtest.AssertNoError(t, err)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue_search_vector": orm.SearchQuery("cadeaux", orm.WithQueryConfig("french"))}), []*Line{g.french})
	})

	tc.RunCtx("SearchVectorFieldTest/test_single_coalesce_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGrail(t, ctx, db)
		queries := ormtest.CaptureQueries(t, db, func() {
			_, err := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("dialogue")}).Filter(orm.KV{"search": "cadeaux"}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
		})
		if len(queries) == 0 || strings.Contains(queries[0].SQL, "COALESCE(COALESCE") {
			t.Fatalf("unexpected COALESCE nesting in SQL: %v", queries)
		}
	})

	tc.RunCtx("SearchVectorFieldTest/test_values_with_percent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGrail(t, ctx, db)
		got, err := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector(orm.NewValue("This week everything is 10% off"))}).
			Filter(orm.KV{"search": "10 % off"}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 9 {
			t.Fatalf("expected 9 lines, got %d", len(got))
		}
	})

	// =========================================================================
	// SearchConfigTests (1)
	// =========================================================================

	tc.RunCtx("SearchConfigTests/test_from_parameter", func(t *testing.T, _ context.Context, _ *conn.DB) {
		if got := orm.SearchConfigFromParameter(nil); got != nil {
			t.Fatalf("expected nil, got %v", got)
		}
		if got := orm.SearchConfigFromParameter("foo"); !got.Equal(orm.NewSearchConfig("foo")) {
			t.Fatalf("got %v", got)
		}
		bar := orm.NewSearchConfig("bar")
		if got := orm.SearchConfigFromParameter(bar); !got.Equal(bar) {
			t.Fatalf("got %v", got)
		}
	})

	// =========================================================================
	// MultipleFieldsTest (18)
	// =========================================================================

	tc.RunCtx("MultipleFieldsTest/test_simple_on_dialogue", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).Filter(orm.KV{"search": "elbows"}), []*Line{g.verse1})
	})

	tc.RunCtx("MultipleFieldsTest/test_simple_on_scene", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesCount(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).Filter(orm.KV{"search": "Forest"}), g.verses)
	})

	tc.RunCtx("MultipleFieldsTest/test_non_exact_match", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).Filter(orm.KV{"search": "heart"}), []*Line{g.verse2})
	})

	tc.RunCtx("MultipleFieldsTest/test_search_two_terms", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).Filter(orm.KV{"search": "heart forest"}), []*Line{g.verse2})
	})

	tc.RunCtx("MultipleFieldsTest/test_terms_adjacent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesCount(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("character__name", "dialogue")}).Filter(orm.KV{"search": "minstrel"}), g.verses)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).Filter(orm.KV{"search": "minstrelbravely"}), []*Line{})
	})

	tc.RunCtx("MultipleFieldsTest/test_search_with_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesCount(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).Filter(orm.KV{"search": "bedemir"}), []*Line{g.bedemir0, g.bedemir1, g.crowd, g.witch, g.duck})
	})

	tc.RunCtx("MultipleFieldsTest/test_search_with_non_text", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("id")}).Filter(orm.KV{"search": fmt.Sprint(g.crowd.ID)}), []*Line{g.crowd})
	})

	tc.RunCtx("MultipleFieldsTest/test_phrase_search", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("dialogue")})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("burned body his away", orm.WithSearchType("phrase"))}), []*Line{})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("his body burned away", orm.WithSearchType("phrase"))}), []*Line{g.verse1})
	})

	tc.RunCtx("MultipleFieldsTest/test_phrase_search_with_config", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue", orm.WithSearchConfig("french"))})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("cadeau beau un", orm.WithSearchType("phrase"), orm.WithQueryConfig("french"))}), []*Line{})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("un beau cadeau", orm.WithSearchType("phrase"), orm.WithQueryConfig("french"))}), []*Line{g.french})
	})

	tc.RunCtx("MultipleFieldsTest/test_raw_search", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("dialogue")})
		assertLinesCount(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("Robin", orm.WithSearchType("raw"))}), []*Line{g.verse0, g.verse1})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("Robin & !'Camelot'", orm.WithSearchType("raw"))}), []*Line{g.verse1})
	})

	tc.RunCtx("MultipleFieldsTest/test_raw_search_with_config", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("dialogue", orm.WithSearchConfig("french"))})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("'cadeaux' & 'beaux'", orm.WithSearchType("raw"), orm.WithQueryConfig("french"))}), []*Line{g.french})
	})

	tc.RunCtx("MultipleFieldsTest/test_web_search", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("dialogue")})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery(`"burned body" "split kneecaps"`, orm.WithSearchType("websearch"))}), []*Line{})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery(`"body burned" "kneecaps split" -"nostrils"`, orm.WithSearchType("websearch"))}), []*Line{g.verse1})
		assertLinesCount(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery(`"Sir Robin" ("kneecaps" OR "Camelot")`, orm.WithSearchType("websearch"))}), []*Line{g.verse0, g.verse1})
	})

	tc.RunCtx("MultipleFieldsTest/test_web_search_with_config", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue", orm.WithSearchConfig("french"))})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("cadeau -beau", orm.WithSearchType("websearch"), orm.WithQueryConfig("french"))}), []*Line{})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("beau cadeau", orm.WithSearchType("websearch"), orm.WithQueryConfig("french"))}), []*Line{g.french})
	})

	tc.RunCtx("MultipleFieldsTest/test_bad_search_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		sq := orm.SearchQuery("kneecaps", orm.WithSearchType("foo"))
		if sq.Err == nil || !strings.Contains(sq.Err.Error(), "Unknown search_type argument 'foo'.") {
			t.Fatalf("expected bad search_type error, got %v", sq.Err)
		}
	})

	tc.RunCtx("MultipleFieldsTest/test_config_query_explicit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue", orm.WithSearchConfig("french"))}).
			Filter(orm.KV{"search": orm.SearchQuery("cadeaux", orm.WithQueryConfig("french"))}), []*Line{g.french})
	})

	tc.RunCtx("MultipleFieldsTest/test_config_query_implicit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue", orm.WithSearchConfig("french"))}).
			Filter(orm.KV{"search": "cadeaux"}), []*Line{g.french})
	})

	tc.RunCtx("MultipleFieldsTest/test_config_from_field_explicit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue", orm.WithSearchConfig(orm.F("dialogue_config")))}).
			Filter(orm.KV{"search": orm.SearchQuery("cadeaux", orm.WithQueryConfig(orm.F("dialogue_config")))}), []*Line{g.french})
	})

	tc.RunCtx("MultipleFieldsTest/test_config_from_field_implicit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		assertLinesSeq(t, ctx, orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue", orm.WithSearchConfig(orm.F("dialogue_config")))}).
			Filter(orm.KV{"search": "cadeaux"}), []*Line{g.french})
	})

	// =========================================================================
	// TestCombinations (13)
	// =========================================================================

	tc.RunCtx("TestCombinations/test_vector_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting").Add(orm.SearchVector("character__name"))}).
			Filter(orm.KV{"search": "bedemir"})
		assertLinesCount(t, ctx, qs, []*Line{g.bedemir0, g.bedemir1, g.crowd, g.witch, g.duck})
	})

	tc.RunCtx("TestCombinations/test_vector_add_multi", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting").Add(orm.SearchVector("character__name")).Add(orm.SearchVector("dialogue"))}).
			Filter(orm.KV{"search": "bedemir"})
		assertLinesCount(t, ctx, qs, []*Line{g.bedemir0, g.bedemir1, g.crowd, g.witch, g.duck})
	})

	tc.RunCtx("TestCombinations/test_vector_combined_mismatch", func(t *testing.T, _ context.Context, _ *conn.DB) {
		comb := orm.CombineSearchVectors(nil, orm.SearchVector("character__name"))
		if comb.Err == nil || !strings.Contains(comb.Err.Error(), "SearchVector can only be combined with other SearchVector instances") {
			t.Fatalf("expected type mismatch error, got %v", comb.Err)
		}
	})

	tc.RunCtx("TestCombinations/test_combine_different_vector_configs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("dialogue", orm.WithSearchConfig("english")).Add(orm.SearchVector("dialogue", orm.WithSearchConfig("french")))}).
			Filter(orm.KV{"search": orm.SearchQuery("cadeaux", orm.WithQueryConfig("french")).Or(orm.SearchQuery("nostrils"))})
		assertLinesCount(t, ctx, qs, []*Line{g.french, g.verse2})
	})

	tc.RunCtx("TestCombinations/test_query_and", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")}).
			Filter(orm.KV{"search": orm.SearchQuery("bedemir").And(orm.SearchQuery("scales"))})
		assertLinesSeq(t, ctx, qs, []*Line{g.bedemir0})
	})

	tc.RunCtx("TestCombinations/test_query_multiple_and", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"search": orm.SearchVector("scene__setting", "dialogue")})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("bedemir").And(orm.SearchQuery("scales")).And(orm.SearchQuery("nostrils"))}), []*Line{})
		assertLinesSeq(t, ctx, qs.Filter(orm.KV{"search": orm.SearchQuery("shall").And(orm.SearchQuery("use")).And(orm.SearchQuery("larger"))}), []*Line{g.bedemir0})
	})

	tc.RunCtx("TestCombinations/test_query_or", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": orm.SearchQuery("kneecaps").Or(orm.SearchQuery("nostrils"))})
		assertLinesCount(t, ctx, qs, []*Line{g.verse1, g.verse2})
	})

	tc.RunCtx("TestCombinations/test_query_multiple_or", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": orm.SearchQuery("kneecaps").Or(orm.SearchQuery("nostrils")).Or(orm.SearchQuery("Sir Robin"))})
		assertLinesCount(t, ctx, qs, []*Line{g.verse1, g.verse2, g.verse0})
	})

	tc.RunCtx("TestCombinations/test_query_invert", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"character": g.minstrel, "dialogue__search": orm.SearchQuery("kneecaps").Invert()})
		assertLinesCount(t, ctx, qs, []*Line{g.verse0, g.verse2})
	})

	tc.RunCtx("TestCombinations/test_combine_different_configs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": orm.SearchQuery("cadeau", orm.WithQueryConfig("french")).Or(orm.SearchQuery("nostrils", orm.WithQueryConfig("english")))})
		assertLinesCount(t, ctx, qs, []*Line{g.french, g.verse2})
	})

	tc.RunCtx("TestCombinations/test_combined_configs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": orm.SearchQuery("nostrils", orm.WithQueryConfig("simple")).And(orm.SearchQuery("bowels", orm.WithQueryConfig("simple")))})
		assertLinesSeq(t, ctx, qs, []*Line{g.verse2})
	})

	tc.RunCtx("TestCombinations/test_combine_raw_phrase", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"dialogue__search": orm.SearchQuery("burn:*", orm.WithSearchType("raw"), orm.WithQueryConfig("simple")).Or(orm.SearchQuery("rode forth from Camelot", orm.WithSearchType("phrase")))})
		assertLinesCount(t, ctx, qs, []*Line{g.verse0, g.verse1, g.verse2})
	})

	tc.RunCtx("TestCombinations/test_query_combined_mismatch", func(t *testing.T, _ context.Context, _ *conn.DB) {
		c1 := orm.CombineSearchQueries(nil, "||", orm.SearchQuery("kneecaps"))
		if c1.Err == nil || !strings.Contains(c1.Err.Error(), "SearchQuery can only be combined with other SearchQuery instances") {
			t.Fatalf("expected type mismatch error, got %v", c1.Err)
		}
		c2 := orm.CombineSearchQueries(nil, "&&", orm.SearchQuery("kneecaps"))
		if c2.Err == nil || !strings.Contains(c2.Err.Error(), "SearchQuery can only be combined with other SearchQuery instances") {
			t.Fatalf("expected type mismatch error, got %v", c2.Err)
		}
	})

	// =========================================================================
	// TestRankingAndWeights (8)
	// =========================================================================

	tc.RunCtx("TestRankingAndWeights/test_ranking", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"character": g.minstrel}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank(orm.SearchVector("dialogue"), orm.SearchQuery("brave sir robin"))}).
			OrderBy("rank")
		assertLinesSeq(t, ctx, qs, []*Line{g.verse2, g.verse1, g.verse0})
	})

	tc.RunCtx("TestRankingAndWeights/test_rank_passing_untyped_args", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"character": g.minstrel}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank("dialogue", "brave sir robin")}).
			OrderBy("rank")
		assertLinesSeq(t, ctx, qs, []*Line{g.verse2, g.verse1, g.verse0})
	})

	tc.RunCtx("TestRankingAndWeights/test_weights_in_vector", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		v1 := orm.SearchVector("dialogue", orm.WithSearchWeight("A")).Add(orm.SearchVector("character__name", orm.WithSearchWeight("D")))
		qs1 := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"scene": g.witchScene}).Annotate(map[string]orm.Expression{"rank": orm.SearchRank(v1, orm.SearchQuery("witch"))}).OrderBy("-rank").Slice(0, 2)
		assertLinesSeq(t, ctx, qs1, []*Line{g.crowd, g.witch})

		v2 := orm.SearchVector("dialogue", orm.WithSearchWeight("D")).Add(orm.SearchVector("character__name", orm.WithSearchWeight("A")))
		qs2 := orm.Objects[*Line](db, LineMeta).Filter(orm.KV{"scene": g.witchScene}).Annotate(map[string]orm.Expression{"rank": orm.SearchRank(v2, orm.SearchQuery("witch"))}).OrderBy("-rank").Slice(0, 2)
		assertLinesSeq(t, ctx, qs2, []*Line{g.witch, g.crowd})
	})

	tc.RunCtx("TestRankingAndWeights/test_ranked_custom_weights", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		vec := orm.SearchVector("dialogue", orm.WithSearchWeight("D")).Add(orm.SearchVector("character__name", orm.WithSearchWeight("A")))
		weights := []float64{1.0, 0.0, 0.0, 0.5}
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"scene": g.witchScene}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank(vec, orm.SearchQuery("witch"), orm.WithRankWeights(weights))}).
			OrderBy("-rank").Slice(0, 2)
		assertLinesSeq(t, ctx, qs, []*Line{g.crowd, g.witch})
	})

	tc.RunCtx("TestRankingAndWeights/test_ranking_chaining", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"character": g.minstrel}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank(orm.SearchVector("dialogue"), orm.SearchQuery("brave sir robin"))}).
			Filter(orm.KV{"rank__gt": 0.3})
		assertLinesSeq(t, ctx, qs, []*Line{g.verse0})
	})

	tc.RunCtx("TestRankingAndWeights/test_cover_density_ranking", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		notDense, err := orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{
			"scene": g.robin, "character": g.minstrel,
			"dialogue": "Bravely taking to his feet, he beat a very brave retreat. A brave retreat brave Sir Robin.",
		})
		ormtest.AssertNoError(t, err)
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"character": g.minstrel}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank(orm.SearchVector("dialogue"), orm.SearchQuery("brave robin"), orm.WithCoverDensity(true))}).
			OrderBy("rank", "-pk")
		assertLinesSeq(t, ctx, qs, []*Line{g.verse2, notDense, g.verse1, g.verse0})
	})

	tc.RunCtx("TestRankingAndWeights/test_ranking_with_normalization", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		shortVerse, err := orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{
			"scene": g.robin, "character": g.minstrel,
			"dialogue": "A brave retreat brave Sir Robin.",
		})
		ormtest.AssertNoError(t, err)
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"character": g.minstrel}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank(orm.SearchVector("dialogue"), orm.SearchQuery("brave sir robin"), orm.WithRankNormalization(2))}).
			OrderBy("rank")
		assertLinesSeq(t, ctx, qs, []*Line{g.verse2, g.verse1, g.verse0, shortVerse})
	})

	tc.RunCtx("TestRankingAndWeights/test_ranking_with_masked_normalization", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		shortVerse, err := orm.Objects[*Line](db, LineMeta).Create(ctx, orm.KV{
			"scene": g.robin, "character": g.minstrel,
			"dialogue": "A brave retreat brave Sir Robin.",
		})
		ormtest.AssertNoError(t, err)
		normExpr := orm.NewCombinedExpression(orm.NewValue(2), "|", orm.NewValue(8))
		qs := orm.Objects[*Line](db, LineMeta).
			Filter(orm.KV{"character": g.minstrel}).
			Annotate(map[string]orm.Expression{"rank": orm.SearchRank(orm.SearchVector("dialogue"), orm.SearchQuery("brave sir robin"), orm.WithRankNormalization(normExpr))}).
			OrderBy("rank")
		assertLinesSeq(t, ctx, qs, []*Line{g.verse2, g.verse1, g.verse0, shortVerse})
	})

	// =========================================================================
	// SearchQueryTests (1)
	// =========================================================================

	tc.RunCtx("SearchQueryTests/test_str", func(t *testing.T, _ context.Context, _ *conn.DB) {
		cases := []struct {
			q    interface{ String() string }
			want string
		}{
			{orm.SearchQuery("a").Invert(), "~SearchQuery(Value('a'))"},
			{
				orm.SearchQuery("a").Or(orm.SearchQuery("b")).And(orm.SearchQuery("c").Or(orm.SearchQuery("d"))),
				"((SearchQuery(Value('a')) || SearchQuery(Value('b'))) && (SearchQuery(Value('c')) || SearchQuery(Value('d'))))",
			},
			{
				orm.SearchQuery("a").And(orm.SearchQuery("b").Or(orm.SearchQuery("c"))),
				"(SearchQuery(Value('a')) && (SearchQuery(Value('b')) || SearchQuery(Value('c'))))",
			},
			{
				orm.SearchQuery("a").Or(orm.SearchQuery("b")).And(orm.SearchQuery("c")),
				"((SearchQuery(Value('a')) || SearchQuery(Value('b'))) && SearchQuery(Value('c')))",
			},
			{
				orm.SearchQuery("a").And(orm.SearchQuery("b").And(orm.SearchQuery("c").Or(orm.SearchQuery("d")))),
				"(SearchQuery(Value('a')) && (SearchQuery(Value('b')) && (SearchQuery(Value('c')) || SearchQuery(Value('d')))))",
			},
		}
		for i, c := range cases {
			if got := c.q.String(); got != c.want {
				t.Fatalf("case %d: got %q, want %q", i, got, c.want)
			}
		}
	})

	// =========================================================================
	// SearchHeadlineTests (8)
	// =========================================================================

	getHeadline := func(t *testing.T, ctx context.Context, db *conn.DB, pk int64, hl orm.Expression) string {
		t.Helper()
		vals, err := orm.Objects[*Line](db, LineMeta).
			Annotate(map[string]orm.Expression{"headline": hl}).
			Filter(orm.KV{"pk": pk}).
			ValuesListFlat(ctx, "headline")
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 {
			t.Fatalf("expected 1 row, got %v", vals)
		}
		return toString(vals[0])
	}

	tc.RunCtx("SearchHeadlineTests/test_headline", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.verse0.ID, orm.SearchHeadline(orm.F("dialogue"), orm.SearchQuery("brave sir robin"), orm.WithHeadlineConfig(orm.NewSearchConfig("english"))))
		want := "<b>Robin</b>. He was not at all afraid to be killed in nasty ways. <b>Brave</b>, <b>brave</b>, <b>brave</b>, <b>brave</b> <b>Sir</b> <b>Robin</b>"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_untyped_args", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.verse0.ID, orm.SearchHeadline("dialogue", "killed", orm.WithHeadlineConfig("english")))
		want := "Robin. He was not at all afraid to be <b>killed</b> in nasty ways. Brave, brave, brave, brave Sir Robin"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_with_config", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.french.ID, orm.SearchHeadline("dialogue", orm.SearchQuery("cadeaux", orm.WithQueryConfig("french")), orm.WithHeadlineConfig("french")))
		want := "Oh. Un beau <b>cadeau</b>. Oui oui."
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_with_config_from_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.french.ID, orm.SearchHeadline("dialogue", orm.SearchQuery("cadeaux", orm.WithQueryConfig(orm.F("dialogue_config"))), orm.WithHeadlineConfig(orm.F("dialogue_config"))))
		want := "Oh. Un beau <b>cadeau</b>. Oui oui."
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_separator_options", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.verse0.ID, orm.SearchHeadline("dialogue", "brave sir robin", orm.WithStartSel("<span>"), orm.WithStopSel("</span>")))
		want := "<span>Robin</span>. He was not at all afraid to be killed in nasty ways. <span>Brave</span>, <span>brave</span>, <span>brave</span>, <span>brave</span> <span>Sir</span> <span>Robin</span>"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_highlight_all_option", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.verse0.ID, orm.SearchHeadline("dialogue", orm.SearchQuery("brave sir robin", orm.WithQueryConfig("english")), orm.WithHighlightAll(true)))
		wantSub := "<b>Bravely</b> bold <b>Sir</b> <b>Robin</b>, rode forth from Camelot. He was not afraid to die, o "
		if !strings.Contains(got, wantSub) {
			t.Fatalf("got %q, expected %q", got, wantSub)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_short_word_option", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.verse0.ID, orm.SearchHeadline("dialogue", orm.SearchQuery("Camelot", orm.WithQueryConfig("english")), orm.WithShortWord(5), orm.WithMinWords(8)))
		want := "<b>Camelot</b>. He was not afraid to die, o Brave Sir Robin. He was not at all afraid"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	tc.RunCtx("SearchHeadlineTests/test_headline_fragments_words_options", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		g := seedGrail(t, ctx, db)
		got := getHeadline(t, ctx, db, g.verse0.ID, orm.SearchHeadline("dialogue", orm.SearchQuery("brave sir robin", orm.WithQueryConfig("english")), orm.WithFragmentDelimiter("...<br>"), orm.WithMaxFragments(4), orm.WithMaxWords(3), orm.WithMinWords(1)))
		want := "<b>Sir</b> <b>Robin</b>, rode...<br><b>Brave</b> <b>Sir</b> <b>Robin</b>...<br><b>Brave</b>, <b>brave</b>, <b>brave</b>...<br><b>brave</b> <b>Sir</b> <b>Robin</b>"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
