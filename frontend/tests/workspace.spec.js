import {test,expect} from '@playwright/test';
import {spawn} from 'node:child_process';
import {mkdtemp,rm,readFile} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
let child,url,directory;
test.beforeEach(async({}, testInfo)=>{
 directory=await mkdtemp(join(tmpdir(),'smalltalk-ui-'));
 const configured = testInfo.tags.includes('@configured-model');
 const env = {...process.env, STAI_ACP_AGENTS:"", OPENAI_API_KEY:configured ? 'credential-free-placeholder' : '', OPENAI_MODEL:configured ? 'fixture-model' : ''};
 child=spawn(process.env.STAI_BINARY || '/tmp/smalltalk-ai-stai',['--web','--data-dir',directory],{stdio:['ignore','pipe','pipe'],env});
 url=await new Promise((resolve,reject)=>{
  child.once('error',reject);let text='';child.stdout.on('data',data=>{text+=data;const match=text.match(/http:\/\/127\.0\.0\.1:\d+\/#\w+/);if(match)resolve(match[0]);});child.once('exit',code=>reject(Error('Server exited '+code)));child.stderr.on('data',data=>process.stderr.write(data));
 });
});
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
   && panel('project').group.panels.map(p=>p.id).join(',')==='project,browser,properties,provider,contexts,mcp,run-status' && panel('project').group===panel('browser').group
   && panel('editor').group.panels.findIndex(p=>p.id==='transcript')===panel('editor').group.panels.findIndex(p=>p.id==='workspace')+1
   && ['workspace','inspector','debugger','activity'].every(id=>panel(id).group===panel('editor').group);
 })).toBe(true);
 for (const name of ['Project','Briefs','Models','Run Status','Classes','Details','Editor','Workspace','Inspector','Debugger','Evaluations']) {
  if (['Briefs','Models'].includes(name)) await mode(page,'AI');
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
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Reset Layout',exact:true}).click();expect(await page.evaluate(()=>workspaceUI.dock.panels.length)).toBe(14);await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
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
  for (const id of ['creation','contexts','provider','run-status']) delete layout.panels[id];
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
 expect(result).toEqual({version:14,left:7,right:'workspace'});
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
 await expect(menu.getByRole('button')).toHaveText(['Stage DemoBank']);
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
 await expect(left).toHaveText(['Models','Briefs','MCP']);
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

test('DemoBank stages and opens the statement explorer',async({page})=>{
 await ready(page);
 await create(page);
 await menu(page,'demos-menu','Stage DemoBank');
 await page.getByLabel('Entry point').selectOption({label:'DemoApplication run'});
 await page.locator('#run-source').click();
 const dialog = page.getByRole('dialog',{name:/DemoBank/});
 await expect(dialog.getByRole('button',{name:'Fetch'})).toBeVisible();
 await expect(dialog.getByRole('textbox')).toHaveCount(0);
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
  await page.locator('#remove-provider').click();
  await confirm('Remove provider');
  await expect(page.locator('#model-providers option')).toHaveCount(0);
 } finally {provider.close();}
});
