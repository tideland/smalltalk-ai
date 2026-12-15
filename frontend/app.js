import {createDockview, themeNordSpaced} from 'dockview';
import 'dockview/dist/styles/dockview.css';
import {EditorState} from '@codemirror/state';
import {indentUnit} from '@codemirror/language';
import {EditorView, drawSelection, keymap, lineNumbers} from '@codemirror/view';
import {defaultKeymap, history, historyKeymap, indentWithTab} from '@codemirror/commands';
import './style.css';

const token = location.hash.slice(1);
const message = document.querySelector('#message');
const layoutKey = 'smalltalk-ai.layout.v1';
let state = {}, editor, workspaceEditor, projectContent, activityContent, inspectorContent, protocolContent, methodsContent, suppress = false, latestRun;
let briefEditor, briefDraft, cancellingRun, pendingFileWrite;
let catalog = {}, modelConfiguration, inspectedExecution, inspectedAgent, latestOutcome;
let sourceDefinition, activeMethodIndex=0, activeProtocol, selectedDiagnostic, observedPreview;
let transcriptText = "", modelOutputText = "";
let propertiesContent, allMethodsContent;
let technicalTests = [], technicalResults = [];
let classes = [], selectedBuiltin, builtinProtocol, builtinSelector, builtinReference, classList, methodPath, extraProtocols = [];
const schema = "smalltalk-ai/source-query/v1";
let baseline = {Kind:'query', Identifier:'example', Version:1, Text:''};
let restoredDraft = false;
let bufferStatus;
let documentProject;
let subscriptions = [];
const fields = {};
const report = (text, error = false) => {message.textContent = text; message.dataset.error = String(error);};
const storage = {
 get(key) {try {return localStorage.getItem(key);} catch {report('Browser storage unavailable; drafts and layout will not survive reload.', true);return null;}},
 set(key, value) {try {localStorage.setItem(key, value);} catch {report('Browser storage is full or unavailable; keep this page open to retain edits.', true);}},
	remove(key) {try {localStorage.removeItem(key);} catch {}},
	removePrefix(prefix) {try {for(let i=localStorage.length-1;i>=0;i--){const key=localStorage.key(i);if(key?.startsWith(prefix))localStorage.removeItem(key);}}catch{}}
};
function buffer(includeWorkspace = false) {
	let Text=editor?.state.doc.toString() ?? '';
	if(sourceDefinition){const d=structuredClone(sourceDefinition);if(d.methods?.[activeMethodIndex])d.methods[activeMethodIndex].source=Text;if(includeWorkspace&&workspaceEditor)d.workspace=workspaceEditor.state.doc.toString();Text=JSON.stringify(d);}
	return {Kind:'query', Identifier:fields.identifier?.value ?? 'example', Version:Number(fields.version?.value ?? 1), Text};
}
function dirty() {return JSON.stringify(buffer()) !== JSON.stringify(baseline);}
function workspaceChanged() {
 return Boolean(sourceDefinition && workspaceEditor && workspaceEditor.state.doc.toString() !== sourceDefinition.workspace);
}
function ask({title, text = '', inputs = [], confirmLabel,validate}) {
 const dialog = document.querySelector('#workbench-dialog');
 if (dialog.open) return Promise.resolve(null);
 const form = dialog.querySelector('form');
 dialog.querySelector('h2').textContent = title;
 const description = dialog.querySelector('p');
 description.textContent = text;
 description.hidden = !text;
 const container = dialog.querySelector('.dialog-fields');
 const cancel = form.querySelector('[value="cancel"]');
 const accept = form.querySelector('[value="confirm"]');
 cancel.autofocus = inputs.length === 0;
 container.replaceChildren(...inputs.map(({name,label,value = '',options,required = true,placeholder,type='text'},index)=>{
  const field = document.createElement('label');
  const input = document.createElement(options ? 'select' : 'input');
  if (options) {
   for (const choice of options) {
    const option = document.createElement('option');
    option.value = choice.value ?? choice.Class;
    option.textContent = choice.label ?? (choice.CanSubclass ? choice.Class : choice.Class + ' (sealed)');
    option.disabled = choice.disabled ?? (choice.CanSubclass === false);
    input.append(option);
   }
  }
  field.textContent = label;
  if (!options) {
   input.type=type;
   if(type==='password')input.autocomplete='new-password';
  }
  input.name = name;
  input.value = value;
  input.required = required;
  if (placeholder) input.placeholder = placeholder;
  input.autofocus = index === 0;
  input.addEventListener('keydown',event=>{
   if (options || event.key !== 'Enter' || event.isComposing) return;
   event.preventDefault();
   form.requestSubmit(accept);
  });
  field.append(input);
  return field;
 }));
 const validation = new AbortController();
 if (validate) {
  const alert = document.createElement('p');
  alert.setAttribute('role','alert');
  alert.hidden = true;
  container.append(alert);
  form.addEventListener('submit',async event=>{
   if (event.submitter !== accept) return;
   event.preventDefault();
   if (accept.disabled) return;
   accept.disabled = true;
   const values = Object.fromEntries(new FormData(form));
   const fields = container.querySelectorAll('input');
   for(const input of fields)input.readOnly=true;
   try {
    await validate(values);
    if (!validation.signal.aborted) dialog.close('confirm');
   } catch (error) {
    if (validation.signal.aborted) return;
    alert.textContent = error.message;
    alert.hidden = false;
   } finally {
    for(const input of fields)input.readOnly=false;
    if (!validation.signal.aborted) accept.disabled = false;
   }
  },{signal:validation.signal});
 }
 accept.textContent = confirmLabel;
 dialog.returnValue = 'cancel';
 return new Promise(resolve=>{
  dialog.addEventListener('close',()=>{
   validation.abort();
   accept.disabled = false;
   resolve(dialog.returnValue === 'confirm' ? Object.fromEntries(new FormData(form)) : null);
   container.replaceChildren();
  },{once:true});
  dialog.showModal();
 });
}

async function protect(title) {
 if (!(dirty() || workspaceChanged())) return true;
 return Boolean(await ask({
  title, text:'Discard the current editor drafts? Revisions already added to the project are kept.',
  confirmLabel:'Discard Drafts'
 }));
}
function draftKey() {return 'smalltalk-ai.draft.v1.' + state.ID;}
function revisionDraftKey(kind, revision) {
 return `smalltalk-ai.${kind}-draft.v2.${state.ID}.${encodeURIComponent(JSON.stringify([revision.Kind,revision.Identifier,revision.Version]))}.`;
}
function saveSourceDrafts(revision) {
 if (!sourceDefinition || revision.Kind !== baseline.Kind ||
     revision.Identifier !== baseline.Identifier || revision.Version !== baseline.Version) return;
 let original;
 try {original = JSON.parse(baseline.Text);} catch {return;}
 if (original?.schema !== schema) return;
 const originals = new Map(original.methods.map(method=>[method.selector,method.source]));
 const methods = JSON.parse(revision.Text).methods;
 for (const method of methods) {
  const base = originals.get(method.selector);
  if (base === undefined) continue;
  const key = revisionDraftKey('method',revision) + encodeURIComponent(method.selector);
  if (method.source === base) storage.remove(key);
  else storage.set(key,JSON.stringify({base,text:method.source}));
 }
 const key = revisionDraftKey('workspace',revision);
 const text = workspaceEditor?.state.doc.toString() ?? original.workspace;
 if (text === original.workspace) storage.remove(key);
 else storage.set(key,JSON.stringify({base:original.workspace,text}));
}
function recoverSourceDraft(kind, revision, base, selector = '') {
 const key = revisionDraftKey(kind,revision) + encodeURIComponent(selector);
 try {
  const saved = JSON.parse(storage.get(key));
  return saved?.base === base && typeof saved.text === 'string' ? saved.text : base;
 } catch {
  storage.remove(key);
  return base;
 }
}
function recoverWorkspaceDraft(revision, base) {
 const result = recoverSourceDraft('workspace',revision,base);
 if (result !== base) return result;
 const legacyKey = `smalltalk-ai.workspace-draft.v1.${state.ID}.${encodeURIComponent(revision.Kind)}.${encodeURIComponent(revision.Identifier)}.${revision.Version}`;
 try {
  const saved = JSON.parse(storage.get(legacyKey));
  if (saved?.kind === revision.Kind && saved.identifier === revision.Identifier &&
      saved.version === revision.Version && saved.baseline === base && typeof saved.text === 'string') {
   storage.remove(legacyKey);
   return saved.text;
  }
 } catch {
  storage.remove(legacyKey);
 }
 return base;
}
function changed() {
 if (suppress) return;
	if(sourceDefinition&&editor&&sourceDefinition.methods?.[activeMethodIndex])sourceDefinition.methods[activeMethodIndex].source=editor.state.doc.toString();
 if (sourceDefinition && fields.className) {
  sourceDefinition.class = fields.className.value;
  sourceDefinition.superclass = fields.superclass.value;
  const shared = fields.classVariables.value.trim().split(/\s+/u).filter(Boolean);
  if (shared.length) sourceDefinition.classVariables = shared;
  else delete sourceDefinition.classVariables;
  sourceDefinition.slots = fields.slots.value.split(/[\s,]+/u).filter(Boolean);
 }
	if(bufferStatus)bufferStatus.textContent = dirty() ? 'Unstaged edits' : sourceDefinition ? 'Class staged' : 'No unstaged edits';
	renderNavigation();
 if (state.ID && (documentProject === undefined || documentProject === state.ID)) {
  const revision = buffer();
  storage.set(draftKey(), JSON.stringify({buffer:revision,baseline,extraProtocols,activeMethodIndex,
   workspace:sourceDefinition ? workspaceEditor?.state.doc.toString() : undefined}));
  saveSourceDrafts(revision);
 }
}
function setBuffer(value, base = value, persist = true, draft = {}) {
 selectedBuiltin = undefined;
 showBriefEditor(false);
 suppress = true;
 fields.identifier.value = value.Identifier;fields.version.value = value.Version;
	let workspace='';sourceDefinition=null;activeMethodIndex=0;activeProtocol=undefined;extraProtocols=[];
	try{const d=JSON.parse(value.Text);if(d.schema===schema){sourceDefinition=d;workspace=d.workspace??'';}}catch{}
 if (sourceDefinition) {
  if (state.ID && base === value) {
   for (const method of sourceDefinition.methods) {
    method.source = recoverSourceDraft('method',value,method.source,method.selector);
   }
   workspace = recoverWorkspaceDraft(value,workspace);
  } else if (typeof draft.workspace === 'string') {
   workspace = draft.workspace;
  } else if (state.ID) {
   workspace = recoverWorkspaceDraft(value,workspace);
  }
  activeMethodIndex = Math.max(0,sourceDefinition.methods.findIndex(method=>method.selector==='run'));
  if (Number.isInteger(draft.activeMethodIndex) && sourceDefinition.methods[draft.activeMethodIndex]) {
   activeMethodIndex = draft.activeMethodIndex;
  }
 }
 const method = sourceDefinition?.methods[activeMethodIndex];
 activeProtocol = method?.protocol;
 const sourceText = sourceDefinition ? (method?.source ?? '') : value.Text;
	// Intentional document replacement after load/discard; routine updates never enter here.
	editor.setState(makeState(sourceText));
	if(fields.className){fields.className.value=sourceDefinition?.class??'';fields.superclass.value=sourceDefinition?.superclass??'';fields.classVariables.value=(sourceDefinition?.classVariables??[]).join(' ');fields.slots.value=(sourceDefinition?.slots??[]).join(' ');}
	if(workspaceEditor)workspaceEditor.setState(makeState(workspace));
 baseline = sourceDefinition && base.Text === value.Text
  ? {...base, Text:JSON.stringify({...JSON.parse(value.Text), slots: sourceDefinition.slots ?? []})} : base;
 suppress = false;if(persist)changed();
}
function makeState(doc, readOnly = false, onChange = changed) {
 const extensions = [EditorState.tabSize.of(4),indentUnit.of('    '),lineNumbers(),drawSelection(),EditorView.lineWrapping];
 if (readOnly) {
  extensions.push(EditorState.readOnly.of(true),EditorView.editable.of(false),EditorView.contentAttributes.of({'aria-label':'Built-in method reference',tabindex:'0'}));
 } else {
  extensions.push(history(),keymap.of([indentWithTab,...defaultKeymap,...historyKeymap]),
   EditorView.updateListener.of(update=>{if(update.docChanged)onChange();}));
 }
 return EditorState.create({doc,extensions});
}
function selectMethod(index, force = false) {
 showBriefEditor(false);
 dock.getPanel('editor').api.setActive();
 if (force || index !== activeMethodIndex) {
  activeMethodIndex = index;
  const method = sourceDefinition.methods[index];
  editor.setState(makeState(method.source));
  changed();
 }
 editor.focus();
}
async function loadClass(item) {
 const ProjectID = state.ID;
 const sameRevision = fields.identifier.value === item.Identifier &&
  fields.version.valueAsNumber === item.Version && documentProject === ProjectID;
 if (!sameRevision && (dirty() || workspaceChanged() || extraProtocols.length) && !await ask({
  title:'Switch class?', text:'The current draft is kept in this browser for its revision.',
  confirmLabel:'Switch Class'
 })) return;
 if (ProjectID !== state.ID) return;
 const revision = await api('read',{ProjectID,Revision:{Kind:'query',Identifier:item.Identifier,Version:item.Version}});
 if (ProjectID !== state.ID) return;
 const matchesBaseline = baseline.Kind === revision.Kind && baseline.Identifier === revision.Identifier &&
  baseline.Version === revision.Version && baseline.Text === normalizedDefinition(revision.Text);
 if (!sameRevision || !matchesBaseline) {
  const prior = buffer();
  if (documentProject === ProjectID && (dirty() || workspaceChanged() || extraProtocols.length)) {
   storage.set(revisionDraftKey('definition',prior), JSON.stringify({
    buffer:prior, baseline, workspace:sourceDefinition ? workspaceEditor.state.doc.toString() : undefined,
    activeMethodIndex, activeProtocol, extraProtocols
   }));
  }
  documentProject = ProjectID;
  loadDefinitionDraft(revision);
 } else {
  selectedBuiltin = undefined;
  showBriefEditor(false);
  renderNavigation();
 }
 dock.getPanel('browser').api.setActive();
 dock.getPanel('editor').api.setActive();
}

function normalizedDefinition(text) {
 try {
  const definition = JSON.parse(text);
  if (definition?.schema === schema) return JSON.stringify({...definition, slots:definition.slots ?? []});
 } catch {}
 return text;
}

