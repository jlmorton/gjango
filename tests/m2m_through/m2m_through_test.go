package m2m_through

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func personName(m orm.Model) string {
	switch v := m.(type) {
	case *Person:
		return v.Name
	case *PersonSelfRefM2M:
		return v.Name
	case *Employee:
		return v.Name
	default:
		return ""
	}
}

func groupName(m orm.Model) string {
	return m.(*Group).Name
}

// TestM2mThroughTests ports Django's M2mThroughTests (42 tests).
func TestM2mThroughTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	bob, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
	ormtest.AssertNoError(t, err)
	jim, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Jim"})
	ormtest.AssertNoError(t, err)
	jane, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Jane"})
	ormtest.AssertNoError(t, err)
	rock, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Rock"})
	ormtest.AssertNoError(t, err)
	roll, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Roll"})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("M2mThroughTests/test_reverse_inherited_m2m_with_through_fields_list_hashable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reverseAny, err := PersonMeta.GetAnyField("events_invited")
		ormtest.AssertNoError(t, err)
		reverseM2M := reverseAny.(*orm.ManyToManyRel)
		if reverseM2M.FieldRel.ThroughFields != [2]string{"event", "invitee"} {
			t.Fatalf("unexpected through_fields: %v", reverseM2M.FieldRel.ThroughFields)
		}

		inheritedAny, err := PersonChildMeta.GetAnyField("events_invited")
		ormtest.AssertNoError(t, err)
		inheritedM2M := inheritedAny.(*orm.ManyToManyRel)
		if inheritedM2M.FieldRel.ThroughFields != [2]string{"event", "invitee"} {
			t.Fatalf("unexpected inherited through_fields: %v", inheritedM2M.FieldRel.ThroughFields)
		}
		if reverseM2M != inheritedM2M {
			t.Fatalf("expected identical ManyToManyRel descriptor")
		}
	})

	tc.RunCtx("M2mThroughTests/test_retrieve_intermediate_items", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)

		members, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, members.All(), []string{"Jane", "Jim"}, personName)
	})

	tc.RunCtx("M2mThroughTests/test_get_on_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)

		m, err := MembershipObjects(db).Get(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)
		p, err := m.Person(ctx, db)
		ormtest.AssertNoError(t, err)
		g, err := m.Group(ctx, db)
		ormtest.AssertNoError(t, err)
		repr := fmt.Sprintf("<Membership: %s is a member of %s>", p.Name, g.Name)
		if repr != "<Membership: Jane is a member of Rock>" {
			t.Fatalf("unexpected repr: %s", repr)
		}
	})

	tc.RunCtx("M2mThroughTests/test_filter_on_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		m1, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		m2, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)

		qs := MembershipObjects(db).Filter(orm.KV{"group": rock})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{m1, m2})
	})

	tc.RunCtx("M2mThroughTests/test_add_on_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rockMembers.Add(ctx, bob, orm.WithThroughDefaults(orm.KV{"invite_reason": "He is good."})))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{bob})

		rockMships, err := rock.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		ms, err := rockMships.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if ms.(*Membership).InviteReason.V != "He is good." {
			t.Fatalf("expected 'He is good.', got %v", ms.(*Membership).InviteReason)
		}
	})

	tc.RunCtx("M2mThroughTests/test_add_on_m2m_with_intermediate_model_callable_through_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		calls := 0
		inviteReasonCallable := func() any {
			calls++
			return fmt.Sprintf("They were good at %d %s", calls, time.Now().UTC().Format(time.RFC3339Nano))
		}

		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rockMembers.Add(ctx, bob, jane, orm.WithThroughDefaults(orm.KV{"invite_reason": inviteReasonCallable})))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{bob, jane})

		rockMships, err := rock.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		cnt, err := rockMships.Filter(orm.KV{"invite_reason__startswith": "They were good at "}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
		if calls != 1 {
			t.Fatalf("expected callable called once, got %d", calls)
		}

		bobMships, err := bob.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		bobM, err := bobMships.All().Get(ctx)
		ormtest.AssertNoError(t, err)

		janeMships, err := jane.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		janeM, err := janeMships.All().Get(ctx)
		ormtest.AssertNoError(t, err)

		if bobM.(*Membership).InviteReason != janeM.(*Membership).InviteReason {
			t.Fatalf("expected identical invite_reason, got %v vs %v", bobM.(*Membership).InviteReason, janeM.(*Membership).InviteReason)
		}
	})

	tc.RunCtx("M2mThroughTests/test_set_on_m2m_with_intermediate_model_callable_through_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rockMembers.Set(ctx, []any{bob, jane}, orm.WithSetThroughDefaults(orm.KV{
			"invite_reason": func() any { return "Why not?" },
		})))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{bob, jane})

		rockMships, err := rock.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		cnt, err := rockMships.Filter(orm.KV{"invite_reason__startswith": "Why not?"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
	})

	tc.RunCtx("M2mThroughTests/test_add_on_m2m_with_intermediate_model_value_required", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ndnn.Add(ctx, jim, orm.WithThroughDefaults(orm.KV{"nodefaultnonull": 1})))

		set, err := rock.TestnodefaultsornullsSet(db)
		ormtest.AssertNoError(t, err)
		item, err := set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 1 {
			t.Fatalf("expected 1, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}
	})

	tc.RunCtx("M2mThroughTests/test_add_on_m2m_with_intermediate_model_value_required_fails", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		err = ndnn.Add(ctx, jim)
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("M2mThroughTests/test_create_on_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		annie, err := rockMembers.Create(ctx, orm.KV{"name": "Annie"}, orm.WithThroughDefaults(orm.KV{"invite_reason": "She was just awesome."}))
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{annie})

		rockMships, err := rock.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		ms, err := rockMships.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if ms.(*Membership).InviteReason.V != "She was just awesome." {
			t.Fatalf("expected 'She was just awesome.', got %v", ms.(*Membership).InviteReason)
		}
	})

	tc.RunCtx("M2mThroughTests/test_create_on_m2m_with_intermediate_model_callable_through_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		annie, err := rockMembers.Create(ctx, orm.KV{"name": "Annie"}, orm.WithThroughDefaults(orm.KV{
			"invite_reason": func() any { return "She was just awesome." },
		}))
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{annie})

		rockMships, err := rock.MembershipSet(db)
		ormtest.AssertNoError(t, err)
		ms, err := rockMships.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if ms.(*Membership).InviteReason.V != "She was just awesome." {
			t.Fatalf("expected 'She was just awesome.', got %v", ms.(*Membership).InviteReason)
		}
	})

	tc.RunCtx("M2mThroughTests/test_create_on_m2m_with_intermediate_model_value_required", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		_, err = ndnn.Create(ctx, orm.KV{"name": "Test"}, orm.WithThroughDefaults(orm.KV{"nodefaultnonull": 1}))
		ormtest.AssertNoError(t, err)

		set, err := rock.TestnodefaultsornullsSet(db)
		ormtest.AssertNoError(t, err)
		item, err := set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 1 {
			t.Fatalf("expected 1, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}
	})

	tc.RunCtx("M2mThroughTests/test_create_on_m2m_with_intermediate_model_value_required_fails", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		_, err = ndnn.Create(ctx, orm.KV{"name": "Test"})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("M2mThroughTests/test_get_or_create_on_m2m_with_intermediate_model_value_required", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		_, _, err = ndnn.GetOrCreate(ctx, orm.KV{"name": "Test"}, orm.WithThroughDefaults(orm.KV{"nodefaultnonull": 1}))
		ormtest.AssertNoError(t, err)

		set, err := rock.TestnodefaultsornullsSet(db)
		ormtest.AssertNoError(t, err)
		item, err := set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 1 {
			t.Fatalf("expected 1, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}
	})

	tc.RunCtx("M2mThroughTests/test_get_or_create_on_m2m_with_intermediate_model_value_required_fails", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		_, _, err = ndnn.GetOrCreate(ctx, orm.KV{"name": "Test"})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("M2mThroughTests/test_update_or_create_on_m2m_with_intermediate_model_value_required", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		_, _, err = ndnn.UpdateOrCreate(ctx, orm.KV{"name": "Test"}, orm.WithThroughDefaults(orm.KV{"nodefaultnonull": 1}))
		ormtest.AssertNoError(t, err)

		set, err := rock.TestnodefaultsornullsSet(db)
		ormtest.AssertNoError(t, err)
		item, err := set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 1 {
			t.Fatalf("expected 1, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}
	})

	tc.RunCtx("M2mThroughTests/test_update_or_create_on_m2m_with_intermediate_model_value_required_fails", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		_, _, err = ndnn.UpdateOrCreate(ctx, orm.KV{"name": "Test"})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("M2mThroughTests/test_remove_on_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rockMembers.Remove(ctx, jim))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_remove_on_m2m_with_intermediate_model_multiple", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock, "invite_reason": "1"})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock, "invite_reason": "2"})
		ormtest.AssertNoError(t, err)

		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{jim, jim})
		ormtest.AssertNoError(t, rockMembers.Remove(ctx, jim))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_set_on_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		members, err := PersonObjects(db).Filter(orm.KV{"name__in": []string{"Bob", "Jim"}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		memberAny := make([]any, len(members))
		for i, m := range members {
			memberAny[i] = m
		}
		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rockMembers.Set(ctx, memberAny))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{bob, jim})
	})

	tc.RunCtx("M2mThroughTests/test_set_on_m2m_with_intermediate_model_value_required", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		set, err := rock.TestnodefaultsornullsSet(db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, ndnn.Set(ctx, []any{jim}, orm.WithSetThroughDefaults(orm.KV{"nodefaultnonull": 1})))
		item, err := set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 1 {
			t.Fatalf("expected 1, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}

		ormtest.AssertNoError(t, ndnn.Set(ctx, []any{jim}, orm.WithSetThroughDefaults(orm.KV{"nodefaultnonull": 2})))
		item, err = set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 1 {
			t.Fatalf("expected 1, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}

		ormtest.AssertNoError(t, ndnn.Set(ctx, []any{jim}, orm.WithClear(), orm.WithSetThroughDefaults(orm.KV{"nodefaultnonull": 2})))
		item, err = set.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if item.(*TestNoDefaultsOrNulls).Nodefaultnonull != 2 {
			t.Fatalf("expected 2, got %d", item.(*TestNoDefaultsOrNulls).Nodefaultnonull)
		}
	})

	tc.RunCtx("M2mThroughTests/test_set_on_m2m_with_intermediate_model_value_required_fails", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ndnn, err := rock.Nodefaultsnonulls(db)
		ormtest.AssertNoError(t, err)
		err = ndnn.Set(ctx, []any{jim})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("M2mThroughTests/test_clear_removes_all_the_m2m_relationships", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)

		rockMembers, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rockMembers.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, rockMembers.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_retrieve_reverse_intermediate_items", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll})
		ormtest.AssertNoError(t, err)

		jimGroups, err := jim.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, jimGroups.All(), []string{"Rock", "Roll"}, groupName)
	})

	tc.RunCtx("M2mThroughTests/test_add_on_reverse_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bobGroups, err := bob.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bobGroups.Add(ctx, rock))
		ormtest.AssertQuerySetEqual(t, ctx, bobGroups.All(), []any{rock})
	})

	tc.RunCtx("M2mThroughTests/test_create_on_reverse_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bobGroups, err := bob.GroupSet(db)
		ormtest.AssertNoError(t, err)
		funk, err := bobGroups.Create(ctx, orm.KV{"name": "Funk"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, bobGroups.All(), []any{funk})
	})

	tc.RunCtx("M2mThroughTests/test_remove_on_reverse_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock})
		ormtest.AssertNoError(t, err)

		bobGroups, err := bob.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bobGroups.Remove(ctx, rock))
		ormtest.AssertQuerySetEqual(t, ctx, bobGroups.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_set_on_reverse_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		groups, err := GroupObjects(db).Filter(orm.KV{"name__in": []string{"Rock", "Roll"}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		groupAny := make([]any, len(groups))
		for i, g := range groups {
			groupAny[i] = g
		}
		bobGroups, err := bob.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bobGroups.Set(ctx, groupAny))
		ormtest.AssertQuerySetEqual(t, ctx, bobGroups.All(), []any{rock, roll})
	})

	tc.RunCtx("M2mThroughTests/test_clear_on_reverse_removes_all_the_m2m_relationships", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll})
		ormtest.AssertNoError(t, err)

		jimGroups, err := jim.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, jimGroups.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, jimGroups.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_query_model_by_attribute_name_of_related_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": roll})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, GroupObjects(db).Filter(orm.KV{"members__name": "Bob"}), []string{"Roll"}, func(g *Group) string { return g.Name })
	})

	tc.RunCtx("M2mThroughTests/test_order_by_relational_field_through_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		today := time.Now().UTC()
		yesterday := today.Add(-24 * time.Hour)

		_, err := CustomMembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock, "date_joined": yesterday})
		ormtest.AssertNoError(t, err)
		_, err = CustomMembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock, "date_joined": today})
		ormtest.AssertNoError(t, err)
		_, err = CustomMembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": roll, "date_joined": yesterday})
		ormtest.AssertNoError(t, err)
		_, err = CustomMembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll, "date_joined": today})
		ormtest.AssertNoError(t, err)

		rockCustom, err := rock.CustomMembers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rockCustom.OrderBy("custom_person_related_name"), []any{jim, bob})

		rollCustom, err := roll.CustomMembers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rollCustom.OrderBy("custom_person_related_name"), []any{jane, jim})
	})

	tc.RunCtx("M2mThroughTests/test_query_first_model_by_intermediate_model_attribute", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": roll, "invite_reason": "She was just awesome."})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll, "invite_reason": "He is good."})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll})
		ormtest.AssertNoError(t, err)

		qs := GroupObjects(db).Filter(orm.KV{"membership__invite_reason": "She was just awesome."})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"Roll"}, func(g *Group) string { return g.Name })
	})

	tc.RunCtx("M2mThroughTests/test_query_second_model_by_intermediate_model_attribute", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": roll, "invite_reason": "She was just awesome."})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll, "invite_reason": "He is good."})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll})
		ormtest.AssertNoError(t, err)

		qs := PersonObjects(db).Filter(orm.KV{"membership__invite_reason": "She was just awesome."})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"Jane"}, func(p *Person) string { return p.Name })
	})

	tc.RunCtx("M2mThroughTests/test_query_model_by_related_model_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": roll})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, PersonObjects(db).Filter(orm.KV{"group__name": "Rock"}), []string{"Jane", "Jim"}, func(p *Person) string { return p.Name })
	})

	tc.RunCtx("M2mThroughTests/test_query_model_by_custom_related_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CustomMembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = CustomMembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, PersonObjects(db).Filter(orm.KV{"custom__name": "Rock"}), []string{"Bob", "Jim"}, func(p *Person) string { return p.Name })
	})

	tc.RunCtx("M2mThroughTests/test_query_model_by_intermediate_can_return_non_unique_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": rock, "date_joined": time.Date(2006, 1, 1, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll, "date_joined": time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": roll})
		ormtest.AssertNoError(t, err)
		_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jane, "group": roll, "date_joined": time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)

		qs := PersonObjects(db).Filter(orm.KV{"membership__date_joined__gt": time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"Jane", "Jim", "Jim"}, func(p *Person) string { return p.Name })
	})

	tc.RunCtx("M2mThroughTests/test_custom_related_name_forward_empty_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rockCustom, err := rock.CustomMembers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rockCustom.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_custom_related_name_reverse_empty_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bobCustom, err := bob.Custom(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, bobCustom.All(), []any{})
	})

	tc.RunCtx("M2mThroughTests/test_custom_related_name_forward_non_empty_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CustomMembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = CustomMembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)

		rockCustom, err := rock.CustomMembers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, rockCustom.All(), []string{"Bob", "Jim"}, personName)
	})

	tc.RunCtx("M2mThroughTests/test_custom_related_name_reverse_non_empty_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CustomMembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock})
		ormtest.AssertNoError(t, err)
		_, err = CustomMembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock})
		ormtest.AssertNoError(t, err)

		bobCustom, err := bob.Custom(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, bobCustom.All(), []string{"Rock"}, groupName)
	})

	tc.RunCtx("M2mThroughTests/test_custom_related_name_doesnt_conflict_with_fky_related_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CustomMembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock})
		ormtest.AssertNoError(t, err)

		bobRel, err := bob.CustomPersonRelatedName(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, bobRel.All(), []any{c})
	})

	tc.RunCtx("M2mThroughTests/test_through_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		event, err := EventObjects(db).Create(ctx, orm.KV{"title": "Rockwhale 2014"})
		ormtest.AssertNoError(t, err)
		_, err = InvitationObjects(db).Create(ctx, orm.KV{"event": event, "inviter": bob, "invitee": jim})
		ormtest.AssertNoError(t, err)
		_, err = InvitationObjects(db).Create(ctx, orm.KV{"event": event, "inviter": bob, "invitee": jane})
		ormtest.AssertNoError(t, err)

		invitees, err := event.Invitees(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, invitees.All(), []string{"Jane", "Jim"}, personName)
	})
}

