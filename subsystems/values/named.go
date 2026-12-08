package values

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Named indexes initialized I/O-backed instances. A removed instance already
// obtained by a caller remains valid. The zero value is ready to use.
type Named[T any] struct {
	mu    sync.RWMutex
	items map[string]T
}

func NewNamed[T any]() *Named[T] { return &Named[T]{} }

func (n *Named[T]) Register(name string, item T) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("instance name is empty")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, exists := n.items[name]; exists {
		return fmt.Errorf("instance %q is already registered", name)
	}
	if n.items == nil {
		n.items = make(map[string]T)
	}
	n.items[name] = item
	return nil
}

func (n *Named[T]) Get(name string) (T, bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	item, ok := n.items[name]
	return item, ok
}

func (n *Named[T]) Remove(name string) (T, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	item, ok := n.items[name]
	delete(n.items, name)
	return item, ok
}

func (n *Named[T]) Keys() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return slices.Sorted(maps.Keys(n.items))
}
