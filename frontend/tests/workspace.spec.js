import {test,expect} from '@playwright/test';
import {spawn} from 'node:child_process';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
let child,url,directory;
test.beforeEach(async()=>{
 directory=await mkdtemp(join(tmpdir(),'smalltalk-ui-'));
 child=spawn(process.env.IDE_BINARY || '/tmp/smalltalk-ai-j05-ide',['--web','--projects',directory],{stdio:['ignore','pipe','pipe']});
 url=await new Promise((resolve,reject)=>{
  child.once('error',reject);let text='';child.stdout.on('data',data=>{text+=data;const match=text.match(/http:\/\/127\.0\.0\.1:\d+\/#\w+/);if(match)resolve(match[0]);});child.once('exit',code=>reject(Error('Server exited '+code)));child.stderr.on('data',data=>process.stderr.write(data));
 });
});
test.afterEach(async()=>{if(child && child.exitCode===null && child.signalCode===null){child.kill('SIGTERM');await new Promise(resolve=>child.once('exit',resolve));}await rm(directory,{recursive:true,force:true});});
async function ready(page){await page.goto(url);await expect(page.locator('#connection')).toHaveText('Notifications connected.');}
async function create(page){
 await page.locator('#project-menu summary').click();
 await page.getByRole('button',{name:'New Project…',exact:true}).click();
 await page.locator('#create').click();await expect(page.locator('#project-state')).toContainText('Project saved.');}
async function type(page,text){await page.locator('#editor .cm-content').click();await page.keyboard.insertText(text);}

test('project lifecycle, immutable definitions, browser and staged dirty protection',async({page})=>{
 await ready(page);await create(page);await type(page,'example source');
 await page.locator('#stage').click();await expect(page.locator('#project-state')).toContainText('Unsaved project changes');
 await page.locator('#close').click();await page.locator('#project-exit').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#project-state')).toContainText('Unsaved project changes');
 await page.locator('#save').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await type(page,' changed');
 await page.locator('#stage').click();await expect(page.locator('#message')).toContainText('immutable');await expect(page.locator('#editor .cm-content')).toContainText('changed');
 await page.getByText('Definition properties',{exact:true}).click();
 await page.locator('#close-document').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#editor .cm-content')).toContainText('changed');
 await page.locator('#close-document').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Discard Drafts',exact:true}).click();await expect(page.locator('#editor .cm-content')).toHaveText('');
 await page.locator('#close').click();await expect(page.locator('#project-state')).toHaveText('No project open.');
 await page.locator('#files').selectOption('project.db');await page.locator('#open').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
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
   && Math.abs(project.height-editor.height)<2 && editor.width>browser.width
   && panel('tree').group===panel('project').group
   && ['workspace','inspector','debugger','activity'].every(id=>panel(id).group===panel('editor').group);
 })).toBe(true);
 for (const name of ['Structure','Settings','Browser','Editor','Workspace','Inspector','Debugger','Evaluations']) {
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
 await page.evaluate(()=>{workspaceUI.dock.getPanel('activity').api.moveTo({group:workspaceUI.dock.getPanel('project').group,position:'center'});});
 await expect.poll(()=>page.evaluate(()=>JSON.parse(localStorage.getItem('smalltalk-ai.layout.v1'))?.layout.panels.activity)).toBeTruthy();
 const groups=await page.evaluate(()=>workspaceUI.dock.groups.length);
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
 page.once('dialog',dialog=>dialog.accept());await page.reload();await page.evaluate(()=>workspaceUI.dock.getPanel('editor').api.setActive());await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');expect(await page.evaluate(()=>workspaceUI.dock.groups.length)).toBe(groups);
 await page.locator('#reset').click();await page.locator('#workbench-dialog').getByRole('button',{name:'Reset Layout',exact:true}).click();expect(await page.evaluate(()=>workspaceUI.dock.panels.length)).toBe(8);await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
 await page.evaluate(()=>localStorage.setItem('smalltalk-ai.layout.v1','{broken'));
 page.once('dialog',dialog=>dialog.accept());await page.reload();await expect(page.locator('#message')).toContainText('Invalid or incompatible layout');await expect(page.locator('#editor .cm-content')).toHaveText('recover draft');
});

test('ReviewNotes runs, verifies, previews, accepts, saves, reopens and reruns',async({page})=>{
 await ready(page);await create(page);await page.locator('#example').click();
 await expect(page.locator('#project-state')).toContainText('Unsaved project changes');
 await page.locator('#save').click();await page.locator('#run-source').click();
 await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()||'{}').State).toBe('succeeded');
 await expect(page.locator('#object-preview')).toContainText('Dictionary');
 await page.locator('#release').click();await page.locator('#accept-result').click();await page.locator('#save').click();
 await expect(page.locator('#project-state')).toContainText('Project saved.');
 await page.locator('#close').click();await page.locator('#files').selectOption('project.db');await page.locator('#open').click();
 await page.locator('#classes').getByRole('button',{name:'ReviewNotes',exact:true}).click();
 await expect(page.locator('#editor .cm-content')).toContainText('initialize');
 await page.locator('#run-source').click();await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()||'{}').State).toBe('succeeded');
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
 const dialog=page.locator('#workbench-dialog');
 await page.locator('#new-protocol').click();
 await dialog.getByLabel('Protocol name').fill('evaluation');
 await dialog.getByRole('button',{name:'Create Protocol',exact:true}).click();
 await page.locator('#new-method').click();
 await expect(dialog.getByLabel('Method header')).toHaveValue('');
 await dialog.getByLabel('Method header').fill('review: input');
 await dialog.getByLabel('Method header').press('Enter');
 await expect(page.locator('#method-path')).toHaveText('Review › evaluation › review:');
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('Review revision 1 staged');
 await newClass('DetailedReview','Review');
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('DetailedReview revision 1 staged');
 await page.locator('#save').click();
 await page.locator('#close').click();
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
 await page.getByRole('tab', {name:'Settings',exact:true}).click();
 await page.locator('#example').click();
 await page.getByRole('tab', {name:'Workspace',exact:true}).click();
 await page.locator('#workspace-editor .cm-content').click();await page.keyboard.press('ControlOrMeta+a');await page.keyboard.insertText('[');
 await page.locator('#stage-workspace').click();await page.locator('#run-workspace').click();
 await expect.poll(async()=>JSON.parse(await page.locator('#run').textContent()||'{}').State).toBe('failed');
 await expect(page.locator('#message')).toContainText('workspace review-notes@2:1:1');
 await expect.poll(()=>page.evaluate(()=>{
  const {from,to}=workspaceUI.workspaceEditor.state.selection.main;
  return workspaceUI.workspaceEditor.state.doc.sliceString(from,to);
 })).toBe('[');
 await expect(page.locator('#project-state')).not.toContainText('A run is holding the project open.');
});

