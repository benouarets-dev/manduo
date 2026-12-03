package blobs

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// Memory ist ein Objektspeicher im Arbeitsspeicher für Tests.
type Memory struct {
	mu      sync.Mutex
	objects map[string]memoryObject
}

type memoryObject struct {
	data     []byte
	modified time.Time
}

func NewMemory() *Memory { return &Memory{objects: map[string]memoryObject{}} }

func (m *Memory) Put(_ context.Context, key string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = memoryObject{append([]byte(nil), data...), time.Now()}
	return nil
}

func (m *Memory) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objects[key]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), o.data...), nil
}

func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

func (m *Memory) List(_ context.Context, prefix string, fn func(Object) error) error {
	m.mu.Lock()
	var out []Object
	for k, o := range m.objects {
		if strings.HasPrefix(k, prefix) {
			out = append(out, Object{Key: k, LastModified: o.modified})
		}
	}
	m.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	for _, o := range out {
		if err := fn(o); err != nil {
			return err
		}
	}
	return nil
}

// Age setzt alle Objekte in die Vergangenheit, damit das Aufräumen sie erfasst.
func (m *Memory) Age(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, o := range m.objects {
		o.modified = o.modified.Add(-d)
		m.objects[k] = o
	}
}

// Keys liefert alle Schlüssel, sortiert.
func (m *Memory) Keys() []string {
	var keys []string
	_ = m.List(context.Background(), "", func(o Object) error { keys = append(keys, o.Key); return nil })
	return keys
}
