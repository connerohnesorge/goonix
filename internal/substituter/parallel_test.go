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
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/substituter"
)

// slowServer serves the files of c. It holds a request for part until limit of
// them run, or for a moment, and counts how many run at a time.
func slowServer(t *testing.T, c *fakeCache, part string, limit int) (url string, most func() int) {
	t.Helper()
	var mu sync.Mutex
	running, top := 0, 0
	full := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, part) {
			mu.Lock()
			running++
			top = max(top, running)
			if top == limit && running == limit {
				select {
				case <-full:
				default:
					close(full)
				}
			}
			mu.Unlock()
			select {
			case <-full:
			case <-time.After(5 * time.Second):
			}
			time.Sleep(5 * time.Millisecond) // for one too many to come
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
	for i := range 40 { // more than either limit
		own := base(c.add(t, fmt.Sprint("own", i), fmt.Sprint("own", i), nil, nil))
		tops = append(tops, c.add(t, fmt.Sprint("top", i), fmt.Sprint("top", i), append([]string{own}, shared...), nil))
	}
	for part, limit := range map[string]int{".nar": 8, ".narinfo": 25} {
		clear(c.hits)
		url, most := slowServer(t, c, part, limit)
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
		if n := most(); n != limit {
			t.Errorf("%d requests for %s at a time, want %d", n, part, limit)
		}
	}
}

