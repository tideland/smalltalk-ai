import {StateEffect, StateField} from '@codemirror/state';
import {Decoration, EditorView, ViewPlugin} from '@codemirror/view';

// The parser reports offsets in CodeMirror's UTF-16 coordinates.
// Implements: J-17@2/AC-24.
const result = StateEffect.define();
const markers = StateField.define({
 create: () => Decoration.none,
 update(previous, transaction) {
  if (transaction.docChanged) return Decoration.none;
  const diagnostic = transaction.effects.find(effect => effect.is(result))?.value;
  if (!diagnostic) return previous;
  const {From, To, Message} = diagnostic;
  if (!Message || From < 0 || From >= To || To > transaction.newDoc.length) return Decoration.none;
  return Decoration.set([Decoration.mark({
   class: 'st-syntax-error',
   attributes: {title: Message, 'aria-description': Message}
  }).range(From, To)]);
 },
 provide: field => EditorView.decorations.from(field)
});

// syntaxCheck delays parsing until typing pauses and discards results from replaced views.
// Implements: J-17@2/AC-24.
export function syntaxCheck(check) {
 return [markers, ViewPlugin.fromClass(class {
  constructor(view) { this.schedule(view); }
  update(update) { if (update.docChanged) this.schedule(update.view); }
  destroy() {
   clearTimeout(this.timer);
   this.request?.abort();
  }
  schedule(view) {
   this.destroy();
   const doc = view.state.doc;
   if (!doc.length) return;
   this.timer = setTimeout(async () => {
    const source = doc.toString();
    if (!source.trim()) return;
    this.request = new AbortController();
    const {signal} = this.request;
    let diagnostic;
    try {
     diagnostic = await check(source, signal);
    } catch {
     // Transport failures are not syntax errors. Staging still validates the source.
     return;
    }
    if (!signal.aborted && view.state.doc === doc) {
     view.dispatch({effects: result.of(diagnostic)});
    }
   }, 320);
  }
 })];
}
