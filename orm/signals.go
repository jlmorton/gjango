package orm

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// PreInitEvent carries the payload for the PreInit signal.
type PreInitEvent struct {
	Sender *ModelMeta
	Args   []any
	Kwargs KV
}

// PostInitEvent carries the payload for the PostInit signal.
type PostInitEvent struct {
	Sender   *ModelMeta
	Instance Model
}

// PreSaveEvent carries the payload for the PreSave signal.
type PreSaveEvent struct {
	Ctx          context.Context
	DB           *conn.DB
	Sender       *ModelMeta
	Instance     Model
	Raw          bool
	Using        string
	UpdateFields []string
}

// PostSaveEvent carries the payload for the PostSave signal.
type PostSaveEvent struct {
	Ctx          context.Context
	DB           *conn.DB
	Sender       *ModelMeta
	Instance     Model
	Created      bool
	Raw          bool
	Using        string
	UpdateFields []string
}

// PreDeleteEvent carries the payload for the PreDelete signal.
type PreDeleteEvent struct {
	Ctx      context.Context
	DB       *conn.DB
	Sender   *ModelMeta
	Instance Model
	Origin   any
	Using    string
}

// PostDeleteEvent carries the payload for the PostDelete signal.
type PostDeleteEvent struct {
	Ctx      context.Context
	DB       *conn.DB
	Sender   *ModelMeta
	Instance Model
	Origin   any
	Using    string
}

// ClassPreparedEvent carries the payload for the ClassPrepared signal.
type ClassPreparedEvent struct {
	Sender *ModelMeta
}

// SignalResult pairs a receiver identifier with its return value or error.
type SignalResult struct {
	Receiver any
	Value    any
	Err      error
}

type signalConnectConfig struct {
	sender      *ModelMeta
	senderLabel string
	hasLabel    bool
	registry    *Registry
	isAsync     bool
	weak        bool
}

// SignalConnectOption configures Signal.Connect / Signal.Disconnect.
type SignalConnectOption func(*signalConnectConfig)

// WithSender filters the signal receiver to a specific *ModelMeta sender.
func WithSender(sender *ModelMeta) SignalConnectOption {
	return func(c *signalConnectConfig) {
		c.sender = sender
	}
}

// WithSenderLabel filters the signal receiver to a lazily-resolved "app_label.ModelName" sender.
func WithSenderLabel(label string) SignalConnectOption {
	return func(c *signalConnectConfig) {
		c.senderLabel = label
		c.hasLabel = true
	}
}

// WithSignalRegistry sets the Registry used to resolve lazy model references.
func WithSignalRegistry(reg *Registry) SignalConnectOption {
	return func(c *signalConnectConfig) {
		c.registry = reg
	}
}

// WithAsync marks the receiver as asynchronous (for SendRobust / ASend ordering).
func WithAsync() SignalConnectOption {
	return func(c *signalConnectConfig) {
		c.isAsync = true
	}
}

// WithWeak records weak-reference semantics metadata on the connection.
func WithWeak(weak bool) SignalConnectOption {
	return func(c *signalConnectConfig) {
		c.weak = weak
	}
}

type signalReceiver[E any] struct {
	id          uint64
	receiverKey any
	sender      *ModelMeta
	fn          func(E) (any, error)
	isAsync     bool
	weak        bool
}

// Signal implements Django-compatible synchronous and asynchronous signal dispatch.
type Signal[E any] struct {
	mu        sync.RWMutex
	nextID    uint64
	receivers []signalReceiver[E]
}

// NewSignal constructs a new Signal[E].
func NewSignal[E any]() *Signal[E] {
	return &Signal[E]{}
}

// Standard Django ORM model signals.
var (
	PreInit       = NewSignal[PreInitEvent]()
	PostInit      = NewSignal[PostInitEvent]()
	PreSave       = NewSignal[PreSaveEvent]()
	PostSave      = NewSignal[PostSaveEvent]()
	PreDelete     = NewSignal[PreDeleteEvent]()
	PostDelete    = NewSignal[PostDeleteEvent]()
	ClassPrepared = NewSignal[ClassPreparedEvent]()
)

func parseLazyModelLabel(label string) (string, string, error) {
	parts := strings.Split(label, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", dberr.NewFieldError(
			fmt.Sprintf("Invalid model reference '%s'. String model references must be of the form 'app_label.ModelName'.", label),
			nil,
		)
	}
	return parts[0], parts[1], nil
}

