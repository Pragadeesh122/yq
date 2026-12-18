package yqlib

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikefarah/yq/v4/test"
)

// Regression tests for upstream issue 2454:
// "Unintended loop when using select with to parameters" (mikefarah/yq#2454).
//
// The reporter's expression binds $labs/$devices with `as` variables, then runs
// `map(select($devices[.] != null and $devices[.].snapshots_only != true) | {...})`.
// When the second `and` operand filters out every device of a lab, the object
// construction after the pipe receives an empty context; instead of producing
// nothing, createMapOperator/sequenceFor builds entries from the
// context-independent value expressions (variables, dynamic traversals),
// cross-multiplying labs x devices into thousands of nonsense duplicates
// (and unbounded memory growth on the reporter's full data).

const issue2454ReportedExpression = `. as $root |
  $root.labs as $labs |
  $root.devices as $devices |
  $labs
  | to_entries
  | map(
      .key as $lab |
      .value.devices
      | map(
          select($devices[.] != null and $devices[.].snapshots_only != true) |
          {
            "device": .,
            "proxy": $labs[$lab].proxy,
            "target": $devices[.].target,
            "firmware": $devices[.].firmware,
            "maintainers": $labs[$lab].maintainers,
            "snapshots_only": ($devices[.].snapshots_only // false)
          }
        )
    )
  | flatten
`
const issue2454SingleParamExpression = `. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null) | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten
`
const issue2454NonEmptyLabsExpression = `. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null and $devices[.].target != "no-such-target") | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten
`
const issue2454ExpectedSmall = `[
  {
    "device": "device_a",
    "proxy": "proxy-alpha",
    "target": "target-one",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@alpha",
    "snapshots_only": false
  },
  {
    "device": "device_b",
    "proxy": "proxy-alpha",
    "target": "target-two",
    "firmware": "initramfs.itb",
    "maintainers": "@alpha",
    "snapshots_only": false
  },
  {
    "device": "device_d",
    "proxy": "proxy-beta",
    "target": "target-three",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@beta",
    "snapshots_only": false
  },
  {
    "device": "device_f",
    "proxy": "proxy-delta",
    "target": "target-four",
    "firmware": "initramfs-kernel.bin",
    "maintainers": "@delta",
    "snapshots_only": false
  },
  {
    "device": "device_b",
    "proxy": "proxy-delta",
    "target": "target-two",
    "firmware": "initramfs.itb",
    "maintainers": "@delta",
    "snapshots_only": false
  }
]
`
const issue2454ExpectedFullFiltered = `[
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
const issue2454ExpectedFullUnfiltered = `[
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

func issue2454Evaluate(t *testing.T, expression string, input string) string {
	t.Helper()
	evaluator := NewStringEvaluator()
	result, err := evaluator.Evaluate(expression, input, NewJSONEncoder(ConfiguredJSONPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func issue2454EvaluateFile(t *testing.T, expression string, fixture string) string {
	t.Helper()
	contents, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	return issue2454Evaluate(t, expression, string(contents))
}

func issue2454EvaluateYaml(t *testing.T, expression string, input string) string {
	t.Helper()
	evaluator := NewStringEvaluator()
	result, err := evaluator.Evaluate(expression, input, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func issue2454AssertExactJSON(t *testing.T, expected string, actual string) {
	t.Helper()
	if expected == actual {
		return
	}
	expectedCount := strings.Count(expected, "\n  {")
	actualCount := strings.Count(actual, "\n  {")
	preview := actual
	if len(preview) > 600 {
		preview = preview[:600]
	}
	t.Errorf("yq#2454: got %v entries (%v bytes), want %v entries (%v bytes). First 600 bytes of actual output:\n%v",
		actualCount, len(actual), expectedCount, len(expected), preview)
}

// Reproduction 1: the reporter's exact expression, structurally identical labnet
// data. Expect the 5 non-snapshots devices; instead the lab whose devices are
// all filtered floods the output with a cross-product of nonsense entries.
func TestIssue2454TwoParamSelectOnLabNetProducesNonsenseDuplicates(t *testing.T) {
	result := issue2454EvaluateFile(t, issue2454ReportedExpression, "testdata/issue2454_labnet_small.yml")
	issue2454AssertExactJSON(t, issue2454ExpectedSmall, result)
}

// Reproduction 2: the reporter's exact command over the reporter's exact
// data1.yml. With the bug the evaluation never terminates and memory grows
// without bound; the watchdog below fails the test instead of letting the
// process exhaust memory.
func TestIssue2454ReportedCommandOnReportedDataMustTerminateAndMatch(t *testing.T) {
	stopWatchdog := issue2454RunawayWatchdog(t)
	defer stopWatchdog()

	result := issue2454EvaluateFile(t, issue2454ReportedExpression, "testdata/issue2454_labnet_full.yml")

	stopWatchdog()
	issue2454AssertExactJSON(t, issue2454ExpectedFullFiltered, result)
}

func issue2454RunawayWatchdog(t *testing.T) func() {
	// Keep the process well below the 1 GiB budget: if the bug is present the
	// evaluator allocates tens of GB on the reporter's data.
	debug.SetMemoryLimit(256 << 20)
	deadline := time.Now().Add(90 * time.Second)
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-done:
				return
			case <-time.After(25 * time.Millisecond):
				var stats runtime.MemStats
				runtime.ReadMemStats(&stats)
				if stats.HeapAlloc > 600<<20 || time.Now().After(deadline) {
					fmt.Fprintf(os.Stderr, "yq#2454 reproduced: %v does not terminate on the reporter's data; memory grows unbounded (heapAlloc %v MB)\n", t.Name(), stats.HeapAlloc>>20)
					os.Exit(1)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			<-stopped
			debug.SetMemoryLimit(-1)
		})
	}
}

// Reproduction 3: the distilled defect behind the report - object construction
// must produce nothing when select() filtered every input node away, but the
// context-independent value expression ($doc.a via GET_VARIABLE) resurrects a
// bogus entry from the empty context.
func TestIssue2454ObjectConstructionAfterSelectingEverythingMustProduceNothing(t *testing.T) {
	result := issue2454Evaluate(t, `. as $root | $root as $doc | select(false) | {"k": $doc.a}`, "a: 1\nb: 2\n")
	test.AssertResult(t, "", result)
}

// Must not change: the reporter's control case - the same command with only
// the first select parameter works fine on their full data (16 entries).
func TestIssue2454SingleParamSelectOnReportedDataStaysCorrect(t *testing.T) {
	result := issue2454EvaluateFile(t, issue2454SingleParamExpression, "testdata/issue2454_labnet_full.yml")
	test.AssertResult(t, issue2454ExpectedFullUnfiltered, result)
}

// Must not change: two-parameter select via `and` still works when no lab ends
// up fully filtered (all labs keep at least one device).
func TestIssue2454TwoParamSelectWithNonEmptyLabsStaysCorrect(t *testing.T) {
	result := issue2454EvaluateFile(t, issue2454NonEmptyLabsExpression, "testdata/issue2454_labnet_full.yml")
	test.AssertResult(t, issue2454ExpectedFullUnfiltered, result)
}

// Must not change: filtering everything away inside map() without object
// construction yields an empty array (no explosion).
func TestIssue2454MapSelectFilteringEverythingWithoutObjectCreationIsEmpty(t *testing.T) {
	result := issue2454EvaluateYaml(t, "map(select(. != 1 and . != 2 and . != 3))", "[1, 2, 3]\n")
	test.AssertResult(t, "[]\n", result)
}

// Must not change: object construction whose value expressions are all
// context-dependent still produces nothing from an empty context.
func TestIssue2454SelfBasedObjectAfterSelectingEverythingStaysEmpty(t *testing.T) {
	result := issue2454EvaluateYaml(t, `select(false) | {"k": .a}`, "a: 1\n")
	test.AssertResult(t, "", result)
}
