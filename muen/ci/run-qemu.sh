#!/bin/sh
# Boot a Muen ISO in QEMU/KVM with nested VMX (Muen's emulate setup) and wait
# for the TamaGo example result on the serial console.
#
# Usage: run-qemu.sh <muen.iso> <app> <cores> [timeout seconds]
set -e

ISO=$1
APP=$2
CORES=$3
TIMEOUT=${4:-180}
LOG=serial-$APP-$CORES.out

rm -f $LOG
qemu-system-x86_64 \
	-drive file="$ISO",index=0,media=disk,format=raw \
	-serial file:$LOG \
	-display none \
	-machine q35,accel=kvm,kernel-irqchip=split \
	-cpu IvyBridge-IBRS,+invtsc,+vmx \
	-m 5120 \
	-smp cores=$(python3 "$(dirname "$0")/../policy/gen.py" cpus "$APP" "$CORES"),threads=2,sockets=1 \
	-device intel-iommu,intremap=on,device-iotlb=on \
	-device virtio-net-pci,bus=pcie.0,addr=2.0,netdev=net0,disable-legacy=on,disable-modern=off,iommu_platform=on,ats=on \
	-netdev user,id=net0 \
	-device qemu-xhci,id=xhci,bus=pcie.0,addr=3.0 \
	-device rtl8139,bus=pcie.0,addr=4.0,netdev=net1 \
	-netdev user,id=net1 &
QEMU=$!

result=timeout
for i in $(seq 1 "$TIMEOUT"); do
	sleep 1
	if grep -q "tamago-muen: [A-Z]* OK" $LOG 2>/dev/null; then result=pass; break; fi
	if grep -q "tamago-muen: [A-Z]* FAIL" $LOG 2>/dev/null; then result=fail; break; fi
	kill -0 $QEMU 2>/dev/null || { result=exited; break; }
done

kill $QEMU 2>/dev/null || true
sleep 1

echo "=== serial console ==="
tr -d '\r' < $LOG || true
echo "=== result: $result after ${i}s ==="

[ "$result" = pass ]
