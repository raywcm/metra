package collector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/raywcm/metra/internal/platform"
)

const (
	accelWaitBudget  = 200 * time.Millisecond
	accelCallTimeout = 10 * time.Second
	accelStaleLimit  = 15 * time.Second
)

type accelCache[T any] struct {
	mu       sync.Mutex
	inFlight bool
	done     chan struct{}
	at       time.Time
	items    []T
	err      error
	hasRead  bool
}

func (a *accelCache[T]) trigger(bgCtx context.Context, wg *sync.WaitGroup, fetch func(context.Context) ([]T, error), clone func([]T) []T) chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.inFlight && bgCtx.Err() == nil {
		a.inFlight = true
		ch := make(chan struct{})
		a.done = ch
		wg.Add(1)
		go func() {
			defer wg.Done()
			callCtx, cancel := context.WithTimeout(bgCtx, accelCallTimeout)
			defer cancel()
			items, err := fetch(callCtx)
			a.mu.Lock()
			a.inFlight = false
			if bgCtx.Err() == nil {
				a.at = time.Now()
				a.err = err
				if len(items) > 0 || err == nil {
					a.items = clone(items)
				}
				a.hasRead = true
			}
			close(ch)
			a.mu.Unlock()
		}()
	}
	return a.done
}

func (a *accelCache[T]) read(ctx context.Context, ch <-chan struct{}, deadline time.Time, clone func([]T) []T) ([]T, error) {
	if ch != nil {
		wait := time.Until(deadline)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ch:
				timer.Stop()
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
			}
		} else {
			select {
			case <-ch:
			default:
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.hasRead {
		return nil, nil
	}
	if a.inFlight && time.Since(a.at) > accelStaleLimit {
		if a.err != nil {
			return clone(a.items), a.err
		}
		return clone(a.items), fmt.Errorf("telemetry timed out")
	}
	return clone(a.items), a.err
}

func cloneGPUs(in []platform.GPU) []platform.GPU {
	if len(in) == 0 {
		return nil
	}
	out := make([]platform.GPU, len(in))
	for i, g := range in {
		if len(g.Engines) > 0 {
			g.Engines = append([]platform.Engine(nil), g.Engines...)
		}
		if len(g.AbsentEngines) > 0 {
			g.AbsentEngines = append([]string(nil), g.AbsentEngines...)
		}
		out[i] = g
	}
	return out
}

func cloneNPUs(in []platform.NPU) []platform.NPU {
	if len(in) == 0 {
		return nil
	}
	out := make([]platform.NPU, len(in))
	for i, n := range in {
		if len(n.Engines) > 0 {
			n.Engines = append([]platform.Engine(nil), n.Engines...)
		}
		out[i] = n
	}
	return out
}
