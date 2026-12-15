// The language has no clock or dice of its own: time and chance come from the world, so a
// rehearsal can give its own (a virtual clock, a seeded source) and replay a run exactly.
@@TIME
name:    "time"
version: "0.1.0"
group:   "logic"
own:     true
summary: "What time it is, and waiting"
verbs: {
	"time.now": {title: "Now", tier: "read"}
	"time.wait": {title: "Wait", tier: "read", params: for: =~"^[1-9][0-9]*[smh]$"}
}
@@RAND
name:    "rand"
version: "0.1.0"
group:   "data"
own:     true
summary: "Chance: a number or one of a list"
verbs: {
	"rand.int": {title: "Number", tier: "read", params: {from: int, to: int}}
	"rand.pick": {title: "One of", tier: "read", params: in: [_, ...]}
}
