'use strict';

// Reference checks for the current text buffer. Keep compilation and all
// authorization decisions in the native engines.
const { analyzeBlocks, blockSuggestions } = require('./blocks');
const atom = /^[A-Za-z0-9_-]+$/;
const dotted = /^(principal|resource|context)\.[A-Za-z0-9_-]+$/;

const ordered = ['<', '>', '<=', '>='];
const numeric = type => type === 'time' || type === 'int';

function tokens(line) {
  const words = [...line.matchAll(/[^ \t\r]+/g)];
  return words[0]?.[0].startsWith('//') ? [] : words;
}

function analyze(source) {
  if (/^\s*schema\s+[A-Za-z0-9_-]+\s*\{/.test(source.replace(/\/\/[^\n]*/g, ''))) return analyzeBlocks(source);
  const lines = source.split('\n').map(tokens);
  const schema = lines.find(row => row[0]?.[0] === 'schema');
  const issues = [];
  if (!schema || schema.length < 4) return { issues };
  const [, principal, resource] = schema.map(t => t[0]);
  const actions = new Set();
  const fields = new Map([['principal', '@' + principal], ['resource', '@' + resource]]);
  const relations = new Map();

  function report(line, token, message) {
    if (!token || issues.length >= 100) return;
    issues.push({ line, start: token.index, end: token.index + token[0].length, message });
  }

  // Collect every declaration first to support forward userset references.
  lines.forEach((row, i) => {
    const [op, owner, name, ...subjects] = row.map(t => t[0]);
    if (op === 'schema') {
      if (row !== schema) report(i, row[0], 'Only one schema is allowed.');
      for (const token of row.slice(3)) {
        const action = token[0];
        if (!atom.test(action) || actions.has(action)) report(i, token, 'Invalid or duplicate action.');
        actions.add(action);
      }
    } else if (op === 'field' && owner && name) {
      if (!dotted.test(owner) || fields.has(owner)) report(i, row[1], 'Invalid or duplicate field.');
      if (!['int', 'time', 'string', 'bool'].includes(name)) report(i, row[2], 'Expected int, time, string or bool.');
      fields.set(owner, name);
    } else if (['relation', 'computed'].includes(op) && owner && name) {
      if (!relations.has(owner)) relations.set(owner, new Map());
      const set = relations.get(owner);
      if (!atom.test(name) || set.has(name)) report(i, row[2], 'Invalid or duplicate relation.');
      set.set(name, op === 'computed' ? [] : subjects);
    }
  });

  function targets(owner, link) {
    const parents = relations.get(owner)?.get(link);
    if (!parents?.length || parents.some(p => p.includes('#'))) return [];
    return [...(relations.get(parents[0])?.keys() || [])]
      .filter(name => parents.every(p => relations.get(p)?.has(name)));
  }

  const checkRelation = (line, token, owner) => {
    if (token && !relations.get(owner)?.has(token[0])) {
      report(line, token, 'Unknown relation on ' + owner + '.');
    }
  };
  lines.forEach((row, i) => {
    const w = row.map(t => t[0]);
    if (w[0] === 'relation') {
      for (const token of row.slice(3)) {
        const [type, relation] = token[0].split('#');
        if (relation !== undefined && !relations.get(type)?.has(relation))
          report(i, token, 'Unknown userset relation on ' + type + '.');
      }
    } else if (w[0] === 'prepare') {
      checkRelation(i, row[2], resource);
    } else if (w[0] === 'derive') {
      checkRelation(i, row[2], w[1]);
      if (w[4] !== 'from') checkRelation(i, row[3], w[1]);
      else if (w[5]) {
        const parents = relations.get(w[1])?.get(w[5]);
        if (!parents?.length || parents.some(p => p.includes('#')))
          report(i, row[5], 'Expected a direct parent relation on ' + w[1] + '.');
        else if (!parents.every(p => relations.get(p)?.has(w[3])))
          report(i, row[3], 'Target relation must exist on every parent type.');
      }
    } else if (w[0] === 'permit' || w[0] === 'forbid') {
      if (w[2] && w[2] !== '*' && !actions.has(w[2])) report(i, row[2], 'Unknown action.');
      if (w[3] && w[3] !== '*' && w[3] !== resource) report(i, row[3], 'Expected ' + resource + ' or *.');
      for (let j = 5; j < w.length;) {
        if (w[j] === 'rel') {
          checkRelation(i, row[j + 1], resource);
          j += 3;
        } else {
          const left = fields.get(w[j]);
          const right = w[j + 2];
          if (!left) report(i, row[j], 'Unknown field.');
          else if (ordered.includes(w[j + 1]) && !numeric(left))
            report(i, row[j + 1], 'Ordering requires int or time.');
          if (right && !['in', 'notin'].includes(w[j + 1]) &&
              (right.includes('.') || right === 'resource' || right === 'principal')) {
            if (!fields.has(right)) report(i, row[j + 2], 'Unknown field.');
            else if (left && fields.get(right) !== left) report(i, row[j + 2], 'Incompatible field types.');
          }
          j += 4;
        }
      }
    }
  });
  return { issues, actions, resource, fields, relations, targets };
}

function suggestions(model, line, cursor, rowNumber) {
  if (model.blocks) return blockSuggestions(model, line, cursor, rowNumber);
  if (!model.actions || line.trimStart().startsWith('//')) return [];
  const row = tokens(line);
  const active = row.find(t => t.index <= cursor && t.index + t[0].length >= cursor);
  const slot = active ? row.indexOf(active) : row.filter(t => t.index < cursor).length;
  const w = row.map(t => t[0]);
  const { actions, resource, fields, relations, targets } = model;
  const options = (values, kind) => [...values].map(label => ({
    label, kind, start: active?.index ?? cursor, end: active ? active.index + active[0].length : cursor
  }));
  const names = owner => relations.get(owner)?.keys() || [];
  if (w[0] === 'prepare' && slot === 2) return options(names(resource), 'relation');
  if (w[0] === 'derive') {
    if (slot === 2) return options(names(w[1]), 'relation');
    if (slot === 3) return options(w[4] === 'from' && w[5] ? targets(w[1], w[5]) : names(w[1]), 'relation');
    if (slot === 5 && w[4] === 'from')
      return options([...names(w[1])].filter(link => {
        const owners = relations.get(w[1]).get(link);
        return owners.length && owners.every(owner => relations.get(owner)?.has(w[3]));
      }), 'relation');
  }
  if (w[0] !== 'permit' && w[0] !== 'forbid') return [];
  if (slot === 2) return options(actions, 'action');
  if (slot === 3) return options([resource], 'resource');
  if (w[4] !== 'when') return [];
  for (let j = 5; j <= slot;) {
    if (slot === j) return options(fields.keys(), 'field');
    if (w[j] === 'rel') {
      if (slot === j + 1) return options(names(resource), 'relation');
      j += 3;
    } else {
      if (slot === j + 2 && (['==', '!='].includes(w[j + 1]) ||
          (ordered.includes(w[j + 1]) && numeric(fields.get(w[j])))))
        return options([...fields.keys()].filter(f => fields.get(f) === fields.get(w[j])), 'field');
      j += 4;
    }
  }
  return [];
}

module.exports = { analyze, suggestions };
