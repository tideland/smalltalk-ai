// Verifies: J-17@1/AC-17, J-17@1/AC-22.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {gunzipSync} from 'node:zlib';
import {runInNewContext} from 'node:vm';

const asset=name=>readFile(new URL('../internal/webui/assets/'+name,import.meta.url));
const handler=String(await asset('diagram.js'));
const vendor=gunzipSync(await asset('mermaid.min.js.gz')).toString();

test('packaged Mermaid parses local diagrams and recovers after invalid source',async()=>{
 const context={console,setTimeout,clearTimeout,TextEncoder,TextDecoder,URL,structuredClone};
 runInNewContext(vendor,context);
 context.mermaid.initialize({securityLevel:'strict',startOnLoad:false});
 await assert.rejects(context.mermaid.parse('this is not Mermaid'));
 const diagram=await context.mermaid.parse('flowchart TD\nA --> B');
 assert.match(diagram.diagramType,/flowchart/);
});

test('rejects active source before rendering and displays accepted SVG only as image data',async()=>{
 const parent={};
 let listener,output,renders=0;
 const surface={replaceChildren(value){output=value;}};
 const context={
  parent,addEventListener(_,callback){listener=callback;},
  document:{querySelector(){return surface;},body:surface},
  Image:class{style={};},
  mermaid:{
   initialize(config){assert.equal(config.securityLevel,'strict');},
   async render(){renders++;return {svg:'<svg><a href="https://example.invalid/">link</a></svg>'};}
  }
 };
 for(const data of [
  'flowchart TD\nA --> B\nclick A "https://example.invalid/"',
  'flowchart TD\nA["<img src=x onerror=alert(1)>"]',
  '%%{init: {"securityLevel":"loose"}}%%\nflowchart TD\nA --> B',
  'flowchart TD\nA --> B\nstyle A fill:url(//example.invalid/a)'
 ]){
  runInNewContext(handler,context);
  await listener({source:parent,data});
  assert.match(output,/unavailable/);
  assert.equal(renders,0);
 }
 runInNewContext(handler,context);
 await listener({source:parent,data:'flowchart TD\nA --> B'});
 assert.equal(renders,1);
 assert.ok(output instanceof context.Image);
 assert.match(output.src,/^data:image\/svg\+xml;charset=utf-8,%3Csvg%3E/);
});
