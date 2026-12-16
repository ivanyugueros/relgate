(() => {
  const h = React.createElement;
  const X = window.Relgate;
  const get = id => document.getElementById(id);
  const mount = (id, child) => ReactDOM.createRoot(get(id)).render(child);
  mount('brand', h(X.Logo, {height: 40}));
  mount('theme', h(X.Switch, {
    label: 'Night theme',
    onChange: dark => document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  }));

  document.addEventListener('DOMContentLoaded', () => {
    const jump = get('jump');
    for (const section of document.querySelectorAll('#catalog section')) {
      jump.add(new Option(section.id, section.id));
    }
    jump.onchange = () => {
      if (jump.value) location.hash = jump.value;
    };
  });

  // Condition labels follow the simple conjunctions in this fixed example.
  const tests = new Map(fixture.policy.trim().split('\n')
    .filter(line => line.includes(' when '))
    .map(line => [line.split(' ')[1], line.split(' when ')[1].split(' and ')]));

  function Demo() {
    const [reviewer, setReviewer] = React.useState(true);
    const [mfa, setMfa] = React.useState(true);
    const [request, setRequest] = React.useState({principal:'user:1042', action:'read', resource:'doc:plan'});
    const {principal, action, resource} = request;
    const attrs = {'principal.role':reviewer ? 'reviewer' : 'guest', 'context.mfa':String(mfa)};
    const result = window.relgate(fixture.policy, fixture.tuples, principal, action, resource, JSON.stringify(attrs));
    const error = result.error || result.Error;
    const rules = (result.Rules || []).map(rule => ({
      id: rule.ID, effect: rule.Effect, matched: rule.Matched,
      conditions: (rule.Conditions || []).map((pass, i) => ({pass, test: tests.get(rule.ID)[i]}))
    }));
    return h(React.Fragment, null,
      h('div', {className:'row'},
        h(X.Switch, {label:'Reviewer role', checked:reviewer, onChange:setReviewer}),
        h(X.Switch, {label:'MFA verified', checked:mfa, onChange:setMfa})),
      h(X.RequestPanel, {...request, onCheck:setRequest}),
      h('p', null, 'Run a check for user:1042 (inherited viewer), user:2087 (blocked editor) or user:3901 (no grant). Switches update the last submitted request.'),
      h('div', {'aria-live':'polite', id:'answer'}, h(X.RuleTrace, {
        request: [principal,action,resource].join(' '),
        decision: result.Allowed && !error ? 'allow' : 'deny', error, rules
      })),
      h(X.Tabs, {label:'Live snapshot', items:[
        {label:'Policy',content:h(X.PolicyCode,{code:fixture.policy})},
        {label:'Tuples',content:h(X.PolicyCode,{code:fixture.tuples})}
      ]}));
  }

  const go = new Go();
  WebAssembly.instantiate(Uint8Array.from(atob(wasm), c => c.charCodeAt(0)), go.importObject)
    .then(({instance}) => {
      go.run(instance);
      mount('demo', h(Demo));
    }).catch(() => { get('demo').textContent = 'The local engine could not start.'; });
})();
