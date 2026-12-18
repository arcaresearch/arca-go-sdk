package arca

import (
	"encoding/json"
	"testing"
)

// A book level past the venue's exact ones arrives with "grouped": true; an
// exact level has no such key and decodes as false.
func TestSimBookLevelDecodesGrouped(t *testing.T) {
	var book SimBookResponse
	if err := json.Unmarshal([]byte(`{"market":"hl:0:BTC","bids":[{"price":"44502","size":"7.5","orderCount":36},{"price":"44000","size":"2954.04","orderCount":2024,"grouped":true}],"asks":[{"price":"44503","size":"5.3","orderCount":15}],"time":1797563312258}`), &book); err != nil {
		t.Fatal(err)
	}
	if book.Bids[0].Grouped || !book.Bids[1].Grouped || book.Asks[0].Grouped {
		t.Fatalf("grouped flags = %v %v %v", book.Bids[0].Grouped, book.Bids[1].Grouped, book.Asks[0].Grouped)
	}
	if book.Bids[1].OrderCount != 2024 {
		t.Fatalf("orderCount = %d", book.Bids[1].OrderCount)
	}
}
