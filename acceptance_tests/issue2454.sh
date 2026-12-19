#!/bin/bash

# Upstream issue 2454: "Unintended loop when using select with two parameters".
# The reporter's exact command (select with two `and` operands) over the
# reported labnet data used to spin forever, emitting thousands of
# cross-multiplied nonsense entries when a lab had every device filtered out.
# It must terminate and produce the filtered list.

issue2454Expression='. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null and $devices[.].snapshots_only != true) | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten'

issue2454File="pkg/yqlib/testdata/issue2454_labnet_full.yml"

testIssue2454ReportedCommandTerminatesAndMatches() {
  # timeout guards against the reported non-termination / unbounded memory growth.
  actual=$(timeout 60 ./yq -o=json "$issue2454Expression" "$issue2454File")
  status=$?
  assertEquals "reported command did not terminate cleanly" 0 "$status"

  read -r -d '' expected <<'EOM'
[
  {
    "device": "openwrt_one",
    "proxy": "labgrid-aparcar",
    "target": "mediatek-filogic",
    "firmware": "initramfs.itb",
    "maintainers": "@aparcar",
    "snapshots_only": false
  },
  {
    "device": "tplink_tl-wdr3600-v1",
    "proxy": "labgrid-aparcar",
    "target": "ath79-generic",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@aparcar",
    "snapshots_only": false
  },
  {
    "device": "genexis_pulse-ex400",
    "proxy": "labgrid-aparcar",
    "target": "ramips-mt7621",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@aparcar",
    "snapshots_only": false
  },
  {
    "device": "bananapi_bpi-r4",
    "proxy": "labgrid-aparcar",
    "target": "mediatek-filogic",
    "firmware": "initramfs-recovery.itb",
    "maintainers": "@aparcar",
    "snapshots_only": false
  },
  {
    "device": "glinet_gl-mt6000",
    "proxy": "labgrid-aparcar",
    "target": "mediatek-filogic",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@aparcar",
    "snapshots_only": false
  },
  {
    "device": "enterasys_ws-ap3710i",
    "proxy": "labgrid-aparcar",
    "target": "mpc85xx-p1020",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@aparcar",
    "snapshots_only": false
  },
  {
    "device": "cznic_turris-omnia",
    "proxy": "labgrid-bastian",
    "target": "mvebu-cortexa9",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@bittorf",
    "snapshots_only": false
  },
  {
    "device": "tplink_tl-wdr4300-v1",
    "proxy": "labgrid-bastian",
    "target": "ath79-generic",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@bittorf",
    "snapshots_only": false
  },
  {
    "device": "hpe_msm460",
    "proxy": "labgrid-blocktrron",
    "target": "mpc85xx-p1020",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@blocktrron",
    "snapshots_only": false
  },
  {
    "device": "tplink_tl-wr842n-v3",
    "proxy": "labgrid-blocktrron",
    "target": "ath79-generic",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@blocktrron",
    "snapshots_only": false
  },
  {
    "device": "tplink_tl-wr1043nd-v3",
    "proxy": "labgrid-leinelab",
    "target": "ath79-generic",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@lemoer",
    "snapshots_only": false
  },
  {
    "device": "genexis_pulse-ex400",
    "proxy": "labgrid-hsn",
    "target": "ramips-mt7621",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@jonasjelonek",
    "snapshots_only": false
  },
  {
    "device": "bananapi_bpi-r64",
    "proxy": "labgrid-hsn",
    "target": "mediatek-mt7622",
    "firmware": "initramfs-recovery.itb",
    "maintainers": "@jonasjelonek",
    "snapshots_only": false
  },
  {
    "device": "bananapi_bpi-r4",
    "proxy": "labgrid-hsn",
    "target": "mediatek-filogic",
    "firmware": "initramfs-recovery.itb",
    "maintainers": "@jonasjelonek",
    "snapshots_only": false
  },
  {
    "device": "iei_puzzle-m902",
    "proxy": "labgrid-hsn",
    "target": "mvebu-cortexa72",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@jonasjelonek",
    "snapshots_only": false
  }
]
EOM

  assertEquals "$expected" "$actual"
}

testIssue2454ReportedCommandDoesNotResurrectFilteredDevice() {
  actual=$(timeout 60 ./yq -o=json "$issue2454Expression" "$issue2454File")

  # the snapshots_only-only lab (labgrid-wigyori) must contribute nothing.
  length=$(echo "$actual" | ./yq 'length')
  assertEquals "runaway cross-product of entries" 15 "$length"

  snapshots=$(echo "$actual" | ./yq '[.[] | select(.snapshots_only == true)] | length')
  assertEquals "snapshots_only device leaked through" 0 "$snapshots"

  wigyori=$(echo "$actual" | ./yq '[.[] | select(.proxy == "labgrid-wigyori")] | length')
  assertEquals "fully filtered lab leaked through" 0 "$wigyori"
}

# Control 1 (reporter's own "works fine" case, same thread): dropping the
# second `and` operand leaves every lab with at least one device, so the
# pipeline must return all 16 devices and must never regress.
issue2454SingleParamExpression='. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null) | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten'

testIssue2454SingleParamControlKeepsEveryDevice() {
  actual=$(timeout 60 ./yq -o=json "$issue2454SingleParamExpression" "$issue2454File")
  status=$?
  assertEquals "single-param control did not terminate cleanly" 0 "$status"

  length=$(echo "$actual" | ./yq 'length')
  assertEquals "single-param control must keep every device" 16 "$length"

  # the sole member of the fully-filtered lab must be present in the control.
  xunlong=$(echo "$actual" | ./yq '[.[] | select(.device == "xunlong_orangepi-zero2")] | length')
  assertEquals "single-param control lost the filtered device" 1 "$xunlong"

  wigyori=$(echo "$actual" | ./yq '[.[] | select(.proxy == "labgrid-wigyori")] | length')
  assertEquals "single-param control lost the fully filtered lab" 1 "$wigyori"
}

# Control 2 (two-parameter form with a filter that never matches, so no lab
# is emptied): this exercises the same shape as the reported command while
# keeping every lab alive; it must produce all 16 devices.
issue2454NoLabEmptiedExpression='. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null and $devices[.].target != "no-such-target") | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten'

testIssue2454TwoParamWithNoLabEmptiedKeepsEveryDevice() {
  actual=$(timeout 60 ./yq -o=json "$issue2454NoLabEmptiedExpression" "$issue2454File")
  status=$?
  assertEquals "no-lab-emptied control did not terminate cleanly" 0 "$status"

  length=$(echo "$actual" | ./yq 'length')
  assertEquals "no-lab-emptied control must keep every device" 16 "$length"

  xunlong=$(echo "$actual" | ./yq '[.[] | select(.device == "xunlong_orangepi-zero2")] | length')
  assertEquals "no-lab-emptied control lost the snapshots_only device" 1 "$xunlong"

  wigyori=$(echo "$actual" | ./yq '[.[] | select(.proxy == "labgrid-wigyori")] | length')
  assertEquals "no-lab-emptied control lost the never-emptied lab" 1 "$wigyori"

  snapshots=$(echo "$actual" | ./yq '[.[] | select(.snapshots_only == true)] | length')
  assertEquals "no-lab-emptied control lost the snapshots_only flag" 1 "$snapshots"
}

source ./scripts/shunit2