// Connect registers fn under receiverKey (any comparable identifier, or nil to use an auto key).
func (s *Signal[E]) Connect(receiverKey any, fn func(E) (any, error), opts ...SignalConnectOption) error {
	if fn == nil {
		return dberr.NewFieldError("signal receiver callback must not be nil", nil)
	}
	var cfg signalConnectConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.hasLabel {
		appLabel, modelName, err := parseLazyModelLabel(cfg.senderLabel)
		if err != nil {
			return err
		}
		reg := cfg.registry
		if reg == nil {
			reg = DefaultRegistry
		}
		if resolved, ok := reg.GetModel(appLabel, modelName); ok {
			cfg.sender = resolved
		} else {
			opKey := pendingSignalOpKey{
				signalPtr:   any(s),
				receiverKey: receiverKey,
				labelLower:  strings.ToLower(appLabel + "." + modelName),
			}
			reg.addPendingSignalOp(opKey, func(m *ModelMeta) {
				s.connectDirect(receiverKey, fn, m, cfg.isAsync, cfg.weak)
			})
			return nil
		}
	}
	s.connectDirect(receiverKey, fn, cfg.sender, cfg.isAsync, cfg.weak)
	return nil
}

func (s *Signal[E]) connectDirect(receiverKey any, fn func(E) (any, error), sender *ModelMeta, isAsync, weak bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := s.nextID
	if receiverKey == nil {
		receiverKey = id
	}
	s.receivers = append(s.receivers, signalReceiver[E]{
		id:          id,
		receiverKey: receiverKey,
		sender:      sender,
		fn:          fn,
		isAsync:     isAsync,
		weak:        weak,
	})
}

// Disconnect removes a registered receiver (or pending lazy connection). Returns true if a live receiver was removed.
func (s *Signal[E]) Disconnect(receiverKey any, opts ...SignalConnectOption) bool {
	var cfg signalConnectConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.hasLabel {
		appLabel, modelName, err := parseLazyModelLabel(cfg.senderLabel)
		if err != nil {
			return false
		}
		reg := cfg.registry
		if reg == nil {
			reg = DefaultRegistry
		}
		if resolved, ok := reg.GetModel(appLabel, modelName); ok {
			cfg.sender = resolved
		} else {
			opKey := pendingSignalOpKey{
				signalPtr:   any(s),
				receiverKey: receiverKey,
				labelLower:  strings.ToLower(appLabel + "." + modelName),
			}
			reg.removePendingSignalOp(opKey)
			return false
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < len(s.receivers); i++ {
		r := s.receivers[i]
		if r.receiverKey == receiverKey && (cfg.sender == nil || r.sender == cfg.sender) {
			s.receivers = append(s.receivers[:i], s.receivers[i+1:]...)
			return true
		}
	}
	return false
}

// ReceiverCount returns the number of currently connected receivers.
func (s *Signal[E]) ReceiverCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.receivers)
}

func matchesSignalSender(entrySender, sender *ModelMeta) bool {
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

// HasListeners reports whether any receiver matches sender.
func (s *Signal[E]) HasListeners(sender *ModelMeta) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.receivers {
		if matchesSignalSender(r.sender, sender) {
			return true
		}
	}
	return false
}

func (s *Signal[E]) matching(sender *ModelMeta) (syncList []signalReceiver[E], asyncList []signalReceiver[E]) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.receivers {
		if matchesSignalSender(r.sender, sender) {
			if r.isAsync {
				asyncList = append(asyncList, r)
			} else {
				syncList = append(syncList, r)
			}
		}
	}
	return syncList, asyncList
}

// Send dispatches event synchronously to all matching receivers, stopping on the first error.
func (s *Signal[E]) Send(sender *ModelMeta, event E) ([]SignalResult, error) {
	syncList, asyncList := s.matching(sender)
	all := append(syncList, asyncList...)
	if len(all) == 0 {
		return nil, nil
	}
	results := make([]SignalResult, 0, len(all))
	for _, r := range all {
		val, err := r.fn(event)
		if err != nil {
			return results, err
		}
		results = append(results, SignalResult{Receiver: r.receiverKey, Value: val})
	}
	return results, nil
}

