package artdb

import (
	"encoding/json"
	"fmt"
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
	connection *net.UDPConn
	id         int32
	ttl        time.Duration
	stopping   atomic.Bool
}

var handlers map[string]*DiscoveryHandler = make(map[string]*DiscoveryHandler)
var handlersLock sync.Mutex
var pollDelay = 2 * time.Second
var checkDelay = 30 * time.Second
var trace = false
var nextId atomic.Int32
var stopDiscovery atomic.Bool

const serverTTL = 2 * time.Minute

func createDiscoveryHandler(cluster string) *DiscoveryHandler {
	handlersLock.Lock()

	handler, found := handlers[cluster]

	if !found {
		handler = &DiscoveryHandler{cluster: cluster, lock: &sync.RWMutex{}, timestamps: make(map[string]int64), stopping: atomic.Bool{}, ttl: serverTTL}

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
			handler.connection = conn
		}

		handler.id = nextId.Add(1)

		go handler.poll()
		go handler.checkTimeouts()

	}

	handlersLock.Unlock()

	return handler
}

func (this *DiscoveryHandler) checkTimeouts() {
	for !this.stopping.Load() {
		this.lock.Lock()

		now := time.Now().UnixMilli()

		for uri, timeout := range this.timestamps {
			if timeout < now {
				delete(this.timestamps, uri)

				idx := slices.Index(this.servers, uri)
				this.servers = slices.Delete(this.servers, idx, idx+1)

				if trace && strings.Contains(uri, "8080") {
					xxx := time.UnixMilli(timeout).Format("2006-01-02 15:04:05")
					this.print("Delete for " + uri + " timeout " + xxx)
				}
			}
		}

		this.lock.Unlock()
	}

	time.Sleep(checkDelay)

}

func (this *DiscoveryHandler) convertToURI(addr *net.UDPAddr, port int) string {
	host := addr.IP.String()

	if addr.IP.To4() == nil && addr.IP.To16() != nil {
		host = fmt.Sprintf("[%s]", host)
	}

	return fmt.Sprintf("%s:%d", host, port)
}

func (this *DiscoveryHandler) Close() error {
	fmt.Println("in close")
	this.stopping.Store(true)
	stopDiscovery.Store(true)
	return nil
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

func (this *DiscoveryHandler) getServerCount() int {
	this.lock.RLock()
	defer this.lock.RUnlock()

	return len(this.servers)
}

func (this *DiscoveryHandler) poll() {
	for !this.stopping.Load() {
		buf := make([]byte, 1024)

		if len, remoteAddr, err := this.connection.ReadFromUDP(buf); err != nil {
			fmt.Println("Error reading:", err)
			continue
		} else {
			var message Message

			if err := json.Unmarshal(buf[:len], &message); err != nil {
				fmt.Println("err ", err)
			}
			if message.Cluster == this.cluster {
				this.lock.Lock()

				var uri = this.convertToURI(remoteAddr, message.Port)

				if _, found := this.timestamps[uri]; !found {
					this.servers = append(this.servers, uri)
				}

				this.timestamps[uri] = time.Now().UnixMilli() + this.ttl.Milliseconds()

				if trace && strings.Contains(uri, "8080") {
					xxx := time.UnixMilli(this.timestamps[uri]).Format("2006-01-02 15:04:05")
					this.print("Got ping for " + uri + " set timestamp to " + xxx + " TTL" + this.ttl.String())
				}

				this.lock.Unlock()
			}

		}

		time.Sleep(pollDelay)
	}

	fmt.Println("after")
}

func initDiscovery() {

}

func (this *DiscoveryHandler) print(caption string) {
	fmt.Println(time.Now().Format("2006-01-02 15:04:05"), this.cluster+"-", this.id, " ", caption, " ")
}