function loadDefinitionDraft(revision) {
 const key = revisionDraftKey('definition',revision);
 let draft;
 try {draft = JSON.parse(storage.get(key));} catch {}
 storage.remove(key);
 if (draft?.baseline?.Text === normalizedDefinition(revision.Text) && typeof draft.buffer?.Text === 'string') {
  setBuffer(draft.buffer,draft.baseline,false,draft);
  extraProtocols = Array.isArray(draft.extraProtocols) ? draft.extraProtocols : [];
  activeProtocol = draft.activeProtocol ?? activeProtocol;
  changed();
 } else {
  setBuffer(revision);
 }
}
async function newClass() {
 if (!state.ID || state.Borrowed) throw Error('Open an available project first.');
 if (!await protect('Create class?')) return;
 const candidate = selectedBuiltin ?? sourceDefinition?.class;
 const defaultSuperclass = classes.some(item=>item.Class===candidate && item.CanSubclass)
  ? candidate : 'Object';
 const options = [...classes].sort((a,b)=>a.Class.localeCompare(b.Class));
 const result = await ask({
  title:'New Class', confirmLabel:'Create Class',
  inputs:[
   {name:'name',label:'Class name'},
   {name:'superclass',label:'Superclass',value:defaultSuperclass,options},
  ]
 });
 if (!result) return;
 const name = result.name.trim();
 const superclass = result.superclass.trim();

 if (!/^[\p{L}_][\p{L}\p{N}_]*$/u.test(name) || name === 'Object' || classes.some(item=>item.Class===name)) {
  throw Error('Choose a unique Smalltalk class name.');
 }
 if (!classes.some(item=>item.Class===superclass && item.CanSubclass)) throw Error('Choose an eligible superclass.');
 const used = new Set((catalog.Queries ?? []).map(item=>item.Identifier));
 let identifier = `class.${name}`;
 for (let suffix = 2; used.has(identifier); suffix++) identifier = `class.${name}.${suffix}`;
 await logDraft("created class draft",name);
 const definition = {schema,class:name,superclass,slots:[],methods:[],workspace:`${name} new`};
 documentProject = state.ID;
 setBuffer({Kind:'query',Identifier:identifier,Version:1,Text:JSON.stringify(definition)},baseline);
 dock.getPanel('editor').api.setActive();
}
async function newProtocol() {
 if (!sourceDefinition) throw Error('Select or create a class first.');
 const result = await ask({title:'New Protocol',confirmLabel:'Create Protocol',
  inputs:[{name:'protocol',label:'Protocol name'}]});
 const protocol = result?.protocol.trim();
 if (!protocol) return;
 if (!extraProtocols.includes(protocol) && !sourceDefinition.methods.some(method=>method.protocol===protocol)) {
  await logDraft('created protocol draft',`${sourceDefinition.class} › ${protocol}`);
  extraProtocols.push(protocol);
 }
 activeProtocol = protocol;
 changed();
}
function selectorFromHeader(header) {
 const parts = header.trim().split(/\s+/);
 const identifier = /^[\p{L}_][\p{L}\p{Nd}_]*$/u;
 if (parts.length === 1 && identifier.test(parts[0])) return parts[0];
 if (parts.length === 2 && parts[0] === '+' && identifier.test(parts[1])) return '+';
 if (parts.length % 2 !== 0) return '';
 return parts.every((part,index)=>index%2
  ? identifier.test(part)
  : part.endsWith(':') && identifier.test(part.slice(0,-1)))
  ? parts.filter((_,index)=>index%2===0).join('') : '';
}
async function newMethod() {
 if (!sourceDefinition || !activeProtocol) throw Error('Select or create a protocol first.');
 const result = await ask({title:'New Method',confirmLabel:'Create Method',
  inputs:[{name:'header',label:'Method header'}]});
 const header = result?.header.trim();
 if (!header) return;
 const selector = selectorFromHeader(header);
 if (!selector) throw Error('Enter a Smalltalk method header, such as new or review: input.');
 if (sourceDefinition.methods.some(method=>method.selector===selector)) throw Error('A method with this selector already exists.');
 await logDraft("created method draft",`${sourceDefinition.class} › ${selector}`);
 sourceDefinition.methods.push({protocol:activeProtocol,selector,source:`${header}\n    ^ self`});
 selectMethod(sourceDefinition.methods.length-1, true);
 changed();
}
function logDraft(kind, name) {
 return api('draft-event',{Revision:{Kind:kind},Name:name});
}
async function deleteClass() {
 if (!sourceDefinition) return;
 const name = sourceDefinition.class;
 const item = classes.find(entry=>entry.Class===name);
 if (!await ask({
  title:`Delete ${name}?`,
  text:item ? 'The current draft will be discarded. Save Project to keep the deletion. Older revisions remain available.'
   : 'The new class and all its edits will be discarded.',
  confirmLabel:'Delete Class'
 })) return;
 if (item) await api('delete-class',{Revision:{Identifier:item.Identifier,Version:item.Version}});
 else await logDraft('deleted class draft',name);
 storage.remove(revisionDraftKey('definition',buffer()));
 storage.removePrefix(revisionDraftKey('method',buffer()));
 storage.removePrefix(revisionDraftKey('workspace',buffer()));
 setBuffer({Kind:'query',Identifier:'example',Version:1,Text:''});
 report(item ? `${name} deletion staged. Save Project to keep it.` : `${name} draft discarded.`);
}
async function deleteProtocol() {
 if (!sourceDefinition || !activeProtocol) return;
 const protocol = activeProtocol;
 const removed = sourceDefinition.methods.filter(method=>method.protocol===protocol);
 if (!await ask({title:`Delete protocol ${protocol}?`,text:`This also removes its ${removed.length} method(s) from the draft.`,confirmLabel:'Delete Protocol'})) return;
 await logDraft('deleted protocol draft',`${sourceDefinition.class} › ${protocol}`);
 for (const method of removed) await logDraft('deleted method draft',`${sourceDefinition.class} › ${method.selector}`);
 extraProtocols = extraProtocols.filter(name=>name!==protocol);
 replaceMethods(sourceDefinition.methods.filter(method=>method.protocol!==protocol));
}
async function deleteMethod() {
 const method = sourceDefinition?.methods[activeMethodIndex];
 if (!method || method.protocol!==activeProtocol || !await ask({title:`Delete method ${method.selector} from the draft?`,confirmLabel:'Delete Method'})) return;
 await logDraft('deleted method draft',`${sourceDefinition.class} › ${method.selector}`);
 if (!extraProtocols.includes(method.protocol)) extraProtocols.push(method.protocol);
 replaceMethods(sourceDefinition.methods.filter(item=>item!==method));
}
function replaceMethods(methods) {
 sourceDefinition.methods = methods;
 activeMethodIndex = methods.findIndex(method=>method.protocol===activeProtocol);
 if (activeMethodIndex===-1) activeMethodIndex = 0;
 const method = methods[activeMethodIndex];
 editor.setState(makeState(method?.source ?? ''));
 changed();
 report('Draft updated. Stage class changes, then Save Project to keep them.');
}
const browserReferences = new Map([
 ['reference:ClassDefinition',{Class:'Class Definition',Description:'Class definitions are staged source definitions in the project.'}],
 ['reference:Brief',{Class:'Brief',Description:'Briefs are versioned project data. Use the Briefs service to create or update them.'}],
]);
function selectedClassReference() {
 return browserReferences.get(selectedBuiltin) ?? classes.find(item=>item.Class===selectedBuiltin && item.Builtin);
}
function renderBuiltinReference() {
 const entries = selectedClassReference()?.Methods ?? [];
 if (builtinReference) builtinReference.dom.closest('.editor-panel').classList.toggle('show-builtin-reference', !!selectedBuiltin);
 if (!selectedBuiltin) return;
 showBriefEditor(false);
 const protocols = [...new Set(entries.map(entry => entry.Protocol))].sort((a,b)=>a.localeCompare(b));
 if (!protocols.includes(builtinProtocol)) builtinProtocol = protocols[0];
 const methods = entries.filter(entry => entry.Protocol === builtinProtocol).sort((a,b)=>a.Selector.localeCompare(b.Selector));
 if (!methods.some(entry => entry.Selector === builtinSelector)) builtinSelector = methods[0]?.Selector;
 protocolContent?.replaceChildren(...protocols.map(protocol => navigationButton(
  protocol, protocol === builtinProtocol, () => {builtinProtocol = protocol; renderBuiltinReference();}
 )));
 methodsContent?.replaceChildren(...methods.map(method => navigationButton(
  method.Selector, method.Selector === builtinSelector, () => {
   builtinSelector = method.Selector;
   renderBuiltinReference();
   dock.getPanel('editor').api.setActive();
  }
 )));
 const method = methods.find(entry => entry.Selector === builtinSelector);
 if (builtinReference) {
  const text = method
   ? `${method.Header}\n    " ${method.Description}\n    Implemented internally by the runtime (${method.Owner}). "`
   : selectedClassReference()?.Description ?? 'No runtime methods.';
  if (builtinReference.state.doc.toString() !== text) builtinReference.setState(makeState(text,true));
  builtinReference.requestMeasure();
 }
}
const branchExpansion = new Map();
const collapseTreeItem = new WeakMap();

function treeItem(row, label, key, children, initiallyExpanded) {
 const item = document.createElement('li');
 const heading = document.createElement('div');
 heading.className = 'tree-heading';
 item.append(heading);
 if (children.length) {
  const branch = document.createElement('ul');
  branch.append(...children);
  const toggle = document.createElement('button');
  toggle.type = 'button';
  toggle.className = 'tree-toggle';
  toggle.dataset.treeKey = key;
  function updateExpansion() {
   const expanded = branchExpansion.get(key) ?? initiallyExpanded;
   branch.hidden = !expanded;
   toggle.textContent = expanded ? '▾' : '▸';
   toggle.setAttribute('aria-expanded', String(expanded));
   toggle.setAttribute('aria-label', `${expanded ? 'Collapse' : 'Expand'} ${label}`);
  }
  function setExpanded(expanded) {
   branchExpansion.set(key, expanded);
   if (!expanded) {
    for (const child of children) collapseTreeItem.get(child)?.();
   }
   updateExpansion();
  }
  collapseTreeItem.set(item, () => setExpanded(false));
  toggle.onclick = () => setExpanded(branch.hidden);
  updateExpansion();
  heading.append(toggle);
  item.append(branch);
 }
 heading.append(row);
 return item;
}

function projectList(label, entries) {
 const section = document.createElement('section');
 const header = document.createElement('div');
 header.className = 'list-heading';
 const heading = document.createElement('h2');
 heading.textContent = label;
 const list = document.createElement('ul');
 list.setAttribute('aria-label', label);
 list.tabIndex = 0;
 list.className = 'navigation-list';
 list.append(...entries);
 if (!entries.length) {
  const empty = document.createElement('li');
  empty.textContent = 'None';
  list.append(empty);
 }
 header.append(heading);
 section.append(header,list);
 return section;
}

function projectLeaf(key, label, selected, operation) {
 const projectID = state.ID;
 const row = navigationButton(label, Boolean(selected), () => action(() => {
  if (state.ID === projectID) return operation();
 }));
 row.dataset.treeKey = JSON.stringify([projectID,...key]);
 const item = document.createElement('li');
 item.append(row);
 return item;
}

function renderProjectTree() {
 const tree = projectContent?.querySelector('#tree');
 if (!tree) return;
 const signature = JSON.stringify([state.ID,catalog,classes,latestRun?.ID,latestRun?.State,latestRun?.SubmittedAt,
  documentProject,fields.identifier?.value,fields.version?.value,
  inspectedAgent?.Identifier,inspectedAgent?.Version,inspectedExecution?.Name,inspectedExecution?.current]);
 if (tree.dataset.signature === signature) return;
 tree.dataset.signature = signature;
 const focusKey = tree.contains(document.activeElement) ? document.activeElement.dataset.treeKey : undefined;
 const definitions = classes.filter(item=>!item.Builtin)
  .sort((a,b)=>a.Class.localeCompare(b.Class));
 const names = new Set(definitions.map(item=>item.Class));
 const visited = new Set();
 function classBranch(item, depth) {
  visited.add(item.Class);
  const leaf = projectLeaf(['query',item.Identifier],item.Class,
   documentProject === state.ID && fields.identifier?.value === item.Identifier &&
   fields.version?.valueAsNumber === item.Version,()=>loadClass(item));
  const children = definitions.filter(child=>child.Superclass===item.Class && !visited.has(child.Class))
   .map(child=>classBranch(child,depth+1));
  return treeItem(leaf.firstElementChild,item.Class,JSON.stringify(['project-class',state.ID,item.Class]),children,depth===0);
 }
 const queries = definitions.filter(item=>!names.has(item.Superclass)).map(item=>classBranch(item,0));
 for (const item of definitions) if (!visited.has(item.Class)) queries.push(classBranch(item,0));
 const agents = (catalog.Agents ?? []).map(ref => projectLeaf(['agent',ref.Identifier], ref.Identifier,
  inspectedAgent?.Identifier === ref.Identifier && inspectedAgent?.Version === ref.Version,
  () => inspectAgent(ref)));
 const latestBriefs = new Map((catalog.Briefs ?? []).map(ref=>[ref.Identifier,ref]));
 const briefs = [...latestBriefs.values()].map(ref=>projectLeaf(['brief',ref.Identifier],ref.Identifier,
  briefDraft?.Identifier === ref.Identifier,()=>openBrief(ref)));
 briefs.push(projectLeaf(['brief-new'],'New Brief…',false,()=>openBrief()));
 const executions = (catalog.Saved ?? []).map(name => projectLeaf(['saved',name], `Saved · ${Object.hasOwn(catalog.Labels ?? {},name) ? catalog.Labels[name] : name}`,
  inspectedExecution?.Name === name, () => inspectSavedExecution(name)));
 if (latestRun) executions.unshift(projectLeaf(['current'], `Run ${latestRun.ID} (${latestRun.State})`, inspectedExecution?.current,
  () => showExecution({current:true})));
 if (state.ID) {
  tree.replaceChildren(projectList('Class Definitions',queries),projectList('Executors',agents),projectList('Briefs',briefs),projectList('Executions',executions));
 } else {
  tree.textContent = 'No project open';
 }
 if (focusKey) [...tree.querySelectorAll('button')].find(button => button.dataset.treeKey === focusKey)?.focus();
}

async function inspectAgent(ref) {
 const ProjectID = state.ID;
 const revision = await api('read',{ProjectID,Revision:{Kind:'agent',...ref}});
 if (ProjectID !== state.ID) return;
 inspectedAgent = revision;
 renderInspector();
 renderProjectTree();
 dock.getPanel('inspector').api.setActive();
}

async function inspectSavedExecution(Name) {
 const ProjectID = state.ID;
 const saved = await api('saved-execution',{ProjectID,Name});
 if (ProjectID === state.ID) showExecution(saved);
}

function showBriefEditor(visible) {
 if (visible && selectedBuiltin) {
  selectedBuiltin = undefined;
  renderNavigation();
 }
 const panel = briefEditor?.dom.closest('.editor-panel');
 panel?.classList.toggle('show-brief-editor',visible);
 if (visible && panel) {
  panel.querySelector('#brief-editor-title').textContent = briefDraft.Identifier || 'New Brief';
  dock.getPanel('editor').api.setActive();
  briefEditor.requestMeasure();
 }
}

function briefChanged() {
 return Boolean(briefDraft && (briefDraft.Text !== briefEditor.state.doc.toString() ||
  briefDraft.Identifier !== projectContent.querySelector('#brief-name').value.trim()));
}

async function openBrief(ref) {
 if (state.Borrowed) throw Error('Finish the current run before editing Briefs.');
 if (briefChanged() &&
     !await ask({title:'Discard the Brief draft?',confirmLabel:'Discard Draft'})) return;
 briefMergeBase = undefined;
 briefDraft = ref ? await api('read',{Revision:{Kind:'brief',...ref}})
  : {Kind:'brief',Identifier:'',Version:0,Text:''};
 projectContent.querySelector('#brief-name').value = briefDraft.Identifier;
 projectContent.querySelector('#brief-name').readOnly = Boolean(ref);
 briefEditor.setState(makeState(briefDraft.Text,false,()=>{}));
 const history = projectContent.querySelector('#brief-history');
 history.replaceChildren(...(catalog.Briefs ?? []).filter(item=>item.Identifier === briefDraft.Identifier)
  .map(item=>new Option('Revision '+item.Version,item.Version)));
 history.value = String(briefDraft.Version);
 history.hidden = !ref;
 selectProjectView('brief');
 showBriefEditor(true);
 renderRunStatus();
 renderBriefOptions();
 await refreshBriefLearning();
}

