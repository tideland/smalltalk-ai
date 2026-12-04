import {test,expect} from '@playwright/test';
import {spawn} from 'node:child_process';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
let child,url,directory;
test.beforeEach(async({}, testInfo)=>{
 directory=await mkdtemp(join(tmpdir(),'smalltalk-ui-'));
 const configured = testInfo.tags.includes('@configured-model');
 const env = {...process.env, OPENAI_API_KEY:configured ? 'credential-free-placeholder' : '', OPENAI_MODEL:configured ? 'fixture-model' : ''};
 child=spawn(process.env.IDE_BINARY || '/tmp/smalltalk-ai-j05-ide',['--web','--projects',directory],{stdio:['ignore','pipe','pipe'],env});
 url=await new Promise((resolve,reject)=>{
  child.once('error',reject);let text='';child.stdout.on('data',data=>{text+=data;const match=text.match(/http:\/\/127\.0\.0\.1:\d+\/#\w+/);if(match)resolve(match[0]);});child.once('exit',code=>reject(Error('Server exited '+code)));child.stderr.on('data',data=>process.stderr.write(data));
 });
});
test.afterEach(async()=>{if(child && child.exitCode===null && child.signalCode===null){child.kill('SIGTERM');await new Promise(resolve=>child.once('exit',resolve));}await rm(directory,{recursive:true,force:true});});
async function ready(page){await page.goto(url);await expect(page.locator('#connection')).toHaveText('Notifications connected.');}
async function menu(page, menuID, name) {
 await page.locator(`#${menuID} summary`).click();
 await page.locator(`#${menuID}`).getByRole('button',{name,exact:true}).click();
}
const project = (page, name) => menu(page, 'project-menu', name);
const settings = (page, name) => menu(page, 'settings-menu', name);
async function create(page){
 await project(page,'New Project…');
 await page.locator('#create').click();await expect(page.locator('#project-state')).toContainText('Project saved.');}
async function type(page,text){await page.locator('#editor .cm-content').click();await page.keyboard.insertText(text);}

async function runState(page) {
 const text = await page.locator('#run').textContent();
 return text?.trimStart().startsWith('{') ? JSON.parse(text).State : undefined;
}

test('project lifecycle, immutable definitions, browser and staged dirty protection',async({page})=>{
 await ready(page);await create(page);await type(page,'example source');
 await page.locator('#stage').click();await expect(page.locator('#project-state')).toContainText('Unsaved project changes');
 await project(page,'Close Project');await page.locator('#project-exit').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#project-state')).toContainText('Unsaved project changes');
 await project(page,'Save Project');await expect(page.locator('#project-state')).toContainText('Project saved.');
 await type(page,' changed');
 await page.locator('#stage').click();await expect(page.locator('#message')).toContainText('immutable');await expect(page.locator('#editor .cm-content')).toContainText('changed');
 await page.getByText('Definition properties',{exact:true}).click();
 await page.locator('#close-document').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#editor .cm-content')).toContainText('changed');
 await page.locator('#close-document').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Discard Drafts',exact:true}).click();await expect(page.locator('#editor .cm-content')).toHaveText('');
 await project(page,'Close Project');await expect(page.locator('#project-state')).toHaveText('No project open.');
 await project(page,'Open Project…');await page.locator('#files').selectOption('project.db');await page.locator('#open').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await page.locator('#load').click();await expect(page.locator('#editor .cm-content')).toHaveText('example source');
 await page.locator('#filename').fill('other.db');
 await page.locator('#create').click();
 await expect(page.locator('#project-state')).toHaveText('other.db Project saved.');
 await type(page,'second project');
 await page.locator('#stage').click();
 await page.locator('#files').selectOption('project.db');
 await page.locator('#open').click();
 await expect(page.locator('#project-exit')).toContainText('Switch to project.db?');
 await page.locator('#project-exit').getByRole('button',{name:'Save and Continue'}).click();
 await expect(page.locator('#project-state')).toContainText('project.db');
});

test('editor DOM, selection, undo survive updates, docking, tabs and resize',async({page})=>{
 const errors=[];page.on('pageerror',error=>errors.push(error.message));await ready(page);
 expect(await page.evaluate(()=>{
  const {dock}=workspaceUI;
  const panel=id=>dock.getPanel(id);
  const position=selector=>document.querySelector(selector).closest('.panel').getBoundingClientRect();
  const project=position('#tree'), browser=position('#classes'), editor=position('#editor');
  return project.left<browser.left && browser.left<editor.left
   && editor.width>browser.width
   && panel('project').group.panels.length===1
   && panel('editor').group.panels.findIndex(p=>p.id==='transcript')===panel('editor').group.panels.findIndex(p=>p.id==='workspace')+1
   && panel('editor').group.panels.findIndex(p=>p.id==='inspector')===panel('editor').group.panels.findIndex(p=>p.id==='transcript')+1
   && ['workspace','transcript','inspector','debugger','activity'].every(id=>panel(id).group===panel('editor').group);
 })).toBe(true);
 for (const name of ['Browser','Class Properties','All Methods','Editor','Workspace','Transcript','Inspector','Debugger','Evaluations']) {
  const tab=page.getByRole('tab',{name,exact:true});
  await expect(tab).toHaveCount(1);
  await expect(tab.getByRole('button',{name:/close/i})).toHaveCount(0);
  await tab.press('Delete');
  await tab.press('Backspace');
  await expect(tab).toHaveCount(1);
 }
 await page.getByRole('tab',{name:'Editor',exact:true}).click();
 await create(page);await type(page,'preserved');
 await expect(page.locator('#editor .cm-cursor').first()).toHaveCSS('border-left-color','rgb(31, 35, 40)');
 await page.evaluate(()=>{window.originalEditor=workspaceUI.editor;window.originalDOM=workspaceUI.editor.dom;workspaceUI.editor.dispatch({selection:{anchor:3}});});
 await page.locator('#refresh').click();
 await page.evaluate(()=>{const {dock}=workspaceUI;dock.getPanel('activity').api.moveTo({group:dock.getPanel('editor').group,position:'center'});dock.getPanel('activity').api.setActive();dock.getPanel('editor').api.setActive();dock.getPanel('editor').api.moveTo({group:dock.getPanel('project').group,position:'below'});});
 await page.setViewportSize({width:1200,height:850});
 expect(await page.evaluate(()=>workspaceUI.editor===originalEditor && workspaceUI.editor.dom===originalDOM && workspaceUI.editor.state.selection.main.anchor===3)).toBe(true);
 await page.locator('#editor .cm-content').click();await page.keyboard.press('ControlOrMeta+z');await expect(page.locator('#editor .cm-content')).toHaveText('');expect(errors).toEqual([]);
});

test('layout restoration, reset protection, corrupt fallback and draft recovery',async({page})=>{
 await ready(page);await create(page);await type(page,'recover draft');
 await page.evaluate(()=>{workspaceUI.dock.getPanel('activity').api.moveTo({group:workspaceUI.dock.getPanel('browser').group,position:'center'});});
 await expect.poll(()=>page.evaluate(()=>JSON.parse(localStorage.getItem('smalltalk-ai.layout.v1'))?.layout.panels.activity)).toBeTruthy();
 const groups=await page.evaluate(()=>workspaceUI.dock.groups.length);
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
 page.once('dialog',dialog=>dialog.accept());await page.reload();await page.evaluate(()=>workspaceUI.dock.getPanel('editor').api.setActive());await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');expect(await page.evaluate(()=>workspaceUI.dock.groups.length)).toBe(groups);
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Reset Layout',exact:true}).click();expect(await page.evaluate(()=>workspaceUI.dock.panels.length)).toBe(10);await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
 await page.addInitScript(()=>localStorage.setItem('smalltalk-ai.layout.v1','{broken'));
 page.once('dialog',dialog=>dialog.accept());await page.reload();await expect(page.locator('#message')).toContainText('Invalid or incompatible layout');await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
});

test('ReviewNotes runs, verifies, previews, accepts, saves, reopens and reruns',async({page})=>{
 await ready(page);await create(page);await settings(page,'Demo');await page.locator('#example').click();
 await expect(page.locator('#project-state')).toContainText('Unsaved project changes');
 await project(page,'Save Project');await settings(page,'Run Status');await page.locator('#run-source').click();
 await expect.poll(async()=>runState(page)).toBe('succeeded');
 await expect(page.locator('#object-preview')).toContainText('Dictionary');
 await page.locator('#release').click();await page.locator('#accept-result').click();await project(page,'Save Project');
 await expect(page.locator('#project-state')).toContainText('Project saved.');
 await project(page,'Close Project');await project(page,'Open Project…');await page.locator('#files').selectOption('project.db');await page.locator('#open').click();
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
 await newClass('Review','Object');
 const tab = name => page.getByRole('tab',{name,exact:true});
 await tab('Class Properties').click();
 await expect(page.getByLabel('Superclass',{exact:true})).toHaveValue('Object');
 await page.getByLabel('Instance variables').fill('notes');
 await tab('Browser').click();
 const dialog=page.locator('#workbench-dialog');
 await page.locator('#new-protocol').click();
 await dialog.getByLabel('Protocol name').fill('evaluation');
 await dialog.getByRole('button',{name:'Create Protocol',exact:true}).click();
 await page.locator('#new-method').click();
 await expect(dialog.getByLabel('Method header')).toHaveValue('');
 await dialog.getByLabel('Method header').fill('review: input');
 await dialog.getByLabel('Method header').press('Enter');
 await expect(page.locator('#method-path')).toHaveText('Review › evaluation › review:');
 await tab('All Methods').click();
 const overview = page.getByRole('list',{name:'All methods'});
 await expect(overview.locator('[data-origin="own"]')).toContainText('review:Own · Review');
 await tab('Browser').click();
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('Review revision 1 staged');
 await newClass('DetailedReview','Review');
 await tab('Class Properties').click();
 await expect(page.getByLabel('Superclass',{exact:true})).toHaveValue('Review');
 await tab('All Methods').click();
 await expect(overview.locator('[data-origin="inherited"]').filter({hasText:'review:'})).toContainText('Inherited · Review');
 await tab('Browser').click();
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('DetailedReview revision 1 staged');
 await project(page,'Save Project');
 await project(page,'Close Project');
 await page.locator('#files').selectOption('project.db');
 await page.locator('#open').click();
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

test('workspace syntax errors carry a selectable source location',async({page})=>{
 await ready(page);await create(page);
 await settings(page,'Demo');
 await page.locator('#example').click();
 await page.getByRole('tab', {name:'Workspace',exact:true}).click();
 await page.locator('#workspace-editor .cm-content').click();await page.keyboard.press('ControlOrMeta+a');await page.keyboard.insertText('[');
 await page.locator('#stage-workspace').click();await page.locator('#run-workspace').click();
 await expect.poll(async()=>runState(page)).toBe('failed');
 await expect(page.locator('#message')).toContainText('workspace review-notes@2:1:1');
 await expect.poll(()=>page.evaluate(()=>{
  const {from,to}=workspaceUI.workspaceEditor.state.selection.main;
  return workspaceUI.workspaceEditor.state.doc.sliceString(from,to);
 })).toBe('[');
 await expect.poll(()=>page.evaluate(()=>workspaceUI.state.Borrowed)).toBe(false);
});

test('disconnect keeps project open and shutdown is visible',async({page})=>{
 await ready(page);await create(page);
 await page.evaluate(()=>workspaceUI.source.dispatchEvent(new Event('error')));await page.locator('#refresh').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await page.reload();await expect(page.locator('#connection')).toHaveText('Notifications connected.');
 const exit=new Promise(resolve=>child.once('exit',resolve));child.kill('SIGTERM');await exit;
 await expect(page.locator('#message')).toContainText('Server stopped.');
});

test('stages and runs Smalltalk block iteration from the workspace', async ({page}) => {
 await ready(page);
 await create(page);
 await settings(page,'Demo');
 await page.locator('#example').click();
 await expect(page.locator('#message')).toContainText('ReviewNotes');
 await page.getByRole('tab', {name: 'Workspace', exact: true}).click();
 const editor = page.locator('#workspace-editor .cm-content');
 await editor.click();
 await page.keyboard.press('ControlOrMeta+a');
 await page.keyboard.insertText(`| items result |
items := OrderedCollection new.
items add: 'Check the backup procedure'.
items do: [:item | result := ReviewNotes new initialize. result addFinding: item].
true ifTrue: [result copyFindings] ifFalse: [missingVariable]`);
 await page.locator('#stage-workspace').click();
 await expect(page.locator('#message')).toContainText('ReviewNotes revision 2 staged');
 await page.locator('#run-workspace').click();
 await expect.poll(async () => runState(page)).toBe('succeeded');
 await expect(page.locator('#object-preview')).toContainText('Check the backup procedure');
});

test('scrolling to either end of a workbench area keeps the page in place', async ({page}) => {
 await ready(page);
 const rootPosition = () => page.evaluate(() => ({
  scrollY: window.scrollY,
  headerTop: document.querySelector('header').getBoundingClientRect().top,
 }));
 const initialPosition = await rootPosition();

 for (const [tab, selector] of [
  ['Browser', '#classes'],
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
 const classes = page.locator('#classes');
 await expect(classes.getByRole('button', {name: 'Object', exact: true})).toHaveAttribute('data-builtin', 'true');
 await project(page,'Project View');
 const projectTree = page.locator('#tree');
 await expect(projectTree.getByRole('list',{name:'Queries',exact:true})).toBeVisible();

 await expect(classes.getByRole('button', {name: 'Dictionary', exact: true})).toBeHidden();
 await classes.getByRole('button', {name: 'Expand Collection', exact: true}).click();
 await classes.getByRole('button', {name: 'Dictionary', exact: true}).click();
 await page.locator('#protocols').getByRole('button', {name: 'enumerating', exact: true}).click();
 await page.locator('#methods').getByRole('button', {name: 'keysAndValuesDo:', exact: true}).click();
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
 await expect(page.getByRole('tab', {name:/^(Project|Structure|Settings)$/})).toHaveCount(0);
 await expect(page.locator('#example')).toBeHidden();
 await expect(page.locator('#run-state')).toBeHidden();

 await create(page);
 await settings(page,'Demo');
 await expect(title).toHaveText('Demo');
 await expect(tree).toBeHidden();
 await page.locator('#example').click();
 await expect(page.locator('#message')).toContainText('ReviewNotes');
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
   ID:41,State:'queued',Query:{Identifier:'review-notes-model',Version:2},Model:'fixture-model'
  }});
  workspaceUI.source.dispatchEvent(new MessageEvent('workspace',{data}));
 });
 await settings(page,'Run Status');
 await expect(title).toHaveText('Run Status');
 await expect(page.locator('#run-state')).toHaveText('Run 41 (queued) · review-notes-model@2 · fixture-model');
 await expect(page.locator('#cancel')).toBeEnabled();
 await expect(page.locator('#run-guidance')).toContainText('Waiting for the local worker');
 await settings(page,'Demo');
 await expect(page.locator('#example')).toBeDisabled();
 await project(page,'Project View');
 await expect(title).toHaveText('Project: project.db');
 await expect(tree.getByText('Executions',{exact:true})).toBeVisible();
 await settings(page,'Run Status');
 await expect(page.locator('#run-state')).toHaveText('Run 41 (queued) · review-notes-model@2 · fixture-model');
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
 await settings(page,'Demo');
 await page.locator('#example').click();
 await expect(page.locator('#message')).toContainText('ReviewNotes');
 await project(page,'Project View');

 const tree = page.locator('#tree');
 const lists = tree.getByRole('list');
 await expect(lists).toHaveCount(4);
 await expect(lists.nth(0)).toHaveAccessibleName('Queries');
 await expect(lists.nth(1)).toHaveAccessibleName('Agents');
 await expect(lists.nth(2)).toHaveAccessibleName('Contexts');
 await expect(lists.nth(3)).toHaveAccessibleName('Executions');
 await expect(lists.nth(0).getByRole('button',{name:'review-notes',exact:true})).toBeVisible();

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

test('J-09 OpenAI ReviewNotes asks before submitting and reports missing configuration', async ({page}) => {
 await ready(page);
 await create(page);
 await settings(page,'Demo');
 await page.locator('#model-example').click();
 await expect(page.locator('#message')).toContainText('OpenAI ReviewNotes');
 await settings(page,'Run Status');
 await expect(page.locator('#run-source')).toBeHidden();
 await page.locator('#run-model').click();
 const confirmation = page.locator('#workbench-dialog');
 await expect(confirmation).toContainText('will be sent to OpenAI');
 await confirmation.getByRole('button',{name:'Cancel',exact:true}).click();
 await expect(page.locator('#run-state')).toHaveText('No run yet.');
 await page.locator('#run-model').click();
 await confirmation.getByRole('button',{name:'Run with OpenAI',exact:true}).click();
 await expect(page.locator('#message')).toContainText('configure OPENAI_API_KEY and OPENAI_MODEL');
 await expect(page.locator('#run-state')).toHaveText('No run yet.');
});

test('J-10 Project tree opens staged definitions and distinguishes saved and current executions', async ({page}) => {
 await ready(page);
 await create(page);
 await settings(page,'Demo');
 await page.locator('#model-example').click();
 await expect(page.locator('#message')).toContainText('OpenAI ReviewNotes');
 await page.locator('#example').click();
 await expect(page.locator('#message')).toContainText('Local ReviewNotes');
 await project(page,'Project View');

 const tree = page.locator('#tree');
 const leaf = name => tree.getByRole('button',{name,exact:true});
 await expect(leaf('review-notes')).toBeVisible();
 await expect(leaf('review-notes-model')).toBeVisible();
 await expect(leaf('review-notes-model-risks')).toBeVisible();
 await expect(leaf('review-notes-model-follow-ups')).toBeVisible();
 await expect(leaf('local-smalltalk')).toBeVisible();
 await leaf('openai-smalltalk').press('Enter');
 await expect(page.locator('#agent-definition')).toHaveText(/openai-smalltalk@1.*smalltalk\/openai-executor\/v1/s);
 await expect(page.locator('#run')).toHaveText('No source execution yet.');

 await leaf('review-notes').click();
 await settings(page,'Run Status');
 await page.locator('#run-source').click();
 await expect(page.locator('#run-state')).toContainText('Run 1 (succeeded)');
 await project(page,'Project View');
 await leaf('Run 1 (succeeded)').press('Enter');
 await expect(page.getByRole('tab',{name:'Evaluations',exact:true})).toHaveAttribute('aria-selected','true');
 await expect(page.locator('#run')).toContainText('"Identifier": "review-notes"');
 await expect(page.locator('#run')).toContainText('"Outcome"');
 await leaf('review-notes-model').click();
 await expect(page.locator('#message')).toContainText('A run is holding the project open.');
 await settings(page,'Provider and Model');
 await expect(page.locator('#project-title')).toHaveText('Provider and Model');
 await expect(page.locator('#model-configuration')).toHaveText('Model execution is unavailable.');
 await expect(page.getByLabel('Providers',{exact:true})).toHaveValue('OpenAI');
 await expect(page.getByLabel('Models',{exact:true}).locator('option')).toHaveCount(0);
 await settings(page,'Run Status');
 await expect(page.locator('#run-state')).toContainText('Run 1 (succeeded)');
 await page.locator('#release').click();
 await page.locator('#accept-result').click();
 await expect(page.locator('#message')).toContainText('Verified result accepted');
 await project(page,'Save Project');
 await expect(page.locator('#message')).toHaveText('Project saved.');

 await project(page,'Project View');
 await leaf('review-notes').click();
 const dialog = page.locator('#workbench-dialog');
 await page.locator('#new-protocol').click();
 await dialog.getByLabel('Protocol name').fill('navigation test');
 await dialog.getByRole('button',{name:'Create Protocol',exact:true}).click();
 await page.locator('#new-method').click();
 await dialog.getByLabel('Method header').fill('draftMethod');
 await dialog.getByRole('button',{name:'Create Method',exact:true}).click();
 await expect(page.locator('#method-path')).toHaveText('ReviewNotes › navigation test › draftMethod');
 await leaf('review-notes-model').click();
 await dialog.getByRole('button',{name:'Switch Class',exact:true}).click();
 await expect(page.locator('#method-path')).toContainText('ModelReviewNotes');
 await leaf('review-notes').click();
 await expect(page.locator('#method-path')).toHaveText('ReviewNotes › navigation test › draftMethod');
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('ReviewNotes revision 2 staged');
 await leaf('Run 1 (succeeded)').click();
 await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()).Query.Version).toBe(1);
 await project(page,'Save Project');
 await expect(page.locator('#message')).toHaveText('Project saved.');
 await project(page,'Close Project');
 await expect(tree).toHaveText('No project open');
 await expect(page.locator('#run')).toHaveText('No source execution yet.');
 await project(page,'Open Project…');
 await page.locator('#files').selectOption('project.db');
 await page.locator('#open').click();
 await expect(page.locator('#message')).toHaveText('Opened project.db.');
 await project(page,'Project View');
 await tree.getByRole('button',{name:/^Saved · review-notes · Run 1 · /}).click();
 await expect(page.locator('#run')).toContainText('review-notes@1');
 await expect(page.locator('#run')).toContainText('"Verdict": "passed"');
 await expect(page.locator('#run')).toContainText('"Outcome"');
 await leaf('review-notes').click();
 await expect(page.locator('#version')).toHaveValue('2');
 await settings(page,'Run Status');
 await page.locator('#run-source').click();
 await expect(page.locator('#run-state')).toContainText('Run 1 (succeeded)');
 await page.locator('#release').click();
 await expect(page.locator('#message')).toContainText('Project access restored.');
 await project(page,'Project View');
 await expect(tree.getByRole('button',{name:/^Saved · review-notes · Run 1 · /})).toBeVisible();
 await leaf('Run 1 (succeeded)').click();
 await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()).Query.Version).toBe(2);
 await tree.getByRole('button',{name:/^Saved · review-notes · Run 1 · /}).click();
 await expect(page.locator('#run')).toContainText('review-notes@1');
 await settings(page,'Run Status');
 await expect(page.locator('#accept-result')).toBeEnabled();
});

