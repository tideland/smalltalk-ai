import {test,expect} from '@playwright/test';
import {spawn} from 'node:child_process';
import {mkdtemp,rm,readFile} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';
let child,url,directory;
test.beforeEach(async({}, testInfo)=>{
 directory=await mkdtemp(join(tmpdir(),'smalltalk-ui-'));
 const adapters=testInfo.tags.includes('@agent-form')?[{
  name:'Fixture',command:process.execPath,args:[fileURLToPath(new URL('./form-agent.mjs',import.meta.url))]
 }]:[];
 await launch(['--web'],testInfo.tags.includes('@configured-model'),adapters);
});
async function launch(args,configured=false,adapters=[]){
 const env = {...process.env, STAI_ACP_AGENTS:adapters.length?JSON.stringify(adapters):"", OPENAI_API_KEY:configured ? 'credential-free-placeholder' : '', OPENAI_MODEL:configured ? 'fixture-model' : ''};
 child=spawn(process.env.STAI_BINARY || '/tmp/smalltalk-ai-stai',[...args,'--data-dir',directory],{stdio:['ignore','pipe','pipe'],env});
 url=await new Promise((resolve,reject)=>{
  child.once('error',reject);let text='';child.stdout.on('data',data=>{text+=data;const match=text.match(/http:\/\/127\.0\.0\.1:\d+\/#\w+/);if(match)resolve(match[0]);});child.once('exit',code=>reject(Error('Server exited '+code)));child.stderr.on('data',data=>process.stderr.write(data));
 });
}
test.afterEach(async()=>{if(child && child.exitCode===null && child.signalCode===null){child.kill('SIGTERM');await new Promise(resolve=>child.once('exit',resolve));}await rm(directory,{recursive:true,force:true});});
async function ready(page){await page.goto(url);await expect(page.locator('#connection')).toHaveText('Notifications connected.');}
// Import historical revisions through the same stage API as the editor.
async function stageFixture(page, name) {
 const file = new URL('../internal/webui/testdata/'+name+'.json',import.meta.url);
 const revisions = JSON.parse(await readFile(file,'utf8'));
 const ProjectID = (await projectState(page)).ID;
 for (const Revision of revisions) {
  const response = await page.request.post(new URL('/api',url).href,{
   headers:{'X-Workspace-Token':new URL(url).hash.slice(1)},
   data:{Action:'stage',ProjectID,Revision}
  });
  expect(response.ok(),await response.text()).toBeTruthy();
 }
 await page.reload();
 await expect(page.locator('#connection')).toHaveText('Notifications connected.');
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
}
async function menu(page, menuID, name) {
 await page.locator(`#${menuID} summary`).click();
 await page.locator(`#${menuID}`).getByRole('button',{name,exact:true}).click();
}
const mode = (page, name) => menu(page,'workbench-mode',name);
async function settings(page, name) {
 if (name==='Run Status' || name==='Models') {
  await mode(page,name==='Run Status' ? 'Run' : 'AI');
  await page.getByRole('tab',{name,exact:true}).click();
 } else {
  await page.locator('#demos-menu summary').click();
 }
}
const classBrowser = page => page.getByRole('tab',{name:'Classes',exact:true});
const projectDialog = page => page.locator('#project-manager-dialog');
async function project(page, name) {
 if (name==='Project View') {
  await mode(page,'Classes');
  await page.getByRole('tab',{name:'Project',exact:true}).click();
  return;
 }
 await page.getByRole('button',{name:'Project Manager',exact:true}).click();
 const label = {'Save Project':'Save','Close Project':'Close'}[name];
 if (label) await projectDialog(page).getByRole('button',{name:label,exact:true}).click();
}
async function create(page, name='project.db'){
 await project(page,'New Project…');
 await projectDialog(page).getByLabel('Project filename').fill(name);
 await projectDialog(page).getByRole('button',{name:'Create',exact:true}).click();
 await expect(page.locator('#message')).toHaveText(`Created ${name}.`);
}
async function openProject(page, name='project.db'){
 await project(page,'Open Project…');
 await projectDialog(page).getByLabel('Local projects').selectOption(name);
 await projectDialog(page).getByRole('button',{name:'Open',exact:true}).click();
}
const projectState = page => page.evaluate(()=>workspaceUI.state);
async function type(page,text){await page.locator('#editor .cm-content').click();await page.keyboard.insertText(text);}

async function runState(page) {
 const text = await page.locator('#run').textContent();
 return text?.trimStart().startsWith('{') ? JSON.parse(text).State : undefined;
}

test('Project Manager keeps existing projects visible during creation', async ({page}) => {
 await ready(page);
 await create(page);
 await project(page,'New Project…');
 await expect(projectDialog(page).getByLabel('Local projects').locator('option')).toHaveText('project.db (open)');
 await expect(projectDialog(page).locator('#managed-project')).toHaveText('Open project: project.db');
 await expect(projectDialog(page).getByRole('button',{name:'Create',exact:true})).toBeVisible();
 const sizes = await projectDialog(page).locator('.project-manager-actions').first().evaluate(row=>({
  buttons:[...row.children].map(button=>button.getBoundingClientRect().width),
  row:row.getBoundingClientRect().width,
  list:row.closest('form').querySelector('[name="existing"]').getBoundingClientRect().width
 }));
 expect(Math.max(...sizes.buttons)-Math.min(...sizes.buttons)).toBeLessThan(1);
 expect(Math.abs(sizes.row-sizes.list)).toBeLessThan(1);
 const filename = projectDialog(page).getByLabel('Project filename');
 await filename.fill('project.db');
 await filename.press('Enter');
 await expect(projectDialog(page).getByRole('alert')).toContainText('already exists');
 await projectDialog(page).getByRole('button',{name:'Cancel',exact:true}).click();
 await mode(page,'Classes');
 await classBrowser(page).click();
 for (const name of ['Class Definition','Brief']) {
  await page.locator('#classes').getByRole('button',{name,exact:true}).click();
  await expect(classBrowser(page)).toHaveAttribute('aria-selected','true');
  await expect(page.locator('#builtin-reference')).toContainText(name==='Class Definition' ? 'staged source definitions' : 'versioned project data');
 }
});

test('Project Manager confirms deletion of a closed project', async ({page}) => {
 await ready(page);
 await create(page);
 const manager = projectDialog(page);
 await project(page,'New Project…');
 await expect(manager.getByRole('button',{name:'Delete',exact:true})).toBeDisabled();
 await manager.getByRole('button',{name:'Close',exact:true}).click();
 await expect.poll(async()=>Boolean((await projectState(page)).ID)).toBe(false);
 await project(page,'New Project…');
 await manager.getByRole('button',{name:'Delete',exact:true}).click();
 const confirmation = page.locator('#workbench-dialog');
 await expect(confirmation).toContainText('Delete project.db?');
 await confirmation.getByRole('button',{name:'Delete Project',exact:true}).click();
 await expect(manager.getByLabel('Local projects').locator('option')).toHaveCount(0);
});

test('project lifecycle, immutable definitions, browser and staged dirty protection',async({page})=>{
 await ready(page);await create(page);await type(page,'example source');
 await page.locator('#stage').click();await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
 await project(page,'Close Project');await page.locator('#project-exit').getByRole('button',{name:'Cancel',exact:true}).click();await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
 await project(page,'Save Project');await expect.poll(async()=>{const state=await projectState(page);return Boolean(state.ID)&&!state.Dirty;}).toBe(true);
 await type(page,' changed');
 await page.locator('#stage').click();await expect(page.locator('#message')).toContainText('immutable');await expect(page.locator('#editor .cm-content')).toContainText('changed');
 await page.getByRole('tab',{name:'Details',exact:true}).click();
 await expect(page.locator('#class-revision')).toBeVisible();
 await page.locator('#close-document').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#editor .cm-content')).toContainText('changed');
 await page.locator('#close-document').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Discard Drafts',exact:true}).click();await expect(page.locator('#editor .cm-content')).toHaveText('');
 await project(page,'Close Project');await expect.poll(async()=>Boolean((await projectState(page)).ID)).toBe(false);
 await openProject(page);await expect.poll(async()=>{const state=await projectState(page);return Boolean(state.ID)&&!state.Dirty;}).toBe(true);
 await page.getByRole('tab',{name:'Details',exact:true}).click();
 if (!await page.locator('#class-revision').evaluate(section=>section.open)) await page.getByText('Class Revision',{exact:true}).click();
 await page.locator('#load').click();await expect(page.locator('#editor .cm-content')).toHaveText('example source');
 await create(page,'other.db');
 await type(page,'second project');
 await page.locator('#stage').click();
 await openProject(page);
 await expect(page.locator('#project-exit')).toContainText('Switch to project.db?');
 await page.locator('#project-exit').getByRole('button',{name:'Save and Continue'}).click();
 await expect.poll(async()=>(await projectState(page)).Path).toMatch(/project\.db$/);
});

test('editor DOM, selection, undo survive updates, docking, tabs and resize',async({page})=>{
 const errors=[];page.on('pageerror',error=>errors.push(error.message));await ready(page);
 expect(await page.evaluate(()=>{
  const {dock}=workspaceUI;
  const panel=id=>dock.getPanel(id);
  const position=selector=>document.querySelector(selector).closest('.panel').getBoundingClientRect();
  const project=position('#tree'), editor=position('#editor');
  return project.left<editor.left && editor.width>project.width
   && panel('project').group.panels.map(p=>p.id).join(',')==='project,browser,properties,provider,agents,contexts,mcp,run-status' && panel('project').group===panel('browser').group
   && panel('editor').group.panels.findIndex(p=>p.id==='transcript')===panel('editor').group.panels.findIndex(p=>p.id==='workspace')+1
   && ['workspace','inspector','debugger','activity'].every(id=>panel(id).group===panel('editor').group);
 })).toBe(true);
 for (const name of ['Project','Briefs','Models','Agents','Run Status','Classes','Details','Editor','Workspace','Inspector','Diagnostics','Evaluations']) {
  if (['Briefs','Models','Agents'].includes(name)) await mode(page,'AI');
  if (name==='Run Status') await mode(page,'Run');
  if (['Project','Classes','Details'].includes(name)) await mode(page,'Classes');
  const tab=page.getByRole('tab',{name,exact:true});
  await expect(tab).toHaveCount(1);
  await expect(tab.getByRole('button',{name:/close/i})).toHaveCount(0);
  await tab.press('Delete');
  await tab.press('Backspace');
  await expect(tab).toHaveCount(1);
 }
 await page.getByRole('tab',{name:'Editor',exact:true}).click();
 await create(page);await type(page,'preserved');
 await expect(page.locator('#editor .cm-cursor').first()).toHaveCSS('border-left-color','rgb(236, 239, 244)');
 await page.evaluate(()=>{window.originalEditor=workspaceUI.editor;window.originalDOM=workspaceUI.editor.dom;workspaceUI.editor.dispatch({selection:{anchor:3}});});
 await project(page,'Open Project…');
 await projectDialog(page).getByRole('button',{name:'Cancel',exact:true}).click();
 await page.evaluate(()=>{const {dock}=workspaceUI;dock.getPanel('activity').api.moveTo({group:dock.getPanel('editor').group,position:'center'});dock.getPanel('activity').api.setActive();dock.getPanel('editor').api.setActive();dock.getPanel('editor').api.moveTo({group:dock.getPanel('project').group,position:'below'});});
 await page.setViewportSize({width:1200,height:850});
 expect(await page.evaluate(()=>workspaceUI.editor===originalEditor && workspaceUI.editor.dom===originalDOM && workspaceUI.editor.state.selection.main.anchor===3)).toBe(true);
 await page.locator('#editor .cm-content').click();await page.keyboard.press('ControlOrMeta+z');await expect(page.locator('#editor .cm-content')).toHaveText('');expect(errors).toEqual([]);
});

test('layout restoration, reset protection, corrupt fallback and draft recovery',async({page})=>{
 await ready(page);await create(page);await type(page,'recover draft');
 await page.evaluate(()=>{workspaceUI.dock.getPanel('activity').api.moveTo({group:workspaceUI.dock.getPanel('editor').group,position:'below'});});
 await expect.poll(()=>page.evaluate(()=>JSON.parse(localStorage.getItem('smalltalk-ai.layout.v1'))?.layout.panels.activity)).toBeTruthy();
 const groups=await page.evaluate(()=>workspaceUI.dock.groups.length);
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
 page.once('dialog',dialog=>dialog.accept());await page.reload();await page.evaluate(()=>workspaceUI.dock.getPanel('editor').api.setActive());await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');expect(await page.evaluate(()=>workspaceUI.dock.groups.length)).toBe(groups);
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Reset Layout',exact:true}).click();expect(await page.evaluate(()=>workspaceUI.dock.panels.length)).toBe(15);await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
 await page.addInitScript(()=>localStorage.setItem('smalltalk-ai.layout.v1','{broken'));
 page.once('dialog',dialog=>dialog.accept());await page.reload();await expect(page.locator('#message')).toContainText('Invalid or incompatible layout');await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
});

test('J-12 migrates the two legacy left groups and keeps the right active tab', async ({page}) => {
 await ready(page);
 await page.evaluate(() => {
  const {dock} = workspaceUI;
  const layout = dock.toJSON();
  const root = layout.grid.root;
  const right = root.data.find(node => node.data.views?.includes('editor'));
  right.data.activeView = 'workspace';
  right.data.views = right.data.views.filter(id=>id!=='run-output');
  delete layout.panels['run-output'];
  const base = layout.panels.project;
  layout.panels.methods = {...base,id:'methods',title:'All Methods',contentComponent:'methods'};
  for (const id of ['creation','contexts','provider','agents','run-status']) delete layout.panels[id];
  root.data = [
   {type:'leaf',size:160,data:{id:'old-project',views:['project'],activeView:'project'}},
   {type:'leaf',size:190,data:{id:'old-browser',views:['browser','properties','methods'],activeView:'browser'}},
   right,
  ];
  layout.activeGroup = right.data.id;
  localStorage.setItem('smalltalk-ai.layout.v1', JSON.stringify({version:7,layout}));
 });
 await page.reload();
 await expect(page.getByRole('tab',{name:'Details',exact:true})).toHaveCount(1);
 const result = await page.evaluate(() => {
  const {dock} = workspaceUI;
  const layout = JSON.parse(localStorage.getItem('smalltalk-ai.layout.v1'));
  return {
   version:layout.version,
   left:dock.getPanel('project').group.panels.length,
   right:dock.getPanel('editor').group.activePanel.id,
  };
 });
 expect(result).toEqual({version:15,left:8,right:'workspace'});
});

test('ReviewNotes runs, verifies, previews, accepts, saves, reopens and reruns',async({page})=>{
 await ready(page);await create(page);await stageFixture(page,'review');
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
 await project(page,'Save Project');await settings(page,'Run Status');await page.locator('#run-source').click();
 await expect.poll(async()=>runState(page)).toBe('succeeded');
 await expect(page.locator('#object-preview')).toContainText('Dictionary');
 await page.locator('#release').click();await page.locator('#accept-result').click();await project(page,'Save Project');
 await expect.poll(async()=>{const state=await projectState(page);return Boolean(state.ID)&&!state.Dirty;}).toBe(true);
 await project(page,'Close Project');await openProject(page);
 await mode(page,'Classes');
 await classBrowser(page).click();
 await page.locator('#classes').getByRole('button',{name:'ReviewNotes',exact:true}).click();
 await expect(page.locator('#editor .cm-content')).toContainText('initialize');
 await settings(page,'Run Status');await page.locator('#run-source').click();await expect.poll(async()=>runState(page)).toBe('succeeded');
 await expect(page.locator('#object-preview')).toContainText('Check the backup procedure');
});

test('create and stage a class hierarchy through the browser',async({page})=>{
 await ready(page);await create(page);
 const newClass=async(name,parent)=>{
  await page.locator('#new-class').click();
  const dialog=page.locator('#workbench-dialog');
  await dialog.getByLabel('Class name').fill(name);
  await dialog.getByLabel('Superclass').selectOption(parent);
  await dialog.getByRole('button',{name:'Create Class',exact:true}).click();
  await expect(page.locator('#method-path')).toHaveText(name);
 };
 await mode(page,'Classes');
 await classBrowser(page).click();
 await newClass('Review','Object');
 const tab = name => page.getByRole('tab',{name,exact:true});
 await tab('Details').click();
 await expect(page.getByLabel('Superclass',{exact:true})).toHaveValue('Object');
 await page.getByLabel('Instance variables').fill('notes');
 await tab('Classes').click();
 const dialog=page.locator('#workbench-dialog');
 await page.locator('#new-protocol').click();
 await dialog.getByLabel('Protocol name').fill('evaluation');
 await dialog.getByRole('button',{name:'Create Protocol',exact:true}).click();
 await page.locator('#new-method').click();
 await expect(dialog.getByLabel('Method header')).toHaveValue('');
 await dialog.getByLabel('Method header').fill('review: input');
 await dialog.getByLabel('Method header').press('Enter');
 await expect(page.locator('#method-path')).toHaveText('Review › evaluation › review:');
 await tab('Details').click();
 const overview = page.getByRole('list',{name:'All methods'});
 await expect(overview.locator('[data-origin="own"]')).toContainText('review:Own · Review');
 await tab('Classes').click();
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('Review revision 1 staged');
 await tab('Details').click();
 await page.locator('#slots').fill('notes author');
 await tab('Classes').click();
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('Review revision 2 staged');
 await newClass('DetailedReview','Review');
 await tab('Details').click();
 await expect(page.getByLabel('Superclass',{exact:true})).toHaveValue('Review');
 await tab('Details').click();
 await expect(overview.locator('[data-origin="inherited"]').filter({hasText:'review:'})).toContainText('Inherited · Review');
 await tab('Classes').click();
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('DetailedReview revision 1 staged');
 await project(page,'Save Project');
 await project(page,'Close Project');
 await openProject(page);
 await mode(page,'Classes');
 await classBrowser(page).click();
 await expect(page.locator('#classes .navigation-row:not([data-builtin])')).toHaveText(['Review','DetailedReview']);
 await page.locator('#classes').getByRole('button',{name:'Review',exact:true}).click();
 await expect(page.locator('#editor .cm-content')).toContainText('review: input');
 await page.evaluate(()=>{
  const {editor,dock,workspaceEditor}=workspaceUI;
  editor.dispatch({changes:{from:editor.state.doc.length,insert:'\n"method draft"'}});
  dock.getPanel('workspace').api.setActive();
  workspaceEditor.dispatch({changes:{from:0,to:workspaceEditor.state.doc.length,insert:'Review new "workspace draft"'}});
 });
 await page.locator('#classes').getByRole('button',{name:'Expand Review',exact:true}).click();
 await page.locator('#classes').getByRole('button',{name:'DetailedReview',exact:true}).click();
 await page.locator('#workbench-dialog').getByRole('button',{name:'Switch Class',exact:true}).click();
 await expect(page.locator('#method-path')).toHaveText('DetailedReview');
 await page.locator('#classes').getByRole('button',{name:'Review',exact:true}).click();
 await expect(page.locator('#editor .cm-content')).toContainText('method draft');
 await page.evaluate(()=>workspaceUI.dock.getPanel('workspace').api.setActive());
 await expect(page.locator('#workspace-editor .cm-content')).toHaveText('Review new "workspace draft"');
});

test('Run Status discovers staged entry points without using the workspace draft', async ({page}) => {
 await ready(page);await create(page);
 await stageFixture(page,'review');
 await page.getByRole('tab',{name:'Workspace',exact:true}).click();
 await page.locator('#workspace-editor .cm-content').click();
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText('[');
 await settings(page,'Run Status');
 const entry = page.getByLabel('Entry point');
 await expect(entry).toHaveAttribute('size','6');
 await expect(entry.locator('option')).toHaveText('ReviewNotes run');
 await page.getByRole('button',{name:'Run',exact:true}).click();
 await expect.poll(async()=>runState(page)).toBe('succeeded');
 await page.getByRole('tab',{name:'Run Output',exact:true}).click();
 await expect(page.locator('#run-output')).toContainText('Check the backup procedure');
 await expect(page.locator('#object-preview')).toContainText('Check the backup procedure');
});

test('disconnect keeps project open and shutdown is visible',async({page})=>{
 await ready(page);await create(page);
 await page.evaluate(()=>workspaceUI.source.dispatchEvent(new Event('error')));await expect.poll(async()=>{const state=await projectState(page);return Boolean(state.ID)&&!state.Dirty;}).toBe(true);
 await page.reload();await expect(page.locator('#connection')).toHaveText('Notifications connected.');
 const exit=new Promise(resolve=>child.once('exit',resolve));child.kill('SIGTERM');await exit;
 await expect(page.locator('#message')).toContainText('Server stopped.');
});


test('scrolling to either end of a workbench area keeps the page in place', async ({page}) => {
 await ready(page);
 const rootPosition = () => page.evaluate(() => ({
  scrollY: window.scrollY,
  headerTop: document.querySelector('header').getBoundingClientRect().top,
 }));
 const initialPosition = await rootPosition();

 for (const [tab, selector] of [
  ['Classes', '#classes'],
  ['Editor', '#editor .cm-scroller'],
  ['Workspace', '#workspace-editor .cm-scroller'],
 ]) {
  await page.getByRole('tab', {name: tab, exact: true}).click();
  const scroller = page.locator(selector);
  await scroller.evaluate(element => {
   const content = document.createElement('div');
   content.style.height = '2400px';
   element.append(content);
   element.scrollTop = element.scrollHeight;
  });
  const bottom = await scroller.evaluate(element => element.scrollTop);
  expect(bottom).toBeGreaterThan(0);
  await scroller.hover();
  await page.mouse.wheel(0, 1800);
  await expect.poll(rootPosition).toEqual(initialPosition);
  await scroller.evaluate(element => { element.scrollTop = 0; });
  await page.mouse.wheel(0, -1800);
  await expect.poll(rootPosition).toEqual(initialPosition);
 }
});

// Verifies: J-17@3/AC-25.
test('shows built-in classes and offers eligible superclasses', async ({page}) => {
 await ready(page);
 await create(page);
 await mode(page,'Classes');
 await classBrowser(page).click();
 const classes = page.locator('#classes');
 for(const name of ['Agent','Agents','AgentSession']){
  await expect(classes.getByRole('button',{name,exact:true})).toBeVisible();
 }
 await classes.getByRole('button',{name:'Agent',exact:true}).click();
 await expect(page.locator('#methods')).toContainText('newSession');
 await expect(classes.getByRole('button', {name: 'Object', exact: true})).toHaveAttribute('data-builtin', 'true');
 await project(page,'Project View');
 const projectTree = page.locator('#tree');
 await expect(projectTree.getByRole('list',{name:'Class Definitions',exact:true})).toBeVisible();
 await mode(page,'Classes');
 await classBrowser(page).click();

 await expect(classes.getByRole('button', {name: 'Dictionary', exact: true})).toBeHidden();
 await classes.getByRole('button', {name: 'Expand Collection', exact: true}).click();
 await classes.getByRole('button', {name: 'Dictionary', exact: true}).click();
 await page.locator('#protocols').getByRole('button', {name: 'enumerating', exact: true}).click();
 await page.locator('#methods').getByRole('button', {name: 'keysAndValuesDo:', exact: true}).click();
 await expect(page.locator('#builtin-reference .cm-content')).toHaveAttribute('contenteditable','false');
 await expect(page.locator('#builtin-reference')).toContainText('keysAndValuesDo: aBlock');
 await expect(page.locator('#builtin-reference')).toContainText('Usage: bookings keysAndValuesDo: [:date :amount |');
 await expect(page.locator('#builtin-reference .cm-st-comment').first()).toContainText('two-argument block');
 await expect(page.locator('#builtin-reference')).toContainText('Implemented internally by the runtime (Dictionary)');
 await expect(page.locator('#editor')).toBeHidden();
 await classes.getByRole('button', {name: 'Expand SequenceableCollection', exact: true}).click();
 await classes.getByRole('button', {name: 'OrderedCollection', exact: true}).click();
 await expect(page.locator('#delete-class')).toBeDisabled();
 await page.locator('#new-class').click();
 const dialog = page.locator('#workbench-dialog');
 const picker = dialog.getByLabel('Superclass');
 await expect(picker).toHaveValue('OrderedCollection');
 await expect(picker.locator('option[value="Array"]')).toBeDisabled();
 await dialog.getByLabel('Class name').fill('SpecialCollection');
 await dialog.getByRole('button', {name: 'Create Class', exact: true}).click();
 await classes.getByRole('button', {name: 'Expand OrderedCollection', exact: true}).click();
 await expect(classes.getByRole('button', {name: 'SpecialCollection', exact: true})).toBeVisible();
 await classes.getByRole('button', {name: 'Dictionary', exact: true}).click();
 await page.getByRole('button', {name: 'Back to editor', exact: true}).click();
 await expect(page.locator('#method-path')).toHaveText('SpecialCollection');
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('SpecialCollection revision 1 staged');
});

test('J-09 Project and Settings views preserve drafts and active run state', async ({page}) => {
 await ready(page);
 const title = page.locator('#project-title');
 const tree = page.locator('#tree');
 await expect(title).toHaveText('Project');
 await expect(tree).toBeVisible();
 await expect(page.getByRole('tab', {name:/^(Structure|Settings)$/})).toHaveCount(0);
 await expect(page.locator('#bank')).toBeHidden();
 await expect(page.locator('#run-state')).toBeHidden();

 await create(page);
 await expect(title).toHaveText('Project: project.db');
 await expect(tree).toBeVisible();
 await stageFixture(page,'review');
 await expect(page.getByRole('tab',{name:'Project',exact:true})).toHaveAttribute('aria-selected','true');
 await page.getByRole('tab',{name:'Editor',exact:true}).click();
 await type(page,' "method draft"');
 await page.getByRole('tab',{name:'Workspace',exact:true}).click();
 await page.locator('#workspace-editor .cm-content').click();
 await page.keyboard.press('End');
 await page.keyboard.insertText(' "draft"');
 const snapshot = () => page.evaluate(() => ({
  project: workspaceUI.state.ID,
  method: workspaceUI.editor.state.doc.toString(),
  workspace: workspaceUI.workspaceEditor.state.doc.toString(),
 }));
 const saved = await snapshot();

 // Hold a running notification in the browser so navigation can be tested
 // independently of the deterministic query's short execution time.
 await page.evaluate(() => {
  workspaceUI.source.close();
  const data = JSON.stringify({state:{...workspaceUI.state,Borrowed:true},run:{
   ID:41,SubmittedAt:new Date().toISOString(),State:'queued',Query:{Identifier:'review-notes-model',Version:2},Model:'fixture-model'
  }});
  workspaceUI.source.dispatchEvent(new MessageEvent('workspace',{data}));
 });
 await settings(page,'Run Status');
 await expect(title).toHaveText('Run Status');
 await expect(page.locator('#run-state')).toHaveText(/^Running · \d+s · review-notes-model@2 · fixture-model$/);
 await expect(page.locator('#cancel')).toBeEnabled();
 await expect(page.locator('#run-guidance')).toContainText('Waiting for the local worker');
 await settings(page,'Demo');
 await expect(page.locator('#bank')).toBeDisabled();
 await page.locator('#demos-menu summary').click();
 await project(page,'Project View');
 await expect(title).toHaveText('Project: project.db');
 await expect(tree.getByText('Executions',{exact:true})).toBeVisible();
 await settings(page,'Run Status');
 await expect(page.locator('#run-state')).toHaveText(/^Running · \d+s · review-notes-model@2 · fixture-model$/);
 expect(await snapshot()).toEqual(saved);
});

test('J-09 rejects the old Project tab layout and expands one level at a time', async ({page}) => {
 await page.addInitScript(() => {
  localStorage.setItem('smalltalk-ai.layout.v1', JSON.stringify({
   version: 4, layout: {grid:{},panels:{tree:{title:'Structure'},project:{title:'Settings'}}},
  }));
 });
 await ready(page);
 await expect(page.locator('#message')).toContainText('Invalid or incompatible layout reset');
 await expect(page.locator('#project-title')).toHaveText('Project');
 await expect(page.getByRole('tab',{name:'Settings',exact:true})).toHaveCount(0);
 await create(page);
 await stageFixture(page,'review');
 await project(page,'Project View');

 const tree = page.locator('#tree');
 const lists = tree.getByRole('list');
 await expect(lists).toHaveCount(4);
 await expect(lists.nth(0)).toHaveAccessibleName('Class Definitions');
 await expect(lists.nth(1)).toHaveAccessibleName('Executors');
 await expect(lists.nth(2)).toHaveAccessibleName('Briefs');
 await expect(lists.nth(3)).toHaveAccessibleName('Executions');
 await expect(lists.nth(0).getByRole('button',{name:'ReviewNotes',exact:true})).toBeVisible();

 await mode(page,'Classes');
 await classBrowser(page).click();
 const classes = page.locator('#classes');
 const collection = classes.getByRole('button',{name:'Expand Collection',exact:true});
 await expect(classes.getByRole('button',{name:'Object',exact:true})).toBeVisible();
 await expect(collection).toBeVisible();
 await expect(classes.getByRole('button',{name:'Dictionary',exact:true})).toBeHidden();
 await collection.press('Space');
 const sequence = classes.getByRole('button',{name:'Expand SequenceableCollection',exact:true});
 await expect(sequence).toBeVisible();
 await expect(classes.getByRole('button',{name:'OrderedCollection',exact:true})).toBeHidden();
 await sequence.click();
 await expect(classes.getByRole('button',{name:'OrderedCollection',exact:true})).toBeVisible();
 await classes.getByRole('button',{name:'Collapse Collection',exact:true}).click();
 await collection.click();
 await expect(sequence).toHaveAttribute('aria-expanded','false');
 await expect(classes.getByRole('button',{name:'OrderedCollection',exact:true})).toBeHidden();
});

test('an entry can call a model and report missing configuration during execution', async ({page}) => {
 await ready(page);
 await create(page);
 await stageFixture(page,'model');
 await settings(page,'Run Status');
 await page.getByLabel('Entry point').selectOption({label:'ModelReviewNotes run'});
 await page.getByRole('button',{name:'Run',exact:true}).click();
 await expect.poll(async()=>runState(page)).toBe('failed');
 await expect(page.locator('#message')).toContainText('requires a configured model');
});

test('J-10 Project tree opens staged definitions and distinguishes saved and current executions', async ({page}) => {
 await ready(page);
 await create(page);
 await stageFixture(page,'model');
 await stageFixture(page,'review');
 await project(page,'Project View');

 const tree = page.locator('#tree');
 const leaf = name => tree.getByRole('button',{name,exact:true});
 await expect(leaf('ReviewNotes')).toBeVisible();
 await expect(leaf('ModelReviewNotes')).toBeVisible();
 await expect(leaf('ModelRiskReviewNotes')).toBeVisible();
 await expect(leaf('ModelFollowUpReviewNotes')).toBeVisible();
 await expect(leaf('local-smalltalk')).toBeVisible();
 await leaf('openai-smalltalk').press('Enter');
 await expect(page.locator('#agent-definition')).toHaveText(/openai-smalltalk@1.*smalltalk\/openai-executor\/v1/s);
 await expect(page.locator('#run')).toHaveText('No source execution yet.');

 await leaf('ReviewNotes').click();
 await settings(page,'Run Status');
 await page.getByLabel('Entry point').selectOption({label:'ReviewNotes run'});
 await page.locator('#run-source').click();
 await expect(page.locator('#run-state')).toContainText('Run 1 (succeeded)');
 await project(page,'Project View');
 await leaf('Run 1 (succeeded)').press('Enter');
 await expect(page.getByRole('tab',{name:'Evaluations',exact:true})).toHaveAttribute('aria-selected','true');
 await expect(page.locator('#run')).toContainText('"Identifier": "review-notes"');
 await expect(page.locator('#run')).toContainText('"Outcome"');
 await leaf('ModelReviewNotes').click();
 await expect(page.locator('#message')).toContainText('A run is holding the project open.');
 await settings(page,'Models');
 await expect(page.locator('#project-title')).toHaveText('Models');
 await expect(page.locator('#model-configuration')).toHaveText('Register a connection or configure OpenAI at launch.');
 await expect(page.getByLabel('Providers',{exact:true})).toHaveValue('');
 await expect(page.getByLabel('Models',{exact:true}).locator('option')).toHaveCount(0);
 await settings(page,'Run Status');
 await expect(page.locator('#run-state')).toContainText('Run 1 (succeeded)');
 await page.locator('#release').click();
 await page.locator('#accept-result').click();
 await expect(page.locator('#message')).toContainText('Verified result accepted');
 await project(page,'Save Project');
 await expect(page.locator('#message')).toHaveText('Project saved.');

 await project(page,'Project View');
 await leaf('ReviewNotes').click();
 const dialog = page.locator('#workbench-dialog');
 await page.locator('#new-protocol').click();
 await dialog.getByLabel('Protocol name').fill('navigation test');
 await dialog.getByRole('button',{name:'Create Protocol',exact:true}).click();
 await page.locator('#new-method').click();
 await dialog.getByLabel('Method header').fill('draftMethod');
 await dialog.getByRole('button',{name:'Create Method',exact:true}).click();
 await expect(page.locator('#method-path')).toHaveText('ReviewNotes › navigation test › draftMethod');
 await leaf('ModelReviewNotes').click();
 await dialog.getByRole('button',{name:'Switch Class',exact:true}).click();
 await expect(page.locator('#method-path')).toContainText('ModelReviewNotes');
 await leaf('ReviewNotes').click();
 await expect(page.locator('#method-path')).toHaveText('ReviewNotes › navigation test › draftMethod');
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('ReviewNotes revision 3 staged');
 await leaf('Run 1 (succeeded)').click();
 await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()).Query.Version).toBe(2);
 await project(page,'Save Project');
 await expect(page.locator('#message')).toHaveText('Project saved.');
 await project(page,'Close Project');
 await expect(tree).toHaveText('No project open');
 await expect(page.locator('#run')).toHaveText('No source execution yet.');
 await openProject(page);
 await expect(page.locator('#message')).toHaveText('Opened project.db.');
 await project(page,'Project View');
 await tree.getByRole('button',{name:/^Saved · review-notes · Run 1 · /}).click();
 await expect(page.locator('#run')).toContainText('review-notes@2');
 await expect(page.locator('#run')).toContainText('"Verdict": "passed"');
 await expect(page.locator('#run')).toContainText('"Outcome"');
 await leaf('ReviewNotes').click();
 await expect(page.locator('#version')).toHaveValue('3');
 await expect(page.locator('#method-path')).toHaveText('ReviewNotes › execution › run');
 await expect(page.locator('#kind')).toHaveCount(0);
 await settings(page,'Run Status');
 await page.getByLabel('Entry point').selectOption({label:'ReviewNotes run'});
 await page.locator('#run-source').click();
 await expect(page.locator('#run-state')).toContainText('Run 1 (succeeded)');
 await page.locator('#release').click();
 await expect(page.locator('#message')).toContainText('Project access restored.');
 await project(page,'Project View');
 await expect(tree.getByRole('button',{name:/^Saved · review-notes · Run 1 · /})).toBeVisible();
 await leaf('Run 1 (succeeded)').click();
 await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()).Query.Version).toBe(3);
 await tree.getByRole('button',{name:/^Saved · review-notes · Run 1 · /}).click();
 await expect(page.locator('#run')).toContainText('review-notes@2');
 await settings(page,'Run Status');
 await expect(page.locator('#accept-result')).toBeEnabled();
});

