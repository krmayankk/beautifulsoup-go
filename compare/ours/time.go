package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// measure answers with the median time that some work on a page takes. It does
// the work as often as "runs" says, and goes on until "ms" milliseconds have
// passed. compare/original.py measures in the same way.
func measure(request []byte) (any, error) {
	var q struct {
		place
		Work     string  `json:"work"`
		Selector string  `json:"selector"`
		Runs     int     `json:"runs"`
		Ms       float64 `json:"ms"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	page, _, err := q.find()
	if err != nil {
		return nil, err
	}
	var work func() error
	switch q.Work {
	case "read":
		work = func() error { _, _, err := q.find(); return err }
	case "select":
		work = func() error { _, err := page.Select(q.Selector); return err }
	case "print":
		work = func() error { _ = page.String(); return nil }
	default:
		return nil, fmt.Errorf("unknown work %q", q.Work)
	}
	var times []time.Duration
	var total time.Duration
	for len(times) < max(q.Runs, 1) || milliseconds(total) < q.Ms {
		start := time.Now()
		if err := work(); err != nil {
			return nil, err
		}
		d := time.Since(start)
		times = append(times, d)
		total += d
	}
	slices.Sort(times)
	n := len(times)
	median := (times[(n-1)/2] + times[n/2]) / 2
	return map[string]float64{"ms": milliseconds(median)}, nil
}

func milliseconds(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
