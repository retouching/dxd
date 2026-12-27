package cache

import (
	"bytes"
	"context"
	"sync"
	"time"
)

const sweepEvery = time.Minute

type entry struct {
	count   int64
	value   []byte
	expires time.Time
}

type memory struct {
	mutex     sync.Mutex
	entries   map[string]entry
	nextSweep time.Time
	now       func() time.Time
}

func newMemory(now func() time.Time) *memory { return &memory{entries: map[string]entry{}, now: now} }

// lookup returns a live entry. The caller holds the mutex.
func (m *memory) lookup(key string, now time.Time) (entry, bool) {
	if now.After(m.nextSweep) {
		for name, old := range m.entries {
			if !now.Before(old.expires) {
				delete(m.entries, name)
			}
		}
		m.nextSweep = now.Add(sweepEvery)
	}
	found, ok := m.entries[key]
	if !ok || !now.Before(found.expires) {
		return entry{}, false
	}
	return found, true
}

func (m *memory) take(_ context.Context, key string, limit Limit) (count int64, left time.Duration, err error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	now := m.now()
	current, found := m.lookup(key, now)
	current.count++
	if !found || (limit.Block && current.count == limit.Max) {
		current.expires = now.Add(limit.Window)
	}
	m.entries[key] = current
	return current.count, current.expires.Sub(now), nil
}

func (m *memory) refund(_ context.Context, key string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if current, found := m.lookup(key, m.now()); found && current.count > 0 {
		current.count--
		m.entries[key] = current
	}
	return nil
}

func (m *memory) get(_ context.Context, key string) (value []byte, found bool, err error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	current, found := m.lookup(key, m.now())
	return bytes.Clone(current.value), found, nil
}

func (m *memory) set(_ context.Context, key string, value []byte, lifetime time.Duration) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	now := m.now()
	m.lookup(key, now)
	m.entries[key] = entry{value: bytes.Clone(value), expires: now.Add(lifetime)}
	return nil
}

func (m *memory) add(_ context.Context, key string, lifetime time.Duration) (added bool, err error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	now := m.now()
	if _, found := m.lookup(key, now); found {
		return false, nil
	}
	m.entries[key] = entry{expires: now.Add(lifetime)}
	return true, nil
}

func (m *memory) remove(_ context.Context, key string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	delete(m.entries, key)
	return nil
}

func (*memory) close() error { return nil }
