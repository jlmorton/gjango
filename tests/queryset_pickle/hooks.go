package queryset_pickle

import (
	"time"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func init() {
	orm.RegisterDefault("queryset_pickle.Happening", "when", func() any {
		return time.Now().UTC().Truncate(time.Microsecond)
	})
	orm.RegisterDefault("queryset_pickle.Happening", "number1", func() any {
		return int64(1)
	})
	orm.RegisterDefault("queryset_pickle.Happening", "number2", func() any {
		return int64(2)
	})
	orm.RegisterDefault("queryset_pickle.M2MModel", "added", func() any {
		return types.DateFromTime(time.Now().UTC())
	})
}

// DynamicEventSubclass models the runtime proxy subclass tested in
// PickleabilityTestCase.test_model_pickle_dynamic.
type DynamicEventSubclass struct {
	Event
}

var DynamicEventSubclassMeta = &orm.ModelMeta{
	AppLabel:      "queryset_pickle",
	ModelName:     "dynamiceventsubclass",
	ObjectName:    "DynamicEventSubclass",
	DBTable:       "queryset_pickle_event",
	Proxy:         true,
	ProxyForModel: EventMeta,
	Managed:       false,
	ManagedSet:    true,
	New: func() orm.Model {
		m := &DynamicEventSubclass{}
		m.State().Adding = true
		return m
	},
}

func (m *DynamicEventSubclass) ModelMeta() *orm.ModelMeta {
	return DynamicEventSubclassMeta
}

func newPickleRegistry() *orm.Registry {
	reg := orm.NewRegistry()
	_ = RegisterModels(reg)
	_ = reg.Register(DynamicEventSubclassMeta)
	_ = reg.Finalize()
	return reg
}
