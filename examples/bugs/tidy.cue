// A broken tidy for the README: it forgets to ask which disks are full.
name:  "tidy"
title: "Tidy full disks"
params: over: number | *90
steps: [
	{call: "volume.list", as: "disks"},
	{each: "$disks.volumes", as: "disk", do: [
		{call: "volume.clean", with: id: "$disk.id"},
	]},
]