let briefMergeBase;

async function discardBriefDraft() {
 return !briefChanged() || Boolean(await ask({title:'Discard the Brief draft?',confirmLabel:'Discard Draft'}));
}

async function importBrief() {
 if (!await discardBriefDraft()) return;
 const files = await api('brief-files');
 if (!files.length) throw Error('There are no JSON files in briefs/.');
 const selected = await ask({
  title:'Import Brief', confirmLabel:'Preview',
  inputs:[{name:'File',label:'JSON file',value:files[0],options:files.map(value=>({value,label:value}))}],
 });
 if (!selected) return;
 const {File} = selected;
 const preview = await api('preview-brief',{File});
 const identity = await api('brief-identity',{Name:preview.Title});
 const text = `${preview.Title} · ${preview.Count} revision(s) · Learn ${preview.Learn ? 'on' : 'off'}`;
 const confirmed = await ask({
  title:identity.ID ? 'A Brief with this title already exists' : 'Stage imported Brief?',
  text, confirmLabel:identity.ID ? 'Continue' : 'Import Brief',
  inputs:identity.ID ? [{name:'mode',label:'Import action',value:'rename',
   options:[{value:'overwrite',label:'Overwrite'},{value:'rename',label:'Import as…'}]}] : [],
 });
 if (!confirmed) return;
 let Name = preview.Title;
 let Expected = identity.ID;
 if (confirmed.mode === 'rename') {
  const alternate = await ask({title:'Import Brief as…',confirmLabel:'Import Brief',inputs:[{name:'title',label:'New title'}]});
  if (!alternate) return;
  Name = alternate.title.trim();
  Expected = '';
 }
 await api('import-brief',{File,Name,Expected,Digest:preview.Digest});
 briefDraft = briefMergeBase = undefined;
 await refresh();
 await openBrief((catalog.Briefs ?? []).findLast(ref=>ref.Identifier===Name));
 report(`Staged ${Name}. Save Project to keep the import.`);
}

async function exportBrief() {
 const Name = projectContent.querySelector('#brief-select').value;
 if (!Name) throw Error('Select a Brief to export.');
 const fields = await ask({
  title:`Export ${Name}`,confirmLabel:'Export Brief',
  inputs:[{name:'File',label:'JSON filename',value:`${Name.replace(/[^\p{L}\p{N}_-]/gu,'-')}.json`}],
 });
 if (!fields) return;
 await api('export-brief',{Name,File:fields.File.trim()});
 report(`Exported ${Name} to briefs/.`);
}

async function deleteBrief() {
 const Name = projectContent.querySelector('#brief-select').value;
 if (!Name) throw Error('Select a Brief to delete.');
 const {ID} = await api('brief-identity',{Name});
 if (!ID || !await ask({title:`Delete ${Name}?`,text:'Save Project makes the removal durable. Saved executions keep their original history.',confirmLabel:'Delete Brief'})) return;
 await api('delete-brief',{Name,Expected:ID});
 briefDraft = briefMergeBase = undefined;
 projectContent.querySelector('#brief-name').value = '';
 projectContent.querySelector('#brief-history').replaceChildren();
 showBriefEditor(false);
 await refresh();
 report(`Staged deletion of ${Name}. Save Project to keep it.`);
}

async function mergeBrief() {
 if (!await discardBriefDraft()) return;
 const Name = projectContent.querySelector('#brief-select').value;
 if (!Name) throw Error('Select the newer Brief as the merge destination.');
 const sources = [...new Set((catalog.Briefs ?? []).map(ref=>ref.Identifier))].filter(name=>name!==Name);
 if (!sources.length) throw Error('Create or import a second Brief to merge.');
 const source = await ask({
  title:`Merge guidance into ${Name}`, confirmLabel:'Ask Model',
  inputs:[{name:'Source',label:'Older Brief',value:sources[0],options:sources.map(value=>({value,label:value}))}],
 });
 if (!source) return;
 report('Waiting for the Brief merge proposal.');
 const proposal = await api('merge-brief',{Name,Source:source.Source});
 briefDraft = undefined;
 await openBrief({Identifier:Name,Version:proposal.Version});
 briefMergeBase = proposal;
 briefEditor.setState(makeState(proposal.Text,false,()=>{}));
 report('Review the merge proposal, resolve any notes, and stage the revision.');
}

function renderBriefOptions() {
 const picker = projectContent.querySelector('#brief-select');
 const names = [...new Set((catalog.Briefs ?? []).map(ref=>ref.Identifier))];
 const signature = JSON.stringify(names);
 if (picker.dataset.options !== signature) {
  picker.dataset.options = signature;
  picker.replaceChildren(...names.map(name=>new Option(name,name)));
 }
 picker.value = briefDraft?.Identifier ?? '';
 picker.disabled = !state.ID || state.Borrowed;
 projectContent.querySelector('#brief-new').disabled = picker.disabled;
 projectContent.querySelector('#brief-import').disabled = picker.disabled;
 for (const id of ['brief-export','brief-delete','brief-merge']) {
  projectContent.querySelector('#'+id).disabled = picker.disabled || !picker.value;
 }
}

async function refreshBriefLearning() {
 const current = briefDraft;
 const project = state.ID;
 const control = projectContent.querySelector('#brief-learn');
 const cancel = projectContent.querySelector('#cancel-brief-learning');
 control.disabled = !current?.Identifier || !project || state.Borrowed;
 if (control.disabled) {
  control.checked = false;
  cancel.hidden = true;
  projectContent.querySelector('#brief-origin').textContent = '';
  projectContent.querySelector('#brief-learning-status').textContent = '';
  projectContent.querySelector('#restore-brief').hidden = true;
  return;
 }
 try {
  const value = await api('brief-learning',{Brief:{Identifier:current.Identifier,Version:current.Version}});
  if (current !== briefDraft || project !== state.ID || state.Borrowed) return;
  control.checked = value.Enabled;
  cancel.hidden = !value.Active;
  projectContent.querySelector('#brief-origin').textContent = value.Origin ? 'Learned from '+value.Origin : '';
  projectContent.querySelector('#brief-learning-status').textContent = value.State ?? '';
  const latest = (catalog.Briefs ?? []).findLast(ref=>ref.Identifier===current.Identifier);
  projectContent.querySelector('#restore-brief').hidden = !latest || latest.Version===current.Version;
 } catch (error) {
  if (current===briefDraft && project===state.ID) projectContent.querySelector('#brief-learning-status').textContent = error.message;
 }
}

function showExecution(execution) {
 inspectedExecution = execution;
 renderEvaluation();
 renderProjectTree();
 dock.getPanel('activity').api.setActive();
}

function renderEvaluation() {
 if (!activityContent) return;
 const saved = inspectedExecution?.Name;
 const details = saved ? inspectedExecution
  : latestRun && (latestOutcome ? {...latestRun, Outcome:latestOutcome} : latestRun);
 const heading = activityContent.querySelector('h2');
 const output = activityContent.querySelector('#run');
 const title = saved ? `Saved execution · ${inspectedExecution.Label || saved}` : 'Current execution';
 const text = details ? JSON.stringify(details,null,2) : 'No source execution yet.';
 if (heading.textContent !== title) document.querySelector('#active-project').textContent = filename ?? '';
 heading.textContent = title;
 if (output.textContent !== text) output.textContent = text;
 const links = activityContent.querySelector('#historical-briefs');
 const refs = saved ? [...(details.Briefs ?? []),...(details.Completions ?? []).flatMap(item=>item.Briefs ?? [])] : [];
 const unique = [...new Map(refs.map(ref=>[JSON.stringify(ref),ref])).values()];
 const signature = JSON.stringify([saved,unique]);
 if (links.dataset.signature !== signature) {
  links.dataset.signature = signature;
  links.replaceChildren(...unique.map((Brief,index)=>navigationButton(
   Brief.Identifier.startsWith('__brief/') ? `Brief ${index+1} · revision ${Brief.Version}` : `${Brief.Identifier}@${Brief.Version}`,
   false,()=>action(async()=>{
    const historical = await api('historical-brief',{Name:saved,Brief});
    await ask({title:`${historical.Identifier}@${historical.Version}`,text:historical.Text,confirmLabel:'Close'});
   }))));
 }
}

function renderInspector() {
 if (!inspectorContent) return;
 const definition = inspectorContent.querySelector('#agent-definition');
 definition.hidden = !inspectedAgent;
 inspectorContent.querySelector('#object-preview').hidden = !!inspectedAgent;
 definition.textContent = inspectedAgent
  ? `Executor ${inspectedAgent.Identifier}@${inspectedAgent.Version}\n\n${inspectedAgent.Text}` : '';
}

function renderNavigation() {
 const definition = sourceDefinition;
 if (methodPath) methodPath.textContent = [definition?.class,definition?.methods[activeMethodIndex]?.protocol,definition?.methods[activeMethodIndex]?.selector].filter(Boolean).join(' › ') || 'Source';
 renderProjectTree();
 const methods = selectedBuiltin ? [] : definition?.methods ?? [];
 const protocols = selectedBuiltin ? [] : [...new Set([...extraProtocols,...methods.map(method => method.protocol)])].sort((a,b)=>a.localeCompare(b));
 if (classList) {
  const available = [...classes];
  if (definition && !available.some(item=>item.Class===definition.class)) {
   available.push({Class:definition.class,Superclass:definition.superclass,Version:0});
  }
  available.sort((a,b)=>a.Class.localeCompare(b.Class));
  const aiClasses = new Set(['Agent','Agents','AgentSession','MCP','Model','Models','Prompt','Briefs']);
  const category = item => item.Builtin && aiClasses.has(item.Class) ? 'AI'
   : item.Builtin && item.Class==='Transcript' ? 'SmalltalkAI' : undefined;
  const parents = new Set(available.map(item=>item.Class));
  const grouped = new Set(['SmalltalkAI','AI']);
  const rows = [];
  const visited = new Set();
  function add(item, siblings, depth = 0) {
   if (visited.has(item.Class)) return;
   visited.add(item.Class);
   const button = navigationButton(item.Class,item.Class===(selectedBuiltin ?? definition?.class),()=>{
    if (item.Builtin) {
     if (selectedBuiltin !== item.Class) builtinProtocol = builtinSelector = undefined;
     selectedBuiltin = item.Class;
     renderNavigation();
     report(item.Class + ' is a read-only built-in class.' + (item.CanSubclass ? '' : ' It cannot be subclassed.'));
    } else if (item.Version) {
     action(()=>loadClass(item));
    } else {
     selectedBuiltin = undefined;
     renderNavigation();
    }
   });
   if (item.Builtin) {
    button.dataset.builtin = 'true';
    button.title = item.CanSubclass ? 'Built-in class' : 'Built-in class (sealed)';
   }
   const children = [];
   available.filter(child=>!category(child) && child.Superclass===item.Class).forEach(child=>add(child,children,depth + 1));
   siblings.push(treeItem(button, item.Class, JSON.stringify(['class', state.ID, item.Class]), children, depth === 0));
  }
  available.filter(item=>!category(item) && !parents.has(item.Superclass)).forEach(item=>add(item,rows));
  if (state.ID) {
   const reference = (label, open) => {
    const row = navigationButton(label,false,open);
    row.dataset.builtin = 'true';
    return treeItem(row,label,'',[],false);
   };
   for (const group of grouped) {
    const children = [];
    available.filter(item=>category(item)===group).forEach(item=>add(item,children,1));
    if (group==='SmalltalkAI') {
     for (const [label,id] of [['Workspace','workspace'],['Inspector','inspector'],['Debugger','debugger'],['Evaluations','activity']]) {
      children.push(reference(label,()=>dock.getPanel(id).api.setActive()));
     }
    } else {
     for (const [id,item] of browserReferences) {
      const row = navigationButton(item.Class,selectedBuiltin===id,()=>{
       selectedBuiltin = id;
       builtinProtocol = builtinSelector = undefined;
       renderNavigation();
      });
      row.dataset.builtin = 'true';
      children.push(treeItem(row,item.Class,'',[],false));
     }
    }
    children.sort((a,b)=>a.firstElementChild.lastElementChild.textContent.localeCompare(b.firstElementChild.lastElementChild.textContent));
    const key = JSON.stringify(['class-group',state.ID,group]);
    const heading = document.createElement('span');
    heading.className = 'class-group-label';
    heading.textContent = group;
    rows.push(treeItem(heading,group,key,children,true));
   }
  }
  available.forEach(item=>add(item,rows));
  classList.replaceChildren(...rows);
  if (!rows.length) classList.textContent = 'No classes';
 }
 renderBuiltinReference();
 renderClassProperties();
 renderAllMethods();
 if (!selectedBuiltin) activeProtocol = protocols.includes(activeProtocol) ? activeProtocol : methods[activeMethodIndex]?.protocol ?? protocols[0];
 const browser = classList?.closest('.class-browser');
 if (browser) {
  browser.querySelector('#delete-class').disabled = !!selectedBuiltin || !definition || state.Borrowed;
  browser.querySelector('#new-protocol').disabled = !!selectedBuiltin || !definition || state.Borrowed;
  browser.querySelector('#new-method').disabled = !!selectedBuiltin || !definition || state.Borrowed;
  browser.querySelector('#delete-protocol').disabled = !!selectedBuiltin || !activeProtocol || state.Borrowed;
  browser.querySelector('#delete-method').disabled = !methods[activeMethodIndex] || methods[activeMethodIndex].protocol!==activeProtocol || state.Borrowed;
 }
 if (selectedBuiltin) return;
 if (protocolContent) {
  protocolContent.replaceChildren(...protocols.map(protocol => navigationButton(
   protocol, protocol === activeProtocol, () => {activeProtocol = protocol;renderNavigation();}
  )));
  if (!protocols.length) protocolContent.textContent = 'No protocols';
 }
 if (methodsContent) {
  const buttons = methods.map((method,index)=>({method,index}))
   .filter(({method})=>method.protocol===activeProtocol)
   .sort((a,b)=>a.method.selector.localeCompare(b.method.selector))
   .map(({method,index})=>navigationButton(method.selector,index===activeMethodIndex,()=>selectMethod(index)));
  methodsContent.replaceChildren(...buttons);
  if (!buttons.length) methodsContent.textContent = 'No methods';
 }
}
function navigationButton(label, selected, action) {
 const button = document.createElement('button');
 button.className = 'navigation-row';
 button.title = label;
 button.textContent = label;
 button.setAttribute('aria-pressed', String(selected));
 button.onclick = action;
 return button;
}
async function api(Action, extra = {}) {
 const response = await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json','X-Workspace-Token':token},body:JSON.stringify({Action,ProjectID:state.ID ?? '',...extra})});
 const value = await response.json().catch(()=>({error:`HTTP ${response.status}`}));
 if (!response.ok) {
  const hints = {
   'project is borrowed; release execution before project access': 'A run is holding the project open. Use Finish run in the Run Status tab, or choose Close Project to finish it and close.',
   'project has staged changes; save or explicitly discard them': 'The project now has unsaved changes. Try again to choose whether to save them.',
   'close the current project first': 'A project is already open. Choose Open Project again to switch.'
  };
  throw Error(hints[value.error] ?? value.error);
 }
 return value;
}
async function refresh() {
 const next = await api('state');
 renderState(next);
 if (next.ID) {
  const identity = {ProjectID:next.ID};
  try {
   const nextCatalog = await api('navigation',identity);
   if (state.ID === next.ID) {
    catalog = nextCatalog;
    renderProjectTree();
    renderRunStatus();
   }
   if (!next.Borrowed) {
    const [nextClasses, nextTests] = await Promise.all([api('classes',identity),api('technical-tests',identity)]);
    if (state.ID === next.ID) {
     classes = nextClasses;
     technicalTests = nextTests;
     renderNavigation();
     renderRunStatus();
    }
   }
  } catch (error) {
   const current = await api('state');
   if (current.ID === next.ID && !current.Borrowed) throw error;
  }
 }

}
function renderState(next, recover = true) {
 const projectChanged = state.ID !== next.ID;
 const accessChanged = state.Borrowed !== next.Borrowed;
 if (projectChanged) {
  branchExpansion.clear();
  classes = [];
  technicalTests = [];
  technicalResults = [];
  renderTechnicalResults();
  catalog = {};
  briefDraft = cancellingRun = pendingFileWrite = undefined;
  showBriefEditor(false);
  briefEditor?.setState(makeState('',false,()=>{}));
  clearMCP();
  renderTranscript("");
  latestRun = latestOutcome = inspectedExecution = inspectedAgent = selectedBuiltin = undefined;
  modelOutputText = "";
  renderRunOutput();
  renderEvaluation();
  renderInspector();
 }
 state = next;
 if (projectView === 'mcp' && (projectChanged || accessChanged)) {
  renderMCP();
  if (next.ID && !next.Borrowed) void refreshMCP().catch(error=>report(error.message,true));
 }
 renderProjectTitle();
 renderNavigation();
 renderRunStatus();
 if (next.ID && !restoredDraft && recover) {
  restoredDraft = true;
  if(documentProject === undefined)documentProject=next.ID;
  const draft = storage.get(draftKey());
  if (draft) {
   try {
    const parsed = JSON.parse(draft);
    if (![parsed.buffer,parsed.baseline].every(v=>v && ['query','agent'].includes(v.Kind) && typeof v.Identifier==='string' && Number.isSafeInteger(v.Version) && typeof v.Text==='string')) throw Error();
    setBuffer(parsed.buffer,parsed.baseline,false,parsed);extraProtocols=Array.isArray(parsed.extraProtocols)?parsed.extraProtocols.filter(value=>typeof value==='string'):[];changed();report((message.dataset.error==='true' ? message.textContent+' ' : '')+'Recovered the browser buffer. It may differ from durable project revisions.',message.dataset.error==='true');
   } catch {storage.remove(draftKey());report('Invalid browser draft ignored.',true);}
  }
 }
}
let actionQueue = Promise.resolve();
function action(operation) {
 actionQueue = actionQueue.then(async () => {
  try {
   await operation();
   await refresh();
  } catch (error) {
   report(error.message,true);
  }
 });
 return actionQueue;
}
function element(html) {const div=document.createElement('div');div.className='panel';div.innerHTML=html;return div;}
function confirmProjectExit(destination, current, hasDraft) {
 const dialog = document.querySelector('#project-exit');
 dialog.querySelector('h2').textContent = destination ? `Switch to ${destination}?` : 'Close project?';
 const text = [];
 if (current.Borrowed) text.push('Any active run will be stopped and its result will no longer be available to accept.');
 const needsDecision = current.Dirty || current.Borrowed;
 if (needsDecision) text.push('Choose whether to save the project changes currently in memory.');
 if (hasDraft) text.push('Editor drafts have not been added to the project. They stay in this browser when you save or close. Discard Changes also discards these drafts.');
 dialog.querySelector('p').textContent = text.join(' ');
 dialog.querySelector('[value="save"]').hidden = !needsDecision;
 dialog.querySelector('[value="discard"]').hidden = !needsDecision;
 const continueButton = dialog.querySelector('[value="continue"]');
 continueButton.hidden = needsDecision;
 continueButton.textContent = destination ? 'Switch Project' : 'Close Project';
 dialog.returnValue = 'cancel';
 return new Promise(resolve=>{
  dialog.addEventListener('close',()=>resolve(dialog.returnValue),{once:true});
  dialog.showModal();
 });
}

