'use strict';

// Parse incomplete editor buffers without running a compiler. Keep block
// boundaries so completion can use a policy's scope across line breaks.
const types = ['String', 'Boolean', 'Integer', 'DateTime', 'Decimal'];
const ordered = ['<', '<=', '>', '>='];
const comparisons = ['==', '!=', ...ordered];
const name = /^[A-Za-z0-9_-]+$/;
const fields = /^(principal|resource|context)\./;
const identifiers = /[A-Za-z0-9_.-]+/g;

function analyzeBlocks(source) {
  const issues = [];
  function issue(token, message) {
    if (!token || issues.length >= 100) return;
    const { line, start, end } = token;
    issues.push({ line, start, end, message });
  }

  const root = { words: [] };
  const blocks = [];
  let scope = root;
  const lines = source.split('\n');
  for (const [line, text] of lines.entries()) {
    for (const part of text.matchAll(/\/\/.*|[A-Za-z0-9_-]+|==|!=|>=|<=|\S/g)) {
      const value = part[0];
      if (value.startsWith('//')) break;
      const token = { value, line, start: part.index, end: part.index + value.length };
      const words = scope.words;
      if (value === '{') {
        const last = words.at(-1);
        const named = (scope === root || scope.kind === 'schema') &&
          ['schema', 'principal', 'resource', 'actions', 'role', 'policy'].includes(words.at(-2)?.value);
        const kind = named ? words.at(-2).value : last?.value;
        words.splice(named ? -2 : -1);
        scope = { parent: scope, kind, id: named ? last?.value : undefined,
          token: last, words: [], open: token };
        blocks.push(scope);
      } else if (value === '}') {
        if (scope === root) issue(token, 'Unexpected closing brace.');
        else {
          scope.close = token;
          scope = scope.parent;
        }
      } else {
        words.push(token);
      }
    }
  }
  for (; scope !== root; scope = scope.parent) issue(scope.open, 'Missing closing brace.');

  const principals = new Map(), resources = new Map(), roles = new Map(), policies = new Map();
  const context = new Map();
  const add = (map, token, value, kind) => {
    if (!token) return;
    if (map.has(token.value)) issue(token, 'Duplicate ' + kind + '.');
    else map.set(token.value, value);
  };
  for (const block of blocks) {
    const { kind, id, token, words } = block;
    if (kind === 'role') add(roles, token, block, 'role');
    if (kind === 'policy') {
      add(policies, token, block, 'policy');
      if (/^(perm|role)_/.test(id)) issue(token, 'Reserved policy prefix.');
    }
    if (!['principal', 'resource', 'context'].includes(kind)) continue;
    if (kind !== 'context') {
      if (principals.has(id) || resources.has(id)) issue(token, 'Duplicate entity type.');
      block.fields = new Map();
      block.actions = new Set();
      block.relations = new Map();
      (kind === 'principal' ? principals : resources).set(id, block);
    }
    for (let i = 0; i + 2 < words.length; i += 3) {
      const field = words[i], type = words[i + 2];
      if (words[i + 1].value !== ':') {
        issue(words[i + 1], 'Expected a colon before the field type.');
        break;
      }
      if (!types.includes(type.value)) issue(type, 'Unknown field type.');
      if (field.value === '__role') issue(field, 'Reserved field.');
      add(block.fields || context, field, type.value, 'field');
    }
  }

  const targets = [];
  for (const block of blocks) {
    const { kind, parent, words, id, token } = block;
    if (kind === 'actions') {
      const owner = resources.get(id);
      if (!owner) issue(token, 'Unknown resource.');
      else {
        if (owner.declared) issue(token, 'Duplicate actions block.');
        owner.declared = true;
        const seen = new Set();
        for (const action of words) {
          if (seen.has(action.value)) issue(action, 'Duplicate action.');
          seen.add(action.value);
          owner.actions.add(action.value);
        }
      }
    }
    if (parent.kind !== 'resource') continue;
    if (kind === 'computed') {
      for (const entry of words) add(parent.relations, entry, [], 'relation');
    }
    if (!['relations', 'permissions'].includes(kind)) continue;
    for (let i = 0; i < words.length;) {
      const entry = words[i++];
      const refs = [];
      add(parent.relations, entry, refs, 'relation');
      if (kind === 'permissions') parent.actions.add(entry.value);
      if (words[i++]?.value !== ':') break;
      while (i < words.length) {
        const subject = words[i++];
        let member;
        if (words[i]?.value === '.') {
          i++;
          member = words[i++];
        }
        if (!member) refs.push(subject.value);
        targets.push({ kind, parent, subject, member });
        if (words[i + 1]?.value === ':' || words[i]?.value !== (kind === 'relations' ? '|' : 'or')) break;
        i++;
      }
    }
  }
  for (const { kind, parent, subject, member } of targets) {
    const key = subject.value;
    if (kind === 'relations') {
      if (!principals.has(key) && !resources.has(key)) issue(subject, 'Unknown subject type.');
      else if (member && !resources.get(key)?.relations.has(member.value)) issue(member, 'Unknown userset relation.');
    } else {
      const links = parent.relations.get(key);
      if (!links) issue(subject, 'Unknown relation or permission.');
      else if (member && (!links.length || links.some(type => !resources.get(type)?.relations.has(member.value))))
        issue(member, 'Unknown relation on parent.');
    }
  }
  // Check inheritance iteratively so a long chain cannot exhaust the stack.
  const visited = new Set();
  for (const role of roles.values()) {
    let owner = role;
    const chain = new Set();
    while (owner && !visited.has(owner)) {
      if (chain.has(owner)) {
        issue(owner.words[1], 'Cyclic role inheritance.');
        break;
      }
      chain.add(owner);
      owner = owner.words[0]?.value === 'inherits' ? roles.get(owner.words[1]?.value) : undefined;
    }
    for (const item of chain) visited.add(item);
  }

  const actionNames = new Set();
  for (const owner of resources.values()) for (const a of owner.actions) actionNames.add(a);
  for (const block of blocks) {
    const { kind, parent, words } = block;
    if (kind === 'role' && words[0]?.value === 'inherits' && words[1] && !roles.has(words[1].value))
      issue(words[1], 'Unknown inherited role.');
    if (kind === 'permissions' && parent.kind === 'role') {
      let owner;
      for (let i = 0; i < words.length; i++) {
        const token = words[i];
        if (words[i + 1]?.value === ':') {
          owner = resources.get(token.value);
          if (!owner) issue(token, 'Unknown resource.');
        } else if (owner && name.test(token.value) && !owner.actions.has(token.value)) issue(token, 'Unknown action.');
      }
    }
    if (kind === 'policy') {
      const [, principal, , action, , resource] = words;
      const p = principals.get(principal?.value);
      const r = resources.get(resource?.value);
      if (principal && principal.value !== '*' && !p) issue(principal, 'Unknown principal.');
      if (resource && resource.value !== '*' && !r) issue(resource, 'Unknown resource.');
      if (action && action.value !== '*' && !(r?.actions || actionNames).has(action.value)) issue(action, 'Unknown action.');
      block.principal = p;
      block.resource = r;
    }
    if (kind !== 'when' || parent.kind !== 'policy') continue;
    for (let i = 0; i < words.length; i++) {
      if (!['principal', 'resource', 'context'].includes(words[i].value) || words[i + 1]?.value !== '.') continue;
      const side = words[i].value;
      const field = words[i + 2];
      if (!field) continue;
      if (side === 'resource' && words[i - 1]?.value === 'in') {
        if (parent.resource && !parent.resource.relations.has(field.value)) issue(field, 'Unknown relation.');
        continue;
      }
      const table = side === 'context' ? context : parent[side]?.fields;
      const type = table?.get(field.value);
      if (table && !type) issue(field, 'Unknown field.');
      if (!type) continue;
      const op = words[i + 3];
      if (ordered.includes(op?.value) && !['Decimal', 'Integer', 'DateTime'].includes(type))
        issue(op, 'Ordering requires Decimal, Integer or DateTime.');
      if ((!op || ['and', 'or'].includes(op.value)) && type !== 'Boolean' && !comparisons.includes(words[i - 1]?.value))
        issue(field, 'A bare condition requires Boolean.');
      if (comparisons.includes(op?.value) && words[i + 5]?.value === '.') {
        const right = words[i + 4]?.value;
        const other = (right === 'context' ? context : parent[right]?.fields)?.get(words[i + 6]?.value);
        if (other && other !== type) issue(words[i + 6], 'Incompatible field types.');
      }
    }
  }
  return { issues, blocks, principals, resources, actionNames, roles, context, lines };
}

