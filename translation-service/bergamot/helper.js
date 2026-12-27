// The Bergamot helper: Mozilla's translation engine, in WebAssembly, run for
// translation-service (docs/translation.md, providers/bergamot.go).
//
// Go starts it with the engine's path, and sends it one request a line on
// its standard input:
//
//   {"id": 1, "models": [{"from": "fr", "to": "en", "files": {"model": "…",
//    "lex": "…", "vocab": "…"}}], "texts": ["…"]}
//
// Two models translate through the first's language into the second's:
// French to English, then English to German. Texts are HTML, as package
// pieces makes them. It answers on a line of its standard output:
//
//   {"id": 1, "texts": ["…"], "rss": 412}     or     {"id": 1, "error": "…"}
//
// rss is the memory it holds, in MB: WebAssembly's memory only grows, so Go
// starts it again past a size. It ends when its input does. It writes
// nothing else on its output; what it has to say goes to its error output.

'use strict'

const fs = require('fs')
const path = require('path')
const readline = require('readline')

const engine = process.argv[2]

// bergamot-translator.js is Mozilla's, made for a browser's worker: it is
// given what it expects, and hands back its loadBergamot.
const glue = fs.readFileSync(path.join(__dirname, 'bergamot-translator.js'), 'utf8')
const loadBergamot = new Function('require', 'process', '__dirname', `${glue}\nreturn loadBergamot`)(
  require, process, __dirname)

// How each file of a model is laid out in the engine's memory.
const ALIGNMENTS = { model: 256, lex: 64, vocab: 64, srcvocab: 64, trgvocab: 64 }

// The engine's settings for a model, as Firefox's.
const CONFIG = {
  'beam-size': '1',
  normalize: '1.0',
  'word-penalty': '0',
  'max-length-break': '128',
  'mini-batch-words': '1024',
  workspace: '128',
  'max-length-factor': '2.0',
  'skip-cost': 'true',
  'cpu-threads': '0',
  quiet: 'true',
  'quiet-translation': 'true',
  'gemm-precision': 'int8shiftAlphaAll',
  alignment: 'soft',
}

function start () {
  return new Promise((resolve, reject) => {
    const module = loadBergamot({
      wasmBinary: fs.readFileSync(engine),
      print: () => {},
      printErr: (line) => process.stderr.write(`${line}\n`),
      onAbort: (why) => reject(new Error(`the engine stopped: ${why}`)),
      onRuntimeInitialized: () => setImmediate(() => resolve(module)),
    })
  })
}

function textConfig (config) {
  return '\n' + Object.entries(config).map(([k, v]) => `            ${k}: ${v}\n`).join('') + '            '
}

// Models loaded, by their files: loading one again takes a tenth of a
// second, and memory each time.
const loaded = new Map()

function model (bergamot, wanted) {
  const key = JSON.stringify(wanted)
  if (loaded.has(key)) return loaded.get(key)

  const aligned = {}
  for (const [kind, file] of Object.entries(wanted.files)) {
    const bytes = fs.readFileSync(file)
    const memory = new bergamot.AlignedMemory(bytes.byteLength, ALIGNMENTS[kind] || 64)
    memory.getByteArrayView().set(bytes)
    aligned[kind] = memory
  }

  const vocabs = new bergamot.AlignedMemoryList()
  if (aligned.vocab) {
    vocabs.push_back(aligned.vocab)
  } else {
    vocabs.push_back(aligned.srcvocab)
    vocabs.push_back(aligned.trgvocab)
  }

  const translationModel = new bergamot.TranslationModel(
    wanted.from, wanted.to, textConfig(CONFIG), aligned.model, aligned.lex || null, vocabs, null)
  loaded.set(key, translationModel)
  return translationModel
}

function translate (bergamot, service, request) {
  const models = request.models.map((wanted) => model(bergamot, wanted))
  const messages = new bergamot.VectorString()
  const options = new bergamot.VectorResponseOptions()
  for (const text of request.texts) {
    messages.push_back(text)
    // HTML, so that the tags package pieces puts in are kept in their
    // places; it needs the alignment.
    options.push_back({ qualityScores: false, alignment: true, html: true })
  }

  const responses = models.length === 1
    ? service.translate(models[0], messages, options)
    : service.translateViaPivoting(models[0], models[1], messages, options)

  const texts = request.texts.map((_, i) => responses.get(i).getTranslatedText())
  messages.delete()
  options.delete()
  if (responses.delete) responses.delete()
  return texts
}

function answer (reply) {
  process.stdout.write(JSON.stringify(reply) + '\n')
}

start().then((bergamot) => {
  const service = new bergamot.BlockingService({ cacheSize: 0 })
  const lines = readline.createInterface({ input: process.stdin })
  lines.on('line', (line) => {
    let request = {}
    try {
      request = JSON.parse(line)
      const texts = translate(bergamot, service, request)
      answer({ id: request.id, texts, rss: Math.round(process.memoryUsage().rss / 1048576) })
    } catch (err) {
      answer({ id: request.id, error: String(err && err.message ? err.message : err) })
    }
  })
  lines.on('close', () => process.exit(0))
  answer({ id: 0, ready: true })
}).catch((err) => {
  process.stderr.write(`${err.message}\n`)
  process.exit(1)
})
