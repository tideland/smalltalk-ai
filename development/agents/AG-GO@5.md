# AG-GO@5: Web workspace implementation instructions

Follow root AGENTS.md and [J-05@1](../jobs/J-05@1.md). Keep English named Go doc
comments with exact Implements/Verifies references. Preserve historical inputs.
Use a service mutex as the project ownership boundary. Do not read a borrowed
project until runner Shutdown returns, including after terminal runs. Expose
copied values only. Do not hold a service lock from a callback or call service
operations from callbacks. Serialize shutdown and ownership transitions.

Use embedded Go HTTP/templates/assets, Dockview plain JavaScript, CodeMirror 6,
native EventSource, esbuild, and Playwright where suitable. Prefer direct fetch
for bounded JSON commands if htmx offers no useful fragment boundary; document
that choice. Verify exact releases/licenses before pinning; never substitute a
mock layout or claim browser tests from compilation. Preserve editors during
routine docking and updates and dispose them only on intentional closure.

Run J-05@1/AC-10 checks with writable temporary caches when required. Record
actual command outcomes and unmet criteria. Do not stage, commit, or push.
