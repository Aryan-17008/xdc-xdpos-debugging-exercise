#!/usr/bin/env bash
# hg3: all-client-joinable private XDPoS net — sealers = LEGACY XDC 2.7.1
# (bin/oldxdc), the only client that actually MINTS XDPoS v1 blocks: modern
# geth (ee93299 AND official f39bb076) evaluates v1 turns ("YourTurn debug")
# but never seals them (proven against exercise-logs 09-28: blocks 1-2 were
# sealed by legacy1/legacy2). Old-style genesis => every client type derives it.
# NOT the 20aba5c worktree binary: fork genesis derivation walls foreign out.
# Genesis: gen-genesis.sh puppeth output genesis/hg3-20118.json (old-style,
# 4 hg sealers, v2 switchBlock 900 = September-proven value, epoch 900).
# Earlier stall diagnosed: A.99.5 guard defers the FULL_SYNC at-tip flip while
# localHead < v2 switchBlock, so modern-geth sealers at genesis-height can
# never ungate — another reason the sealers must be legacy here.
# Datadirs nodes/hg3-1..4, keystores from hg-1..4 (same 4 sealers).
# Ports: bootnode 31901, p2p 31911-14, RPC 8771-74 (old-style --rpc).
# Stop is by pidfile — NEVER pkill here (other nets share this box).
set -u
cd "$(dirname "$0")"

GETH=bin/oldxdc/Linux-x86_64/XDC
GENESIS=genesis/hg3-20118.json
PIDFILE=nodes/hg3-logs/hg3.pids

declare -A SEALER=(
  [1]=0x531E6f0657a04F70889fE47582A392d08d394b54
  [2]=0xB49784526855BaAe1183be5150a0e4e78E012212
  [3]=0x900fD72556AD5c17Ab96De648f8Bf9a0cc9B89B3
  [4]=0x2Be5900bDebfAFf52314D0e934f86C58061ED8Fa
)

start_one() {
  local i=$1
  mkdir -p nodes/hg3-logs
  nohup "$GETH" \
    --datadir nodes/hg3-$i \
    --networkid 20118 \
    --bootnodes "$ENODE" \
    --syncmode full \
    --port 3191$i \
    --nat extip:127.0.0.1 \
    --verbosity "${VERBOSITY:-3}" \
    --rpc --rpcaddr 127.0.0.1 --rpcport 877$i \
    --wsaddr 127.0.0.1 --wsport 879$i \
    --rpcapi admin,db,eth,debug,miner,net,txpool,personal,web3,XDPoS \
    --mine \
    --etherbase ${SEALER[$i]} \
    --unlock ${SEALER[$i]} \
    --password ./.pwd \
    --gasprice 0 \
    --targetgaslimit 84000000 \
    > nodes/hg3-logs/node$i.log 2>&1 &
  echo "hg3-$i pid $!"
  echo "$!" >> "$PIDFILE"
}

case "${1:-start}" in
  stop)
    if [ -f "$PIDFILE" ]; then kill $(cat "$PIDFILE") 2>/dev/null; rm -f "$PIDFILE"; fi
    sleep 2
    echo "stopped (hg3 only; other nets untouched)"
    ;;
  start)
    if [ -f "$PIDFILE" ] && kill -0 $(head -1 "$PIDFILE") 2>/dev/null; then
      echo "already running"; exit 1
    fi
    rm -f "$PIDFILE"
    if [ ! -f "$GENESIS" ]; then echo "missing $GENESIS"; exit 1; fi
    ENODE=$(cat nodes/hg3-logs/enode.txt)
    nohup bin/oldxdc/Linux-x86_64/bootnode -nodekey ./bootnode.key -addr 127.0.0.1:31901 \
      > nodes/hg3-logs/bootnode.log 2>&1 &
    echo "bootnode pid $!"
    echo "$!" >> "$PIDFILE"
    for i in 1 2 3 4; do start_one $i; done
    echo "launched; RPC on 8771-8774"
    ;;
  status)
    [ -f "$PIDFILE" ] && ps -o pid,comm,args -p $(cat "$PIDFILE" | tr '\n' ',' | sed 's/,$//') | sed 's/--.*datadir/.../'
    ;;
esac
