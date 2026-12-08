package documents

import "slices"

type Ring[T any] struct {
	items     []T
	current   int
	alternate int
}

func (r *Ring[T]) Add(item T) int {
	r.items = append(r.items, item)
	id := len(r.items)
	r.alternate, r.current = r.current, id
	return id
}

func (r *Ring[T]) Current() T { return r.Get(r.current) }

func (r *Ring[T]) Get(id int) T {
	if id > 0 && id <= len(r.items) {
		return r.items[id-1]
	}
	var zero T
	return zero
}

func (r *Ring[T]) List() []T { return slices.Clone(r.items) }

func (r *Ring[T]) Switch(id int) bool {
	if id == r.current || id <= 0 || id > len(r.items) {
		return false
	}
	r.alternate, r.current = r.current, id
	return true
}

func (r *Ring[T]) Cycle(delta int) bool {
	n := len(r.items)
	if n < 2 {
		return false
	}
	return r.Switch(((r.current-1+delta)%n+n)%n + 1)
}

func (r *Ring[T]) Alternate() bool { return r.Switch(r.alternate) }
