// Verifies: J-19@1/AC-12, J-19@1/AC-13.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {runInNewContext} from 'node:vm';

const app=await readFile(new URL('app.js',import.meta.url),'utf8');
const handlers=app.slice(app.indexOf('async function exportClass('),app.indexOf('async function newClass('));

test('exchange downloads staged text and preserves an open draft across cancel and stage',async()=>{
 const state={ID:'project'};
 const sourceDefinition={class:'Planner',workspace:'unsaved'};
 const classes=[{Class:'Planner',Identifier:'daily',Version:3}];
 const staged='{"definition":{"class":"Planner","workspace":"saved"}}';
 const calls=[];
 let blob,clicked=false,confirm=true;
 const link={click(){clicked=true;}};
 const ui={
  state,sourceDefinition,classes,selectedBuiltin:undefined,TextDecoder,Blob,
  document:{createElement:()=>link},URL:{createObjectURL:value=>{blob=value;}},setTimeout(){},
  dirty:()=>true,refresh:async()=>{},report(){},
  ask:async({title,text})=>{
   if(title==='Import Class')assert.match(text,/Local revision 3 exists/);
   return confirm;
  },
  api:async(action,args)=>{
   calls.push(action);
   assert.equal(args.ProjectID,state.ID);
   if(action==='export-class'){
    assert.equal(args.Revision.Version,3);
    return staged;
   }
   assert.equal(args.Source,staged);
   if(action==='preview-class')return {Text:JSON.stringify({class:'Planner',superclass:'Object'}),OriginID:'daily',OriginVersion:3,Identifier:'daily',Version:4};
   assert.equal(args.Revision.Version,4);
  }
 };
 runInNewContext(handlers,ui);
 await ui.exportClass();
 assert.ok(clicked);
 assert.equal(await blob.text(),staged);
 confirm=false;
 await ui.importClass(blob,state.ID);
 confirm=true;
 await ui.importClass(blob,state.ID);
 assert.deepEqual(calls,['export-class','preview-class','preview-class','import-class']);
 assert.equal(sourceDefinition.workspace,'unsaved');
 await assert.rejects(ui.importClass(new Blob([new Uint8Array([255])]),state.ID));
});

test('origin metadata and empty declarations do not mark a clean import dirty',()=>{
 const baseline={OriginID:'from',OriginVersion:7,Kind:'query',Identifier:'class.Empty',Version:1,Text:'{"slots":[],"methods":[]}'};
 const ui={baseline,buffer:()=>({Kind:'query',Identifier:'class.Empty',Version:1,Text:baseline.Text})};
 runInNewContext(app.slice(app.indexOf('function dirty()'),app.indexOf('function workspaceChanged()')),ui);
 assert.equal(ui.dirty(),false);
 ui.buffer=()=>({...baseline,Text:'changed'});
 assert.equal(ui.dirty(),true);
});

test('a first import cannot occupy the revision of an unstaged new class',async()=>{
 const ui={
  documentProject:'project',sourceDefinition:{class:'Planner'},dirty:()=>true,TextDecoder,
  api:async action=>{
   assert.equal(action,'preview-class');
   return {Version:1,Text:'{"class":"Planner"}'};
  },
  ask:async options=>{assert.equal(options.title,'Unstaged class');return true;}
 };
 runInNewContext(handlers,ui);
 await ui.importClass(new Blob(['source']),'project');
});
