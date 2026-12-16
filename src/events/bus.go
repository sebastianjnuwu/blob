package events

import (
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
)

// EventType identifies the kind of internal event.
type EventType string

const (
	BlobUploaded       EventType = "blob.uploaded"
	BlobDeleted        EventType = "blob.deleted"
	BlobExpired        EventType = "blob.expired"
	MultipartCompleted EventType = "multipart.completed"
	SignedURLCreated   EventType = "signed_url.created"
)

// Event is an internal, in-process event carrying the context of an action.
type Event struct {
	Type      EventType
	BlobID    uuid.UUID
	Bucket    string
	Filename  string
	Size      int64
	Timestamp time.Time
	Data      map[string]interface{}
}

// Handler receives published events.
type Handler func(Event)

type subscription struct {
	id      uint64
	handler Handler
}

// Bus is a lightweight in-process pub/sub for internal events. It enables
// logging, metrics and future plugins without coupling callers.
type Bus struct {
	mu       sync.RWMutex
	nextID   uint64
	handlers map[EventType][]subscription
}

// NewBus creates an empty event bus.
func NewBus() *Bus {
	return &Bus{handlers: make(map[EventType][]subscription)}
}

// Subscribe registers a handler for an event type and returns an unsubscribe func.
func (b *Bus) Subscribe(t EventType, h Handler) func() {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.handlers[t] = append(b.handlers[t], subscription{id: id, handler: h})
	b.mu.Unlock()

	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		subs := b.handlers[t]
		for i, existing := range subs {
			if existing.id == id {
				b.handlers[t] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
	}
}

// Publish delivers the event to all handlers asynchronously.
func (b *Bus) Publish(e Event) {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	b.mu.RLock()
	subs := b.handlers[e.Type]
	handlers := make([]Handler, len(subs))
	for i, s := range subs {
		handlers[i] = s.handler
	}
	b.mu.RUnlock()

	for _, h := range handlers {
		go func(handler Handler, ev Event) {
			defer func() {
				if rec := recover(); rec != nil {
					// a panicking handler must not take the process down
					log.Printf("events: handler panic for %s: %v", ev.Type, rec)
				}
			}()
			handler(ev)
		}(h, e)
	}
}

// Default is the process-wide event bus used by services.
var Default = NewBus()
