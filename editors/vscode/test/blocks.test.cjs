'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const { spawnSync } = require('node:child_process');
const { analyze, suggestions } = require('../schema');
const { format } = require('../formatter');

const root = path.resolve(__dirname, '../../..');
const cli = path.join(root, 'build/bin/relgate');
const fixture = name => fs.readFileSync(path.join(root, 'examples', name + '.rg'), 'utf8');
const billing = fixture('billing');
const documents = fixture('documents');

function check(source, valid) {
  const cmd = spawnSync(cli, ['validate', '-policy', '-'], { input: source, encoding: 'utf8' });
  assert.ifError(cmd.error);
  assert.equal(cmd.status, valid ? 0 : 2, cmd.stderr);
  assert.equal(analyze(source).issues.length === 0, valid);
}

function complete(source, match, offset) {
  const model = analyze(source);
  const row = model.lines.findIndex(line => line.includes(match));
  assert(row !== -1, match);
  const line = model.lines[row];
  const items = suggestions(model, line, line.indexOf(match) + offset, row);
  return items.map(x => x.label);
}

test('block references and field types match compiler diagnostics', () => {
  check(billing, true);
  check(documents, true);
  for (const [before, after] of [
    ['principal Employee', 'principal ServiceAccount'],
    ['department: String', 'department: Typo'],
    ['inherits FinanceAnalyst', 'inherits Missing'],
    ['inherits FinanceAnalyst', 'inherits FinanceManager'],
    ['policy ApproveInvoice', 'policy role_ApproveInvoice'],
    ['Invoice: [read]', 'Invoice: [process]'],
    ['to approve', 'to process'],
    ['resource.approver', 'resource.unknown'],
    ['principal.department ==', 'principal.department >='],
    ['principal.department ==', 'principal.suspended =='],
    ['context.mfa', 'context.mff'],
    ['principal.suspended', 'principal.department']
  ]) check(billing.replace(before, after), false);
  check(documents.replace('Group.member', 'Group.unknown'), false);
  check(documents.replace('parent.read', 'parent.unknown'), false);
});

test('completions follow policy and role scopes across line breaks', () => {
  assert.deepEqual(complete(billing, 'to approve', 4), ['read', 'approve']);
  assert.deepEqual(complete(billing, 'to process', 4), ['read', 'process']);
  assert.deepEqual(complete(billing, 'Payment: [read]', 10), ['read', 'process']);
  assert.deepEqual(complete(billing, 'inherits FinanceAnalyst', 9), ['FinanceAnalyst']);
  assert.deepEqual(complete(billing, 'principal in resource.approver', 22), ['resource.approver', 'resource.viewer']);
  assert.deepEqual(complete(billing, '== resource.department', 12).sort(), ['principal.department', 'principal.role', 'resource.department']);
  assert.deepEqual(complete(documents, 'to * on', 3), ['edit', 'read']);
  assert.deepEqual(complete(documents, 'parent.read', 7), ['parent.viewer', 'parent.read']);
  assert.deepEqual(complete(documents, 'Group.member', 6), ['Group.member']);
  assert.deepEqual(complete(billing, '// Read', 6), []);
});

test('block snippets expand to a valid combined policy', () => {
  const snippets = require('../snippets.json');
  const body = ['Block schema', 'Block role', 'Block policy'].map(key => {
    const defaults = {};
    return snippets[key].body.join('\n')
      .replace(/\$\{(\d+):([^}]+)\}/g, (_, i, value) => (defaults[i] = value))
      .replace(/\$\{\d+\|([^,]+),[^}]+\}/g, '$1')
      .replace(/\$\{(\d+)\}/g, (_, i) => defaults[i]);
  }).join('\n');
  check(body, true);
});

test('formatting invokes only an explicit CLI path on standard input', async () => {
  assert.throws(() => format('relgate', billing), /absolute/);
  const source = 'schema Billing {principal User {} resource Invoice {} actions Invoice { read }}';
  const formatted = await format(cli, source);
  assert.match(formatted, /\n/);
  assert.equal(await format(cli, formatted), formatted);
  check(formatted, true);
});

test('language server frames UTF-8 messages and clears stale diagnostics', () => {
  const uri = 'untitled:example.rg';
  const source = '// Cuota máxima\n' + billing.replace('to approve', 'to aproove');
  const line = source.split('\n').findIndex(s => s.includes('aproove'));
  const position = { line, character: source.split('\n')[line].indexOf('aproove') + 1 };
  const textDocument = { uri };
  const requests = [
    { id: 1, method: 'initialize', params: {} },
    { method: 'textDocument/didOpen', params: { textDocument: { uri, version: 1, text: source } } },
    { id: 2, method: 'textDocument/completion', params: { textDocument, position } },
    { method: 'textDocument/didChange', params: { textDocument: { uri, version: 2 }, contentChanges: [{ text: billing }] } },
    { method: 'textDocument/didClose', params: { textDocument } },
    { id: 3, method: 'textDocument/completion', params: { textDocument, position } },
    { id: 4, method: 'shutdown' }, { method: 'exit' }
  ];
  const input = requests.map(message => {
    const body = JSON.stringify({ jsonrpc: '2.0', ...message });
    return 'Content-Length: ' + Buffer.byteLength(body) + '\r\n\r\n' + body;
  }).join('');
  const cmd = spawnSync(process.execPath, [path.join(__dirname, '../server.js')], { input, timeout: 5000 });
  assert.ifError(cmd.error);
  assert.equal(cmd.status, 0, cmd.stderr.toString());
  const messages = [];
  let output = cmd.stdout;
  while (output.length) {
    const split = output.indexOf('\r\n\r\n');
    const size = Number(output.toString('ascii', 0, split).split(':')[1]);
    messages.push(JSON.parse(output.toString('utf8', split + 4, split + 4 + size)));
    output = output.subarray(split + 4 + size);
  }
  assert.equal(messages[0].result.capabilities.documentFormattingProvider, false);
  assert.equal(messages[1].params.diagnostics[0].range.start.line, line);
  assert.deepEqual(messages[2].result.map(item => item.label), ['read', 'approve']);
  assert.equal(messages[2].result[1].textEdit.range.end.character, position.character + 6);
  assert.deepEqual(messages[3].params.diagnostics, []);
  assert.deepEqual(messages[4].params.diagnostics, []);
  assert.deepEqual(messages[5].result, []);
  assert.equal(messages[6].result, null);
});

test('permission names can match an operator', () => {
  check('schema Names { principal User {} resource Doc { relations { owner: User } permissions { read: owner or: owner } } }', true);
});