// SendRobust dispatches event to all sync receivers then async receivers, capturing errors in SignalResult.Err.
func (s *Signal[E]) SendRobust(sender *ModelMeta, event E) []SignalResult {
	syncList, asyncList := s.matching(sender)
	if len(syncList) == 0 && len(asyncList) == 0 {
		return nil
	}
	results := make([]SignalResult, 0, len(syncList)+len(asyncList))
	for _, r := range syncList {
		val, err := r.fn(event)
		results = append(results, SignalResult{Receiver: r.receiverKey, Value: val, Err: err})
	}
	for _, r := range asyncList {
		val, err := r.fn(event)
		results = append(results, SignalResult{Receiver: r.receiverKey, Value: val, Err: err})
	}
	return results
}

// ASend dispatches event to sync receivers sequentially and async receivers concurrently,
// returning the first error if any.
func (s *Signal[E]) ASend(_ context.Context, sender *ModelMeta, event E) ([]SignalResult, error) {
	syncList, asyncList := s.matching(sender)
	if len(syncList) == 0 && len(asyncList) == 0 {
		return nil, nil
	}
	results := make([]SignalResult, 0, len(syncList)+len(asyncList))
	for _, r := range syncList {
		val, err := r.fn(event)
		if err != nil {
			return results, err
		}
		results = append(results, SignalResult{Receiver: r.receiverKey, Value: val})
	}
	if len(asyncList) > 0 {
		asyncRes := make([]SignalResult, len(asyncList))
		var wg sync.WaitGroup
		wg.Add(len(asyncList))
		for i, r := range asyncList {
			go func(idx int, rec signalReceiver[E]) {
				defer wg.Done()
				val, err := rec.fn(event)
				asyncRes[idx] = SignalResult{Receiver: rec.receiverKey, Value: val, Err: err}
			}(i, r)
		}
		wg.Wait()
		for _, res := range asyncRes {
			if res.Err != nil {
				return results, res.Err
			}
			results = append(results, res)
		}
	}
	return results, nil
}

// ASendRobust dispatches event to sync receivers sequentially and async receivers concurrently,
// capturing errors in SignalResult.Err.
func (s *Signal[E]) ASendRobust(_ context.Context, sender *ModelMeta, event E) []SignalResult {
	syncList, asyncList := s.matching(sender)
	if len(syncList) == 0 && len(asyncList) == 0 {
		return nil
	}
	results := make([]SignalResult, 0, len(syncList)+len(asyncList))
	for _, r := range syncList {
		val, err := r.fn(event)
		results = append(results, SignalResult{Receiver: r.receiverKey, Value: val, Err: err})
	}
	if len(asyncList) > 0 {
		asyncRes := make([]SignalResult, len(asyncList))
		var wg sync.WaitGroup
		wg.Add(len(asyncList))
		for i, r := range asyncList {
			go func(idx int, rec signalReceiver[E]) {
				defer wg.Done()
				val, err := rec.fn(event)
				asyncRes[idx] = SignalResult{Receiver: rec.receiverKey, Value: val, Err: err}
			}(i, r)
		}
		wg.Wait()
		results = append(results, asyncRes...)
	}
	return results
}

// InitModel constructs an instance of meta while dispatching PreInit and PostInit signals.
func InitModel(meta *ModelMeta, kwargs KV, args ...any) (Model, error) {
	if meta == nil {
		return nil, dberr.NewFieldError("ModelMeta must not be nil", nil)
	}
	if PreInit.HasListeners(meta) {
		kwCopy := make(KV, len(kwargs))
		for k, v := range kwargs {
			kwCopy[k] = v
		}
		if _, err := PreInit.Send(meta, PreInitEvent{Sender: meta, Args: args, Kwargs: kwCopy}); err != nil {
			return nil, err
		}
	}
	inst, err := meta.NewInstance()
	if err != nil {
		return nil, err
	}
	if len(args) > 0 {
		if err := InitModelPositional(inst, args...); err != nil {
			return nil, err
		}
	}
	for k, v := range kwargs {
		if f, fErr := meta.GetField(k); fErr == nil {
			if err := inst.SetFieldValue(f.Attname(), v); err != nil {
				return nil, err
			}
		} else if err := inst.SetFieldValue(k, v); err != nil {
			return nil, err
		}
	}
	if PostInit.HasListeners(meta) {
		if _, err := PostInit.Send(meta, PostInitEvent{Sender: meta, Instance: inst}); err != nil {
			return nil, err
		}
	}
	return inst, nil
}
