// Drives over 90% full, fullest first, and a notice for each.
name:  "disks-full"
title: "Drives nearly full"
steps: [
	{call: "volume.list", as: "drives"},
	{call: "list.where", with: {in: "$drives.volumes", field: "percent", op: ">", value: 90}, as: "full"},
	{each: "$full.items", as: "drive", do: [
		{call: "notice.tell", with: title: "${drive.label} is nearly full"},
	]},
]
