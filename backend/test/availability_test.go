package test

import (
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestSimultaneousReadsShareOneQuery(t *testing.T) {
	a := start(t, accept)
	var queries atomic.Int32
	const name = "test:count"
	err := db.Callback().Query().After("gorm:query").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table == "tiers" {
			queries.Add(1)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove(name)

	for _, n := range together(200, func(int) int { return a.listed("ga") }) {
		if n != 200 {
			t.Errorf("%d tickets listed, want 200", n)
		}
	}
	// The list is kept for a second, so a slow machine may need a second query.
	if n := queries.Load(); n < 1 || n > 2 {
		t.Errorf("200 reads ran %d queries, want 1", n)
	}
}

func TestExpiredHoldIsListedWithinTwoSeconds(t *testing.T) {
	a := start(t, accept)
	a.reserve("alice", "k", items{"vip": 10})
	if n := a.listed("vip"); n != 10 { // fills the cache
		t.Fatalf("%d listed, want 10", n)
	}
	expireHolds(t)

	time.Sleep(1500 * time.Millisecond)
	if n := a.listed("vip"); n != 20 {
		t.Errorf("%d listed after the hold ended, want 20", n)
	}
}
