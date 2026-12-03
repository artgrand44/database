package artdb

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Message struct {
	Cluster string
	Shard   string
	Port    int
	Started bool
}

type DiscoveryHandler struct {
	lock       *sync.RWMutex
	servers    []string
	timestamps map[string]int64
	cluster    string
	slot       int
	id         int32
	ttl        time.Duration
}

var handlers map[string]*DiscoveryHandler = make(map[string]*DiscoveryHandler)
var handlersLock sync.Mutex
var connection *net.UDPConn
var stopping atomic.Bool
var pollDelay = 2 * time.Second
var checkDelay = 30 * time.Second
var trace = false
var nextId atomic.Int32

const serverTTL = 2 * time.Minute

func createDiscoveryHandler(cluster string) *DiscoveryHandler {
	handlersLock.Lock()

	handler, found := handlers[cluster]

	if !found {
		handler = &DiscoveryHandler{cluster: cluster, lock: &sync.RWMutex{}, timestamps: make(map[string]int64), id: nextId.Add(1), ttl: serverTTL}
		handlers[cluster] = handler
	}

	handlersLock.Unlock()

	return handler
}

func (this *DiscoveryHandler) getServerCount() int {
	this.lock.RLock()
	defer this.lock.RUnlock()

	return len(this.servers)
}

func (this *DiscoveryHandler) GetServer() (string, bool) {
	this.lock.RLock()
	defer this.lock.RUnlock()

	if len(this.servers) == 0 {
		this.print("No drivers")
		return "", false
	}

	this.slot = (this.slot + 1) % len(this.servers)

	return this.servers[this.slot], true
}

func checkTimeouts() {
	for !stopping.Load() {
		handlersLock.Lock()

		list := slices.Collect(maps.Values(handlers))

		handlersLock.Unlock()

		now := time.Now().UnixMilli()

		for _, handler := range list {
			handler.lock.Lock()

			for uri, timeout := range handler.timestamps {
				if timeout < now {
					delete(handler.timestamps, uri)

					idx := slices.Index(handler.servers, uri)
					handler.servers = slices.Delete(handler.servers, idx, idx+1)

					if trace && strings.Contains(uri, "8080") {
						xxx := time.UnixMilli(timeout).Format("2006-01-02 15:04:05")
						handler.print("Delete for " + uri + " timeout " + xxx)
					}

				}
			}

			handler.lock.Unlock()
		}

		time.Sleep(checkDelay)
	}
}

func (this *DiscoveryHandler) deleteServer(uri string) {
	this.lock.Lock()

	if trace && strings.Contains(uri, "8080") {
		this.print("delete " + uri)
	}

	delete(this.timestamps, uri)

	idx := slices.Index(this.servers, uri)

	if idx != -1 {
		this.servers = slices.Delete(this.servers, idx, idx+1)
	}

	this.lock.Unlock()

}

func (this *DiscoveryHandler) print(caption string) {
	fmt.Println(time.Now().Format("2006-01-02 15:04:05"), this.cluster+"-", this.id, " ", caption, " ")
}
func convertToURI(addr *net.UDPAddr, port int) string {
	host := addr.IP.String()

	if addr.IP.To4() == nil && addr.IP.To16() != nil {
		host = fmt.Sprintf("[%s]", host)
	}

	return fmt.Sprintf("%s:%d", host, port)
}

func poll() {
	for !stopping.Load() {
		buf := make([]byte, 1024)

		if len, remoteAddr, err := connection.ReadFromUDP(buf); err != nil {
			fmt.Println("Error reading:", err)
			continue
		} else {
			var message Message

			if err := json.Unmarshal(buf[:len], &message); err != nil {
				fmt.Println("Error unmarshalling:", err)
				continue
			}

			handlersLock.Lock()

			handler, found := handlers[message.Cluster]

			if !found {
				handler = &DiscoveryHandler{cluster: message.Cluster, lock: &sync.RWMutex{}, timestamps: make(map[string]int64), id: nextId.Add(1), ttl: serverTTL}
				handlers[message.Cluster] = handler

				if trace {
					handler.print("create handler in poll " + handler.ttl.String())
				}
			}

			handlersLock.Unlock()
			handler.lock.Lock()

			var uri = convertToURI(remoteAddr, message.Port)

			if _, found := handler.timestamps[uri]; !found {
				handler.servers = append(handler.servers, uri)
			}

			handler.timestamps[uri] = time.Now().UnixMilli() + handler.ttl.Milliseconds()

			if trace && strings.Contains(uri, "8080") {
				xxx := time.UnixMilli(handler.timestamps[uri]).Format("2006-01-02 15:04:05")
				handler.print("Got ping for " + uri + " set timestamp to " + xxx + " TTL" + handler.ttl.String())
			}

			handler.lock.Unlock()
		}

		time.Sleep(pollDelay)
	}

}

func initDiscovery() {

	// Replace with your multicast or broadcast address
	addr := "224.0.0.1:4445" // Example multicast group

	// Resolve the UDP address
	udpAddr, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		panic(err)
	}

	// Listen on the group address and port
	if conn, err := net.ListenUDP("udp4", udpAddr); err != nil {
		panic(err)
	} else {
		connection = conn
	}

	go poll()
	go checkTimeouts()

}

func stopDiscovery() {
	stopping.Store(true)
}
