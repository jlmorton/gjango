package orm

import (
	"context"
	"sync"

	"github.com/go-django-orm/go-django-orm/db/conn"
)

// M2MChangedEvent carries the payload for an m2m_changed signal, matching
// Django's django.db.models.signals.m2m_changed arguments.
type M2MChangedEvent struct {
	Ctx      context.Context
	DB       *conn.DB
	Sender   *ModelMeta
	Instance Model
	Action   string // "pre_add", "post_add", "pre_remove", "post_remove", "pre_clear", "post_clear"
	Reverse  bool
	Model    *ModelMeta
	PKSet    []any
	Using    string
}

// M2MChangedHook handles an m2m_changed signal event.
type M2MChangedHook func(event M2MChangedEvent) error

type m2mSignalEntry struct {
	id     uint64
	sender *ModelMeta
	fn     M2MChangedHook
}

var (
	m2mSignalsMu        sync.RWMutex
	nextM2MSignalID     uint64
	m2mChangedReceivers []m2mSignalEntry
)

// ConnectM2MChanged registers a global (sender == nil) or per-through-model
// m2m_changed signal receiver and returns a function that disconnects it.
func ConnectM2MChanged(sender *ModelMeta, fn M2MChangedHook) func() {
	if fn == nil {
		return func() {}
	}
	m2mSignalsMu.Lock()
	nextM2MSignalID++
	id := nextM2MSignalID
	m2mChangedReceivers = append(m2mChangedReceivers, m2mSignalEntry{id: id, sender: sender, fn: fn})
	m2mSignalsMu.Unlock()
	return func() {
		m2mSignalsMu.Lock()
		defer m2mSignalsMu.Unlock()
		for i, e := range m2mChangedReceivers {
			if e.id == id {
				m2mChangedReceivers = append(m2mChangedReceivers[:i], m2mChangedReceivers[i+1:]...)
				break
			}
		}
	}
}

func matchesM2MSender(entrySender, through *ModelMeta) bool {
	if entrySender == nil {
		return true
	}
	if through == nil {
		return false
	}
	if entrySender == through {
		return true
	}
	return entrySender.GetConcreteModel() != nil && entrySender.GetConcreteModel() == through.GetConcreteModel()
}

func hasM2MChangedListeners(through *ModelMeta) bool {
	m2mSignalsMu.RLock()
	defer m2mSignalsMu.RUnlock()
	for _, e := range m2mChangedReceivers {
		if matchesM2MSender(e.sender, through) {
			return true
		}
	}
	return false
}

func sendM2MChanged(event M2MChangedEvent) error {
	m2mSignalsMu.RLock()
	var matched []M2MChangedHook
	for _, e := range m2mChangedReceivers {
		if matchesM2MSender(e.sender, event.Sender) {
			matched = append(matched, e.fn)
		}
	}
	m2mSignalsMu.RUnlock()

	for _, fn := range matched {
		if err := fn(event); err != nil {
			return err
		}
	}
	return nil
}
