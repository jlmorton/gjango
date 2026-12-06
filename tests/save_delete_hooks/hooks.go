package save_delete_hooks

import (
	"context"
	"sync"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

var (
	dataMu   sync.Mutex
	dataLog  = make(map[*Person][]string)
)

func (m *Person) String() string {
	return m.FirstName + " " + m.LastName
}

func (m *Person) Data() []string {
	dataMu.Lock()
	defer dataMu.Unlock()
	src := dataLog[m]
	if len(src) == 0 {
		return []string{}
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func (m *Person) appendData(s string) {
	dataMu.Lock()
	dataLog[m] = append(dataLog[m], s)
	dataMu.Unlock()
}

func init() {
	PersonMeta.CustomSave = func(ctx context.Context, db *conn.DB, model orm.Model, opts ...orm.SaveOption) error {
		p := model.(*Person)
		p.appendData("Before save")
		if err := orm.SaveBase(ctx, db, model, opts...); err != nil {
			return err
		}
		p.appendData("After save")
		return nil
	}
	PersonMeta.CustomDelete = func(ctx context.Context, db *conn.DB, model orm.Model, opts ...orm.DeleteOption) (int64, map[string]int64, error) {
		p := model.(*Person)
		p.appendData("Before deletion")
		total, counts, err := orm.DeleteBase(ctx, db, []orm.Model{model}, opts...)
		if err != nil {
			return total, counts, err
		}
		p.appendData("After deletion")
		return total, counts, nil
	}
}
