'use strict';

const { chromium } = require('playwright-core');
const { analyze, suggestions } = require('../schema');
const path = require('node:path');
const assert = require('node:assert/strict');

async function run(browser) {
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  page.setDefaultTimeout(10000);

  // Serve the pinned editor files entirely in memory, without a network service.
  const base = path.dirname(require.resolve('monaco-editor/min/vs/loader.js'));
  await page.route('**/*', route => {
    const { origin, pathname } = new URL(route.request().url());
    if (origin !== 'http://editor.test') return route.abort();
    if (pathname === '/') return route.fulfill({
      contentType: 'text/html',
      body: '<div id="editor" style="width:800px;height:500px"></div><script src="/vs/loader.js"></script>'
    });
    if (!pathname.startsWith('/vs/')) return route.abort();
    return route.fulfill({ path: path.join(base, pathname.slice(4)) });
  });
  await page.goto('http://editor.test/');
  await page.exposeFunction('complete', (source, line, cursor, row) =>
    suggestions(analyze(source), line, cursor, row));
  await page.evaluate(() => {
    window.require.config({ paths: { vs: '/vs' } });
    window.require(['vs/editor/editor.main'], () => {
      monaco.languages.register({ id: 'relgate' });
      monaco.languages.registerCompletionItemProvider('relgate', {
        async provideCompletionItems(doc, { lineNumber, column }) {
          const items = await window.complete(doc.getValue(), doc.getLineContent(lineNumber), column - 1, lineNumber - 1);
          return { suggestions: items.map(({ label, start, end }) => ({
            label, insertText: label, kind: monaco.languages.CompletionItemKind.Field,
            range: new monaco.Range(lineNumber, start + 1, lineNumber, end + 1)
          })) };
        }
      });
      window.policyEditor = monaco.editor.create(document.querySelector('#editor'), {
        language: 'relgate', wordBasedSuggestions: 'off'
      });
    });
  });
  await page.waitForFunction(() => window.policyEditor !== undefined);
  for (const theme of [require('../light.json'), require('../dark.json')]) {
    await page.evaluate(({ type, tokenColors }) => {
      monaco.editor.defineTheme(type, {
        base: type === 'light' ? 'vs' : 'vs-dark', inherit: true, colors: {},
        rules: tokenColors.map(({ scope, settings }) => ({ token: scope, ...settings }))
      });
      monaco.editor.setTheme(type);
      policyEditor.setValue('schema user doc edit read\npermit x ');
      policyEditor.setPosition({ lineNumber: 2, column: 10 });
      policyEditor.focus();
    }, theme);
    await page.keyboard.press('Control+Space');
    await page.locator('.suggest-widget.visible').waitFor();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => policyEditor.getValue().endsWith('permit x read'));
    await page.evaluate(() => {
      policyEditor.setValue('schema Billing { principal User {} resource Doc {} actions Doc { edit read } }\npolicy Read {\npermit User to re on Doc\n}');
      policyEditor.setPosition({ lineNumber: 3, column: 18 });
      policyEditor.focus();
    });
    await page.keyboard.press('Control+Space');
    await page.locator('.suggest-widget.visible').waitFor();
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => policyEditor.getValue().includes('permit User to read on Doc'));
    console.log(theme.name + ' legacy and block keyboard completion passed');
  }
  assert.deepEqual(errors, []);
}

(async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || '/usr/bin/google-chrome' });
  try {
    await run(browser);
  } finally {
    await browser.close();
  }
})();
