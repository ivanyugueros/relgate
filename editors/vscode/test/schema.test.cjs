const assert = require('node:assert/strict');
const { test } = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const { analyze, suggestions } = require('../schema');

const root = path.resolve(__dirname, '../../..');
const fixture = file => fs.readFileSync(path.join(root, 'examples', file), 'utf8');
const policy = fixture('typed.rg');
const typed = analyze(policy);

function verify(source, expected) {
  const result = spawnSync(path.join(root, 'build/bin/relgate'), ['validate', '-policy', '-'],
    { input: source, timeout: 5000, encoding: 'utf8' });
  assert.ifError(result.error);
  assert.equal(result.status, expected ? 0 : 2, result.stderr);
  assert.equal(analyze(source).issues.length === 0, expected);
}

function labels(text, model = typed) {
  return suggestions(model, text, text.length).map(x => x.label);
}

test('published policies match CLI acceptance', () => {
  for (const name of ['models.rg', 'typed.rg', 'combined.rg', 'docs.rg']) verify(fixture(name), true);
  assert.deepEqual(labels('permit read_docs ', analyze(fixture('docs.rg'))), []);
  assert.deepEqual(labels('// permit read_docs '), []);
});

test('each rule suggestion compiles against the same schema', () => {
  const actions = labels('permit x ');
  const relations = labels('forbid x * * when rel ');
  const fields = labels('permit x read doc when rel viewer and ');
  assert.deepEqual(actions, ['read', 'edit']);
  assert.deepEqual(relations, ['parent', 'editor', 'viewer', 'blocked']);
  assert(fields.includes('context.mfa'));
  for (const a of actions) verify(policy + '\npermit x ' + a + ' doc', true);
  for (const r of relations) verify(policy + '\npermit x read doc when rel ' + r, true);
  for (const f of fields) verify(policy + '\npermit x read doc when ' + f + ' == ' + f, true);
  assert.deepEqual(labels('permit x read doc when context.mfa >= '), []);
  assert.deepEqual(labels('permit x read doc when context.now >= '), ['context.now', 'resource.expires']);
  assert.deepEqual(labels('derive doc viewer viewer from '), ['parent']);
  assert.deepEqual(labels('prepare doc:plan '), relations);
});

test('invalid actions, fields, relation targets and declarations agree with CLI', () => {
  for (const [from,to] of [
    ['context.mfa ==', 'context.mfa >'], ['read_docs read', 'read_docs reed'], ['rel viewer', 'rel member'],
    ['context.level >=', 'context.rank >='], ['>= resource.expires', '>= resource.expire'],
    ['>= resource.expires', '>= context.level'], ['viewer from parent', 'viewer from editor'],
    ['viewer from parent', 'editor from parent'], ['doc read edit','doc edit edit'],
    ['relation folder viewer user group#member','relation folder viewer user group#missing']
  ]) verify(policy.replace(from,to), false);
});

test('typed completion replaces a dotted token, including suffix and tabs', () => {
  const line = 'permit x read doc when\tcontext.mfa';
  const cursor = line.indexOf('.m') + 2;
  const item = suggestions(typed,line,cursor).find(x => x.label === 'context.level');
  assert.equal(line.slice(item.start,item.end), 'context.mfa');
  assert.deepEqual(labels('permit x read doc when principal.role in '), []);
  const typo = 'permit x read doc when\tcontext.mff == true';
  const [issue] = analyze(policy.trimEnd() + '\r\n' + typo).issues;
  assert.equal(typo.slice(issue.start,issue.end), 'context.mff');
});
