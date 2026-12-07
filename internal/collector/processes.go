package collector

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

type processCounter struct {
	total   float64
	created int64
	at      time.Time
}

type processReader func(context.Context, int32) (Process, processCounter, bool)

type processSweep struct {
	pending  []int32
	retrying bool
	rows     []Process
	counters map[int32]processCounter
}

type procReadResult struct {
	attempted bool
	ok        bool
	row       Process
	counter   processCounter
}

func (c *Collector) readProcesses(ctx context.Context, pids []int32, read processReader) ([]Process, error) {
	return c.readProcessesWithWorkers(ctx, pids, read, 1)
}

func (c *Collector) readProcessesWithWorkers(ctx context.Context, pids []int32, read processReader, workers int) ([]Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resuming := c.sweep != nil
	if !resuming {
		c.sweep = &processSweep{pending: pids, rows: make([]Process, 0, len(pids)), counters: make(map[int32]processCounter, len(pids))}
	}
	scan := c.sweep
	record := func(pid int32, row Process, current processCounter, ok bool) error {
		// Retry an interrupted read with the next budget. A consistently
		// unreadable PID must not hold the entire list indefinitely.
		if !ok && ctx.Err() != nil && !scan.retrying {
			scan.retrying = true
			return ctx.Err()
		}
		scan.retrying = false
		scan.pending = scan.pending[1:]
		if !ok {
			if ctx.Err() != nil {
				// The completed sweep checks this PID against the live inventory.
				scan.rows = append(scan.rows, Process{PID: pid, Name: "N/A", CPU: missing()})
			}
			return nil
		}
		prev, hadCounter := c.proc[pid]
		if !current.at.IsZero() {
			if hadCounter && current.created > 0 && current.created == prev.created && current.at.After(prev.at) && current.total >= prev.total {
				row.CPU = (current.total - prev.total) / current.at.Sub(prev.at).Seconds() * 100
			}
			scan.counters[pid] = current
		} else if hadCounter && row.Created > 0 && row.Created == prev.created {
			scan.counters[pid] = prev
		}
		scan.rows = append(scan.rows, row)
		return nil
	}
	if workers > 1 && len(scan.pending) >= 128 {
		for len(scan.pending) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			batch := scan.pending
			if len(batch) > 512 {
				batch = batch[:512]
			}
			results := make([]procReadResult, len(batch))
			var next atomic.Int64
			var wg sync.WaitGroup
			n := min(workers, len(batch))
			for w := 0; w < n; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						if ctx.Err() != nil {
							return
						}
						idx := int(next.Add(1) - 1)
						if idx >= len(batch) {
							return
						}
						row, current, ok := read(ctx, batch[idx])
						results[idx] = procReadResult{attempted: true, ok: ok, row: row, counter: current}
					}
				}()
			}
			wg.Wait()
			for i, pid := range batch {
				res := results[i]
				if !res.attempted {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					res.row, res.counter, res.ok = read(ctx, pid)
				}
				if err := record(pid, res.row, res.counter, res.ok); err != nil {
					return nil, err
				}
			}
		}
	} else {
		for len(scan.pending) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			pid := scan.pending[0]
			row, current, ok := read(ctx, pid)
			if err := record(pid, row, current, ok); err != nil {
				return nil, err
			}
		}
	}
	if resuming {
		// The PID inventory may change between chunks. New arrivals are
		// sampled on the next sweep, and departed PIDs must disappear now.
		live := make(map[int32]bool, len(pids))
		for _, pid := range pids {
			live[pid] = true
		}
		scan.rows = slices.DeleteFunc(scan.rows, func(row Process) bool {
			if live[row.PID] {
				return false
			}
			delete(scan.counters, row.PID)
			return true
		})
	}
	c.sweep = nil
	c.proc = scan.counters
	return scan.rows, nil
}