test('J-10 Provider and Model shows the configured host model and keeps editor drafts', {tag:'@configured-model'}, async ({page}) => {
 await ready(page);
 await create(page);
 await type(page,'draft before configuration inspection');
 await settings(page,'Models');
 await expect(page.locator('#project-title')).toHaveText('Models');
 const providers = page.getByLabel('Providers',{exact:true});
 const models = page.getByLabel('Models',{exact:true});
 await expect(providers).toHaveValue('environment');
 await expect(providers.locator('option')).toHaveCount(1);
 await providers.selectOption('environment');
 await expect(models).toHaveValue('fixture-model');
 await expect(models.locator('option')).toHaveCount(1);
 await expect(page.locator('#editor .cm-content')).toHaveText('draft before configuration inspection');
 await expect(page.locator('#run')).toHaveText('No source execution yet.');
});

test('J-11 Brief revisions remain editable and independently selectable after reopen', async ({page})=>{
 await ready(page);
 await create(page);
 await project(page,'Project View');
 await page.getByRole('button',{name:'New Brief…',exact:true}).click();
 await page.locator('#brief-name').fill('EditorialPolicy');
 await expect(page.getByRole('tab',{name:'Editor',exact:true})).toHaveAttribute('aria-selected','true');
 await page.locator('#brief-text .cm-content').fill('Use blocklist.');
 await page.locator('#brief-stage').click();
 await expect(page.locator('#brief-history')).toHaveValue('1');
 await expect(page.locator('#brief-select')).toHaveAttribute('size','6');
 await expect(page.locator('#brief-select option')).toHaveText('EditorialPolicy');
 await page.locator('#brief-text .cm-content').fill('Preserve quoted terminology.');
 await page.locator('#brief-stage').click();
 await expect(page.locator('#brief-history')).toHaveValue('2');
 await project(page,'Save Project');
 await expect.poll(async()=>{const state=await projectState(page);return Boolean(state.ID)&&!state.Dirty;}).toBe(true);
 await project(page,'Close Project');
 await expect.poll(async()=>Boolean((await projectState(page)).ID)).toBe(false);
 await openProject(page);
 await expect.poll(async()=>{const state=await projectState(page);return Boolean(state.ID)&&!state.Dirty;}).toBe(true);
 await project(page,'Project View');
 await page.getByRole('button',{name:'EditorialPolicy',exact:true}).click();
 await expect(page.locator('#brief-text .cm-content')).toHaveText('Preserve quoted terminology.');
 await page.locator('#brief-history').selectOption('1');
 await expect(page.locator('#brief-text .cm-content')).toHaveText('Use blocklist.');
 await settings(page,'Run Status');
 await expect(page.locator('#no-run-briefs')).toBeVisible();
 await expect(page.locator('#delete-run-brief')).toBeDisabled();
 await project(page,'Project View');
 await page.getByRole('button',{name:'New Brief…',exact:true}).click();
 await page.locator('#brief-name').fill('ProjectTerminology');
 await page.locator('#brief-text .cm-content').fill('Use deployment terminology.');
 await page.locator('#brief-stage').click();
 await expect(page.locator('#brief-history')).toHaveValue('1');
 await settings(page,'Run Status');
 const selected = page.getByRole('list',{name:'Selected Briefs'});
 const dialog = page.locator('#workbench-dialog');
 const addBrief = async label=>{
  await page.locator('#add-run-brief').click();
  await dialog.getByLabel('Brief revision').selectOption({label});
  await dialog.getByRole('button',{name:'Add',exact:true}).click();
 };
 await addBrief('EditorialPolicy @ 1');
 await addBrief('ProjectTerminology (latest · revision 1)');
 await expect(selected.getByRole('listitem')).toHaveText([
  'EditorialPolicy @ 1','ProjectTerminology (latest · revision 1)'
 ]);
 await selected.getByRole('button',{name:'EditorialPolicy @ 1'}).click();
 await page.locator('#delete-run-brief').click();
 await expect(selected.getByRole('listitem')).toHaveCount(1);
 await page.locator('#add-run-brief').click();
 await expect(dialog.getByLabel('Brief revision').locator('option')).toContainText(['EditorialPolicy @ 1']);
 await dialog.getByRole('button',{name:'Cancel',exact:true}).click();
 await page.locator('#delete-run-brief').click();
 await expect(selected).toBeHidden();
 await expect(page.locator('#delete-run-brief')).toBeDisabled();
});