async function closeProject(destination, beforeClose) {
 const current = await api('state');
 if (!current.ID) {
  await beforeClose?.();
  return true;
 }
 if (current.ID !== state.ID || (documentProject && documentProject !== current.ID)) {
  throw Error('The active project changed in another tab. Refresh and try again.');
 }
 if (briefChanged() && !await ask({title:'Discard the unstaged Brief draft?',confirmLabel:'Discard Draft'})) return false;
 const hasDraft = dirty() || workspaceChanged();
 const choice = current.Borrowed || current.Dirty || hasDraft
  ? await confirmProjectExit(destination,current,hasDraft) : 'continue';
 if (choice === 'cancel') return false;
 await beforeClose?.();
 const identity = {ProjectID:current.ID};
 if (current.Borrowed) await api('release',identity);
 if (choice === 'save') await api('save',identity);
 if (hasDraft && choice !== 'discard') changed();
 await api('close',{...identity,Discard:choice==='discard'});
 if (choice === 'discard') {
  storage.remove('smalltalk-ai.draft.v1.'+current.ID);
  storage.removePrefix(`smalltalk-ai.method-draft.v2.${current.ID}.`);
  storage.removePrefix(`smalltalk-ai.workspace-draft.v2.${current.ID}.`);
  storage.removePrefix(`smalltalk-ai.definition-draft.v2.${current.ID}.`);
 }
 renderState({});
 branchExpansion.clear();
 classes = [];
 latestRun = selectedDiagnostic = observedPreview = documentProject = undefined;
 restoredDraft = false;
 setBuffer({Kind:'query',Identifier:'example',Version:1,Text:''});
 if (inspectorContent) inspectorContent.querySelector('#object-preview').textContent = 'No result produced.';
 renderState(state);
 return true;
}

const projectViewTitles = {tree:'Project', run:'Run Status', model:'Models', brief:'Briefs', mcp:'MCP'};
let projectView = 'tree';

function renderProjectTitle() {
 const heading = projectContent.querySelector('#project-title');
 const filename = state.Path?.split(/[\\/]/).pop();
 const title = projectView === 'tree' && filename ? `Project: ${filename}` : projectViewTitles[projectView];
 heading.textContent = title;
 heading.title = title;
}

function showProjectView(view) {
 projectView = view;
 renderProjectTitle();
 for (const section of projectContent.querySelectorAll('[data-project-view]')) {
  section.hidden = section.dataset.projectView !== view;
 }
}

function renderTechnicalTestPicker(available) {
 const picker = projectContent.querySelector('#technical-test');
 const options = [['','All tests']];
 for (const name of new Set(technicalTests.map(test=>test.Class))) {
  options.push([JSON.stringify([name,'']),name]);
  for (const test of technicalTests.filter(test=>test.Class===name)) {
   options.push([JSON.stringify([name,test.Selector]),`${name} » ${test.Selector}`]);
  }
 }
 const signature = JSON.stringify(options);
 if (picker.dataset.options !== signature) {
  const prior = picker.value;
  picker.replaceChildren(...options.map(([value,label])=>new Option(label,value)));
  picker.value = options.some(([value])=>value===prior) ? prior : '';
  picker.dataset.options = signature;
 }
 picker.disabled = !available || !technicalTests.length;
 projectContent.querySelector('#run-technical-tests').disabled = picker.disabled;
 projectContent.querySelector('#no-technical-tests').hidden = technicalTests.length > 0;
}

async function runTechnicalTests() {
 const ProjectID = state.ID;
 const [Name,Source] = JSON.parse(projectContent.querySelector('#technical-test').value || '["",""]');
 report('Running technical tests…');
 const results = await api('run-technical-tests',{ProjectID,Name,Source});
 if (ProjectID !== state.ID) return;
 technicalResults = results;
 renderTechnicalResults();
 dock.getPanel('activity').api.setActive();
 report(`Technical tests complete. ${results.filter(result=>result.State==='passed').length} of ${results.length} passed.`);
}

function renderTechnicalResults() {
 const list = activityContent?.querySelector('#technical-results');
 if (!list) return;
 list.hidden = !technicalResults.length;
 list.querySelector('ul').replaceChildren(...technicalResults.map(result=>{
  const item = document.createElement('li');
  const label = `${result.State} · ${result.Class} » ${result.Selector}`;
  if (result.State === 'failed' || result.State === 'error') {
   item.append(navigationButton(label,false,()=>action(async()=>{
    const diagnostic = result.Diagnostics?.[0];
    const location = classes.find(entry=>diagnostic?.Revision===`${entry.Identifier}@${entry.Version}`);
    const target = location ?? result;
    await loadClass(target);
    if (baseline.Identifier !== target.Identifier || baseline.Version !== target.Version) return;
    const selector = location ? diagnostic.Document : result.Selector;
    const index = sourceDefinition?.methods.findIndex(method=>method.selector===selector) ?? -1;
    if (index >= 0) {
     activeProtocol = sourceDefinition.methods[index].protocol;
     selectMethod(index);
     if (location && diagnostic.Line > 0) {
      const line = editor.state.doc.line(Math.min(diagnostic.Line,editor.state.doc.lines));
      const prefix = Array.from(line.text).slice(0,Math.max(0,diagnostic.Column-1)).join('');
      editor.dispatch({selection:{anchor:line.from+prefix.length},scrollIntoView:true});
     }
    }
   })));
  } else item.textContent = label;
  if (result.Message) {
   const detail = document.createElement('pre');
   detail.textContent = result.Message;
   item.append(detail);
  }
  return item;
 }));
}

function renderRunStatus() {
 if (!projectContent) return;
 const current = latestRun;
 const active = ['queued','running','verifying'].includes(current?.State);
 const stopping = active && Boolean(cancellingRun) && cancellingRun === current.SubmittedAt;
 const seconds = active ? Math.max(0, Math.floor((Date.now() - Date.parse(current.SubmittedAt)) / 1000)) : 0;
 const activity = active ? `${stopping ? 'Cancelling' : 'Running'} · ${seconds}s` : '';
 const indicator = document.querySelector('#active-run');
 indicator.hidden = !active;
 indicator.textContent = activity;
 const headerCancel = document.querySelector('#header-cancel');
 headerCancel.hidden = !active;
 headerCancel.disabled = stopping;
 headerCancel.onclick = () => projectContent.querySelector('#cancel').click();
 const reference = ref => ref?.Identifier ? `${ref.Identifier}@${ref.Version}` : '';
 const run = current ? `Run ${current.ID} (${stopping ? 'cancelling' : current.State})` : 'No run yet.';
 const execution = current?.Completions?.at(-1)?.Model || current?.Model || '';
 projectContent.querySelector('#run-state').textContent = current
  ? [activity || run, reference(current.Query), execution].filter(Boolean).join(' · ')
  : run;
 const stillOpen = state.ID ? 'The project is open.' : 'Open or create a project to run a query.';
 const guidance = {
  queued:'Waiting for the local worker to start the query. No model request has been sent.',
  running:'The query is executing. A model query can wait for its provider response.',
  verifying:'Checking the result.',
  succeeded:state.Borrowed ? 'Finish the run, check output in Run Output, then accept the verified result.'
   : 'Check output in Run Output, then accept the verified result.',
  cancelled:state.Borrowed ? 'Cancellation is complete. Returning access to the project…' : `Run cancelled. ${stillOpen}`,
  failed:state.Borrowed ? 'Run failed. Returning access to the project…' : `Run failed. ${stillOpen} See Evaluations for details.`
 };
 projectContent.querySelector('#run-guidance').textContent = stopping
  ? 'Waiting for the current operation to stop. The project stays open.'
  : current?.State === 'failed' && current.Error ? current.Error : guidance[current?.State] ?? stillOpen;
 const learning = current?.BriefLearning;
 const learningStatus = projectContent.querySelector('#run-learning-status');
 learningStatus.hidden = !learning;
 learningStatus.textContent = learning ? [reference(learning.Brief), learning.State].filter(Boolean).join(' · ') : '';
 const available = !!state.ID && !state.Borrowed;
 renderTechnicalTestPicker(available);
 const stageBriefButton = document.querySelector('#brief-stage');
 if (stageBriefButton) stageBriefButton.disabled = !available;
 projectContent.querySelector('#brief-edit').disabled = !available || !briefDraft;
 const writeButton = projectContent.querySelector('#apply-file-write');
 writeButton.hidden = !available || !pendingFileWrite;
 projectContent.querySelector('#file-write-path').textContent = writeButton.hidden ? '' : pendingFileWrite.Path;

 const picker = projectContent.querySelector('#entry-point');
 const entries = classes.filter(item=>!item.Builtin && item.Methods?.some(method=>method.Selector==='run'));
 const options = entries.map(item=>[JSON.stringify([item.Identifier,item.Version]),item.Class+' run',item.Identifier]);
 const signature = JSON.stringify(options);
 if (picker.dataset.options !== signature) {
  const prior = picker.value ? JSON.parse(picker.value)[0] : '';
  picker.dataset.options = signature;
  picker.replaceChildren(...options.map(([value,label])=>new Option(label,value)));
  picker.value = (options.find(([, , id])=>id===prior) ?? options[0])?.[0] ?? '';
 }
 picker.disabled = !available || !options.length;
 projectContent.querySelector('#run-source').disabled = picker.disabled;
 projectContent.querySelector('#no-entry-point').hidden = options.length>0;
 for (const button of document.querySelectorAll('#demos-menu button')) {
  button.disabled = !available;
 }
 projectContent.querySelector('#cancel').disabled = !active || stopping;
 projectContent.querySelector('#release').disabled = !state.Borrowed || active;
 projectContent.querySelector('#accept-result').disabled = !available || latestRun?.State !== 'succeeded' || latestOutcome?.class === 'UIPanel';
}

async function runEntry() {
 const selected = projectContent.querySelector('#entry-point').value;
 if (!selected || !state.ID || state.Borrowed) throw Error('Select a staged entry point.');
 const [Identifier,Version] = JSON.parse(selected);
 const value = await api('run-entry',{Query:{Identifier,Version}});
 if (latestRun?.SubmittedAt !== value.SubmittedAt) {
  latestRun = value;
  latestOutcome = undefined;
  modelOutputText = "";
  renderRunOutput();
 }
 renderRunStatus();
 showExecution({current:true});
 report(`Run ${value.ID} submitted.`);
}

