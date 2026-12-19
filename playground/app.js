const el=id=>document.getElementById(id);
function table(){
 const rows=el('rows');
 rows.replaceChildren();
 el('tuples').value.split('\n').forEach((line,i)=>{
  if(!line.trim()||line.trim().startsWith('//'))return;
  const tr=document.createElement('tr');
  const words=line.trim().split(/\s+/);
  if(words.length>3)return;
  ['Subject','Relation','Object'].forEach((name,j)=>{
   const td=document.createElement('td'),input=document.createElement('input');
   input.value=words[j]||'';
   input.setAttribute('aria-label',name+' on line '+(i+1));
   input.oninput=()=>{
    words[j]=input.value;
    const lines=el('tuples').value.split('\n');
    lines[i]=words.join(' ');
    el('tuples').value=lines.join('\n');
   };
   td.append(input);tr.append(td);
  });
  const td=document.createElement('td'),remove=document.createElement('button');
  remove.textContent='Remove';
  remove.onclick=()=>{
   const lines=el('tuples').value.split('\n');
   lines.splice(i,1);
   el('tuples').value=lines.join('\n');
   el('tuples').dispatchEvent(new Event('input',{bubbles:true}));
  };
  td.append(remove);tr.append(td);rows.append(tr);
 });
}
el('add').onclick=()=>{
 el('tuples').value=el('tuples').value.trimEnd()+'\n? ? ?';
 el('tuples').dispatchEvent(new Event('input',{bubbles:true}));
 el('rows').lastChild.querySelector('input').focus();
};
function option(select,text,value){
 const node=document.createElement('option');
 node.textContent=text;
 node.value=value;
 select.append(node);
}
function outline(){
 const jump=el('jump'), source=el('policy').value;
 jump.replaceChildren();
 option(jump,'Jump to…','');
 jump.hidden=true;
 if(el('format').value==='json')return;
 const blocks=/^[ \t]*(schema|policy|role|principal|resource|actions)\s+([\w-]+)\s*\{/gm;
 for(const match of source.matchAll(blocks)){
  option(jump,match[1]+' '+match[2],String(match.index));
  jump.hidden=false;
 }
}
el('jump').onchange=()=>{
 const jump=el('jump'), source=el('policy');
 if(jump.value==='')return;
 const start=Number(jump.value);
 source.focus();
 source.setSelectionRange(start,start);
 source.scrollTop=(source.value.slice(0,start).split('\n').length-1)*parseFloat(getComputedStyle(source).lineHeight);
 jump.value='';
};
function refresh(){
 outline();
 const source=el('policy'), pre=el('highlight');
 pre.replaceChildren();
 let relation=false;
 for(const word of source.value.split(/(\/\/[^\n]*|\s+|[{}\[\]:,|])/)){
  if(!word)continue;
  const span=document.createElement('span');
  span.textContent=word;
  if(word.trim()){
   span.className=word.startsWith('//')?'comment':relation?'rel':
    /^(permit|forbid|when|and|or|derive|from|rel|in|notin|schema|field|relation|computed|tenant|limit|prepare|principal|resource|actions|context|relations|permissions|policy|role|inherits|to|on)$/.test(word)?'kw':
    /^(principal|context|resource)\./.test(word)?'field':/^(true|false|String|Integer|DateTime|Decimal|Boolean|-?\d+(?:\.\d+)?)$/.test(word)?'lit':'';
   relation=word==='rel';
  }
  pre.append(span);
 }
 pre.append('\n');
 source.onscroll=()=>{pre.scrollTop=source.scrollTop;pre.scrollLeft=source.scrollLeft};
 source.onscroll();
 const graph=el('graph');
 graph.replaceChildren();
 graph.className='';
 for(const line of el('tuples').value.split('\n')){
  const w=line.trim().split(/\s+/);
  if(w.length!==3||w[0].startsWith('//'))continue;
  const edge=document.createElement('div');
  edge.className='edge';
  w.forEach((value,i)=>{
   const node=document.createElement(i===1?'span':'b');
   node.textContent=value;
   edge.append(node);
  });
  graph.append(edge);
 }
}
el('theme').onclick=()=>{
 const dark=document.documentElement.dataset.theme!=='dark';
 document.documentElement.dataset.theme=dark?'dark':'light';
 el('theme').setAttribute('aria-pressed',String(dark));
};
el('replay').onclick=()=>{refresh();void el('graph').offsetWidth;el('graph').className='play'};
function convert(format){
 const result=window.convertSnapshot(format,el('policy').value,el('tuples').value);
 if(result.error)throw Error(result.error);
 return result;
}
function setMode(mode){
 el('format').value=mode;
 el('tuplePanel').hidden=mode==='json';
}
el('format').onchange=()=>{
 const mode=el('format').value;
 try{
  const result=convert(mode);
  el('policy').value=result.policy;
  el('tuples').value=result.tuples;
  setMode(mode);table();refresh();evaluate();
 }catch(e){
  setMode(mode==='json'?'text':'json');
  el('status').textContent='Conversion failed';el('status').dataset.ok='error';el('detail').textContent=e.message;
 }
};
function testLabels(source){
 const labels=new Map();
 const text=source.replace(/\/\/[^\n]*/g,'');
 for(const match of text.matchAll(/\bpolicy\s+([\w-]+)\s*\{[^{}]*?\bwhen\s*\{([^{}]*)\}/g)){
  labels.set(match[1],match[2].trim().split(/\s+(?:and|or)\s+/).map(s=>s.replace(/\s+/g,' ')));
 }
 if(!/\bschema\s+[\w-]+\s*\{/.test(text)){
  for(const line of text.split('\n')){
   const words=line.trim().split(/\s+/);
   if(words[0]!=='permit'&&words[0]!=='forbid')continue;
   const tests=[];
   for(let i=5;i<words.length;){
    const len=words[i]==='rel'?2:3;
    tests.push(words.slice(i,i+len).join(' '));
    i+=len+1;
   }
   labels.set(words[1],tests);
  }
 }
 return labels;
}
function evaluate(){
 if (!window.relgate) return;
 try{
  const attrs=Object.create(null);
  for(const line of el('attrs').value.split('\n').filter(Boolean)){
   const k=line.indexOf('='), name=line.slice(0,k);
   if(k<1||Object.hasOwn(attrs,name))throw Error('Use one unique key=value per line.');
   attrs[name]=line.slice(k+1);
  }
  const source=el('format').value==='json'?convert('text'):{policy:el('policy').value,tuples:el('tuples').value};
  const d=window.relgate(source.policy,source.tuples,...['principal','action','resource'].map(k=>el(k).value),JSON.stringify(attrs));
  if(d.error)throw Error(d.error);
  el('status').textContent=d.Allowed?'Allow':'Deny';
  el('status').dataset.ok=String(d.Allowed);
  const labels=testLabels(source.policy);
  const rows=(d.Rules||[]).map(r=>{
   const tests=labels.get(r.ID)||[];
   return [r.Effect+' '+r.ID+'  ·  '+(r.Matched?'Matched':'No match'),
    ...(r.Conditions||[]).map((pass,i)=>(pass?'  Pass  ':'  Fail  ')+(tests[i]||'Test '+(i+1)))].join('\n');
  });
  el('detail').textContent=[d.Error,...rows].filter(Boolean).join('\n\n')||'No matching scope.';
 }catch(e){el('status').textContent='Invalid input';el('status').dataset.ok='error';el('detail').textContent=e.message}
}
const requests={
 billing:[
  'Invoice approval · Allow','Above limit · Deny','Suspended employee · Deny','Inherited role · Allow',
  'Assigned reader · Allow','Service reader · Allow','Process payment · Allow','Expired payment · Deny'
 ].map((title,i)=>[title,...examples.billing.cases[i]]),
 documents:[
  ['Inherited access · Allow','User:1042','read','Document:plan'],
  ['Explicit block · Deny','User:3010','edit','Document:plan'],
  ['Owner · Allow','User:2087','edit','Document:plan'],
  ['Viewer cannot edit · Deny','User:4110','edit','Document:plan'],
 ],
 typed:['Inherited access · Allow','Explicit block · Deny','Expired document · Deny'].map((title,i)=>[
  title,i===1?'user:2087':'user:1042','read','doc:plan',
  'principal.tenant=acme','resource.tenant=acme','principal.role=owner','context.level=3',
  'context.mfa=true','context.now='+(i===2?200:100),'resource.expires=200'
 ])
};
function loadRequest(){
 const [,principal,action,resource,...attrs]=requests[el('example').value][el('preset').value];
 el('principal').value=principal;
 el('action').value=action;
 el('resource').value=resource;
 el('attrs').value=attrs.join('\n');
 evaluate();
}
// Keep edits in memory when switching examples. Closing the page clears them.
const drafts=new Map();
const fields=['format','policy','tuples','preset','principal','action','resource','attrs'];
let currentExample;
function loadExample(){
 const name=el('example').value;
 currentExample=name;
 const draft=drafts.get(name);
 el('preset').replaceChildren();
 requests[name].forEach(([title],i)=>option(el('preset'),title,String(i)));
 if(draft){
  for(const key of fields)el(key).value=draft[key];
  setMode(draft.format);
 }else{
  setMode('text');
  el('policy').value=examples[name].policy;
  el('tuples').value=examples[name].tuples;
  el('preset').value='0';
 }
 for(const key of ['policy','tuples'])el(key).scrollTop=el(key).scrollLeft=0;
 table();refresh();
 if(draft)evaluate();
 else loadRequest();
}
el('example').onchange=()=>{
 drafts.set(currentExample,Object.fromEntries(fields.map(key=>[key,el(key).value])));
 loadExample();
};
el('preset').onchange=loadRequest;
el('reset').onclick=()=>{drafts.delete(currentExample);loadExample()};
el('check').onclick=evaluate;
document.addEventListener('input',event=>{
 if(event.target.tagName==='SELECT')return;
 if(event.target===el('tuples'))table();
 refresh();
 el('status').textContent='Run to update';
 el('status').removeAttribute('data-ok');
 el('detail').textContent='';
});
el('example').value='billing';
loadExample();
const go=new Go();
WebAssembly.instantiate(Uint8Array.from(atob('@@WASM@@'),c=>c.charCodeAt(0)),go.importObject).then(({instance})=>{
 go.run(instance);el('format').disabled=false;el('check').disabled=false;el('check').textContent='Evaluate request';evaluate()
}).catch(e=>el('status').textContent=e.message);
