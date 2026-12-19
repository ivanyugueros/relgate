'use strict';

const { format } = require('./formatter');
const { analyze, suggestions } = require('./schema');

function activate(context) {
  const vscode = require('vscode');
  const diagnostics = vscode.languages.createDiagnosticCollection('relgate');
  const models = new WeakMap();
  const timers = new Map();
  const supports = doc => doc.languageId === 'relgate' && !/\.tuples$/i.test(doc.fileName);

  function model(doc) {
    const cached = models.get(doc);
    if (cached?.version === doc.version) return cached.value;
    const source = doc.getText();
    // Large generated snapshots belong in the CLI.
    const value = source.length > 512 * 1024 ? { issues: [] } : analyze(source);
    models.set(doc, { version: doc.version, value });
    return value;
  }

  function refresh(doc) {
    if (!supports(doc)) return;
    diagnostics.set(doc.uri, model(doc).issues.map(({ line, start, end, message }) =>
      new vscode.Diagnostic(new vscode.Range(line, start, line, end), message, vscode.DiagnosticSeverity.Error)));
  }

  function clear(doc) {
    clearTimeout(timers.get(doc));
    timers.delete(doc);
  }

  context.subscriptions.push(
    diagnostics,
    vscode.workspace.onDidOpenTextDocument(refresh),
    vscode.workspace.onDidChangeTextDocument(({ document }) => {
      if (!supports(document)) return;
      clear(document);
      timers.set(document, setTimeout(() => {
        timers.delete(document);
        refresh(document);
      }, 150));
    }),
    vscode.workspace.onDidCloseTextDocument(doc => {
      clear(doc);
      models.delete(doc);
      diagnostics.delete(doc.uri);
    }),
    { dispose() { for (const doc of timers.keys()) clear(doc); } },
    vscode.languages.registerDocumentFormattingEditProvider('relgate', {
      async provideDocumentFormattingEdits(doc, options, cancellation) {
        if (!supports(doc) || !vscode.workspace.isTrusted) return [];
        const path = vscode.workspace.getConfiguration('relgate').inspect('formatterPath')?.globalValue;
        if (!path) {
          vscode.window.showInformationMessage('Set relgate.formatterPath in User Settings to an absolute Relgate CLI path.');
          return [];
        }
        const version = doc.version;
        const text = doc.getText();
        const formatted = await format(path, text);
        if (cancellation.isCancellationRequested || version !== doc.version || text === formatted) return [];
        const range = new vscode.Range(new vscode.Position(0, 0), doc.positionAt(text.length));
        return [vscode.TextEdit.replace(range, formatted)];
      }
    }),
    vscode.languages.registerCompletionItemProvider('relgate', {
      provideCompletionItems(doc, pos) {
        if (!supports(doc)) return [];
        const line = doc.lineAt(pos.line).text;
        return suggestions(model(doc), line, pos.character, pos.line).map(({ label, kind, start, end }) => {
          const item = new vscode.CompletionItem(label, vscode.CompletionItemKind.Field);
          item.detail = 'Relgate ' + kind;
          item.range = new vscode.Range(pos.line, start, pos.line, end);
          return item;
        });
      }
    }, ' ', '.', ':')
  );
  for (const doc of vscode.workspace.textDocuments) refresh(doc);
}

module.exports = { activate };
