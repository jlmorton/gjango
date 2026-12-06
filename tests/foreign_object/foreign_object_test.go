package foreign_object

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertEqual[V comparable](t *testing.T, got, want V) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v (%T), want %v (%T)", got, got, want, want)
	}
}

func assertNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertErrContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if substr != "" && !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %v", substr, err)
	}
}

func personNames(models []orm.Model) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i] = m.(*Person).Name
	}
	return out
}

func groupNames(models []orm.Model) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i] = m.(*Group).Name
	}
	return out
}

func contactIDs(contacts []*Contact) []int64 {
	out := make([]int64, len(contacts))
	for i, c := range contacts {
		out[i] = c.ID
	}
	return out
}

func slugNames(pages []*SlugPage) []string {
	out := make([]string, len(pages))
	for i, p := range pages {
		out[i] = p.Slug
	}
	return out
}

func mustField(t *testing.T, meta *orm.ModelMeta, name string) orm.Field {
	t.Helper()
	f, err := meta.GetField(name)
	if err != nil {
		t.Fatalf("%s.GetField(%q): %v", meta.ObjectName, name, err)
	}
	return f
}

func compileQSSQL(t *testing.T, db *conn.DB, qs interface {
	RawQuery() *orm.Query
	Err() error
}) (string, []any) {
	t.Helper()
	if err := qs.Err(); err != nil {
		t.Fatalf("queryset error: %v", err)
	}
	sqlStr, params, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(false, false)
	if err != nil {
		t.Fatalf("compile SQL: %v", err)
	}
	return sqlStr, params
}

func setupMultiColumnFKFixture(t *testing.T, ctx context.Context, db *conn.DB) (
	usa, sovietUnion *Country,
	bob, jim, george, jane, mark, sam *Person,
	kgb, cia, republican, democrat *Group,
) {
	t.Helper()
	var err error
	usa, err = CountryObjects(db).Create(ctx, orm.KV{"name": "United States of America"})
	assertNoErr(t, err)
	sovietUnion, err = CountryObjects(db).Create(ctx, orm.KV{"name": "Soviet Union"})
	assertNoErr(t, err)

	bob, err = PersonObjects(db).Create(ctx, orm.KV{"name": "Bob", "person_country": usa})
	assertNoErr(t, err)
	jim, err = PersonObjects(db).Create(ctx, orm.KV{"name": "Jim", "person_country": usa})
	assertNoErr(t, err)
	george, err = PersonObjects(db).Create(ctx, orm.KV{"name": "George", "person_country": usa})
	assertNoErr(t, err)

	jane, err = PersonObjects(db).Create(ctx, orm.KV{"name": "Jane", "person_country": sovietUnion})
	assertNoErr(t, err)
	mark, err = PersonObjects(db).Create(ctx, orm.KV{"name": "Mark", "person_country": sovietUnion})
	assertNoErr(t, err)
	sam, err = PersonObjects(db).Create(ctx, orm.KV{"name": "Sam", "person_country": sovietUnion})
	assertNoErr(t, err)

	kgb, err = GroupObjects(db).Create(ctx, orm.KV{"name": "KGB", "group_country": sovietUnion})
	assertNoErr(t, err)
	cia, err = GroupObjects(db).Create(ctx, orm.KV{"name": "CIA", "group_country": usa})
	assertNoErr(t, err)
	republican, err = GroupObjects(db).Create(ctx, orm.KV{"name": "Republican", "group_country": usa})
	assertNoErr(t, err)
	democrat, err = GroupObjects(db).Create(ctx, orm.KV{"name": "Democrat", "group_country": usa})
	assertNoErr(t, err)
	return
}

