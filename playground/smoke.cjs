// Exercise the packaged engine and preset handlers without a network or GUI.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const html = fs.readFileSync('build/playground.html', 'utf8');
const elements = {};
for (const [, id] of html.matchAll(/ id="(\w+)"/g)) elements[id] = {dataset:{},replaceChildren(){},append(){}};
for (const [, id, value] of html.matchAll(/<textarea id="(\w+)"[^>]*>([^]*?)<\/textarea>/g))
    elements[id].value = value;
globalThis.window = globalThis;
globalThis.crypto ??= require('node:crypto').webcrypto;
globalThis.document = {
    createElement:()=>({append(){},setAttribute(){}}),
    getElementById: id => elements[id],
    querySelectorAll: () => [],
    addEventListener: () => {}
};
for (const [, src] of html.matchAll(/<script>([^]*?)<\/script>/g)) vm.runInThisContext(src);
setTimeout(() => {
    assert.equal(elements.status.textContent, 'Allow');
    elements.format.value='json';
    elements.format.onchange();
    assert.equal(JSON.parse(elements.policy.value).version,'2');
    assert.equal(elements.status.textContent,'Allow');
    preset('blocked');
    assert.equal(elements.status.textContent, 'Deny');
    elements.format.value='text';
    elements.format.onchange();
    assert.equal(elements.status.textContent,'Deny');
    preset('expired');
    assert.equal(elements.status.textContent, 'Deny');
    elements.policy.value = 'bad';
    evaluate();
    assert.equal(elements.status.textContent, 'Invalid input');
    console.log('Offline WASM presets passed');
}, 1500);
