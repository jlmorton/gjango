package orm

import (
	"context"
	"sync"

	"github.com/jlmorton/gjango/db/conn"
)

// SaveSignalEvent carries the payload for pre_save and post_save signals,
// matching Django's django.db.models.signals.pre_save / post_save arguments.
type SaveSignalEvent struct {
	Ctx          context.Context
	DB           *conn.DB
	Sender       *ModelMeta
	Instance     Model
	Created      bool
	Using        string
	UpdateFields []string
}

// SaveSignalHook handles a pre_save or post_save signal event.
type SaveSignalHook func(event SaveSignalEvent) error

type saveSignalEntry struct {
	id     uint64
	sender *ModelMeta
	fn     SaveSignalHook
}

// DeleteSignalEvent carries the payload for pre_delete and post_delete signals,
// matching Django's django.db.models.signals.pre_delete / post_delete arguments.
type DeleteSignalEvent struct {
	Ctx      context.Context
	DB       *conn.DB
	Sender   *ModelMeta
	Instance Model
	Using    string
}

// DeleteSignalHook handles a pre_delete or post_delete signal event.
type DeleteSignalHook func(event DeleteSignalEvent) error

type deleteEventSignalEntry struct {
	id     uint64
	sender *ModelMeta
	fn     DeleteSignalHook
}

var (
	modelSignalsMu           sync.RWMutex
	nextModelSignalID        uint64
	preSaveReceivers         []saveSignalEntry
	postSaveReceivers        []saveSignalEntry
	preDeleteEventReceivers  []deleteEventSignalEntry
	postDeleteEventReceivers []deleteEventSignalEntry
)

func matchesModelSender(entrySender, sender *ModelMeta) bool {
	if entrySender == nil {
		return true
	}
	if sender == nil {
		return false
	}
	if entrySender == sender {
		return true
	}
	return entrySender.GetConcreteModel() != nil && entrySender.GetConcreteModel() == sender.GetConcreteModel()
}

// ConnectPreSave registers a global (sender == nil) or per-sender pre_save
// signal receiver and returns a disconnect function.
func ConnectPreSave(sender *ModelMeta, fn SaveSignalHook) func() {
	if fn == nil {
		return func() {}
	}
	modelSignalsMu.Lock()
	nextModelSignalID++
	id := nextModelSignalID
	preSaveReceivers = append(preSaveReceivers, saveSignalEntry{id: id, sender: sender, fn: fn})
	modelSignalsMu.Unlock()
	return func() {
		modelSignalsMu.Lock()
		defer modelSignalsMu.Unlock()
		for i, e := range preSaveReceivers {
			if e.id == id {
				preSaveReceivers = append(preSaveReceivers[:i], preSaveReceivers[i+1:]...)
				break
			}
		}
	}
}

// ConnectPostSave registers a global (sender == nil) or per-sender post_save
// signal receiver and returns a disconnect function.
func ConnectPostSave(sender *ModelMeta, fn SaveSignalHook) func() {
	if fn == nil {
		return func() {}
	}
	modelSignalsMu.Lock()
	nextModelSignalID++
	id := nextModelSignalID
	postSaveReceivers = append(postSaveReceivers, saveSignalEntry{id: id, sender: sender, fn: fn})
	modelSignalsMu.Unlock()
	return func() {
		modelSignalsMu.Lock()
		defer modelSignalsMu.Unlock()
		for i, e := range postSaveReceivers {
			if e.id == id {
				postSaveReceivers = append(postSaveReceivers[:i], postSaveReceivers[i+1:]...)
				break
			}
		}
	}
}

// ConnectPreDeleteSignal registers a global or per-sender pre_delete signal
// receiver that receives full DeleteSignalEvent metadata (including Using).
func ConnectPreDeleteSignal(sender *ModelMeta, fn DeleteSignalHook) func() {
	if fn == nil {
		return func() {}
	}
	modelSignalsMu.Lock()
	nextModelSignalID++
	id := nextModelSignalID
	preDeleteEventReceivers = append(preDeleteEventReceivers, deleteEventSignalEntry{id: id, sender: sender, fn: fn})
	modelSignalsMu.Unlock()
	return func() {
		modelSignalsMu.Lock()
		defer modelSignalsMu.Unlock()
		for i, e := range preDeleteEventReceivers {
			if e.id == id {
				preDeleteEventReceivers = append(preDeleteEventReceivers[:i], preDeleteEventReceivers[i+1:]...)
				break
			}
		}
	}
}

// ConnectPostDeleteSignal registers a global or per-sender post_delete signal
// receiver that receives full DeleteSignalEvent metadata (including Using).
func ConnectPostDeleteSignal(sender *ModelMeta, fn DeleteSignalHook) func() {
	if fn == nil {
		return func() {}
	}
	modelSignalsMu.Lock()
	nextModelSignalID++
	id := nextModelSignalID
	postDeleteEventReceivers = append(postDeleteEventReceivers, deleteEventSignalEntry{id: id, sender: sender, fn: fn})
	modelSignalsMu.Unlock()
	return func() {
		modelSignalsMu.Lock()
		defer modelSignalsMu.Unlock()
		for i, e := range postDeleteEventReceivers {
			if e.id == id {
				postDeleteEventReceivers = append(postDeleteEventReceivers[:i], postDeleteEventReceivers[i+1:]...)
				break
			}
		}
	}
}

func sendSaveSignal(list []saveSignalEntry, event SaveSignalEvent) error {
	modelSignalsMu.RLock()
	var matched []SaveSignalHook
	for _, e := range list {
		if matchesModelSender(e.sender, event.Sender) {
			matched = append(matched, e.fn)
		}
	}
	modelSignalsMu.RUnlock()
	for _, fn := range matched {
		if err := fn(event); err != nil {
			return err
		}
	}
	return nil
}

func sendPreSave(event SaveSignalEvent) error {
	return sendSaveSignal(preSaveReceivers, event)
}

func sendPostSave(event SaveSignalEvent) error {
	return sendSaveSignal(postSaveReceivers, event)
}

func hasRegisteredDeleteEventSignals(meta *ModelMeta) bool {
	modelSignalsMu.RLock()
	defer modelSignalsMu.RUnlock()
	for _, e := range preDeleteEventReceivers {
		if matchesModelSender(e.sender, meta) {
			return true
		}
	}
	for _, e := range postDeleteEventReceivers {
		if matchesModelSender(e.sender, meta) {
			return true
		}
	}
	return false
}

func matchingDeleteEventReceivers(list []deleteEventSignalEntry, meta *ModelMeta) []DeleteSignalHook {
	modelSignalsMu.RLock()
	defer modelSignalsMu.RUnlock()
	if len(list) == 0 {
		return nil
	}
	var out []DeleteSignalHook
	for _, e := range list {
		if matchesModelSender(e.sender, meta) {
			out = append(out, e.fn)
		}
	}
	return out
}