test('J-13 Settings and run feedback show the active run and failure diagnostic', async ({page}) => {
 await ready(page);
 await create(page);
 const menu = page.locator('#demos-menu');
 await menu.locator('summary').click();
 await expect(menu.getByRole('button')).toHaveText(['Stage DemoBank','Stage DemoTableCalculator']);
 await menu.locator('summary').click();
 await settings(page,'Run Status');
 await page.evaluate(() => {
  workspaceUI.source.close();
  const data = JSON.stringify({state:{...workspaceUI.state,Borrowed:true},run:{
   ID:1,SubmittedAt:new Date().toISOString(),State:'running'
  }});
  workspaceUI.source.dispatchEvent(new MessageEvent('workspace',{data}));
 });
 await expect(page.locator('#active-run')).toHaveText(/^Running · \d+s$/);
 await expect(page.locator('#header-cancel')).toBeEnabled();
 await page.evaluate(() => {
  const data = JSON.stringify({state:{...workspaceUI.state,Borrowed:false},run:{
   ID:1,State:'failed',Error:'The result must contain a risks list'
  }});
  workspaceUI.source.dispatchEvent(new MessageEvent('workspace',{data}));
 });
 await expect(page.locator('#active-run')).toBeHidden();
 await expect(page.locator('#header-cancel')).toBeHidden();
 await expect(page.locator('#run-state')).toContainText('failed');
 await expect(page.locator('#run-guidance')).toContainText('The result must contain a risks list');
 await expect(page.locator('#accept-result')).toBeDisabled();
});

