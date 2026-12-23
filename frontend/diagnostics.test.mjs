import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {runInNewContext} from 'node:vm';
import {diagnostics,expressionRange} from './diagnostics.js';

// Verifies: J-20@1/AC-05.
test('diagnostic selections translate Unicode columns and select the first keyword or operator',()=>{
 const line={from:8,text:"'💬' at: 1 put: 2"};
 assert.deepEqual(expressionRange(line,{column:5,selector:'at:put:'}),{anchor:13,head:16});
 assert.deepEqual(expressionRange({from:0,text:'10 // 0'},{column:4,selector:'//'}),{anchor:3,head:5});
});

// Verifies: J-20@1/AC-01, J-20@1/AC-03, J-20@1/AC-05, J-20@1/AC-17.
test('notification refresh ignores late project responses and never reruns a failed callback',async()=>{
 const actions=[],tabs=[];
 let resolve;
 const history=diagnostics({
  api:action=>{actions.push(action);return new Promise(done=>{resolve=done;});},
  activate:name=>tabs.push(name)
 });
 const data={version:3,records:[{id:3,outcome:'failure'}]};
 const first=history.observe(3,false);
 history.reset();
 resolve(data);
 await first;
 assert.deepEqual(tabs,[]);
 await history.observe(3,true);
 const next=history.observe(3,false);
 await history.observe(3,false);
 resolve(data);
 await next;
 await history.observe(3,false);
 assert.deepEqual(tabs,['diagnostics']);
 const cleared=history.observe(4,false);
 resolve({version:4,records:[]});
 await cleared;
 assert.deepEqual(actions,['diagnostics','diagnostics','diagnostics']);
 assert.deepEqual(tabs,['diagnostics']);
});

// Verifies: J-20@1/AC-06.
test('Open in Editor preserves drafts, distinguishes revisions and detects missing definitions',async()=>{
 const app=await readFile(new URL('app.js',import.meta.url),'utf8');
 const frame={class:'Check',revision:'check@1',document:'run',source:'run\n 1 / 0'};
 const methods=[{selector:'run',source:'run\n 2',protocol:'testing'}];
 const actions=[],messages=[];
 const ui={
  state:{ID:'project'},activeProtocol:'',sourceDefinition:{methods},
  api:async(action,{ProjectID})=>{
   assert.equal(ProjectID,'project');
   actions.push(action);
   if(action==='classes')return [{Class:'Check',Identifier:'check',Version:2}];
   return {Text:JSON.stringify({methods})};
  },
  loadClass:async()=>true,
  editor:{state:{doc:{toString:()=>methods[0].source}}},
  selectMethod:index=>assert.equal(index,0),
  report:message=>messages.push(message)
 };
 runInNewContext(app.slice(app.indexOf('async function openFrame('),app.indexOf('const executionHistory =')),ui);
 await ui.openFrame(frame);
 assert.match(messages[0],/check@1.*check@2.*differs/);
 assert.equal(methods[0].source,'run\n 2');
 await assert.rejects(ui.openFrame({...frame,class:'Removed'}),/rolled back/);
 await assert.rejects(ui.openFrame({...frame,document:'gone'}),/Method unavailable/);
 assert.deepEqual(actions,['classes','read','classes','classes','read']);
});

// Verifies: J-20@5/AC-25.
test('Run Workspace submits current text with optional class context and opens Run Output',async()=>{
 const code=await readFile(new URL('./app.js',import.meta.url),'utf8');
 const calls=[];
 let text=' 6 * 7 ';
 const context={state:{ID:'project'},documentProject:'project',workspaceEditor:{state:{doc:{toString:()=>text}}},
  classes:[],baseline:null,latestRun:null,renderEvaluation(){},renderRunStatus(){},renderRunOutput(){},
  api:async(action,data)=>{calls.push([action,data]);return {SubmittedAt:calls.length};},
  dock:{getPanel:id=>({api:{setActive:()=>calls.push(id)}})}};
 const run=runInNewContext(code.slice(code.indexOf('async function runWorkspace()'),code.indexOf('async function launchWorkspaceUI()'))+';runWorkspace',context);
 await run();
 assert.equal(calls[0][0],'run-workspace');
 assert.equal(calls[0][1].Source,text);
 assert.equal(calls[0][1].Query,undefined);
 assert.equal(calls[1],'run-output');
 context.sourceDefinition={};
 context.baseline={Kind:'query',Text:'saved',Identifier:'sample',Version:2};
 context.classes.push(context.baseline);
 await run();
 assert.equal(calls[2][1].Query.Version,2);
 text=' ';
 await assert.rejects(run,/expression/);
 assert.equal(calls.length,4);
});
