package known_related_objects

import (
	"context"
	"fmt"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestExistingRelatedInstancesTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	t1, err := TournamentObjects(db).Create(ctx, orm.KV{"name": "Tourney 1"})
	ormtest.AssertNoError(t, err)
	t2, err := TournamentObjects(db).Create(ctx, orm.KV{"name": "Tourney 2"})
	ormtest.AssertNoError(t, err)
	o1, err := OrganiserObjects(db).Create(ctx, orm.KV{"name": "Organiser 1"})
	ormtest.AssertNoError(t, err)
	p1, err := PoolObjects(db).Create(ctx, orm.KV{"name": "T1 Pool 1", "tournament": t1, "organiser": o1})
	ormtest.AssertNoError(t, err)
	p2, err := PoolObjects(db).Create(ctx, orm.KV{"name": "T1 Pool 2", "tournament": t1, "organiser": o1})
	ormtest.AssertNoError(t, err)
	p3, err := PoolObjects(db).Create(ctx, orm.KV{"name": "T2 Pool 1", "tournament": t2, "organiser": o1})
	ormtest.AssertNoError(t, err)
	_, err = PoolObjects(db).Create(ctx, orm.KV{"name": "T2 Pool 2", "tournament": t2, "organiser": o1})
	ormtest.AssertNoError(t, err)
	ps1, err := PoolStyleObjects(db).Create(ctx, orm.KV{"name": "T1 Pool 2 Style", "pool": p2})
	ormtest.AssertNoError(t, err)
	_, err = PoolStyleObjects(db).Create(ctx, orm.KV{"name": "T2 Pool 1 Style", "pool": p3})
	ormtest.AssertNoError(t, err)
	_, err = PoolStyleObjects(db).Create(ctx, orm.KV{"name": "T1 Pool 1/3 Style", "pool": p1, "another_pool": p3})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("ExistingRelatedInstancesTests/test_foreign_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			tournament, err := TournamentObjects(db).Get(ctx, orm.KV{"pk": t1.PK()})
			if err != nil {
				return err
			}
			rel, err := tournament.PoolSet(db)
			if err != nil {
				return err
			}
			pools, err := rel.All().Fetch(ctx)
			if err != nil {
				return err
			}
			pool := pools[0].(*Pool)
			gotT, err := pool.Tournament(ctx, db)
			if err != nil {
				return err
			}
			if gotT != tournament {
				return fmt.Errorf("expected exact pointer tournament %p, got %p", tournament, gotT)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_foreign_key_prefetch_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			tournament, err := TournamentObjects(db).PrefetchRelated("pool_set").Get(ctx, orm.KV{"pk": t1.PK()})
			if err != nil {
				return err
			}
			rel, err := tournament.PoolSet(db)
			if err != nil {
				return err
			}
			pools, err := rel.All().Fetch(ctx)
			if err != nil {
				return err
			}
			pool := pools[0].(*Pool)
			gotT, err := pool.Tournament(ctx, db)
			if err != nil {
				return err
			}
			if gotT != tournament {
				return fmt.Errorf("expected exact pointer tournament %p, got %p", tournament, gotT)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_foreign_key_multiple_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			tournaments, err := TournamentObjects(db).PrefetchRelated("pool_set").OrderBy("pk").Fetch(ctx)
			if err != nil {
				return err
			}
			rel0, err := tournaments[0].PoolSet(db)
			if err != nil {
				return err
			}
			pools0, err := rel0.All().Fetch(ctx)
			if err != nil {
				return err
			}
			gotT0, err := pools0[0].(*Pool).Tournament(ctx, db)
			if err != nil {
				return err
			}
			if gotT0 != tournaments[0] {
				return fmt.Errorf("expected %p, got %p", tournaments[0], gotT0)
			}

			rel1, err := tournaments[1].PoolSet(db)
			if err != nil {
				return err
			}
			pools1, err := rel1.All().Fetch(ctx)
			if err != nil {
				return err
			}
			gotT1, err := pools1[0].(*Pool).Tournament(ctx, db)
			if err != nil {
				return err
			}
			if gotT1 != tournaments[1] {
				return fmt.Errorf("expected %p, got %p", tournaments[1], gotT1)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_queryset_or", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			rel1, err := t1.PoolSet(db)
			if err != nil {
				return err
			}
			rel2, err := t2.PoolSet(db)
			if err != nil {
				return err
			}
			pools, err := rel1.All().Or(rel2.All()).Fetch(ctx)
			if err != nil {
				return err
			}
			seen := make(map[*Tournament]bool)
			for _, pm := range pools {
				tr, err := pm.(*Pool).Tournament(ctx, db)
				if err != nil {
					return err
				}
				seen[tr] = true
			}
			if len(seen) != 2 || !seen[t1] || !seen[t2] {
				return fmt.Errorf("expected {t1, t2}, got %v", seen)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_queryset_or_different_cached_items", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			relT, err := t1.PoolSet(db)
			if err != nil {
				return err
			}
			relO, err := o1.PoolSet(db)
			if err != nil {
				return err
			}
			pools, err := relT.All().Or(relO.All()).Filter(orm.KV{"pk": p1.PK()}).Fetch(ctx)
			if err != nil {
				return err
			}
			first := pools[0].(*Pool)
			gotT, err := first.Tournament(ctx, db)
			if err != nil {
				return err
			}
			gotO, err := first.Organiser(ctx, db)
			if err != nil {
				return err
			}
			if gotT != t1 || gotO != o1 {
				return fmt.Errorf("expected (%p, %p), got (%p, %p)", t1, o1, gotT, gotO)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_queryset_or_only_one_with_precache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rel1, err := t1.PoolSet(db)
			if err != nil {
				return err
			}
			other := orm.NewManager[orm.Model](db, PoolMeta).Filter(orm.KV{"pk": p3.PK()})
			pools, err := rel1.All().Or(other).Fetch(ctx)
			if err != nil {
				return err
			}
			seen := make(map[int64]bool)
			for _, pm := range pools {
				tr, err := pm.(*Pool).Tournament(ctx, db)
				if err != nil {
					return err
				}
				seen[tr.ID] = true
			}
			if len(seen) != 2 || !seen[t1.ID] || !seen[t2.ID] {
				return fmt.Errorf("expected {t1, t2}, got %v", seen)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rel1, err := t1.PoolSet(db)
			if err != nil {
				return err
			}
			other := orm.NewManager[orm.Model](db, PoolMeta).Filter(orm.KV{"pk": p3.PK()})
			pools, err := other.Or(rel1.All()).Fetch(ctx)
			if err != nil {
				return err
			}
			seen := make(map[int64]bool)
			for _, pm := range pools {
				tr, err := pm.(*Pool).Tournament(ctx, db)
				if err != nil {
					return err
				}
				seen[tr.ID] = true
			}
			if len(seen) != 2 || !seen[t1.ID] || !seen[t2.ID] {
				return fmt.Errorf("expected {t1, t2}, got %v", seen)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_queryset_and", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			relT, err := t1.PoolSet(db)
			if err != nil {
				return err
			}
			relO, err := o1.PoolSet(db)
			if err != nil {
				return err
			}
			pools, err := relT.All().And(relO.All()).Filter(orm.KV{"pk": p1.PK()}).Fetch(ctx)
			if err != nil {
				return err
			}
			first := pools[0].(*Pool)
			gotT, err := first.Tournament(ctx, db)
			if err != nil {
				return err
			}
			gotO, err := first.Organiser(ctx, db)
			if err != nil {
				return err
			}
			if gotT != t1 || gotO != o1 {
				return fmt.Errorf("expected (%p, %p), got (%p, %p)", t1, o1, gotT, gotO)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_one_to_one", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			style, err := PoolStyleObjects(db).Get(ctx, orm.KV{"pk": ps1.PK()})
			if err != nil {
				return err
			}
			pool, err := style.Pool(ctx, db)
			if err != nil {
				return err
			}
			gotStyle, err := pool.Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			if gotStyle != style {
				return fmt.Errorf("expected %p, got %p", style, gotStyle)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_one_to_one_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			style, err := PoolStyleObjects(db).SelectRelated("pool").Get(ctx, orm.KV{"pk": ps1.PK()})
			if err != nil {
				return err
			}
			pool, err := style.Pool(ctx, db)
			if err != nil {
				return err
			}
			gotStyle, err := pool.Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			if gotStyle != style {
				return fmt.Errorf("expected %p, got %p", style, gotStyle)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_one_to_one_multi_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			poolstyles, err := PoolStyleObjects(db).SelectRelated("pool").OrderBy("pk").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, ps := range poolstyles[:2] {
				pl, err := ps.Pool(ctx, db)
				if err != nil {
					return err
				}
				gotPS, err := pl.Poolstyle(ctx, db)
				if err != nil {
					return err
				}
				if gotPS != ps {
					return fmt.Errorf("expected %p, got %p", ps, gotPS)
				}
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_one_to_one_prefetch_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			style, err := PoolStyleObjects(db).PrefetchRelated("pool").Get(ctx, orm.KV{"pk": ps1.PK()})
			if err != nil {
				return err
			}
			pool, err := style.Pool(ctx, db)
			if err != nil {
				return err
			}
			gotStyle, err := pool.Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			if gotStyle != style {
				return fmt.Errorf("expected %p, got %p", style, gotStyle)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_one_to_one_multi_prefetch_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			poolstyles, err := PoolStyleObjects(db).PrefetchRelated("pool").OrderBy("pk").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, ps := range poolstyles[:2] {
				pl, err := ps.Pool(ctx, db)
				if err != nil {
					return err
				}
				gotPS, err := pl.Poolstyle(ctx, db)
				if err != nil {
					return err
				}
				if gotPS != ps {
					return fmt.Errorf("expected %p, got %p", ps, gotPS)
				}
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_reverse_one_to_one", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			pool, err := PoolObjects(db).Get(ctx, orm.KV{"pk": p2.PK()})
			if err != nil {
				return err
			}
			style, err := pool.Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			gotPool, err := style.Pool(ctx, db)
			if err != nil {
				return err
			}
			if gotPool != pool {
				return fmt.Errorf("expected %p, got %p", pool, gotPool)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_reverse_one_to_one_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			pool, err := PoolObjects(db).SelectRelated("poolstyle").Get(ctx, orm.KV{"pk": p2.PK()})
			if err != nil {
				return err
			}
			style, err := pool.Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			gotPool, err := style.Pool(ctx, db)
			if err != nil {
				return err
			}
			if gotPool != pool {
				return fmt.Errorf("expected %p, got %p", pool, gotPool)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_reverse_one_to_one_prefetch_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			pool, err := PoolObjects(db).PrefetchRelated("poolstyle").Get(ctx, orm.KV{"pk": p2.PK()})
			if err != nil {
				return err
			}
			style, err := pool.Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			gotPool, err := style.Pool(ctx, db)
			if err != nil {
				return err
			}
			if gotPool != pool {
				return fmt.Errorf("expected %p, got %p", pool, gotPool)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_reverse_one_to_one_multi_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			pools, err := PoolObjects(db).SelectRelated("poolstyle").OrderBy("pk").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, pl := range pools[1:3] {
				ps, err := pl.Poolstyle(ctx, db)
				if err != nil {
					return err
				}
				gotPool, err := ps.Pool(ctx, db)
				if err != nil {
					return err
				}
				if gotPool != pl {
					return fmt.Errorf("expected %p, got %p", pl, gotPool)
				}
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_reverse_one_to_one_multi_prefetch_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			pools, err := PoolObjects(db).PrefetchRelated("poolstyle").OrderBy("pk").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, pl := range pools[1:3] {
				ps, err := pl.Poolstyle(ctx, db)
				if err != nil {
					return err
				}
				gotPool, err := ps.Pool(ctx, db)
				if err != nil {
					return err
				}
				if gotPool != pl {
					return fmt.Errorf("expected %p, got %p", pl, gotPool)
				}
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_reverse_fk_select_related_multiple", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			ps, err := PoolStyleObjects(db).Annotate(map[string]orm.Expression{
				"pool_1": orm.NewFilteredRelation("pool"),
				"pool_2": orm.NewFilteredRelation("another_pool"),
			}).SelectRelated("pool_1", "pool_2").OrderBy("-pk").Fetch(ctx)
			if err != nil {
				return err
			}
			c1, ok1 := ps[0].State().GetCachedField("pool_1")
			if !ok1 || c1 == nil {
				return fmt.Errorf("expected cached pool_1")
			}
			gotPS1, err := c1.(*Pool).Poolstyle(ctx, db)
			if err != nil {
				return err
			}
			if gotPS1 != ps[0] {
				return fmt.Errorf("expected %p, got %p", ps[0], gotPS1)
			}

			c2, ok2 := ps[0].State().GetCachedField("pool_2")
			if !ok2 || c2 == nil {
				return fmt.Errorf("expected cached pool_2")
			}
			gotPS2, err := c2.(*Pool).AnotherStyle(ctx, db)
			if err != nil {
				return err
			}
			if gotPS2 != ps[0] {
				return fmt.Errorf("expected %p, got %p", ps[0], gotPS2)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_multilevel_reverse_fk_cyclic_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			p, err := PoolStyleObjects(db).Annotate(map[string]orm.Expression{
				"tournament_pool": orm.NewFilteredRelation("pool__tournament__pool"),
			}).SelectRelated("tournament_pool", "tournament_pool__tournament").Fetch(ctx)
			if err != nil {
				return err
			}
			tpRaw, ok := p[0].State().GetCachedField("tournament_pool")
			if !ok || tpRaw == nil {
				return fmt.Errorf("expected cached tournament_pool")
			}
			tp := tpRaw.(*Pool)
			tpT, err := tp.Tournament(ctx, db)
			if err != nil {
				return err
			}
			pool0, err := p[0].Pool(ctx, db)
			if err != nil {
				return err
			}
			pT, err := pool0.Tournament(ctx, db)
			if err != nil {
				return err
			}
			if !orm.Equal(tpT, pT) {
				return fmt.Errorf("expected %v, got %v", pT, tpT)
			}
			return nil
		})
	})

	tc.RunCtx("ExistingRelatedInstancesTests/test_multilevel_reverse_fk_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			p, err := TournamentObjects(db).Filter(orm.KV{"id": t2.ID}).Annotate(map[string]orm.Expression{
				"style": orm.NewFilteredRelation("pool__another_style"),
			}).SelectRelated("style").Fetch(ctx)
			if err != nil {
				return err
			}
			styleRaw, ok := p[0].State().GetCachedField("style")
			if !ok || styleRaw == nil {
				return fmt.Errorf("expected cached style")
			}
			style := styleRaw.(*PoolStyle)
			ap, err := style.AnotherPool(ctx, db)
			if err != nil {
				return err
			}
			if !orm.Equal(ap, p3) {
				return fmt.Errorf("expected %v, got %v", p3, ap)
			}
			return nil
		})
	})
}
