<p align="center">
  <img src="docs/logo.svg" alt="subroutine" width="640">
</p>

<p align="center">
  <b>Build anything, on any device, and see exactly what it'll do before it does it.</b><br>
  Plugins in any language, routines you build from them, and tests that rehearse it all against fakes.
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

| Rule | What it means | Why |
| :-- | :-- | :-- |
| 🧱 **Every routine is built on lower ones** | You can open anything and see what it's made of, down to plugin verbs, and nothing skips a level. | If you can't see inside something you can't trust it or fix it, and a person (or an AI) learns the vocabulary one level at a time. |
| 🔌 **Everything is a plugin** | `list.where`, `rand.int` and `volume.clean` all arrive the same way, as a manifest and a verb. | The language stays small and nothing is special. Adding a capability never needs a new release of Subroutine or of the app on top. |
| ✍️ **One syntax** | What an app shows, what `sub say` prints and what you type are the same line, and CUE is just how it's stored and checked. | Two notations drift apart, and then someone who learnt one can't read the other. |
| 🧪 **Effects only happen in plugin verbs** | Every verb says whether it reads or acts. | Once effects can't hide, a routine can be tried for real with its acts held back, and rehearsed against fakes. Neither works in a language where any line might touch the world. |
| 🩺 **Errors are for people** | Mistakes come back like a good compiler's, with where, what, and a fix. | The same diagnostics feed the fixes an app offers as keys, and they're what lets Claude correct its own routines without a person in the loop. |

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

The weather's made up, obviously. The manifest is all Subroutine needs: from then on `weather.now` is checked, typed and offered like the built-in verbs.

**Why executables and JSON?** Because then a plugin can be written in anything, by anyone, including Claude in one go, and it runs as its own process so a crashing plugin can't take the routine host down with it. Go programs can also host plugins in-process when starting a process is too slow (a phone app, say). It's the same contract either way, and the standard `num`, `text`, `list`, `map`, `time` and `rand` are written against it like anyone else's plugin, so nothing Subroutine ships with gets a back door.

**Why CUE for manifests?** Because a param's type in CUE can carry its limits as well (`int & >0 & <=50`, `string & !=""`, a default with `| *90`), and the checker uses those to refuse a bad routine before it runs, or to offer only valid choices on a screen. JSON is valid CUE, so a plugin that would rather print JSON can.

**Why exit code 75?** It's `EX_TEMPFAIL` from BSD's `sysexits.h`: "try again later". A plugin uses it to say "that system's away right now", which gets reported as away rather than as a broken plugin, because in a house full of devices something is always switched off.

### Writing one in Go

Package [`plugin`](plugin) is the whole SDK: a manifest, a function per verb, and `plugin.Run` to turn that into an executable. [`examples/go/battery`](examples/go/battery/main.go) reads Linux's batteries:

```go
const manifest = `name: "battery", version: "0.1.0"
entities: battery: {label: "name", fields: percent: {kind: "percent", name: "full"}}
verbs: "battery.list": {title: "Batteries", tier: "read", result: "battery", shape: "list", items: "batteries", params: {}}
`

func main() {
	f := plugin.New([]byte(manifest), map[string]plugin.Verb{"battery.list": list})
	os.Exit(plugin.Run(f, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
```

`list` returns `plugin.Away("no battery here")` on a desktop, which comes out as exit 75, so a routine that reads batteries on a machine without one is told it's away rather than that something broke. The same `f` can be handed straight to a host in-process, and [`plugin/plugintest`](plugin/plugintest) checks a plugin keeps the contract (its manifest compiles, names itself, offers something); every standard plugin runs through that check in the tests.

**Why are the built-ins plugins at all?** Because if `list.where` had a private way in, so would the next thing, and before long the language would only be extendable by us. Keeping them as plain plugins means the core is just values, names, flow and running other routines, and everything you can do with your data is something a plugin offers, which you can swap, fake in a test or leave out.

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

`sub say` prints each one as the line an app would show, where every `›` part is one key. `sub run` runs it, and `sub try` runs the reads for real but only describes the acts.

**Why try?** Because the first time you run something that deletes, moves or switches off, you want to see the list before it happens, against the real system and not a guess. It only works because every verb declares whether it reads or acts; a shell script can't offer it, since any line might do anything.

<p align="center">
  <img src="docs/demo-routines.svg" alt="A recorded terminal: sub say prints both routines as one-line pseudo-code; sub run lists Media at 94 percent and Photos at 71 as a table; sub try shows it would clean media and photos without cleaning anything" width="820">
</p>

## Mistakes say how to fix them

Nothing runs until the whole routine checks: every verb exists, every param is given and fits its type, and every `$name` is in scope. When something's wrong you get told where, why, and what would fix it.

**Why check it all up front?** A routine that fails halfway through has already done half of what it does, and in the real world that half might be the lights off and the heating not on. The diagnostics come from the library rather than the CLI, so an app shows the same fixes as keys you can press, and Claude gets the same "help:" line a person does.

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