function projectPanel() {
 projectContent = element(`<h2 id="project-title">Project</h2>
 <div id="tree" class="project-lists" data-project-view="tree"></div>
 <section class="project-settings" data-project-view="brief" hidden>
  <button id="brief-new">New Brief</button>
  <div class="project-manager-actions brief-actions">
   <button id="brief-import">Import Brief</button><button id="brief-export">Export Brief</button>
   <button id="brief-delete">Delete Brief</button><button id="brief-merge">Merge Briefs</button>
  </div>
  <label>Briefs <select id="brief-select" size="6"></select></label>
  <label>Name <input id="brief-name"></label>
  <label>Revisions <select id="brief-history"></select></label>
  <button id="brief-edit" disabled>Edit Brief</button>
  <label><input id="brief-learn" type="checkbox" disabled> Learn</label>
  <p id="brief-learning-status"></p>
  <button id="cancel-brief-learning" hidden>Cancel learning</button>
  <p id="brief-origin"></p>
  <button id="restore-brief" hidden>Restore this revision</button>
 </section>
 <section class="project-settings" data-project-view="model" hidden>
  <label>Providers <select id="model-providers" size="3"></select></label>
  <div class="ai-actions">
   <button id="add-provider">Add provider</button><button id="provider-key">Set API key</button>
   <button id="remove-provider">Remove provider</button><button id="refresh-models">Refresh models</button>
  </div>
  <p id="model-configuration" role="status"></p>
  <label>Models <select id="provider-models" size="4"></select></label>
  <button id="default-model">Use model</button>
  <p id="model-default"></p>
  <label>ACP agents <select id="agent-list" size="3"></select></label>
  <div class="ai-actions">
   <button id="add-agent">Add agent</button><button id="default-agent">Make default</button>
   <button id="remove-agent">Remove agent</button>
  </div>
  <p id="acp-configuration" role="status"></p>
 </section>
 <section class="project-settings" data-project-view="mcp" hidden>
  <label>Connections <select id="mcp-connections" size="5"></select></label>
  <pre id="mcp-details"></pre>
  <button id="mcp-add">Add Connection</button>
  <button id="mcp-edit">Edit Connection</button>
  <button id="mcp-remove">Remove Connection</button>
  <button id="mcp-test">Test Connection</button>
  <button id="mcp-inspect">Inspect Tools</button>
  <p id="mcp-status" role="status"></p>
  <pre id="mcp-tools" aria-label="MCP tools"></pre>
 </section>
 <section class="project-settings" data-project-view="run" hidden>
  <p id="run-state" role="status"></p>
  <p id="run-learning-status" role="status" hidden></p>
  <p id="run-guidance"></p>
  <p id="file-write-path"></p>
  <button id="apply-file-write" hidden>Apply proposed filesystem change…</button>
  <label>Entry point <select id="entry-point" size="6"></select></label>
  <p id="no-entry-point">Stage a class with a parameterless run method.</p>
  <button id="run-source">Run</button>
  <button id="cancel">Cancel run</button>
  <button id="release">Finish run</button>
  <button id="accept-result">Accept verified result</button>
  <label>Technical tests <select id="technical-test"></select></label>
  <p id="no-technical-tests">Stage a TestCase subclass with test methods.</p>
  <button id="run-technical-tests">Run tests</button>
 </section>`);
 projectContent.classList.add('project-panel');
 showProjectView(projectView);
 renderModelConfiguration();
 const on=(id,handler)=>projectContent.querySelector('#'+id).onclick=()=>action(handler);
 aiField('model-providers').onchange=renderProviderModels;
 aiField('agent-list').onchange=renderAgentButtons;
 on('add-provider',()=>setupProvider());
 on('provider-key',()=>setupProvider(selectedProvider()));
 on('remove-provider',removeProvider);
 on('refresh-models',()=>discoverProvider(aiField('model-providers').value));
 on('default-model',()=>chooseDefaultModel(aiField('model-providers').value,aiField('provider-models').value));
 on('add-agent',setupAgent);
 on('default-agent',()=>changeAgent(false));
 on('remove-agent',()=>changeAgent(true));
 on('mcp-add',()=>editMCP(false));
 on('mcp-edit',()=>editMCP(true));
 on('mcp-remove',removeMCP);
 on('mcp-test',()=>inspectMCP(false));
 on('mcp-inspect',()=>inspectMCP(true));
 projectContent.querySelector('#mcp-connections').onchange = ()=>renderMCP();
 on('apply-file-write',async()=>{
  const write = pendingFileWrite;
  if (!write) throw Error('There is no verified file write to apply.');
  if (!await ask({
   title:write.Replace ? `Replace ${write.Path}?` : `Create ${write.Path}?`,
   text:'The destination is relative to the project’s FileSystem directory.',
   confirmLabel:write.Directory ? 'Create Directory' : write.Replace ? 'Replace File' : 'Create File'
  })) return;
  await api('apply-file-write',{Name:write.ID,Replace:write.Replace});
  pendingFileWrite = undefined;
  renderRunStatus();
  report(`${write.Directory ? "Created" : "Wrote"} ${write.Path}.`);
 });
 on('cancel',async()=>{
  const current = latestRun;
  await api('cancel');
  cancellingRun = current?.SubmittedAt;
  renderRunStatus();
  report('Cancellation requested. The project stays open.');
 });
 on('brief-import',importBrief);
 on('brief-export',exportBrief);
 on('brief-delete',deleteBrief);
 on('brief-merge',mergeBrief);
 on('release',async()=>{await api('release');report('Project access restored. You can accept the verified result or run another query.');});
 projectContent.querySelector('#brief-history').onchange = event=>action(async()=>{
  const history = event.target;
  await openBrief({Identifier:briefDraft.Identifier,Version:Number(history.value)});
  history.value = String(briefDraft.Version);
 });
 on('brief-new',()=>openBrief());
 on('brief-edit',()=>showBriefEditor(true));
 on('cancel-brief-learning',async()=>{
  await api('cancel-brief-learning',{Name:briefDraft.Identifier});
  await refreshBriefLearning();
 });
 const learn = projectContent.querySelector('#brief-learn');
 learn.onchange = event=>action(async()=>{
  const Enabled = event.target.checked;
  try {
   await api('set-brief-learn',{Name:briefDraft.Identifier,Enabled});
  } finally {
   await refreshBriefLearning();
  }
 });
 projectContent.querySelector('#restore-brief').onclick = ()=>action(async()=>{
  if (!briefDraft?.Version) return;
  if (briefChanged() && !await ask({title:'Restore this Brief revision?',text:'Your current unstaged edits will be discarded.',confirmLabel:'Restore Revision'})) return;
  briefEditor.setState(makeState(briefDraft.Text,false,()=>{}));
  await stageBrief();
 });
 projectContent.querySelector('#brief-select').onchange = event=>action(async()=>{
  const selected = event.target.value;
  const ref = (catalog.Briefs ?? []).findLast(item=>item.Identifier===selected);
  if (ref) await openBrief(ref);
  renderBriefOptions();
 });
 on('run-source',runEntry);
 on('run-technical-tests',runTechnicalTests);
 on('accept-result',async()=>{
  if (!latestRun) throw Error('There is no run to accept.');
  await api('accept-execution',{RunID:latestRun.ID});
  report('Verified result accepted. Save Project to keep it in Executions.');
 });
 renderNavigation();
 renderRunStatus();
 return {element:projectContent,init(){},dispose(){projectContent=null;}};
}
async function stageDefinition(workspaceOnly) {
 if (!state.ID) throw Error('Open or create a project first.');
 if (state.Borrowed || ['queued','running','verifying'].includes(latestRun?.State)) {
  selectProjectView('run');
  throw Error('A run holds the open project. Cancel an active run or finish a completed run in Run Status.');
 }
 if (documentProject !== state.ID) {
  selectProjectView('tree');
  throw Error('The project is open. Select a staged class in Project View first.');
 }
 if (workspaceOnly && (!sourceDefinition || dirty())) throw Error('Stage class changes before staging a workspace expression.');
 if (sourceDefinition && !(workspaceOnly ? workspaceChanged() : dirty())) return;
 const revision = buffer(workspaceOnly);
 if (sourceDefinition && !workspaceOnly) {
  // Recover draft metadata lost when older versions created the first method.
  const definition = JSON.parse(revision.Text);
  for (const method of definition.methods) {
   if (!method.selector) {
    method.selector = selectorFromHeader(method.source.trimStart().split(/\r?\n/,1)[0]);
    if (method.selector && !method.protocol) method.protocol = 'as yet unclassified';
   }
  }
  revision.Text = JSON.stringify(definition);
 }
 if (sourceDefinition) {
  const latest = classes.find(item=>item.Identifier===revision.Identifier)?.Version ?? 0;
  revision.Version = Math.max(revision.Version,latest+1);
 }
 const previous = buffer();
 const workspaceDraft = workspaceChanged();
 await api('stage',{Revision:revision});
 storage.remove(revisionDraftKey('definition',previous));
 if (sourceDefinition) {
  if (workspaceOnly) storage.remove(revisionDraftKey('workspace',previous));
  else {
   storage.removePrefix(revisionDraftKey('method',previous));
   if (workspaceDraft) storage.remove(revisionDraftKey('workspace',previous));
  }
 }
 if (sourceDefinition && workspaceOnly) sourceDefinition.workspace = workspaceEditor.state.doc.toString();
 if (sourceDefinition && !workspaceOnly) {
  sourceDefinition = JSON.parse(revision.Text);
 }
 fields.version.value = revision.Version;
 baseline = revision;
 changed();
 report(sourceDefinition ? `${sourceDefinition.class} revision ${revision.Version} staged. Save Project to keep it.` : 'Revision staged. Save Project to keep it.');
}
async function stageBrief() {
 if (!briefDraft) throw Error('Open a Brief first.');
 const Identifier = projectContent.querySelector('#brief-name').value.trim();
 if (!Identifier) throw Error('Enter a Brief name.');
 const Text = briefEditor.state.doc.toString();
 if (briefMergeBase) {
  const Version = await api('stage-brief-merge',{Name:Identifier,Expected:briefMergeBase.ID,
   Revision:{Version:briefMergeBase.Version,Text}});
  const unchanged = Version === briefMergeBase.Version;
  briefMergeBase = undefined;
  briefDraft = undefined;
  await refresh();
  await openBrief({Identifier,Version});
  report(unchanged ? 'The Brief is unchanged.' : `Staged ${Identifier}@${Version}. Save Project to keep it.`);
  return;
 }
 const versions = (catalog.Briefs ?? []).filter(ref=>ref.Identifier===Identifier);
 if (!briefDraft.Identifier && versions.length) throw Error('A Brief with this name already exists.');
 const Version = (versions.at(-1)?.Version ?? 0)+1;
 const Revision = {Kind:'brief',Identifier,Version,Text};
 await api('stage',{Revision});
 briefDraft = Revision;
 document.querySelector('#brief-editor-title').textContent = Identifier;
 projectContent.querySelector('#brief-name').readOnly = true;
 const history = projectContent.querySelector('#brief-history');
 history.append(new Option('Revision '+Version,Version));
 history.value = String(Version);
 history.hidden = false;
 report(`Staged ${Identifier}@${Version}. Save the project to keep this revision.`);
}

function editorPanel() {
 const content = element(`<div class="editor-toolbar"><strong id="method-path"></strong><button id="stage">Stage class changes</button><span id="buffer-state"></span></div>
 <div id="editor"></div><div id="builtin-reference-panel"><div class="editor-toolbar"><strong>Built-in reference</strong><button id="leave-builtin-reference">Back to editor</button></div><div id="builtin-reference"></div></div><div id="brief-editor-panel"><div class="editor-toolbar"><strong id="brief-editor-title"></strong><button id="brief-stage">Stage Brief revision</button><button id="leave-brief-editor">Back to source</button></div><div id="brief-text"></div></div>`);
 builtinReference = new EditorView({state:makeState('',true),parent:content.querySelector('#builtin-reference')});
 content.querySelector('#leave-builtin-reference').onclick = () => {
  selectedBuiltin = undefined;
  renderNavigation();
  editor.focus();
 };
 briefEditor = new EditorView({state:makeState('',false,()=>{}),parent:content.querySelector('#brief-text')});
 content.querySelector('#brief-stage').onclick = ()=>action(stageBrief);
 content.querySelector('#leave-brief-editor').onclick = ()=>showBriefEditor(false);
 methodPath = content.querySelector('#method-path');
 content.classList.add('editor-panel');
 bufferStatus=content.querySelector('#buffer-state');
 editor=new EditorView({state:makeState(''),parent:content.querySelector('#editor')});

	content.querySelector('#stage').onclick=()=>action(async()=>{
  if(!state.ID || documentProject!==state.ID)throw Error('This buffer belongs to a different project. Close the document before staging in this project.');
  await stageDefinition(false);
 });

 changed();
 const measure = ()=>{editor?.requestMeasure();builtinReference?.requestMeasure();briefEditor?.requestMeasure();};
 const resize = new ResizeObserver(measure);
 resize.observe(content);
 return {element:content,init(){},layout:measure,onShow:measure,dispose(){
  resize.disconnect();
  editor.destroy();
  builtinReference.destroy();
  briefEditor.destroy();
  editor = builtinReference = briefEditor = null;
 }};

}
function activityPanel() {
	activityContent=element('<h2>Current execution</h2><p id="connection">Connecting notifications…</p><section id="technical-results" hidden><h3>Technical test results</h3><ul class="navigation-list"></ul></section><div id="historical-briefs"></div><pre id="run">No source execution yet.</pre>');
 activityContent.classList.add('output-panel');
 renderTechnicalResults();
 renderEvaluation();
 return {element:activityContent,init(){},dispose(){activityContent=null;}};
}
function browserPanel() {
 const content = element(`<section><div class="list-heading"><h2>Classes</h2><button id="new-class">New</button><button id="delete-class" aria-label="Delete class">Delete</button></div><ul id="classes" class="navigation-list" aria-label="Class tree" tabindex="0"></ul>
 </section>
 <section><div class="list-heading"><h2>Protocols</h2><button id="new-protocol">New</button><button id="delete-protocol" aria-label="Delete protocol">Delete</button></div><div id="protocols" class="navigation-list"></div></section>
 <section><div class="list-heading"><h2>Methods</h2><button id="new-method">New</button><button id="delete-method" aria-label="Delete method">Delete</button></div><div id="methods" class="navigation-list"></div></section>`);
 content.classList.add('class-browser');
 classList = content.querySelector('#classes');
 protocolContent = content.querySelector('#protocols');
 methodsContent = content.querySelector('#methods');
 for (const [id,operation] of [['new-class',newClass],['new-protocol',newProtocol],['new-method',newMethod],['delete-class',deleteClass],['delete-protocol',deleteProtocol],['delete-method',deleteMethod]]) {
  content.querySelector('#'+id).onclick = ()=>action(operation);
 }
 renderNavigation();
 return {element:content,init(){},dispose(){classList=protocolContent=methodsContent=null;}};
}
function renderClassProperties() {
 if (!propertiesContent) return;
 const builtin = selectedClassReference();
 const source = propertiesContent.querySelector('#source-properties');
 const reference = propertiesContent.querySelector('#builtin-class-properties');
 source.hidden = Boolean(selectedBuiltin) || !sourceDefinition;
 propertiesContent.querySelector('#class-revision').hidden = Boolean(selectedBuiltin);
 reference.hidden = !builtin;
 propertiesContent.querySelector('#no-class-selected').hidden = !source.hidden || !reference.hidden;
 if (builtin) {
  reference.querySelector('[data-class]').textContent = builtin.Class;
  reference.querySelector('[data-superclass]').textContent = builtin.Superclass || 'None';
 }
 const stagedClass = sourceDefinition && classes.some(item=>!item.Builtin && item.Class===sourceDefinition.class);
 const readOnly = state.Borrowed || Boolean(stagedClass);
 fields.superclass.readOnly = readOnly;
 fields.slots.readOnly = readOnly;
 fields.classVariables.readOnly = state.Borrowed;
 const inherited = [], seen = new Set();
 let parent = sourceDefinition?.superclass;
 while (parent && !seen.has(parent)) {
  seen.add(parent);
  const owner = classes.find(item=>item.Class===parent);
  for (const name of owner?.ClassVariables??[]) inherited.push(name+' ('+parent+')');
  parent = owner?.Superclass;
 }
 propertiesContent.querySelector('#shared-origin').textContent = inherited.length ? 'Inherited class variables — '+inherited.join(', ') : '';
}

