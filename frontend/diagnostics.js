// Detached execution evidence. All user data is rendered as text and stays in memory.
// Implements: J-20@1/AC-01, J-20@1/AC-03, J-20@1/AC-05, J-20@1/AC-08, J-20@1/AC-15.
function node(tag, text, className) {
 const el = document.createElement(tag);
 if (text != null) el.textContent = text;
 if (className) el.className = className;
 return el;
}

function button(label, click) {
 const el = node('button',label);
 el.type = 'button';
 el.onclick = click;
 return el;
}

function timestamp(item) {
 return new Date(item.started).toLocaleString() + ' · ' + item.durationMs.toLocaleString(undefined,{maximumFractionDigits:3}) + ' ms';
}

function location(site) {
 return [site.class,site.document,site.block && 'block',site.revision,
  site.line && ('line '+site.line+', column '+site.column),site.selector].filter(Boolean).join(' · ');
}

// Smalltalk columns count Unicode code points. CodeMirror offsets count UTF-16 units.
export function expressionRange(line, frame) {
 const offset = [...line.text].slice(0,frame.column-1).join('').length;
 const text = line.text.slice(offset);
 const token = frame.selector?.match(/^[^:]+:?/u)?.[0];
 const width = token && text.startsWith(token) ? token.length : [...text][0]?.length ?? 0;
 return {anchor:line.from+offset,head:line.from+offset+width};
}

// Expand only the requested branch. No remote lookup or Smalltalk send is involved.
function binding({name,key,value}) {
 const leaf = !key && !value?.children?.length;
 const row = node(leaf?'div':'details',null,'snapshot-binding');
 const title = leaf ? row : node('summary');
 title.append(node('strong',name+' '));
 if (!value) title.append('unavailable');
 else {
  title.append(node('span',(value.class ?? '')+(value.id ? ' #'+value.id : '')));
  if (value.value != null) title.append(' '+value.value);
  if (value.reference && !value.value) title.append(' · reference');
  if (value.truncated) title.append(' · truncated');
 }
 if (!leaf) {
  row.append(title);
  row.ontoggle = ()=>{
   if (!row.open || row.childElementCount>1) return;
   if (key) row.append(binding({name:'key',value:key}));
   for (const child of value.children ?? []) row.append(binding(child));
  };
 }
 return row;
}

function interaction(event,index,inspect) {
 const item = node('details',null,'diagnostic-event');
 const label = event.details?.label;
 const summary = node('summary');
 summary.append(node('strong',[index+1,event.kind,label,event.outcome].filter(Boolean).join(' · ')),
  node('small',timestamp(event)));
 if (event.site) summary.append(node('small',location(event.site)));
 item.append(summary);
 if (event.error) item.append(node('p',event.error,'diagnostic-error'));
 if (event.truncated) item.append(node('p','Some details were truncated.'));
 if (event.kind==='Inspect' && event.details?.value?.class) {
  item.append(button('Open in Inspector',()=>inspect(event)));
 } else {
  item.ontoggle = ()=>{
   if (!item.open || item.querySelector('pre')) return;
   for (const [key,value] of Object.entries(event.details ?? {})) {
    item.append(node('strong',key),node('pre',typeof value==='string'?value:JSON.stringify(value,null,2)));
   }
  };
 }
 return item;
}

