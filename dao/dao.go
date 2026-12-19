package dao

import (
	"context"
	"sync"
	"time"

	"github.com/rakeshavasarala/tui9s/resource"
)

type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

type Lister interface {
	List(ctx context.Context, s resource.Scope, cursor string) (resource.Page, error)
}

type Update struct {
	Page  resource.Page
	Err   error
	Stale bool
	At    time.Time
}

type entry struct {
	page resource.Page
	at   time.Time
	err  error
}

type DAO struct {
	clock Clock
	mu    sync.Mutex
	cache map[string]entry
}

func New() *DAO {
	return &DAO{clock: realClock{}, cache: map[string]entry{}}
}

func NewWithClock(clock Clock) *DAO {
	return &DAO{clock: clock, cache: map[string]entry{}}
}

func key(view string, s resource.Scope) string {
	return view + "|" + s.Key()
}

func (d *DAO) Cached(view string, s resource.Scope) (resource.Page, time.Time, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.cache[key(view, s)]
	if !ok {
		return resource.Page{}, time.Time{}, false
	}
	return e.page, e.at, true
}

func (d *DAO) DropAll() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cache = map[string]entry{}
}

func (d *DAO) Fetch(ctx context.Context, view string, res Lister, s resource.Scope, cursor string, ttl time.Duration, force bool) (resource.Page, bool, error) {
	k := key(view, s)
	d.mu.Lock()
	e, ok := d.cache[k]
	d.mu.Unlock()
	if ok && !force && ttl > 0 && d.clock.Now().Sub(e.at) < ttl && cursor == "" {
		return e.page, false, e.err
	}
	page, err := res.List(ctx, s, cursor)
	if err != nil {
		if ok {
			return e.page, true, err
		}
		return resource.Page{}, false, err
	}
	if cursor == "" {
		d.mu.Lock()
		d.cache[k] = entry{page: page, at: d.clock.Now()}
		d.mu.Unlock()
	}
	return page, false, nil
}

// Watch refreshes a view until ctx is cancelled. Only the visible view should run a ticker.
func (d *DAO) Watch(ctx context.Context, view string, res Lister, s resource.Scope, interval time.Duration, onDemand bool) <-chan Update {
	ch := make(chan Update, 4)
	go func() {
		defer close(ch)
		send := func(force bool) {
			page, stale, err := d.Fetch(ctx, view, res, s, "", interval, force)
			select {
			case <-ctx.Done():
			case ch <- Update{Page: page, Err: err, Stale: stale, At: d.clock.Now()}:
			}
		}
		send(false)
		if onDemand || interval <= 0 {
			<-ctx.Done()
			return
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				send(true)
			}
		}
	}()
	return ch
}

const (
	DefaultPageCap     = 50000
	DefaultPageTimeout = 60 * time.Second
)

// LoadMore fetches remaining pages in the background until next is empty or cap is hit.
func LoadMore(ctx context.Context, res Lister, scope resource.Scope, next string, loaded, cap int, timeout time.Duration) <-chan resource.Page {
	if cap <= 0 {
		cap = DefaultPageCap
	}
	if timeout <= 0 {
		timeout = DefaultPageTimeout
	}
	ch := make(chan resource.Page)
	go func() {
		defer close(ch)
		for next != "" && loaded < cap {
			pageCtx, cancel := context.WithTimeout(ctx, timeout)
			page, err := res.List(pageCtx, scope, next)
			cancel()
			if err != nil || len(page.Rows) == 0 {
				return
			}
			select {
			case <-ctx.Done():
				return
			case ch <- page:
			}
			next = page.Next
			loaded += len(page.Rows)
		}
	}()
	return ch
}
