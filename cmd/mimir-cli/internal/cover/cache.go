package cover

import (
	"container/list"
	"image"
	"sync"
)

// Cache keeps the most recently used covers by link (FR-007). Only successful fetches go in.
type Cache struct {
	mu    sync.Mutex
	max   int
	order *list.List // front is most recent; values are *entry
	byKey map[string]*list.Element
}

type entry struct {
	link string
	img  image.Image
}

// NewCache returns a cache holding at most max covers.
func NewCache(max int) *Cache {
	return &Cache{max: max, order: list.New(), byKey: map[string]*list.Element{}}
}

// Get returns the cover for link and marks it as recently used.
func (c *Cache) Get(link string) (image.Image, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.byKey[link]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*entry).img, true
}

// Put stores the cover for link, evicting the least recently used one when full.
func (c *Cache) Put(link string, img image.Image) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.byKey[link]; ok {
		el.Value.(*entry).img = img
		c.order.MoveToFront(el)
		return
	}
	c.byKey[link] = c.order.PushFront(&entry{link: link, img: img})
	if c.order.Len() > c.max {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.byKey, last.Value.(*entry).link)
	}
}

// Len is the number of covers held.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