test('J-14 opens the Traffic Signal game from Workspace and Run Status',async({page})=>{
 await ready(page);
 await create(page);
 await stageFixture(page,'game');
 const game = page.getByRole('button',{name:'TrafficSignalGame',exact:true});
 await game.click();
 await page.getByRole('tab',{name:'Workspace',exact:true}).click();
 await page.getByRole('button',{name:'Open interface',exact:true}).click();
 const dialog = page.getByRole('dialog',{name:'Traffic Signal'});
 await expect(dialog).toBeVisible();
 for (const [index,label] of ['Stop','Go','Wait'].entries()) {
  await dialog.getByRole('button',{name:label,exact:true}).click();
  await expect(dialog.getByRole('progressbar')).toHaveAttribute('value',String(index+1));
 }
 await expect(dialog.getByRole('status')).toHaveText('You matched all three signals.');
 await expect(dialog.getByRole('progressbar')).toHaveAttribute('value','3');
 await dialog.getByRole('button',{name:'Close interface'}).click();
 await expect(dialog).toBeHidden();
 await settings(page,'Run Status');
 await page.locator('#entry-point').selectOption({label:'TrafficSignalGame run'});
 await page.locator('#run-source').click();
 await expect(dialog).toBeVisible();
 await expect(dialog.getByRole('progressbar')).toHaveAttribute('value','0');
 await page.keyboard.press('Escape');
 await expect(dialog).toBeHidden();
});

