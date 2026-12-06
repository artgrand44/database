package artdb

import (
	"fmt"
	"testing"
)

func TestIterator(t *testing.T) {
	fmt.Println("Start TestIteraot")

	set := buildDocumentSet()
	size := set.size

	count := 0

	for range set.Documents() {
		count++
	}

	if count != size {
		t.Errorf("wrong size for range")
	}
	count = 0
	xiter := set.Iterator()

	count = 0

	for xiter.Next() != nil {
		count++
	}

	if count != size {
		t.Errorf("wrong size for iter")
	}

}
