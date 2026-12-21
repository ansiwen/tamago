#!/bin/sh
# Clone Muen ($MUEN_REF, default v1.1.1) to $1 and build its tools.
set -ex

MUEN_DIR=$1
git clone -q --depth 1 -b "${MUEN_REF:-v1.1.1}" https://git.codelabs.ch/git/muen.git "$MUEN_DIR"
git -C "$MUEN_DIR" submodule update --init --depth 50 \
	tools/sbs components/tau0-static components/libxhcidbg

. "$(dirname "$0")/env.sh"
make -C "$MUEN_DIR" -j"$(nproc)" tools