test('runs staged numeric TestCases from Run Status',async({page})=>{
 await ready(page);
 await create(page);
 await stageFixture(page,'numeric');
 await mode(page,'Run');
 await expect(page.getByLabel('Technical tests')).toBeEnabled();
 await page.getByLabel('Technical tests').selectOption({label:'ExactNumbersTest'});
 await page.getByRole('button',{name:'Run tests',exact:true}).click();
 const results = page.locator('#technical-results');
 await expect(results).toBeVisible();
 await expect(results.getByRole('listitem')).toHaveCount(3);
 await expect(results).toContainText('passed · ExactNumbersTest » testDecimalRounding');
});


test('J-15 modes preserve the active project and editor drafts',async({page})=>{
 await ready(page);
 await create(page);
 await expect(page.locator('body > header > :nth-child(-n+4)')).toHaveText([
  'Smalltalk AI', 'Project Manager', /Mode/, /Demos/
 ]);
 const picker = page.locator('#workbench-mode');
 await picker.locator('summary').click();
 await expect(picker.getByRole('button')).toHaveText(['Classes','AI','Run']);
 await expect(picker.getByRole('button',{name:'Classes',pressed:true})).toBeVisible();
 await picker.locator('summary').click();
 const left = page.locator('.dv-tabs-container').filter({has:page.locator('.workspace-tab[data-mode]')}).getByRole('tab');
 await expect(left).toHaveText(['Project','Classes','Details']);
 await expect(page.locator('#active-project')).toHaveText('project.db');
 await type(page,'mode draft');
 await mode(page,'AI');
 await expect(left).toHaveText(['Models','Agents','Briefs','MCP']);
 await page.getByRole('tab',{name:'MCP',exact:true}).click();
 await page.getByRole('button',{name:'Add Connection'}).click();
 const dialog = page.locator('#workbench-dialog');
 await dialog.getByLabel('Connection name').fill('Planning');
 await dialog.getByLabel('Streamable HTTP endpoint').fill('http://127.0.0.1:8091/mcp');
 await dialog.getByRole('button',{name:'Stage Connection'}).click();
 await expect(page.locator('#mcp-details')).toContainText('http://127.0.0.1:8091/mcp');
 await mode(page,'Run');
 await expect(left).toHaveText(['Run Status']);
 await expect(page.getByRole('button',{name:'Project Manager'})).toBeVisible();
 await mode(page,'Classes');
 await expect(page.locator('#active-project')).toHaveText('project.db');
 await expect(page.locator('#editor .cm-content')).toHaveText('mode draft');
});

test('J-16 numeric fixture shows the shared declaration and both owners',async({page})=>{
 await ready(page);
 await create(page);
 await stageFixture(page,'numeric');
 await mode(page,'Run');
 await expect(page.getByLabel('Entry point')).toContainText('CounterRead run');
 for (const name of ['NumericCounter','CounterIncrement','CounterRead']) {
  await project(page,'Project View');
  await page.locator('#tree').getByRole('button',{name,exact:true}).click();
  await page.getByRole('tab',{name:'Details',exact:true}).click();
  await expect(page.getByLabel('Class variables',{exact:true})).toHaveValue(name==='NumericCounter'?'Count':'');
  if (name!=='NumericCounter') await expect(page.locator('#shared-origin')).toContainText('Count (NumericCounter)');
 }
});

// Verifies: J-17@1/AC-21.
test('DemoBank stages and opens the statement explorer',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoBank');
 await expect(page.locator('#active-project')).toHaveText('project.db');
 await expect(page.getByLabel('Entry point')).toBeVisible();
 await mode(page,'AI');
 await page.getByRole('tab',{name:'MCP',exact:true}).click();
 await expect(page.locator('#mcp-connections')).toHaveValue('Kiwi');
 await expect(page.locator('#mcp-details')).toContainText('https://mcp.kiwi.com');
 await expect(page.locator('#mcp-tools')).toBeHidden();
 await mode(page,'Run');
 await page.getByLabel('Entry point').selectOption({label:'DemoApplication run'});
 await page.locator('#run-source').click();
 const dialog = page.getByRole('dialog',{name:/DemoBank/});
 await expect(dialog.getByRole('button',{name:'Fetch'})).toBeVisible();
 await expect(dialog.getByRole('textbox')).toHaveCount(0);
 await dialog.getByText('Travel',{exact:true}).click();
 await expect(dialog.getByText('Flights via Kiwi.com')).toBeVisible();
 await dialog.getByRole('button',{name:'Close interface'}).click();
 await expect(dialog).toBeHidden();
});

// Verifies: J-16@6/AC-27, J-16@11/AC-41.
test('live provider and agent setup', async ({page})=>{
 const {createServer}=await import('node:http');
 const provider=createServer((req,res)=>{
  res.writeHead(req.url==='/v1/models' && req.headers.authorization==='Bearer fixture-key'?200:401);
  res.end(JSON.stringify({data:[{id:'fixture-model'}]}));
 });
 await new Promise(resolve=>provider.listen(0,'127.0.0.1',resolve));
 try {
  await ready(page);
  await settings(page,'Models');
  const dialog=page.locator('#workbench-dialog');
  const confirm=name=>dialog.getByRole('button',{name,exact:true}).click();
  await page.locator('#add-provider').click();
  await dialog.getByLabel('Connection name').fill('Local');
  await dialog.getByLabel('API base URL').fill('http://127.0.0.1:'+provider.address().port+'/v1');
  await confirm('Next');
  const key=dialog.getByLabel('Session API key');
  await expect(key).toHaveAttribute('type','password');
  await key.fill('fixture-key');
  await confirm('Retrieve models');
  await confirm('Use model');
  await expect(page.locator('#model-default')).toContainText('Local / fixture-model');
  await expect(page.locator('#add-agent')).toBeHidden();
  await page.getByRole('tab',{name:'Agents',exact:true}).click();
  await expect(page.locator('#project-title')).toHaveText('Agents');
  await expect(page.locator('#add-provider')).toBeHidden();
  await page.locator('#add-agent').click();
  await dialog.getByLabel('Agent name').fill('Invalid-Name');
  await dialog.getByLabel('Absolute executable path').fill('relative');
  await confirm('Next');
  await expect(dialog.getByRole('alert')).toContainText('Agent name must');
  await dialog.getByLabel('Agent name').fill('LocalAgent');
  await confirm('Next');
  await expect(dialog.getByRole('alert')).toContainText('must be absolute');
  await dialog.getByLabel('Absolute executable path').fill(process.execPath);
  await confirm('Next');
  const env=dialog.getByLabel('Optional environment variable names');
  await env.fill('KEY=private');
  await confirm('Add agent');
  await expect(dialog.getByRole('alert')).toContainText('Environment variable name 1');
  await env.fill('KEY');
  await confirm('Add agent');
  await expect(page.locator('#agent-list')).toHaveValue('LocalAgent');
  await page.locator('#remove-agent').click();
  await confirm('Remove agent');
  await expect(page.locator('#agent-list option')).toHaveCount(0);
  await page.getByRole('tab',{name:'Models',exact:true}).click();
  await expect(page.locator('#model-default')).toContainText('Local / fixture-model');
  await page.locator('#remove-provider').click();
  await confirm('Remove provider');
  await expect(page.locator('#model-providers option')).toHaveCount(0);
 } finally {provider.close();}
});

