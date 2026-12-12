// One byte per flag. The marking pass is sequential, matching examples/sieve.neo.
package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
)

func split(n int, work func(int, int, int)) {
	workers := runtime.GOMAXPROCS(0)
	if workers == 1 || n < 1024 {
		work(0, 0, n)
		return
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) { defer wg.Done(); work(w, n*w/workers, n*(w+1)/workers) }(w)
	}
	wg.Wait()
}
func main() {
	n, err := strconv.Atoi(os.Args[1])
	if err != nil || n < 2 {
		panic("expected n >= 2")
	}
	flags := make([]bool, n+1)
	split(len(flags), func(_ int, lo, hi int) {
		for i := lo; i < hi; i++ {
			flags[i] = i >= 2
		}
	})
	for i := 2; i <= n/i; i++ {
		if flags[i] {
			for j := i * i; j <= n; j += i {
				flags[j] = false
			}
		}
	}
	sums := make([]int, runtime.GOMAXPROCS(0))
	split(len(flags), func(w, lo, hi int) {
		s := 0
		for _, p := range flags[lo:hi] {
			if p {
				s++
			}
		}
		sums[w] = s
	})
	total := 0
	for _, s := range sums {
		total += s
	}
	fmt.Println(total)
}
