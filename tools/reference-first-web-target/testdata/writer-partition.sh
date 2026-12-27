#!/usr/bin/env bash
# Affect only the two labelled disposable Keycloak network namespaces.
set -euo pipefail
a=$TEI_PARTITION_NODE b=$TEI_PARTITION_PEER image=$TEI_PARTITION_TC
[[ $image =~ ^sha256:[a-f0-9]{64}$ && $a != "$b" ]]
ip_of() {
    [[ $1 =~ ^[a-f0-9]{64}$ ]] || return 1
    [[ $(docker inspect -f '{{.Config.Hostname}}:{{index .Config.Labels "tei.writer-test"}}:{{.HostConfig.NetworkMode}}' "$1") =~ ^$2:in-flight:[0-9a-f]{64}$ ]] || return 1
    [[ $(docker port "$1" 8080/tcp) == "127.0.0.1:$3" ]] || return 1
    docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1"
}
port=${TEI_OIDC_ISSUER#http://127.0.0.1:}
ia=$(ip_of "$a" browser-node "${port%%/*}")
ib=$(ip_of "$b" admin-node "$TEI_OIDC_ADMIN_PORT")
[[ $ia != "$ib" && $ia =~ ^[0-9.]+$ && $ib =~ ^[0-9.]+$ ]]
tc() {
    docker run --rm --read-only --cap-drop ALL --cap-add NET_ADMIN --network "container:$node" "$image" "$@"
}
if [[ $1 == outage || $1 == restore ]]; then
    node=$a
    if [[ $1 == outage ]]; then
        tc qdisc add dev eth0 root handle 1: prio bands 3 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0
        tc qdisc add dev eth0 parent 1:3 handle 30: netem loss 100%
        tc filter add dev eth0 parent 1: protocol ip u32 match ip protocol 6 0xff match ip sport 8080 0xffff flowid 1:3
    else
        tc -s qdisc show dev eth0 | grep -A1 'qdisc netem' | grep -E 'dropped [1-9][0-9]*,'
        tc qdisc del dev eth0 root
    fi
    exit 0
fi
lost_packets() {
    tc -s qdisc show dev eth0 | grep -A1 'qdisc netem' | grep -E 'dropped [1-9][0-9]*,'
}
for node in "$a" "$b"; do
    other=$ia
    if [[ $node == "$a" ]]; then other=$ib; fi
    case "$1" in
        split)
            tc qdisc add dev eth0 root handle 1: prio bands 3 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0
            tc qdisc add dev eth0 parent 1:3 handle 30: netem loss 100%
            tc filter add dev eth0 parent 1: protocol ip u32 match ip dst "$other/32" flowid 1:3
            size=1 ;;
        heal)
            tc -s qdisc show dev eth0 | grep -A1 'qdisc netem' | grep -E 'dropped [1-9][0-9]*,'
            tc qdisc del dev eth0 root
            size=2 ;;
        *) exit 2 ;;
    esac
done
if [[ ${TEI_PERSISTENT:-} == 1 ]]; then
    # Wait for actual bidirectional loss before revocation, not a fixed
    # delay or a change in cluster membership. Recheck the counts on heal.
    for node in "$a" "$b"; do
        if [[ $1 == split ]]; then
            for _ in {1..12}; do
                if lost_packets >/dev/null; then break; fi
                sleep 0.5
            done
            lost_packets >/dev/null || { echo "no peer traffic dropped before revocation" >&2; exit 1; }
        fi
        docker logs "$node" 2>&1 | awk '/ISPN00009[34]:/ {v=$0} END {print v}' |
            grep -F '(2) ['
    done
    exit 0
fi
if [[ $1 == heal && ${TEI_LIVE_MERGE:-} != 1 ]]; then
    # Cache merge after a partition is not deterministic. Rejoin the former
    # browser node cold, without replacing the realm, the peer, or the edge.
    echo "restarting browser-node after restoring both links"
    docker restart -t 10 "$a" >/dev/null
    [[ $(docker port "$a" 8080/tcp) == "127.0.0.1:${port%%/*}" ]]
fi
view() {
    docker logs "$1" 2>&1 | awk '/ISPN00009[34]:/ {sub(/, [0-9]+ subgroups:.*/, "");v=$0} END {print v}'
}
same_view() {
    local first second
    first=$(view "$a")
    second=$(view "$b")
    [[ $first == *"($size) ["* && $second == *"($size) ["* ]] || return 1
    if [[ ${TEI_LIVE_MERGE:-} == 1 && $1 == heal ]]; then
        [[ $first == *"MERGED cluster view"* && $second == *"MERGED cluster view"* &&
           ${first##*channel ISPN: } == "${second##*channel ISPN: }" ]] || return 1
    fi
}
for _ in {1..160}; do
    if same_view "$1"; then
        if [[ $1 == heal ]] && ! curl --noproxy '*' --max-time 3 -fs "$TEI_OIDC_ISSUER/.well-known/openid-configuration" >/dev/null; then
            sleep 1
            continue
        fi
        view "$a"
        view "$b"
        exit 0
    fi
    sleep 1
done
echo 'Unexpected Keycloak cluster membership' >&2
exit 1
