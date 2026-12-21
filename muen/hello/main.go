// Muen subject example for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Hello world for a TamaGo subject on Muen with two SMP cores, it shows
// goroutines running on both cores.
package main

import (
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/usbarmory/tamago/board/muen/subject"
)

const cores = 2

func main() {
	fmt.Printf("tamago-muen: hello from TamaGo %s on Muen\n", runtime.Version())

	subject.InitSMP(cores)
	fmt.Printf("tamago-muen: GOMAXPROCS=%d\n", runtime.GOMAXPROCS(-1))

	var wg sync.WaitGroup
	seen := make([][cores]int, cores)

	for i := range cores {
		wg.Add(1)

		go func() {
			defer wg.Done()

			// stay busy, so that each goroutine keeps one P
			for end := time.Now().Add(200 * time.Millisecond); time.Now().Before(end); {
				if id := subject.CoreID(); id < cores {
					seen[i][id]++
				}
			}
		}()
	}

	wg.Wait()

	used := map[int]bool{}

	for i, counts := range seen {
		for core, n := range counts {
			if n > 0 {
				fmt.Printf("tamago-muen: goroutine %d ran on core %d (%d samples)\n", i, core, n)
				used[core] = true
			}
		}
	}

	if len(used) == cores {
		fmt.Printf("tamago-muen: SMP OK, goroutines ran on %d cores\n", cores)
	} else {
		fmt.Printf("tamago-muen: SMP FAIL, goroutines ran on %d of %d cores\n", len(used), cores)
	}
}
