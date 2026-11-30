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
async function create(page){await page.locator('#create').click();await expect(page.locator('#project-state')).toContainText('Project saved.');}
async function type(page,text){await page.locator('.cm-content').click();await page.keyboard.insertText(text);}

test('project lifecycle, immutable definitions, browser and staged dirty protection',async({page})=>{
 await ready(page);await create(page);await type(page,'example source');
 await page.locator('#stage').click();await expect(page.locator('#project-state')).toContainText('Staged changes');
 page.once('dialog',dialog=>dialog.dismiss());await page.locator('#close').click();await expect(page.locator('#project-state')).toContainText('Staged changes');
 await page.locator('#save').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await type(page,' changed');
 await page.locator('#stage').click();await expect(page.locator('#message')).toContainText('immutable');await expect(page.locator('.cm-content')).toContainText('changed');
 page.once('dialog',dialog=>dialog.dismiss());await page.locator('#close-document').click();await expect(page.locator('.cm-content')).toContainText('changed');
 page.once('dialog',dialog=>dialog.accept());await page.locator('#close-document').click();await expect(page.locator('.cm-content')).toHaveText('');
 await page.locator('#close').click();await expect(page.locator('#project-state')).toHaveText('No project open.');
 await page.locator('#files').selectOption('project.db');await page.locator('#open').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await page.locator('#load').click();await expect(page.locator('.cm-content')).toHaveText('example source');
});

test('editor DOM, selection, undo survive updates, docking, tabs and resize',async({page})=>{
 const errors=[];page.on('pageerror',error=>errors.push(error.message));await ready(page);await create(page);await type(page,'preserved');
 await page.evaluate(()=>{window.originalEditor=workspaceUI.editor;window.originalDOM=workspaceUI.editor.dom;workspaceUI.editor.dispatch({selection:{anchor:3}});});
 await page.locator('#refresh').click();
 await page.evaluate(()=>{const {dock}=workspaceUI;dock.getPanel('activity').api.moveTo({group:dock.getPanel('editor').group,position:'center'});dock.getPanel('activity').api.setActive();dock.getPanel('editor').api.setActive();dock.getPanel('editor').api.moveTo({group:dock.getPanel('project').group,position:'below'});});
 await page.setViewportSize({width:1200,height:850});
 expect(await page.evaluate(()=>workspaceUI.editor===originalEditor && workspaceUI.editor.dom===originalDOM && workspaceUI.editor.state.selection.main.anchor===3)).toBe(true);
 await page.locator('.cm-content').click();await page.keyboard.press('ControlOrMeta+z');await expect(page.locator('.cm-content')).toHaveText('');expect(errors).toEqual([]);
});

test('layout restoration, reset protection, corrupt fallback and draft recovery',async({page})=>{
 await ready(page);await create(page);await type(page,'recover draft');
 await page.evaluate(()=>{workspaceUI.dock.getPanel('activity').api.moveTo({group:workspaceUI.dock.getPanel('project').group,position:'center'});});
 await expect.poll(()=>page.evaluate(()=>JSON.parse(localStorage.getItem('smalltalk-ai.layout.v1'))?.layout.panels.activity)).toBeTruthy();
 const groups=await page.evaluate(()=>workspaceUI.dock.groups.length);
 page.once('dialog',dialog=>dialog.dismiss());await page.locator('#reset').click();await expect(page.locator('.cm-content')).toHaveText('recover draft');
 page.once('dialog',dialog=>dialog.accept());await page.reload();await expect(page.locator('.cm-content')).toHaveText('recover draft');expect(await page.evaluate(()=>workspaceUI.dock.groups.length)).toBe(groups);
 page.once('dialog',dialog=>dialog.accept());await page.locator('#reset').click();expect(await page.evaluate(()=>workspaceUI.dock.groups.length)).toBe(3);await expect(page.locator('.cm-content')).toHaveText('recover draft');
 await page.evaluate(()=>localStorage.setItem('smalltalk-ai.layout.v1','{broken'));
 page.once('dialog',dialog=>dialog.accept());await page.reload();await expect(page.locator('#message')).toContainText('Invalid or incompatible layout');await expect(page.locator('.cm-content')).toHaveText('recover draft');
});

test('disconnect keeps project open and shutdown is visible',async({page})=>{
 await ready(page);await create(page);
 await page.evaluate(()=>workspaceUI.source.close());await page.locator('#refresh').click();await expect(page.locator('#project-state')).toContainText('Project saved.');
 await page.reload();await expect(page.locator('#connection')).toHaveText('Notifications connected.');
 const exit=new Promise(resolve=>child.once('exit',resolve));child.kill('SIGTERM');await exit;
 await expect(page.locator('#message')).toContainText('Server stopped.');
});
