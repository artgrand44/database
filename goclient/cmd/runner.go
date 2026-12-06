package main

import (
	"artdb"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type RunContext struct {
	reads        atomic.Int32
	writes       atomic.Int32
	deletes      atomic.Int32
	deleteNextId atomic.Int32
	completions  atomic.Int32
	starts       *sync.WaitGroup
	goon         atomic.Bool
	startTime    time.Time
	items        int
	loops        int
	updaters     int
	threads      int
	client       *artdb.Client
}

func main() {
	fmt.Println("Runner")

	batchClient := artdb.CreateBatchClient("defaultcluster", "admin", "admin")
	fmt.Println("after getting batch client")
	batchContext := createRunContext(batchClient, 10000, 1000, 20, 150+20)

	batchContext.load()

	batchClient.Close()

	client := artdb.CreateClient("defaultcluster", "admin", "admin", 1000, 30*time.Second)
	context := createRunContext(client, 10000, 100000, 20, 150+20)

	fmt.Println("call context.start")
	context.startTest()
}

func createRunContext(client *artdb.Client, items, loops, updaters, threads int) *RunContext {
	var context RunContext

	context.starts = &sync.WaitGroup{}
	context.starts.Add(threads)
	context.goon.Store(true)
	context.startTime = time.Now()
	context.client = client
	context.items = items
	context.updaters = updaters
	context.loops = loops
	context.threads = threads

	return &context

}

func (this *RunContext) delete(idx int32) {
	delete := "delete from pounder where ID = ?"

	if _, err := this.client.Execute(delete, getId(idx)); err != nil {
		fmt.Println("delete failed ", err.Error())
		os.Exit(1)
	}
}

func (this *RunContext) doSelects(index int) {
	nameQuery := "select * from pounder where FirstName = ?"
	idQuery := "select * from pounder where ID = ?"
	update := "update pounder set Age = '2' where ID = ? limit 1"

	for loop := 0; loop < this.loops && this.goon.Load(); loop++ {
		idx := this.getRandom()
		name := getName(idx)
		id := getId(idx)

		ids, err := this.client.ExecuteQuery(idQuery, id)

		if err != nil {
			fmt.Println("id query failed ", err.Error())
			os.Exit(1)
		}

		if ids == nil {
			fmt.Println("No ids")
			os.Exit(1)
		}
		names, err := this.client.ExecuteQuery(nameQuery, name)

		if names.Size() != 1 {
			fmt.Println("wrong size ")
			return
		}

		if err != nil {
			fmt.Println("name query failed ", err.Error())
			os.Exit(1)
		}

		this.reads.Add(2)

		doc := ids.Iterator().Next()

		if doc == nil || doc.GetField("ID") != int64(id) {
			fmt.Println("wrong id ")
			os.Exit(1)
		}

		doc = ids.Iterator().Next()

		if doc.GetField("FirstName") != name {
			fmt.Println("wrong name")
			os.Exit(1)
		}

		if loop%10 == 0 {
			if _, err := this.client.Execute(update, index); err != nil {
				fmt.Println("bad update in doSearch")
				os.Exit(1)
			}
			this.writes.Add(1)
		}

	}

}

func (this *RunContext) doUpdates() {
	for loop := 0; loop < this.loops && this.goon.Load(); loop++ {
		id := -(this.deleteNextId.Add(1))

		this.insert(id)
		this.delete(id)
		this.writes.Add(1)
		this.deleteNextId.Add(1)
	}
}

func getId(idx int32) int32 {
	return idx
}

func getName(idx int32) string {
	return "Name" + strconv.Itoa(int(idx))
}

func (this *RunContext) getRandom() int32 {
	samples := 4
	sum := 0

	for range samples {
		sum += rand.Intn((this.items / samples) - 1)
	}

	return int32(sum)
}

func (this *RunContext) insert(idx int32) {
	insert := "insert into pounder (ID, FirstName, LastName, Age) values (?, ?, 'grand', '1')"

	if _, err := this.client.Execute(insert, getId(idx), getName(idx)); err != nil {
		fmt.Println("insert failed ", err.Error())
		os.Exit(1)
	}
}

func (this *RunContext) load() {
	drop := "drop table if exists pounder"
	create := "CREATE TABLE pounder (  ID int NOT NULL PRIMARY KEY, LastName varchar(255) NOT NULL default 'art', FirstName varchar(255), Age int)"
	createIndex := "CREATE INDEX firstname ON pounder(FirstName)"

	if _, err := this.client.Execute(drop); err != nil {
		fmt.Println("drop failed ", err)
		os.Exit(1)
	}

	if _, err := this.client.Execute(create); err != nil {
		fmt.Println("err is ", err.Error())
		fmt.Println("create failed ", err.Error())
		os.Exit(1)
	}

	if _, err := this.client.Execute(createIndex); err != nil {
		fmt.Println("create index failed ", err.Error())
		os.Exit(1)
	}

	for idx := 0; idx < this.items; idx++ {
		this.insert(int32(idx))

		if idx%1000 == 0 {
			fmt.Println("Inserted ", idx)
			os.Exit(1)
		}
	}
}

func (this *RunContext) runThread(index int) {
	this.starts.Done()

	if index < this.updaters {
		this.doUpdates()
	} else {
		this.doSelects(index)
	}

	count := (int32(this.threads) * 3) / 4
	comp := this.completions.Add(1)

	if comp >= count {
		this.goon.Store(false)
	}
}

func (this *RunContext) startTest() {
	go this.statsLoop()

	for idx := range this.threads {
		go this.runThread(idx)
	}

	this.startTime = time.Now()

	for this.goon.Load() {
		time.Sleep(1 * time.Second)
	}

	this.stats()
	duration := time.Since(this.startTime)

	fmt.Println("Total time ", duration)

	this.client.Close()

}

func (this *RunContext) stats() {
	elapsed := time.Since(this.startTime)
	millis := int32(elapsed.Milliseconds())

	if millis != 0 || this.reads.Load() != 0 {
		timePerRead := float64(millis) / float64(this.reads.Load())

		fmt.Printf("Per read %10.4f\n", timePerRead)
	}
}

func (this *RunContext) statsLoop() {
	for this.goon.Load() {
		this.stats()
		time.Sleep(5 * time.Second)
	}
}
