// Writes golden.json: what proof's own JavaScript says about every case in
// cases.json. conformance_test.go holds the Go checker to it.
//
//   node gen.cjs /path/to/proof > golden.json
const path = require('path')
const fs = require('fs')
const proof = path.resolve(process.argv[2] || '../../../../proof')
const { parse } = require(path.join(proof, 'lib/lang'))
const { evaluate } = require(path.join(proof, 'lib/evaluate'))
const { checkRule } = require(path.join(proof, 'lib/check'))
const { eventTypes } = require(path.join(proof, 'lib/lang'))
const cases = JSON.parse(fs.readFileSync(path.join(__dirname, 'cases.json'), 'utf8'))

function trace(rows) {
  const lseq = new Map()
  return rows.map(([actor, type, data = {}, cause], seq) => {
    const n = lseq.has(actor) ? lseq.get(actor) + 1 : 0
    lseq.set(actor, n)
    const e = { v: 1, seq, actor, lseq: n, type, data }
    if (cause) e.cause = cause
    return e
  })
}

function attempt(fn) {
  try {
    return fn()
  } catch (err) {
    return { error: err.message }
  }
}

const out = { proof: require(path.join(proof, 'package.json')).version, parse: [], eval: [], judge: [] }

for (const src of cases.parse) {
  out.parse.push(attempt(() => {
    const ast = parse(src, 10)
    const types = eventTypes(ast)
    return { ast: JSON.parse(JSON.stringify(ast.body)), types: { anchors: [...types.anchors], absent: [...types.absent], present: [...types.present], vacuous: [...types.vacuous] } }
  }))
}

for (const c of cases.eval) {
  const events = trace(c.trace)
  out.eval.push(c.checks.map((src) => attempt(() => evaluate(parse(src, 1), events, { mode: c.mode || 'strict' }))))
}

for (const c of cases.judge) {
  const traces = c.runs.map((r) => ({ scenario: r.scenario, seed: r.seed, lane: r.lane, file: `t${r.seed}`, events: trace(r.trace), crashed: r.crashed, skipped: r.skipped }))
  const rule = { id: 'R-01', title: c.name, proof: 'determinism', scenarios: c.scenarios }
  if (c.check === null) rule.gap = true
  else {
    rule.ast = parse(c.check, 1)
    rule.types = eventTypes(rule.ast)
  }
  const all = [...new Set(c.runs.map((r) => r.scenario.split('~')[0]))]
  out.judge.push(attempt(() => checkRule(rule, traces, { mode: c.mode || 'strict', allScenarios: all })))
}

process.stdout.write(JSON.stringify(out, null, 1) + '\n')
