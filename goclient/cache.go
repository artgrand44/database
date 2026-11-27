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
	segments []*Segment
}

type Segment struct {
	index map[string]*Node
	first *Node
	last  *Node
	limit int
	ttl   time.Duration
	lock  sync.Mutex
}

const nbuckets = 64

var cacheGets atomic.Int32
var cacheHits atomic.Int32

func hash(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32() % nbuckets
}

func newCache(limit int, ttl time.Duration) *Cache {
	segments := make([]*Segment, 0)

	for range nbuckets {
		segments = append(segments, &Segment{index: make(map[string]*Node), limit: limit / nbuckets, ttl: ttl, lock: sync.Mutex{}})
	}
	return &Cache{segments: segments}
}

func buildCacheKey(sql string, args []any) string {
	return fmt.Sprintf("sql: %s args: %v", sql, args)
}

func (this *Cache) add(sql string, args []any, set *DocumentSet) {
	key := buildCacheKey(sql, args)

	this.segments[hash(key)].add(key, set)
}

func (this *Cache) get(sql string, args []any) (*DocumentSet, bool) {
	key := buildCacheKey(sql, args)

	return this.segments[hash(key)].get(key)
}

func (this *Cache) size() int {
	total := 0

	for _, segment := range this.segments {
		total += segment.size()
	}

	return total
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

		if len(this.index) > this.limit {
			oldest := this.first
			this.removeFromList(oldest)
			delete(this.index, oldest.key)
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

func (this *Segment) get(key string) (*DocumentSet, bool) {
	this.lock.Lock()
	defer this.lock.Unlock()

	cacheGets.Add(1)

	if node, success := this.index[key]; success {
		if time.Since(node.timestamp) > this.ttl {
			this.removeFromList(node)
			delete(this.index, node.key)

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

func (this *Segment) size() int {
	this.lock.Lock()
	defer this.lock.Unlock()

	return len(this.index)
}
