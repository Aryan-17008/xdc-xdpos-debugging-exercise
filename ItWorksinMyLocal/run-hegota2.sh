#!/usr/bin/env bash
# Launch the second 4-sealer XDPoS network (networkid 2040, genesis hegota-2040.json).
# Fresh datadirs nodes/hg2-1..4, keystores copied from hg-1..4 (same 4 sealers).
# Rebuilt 2026-11-13: originally 20119, re-stamped to chain id 2040 at user request.
# Ports do NOT overlap hegota (31501/31511-14, RPC 8711-14) or dryrun (31601/31611-15, RPC 8721-25):
# bootnode 31701, p2p 31711-14, RPC 8731-34, authrpc 8761-64.
# Stop is by pidfile — NEVER pkill here (would kill the other nets too).
set -u
cd "$(dirname "$0")"

GETH=../go-ethereum/build/bin/geth
GENESIS=genesis/hegota-2040.json
PIDFILE=nodes/hg2-logs/hg2.pids

declare -A SEALER=(
  [1]=0x531E6f0657a04F70889fE47582A392d08d394b54
  [2]=0xB49784526855BaAe1183be5150a0e4e78E012212
  [3]=0x900fD72556AD5c17Ab96De648f8Bf9a0cc9B89B3
  [4]=0x2Be5900bDebfAFf52314D0e934f86C58061ED8Fa
)

start_one() {
  local i=$1
  mkdir -p nodes/hg2-logs
  nohup "$GETH" \
    --datadir nodes/hg2-$i \
    --networkid 2040 \
    --bootnodes "$ENODE" \
    --syncmode full \
    --port 3171$i \
    --nat extip:127.0.0.1 \
    --http --http.addr 127.0.0.1 --http.port 873$i \
    --http.api eth,net,web3,admin,debug,txpool,miner,XDPoS \
    --authrpc.port 876$i \
    --verbosity "${VERBOSITY:-3}" \
    --mine \
    --miner.etherbase ${SEALER[$i]} \
    --unlock ${SEALER[$i]} \
    --password ./.pwd \
    --allow-insecure-unlock \
    --miner.gasprice 0 \
    --txpool.pricelimit 0 \
    > nodes/hg2-logs/node$i.log 2>&1 &
  echo "hg2-$i pid $!"
  echo "$!" >> "$PIDFILE"
}

case "${1:-start}" in
  stop)
    if [ -f "$PIDFILE" ]; then kill $(cat "$PIDFILE") 2>/dev/null; rm -f "$PIDFILE"; fi
    sleep 2
    echo "stopped (hg2-2040 only; hegota/dryrun nets untouched)"
    ;;
  start)
    if [ -f "$PIDFILE" ] && kill -0 $(head -1 "$PIDFILE") 2>/dev/null; then
      echo "already running"; exit 1
    fi
    rm -f "$PIDFILE"
    if [ ! -f "$GENESIS" ]; then echo "missing $GENESIS"; exit 1; fi
    ENODE=$(cat nodes/hg2-logs/enode.txt)
    nohup bin/oldxdc/Linux-x86_64/bootnode -nodekey ./bootnode.key -addr 127.0.0.1:31701 \
      > nodes/hg2-logs/bootnode.log 2>&1 &
    echo "bootnode pid $!"
    echo "$!" >> "$PIDFILE"
    for i in 1 2 3 4; do start_one $i; done
    echo "launched; RPC on 8731-8734"
    ;;
  status)
    [ -f "$PIDFILE" ] && ps -o pid,comm,args -p $(cat "$PIDFILE" | tr '\n' ',' | sed 's/,$//') | sed 's/--.*datadir/.../'
    ;;
esac
