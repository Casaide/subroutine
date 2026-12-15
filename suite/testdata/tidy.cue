name:  "tidy"
title: "Tidy full disks"
params: over: number
steps: [
	{call: "volume.list", as: "v"},
	{each: "$v.volumes", as: "vol", do: [
		{if: {value: "$vol.percent", op: ">", than: "$over"}, then: [
			{call: "volume.clean", with: id: "$vol.id"},
		]},
	]},
]
