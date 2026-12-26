# J-21 exploratory Actor evaluation — 2026-12-24

The earlier local checkout at `b33506a` allowed a timed-out action to
overwrite later state and left a queued waiter unresolved after an async
failure. The repeat interval test was intermittent.

A temporary checkout of [v1.1.0](https://github.com/tideland/go-actor/tree/aa0448e8d3d163fb1da62afc64d566912528c5df)
passed `go test -race ./...`. The previously intermittent
`TestRepeatStopInterval` passed 20 repetitions.

Temporary Go probes passed 100 repetitions each under the race detector.

- Three simulated workers delivered results in reverse order into labelled slots.
- After cancellation, 32 workers reported to a coordinator before shutdown.
- A queued write followed the timed-out action and retained its final value.
- A queued awaiter received `ErrShutdown` after asynchronous failure.

The timeout probe queued the second write before releasing the first.
Waiting synchronously for that write before releasing the first would
block under the corrected serialisation semantics. A timeout still does
not interrupt the action.

These were isolated library experiments. The probes were temporary.
No interpreter integration, live service, checkpoint or browser behaviour
was tested. This is background for [scope discussion](../handover/J-21.md).

## Tagged v1.3.1 follow-up — 2026-12-25

The local Tideland Actor tag resolved to
[4d9026a](https://github.com/tideland/go-actor/tree/4d9026a9ee0a9d1fae83cdc3dcad80c76f8a4ad3).
An isolated git archive of the tag passed `GOWORK=off go test -race ./...`
with a temporary Go build cache. The earlier custom probes were not rerun.

The release history records supervision in v1.2.0, nested supervision
and additional strategies in v1.3.0, and a documentation change in v1.3.1.
The [handover](../handover/J-21.md) targets v1.3.1. No STAI dependency
or integration test was added. Verify queued action rejection and actual
termination separately from caller timeout when integrating.
