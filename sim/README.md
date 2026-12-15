# sim

Rehearse any program against simulated systems, judged by rules written first.
Standard library only, and nothing in it knows about homes, devices or any one
domain.

| Package | Holds |
|---|---|
| `sim/trace` | [proof](https://github.com/Drache93/proof)'s trace v1: a recorder with per-actor order and cause links, NDJSON read and write, canonical JSON, strict and causal hashes, and the context helpers programs record through |
| `sim/check` | proof's check language: parser, evaluator in strict and causal order, and rule verdicts (met, not met, unproven, can't run, gap) |
| `sim` | The world: twins, a seeded source (proof's generator, so seeds match), a virtual clock, the fault vocabulary, situations and `Rehearse` |

## Same rules as proof

`sim/check` is held to proof's JavaScript implementation by a conformance suite:
`check/testdata/cases.json` holds checks, traces and rules, and
`check/testdata/golden.json` is what proof itself made of each one. Every case
must come out the same, AST, results, failures and messages included. To add a
case, add it to `cases.json` and regenerate:

```sh
node sim/check/testdata/gen.cjs /path/to/proof > sim/check/testdata/golden.json
```

A trace written here reads in `proof check`, and the reverse.

## A rehearsal

```go
rep, err := sim.Rehearse(ctx, program, situations, rules, sim.Options{Seeds: sim.Seeds(20)})
```

Each situation runs once per seed in a fresh world. The program reaches the
world only through its `Caller`, the same shape as the caller it uses for real,
and records its own events to the recorder in its context. The world records
its truth: `fault.<kind> {twin}` and `fault.cleared {twin, kind}` on the `sim`
actor, and on each twin's actor `twin.called` (caused by the program's step),
then `twin.answered`, `twin.refused` or `twin.failed`.

Faults are one vocabulary for every domain: `offline`, `slow`, `error`,
`restart`, `drift`, `corrupt`, `exhausted`, `clock`. A twin that implements
`Faulter` decides what a fault means for it; otherwise the world applies the
generic meaning.

A program that panics, or makes more than `MaxCalls` calls, crashes its run,
which fails every rule judged on it. A program that fails is not a crash: what
it does about the failure is exactly what rules judge.
