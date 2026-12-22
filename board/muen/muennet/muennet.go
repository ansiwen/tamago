// Muen virtual network driver
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package muennet implements a driver for Ethernet over a pair of Muen shared
// memory channels.
//
// Channels use the SHMStream v2 protocol, a ring of fixed size elements with a
// single writer that never blocks: a slow reader loses frames. The peer can be
// the muennet Linux module (`eth_dev` flag, default MTU, protocol
// 0x7ade5c549b08e814) or a Solo5 unikernel, as in NetHSM, or another instance
// of this driver.
//
// The peer is not trusted: reads never leave the receive channel, whatever its
// header and frame lengths claim.
package muennet

import (
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	// Protocol identifies Ethernet frames in the channel header.
	Protocol = 0x7ade5c549b08e814

	// FrameSize is the maximum size of a frame (1500 bytes MTU), without
	// checksum.
	FrameSize = 1514

	// a frame, padded to FrameSize, followed by its uint16 length
	elementSize = FrameSize + 2

	ethernetHeaderSize = 14

	// "SHMStream20=", base64-encoded
	shmStream20 = 0x487312b6b79a9b6d
)

// Receive errors
var (
	ErrIncompatible = errors.New("incompatible channel")
	ErrOverrun      = errors.New("channel overrun, frames lost")
	ErrLength       = errors.New("invalid frame length")
)

// header is the SHMStream v2 channel header, elements follow.
type header struct {
	transport uint64
	epoch     uint64 // 0 while the writer is not active
	protocol  uint64
	size      uint64
	elements  uint64
	_         uint64
	wsc       uint64 // elements written, including one being written
	wc        uint64 // elements written
}

const headerSize = uint64(unsafe.Sizeof(header{}))

// Net represents a Muen network device instance.
type Net struct {
	// Rx is the memory of the channel written by the peer
	Rx []byte
	// Tx is the memory of the channel written by this device
	Tx []byte

	// PollInterval is how long Receive sleeps when there is no frame, so
	// that a receive loop lets the core halt. Channels carry no
	// notification.
	PollInterval time.Duration

	rxMutex sync.Mutex
	epoch   uint64 // peer epoch in use, 0 if none
	ring    uint64 // elements in Rx
	rc      uint64 // elements read

	txMutex sync.Mutex
	wc      uint64 // elements written
}

func hdr(mem []byte) *header {
	return (*header)(unsafe.Pointer(&mem[0]))
}

// element returns element n of a ring with the argument number of elements.
func element(mem []byte, n uint64, elements uint64) []byte {
	off := headerSize + n%elements*elementSize
	return mem[off : off+elementSize]
}

func capacity(mem []byte) uint64 {
	return (uint64(len(mem)) - headerSize) / elementSize
}

// Init initializes the network device and activates its transmit channel.
func (hw *Net) Init() error {
	if minSize := headerSize + elementSize; uint64(len(hw.Rx)) < minSize || uint64(len(hw.Tx)) < minSize {
		return errors.New("invalid channel size")
	}

	hw.rxMutex.Lock()
	hw.epoch = 0
	hw.rxMutex.Unlock()

	hw.txMutex.Lock()
	defer hw.txMutex.Unlock()

	h := hdr(hw.Tx)

	atomic.StoreUint64(&h.epoch, 0)
	clear(hw.Tx[headerSize:])

	h.transport = shmStream20
	h.protocol = Protocol
	h.size = elementSize
	h.elements = capacity(hw.Tx)
	atomic.StoreUint64(&h.wsc, 0)
	atomic.StoreUint64(&h.wc, 0)
	hw.wc = 0

	// any new non-zero value makes the peer restart from the first element
	atomic.StoreUint64(&h.epoch, rand.Uint64()|1)

	return nil
}

// Transmit transmits a single Ethernet frame, without checksum. It never
// blocks, the frame is lost if the peer does not keep up.
func (hw *Net) Transmit(buf []byte) error {
	if len(buf) < ethernetHeaderSize || len(buf) > FrameSize {
		return ErrLength
	}

	hw.txMutex.Lock()
	defer hw.txMutex.Unlock()

	h := hdr(hw.Tx)
	e := element(hw.Tx, hw.wc, capacity(hw.Tx))
	hw.wc++

	atomic.StoreUint64(&h.wsc, hw.wc)
	clear(e[copy(e, buf):FrameSize])
	binary.LittleEndian.PutUint16(e[FrameSize:], uint16(len(buf)))
	atomic.StoreUint64(&h.wc, hw.wc)

	return nil
}

// Receive receives a single Ethernet frame, without checksum. If there is none
// it returns 0 after PollInterval.
func (hw *Net) Receive(buf []byte) (n int, err error) {
	n, err = hw.receive(buf)

	// an incompatible peer may restart
	if n == 0 && (err == nil || err == ErrIncompatible) && hw.PollInterval > 0 {
		time.Sleep(hw.PollInterval)
	}

	return
}

func (hw *Net) receive(buf []byte) (n int, err error) {
	hw.rxMutex.Lock()
	defer hw.rxMutex.Unlock()

	h := hdr(hw.Rx)
	epoch := atomic.LoadUint64(&h.epoch)

	if epoch == 0 {
		hw.epoch = 0
		return 0, nil
	}

	if epoch != hw.epoch {
		if err = hw.synchronize(epoch); err != nil {
			return 0, err
		}
	}

	switch pending := atomic.LoadUint64(&h.wc) - hw.rc; {
	case pending == 0:
		return 0, nil
	case pending > hw.ring:
		return 0, hw.overrun()
	}

	e := element(hw.Rx, hw.rc, hw.ring)

	// the peer can change the element at any time, read its length once
	length := int(binary.LittleEndian.Uint16(e[FrameSize:]))
	valid := length >= ethernetHeaderSize && length <= FrameSize && length <= len(buf)

	if valid {
		copy(buf, e[:length])
	}

	// the element is only valid if it was not overwritten meanwhile
	if atomic.LoadUint64(&h.wsc)-hw.rc > hw.ring {
		return 0, hw.overrun()
	}

	if atomic.LoadUint64(&h.epoch) != epoch {
		return 0, nil
	}

	hw.rc++

	if !valid {
		return 0, ErrLength
	}

	return length, nil
}

// synchronize starts reading the argument epoch from its first element.
func (hw *Net) synchronize(epoch uint64) error {
	h := hdr(hw.Rx)
	hw.epoch = 0

	transport := atomic.LoadUint64(&h.transport)
	protocol := atomic.LoadUint64(&h.protocol)
	size := atomic.LoadUint64(&h.size)
	elements := atomic.LoadUint64(&h.elements)

	if transport != shmStream20 || protocol != Protocol || size != elementSize || elements == 0 || elements > capacity(hw.Rx) {
		return ErrIncompatible
	}

	hw.ring = elements
	hw.rc = 0
	hw.epoch = epoch

	return nil
}

// overrun skips all elements written so far.
func (hw *Net) overrun() error {
	hw.rc = atomic.LoadUint64(&hdr(hw.Rx).wc)
	return ErrOverrun
}
