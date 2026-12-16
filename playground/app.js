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
function refresh(){
 const source=el('policy'), pre=el('highlight');
 pre.replaceChildren();
 let relation=false;
 for(const word of source.value.split(/(\/\/[^\n]*|\s+)/)){
  if(!word)continue;
  const span=document.createElement('span');
  span.textContent=word;
  if(word.trim()){
   span.className=word.startsWith('//')?'comment':relation?'rel':
    /^(permit|forbid|when|and|or|derive|from|rel|in|notin|schema|field|relation|computed|tenant|limit|prepare)$/.test(word)?'kw':
    /^(principal|context|resource)\./.test(word)?'field':/^(true|false|-?\d+)$/.test(word)?'lit':'';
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
  const rows=(d.Rules||[]).map(r=>{
   const words=source.policy.split('\n').map(l=>l.trim().split(/\s+/)).find(w=>w[0]===r.Effect&&w[1]===r.ID)||[];
   const tests=[];
   for(let i=5;i<words.length;){
    const len=words[i]==='rel'?2:3;
    tests.push(words.slice(i,i+len).join(' '));
    i+=len+1;
   }
   return [r.Effect+' '+r.ID+'  ·  '+(r.Matched?'Matched':'No match'),
    ...(r.Conditions||[]).map((pass,i)=>(pass?'  Pass  ':'  Fail  ')+(tests[i]||'Test '+(i+1)))].join('\n');
  });
  el('detail').textContent=[d.Error,...rows].filter(Boolean).join('\n\n')||'No matching scope.';
 }catch(e){el('status').textContent='Invalid input';el('status').dataset.ok='error';el('detail').textContent=e.message}
}
function preset(key){
 el('principal').value=key==='blocked'?'user:2087':'user:1042';
 el('resource').value='doc:plan';el('action').value='read';
 el('attrs').value=['principal.tenant=acme','resource.tenant=acme','principal.role=owner','context.level=3','context.mfa=true','context.now='+(key==='expired'?200:100),'resource.expires=200'].join('\n');
 table();refresh();evaluate();
}
document.querySelectorAll('[data-case]').forEach(b=>b.onclick=()=>preset(b.dataset.case));
el('reset').onclick=()=>{setMode('text');for(const k of ['policy','tuples'])el(k).value=el(k).defaultValue;preset('inherited')};
el('check').onclick=evaluate;
document.addEventListener('input',event=>{if(event.target===el('tuples'))table();refresh();el('status').textContent='Run to update';el('status').removeAttribute('data-ok');el('detail').textContent=''});
preset('inherited');
const go=new Go();
WebAssembly.instantiate(Uint8Array.from(atob('@@WASM@@'),c=>c.charCodeAt(0)),go.importObject).then(({instance})=>{
 go.run(instance);el('format').disabled=false;el('check').disabled=false;el('check').textContent='Evaluate request';evaluate()
}).catch(e=>el('status').textContent=e.message);
