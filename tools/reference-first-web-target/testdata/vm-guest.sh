#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$1"
mkdir -p root/{dev,tmp,proc,sys,bin}
cp "$2" root/test
cp "$VM_BUSYBOX" root/bin/busybox
zstd -dc "$VM_E1000" > root/e1000.ko
cat >root/config
cat >root/init <<'BOOT'
#!/bin/busybox sh
set -e
/bin/busybox --install -s /bin
export PATH=/bin
mount -t devtmpfs devtmpfs /dev
mount -t proc proc /proc
mount -t sysfs sysfs /sys
insmod /e1000.ko
ip link set lo up
ip link set eth0 up
ip addr add 10.0.2.15/24 dev eth0
export TEI_GUEST=1
BOOT
# The two auth guests must survive the same full restore cycle as the host.
guest_timeout=15m
if [[ ${TEI_SENTINEL_VM:-} == 1 ]]; then guest_timeout=35m; fi
if [[ ${TEI_CUSTODIAN_VM:-} == 1 ]]; then guest_timeout=55m; fi
printf "exec /test -test.run '^TestWriterVMGuest$' -test.v -test.timeout=%s\n" "$guest_timeout" >>root/init
chmod +x root/init
(cd root && find . | cpio -o -H newc --quiet)>initrd
qemu-img create -q -f qcow2 disk 8M
case "${TEI_VM_ACCEL:-tcg}" in
    tcg) accel=(-accel tcg -cpu max) ;;
    kvm) accel=(-accel kvm -cpu host) ;;
    *) exit 2 ;;
esac
exec qemu-system-x86_64 -L "$VM_FIRMWARE" -bios "$VM_BIOS" "${accel[@]}" -m 512 -smp 2 \
 -nodefaults -display none -no-reboot -monitor none -qmp unix:qmp,server=on,wait=off \
 -serial file:console -kernel "$VM_KERNEL" -initrd initrd -append 'console=ttyS0 quiet panic=-1 nokaslr' \
 -drive file=disk,format=qcow2,if=ide \
 -netdev "user,id=net,hostfwd=tcp:127.0.0.1:$3-:8090,hostfwd=tcp:127.0.0.1:$4-:8091" \
 -device e1000,netdev=net,romfile=