The second run below is [`examples/bugs/tidy.cue`](examples/bugs/tidy.cue), a tidy that forgets to ask which disks are full, and the rehearsal catches it cleaning a disk with plenty of room:

<p align="center">
  <img src="docs/demo-rehearse.svg" alt="A recorded terminal: sub test passes three rules over 60 runs; then the broken tidy fails leaves-room in the all-fine situation on seeds 1, 2 and 3" width="820">
</p>

A few decisions in there, and why:

- **Twins are written in Subroutine.** A twin is just verbs made of steps, with some state. Nobody has to learn a mocking library, and whoever wrote the routine can write its twin in the same words.
- **Every situation runs with every seed** (20 by default). Faults land at a moment the seed picks, so one test explores many orderings, and a failure names its seed and replays exactly. Flaky real-world bugs (the NAS drops off halfway through a loop) become a seed you can rerun until it's fixed.
- **Time is virtual.** In a rehearsal `time.wait` moves a virtual clock instead of sleeping, so a routine that waits an hour between checks is rehearsed in milliseconds, and `time.now` gives the same answer for the same seed.
- **Tests watch events, not return values.** A routine's job is what it did to the world, so twins record what happened (`volume.cleaned`) and rules judge that. The scenario asserts nothing itself, which means nobody can make a test pass by checking less.
- **No vacuous passes.** The rules are [evidently](https://github.com/drache93/evidently)'s check language, so "never cleaned the system disk" proves nothing if nothing was cleaned at all, and it says so instead of going green.

## How it fits together

<p align="center">
  <img src="docs/how-it-works.svg" alt="Plugins and routines go into the checker; a checked routine can run for real, be tried with reads real and acts described, or be tested against twins in every situation and seed, with rules judged in evidently's check language" width="880">
</p>

From Go, a host is a few lines:

```go
h, err := host.New(ctx, "./plugins")              // standard plugins + every plugin in a folder
r, err := h.Load(src)                             // checked against every manifest
v, err := r.Give(ctx, map[string]any{"over": 60}, h) // run it; v is what it gives
```

| Package | What's in it |
| :-- | :-- |
| `routine` | the language: catalog, check, run, lint, format |
| `syntax` | the one-line syntax, to and from CUE |
| `diag` | compiler-style diagnostics with fixes |
| `compose` | the model behind a key-by-key composer: what fits next, offers, pictures of results |
| `plugin`, `plugin/plugintest` | the SDK for writing plugins in Go, and the contract check |
| `std` | the standard plugins: `num`, `text`, `list`, `map`, `time`, `rand` |
| `host` | the standard plugins plus a folder of executables, and `try` |
| `sim`, `suite` | twins, faults, seeded worlds, rehearsals and test files |
| `cmd/sub` | the CLI: `check`, `fmt`, `say`, `run`, `try`, `test` |

## What else is out there

Plenty of tools automate things, and we borrowed from most of them. None of them quite does what we needed, which was something a person could build on a phone, that a program could check, that an AI could write, and that could be tested properly before it touched anything.

| | What it's great at | Where it falls short for this |
| :-- | :-- | :-- |
| **Home Assistant automations** | Huge device coverage, triggers, conditions and actions, scripts you can call | YAML config rather than a language that grows: no types across a whole automation, no way to rehearse one against faults before it runs |
| **Node-RED, n8n** | Wiring services together visually, with code nodes when you need them | Flows are graphs of untyped messages; they're hard to test, and a canvas of boxes doesn't fit a phone |
| **Apple Shortcuts, Tasker** | The closest in spirit: actions from apps, combined into new actions, on the phone | Tied to one platform, no text form you can diff and review, no tests |
| **IFTTT, Zapier** | Trigger-to-action glue between cloud services | Shallow by design (little composition, no recursion), and it all runs on someone else's servers |
| **Scratch, Blockly** | Showing that people who don't program can still compose programs | Built for drag and drop with a mouse, and for programs that live on a screen rather than ones that act on the world |
| **Bash, Python** | Anything at all | Any line can do anything, so there's no honest "try", no rehearsal, and nothing an app can offer as keys |
| **Temporal and other workflow engines** | Durable, retryable workflows for back-end systems | Code-first and heavy; for engineers running services, not people running their lives |

The testing side comes from a different family: seeded deterministic simulation (as used for distributed databases), property-based testing, and [evidently](https://github.com/drache93/evidently)'s executable contracts.

## Does any of this make sense?

Honestly, we don't know yet, and finding out is the point. One part already earns its keep: a manifest plus a checker that explains itself is a very good thing to hand Claude, because it can write a plugin or a routine against it and the diagnostics tell it exactly what to fix. Whether people who don't program will think in "steps made of smaller steps", or whether that's just how programmers think, is the open question, and Boldly is where we're testing it on real people in a real house.

Next up: plugins bring their own views as well as their verbs, and the rules checker moves into evidently's Go module so there's one implementation of the check language.

Status: experimental. The syntax and the plugin protocol will change, so don't build anything precious on it yet.

## Licence

[Apache-2.0](LICENSE).
