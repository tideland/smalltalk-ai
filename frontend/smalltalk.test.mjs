// Verifies: J-17@2/AC-23.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {EditorState} from '@codemirror/state';
import {getIndentation, highlightingFor, indentUnit, matchBrackets, syntaxTree} from '@codemirror/language';
import {insertNewlineAndIndent} from '@codemirror/commands';
import {getStyleTags} from '@lezer/highlight';
import {classAtCaret, smalltalkLanguage, renderBrackets, selectedOccurrences} from './smalltalk.js';

function editor(doc, method = false, selection) {
 return EditorState.create({doc, selection, extensions:[indentUnit.of('    '), smalltalkLanguage(method)]});
}

function tokens(state) {
 const result = [];
 syntaxTree(state).iterate({enter(node) {
  const style = getStyleTags(node);
  if (style) result.push([state.sliceDoc(node.from,node.to), highlightingFor(state,style.tags)]);
 }});
 return result;
}

test('Smalltalk recognizes method headers, block arguments, locals and chained sends', () => {
 const state = editor('each: a with: b\n| x y | x:= OrderedCollection new. a do: [:item | self add: item]. ^ x size', true);
 const expected = {
  selector:['each:', 'with:', 'new', 'do:', 'add:', 'size'],
  variable:['a', 'b', 'x', 'y', 'x', 'a', 'item', 'x'],
  class:['OrderedCollection'], argument:[':', 'item'], keyword:['self'], operator:['|', '|', ':=', '|', '^']
 };
 for (const [type, names] of Object.entries(expected)) {
  assert.deepEqual(tokens(state).filter(([,kind])=>kind==='cm-st-'+type).map(([text])=>text),names);
 }
 assert.equal(tokens(editor('run\nself run', true))[0][1],'cm-st-selector');
 assert.equal(tokens(editor('run printString'))[0][1],'cm-st-variable');
});

test('Unicode characters, numbers, symbols and multiline text stay distinct across edits', () => {
 const state = editor("π := 1.25e-3. $🦊. #Été. #'a''b'. 'say ''hi''\nthere'. \"note\n[\" true");
 assert.deepEqual(tokens(state), [
  ['π','cm-st-variable'], [':=','cm-st-operator'], ['1.25e-3','cm-st-number'],
  ['$🦊','cm-st-character'], ['#Été','cm-st-symbol'], ["#'a''b'",'cm-st-symbol'],
  ["'say ''hi''",'cm-st-string'], ["there'",'cm-st-string'],
  ['"note','cm-st-comment'], ['["','cm-st-comment'], ['true','cm-st-keyword']
 ]);
 const changed = state.update({changes:{from:0,insert:'"'}}).state;
 assert.equal(tokens(changed)[0][1], 'cm-st-comment');
});

test('Matching excludes brackets in text, characters, symbols and comments', () => {
 const state = editor("[ ('[]' , $]) . #']'. \"[\" { 1. 2 } ]");
 const outer = matchBrackets(state,0,1);
 assert.ok(outer.matched);
 assert.equal(outer.end.to,state.doc.length);
 assert.equal(renderBrackets(outer,state).length,2);
 for (const mark of ["'[", '$]', '"[']) {
  const pos = state.doc.toString().indexOf(mark)+(mark==='$]'?2:1);
  const match = matchBrackets(state,pos,mark==='$]'?-1:1);
  assert.deepEqual(renderBrackets(match,state),[]);
 }
 const bad = editor('(1]');
 assert.equal(matchBrackets(bad,0,1).matched,false);
});

test('Enter and closing delimiters apply four-space indentation to nested blocks', () => {
 const state = editor('run\n    items do: [:item |\n        item ifTrue: [\n            true\n        ]\n    ]',true);
 assert.deepEqual(Array.from({length:6},(_,i)=>getIndentation(state,state.doc.line(i+1).from)),[0,4,8,12,8,4]);
 const doc = "items do: [:item | \"ignore [\"";
 let next = editor(doc,false,{anchor:doc.length});
 insertNewlineAndIndent({state:next,dispatch(tr){next=tr.state;}});
 assert.equal(next.doc.toString(),doc+'\n    ');
 const closed = next.update(next.replaceSelection(']'),{userEvent:'input.type'}).state;
 assert.equal(closed.doc.toString(),doc+'\n]');
});

test('Only exact identifiers in visible source count as occurrences', () => {
 const doc = "value := value + value2. #value. 'value'. \"value\". Value. [:value | value]";
 const count = (anchor,head,to=doc.length) => selectedOccurrences({
  state:editor(doc,false,{anchor,head}),visibleRanges:[{from:0,to}]
 }).size;
 assert.equal(count(0,5),3);
 assert.equal(count(0,5,14),1);
 assert.equal(count(1,5),0);
 const start = doc.indexOf("'value")+1;
 assert.equal(count(start,start+5),0);
});

test('keyboard class navigation recognizes caret boundaries and exact selections only',()=>{
 for (const method of [true,false]) {
  const doc=(method?'run\n':'')+"myThing := MyClass new. 'MyClass'. \"MyClass\"";
  const start=doc.indexOf('MyClass');
  for(const anchor of [start,start+3,start+7]){
   assert.equal(classAtCaret(editor(doc,method,{anchor})),'MyClass');
  }
  assert.equal(classAtCaret(editor(doc,method,{anchor:start+7,head:start})),'MyClass');
  assert.equal(classAtCaret(editor(doc,method,{anchor:start,head:start+2})),undefined);
  for(const anchor of [start+9,doc.indexOf("'")+2,doc.lastIndexOf('MyClass')+2]){
   assert.equal(classAtCaret(editor(doc,method,{anchor})),undefined);
  }
 }
});
