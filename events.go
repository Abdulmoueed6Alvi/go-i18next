package i18next

import (
	"reflect"
	"strings"
)

// Listener gets an event's arguments; a "*" listener gets the event name first.
type Listener func(args ...any)

type listenerEntry struct {
	fn Listener
	id uintptr
}

// EventEmitter is on / off / once / emit, like i18next's.
type EventEmitter struct {
	observers map[string][]listenerEntry
}

// On calls listener for each space-separated event.
func (e *EventEmitter) On(events string, listener Listener) {
	if e.observers == nil {
		e.observers = map[string][]listenerEntry{}
	}
	id := reflect.ValueOf(listener).Pointer()
	for _, ev := range strings.Split(events, " ") {
		if ev != "" {
			e.observers[ev] = append(e.observers[ev], listenerEntry{listener, id})
		}
	}
}

// Off removes all listeners of an event (listener nil) or one listener.
func (e *EventEmitter) Off(event string, listener Listener) {
	if listener == nil {
		delete(e.observers, event)
		return
	}
	id := reflect.ValueOf(listener).Pointer()
	list := e.observers[event]
	for i, l := range list {
		if l.id == id {
			e.observers[event] = append(list[:i:i], list[i+1:]...)
			return
		}
	}
}

// Once calls listener the first time the event happens.
func (e *EventEmitter) Once(event string, listener Listener) {
	var wrapper Listener
	wrapper = func(args ...any) {
		e.Off(event, wrapper)
		listener(args...)
	}
	e.On(event, wrapper)
}

// Emit calls the listeners of an event.
func (e *EventEmitter) Emit(event string, args ...any) {
	for _, l := range append([]listenerEntry(nil), e.observers[event]...) {
		l.fn(args...)
	}
	for _, l := range append([]listenerEntry(nil), e.observers["*"]...) {
		l.fn(append([]any{event}, args...)...)
	}
}
