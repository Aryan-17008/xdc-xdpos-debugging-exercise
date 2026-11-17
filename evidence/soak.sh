#!/bin/bash
# Epoch soak monitor for hegota-20118 Phase 3 exit criterion.
# Samples node1 every 30s: tip height+timestamp, reorg/timeout/refusal counters.
# 200 samples ~= 100 min ~= 3.3 epochs at 2s/block. Output: CSV appended.
cd /home/aryan/xdc-xdpos-debugging-exercise
echo "wall_ts,tip_hex,tip_block_ts,reorgs,timeouts,refusals" >> evidence/epoch-soak-2026-11-05.csv
for i in $(seq 1 200); do
  ts=$(date +%s)
  h=$(curl -s -m 5 -X POST -H 'content-type: application/json' --data '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' http://127.0.0.1:8711 | grep -o '"result":"0x[0-9a-f]*"' | grep -o '0x[0-9a-f]*')
  bts=$(curl -s -m 5 -X POST -H 'content-type: application/json' --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"eth_getBlockByNumber\",\"params\":[\"$h\",false]}" http://127.0.0.1:8711 | grep -m1 -o '"timestamp":"0x[0-9a-f]*"' | grep -o '0x[0-9a-f]*')
  r=$(grep -c 'Chain reorg detected' ItWorksinMyLocal/nodes/hg-logs/node1.log)
  t=$(grep -c 'Timeout threshold reached' ItWorksinMyLocal/nodes/hg-logs/node1.log)
  v=$(grep -c 'Already voted this round' ItWorksinMyLocal/nodes/hg-logs/node1.log)
  echo "$ts,$h,$bts,$r,$t,$v" >> evidence/epoch-soak-2026-11-05.csv
  sleep 30
done
echo SOAK_DONE
