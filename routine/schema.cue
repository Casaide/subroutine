package helm

// A routine is a press chain saved as a program. Every value in it was chosen on the
// phone: a verb, a param, a result of an earlier step, or a literal picked from what the
// verb's own constraints allow. Nothing here has to be typed except a title.

// #Name names a param, a step's result or a for-each item: one chip on the phone.
#Name: =~"^[a-z][a-zA-Z0-9]{0,31}$"

// #ID names a routine or a plugin.
#ID: =~"^[a-z][a-z0-9-]{0,31}$"

// #VerbID is "<entity>.<verb>", e.g. "media.play".
#VerbID: =~"^[a-z][a-z0-9]*\\.[a-z][a-z0-9]*$"

// #Ref reads a param, a set name, a step's result or the current item: "$vol.percent".
// A string with "${vol.label}" inside is text with the value put in. A * reads the rest
// from every item of a list, leaving out those without it: "$list.tasks.*.attrs.media".
#Ref: =~"^\\$[a-z][a-zA-Z0-9]*(\\.([a-zA-Z0-9]+|\\*))*$"

// #Shape is how a result is drawn. The core knows these and nothing else.
#Shape: "list" | "card" | "chart" | "video" | "tasks" | "document" | "none"

// #Verb is one typed verb an adapter offers. params holds a CUE constraint per param,
// so the phone can turn each one into a picker: a range, a list of choices, a default.
// title and result are optional so JSON plugin manifests load unchanged; the phone falls
// back to the verb's name.
#Verb: {
	title?: string
	tier:   "read" | "act"
	params: {...}
	// result names the entity it returns (see #Entity), shape how it is drawn, and items
	// the field of the result that holds the list, for list and tasks shapes.
	result?: string
	shape?:  #Shape
	items?:  string
	// item names the param that takes an item's id: the verb is then offered on every
	// item of its entity (the part of its id before the dot).
	item?: string
	// confirm: pressed twice, for an act that can't be undone.
	confirm?: bool
	// danger: it takes something away (Delete). Its button goes last, apart from the others.
	danger?: bool
	// wait: an act that may be kept while its source is away and sent once it's back (a
	// tick on a list made offline), rather than refused.
	wait?: bool
	// on: the entity whose items it is offered on, when not its own ("Add item" on a page).
	on?: #Name
	// role is a word the host that runs the verb checks before it does ("admin", say).
	// The language gives it no meaning: who may do what is the host's to say.
	role?: #Name
	// row offers an item verb on each row of a list too, not only on the item's card:
	// what is done to many items in a row, like Ack on alerts.
	row?: bool
	// when offers an item verb only on items where this template is set: Pause on a
	// session that is playing, "${state|is:playing|if:yes:}".
	when?: string
	// pick fills a param from another verb's list: a person from person.list, a device
	// from device.list. Only live entries can be chosen.
	pick?: [string]: #Pick
	// toggles are on/off buttons on an item: the button sends param as the opposite of
	// the item's field, labelled on when the field is set, off when not.
	toggles?: [...{param: string, field: string, on: string, off: string, when?: string}]
	// choices makes one button per allowed value of an optional param, labelled by the
	// template with {} for the value: "Silence {}h".
	choices?: [string]: string
	// presets makes one button per value: {param: "dir", value: "up", label: "↑"}, shown
	// on items where when is set.
	presets?: [...{param: string, value: _, label: string, when?: string}]
	// fill gives params from the item's fields, by template: was: "${was}".
	fill?: [string]: string
	// edit names params a row button asks for, filled in with the item's field of the same
	// name, so a person changes what is there: edit: ["text"].
	edit?: [...string]
	// undo takes a press back: the verb, its params filled from what the press returned,
	// offered for a short while beside the note that it was done.
	undo?: {verb: #VerbID, fill: [string]: string}
	// words are what people call the verb when they say what they want, beyond its title:
	// "df" for a list of disks. The composer reads a rough sentence with them.
	words?: [...string]
}

// #Pick says where a param's choices come from and which fields of each entry to use.
#Pick: {
	from: #VerbID
	// name gives routines a readable name for the choices: name "Device" makes #Device.
	name?: =~"^[A-Z][a-zA-Z0-9]*$"
	value: string | *"id"
	label: string | *"name"
	// live names the field that says an entry can be chosen now; liveIs its value then.
	live?:   string
	liveIs?: _ | *true
}

