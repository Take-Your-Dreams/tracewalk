package replay_test

import (
	"fmt"
	"os"

	"github.com/Take-Your-Dreams/tracewalk/itf"
	"github.com/Take-Your-Dreams/tracewalk/replay"
)

func ExampleRun() {
	data, err := os.ReadFile("../itf/testdata/bank.itf.json")
	if err != nil {
		panic(err)
	}
	tr, err := itf.ParseBytes(data)
	if err != nil {
		panic(err)
	}
	res := replay.Run(tr, bankConfig(false))
	fmt.Println(res)
	if res.Divergence != nil {
		fmt.Println(res.Divergence)
	}

	// Output:
	// OK: 13 steps matched
}

func ExampleRun_broken() {
	data, err := os.ReadFile("../itf/testdata/bank.itf.json")
	if err != nil {
		panic(err)
	}
	tr, err := itf.ParseBytes(data)
	if err != nil {
		panic(err)
	}
	res := replay.Run(tr, bankConfig(true))
	fmt.Println(res.Divergence)

	// Output:
	// divergence at step 3 (deposit): mismatch
	// var accumulated: expected 4, actual 3
	// trace:
	//   step 0: init
	//   step 1: interest
	//   step 2: deposit
	//   step 3: deposit
}
