'use strict';

// JSON-RPC over stdio. Full-text sync keeps the same document model in the
// language server and VS Code, including their UTF-16 position convention.
const { analyze, suggestions } = require('./schema');
const { format } = require('./formatter');
const formatter = process.argv[2] === '--formatter' ? process.argv[3] : undefined;
if (formatter && !require('node:path').isAbsolute(formatter)) throw new Error('Use an absolute CLI path.');
const documents = new Map();
let shuttingDown = false;

function send(payload) {
  const body = JSON.stringify({ jsonrpc: '2.0', ...payload });
  process.stdout.write('Content-Length: ' + Buffer.byteLength(body) + '\r\n\r\n' + body);
}

function range(line, start, end) {
  return { start: { line, character: start }, end: { line, character: end } };
}

function update(doc, source) {
  const { uri, version } = doc;
  documents.delete(uri);
  const diagnostics = [];
  if (typeof source === 'string' && !/\.tuples$/i.test(uri) && source.length <= 512 * 1024) {
    const model = analyze(source);
    documents.set(uri, { source, model, lines: source.split(/\r?\n/) });
    for (const { line, start, end, message } of model.issues) {
      diagnostics.push({ range: range(line, start, end), message, severity: 1, source: 'relgate' });
    }
  }
  send({ method: 'textDocument/publishDiagnostics', params: { uri, version, diagnostics } });
}

function handle({ method, id, params }) {
  const reply = result => send({ id, result });
  const fail = (code, message) => {
    if (id !== undefined) send({ id, error: { code, message } });
  };
  if (method === 'exit') process.exit(shuttingDown ? 0 : 1);
  if (shuttingDown) return fail(-32600, 'Server is shutting down.');
  switch (method) {
    case 'initialize':
      return reply({ capabilities: {
        textDocumentSync: { openClose: true, change: 1 },
        documentFormattingProvider: Boolean(formatter),
        completionProvider: { triggerCharacters: [' ', '.', ':'] }
      } });
    case 'shutdown':
      shuttingDown = true;
      return reply(null);
    case 'textDocument/didOpen':
      return update(params.textDocument, params.textDocument.text);
    case 'textDocument/didChange':
      return update(params.textDocument, params.contentChanges.at(-1)?.text);
    case 'textDocument/didClose':
      return update(params.textDocument);
    case 'textDocument/formatting': {
      const uri = params.textDocument.uri;
      const doc = documents.get(uri);
      if (!formatter || !doc) return reply([]);
      const end = { line: doc.lines.length - 1, character: doc.lines.at(-1).length };
      format(formatter, doc.source).then(newText => {
        if (doc !== documents.get(uri)) return fail(-32801, 'Document changed while formatting.');
        reply(newText === doc.source ? [] : [{ newText, range: { start: { line: 0, character: 0 }, end } }]);
      }, error => fail(-32603, error.message));
      return;
    }
    case 'textDocument/completion': {
      const doc = documents.get(params.textDocument.uri);
      const { line, character } = params.position;
      if (!doc || typeof doc.lines[line] !== 'string') return reply([]);
      return reply(suggestions(doc.model, doc.lines[line], character, line).map(item => ({
        label: item.label, detail: 'Relgate ' + item.kind, kind: 5,
        textEdit: { range: range(line, item.start, item.end), newText: item.label }
      })));
    }
    default:
      return fail(-32601, 'Unsupported method.');
  }
}

// Headers and bodies can arrive fragmented or share a read. Use byte lengths
// so a non-ASCII comment cannot shift the next message boundary.
let buffer = Buffer.alloc(0);
let size = null;
process.stdin.on('data', chunk => {
  buffer = Buffer.concat([buffer, chunk]);
  while (buffer.length) {
    if (size === null) {
      const end = buffer.indexOf('\r\n\r\n');
      if (end < 0 && buffer.length <= 8192) return;
      if (end < 0 || end > 8192) process.exit(1);
      const match = /^Content-Length: *(\d+)$/im.exec(buffer.toString('ascii', 0, end));
      if (!match || Number(match[1]) > 8 * 1024 * 1024) process.exit(1);
      size = Number(match[1]);
      buffer = buffer.subarray(end + 4);
    }
    if (buffer.length < size) return;
    const raw = buffer.toString('utf8', 0, size);
    buffer = buffer.subarray(size);
    size = null;
    let message;
    try {
      message = JSON.parse(raw);
      handle(message);
    } catch {
      send({ id: message?.id ?? null, error: message === undefined
        ? { code: -32700, message: 'Invalid JSON.' }
        : { code: -32602, message: 'Invalid parameters.' } });
    }
  }
});
