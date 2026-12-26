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
| [J-05](J-05.md) | Provide the project workflow through a Web UI | Implemented and committed; Go/frontend checks pass; browser acceptance pending |
| [J-06](J-06.md) | Execute a Smalltalk query from the GUI through to a saved result | Implemented and committed; Chrome owner-tested; remaining browsers initially accepted by owner |
| [J-07](J-07.md) | Add Smalltalk block closures and collection iteration | Implemented and committed at `72de55b`; Go verification passed; browser check blocked |
| [J-08](J-08.md) | Browse and extend the collection hierarchy | Implemented and committed at `72de55b`; Go verification passed; browser check blocked |
| [J-09](J-09.md) | Run a model-backed ReviewNotes query and simplify Workbench navigation | Implemented and committed at `529f928`; credential-free checks passed; owner verified live OpenAI and 13 Chrome scenarios |
| [J-10](J-10.md) | Navigate agents, queries, and executions in Project View | Committed at `8e30bb5`; Go and asset checks passed; complete browser verification pending |
| [J-11](J-11.md) | Use project contexts and structured documents in model workflows | Implemented; Go and asset checks passed; browser verification pending |
| [J-12](J-12.md) | UTF-8, streaming, and Workbench UI | Closed and committed at `2008357`; verification limits recorded |
| [J-13](J-13.md) | Extend Smalltalk applications and workbench feedback | Committed at `caf8634`; Go race and asset checks passed; browser verification incomplete |
| [J-14](J-14.md) | Share Briefs, copy projects, and build interactive tools | Committed at `5dbc9ff`; Go race and frontend asset checks passed; browser verification blocked |
| [J-15](J-15.md) | Add Workbench modes and external capabilities | Committed as `580c938` |
| [J-16](J-16.md) | Add structured prompts, live model and ACP configuration, sessions, exact fractions and typed stream reads | Committed at `df09e76`, USD DemoBank, dated multi-currency conversion and live Kiwi test passed, browser walkthrough and local TCP passed, Chrome automation deferred |
| [J-17](J-17.md) | Interactive applications and language extensions | J-17@4 committed at `1058403`. Go and asset checks passed. Live browser smoke checks passed, Chromium automation blocked |
| [J-18](J-18.md) | Tables and numerical applications | J-18@1 committed at `748907a`, live calculator walkthrough passed |
| [J-19](J-19.md) | Data exchange and class reuse | J-19@2 committed at `d0e3b42`, browser verification partial |
| [J-20](J-20.md) | Execution diagnostics and inspection | J-20@5 committed at `baf23c6`, remaining verification confirmed by owner |
| [J-21](J-21.md) | Concurrent AI orchestration | Scope agreed, outline only |
| [J-22](J-22.md) | Persistent application state | Scope agreed, outline only |
| [J-23](J-23.md) | Research and reporting | Scope agreed, outline only |
| [INC-0001](INC-0001.md) | Organize development knowledge and source traceability | Implemented, reviewed, committed, and pushed |
| [INC-0002](INC-0002.md) | Settings inside a running application | Committed at `1058403`. Live browser smoke checks passed, Chromium automation blocked |

The six titles are recovered from the original roadmap summary retained in the
J-02 development history. J-01 through J-03 have concrete repository inputs and
evidence. J-04 has an implemented versioned assignment and verification evidence.
J-05 retains its identifier and project-workflow intent with an adopted Web UI /
Dockview direction. J-05 has a versioned assignment and implemented Web UI with passing Go/frontend
checks; its real browser acceptance is blocked by execution restrictions. J-06 has
a versioned source-execution/browser assignment and implementation evidence in
[J-06-01](../runs/J-06-01.md). The owner reports testing Chrome and initially accepts the other browsers. See
[J-06-02](../runs/J-06-02.md) for follow-up scope and verification limits.
The twelve INC examples in the original methodology discussion were illustrative
and do not constitute an adopted backlog.

## Maintaining the index

For each new adopted identifier, add a record containing its intent, status,
dependencies, specification/version, acceptance criteria (or an explicit outline
status), decisions, and evidence. Update this index and the
[manifest](../MANIFEST.md) when scope, sequencing, or status changes. Preserve old
inputs and run records; distinguish implementation, review, and commit states.
