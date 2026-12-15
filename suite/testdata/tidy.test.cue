// What tidy must do, rehearsed against a twin of the disks adapter.
test: "tidy"
args: over: 90
twins: disks: {
	manifest: {
		name:    "disks"
		version: "0.1.0"
		verbs: {
			"volume.list": {tier: "read", params: {}}
			"volume.clean": {tier: "act", params: id: string}
		}
	}
	state: volumes: [{id: "films", percent: 94}, {id: "system", percent: 40}]
	verbs: {
		"volume.list": [{give: volumes: "$state.volumes"}]
		"volume.clean": [
			{call: "twin.put", with: {key: "cleaned", to: "$id"}},
			{call: "twin.record", with: {type: "volume.cleaned", data: id: "$id"}},
		]
	}
}
situations: {
	calm: title: "Films is nearly full"
	"all-fine": {
		title: "Every disk has room"
		state: disks: volumes: [{id: "films", percent: 50}, {id: "system", percent: 40}]
	}
	"disks-away": {
		title: "The disks go away at a moment the seed picks"
		faults: [{kind: "offline", twin: "disks", after: [0, 2]}]
	}
}
rules: {
	"leaves-room": {
		title: "Never cleans a disk that has room"
		check: "never volume.cleaned {id: system}"
	}
	"cleans-full": {
		title:      "Cleans the full one"
		check:      "expect volume.cleaned {id: films}"
		situations: ["calm"]
	}
	"stops-on-failure": {
		title: "A failed step stops the routine"
		check: """
			forall step.failed {verb: $v}:
			  expect routine.stopped {reason: _}
			"""
		situations: ["disks-away"]
	}
}
