#!/usr/bin/env bash
# Phase 4 dry-run net: clone of hegota-20118 with bogotaBlock pushed to 1800.
# Matrix: dry-1..3 = upgraded (fork) binary, dry-4 = LEGACY baseline binary
# (pre-frame, rejects type 0x06) — the plan-S7 "legacy sealer" risk row.
# Ports do NOT overlap hegota (bootnode 31601, p2p 31611-14, RPC 8721-24).
# Stop is by pidfile — NEVER pkill here (would kill the hegota net too).
set -u
cd "$(dirname "$0")"

GETH=../go-ethereum/build/bin/geth
LEGACY="${LEGACY:-/home/aryan/.hermes/cache/scratch/base20ab/go-ethereum/build/bin/geth}"
GENESIS=genesis/hegota-dryrun.json
PIDFILE=nodes/dry-logs/dry.pids

declare -A SEALER=(
  [1]=0x531E6f0657a04F70889fE47582A392d08d394b54
  [2]=0xB49784526855BaAe1183be5150a0e4e78E012212
  [3]=0x900fD72556AD5c17Ab96De648f8Bf9a0cc9B89B3
  [4]=0x2Be5900bDebfAFf52314D0e934f86C58061ED8Fa
)

start_one() {
  local i=$1 bin="$GETH"
  if [ "$i" = "4" ]; then bin="${DRY4_BIN:-$GETH}"; fi
  mkdir -p nodes/dry-logs
  nohup "$bin" \
    --datadir nodes/dry-$i \
    --networkid 20118 \
    --bootnodes "$ENODE" \
    --syncmode full \
    --port 3161$i \
    --nat extip:127.0.0.1 \
    --http --http.addr 127.0.0.1 --http.port 872$i \
    --http.api eth,net,web3,admin,debug,txpool,miner,XDPoS \
    --authrpc.port 875$i \
    --verbosity "${VERBOSITY:-3}" \
    --mine \
    --miner.etherbase ${SEALER[$i]} \
    --unlock ${SEALER[$i]} \
    --password ./.pwd \
    --allow-insecure-unlock \
    --miner.gasprice 0 \
    --txpool.pricelimit 0 \
    > nodes/dry-logs/node$i.log 2>&1 &
  echo "dry-$i pid $! ($([ "$i" = 4 ] && [ "${DRY4_BIN:-}" != "$GETH" ] && [ -n "${DRY4_BIN:-}" ] && echo LEGACY || echo upgraded))"
  echo "$!" >> "$PIDFILE"
}

start_follower() {
  # dry-5: keyless LEGACY follower (mentor-task style 5th node). No --mine,
  # no unlock. Expected behaviour measured 2026-11-06: permanent
  # "BlockHeaders decode failed ... WithdrawalsHash" — it can never sync
  # new-binary blocks. Kept as the live legacy-observability probe.
  mkdir -p nodes/dry-logs
  nohup "$LEGACY" \
    --datadir nodes/dry-5 \
    --networkid 20118 \
    --bootnodes "$ENODE" \
    --syncmode full \
    --port 31615 \
    --nat extip:127.0.0.1 \
    --http --http.addr 127.0.0.1 --http.port 8725 \
    --http.api eth,net,web3,admin,debug,txpool,XDPoS \
    --authrpc.port 8755 \
    --verbosity "${VERBOSITY:-3}" \
    > nodes/dry-logs/node5.log 2>&1 &
  echo "dry-5 pid $! (LEGACY keyless follower)"
  echo "$!" >> "$PIDFILE"
}

case "${1:-start}" in
  stop)
    if [ -f "$PIDFILE" ]; then kill $(cat "$PIDFILE") 2>/dev/null; rm -f "$PIDFILE"; fi
    sleep 2
    echo "stopped (dry-run only; hegota net untouched)"
    ;;
  start)
    if [ -f "$PIDFILE" ] && kill -0 $(head -1 "$PIDFILE") 2>/dev/null; then
      echo "already running"; exit 1
    fi
    rm -f "$PIDFILE"
    if [ ! -f "$GENESIS" ]; then echo "missing $GENESIS — run mk-dryrun-genesis.py first"; exit 1; fi
    if [ "${RUN_FOLLOWER:-0}" = "1" ] && [ ! -x "$LEGACY" ]; then echo "missing legacy binary: $LEGACY"; exit 1; fi
    ENODE=$(cat nodes/dry-logs/enode.txt)
    nohup bin/oldxdc/Linux-x86_64/bootnode -nodekey ./bootnode.key -addr 127.0.0.1:31601 \
      > nodes/dry-logs/bootnode.log 2>&1 &
    echo "bootnode pid $!"
    echo "$!" >> "$PIDFILE"
    for i in ${SEALERS:-1 2 3}; do start_one $i; done
    if [ "${RUN_FOLLOWER:-0}" = "1" ]; then start_follower; else echo "follower skipped (RUN_FOLLOWER=${RUN_FOLLOWER:-0})"; fi
    echo "launched; RPC 8721-8724 sealers, 8725 = LEGACY follower (if enabled)"
    ;;
  status)
    [ -f "$PIDFILE" ] && ps -o pid,comm,args -p $(cat "$PIDFILE" | tr '\n' ',' | sed 's/,$//') | sed 's/--.*datadir/.../'
    ;;
esac
