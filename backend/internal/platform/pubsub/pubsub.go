// Package pubsub provides a tiny in-process publish/subscribe bus.
//
// It exists so a single-process backend (SQLite, no external broker) can
// broadcast mutation events — e.g. to SSE streams — without pulling in a
// messaging dependency. Every subscriber receives every published event.
package pubsub

import "sync"

const defaultBuffer = 64

// Bus delivers events to every active subscription.
//
// Publish never blocks: when a subscriber's buffer is full the event is
// dropped for that subscriber only. A dropped event costs the reader one
// invalidation hint, not data — the next mutation brings the consumer back
// in sync.
type Bus[T any] struct {
	mu   sync.Mutex
	subs map[*Subscription[T]]struct{}
}

// Subscription is one consumer's channel into a Bus. Close it when done so
// the Bus stops holding events for it.
type Subscription[T any] struct {
	events chan T
	bus    *Bus[T]
	once   sync.Once
}

// NewBus creates an empty Bus.
func NewBus[T any]() *Bus[T] {
	return &Bus[T]{subs: make(map[*Subscription[T]]struct{})}
}

// Subscribe registers a new subscription.
func (b *Bus[T]) Subscribe() *Subscription[T] {
	sub := &Subscription[T]{events: make(chan T, defaultBuffer), bus: b}
	b.mu.Lock()
	b.subs[sub] = struct{}{}
	b.mu.Unlock()
	return sub
}

// Publish hands event to every active subscription without blocking.
func (b *Bus[T]) Publish(event T) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for sub := range b.subs {
		select {
		case sub.events <- event:
		default:
		}
	}
}

// Events returns the subscription's receive channel. It is closed after Close.
func (s *Subscription[T]) Events() <-chan T {
	return s.events
}

// Close unsubscribes and closes the events channel; safe to call twice.
func (s *Subscription[T]) Close() {
	s.once.Do(func() {
		s.bus.mu.Lock()
		delete(s.bus.subs, s)
		s.bus.mu.Unlock()
		close(s.events)
	})
}
