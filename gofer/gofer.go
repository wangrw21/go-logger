// Copyright (c) 2023, donnie <donnie4w@gmail.com>
// All rights reserved.
// This file contains adapted code from github.com/donnie4w/gofer.
// See LICENSE in this directory for license terms.

package gofer

import (
	"container/list"
	"errors"
	"sync"
)

var errNilBuffer = errors.New("write to nil buffer")

var bufferPool = sync.Pool{New: func() any { return new(Buffer) }}

type Buffer []byte

func NewBuffer() *Buffer {
	return new(Buffer)
}

func NewBufferWithCapacity(capacity int) *Buffer {
	b := make(Buffer, 0, capacity)
	return &b
}

func NewBufferByPool() *Buffer {
	b := bufferPool.Get().(*Buffer)
	*b = (*b)[:0]
	return b
}

func (b *Buffer) Reset() {
	if b != nil {
		*b = (*b)[:0]
	}
}

func (b *Buffer) Write(p []byte) (int, error) {
	if b == nil {
		return 0, errNilBuffer
	}
	*b = append(*b, p...)
	return len(p), nil
}

func (b *Buffer) WriteString(s string) (int, error) {
	if b == nil {
		return 0, errNilBuffer
	}
	*b = append(*b, s...)
	return len(s), nil
}

func (b *Buffer) WriteByte(c byte) error {
	if b == nil {
		return errNilBuffer
	}
	*b = append(*b, c)
	return nil
}

func (b *Buffer) Bytes() []byte {
	if b == nil {
		return nil
	}
	return []byte(*b)
}

func (b *Buffer) Free() {
	if b != nil {
		b.Reset()
		bufferPool.Put(b)
	}
}

type Pool[T any] struct {
	pool  sync.Pool
	reset func(*T)
}

func NewPool[T any](constructor func() *T, reset func(*T)) *Pool[T] {
	if constructor == nil {
		constructor = func() *T { return new(T) }
	}
	return &Pool[T]{
		pool:  sync.Pool{New: func() any { return constructor() }},
		reset: reset,
	}
}

func (p *Pool[T]) Get() *T {
	item := p.pool.Get().(*T)
	if p.reset != nil {
		p.reset(item)
	}
	return item
}

func (p *Pool[T]) Put(item **T) bool {
	if item == nil || *item == nil {
		return false
	}
	p.pool.Put(*item)
	*item = nil
	return true
}

const limitHashMapSegments = 64

type limitHashMapEntry[K ~uintptr, V any] struct {
	key   K
	value V
}

type limitHashMapSegment[K ~uintptr, V any] struct {
	mu       sync.RWMutex
	entries  map[K]*list.Element
	order    *list.List
	capacity int
}

type LimitHashMap[K ~uintptr, V any] struct {
	segments []limitHashMapSegment[K, V]
}

func NewLimitHashMap[K ~uintptr, V any](capacity int) *LimitHashMap[K, V] {
	perSegment := capacity / limitHashMapSegments
	if perSegment < 1 {
		perSegment = 1
	}
	m := &LimitHashMap[K, V]{
		segments: make([]limitHashMapSegment[K, V], limitHashMapSegments),
	}
	for i := range m.segments {
		m.segments[i] = limitHashMapSegment[K, V]{
			entries:  make(map[K]*list.Element),
			order:    list.New(),
			capacity: perSegment,
		}
	}
	return m
}

func (m *LimitHashMap[K, V]) Get(key K) (value V, ok bool) {
	segment := m.segment(key)
	segment.mu.RLock()
	defer segment.mu.RUnlock()
	if element, exists := segment.entries[key]; exists {
		return element.Value.(*limitHashMapEntry[K, V]).value, true
	}
	return
}

func (m *LimitHashMap[K, V]) Put(key K, value V) (previous V, replaced bool) {
	segment := m.segment(key)
	segment.mu.Lock()
	defer segment.mu.Unlock()
	if element, exists := segment.entries[key]; exists {
		entry := element.Value.(*limitHashMapEntry[K, V])
		previous, replaced = entry.value, true
		entry.value = value
		return
	}
	if segment.order.Len() >= segment.capacity {
		if oldest := segment.order.Back(); oldest != nil {
			segment.order.Remove(oldest)
			delete(segment.entries, oldest.Value.(*limitHashMapEntry[K, V]).key)
		}
	}
	element := segment.order.PushFront(&limitHashMapEntry[K, V]{key: key, value: value})
	segment.entries[key] = element
	return
}

func (m *LimitHashMap[K, V]) segment(key K) *limitHashMapSegment[K, V] {
	index := (uintptr(key) >> 4) % uintptr(len(m.segments))
	return &m.segments[index]
}
