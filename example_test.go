package enum_test

import (
	"encoding/json"
	"fmt"

	"github.com/pietjan/enum"
)

type Status struct{ enum.Member[Status, string] }

var (
	Statuses = enum.New[Status]()
	Draft    = Statuses.Add("draft")
	Active   = Statuses.Add("active")
	Archived = Statuses.Add("archived")
)

func Example() {
	s, _ := Statuses.ParseText("active")
	fmt.Println(s == Active)

	data, _ := json.Marshal(struct {
		Status Status `json:"status"`
	}{Status: Draft})
	fmt.Println(string(data))

	v, _ := Archived.Value()
	fmt.Println(v)

	// Output:
	// true
	// {"status":"draft"}
	// archived
}
