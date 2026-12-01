# AG-GO@6: Source execution and browser implementation instructions

Follow root AGENTS.md and [J-06@1](../jobs/J-06@1.md). Read the
[J-06 handover](../handover/J-06.md) before editing. This is a bounded source
interpreter/browser increment, not a full Smalltalk implementation or model API
integration. No parallel agents are required by this assignment.

Implement lexer/parser/evaluator with exact diagnostics and bounded context-aware
execution over existing objects. Reuse runtime dispatch, private-slot Activations,
collection semantics, ownership checks and mandatory J-04 verification. Source
text must really execute; no constant-response demo or shell/Go translation.

Resolve durable source bindings before object restoration without running source.
Keep storage/interpreter dependency direction clean through a trusted host-supplied
builder. Use versioned binding descriptors and immutable source revisions; do not
save transient closures or old runtime pointers. Test native-only compatibility
and fresh-process source restoration, including Save validation after activation.

Workspace coordinates all live project access. Handlers/SSE receive bounded copied
metadata, never borrowed objects. Use a service-owned run context; disconnect is
not cancellation. Join Shutdown before inspection/acceptance/save/close. Do not
hold a service lock that callbacks need while joining. Revalidate project/run
identity before accepting results. Failures/cancellation may leave staged graph
mutations; never pretend to roll them back or replace accepted roots as success.

Use the user's browser sketch for panel responsibilities. Preserve active editor
DOM/selection/undo on routine updates and layout changes. Method/workspace drafts,
staged immutable definitions, active runtime methods, accepted result roots and
durable saves are distinct states. Show real source errors, results and timings;
do not fabricate provider tokens or a stepping debugger.

Every maintained Go declaration needs a named English doc comment and exact
Implements reference. Tests/examples use exact Verifies criteria. Keep existing
historical sources, decisions and records unchanged. Preserve embedded generated
assets, runtime license notices, lockfile and isolated SQLite modules. Ordinary
Go builds must not need npm. Run the complete J-06@1 verification matrix and record
actual commands/results and engine/platform limitations. Leave work uncommitted
and unpushed; human review and commits remain with the user.
