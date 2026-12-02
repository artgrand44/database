package artdb

import (
	"fmt"
	"hash/fnv"
	"sync"
	"sync/atomic"
	"time"
)

type Node struct {
	next      *Node
	prev      *Node
	key       string
	value     *DocumentSet
	timestamp time.Time
}

type Cache struct {
	segments   []*Segment
	count      atomic.Int32
	references atomic.Int32
	limit      int32
}

type Segment struct {
	index map[string]*Node
	first *Node
	last  *Node
	limit int32
	ttl   time.Duration
	lock  sync.Mutex
	cache *Cache
}

const DEFAULT_SEGMENT_COUNT = 64

var cacheGets atomic.Int32
var cacheHits atomic.Int32
var cacheDeletes atomic.Int32

func newCache(segmentCount int, limit int, ttl time.Duration) *Cache {
	cache := &Cache{segments: make([]*Segment, 0), count: atomic.Int32{}, limit: int32(limit), references: atomic.Int32{}}

	for range segmentCount {
		cache.segments = append(cache.segments, &Segment{index: make(map[string]*Node), limit: int32(limit / segmentCount), ttl: ttl, lock: sync.Mutex{}, cache: cache})
	}
	return cache
}

func buildCacheKey(sql string, args []any) string {
	return fmt.Sprintf("sql: %s args: %v", sql, args)
}

func (this *Cache) add(sql string, args []any, set *DocumentSet) {
	key := buildCacheKey(sql, args)

	this.segments[this.hash(key)].add(key, set)
}

func (this *Cache) Close() error {
	for _, segment := range this.segments {
		segment.close()
	}

	return nil
}

func (this *Cache) get(sql string, args []any) (*DocumentSet, bool) {
	key := buildCacheKey(sql, args)

	return this.segments[this.hash(key)].get(key)
}

func (this *Cache) hash(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32() % uint32(len(this.segments))
}

func getHitRatio() int32 {
	if cacheGets.Load() == 0 {
		return 0
	}

	return (cacheHits.Load() * 100) / cacheGets.Load()
}

func (this *Segment) add(key string, set *DocumentSet) {
	this.lock.Lock()
	defer this.lock.Unlock()

	if node, found := this.index[key]; found {
		node.value = set
		node.timestamp = time.Now()
		this.moveToEnd(node)
	} else {
		node := &Node{key: key, value: set, timestamp: time.Now()}

		this.index[key] = node
		this.addToList(node)

		count := this.cache.count.Add(1)

		if len(this.index) > int(this.limit) || count > this.cache.limit {
			cacheDeletes.Add(1)
			oldest := this.first
			this.removeFromList(oldest)
			delete(this.index, oldest.key)
			this.cache.count.Add(-1)
		}
	}
}

func (this *Segment) addToList(node *Node) {
	node.next = nil
	node.prev = this.last

	if this.first == nil {
		this.first = node
	}

	if this.last != nil {
		this.last.next = node
	}

}

func (this *Segment) close() {

}
func (this *Segment) get(key string) (*DocumentSet, bool) {
	this.lock.Lock()
	defer this.lock.Unlock()

	cacheGets.Add(1)

	if node, success := this.index[key]; success {
		if time.Since(node.timestamp) > this.ttl {
			this.removeFromList(node)
			delete(this.index, node.key)
			this.cache.count.Add(-1)
			cacheDeletes.Add(1)

			return nil, false
		} else {
			this.moveToEnd(node)
			cacheHits.Add(1)

			return node.value, success
		}
	}

	return nil, false
}

func (this *Segment) moveToEnd(node *Node) {
	this.removeFromList(node)
	this.addToList(node)
}

func (this *Segment) removeFromList(node *Node) {
	if node.prev != nil {
		node.prev.next = node.next
	}

	if node.next != nil {
		node.next.prev = node.prev
	}

	if this.first == node {
		this.first = nil
	}

	if this.last == node {
		this.last = node.prev
	}
}
