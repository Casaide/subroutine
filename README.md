<p align="center">
  <img src="docs/logo.svg" alt="subroutine" width="640">
</p>

<p align="center">
  <b>A small language for doing things in the real world, built from smaller routines all the way down to plugins.</b><br>
  Check it before it runs, try it without side effects, and rehearse it against fakes with seeded faults.
</p>

<p align="center">
  <img alt="licence: Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-E8785A">
  <img alt="Go 1.26" src="https://img.shields.io/badge/go-1.26-5CC8C0">
  <img alt="plugins in any language" src="https://img.shields.io/badge/plugins-any%20language-F2B33D">
  <img alt="tests are rehearsals" src="https://img.shields.io/badge/tests-rehearsals-9DB2D9">
  <img alt="status: experimental" src="https://img.shields.io/badge/status-experimental-D9A0A6">
</p>

<p align="center">
  <img src="docs/demo-oneliners.svg" alt="A recorded terminal: sub run rolls a die and multiplies it by ten, giving 30; then a weather plugin written in shell is chained into text.has, giving true" width="820">
</p>

## Why this exists

Subroutine is part of [Boldly](https://github.com/casaide/boldly), which is an experiment in how people will drive computers once the computer can build its own interface. If an AI can write you a new screen in seconds, the hard part stops being the UI and becomes the thing underneath: something you can read at a glance, that can't do anything you didn't see, and that someone (you, or Claude) can extend without rebuilding the app. Subroutine is our go at that thing underneath.

The idea is that everything a person can do is a small, typed capability, and bigger things are just stacks of smaller ones. A plugin says "I can list disks" or "I can play a film" in a manifest. A routine strings those together. A saved routine is itself a capability, so the next routine can use it, and the interface (an app, a terminal, a wall panel, whatever comes next) only ever has to show capabilities and let you combine them. Nothing in Subroutine knows what a screen is, which is deliberate; we wanted the same routine to be a row of keys on a phone, a line in a shell and a file in a repo, and for none of those to be the "real" one.

It's a proper language underneath rather than a toy: params, names, conditions, loops, recursion and types, with a step budget so nothing runs forever. It's also deliberately boring to read, because the people reading it won't all be programmers.

<p align="center">
  <img src="docs/layers.svg" alt="Tidy full disks opens into my.tidy, which is made of my.nearly-full, flow.each and volume.clean; my.nearly-full is made of volume.list, list.where and list.sort" width="820">
</p>

A few rules fell out of that, and the code sticks to them:

| Rule | What it means in practice |
| :-- | :-- |
| 🧱 **Every routine is built on lower ones** | You can open anything and see what it's made of, down to plugin verbs. Nothing skips a level. |
| 🔌 **Everything is a plugin** | `list.where`, `rand.int` and `volume.clean` all arrive the same way, as a manifest and a verb. Add a plugin and you've added words to the language. |
| ✍️ **One syntax** | What an app shows, what `sub say` prints and what you type are the same line. CUE is just how it's stored and checked. |
| 🧪 **Effects are only plugin verbs** | Every verb says whether it reads or acts, which is what makes `try` (reads for real, acts only described) and rehearsals possible. |
| 🩺 **Errors are for people** | Mistakes come back like a good compiler's: where, what, and a fix you can apply. The same diagnostics drive the fixes an app offers. |

## Install

```
go install github.com/casaide/subroutine/cmd/sub@latest
```

Everything below is runnable from [`examples/`](examples), and every picture in this README is recorded from the real CLI by [`scripts/demo`](scripts/demo).

## A plugin is a few lines of anything

A plugin is an executable. Called with `manifest` it prints what it offers, in CUE; otherwise it reads one call as JSON on stdin and writes the answer as JSON on stdout. This is the whole of [`examples/plugins/weather`](examples/plugins/weather):

<p align="center">
  <img src="docs/demo-plugin.svg" alt="A recorded terminal: the last lines of a shell plugin that prints a CUE manifest for weather.now, then sub run calls weather.now for Lisbon and gets back the city, 21 degrees and a clear sky" width="820">
</p>

The weather's made up, obviously. The point is that the manifest is all Subroutine needs: from then on `weather.now` is checked, typed and offered like the built-in verbs. A plugin that exits with 75 is saying "that system's away right now", which gets reported as away rather than as a broken plugin, because in a house full of devices something is always off. Go programs can also register plugins in-process, which is how the built-in `num`, `text`, `list`, `map`, `time` and `rand` work.

## Routines are built on routines

Here's a real one. [`examples/plugins/disks`](examples/plugins/disks) is a pretend disks plugin (two reads and one act, in shell), and two routines sit on top of it. `nearly-full` answers a question:

```cue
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
```

and `tidy` does something about it, using `nearly-full` as just another verb:

```cue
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
```

`sub say` prints each one as the line an app would show, where every `›` part is one key. `sub try` runs the reads for real and only describes the acts, so you can point a new routine at a real system and see what it would do before it does anything:

<p align="center">
  <img src="docs/demo-routines.svg" alt="A recorded terminal: sub say prints both routines as one-line pseudo-code; sub run lists Media at 94 percent and Photos at 71 as a table; sub try shows it would clean media and photos without cleaning anything" width="820">
</p>

## Mistakes say how to fix them

Nothing runs until the whole routine checks: every verb exists, every param is given and fits its type, and every `$name` is in scope. When something's wrong you get told where, why, and what would fix it. An app shows the same fixes as keys you can press.

<p align="center">
  <img src="docs/demo-diagnostics.svg" alt="A recorded terminal: weather.now called with town instead of city gives two compiler-style errors with carets under the problem, a note listing the params it takes, and help suggesting city" width="820">
</p>

## Tests are rehearsals

You can't test a routine that cleans disks by cleaning your disks, so a test gives **twins** (stand-ins for plugins, written in Subroutine itself), **situations** (what the world looks like, and faults like a plugin going offline at a moment the seed picks), and **rules** about what must and mustn't happen. From [`examples/tidy.test.cue`](examples/tidy.test.cue):

```cue
rules: {
	"leaves-room": {
		title: "Never cleans a disk that has room"
		check: "never volume.cleaned {id: system}"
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
```

Every situation runs with every seed (20 by default) on a virtual clock, so a failure names its seed and replays exactly. The second run below is [`examples/bugs/tidy.cue`](examples/bugs/tidy.cue), a tidy that forgets to ask which disks are full, and the rehearsal catches it cleaning a disk with plenty of room:

<p align="center">
  <img src="docs/demo-rehearse.svg" alt="A recorded terminal: sub test passes three rules over 60 runs; then the broken tidy fails leaves-room in the all-fine situation on seeds 1, 2 and 3" width="820">
</p>

The rules are written in [evidently](https://github.com/drache93/evidently)'s check language, so a rule can't pass vacuously: "never cleaned the system disk" proves nothing if nothing was cleaned at all, and it'll say so rather than go green.

## How it fits together

<p align="center">
  <img src="docs/how-it-works.svg" alt="Plugins and routines go into the checker; a checked routine can run for real, be tried with reads real and acts described, or be tested against twins in every situation and seed, with rules judged in evidently's check language" width="880">
</p>

From Go, a host is a few lines:

```go
h, err := host.New(ctx, "./plugins")              // built-in parts + every plugin in a folder
r, err := h.Load(src)                             // checked against every manifest
v, err := r.Give(ctx, map[string]any{"over": 60}, h) // run it; v is what it gives
```

| Package | What's in it |
| :-- | :-- |
| `routine` | the language: catalog, check, run, lint, format |
| `syntax` | the one-line syntax, to and from CUE |
| `diag` | compiler-style diagnostics with fixes |
| `compose` | the model behind a key-by-key composer: what fits next, offers, pictures of results |
| `parts` | the built-in plugins: `num`, `text`, `list`, `map`, `time`, `rand` |
| `host` | built-ins plus executable plugins, and `try` |
| `sim`, `suite` | twins, faults, seeded worlds, rehearsals and test files |
| `cmd/sub` | the CLI: `check`, `fmt`, `say`, `run`, `try`, `test` |

## Does any of this make sense?

Honestly, we don't know yet, and finding out is the point. One part already earns its keep: a manifest plus a checker that explains itself is a very good thing to hand Claude, because it can write a plugin or a routine against it and the diagnostics tell it exactly what to fix. Whether people who don't program will think in "steps made of smaller steps", or whether that's just how programmers think, is the open question, and Boldly is where we're testing it on real people in a real house.

Next up: the built-in parts become ordinary plugins like any other, plugins bring their own views as well as their verbs, and the rules checker moves into evidently's Go module so there's one implementation of the check language.

Status: experimental. The syntax and the plugin protocol will change, so don't build anything precious on it yet.

## Licence

[Apache-2.0](LICENSE).
