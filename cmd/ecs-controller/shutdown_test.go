package main

import (
	"sync"
	"testing"
	"time"
)

func TestWaitWorkersCompletesAndTimesOutBounded(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		time.Sleep(15 * time.Millisecond)
		wg.Done()
	}()
	if !waitWorkers(&wg, time.Second) {
		t.Fatal("expected waitWorkers to complete before timeout")
	}

	var stuck sync.WaitGroup
	release := make(chan struct{})
	stuck.Add(1)
	go func() {
		defer stuck.Done()
		<-release
	}()
	start := time.Now()
	if waitWorkers(&stuck, 40*time.Millisecond) {
		t.Fatal("expected waitWorkers to time out on blocked goroutine")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("waitWorkers took too long to time out: %s", elapsed)
	}
	close(release)
	stuck.Wait()
}
