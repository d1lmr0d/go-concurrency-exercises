//////////////////////////////////////////////////////////////////////
//
// Given is some code to cache key-value pairs from a database into
// the main memory (to reduce access time). Note that golang's map are
// not entirely thread safe. Multiple readers are fine, but multiple
// writers are not. Change the code to make this thread safe.
//

package main

import (
	"container/list"
	"sync"
	"testing"

	"golang.org/x/sync/singleflight"
)

// CacheSize determines how big the cache can grow
const CacheSize = 100

// KeyStoreCacheLoader is an interface for the KeyStoreCache
type KeyStoreCacheLoader interface {
	// Load implements a function where the cache should gets it's content from
	Load(string) string
}

type Page struct {
	Key   string
	Value string
}

// KeyStoreCache is a LRU cache for string key-value pairs
type KeyStoreCache struct {
	mu    sync.Mutex
	cache map[string]*list.Element
	pages list.List
	group singleflight.Group
	load  func(string) string
}

// New creates a new KeyStoreCache
func New(load KeyStoreCacheLoader) *KeyStoreCache {
	return &KeyStoreCache{
		load:  load.Load,
		cache: make(map[string]*list.Element),
	}
}

func (k *KeyStoreCache) get(key string) *Page {
	if e, ok := k.cache[key]; ok {
		k.pages.MoveToFront(e)
		return e.Value.(*Page)
	}
	return nil
}

// Get gets the key from cache, loads it from the source if needed
func (k *KeyStoreCache) Get(key string) string {
	val, _, _ := k.group.Do(key, func() (any, error) {
		k.mu.Lock()
		if pg := k.get(key); pg != nil {
			k.mu.Unlock()
			return pg.Value, nil
		}
		k.mu.Unlock()

		p := &Page{key, k.load(key)}

		k.mu.Lock()
		defer k.mu.Unlock()

		if pg := k.get(key); pg != nil {
			return pg.Value, nil
		}

		if len(k.cache) >= CacheSize {
			end := k.pages.Back()
			delete(k.cache, end.Value.(*Page).Key)
			k.pages.Remove(end)
		}

		k.pages.PushFront(p)
		k.cache[key] = k.pages.Front()

		return p.Value, nil
	})

	return val.(string)
}

// Loader implements KeyStoreLoader
type Loader struct {
	DB *MockDB
}

// Load gets the data from the database
func (l *Loader) Load(key string) string {
	val, err := l.DB.Get(key)
	if err != nil {
		panic(err)
	}

	return val
}

func run(t *testing.T) (*KeyStoreCache, *MockDB) {
	loader := Loader{
		DB: GetMockDB(),
	}
	cache := New(&loader)

	RunMockServer(cache, t)

	return cache, loader.DB
}

func main() {
	run(nil)
}