test('J-10 Provider and Model shows the configured host model and keeps editor drafts', {tag:'@configured-model'}, async ({page}) => {
 await ready(page);
 await create(page);
 await type(page,'draft before configuration inspection');
 await settings(page,'Provider and Model');
 await expect(page.locator('#project-title')).toHaveText('Provider and Model');
 const providers = page.getByLabel('Providers',{exact:true});
 const models = page.getByLabel('Models',{exact:true});
 await expect(providers).toHaveValue('OpenAI');
 await expect(providers.locator('option')).toHaveCount(1);
 await providers.selectOption('OpenAI');
 await expect(models).toHaveValue('fixture-model');
 await expect(models.locator('option')).toHaveCount(1);
 await expect(page.locator('#editor .cm-content')).toHaveText('draft before configuration inspection');
 await expect(page.locator('#run')).toHaveText('No source execution yet.');
});

test('J-11 Context revisions remain editable and independently selectable after reopen', async ({page})=>{
 await ready(page);
 await create(page);
 await project(page,'Project View');
 await page.getByRole('button',{name:'New Context…',exact:true}).click();
 await page.locator('#context-name').fill('EditorialPolicy');
 await page.locator('#context-text').fill('Use blocklist.');
 await page.locator('#context-stage').click();
 await expect(page.locator('#context-history')).toHaveValue('1');
 await page.locator('#context-text').fill('Preserve quoted terminology.');
 await page.locator('#context-stage').click();
 await expect(page.locator('#context-history')).toHaveValue('2');
 await project(page,'Save Project');
 await expect(page.locator('#project-state')).toContainText('Project saved.');
 await project(page,'Close Project');
 await expect(page.locator('#project-state')).toHaveText('No project open.');
 await project(page,'Open Project…');
 await page.locator('#files').selectOption('project.db');
 await page.locator('#open').click();
 await expect(page.locator('#project-state')).toContainText('Project saved.');
 await project(page,'Project View');
 await page.getByRole('button',{name:'EditorialPolicy',exact:true}).click();
 await expect(page.locator('#context-text')).toHaveValue('Preserve quoted terminology.');
 await page.locator('#context-history').selectOption('1');
 await expect(page.locator('#context-text')).toHaveValue('Use blocklist.');
 await settings(page,'Run Status');
 await expect(page.locator('#no-run-contexts')).toBeVisible();
 await expect(page.locator('#delete-run-context')).toBeDisabled();
 await project(page,'Project View');
 await page.getByRole('button',{name:'New Context…',exact:true}).click();
 await page.locator('#context-name').fill('ProjectTerminology');
 await page.locator('#context-text').fill('Use deployment terminology.');
 await page.locator('#context-stage').click();
 await expect(page.locator('#context-history')).toHaveValue('1');
 await settings(page,'Run Status');
 const selected = page.getByRole('list',{name:'Selected Contexts'});
 const dialog = page.locator('#workbench-dialog');
 const addContext = async label=>{
  await page.locator('#add-run-context').click();
  await dialog.getByLabel('Context revision').selectOption({label});
  await dialog.getByRole('button',{name:'Add',exact:true}).click();
 };
 await addContext('EditorialPolicy @ 1');
 await addContext('ProjectTerminology (latest · revision 1)');
 await expect(selected.getByRole('listitem')).toHaveText([
  'EditorialPolicy @ 1','ProjectTerminology (latest · revision 1)'
 ]);
 await selected.getByRole('button',{name:'EditorialPolicy @ 1'}).click();
 await page.locator('#delete-run-context').click();
 await expect(selected.getByRole('listitem')).toHaveCount(1);
 await page.locator('#add-run-context').click();
 await expect(dialog.getByLabel('Context revision').locator('option')).toContainText(['EditorialPolicy @ 1']);
 await dialog.getByRole('button',{name:'Cancel',exact:true}).click();
 await page.locator('#delete-run-context').click();
 await expect(selected).toBeHidden();
 await expect(page.locator('#delete-run-context')).toBeDisabled();
});
