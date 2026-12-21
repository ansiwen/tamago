# Muen system with a 2-core TamaGo subject
# https://github.com/usbarmory/tamago
#
# Copyright (c) The TamaGo Authors. All Rights Reserved.
#
# Use of this source code is governed by the license
# that can be found in the LICENSE file.
#
# Requirements: a Muen v1.1.1 tree with built tools (MUEN_DIR), the Muen
# GNAT toolchain in PATH and the TamaGo Go distribution (TAMAGO).

MUEN_DIR ?= $(HOME)/muen
TAMAGO   ?= go
# Muen hardware and platform description (relative to $(MUEN_DIR)/policy)
HARDWARE ?= hardware/qemu-kvm.xml
PLATFORM ?= platform/$(notdir $(HARDWARE))

OBJ_DIR  := $(CURDIR)/obj

# scheduling ticks per second, 1 tick = 10 us as in NetHSM
TICK_RATE ?= 100000

RAMSTART := 0x10000000
SYSTEM   := $(OBJ_DIR)/tamago_smp_system.xml

# Muen components needed by the policy (no Linux)
COMPONENTS := libmuchannel libmucontroltypes libmucontrol libmudebuglog \
	libmuinit libmutime libmusinfo libmudm libxhcidbg muinit dbgserver sm time

MUEN_MAKE = $(MAKE) -C $(MUEN_DIR) NO_PROOF=1 COMPONENTS="$(COMPONENTS)" \
	SYSTEM=$(SYSTEM) HARDWARE=$(HARDWARE) PLATFORM=$(PLATFORM)

.PHONY: all elf pack iso clean

all: iso

$(OBJ_DIR):
	mkdir -p $@

elf: | $(OBJ_DIR)
	cd .. && GOOS=tamago GOOSPKG=github.com/usbarmory/tamago GOARCH=amd64 \
		$(TAMAGO) build -trimpath -ldflags "-T 0x10010000 -R 0x1000" \
		-o $(OBJ_DIR)/hello.elf ./muen/hello

$(OBJ_DIR)/tamago.bin $(OBJ_DIR)/entry: elf
	./elf2muen.py $(OBJ_DIR)/hello.elf $(OBJ_DIR)/tamago.bin $(RAMSTART) > $(OBJ_DIR)/entry

$(SYSTEM): policy/tamago_smp_system.xml $(OBJ_DIR)/entry FORCE
	sed -e "s/@TAMAGO_ENTRY@/$$(cat $(OBJ_DIR)/entry)/" \
		-e "s/@TICK_RATE@/$(TICK_RATE)/" $< > $@

FORCE:

pack: $(SYSTEM) $(OBJ_DIR)/tamago.bin
	# Muen wipes policy/obj on configuration changes, start clean
	rm -rf $(MUEN_DIR)/policy/obj && mkdir -p $(MUEN_DIR)/policy/obj
	cp $(OBJ_DIR)/tamago.bin $(MUEN_DIR)/policy/obj/
	$(MUEN_MAKE) pack

iso: pack
	$(MUEN_MAKE) -C emulate iso
	cp $(MUEN_DIR)/emulate/muen.iso $(OBJ_DIR)/

clean:
	rm -rf $(OBJ_DIR)
