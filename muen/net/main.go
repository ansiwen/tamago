// Muen subject example for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// TCP/IP between two TamaGo subjects on Muen, through a pair of shared memory
// channels. The same image runs in both subjects: `tamago_peer` serves HTTP,
// `tamago` (N SMP cores) sends requests to it from parallel goroutines and
// verifies the replies.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"

	gnet "github.com/usbarmory/go-net"

	"github.com/usbarmory/tamago/board/muen/muennet"
	"github.com/usbarmory/tamago/board/muen/subject"
)

const (
	clientIP = "10.0.0.1"
	serverIP = "10.0.0.2"

	clients  = 4
	requests = 8
	bodySize = 128 << 10
)

// number of cores of the client, must match the policy (set with -X main.cores=N)
var cores = "1"

func main() {
	var err error

	if subject.Name() == "tamago_peer" {
		err = serve()
	} else if err = request(); err == nil {
		fmt.Printf("tamago-muen: NET OK\n")
	}

	if err != nil {
		fmt.Printf("tamago-muen: NET FAIL, %s: %v\n", subject.Name(), err)
	}

	select {}
}

func initNet(ip string) (err error) {
	hw := &muennet.Net{
		PollInterval: 100 * time.Microsecond,
	}

	if hw.Rx, _, err = subject.Channel("net|in"); err != nil {
		return
	}

	if hw.Tx, _, err = subject.Channel("net|out"); err != nil {
		return
	}

	if err = hw.Init(); err != nil {
		return
	}

	iface := &gnet.Interface{NetworkDevice: hw}

	if err = iface.Init(ip+"/24", "", ""); err != nil {
		return
	}

	net.SocketFunc = iface.Stack.Socket
	go iface.Start(context.Background())

	return
}

func serve() (err error) {
	if err = initNet(serverIP); err != nil {
		return
	}

	return http.ListenAndServe(serverIP+":80", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)

		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Write(body)
	}))
}

func request() (err error) {
	n, err := strconv.Atoi(cores)

	if err != nil {
		return
	}

	subject.InitSMP(n)

	if err = initNet(clientIP); err != nil {
		return
	}

	// the server may still be starting
	for i := 0; ; i++ {
		if err = echo([]byte("hello")); err == nil {
			break
		}

		if i == 30 {
			return
		}

		time.Sleep(time.Second)
	}

	var wg sync.WaitGroup
	errs := make(chan error, clients)
	start := time.Now()

	for range clients {
		wg.Go(func() {
			body := make([]byte, bodySize)
			rand.Read(body)

			for range requests {
				if err := echo(body); err != nil {
					errs <- err
					return
				}
			}
		})
	}

	wg.Wait()

	if len(errs) > 0 {
		return <-errs
	}

	fmt.Printf("tamago-muen: %d HTTP echoes of %d KiB in %v, GOMAXPROCS=%d\n",
		clients*requests, bodySize>>10, time.Since(start), runtime.GOMAXPROCS(-1))

	// an idle network must not keep the core busy
	halts := subject.Halts(0)
	time.Sleep(300 * time.Millisecond)

	if halts = subject.Halts(0) - halts; halts == 0 {
		return fmt.Errorf("core 0 never halted")
	}

	fmt.Printf("tamago-muen: core 0 halted %d times while the network was idle\n", halts)

	return
}

func echo(body []byte) error {
	client := http.Client{Timeout: 20 * time.Second}
	res, err := client.Post("http://"+serverIP, "application/octet-stream", bytes.NewReader(body))

	if err != nil {
		return err
	}
	defer res.Body.Close()

	got, err := io.ReadAll(res.Body)

	if err != nil {
		return err
	}

	if res.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		return fmt.Errorf("invalid reply, status %d, %d bytes", res.StatusCode, len(got))
	}

	return nil
}
