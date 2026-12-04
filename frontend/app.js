import {createDockview, themeGithubLightSpaced} from 'dockview';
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
let selectedContexts = [];
let activeRunContext;
let contextDraft, cancellingRun, pendingFileWrite, lastAcceptedResult;
let catalog = {}, modelConfiguration, inspectedExecution, inspectedAgent, latestOutcome;
let sourceDefinition, activeMethodIndex=0, activeProtocol, selectedDiagnostic, observedPreview;
let transcriptContent, transcriptText = "";
let propertiesContent, allMethodsContent;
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
	return {Kind:fields.kind?.value ?? 'query', Identifier:fields.identifier?.value ?? 'example', Version:Number(fields.version?.value ?? 1), Text};
}
function dirty() {return JSON.stringify(buffer()) !== JSON.stringify(baseline);}
function workspaceChanged() {
 return Boolean(sourceDefinition && workspaceEditor && workspaceEditor.state.doc.toString() !== sourceDefinition.workspace);
}
function ask({title, text = '', inputs = [], confirmLabel}) {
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
 container.replaceChildren(...inputs.map(({name,label,value = '',options},index)=>{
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
  input.name = name;
  input.value = value;
  input.required = true;
  input.autofocus = index === 0;
  input.addEventListener('keydown',event=>{
   if (options || event.key !== 'Enter' || event.isComposing) return;
   event.preventDefault();
   form.requestSubmit(accept);
  });
  field.append(input);
  return field;
 }));
 accept.textContent = confirmLabel;
 dialog.returnValue = 'cancel';
 return new Promise(resolve=>{
  dialog.addEventListener('close',()=>{
   resolve(dialog.returnValue === 'confirm' ? Object.fromEntries(new FormData(form)) : null);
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
	if(sourceDefinition&&fields.className&&fields.protocol){sourceDefinition.class=fields.className.value;sourceDefinition.superclass=fields.superclass.value;sourceDefinition.slots=fields.slots.value.split(',').map(value=>value.trim()).filter(Boolean);if(sourceDefinition.methods?.[activeMethodIndex]){sourceDefinition.methods[activeMethodIndex].protocol=fields.protocol.value;sourceDefinition.methods[activeMethodIndex].selector=fields.selector.value;}}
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
 suppress = true;
 fields.kind.value = value.Kind; fields.identifier.value = value.Identifier;fields.version.value = value.Version;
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
  if (Number.isInteger(draft.activeMethodIndex) && sourceDefinition.methods[draft.activeMethodIndex]) {
   activeMethodIndex = draft.activeMethodIndex;
  }
 }
 const method = sourceDefinition?.methods[activeMethodIndex];
 activeProtocol = method?.protocol;
 const sourceText = sourceDefinition ? (method?.source ?? '') : value.Text;
	// Intentional document replacement after load/discard; routine updates never enter here.
	editor.setState(makeState(sourceText));
	if(fields.className){fields.className.value=sourceDefinition?.class??'';fields.superclass.value=sourceDefinition?.superclass??'';fields.slots.value=(sourceDefinition?.slots??[]).join(',');fields.protocol.value=method?.protocol??'';fields.selector.value=method?.selector??'';contentVisibility();}
	if(workspaceEditor)workspaceEditor.setState(makeState(workspace));
 baseline = sourceDefinition && base.Text === value.Text
  ? {...base, Text:JSON.stringify({...JSON.parse(value.Text), slots: sourceDefinition.slots ?? []})} : base;
 suppress = false;if(persist)changed();
}
function contentVisibility(){
 const methods = document.querySelector('#method-properties');
 if (methods) methods.hidden = !sourceDefinition;
}
function makeState(doc) {
 return EditorState.create({doc,extensions:[EditorState.tabSize.of(4),indentUnit.of('    '),lineNumbers(),drawSelection(),history(),keymap.of([indentWithTab,...defaultKeymap,...historyKeymap]),EditorView.lineWrapping,EditorView.updateListener.of(update=>{if(update.docChanged)changed();})]});
}
function selectMethod(index, force = false) {
 dock.getPanel('editor').api.setActive();
 if (force || index !== activeMethodIndex) {
  activeMethodIndex = index;
  const method = sourceDefinition.methods[index];
  editor.setState(makeState(method.source));
  fields.protocol.value = method.protocol;
  fields.selector.value = method.selector;
  changed();
 }
 editor.focus();
}
async function loadClass(item) {
 const ProjectID = state.ID;
 const sameRevision = fields.kind.value === 'query' && fields.identifier.value === item.Identifier &&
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
  inputs:[{name:'name',label:'Class name'},{name:'superclass',label:'Superclass',value:defaultSuperclass,options}]
 });
 if (!result) return;
 const name = result.name.trim();
 const superclass = result.superclass.trim();
 if (!/^[\p{L}_][\p{L}\p{N}_]*$/u.test(name) || name === 'Object' || classes.some(item=>item.Class===name)) {
  throw Error('Choose a unique Smalltalk class name.');
 }
 if (!classes.some(item=>item.Class===superclass && item.CanSubclass)) throw Error('Choose an eligible superclass.');
 await logDraft("created class draft",name);
 const definition = {schema,class:name,superclass,slots:[],methods:[],workspace:`${name} new`};
 documentProject = state.ID;
 setBuffer({Kind:'query',Identifier:`class.${name}`,Version:1,Text:JSON.stringify(definition)},baseline);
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
 fields.protocol.value = method?.protocol ?? '';
 fields.selector.value = method?.selector ?? '';
 changed();
 report('Draft updated. Stage class changes, then Save Project to keep them.');
}
function renderBuiltinReference() {
 const entries = classes.find(item => item.Class === selectedBuiltin && item.Builtin)?.Methods ?? [];
 if (builtinReference) builtinReference.closest('.editor-panel').classList.toggle('show-builtin-reference', !!selectedBuiltin);
 if (!selectedBuiltin) return;
 const protocols = [...new Set(entries.map(entry => entry.Protocol))];
 if (!protocols.includes(builtinProtocol)) builtinProtocol = protocols[0];
 const methods = entries.filter(entry => entry.Protocol === builtinProtocol);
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
  builtinReference.textContent = method
   ? `${method.Header}\n    " ${method.Description}\n    Implemented internally by the runtime (${method.Owner}). "`
   : 'No runtime methods.';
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
 const signature = JSON.stringify([state.ID,catalog,latestRun?.ID,latestRun?.State,latestRun?.SubmittedAt,
  documentProject,fields.kind?.value,fields.identifier?.value,fields.version?.value,
  inspectedAgent?.Identifier,inspectedAgent?.Version,inspectedExecution?.Name,inspectedExecution?.current]);
 if (tree.dataset.signature === signature) return;
 tree.dataset.signature = signature;
 const focusKey = tree.contains(document.activeElement) ? document.activeElement.dataset.treeKey : undefined;
 const queries = (catalog.Queries ?? []).map(ref => projectLeaf(['query',ref.Identifier], ref.Identifier,
  documentProject === state.ID && fields.kind?.value === 'query' &&
   fields.identifier?.value === ref.Identifier && fields.version?.valueAsNumber === ref.Version,
  () => loadClass(ref)));
 const agents = (catalog.Agents ?? []).map(ref => projectLeaf(['agent',ref.Identifier], ref.Identifier,
  inspectedAgent?.Identifier === ref.Identifier && inspectedAgent?.Version === ref.Version,
  () => inspectAgent(ref)));
 const latestContexts = new Map((catalog.Contexts ?? []).map(ref=>[ref.Identifier,ref]));
 const contexts = [...latestContexts.values()].map(ref=>projectLeaf(['context',ref.Identifier],ref.Identifier,
  contextDraft?.Identifier === ref.Identifier,()=>openContext(ref)));
 contexts.push(projectLeaf(['context-new'],'New Context…',false,()=>openContext()));
 const executions = (catalog.Saved ?? []).map(name => projectLeaf(['saved',name], `Saved · ${Object.hasOwn(catalog.Labels ?? {},name) ? catalog.Labels[name] : name}`,
  inspectedExecution?.Name === name, () => inspectSavedExecution(name)));
 if (latestRun) executions.unshift(projectLeaf(['current'], `Run ${latestRun.ID} (${latestRun.State})`, inspectedExecution?.current,
  () => showExecution({current:true})));
 if (state.ID) {
  tree.replaceChildren(projectList('Queries',queries),projectList('Agents',agents),projectList('Contexts',contexts),projectList('Executions',executions));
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

function contextChanged() {
 return Boolean(contextDraft && (contextDraft.Text !== projectContent.querySelector('#context-text').value ||
  contextDraft.Identifier !== projectContent.querySelector('#context-name').value.trim()));
}

async function openContext(ref) {
 if (state.Borrowed) throw Error('Finish the current run before editing Contexts.');
 if (contextChanged() &&
     !await ask({title:'Discard the Context draft?',confirmLabel:'Discard Draft'})) return;
 contextDraft = ref ? await api('read',{Revision:{Kind:'context',...ref}})
  : {Kind:'context',Identifier:'',Version:0,Text:''};
 projectContent.querySelector('#context-name').value = contextDraft.Identifier;
 projectContent.querySelector('#context-name').readOnly = Boolean(ref);
 projectContent.querySelector('#context-text').value = contextDraft.Text;
 const history = projectContent.querySelector('#context-history');
 history.replaceChildren(...(catalog.Contexts ?? []).filter(item=>item.Identifier === contextDraft.Identifier)
  .map(item=>new Option('Revision '+item.Version,item.Version)));
 history.value = String(contextDraft.Version);
 history.hidden = !ref;
 showProjectView('context');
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
 if (heading.textContent !== title) heading.textContent = title;
 if (output.textContent !== text) output.textContent = text;
}

function renderInspector() {
 if (!inspectorContent) return;
 const definition = inspectorContent.querySelector('#agent-definition');
 definition.hidden = !inspectedAgent;
 inspectorContent.querySelector('#object-preview').hidden = !!inspectedAgent;
 definition.textContent = inspectedAgent
  ? `Agent ${inspectedAgent.Identifier}@${inspectedAgent.Version}\n\n${inspectedAgent.Text}` : '';
}

function renderNavigation() {
 const definition = sourceDefinition;
 if (methodPath) methodPath.textContent = [definition?.class,definition?.methods[activeMethodIndex]?.protocol,definition?.methods[activeMethodIndex]?.selector].filter(Boolean).join(' › ') || 'Source';
 renderProjectTree();
 const methods = selectedBuiltin ? [] : definition?.methods ?? [];
 const protocols = selectedBuiltin ? [] : [...new Set([...extraProtocols,...methods.map(method => method.protocol)])];
 if (classList) {
  const available = [...classes];
  if (definition && !available.some(item=>item.Class===definition.class)) {
   available.push({Class:definition.class,Superclass:definition.superclass,Version:0});
  }
  const parents = new Map(available.map(item=>[item.Class,item.Superclass]));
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
   available.filter(child=>child.Superclass===item.Class).forEach(child=>add(child,children,depth + 1));
   siblings.push(treeItem(button, item.Class, JSON.stringify(['class', state.ID, item.Class]), children, depth === 0));
  }
  available.filter(item=>!parents.has(item.Superclass)).forEach(item=>add(item,rows));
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
  const buttons = methods.flatMap((method, index) => method.protocol === activeProtocol
   ? [navigationButton(method.selector, index === activeMethodIndex, () => selectMethod(index))] : []);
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
   'project is borrowed; release execution before project access': 'A run is holding the project open. Use Finish run in Settings → Run Status, or choose Close Project to finish it and close.',
   'project has staged changes; save or explicitly discard them': 'The project now has unsaved changes. Try again to choose whether to save them.',
   'close the current project first': 'A project is already open. Choose Open Project again to switch.'
  };
  throw Error(hints[value.error] ?? value.error);
 }
 return value;
}
async function refresh() {
 const next = await api('state');
 const names = await api('list');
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
    const nextClasses = await api('classes',identity);
    if (state.ID === next.ID) {
     classes = nextClasses;
     renderNavigation();
    }
   }
  } catch (error) {
   const current = await api('state');
   if (current.ID === next.ID && !current.Borrowed) throw error;
  }
 }
 const select = projectContent.querySelector('#files');
 const selected = select.value;
 select.replaceChildren(...names.map(name=>{const option=document.createElement('option');option.value=name;option.textContent=name;return option;}));
 if (names.includes(selected)) select.value = selected;
 else if (names.length === 1) select.value = names[0];
}
function renderState(next, recover = true) {
 if (state.ID !== next.ID) {
  branchExpansion.clear();
  classes = [];
  catalog = {};
  contextDraft = cancellingRun = pendingFileWrite = lastAcceptedResult = undefined;
  selectedContexts = [];
  activeRunContext = undefined;
  projectContent.querySelector("#run-document").value = "";
  if (projectView === "context") showProjectView("tree");
  renderTranscript("");
  latestRun = latestOutcome = inspectedExecution = inspectedAgent = selectedBuiltin = undefined;
  renderEvaluation();
  renderInspector();
 }
 if (state.DataDirectory !== next.DataDirectory || state.ID !== next.ID) {
  projectContent.querySelector('#data-directory').value = next.DataDirectory ?? '';
 }
 state = next;
 renderProjectTitle();
 renderNavigation();
 renderRunStatus();
 projectContent.querySelector('#project-state').textContent = next.Path ? `${next.Path.split(/[\\/]/).pop()}\n${next.Borrowed ? 'A run is holding the project open.' : next.Dirty ? 'Unsaved project changes.' : 'Project saved.'}` : 'No project open.';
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

async function closeProject(destination) {
 const current = await api('state');
 if (!current.ID) return true;
 if (current.ID !== state.ID || (documentProject && documentProject !== current.ID)) {
  throw Error('The active project changed in another tab. Refresh and try again.');
 }
 if (contextChanged() && !await ask({title:'Discard the unstaged Context draft?',confirmLabel:'Discard Draft'})) return false;
 const hasDraft = dirty() || workspaceChanged();
 const choice = current.Borrowed || current.Dirty || hasDraft
  ? await confirmProjectExit(destination,current,hasDraft) : 'continue';
 if (choice === 'cancel') return false;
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

const projectViewTitles = {tree:'Project', files:'Project Files', demo:'Demo', run:'Run Status', model:'Provider and Model', context:'Context Editor', data:'Data Sources'};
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

function isModelExample() {
 return ['review-notes-model','review-notes-model-risks','review-notes-model-follow-ups','markdown-preprocessor','markdown-reviewer'].includes(fields.identifier?.value);
}

function renderRunStatus() {
 if (!projectContent) return;
 const current = latestRun;
 const active = ['queued','running','verifying'].includes(current?.State);
 const stopping = active && Boolean(cancellingRun) && cancellingRun === current.SubmittedAt;
 const reference = ref => ref?.Identifier ? `${ref.Identifier}@${ref.Version}` : '';
 const run = current ? `Run ${current.ID} (${stopping ? 'cancelling' : current.State})` : 'No run yet.';
 const execution = current?.Model || (current?.Agent?.Identifier === 'openai-smalltalk' ? 'OpenAI' : current?.Agent ? 'Local' : '');
 projectContent.querySelector('#run-state').textContent = current
  ? [run, reference(current.Query), execution].filter(Boolean).join(' · ')
  : run;
 const stillOpen = state.ID ? 'The project is open.' : 'Open or create a project to run a query.';
 const guidance = {
  queued:'Waiting for the local worker to start the query. No model request has been sent.',
  running:'The query is executing. A model query can wait for its provider response.',
  verifying:'Checking the result.',
  succeeded:state.Borrowed ? 'Finish the run to unlock the project, then accept the verified result.'
   : 'Accept the verified result, then save the project to keep it.',
  cancelled:state.Borrowed ? 'Cancellation is complete. Returning access to the project…' : `Run cancelled. ${stillOpen}`,
  failed:state.Borrowed ? 'Run failed. Returning access to the project…' : `Run failed. ${stillOpen} See Evaluations for details.`
 };
 projectContent.querySelector('#run-guidance').textContent = stopping
  ? 'Waiting for the current operation to stop. The project stays open.'
  : guidance[current?.State] ?? stillOpen;
 const selected = projectContent.querySelector('#run-query');
 selected.textContent = documentProject === state.ID && fields.identifier?.value
  ? `Selected query: ${fields.identifier.value}@${fields.version.value}`
  : 'Select a staged query in Project View.';
 const available = !!state.ID && !state.Borrowed;
 projectContent.querySelector('#context-stage').disabled = !available;
 projectContent.querySelector('#set-data-directory').disabled = !available;
 const writeButton = projectContent.querySelector('#apply-file-write');
 writeButton.hidden = !available || !pendingFileWrite || current?.State !== 'succeeded';
 projectContent.querySelector('#file-write-path').textContent = writeButton.hidden ? '' : pendingFileWrite.Path;

 const contexts = catalog.Contexts ?? [];
 const selectedNames = new Set(selectedContexts.map(value=>JSON.parse(value)[0]));
 const list = projectContent.querySelector('#selected-run-contexts');
 const rows = selectedContexts.map(value=>{
  const [name,pinned] = JSON.parse(value);
  const versions = contexts.filter(ref=>ref.Identifier===name);
  if (pinned && versions.some(ref=>ref.Version===pinned)) return `${name} @ ${pinned}`;
  if (!pinned && versions.length) return `${name} (latest · revision ${versions.at(-1).Version})`;
  return `${name} (unavailable)`;
 });
 const listSignature = JSON.stringify([selectedContexts,rows,activeRunContext,available]);
 if (list.dataset.rows !== listSignature) {
  list.dataset.rows = listSignature;
  list.replaceChildren(...rows.map((label,index)=>{
   const value = selectedContexts[index];
   const row = document.createElement('li');
   const button = navigationButton(label,value === activeRunContext,()=>{
    activeRunContext = value;
    renderRunStatus();
    list.querySelector('[aria-pressed="true"]')?.focus();
   });
   button.disabled = !available;
   row.append(button);
   return row;
  }));
 }
 list.hidden = rows.length === 0;
 projectContent.querySelector('#no-run-contexts').hidden = rows.length !== 0;
 const picker = projectContent.querySelector('#run-document');
 const options = [new Option('None',''),...(catalog.Documents ?? []).map(name=>new Option(Object.hasOwn(catalog.Labels ?? {},name) ? catalog.Labels[name] : name,name))];
 const signature = JSON.stringify(options.map(option=>[option.value,option.textContent]));
 if (picker.dataset.options !== signature) {
  const selected = picker.value;
  picker.dataset.options = signature;
  picker.replaceChildren(...options);
  if (selected && !options.some(option=>option.value===selected)) picker.append(new Option('Unavailable selection',selected));
  picker.value = selected;
 }
 picker.disabled = !available;
 projectContent.querySelector('#add-run-context').disabled = !available || !contexts.some(ref=>!selectedNames.has(ref.Identifier));
 projectContent.querySelector('#delete-run-context').disabled = !available || !activeRunContext;
 for (const id of ['example','model-example','markdown-example','run-source','run-model','inspect-result','inspect-provenance']) {
  projectContent.querySelector('#'+id).disabled = !available;
 }
 projectContent.querySelector('#run-source').hidden = isModelExample();
 projectContent.querySelector('#cancel').disabled = !active || stopping;
 projectContent.querySelector('#release').disabled = !state.Borrowed || active;
 projectContent.querySelector('#accept-result').disabled = !available || latestRun?.State !== 'succeeded';
}

async function runSource(useModel) {
 if (!state.ID) throw Error('Open or create a project first.');
 if (state.Borrowed || ['queued','running','verifying'].includes(latestRun?.State)) {
  selectProjectView('run');
  throw Error('A run holds the open project. Cancel an active run or finish a completed run in Run Status.');
 }
 if (documentProject !== state.ID) {
  selectProjectView('tree');
  throw Error('The project is open. Select a staged query in Project View first.');
 }
 if (dirty() || workspaceChanged()) throw Error('Stage class changes and the workspace expression before Run.');
 const ProjectID = state.ID;
 const Query = {Identifier:fields.identifier.value,Version:Number(fields.version.value)};
 const InputRoot = projectContent.querySelector('#run-document').value;
 const Contexts = [];
 for (const selection of selectedContexts) {
  const [Identifier,pinned] = JSON.parse(selection);
  const versions = (catalog.Contexts ?? []).filter(ref=>ref.Identifier===Identifier);
  const Version = pinned || versions.at(-1)?.Version;
  if (!versions.some(ref=>ref.Version===Version)) throw Error('A selected Context revision is unavailable.');
  if (Contexts.some(ref=>ref.Identifier===Identifier)) throw Error('Select each Context only once.');
  Contexts.push({Identifier,Version});
 }
 if (useModel && !await ask({
  title:'Run with OpenAI?',
  text:`The prompt from ${Query.Identifier}@${Query.Version} will be sent to OpenAI if the query calls Model.` + (Contexts.length ? ` Contexts: ${Contexts.map(ref=>`${ref.Identifier}@${ref.Version}`).join(', ')}.` : ''),
  confirmLabel:'Run with OpenAI'
 })) return;
 const agent = useModel
  ? {Identifier:'openai-smalltalk',Version:1,Text:'smalltalk/openai-executor/v1'}
  : {Identifier:'local-smalltalk',Version:1,Text:'smalltalk/local-executor/v1'};
 selectProjectView('run');
 await api('stage',{ProjectID,Revision:{Kind:'agent',...agent}});
 const value = await api('run',{ProjectID,Agent:{Identifier:agent.Identifier,Version:agent.Version},Query,Contexts,InputRoot});
 if (latestRun?.SubmittedAt !== value.SubmittedAt) {
  latestRun = {...value, Agent:agent, Query};
  latestOutcome = undefined;
 }
 renderRunStatus();
 showExecution({current:true});
 report(`Run ${value.ID} submitted using exact staged revisions.`);
}

function projectPanel() {
 projectContent = element(`<h2 id="project-title">Project</h2>
 <div id="tree" class="project-lists" data-project-view="tree"></div>
 <section class="project-settings" data-project-view="files" hidden>
  <p id="project-state"></p>
  <label>New project filename <input id="filename" value="project.db"></label>
  <button id="create">Create</button>
  <label>Local projects <select id="files" size="4"></select></label>
  <button id="refresh">Refresh files</button>
  <button id="open">Open Project</button>
 </section>
 <section class="project-settings" data-project-view="context" hidden>
  <label>Name <input id="context-name"></label>
  <label>Revisions <select id="context-history"></select></label>
  <label>Context text <textarea id="context-text" rows="12"></textarea></label>
  <button id="context-stage">Stage Context revision</button>
  <button id="context-back">Back to Project</button>
 </section>
 <section class="project-settings" data-project-view="demo" hidden>
  <button id="example">Create ReviewNotes example</button>
  <button id="model-example">Create OpenAI ReviewNotes example</button>
  <button id="markdown-example">Create Markdown review example</button>
 </section>
 <section class="project-settings" data-project-view="model" hidden>
  <label>Providers <select id="model-providers" size="4"></select></label>
  <label>Models <select id="provider-models" size="4"></select></label>
  <p id="model-configuration" role="status"></p>
 </section>
 <section class="project-settings" data-project-view="data" hidden>
  <label>FileSystem directory <input id="data-directory" placeholder="/path/to/data"></label>
  <button id="set-data-directory">Stage data directory</button>
 </section>
 <section class="project-settings" data-project-view="run" hidden>
  <p id="run-state" role="status"></p>
  <p id="run-guidance"></p>
  <p id="run-query"></p>
  <p id="file-write-path"></p>
  <button id="apply-file-write" hidden>Apply proposed file write…</button>
  <section class="run-contexts">
   <div class="list-heading"><h2>Run Contexts</h2><button id="add-run-context">Add</button><button id="delete-run-context" aria-label="Delete selected Context from run">Delete</button></div>
   <ul id="selected-run-contexts" class="navigation-list" aria-label="Selected Contexts" hidden></ul>
   <p id="no-run-contexts">No Contexts selected.</p>
  </section>
  <label>Document for this run <select id="run-document"></select></label>
  <button id="run-source">Run staged source</button>
  <button id="run-model">Run with OpenAI…</button>
  <button id="cancel">Cancel run</button>
  <button id="release">Finish run</button>
  <label>Result label (optional) <input id="result-root"></label>
  <button id="accept-result">Accept verified result</button>
  <button id="inspect-result">Inspect accepted result</button>
  <button id="inspect-provenance">Inspect result provenance</button>
 </section>`);
 projectContent.classList.add('project-panel');
 showProjectView(projectView);
 renderModelConfiguration();
 projectContent.querySelector('#model-providers').onchange = renderProviderModels;
 const on=(id,handler)=>projectContent.querySelector('#'+id).onclick=()=>action(handler);
 on('refresh',async()=>{await refresh();report('Project list refreshed.');});
 for (const command of ['create','open']) on(command,async()=>{
  const Name = projectContent.querySelector(command==='create'?'#filename':'#files').value.trim();
  if (!Name || !Name.endsWith('.db') || /[\\/:]/.test(Name) || Name.startsWith('.')) {
   throw Error(command==='open' ? 'Select a project to open.' : 'Enter a project filename ending in .db.');
  }
  const names = await api('list');
  if (command==='create' && names.includes(Name)) throw Error(`${Name} already exists. Select it and choose Open.`);
  if (command==='open' && !names.includes(Name)) throw Error(`${Name} is no longer available. Refresh files and try again.`);
  if (command==='open' && state.Path?.split(/[\\/]/).pop()===Name) {
   selectProjectView(state.Borrowed ? 'run' : 'tree');
   report(`${Name} is open. ${state.Borrowed ? 'Check Run Status for the current execution.' : 'Select a staged query in Project View.'}`);
   return;
  }
  const switching = Boolean(state.ID);
  if (!(await closeProject(Name))) return;
  try {
   const opened = await api(command,{Name});
   documentProject = opened.ID;
   renderState(opened);
   report(command==='create' ? `Created ${Name}.` : `Opened ${Name}.`);
  } catch (error) {
   if (switching) throw Error(`The previous project was closed. Could not open ${Name}: ${error.message}`);
   throw error;
  }
 });
 on('set-data-directory',async()=>{
  const Name = projectContent.querySelector('#data-directory').value.trim();
  await api('set-data-directory',{Name});
  report(Name ? 'Data directory staged. Save Project to keep it.' : 'FileSystem access disabled. Save Project to keep the change.');
 });
 on('apply-file-write',async()=>{
  const write = pendingFileWrite;
  if (!write) throw Error('There is no verified file write to apply.');
  if (!await ask({
   title:write.Replace ? `Replace ${write.Path}?` : `Create ${write.Path}?`,
   text:'The destination is relative to the project’s FileSystem directory.',
   confirmLabel:write.Replace ? 'Replace File' : 'Create File'
  })) return;
  await api('apply-file-write',{Name:write.ID,Replace:write.Replace});
  pendingFileWrite = undefined;
  renderRunStatus();
  report(`Wrote ${write.Path}.`);
 });
 on('cancel',async()=>{
  const current = latestRun;
  await api('cancel');
  cancellingRun = current?.SubmittedAt;
  renderRunStatus();
  report('Cancellation requested. The project stays open.');
 });
 on('release',async()=>{await api('release');report('Project access restored. You can accept the verified result or run another query.');});
 for (const [id,command] of [['example','create-example'],['model-example','create-model-example']]) {
  on(id,async()=>{
   if (!await protect('Create example?')) return;
   const value = await api(command);
   setBuffer(value.query);
   documentProject = state.ID;
   report(id === 'model-example'
    ? 'OpenAI ReviewNotes summary, risk review, follow-up queries, and shared agent were staged. Save explicitly for durability.'
    : 'Local ReviewNotes and its agent were staged. Save explicitly for durability.');
  });
 }
 projectContent.querySelector('#context-history').onchange = event=>action(async()=>{
  const history = event.target;
  await openContext({Identifier:contextDraft.Identifier,Version:Number(history.value)});
  history.value = String(contextDraft.Version);
 });
 on('context-back',()=>showProjectView('tree'));
 on('context-stage',async()=>{
  if (!contextDraft) throw Error('Open a Context first.');
  const Identifier = projectContent.querySelector('#context-name').value.trim();
  if (!Identifier) throw Error('Enter a Context name.');
  const Text = projectContent.querySelector('#context-text').value;
  const versions = (catalog.Contexts ?? []).filter(ref=>ref.Identifier===Identifier);
  if (!contextDraft.Identifier && versions.length) throw Error('A Context with this name already exists.');
  const Version = (versions.at(-1)?.Version ?? 0)+1;
  const Revision = {Kind:'context',Identifier,Version,Text};
  await api('stage',{Revision});
  contextDraft = Revision;
  projectContent.querySelector('#context-name').readOnly = true;
  const history = projectContent.querySelector('#context-history');
  history.append(new Option('Revision '+Version,Version));
  history.value = String(Version);
  history.hidden = false;
  report(`Staged ${Identifier}@${Version}. Save the project to keep this revision.`);
 });
 on('markdown-example',async()=>{
  if (!await protect('Create Markdown example?')) return;
  const value = await api('create-markdown-example');
  setBuffer(value.query);
  documentProject = state.ID;
  report('Staged Markdown queries and Contexts. Select MarkdownStructure before preprocessing.');
 });
 on('add-run-context',async()=>{
  const selectedNames = new Set(selectedContexts.map(value=>JSON.parse(value)[0]));
  const available = (catalog.Contexts ?? []).filter(ref=>!selectedNames.has(ref.Identifier));
  const options = [];
  for (const [name,latest] of new Map(available.map(ref=>[ref.Identifier,ref.Version]))) {
   options.push({value:JSON.stringify([name,0]),label:`${name} (latest · revision ${latest})`});
   for (const ref of available.filter(ref=>ref.Identifier===name)) {
    options.push({value:JSON.stringify([name,ref.Version]),label:`${name} @ ${ref.Version}`});
   }
  }
  if (!options.length || state.Borrowed) return;
  const projectID = state.ID;
  const choice = await ask({title:'Add Context',confirmLabel:'Add',inputs:[
   {name:'context',label:'Context revision',value:options[0].value,options}
  ]});
  if (!choice || state.ID !== projectID || state.Borrowed) return;
  selectedContexts.push(choice.context);
  activeRunContext = choice.context;
  renderRunStatus();
 });
 on('delete-run-context',()=>{
  const index = selectedContexts.indexOf(activeRunContext);
  if (index < 0 || state.Borrowed) return;
  selectedContexts.splice(index,1);
  activeRunContext = selectedContexts[index] ?? selectedContexts.at(-1);
  renderRunStatus();
 });
 on('run-source',()=>runSource(false));
 on('run-model',()=>runSource(true));
 on('accept-result',async()=>{
  if (!latestRun) throw Error('There is no run to accept.');
  const label = projectContent.querySelector('#result-root').value.trim();
  const id = await api('accept-execution',{Name:label,RunID:latestRun.ID});
  lastAcceptedResult = {id,label};
  report('Verified result accepted. Save Project to keep it in Executions.');
 });
 for (const [id,prefix] of [['inspect-result',''],['inspect-provenance','__executions/']]) {
  on(id,async()=>{
   const label = projectContent.querySelector('#result-root').value.trim();
   const selected = projectContent.querySelector('#run-document').value;
   const root = lastAcceptedResult?.label === label ? lastAcceptedResult.id : label || selected;
   if (!root) throw Error('Accept a result or select a document to inspect.');
   const Name = prefix + root;
   const value = await api('inspect',{Name});
   inspectedAgent = undefined;
   renderInspector();
   if (inspectorContent) inspectorContent.querySelector('#object-preview').textContent = JSON.stringify(value,null,2);
   dock.getPanel('inspector').api.setActive();
   report(`Inspecting named root ${Name}.`);
  });
 }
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
  throw Error('The project is open. Select a staged query in Project View first.');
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
  const method = sourceDefinition.methods[activeMethodIndex];
  fields.protocol.value = method?.protocol ?? '';
  fields.selector.value = method?.selector ?? '';
 }
 fields.version.value = revision.Version;
 baseline = revision;
 changed();
 report(sourceDefinition ? `${sourceDefinition.class} revision ${revision.Version} staged. Save Project to keep it.` : 'Revision staged. Save Project to keep it.');
}
function editorPanel() {
 const content = element(`<div class="editor-toolbar"><strong id="method-path"></strong><button id="stage">Stage class changes</button><span id="buffer-state"></span></div>
 <details><summary>Definition properties</summary><div class="identity"><label>Kind <select id="kind"><option>query</option><option>agent</option></select></label><label>Identifier <input id="identifier" value="example"></label><label>Revision <input id="version" type="number" min="1" value="1"></label></div>
 <button id="load">Load exact revision</button><button id="close-document">Close document</button>
 <div id="method-properties" hidden><div class="identity"><label>Protocol <input id="protocol"></label><label>Selector <input id="selector"></label></div></div></details><div id="editor"></div><div id="builtin-reference-panel"><button id="leave-builtin-reference">Back to editor</button><pre id="builtin-reference" aria-label="Built-in method reference"></pre></div>`);
 builtinReference = content.querySelector('#builtin-reference');
 content.querySelector('#leave-builtin-reference').onclick = () => {
  selectedBuiltin = undefined;
  renderNavigation();
  editor.focus();
 };
 methodPath = content.querySelector('#method-path');
 content.classList.add('editor-panel');
 bufferStatus=content.querySelector('#buffer-state');
 for(const key of ['kind','identifier','version']) {fields[key]=content.querySelector('#'+key);fields[key].oninput=changed;}
	for(const key of ['protocol','selector']){fields[key]=content.querySelector('#'+key);fields[key].oninput=changed;}
 editor=new EditorView({state:makeState(''),parent:content.querySelector('#editor')});
 content.querySelector('#load').onclick=()=>action(async()=>{
  if(!await protect('Load revision?'))return;
  const projectID=state.ID;const revision=await api('read',{Revision:buffer()});documentProject=projectID;loadDefinitionDraft(revision);report('Loaded exact immutable revision.');
 });
	content.querySelector('#stage').onclick=()=>action(async()=>{
  if(!state.ID || documentProject!==state.ID)throw Error('This buffer belongs to a different project. Close the document before staging in this project.');
  await stageDefinition(false);
 });
 content.querySelector('#close-document').onclick=()=>action(async()=>{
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
 changed();
 const resize=new ResizeObserver(()=>editor?.requestMeasure());resize.observe(content);
 return {element:content,init(){},layout(){editor.requestMeasure();},onShow(){editor.requestMeasure();},dispose(){resize.disconnect();editor.destroy();editor=null;builtinReference=null;}};
}
function activityPanel() {
	activityContent=element('<h2>Current execution</h2><p id="connection">Connecting notifications…</p><pre id="run">No source execution yet.</pre>');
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
 const builtin = classes.find(item => item.Class === selectedBuiltin && item.Builtin);
 const source = propertiesContent.querySelector('#source-properties');
 const reference = propertiesContent.querySelector('#builtin-class-properties');
 source.hidden = Boolean(selectedBuiltin) || !sourceDefinition;
 reference.hidden = !builtin;
 propertiesContent.querySelector('#no-class-selected').hidden = !source.hidden || !reference.hidden;
 if (builtin) {
  reference.querySelector('[data-class]').textContent = builtin.Class;
  reference.querySelector('[data-superclass]').textContent = builtin.Superclass || 'None';
 }
 const readOnly = state.Borrowed || classes.some(item => item.Identifier === fields.identifier?.value);
 fields.superclass.readOnly = readOnly;
 fields.slots.readOnly = readOnly;
}

function classPropertiesPanel() {
 propertiesContent = element(`<p id="no-class-selected">Select a class in Browser.</p>
  <div id="source-properties" hidden>
   <label>Class <input id="class-name" readonly></label>
   <label>Superclass <input id="superclass"></label>
   <label>Instance variables <input id="slots" placeholder="Comma-separated names"></label>
  </div>
  <dl id="builtin-class-properties" hidden>
   <dt>Class</dt><dd data-class></dd>
   <dt>Superclass</dt><dd data-superclass></dd>
  </dl>`);
 for (const [key,id,value] of [
  ['className','class-name',sourceDefinition?.class],
  ['superclass','superclass',sourceDefinition?.superclass],
  ['slots','slots',sourceDefinition?.slots?.join(',')],
 ]) {
  fields[key] = propertiesContent.querySelector('#'+id);
  fields[key].value = value ?? '';
  fields[key].oninput = changed;
 }
 renderClassProperties();
 return {element:propertiesContent,init(){},dispose(){propertiesContent=null;delete fields.className;delete fields.superclass;delete fields.slots;}};
}

function effectiveClassMethods() {
 const selected = selectedBuiltin ?? sourceDefinition?.class;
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
 const selected = selectedBuiltin ?? sourceDefinition?.class;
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

function workspacePanel(){const content=element('<div class="editor-toolbar"><button id="run-workspace">Run staged workspace</button><button id="stage-workspace">Stage workspace expression</button></div><div id="workspace-editor"></div>');content.classList.add('editor-panel');content.querySelector('#stage-workspace').onclick=()=>action(()=>stageDefinition(true));workspaceEditor=new EditorView({state:makeState(''),parent:content.querySelector('#workspace-editor')});workspaceEditor.dom.addEventListener('keyup',changed);content.querySelector('#run-workspace').onclick=()=>action(()=>runSource(isModelExample()));const resize=new ResizeObserver(()=>workspaceEditor?.requestMeasure());resize.observe(content);return {element:content,init(){},layout(){workspaceEditor.requestMeasure();},dispose(){resize.disconnect();workspaceEditor.destroy();workspaceEditor=null;}};}
function renderTranscript(text) {
 transcriptText = text;
 const output = transcriptContent?.querySelector('pre');
 if (output && output.textContent !== text) output.textContent = text;
}

function transcriptPanel() {
 transcriptContent = element('<h2>Transcript</h2><pre aria-label="Run output"></pre>');
 renderTranscript(transcriptText);
 return {element:transcriptContent,init(){},dispose(){transcriptContent=null;}};
}

function inspectorPanel() {
 inspectorContent = element('<h2>Inspector</h2><pre id="object-preview">No result produced.</pre><pre id="agent-definition" aria-label="Agent definition" hidden></pre>');
 renderInspector();
 return {element:inspectorContent,init(){},dispose(){inspectorContent=null;}};
}
function debuggerPanel() {
 const content = element('<p>Stepping and breakpoints are unavailable. See Evaluations for the execution trace.</p>');
 return {element:content,init(){},dispose(){}};
}
const components = {project:projectPanel,browser:browserPanel,properties:classPropertiesPanel,methods:allMethodsPanel,
 editor:editorPanel,workspace:workspacePanel,transcript:transcriptPanel,inspector:inspectorPanel,debugger:debuggerPanel,activity:activityPanel};
const layoutVersion = 7;
const permanentTab = 'permanent';
const workbench = document.querySelector('#workspace');

// Dockview closes focused tabs on Delete and Backspace, even with a custom renderer.
workbench.addEventListener('keydown', event => {
 if ((event.key === 'Delete' || event.key === 'Backspace') && event.target.matches('[role="tab"]')) {
  event.preventDefault();
  event.stopPropagation();
 }
}, {capture:true});

const dock = createDockview(workbench,{
 theme:themeGithubLightSpaced,
 disableFloatingGroups:true,
 defaultTabComponent:permanentTab,
 getTabContextMenuItems:()=>[],
 getTabGroupChipContextMenuItems:()=>[],
 createTabComponent:()=>{
  const element = document.createElement('span');
  element.className = 'workspace-tab';
  return {element,init({title}){element.textContent = title;}};
 },
 createComponent:({name})=>{
  if (!Object.hasOwn(components,name)) throw Error('Unknown panel');
  return components[name]();
 }
});
function configureProjectGroup() {
 const group = dock.getPanel('project').group;
 if (group.panels.length !== 1) throw Error('Project must have its own group');
 group.model.header.hidden = true;
 group.api.locked = true;
}

const classTabs = [['properties','Class Properties'],['methods','All Methods']];

function addClassTabs() {
 let referencePanel = 'browser';
 for (const [id,title] of classTabs) {
  dock.addPanel({id,component:id,title,renderer:'always',inactive:true,position:{referencePanel,direction:'within'}});
  referencePanel = id;
 }
}

function defaults() {
 dock.addPanel({id:'project',component:'project',title:'Project',renderer:'always',minimumWidth:150});
 configureProjectGroup();
 dock.addPanel({id:'browser',component:'browser',title:'Browser',minimumWidth:165,position:{referencePanel:'project',direction:'right'}});
 addClassTabs();
 dock.addPanel({id:'editor',component:'editor',title:'Editor',position:{referencePanel:'browser',direction:'right'}});
 for (const [id,title] of [['workspace','Workspace'],['inspector','Inspector'],['debugger','Debugger'],['activity','Evaluations']]) {
  dock.addPanel({id,component:id,title,renderer:'always',inactive:true,position:{referencePanel:'editor',direction:'within'}});
 }
 addTranscriptTab();
 const width = document.querySelector('#workspace').clientWidth;
 dock.getPanel('project').group.api.setSize({width: Math.max(150,Math.round(width * 0.18))});
 dock.getPanel('browser').group.api.setSize({width: Math.max(165,Math.round(width * 0.2))});
 dock.getPanel('project').api.setActive();
 dock.getPanel('editor').api.setActive();
}
function addTranscriptTab() {
 dock.addPanel({id:'transcript',component:'transcript',title:'Transcript',renderer:'always',inactive:true,
  position:{referencePanel:'workspace',direction:'within',index:dock.getPanel('workspace').group.panels.findIndex(panel=>panel.id==='workspace')+1}});
}

function restore() {
 try {
  const raw=storage.get(layoutKey);
  if(!raw){defaults();return;}
  if(raw.length>100000)throw Error();
  const saved=JSON.parse(raw),data=saved.layout;
	  const addProperties = saved.version === 5;
  const migrate = addProperties || saved.version === 6;
	  if((!migrate && saved.version!==layoutVersion) || !data?.grid || data.floatingGroups?.length || data.popoutGroups?.length || data.edgeGroups)throw Error();
  const entries=Object.entries(data.panels ?? {});
	  const expected = Object.keys(components).filter(id=>(!migrate || id!=='transcript') && (!addProperties || !classTabs.some(([tab])=>tab===id)));
	  if(entries.length!==expected.length || !entries.every(([id,p])=>expected.includes(id) && p.id===id && p.contentComponent===id && (!p.tabComponent || p.tabComponent===permanentTab)))throw Error();
  data.panels.project.title = 'Project';
  dock.fromJSON(data);
  configureProjectGroup();
  if (addProperties) addClassTabs();
  if (migrate) addTranscriptTab();
  if(dock.panels.length!==Object.keys(components).length)throw Error();
  if (migrate) storage.set(layoutKey,JSON.stringify({version:layoutVersion,layout:dock.toJSON()}));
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
 suppress=true;dock.clear();defaults();suppress=false;
 inspectorContent.querySelector('#object-preview').textContent = inspection;
	fields.kind.value=identity.Kind;fields.identifier.value=identity.Identifier;fields.version.value=identity.Version;
	if(sourceDefinition){fields.className.value=sourceDefinition.class;fields.superclass.value=sourceDefinition.superclass;fields.slots.value=sourceDefinition.slots.join(',');fields.protocol.value=sourceDefinition.methods[activeMethodIndex]?.protocol??'';fields.selector.value=sourceDefinition.methods[activeMethodIndex]?.selector??'';contentVisibility();}
	editor.setState(saved);workspaceEditor.setState(savedWorkspace);baseline=base;changed();renderState(state);
	storage.set(layoutKey,JSON.stringify({version:layoutVersion,layout:dock.toJSON()}));
 refresh().catch(error=>report(error.message,true));
}
document.querySelector('#reset').onclick=resetLayout;
function selectProjectView(view) {
 showProjectView(view);
 dock.getPanel('project').api.setActive();
}

const projectMenu = document.querySelector('#project-menu');
const settingsMenu = document.querySelector('#settings-menu');
projectMenu.addEventListener('click',event=>{
 const command = event.target.dataset.command;
 if (!command) return;
 projectMenu.open = false;
 switch (command) {
  case 'tree':
   selectProjectView('tree');
   break;
  case 'create':
  case 'open':
   selectProjectView('files');
   projectContent.querySelector(command === 'create' ? '#filename' : '#files').focus();
   break;
  case 'save':
   action(async()=>{
    await api('save');
    report(dirty() || workspaceChanged() ? 'Project saved. Editor drafts are still in your browser.' : 'Project saved.');
   });
   break;
  case 'close':
   action(async()=>{
    if (!state.ID) {report('No project is open.');return;}
    if (await closeProject()) report('Project closed.');
   });
   break;
 }
});
function renderModelConfiguration() {
 const providers = projectContent.querySelector('#model-providers');
 const provider = modelConfiguration?.Provider;
 providers.replaceChildren(...(provider ? [new Option(provider,provider,true,true)] : []));
 providers.disabled = !provider;
 renderProviderModels();
}

function renderProviderModels() {
 const provider = projectContent.querySelector('#model-providers').value;
 const models = projectContent.querySelector('#provider-models');
 const model = provider === modelConfiguration?.Provider ? modelConfiguration.Model : '';
 models.replaceChildren(...(model ? [new Option(model,model,true,true)] : []));
 models.disabled = !model;
 projectContent.querySelector('#model-configuration').textContent = modelConfiguration === undefined
  ? 'Checking host configuration…' : model ? '' : 'Model execution is unavailable.';
}

settingsMenu.addEventListener('click',event=>{
 const view = event.target.dataset.view;
 if (!view) return;
 settingsMenu.open = false;
 selectProjectView(view);
 if (view === 'model' && modelConfiguration === undefined) {
  api('model-configuration').then(value=>{
   modelConfiguration = value;
   renderModelConfiguration();
  }).catch(error=>{
   projectContent.querySelector('#model-configuration').textContent = 'Could not read host configuration.';
   report(error.message,true);
  });
 }
});
window.addEventListener('beforeunload',event=>{if(dirty() || workspaceChanged() || state.Dirty){event.preventDefault();event.returnValue='';}});
const source=new EventSource('/events?token='+encodeURIComponent(token));
source.addEventListener('workspace',event=>{
 const update = JSON.parse(event.data);
 const projectChanged = update.state.ID !== state.ID;
 const stateChanged = JSON.stringify(update.state) !== JSON.stringify(state);
 if (projectChanged) {
  observedPreview = undefined;
  renderTranscript("");
  inspectorContent.querySelector('#object-preview').textContent = 'No result produced.';
 }
 if (stateChanged) renderState(update.state,false);
 latestRun = update.run;
 pendingFileWrite = update.fileWrite;
 latestOutcome = update.preview;
 renderTranscript(update.transcript ?? "");
 renderProjectTree();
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
refresh().then(()=>{if(message.dataset.error!=='true')report(state.ID ? 'Project is open. Select a staged query in Project View.' : 'Ready. Create or open a local project.');}).catch(error=>report(error.message,true));
// Expose layout/editor handles for reproducible interaction tests and local diagnostics.
window.workspaceUI={get dock(){return dock;},get editor(){return editor;},get workspaceEditor(){return workspaceEditor;},get state(){return state;},source,dirty};