test('disconnect keeps project open and shutdown is visible',async({page})=>{
 await ready(page);await create(page);
 await page.evaluate(()=>workspaceUI.source.close());await page.locator('#refresh').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await page.reload();await expect(page.locator('#connection')).toHaveText('Notifications connected.');
 const exit=new Promise(resolve=>child.once('exit',resolve));child.kill('SIGTERM');await exit;
 await expect(page.locator('#message')).toContainText('Server stopped.');
});

test('stages and runs Smalltalk block iteration from the workspace', async ({page}) => {
 await ready(page);
 await create(page);
 await page.getByRole('tab', {name: 'Settings', exact: true}).click();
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
 await expect.poll(async () => JSON.parse(await page.locator('#run').textContent() || '{}').State).toBe('succeeded');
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
 const projectTree = page.locator('#tree');
 await projectTree.getByRole('button', {name: 'Collapse project.db', exact: true}).click();
 await expect(projectTree.getByText('Queries', {exact: true})).toBeHidden();
 await projectTree.getByRole('button', {name: 'Expand project.db', exact: true}).click();
 await expect(projectTree.getByText('Queries', {exact: true})).toBeVisible();

 await classes.getByRole('button', {name: 'Collapse Collection', exact: true}).click();
 await expect(classes.getByRole('button', {name: 'Dictionary', exact: true})).toBeHidden();
 await classes.getByRole('button', {name: 'Expand Collection', exact: true}).click();
 await classes.getByRole('button', {name: 'Dictionary', exact: true}).click();
 await page.locator('#protocols').getByRole('button', {name: 'enumerating', exact: true}).click();
 await page.locator('#methods').getByRole('button', {name: 'keysAndValuesDo:', exact: true}).click();
 await expect(page.locator('#builtin-reference')).toContainText('keysAndValuesDo: aBlock');
 await expect(page.locator('#builtin-reference')).toContainText('Implemented internally by the runtime (Dictionary)');
 await expect(page.locator('#editor')).toBeHidden();
 await classes.getByRole('button', {name: 'OrderedCollection', exact: true}).click();
 await expect(page.locator('#delete-class')).toBeDisabled();
 await page.locator('#new-class').click();
 const dialog = page.locator('#workbench-dialog');
 const picker = dialog.getByLabel('Superclass');
 await expect(picker).toHaveValue('OrderedCollection');
 await expect(picker.locator('option[value="Array"]')).toBeDisabled();
 await dialog.getByLabel('Class name').fill('SpecialCollection');
 await dialog.getByRole('button', {name: 'Create Class', exact: true}).click();
 await expect(classes.getByRole('button', {name: 'SpecialCollection', exact: true})).toBeVisible();
 await classes.getByRole('button', {name: 'Dictionary', exact: true}).click();
 await page.getByRole('button', {name: 'Back to editor', exact: true}).click();
 await expect(page.locator('#method-path')).toHaveText('SpecialCollection');
 await page.locator('#stage').click();
 await expect(page.locator('#message')).toContainText('SpecialCollection revision 1 staged');
});
