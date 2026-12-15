// Drive check: a House task for every drive that is nearly full.
name:  "drive-check"
title: "Drive check"
params: {
	// Percent full that counts as nearly full.
	threshold: int & >=50 & <=99 | *90
}
steps: [
	{call: "volume.list", as: "vols"},
	{each: "$vols.volumes", as: "vol", do: [
		{if: {value: "$vol.percent", op: ">=", than: "$threshold"}, then: [
			{call: "task.create", with: {title: "Free space on ${vol.label}", list: "House", tags: ["house"]}},
		]},
	]},
]
