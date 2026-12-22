// Muen subject example for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Hello world for a TamaGo subject on Muen with two SMP cores, it shows
// goroutines running on both cores and both cores halting while idle.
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

	if len(used) != cores {
		fmt.Printf("tamago-muen: SMP FAIL, goroutines ran on %d of %d cores\n", len(used), cores)
		return
	}

	if err := idleCheck(); err != nil {
		fmt.Printf("tamago-muen: SMP FAIL, %v\n", err)
		return
	}

	fmt.Printf("tamago-muen: SMP OK, goroutines ran on %d cores\n", cores)
}

// idleCheck verifies that idle cores halt and are woken by their timer
// (time.Sleep) and by the other core (goroutine hand-offs).
func idleCheck() error {
	var before [cores]uint64

	for i := range cores {
		before[i] = subject.Halts(i)
	}

	start := time.Now()
	time.Sleep(300 * time.Millisecond)
	fmt.Printf("tamago-muen: slept %v\n", time.Since(start))

	ping := make(chan int)
	pong := make(chan int)

	go func() {
		for n := range ping {
			pong <- n + 1
		}
	}()

	for n := 0; n < 100; {
		ping <- n
		n = <-pong
		time.Sleep(time.Millisecond)
	}
	close(ping)

	for i := range cores {
		n := subject.Halts(i) - before[i]
		fmt.Printf("tamago-muen: core %d halted %d times while idle\n", i, n)

		if n == 0 {
			return fmt.Errorf("core %d never halted", i)
		}
	}

	return nil
}