// #Entity maps an entity's fields onto the shapes: which field is the row's label, its
// sub-line, its value, its picture.
#Entity: {
	id:     string | *"id"
	label:  string
	sub?:   string
	value?: string
	image?: string
	state?: string
	text?:  string
	group?: string
	// done: the field that says a task is done, for the tasks shape.
	done?: string
	// dim: a field that, when set, draws the item dimmed (acked, offline).
	dim?: string
	// A row shows when its field has a value, and its when (a template) does too: rows for
	// one kind of thing only ("Watched" for what can be watched).
	rows?: [...{label: string, field: string, when?: string}]
	// pairs: a field holding a list of {label, value} rows, shown on the card.
	pairs?: string
	// play: an item that can be streamed here: the stream and its track lists.
	play?: {src: string, audio?: string, subs?: string, resume?: string, length?: string}
	// children: a related list read by another verb with the item's id, when the
	// template is set (a series' episodes).
	// title is the heading over them, a template too ("Seasons" or "Episodes").
	children?: {verb: #VerbID, param: string, when?: string, title?: string}
	// more are further lists about an item, folded away under a title: a page's earlier
	// versions.
	more?: [...{verb: #VerbID, param: string, when?: string, title?: string}]
	// markdown: the text is Markdown, shown formatted (a page of notes).
	markdown?: bool
	// fixed: rows don't open, there is nothing more to an item than its row (a list's line).
	fixed?: bool
	// picture: the item is a picture, shown large (a photo).
	picture?: string
	// parent: the field naming the folder an item is in; where the template is set, the
	// item gets previous and next among what the children verb lists there.
	parent?: {field: string, when?: string}
	// words are what people call one of these ("film", "movie"); fields say what an item's
	// fields mean, so a sentence can check them: "a disk over 90 % full", "a service that
	// has stopped".
	words?: [...string]
	fields?: [string]: #Field
}

// #Field is one field of an entity, typed for checks. A bool, or a state with its good
// value, says its two sides in plain words (yes: "is running", no: "has stopped"); words are other ways people say it.
#Field: {
	kind:   "percent" | "number" | "bytes" | "bool" | "state" | "text" | "signal"
	// good, for a state: the value that means all is well ("ok"); yes says it, no says any other.
	good?:  string
	name?:  string
	unit?:  string
	yes?:   string
	no?:    string
	words?: [...string]
	// noWords say the field is false: "stopped", "down". Without them, words say either.
	noWords?: [...string]
}

// #Manifest is what an adapter declares: the same shape for built-in providers and
// for plugins.
#Manifest: {
	name:     #ID
	version:  =~"^[0-9]+\\.[0-9]+\\.[0-9]+$"
	summary?: string
	// own: part of Helm itself (its list parts, its notice board), not a source: never
	// counted among the sources or shown as one.
	own?: bool
	// group: the family its verbs are offered under in the composer, as one key (the
	// phone's radios and sensors as "phone"); the adapter's own name when not given.
	group?: #ID
	// groups: the same by category, for an adapter whose verbs are of several families.
	groups?: [#ID]: [...#ID]
	// person: the adapter acts as the person asking. Each call tells it who that is and
	// their account in it, so what they watch or tick is theirs.
	person?: bool
	// accounts are sources a person links their own account in, by source name: Helm shows
	// "Link your <title> account", trades the login once for a token, and keeps the token.
	accounts?: [#ID]: #Account
	// keeps are places this adapter can keep a collection in: a named set of items of any
	// kind. Helm writes the collection from one: name it, say what it holds, pick the place.
	keeps?: [#ID]: #Keep
	// routines are what the adapter brings: stations, readouts, the alert bar, admin
	// routines. They load while the adapter is here, so adding a source brings its screens
	// and removing it takes them away. A person's own routine of the same name replaces one.
	routines?: [#ID]: {...}
	entities?: [#Name]: #Entity
	verbs: [#Name | #VerbID]: #Verb
	// events are what the adapter can say has happened ("the light changed", "a message came
	// in"). A routine that starts with when runs each time one fires. read names the verb that
	// gives the event's reading now, for trying the routine; a bare name gets the adapter's
	// prefix, as a verb's does.
	events?: [#Name | #VerbID]: #Event
}

// #Event is one thing an adapter can say has happened.
#Event: {
	title:    string
	summary?: string
	read?:    #VerbID
}

// #Account is how a person links their account in a source. kind "password": a login
// form (username and password), which the source trades for a token.
#Account: {
	kind:  "password"
	title: string
}

// #Keep is a place a collection can be kept. In its steps ${where} is the set's name in the
// place (where, by default the person and the collection's title), ${on} the kind of item it
// holds, $item.id the item's id and ${item.label} its name; remove reads $entry, the item's
// entry in what read gave. ids is where read's result holds the ids of the items on it.
#Keep: {
	title:   string
	where:   string | *"${person}/${title}"
	read:    #KeepStep
	ids:     string
	add:     #KeepStep
	remove?: #KeepStep
}

#KeepStep: {call: #VerbID, with?: {...}}

// #Picks holds the current choices of every pick source, keyed by verb, filled in by the
// catalog from what Helm last read; before a list is read, any non-empty string is allowed.
#Picks: [#VerbID]: string & !=""

// #Routine is a saved chain. params are CUE constraints too: whoever runs it fills them,
// and a value outside the constraint is refused.
#Routine: {
	name:  #ID
	title: string
	// place is where the routine belongs. Two places mean something to the language:
	// a filter narrows every list of its on entity to the items whose ids it gives.
	// A collection is a set of items kept somewhere: its steps read it, ids are the items
	// on it, add puts the item on and remove ($entry is its entry in what was read) takes
	// it off. Cards offer it as a toggle; lists of its on entity narrow to it, as a filter.
	// Any other word is the host's: an app that shows routines puts the ones it knows
	// where it likes (in order), and a placed routine keeps only the steps whose verbs
	// are here. Without a place the routine is only run by name.
	place?: "filter" | "collection" | #Name
	order?: int
	// role is a word the host checks before it offers the routine, as a verb's role.
	role?: #Name
	// on offers the routine on every item of that entity, as a press on its card, the way
	// a verb's item does. item names what the item is called in the steps ("$film.title"):
	// the whole item, as its list gave it. A filter has on and ids, and no item.
	on?:   #Name
	item?: #Name
	// until, for a press on an item: the filter whose items it is done for. On those the
	// card says so ("On Watch list") in place of the press.
	until?: #ID
	add?: [...#Step]
	remove?: [...#Step]
	// ids, for a filter: the ids of the items it keeps, read once its steps have run.
	ids?: #Ref
	// start makes the routine run by itself: every so often ("15m", "2h", "1d"), at a time
	// of day (at: "7:30", on days: "weekdays", "weekends" or "mon,wed"; every day when not
	// given), or when an event fires (when: {event: "sensors.light", as: "light"}), with the
	// event's reading named by as ("event" when not given). Only one of them (the loader
	// says so).
	start?: {
		every?: =~"^[1-9][0-9]*[mhd]$"
		at?:    =~"^([01]?[0-9]|2[0-3]):[0-5][0-9]$"
		days?:  "weekdays" | "weekends" | =~"^(mon|tue|wed|thu|fri|sat|sun)(,(mon|tue|wed|thu|fri|sat|sun))*$"
		when?: {
			event!: #VerbID
			as?:    #Name
		}
	}
	params: {...}
	steps:  [...#Step]
}

// #Step is one node. It is one struct rather than a disjunction of node kinds, so an
// error names the field that is wrong instead of "empty disjunction". Exactly one of
// call, run, set, if and each says which kind it is.
#Step: matchN(1, [{call!: _}, {run!: _}, {set!: _}, {if!: _}, {each!: _}, {repeat!: _}, {stop!: _}, {try!: _}, {give!: _}]) & {
	// call runs one verb; run runs another routine as a subroutine. with gives their
	// params, as literals or refs; as names the result.
	call?: #VerbID
	run?:  #ID
	with?: {[string]: _}
	as?:   #Name
	// title is the button for a top-level step; ask names params a person fills in when
	// the step runs (a form), so they need not be given in with.
	title?: string
	ask?: [...#Name]
	// empty is what the button shows when its result has nothing in it, in a few words
	// ("Nothing playing"); go names another button of the routine (its as) to offer next.
	empty?: {say: string, go?: #Name}

	// set names a value for later steps.
	set?: #Name
	to?:  _

	// if runs then when the condition holds, else otherwise.
	// once, on an if, takes then only when the condition turns true for that key (e.g.
	// "$vol.label"), not again until it has cleared, so a started routine tells once;
	// once: true is once for this if, whatever it tests (a light level that changes on every
	// reading still turns true only once).
	if?:   #Cond
	once?: #Ref | true
	// for, on an if, takes then only once the condition has held on this many runs in a row
	// ("down for 2 checks"), or for this long ("2s", "5m": held on every run since it first
	// did, and that long ago): a run where it doesn't hold counts from nothing again.
	for?: (int & >=2 & <=100) | =~"^[1-9][0-9]*[smh]$"
	then?: [...#Step]
	else?: [...#Step]

	// each runs do once for every item of a list, at most max times; as names the item.
	each?: #Ref
	max?:  int & >0 & <=500
	do?:   [...#Step]

	// repeat runs its steps again and again until the condition holds after them. The run's
	// step budget stops one that never ends.
	repeat?: [...#Step]
	until?:  #Cond

	// stop ends the routine here, done, from however deep it is.
	stop?: true

	// give ends the routine here with a result: what a run of it names with as.
	give?: _

	// try runs its steps; if one fails, catch runs with $error (what went wrong), and the
	// routine carries on.
	try?: [...#Step]
	catch?: [...#Step]
}

#Cond: {
	value: _
	op:    "==" | "!=" | ">" | ">=" | "<" | "<=" | "empty" | "notEmpty"
	if op != "empty" && op != "notEmpty" {
		than!: _
	}
	than?: _
}
