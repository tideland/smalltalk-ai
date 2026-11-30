import {createDockview, themeAbyss} from 'dockview';
import 'dockview/dist/styles/dockview.css';
import {EditorState} from '@codemirror/state';
import {EditorView, keymap, lineNumbers} from '@codemirror/view';
import {defaultKeymap, history, historyKeymap} from '@codemirror/commands';
import './style.css';

const token = location.hash.slice(1);
const message = document.querySelector('#message');
const layoutKey = 'smalltalk-ai.layout.v1';
let state = {}, editor, projectContent, activityContent, suppress = false, pending = false;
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
 remove(key) {try {localStorage.removeItem(key);} catch {}}
};
function buffer() {
 return {Kind:fields.kind?.value ?? 'query', Identifier:fields.identifier?.value ?? 'example', Version:Number(fields.version?.value ?? 1), Text:editor?.state.doc.toString() ?? ''};
}
function dirty() {return JSON.stringify(buffer()) !== JSON.stringify(baseline);}
function protect(reason) {return !dirty() || confirm(`${reason} Discard browser buffer changes? Staged revisions are separate.`);}
function draftKey() {return 'smalltalk-ai.draft.v1.' + state.ID;}
function changed() {
 if (suppress) return;
 bufferStatus.textContent = dirty() ? 'Browser buffer modified — Stage to create an immutable revision.' : 'Browser buffer matches its last staged or loaded definition.';
 if (state.ID && (documentProject === undefined || documentProject === state.ID)) storage.set(draftKey(), JSON.stringify({buffer:buffer(), baseline}));
}
function setBuffer(value, base = value, persist = true) {
 suppress = true;
 fields.kind.value = value.Kind; fields.identifier.value = value.Identifier;fields.version.value = value.Version;
 // Intentional document replacement after load/discard; routine updates never enter here.
 editor.setState(makeState(value.Text));
 baseline = base;
 suppress = false;if(persist)changed();
}
function makeState(doc) {
 return EditorState.create({doc,extensions:[lineNumbers(),history(),keymap.of([...defaultKeymap,...historyKeymap]),EditorView.lineWrapping,EditorView.updateListener.of(update=>{if(update.docChanged)changed();})]});
}
async function api(Action, extra = {}) {
 const response = await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json','X-Workspace-Token':token},body:JSON.stringify({Action,ProjectID:state.ID ?? '',...extra})});
 const value = await response.json().catch(()=>({error:`HTTP ${response.status}`}));
 if (!response.ok) throw Error(value.error);
 return value;
}
async function refresh() {
 const next = await api('state');
 const names = await api('list');
 renderState(next);
 const select = projectContent.querySelector('#files');
 const selected = select.value;
 select.replaceChildren(...names.map(name=>{const option=document.createElement('option');option.value=name;option.textContent=name;return option;}));
 select.value=selected;
}
function renderState(next, recover = true) {
 state = next;
 projectContent.querySelector('#project-state').textContent = next.Path ? `${next.Path}\n${next.Borrowed ? 'Execution owns this project. Release execution before accessing it.' : next.Dirty ? 'Staged changes — not durably saved.' : 'Project saved.'}` : 'No project open.';
 if (next.ID && !restoredDraft && recover) {
  restoredDraft = true;
  if(documentProject === undefined)documentProject=next.ID;
  const draft = storage.get(draftKey());
  if (draft) {
   try {
    const parsed = JSON.parse(draft);
    if (![parsed.buffer,parsed.baseline].every(v=>v && ['query','agent'].includes(v.Kind) && typeof v.Identifier==='string' && Number.isSafeInteger(v.Version) && typeof v.Text==='string')) throw Error();
    setBuffer(parsed.buffer,parsed.baseline);report((message.dataset.error==='true' ? message.textContent+' ' : '')+'Recovered the browser buffer. It may differ from durable project revisions.',message.dataset.error==='true');
   } catch {storage.remove(draftKey());report('Invalid browser draft ignored.',true);}
  }
 }
}
async function action(operation) {
 if(pending)return;
 pending = true;
 try {await operation();await refresh();} catch(error){report(error.message,true);}
 finally {pending=false;}
}
function element(html) {const div=document.createElement('div');div.className='panel';div.innerHTML=html;return div;}
function projectPanel() {
 projectContent = element(`<h2>Project</h2><p id="project-state"></p><label>New project filename <input id="filename" value="project.db"></label><button id="create">Create</button><label>Local projects <select id="files" size="4"></select></label><button id="refresh">Refresh files</button><button id="open">Open selected</button><hr><button id="save">Save staged project</button><button id="close">Close project</button><hr><button id="cancel">Cancel run</button><button id="release">Release execution</button><p>Release cancels and joins execution. Disconnecting this browser does not cancel it.</p>`);
 const on=(id,handler)=>projectContent.querySelector('#'+id).onclick=()=>action(handler);
 on('refresh',async()=>{await refresh();report('Project list refreshed.');});
 for(const name of ['create','open'])on(name,async()=>{
  if(state.ID)throw Error('Close the current project before opening another.');
  if(!protect('Open project?'))return;
  const Name=projectContent.querySelector(name==='create'?'#filename':'#files').value;
  const opened=await api(name,{Name});
  setBuffer({Kind:'query',Identifier:'example',Version:1,Text:''},undefined,false);restoredDraft=false;
  documentProject=opened.ID;renderState(opened);report(name==='create'?'Project created and empty state saved.':'Project opened.');
 });
 on('save',async()=>{await api('save');report(dirty()?'Project saved. Browser buffer changes still need staging.':'Project saved.');});
 on('close',async()=>{
  if(!protect('Close project?'))return;
  if(state.Dirty && !confirm('Discard staged project changes and close?'))return;
  const closingDraft=draftKey();
  await api('close',{Discard:!!state.Dirty});
  storage.remove(closingDraft);state={};documentProject=undefined;restoredDraft=false;setBuffer({Kind:'query',Identifier:'example',Version:1,Text:''});report('Project closed.');
 });
 on('cancel',async()=>{await api('cancel');report('Cancellation requested. Ownership remains borrowed until release.');});
 on('release',async()=>{await api('release');report('Execution released. Review staged changes before saving.');});
 return {element:projectContent,init(){},dispose(){projectContent=null;}};
}
function editorPanel() {
 const content=element(`<h2>Definition document</h2><div class="identity"><label>Kind <select id="kind"><option>query</option><option>agent</option></select></label><label>Identifier <input id="identifier" value="example"></label><label>Revision <input id="version" type="number" min="1" value="1"></label></div><button id="load">Load exact revision</button><button id="stage">Stage immutable revision</button><button id="close-document">Close document</button><p id="buffer-state"></p><div id="editor"></div><p>Source is stored as text. Execution and Smalltalk interpretation belong to J-06.</p>`);
 bufferStatus=content.querySelector('#buffer-state');
 for(const key of ['kind','identifier','version']) {fields[key]=content.querySelector('#'+key);fields[key].oninput=changed;}
 editor=new EditorView({state:makeState(''),parent:content.querySelector('#editor')});
 content.querySelector('#load').onclick=()=>action(async()=>{
  if(!protect('Load revision?'))return;
  const projectID=state.ID;const revision=await api('read',{Revision:buffer()});documentProject=projectID;setBuffer(revision);report('Loaded exact immutable revision.');
 });
 content.querySelector('#stage').onclick=()=>action(async()=>{
  if(!state.ID || documentProject!==state.ID)throw Error('This buffer belongs to a different project. Close the document before staging in this project.');
  const revision=buffer();await api('stage',{Revision:revision});baseline=revision;changed();report('Revision staged in project memory. Save the project for durability.');
 });
 content.querySelector('#close-document').onclick=()=>{
  if(!protect('Close document?'))return;
  documentProject=state.ID;setBuffer({Kind:'query',Identifier:'example',Version:1,Text:''});report('Document closed. Staged project revisions remain available.');
 };
 changed();
 const resize=new ResizeObserver(()=>editor?.requestMeasure());resize.observe(content);
 return {element:content,init(){},layout(){editor.requestMeasure();},onShow(){editor.requestMeasure();},dispose(){resize.disconnect();editor.destroy();editor=null;}};
}
function activityPanel() {
 activityContent=element('<h2>Activity</h2><p id="connection">Connecting notifications…</p><pre id="run">No native run. Source execution is not available in J-05.</pre>');
 return {element:activityContent,init(){},dispose(){activityContent=null;}};
}
const components={project:projectPanel,editor:editorPanel,activity:activityPanel};
let dock=createDockview(document.querySelector('#workspace'),{theme:themeAbyss,disableFloatingGroups:true,createTabComponent:()=>{const element=document.createElement('span');element.className='workspace-tab';return {element,init(params){element.textContent=params.api.title;}};},createComponent:({name})=>{
 if(!components[name])throw Error('Unknown panel');return components[name]();
}});
function defaults() {
 dock.addPanel({id:'project',component:'project',title:'Project'});
 dock.addPanel({id:'editor',component:'editor',title:'Definition Editor',position:{referencePanel:'project',direction:'right'}});
 dock.addPanel({id:'activity',component:'activity',title:'Activity',position:{referencePanel:'editor',direction:'below'}});
}
function restore() {
 try {
  const raw=storage.get(layoutKey);
  if(!raw){defaults();return;}
  if(raw.length>100000)throw Error();
  const saved=JSON.parse(raw),data=saved.layout;
  if(saved.version!==1 || !data?.grid || data.floatingGroups?.length || data.popoutGroups?.length || data.edgeGroups)throw Error();
  const entries=Object.entries(data.panels ?? {});
  if(entries.length!==3 || !entries.every(([id,p])=>id in components && p.id===id && p.contentComponent===id && !p.tabComponent))throw Error();
  dock.fromJSON(data);
  if(dock.panels.length!==3)throw Error();
 }catch {dock.clear();defaults();storage.remove(layoutKey);report('Invalid or incompatible layout reset.',true);}
}
restore();
// The three tool containers are persistent; documents close through the guarded toolbar.
subscriptions.push(dock.onDidLayoutChange(()=>storage.set(layoutKey,JSON.stringify({version:1,layout:dock.toJSON()}))));
function resetLayout() {
 if(dirty() && !confirm('Reset layout? The modified browser buffer and undo history will be retained while panel views are rebuilt.'))return;
 // Layout reset is intentional disposal. Preserve the current document and undo history.
 const saved=editor.state, identity=buffer(), base=baseline;
 suppress=true;dock.clear();defaults();suppress=false;
 fields.kind.value=identity.Kind;fields.identifier.value=identity.Identifier;fields.version.value=identity.Version;
 editor.setState(saved);baseline=base;changed();renderState(state);
 storage.set(layoutKey,JSON.stringify({version:1,layout:dock.toJSON()}));
 refresh().catch(error=>report(error.message,true));
}
document.querySelector('#reset').onclick=resetLayout;
document.querySelector('#show').onclick=resetLayout;
window.addEventListener('beforeunload',event=>{if(dirty() || state.Dirty){event.preventDefault();event.returnValue='';}});
const source=new EventSource('/events?token='+encodeURIComponent(token));
source.addEventListener('workspace',event=>{
 const update=JSON.parse(event.data);renderState(update.state,false);
 activityContent.querySelector('#connection').textContent='Notifications connected.';
 activityContent.querySelector('#run').textContent=update.run ? JSON.stringify(update.run,null,2) : 'No native run. Source execution is not available in J-05.';
});
source.onerror=()=>{if(activityContent)activityContent.querySelector('#connection').textContent='Disconnected; native runs are not cancelled. Reconnecting…';};
source.addEventListener('stopped',()=>{source.close();report('Server stopped. Browser buffers remain local; staged project changes were not automatically saved.',true);});
window.addEventListener('pagehide',()=>{source.close();for(const subscription of subscriptions)subscription.dispose();dock.dispose();});
refresh().then(()=>{if(message.dataset.error!=='true')report('Ready. Create or open a local project.');}).catch(error=>report(error.message,true));
// Expose layout/editor handles for reproducible interaction tests and local diagnostics.
window.workspaceUI={get dock(){return dock;},get editor(){return editor;},get state(){return state;},source,dirty};
