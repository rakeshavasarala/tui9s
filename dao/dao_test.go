package dao

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rakeshavasarala/tui9s/testkit"
	"github.com/stretchr/testify/require"
)

type fakeLister struct {
	page resource.Page
	err  error
	n    int
}

func (f *fakeLister) List(ctx context.Context, s resource.Scope, cursor string) (resource.Page, error) {
	f.n++
	if cursor != "" {
		return resource.Page{Rows: []resource.Row{{Key: "b"}}, Next: ""}, f.err
	}
	return f.page, f.err
}

func TestCacheAndStale(t *testing.T) {
	d := NewWithClock(testkit.FakeClock{T: time.Unix(100, 0)})
	l := &fakeLister{page: resource.Page{Rows: []resource.Row{{Key: "a"}}, Total: 1}}
	scope := resource.Scope{Levels: map[string]string{"repo": "r"}}
	page, stale, err := d.Fetch(context.Background(), "repos", l, resource.Scope{}, "", time.Minute, false)
	require.NoError(t, err)
	require.False(t, stale)
	require.Equal(t, "a", page.Rows[0].Key)
	page, _, err = d.Fetch(context.Background(), "repos", l, resource.Scope{}, "", time.Minute, false)
	require.NoError(t, err)
	require.Equal(t, 1, l.n)

	l.err = errors.New("boom")
	page, stale, err = d.Fetch(context.Background(), "repos", l, resource.Scope{}, "", time.Minute, true)
	require.Error(t, err)
	require.True(t, stale)
	require.Equal(t, "a", page.Rows[0].Key)

	_, _, err = d.Fetch(context.Background(), "repos", l, scope, "", time.Minute, false)
	require.Error(t, err)
}

func TestWatchCancel(t *testing.T) {
	d := New()
	l := &fakeLister{page: resource.Page{Total: 0}}
	ctx, cancel := context.WithCancel(context.Background())
	ch := d.Watch(ctx, "repos", l, resource.Scope{}, time.Hour, true)
	<-ch
	cancel()
	_, ok := <-ch
	require.False(t, ok)
}

func TestCacheKeyIncludesFilter(t *testing.T) {
	d := New()
	l := &fakeLister{page: resource.Page{Rows: []resource.Row{{Key: "a"}}, Total: 1}}
	s1 := resource.Scope{Filter: map[string]string{"q": "1"}}
	s2 := resource.Scope{Filter: map[string]string{"q": "2"}}
	_, _, err := d.Fetch(context.Background(), "v", l, s1, "", time.Minute, false)
	require.NoError(t, err)
	_, _, err = d.Fetch(context.Background(), "v", l, s2, "", time.Minute, false)
	require.NoError(t, err)
	require.Equal(t, 2, l.n)
}

func TestLoadMore(t *testing.T) {
	l := &fakeLister{page: resource.Page{Rows: []resource.Row{{Key: "a"}}, Next: "1"}}
	ch := LoadMore(context.Background(), l, resource.Scope{}, "1", 1, 10, time.Second)
	page := <-ch
	require.Equal(t, "b", page.Rows[0].Key)
}
