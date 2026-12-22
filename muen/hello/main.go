// Muen subject example for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Hello world for a TamaGo subject on Muen with N SMP cores, it shows
// goroutines running on all cores, all cores halting while idle, a TSC
// based clock and crypto/rand served by the FIPS 140 DRBG (seeded by the CPU
// jitter entropy source).
//
//go:debug fips140=on
package main

import (
	"crypto/fips140"
	"crypto/rand"
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/usbarmory/tamago/board/muen/subject"
)

// number of cores, must match the policy (set with -X main.cores=N)
var cores = "2"

var n int

func main() {
	fmt.Printf("tamago-muen: hello from TamaGo %s on Muen\n", runtime.Version())

	var err error

	if n, err = strconv.Atoi(cores); err != nil || n < 1 || n > 64 {
		fmt.Printf("tamago-muen: SMP FAIL, invalid core count %q\n", cores)
		return
	}

	subject.InitSMP(n)
	fmt.Printf("tamago-muen: GOMAXPROCS=%d\n", runtime.GOMAXPROCS(-1))

	var wg sync.WaitGroup
	seen := make([][]int, n)

	for i := range n {
		seen[i] = make([]int, n)
		wg.Add(1)

		go func() {
			defer wg.Done()

			// stay busy, so that each goroutine keeps one P
			for end := time.Now().Add(200 * time.Millisecond); time.Now().Before(end); {
				if id := int(subject.CoreID()); id < n {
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

	if len(used) != n {
		fmt.Printf("tamago-muen: SMP FAIL, goroutines ran on %d of %d cores\n", len(used), n)
		return
	}

	if err := clockCheck(); err != nil {
		fmt.Printf("tamago-muen: SMP FAIL, %v\n", err)
		return
	}

	if err := idleCheck(); err != nil {
		fmt.Printf("tamago-muen: SMP FAIL, %v\n", err)
		return
	}

	fmt.Printf("tamago-muen: SMP OK, goroutines ran on %d cores\n", n)
}

// idleCheck verifies that idle cores halt and are woken by their timer
// (time.Sleep) and by the other core (goroutine hand-offs).
func idleCheck() error {
	before := make([]uint64, n)

	for i := range n {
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

	for n := 0; n < 10; {
		ping <- n
		n = <-pong
		time.Sleep(time.Millisecond)
	}
	close(ping)

	for i := range n {
		h := subject.Halts(i) - before[i]
		fmt.Printf("tamago-muen: core %d halted %d times while idle\n", i, h)

		if h == 0 {
			return fmt.Errorf("core %d never halted", i)
		}
	}

	return nil
}

// clockCheck verifies the clock resolution and that crypto/rand is served by
// the FIPS DRBG, whose CPU jitter entropy source needs a fine clock.
func clockCheck() error {
	res := time.Hour

	for prev, i := time.Now(), 0; i < 1000; i++ {
		now := time.Now()

		if d := now.Sub(prev); d > 0 && d < res {
			res = d
		}

		prev = now
	}

	fmt.Printf("tamago-muen: clock resolution %v\n", res)

	if res > 10*time.Microsecond {
		return fmt.Errorf("clock resolution %v too coarse", res)
	}

	if !fips140.Enabled() {
		return fmt.Errorf("FIPS 140 mode not enabled")
	}

	start := time.Now()
	buf := make([]byte, 32)
	rand.Read(buf)

	fmt.Printf("tamago-muen: FIPS 140 DRBG seeded in %v, %x\n", time.Since(start), buf[:8])

	return nil
}
