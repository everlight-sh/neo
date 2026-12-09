// The same work as types.neo. Go has no sum type: the shapes are a struct
// with a kind, the fastest form it offers.
package main

import (
	"fmt"
	"os"
	"strconv"
)

type Shape struct {
	kind    uint8
	a, b, c float64
}

func area(s *Shape) float64 {
	switch s.kind {
	case 0:
		return 0
	case 1:
		return s.a * s.a * 3
	case 2:
		return s.a * s.b
	}
	return s.a + s.b*2 + s.c*4
}
func shape(i int) Shape {
	x := float64(i % 10)
	switch i % 4 {
	case 0:
		return Shape{kind: 0}
	case 1:
		return Shape{kind: 1, a: x}
	case 2:
		return Shape{kind: 2, a: x, b: 2}
	}
	return Shape{kind: 3, a: x, b: 1, c: 0.5}
}

type Measured interface{ size() float64 }
type Disc struct{ radius float64 }
type Box struct{ width, height float64 }

func (d Disc) size() float64 { return d.radius * d.radius * 3 }
func (b Box) size() float64  { return b.width * b.height }
func total[T Measured](items []T) float64 {
	all := 0.0
	for i := range items {
		all += items[i].size()
	}
	return all
}
func main() {
	mode, _ := strconv.Atoi(os.Args[1])
	n, _ := strconv.Atoi(os.Args[2])
	rounds, _ := strconv.Atoi(os.Args[3])
	all := 0.0
	if mode == 0 {
		shapes := make([]Shape, n)
		for i := range shapes {
			shapes[i] = shape(i)
		}
		for r := 0; r < rounds; r++ {
			part := 0.0
			for i := range shapes {
				part += area(&shapes[i])
			}
			all += part
		}
	} else {
		discs := make([]Disc, n)
		boxes := make([]Box, n)
		for i := 0; i < n; i++ {
			discs[i] = Disc{float64(i % 10)}
			boxes[i] = Box{float64(i % 7), 2}
		}
		for r := 0; r < rounds; r++ {
			all = all + total(discs) + total(boxes)
		}
	}
	fmt.Println(int64(all))
}
