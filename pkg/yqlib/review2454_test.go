package yqlib

import (
	"os"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// Reviewer evidence for upstream issue 2454. These tests drive the public
// StringEvaluator with the JSON encoder/decoder - the components the CLI
// wires up for `yq -o=json` - over the reporter's verbatim data and the
// reporter's verbatim expression, and pin the reporter's two "works fine"
// controls byte-for-byte (their expected output was captured from the
// pre-change binary, so it pins the unchanged control behaviour).

const review2454Expression = `. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null and $devices[.].snapshots_only != true) | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten`

const review2454SingleParamExpression = `. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null) | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten`

const review2454NoLabEmptiedExpression = `. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null and $devices[.].target != "no-such-target") | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten`

const review2454ExpectedFifteen = `[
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
`

const review2454ExpectedSixteen = `[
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
  },
  {
    "device": "xunlong_orangepi-zero2",
    "proxy": "labgrid-wigyori",
    "target": "sunxi-cortexa53",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@wigyori",
    "snapshots_only": true
  }
]
`

func review2454Evaluate(t *testing.T, expression string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/issue2454_labnet_full.yml")
	if err != nil {
		t.Fatal(err)
	}
	encoder := NewJSONEncoder(ConfiguredJSONPreferences)
	decoder := NewYamlDecoder(ConfiguredYamlPreferences)
	result, err := NewStringEvaluator().Evaluate(expression, string(raw), encoder, decoder)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestReview2454ReportedCommandOnFullDataProducesFifteenEntries(t *testing.T) {
	test.AssertResultComplex(t, review2454ExpectedFifteen, review2454Evaluate(t, review2454Expression))
}

func TestReview2454SingleParamControlOnFullDataProducesSixteenEntries(t *testing.T) {
	test.AssertResultComplex(t, review2454ExpectedSixteen, review2454Evaluate(t, review2454SingleParamExpression))
}

func TestReview2454TwoParamWithNoLabEmptiedOnFullDataProducesSixteenEntries(t *testing.T) {
	test.AssertResultComplex(t, review2454ExpectedSixteen, review2454Evaluate(t, review2454NoLabEmptiedExpression))
}
