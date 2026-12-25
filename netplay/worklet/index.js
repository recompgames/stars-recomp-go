// The JavaScript side of network play. It joins one Hyperswarm topic and relays
// the bytes of its connections to the Go program that started it: over standard
// input and output, or in the Android app over the pipe that Bare Kit gives. It knows
// nothing about the game and never sees the game code, only the 32-byte topic.
//
// Frames, both directions (netplay/pearframe.go is the other side):
//   u32 LE length of the rest | u8 kind | u32 LE connection number | payload
'use strict'

const Hyperswarm = require('hyperswarm')

const HOST = 1 // to here: payload is the topic
const JOIN = 2 // to here: payload is the topic
const LEAVE = 3 // to here
const OPENED = 4 // from here: remote public key (32), handshake hash (64)
const DATA = 5 // both
const CLOSED = 6 // both
const ERROR = 7 // from here: text
const STATE = 8 // from here: 'looking' or 'connected'
const END = 9 // to here, only from the app: what the end of standard input says otherwise

const HEADER = 5 // kind and connection number
const MAX_FRAME = 1024 * 1024
const CHUNK = 64 * 1024
// One answer of the protocol is at most 16 MiB (maxTurnFile in protocol.go). A
// peer that lets more than that pile up does not read, and is dropped.
const MAX_UNSENT = 17 * 1024 * 1024
const MAX_CONNECTIONS = 32
const LOOK_AGAIN_MS = 5000
const LINGER_MS = 5000
const EXIT_MS = 1500

let input, output, exit
if (typeof BareKit !== 'undefined') {
  input = output = BareKit.IPC
  exit = () => output.end() // the app sees that and ends the worklet
} else {
  const Pipe = require('bare-pipe')
  input = new Pipe(0)
  output = new Pipe(1)
  exit = () => Bare.exit(0)
}

const conns = new Map() // number -> connection
const unsent = new Map() // number -> bytes waiting for a slow peer
let lastNumber = 0
let discovery = null
let joining = false
let ending = false

let swarm = null // made at the first host or join: before that, no network

function send (kind, number, payload) {
  if (ending) return
  const frame = Buffer.alloc(4 + HEADER + payload.byteLength)
  frame.writeUInt32LE(HEADER + payload.byteLength, 0)
  frame[4] = kind
  frame.writeUInt32LE(number, 5)
  frame.set(payload, 4 + HEADER)
  if (!output.write(frame)) for (const conn of conns.values()) conn.pause()
}

const sendText = (kind, text) => send(kind, 0, Buffer.from(text))
const sendState = () => sendText(STATE, conns.size > 0 ? 'connected' : 'looking')

output.on('drain', () => {
  for (const conn of conns.values()) conn.resume()
})

function onConnection (conn) {
  conn.on('error', () => {}) // 'close' follows
  if (discovery === null) return conn.destroy()

  const number = ++lastNumber
  conns.set(number, conn)
  send(OPENED, number, Buffer.concat([conn.remotePublicKey, conn.handshakeHash]))
  sendState()

  conn.on('data', (data) => {
    for (let i = 0; i < data.byteLength; i += CHUNK) send(DATA, number, data.subarray(i, i + CHUNK))
  })
  conn.on('drain', () => unsent.delete(number))
  conn.on('end', () => conn.end())
  conn.on('close', () => {
    unsent.delete(number)
    if (!conns.delete(number)) return
    send(CLOSED, number, Buffer.alloc(0))
    sendState()
  })
}

// A lookup finds only hosts that are already announced, and Hyperswarm repeats
// it every ten minutes; a player who joins first should not wait that long.
setInterval(() => {
  if (joining && conns.size === 0) discovery.refresh({ client: true, server: false }).catch(() => {})
}, LOOK_AGAIN_MS)

async function leave () {
  const old = discovery
  discovery = null
  joining = false
  for (const conn of conns.values()) conn.destroy()
  if (old !== null) await old.destroy()
}

async function start (topic, server) {
  if (topic.byteLength !== 32) throw new Error('bad topic')
  await leave()
  if (swarm === null) {
    swarm = new Hyperswarm({ maxPeers: MAX_CONNECTIONS })
    swarm.on('connection', onConnection)
  }
  discovery = swarm.join(topic, { server, client: !server })
  joining = !server
  sendState()
}

let work = Promise.resolve() // host, join and leave run one after the other
function queue (fn) {
  work = work.then(fn).catch((err) => sendText(ERROR, String(err.message)))
}

function handle (kind, number, payload) {
  const conn = conns.get(number)
  switch (kind) {
    case HOST: return queue(() => start(payload, true))
    case JOIN: return queue(() => start(payload, false))
    case LEAVE: return queue(leave)
    case END: return end()
    case DATA:
      if (!conn) return // closed in the meantime
      if (conn.write(payload)) return
      // Not drained since the last 'drain'; this counts a little too much.
      unsent.set(number, (unsent.get(number) || 0) + payload.byteLength)
      if (unsent.get(number) > MAX_UNSENT) conn.destroy()
      return
    case CLOSED:
      if (!conn) return
      conn.end() // what is waiting is still sent
      setTimeout(() => conn.destroy(), LINGER_MS)
  }
}

// Frames are cut out of a list of chunks, so that a large one is copied once.
let chunks = []
let size = 0

function take (n) {
  const all = chunks.length === 1 ? chunks[0] : Buffer.concat(chunks)
  chunks = all.byteLength > n ? [all.subarray(n)] : []
  size -= n
  return all.subarray(0, n)
}

let want = 0 // length of the frame that is arriving, 0 while its length is awaited
input.on('data', (data) => {
  chunks.push(data)
  size += data.byteLength
  while (size >= (want || 4)) {
    if (want === 0) {
      want = take(4).readUInt32LE(0)
      if (want < HEADER || want > MAX_FRAME) return end()
      continue
    }
    const frame = take(want)
    want = 0
    // A copy: the connection keeps the payload until it is sent.
    handle(frame[0], frame.readUInt32LE(1), Buffer.from(frame.subarray(HEADER)))
  }
})

// The system closes the pipes however the parent ended (quit, crash, kill), so
// this is the one signal that always arrives. Leaving the swarm properly takes
// the topic back out of the public table, but must not keep the process alive.
function end () {
  if (ending) return
  ending = true
  if (swarm === null) return exit()
  setTimeout(exit, EXIT_MS)
  swarm.destroy().then(exit, exit)
}

// Only on a phone or TV, when the app has been in the background for a while.
// Hyperswarm closes its connections and announces the topic again afterwards.
Bare.on('suspend', () => queue(() => swarm?.suspend()))
Bare.on('resume', () => queue(() => swarm?.resume()))

function onHostGone (cb) {
  input.on('end', cb)
  input.on('error', cb)
  output.on('error', cb)
}

onHostGone(end)