// TestM2mThroughReferentialTests ports Django's M2mThroughReferentialTests (9 tests).
func TestM2mThroughReferentialTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("M2mThroughReferentialTests/test_self_referential_empty_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		tonyFriends, err := tony.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, tonyFriends.All(), []any{})
	})

	tc.RunCtx("M2mThroughReferentialTests/test_self_referential_non_symmetrical_first_side", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{"first": tony, "second": chris, "date_friended": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		tonyFriends, err := tony.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, tonyFriends.All(), []string{"Chris"}, personName)
	})

	tc.RunCtx("M2mThroughReferentialTests/test_self_referential_non_symmetrical_second_side", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{"first": tony, "second": chris, "date_friended": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		chrisFriends, err := chris.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, chrisFriends.All(), []any{})
	})

	tc.RunCtx("M2mThroughReferentialTests/test_self_referential_non_symmetrical_clear_first_side", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{"first": tony, "second": chris, "date_friended": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		chrisFriends, err := chris.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, chrisFriends.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, chrisFriends.All(), []any{})

		tonyFriends, err := tony.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, tonyFriends.All(), []string{"Chris"}, personName)
	})

	tc.RunCtx("M2mThroughReferentialTests/test_self_referential_non_symmetrical_both", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{"first": tony, "second": chris, "date_friended": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = FriendshipObjects(db).Create(ctx, orm.KV{"first": chris, "second": tony, "date_friended": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		tonyFriends, err := tony.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, tonyFriends.All(), []string{"Chris"}, personName)

		chrisFriends, err := chris.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, chrisFriends.All(), []string{"Tony"}, personName)
	})

	tc.RunCtx("M2mThroughReferentialTests/test_through_fields_self_referential", func(t *testing.T, ctx context.Context, db *conn.DB) {
		john, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "john"})
		ormtest.AssertNoError(t, err)
		peter, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "peter"})
		ormtest.AssertNoError(t, err)
		mary, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "mary"})
		ormtest.AssertNoError(t, err)
		harry, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "harry"})
		ormtest.AssertNoError(t, err)

		_, err = RelationshipObjects(db).Create(ctx, orm.KV{"source": john, "target": peter, "another": nil})
		ormtest.AssertNoError(t, err)
		_, err = RelationshipObjects(db).Create(ctx, orm.KV{"source": john, "target": mary, "another": nil})
		ormtest.AssertNoError(t, err)
		_, err = RelationshipObjects(db).Create(ctx, orm.KV{"source": john, "target": harry, "another": peter})
		ormtest.AssertNoError(t, err)

		johnSubs, err := john.Subordinates(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, johnSubs.All(), []string{"peter", "mary", "harry"}, personName)
	})

	tc.RunCtx("M2mThroughReferentialTests/test_self_referential_symmetrical", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		today := types.DateFromTime(time.Now().UTC())
		_, err = SymmetricalFriendshipObjects(db).Create(ctx, orm.KV{"first": tony, "second": chris, "date_friended": today})
		ormtest.AssertNoError(t, err)

		tonySym, err := tony.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, tonySym.All(), []any{chris})

		chrisSym, err := chris.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, chrisSym.All(), []any{})

		_, err = SymmetricalFriendshipObjects(db).Create(ctx, orm.KV{"first": chris, "second": tony, "date_friended": today})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, chrisSym.All(), []any{tony})
	})

	tc.RunCtx("M2mThroughReferentialTests/test_add_on_symmetrical_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		dateFriended := types.NewDate(2017, 1, 3)

		tonySym, err := tony.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tonySym.Add(ctx, chris, orm.WithThroughDefaults(orm.KV{"date_friended": dateFriended})))
		ormtest.AssertQuerySetEqual(t, ctx, tonySym.All(), []any{chris})

		chrisSym, err := chris.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, chrisSym.All(), []any{tony})

		tonyFS, err := tony.SymmetricalfriendshipSet(db)
		ormtest.AssertNoError(t, err)
		fs, err := tonyFS.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if fs.(*SymmetricalFriendship).DateFriended != dateFriended {
			t.Fatalf("expected date %v, got %v", dateFriended, fs.(*SymmetricalFriendship).DateFriended)
		}
	})

	tc.RunCtx("M2mThroughReferentialTests/test_set_on_symmetrical_m2m_with_intermediate_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tony, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Tony"})
		ormtest.AssertNoError(t, err)
		chris, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Chris"})
		ormtest.AssertNoError(t, err)
		anne, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Anne"})
		ormtest.AssertNoError(t, err)
		kate, err := PersonSelfRefM2MObjects(db).Create(ctx, orm.KV{"name": "Kate"})
		ormtest.AssertNoError(t, err)

		dateAdd := types.NewDate(2013, 1, 5)
		dateSet := types.DateFromTime(time.Now().UTC())

		tonySym, err := tony.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tonySym.Add(ctx, anne, chris, orm.WithThroughDefaults(orm.KV{"date_friended": dateAdd})))
		ormtest.AssertNoError(t, tonySym.Set(ctx, []any{anne, kate}, orm.WithSetThroughDefaults(orm.KV{"date_friended": dateSet})))

		ormtest.AssertQuerySetEqual(t, ctx, tonySym.OrderBy("id"), []any{anne, kate})
		anneSym, err := anne.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, anneSym.All(), []any{tony})
		kateSym, err := kate.SymFriends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, kateSym.All(), []any{tony})

		kateFS, err := kate.SymmetricalfriendshipSet(db)
		ormtest.AssertNoError(t, err)
		kfs, err := kateFS.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if kfs.(*SymmetricalFriendship).DateFriended != dateSet {
			t.Fatalf("expected %v, got %v", dateSet, kfs.(*SymmetricalFriendship).DateFriended)
		}

		anneFS, err := anne.SymmetricalfriendshipSet(db)
		ormtest.AssertNoError(t, err)
		afs, err := anneFS.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if afs.(*SymmetricalFriendship).DateFriended != dateAdd {
			t.Fatalf("expected %v, got %v", dateAdd, afs.(*SymmetricalFriendship).DateFriended)
		}

		// Recreate relationship.
		ormtest.AssertNoError(t, tonySym.Set(ctx, []any{anne}, orm.WithClear(), orm.WithSetThroughDefaults(orm.KV{"date_friended": dateSet})))
		ormtest.AssertQuerySetEqual(t, ctx, tonySym.All(), []any{anne})
		ormtest.AssertQuerySetEqual(t, ctx, anneSym.All(), []any{tony})

		afs, err = anneFS.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if afs.(*SymmetricalFriendship).DateFriended != dateSet {
			t.Fatalf("expected %v, got %v", dateSet, afs.(*SymmetricalFriendship).DateFriended)
		}
	})
}

