// The same measurements as library.neo with Go's standard library.
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

func report(name string, result int64, start time.Time) {
	fmt.Printf("%s %d %.1f\n", name, result, float64(time.Since(start).Nanoseconds())/1e6)
}

type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

func logLines(json bool, count int) int64 {
	c := &counter{}
	var h slog.Handler
	if json {
		h = slog.NewJSONHandler(c, nil)
	} else {
		h = slog.NewTextHandler(c, nil)
	}
	l := slog.New(h)
	for i := 0; i < count; i++ {
		l.Info("request served", "user", "anna", "request", i, "cached", i%2 == 0, "path", "/api/items/list all")
	}
	return c.n
}

func main() {
	_ = io.Discard
	a := time.Now()
	report("log-json", logLines(true, 300000), a)
	b := time.Now()
	report("log-text", logLines(false, 300000), b)

	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	c := time.Now()
	var offsets int64
	for i := int64(0); i < 2000000; i++ {
		_, off := time.Unix(i*997, 0).In(loc).Zone()
		offsets += int64(off)
	}
	report("timezone", offsets, c)

	d := time.Now()
	x := uint64(12345)
	for i := uint64(0); i < 50000000; i++ {
		x = (x*x + i + 7) % 4294967291
	}
	report("u64", int64(x), d)

	e := time.Now()
	var total int64
	name := "orders"
	for i := 0; i < 1000000; i++ {
		total += int64(len(fmt.Sprintf("user %d scored %d in %s: %t", i, i*7%1000, name, i%3 == 0)))
	}
	report("format", total, e)

	f := time.Now()
	var ok int64
	for i := 0; i < 1000; i++ {
		if exec.Command("/bin/true").Run() == nil {
			ok++
		}
	}
	report("spawn", ok, f)

	g := time.Now()
	var done int64
	for r := 0; r < 100; r++ {
		var wg sync.WaitGroup
		results := make([]int, 2000)
		for t := 0; t < 2000; t++ {
			wg.Add(1)
			go func(t int) { runtime.Gosched(); results[t] = len("x"); wg.Done() }(t)
		}
		wg.Wait()
		for _, v := range results {
			done += int64(v)
		}
	}
	report("tasks", done, g)
}
