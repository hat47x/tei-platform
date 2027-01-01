# Sourced by the disposable fixture. Run PostgreSQL and its recovery
# controller inside one VM. All guest files including PGDATA live in RAM.
start_memory_witness() {
    local role=${1:-witness} alias=writer-marker restrict=on guest_dir member
    guest_dir=$(mktemp -d /tmp/tei-witness.XXXXXXXX)
    if [[ $role == fence ]]; then
        fence_dir=$guest_dir
        export TEI_FENCE_DIR="$guest_dir"
        alias=writer-fence
    elif [[ $role == custodian ]]; then
        custodian_dir=$guest_dir
        export TEI_CUSTODIAN_DIR="$custodian_dir"
        alias=writer-custodian
    elif [[ $role == scribe ]]; then
        scribe_dir=$guest_dir
        export TEI_SCRIBE_DIR="$scribe_dir"
        alias=writer-scribe
    elif [[ $role == recorder ]]; then
        recorder_dir=$guest_dir
        export TEI_RECORDER_DIR="$recorder_dir"
        alias=writer-recorder
    elif [[ $role == attestor ]]; then
        attestor_dir=$guest_dir
        export TEI_ATTESTOR_DIR="$attestor_dir"
        alias=writer-attestor
    elif [[ $role == sentinel ]]; then
        sentinel_dir=$guest_dir
        export TEI_SENTINEL_DIR="$sentinel_dir"
        alias=writer-sentinel
    elif [[ $role == keeper ]]; then
        keeper_dir=$guest_dir
        export TEI_KEEPER_DIR="$keeper_dir"
        alias=writer-keeper
    elif [[ $role == watcher ]]; then
        watcher_dir=$guest_dir
        export TEI_WATCHER_DIR="$watcher_dir"
        alias=writer-watcher
    elif [[ $role == receipt ]]; then
        receipt_dir=$guest_dir
        export TEI_RECEIPT_DIR="$receipt_dir"
        alias=writer-receipt
    elif [[ $role == history ]]; then
        history_dir=$guest_dir
        export TEI_HISTORY_DIR="$history_dir"
        alias=writer-history
    elif [[ $role == volume ]]; then
        volume_dir=$guest_dir
        export TEI_VOLUME_DIR="$volume_dir"
        alias=writer-volume
    elif [[ $role == issuer ]]; then
        issuer_dir=$guest_dir
        export TEI_ISSUER_DIR="$issuer_dir"
        alias=writer-issuer
    elif [[ $role == standby ]]; then
        standby_dir=$guest_dir
        export TEI_STANDBY_DIR="$standby_dir"
        alias=identity-next
        restrict=off
        docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$db" >"$guest_dir/primary"
    else
        memory_dir=$guest_dir
        export TEI_MEMORY_DIR="$memory_dir"
    fi
    (
        set -eo pipefail
        umask 022
        cd "$guest_dir"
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
        if [[ $role == standby ]]; then cp primary root/primary; fi
        if [[ $role == issuer || $role == volume || $role == history || $role == receipt || $role == watcher || $role == keeper || $role == sentinel || $role == attestor || $role == recorder || $role == scribe || $role == custodian ]]; then echo "$role" >root/issuer; fi
        if [[ $role == fence || $role == issuer || $role == volume || $role == history || $role == receipt || $role == watcher || $role == keeper || $role == sentinel || $role == attestor || $role == recorder || $role == scribe || $role == custodian ]]; then cp "$sink_dir/tei-retain" root/usr/local/bin/; fi
        if [[ $role == fence && ${TEI_CHANNEL_VM:-} == 1 ]]; then touch root/guest-channel; fi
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
if [ -e /primary ]; then
    # This launcher and its high-water mark live in the restored RAM.
    ip route add "$(cat /subnet)" via 10.0.2.2
    export PGPASSWORD=$(cat /password)
    # Wait for guest networking before starting the single physical backup.
    attempts=0
    until gosu postgres pg_isready -q -t 1 -h "$(cat /primary)" -U postgres -d identity; do
        attempts=$((attempts+1))
        [ "$attempts" -lt 20 ] || exit 1
        sleep 1
    done
    gosu postgres pg_basebackup -h "$(cat /primary)" -U postgres -D /data -X stream -R -c fast
    chmod 700 /data
    nonce=$(tr -d - </proc/sys/kernel/random/uuid)
    gosu postgres pg_ctl -D /data -o "-c cluster_name=$nonce -c listen_addresses=* -c wal_receiver_timeout=4s -c wal_retrieve_retry_interval=500ms -c jit=off" -w start
    boot=$(cat /proc/sys/kernel/random/boot_id)
    until gosu postgres psql -XAtq -d identity -c "select to_regclass('public.writer_incarnation') is not null" | grep -qx t; do sleep 1; done
    high=0
    while :; do
        n=$(gosu postgres psql -XAtq -d identity -c 'select cut_number from writer_incarnation where pg_is_in_recovery()' 2>/dev/null || :)
        if [ -n "$n" ]; then
            if [ "$n" -lt "$high" ]; then
                gosu postgres pg_ctl -D /data -m immediate stop
                exit 1
            fi
            high=$n
            echo "manager $boot $$ $high"
        fi
        sleep 0.25
    done
fi
ip route add default via 10.0.2.2
if [ -x /usr/local/bin/tei-retain ]; then
    # The writer pins the original directory. Expose a read-only bind to the DB.
    mkdir /retention
    chown postgres /retention
    chmod 700 /retention
    mode=--serve
    socket=/retention/append.sock
    if [ -e /issuer ]; then
        mkdir /channel
        chown postgres /channel
        chmod 700 /channel
        mode=--watch
        socket=/channel/live.sock
        export TEI_LIVE_RECEIPT=1
    fi
    gosu postgres tei-retain "$mode" &
    writer=$!
    until [ -S "$socket" ]; do kill -0 "$writer"; sleep 0.1; done
    mount -o bind /retention /retention
    mount -o remount,bind,ro /retention
    grep -q ' /retention [^ ]* ro,' /proc/mounts
    if [ -e /issuer ]; then
        mount -o bind /channel /channel
        mount -o remount,bind,ro /channel
    fi
    if [ -e /guest-channel ]; then
        mkdir /guard /channel
        chown postgres /guard /channel
        chmod 700 /guard /channel
        TEI_GUEST_CHANNEL=1 gosu postgres tei-retain --watch &
        guard_pid=$!
        until [ -S /channel/live.sock ]; do kill -0 "$guard_pid"; sleep 0.1; done
        for dir in /guard /channel; do
            mount -o bind "$dir" "$dir"
            mount -o remount,bind,ro "$dir"
        done
    fi
    export TEI_REMOTE_RECEIPT=1
fi
gosu postgres initdb -D /data --no-sync --auth-local=trust --auth-host=scram-sha-256 --pwfile=/password >/dev/null
echo 'host all all 10.0.2.0/24 scram-sha-256' >>/data/pg_hba.conf
echo "host all all $(cat /subnet) scram-sha-256" >>/data/pg_hba.conf
gosu postgres pg_ctl -D /data -o "-c cluster_name=$(cat /boot-id) -c listen_addresses=* -c shared_buffers=32MB -c jit=off" -w start
if [ -n "${writer:-}" ]; then
    if [ -e /issuer ]; then gosu postgres createdb issuer; else gosu postgres createdb fence; fi
    boot=$(cat /proc/sys/kernel/random/boot_id)
    while kill -0 "$writer"; do
        n=$(find /retention -type f | wc -l)
        if [ -e /issuer ]; then
            test -S "$socket"
            echo "$(cat /issuer)watch $boot $writer $(stat -c %i "$socket") $n"
        else
            echo "append $boot $writer $n"
        fi
        if [ -n "${guard_pid:-}" ]; then
            kill -0 "$guard_pid"
            test -S /channel/live.sock
            echo "guardwatch $boot $guard_pid $(stat -c %i /channel/live.sock) $(find /guard -type f | wc -l)"
        fi
        sleep 0.5
    done
    exit 1
fi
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
    # Limit CPU oversubscription when the ledger and its writer are restored.
    local cpus=2
    if [[ ${TEI_LEDGER_VM:-} == 1 ]]; then cpus=1; fi
    member=$(PGPASSWORD="$POSTGRES_PASSWORD" docker run --rm -d --network "$network" \
        --network-alias "$alias" --label "tei.writer-db=$role" -p 127.0.0.1::5432 -e PGHOST=127.0.0.1 -e PGPASSWORD \
        --device /dev/kvm --group-add "$(stat -c %g /dev/kvm)" --user "$(id -u):$(id -g)" \
        --cap-drop ALL --security-opt no-new-privileges -v "$guest_dir:/vm" -w /vm \
        --entrypoint /vm/runtime/ld-linux-x86-64.so.2 postgres:17.12-alpine \
        --library-path /vm/runtime /vm/runtime/qemu -L firmware -bios bios -accel kvm -cpu host -m 1024 -smp "$cpus" \
        -nodefaults -display none -no-reboot -monitor none -qmp unix:qmp,server=on,wait=off \
        -serial file:console -kernel kernel -initrd initrd -append 'console=ttyS0 quiet panic=-1 nokaslr' \
        -drive file=disk,format=qcow2,if=ide -netdev user,id=net,restrict="$restrict",hostfwd=tcp::5432-:5432 \
        -device e1000,netdev=net,romfile=)
    case $role in
        standby) standby=$member ;;
        fence) fence=$member ;;
        custodian) custodian_vm=$member; export TEI_CUSTODIAN_FIXTURE="$member" ;;
        scribe) scribe_vm=$member; export TEI_SCRIBE_FIXTURE="$member" ;;
        recorder) recorder_vm=$member; export TEI_RECORDER_FIXTURE="$member" ;;
        attestor) attestor_vm=$member; export TEI_ATTESTOR_FIXTURE="$member" ;;
        sentinel) sentinel_vm=$member; export TEI_SENTINEL_FIXTURE="$member" ;;
        keeper) keeper_vm=$member; export TEI_KEEPER_FIXTURE="$member" ;;
        watcher) watcher_vm=$member; export TEI_WATCHER_FIXTURE="$member" ;;
        receipt) receipt_vm=$member; export TEI_RECEIPT_FIXTURE="$member" ;;
        history) history_vm=$member; export TEI_HISTORY_FIXTURE="$member" ;;
        volume) volume_vm=$member; export TEI_VOLUME_FIXTURE="$member" ;;
        issuer) issuer_vm=$member; export TEI_ISSUER_FIXTURE="$member" ;;
        *) witness=$member ;;
    esac
}