function classPropertiesPanel() {
 propertiesContent = element(`<p id="no-class-selected">Select a class in Browser.</p>
  <div id="source-properties" hidden>
   <label>Class <input id="class-name" readonly></label>
   <label>Superclass <input id="superclass"></label>
   <label>Instance variables <input id="slots" placeholder="Space-separated names"></label>
   <label>Class variables <input id="class-variables" placeholder="Space-separated names"></label>
   <div id="shared-origin"></div>
  </div>
 <div id="class-revision" class="definition-properties"><input id="identifier" type="hidden" value="example"><label>Revision <input id="version" type="number" min="1" value="1"></label>
 <div class="definition-actions"><button id="load">Load exact revision</button><button id="close-document">Close document</button></div>
 </div>
  <dl id="builtin-class-properties" hidden>
   <dt>Class</dt><dd data-class></dd>
   <dt>Superclass</dt><dd data-superclass></dd>
  </dl>`);
 for (const [key,id,value] of [
  ['className','class-name',sourceDefinition?.class],
  ['superclass','superclass',sourceDefinition?.superclass],
  ['classVariables','class-variables',sourceDefinition?.classVariables?.join(' ')],
  ['slots','slots',sourceDefinition?.slots?.join(' ')],
 ]) {
  fields[key] = propertiesContent.querySelector('#'+id);
  fields[key].value = value ?? '';
  fields[key].oninput = changed;
 }
 for (const [key,initial] of [['identifier',baseline.Identifier],['version',baseline.Version]]) {
  fields[key] = propertiesContent.querySelector('#'+key);
  fields[key].value = initial;
  fields[key].oninput = changed;
 }
 propertiesContent.querySelector('#load').onclick=()=>action(async()=>{
  if(!await protect('Load revision?'))return;
  const projectID=state.ID;const revision=await api('read',{Revision:buffer()});documentProject=projectID;loadDefinitionDraft(revision);report('Loaded exact immutable revision.');
 });
 propertiesContent.querySelector('#close-document').onclick=()=>action(async()=>{
  if(!await protect('Close document?'))return;
  if (state.ID) {
   await logDraft('closed definition draft', fields.identifier.value);
   const closing = buffer();
   storage.remove(revisionDraftKey('definition',closing));
   storage.removePrefix(revisionDraftKey('method',closing));
   storage.removePrefix(revisionDraftKey('workspace',closing));
  }
  documentProject=state.ID;setBuffer({Kind:'query',Identifier:'example',Version:1,Text:''});report('Document closed. Staged project revisions remain available.');
 });
 renderClassProperties();
 return {element:propertiesContent,init(){},dispose(){propertiesContent=null;delete fields.className;delete fields.superclass;delete fields.slots;delete fields.classVariables;delete fields.identifier;delete fields.version;}};
}

function effectiveClassMethods() {
 if (browserReferences.has(selectedBuiltin)) return [];
 const selected = selectedClassReference()?.Class ?? sourceDefinition?.class;
 if (!selected) return [];
 const byClass = new Map(classes.map(item => [item.Class,item]));
 const methods = new Map();
 const visited = new Set();
 let name = selected;
 while (name && !visited.has(name)) {
  visited.add(name);
  const item = byClass.get(name);
  const draft = name === selected && !selectedBuiltin;
  const entries = draft ? (sourceDefinition?.methods ?? []).map(method => ({
   Selector:method.selector, Protocol:method.protocol, Owner:name,
  })) : item?.Methods ?? [];
  for (const method of entries) {
   const classSide = method.Owner.endsWith(' class');
   if (!method.Selector || (classSide && method.Owner !== selected + ' class')) continue;
   const key = JSON.stringify([classSide,method.Selector]);
   if (!methods.has(key)) methods.set(key,{...method, own:method.Owner === selected || classSide});
  }
  name = draft ? sourceDefinition.superclass : item?.Superclass;
 }
 return [...methods.values()].sort((a,b) => a.Selector.localeCompare(b.Selector));
}

function renderAllMethods() {
 if (!allMethodsContent) return;
 const selected = selectedClassReference()?.Class ?? sourceDefinition?.class;
 const list = allMethodsContent.querySelector('ul');
 const entries = effectiveClassMethods();
 const heading = allMethodsContent.querySelector('h2');
 heading.textContent = selected ?? '';
 heading.hidden = !selected;
 const empty = allMethodsContent.querySelector('p');
 empty.hidden = entries.length > 0;
 empty.textContent = selected ? 'No methods.' : 'Select a class in Browser.';
 list.replaceChildren(...entries.map(method => {
  const item = document.createElement('li');
  item.dataset.origin = method.own ? 'own' : 'inherited';
  const selector = document.createElement('code');
  selector.textContent = method.Selector;
  const origin = document.createElement('span');
  origin.textContent = `${method.own ? 'Own' : 'Inherited'} · ${method.Owner}`;
  item.append(selector,origin);
  return item;
 }));
}

function allMethodsPanel() {
 allMethodsContent = element('<h2></h2><p></p><ul class="all-methods" aria-label="All methods"></ul>');
 renderAllMethods();
 return {element:allMethodsContent,init(){},dispose(){allMethodsContent=null;}};
}

const interactionDialog = document.querySelector('#interaction-dialog');
const interactionGrid = interactionDialog.querySelector('.interaction-grid');
let interactionView, interactionLauncher, lastInterfaceRun;

function renderInteraction(view) {
 interactionView = view;
 interactionDialog.style.setProperty('--ui-x',view.Horizontal+'%');
 interactionDialog.style.setProperty('--ui-y',view.Vertical+'%');
 interactionGrid.style.setProperty('--ui-columns',view.Columns);
 interactionGrid.style.setProperty('--ui-rows',view.Rows);
 interactionDialog.querySelector('h2').textContent = view.Text || 'Interaction';
 interactionDialog.querySelector('[role="alert"]').textContent = '';
 const focus = document.activeElement?.dataset.control;
 interactionGrid.replaceChildren(...(view.Children ?? []).filter(control=>!control.Hidden).map(control=>{
  const cell = document.createElement('div');
  cell.style.gridColumn = `${control.Column} / span ${control.Width}`;
  cell.style.gridRow = `${control.Row} / span ${control.Height}`;
  cell.style.color = control.Foreground;
  cell.style.backgroundColor = control.Background;
  cell.className = 'interaction-cell';
  const label = control.Text || control.Kind.slice(2);
  if (control.Kind === 'UIButton') {
   const button = document.createElement('button');
   button.dataset.control = control.ID;
   button.textContent = label;
   button.style.color = control.Foreground;
   button.style.backgroundColor = control.Background;
   button.onclick = ()=>sendInteraction(control.ID,'');
   cell.append(button);
  } else if (control.Kind === 'UIList') {
   const select = document.createElement('select');
   select.dataset.control = control.ID;
   select.setAttribute('aria-label',label);
   select.append(new Option('Select an item','',true,true));
   select.options[0].disabled = true;
   for (const item of control.Items ?? []) select.append(new Option(item,item));
   if (control.Value) select.value = control.Value;
   select.onchange = ()=>sendInteraction(control.ID,select.value);
   cell.append(select);
  } else if (control.Kind === 'UITextInput') {
   const input = document.createElement('input');
   input.dataset.control = control.ID;
   input.setAttribute('aria-label',label);
   input.placeholder = control.Text;
   input.maxLength = 4096;
   input.value = control.Value;
   cell.append(input);
  } else if (control.Kind === 'UIProgressBar') {
   const progress = document.createElement('progress');
   progress.setAttribute('aria-label',label);
   progress.max = control.Maximum;
   progress.value = control.Progress;
   cell.append(progress,` ${label} · ${control.Progress}/${control.Maximum}`);
  } else {
   cell.textContent = control.Text;
   if (control.Kind === 'UITextOutput') {
    cell.setAttribute('role','status');
    if (control.Height > 2) cell.classList.add('interaction-output');
   }
  }
  return cell;
 }));
 if (!interactionDialog.open) {
  interactionLauncher = document.activeElement;
  interactionDialog.showModal();
 } else if (focus) {
  interactionGrid.querySelector(`[data-control="${focus}"]`)?.focus();
 }
}

let interactionAbort;
async function interactionEvent(payload,signal) {
 const response = await fetch('/api',{
  method:'POST',signal,
  headers:{'Content-Type':'application/json','X-Workspace-Token':token,Accept:'application/x-ndjson'},
  body:JSON.stringify({Action:'ui-event',ProjectID:state.ID,...payload})
 });
 if (!response.ok) throw Error(await response.text());
 const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
 let buffer = '';
 for (;;) {
  const {done,value} = await reader.read();
  if (done) throw Error('Interaction ended without a final result.');
  buffer += value;
  const lines = buffer.split('\n');
  buffer = lines.pop();
  for (const line of lines) {
   const event = JSON.parse(line);
   if (event.error) throw Error(event.error);
   if (event.result) return event.result;
   if (interactionView?.ID === payload.Panel && interactionDialog.open) {
    renderInteraction(event.progress);
    interactionGrid.inert = true;
    await new Promise(resolve=>requestAnimationFrame(resolve));
   }
  }
 }
}

let interactionPending = false;
async function sendInteraction(Control, Name) {
 if (interactionPending || !interactionView) return;
 interactionPending = true;
 const Panel = interactionView.ID;
 const Values = Object.fromEntries([...interactionGrid.querySelectorAll('input[data-control]')].map(input=>[input.dataset.control,input.value]));
 try {
  interactionAbort = new AbortController();
  interactionGrid.inert = true;
  const view = await interactionEvent({Panel,Control,Name,Values},interactionAbort.signal);
  if (interactionView?.ID === Panel && interactionDialog.open) renderInteraction(view);
 } catch (error) {
  if (interactionView?.ID === Panel && interactionDialog.open) {
   interactionGrid.replaceChildren();
   interactionDialog.querySelector('[role="alert"]').textContent = error.message + ' Close this dialog and run the application again.';
  }
 } finally {
  interactionGrid.inert = false;
  interactionAbort = undefined;
  interactionPending = false;
 }
}

interactionDialog.querySelector('button').onclick = ()=>interactionDialog.close();
interactionDialog.addEventListener('close',()=>{
 interactionAbort?.abort();
 const Panel = interactionView?.ID;
 interactionView = undefined;
 interactionGrid.replaceChildren();
 interactionLauncher?.focus();
 if (Panel && state.ID) api('close-ui',{Panel}).catch(error=>report(error.message,true));
});

async function launchWorkspaceUI() {
 const Text = workspaceEditor.state.doc.toString();
 const Query = baseline?.Kind === 'query' && sourceDefinition && baseline.Text
  ? {Identifier:baseline.Identifier,Version:baseline.Version} : undefined;
 renderInteraction(await api('launch-ui',{Revision:{Text},Query}));
}

function workspacePanel(){const content=element('<div class="editor-toolbar"><button id="run-workspace">Run Status</button><button id="launch-workspace-ui">Open interface</button><button id="stage-workspace">Stage workspace expression</button></div><div id="workspace-editor"></div>');content.classList.add('editor-panel');content.querySelector('#launch-workspace-ui').onclick=()=>action(launchWorkspaceUI);content.querySelector('#stage-workspace').onclick=()=>action(()=>stageDefinition(true));workspaceEditor=new EditorView({state:makeState(''),parent:content.querySelector('#workspace-editor')});workspaceEditor.dom.addEventListener('keyup',changed);content.querySelector('#run-workspace').onclick=()=>selectProjectView('run');const resize=new ResizeObserver(()=>workspaceEditor?.requestMeasure());resize.observe(content);return {element:content,init(){},layout(){workspaceEditor.requestMeasure();},dispose(){resize.disconnect();workspaceEditor.destroy();workspaceEditor=null;}};}
function renderTranscript(text) {
 transcriptText = text;
 const output = document.querySelector('#transcript-output');
 if (!output) return;
 if (output.textContent !== text) output.textContent = text;
}

function transcriptPanel() {
 const content = element('<h2>Transcript</h2><pre id="transcript-output" aria-label="Run output" tabindex="0"></pre>');
 content.classList.add('output-panel');
 content.querySelector('pre').textContent = transcriptText;
 return {element:content,init(){},dispose(){}};
}

function renderRunOutput(panel = document.querySelector('#run-output')) {
 if (!panel) return;
 const result = latestOutcome;
 const output = result?.class === 'String'
  ? (result.value ?? '') + (result.truncated ? '\n[Preview truncated]' : '')
  : result ? JSON.stringify(result,null,2) : modelOutputText;
 if (panel.textContent !== output) panel.textContent = output;
}

function runOutputPanel() {
 const content = element('<h2>Run Output</h2><pre id="run-output" aria-label="Run output" tabindex="0"></pre>');
 content.classList.add('output-panel');
 renderRunOutput(content.querySelector('pre'));
 return {element:content,init(){},dispose(){}};
}

function inspectorPanel() {
 inspectorContent = element('<h2>Inspector</h2><pre id="object-preview">No result produced.</pre><pre id="agent-definition" aria-label="Executor definition" hidden></pre>');
 inspectorContent.classList.add('output-panel');
 renderInspector();
 return {element:inspectorContent,init(){},dispose(){inspectorContent=null;}};
}
function debuggerPanel() {
 const content = element('<p>Stepping and breakpoints are unavailable. See Evaluations for the execution trace.</p>');
 return {element:content,init(){},dispose(){}};
}
let mcpConnections = [];
let mcpReload = 0;
const mcpField = id=>projectContent.querySelector('#mcp-'+id);
function clearMCP() {
 mcpReload++;
 mcpConnections = [];
 mcpField('connections').replaceChildren();
 renderMCP();
}
function renderMCP() {
 const selected = mcpConnections.find(item=>item.Name===mcpField('connections').value);
 mcpField('details').textContent = selected
  ? selected.Endpoint + (selected.TokenEnv ? '\nBearer token: '+selected.TokenEnv : '\nAuthentication: None')
  : '';
 mcpField('status').textContent = '';
 mcpField('tools').textContent = '';
 mcpField('add').disabled = !state.ID || state.Borrowed;
 for (const id of ['edit','remove','test','inspect']) mcpField(id).disabled = !selected || state.Borrowed;
}
async function refreshMCP(preferred = mcpField('connections').value) {
 const revision = ++mcpReload;
 const projectID = state.ID;
 if (!projectID || state.Borrowed) { clearMCP(); return; }
 const connections = await api('mcp-connections');
 if (revision !== mcpReload || projectID !== state.ID) return;
 mcpConnections = connections;
 const list = mcpField('connections');
 list.replaceChildren(...connections.map(item=>new Option(item.Name,item.Name)));
 list.value = connections.some(item=>item.Name===preferred) ? preferred : connections[0]?.Name ?? '';
 renderMCP();
}
async function editMCP(editing) {
 const ProjectID = state.ID;
 const previous = editing ? mcpConnections.find(item=>item.Name===mcpField('connections').value) : undefined;
 const values = await ask({title:editing ? 'Edit MCP connection' : 'Add MCP connection',inputs:[
  {name:'Name',label:'Connection name',value:previous?.Name},
  {name:'Endpoint',label:'Streamable HTTP endpoint',value:previous?.Endpoint},
  {name:'TokenEnv',label:'Bearer token environment variable',value:previous?.TokenEnv,required:false}
 ],confirmLabel:'Stage Connection'});
 if (!values) return;
 await api('edit-mcp',{ProjectID,Name:previous?.Name ?? '',MCP:values});
 if (state.ID===ProjectID) await refreshMCP(values.Name);
}
async function removeMCP() {
 const ProjectID = state.ID;
 const Name = mcpField('connections').value;
 if (!await ask({title:`Remove ${Name}?`,confirmLabel:'Stage Removal'})) return;
 await api('edit-mcp',{ProjectID,Name});
 if (state.ID===ProjectID) await refreshMCP();
}
async function inspectMCP(tools) {
 const revision = mcpReload;
 const Name = mcpField('connections').value;
 mcpField('status').textContent = 'Connecting…';
 mcpField('tools').textContent = '';
 const stillSelected = ()=>revision===mcpReload && mcpField('connections').value===Name;
 try {
  const result = await api(tools ? 'inspect-mcp' : 'test-mcp',{Name});
  if (!stillSelected()) return;
  mcpField('status').textContent = tools ? `${result.length} advertised tools` : 'Connection initialized.';
  if (tools) mcpField('tools').textContent = result.map(tool=>[
   tool.name, tool.description, JSON.stringify(tool.inputSchema,null,2)
  ].filter(Boolean).join('\n')).join('\n\n');
 } catch (error) {
  if (stillSelected()) mcpField('status').textContent = error.message;
 }
}
const projectTabs = [
 ['project','Project','tree'],
 ['contexts','Briefs','brief'],
 ['provider','Models','model'],
 ['run-status','Run Status','run'],
 ['mcp','MCP','mcp'],
];
const leftTabs = [
 projectTabs[0],['browser','Classes'],['properties','Details'],
 projectTabs[2],projectTabs[1],projectTabs[4],projectTabs[3],
];
let providerConnections = [];
const projectHosts = new Map();
let modelConfigurationPending = false;

