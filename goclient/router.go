package artdb

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/gzip"
	"golang.org/x/net/http2"
)

const NETWORK_ERROR = "There was a network error"

var totalPuts atomic.Int32
var totalEntries atomic.Int32
var totalWaitTime atomic.Int64

type BatchEntry struct {
	path   string
	body   []byte
	result []byte
	err    error
	done   bool
	waiter *sync.WaitGroup
	start  time.Time
}

type Router struct {
	discoveryHandler *DiscoveryHandler
	user             string
	password         string
	cluster          string
	currentBatch     []*BatchEntry
	batchStartTime   time.Time
	lock             sync.Mutex
	client           *http.Client
	references       atomic.Int32
}

var client *http.Client
var httpClient *http.Client
var handlers map[string]*DiscoveryHandler = map[string]*DiscoveryHandler{}
var handlerLock sync.Mutex

func createRouter(cluster string, user string, password string) *Router {
	handlerLock.Lock()
	defer handlerLock.Unlock()

	var myclient *http.Client

	if cluster == "router" {
		myclient = httpClient
	} else {
		myclient = client
	}

	handler, success := handlers[cluster]

	if !success {
		handler = createDiscoveryHandler(cluster)
		handlers[cluster] = handler
	}

	handler.references.Add(1)

	success = false

	for range 20 {
		if handler.getServerCount() == 0 {
			time.Sleep(1 * time.Second)
		} else {
			success = true
			break
		}
	}

	if !success {
		fmt.Println("No servers in create ", handler.getServerCount())
	}

	return &Router{cluster: cluster, client: myclient, discoveryHandler: handler, user: user, password: password}
}

func (this *Router) batch(path string, body []byte) ([]byte, error) {
	this.lock.Lock()

	batchToSend := make([]*BatchEntry, 0)
	entry := BatchEntry{path: path, body: body, waiter: &sync.WaitGroup{}, start: time.Now()}

	if this.currentBatch == nil {
		this.currentBatch = make([]*BatchEntry, 0)
	}

	this.currentBatch = append(this.currentBatch, &entry)
	totalEntries.Add(1)

	if len(this.currentBatch) >= 5 {
		batchToSend = this.currentBatch
		this.currentBatch = nil
	}

	entry.waiter.Add(1)
	this.lock.Unlock()

	if len(batchToSend) != 0 {
		go this.processBatch(batchToSend)
	}

	entry.waiter.Wait()
	return entry.result, entry.err

}

func (this *Router) Closer() error {
	handlerLock.Lock()
	defer handlerLock.Unlock()

	if this.discoveryHandler.references.Add(-1) == 0 {
		this.discoveryHandler.Close()
		delete(handlers, this.cluster)
		fmt.Println("close discovery")
	}

	return nil
}

func initRouter() {
	transport := &http2.Transport{
		AllowHTTP: true,
		DialTLS: func(network, addr string, cfg *tls.Config) (net.Conn, error) {
			// Dial without TLS
			return net.Dial(network, addr)
		},
	}

	unitTestTransport := &http.Transport{
		MaxIdleConns:       10,
		IdleConnTimeout:    30 * time.Second,
		DisableCompression: true,
	}
	client = &http.Client{Timeout: 30 * time.Second, Transport: transport}
	httpClient = &http.Client{Timeout: 30 * time.Second, Transport: unitTestTransport}

}

func post(uri string, user string, password string, body []byte) ([]byte, error) {
	return postWithClient(client, uri, user, password, body)
}

func postWithClient(client *http.Client, uri string, user string, password string, body []byte) ([]byte, error) {
	totalPuts.Add(1)

	req, err := http.NewRequest("POST", uri, bytes.NewBuffer(body))

	if err != nil {
		fmt.Println("error creating post", err)
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")

	req.SetBasicAuth(user, password)

	resp, err := client.Do(req)

	if err != nil {
		fmt.Println("error from client.Do", err, " timeout = "+client.Timeout.String())

		if strings.Contains(err.Error(), "Timeout") {
			return nil, err
		} else {
			return nil, errors.New(NETWORK_ERROR + err.Error())
		}
	}

	defer resp.Body.Close()

	if resp.StatusCode == 418 {
		fmt.Println("warninh is ", resp.Header.Get("Warning"))
		return nil, errors.New(resp.Header.Get("Warning"))
	}

	encoding := resp.Header.Get("Content-Encoding")

	if encoding == "gzip" {
		gzReader, err := gzip.NewReader(resp.Body)

		if err != nil {
			return nil, fmt.Errorf("failed to create gzip reader: %w", err)
		}

		defer gzReader.Close() // Ensure the reader is closed

		return io.ReadAll(gzReader)
	} else {
		var buf bytes.Buffer

		if _, err = io.Copy(&buf, resp.Body); err != nil {
			fmt.Println("error from copy ", err.Error())
			return nil, err
		}
		return buf.Bytes(), nil
	}
}

func (this *Router) post(template string, body []byte) ([]byte, error) {
	for {
		host, success := this.discoveryHandler.GetServer()

		if !success {
			return nil, errors.New("There are no servers available")
		}

		resp, err := postWithClient(this.client, "http://"+host+template, this.user, this.password, body)

		if err != nil && strings.HasPrefix(err.Error(), NETWORK_ERROR) {
			this.discoveryHandler.deleteServer(host)
		} else {
			return resp, err
		}
	}
}

func (this *Router) processBatch(entries []*BatchEntry) {
	var buff bytes.Buffer

	writeInt(len(entries), &buff)

	for _, entry := range entries {
		writeString(entry.path, &buff)
		writeInt(len(entry.body), &buff)
		writeBytes(entry.body, &buff)
		totalWaitTime.Add(time.Since(entry.start).Milliseconds())
	}

	response, err := this.post("/db/batch", buff.Bytes())

	if err != nil {
		for _, entry := range entries {
			entry.result = nil
			entry.err = errors.New("There was an error contacting the server")
		}

		return
	}

	responseBuffer := bytes.NewBuffer(response)

	for _, entry := range entries {
		success := readBool(responseBuffer)

		if success {
			len := readInt(responseBuffer)
			bytes := readBytes(len, responseBuffer)

			entry.result = bytes
			entry.err = nil
		} else {
			entry.result = nil
			entry.err = errors.New(readString(&buff))
			fmt.Println("error from batch ", entry.err)
		}

		entry.waiter.Done()
	}
}
