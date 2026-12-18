package core

import "sync"

// pageFetchConcurrency is how many homepage sections or profile blocks of one request are
// fetched at the same time. Each one holds at most one database connection at a time, so a
// request uses at most this many connections of the pool.
const pageFetchConcurrency = 4

// runBounded calls fn(0) ... fn(n-1), at most limit calls at a time, and returns when all are
// done. fn must only write its own result slot. A panic in a call is raised again in the caller
// once every call has returned (so the HTTP recovery middleware still handles it).
func runBounded(n, limit int, fn func(i int)) {
	if n <= 1 || limit <= 1 {
		for i := 0; i < n; i++ {
			fn(i)
		}
		return
	}
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		panicked any
	)
	sem := make(chan struct{}, limit)
	for i := 0; i < n; i++ {
		sem <- struct{}{}
		wg.Add(1)
		go func(i int) {
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					if panicked == nil {
						panicked = r
					}
					mu.Unlock()
				}
				<-sem
				wg.Done()
			}()
			fn(i)
		}(i)
	}
	wg.Wait()
	if panicked != nil {
		panic(panicked)
	}
}
