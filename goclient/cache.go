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

type NodeList struct {
	first *Node
	last  *Node
}
type Cache struct {
	segments   []*Segment
	count      atomic.Int32
	references atomic.Int32
	limit      int32
	closed     atomic.Bool
}

type Segment struct {
	index map[string]*Node
	list  *NodeList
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
	cache := &Cache{segments: make([]*Segment, 0), count: atomic.Int32{}, limit: int32(limit), references: atomic.Int32{}, closed: atomic.Bool{}}

	for range segmentCount {
		segment := &Segment{index: make(map[string]*Node), limit: int32(limit / segmentCount), ttl: ttl, lock: sync.Mutex{}, cache: cache, list: &NodeList{}}
		cache.segments = append(cache.segments, segment)
	}

	cache.closed.Store(false)
	go cache.cleanup()

	return cache
}

func buildCacheKey(sql string, args []any) string {
	return fmt.Sprintf("sql: %s args: %v", sql, args)
}

func (this *Cache) add(sql string, args []any, set *DocumentSet) {
	key := buildCacheKey(sql, args)

	this.segments[this.hash(key)].add(key, set)
}

func (this *Cache) cleanup() {
	for !this.closed.Load() {
		for _, segment := range this.segments {
			segment.cleanup()
		}

		time.Sleep(10 * time.Second)
	}

	fmt.Println("****exit cleanup")
}

func (this *Cache) Close() error {
	this.closed.Store(true)
	fmt.Println("set closed")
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
		this.list.remove(node)
		this.list.add(node)
	} else {
		node := &Node{key: key, value: set, timestamp: time.Now()}

		this.index[key] = node
		this.list.add(node)

		count := this.cache.count.Add(1)

		if len(this.index) > int(this.limit) || count > this.cache.limit {
			this.remove(this.list.first)
		}
	}
}

func (this *Segment) cleanup() {
	this.lock.Lock()
	defer this.lock.Unlock()

	for _, node := range this.index {
		if time.Since(node.timestamp) > this.ttl {
			this.remove(node)
		}
	}
}

func (this *Segment) get(key string) (*DocumentSet, bool) {
	this.lock.Lock()
	defer this.lock.Unlock()

	cacheGets.Add(1)

	if node, success := this.index[key]; success {
		if time.Since(node.timestamp) > this.ttl {
			this.remove(node)

			return nil, false
		} else {
			this.list.remove(node)
			this.list.add(node)
			cacheHits.Add(1)

			return node.value, success
		}
	}

	return nil, false
}

func (this *Segment) remove(node *Node) {
	cacheDeletes.Add(1)
	this.list.remove(node)
	delete(this.index, node.key)
	this.cache.count.Add(-1)
}

func (this *NodeList) add(node *Node) {
	node.next = nil
	node.prev = this.last

	if this.first == nil {
		this.first = node
	}

	if this.last != nil {
		this.last.next = node
	}

}

func (this *NodeList) remove(node *Node) {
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
