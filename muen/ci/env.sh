# Muen GNAT toolchain environment (see toolchain.sh), source it.
for d in /opt/gnat/alire/cache/toolchains/gnat_native_* /opt/gnat/alire/cache/toolchains/gprbuild_*; do
	PATH="$d/bin:$PATH"
done
export PATH
export GPR_PROJECT_PATH=/opt/ada/share/gpr
