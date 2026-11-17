#!/usr/bin/env python3
"""Clone the hegota-20118 genesis into a Phase 4 dry-run genesis with the
Bogota (frame-tx) gate pushed out to block 1800 (2 epochs at 900 blocks/epoch).
Everything else is copied byte-identical so the only delta is the fork gate."""
import json, os

SRC = "genesis/hegota-20118.json"
DST = "genesis/hegota-dryrun.json"
GATE = 1800

g = json.load(open(SRC))
assert g["config"]["bogotaBlock"] == 0, "source genesis already gated"
g["config"]["bogotaBlock"] = GATE
json.dump(g, open(DST, "w"), indent=2)

# verify round-trip
c = json.load(open(DST))["config"]
assert c["bogotaBlock"] == GATE
assert c.get("pragueTime") is None
assert c.get("bogotaTime") is None
for f in ("shanghaiTime", "cancunTime", "osakaTime", "amsterdamTime"):
    assert c.get(f) == 0, f
assert "blobSchedule" in c and "cancun" in c["blobSchedule"]
print(f"OK {DST}: bogotaBlock={GATE} (~{GATE*2//60} min to gate at 2s/blk), pragueTime absent")