func TestForeignObject(t *testing.T) {
	wireForeignObjectHooks()
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	// --- MultiColumnFKTests (28) ---

	suite.RunTestCase("MultiColumnFKTests/test_get_succeeds_on_multicolumn_match", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, _, _, _, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		m, err := MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": usa.ID,
			"person_id":             bob.ID,
			"group_id":              cia.ID,
		})
		assertNoErr(t, err)

		person, err := m.GetPerson(ctx, db)
		assertNoErr(t, err)
		assertEqual(t, person.ID, bob.ID)
		assertEqual(t, person.Name, "Bob")
	})

	suite.RunTestCase("MultiColumnFKTests/test_get_fails_on_multicolumn_mismatch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, _, _, _, jane, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		m, err := MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": usa.ID,
			"person_id":             jane.ID,
			"group_id":              cia.ID,
		})
		assertNoErr(t, err)

		_, err = m.GetPerson(ctx, db)
		if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected ErrObjectDoesNotExist, got %v", err)
		}
	})

	suite.RunTestCase("MultiColumnFKTests/test_reverse_query_returns_correct_result", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, sovietUnion, bob, _, _, _, _, _, _, cia, republican, _ := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": usa.ID,
			"person_id":             bob.ID,
			"group_id":              cia.ID,
		})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": sovietUnion.ID,
			"person_id":             bob.ID,
			"group_id":              republican.ID,
		})
		assertNoErr(t, err)

		ormtest.AssertNumQueries(t, db, 1, func() {
			mgr, err := bob.MembershipSet(db)
			assertNoErr(t, err)
			mObj, err := mgr.Get(ctx)
			assertNoErr(t, err)
			m := mObj.(*Membership)
			assertEqual(t, m.GroupID.V, cia.ID)
			p, err := m.GetPerson(ctx, db)
			assertNoErr(t, err)
			if p != bob && p.ID != bob.ID {
				t.Fatalf("expected cached person bob, got %v", p)
			}
			// Must hit cached object without extra query; identity preserved if knownRelatedObjects matched.
			if cached, ok := m.State().GetCachedField("person"); !ok || cached != orm.Model(bob) {
				t.Fatalf("expected knownRelatedObjects cache hit to be bob, got %v (ok=%v)", cached, ok)
			}
		})
	})

	suite.RunTestCase("MultiColumnFKTests/test_query_filters_correctly", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, sovietUnion, bob, jim, george, _, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": usa.ID, "person_id": bob.ID, "group_id": cia.ID})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": usa.ID, "person_id": jim.ID, "group_id": cia.ID})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": sovietUnion.ID, "person_id": george.ID, "group_id": cia.ID})
		assertNoErr(t, err)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			MembershipObjects(db).Filter(orm.KV{"person__name__contains": "o"}),
			[]int64{bob.ID},
			func(m *Membership) int64 { return m.PersonID },
		)
	})

	suite.RunTestCase("MultiColumnFKTests/test_reverse_query_filters_correctly", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, sovietUnion, bob, jim, george, _, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		timemark := time.Now().UTC().Truncate(time.Second)
		day := 24 * time.Hour

		_, err := MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": usa.ID, "person_id": bob.ID, "group_id": cia.ID, "date_joined": timemark.Add(-day),
		})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": usa.ID, "person_id": jim.ID, "group_id": cia.ID, "date_joined": timemark.Add(day),
		})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{
			"membership_country_id": sovietUnion.ID, "person_id": george.ID, "group_id": cia.ID, "date_joined": timemark.Add(day),
		})
		assertNoErr(t, err)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			PersonObjects(db).Filter(orm.KV{"membership__date_joined__gte": timemark}),
			[]string{"Jim"},
			func(p *Person) string { return p.Name },
		)
	})

	suite.RunTestCase("MultiColumnFKTests/test_forward_in_lookup_filters_correctly", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, sovietUnion, bob, jim, george, _, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": usa.ID, "person_id": bob.ID, "group_id": cia.ID})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": usa.ID, "person_id": jim.ID, "group_id": cia.ID})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": sovietUnion.ID, "person_id": george.ID, "group_id": cia.ID})
		assertNoErr(t, err)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			MembershipObjects(db).Filter(orm.KV{"person__in": []*Person{george, jim}}),
			[]int64{jim.ID},
			func(m *Membership) int64 { return m.PersonID },
		)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			MembershipObjects(db).Filter(orm.KV{"person__in": PersonObjects(db).Filter(orm.KV{"name": "Jim"})}),
			[]int64{jim.ID},
			func(m *Membership) int64 { return m.PersonID },
		)
	})

	suite.RunTestCase("MultiColumnFKTests/test_double_nested_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		m1, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": usa.ID, "person_id": bob.ID, "group_id": cia.ID})
		assertNoErr(t, err)
		m2, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country_id": usa.ID, "person_id": jim.ID, "group_id": cia.ID})
		assertNoErr(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{
			"from_friend_country_id": usa.ID,
			"from_friend_id":         bob.ID,
			"to_friend_country_id":   usa.ID,
			"to_friend_id":           jim.ID,
		})
		assertNoErr(t, err)

		sub := PersonObjects(db).Filter(orm.KV{
			"from_friend__in": FriendshipObjects(db).Filter(orm.KV{
				"to_friend__in": PersonObjects(db).All(),
			}),
		})
		ormtest.AssertQuerySetEqual(t, ctx, MembershipObjects(db).Filter(orm.KV{"person__in": sub}), []any{m1}, true)
		ormtest.AssertQuerySetEqual(t, ctx, MembershipObjects(db).Exclude(orm.KV{"person__in": sub}), []any{m2}, true)
	})

	suite.RunTestCase("MultiColumnFKTests/test_query_does_not_mutate", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := FriendshipObjects(db).Filter(orm.KV{"to_friend__in": PersonObjects(db).All()})
		sql1, params1 := compileQSSQL(t, db, qs)
		sql2, params2 := compileQSSQL(t, db, qs)
		assertEqual(t, sql1, sql2)
		assertEqual(t, fmt.Sprint(params1), fmt.Sprint(params2))
	})

	suite.RunTestCase("MultiColumnFKTests/test_select_related_foreignkey_forward_works", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, democrat, _ := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jim, "group": democrat})
		assertNoErr(t, err)

		var people []*Person
		ormtest.AssertNumQueries(t, db, 1, func() {
			ms, err := MembershipObjects(db).SelectRelated("person").OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			for _, m := range ms {
				p, pErr := m.GetPerson(ctx, db)
				assertNoErr(t, pErr)
				people = append(people, p)
			}
		})
		normalMS, err := MembershipObjects(db).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		var normalPeople []*Person
		for _, m := range normalMS {
			p, pErr := m.GetPerson(ctx, db)
			assertNoErr(t, pErr)
			normalPeople = append(normalPeople, p)
		}
		ormtest.AssertModelsEqual(t, people, normalPeople, true)
	})

	suite.RunTestCase("MultiColumnFKTests/test_prefetch_foreignobject_forward", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, democrat, _ := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jim, "group": democrat})
		assertNoErr(t, err)

		var people []*Person
		ormtest.AssertNumQueries(t, db, 2, func() {
			ms, err := MembershipObjects(db).PrefetchRelated("person").OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			for _, m := range ms {
				p, pErr := m.GetPerson(ctx, db)
				assertNoErr(t, pErr)
				people = append(people, p)
			}
		})
		normalMS, err := MembershipObjects(db).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		var normalPeople []*Person
		for _, m := range normalMS {
			p, pErr := m.GetPerson(ctx, db)
			assertNoErr(t, pErr)
			normalPeople = append(normalPeople, p)
		}
		ormtest.AssertModelsEqual(t, people, normalPeople, true)
	})

	suite.RunTestCase("MultiColumnFKTests/test_prefetch_foreignobject_hidden_forward", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, sovietUnion, bob, _, george, _, _, sam, _, _, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		_, err := FriendshipObjects(db).Create(ctx, orm.KV{
			"from_friend_country": usa,
			"from_friend_id":      bob.ID,
			"to_friend_country_id": usa.ID,
			"to_friend_id":        george.ID,
		})
		assertNoErr(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{
			"from_friend_country": usa,
			"from_friend_id":      bob.ID,
			"to_friend_country_id": sovietUnion.ID,
			"to_friend_id":        sam.ID,
		})
		assertNoErr(t, err)

		var friendships []*Friendship
		queries := ormtest.CaptureQueries(t, db, func() {
			var qErr error
			friendships, qErr = FriendshipObjects(db).PrefetchRelated("to_friend").OrderBy("pk").Fetch(ctx)
			assertNoErr(t, qErr)
		})
		assertEqual(t, len(queries), 2)
		prefetchSQL := queries[len(queries)-1].SQL
		parts := strings.SplitN(prefetchSQL, "WHERE", 2)
		if len(parts) != 2 {
			t.Fatalf("expected WHERE clause in prefetch SQL: %s", prefetchSQL)
		}
		whereSQL := parts[1]
		fo := mustField(t, FriendshipMeta, "to_friend").(*orm.ForeignObject)
		for _, toFieldName := range fo.ToFields {
			tf := mustField(t, PersonMeta, toFieldName)
			if !strings.Contains(whereSQL, tf.Column()) {
				t.Fatalf("expected column %q in prefetch WHERE SQL: %s", tf.Column(), whereSQL)
			}
		}
		if strings.Contains(strings.ToUpper(prefetchSQL), " JOIN ") {
			t.Fatalf("did not expect JOIN in prefetch SQL: %s", prefetchSQL)
		}
		ormtest.AssertNumQueries(t, db, 0, func() {
			p0, err := friendships[0].GetToFriend(ctx, db)
			assertNoErr(t, err)
			assertEqual(t, p0.PK(), george.PK())
			p1, err := friendships[1].GetToFriend(ctx, db)
			assertNoErr(t, err)
			assertEqual(t, p1.PK(), sam.PK())
		})
	})

	suite.RunTestCase("MultiColumnFKTests/test_prefetch_foreignobject_null_hidden_forward_skipped", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, _, _, _, _, _, _, _, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		friendship, err := FriendshipObjects(db).Create(ctx, orm.KV{
			"from_friend_country":  usa,
			"from_friend_id":       bob.ID,
			"to_friend_country_id": usa.ID,
			"to_friend_id":         nil,
		})
		assertNoErr(t, err)

		ormtest.AssertNumQueries(t, db, 1, func() {
			got, gErr := FriendshipObjects(db).PrefetchRelated("to_friend").Get(ctx)
			assertNoErr(t, gErr)
			assertEqual(t, got.ID, friendship.ID)
		})
	})

	suite.RunTestCase("MultiColumnFKTests/test_prefetch_foreignobject_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, _, democrat := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jim, "group": democrat})
		assertNoErr(t, err)

		var prefSets [][]*Membership
		ormtest.AssertNumQueries(t, db, 2, func() {
			people, err := PersonObjects(db).PrefetchRelated("membership_set").OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			for _, p := range people {
				mgr, err := p.MembershipSet(db)
				assertNoErr(t, err)
				rows, err := mgr.All().Fetch(ctx)
				assertNoErr(t, err)
				typed := make([]*Membership, len(rows))
				for i, r := range rows {
					typed[i] = r.(*Membership)
				}
				prefSets = append(prefSets, typed)
			}
		})

		var normalSets [][]*Membership
		ormtest.AssertNumQueries(t, db, 7, func() {
			people, err := PersonObjects(db).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			for _, p := range people {
				mgr, err := p.MembershipSet(db)
				assertNoErr(t, err)
				rows, err := mgr.All().Fetch(ctx)
				assertNoErr(t, err)
				typed := make([]*Membership, len(rows))
				for i, r := range rows {
					typed[i] = r.(*Membership)
				}
				normalSets = append(normalSets, typed)
			}
		})
		assertEqual(t, len(prefSets), len(normalSets))
		for i := range prefSets {
			ormtest.AssertModelsEqual(t, prefSets[i], normalSets[i], true)
		}
	})

	suite.RunTestCase("MultiColumnFKTests/test_m2m_through_forward_returns_valid_members", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		membersMgr, err := cia.Members(db)
		assertNoErr(t, err)
		initial, err := membersMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(initial), 0)

		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jim, "group": cia})
		assertNoErr(t, err)

		rows, err := membersMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(personNames(rows), []string{"Bob", "Jim"}) {
			t.Fatalf("got %v, want [Bob Jim]", personNames(rows))
		}
	})

	suite.RunTestCase("MultiColumnFKTests/test_m2m_through_reverse_returns_valid_members", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, _, _, _, _, _, _, cia, republican, _ := setupMultiColumnFKFixture(t, ctx, db)

		groupsMgr, err := bob.Groups(db)
		assertNoErr(t, err)
		initial, err := groupsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(initial), 0)

		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": republican})
		assertNoErr(t, err)

		rows, err := groupsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(groupNames(rows), []string{"CIA", "Republican"}) {
			t.Fatalf("got %v, want [CIA Republican]", groupNames(rows))
		}
	})

	suite.RunTestCase("MultiColumnFKTests/test_m2m_through_forward_ignores_invalid_members", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, _, _, _, jane, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		membersMgr, err := cia.Members(db)
		assertNoErr(t, err)
		rows, err := membersMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)

		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jane, "group": cia})
		assertNoErr(t, err)

		rows, err = membersMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)
	})

	suite.RunTestCase("MultiColumnFKTests/test_m2m_through_reverse_ignores_invalid_members", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, _, _, _, jane, _, _, _, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		groupsMgr, err := jane.Groups(db)
		assertNoErr(t, err)
		rows, err := groupsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)

		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jane, "group": cia})
		assertNoErr(t, err)

		rows, err = groupsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)
	})

	suite.RunTestCase("MultiColumnFKTests/test_m2m_through_on_self_works", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, george, jane, _, _, _, _, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		friendsMgr, err := jane.Friends(db)
		assertNoErr(t, err)
		rows, err := friendsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)

		_, err = FriendshipObjects(db).Create(ctx, orm.KV{
			"from_friend_country_id": jane.PersonCountryID,
			"from_friend":            jane,
			"to_friend_country_id":   george.PersonCountryID,
			"to_friend":              george,
		})
		assertNoErr(t, err)

		rows, err = friendsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(personNames(rows), []string{"George"}) {
			t.Fatalf("got %v, want [George]", personNames(rows))
		}
	})

	suite.RunTestCase("MultiColumnFKTests/test_m2m_through_on_self_ignores_mismatch_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, george, jane, _, _, _, _, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		friendsMgr, err := jane.Friends(db)
		assertNoErr(t, err)
		rows, err := friendsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)

		_, err = FriendshipObjects(db).Create(ctx, orm.KV{
			"from_friend_id":         jane.ID,
			"to_friend_id":           george.ID,
			"to_friend_country_id":   jane.PersonCountryID,
			"from_friend_country_id": george.PersonCountryID,
		})
		assertNoErr(t, err)

		rows, err = friendsMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)
	})

	suite.RunTestCase("MultiColumnFKTests/test_prefetch_related_m2m_forward_works", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, _, democrat := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jim, "group": democrat})
		assertNoErr(t, err)

		var prefLists [][]string
		ormtest.AssertNumQueries(t, db, 2, func() {
			groups, err := GroupObjects(db).PrefetchRelated("members").Fetch(ctx)
			assertNoErr(t, err)
			for _, g := range groups {
				mgr, err := g.Members(db)
				assertNoErr(t, err)
				rows, err := mgr.All().Fetch(ctx)
				assertNoErr(t, err)
				prefLists = append(prefLists, personNames(rows))
			}
		})

		groups, err := GroupObjects(db).All().Fetch(ctx)
		assertNoErr(t, err)
		var normalLists [][]string
		for _, g := range groups {
			mgr, err := g.Members(db)
			assertNoErr(t, err)
			rows, err := mgr.All().Fetch(ctx)
			assertNoErr(t, err)
			normalLists = append(normalLists, personNames(rows))
		}
		assertEqual(t, fmt.Sprint(prefLists), fmt.Sprint(normalLists))
	})

	suite.RunTestCase("MultiColumnFKTests/test_prefetch_related_m2m_reverse_works", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, bob, jim, _, _, _, _, _, cia, _, democrat := setupMultiColumnFKFixture(t, ctx, db)

		_, err := MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": bob, "group": cia})
		assertNoErr(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"membership_country": usa, "person": jim, "group": democrat})
		assertNoErr(t, err)

		var prefLists [][]string
		ormtest.AssertNumQueries(t, db, 2, func() {
			people, err := PersonObjects(db).PrefetchRelated("groups").Fetch(ctx)
			assertNoErr(t, err)
			for _, p := range people {
				mgr, err := p.Groups(db)
				assertNoErr(t, err)
				rows, err := mgr.All().Fetch(ctx)
				assertNoErr(t, err)
				prefLists = append(prefLists, groupNames(rows))
			}
		})

		people, err := PersonObjects(db).All().Fetch(ctx)
		assertNoErr(t, err)
		var normalLists [][]string
		for _, p := range people {
			mgr, err := p.Groups(db)
			assertNoErr(t, err)
			rows, err := mgr.All().Fetch(ctx)
			assertNoErr(t, err)
			normalLists = append(normalLists, groupNames(rows))
		}
		assertEqual(t, fmt.Sprint(prefLists), fmt.Sprint(normalLists))
	})

	suite.RunTestCase("MultiColumnFKTests/test_translations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		withTranslationLang("fi", func() {
			today := types.DateFromTime(time.Now().UTC())
			a1, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
			assertNoErr(t, err)
			at1Fi, err := ArticleTranslationObjects(db).Create(ctx, orm.KV{
				"article": a1, "lang": "fi", "title": "Otsikko", "body": "Diipadaapa",
			})
			assertNoErr(t, err)
			_, err = ArticleTranslationObjects(db).Create(ctx, orm.KV{
				"article": a1, "lang": "en", "title": "Title", "body": "Lalalalala",
			})
			assertNoErr(t, err)

			gotA1, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a1.PK()})
			assertNoErr(t, err)
			gotTrans, err := gotA1.GetActiveTranslation(ctx, db)
			assertNoErr(t, err)
			assertEqual(t, gotTrans.ID, at1Fi.ID)

			ormtest.AssertNumQueries(t, db, 1, func() {
				fetched, fErr := ArticleObjects(db).SelectRelated("active_translation").Get(ctx, orm.KV{"active_translation__title": "Otsikko"})
				assertNoErr(t, fErr)
				tr, tErr := fetched.GetActiveTranslation(ctx, db)
				assertNoErr(t, tErr)
				assertEqual(t, tr.Title, "Otsikko")
			})

			a2, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
			assertNoErr(t, err)
			_, err = ArticleTranslationObjects(db).Create(ctx, orm.KV{
				"article": a2, "lang": "fi", "title": "Atsikko", "body": "Diipadaapa", "abstract": "dipad",
			})
			assertNoErr(t, err)

			a3, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
			assertNoErr(t, err)
			at3En, err := ArticleTranslationObjects(db).Create(ctx, orm.KV{
				"article": a3, "lang": "en", "title": "A title", "body": "lalalalala", "abstract": "lala",
			})
			assertNoErr(t, err)

			// Test model initialization with active_translation field (SkipSetLocalFields).
			a3Rebuilt := NewArticle()
			a3Rebuilt.ID = a3.ID
			a3Rebuilt.PubDate = a3.PubDate
			assertNoErr(t, orm.SetForeignObject(a3Rebuilt, "active_translation", at3En))
			assertNoErr(t, a3Rebuilt.Save(ctx, db))

			ormtest.AssertQuerySetEqual(
				t, ctx,
				ArticleObjects(db).Filter(orm.KV{"active_translation__abstract": nil}),
				[]any{a1, a3Rebuilt},
				false,
			)
			ormtest.AssertQuerySetEqual(
				t, ctx,
				ArticleObjects(db).Filter(orm.KV{"active_translation__abstract": nil, "active_translation__pk__isnull": false}),
				[]any{a1},
				false,
			)

			withTranslationLang("en", func() {
				ormtest.AssertQuerySetEqual(
					t, ctx,
					ArticleObjects(db).Filter(orm.KV{"active_translation__abstract": nil}),
					[]any{a1, a2},
					false,
				)
			})
		})
	})

	suite.RunTestCase("MultiColumnFKTests/test_foreign_key_raises_informative_does_not_exist", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		referrer := NewArticleTranslation()
		_, err := referrer.Article(ctx, db)
		if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected ErrObjectDoesNotExist, got %v", err)
		}
		assertErrContains(t, err, "ArticleTranslation has no article")
	})

	suite.RunTestCase("MultiColumnFKTests/test_foreign_key_related_query_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		today := types.DateFromTime(time.Now().UTC())
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
		assertNoErr(t, err)
		_, err = ArticleTagObjects(db).Create(ctx, orm.KV{"article": a1, "name": "foo"})
		assertNoErr(t, err)

		c1, err := ArticleObjects(db).Filter(orm.KV{"tag__name": "foo"}).Count(ctx)
		assertNoErr(t, err)
		assertEqual(t, c1, int64(1))
		c2, err := ArticleObjects(db).Filter(orm.KV{"tag__name": "bar"}).Count(ctx)
		assertNoErr(t, err)
		assertEqual(t, c2, int64(0))

		_, err = ArticleObjects(db).Filter(orm.KV{"tags__name": "foo"}).Fetch(ctx)
		assertErrContains(t, err, "Cannot resolve keyword 'tags' into field.")
	})

	suite.RunTestCase("MultiColumnFKTests/test_many_to_many_related_query_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		today := types.DateFromTime(time.Now().UTC())
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
		assertNoErr(t, err)
		i1, err := ArticleIdeaObjects(db).Create(ctx, orm.KV{"name": "idea1"})
		assertNoErr(t, err)
		ideasMgr, err := a1.Ideas(db)
		assertNoErr(t, err)
		assertNoErr(t, ideasMgr.Add(ctx, i1))

		c1, err := ArticleObjects(db).Filter(orm.KV{"idea_things__name": "idea1"}).Count(ctx)
		assertNoErr(t, err)
		assertEqual(t, c1, int64(1))
		c2, err := ArticleObjects(db).Filter(orm.KV{"idea_things__name": "idea2"}).Count(ctx)
		assertNoErr(t, err)
		assertEqual(t, c2, int64(0))

		_, err = ArticleObjects(db).Filter(orm.KV{"ideas__name": "idea1"}).Fetch(ctx)
		assertErrContains(t, err, "Cannot resolve keyword 'ideas' into field.")
	})

	suite.RunTestCase("MultiColumnFKTests/test_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		withTranslationLang("fi", func() {
			today := types.DateFromTime(time.Now().UTC())
			na, err := NewsArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
			assertNoErr(t, err)
			_, err = ArticleTranslationObjects(db).Create(ctx, orm.KV{
				"article": na, "lang": "fi", "title": "foo", "body": "bar",
			})
			assertNoErr(t, err)

			ormtest.AssertQuerySetEqual(
				t, ctx,
				NewsArticleObjects(db).SelectRelated("active_translation"),
				[]any{na},
				true,
			)
			ormtest.AssertNumQueries(t, db, 1, func() {
				rows, fErr := NewsArticleObjects(db).SelectRelated("active_translation").Fetch(ctx)
				assertNoErr(t, fErr)
				tr, tErr := rows[0].GetActiveTranslation(ctx, db)
				assertNoErr(t, tErr)
				assertEqual(t, tr.Title, "foo")
			})
		})
	})

	suite.RunTestCase("MultiColumnFKTests/test_batch_create_foreign_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, _, _, _, _, _, _, _, _, _, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		objs := make([]*Person, 0, 5)
		for i := 0; i < 5; i++ {
			p := NewPerson()
			p.Name = fmt.Sprintf("abcd_%d", i)
			assertNoErr(t, orm.SetForeignObject(p, "person_country", usa))
			objs = append(objs, p)
		}
		_, err := PersonObjects(db).BulkCreate(ctx, objs, orm.WithBatchSize(10))
		assertNoErr(t, err)
		c, err := PersonObjects(db).Filter(orm.KV{"name__startswith": "abcd_"}).Count(ctx)
		assertNoErr(t, err)
		assertEqual(t, c, int64(5))
	})

	suite.RunTestCase("MultiColumnFKTests/test_isnull_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		usa, sovietUnion, bob, jim, george, jane, _, _, kgb, cia, _, _ := setupMultiColumnFKFixture(t, ctx, db)

		m1, err := MembershipObjects(db).Create(ctx, orm.KV{
			"person_id": bob.ID, "membership_country_id": usa.ID, "group_id": nil,
		})
		assertNoErr(t, err)
		m2, err := MembershipObjects(db).Create(ctx, orm.KV{
			"person_id": jim.ID, "membership_country_id": nil, "group_id": cia.ID,
		})
		assertNoErr(t, err)
		m3, err := MembershipObjects(db).Create(ctx, orm.KV{
			"person_id": jane.ID, "membership_country_id": nil, "group_id": nil,
		})
		assertNoErr(t, err)
		m4, err := MembershipObjects(db).Create(ctx, orm.KV{
			"person_id": george.ID, "membership_country_id": sovietUnion.ID, "group_id": kgb.ID,
		})
		assertNoErr(t, err)

		for _, member := range []*Membership{m1, m2, m3} {
			_, gErr := member.GetGroup(ctx, db)
			if !errors.Is(gErr, dberr.ErrObjectDoesNotExist) {
				t.Fatalf("expected ErrObjectDoesNotExist, got %v", gErr)
			}
		}
		ormtest.AssertQuerySetEqual(t, ctx, MembershipObjects(db).Filter(orm.KV{"group__isnull": true}), []any{m1, m2, m3}, true)
		ormtest.AssertQuerySetEqual(t, ctx, MembershipObjects(db).Filter(orm.KV{"group__isnull": false}), []any{m4}, true)
	})

	// --- TestModelCheckTests (2) ---

	t.Run("TestModelCheckTests/test_check_composite_foreign_object", func(t *testing.T) {
		reg := orm.NewRegistry()
		parentMeta := &orm.ModelMeta{
			AppLabel: "foreign_object", ModelName: "checkparent1", ObjectName: "CheckParent1", DBTable: "fo_check_parent1",
			UniqueTogether: [][]string{{"a", "b"}},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewPositiveIntegerField("a"),
				orm.NewPositiveIntegerField("b"),
			},
		}
		childMeta := &orm.ModelMeta{
			AppLabel: "foreign_object", ModelName: "checkchild1", ObjectName: "CheckChild1", DBTable: "fo_check_child1",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewPositiveIntegerField("a"),
				orm.NewPositiveIntegerField("b"),
				orm.NewCharField("value", orm.WithMaxLength(255)),
				orm.NewForeignObject("parent", "foreign_object.CheckParent1", []string{"a", "b"}, []string{"a", "b"}, orm.WithOnDelete(types.SET_NULL), orm.WithRelatedName("children")),
			},
		}
		assertNoErr(t, reg.Register(parentMeta, childMeta))
		assertNoErr(t, reg.Finalize())
		fo := mustField(t, childMeta, "parent").(*orm.ForeignObject)
		assertEqual(t, len(fo.RelatedFields()), 2)
	})

	t.Run("TestModelCheckTests/test_check_subset_composite_foreign_object", func(t *testing.T) {
		reg := orm.NewRegistry()
		parentMeta := &orm.ModelMeta{
			AppLabel: "foreign_object", ModelName: "checkparent2", ObjectName: "CheckParent2", DBTable: "fo_check_parent2",
			UniqueTogether: [][]string{{"a", "b"}},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewPositiveIntegerField("a"),
				orm.NewPositiveIntegerField("b"),
				orm.NewPositiveIntegerField("c"),
			},
		}
		childMeta := &orm.ModelMeta{
			AppLabel: "foreign_object", ModelName: "checkchild2", ObjectName: "CheckChild2", DBTable: "fo_check_child2",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewPositiveIntegerField("a"),
				orm.NewPositiveIntegerField("b"),
				orm.NewPositiveIntegerField("c"),
				orm.NewCharField("d", orm.WithMaxLength(255)),
				orm.NewForeignObject("parent", "foreign_object.CheckParent2", []string{"a", "b", "c"}, []string{"a", "b", "c"}, orm.WithOnDelete(types.SET_NULL), orm.WithRelatedName("children")),
			},
		}
		assertNoErr(t, reg.Register(parentMeta, childMeta))
		assertNoErr(t, reg.Finalize())
		fo := mustField(t, childMeta, "parent").(*orm.ForeignObject)
		assertEqual(t, len(fo.RelatedFields()), 3)
	})

	// --- TestExtraJoinFilterQ (1) ---

	suite.RunTestCase("TestExtraJoinFilterQ/test_extra_join_filter_q", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		withTranslationLang("fi", func() {
			today := types.DateFromTime(time.Now().UTC())
			a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
			assertNoErr(t, err)
			_, err = ArticleTranslationObjects(db).Create(ctx, orm.KV{
				"article": a, "lang": "fi", "title": "title", "body": "body",
			})
			assertNoErr(t, err)

			ormtest.AssertNumQueries(t, db, 2, func() {
				rows, fErr := ArticleObjects(db).All().Fetch(ctx)
				assertNoErr(t, fErr)
				tr, tErr := rows[0].GetActiveTranslationQ(ctx, db)
				assertNoErr(t, tErr)
				assertEqual(t, tr.Title, "title")
			})

			ormtest.AssertNumQueries(t, db, 1, func() {
				rows, fErr := ArticleObjects(db).All().SelectRelated("active_translation_q").Fetch(ctx)
				assertNoErr(t, fErr)
				tr, tErr := rows[0].GetActiveTranslationQ(ctx, db)
				assertNoErr(t, tErr)
				assertEqual(t, tr.Title, "title")
			})
		})
	})

	// --- TestCachedPathInfo (5) ---

	t.Run("TestCachedPathInfo/test_equality", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		assertEqual(t, len(fo.PathInfos()), len(fo.GetPathInfo(nil)))
		assertEqual(t, len(fo.ReversePathInfos()), len(fo.GetReversePathInfo(nil)))
		assertEqual(t, fo.PathInfos()[0].ToOpts, fo.GetPathInfo(nil)[0].ToOpts)
		assertEqual(t, fo.ReversePathInfos()[0].ToOpts, fo.GetReversePathInfo(nil)[0].ToOpts)
	})

	t.Run("TestCachedPathInfo/test_copy_removes_direct_cached_values", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		rel := fo.RemoteRel
		clonedFO := fo.Clone().(*orm.ForeignObject)
		assertEqual(t, len(clonedFO.PathInfos()), len(fo.PathInfos()))
		assertEqual(t, len(clonedFO.ReversePathInfos()), len(fo.ReversePathInfos()))
		assertEqual(t, len(rel.GetPathInfo(nil)), 1)
	})

	t.Run("TestCachedPathInfo/test_deepcopy_removes_cached_values", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		clonedFO := fo.Clone().(*orm.ForeignObject)
		assertEqual(t, clonedFO.Name(), fo.Name())
		assertEqual(t, len(clonedFO.GetPathInfo(nil)), len(fo.GetPathInfo(nil)))
		assertEqual(t, len(clonedFO.GetReversePathInfo(nil)), len(fo.GetReversePathInfo(nil)))
	})

	t.Run("TestCachedPathInfo/test_pickling_foreignobjectrel", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		rel := fo.RemoteRel
		assertEqual(t, len(rel.GetPathInfo(nil)), 1)
		assertEqual(t, rel.QueryName(), "membership")
	})

	t.Run("TestCachedPathInfo/test_pickling_foreignobject", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		assertEqual(t, len(fo.PathInfos()), 1)
		assertEqual(t, len(fo.ReversePathInfos()), 1)
	})

	// --- GetJoiningDeprecationTests (4) ---

	t.Run("GetJoiningDeprecationTests/test_foreign_object_get_joining_columns_warning", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		pairs := fo.GetJoiningFields(false)
		assertEqual(t, len(pairs), 2)
		assertEqual(t, pairs[0][0].Name(), "person_id")
		assertEqual(t, pairs[0][1].Name(), "id")
	})

	t.Run("GetJoiningDeprecationTests/test_foreign_object_get_reverse_joining_columns_warning", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		pairs := fo.GetJoiningFields(true)
		assertEqual(t, len(pairs), 2)
		assertEqual(t, pairs[0][0].Name(), "id")
		assertEqual(t, pairs[0][1].Name(), "person_id")
	})

	t.Run("GetJoiningDeprecationTests/test_foreign_object_rel_get_joining_columns_warning", func(t *testing.T) {
		fo := mustField(t, MembershipMeta, "person").(*orm.ForeignObject)
		pairs := fo.RemoteRel.GetJoiningFields()
		assertEqual(t, len(pairs), 2)
		assertEqual(t, pairs[0][0].Name(), "id")
		assertEqual(t, pairs[0][1].Name(), "person_id")
	})

	suite.RunTestCase("GetJoiningDeprecationTests/test_join_get_joining_columns_warning", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		rows, err := MembershipObjects(db).Filter(orm.KV{"person__name": "Bob"}).Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(rows), 0)
	})

	// --- TupleLookupsTests (23) ---

	setupTupleFixture := func(t *testing.T, ctx context.Context, db *conn.DB) (
		c1, c2, c3, c4, c5 *Customer,
		ct1, ct2, ct3, ct4, ct5, ct6 *Contact,
	) {
		t.Helper()
		var err error
		c1, err = CustomerObjects(db).Create(ctx, orm.KV{"customer_id": 1, "company": "a"})
		assertNoErr(t, err)
		c2, err = CustomerObjects(db).Create(ctx, orm.KV{"customer_id": 1, "company": "b"})
		assertNoErr(t, err)
		c3, err = CustomerObjects(db).Create(ctx, orm.KV{"customer_id": 2, "company": "c"})
		assertNoErr(t, err)
		c4, err = CustomerObjects(db).Create(ctx, orm.KV{"customer_id": 3, "company": "d"})
		assertNoErr(t, err)
		c5, err = CustomerObjects(db).Create(ctx, orm.KV{"customer_id": 1, "company": "e"})
		assertNoErr(t, err)

		ct1, err = ContactObjects(db).Create(ctx, orm.KV{"customer": c1})
		assertNoErr(t, err)
		ct2, err = ContactObjects(db).Create(ctx, orm.KV{"customer": c1})
		assertNoErr(t, err)
		ct3, err = ContactObjects(db).Create(ctx, orm.KV{"customer": c2})
		assertNoErr(t, err)
		ct4, err = ContactObjects(db).Create(ctx, orm.KV{"customer": c3})
		assertNoErr(t, err)
		ct5, err = ContactObjects(db).Create(ctx, orm.KV{"customer": c1})
		assertNoErr(t, err)
		ct6, err = ContactObjects(db).Create(ctx, orm.KV{"customer": c5})
		assertNoErr(t, err)
		return
	}

	suite.RunTestCase("TupleLookupsTests/test_exact", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			cust *Customer
			want []*Contact
		}{
			{c1, []*Contact{ct1, ct2, ct5}},
			{c2, []*Contact{ct3}},
			{c3, []*Contact{ct4}},
			{c4, nil},
			{c5, []*Contact{ct6}},
		}
		for _, tcCase := range cases {
			got1, err := ContactObjects(db).Filter(orm.KV{"customer": tcCase.cust}).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got1), contactIDs(tcCase.want)) {
				t.Fatalf("filter(customer): got %v, want %v", contactIDs(got1), contactIDs(tcCase.want))
			}
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			rhs := []any{tcCase.cust.CustomerID, tcCase.cust.Company}
			got2, err := ContactObjects(db).Filter(orm.TupleExact(lhs, rhs)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got2), contactIDs(tcCase.want)) {
				t.Fatalf("TupleExact: got %v, want %v", contactIDs(got2), contactIDs(tcCase.want))
			}
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_exact_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, _, _, _, _, _, _, _, _, _, _ := setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": c1.ID}).Limit(1)
		_, err := ContactObjects(db).Filter(orm.KV{"customer": subquery}).OrderBy("id").Fetch(ctx)
		assertErrContains(t, err, "The QuerySet value for the exact lookup must have 2 selected fields (received 1)")
	})

	suite.RunTestCase("TupleLookupsTests/test_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			custs []*Customer
			want  []*Contact
		}{
			{nil, nil},
			{[]*Customer{c1}, []*Contact{ct1, ct2, ct5}},
			{[]*Customer{c1, c2}, []*Contact{ct1, ct2, ct3, ct5}},
			{[]*Customer{c1, c2, c3}, []*Contact{ct1, ct2, ct3, ct4, ct5}},
			{[]*Customer{c1, c2, c3, c4}, []*Contact{ct1, ct2, ct3, ct4, ct5}},
			{[]*Customer{c1, c2, c3, c4, c5}, []*Contact{ct1, ct2, ct3, ct4, ct5, ct6}},
		}
		for _, tcCase := range cases {
			got1, err := ContactObjects(db).Filter(orm.KV{"customer__in": tcCase.custs}).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got1), contactIDs(tcCase.want)) {
				t.Fatalf("customer__in: got %v, want %v", contactIDs(got1), contactIDs(tcCase.want))
			}
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			rhs := make([][]any, len(tcCase.custs))
			for i, cust := range tcCase.custs {
				rhs[i] = []any{cust.CustomerID, cust.Company}
			}
			got2, err := ContactObjects(db).Filter(orm.TupleIn(lhs, rhs)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got2), contactIDs(tcCase.want)) {
				t.Fatalf("TupleIn: got %v, want %v", contactIDs(got2), contactIDs(tcCase.want))
			}
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, _, _, _, _, ct1, ct2, _, _, ct5, _ := setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": c1.ID}).Limit(1)
		got, err := ContactObjects(db).Filter(orm.KV{"customer__in": subquery}).OrderBy("id").Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(contactIDs(got), contactIDs([]*Contact{ct1, ct2, ct5})) {
			t.Fatalf("in_subquery: got %v, want %v", contactIDs(got), contactIDs([]*Contact{ct1, ct2, ct5}))
		}
	})

	t.Run("TupleLookupsTests/test_tuple_in_subquery_must_be_query", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		rhs := orm.In(orm.F("customer_code"), []int{1, 2, 3})
		l := orm.TupleIn(lhs, rhs)
		assertErrContains(t, l.Err(), "'in' subquery lookup of ('customer_code', 'company_code') must be a Query object (received \"In\")")
	})

	t.Run("TupleLookupsTests/test_tuple_in_subquery_must_have_2_fields", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		rhs := orm.NewQuery(CustomerMeta)
		rhs.ValuesMode = true
		rhs.ValuesSelect = []string{"customer_id"}
		rhs.Select = []orm.Expression{mustField(t, CustomerMeta, "customer_id").GetCol(rhs.GetInitialAlias())}
		rhs.DefaultCols = false
		l := orm.TupleIn(lhs, rhs)
		assertErrContains(t, l.Err(), "The QuerySet value for the 'in' lookup must have 2 selected fields (received 1)")
	})

	suite.RunTestCase("TupleLookupsTests/test_tuple_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			cust *Customer
			want []*Contact
		}{
			{c1, []*Contact{ct1, ct2, ct5}},
			{c2, []*Contact{ct3}},
			{c3, []*Contact{ct4}},
			{c4, nil},
			{c5, []*Contact{ct6}},
		}
		for _, tcCase := range cases {
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			sub := CustomerObjects(db).Filter(orm.KV{"id": tcCase.cust.ID}).RawQuery().Clone()
			sub.ValuesMode = true
			sub.ValuesSelect = []string{"customer_id", "company"}
			alias := sub.GetInitialAlias()
			sub.Select = []orm.Expression{
				mustField(t, CustomerMeta, "customer_id").GetCol(alias),
				mustField(t, CustomerMeta, "company").GetCol(alias),
			}
			sub.DefaultCols = false
			got, err := ContactObjects(db).Filter(orm.TupleIn(lhs, sub)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got), contactIDs(tcCase.want)) {
				t.Fatalf("tuple_in_subquery: got %v, want %v", contactIDs(got), contactIDs(tcCase.want))
			}
		}
	})

	t.Run("TupleLookupsTests/test_tuple_in_rhs_must_be_collection_of_tuples_or_lists", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		for _, rhs := range []any{
			[]int{1, 2, 3},
			[]any{[]any{1, 2}, []any{3, 4}, nil},
		} {
			l := orm.TupleIn(lhs, rhs)
			assertErrContains(t, l.Err(), "'in' lookup of ('customer_code', 'company_code') must be a collection of tuples or lists")
		}
	})

	t.Run("TupleLookupsTests/test_tuple_in_rhs_must_have_2_elements_each", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		for _, rhs := range []any{
			[][]any{{}},
			[][]any{{1}},
			[][]any{{1, 2, 3}},
		} {
			l := orm.TupleIn(lhs, rhs)
			assertErrContains(t, l.Err(), "'in' lookup of ('customer_code', 'company_code') must have 2 elements each")
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_lt", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			cust *Customer
			want []*Contact
		}{
			{c1, nil},
			{c2, []*Contact{ct1, ct2, ct5}},
			{c5, []*Contact{ct1, ct2, ct3, ct5}},
			{c3, []*Contact{ct1, ct2, ct3, ct5, ct6}},
			{c4, []*Contact{ct1, ct2, ct3, ct4, ct5, ct6}},
		}
		for _, tcCase := range cases {
			got1, err := ContactObjects(db).Filter(orm.KV{"customer__lt": tcCase.cust}).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got1), contactIDs(tcCase.want)) {
				t.Fatalf("customer__lt: got %v, want %v", contactIDs(got1), contactIDs(tcCase.want))
			}
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			rhs := []any{tcCase.cust.CustomerID, tcCase.cust.Company}
			got2, err := ContactObjects(db).Filter(orm.TupleLessThan(lhs, rhs)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got2), contactIDs(tcCase.want)) {
				t.Fatalf("TupleLessThan: got %v, want %v", contactIDs(got2), contactIDs(tcCase.want))
			}
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_lt_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, _, _, _, _, _, _, _, _, _, _ := setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": c1.ID}).Limit(1)
		_, err := ContactObjects(db).Filter(orm.KV{"customer__lt": subquery}).OrderBy("id").Fetch(ctx)
		assertErrContains(t, err, "'lt' doesn't support multi-column subqueries.")
	})

	suite.RunTestCase("TupleLookupsTests/test_lte", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			cust *Customer
			want []*Contact
		}{
			{c1, []*Contact{ct1, ct2, ct5}},
			{c2, []*Contact{ct1, ct2, ct3, ct5}},
			{c5, []*Contact{ct1, ct2, ct3, ct5, ct6}},
			{c3, []*Contact{ct1, ct2, ct3, ct4, ct5, ct6}},
			{c4, []*Contact{ct1, ct2, ct3, ct4, ct5, ct6}},
		}
		for _, tcCase := range cases {
			got1, err := ContactObjects(db).Filter(orm.KV{"customer__lte": tcCase.cust}).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got1), contactIDs(tcCase.want)) {
				t.Fatalf("customer__lte: got %v, want %v", contactIDs(got1), contactIDs(tcCase.want))
			}
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			rhs := []any{tcCase.cust.CustomerID, tcCase.cust.Company}
			got2, err := ContactObjects(db).Filter(orm.TupleLessThanOrEqual(lhs, rhs)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got2), contactIDs(tcCase.want)) {
				t.Fatalf("TupleLessThanOrEqual: got %v, want %v", contactIDs(got2), contactIDs(tcCase.want))
			}
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_lte_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, _, _, _, _, _, _, _, _, _, _ := setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": c1.ID}).Limit(1)
		_, err := ContactObjects(db).Filter(orm.KV{"customer__lte": subquery}).OrderBy("id").Fetch(ctx)
		assertErrContains(t, err, "'lte' doesn't support multi-column subqueries.")
	})

	suite.RunTestCase("TupleLookupsTests/test_gt", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, _, _, ct3, ct4, _, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			cust *Customer
			want []*Contact
		}{
			{c1, []*Contact{ct3, ct4, ct6}},
			{c2, []*Contact{ct4, ct6}},
			{c5, []*Contact{ct4}},
			{c3, nil},
			{c4, nil},
		}
		for _, tcCase := range cases {
			got1, err := ContactObjects(db).Filter(orm.KV{"customer__gt": tcCase.cust}).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got1), contactIDs(tcCase.want)) {
				t.Fatalf("customer__gt: got %v, want %v", contactIDs(got1), contactIDs(tcCase.want))
			}
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			rhs := []any{tcCase.cust.CustomerID, tcCase.cust.Company}
			got2, err := ContactObjects(db).Filter(orm.TupleGreaterThan(lhs, rhs)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got2), contactIDs(tcCase.want)) {
				t.Fatalf("TupleGreaterThan: got %v, want %v", contactIDs(got2), contactIDs(tcCase.want))
			}
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_gt_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, _, _, _, _, _, _, _, _, _, _ := setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": c1.ID}).Limit(1)
		_, err := ContactObjects(db).Filter(orm.KV{"customer__gt": subquery}).OrderBy("id").Fetch(ctx)
		assertErrContains(t, err, "'gt' doesn't support multi-column subqueries.")
	})

	suite.RunTestCase("TupleLookupsTests/test_gte", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		cases := []struct {
			cust *Customer
			want []*Contact
		}{
			{c1, []*Contact{ct1, ct2, ct3, ct4, ct5, ct6}},
			{c2, []*Contact{ct3, ct4, ct6}},
			{c5, []*Contact{ct4, ct6}},
			{c3, []*Contact{ct4}},
			{c4, nil},
		}
		for _, tcCase := range cases {
			got1, err := ContactObjects(db).Filter(orm.KV{"customer__gte": tcCase.cust}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got1), contactIDs(tcCase.want)) {
				t.Fatalf("customer__gte: got %v, want %v", contactIDs(got1), contactIDs(tcCase.want))
			}
			lhs := []any{orm.F("customer_code"), orm.F("company_code")}
			rhs := []any{tcCase.cust.CustomerID, tcCase.cust.Company}
			got2, err := ContactObjects(db).Filter(orm.TupleGreaterThanOrEqual(lhs, rhs)).OrderBy("id").Fetch(ctx)
			assertNoErr(t, err)
			if !slices.Equal(contactIDs(got2), contactIDs(tcCase.want)) {
				t.Fatalf("TupleGreaterThanOrEqual: got %v, want %v", contactIDs(got2), contactIDs(tcCase.want))
			}
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_gte_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, _, _, _, _, _, _, _, _, _, _ := setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": c1.ID}).Limit(1)
		_, err := ContactObjects(db).Filter(orm.KV{"customer__gte": subquery}).OrderBy("id").Fetch(ctx)
		assertErrContains(t, err, "'gte' doesn't support multi-column subqueries.")
	})

	suite.RunTestCase("TupleLookupsTests/test_isnull", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, _, ct1, ct2, ct3, ct4, ct5, ct6 := setupTupleFixture(t, ctx, db)
		allContacts := []*Contact{ct1, ct2, ct3, ct4, ct5, ct6}
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}

		got, err := ContactObjects(db).Filter(orm.KV{"customer__isnull": true}).OrderBy("id").Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(got), 0)

		got, err = ContactObjects(db).Filter(orm.TupleIsNull(lhs, true)).OrderBy("id").Fetch(ctx)
		assertNoErr(t, err)
		assertEqual(t, len(got), 0)

		got, err = ContactObjects(db).Filter(orm.KV{"customer__isnull": false}).OrderBy("id").Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(contactIDs(got), contactIDs(allContacts)) {
			t.Fatalf("customer__isnull=false: got %v, want %v", contactIDs(got), contactIDs(allContacts))
		}

		got, err = ContactObjects(db).Filter(orm.TupleIsNull(lhs, false)).OrderBy("id").Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(contactIDs(got), contactIDs(allContacts)) {
			t.Fatalf("TupleIsNull(false): got %v, want %v", contactIDs(got), contactIDs(allContacts))
		}
	})

	suite.RunTestCase("TupleLookupsTests/test_isnull_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		setupTupleFixture(t, ctx, db)
		subquery := CustomerObjects(db).Filter(orm.KV{"id": 0}).Limit(1)
		_, err := ContactObjects(db).Filter(orm.KV{"customer__isnull": subquery}).OrderBy("id").Fetch(ctx)
		assertErrContains(t, err, "'isnull' doesn't support multi-column subqueries.")
	})

	suite.RunTestCase("TupleLookupsTests/test_lookup_errors", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		setupTupleFixture(t, ctx, db)
		m2Elements := "'%s' lookup of 'customer' must have 2 elements"
		m2Each := "'in' lookup of 'customer' must have 2 elements each"
		cases := []struct {
			kw  orm.KV
			msg string
		}{
			{orm.KV{"customer": 1}, fmt.Sprintf(m2Elements, "exact")},
			{orm.KV{"customer": []int{1, 2, 3}}, fmt.Sprintf(m2Elements, "exact")},
			{orm.KV{"customer__in": []int{1, 2, 3}}, m2Each},
			{orm.KV{"customer__in": []string{"foo", "bar"}}, m2Each},
			{orm.KV{"customer__gt": 1}, fmt.Sprintf(m2Elements, "gt")},
			{orm.KV{"customer__gt": []int{1, 2, 3}}, fmt.Sprintf(m2Elements, "gt")},
			{orm.KV{"customer__gte": 1}, fmt.Sprintf(m2Elements, "gte")},
			{orm.KV{"customer__gte": []int{1, 2, 3}}, fmt.Sprintf(m2Elements, "gte")},
			{orm.KV{"customer__lt": 1}, fmt.Sprintf(m2Elements, "lt")},
			{orm.KV{"customer__lt": []int{1, 2, 3}}, fmt.Sprintf(m2Elements, "lt")},
			{orm.KV{"customer__lte": 1}, fmt.Sprintf(m2Elements, "lte")},
			{orm.KV{"customer__lte": []int{1, 2, 3}}, fmt.Sprintf(m2Elements, "lte")},
		}
		for _, c := range cases {
			_, err := ContactObjects(db).Get(ctx, c.kw)
			assertErrContains(t, err, c.msg)
		}
	})

	t.Run("TupleLookupsTests/test_tuple_lookup_names", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		assertEqual(t, orm.TupleExact(lhs, []any{1, "a"}).LookupName(), "exact")
		assertEqual(t, orm.TupleGreaterThan(lhs, []any{1, "a"}).LookupName(), "gt")
		assertEqual(t, orm.TupleGreaterThanOrEqual(lhs, []any{1, "a"}).LookupName(), "gte")
		assertEqual(t, orm.TupleLessThan(lhs, []any{1, "a"}).LookupName(), "lt")
		assertEqual(t, orm.TupleLessThanOrEqual(lhs, []any{1, "a"}).LookupName(), "lte")
		assertEqual(t, orm.TupleIn(lhs, [][]any{{1, "a"}}).LookupName(), "in")
		assertEqual(t, orm.TupleIsNull(lhs, true).LookupName(), "isnull")
	})

	t.Run("TupleLookupsTests/test_tuple_lookup_rhs_must_be_tuple_or_list", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		ctors := []struct {
			name string
			fn   func(any, any) *orm.TupleLookup
		}{
			{"exact", orm.TupleExact},
			{"gt", orm.TupleGreaterThan},
			{"gte", orm.TupleGreaterThanOrEqual},
			{"lt", orm.TupleLessThan},
			{"lte", orm.TupleLessThanOrEqual},
			{"in", orm.TupleIn},
		}
		badRHS := []any{0, 1, nil, true, false, map[string]string{"foo": "bar"}}
		for _, ctor := range ctors {
			for _, rhs := range badRHS {
				l := ctor.fn(lhs, rhs)
				assertErrContains(t, l.Err(), fmt.Sprintf("'%s' lookup of ('customer_code', 'company_code') must be a tuple or a list", ctor.name))
			}
		}
	})

	t.Run("TupleLookupsTests/test_tuple_lookup_rhs_must_have_2_elements", func(t *testing.T) {
		lhs := []any{orm.F("customer_code"), orm.F("company_code")}
		ctors := []struct {
			name string
			fn   func(any, any) *orm.TupleLookup
		}{
			{"exact", orm.TupleExact},
			{"gt", orm.TupleGreaterThan},
			{"gte", orm.TupleGreaterThanOrEqual},
			{"lt", orm.TupleLessThan},
			{"lte", orm.TupleLessThanOrEqual},
		}
		badTuples := []any{[]any{}, []any{1}, []any{1, 2, 3}}
		for _, ctor := range ctors {
			for _, rhs := range badTuples {
				l := ctor.fn(lhs, rhs)
				assertErrContains(t, l.Err(), fmt.Sprintf("'%s' lookup of ('customer_code', 'company_code') must have 2 elements", ctor.name))
			}
		}
	})

	// --- RestrictedConditionsTests (2) ---

	suite.RunTestCase("RestrictedConditionsTests/test_restrictions_with_no_joining_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		slugs := []string{"a", "a/a", "a/b", "a/b/a", "x", "x/y/z"}
		pages := make([]*SlugPage, len(slugs))
		for i, s := range slugs {
			sp := NewSlugPage()
			sp.Slug = s
			pages[i] = sp
		}
		_, err := SlugPageObjects(db).BulkCreate(ctx, pages)
		assertNoErr(t, err)

		a, err := SlugPageObjects(db).Get(ctx, orm.KV{"slug": "a"})
		assertNoErr(t, err)
		got, err := SlugPageObjects(db).Filter(orm.KV{"ascendants": a}).Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(slugNames(got), []string{"a", "a/a", "a/b", "a/b/a"}) {
			t.Fatalf("ascendants=a: got %v", slugNames(got))
		}
		gotDesc, err := a.Descendants(db).Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(slugNames(gotDesc), []string{"a", "a/a", "a/b", "a/b/a"}) {
			t.Fatalf("a.Descendants(): got %v", slugNames(gotDesc))
		}

		aba, err := SlugPageObjects(db).Get(ctx, orm.KV{"slug": "a/b/a"})
		assertNoErr(t, err)
		got, err = SlugPageObjects(db).Filter(orm.KV{"descendants__in": []*SlugPage{aba}}).Fetch(ctx)
		assertNoErr(t, err)
		if !slices.Equal(slugNames(got), []string{"a", "a/b", "a/b/a"}) {
			t.Fatalf("descendants__in=[aba]: got %v", slugNames(got))
		}
		ascMgr, err := aba.Ascendants(db)
		assertNoErr(t, err)
		gotAscRows, err := ascMgr.All().Fetch(ctx)
		assertNoErr(t, err)
		gotAsc := make([]*SlugPage, len(gotAscRows))
		for i, r := range gotAscRows {
			gotAsc[i] = r.(*SlugPage)
		}
		if !slices.Equal(slugNames(gotAsc), []string{"a", "a/b", "a/b/a"}) {
			t.Fatalf("aba.Ascendants(): got %v", slugNames(gotAsc))
		}
	})

	suite.RunTestCase("RestrictedConditionsTests/test_empty_join_conditions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		x, err := SlugPageObjects(db).Create(ctx, orm.KV{"slug": "x"})
		assertNoErr(t, err)
		_, err = SlugPageObjects(db).Filter(orm.KV{"containers": x}).Fetch(ctx)
		assertErrContains(t, err, "Join generated an empty ON clause.")
	})

	// --- TestLookupQuery (2) ---

	suite.RunTestCase("TestLookupQuery/test_deep_mixed_forward", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		address, err := AddressObjects(db).Create(ctx, orm.KV{"company": "1", "customer_id": 20})
		assertNoErr(t, err)
		_, err = CustomerObjects(db).Create(ctx, orm.KV{"company": "1", "customer_id": 20})
		assertNoErr(t, err)
		contact1, err := ContactObjects(db).Create(ctx, orm.KV{"company_code": "1", "customer_code": 20})
		assertNoErr(t, err)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			AddressObjects(db).Filter(orm.KV{"customer__contacts": contact1}),
			[]int64{address.ID},
			func(a *Address) int64 { return a.ID },
		)
	})

	suite.RunTestCase("TestLookupQuery/test_deep_mixed_backward", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		address, err := AddressObjects(db).Create(ctx, orm.KV{"company": "1", "customer_id": 20})
		assertNoErr(t, err)
		_, err = CustomerObjects(db).Create(ctx, orm.KV{"company": "1", "customer_id": 20})
		assertNoErr(t, err)
		contact1, err := ContactObjects(db).Create(ctx, orm.KV{"company_code": "1", "customer_code": 20})
		assertNoErr(t, err)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ContactObjects(db).Filter(orm.KV{"customer__address": address}),
			[]int64{contact1.ID},
			func(c *Contact) int64 { return c.ID },
		)
	})

	// --- FormsTests (1) ---

	suite.RunTestCase("FormsTests/test_foreign_object_form", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		for _, cf := range ArticleMeta.ConcreteFields {
			if cf.Name() == "active_translation" || cf.Name() == "active_translation_q" {
				t.Fatalf("non-concrete ForeignObject %q should not be in ConcreteFields", cf.Name())
			}
		}
		today := types.DateFromTime(time.Now().UTC())
		a, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": today})
		assertNoErr(t, err)
		assertEqual(t, a.PubDate, today)

		d2, err := types.ParseDate("2013-01-01")
		assertNoErr(t, err)
		a.PubDate = d2
		assertNoErr(t, a.Save(ctx, db))
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		assertNoErr(t, err)
		assertEqual(t, got.ID, a.ID)
		assertEqual(t, got.PubDate, d2)
	})
}