// Verifies: J-17@1/AC-09, J-17@1/AC-10, J-17@1/AC-14, J-17@1/AC-15, J-17@1/AC-17, J-17@1/AC-22, INC-0002/AC-01.
test('J-17 switches views, restores focus and treats generated text as data',async({page})=>{
 const requests=[];
 page.on('request',req=>{if(req.url().includes('example.invalid'))requests.push(req.url());});
 await ready(page);
 await create(page);
 const program=`| panel tabs edit review source preview show |
 panel := UIPanel new application.
 panel text: 'Notes'.
 panel columns: 1 rows: 2.
 tabs := UITabs new.
 edit := UIPanel new.
 edit text: 'Edit'.
 edit columns: 1 rows: 1.
 source := UISource new.
 source text: 'Draft'.
 edit add: source column: 1 row: 1 width: 1 height: 1.
 review := UIPanel new.
 review text: 'Preview'.
 review columns: 1 rows: 1.
 preview := UIMarkdown new.
 preview text: '# Result
<img src="https://example.invalid/leak" onerror="window.exposed=true">
[Open](https://example.invalid)
\`\`\`mermaid
flowchart TD
A --> B
\`\`\`
\`\`\`mermaid
this is not Mermaid
\`\`\`'.
 review add: preview column: 1 row: 1 width: 1 height: 1.
 tabs addPage: edit.
 tabs addPage: review.
 show := UIButton new.
 show text: 'Review'.
 show onAction: [ | child |
  child := UIPanel new.
  child text: 'Review notes'.
  child paddingX: 20 y: 25.
  child
 ].
 panel add: tabs column: 1 row: 1 width: 1 height: 1.
 panel add: show column: 1 row: 2 width: 1 height: 1.
 panel`;
 await page.getByRole('tab',{name:'Workspace',exact:true}).click();
 await page.locator('#workspace-editor .cm-content').click();
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText(program);
 await page.getByRole('button',{name:'Open interface'}).click();
 const dialog=page.getByRole('dialog',{name:'Notes',exact:true});
 const source=dialog.locator('.cm-content');
 await source.click();
 await page.keyboard.insertText('First draft → 42');
 await dialog.getByRole('tab',{name:'Preview'}).click();
 await expect(dialog.getByRole('heading',{name:'Result'})).toBeVisible();
 await expect(dialog.locator('a, img, script')).toHaveCount(0);
 await expect(dialog.locator('iframe').nth(0).contentFrame().getByRole('img')).toBeVisible();
 await expect(dialog.locator('iframe').nth(1).contentFrame().locator('body')).toContainText('Diagram unavailable');
 await dialog.getByText('Diagram source').last().click();
 await expect(dialog.getByText('this is not Mermaid')).toBeVisible();
 expect(requests).toEqual([]);
 expect(await page.evaluate(()=>window.exposed)).toBeUndefined();
 await dialog.getByRole('tab',{name:'Edit'}).click();
 await expect(source).toContainText('First draft → 42');
 await page.setViewportSize({width:840,height:640});
 const review=dialog.getByRole('button',{name:'Review'});
 await review.focus();
 await page.keyboard.press('Enter');
 const nested=page.getByRole('dialog',{name:'Review notes'});
 await expect(nested).toBeVisible();
 await expect(nested.locator('[aria-label="Settings"]')).toBeDisabled();
 await page.keyboard.press('Escape');
 await expect(review).toBeFocused();
 await expect(source).toContainText('First draft → 42');
 await page.keyboard.press('Escape');
 await expect(dialog).toBeHidden();
 expect(await page.evaluate(()=>workspaceUI.workspaceEditor.state.doc.toString())).toBe(program);
});

// launchBankCopy starts an independent direct application from a saved Workbench project.
// Implements: J-17@1/AC-13, INC-0002/AC-05.
async function launchBankCopy(page,options=[]){
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoBank');
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
 await project(page,'Save Project');
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(false);
 await project(page,'Close Project');
 await expect.poll(async()=>(await projectState(page)).ID).toBe('');
 const exited=new Promise(resolve=>child.once('exit',resolve));
 child.kill('SIGTERM');
 await exited;
 await launch(['--project','BankCopy','--copy-from',join(directory,'projects','project.db'),'--run',...options]);
 await page.goto(url);
}

// Verifies: J-17@1/AC-11, J-17@1/AC-13, J-17@1/AC-21, J-17@1/AC-22.
test('J-17 launches a saved DemoBank copy directly, saves and exits',async({page})=>{
 await launchBankCopy(page);
 const app=page.getByRole('dialog',{name:/DemoBank/});
 await expect(app).toBeVisible();
 await expect(page.locator('#workspace')).toBeHidden();
 await expect(app.getByRole('button',{name:'Diagnostics'})).toHaveCount(0);
 await expect(app.getByRole('columnheader')).toHaveText(['Date','Booking','USD']);
 const saved=page.waitForResponse(r=>r.request().method()==='POST'&&r.request().postDataJSON().Action==='ui-event');
 await app.getByRole('button',{name:'Save',exact:true}).click();
 const response=await saved;
 expect(response.ok()).toBe(true);
 await response.finished();
 await expect(app.getByRole('alert')).toBeEmpty();
 const closed=new Promise(resolve=>child.once('exit',resolve));
 await app.getByRole('button',{name:'Done'}).click();
 await expect(page.locator('body')).toContainText('Application saved and closed.');
 expect(await closed).toBe(0);
 await launch(['--project','BankCopy']);
 await ready(page);
 await expect.poll(async()=>(await projectState(page)).Path).toMatch(/BankCopy\.db$/);
 await settings(page,'Run Status');
 await expect(page.getByLabel('Entry point').locator('option')).toContainText(['DemoApplication run']);
});

// Verifies: J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20, INC-0002/AC-01.
test('J-17 answers an agent form and recovers after cancellation',{tag:'@agent-form'},async({page})=>{
 await ready(page);
 await create(page);
 await page.getByRole('tab',{name:'Workspace',exact:true}).click();
 await page.locator('#workspace-editor .cm-content').click();
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText(`| panel ask result |
 panel := UIPanel new application.
 panel text: 'Trips'.
 panel columns: 2 rows: 1.
 ask := UIButton new.
 ask text: 'Ask'.
 result := UIStatus new.
 ask onAction: [result text: (Agent complete: 'Choose destination')].
 panel add: ask column: 1 row: 1 width: 1 height: 1.
 panel add: result column: 2 row: 1 width: 1 height: 1.
 panel`);
 await page.getByRole('button',{name:'Open interface'}).click();
 const panel=page.locator('#interaction-dialog');
 const ask=panel.getByRole('button',{name:'Ask',exact:true});
 const form=page.locator('dialog[open]').filter({hasText:'Fixture · Choose your trip'});
 await ask.click();
 await expect(form).toBeVisible();
 await expect(panel.locator('.interaction-grid')).toHaveAttribute('inert','');
 await expect(panel.locator('[aria-label="Settings"]')).toBeDisabled();
 await expect(panel.locator('details')).toContainText('Select a destination');
 await expect(panel.locator('details')).toContainText('Route options');
 await form.getByRole('button',{name:'Stop action'}).click();
 await expect(panel.getByRole('alert')).toContainText('cancelled');
 for(const action of ['Decline','Cancel']){
  await ask.click();
  await form.getByRole('button',{name:action,exact:true}).click();
  await expect(panel.getByRole('status')).toHaveText(action.toLowerCase());
 }
 await ask.click();
 await form.getByRole('button',{name:'Submit'}).click();
 await expect(form).toBeVisible();
 await form.getByLabel('Destination').fill('Bremen');
 await form.getByLabel('Transport').selectOption('Rail');
 await form.getByLabel('Destination').fill('Oldenburg');
 await form.getByRole('button',{name:'Submit'}).click();
 await expect(panel.getByRole('status')).toHaveText('Oldenburg by Rail');
 await expect(ask).toBeFocused();
});

// Verifies: INC-0002/AC-01, INC-0002/AC-04.
test('INC-0002 stages an MCP repair in a Workbench application and returns focus',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoBank');
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
 await project(page,'Save Project');
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(false);
 await page.getByLabel('Entry point').selectOption({label:'DemoApplication run'});
 await page.locator('#run-source').click();
 const panel=page.locator('#interaction-dialog');
 const open=panel.getByRole('button',{name:'Settings',exact:true});
 await open.focus();
 await page.keyboard.press('Enter');
 const modal=page.locator('#application-settings');
 await expect(modal.getByRole('tab')).toHaveText(['Models','Agents','MCP']);
 await modal.getByRole('tab',{name:'MCP'}).click();
 await modal.locator('#settings-mcp-connections').selectOption('Kiwi');
 await modal.getByRole('button',{name:'Edit Connection'}).click();
 const editor=page.locator('#workbench-dialog');
 await expect(editor.getByLabel('Connection name')).toHaveValue('Kiwi');
 await expect(editor.getByLabel('Connection name')).not.toBeEditable();
 const endpoint='http://127.0.0.1:8091/fixture';
 await editor.getByLabel('Streamable HTTP endpoint').fill(endpoint);
 await editor.getByRole('button',{name:'Stage Connection'}).click();
 await expect(modal.locator('#settings-mcp-details')).toContainText(endpoint);
 await page.keyboard.press('Escape');
 await expect(modal).toBeHidden();
 await expect(open).toBeFocused();
 await panel.getByRole('button',{name:'Done'}).click();
 await expect(panel).toBeHidden();
 await expect.poll(async()=>(await projectState(page)).Dirty).toBe(true);
 await mode(page,'AI');
 await page.getByRole('tab',{name:'MCP',exact:true}).click();
 await page.locator('#mcp-connections').selectOption('Kiwi');
 await expect(page.locator('#mcp-details')).toContainText(endpoint);
});

