// Muen virtual network driver
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package muennet

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unsafe"
)

const testRing = 4

// channel returns 8 byte aligned memory for testRing elements.
func channel() []byte {
	m := make([]uint64, (headerSize+testRing*elementSize)/8+1)
	return unsafe.Slice((*byte)(unsafe.Pointer(&m[0])), len(m)*8)
}

func pair(t *testing.T) (a, b *Net) {
	x, y := channel(), channel()
	a, b = &Net{Rx: x, Tx: y}, &Net{Rx: y, Tx: x}

	if err := a.Init(); err != nil {
		t.Fatal(err)
	}

	// b not active yet
	expect(t, a, nil, nil)

	if err := b.Init(); err != nil {
		t.Fatal(err)
	}

	return
}

func frame(c byte, size int) []byte {
	return bytes.Repeat([]byte{c}, size)
}

func send(t *testing.T, hw *Net, f []byte) {
	t.Helper()

	if err := hw.Transmit(f); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, hw *Net, f []byte, e error) {
	t.Helper()
	buf := make([]byte, FrameSize)

	if n, err := hw.Receive(buf); err != e || !bytes.Equal(buf[:n], f) {
		t.Fatalf("received %d bytes, %v, expected %d bytes, %v", n, err, len(f), e)
	}
}

func TestFrames(t *testing.T) {
	a, b := pair(t)

	// wraps around the ring
	for i := range 3 * testRing {
		f := frame(byte(i), 14+i*100)
		send(t, a, f)
		expect(t, b, f, nil)
		expect(t, b, nil, nil)
	}

	for _, size := range []int{0, 13, FrameSize + 1} {
		if err := a.Transmit(frame(1, size)); err != ErrLength {
			t.Fatalf("size %d, %v", size, err)
		}
	}
}

func TestLayout(t *testing.T) {
	a, _ := pair(t)
	send(t, a, frame(0xaa, 60))

	for i, v := range map[int]uint64{0: shmStream20, 2: Protocol, 3: 1516, 4: testRing, 6: 1, 7: 1} {
		if x := binary.LittleEndian.Uint64(a.Tx[i*8:]); x != v {
			t.Errorf("header field %d is %#x, expected %#x", i, x, v)
		}
	}

	if e := a.Tx[64:]; e[59] != 0xaa || e[60] != 0 || e[1514] != 60 || e[1515] != 0 {
		t.Error("invalid element")
	}
}

func TestOverrun(t *testing.T) {
	a, b := pair(t)

	// a full ring is not an overrun
	for i := range testRing {
		send(t, a, frame(byte(i), 60))
	}

	expect(t, b, frame(0, 60), nil)
	send(t, a, frame(9, 60))
	send(t, a, frame(9, 60))
	expect(t, b, nil, ErrOverrun)

	send(t, a, frame(5, 60))
	expect(t, b, frame(5, 60), nil)
}

func TestRestart(t *testing.T) {
	a, b := pair(t)
	send(t, a, frame(1, 60))
	expect(t, b, frame(1, 60), nil)

	if err := a.Init(); err != nil {
		t.Fatal(err)
	}

	send(t, a, frame(2, 60))
	expect(t, b, frame(2, 60), nil)
}

func TestHostilePeer(t *testing.T) {
	for _, test := range []struct {
		off int // in Tx
		val uint64
		err error
	}{
		{0, 0, ErrIncompatible},
		{16, 0, ErrIncompatible},
		{24, 0, ErrIncompatible},
		{24, 1 << 63, ErrIncompatible},
		{32, 0, ErrIncompatible},
		{32, testRing + 1, ErrIncompatible},
		{32, 1 << 63, ErrIncompatible},
		{48, 1 << 63, ErrOverrun},
		{56, 1 << 63, ErrOverrun},
	} {
		a, b := pair(t)
		send(t, a, frame(1, 60))
		binary.LittleEndian.PutUint64(a.Tx[test.off:], test.val)

		expect(t, b, nil, test.err)
	}

	for _, length := range []uint16{0, 13, FrameSize + 1, 0xffff} {
		a, b := pair(t)
		send(t, a, frame(1, 60))
		binary.LittleEndian.PutUint16(a.Tx[64+FrameSize:], length)
		expect(t, b, nil, ErrLength)
		expect(t, b, nil, nil)
	}
}
