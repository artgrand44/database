package artdb

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func TestRouter(t *testing.T) {
	fmt.Println("Start TestRouter")

	initAll()
	go startServer()

	router := createRouter("router", "admin", "admin")
	cargs := ClientArgs{sql: "select a from b", shard: "", parameters: make([]any, 0)}

	stopFlag := atomic.Bool{}

	go sendServerPings(t, &stopFlag)
	time.Sleep(10 * time.Second)

	result, err := router.post("/execute", cargs.save())

	if err != nil {
		t.Errorf("error from post %v", err)
	}

	if string(result) != "success" {
		t.Errorf("Bad result from rest call")
	}

	fmt.Println("Router test success")
	stopFlag.Store(true)
	router.discoveryHandler.Close()
}

func sendServerPings(t *testing.T, stopFlag *atomic.Bool) {
	for range 1000 {
		sendInBackground(t, "router", 8082, stopFlag)
	}
}
