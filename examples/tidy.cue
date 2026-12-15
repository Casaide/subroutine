// Clear the cache on every disk that's nearly full.
name:  "tidy"
title: "Tidy full disks"
params: over: number | *90
steps: [
	{run: "nearly-full", with: over: "$over", as: "full"},
	{each: "$full", as: "disk", do: [
		{call: "volume.clean", with: id: "$disk.id"},
	]},
]
