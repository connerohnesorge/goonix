// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/substituter"
)

// slowServer serves the files of c and counts how many requests for part run
// at a time.
func slowServer(t *testing.T, c *fakeCache, part string) (url string, most func() int) {
	t.Helper()
	var mu sync.Mutex
	running, top := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, part) {
			mu.Lock()
			running++
			top = max(top, running)
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			running--
			mu.Unlock()
		}
		c.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() int { mu.Lock(); defer mu.Unlock(); return top }
}

// Calls that run together download what they share once, and stay within the
// limits of the client together.
func TestSubstituteInParallel(t *testing.T) {
	c := newFakeCache(t)
	var shared, tops []string
	for i := range 20 {
		shared = append(shared, base(c.add(t, fmt.Sprint("shared", i), fmt.Sprint(i), nil, nil)))
	}
	for i := range 16 {
		own := base(c.add(t, fmt.Sprint("own", i), fmt.Sprint("own", i), nil, nil))
		tops = append(tops, c.add(t, fmt.Sprint("top", i), fmt.Sprint("top", i), append([]string{own}, shared...), nil))
	}
	for part, limit := range map[string]int{".nar": 8, ".narinfo": 25} {
		clear(c.hits)
		url, most := slowServer(t, c, part)
		client, st := c.clientAt(url), openStore(t)
		var wg sync.WaitGroup
		for _, p := range tops {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if ok, err := client.TrySubstitute(context.Background(), st, p); err != nil || !ok {
					t.Errorf("%v, %v", ok, err)
				}
			}()
		}
		wg.Wait()
		for uri, n := range c.hits {
			if n != 1 {
				t.Errorf("%s was fetched %d times", uri, n)
			}
		}
		if n := most(); n > limit || n < 2 {
			t.Errorf("%d requests for %s at a time, want at most %d", n, part, limit)
		}
	}
}

// Calls that run together while the cache is down cost one round of attempts,
// and one of them says why.
func TestCacheThatIsDownInParallel(t *testing.T) {
	c := newFakeCache(t)
	c.handle = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	client, st := c.client(), openStore(t)
	errs := make(chan error, 16)
	for i := range cap(errs) {
		go func() {
			ok, err := client.TrySubstitute(context.Background(), st, fmt.Sprintf("/nix/store/%032d-p", i))
			if ok {
				err = errors.New("substituted from a cache that is down")
			}
			errs <- err
		}()
	}
	failed := 0
	for range cap(errs) {
		if err := <-errs; err != nil {
			failed++
			if !substituter.IsNetworkUnavailable(err) || !strings.Contains(err.Error(), "503") {
				t.Errorf("%v", err)
			}
		}
	}
	if failed != 1 || c.requests("") != 5 {
		t.Errorf("%d errors and %d requests, want 1 and 5", failed, c.requests(""))
	}
}

// A call that is cancelled returns at once, and one that waited for its
// download does the download itself.
func TestSubstituteCancelled(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	asked := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := false
		if strings.HasSuffix(r.URL.Path, ".nar") {
			once.Do(func() { first = true })
		}
		if first {
			close(asked)
			<-r.Context().Done()
			return
		}
		c.Config.Handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	client := substituter.NewClient(substituter.Config{CacheURL: srv.URL, TrustedKeys: c.trusted(), StallTimeout: time.Hour})
	st := openStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	first, second := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := client.TrySubstitute(ctx, st, p)
		first <- err
	}()
	<-asked
	go func() {
		ok, err := client.TrySubstitute(context.Background(), st, p)
		if err == nil && !ok {
			err = errors.New("not substituted")
		}
		second <- err
	}()
	time.Sleep(20 * time.Millisecond) // for the second call to wait for the first
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Errorf("the cancelled call: %v", err)
	}
	if err := <-second; err != nil {
		t.Errorf("the other call: %v", err)
	}
}
