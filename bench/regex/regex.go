// The same counts as regex.neo with Go's standard regexp package.
package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"time"
)

func timed(name, pattern string, text []byte, rounds int) {
	re := regexp.MustCompile(pattern)
	best := time.Duration(-1)
	count := 0
	for i := 0; i < rounds; i++ {
		start := time.Now()
		count = len(re.FindAllIndex(text, -1))
		took := time.Since(start)
		if best < 0 || took < best {
			best = took
		}
	}
	fmt.Printf("%s %d %.1f\n", name, count, float64(best.Nanoseconds())/1e6)
}

func main() {
	text, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	rounds := 3
	if len(os.Args) > 2 {
		rounds, _ = strconv.Atoi(os.Args[2])
	}
	timed("literal", `status=500`, text, rounds)
	timed("date", `\d{4}-\d{2}-\d{2}`, text, rounds)
	timed("email", `[a-z0-9._]+@[a-z0-9.-]+\.[a-z]{2,}`, text, rounds)
	timed("alternation", `ERROR|WARN|FATAL`, text, rounds)
	timed("nocase", `(?i)USER=[a-z]+\d*`, text, rounds)
	timed("suffix", `[a-z]+ing\b|qu[a-z]+`, text, rounds)
	timed("nomatch", `\d+\.\d+\.\d+\.\d+\.\d+`, text, rounds)
	re := regexp.MustCompile(`ip=(\d+)\.(\d+)\.(\d+)\.(\d+)`)
	start := time.Now()
	total := 0
	for _, m := range re.FindAllSubmatch(text, -1) {
		for g := 1; g <= 4; g++ {
			v, _ := strconv.Atoi(string(m[g]))
			total += v
		}
	}
	fmt.Printf("captures %d %.1f\n", total, float64(time.Since(start).Nanoseconds())/1e6)
}