// Verifies: INC-0002/AC-01, INC-0002/AC-02, INC-0002/AC-03, INC-0002/AC-05.
test('INC-0002 configures Travel directly and preserves the itinerary across agent changes',async({page})=>{
 const {createServer}=await import('node:http');
 let completions=0;
 const provider=createServer(async(req,res)=>{
  if(req.headers.authorization!=='Bearer fixture-key')return res.writeHead(401).end();
  if(req.url==='/v1/models')return res.end(JSON.stringify({data:[{id:'fixture-model'}]}));
  if(req.url!=='/v1/responses')return res.writeHead(404).end();
  completions++;
  let body='';
  for await(const chunk of req)body+=chunk;
  const text=JSON.stringify({bookings:Array(120).fill({date:'2026-01-04',text:'Example',amount:'1.00'})});
  const response={status:'completed',output:[{type:'message',role:'assistant',status:'completed',content:[{type:'output_text',text}]}]};
  if(JSON.parse(body).stream){
   res.writeHead(200,{'Content-Type':'text/event-stream'});
   res.end('data: '+JSON.stringify({type:'response.completed',response})+'\n\n');
  }else res.end(JSON.stringify(response));
 });
 await new Promise(resolve=>provider.listen(0,'127.0.0.1',resolve));
 try{
  await launchBankCopy(page);
  const panel=page.locator('#interaction-dialog');
  const open=panel.getByRole('button',{name:'Settings',exact:true});
  const modal=page.locator('#application-settings');
  const editor=page.locator('#workbench-dialog');
  const confirm=name=>editor.getByRole('button',{name,exact:true}).click();
  const resume=()=>modal.getByRole('button',{name:/^Return to/}).click();
  await open.click();
  await modal.getByRole('tab',{name:'Models'}).click();
  await modal.getByRole('button',{name:'Add provider'}).click();
  await editor.getByLabel('Connection name').fill('Local');
  await editor.getByLabel('API base URL').fill('http://127.0.0.1:'+provider.address().port+'/v1');
  await confirm('Next');
  await editor.getByLabel('Session API key').fill('fixture-key');
  await confirm('Retrieve models');
  await confirm('Use model');
  await expect(modal.locator('#settings-model-default')).toContainText('Local / fixture-model');
  await resume();
  await panel.getByRole('button',{name:'Fetch'}).click();
  const balance=panel.getByText('Savings $1860.00');
  await expect(balance).toBeVisible();
  const travel=panel.getByRole('tab',{name:'Travel'});
  await travel.click();
  const itinerary=panel.getByRole('textbox');
  const draft='Bremen to Rome, May 4–11, one adult';
  await itinerary.fill(draft);
  const agent=panel.getByRole('button',{name:'Search with Agent'});
  await expect(agent).toBeHidden();
  const submitted=[];
  const track=req=>{if(req.postData()?.includes(draft))submitted.push(req.url());};
  page.on('request',track);
  await open.click();
  await modal.getByRole('tab',{name:'Agents'}).click();
  await modal.getByRole('button',{name:'Add agent'}).click();
  await editor.getByLabel('Agent name').fill('LocalAgent');
  await editor.getByLabel('Absolute executable path').fill('relative');
  await confirm('Next');
  await expect(editor.getByRole('alert')).toContainText('must be absolute');
  await expect(editor.getByLabel('Agent name')).toHaveValue('LocalAgent');
  await editor.getByLabel('Absolute executable path').fill(process.execPath);
  await confirm('Next');
  await editor.getByLabel('Optional arguments').fill(JSON.stringify([fileURLToPath(new URL('./form-agent.mjs',import.meta.url)),'--probe']));
  await confirm('Save agent');
  await expect(modal.locator('#settings-agent-list')).toHaveValue('LocalAgent');
  await expect(modal.locator('#settings-agent-list option')).toHaveText('LocalAgent (default)');
  await modal.getByRole('button',{name:'Test agent'}).click();
  await confirm('Test agent');
  await expect(modal.locator('#settings-status')).toContainText('ACP initialized');
  await resume();
  await expect(travel).toHaveAttribute('aria-selected','true');
  await expect(itinerary).toHaveValue(draft);
  page.off('request',track);
  expect(submitted).toEqual([]);
  await expect(agent).toBeVisible();
  await expect(balance).toBeVisible();
  const closed=new Promise(resolve=>child.once('exit',resolve));
  await panel.getByRole('button',{name:'Done'}).click();
  expect(await closed).toBe(0);
  expect(await readFile(join(directory,'.providers.json'),'utf8')).not.toContain('fixture-key');
  await launch(['--project','BankCopy','--run']);
  await page.goto(url);
  await expect(balance).toBeVisible();
  await travel.click();
  await expect(agent).toBeVisible();
  await itinerary.fill(draft);
  await open.click();
  await modal.getByRole('tab',{name:'Agents'}).click();
  await modal.getByRole('button',{name:'Remove agent'}).click();
  await confirm('Remove agent');
  await expect(modal.locator('#settings-agent-list option')).toHaveCount(0);
  await resume();
  await expect(itinerary).toHaveValue(draft);
  await expect(agent).toBeHidden();
  await expect(panel.getByRole('button',{name:'Search with Model'})).toBeVisible();
  expect(completions).toBe(1);
 }finally{provider.close();}
});

// Verifies: J-17@2/AC-23, J-17@2/AC-24.
test('J-17 colours Workspace code and clears corrected syntax errors',async({page})=>{
 await ready(page);
 await create(page);
 await page.getByRole('tab',{name:'Workspace',exact:true}).click();
 const pane=page.locator('#workspace-editor');
 await pane.locator('.cm-content').click();
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText("items do: [:item | Transcript show: '🌍'. item");
 await expect(pane.locator('.cm-st-class')).toHaveText('Transcript');
 await expect(pane.locator('.cm-st-string')).toHaveText("'🌍'");
 await expect(pane.locator('.st-syntax-error')).toHaveAttribute('title',/closing bracket/);
 await page.keyboard.insertText(']');
 await expect(pane.locator('.st-syntax-error')).toHaveCount(0);
 await expect(pane.locator('.cm-matchingBracket')).toHaveCount(2);
 await page.evaluate(()=>{
  const view=workspaceUI.workspaceEditor;
  const anchor=view.state.doc.toString().lastIndexOf('item');
  view.dispatch({selection:{anchor,head:anchor+4}});
 });
 await expect(pane.locator('.cm-st-occurrence')).toHaveText('item');
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText('true ifTrue: [');
 await page.keyboard.press('Enter');
 await expect.poll(()=>page.evaluate(()=>workspaceUI.workspaceEditor.state.doc.toString())).toBe('true ifTrue: [\n    ');
});

// Verifies: J-20@1/AC-05, J-20@1/AC-07, J-20@1/AC-15, J-20@1/AC-17, J-20@1/AC-18.
test('J-18 typed calculator preserves selection, drafts and history through J-20 diagnostics',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoTableCalculator');
 await page.getByLabel('Entry point').selectOption({label:'DemoTableCalculator run'});
 await page.locator('#run-source').click();
 const app=page.getByRole('dialog',{name:'DemoTableCalculator'});
 const field=name=>app.getByLabel(name,{exact:true});
 const rows=app.locator('tbody tr[aria-selected]');
 const choose=async(name,value)=>{
  if(await field(name).inputValue()===value)return;
  await field(name).selectOption(value);
  await expect(app.locator('.interaction-grid')).not.toHaveAttribute('inert','');
  await expect(field(name)).toHaveValue(value);
 };
 const execute=async(name,a,first,op,b,second,output,expected)=>{
  await choose('Operation',op);
  await choose('Left type',first);
  await field('Reference').fill(name);
  await field('Left value').fill(a);
  if(op==='Convert'){
   await expect(field('Right value')).toBeDisabled();
   await expect(field('Right type')).toBeDisabled();
  }else{
   await choose('Right type',second);
   await field('Right value').fill(b);
  }
  await choose('Result type',output);
  const count=await rows.count();
  await app.getByText('EXECUTE AS',{exact:true}).click();
  if(expected===null){
   const error=page.locator('#application-error');
   await expect(error).toContainText(/zero/i);
   await error.getByRole('button',{name:'Diagnostics'}).click();
   const diagnostics=page.locator('#application-diagnostics');
   await expect(diagnostics.getByRole('tab')).toHaveText(['Diagnostics','Inspector','Interactions']);
   await expect(diagnostics.locator('.diagnostic-error')).toContainText(/zero/i);
   await expect(diagnostics.getByLabel('Diagnostic source')).toBeVisible();
   await diagnostics.locator('.diagnostic-frames button').last().click();
   await diagnostics.getByRole('tab',{name:'Inspector'}).click();
   await expect(diagnostics.getByRole('tabpanel',{name:'Inspector'})).toContainText(/receiver|self/i);
   await diagnostics.getByRole('button',{name:'Close diagnostics'}).click();
   await expect(error).toBeVisible();
   await error.getByRole('button',{name:'Close'}).click();
   await expect(app.getByRole('alert')).toContainText(/zero/i);
   await expect(field('Reference')).toHaveValue(name);
   await expect(rows).toHaveCount(count);
   return;
  }
  await expect(rows).toHaveCount(count+1);
  await expect(rows.last().locator('td').last()).toHaveText(expected);
  for(const [label,value] of Object.entries({
   Reference:'','Left value':'','Left type':'String',Operation:'Add',
   'Right value':'','Right type':'String','Result type':'Automatic'
  })){
   await expect(field(label)).toBeEnabled();
   await expect(field(label)).toHaveValue(value);
  }
 };
 await execute('price','12.5','String','Add','150','Decimal','Float','162.5');
 await execute('total','$price','Decimal','Multiply','10','Integer','Decimal','1625.00');
 await execute('','$total','Decimal','Divide','3','Integer','Fraction','1625/3');
 await execute('','$1','Fraction','Convert','','','Decimal','541.67');
 await rows.nth(1).click();
 await expect(rows.nth(1)).toHaveAttribute('aria-selected','true');
 await rows.nth(1).press('ArrowDown');
 await expect(rows.nth(2)).toHaveAttribute('aria-selected','true');
 await expect(rows.nth(2)).toBeFocused();
 await expect(field('Left value')).toHaveValue('$1');
 await execute('','$1','Fraction','Multiply','3','Integer','Automatic','1625');
 await execute('','9223372036854775807','Integer','Add','1','Integer','Automatic','9223372036854775808');
 await execute('','$3','Integer','Convert','','','String','1625');
 await execute('retry','4','Integer','Divide','0','Integer','Automatic',null);
 await execute('retry','4','Integer','Divide','2','Integer','Automatic','2');
 // The minimum grid height can accommodate eight rows without scrolling.
 for(let count=9;count<=24;count++){
  await field('Left value').fill(String(count));
  await field('Right value').fill('1');
  await app.getByText('EXECUTE AS',{exact:true}).click();
  await expect(rows).toHaveCount(count);
 }
 await page.setViewportSize({width:640,height:420});
 await rows.first().press('End');
 await expect(rows.last()).toHaveAttribute('aria-selected','true');
 await expect(rows.last()).toBeFocused();
 await expect.poll(()=>app.locator('.reader').evaluate(el=>el.scrollTop)).toBeGreaterThan(0);
 await app.getByText('Clear history',{exact:true}).click();
 await page.getByRole('button',{name:'Cancel',exact:true}).click();
 await expect(rows).toHaveCount(24);
});