// Calls that run together while the cache is down cost one round of attempts,
// and one of them says why. None passes for a cache that lacks the path.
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
	reasons := 0
	for range cap(errs) {
		switch err := <-errs; {
		case err == nil: // It came after the others.
		case strings.Contains(err.Error(), "503"):
			reasons++
		case !strings.Contains(err.Error(), "the binary cache went down"):
			t.Errorf("%v", err)
		}
	}
	if reasons != 1 || c.requests("") != 5 {
		t.Errorf("%d reasons and %d requests, want 1 and 5", reasons, c.requests(""))
	}
	if ni, err := client.FetchNarInfo("/nix/store/00000000000000000000000000000000-p"); ni != nil || err == nil {
		t.Errorf("a narinfo of a cache that is down: %v, %v", ni, err)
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

// A build holds the locks of its outputs while it downloads what it needs. So
// downloads that wait for these locks must not keep it from doing so.
func TestSubstituteWhileOthersWaitForLocks(t *testing.T) {
	c := newFakeCache(t)
	client, st := c.client(), openStore(t)
	var locked []string
	for i := range 12 {
		locked = append(locked, c.add(t, fmt.Sprint("locked", i), fmt.Sprint(i), nil, nil))
	}
	needed := c.add(t, "needed", "needed", nil, nil)
	unlock, err := st.LockPaths(locked...)
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, len(locked))
	for _, p := range locked {
		go func() {
			ok, err := client.TrySubstitute(context.Background(), st, p)
			if err == nil && !ok {
				err = fmt.Errorf("%s was not substituted", p)
			}
			errs <- err
		}()
	}
	// All of them get their files, though none can finish.
	for deadline := time.Now().Add(20 * time.Second); c.requests(".nar") < 2*len(locked); {
		if time.Now().After(deadline) {
			t.Errorf("%d requests, want %d", c.requests(".nar"), 2*len(locked))
			break
		}
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if ok, err := client.TrySubstitute(ctx, st, needed); err != nil || !ok {
		t.Errorf("the path that the build needs: %v, %v", ok, err)
	}
	unlock()
	for range locked {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

// One client can serve two stores. What is in one is not in the other.
func TestSubstituteIntoTwoStores(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	url, _ := slowServer(t, c, ".nar", 2)
	client := c.clientAt(url)
	var wg sync.WaitGroup
	for range 2 {
		st := openStore(t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, err := client.TrySubstitute(context.Background(), st, p); err != nil || !ok {
				t.Errorf("%v, %v", ok, err)
			}
			if ok, err := st.HasPath(p); err != nil || !ok {
				t.Errorf("the store has the path: %v, %v", ok, err)
			}
		}()
	}
	wg.Wait()
}

// Once a cache is down, a call that is in the middle of a request does not try
// again.
func TestNoRetryWhenCacheIsDown(t *testing.T) {
	c := newFakeCache(t)
	slow, bad := "/nix/store/00000000000000000000000000000000-p", "/nix/store/11111111111111111111111111111111-q"
	asked, down := make(chan struct{}), make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+narInfoName(slow) {
			once.Do(func() { close(asked) })
			<-down
		}
		c.Config.Handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c.handle = func(w http.ResponseWriter, r *http.Request, _ int) bool {
		if r.URL.Path == "/nix-cache-info" {
			return false
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	client, st := c.clientAt(srv.URL), openStore(t)
	done := make(chan error, 1)
	go func() {
		_, err := client.TrySubstitute(context.Background(), st, slow)
		done <- err
	}()
	<-asked
	if _, err := client.TrySubstitute(context.Background(), st, bad); !substituter.IsNetworkUnavailable(err) {
		t.Errorf("the call that finds out: %v", err)
	}
	close(down)
	if err := <-done; err == nil || !strings.Contains(err.Error(), "went down") {
		t.Errorf("the other call: %v", err)
	}
	if n := c.requests(narInfoName(slow)); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

// Many calls at a time stay within a small number of open files.
func TestOpenFilesOfParallelCalls(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("counts the files in /proc/self/fd")
	}
	c := newFakeCache(t)
	var tops []string
	for i := range 16 {
		var refs []string
		for j := range 60 {
			name := fmt.Sprint("leaf", i, "-", j)
			refs = append(refs, base(c.add(t, name, name, nil, nil)))
		}
		tops = append(tops, c.add(t, fmt.Sprint("top", i), "top", refs, nil))
	}
	client, st := c.client(), openStore(t)
	stop, most := make(chan struct{}), make(chan int)
	go func() {
		top := 0
		for {
			files, err := os.ReadDir("/proc/self/fd")
			if err != nil {
				t.Error(err)
			}
			top = max(top, len(files))
			select {
			case <-stop:
				most <- top
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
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
	close(stop)
	n := <-most
	t.Logf("%d open files", n)
	// The server's side of the connections is counted too.
	if n > 250 {
		t.Errorf("%d open files, want at most 250", n)
	}
}

// A call that waits for a path that someone else has locked can be cancelled.
func TestCancelWhileWaitingForLock(t *testing.T) {
	c := newFakeCache(t)
	client, st := c.client(), openStore(t)
	p := c.add(t, "p", "p", nil, nil)
	unlock, err := st.LockPaths(p)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := client.TrySubstitute(ctx, st, p)
		done <- err
	}()
	for i := 0; c.requests(".nar") < 2; i++ { // the narinfo counts too
		if i == 20000 {
			t.Fatal("no download")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // to reach the lock
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
	case <-time.After(20 * time.Second):
		t.Error("the call goes on")
	}
	unlock()
	if ok, err := client.TrySubstitute(context.Background(), st, p); err != nil || !ok {
		t.Errorf("afterwards: %v, %v", ok, err)
	}
}

// A narinfo that is on disk does not wait for a server that does not answer.
func TestNarInfoOnDiskDoesNotWait(t *testing.T) {
	c := newFakeCache(t)
	const limit = 25
	var hang atomic.Bool
	hung, asked := make(chan struct{}), make(chan struct{}, limit)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hang.Load() && strings.HasSuffix(r.URL.Path, ".narinfo") {
			select {
			case asked <- struct{}{}:
				<-hung
			case <-hung:
			}
		}
		c.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	client, st := c.clientAt(srv.URL), openStore(t)
	p := c.add(t, "p", "p", nil, nil)
	known := c.add(t, "known", "known", []string{base(p)}, nil)
	if ok, err := client.TrySubstitute(context.Background(), st, known); err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}
	for _, path := range []string{known, p} {
		if err := st.Invalidate(path); err != nil {
			t.Fatal(err)
		}
	}
	hang.Store(true)
	var wg sync.WaitGroup
	for i := range limit {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = client.TrySubstitute(context.Background(), st, fmt.Sprintf("/nix/store/%032d-p", i))
		}()
	}
	for range limit {
		<-asked
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if ok, err := client.TrySubstitute(ctx, st, known); err != nil || !ok {
		t.Errorf("%v, %v", ok, err)
	}
	close(hung)
	wg.Wait()
}
