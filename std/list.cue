// Helm's own small parts for lists: each takes the list that came before (in) and gives
// a list (or a count) on, so they sit between any read and any act.
name:    "list"
version: "0.1.0"
own:     true
summary: "Narrow, sort, cut and count any list"

verbs: {
	"list.where": {title: "Where", tier: "read", shape: "list", items: "items", params: {
		in:    [...]
		field: string & =~"^[a-zA-Z0-9_]{1,40}$"
		op:    ">" | "<" | "=" | "!="
		value: number | string | bool
	}}
	"list.sort": {title: "Sort", tier: "read", shape: "list", items: "items", params: {
		in:    [...]
		field: string & =~"^[a-zA-Z0-9_]{1,40}$"
		desc?: bool
	}}
	"list.first": {title: "First", tier: "read", shape: "list", items: "items", params: {
		in: [...]
		n?: int & >=1 & <=500 | *1
	}}
	"list.get": {title: "Item at", tier: "read", params: {
		in: [...]
		at: int // from 0; -1 is the last
	}}
	"list.count": {title: "Count", tier: "read", params: in: [...]}
}
