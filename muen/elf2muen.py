#!/usr/bin/env python3
# Muen subject image tool for tamago/amd64
# https://github.com/usbarmory/tamago
#
# Copyright (c) The TamaGo Authors. All Rights Reserved.
#
# Use of this source code is governed by the license
# that can be found in the LICENSE file.

"""Convert a TamaGo ELF to a flat image loaded at the start of the subject
`ram` region (BSS included, as the region is not zeroed), print its entry
point as Ada hex literal for the policy RIP."""

import struct
import sys

if len(sys.argv) != 4:
    sys.exit(f"usage: {sys.argv[0]} <elf> <image> <ram start>")

elf_path, out_path, base = sys.argv[1], sys.argv[2], int(sys.argv[3], 0)
elf = open(elf_path, "rb").read()

if elf[:4] != b"\x7fELF" or elf[4] != 2 or elf[5] != 1:
    sys.exit("not a little endian ELF64 file")

entry, phoff = struct.unpack_from("<QQ", elf, 0x18)
phentsize, phnum = struct.unpack_from("<HH", elf, 0x36)

image = bytearray()

for i in range(phnum):
    p_type, _, offset, vaddr, _, filesz, memsz, _ = struct.unpack_from(
        "<IIQQQQQQ", elf, phoff + i * phentsize)

    if p_type != 1:  # PT_LOAD
        continue

    if vaddr < base:
        sys.exit(f"segment at {vaddr:#x} below ram start {base:#x}")

    start = vaddr - base
    end = start + memsz

    if len(image) < end:
        image.extend(bytes(end - len(image)))

    image[start:start + filesz] = elf[offset:offset + filesz]

if not base <= entry < base + len(image):
    sys.exit(f"entry {entry:#x} outside image")

open(out_path, "wb").write(image)
print("16#%04x_%04x#" % (entry >> 16, entry & 0xffff))
