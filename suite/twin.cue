name:    "twin"
version: "0.1.0"
own:     true
summary: "Inside a twin: change its state, record what is true"
verbs: {
	"twin.put": {title: "Put", tier: "read", params: {key: string, to: _}}
	"twin.record": {title: "Record", tier: "read", params: {type: =~"^[a-z][a-z0-9_-]*(\\.[a-z][a-z0-9_-]*)+$", data?: {...}}}
}
