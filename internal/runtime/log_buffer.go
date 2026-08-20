package runtime

import "sync"

type LogBuffer struct {
	mu      sync.Mutex
	events  []Event
	next    int
	wrapped bool
}

func NewLogBuffer(capacity int) *LogBuffer {
	if capacity <= 0 {
		capacity = defaultLogCapacity
	}
	return &LogBuffer{events: make([]Event, 0, capacity)}
}

func (b *LogBuffer) Append(event Event) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.events) < cap(b.events) {
		b.events = append(b.events, event)
		return
	}

	b.events[b.next] = event
	b.next = (b.next + 1) % cap(b.events)
	b.wrapped = true
}

func (b *LogBuffer) Snapshot() []Event {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.events) == 0 {
		return nil
	}

	out := make([]Event, 0, len(b.events))
	if !b.wrapped {
		out = append(out, b.events...)
		return out
	}

	out = append(out, b.events[b.next:]...)
	out = append(out, b.events[:b.next]...)
	return out
}
