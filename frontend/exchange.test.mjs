// Verifies: J-20@3/AC-20, J-20@3/AC-21, J-20@3/AC-22, J-20@3/AC-23, J-20@4/AC-24.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {runInNewContext} from 'node:vm';

const app=await readFile(new URL('app.js',import.meta.url),'utf8');
const handlers=app.slice(app.indexOf('function libraryChoices('),app.indexOf('async function newClass('));

test('a library uses staged text, skips local conflicts by default and preserves drafts',async()=>{
 const state={ID:'project'};
 const sourceDefinition={class:'Planner',workspace:'unsaved'};
 const classes=[{Class:'Planner',Superclass:'Object',Identifier:'daily',Version:3},{Class:'Object',Builtin:true}];
 const calls=[];
 let confirm=true;
 const ui={
  state,sourceDefinition,classes,catalog:{Briefs:[{Identifier:'Rules',Version:2}]},
  dirty:()=>true,briefChanged:()=>false,refresh:async()=>{},report(){},
  ask:async({title,groups,validate,inputs})=>{
   if(!groups){assert.equal(inputs[0].value,'Plan.stai.json');return {File:inputs[0].value};}
   const [items,briefs]=groups;
   assert.equal(items.entries.length,1);
   assert.equal(items.entries[0].checked,title==='Export Library');
   assert.equal(briefs.entries[0].checked,false);
   if(title==='Import Library')assert.match(items.entries[0].detail,/Local revision 3 exists/);
   if(!confirm)return null;
   const values={Name:'Plan',Description:'Day',class0:'on',brief0:'on'};
   validate(values);
   return values;
  },
  api:async(action,args)=>{
   calls.push(action);
   assert.equal(args.ProjectID,state.ID);
   if(action==='library-files')return ['Plan.stai.json'];
   if(action!=='export-library')assert.equal(args.File,'Plan.stai.json');
   if(action==='preview-library')return {Classes:[{Name:'Planner',Superclass:'Object',Version:4}],Briefs:[{Name:'Rules',Version:2}],Digest:'preview'};
   assert.deepEqual([...args.Library.Classes],['Planner']);
   assert.deepEqual([...args.Library.Briefs],['Rules']);
   if(action==='export-library')return 'Plan.stai.json';
   assert.equal(args.Digest,'preview');
   assert.equal(args.Source,undefined);
  }
 };
 runInNewContext(handlers,ui);
 await ui.exportLibrary();
 confirm=false;
 await ui.importLibrary();
 confirm=true;
 await ui.importLibrary();
 assert.deepEqual(calls,['export-library','library-files','preview-library','library-files','preview-library','import-library']);
 assert.equal(sourceDefinition.workspace,'unsaved');
});

test('origin metadata and empty declarations do not mark a clean import dirty',()=>{
 const baseline={OriginID:'from',OriginVersion:7,Kind:'query',Identifier:'class.Empty',Version:1,Text:'{"slots":[],"methods":[]}'};
 const ui={baseline,buffer:()=>({Kind:'query',Identifier:'class.Empty',Version:1,Text:baseline.Text})};
 runInNewContext(app.slice(app.indexOf('function dirty()'),app.indexOf('function workspaceChanged()')),ui);
 assert.equal(ui.dirty(),false);
 ui.buffer=()=>({...baseline,Text:'changed'});
 assert.equal(ui.dirty(),true);
});

test('library selection checks parent availability and same-name drafts',()=>{
 const ui={sourceDefinition:{class:'Planner'},dirty:()=>true,briefChanged:()=>false};
 runInNewContext(handlers,ui);
 const choices=ui.libraryChoices([{Name:'Planner',Version:1,Superclass:'Task',Missing:true},{Name:'Task',Version:1,Superclass:'Object'}],[],true);
 assert.throws(()=>choices.validate({}),/at least one/);
 assert.throws(()=>choices.validate({class0:'on'}),/requires Task/);
 assert.throws(()=>choices.validate({class0:'on',class1:'on'}),/draft/);
 choices.validate({class1:'on'});
});
