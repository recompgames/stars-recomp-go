// The program in the Android app, without Bare Kit:  npm test
import assert from 'node:assert/strict'
import { EventEmitter } from 'node:events'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import test from 'node:test'

const require = createRequire(import.meta.url)

function start (globals) {
  const frames = []
  const ipc = new EventEmitter()
  ipc.write = (frame) => { frames.push([frame[4], frame.readUInt32LE(5), frame.subarray(9).toString()]); return true }
  ipc.ended = false
  ipc.end = () => { ipc.ended = true }
  const asked = []
  const swarm = { join: (topic, how) => { asked.push(['join', topic.toString('hex').slice(0, 4), how.server]); return { destroy: async () => {} } }, on: () => {}, suspend: async () => asked.push(['suspend']), resume: async () => asked.push(['resume']), destroy: async () => asked.push(['destroy']) }
  const load = (name) => {
    if (name === 'hyperswarm') return function Hyperswarm () { return swarm }
    if (name === 'bare-pipe') return function Pipe (fd) { asked.push(['pipe', fd]); return ipc }
    return require(name)
  }
  const Bare = Object.assign(new EventEmitter(), { exit: (code) => asked.push(['exit', code]) })
  const code = fs.readFileSync(new URL('index.js', import.meta.url), 'utf8')
  new Function('require', 'Bare', 'BareKit', 'setInterval', 'setTimeout', code)(load, Bare, globals.kit ? { IPC: ipc } : undefined, () => {}, () => {})
  const send = (kind, payload) => {
    const frame = Buffer.alloc(9 + payload.length)
    frame.writeUInt32LE(5 + payload.length, 0)
    frame[4] = kind
    payload.copy(frame, 9)
    ipc.emit('data', frame)
  }
  return { ipc, frames, asked, Bare, send, settle: () => new Promise((resolve) => setImmediate(resolve)) }
}

test('TestWorkletIPCChoice', async () => {
  const app = start({ kit: true })
  app.send(1, Buffer.alloc(32, 0xab))
  await app.settle()
  assert.deepEqual(app.asked, [['join', 'abab', true]])
  assert.deepEqual(app.frames, [[8, 0, 'looking']])
  app.Bare.emit('suspend')
  app.Bare.emit('resume')
  await app.settle()
  app.send(9, Buffer.alloc(0))
  await app.settle()
  assert.deepEqual(app.asked.slice(1), [['suspend'], ['resume'], ['destroy']])
  assert.equal(app.ipc.ended, true)

  const desktop = start({ kit: false })
  assert.deepEqual(desktop.asked, [['pipe', 0], ['pipe', 1]])
  desktop.ipc.emit('end')
  assert.deepEqual(desktop.asked.slice(2), [['exit', 0]])
})
