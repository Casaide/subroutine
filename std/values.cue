// Helm's own small parts for values: numbers, text and maps. Each gives {value} on.
@@NUM
name:    "num"
version: "0.1.0"
group:   "data"
own:     true
summary: "Sums and comparisons on numbers"
verbs: {
	"num.add": {title: "Add", tier: "read", params: {a: number, b: number}}
	"num.sub": {title: "Take away", tier: "read", params: {a: number, b: number}}
	"num.mul": {title: "Times", tier: "read", params: {a: number, b: number}}
	"num.div": {title: "Divide", tier: "read", params: {a: number, b: number}}
	"num.mod": {title: "Remainder", tier: "read", params: {a: number, b: number}}
	"num.min": {title: "Smaller", tier: "read", params: {a: number, b: number}}
	"num.max": {title: "Bigger", tier: "read", params: {a: number, b: number}}
	"num.round": {title: "Round", tier: "read", params: a: number}
}
@@TEXT
name:    "text"
version: "0.1.0"
group:   "data"
own:     true
summary: "Join, split and look inside text"
verbs: {
	"text.join": {title: "Join", tier: "read", params: {in: [...], with?: string | *""}}
	"text.split": {title: "Split", tier: "read", params: {a: string, with: string}}
	"text.has": {title: "Has", tier: "read", params: {a: string, b: string}}
	"text.length": {title: "Length", tier: "read", params: a: string}
}
@@MAP
name:    "map"
version: "0.1.0"
group:   "data"
own:     true
summary: "Read and change the fields of one thing"
verbs: {
	"map.get": {title: "Get", tier: "read", params: {in: {...}, key: string}}
	"map.set": {title: "Set", tier: "read", params: {in: {...}, key: string, to: _}}
	"map.keys": {title: "Fields", tier: "read", params: in: {...}}
}
