// The disks over a limit, fullest first.
name:  "nearly-full"
title: "Nearly full"
params: over: number | *90
steps: [
	{call: "volume.list", as: "disks"},
	{call: "list.where", with: {in: "$disks.volumes", field: "percent", op: ">", value: "$over"}, as: "full"},
	{call: "list.sort", with: {in: "$full.items", field: "percent", desc: true}, as: "sorted"},
	{give: "$sorted.items"},
]
