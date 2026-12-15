// The built-in verbs the routine tests use, as a manifest like the one adapter.Builtin writes.
name:    "helm"
version: "0.1.0"
verbs: {
	"volume.list": {title: "Drives", tier: "read", result: "volumes"}
	"device.list": {title: "Play on", tier: "read", result: "devices"}
	"media.latest": {
		title:  "Recently added"
		tier:   "read"
		result: "media"
		params: limit?: int & >0 & <=50
	}
	"media.play": {
		title:  "Play on device"
		tier:   "act"
		result: "none"
		params: {
			id:     string & !=""
			device: string & !=""
		}
		pick: device: {from: "device.list", name: "Device", live: "online"}
	}
	"task.create": {
		title:  "Add task"
		tier:   "act"
		result: "task"
		params: {
			title: string & !=""
			list?: string
			due?:  =~"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"
			tags?: [...string]
			attrs?: [string]: string
		}
	}
	"task.complete": {
		title:  "Tick task"
		tier:   "act"
		result: "task"
		params: id: string
	}
	"task.list": {
		title:  "Tasks"
		tier:   "read"
		result: "tasks"
		params: lists?: [...string]
	}
}
entities: media: {label: "title"}
// A list of tasks can keep a collection: each item on it is a task carrying the item's id.
keeps: list: {
	title:  "A list in Notes"
	read:   {call: "task.list", with: lists: ["${where}"]}
	ids:    "tasks.*.attrs.${on}"
	add:    {call: "task.create", with: {list: "${where}", title: "${item.label}", attrs: "${on}": "$item.id"}}
	remove: {call: "task.complete", with: id: "$entry.id"}
}
