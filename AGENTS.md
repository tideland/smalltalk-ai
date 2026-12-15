# Repository instructions

Always write documentation and code comments in English.

Document every exported and unexported function, method, and type with a Go doc
comment immediately before its declaration. Start the comment with the declared
name and use complete sentences to explain its purpose and relevant behavior.

## Product documentation and development knowledge

Keep README.md focused on the product, requirements, current behavior, and usage.
Link to development/MANIFEST.md for development context. Keep earlier session
references, current-job progress, run evidence, and planning history in development/.

Maintain development/MANIFEST.md as the repository's summary of the goal, idea,
evolutionary development approach, architecture, and planning conventions.
Update it when those change; it must be understandable without earlier chats.

Maintain development/plan/README.md as the current index. Every adopted J-xx job
or INC-xxxx increment needs a record in development/plan/ containing intent,
status, dependencies, specification/version, acceptance criteria or explicit
outline status, relevant decisions, and evidence links. Keep IDs stable and
mark superseded decisions/status honestly. Do not treat illustrative examples
as adopted work or invent missing scope. Preserve historical versioned jobs,
queries, agent instructions, decisions, and run records in their existing paths.
Distinguish implemented, reviewed, and committed states.

Maintain the root CHANGELOG.md for user-facing product changes. Add concise
entries under [Unreleased], grouped by Added, Changed, Fixed, or Removed as
applicable. Preserve existing entries and release history. Keep development
evidence in development/runs/.

## Go source traceability

After the behavioral description in each maintained function, method, and type
comment, add a blank comment line and an Implements: paragraph identifying the
job/increment and, where applicable, acceptance criterion it implements.
For example: Implements: J-03@1/AC-07. Whole-job references are suitable for shared
scaffolding and support declarations. Resolve IDs through development/plan/ and
use exact specification revisions/criterion IDs; do not fabricate references.

Tests and executable examples need a Verifies: paragraph naming the acceptance
criteria they actually exercise, while keeping the declaration name first in
the doc comment. Test setup helpers may use Implements: for the supported job.
Package comments may additionally identify applicable architectural decisions.
Update references with behavior/test changes rather than retaining stale tags.

Preserve immutable historical archive source/test files. Add provenance and
traceability in adjacent package documentation instead of retroactively editing
those preserved copies. New or actively maintained development code follows the
same declaration/test reference rules as production code.

Check affected documentation links, identifier/criterion references, English Go
doc conventions, and Go formatting. Run checks appropriate to the actual change;
comment-only work does not require new behavioral tests or repeated platform
builds. Retain runnable development alternatives in isolated modules so they do
not enter the application's production dependency graph.

Use the workbench's styled dialogs for application prompts and confirmations.

## Pre-beta compatibility

Class hierarchy and method changes may break earlier projects until beta.
Keep bundled demos, examples and documentation current. Verify save and
reopen within the current version. Add migrations or legacy compatibility
only when explicitly requested.
