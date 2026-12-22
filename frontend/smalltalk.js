// The stream parser provides presentation only. The Go parser diagnoses source.
// Implements: J-17@2/AC-23.
import {StreamLanguage, HighlightStyle, bracketMatching, indentOnInput, syntaxHighlighting, syntaxTree} from '@codemirror/language';
import {Decoration, EditorView} from '@codemirror/view';
import {tags} from '@lezer/highlight';

const identifier = /^[\p{L}_][\p{L}\p{Nd}_]*/u;
const operator = /^[+\-*/\\~<>=,@%&?!]+/;
const literals = new Set(['self', 'super', 'true', 'false', 'nil']);

// quoted resumes multiline comments and literals, including doubled apostrophes.
function quoted(stream, state) {
 const kind = state.quote;
 const end = kind === 'comment' ? '"' : "'";
 while (stream.skipTo(end)) {
  stream.next();
  if (end === "'" && stream.eat("'")) continue;
  state.quote = null;
  return kind;
 }
 stream.skipToEnd();
 return kind;
}

// token tracks enough expression context to distinguish a unary send from a receiver.
function token(stream, state) {
 if (state.quote) return quoted(stream, state);
 if (stream.eatSpace()) return null;
 if (stream.eat('"')) {
  state.quote = 'comment';
  return quoted(stream, state);
 }
 const receiver = state.receiver;
 state.receiver = false;
 if (stream.match(identifier)) {
  const name = stream.current();
  if (stream.match(/^:(?!=)/)) {
   if (state.header) state.header = 'argument';
   return 'propertyName';
  }
  if (state.header === 'argument') {
   state.header = 'continuation';
   return 'variableName';
  }
  if (state.header === 'first') {
   state.header = null;
   return 'propertyName';
  }
  state.header = null;
  if (state.argument) {
   state.argument = false;
   return 'labelName';
  }
  if (state.temps) return 'variableName';
  state.receiver = true;
  if (literals.has(name)) return 'keyword';
  if (receiver) return 'propertyName';
  return /^\p{Lu}/u.test(name) ? 'className' : 'variableName';
 }
 if (stream.match(operator)) {
  state.header = state.header === 'first' ? 'argument' : null;
  return 'operator';
 }
 state.header = null;
 if (stream.match(/^\p{Nd}+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/u)) {
  state.receiver = true;
  return 'number';
 }
 if (stream.match(':=')) return 'operator';
 const ch = stream.next();
 if (ch === "'" || ch === '#') {
  state.receiver = true;
  if (ch === '#' && !stream.eat("'")) {
   stream.match(identifier);
   return 'atom';
  }
  state.quote = ch === '#' ? 'atom' : 'string';
  return quoted(stream, state);
 }
 if (ch === '$') {
  stream.match(/^./u);
  state.receiver = true;
  return 'character';
 }
 if (ch === ':') {
  state.argument = state.blockArgs = true;
  return 'labelName';
 }
 if (ch === '|') {
  if (!state.blockArgs) state.temps = !state.temps;
  state.blockArgs = state.argument = false;
  return 'operator';
 }
 if ('([{'.includes(ch)) {
  state.depth++;
  return 'bracket';
 }
 if (')]}'.includes(ch)) {
  state.depth = Math.max(0, state.depth - 1);
  state.receiver = true;
  return 'bracket';
 }
 return ch === '^' ? 'operator' : null;
}

// parser uses the editor's indent unit and preserves whitespace inside literal text.
function parser(method) {
 return StreamLanguage.define({
  name: 'Smalltalk',
  mergeTokens: false,
  startState: () => ({header: method ? 'first' : null, depth: 0}),
  token,
  languageData: {indentOnInput: /^\s*[\])}]$/},
  indent(state, after, {unit}) {
   if (state.quote) return null;
   const closing = /^[\])}]/.test(after) ? 1 : 0;
   const body = method && state.header !== 'first' ? 1 : 0;
   return unit * (body + Math.max(0, state.depth - closing));
  }
 });
}

const methodParser = parser(true), workspaceParser = parser(false);
const colors = [
 [tags.keyword, 'keyword', '#b48ead'],
 [tags.className, 'class', '#9ac0ed'],
 [tags.propertyName, 'selector', '#88c0d0'],
 [tags.variableName, 'variable', '#eceff4'],
 [tags.labelName, 'argument', '#d08770'],
 [tags.atom, 'symbol', '#ebcb8b'],
 [tags.number, 'number', '#d08770'],
 [tags.string, 'string', '#a3be8c'],
 [tags.character, 'character', '#a3be8c'],
 [tags.comment, 'comment', '#96a4b9', {fontStyle:'italic'}],
 [tags.operator, 'operator', '#81a1c1']
];
const syntax = syntaxHighlighting(HighlightStyle.define(colors.map(([tag, name]) => ({tag, class:'cm-st-'+name}))));
const theme = EditorView.theme({
 ...Object.fromEntries(colors.map(([, name, color, extra]) => ['.cm-st-'+name, {color, ...extra}])),
 '.cm-st-occurrence': {backgroundColor:'#4c566a',boxShadow:'inset 0 -1px #88c0d0'},
 '.cm-matchingBracket': {backgroundColor:'#434c5e',outline:'1px solid #88c0d0'},
 '.cm-nonmatchingBracket': {outline:'1px solid #bf616a'}
});

const occurrence = Decoration.mark({class:'cm-st-occurrence'});
const names = new Set(['variableName', 'propertyName', 'className', 'labelName']);

// selectedOccurrences marks exact, case-sensitive identifiers in visible code only.
export function selectedOccurrences({state, visibleRanges}) {
 const {from, to, empty} = state.selection.main;
 if (empty) return Decoration.none;
 const tree = syntaxTree(state);
 const selected = tree.resolveInner(from, 1);
 if (!names.has(selected.name) || selected.from !== from || selected.to !== to) return Decoration.none;
 const word = state.sliceDoc(from, to);
 if (word === ':') return Decoration.none;
 const matches = [];
 for (const range of visibleRanges) {
  tree.iterate({...range, enter(node) {
   if (node.from !== from && names.has(node.name) && node.to - node.from === word.length &&
       state.sliceDoc(node.from, node.to) === word) matches.push(occurrence.range(node.from, node.to));
  }});
 }
 return Decoration.set(matches);
}

// renderBrackets suppresses matches when the cursor is inside comments or literals.
export function renderBrackets({start, end, matched}, state) {
 if (syntaxTree(state).resolveInner(start.from, 1).name !== 'bracket') return [];
 const mark = Decoration.mark({class:matched ? 'cm-matchingBracket' : 'cm-nonmatchingBracket'});
 const result = [mark.range(start.from, start.to)];
 if (end) result.push(mark.range(end.from, end.to));
 return result;
}

// smalltalkLanguage installs Smalltalk assistance in a method or expression editor.
export function smalltalkLanguage(method = false) {
 return [
  method ? methodParser : workspaceParser, syntax, theme, indentOnInput(),
  bracketMatching({renderMatch:renderBrackets}),
  EditorView.decorations.of(selectedOccurrences)
 ];
}

// classAtCaret recognizes one highlighted class, including either token boundary.
export function classAtCaret(state) {
 const {from,to,empty}=state.selection.main;
 const tree=syntaxTree(state);
 for (const side of [1,-1]) {
  const node=tree.resolveInner(from,side);
  if (node.name==='className' && (empty || (node.from===from && node.to===to))) {
   return state.sliceDoc(node.from,node.to);
  }
 }
}