test('J-18 class links reveal the current class and follow overrides',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoTableCalculator');
 await mode(page,'Classes');
 await classBrowser(page).click();
 const tree=page.getByRole('list',{name:'Class tree'});
 const button=(scope,name)=>scope.getByRole('button',{name,exact:true});
 const path=page.getByRole('navigation',{name:'Class hierarchy'});
 await button(tree,'Expand Demo').click();
 await button(tree,'DemoTableCalculator').click();
 await expect(path).toHaveText('Object › Demo › DemoTableCalculator › interface › run');
 const reference=page.locator('#editor .cm-st-class').filter({hasText:/^DemoCalculator$/});
 await reference.click();
 await expect(path).toContainText('DemoTableCalculator');
 await page.keyboard.press('ControlOrMeta+Enter');
 await expect(path).toHaveText('Object › Demo › DemoCalculator › accessing › yourself');
 await button(tree,'DemoTableCalculator').click();
 await expect(path).toContainText('DemoTableCalculator');
 await reference.click({modifiers:['ControlOrMeta']});
 await expect(path).toHaveText('Object › Demo › DemoCalculator › accessing › yourself');
 await expect(page.getByText('Inherited from Object',{exact:true})).toBeVisible();
 await button(tree,'Collapse Demo').click();
 await button(path,'DemoCalculator').click();
 await expect(button(tree,'DemoCalculator')).toBeInViewport();
 await button(path,'Demo').click();
 await expect(path).toHaveText('Object › Demo › accessing › yourself');
 await button(tree,'Expand Number').click();
 await button(tree,'Float').click();
 await button(page.locator('#protocols'),'converting').click();
 await button(page.locator('#methods'),'asInteger').click();
 await button(path,'Number').click();
 await expect(path).toHaveText('Object › Number › converting › asInteger');
 await expect(page.locator('#builtin-reference')).toContainText('runtime (Number)');
});

test('J-20 library exchange preserves a method draft and previews collisions',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoTableCalculator');
 await mode(page,'Classes');
 await classBrowser(page).click();
 const tree=page.getByRole('list',{name:'Class tree'});
 await tree.getByRole('button',{name:'Expand Demo',exact:true}).click();
 await tree.getByRole('button',{name:'DemoTableCalculator',exact:true}).click();
 const editor=page.locator('#editor .cm-content');
 await editor.click();
 await page.keyboard.press('ControlOrMeta+End');
 await page.keyboard.insertText(' "private draft"');
 const dialog=page.locator('#workbench-dialog');
 await page.locator('#export-library').click();
 await dialog.getByRole('button',{name:'Export Library'}).click();
 await expect(page.locator('#message')).toContainText('files/DemoTableCalculator.stai.json');
 const source=await readFile(join(directory,'files','DemoTableCalculator.stai.json'),'utf8');
 expect(JSON.parse(source).classes[0].definition.class).toBe('DemoTableCalculator');
 expect(source).not.toContain('private draft');
 const choose=async()=>{
  await page.locator('#import-library').click();
  await expect(dialog.getByLabel('Library file')).toHaveValue('DemoTableCalculator.stai.json');
  await dialog.getByRole('button',{name:'Preview'}).click();
  await expect(dialog).toContainText('Local revision 1 exists');
 };
 await choose();
 await dialog.getByRole('button',{name:'Cancel'}).click();
 await choose();
 await dialog.getByRole('checkbox',{name:/DemoTableCalculator extends/}).check();
 await dialog.getByRole('button',{name:'Stage Selection'}).click();
 await expect(page.locator('#message')).toContainText('revision 2');
 await expect(editor).toContainText('private draft');
});

test('J-19 calculator proposes CSV and respects cancellation',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoTableCalculator');
 await page.getByLabel('Entry point').selectOption({label:'DemoTableCalculator run'});
 await page.locator('#run-source').click();
 const app=page.getByRole('dialog',{name:'DemoTableCalculator'});
 const dialog=page.locator('#workbench-dialog');
 for(const label of ['Cancel','Create file','Cancel']){
  await app.getByRole('button',{name:'Export CSV'}).click();
  await expect(dialog).toContainText('history.csv');
  await dialog.getByRole('button',{name:label}).click();
  await expect(app.locator('.interaction-grid')).not.toHaveAttribute('inert','');
 }
});

// Verifies: J-20@1/AC-01, J-20@1/AC-03, J-20@1/AC-04, J-20@1/AC-05,
// J-20@1/AC-06, J-20@1/AC-07, J-20@1/AC-09, J-20@1/AC-18.
test('J-20 Workspace failure preserves the executing source, inspected values and changed draft',async({page})=>{
 await ready(page);
 await create(page);
 const tab=name=>page.getByRole('tab',{name,exact:true});
 await tab('Workspace').click();
 const source=page.locator('#workspace-editor .cm-content');
 await source.click();
 await page.keyboard.insertText(`| values |
values := OrderedCollection new.
values add: 'first'.
Diagnostics inspect: values named: 'before'.
values add: 'second'.
Diagnostics inspect: values named: 'after'.
true ifTrue: [true ifTrue: [1 / 0]]`);
 await page.getByRole('button',{name:'Run Workspace'}).click();
 await expect(tab('Diagnostics')).toHaveAttribute('aria-selected','true');
 const snapshot=page.getByLabel('Diagnostic source');
 await expect(snapshot).toHaveAttribute('contenteditable','false');
 await expect(snapshot).toContainText('1 / 0');
 await expect(page.locator('.diagnostic-frames button')).toHaveCount(3);
 await tab('Workspace').click();
 await source.click();
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText('42');
 await tab('Diagnostics').click();
 await page.getByRole('button',{name:'Open in Editor'}).click();
 await expect(source).toHaveText('42');
 await tab('Evaluations').click();
 const history=page.locator('#session-history');
 for(const label of ['before','after']){
  const item=history.locator('details').filter({hasText:label});
  await item.locator('summary').click();
  await item.getByRole('button',{name:'Open in Inspector'}).click();
  const inspector=page.locator('#detached-inspector');
  await inspector.locator('summary').first().click();
  await expect(inspector).toContainText('first');
  if(label==='before')await expect(inspector).not.toContainText('second');
  else await expect(inspector).toContainText('second');
  await tab('Evaluations').click();
 }
 await history.getByRole('button',{name:'Clear history'}).click();
 await expect(history).toContainText('No completed executions');
 await expect(page.locator('#detached-inspector')).toBeEmpty();
 await expect(snapshot).toHaveCount(0);
});

// Verifies: J-20@1/AC-03, J-20@1/AC-10, J-20@1/AC-11, J-20@1/AC-13,
// J-20@1/AC-14, J-20@1/AC-15, J-20@1/AC-16, J-20@1/AC-17, J-20@1/AC-18.
test('J-20 direct DemoBank keeps a successful malformed reply separate from the decoder failure',async({page})=>{
 const {createServer}=await import('node:http');
 let completions=0;
 const provider=createServer(async(req,res)=>{
  if(req.headers.authorization!=='Bearer fixture-key')return res.writeHead(401).end();
  if(req.url==='/v1/models')return res.end(JSON.stringify({data:[{id:'fixture-model'}]}));
  if(req.url!=='/v1/responses')return res.writeHead(404).end();
  completions++;
  let body='';
  for await(const chunk of req)body+=chunk;
  const text='malformed fixture-key';
  const response={status:'completed',output:[{type:'message',role:'assistant',status:'completed',content:[{type:'output_text',text}]}]};
  if(JSON.parse(body).stream){
   res.writeHead(200,{'Content-Type':'text/event-stream'});
   res.end('data: '+JSON.stringify({type:'response.completed',response})+'\n\n');
  }else res.end(JSON.stringify(response));
 });
 await new Promise(resolve=>provider.listen(0,'127.0.0.1',resolve));
 try{
  await launchBankCopy(page,['--diagnostics']);
  const panel=page.locator('#interaction-dialog');
  const modal=page.locator('#application-settings');
  const editor=page.locator('#workbench-dialog');
  const confirm=name=>editor.getByRole('button',{name,exact:true}).click();
  await panel.getByRole('button',{name:'Settings'}).click();
  await modal.getByRole('button',{name:'Add provider'}).click();
  await editor.getByLabel('Connection name').fill('Local');
  await editor.getByLabel('API base URL').fill('http://127.0.0.1:'+provider.address().port+'/v1');
  await confirm('Next');
  await editor.getByLabel('Session API key').fill('fixture-key');
  await confirm('Retrieve models');
  await confirm('Use model');
  await modal.getByRole('button',{name:/^Return to/}).click();
  await panel.getByRole('button',{name:'Fetch'}).click();
  const error=page.locator('#application-error');
  await error.getByRole('button',{name:'Diagnostics'}).click();
  const diagnostics=page.locator('#application-diagnostics');
  await expect(diagnostics.locator('.diagnostic-frames')).toContainText('decode:');
  await diagnostics.getByRole('tab',{name:'Interactions'}).click();
  const entries=diagnostics.locator('.diagnostic-event');
  await expect(entries.filter({hasText:/MCP.*success/}).first()).toBeVisible();
  const model=entries.filter({hasText:/Model.*success/}).first();
  await model.locator('summary').click();
  await expect(model).toContainText('malformed');
  await expect(diagnostics).not.toContainText('fixture-key');
  await page.keyboard.press('Escape');
  await error.getByRole('button',{name:'Close'}).click();
  await panel.getByRole('button',{name:'Save',exact:true}).click();
  await panel.getByRole('button',{name:'Diagnostics'}).click();
  await diagnostics.getByRole('tab',{name:'Interactions'}).click();
  await expect(diagnostics.locator('.diagnostic-history button').first()).toContainText('success');
  await page.keyboard.press('Escape');
  await expect(panel.getByRole('button',{name:'Fetch'})).toBeVisible();
  expect(completions).toBe(1);
  const closed=new Promise(resolve=>child.once('exit',resolve));
  await panel.getByRole('button',{name:'Done'}).click();
  expect(await closed).toBe(0);
  await launch(['--project','BankCopy']);
  await ready(page);
  await expect(page.locator('#session-history')).toContainText('No completed executions');
 }finally{
  provider.close();
 }
});

// Verifies: J-20@5/AC-25.
test('J-20 Run Workspace evaluates an unstaged expression without an entry point',async({page})=>{
 await ready(page);
 await create(page);
 const workspace=page.getByRole('tab',{name:'Workspace',exact:true});
 await workspace.click();
 const source=page.locator('#workspace-editor .cm-content');
 await source.click();
 await page.keyboard.insertText('6 * 7');
 await page.getByRole('button',{name:'Run Workspace'}).click();
 await expect(page.locator('#run-output')).toHaveText('42');
 await workspace.click();
 await expect(source).toHaveText('6 * 7');
});
