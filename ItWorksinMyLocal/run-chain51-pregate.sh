#!/usr/bin/env bash
# Chain-id-51 Phase-4 gate drill net: BogotaActivate at block 50.
# Usage: ./run-chain51-pregate.sh [init|start|stop|status]
set -eu
cd "$(dirname "$0")"

GETH=../go-ethereum/build/bin/geth
BOOTNODE=bin/oldxdc/Linux-x86_64/bootnode
GENESIS=genesis/apothem-51-pregate.json
BOOTKEY=bootnode51pg.key
LOGDIR=nodes/eip51pg-logs

declare -A SEALER=(
  [1]=0x531E6f0657a04F70889fE47582A392d08d394b54
  [2]=0xB49784526855BaAe1183be5150a0e4e78E012212
  [3]=0x900fD72556AD5c17Ab96De648f8Bf9a0cc9B89B3
  [4]=0x2Be5900bDebfAFf52314D0e934f86C58061ED8Fa
)

init_one() {
  local i=$1
  mkdir -p "nodes/eip51pg-$i"
  "$GETH" --datadir "nodes/eip51pg-$i" init "$GENESIS"
  mkdir -p "nodes/eip51pg-$i/keystore"
  cp nodes/hg-"$i"/keystore/UTC* "nodes/eip51pg-$i/keystore/" 2>/dev/null || true
}

start_one() {
  local i=$1
  local enode
  enode="enode://$($BOOTNODE -nodekey "$BOOTKEY" -writeaddress)@127.0.0.1:31701"
  mkdir -p "$LOGDIR"
  nohup "$GETH" \
    --datadir "nodes/eip51pg-$i" \
    --networkid 51 \
    --bootnodes "$enode" \
    --syncmode full \
    --port 3171$i \
    --nat extip:127.0.0.1 \
    --http --http.addr 127.0.0.1 --http.port 891$i \
    --http.api eth,net,web3,admin,debug,txpool,miner,XDPoS \
    --authrpc.port 894$i \
    --verbosity "${VERBOSITY:-3}" \
    --mine \
    --miner.etherbase "${SEALER[$i]}" \
    --unlock "${SEALER[$i]}" \
    --password ./.pwd \
    --allow-insecure-unlock \
    --miner.gasprice 0 \
    --txpool.pricelimit 0 \
    --txpool.globalslots 65536 --txpool.globalqueue 65536 \
    > "$LOGDIR/node$i.log" 2>&1 &
  echo "eip51pg-$i pid $!"
}

case "${1:-start}" in
  init)
    for i in 1 2 3 4; do init_one "$i"; done
    echo "initialized nodes/eip51pg-1..4 from $GENESIS"
    ;;
  start)
    if pgrep -f 'nodes/eip51pg-[1-4]' >/dev/null; then echo "already running"; exit 1; fi
    mkdir -p "$LOGDIR"
    nohup "$BOOTNODE" -nodekey "$BOOTKEY" -addr 127.0.0.1:31701 \
      > "$LOGDIR/bootnode.log" 2>&1 &
    echo "bootnode pid $!"
    sleep 1
    for i in 1 2 3 4; do start_one "$i"; done
    echo "launched; RPC on 8911-8914"
    ;;
  stop)
    pkill -f 'nodes/eip51pg-[1-4]' || true
    pkill -f 'bootnode51pg.key' || true
    sleep 2
    echo stopped
    ;;
  status)
    pgrep -af 'nodes/eip51pg-[1-4]|bootnode51pg.key' || true
    ;;
  *)
    echo "usage: $0 [init|start|stop|status]" >&2
    exit 1
    ;;
esac
