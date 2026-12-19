'use strict';

const vscode = require('vscode');
const assert = require('node:assert/strict');

async function waitFor(check) {
  for (let i = 0; i < 100; i++) {
    if (check()) return;
    await new Promise(resolve => setTimeout(resolve, 50));
  }
  assert.fail('Timed out waiting for Relgate diagnostics to update');
}

exports.run = async () => {
  const file = vscode.Uri.parse('untitled:example.rg');
  const doc = await vscode.workspace.openTextDocument(file);
  assert.equal(doc.languageId, 'relgate');
  const editor = await vscode.window.showTextDocument(doc);
  assert(await editor.edit(edit => edit.insert(new vscode.Position(0, 0), 'schema user doc edit read\npermit x reed doc')));
  const errors = () => vscode.languages.getDiagnostics(doc.uri);
  await waitFor(() => errors().some(issue =>
    issue.message === 'Unknown action.' && doc.getText(issue.range) === 'reed'));
  const list = await vscode.commands.executeCommand('vscode.executeCompletionItemProvider',
    doc.uri, new vscode.Position(1, 9));
  assert(list.items.some(item => item.label === 'read' && item.detail === 'Relgate action'));
  assert(await editor.edit(edit => edit.replace(new vscode.Range(1, 9, 1, 13), 'read')));
  await waitFor(() => errors().length === 0);
  const source = 'schema Billing { principal User {} resource Doc {} actions Doc { read } }\npolicy Read {\npermit User to reed on Doc\n}';
  assert(await editor.edit(edit => edit.replace(new vscode.Range(new vscode.Position(0, 0), doc.positionAt(doc.getText().length)), source)));
  await waitFor(() => errors().some(issue =>
    issue.message === 'Unknown action.' && doc.getText(issue.range) === 'reed'));
  const actions = await vscode.commands.executeCommand('vscode.executeCompletionItemProvider',
    doc.uri, new vscode.Position(2, 15));
  assert(actions.items.some(item => item.label === 'read' && item.detail === 'Relgate action'));
  assert(await editor.edit(edit => edit.replace(new vscode.Range(2, 15, 2, 19), 'read')));
  await waitFor(() => errors().length === 0);
  console.log('Relgate activation, completion and diagnostic lifecycle passed in both grammars');
};
