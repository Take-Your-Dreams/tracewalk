package itf_test

import (
	"fmt"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

func ExampleParseBytes() {
	src := []byte(`{
		"vars": ["x", "mbt::actionTaken"],
		"states": [
			{"#meta": {"index": 0}, "x": {"#bigint": "9007199254740993"}, "mbt::actionTaken": "init"},
			{"#meta": {"index": 1}, "x": {"#bigint": "9007199254740995"}, "mbt::actionTaken": "inc"}
		]
	}`)
	tr, err := itf.ParseBytes(src)
	if err != nil {
		panic(err)
	}
	fmt.Println("vars:", tr.Vars)
	fmt.Println("has mbt:", tr.HasMBT())
	for _, s := range tr.States {
		fmt.Printf("state %d (%s): x = %s\n", s.Index, s.Action, s.Values["x"])
	}

	// Output:
	// vars: [x]
	// has mbt: true
	// state 0 (init): x = 9007199254740993
	// state 1 (inc): x = 9007199254740995
}
