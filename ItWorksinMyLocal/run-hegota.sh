#!/usr/bin/env bash
# Launch the Hegota 4-sealer XDPoS network (networkid 20118) from preserved datadirs.
# Usage: ./run-hegota.sh [start|stop|status]
set -u
cd "$(dirname "$0")"

GETH=../go-ethereum/build/bin/geth
BOOTNODE=bin/oldxdc/Linux-x86_64/bootnode
GENESIS=genesis/hegota-20118.json
ENODE=$(cat nodes/hg-logs/enode.txt)

declare -A SEALER=(
  [1]=0x531E6f0657a04F70889fE47582A392d08d394b54
  [2]=0xB49784526855BaAe1183be5150a0e4e78E012212
  [3]=0x900fD72556AD5c17Ab96De648f8Bf9a0cc9B89B3
  [4]=0x2Be5900bDebfAFf52314D0e934f86C58061ED8Fa
)

start_one() {
  local i=$1
  mkdir -p nodes/hg-logs
  nohup "$GETH" \
    --datadir nodes/hg-$i \
    --networkid 20118 \
    --bootnodes "$ENODE" \
    --syncmode full \
    --port 3151$i \
    --nat extip:127.0.0.1 \
    --http --http.addr 127.0.0.1 --http.port 871$i \
    --http.api eth,net,web3,admin,debug,txpool,miner,XDPoS \
    --authrpc.port 874$i \
    --verbosity "${VERBOSITY:-3}" \
    --mine \
    --miner.etherbase ${SEALER[$i]} \
    --unlock ${SEALER[$i]} \
    --password ./.pwd \
    --allow-insecure-unlock \
    --miner.gasprice 0 \
    --txpool.pricelimit 0 \
    --txpool.globalslots 65536 --txpool.globalqueue 65536 \
    > nodes/hg-logs/node$i.log 2>&1 &
  echo "hg-$i pid $!"
}

case "${1:-start}" in
  stop)
    pkill -x geth; pkill -x bootnode; sleep 2
    echo stopped
    ;;
  start)
    if [ -n "$(pgrep -x bootnode)" ]; then echo "already running"; exit 1; fi
    nohup "$BOOTNODE" -nodekey ./bootnode.key -addr 127.0.0.1:31501 \
      > nodes/hg-logs/bootnode.log 2>&1 &
    echo "bootnode pid $!"
    for i in 1 2 3 4; do start_one $i; done
    echo "launched; RPC on 8711-8714"
    ;;
  status)
    pgrep -a geth | sed 's/--.*datadir/.../'
    ;;
esac
