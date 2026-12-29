#!/bin/sh
set -eu
iface() { ip -o -4 addr show | awk -v addr="$1" '$4==addr{print $2}' | cut -d@ -f1; }
primary=$(iface 198.51.100.2/24)
secondary=$(iface 10.254.214.2/24)
test -n "$primary" && test -n "$secondary"
ip route replace 198.51.100.0/24 via 10.254.214.3 dev "$secondary" table 173
ip rule add pref 1173 fwmark 173 lookup 173
jq -n --arg a "$primary" --arg b "$secondary" '{wan:{interface:$a,mark:0},dedicated:{interface:$b,mark:173}}' >/etc/sdwan/egress-lines.json
exec /bin/sh /usr/local/bin/agent-entrypoint.sh
