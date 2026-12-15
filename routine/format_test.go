package routine

import "testing"

// Format writes a routine one way: fields in a set order, laid out as cue fmt does, and
// formatting a formatted routine changes nothing.
func TestFormat(t *testing.T) {
	src := `steps: [
  {as: "v", call: "volume.list"},
  {then: [{with: {title: "full"}, call: "task.create"}], if: {value: "$v.full", op: "==", than: true}, once: "$v.label"},
	// each drive
  {do: [{give: "$d"}], as: "d", each: "$v.volumes"},
]
title: "X"
name:"x"
`
	want := `name:  "x"
title: "X"
steps: [
	{call: "volume.list", as: "v"},
	{if: {value: "$v.full", op: "==", than: true}, once: "$v.label", then: [{call: "task.create", with: title: "full"}]},
	// each drive
	{each: "$v.volumes", as: "d", do: [{give: "$d"}]},
]
`
	got, err := Format([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	again, err := Format(got)
	if err != nil || string(again) != string(got) {
		t.Errorf("not stable: %v\n%s", err, again)
	}
	if _, err := Format([]byte("name: ")); err == nil {
		t.Error("broken CUE formatted")
	}
}
