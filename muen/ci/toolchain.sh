#!/bin/sh
# Install the Muen GNAT toolchain and Ada libraries in /opt/gnat and /opt/ada
# (same compiler versions as Muen's muen-dev-env, libraries built from git).
set -ex

export ALIRE_SETTINGS_DIR=/opt/gnat/alire
mkdir -p /opt/gnat /opt/ada-src

curl -sSL --retry 5 -o /tmp/alr.zip \
	https://github.com/alire-project/alire/releases/download/v2.0.1/alr-2.0.1-bin-x86_64-linux.zip
unzip -o /tmp/alr.zip bin/alr -d /opt/gnat

/opt/gnat/bin/alr -n toolchain --select gnat_native=12.2.1
/opt/gnat/bin/alr -n toolchain --select gprbuild=22.0.1

. "$(dirname "$0")/env.sh"

cd /opt/ada-src
for r in xmlada aunit gprbuild gnatcoll-core; do
	git clone -q --depth 1 -b v23.0.0 https://github.com/AdaCore/$r.git
done

(cd xmlada && ./configure --prefix=/opt/ada --enable-shared=no && make -j"$(nproc)" static && make install-static)
(cd aunit && make -j"$(nproc)" && make install INSTALL=/opt/ada)
(cd gprbuild && make prefix=/opt/ada libgpr.build.static && make prefix=/opt/ada libgpr.install.static)
(cd gnatcoll-core && make prefix=/opt/ada LIBRARY_TYPES=static BUILD=PROD build && make prefix=/opt/ada LIBRARY_TYPES=static install)
