package testkit

import "time"

type FakeClock struct {
	T time.Time
}

func (f FakeClock) Now() time.Time { return f.T }