// TestM2mThroughToFieldsTests ports Django's M2mThroughToFieldsTests (4 tests).
func TestM2mThroughToFieldsTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	pea, err := IngredientObjects(db).Create(ctx, orm.KV{"iname": "pea"})
	ormtest.AssertNoError(t, err)
	potato, err := IngredientObjects(db).Create(ctx, orm.KV{"iname": "potato"})
	ormtest.AssertNoError(t, err)
	tomato, err := IngredientObjects(db).Create(ctx, orm.KV{"iname": "tomato"})
	ormtest.AssertNoError(t, err)
	curry, err := RecipeObjects(db).Create(ctx, orm.KV{"rname": "curry"})
	ormtest.AssertNoError(t, err)

	_, err = RecipeIngredientObjects(db).Create(ctx, orm.KV{"recipe": curry, "ingredient": potato})
	ormtest.AssertNoError(t, err)
	_, err = RecipeIngredientObjects(db).Create(ctx, orm.KV{"recipe": curry, "ingredient": pea})
	ormtest.AssertNoError(t, err)
	_, err = RecipeIngredientObjects(db).Create(ctx, orm.KV{"recipe": curry, "ingredient": tomato})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("M2mThroughToFieldsTests/test_retrieval", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ings, err := curry.Ingredients(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ings.All(), []any{pea, potato, tomato})

		tomRecipes, err := tomato.Recipes(db)
		ormtest.AssertNoError(t, err)
		got, err := tomRecipes.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, curry) {
			t.Fatalf("expected curry, got %v", got)
		}
	})

	tc.RunCtx("M2mThroughToFieldsTests/test_choices", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f, err := RecipeMeta.GetField("ingredients")
		ormtest.AssertNoError(t, err)
		m2m := f.(*orm.ManyToManyField)
		choices, err := m2m.GetChoices(ctx, db, false)
		ormtest.AssertNoError(t, err)
		got := make([]any, len(choices))
		for i, c := range choices {
			got[i] = c.Value
		}
		expected := []any{"pea", "potato", "tomato"}
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("choices mismatch: got %v, expected %v", got, expected)
		}
	})

	tc.RunCtx("M2mThroughToFieldsTests/test_count", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ings, err := curry.Ingredients(db)
		ormtest.AssertNoError(t, err)
		cnt, err := ings.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected 3, got %d", cnt)
		}

		tomRecipes, err := tomato.Recipes(db)
		ormtest.AssertNoError(t, err)
		rcnt, err := tomRecipes.Count(ctx)
		ormtest.AssertNoError(t, err)
		if rcnt != 1 {
			t.Fatalf("expected 1, got %d", rcnt)
		}
	})

	tc.RunCtx("M2mThroughToFieldsTests/test_exists", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ings, err := curry.Ingredients(db)
		ormtest.AssertNoError(t, err)
		exists, err := ings.Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatalf("expected curry.ingredients.exists() == true")
		}

		tomRecipes, err := tomato.Recipes(db)
		ormtest.AssertNoError(t, err)
		rexists, err := tomRecipes.Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !rexists {
			t.Fatalf("expected tomato.recipes.exists() == true")
		}
	})
}

var _ = strings.Contains
