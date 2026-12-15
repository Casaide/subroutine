# Routines

On a phone, programming should be choosing, not typing. Adapters offer typed verbs
(`media.play`, `volume.list`, `wifi.scan`). A chain of presses is already a program, so
Helm lets you save a chain as a routine, give it params, and add conditions and loops,
all by pressing. CUE is the one language for it: adapter manifests and routines are both
CUE, checked against one schema.

This is the core's catalog: package `helm/routine` in the root module, which depends on
`cuelang.org/go` for it.

## Pieces

| File | What it is |
|---|---|
| `schema.cue` | `#Verb`, `#Manifest`, `#Routine` and its nodes: call, run, set, if, each |
| `routine.go` | `NewCatalog` (schema + verbs + plugin manifests + live facts) and `Load` |
| `step.go` | the static check: verbs exist, params exist and are given, literals fit, refs are in scope |
| `run.go` | `Run`: binds args to params, reads refs, checks each call again, then calls the verb |
| `write.go` | `Set` and `SetDefault`: edits to the syntax tree that keep comments and layout |
| `chain.go` | `SaveChain`: a press chain becomes a routine, with chosen values lifted into params |
| `set.go` | `LoadSet`: routines loaded together, so `run` can call one another (at most 8 deep); `Stations`, `Buttons` |
| `slot.go` | `Slot`: a picker for a param (choices, range, default), read from its constraint; `Fits`: one value against one param |
| `make.go` | `MakePress` and `MakeFilter`: what was chosen on the phone, written as a routine and checked |

## A routine

```cue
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
```

`"$vol.percent"` reads a param, a named result or the current item. `"${vol.label}"`
inside a string puts the value into the text. `testdata/play-newest.cue` was written by
`SaveChain` from two presses (Recently added, then Play on the lounge TV), with the
device lifted into a param:

```cue
params: device: #Device | *"lounge-tv"
steps: [
	{call: "media.latest", with: {limit: 1}, as: "new"},
	{call: "media.play", with: {device: "$device", id: "$new.media.0.id"}},
]
```

## On items, and filters

`on` and `item` make a routine a press on every item of an entity; the item is in scope
by its `item` name, whole. `place: "filter"` with `on` and `ids` makes a filter: `Ids`
runs its steps and reads `ids` (`"$list.tasks.*.attrs.media"`, where `*` reads the rest
from every item of a list, leaving out those without it). A filter has no `item`; only a
filter has `ids`; `on` must be an entity some adapter returns.

## Safety: invalid routines can't be saved

Every save goes through `Load`, so a routine is refused when it:

- breaks the schema (an unknown `op`, a capitalised name, a stray field),
- calls a verb no adapter offers, gives a param the verb doesn't have, or leaves out a required one,
- gives a literal the verb's constraint refuses (`limit: 99` when the verb says `<=50`),
- names a device Helm doesn't know (`#Device` is filled from `device.list` when the catalog is built),
- reads `$name` where no param, result or item of that name is in scope,
- has a param default outside its own constraint (`int & >=50 & <=99 | *120`).

At run time, args are checked against the params before anything runs, and each call's
params are checked against the verb again once refs are read, so a value that only turns
up then (a device that went away) stops the routine before the call. `each` stops at
`max` items (default 100, at most 500).

## Rehearsal

`r.Program(args)` is the routine as a `sim.Program`, so `sim.Rehearse` can run it
against twins in seeded situations and judge rules over what happened (see
`../../sim/README.md`). When the context carries a recorder, `Run` records
`routine.started`, `step.called` (with its params and the items of every `each` it
is in, passed to the caller as the cause of the call), `step.returned`,
`step.failed`, `step.refused`, `branch.taken`, `each.item`, and `routine.finished`
or `routine.stopped` with the reason. With no recorder it records nothing.
`rehearse_test.go` rehearses Drive check and catches `>` written for `>=`.

## Round trip

The phone edits by choosing, and each choice becomes `Set(path, value)` or
`SetDefault(param, value)` on the routine's syntax tree. Comments and layout everywhere
else are kept, the result is formatted CUE, and an edit that would make the routine
invalid is refused and changes nothing. `Load` then `Bytes` gives back the same file.

## Manifests: moving plugins from JSON to CUE

JSON is CUE, so today's plugin manifests (`nas manifest` prints JSON) load unchanged
against `#Manifest`, and a plugin's bare verb `space` becomes `nas.space`.

1. `plugin.Runner` parses manifest output with CUE instead of `encoding/json` and checks
   it against `#Manifest`. Nothing else changes for existing plugins.
2. Each plugin prints a CUE manifest with real constraints and titles (see `wifiCUE` in
   `manifest_test.go`).
3. Helm's own providers declare theirs through `adapter.Builtin`: params from the Go
   types, titles, shapes and pickers from `internal/core/adapter/builtin.cue`.
4. Once every plugin prints CUE, stop accepting manifests without titles.

## Next

- Wire the catalog into the server: a `Caller` over the provider registry and plugin runner, and routines stored as `.cue` files.
- The entry point: one fixed press at the bottom left of the frame opens routines, going deeper into one, and adding a new capability (adapter or plugin) to this device.
