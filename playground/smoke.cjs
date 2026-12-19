// Exercise the packaged engine and preset handlers without a network or GUI.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const html = fs.readFileSync('build/playground.html', 'utf8');
const elements = {};
for (const [, id] of html.matchAll(/ id="(\w+)"/g)) elements[id] = {dataset:{},replaceChildren(){},append(){}};
globalThis.window = globalThis;
globalThis.crypto ??= require('node:crypto').webcrypto;
globalThis.document = {
    createElement:()=>({append(){},setAttribute(){}}),
    getElementById: id => elements[id],
    addEventListener: () => {}
};
for (const [, src] of html.matchAll(/<script>([^]*?)<\/script>/g)) vm.runInThisContext(src);

function select(id,value) {
    elements[id].value=String(value);
    elements[id].onchange();
}
function verify(expected) {
    assert.equal(elements.status.textContent,expected,elements.detail.textContent);
}
function exercise() {
    verify('Allow');
    assert.match(elements.detail.textContent,/principal in resource.approver/);
    const cases={
        billing:['Allow','Deny','Deny','Allow','Allow','Allow','Allow','Deny'],
        documents:['Allow','Deny','Allow','Deny'],
        typed:['Allow','Deny','Deny']
    };
    for(const [name,results] of Object.entries(cases)) {
        select('example',name);
        const tuples=elements.tuples.value;
        results.forEach((result,i)=>{select('preset',i);verify(result)});
        select('format','json');
        assert.equal(JSON.parse(elements.policy.value).version,name==='typed'?'2':'3');
        assert.equal(elements.tuplePanel.hidden,true);
        results.forEach((result,i)=>{select('preset',i);verify(result)});
        select('format','text');
        assert.equal(elements.tuplePanel.hidden,false);
        assert.equal(elements.tuples.value.trim(),tuples.trim());
        if(name!=='typed') assert.match(elements.policy.value,/\n\s+principal /);
        results.forEach((result,i)=>{select('preset',i);verify(result)});
    }
    select('example','billing');
    elements.reset.onclick();
    elements.policy.value = 'bad';
    evaluate();
    verify('Invalid input');
    select('format','json');
    verify('Conversion failed');
    assert.equal(elements.format.value,'text');
    select('example','documents');
    select('example','billing');
    assert.equal(elements.policy.value,'bad');
    elements.reset.onclick();
    verify('Allow');
    console.log('Offline WASM presets passed for blocks, typed text and JSON v2/v3');
}

const timeout=setTimeout(()=>assert.fail('Engine loading failed: '+elements.status.textContent),15000);
const ready=setInterval(()=>{
    if(!window.relgate)return;
    clearTimeout(timeout);
    clearInterval(ready);
    exercise();
},25);
