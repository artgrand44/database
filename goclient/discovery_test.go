package artdb

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func testDiscovery(t *testing.T) {
	fmt.Println("Start TestDiscovery")

	pollDelay = 50 * time.Microsecond
	checkDelay = 5 * time.Second

	const cluster = "mycluster"
	const first = "127.0.0.51:8083"
	const cirst = "127.0.0.51:8084"

	initAll()

	handler := createDiscoveryHandler(cluster)
	handler.ttl = 1000 * time.Millisecond

	time.Sleep(5 * time.Second)
	fmt.Println("after create")

	for range 10 {
		sendPing(t, cluster, 8083)
	}

	if handler.getServerCount() != 1 {
		t.Errorf("wrong server count")
	}

	for range 10 {
		sendPing(t, cluster, 8084)
	}

	count := handler.getServerCount()

	fmt.Println("Got count")

	if count != 2 {
		t.Errorf("wrong second server count %v", count)
	}

	server1, _ := handler.GetServer()
	server2, _ := handler.GetServer()

	if server1 == server2 {
		t.Errorf("both servers match ")
	}

	fmt.Println("count ", len(handler.servers))
	fmt.Println("call sendInBackground")

	stopFlag := &atomic.Bool{}

	go sendInBackground(t, cluster, 8084, stopFlag)

	for len(handler.servers) != 1 {
		time.Sleep(1 * time.Second)
	}

	fmt.Println("Call close")
	handler.Close()

	if len(handler.servers) != 1 {
		t.Errorf("not killed")
	}

	stopFlag.Store(true)
	fmt.Println("Success")
}