let projectViewHost;
function projectTab(id) {
 const host = document.createElement('div');
 host.className = 'project-tab-host';
 const panel = id === 'project' ? projectPanel() : null;
 if (panel) host.append(panel.element);
 projectHosts.set(id,host);
 return {element:host,init(){},dispose(){
  projectHosts.delete(id);
  if (panel) {
   panel.dispose();
   projectViewHost = undefined;
  }
 }};
}
function classDetailsPanel() {
 const properties = classPropertiesPanel(), methods = allMethodsPanel();
 const content = element('');
 content.classList.add('class-details');
 content.append(properties.element,methods.element);
 return {element:content,init(){},dispose(){properties.dispose();methods.dispose();}};
}
const components = {...Object.fromEntries(projectTabs.map(([id])=>[id,()=>projectTab(id)])),
 browser:browserPanel,properties:classDetailsPanel,
 editor:editorPanel,workspace:workspacePanel,transcript:transcriptPanel,'run-output':runOutputPanel,inspector:inspectorPanel,debugger:debuggerPanel,activity:activityPanel};
const layoutVersion = 14;
const permanentTab = 'permanent';
const workbench = document.querySelector('#workspace');
const modeMenu = document.querySelector('#workbench-mode');
const modeTabs = {
 AI:['provider','contexts','mcp'],
 Classes:['project','browser','properties'],
 Run:['run-status']
};
const modeFor = id=>Object.keys(modeTabs).find(mode=>modeTabs[mode].includes(id));
const tabMode = title=>modeFor(leftTabs.find(([,label])=>label===title)?.[0]);
function setMode(mode) {
 for (const button of modeMenu.querySelectorAll("button[data-mode]")) {
  button.setAttribute("aria-pressed", String(button.dataset.mode === mode));
 }
 workbench.dataset.mode = mode;
}
function switchMode(mode) {
 setMode(mode);
 const target = dock.getPanel(modeTabs[mode][0]);
 target.api.setActive();
 if (target.id==='project') activateProjectTab(target.id,'tree');
}
setMode('Classes');
modeMenu.addEventListener('click', event => {
 const mode = event.target.closest('button[data-mode]')?.dataset.mode;
 if (!mode) return;
 modeMenu.open = false;
 modeMenu.querySelector('summary').focus();
 switchMode(mode);
});

// Dockview closes focused tabs on Delete and Backspace, even with a custom renderer.
workbench.addEventListener('keydown', event => {
 if ((event.key === 'Delete' || event.key === 'Backspace') && event.target.matches('[role="tab"]')) {
  event.preventDefault();
  event.stopPropagation();
 }
}, {capture:true});

const dock = createDockview(workbench,{
 theme:themeNordSpaced,
 disableFloatingGroups:true,
 defaultTabComponent:permanentTab,
 getTabContextMenuItems:()=>[],
 getTabGroupChipContextMenuItems:()=>[],
 createTabComponent:()=>{
  const element = document.createElement('span');
  element.className = 'workspace-tab';
  return {element,init({title}) {
   element.textContent = title;
   const mode = tabMode(title);
   if (mode) element.dataset.mode = mode;
  }};
 },
 createComponent:({name})=>{
  if (!Object.hasOwn(components,name)) throw Error('Unknown panel');
  return components[name]();
 }
});
function configureProjectGroup() {
 const group = dock.getPanel('project').group;
 if (leftTabs.some(([id])=>dock.getPanel(id)?.group !== group) || group.panels.length !== leftTabs.length) throw Error('Invalid Workbench group');
 group.model.header.hidden = false;
 group.api.locked = true;
 const panel = group.activePanel;
 if (panel) activateProjectTab(panel.id);
}

function defaults() {
 for (const [index,[id,title]] of leftTabs.entries()) {
  dock.addPanel({id,component:id,title,renderer:'always',minimumWidth:230,inactive:index>0,
   position:id==='project' ? undefined : {referencePanel:'project',direction:'within',index}});
 }
 configureProjectGroup();
 dock.addPanel({id:'editor',component:'editor',title:'Editor',position:{referencePanel:'project',direction:'right'}});
 for (const [index,[id,title]] of [['workspace','Workspace'],['transcript','Transcript'],['run-output','Run Output'],['inspector','Inspector'],['debugger','Debugger'],['activity','Evaluations']].entries()) {
  dock.addPanel({id,component:id,title,renderer:'always',inactive:true,position:{referencePanel:'editor',direction:'within',index:index+1}});
 }
 const width = document.querySelector('#workspace').clientWidth;
 dock.getPanel('project').group.api.setSize({width: Math.max(230,Math.round(width * 0.37))});
 dock.getPanel('project').api.setActive();
 activateProjectTab('project');
 dock.getPanel('editor').api.setActive();
}
function migrateLayout(saved) {
 const data = saved.layout;
 const oldLeft = new Set([...leftTabs.map(([id])=>id),'creation','methods','transcript']);
 const oldProject = data.panels?.project;
 if (!oldProject) throw Error('Missing Project layout');
 let workbenchGroup;
 function clean(node) {
  if (node.type==='branch') {
   const children = node.data.map(clean).filter(Boolean);
   return children.length ? {...node,data:children} : undefined;
  }
  if (node.type!=='leaf') throw Error('Unknown group');
  const group = node.data;
  const retained = group.views.filter(id=>!oldLeft.has(id));
  if (group.views.includes('project')) workbenchGroup = group.id;
  if (!retained.length) return undefined;
  const activeView = retained.includes(group.activeView) ? group.activeView : retained[0];
  return {...node,data:{...group,views:retained,activeView}};
 }
 const editorGrid = clean(data.grid.root);
 if (!workbenchGroup || !editorGrid?.data.length) throw Error('Invalid legacy layout');
 const panels = Object.fromEntries(Object.entries(data.panels).filter(([id])=>!oldLeft.has(id)));
 for (const [id,title] of leftTabs) panels[id] = {...oldProject,id,title,contentComponent:id,renderer:'always'};
 const width=data.grid.width;
 const size=Math.round(width * 0.37);
 const groupID='j12-workbench';
 const workbenchNode={type:'leaf',size,data:{id:groupID,views:leftTabs.map(([id])=>id),activeView:'project'}};
 const remaining=width-size;
 const right=data.grid.orientation==='HORIZONTAL'
  ? editorGrid.data.map(node=>({...node,size:Math.round((node.size ?? width)*remaining/width)}))
  : [{...editorGrid,size:remaining}];
 const containsGroup = (node,id) => node.type==='leaf' ? node.data.id===id : node.data.some(child=>containsGroup(child,id));
 const activeGroup=containsGroup(editorGrid,data.activeGroup) ? data.activeGroup : groupID;
 return {...data,panels,activeGroup,
  grid:{...data.grid,orientation:'HORIZONTAL',root:{type:'branch',size:width,data:[workbenchNode,...right]}}};
}

function updateWorkbenchTabs(layout) {
 const legacyTabs = leftTabs.filter(([id])=>id!=='mcp');
 const ids = legacyTabs.map(([id])=>id);
 function reorder(node) {
  if (node.type==='branch') {
   node.data.forEach(reorder);
  } else if (node.data.views.includes('project')) {
   if (node.data.views.length!==ids.length || !ids.every(id=>node.data.views.includes(id))) throw Error('Invalid Workbench group');
   node.data.views = ids;
  }
 }
 for (const [id,title] of legacyTabs) layout.panels[id].title = title;
 reorder(layout.grid.root);
 return layout;
}

function insertSavedTab(layout, after, id, title) {
 function insert(node) {
  if (node.type==='branch') return node.data.some(insert);
  const index = node.data.views.indexOf(after);
  if (index<0) return false;
  node.data.views.splice(index+1,0,id);
  return true;
 }
 if (!insert(layout.grid.root)) throw Error('Missing reference panel');
 layout.panels[id] = {...layout.panels[after],id,title,contentComponent:id};
 return layout;
}

function restore() {
 try {
  const raw=storage.get(layoutKey);
  if(!raw){defaults();return;}
  if(raw.length>100000)throw Error();
  const saved=JSON.parse(raw);
  let data=saved.layout;
  if(!data?.grid || data.floatingGroups?.length || data.popoutGroups?.length || data.edgeGroups)throw Error();
  const migrate=[5,6,7,8,9,10,11,12,13].includes(saved.version);
  if(saved.version===10) data=updateWorkbenchTabs(data);
  else if(saved.version<10 && migrate) data=migrateLayout(saved);
  else if(!migrate && saved.version!==layoutVersion)throw Error();
  if(migrate && saved.version<12) insertSavedTab(data,'workspace','transcript','Transcript');
  if(migrate && saved.version<13) insertSavedTab(data,'transcript','run-output','Run Output');
  if(migrate && !data.panels.mcp) insertSavedTab(data,'contexts','mcp','MCP');
  const entries=Object.entries(data.panels ?? {});
  if(entries.length!==Object.keys(components).length || !entries.every(([id,p])=>Object.hasOwn(components,id) && p.id===id && p.contentComponent===id && (!p.tabComponent || p.tabComponent===permanentTab)))throw Error();
  dock.fromJSON(data);
  dock.getPanel('contexts').api.setTitle('Briefs');
  configureProjectGroup();
  const left = dock.getPanel('project').group;
  if (modeFor(left.activePanel?.id) !== 'Classes') dock.getPanel('project').api.setActive();
  setMode('Classes');
  if(dock.panels.length!==Object.keys(components).length)throw Error();
  if(migrate) storage.set(layoutKey,JSON.stringify({version:layoutVersion,layout:dock.toJSON()}));
 }catch {dock.clear();defaults();storage.remove(layoutKey);report('Invalid or incompatible layout reset.',true);}
}
restore();
// Tool containers are persistent; documents close through the guarded toolbar.
subscriptions.push(dock.onDidLayoutChange(()=>{
 if (Object.keys(components).every(id=>dock.getPanel(id))) {
  storage.set(layoutKey,JSON.stringify({version:layoutVersion,layout:dock.toJSON()}));
 }
}));
async function resetLayout() {
 if(dirty() && !await ask({title:'Reset layout?',text:'Editor drafts and undo history will be kept.',confirmLabel:'Reset Layout'}))return;
 // Layout reset is intentional disposal. Preserve the current document and undo history.
	const saved=editor.state, savedWorkspace=workspaceEditor.state, identity=buffer(), base=baseline;
 const inspection = inspectorContent.querySelector('#object-preview').textContent;
 suppress=true;dock.clear();defaults();setMode('Classes');suppress=false;
 inspectorContent.querySelector('#object-preview').textContent = inspection;
	fields.identifier.value=identity.Identifier;fields.version.value=identity.Version;
	if(sourceDefinition){fields.className.value=sourceDefinition.class;fields.superclass.value=sourceDefinition.superclass;fields.classVariables.value=(sourceDefinition?.classVariables??[]).join(' ');fields.slots.value=sourceDefinition.slots.join(' ');}
	editor.setState(saved);workspaceEditor.setState(savedWorkspace);baseline=base;changed();renderState(state);
	storage.set(layoutKey,JSON.stringify({version:layoutVersion,layout:dock.toJSON()}));
 refresh().catch(error=>report(error.message,true));
}
document.querySelector('#reset').onclick=resetLayout;
function activateProjectTab(id, view) {
 const entry = projectTabs.find(([tab])=>tab===id);
 const host = projectHosts.get(id);
 if (!entry || !host || !projectContent) return;
 if (projectViewHost !== id || view) {
  host.append(projectContent);
  projectViewHost = id;
  showProjectView(view ?? entry[2]);
 }
 if (id==='contexts') { renderBriefOptions(); void refreshBriefLearning(); }
 if (id==='mcp') void refreshMCP().catch(error=>report(error.message,true));
 if (id==='provider' && modelConfiguration === undefined) loadModelConfiguration();
}
function selectProjectView(view) {
 const id = projectTabs.find(([, ,defaultView])=>defaultView===view)?.[0] ?? 'project';
 setMode(modeFor(id));
 activateProjectTab(id,view);
 dock.getPanel(id).api.setActive();
}
subscriptions.push(dock.onDidActivePanelChange(({panel})=>{
 const mode = modeFor(panel?.id);
 if (mode) setMode(mode);
 activateProjectTab(panel?.id);
}));

async function switchProject(command, Name, Source) {
 if (command==='open' && state.Path?.split(/[\\/]/).pop()===Name) {
  selectProjectView(state.Borrowed ? 'run' : 'tree');
  report(`${Name} is open. ${state.Borrowed ? 'Check Run Status for the current execution.' : 'Select a staged class in Project View.'}`);
  return;
 }
 const switching = Boolean(state.ID);
 const copy = command === 'copy-project';
 if (!(await closeProject(Name,copy ? ()=>api(command,{Name,Source}) : undefined))) return;
 try {
  const opened = await api(copy ? 'open' : command,{Name});
  documentProject = opened.ID;
  renderState(opened);
  selectProjectView('tree');
  report(command!=='open' ? `Created ${Name}.` : `Opened ${Name}.`);
 } catch (error) {
  if (switching) throw Error(`The previous project was closed. Could not open ${Name}: ${error.message}`);
  throw error;
 }
}

