# Sourced by the disposable fixture. Run PostgreSQL and its recovery
# controller inside one VM. All guest files including PGDATA live in RAM.
start_memory_witness() {
    memory_dir=$(mktemp -d /tmp/tei-witness.XXXXXXXX)
    export TEI_MEMORY_DIR="$memory_dir"
    (
        set -eo pipefail
        umask 022
        cd "$memory_dir"
        mkdir -p root/{proc,sys,dev,run,tmp,bin,var/lib/postgresql} runtime
        docker run --rm --network none postgres:17.12-alpine sh -c \
          'tar cf - --exclude="libLLVM*" --exclude=bitcode --exclude=include usr/local usr/share/icu usr/share/zoneinfo lib usr/lib/*.so* etc/passwd etc/group etc/nsswitch.conf etc/ssl' | tar xf -
        mv usr etc root/
        cp -a lib/. root/lib/
        cp "$VM_BUSYBOX" root/bin/busybox
        zstd -dc "$VM_E1000" >root/e1000.ko
        printf '%s\n' "$POSTGRES_PASSWORD" >root/password
        openssl rand -hex 16 >root/boot-id
        docker network inspect -f '{{(index .IPAM.Config 0).Subnet}}' "$network" >root/subnet
        cat >root/init <<'BOOT'
#!/bin/busybox sh
set -e
/bin/busybox --install -s /bin
export PATH=/usr/local/bin:/bin LC_ALL=C PGDATA=/data
mount -t devtmpfs devtmpfs /dev
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mkdir -p /dev/shm /data /run/postgresql
chmod 1777 /dev/shm /tmp
chmod 755 / /run
chmod 600 /password
chown postgres /data /password /run/postgresql
insmod /e1000.ko
ip link set lo up
ip link set eth0 up
ip addr add 10.0.2.15/24 dev eth0
ip route add default via 10.0.2.2
gosu postgres initdb -D /data --no-sync --auth-local=trust --auth-host=scram-sha-256 --pwfile=/password >/dev/null
echo 'host all all 10.0.2.0/24 scram-sha-256' >>/data/pg_hba.conf
echo "host all all $(cat /subnet) scram-sha-256" >>/data/pg_hba.conf
gosu postgres pg_ctl -D /data -o "-c cluster_name=$(cat /boot-id) -c listen_addresses=* -c shared_buffers=32MB -c jit=off" -w start
gosu postgres createdb witness
until gosu postgres psql -XAt -d witness -c "select to_regprocedure('run_controller()') is not null" | grep -qx t; do sleep 1; done
exec gosu postgres psql -X -d witness -c 'CALL run_controller()'
BOOT
        chmod +x root/init
        (cd root && find . | cpio -o -H newc --quiet)>initrd
        qemu-img create -q -f qcow2 disk 8M
        cp "$VM_KERNEL" kernel
        cp "$VM_BIOS" bios
        cp -R "$VM_FIRMWARE" firmware
        cp -L "$VM_QEMU" runtime/qemu
        ldd "$VM_QEMU" | awk '/=> \// {print $3} /^\s*\//{print $1}' |
            while read -r lib; do cp -L "$lib" runtime/; done
        cp -L /lib64/ld-linux-x86-64.so.2 runtime/
    )
    witness=$(PGPASSWORD="$POSTGRES_PASSWORD" docker run --rm -d --network "$network" \
        --network-alias writer-marker -p 127.0.0.1::5432 -e PGHOST=127.0.0.1 -e PGPASSWORD \
        --device /dev/kvm --group-add "$(stat -c %g /dev/kvm)" --user "$(id -u):$(id -g)" \
        --cap-drop ALL --security-opt no-new-privileges -v "$memory_dir:/vm" -w /vm \
        --entrypoint /vm/runtime/ld-linux-x86-64.so.2 postgres:17.12-alpine \
        --library-path /vm/runtime /vm/runtime/qemu -L firmware -bios bios -accel kvm -cpu host -m 1024 -smp 2 \
        -nodefaults -display none -no-reboot -monitor none -qmp unix:qmp,server=on,wait=off \
        -serial file:console -kernel kernel -initrd initrd -append 'console=ttyS0 quiet panic=-1 nokaslr' \
        -drive file=disk,format=qcow2,if=ide -netdev user,id=net,restrict=on,hostfwd=tcp::5432-:5432 \
        -device e1000,netdev=net,romfile=)
}