// A refresh is guarded against late responses after Clear history or project replacement.
export function diagnostics({api,activate,renderSource,openEditor}) {
 const panels = {};
 let dialog, records = [], selected, frameIndex = 0, observation;
 let generation = 0, version, pending, sourceView;
 const show = name => dialog ? dialog.select(name) : activate(name);

 function choose(record) {
  selected = record;
  frameIndex = 0;
  observation = undefined;
  render();
 }

 function reset() {
  generation++;
  records = [];
  version = pending = undefined;
  dialog?.close();
  choose();
 }

 // A running application only needs full records when its Diagnostics dialog is open.
 function observe(next,application) {
  if (application && !dialog) {
   if (next!==version && (records.length || pending!=null)) reset();
   return;
  }
  return refresh(next);
 }

 async function refresh(next,clear=false) {
  if (!clear && next!==undefined && (next===version || next===pending || pending==='clear')) return;
  pending = clear?'clear':next;
  const ticket = ++generation;
  try {
   const result = await api(clear?'clear-diagnostics':'diagnostics');
   if (ticket!==generation) return;
   if (version===result.version && !clear) return;
   version = result.version;
   const previous = records.at(-1)?.id;
   records = result.records ?? [];
   const latest = records.at(-1);
   const changed = latest && latest.id!==previous;
   if (changed || clear || !records.some(record=>record.id===selected?.id)) {
    choose(latest);
    if (changed && latest.outcome==='failure' && !dialog) activate('diagnostics');
   }
  } catch (error) {
   if (ticket!==generation) return;
   records = [];
   version = undefined;
   choose();
   for (const panel of Object.values(dialog?.panels ?? panels)) panel.prepend(node('p',error.message,'diagnostic-error'));
  } finally {
   if (ticket===generation) pending = undefined;
  }
 }

 function history(container) {
  const toolbar = node('div',null,'diagnostic-toolbar');
  const clear = button('Clear history',()=>refresh(undefined,true));
  clear.disabled = !records.length;
  toolbar.append(node('strong','Session history'),clear);
  container.replaceChildren(toolbar);
  if (!records.length) {
   container.append(node('p','No completed executions in this session.'));
   return;
  }
  const list = node('div',null,'diagnostic-history');
  list.setAttribute('aria-label','Executions');
  for (const record of [...records].reverse()) {
   const option = button(record.origin+' · '+record.outcome,()=>choose(record));
   option.append(node('small',timestamp(record)+(record.truncated?' · truncated':'')));
   option.setAttribute('aria-pressed',String(record===selected));
   list.append(option);
  }
  container.append(list);
  const current = list.querySelector('[aria-pressed=true]');
  if (current) list.scrollTop = current.offsetTop;
  if (!selected) return;
  container.append(button('Diagnostics',()=>show('diagnostics')),node('h3','Interactions'));
  if (!selected.interactions?.length) container.append(node('p','No interactions recorded.'));
  for (const [index,event] of (selected.interactions ?? []).entries()) {
   container.append(interaction(event,index,event=>{
    observation = event;
    inspector((dialog?.panels ?? panels).inspector);
    show('inspector');
   }));
  }
 }

 function inspector(container) {
  container.replaceChildren();
  const frame = selected?.frames?.[frameIndex];
  if (!frame && !observation) return;
  container.append(node('h3',observation ? observation.details.label || 'Inspection' : location(frame)));
  if (observation) container.append(binding({name:'value',value:observation.details.value}));
  else if (!Array.isArray(frame.bindings) || !frame.bindings.length) container.append(node('p','Bindings unavailable.'));
  else for (const entry of frame.bindings) container.append(binding(entry));
 }

 function failure(container) {
  sourceView?.destroy();
  sourceView = undefined;
  container.replaceChildren(button('Interactions',()=>show('interactions')));
  if (!selected) {
   container.append(node('p',dialog?'Select a completed execution in Interactions.':'Select a completed execution in Evaluations.'));
   return;
  }
  container.append(node('h3',selected.origin+' · '+selected.outcome),node('small',timestamp(selected)));
  if (selected.failedAt) container.append(node('small','Failure at '+new Date(selected.failedAt).toLocaleString()));
  if (selected.error) container.append(node('p',selected.error,'diagnostic-error'));
  if (selected.truncated) container.append(node('p','Some evidence was truncated or omitted.'));
  const frames = selected.frames ?? [];
  if (!frames.length) {
   container.append(node('p','No failure frames for this execution.'));
   return;
  }
  const list = node('div',null,'diagnostic-frames');
  for (const [index,frame] of frames.entries()) {
   const row = button((index+1)+' · '+location(frame),()=>{
    frameIndex = index;
    observation = undefined;
    failure(container);
    inspector((dialog?.panels ?? panels).inspector);
   });
   row.setAttribute('aria-pressed',String(index===frameIndex));
   list.append(row);
  }
  container.append(list,button('Inspector',()=>{
   observation = undefined;
   inspector((dialog?.panels ?? panels).inspector);
   show('inspector');
  }));
  list.scrollTop = list.children[frameIndex].offsetTop;
  const frame = frames[frameIndex];
  if (!dialog) container.append(button('Open in Editor',()=>openEditor(frame)));
  if (frame.source) {
   const target = node('div',null,'diagnostic-source');
   container.append(target);
   sourceView = renderSource(target,frame);
  } else container.append(node('p','Executing source unavailable.'));
 }

 function render() {
  const hosts = dialog?.panels ?? panels;
  if (hosts.diagnostics) failure(hosts.diagnostics);
  if (hosts.inspector) inspector(hosts.inspector);
  if (hosts.interactions) history(hosts.interactions);
 }

 function mount(name,host) {
  host.classList.add('diagnostic-content');
  panels[name] = host;
  render();
  return ()=>{
   delete panels[name];
   if (name==='diagnostics') {sourceView?.destroy();sourceView=undefined;}
  };
 }

 function open(onClose) {
  if (dialog) return;
  const modal = node('dialog',null,'app-dialog');
  modal.id = 'application-diagnostics';
  modal.setAttribute('aria-label','Execution diagnostics');
  const bar = node('div',null,'interaction-titlebar');
  const close = button('×',()=>modal.close());
  close.setAttribute('aria-label','Close diagnostics');
  bar.append(node('h2','Execution diagnostics'),close);
  const tabs = node('div');
  tabs.setAttribute('role','tablist');
  modal.append(bar,tabs);
  const hosts = {};
  const select = name=>{
   for (const tab of tabs.children) {
    const active = name===tab.dataset.name;
    tab.setAttribute('aria-selected',String(active));
    tab.tabIndex = active ? 0 : -1;
    hosts[tab.dataset.name].hidden = !active;
   }
   sourceView?.requestMeasure();
  };
  for (const title of ['Diagnostics','Inspector','Interactions']) {
   const name = title.toLowerCase();
   const tab = button(title,()=>select(name));
   tab.dataset.name = name;
   tab.setAttribute('role','tab');
   tab.onkeydown = event=>{
    const names = Object.keys(hosts);
    const index = names.indexOf(name);
    const next = {ArrowLeft:index-1,ArrowRight:index+1,Home:0,End:names.length-1}[event.key];
    if (!Number.isInteger(next)) return;
    event.preventDefault();
    const target = tabs.children[(next+names.length)%names.length];
    target.click();
    target.focus();
   };
   tabs.append(tab);
   const panel = node('section',null,'diagnostic-content');
   panel.setAttribute('role','tabpanel');
   panel.setAttribute('aria-label',title);
   hosts[name] = panel;
   modal.append(panel);
  }
  // Release underlying copies, so clearing from the modal clears every view.
  sourceView?.destroy();
  sourceView = undefined;
  for (const host of Object.values(panels)) host.replaceChildren();
  dialog = {panels:hosts,select,close:()=>modal.close()};
  modal.onclose = ()=>{
   generation++;
   pending = undefined;
   modal.remove();
   sourceView?.destroy();
   sourceView = undefined;
   dialog = undefined;
   render();
   onClose();
  };
  document.body.append(modal);
  select('diagnostics');
  modal.showModal();
  choose(records.at(-1));
  void refresh();
 }

 return {reset,observe,mount,open};
}