async function manageProjects() {
 const names = await api('list');
 const dialog = document.querySelector('#project-manager-dialog');
 const form = dialog.querySelector('form');
 const existing = form.elements.existing;
 const filename = form.elements.filename;
 const error = form.querySelector('[data-error]');
 const create = form.querySelector('[value="create"]');
 const current = state.Path?.split(/[\\/]/).pop();
 form.querySelector('#managed-project').textContent = current ? `Open project: ${current}` : 'No project is open.';
 const choices = names.map(name=>new Option(name===current ? name+' (open)' : name,name));
 existing.replaceChildren(...choices);
 existing.value = names.includes(current) ? current : names[0] ?? '';
 existing.disabled = names.length===0;
 form.querySelector('[data-empty]').hidden = names.length>0;
 form.querySelector('[value="open"]').disabled = existing.disabled;
 const remove = form.querySelector('[value="delete"]');
 const copy = form.querySelector('[value="copy-project"]');
 const updateSelection = () => {
  remove.disabled = !existing.value || existing.value === current;
  copy.disabled = !existing.value;
 };
 existing.onchange = updateSelection;
 updateSelection();
 form.querySelector('[value="save"]').disabled = !state.ID || state.Borrowed;
 form.querySelector('[value="close"]').disabled = !state.ID;
 filename.value = '';
 error.hidden = true;
 form.onsubmit = event=>{
  const command = event.submitter?.value;
  if (!command) {
   event.preventDefault();
   return;
  }
  if (command!=='create' && command!=='copy-project') return;
  const name = filename.value.trim();
  const invalid = !name.endsWith('.db') || /[\\/:]/.test(name) || name.startsWith('.');
  error.textContent = invalid ? 'Enter a project filename ending in .db.'
   : names.includes(name) ? name+' already exists. Select it and choose Open.' : '';
  error.hidden = !error.textContent;
  if (!error.hidden) {
   event.preventDefault();
   filename.focus();
  }
 };
 filename.onkeydown = event=>{
  if (event.key!=='Enter' || event.isComposing) return;
  event.preventDefault();
  form.requestSubmit(create);
 };
 dialog.returnValue = 'cancel';
 const command = await new Promise(resolve=>{
  dialog.addEventListener('close',()=>resolve(dialog.returnValue),{once:true});
  dialog.showModal();
 });
 switch (command) {
  case 'create': await switchProject(command,filename.value.trim()); break;
  case 'copy-project': await switchProject(command,filename.value.trim(),existing.value); break;
  case 'open': if (existing.value) await switchProject(command,existing.value); break;
  case 'save':
   await api('save');
   report(dirty() || workspaceChanged() ? 'Project saved. Editor drafts are still in your browser.' : 'Project saved.');
   break;
  case 'close': if (await closeProject()) report('Project closed.'); break;
  case 'delete': {
   const Name = existing.value;
   if (!Name || Name === current) break;
   if (await ask({
    title:`Delete ${Name}?`,
    text:'This permanently deletes the saved project database.',
    confirmLabel:'Delete Project',
   })) {
    await api('delete-project',{Name});
    report(`Deleted ${Name}.`);
   }
   await manageProjects();
   break;
  }
 }
}
document.querySelector('#project-manager').onclick = ()=>action(manageProjects);

function aiField(id){return projectContent.querySelector('#'+id);}
function selectedProvider(){return providerConnections.find(p=>p.ID===aiField('model-providers').value);}

function renderModelConfiguration(preferred) {
 const providers = aiField('model-providers');
 const selection = preferred ?? (providers.value || modelConfiguration?.Connection);
 providers.replaceChildren(...providerConnections.map(connection=>new Option(
  connection.ID==='environment' ? connection.Provider : connection.ID,connection.ID,false,connection.ID===selection)));
 if (!providers.value && providers.options.length) providers.selectedIndex = 0;
 providers.disabled = !providers.options.length;
 renderProviderModels();
 const agents = aiField('agent-list');
 const names = modelConfiguration?.Agents ?? [];
 agents.replaceChildren(...names.map((name,i)=>new Option(i===0?name+' (default)':name,name)));
 if (names.length) agents.selectedIndex=0;
 agents.disabled=!names.length;
 aiField('acp-configuration').textContent=modelConfiguration?.AgentError || (names.length?'':'Add a trusted local ACP adapter.');
 renderAgentButtons();
}

function renderAgentButtons(){
 const name=aiField('agent-list').value;
 aiField('default-agent').disabled=!name || name===modelConfiguration?.Agents?.[0];
 aiField('remove-agent').disabled=!name;
}

function renderProviderModels() {
 const provider = selectedProvider();
 const models = aiField('provider-models');
 const active = modelConfiguration?.Connection || 'environment';
 const current = modelConfiguration?.Model;
 const available = provider?.Models ?? (provider && provider.ID===active && current ? [current] : []);
 models.replaceChildren(...available.map(model=>new Option(model,model)));
 if (available.length) models.selectedIndex=Math.max(0,provider.ID===active?available.indexOf(current):-1);
 models.disabled = !available.length;
 aiField('refresh-models').disabled = !provider?.Configured;
 aiField('default-model').disabled = !provider?.Configured || !models.value;
 aiField('provider-key').disabled=aiField('remove-provider').disabled=!provider||provider.ID==='environment';
 aiField('model-configuration').textContent = modelConfiguration === undefined
  ? 'Checking host configuration…' : !provider ? 'Register a connection or configure OpenAI at launch.'
  : !provider.Configured ? 'Enter a session API key to use this connection.'
  : provider.Models?.length===0 ? 'No models returned.' : '';
 aiField('model-default').textContent=current?'Default · '+active+' / '+current:'No default model selected.';
}

async function readProviders(preferred) {
 [modelConfiguration,providerConnections]=await Promise.all([api('model-configuration'),api('providers')]);
 renderModelConfiguration(preferred);
}

function loadModelConfiguration() {
 if (modelConfigurationPending) return;
 modelConfigurationPending = true;
 readProviders().catch(error=>{
  aiField('model-configuration').textContent = 'Could not read host configuration.';
  report(error.message,true);
 }).finally(()=>{modelConfigurationPending = false;});
}

async function discoverProvider(Name) {
 aiField('model-configuration').textContent='Retrieving models…';
 aiField('refresh-models').disabled=true;
 try {return await api('refresh-models',{Name});}
 finally {await readProviders(Name);}
}

async function chooseDefaultModel(Name,Model){
 await api('default-model',{Name,Model});
 await readProviders(Name);
 report('Default model updated for subsequent requests.');
}

async function setupProvider(existing){
 const details=existing ? {Name:existing.ID,Base:existing.Base} : await ask({
  title:'Add provider · 1 of 3',text:'Enter an OpenAI or compatible Responses API endpoint. Settings apply to all projects.',
  inputs:[{name:'Name',label:'Connection name',placeholder:'Personal'},
   {name:'Base',label:'API base URL',value:'https://api.openai.com/v1'}],confirmLabel:'Next'
 });
 if(!details)return;
 const Name=details.Name.trim(),Base=details.Base.trim();
 if(!existing&&providerConnections.some(p=>p.ID===Name))throw Error('Connection already exists. Choose Set API key to update it.');
 const key=await ask({title:existing?'Set API key':'API key · 2 of 3',text:Name+' will send the key to '+Base+'. The key stays in memory until STAI stops or the provider is removed.',
  inputs:[{name:'Credential',label:'Session API key',type:'password'}],confirmLabel:'Retrieve models'});
 if(!key)return;
 if(!key.Credential.trim())throw Error('Enter an API key.');
 await api('register-provider',{Name,Base,Credential:key.Credential});
 const models=await discoverProvider(Name);
 if(!models.length)return;
 const choice=await ask({title:'Default model · 3 of 3',text:'Choose a model supporting the Responses API for Model complete:. Cancel to keep the provider without changing the default.',
  inputs:[{name:'Model',label:'Model',value:models.includes(modelConfiguration.Model)?modelConfiguration.Model:models[0],
   options:models.map(value=>({value,label:value}))}],confirmLabel:'Use model'});
 if(choice)await chooseDefaultModel(Name,choice.Model);
}

async function removeProvider(){
 const Name=selectedProvider()?.ID;
 if(!Name||!await ask({title:'Remove provider?',text:'Forget '+Name+' and its session key for all projects. The startup model will resume if this was the default.',confirmLabel:'Remove provider'}))return;
 await api('remove-provider',{Name});
 await readProviders();
}

async function setupAgent(){
 const agent=await ask({
  title:'Add ACP agent · 1 of 2',
  text:'Use a name like Claude or Claude_2. Enter the full path to a trusted ACP adapter on the STAI host. It runs with your account permissions.',
  inputs:[{name:'Name',label:'Agent name',placeholder:'Claude'},
   {name:'Command',label:'Absolute executable path',placeholder:'/opt/homebrew/bin/claude-agent-acp'}],
  confirmLabel:'Next',
  validate:({Name,Command})=>api('check-agent',{Adapter:{Name:Name.trim(),Command:Command.trim()}})
 });
 if(!agent)return;
 const Adapter={Name:agent.Name.trim(),Command:agent.Command.trim()};
 const options=await ask({
  title:'Launch settings · 2 of 2',
  text:'Trust '+Adapter.Name+' at '+Adapter.Command+' for all projects? Both fields are optional. Settings are saved. Enter variable names only, separated by spaces or commas. Never enter secret values.',
  inputs:[{name:'Args',label:'Optional arguments as a JSON list',required:false,placeholder:'["--stdio"]'},
   {name:'Env',label:'Optional environment variable names',required:false,placeholder:'ANTHROPIC_API_KEY'}],
  confirmLabel:'Add agent',
  validate:({Args,Env})=>{
   const invalid=Error('Arguments must be a JSON list of strings such as ["--stdio"].');
   try{Adapter.Args=JSON.parse(Args.trim()||'[]');}catch{throw invalid;}
   if(!Array.isArray(Adapter.Args)||!Adapter.Args.every(arg=>typeof arg==='string'&&!arg.includes('\0')))throw invalid;
   Adapter.Env=Env.split(/[\s,]+/).filter(Boolean);
   const index=Adapter.Env.findIndex(key=>!/^[A-Za-z_][A-Za-z0-9_]*$/.test(key));
   if(index>=0)throw Error('Environment variable name '+(index+1)+' is invalid. Enter names like ANTHROPIC_API_KEY without values, dollar signs or quotes.');
  }
 });
 if(!options)return;
 await api('add-agent',{Adapter});
 await readProviders();
 aiField('agent-list').value=Adapter.Name;
 renderAgentButtons();
 report('Agent registered. It starts when a session opens.');
}

async function changeAgent(remove){
 const Name=aiField('agent-list').value;
 if(!Name)return;
 if(remove&&!await ask({title:'Remove agent?',text:'Remove '+Name+' for future sessions across all projects? Startup agents are disabled locally. The executable stays installed.',confirmLabel:'Remove agent'}))return;
 await api(remove?'remove-agent':'default-agent',{Name});
 await readProviders();
}

const demosMenu = document.querySelector('#demos-menu');
const onDemo = (id, handler) => {
 demosMenu.querySelector('#'+id).onclick = ()=>{
  demosMenu.open = false;
  demosMenu.querySelector('summary').focus();
  action(handler);
 };
};
onDemo('bank',async()=>{
 await api('stage-bank');
 await refresh();
 selectProjectView('run');
 report('DemoBank staged. Run DemoApplication and choose Fetch. A configured model is required.');
});
window.addEventListener('beforeunload',event=>{if(dirty() || workspaceChanged() || state.Dirty){event.preventDefault();event.returnValue='';}});
const learningStatusTimer = setInterval(()=>{
 if (projectViewHost==='contexts' && !state.Borrowed && briefDraft?.Identifier) {
  const projectID = state.ID;
  void api('navigation').then(value=>{
   if (state.ID !== projectID || state.Borrowed || projectViewHost !== 'contexts') return;
   catalog = value;
   renderBriefOptions();
   const history = projectContent.querySelector('#brief-history');
   const versions = catalog.Briefs.filter(item=>item.Identifier===briefDraft?.Identifier);
   if (history.options.length !== versions.length) {
    history.replaceChildren(...versions.map(item=>new Option('Revision '+item.Version,item.Version)));
    history.value = String(briefDraft?.Version);
   }
   return refreshBriefLearning();
  }).catch(()=>{});
 }
},2000);
subscriptions.push({dispose(){clearInterval(learningStatusTimer);}});
const source=new EventSource('/events?token='+encodeURIComponent(token));
source.addEventListener('workspace',event=>{
 const update = JSON.parse(event.data);
 const projectChanged = update.state.ID !== state.ID;
 const stateChanged = JSON.stringify(update.state) !== JSON.stringify(state);
 if (projectChanged) {
  if (interactionDialog.open) { interactionView = undefined; interactionDialog.close(); }
  lastInterfaceRun = undefined;
  observedPreview = undefined;
  renderTranscript("");
  inspectorContent.querySelector('#object-preview').textContent = 'No result produced.';
 }
 if (stateChanged) renderState(update.state,false);
 latestRun = update.run;
 pendingFileWrite = update.fileWrite;
 latestOutcome = update.preview;
 if (update.run?.State === 'succeeded' && latestOutcome?.class === 'UIPanel' &&
     update.state.Borrowed && lastInterfaceRun !== update.run.SubmittedAt) {
  lastInterfaceRun = update.run.SubmittedAt;
  action(async()=>renderInteraction(await api('run-ui',{RunID:update.run.ID,ProjectID:update.state.ID})));
 }
 renderTranscript(update.transcript ?? "");
 modelOutputText = update.modelOutput ?? "";
 renderRunOutput();
 renderProjectTree();
 renderBriefOptions();
 renderRunStatus();
 renderEvaluation();
 activityContent.querySelector('#connection').textContent='Notifications connected.';
 if (update.run && update.preview && observedPreview !== update.run.SubmittedAt) {
  observedPreview = update.run.SubmittedAt;
  inspectorContent.querySelector('#object-preview').textContent = JSON.stringify(update.preview,null,2);
 }
 const diagnosticRun = update.run?.SubmittedAt;
 if (update.run?.Error && diagnosticRun !== selectedDiagnostic) {
  selectedDiagnostic = diagnosticRun;
  const match = update.run.Error.match(/(?:^|\n)([^\s]+) ([^\s]+@\d+):(\d+):(\d+):/);
  if (match && !dirty() && !(inspectedExecution && dock.getPanel('activity').api.isActive)) {
   const [, documentName, revision, lineNumber, column] = match;
   const current = `${fields.identifier.value}@${fields.version.value}`;
   if (revision === current) {
    const methodIndex = sourceDefinition?.methods.findIndex(method => method.selector === documentName);
    if (methodIndex >= 0 && methodIndex !== activeMethodIndex) {
     activeProtocol = sourceDefinition.methods[methodIndex].protocol;
     selectMethod(methodIndex);
    }
    const target = documentName === 'workspace' ? (!workspaceChanged() ? workspaceEditor : null)
     : sourceDefinition?.methods[activeMethodIndex]?.selector === documentName ? editor : null;
    if (target) {
     dock.getPanel(documentName === 'workspace' ? 'workspace' : 'editor').api.setActive();
     const line = target.state.doc.line(Math.min(Number(lineNumber), target.state.doc.lines));
     const characters = Array.from(line.text);
     const from = line.from + characters.slice(0, Number(column) - 1).join('').length;
     const width = characters[Number(column) - 1]?.length ?? 0;
     target.dispatch({selection: {anchor: from, head: from + width}});
    }
   }
  }
  report(update.run.Error,true);
 }
});
source.onerror=()=>{if(activityContent)activityContent.querySelector('#connection').textContent='Disconnected; native runs are not cancelled. Reconnecting…';};
source.addEventListener('stopped',()=>{source.close();report('Server stopped. Browser buffers remain local; staged project changes were not automatically saved.',true);});
window.addEventListener('pagehide',()=>{source.close();for(const subscription of subscriptions)subscription.dispose();dock.dispose();});
refresh().then(()=>{if(message.dataset.error!=='true')report(state.ID ? 'Project is open. Select a staged class in Project View.' : 'Ready. Create or open a local project.');}).catch(error=>report(error.message,true));
// Expose layout/editor handles for reproducible interaction tests and local diagnostics.
window.workspaceUI={get dock(){return dock;},get editor(){return editor;},get workspaceEditor(){return workspaceEditor;},get state(){return state;},source,dirty};