function blockSuggestions(model, line, cursor, row) {
  if (line.slice(0, cursor).includes('//')) return [];
  row ??= model.lines.lastIndexOf(line);
  const before = token => token.line < row || (token.line === row && token.end <= cursor);
  const active = model.blocks.findLast(b => before(b.open) && (!b.close || !before(b.close)));
  const word = [...line.matchAll(identifiers)].find(m => m.index <= cursor && cursor <= m.index + m[0].length);
  const start = word?.index ?? cursor, end = start + (word?.[0].length || 0);
  const options = (values, kind) => [...values].map(label => ({ label, kind, start, end }));
  if (!active) return options(['schema', 'policy', 'role'], 'declaration');
  const { kind, parent, words } = active;
  const preceding = words.filter(t => t.line < row || (t.line === row && t.end <= start));
  const last = preceding.at(-1)?.value;
  const { principals, resources, roles, actionNames, context } = model;
  if (kind === 'policy') {
    if (last === 'permit' || last === 'forbid') return options(principals.keys(), 'principal');
    if (last === 'to') return options(active.resource?.actions || actionNames, 'action');
    if (last === 'on') return options([...resources.keys()].filter(id =>
      words[3]?.value === '*' || resources.get(id).actions.has(words[3]?.value)), 'resource');
  }
  if (kind === 'role' && last === 'inherits') return options([...roles.keys()].filter(id => id !== active.id), 'role');
  if (kind === 'permissions' && parent.kind === 'role') {
    if (last === '[' || last === ',') {
      const colon = preceding.findLastIndex(t => t.value === ':');
      return options(resources.get(preceding[colon - 1]?.value)?.actions || [], 'action');
    }
    return options(resources.keys(), 'resource');
  }
  if (kind === 'permissions' && parent.kind === 'resource' && [':', 'or'].includes(last)) {
    const link = word?.[0].split('.')[0];
    const owners = parent.relations.get(link);
    if (word?.[0].includes('.') && owners?.length) {
      const targets = [...(resources.get(owners[0])?.relations.keys() || [])]
        .filter(key => owners.every(owner => resources.get(owner)?.relations.has(key)));
      return options(targets.map(key => link + '.' + key), 'relation');
    }
    return options(parent.relations.keys(), 'relation');
  }
  if (kind === 'relations' && [':', '|'].includes(last)) {
    const owner = word?.[0].split('.')[0];
    if (word?.[0].includes('.') && resources.has(owner))
      return options([...resources.get(owner).relations.keys()].map(rel => owner + '.' + rel), 'userset');
    return options([...principals.keys(), ...resources.keys()], 'subject');
  }
  if (kind === 'schema' && last === 'actions') return options(resources.keys(), 'resource');
  if (['context', 'principal', 'resource'].includes(kind) && last === ':') return options(types, 'type');
  if (kind !== 'when' || parent.kind !== 'policy') return [];
  const qualify = (prefix, table) => [...(table?.keys() || [])].map(key => prefix + '.' + key);
  if (last === 'in' && preceding.at(-2)?.value === 'principal')
    return options(qualify('resource', parent.resource?.relations), 'relation');
  const groups = { principal: parent.principal?.fields, resource: parent.resource?.fields, context };
  let expected;
  if (comparisons.includes(last)) {
    const owner = preceding.at(-4)?.value;
    expected = groups[owner]?.get(preceding.at(-2)?.value);
  }
  return options(Object.entries(groups).flatMap(([prefix, table]) =>
    qualify(prefix, table).filter(label => !expected || table.get(label.split('.')[1]) === expected)), 'field');
}

module.exports = { analyzeBlocks, blockSuggestions };
