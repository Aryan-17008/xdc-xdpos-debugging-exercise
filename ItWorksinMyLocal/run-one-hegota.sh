#!/usr/bin/env bash
# Relaunch a single hegota sealer with the current build binary.
# Usage: ./run-one-hegota.sh <1..4>
set -u
cd "$(dirname "$0")"
i="${1:?sealer number 1-4 required}"

declare -A SEALER=(
  [1]=0x531E6f0657a04F70889fE47582A392d08d394b54
  [2]=0xB49784526855BaAe1183be5150a0e4e78E012212
  [3]=0x900fD72556AD5c17Ab96De648f8Bf9a0cc9B89B3
  [4]=0x2Be5900bDebfAFf52314D0e934f86C58061ED8Fa
)

ENODE=$(cat nodes/hg-logs/enode.txt)
mkdir -p nodes/hg-logs

nohup ../go-ethereum/build/bin/geth \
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
  > nodes/hg-logs/node$i.log.phase2 2>&1 &
echo "hg-$i relaunched pid $! (log node$i.log.phase2)"
