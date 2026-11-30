# Development plan

This directory indexes every adopted job and increment. The records describe
current scope/status and link to preserved specifications, decisions, and run
evidence. Original input versions remain in their established directories.

| Identifier | Goal | Current state |
| --- | --- | --- |
| [J-01](J-01.md) | Create the Go project scaffold | Implemented and committed |
| [J-02](J-02.md) | Implement the object core and collections | Implemented and committed |
| [J-03](J-03.md) | Save and reopen projects | Implemented with bbolt; reviewed, committed, and pushed |
| [J-04](J-04.md) | Make agent runs cancellable and verifiable | Implemented, verified, and committed |
| [J-05](J-05.md) | Provide the project workflow through a Web UI | Implemented; Go/frontend checks pass; browser acceptance blocked |
| [J-06](J-06.md) | Execute a Smalltalk query from the GUI through to a saved result | Outline only; assignment and acceptance criteria pending |
| [INC-0001](INC-0001.md) | Organize development knowledge and source traceability | Implemented, reviewed, committed, and pushed |

The six titles are recovered from the original roadmap summary retained in the
J-02 development history. J-01 through J-03 have concrete repository inputs and
evidence. J-04 has an implemented versioned assignment and verification evidence.
J-05 retains its identifier and project-workflow intent with an adopted Web UI /
Dockview direction. J-05 has a versioned assignment and implemented Web UI with passing Go/frontend
checks; its real browser acceptance is blocked by execution restrictions. J-06 still needs a versioned assignment and acceptance
criteria and is not implemented.
The twelve INC examples in the original methodology discussion were illustrative
and do not constitute an adopted backlog.

For each new adopted identifier, add a record containing its intent, status,
dependencies, specification/version, acceptance criteria (or an explicit outline
status), decisions, and evidence. Update this index and the
[manifest](../MANIFEST.md) when scope, sequencing, or status changes. Preserve old
inputs and run records; distinguish implementation, review, and commit states.
