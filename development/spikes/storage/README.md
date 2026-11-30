# Embedded storage comparison

This isolated Go module compares `go.etcd.io/bbolt v1.5.0` with the application's
pinned `modernc.org/sqlite v1.63.0`. It imports the real object snapshot/restore
boundary through a local module replacement. It does not change the application's
module or select another production backend.

Build tag `bbolt` selects bbolt; the default selects SQLite. Both variants use the
same fixture, executable commands, tests, snapshot encoding, and immutable text
revisions. The SQLite experiment mirrors the production adapter's graph-first
transaction order and connection settings, but is a focused engine adapter, not
the full `internal/project` API. The bbolt variant is an experiment rather than a
complete implementation of every J-03 acceptance criterion.

From this directory:

```sh
CGO_ENABLED=0 go test -v ./...
CGO_ENABLED=0 go test -tags bbolt -v ./...
go vet ./...
go vet -tags bbolt ./...
```

Tests cover shared/cyclic references, Dictionary object keys, Set self-membership,
ordered duplicates, distinct equal primitives, inherited native methods reading
private slots, stable identities, allocation marks, exact text revisions,
immutable conflicts, failure after the graph write, and successful retry.
Separate writer and reader test processes run with an empty `PATH`.

Build the two native comparison executables on macOS arm64:

```sh
mkdir -p /private/tmp/j03-storage-spike/artifacts
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags '-s -w' -tags sqlite -o /private/tmp/j03-storage-spike/artifacts/sqlite-darwin-arm64 .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags '-s -w' -tags bbolt -o /private/tmp/j03-storage-spike/artifacts/bbolt-darwin-arm64 .
```

For the build matrix, repeat with `GOOS=linux GOARCH=amd64` and
`GOOS=windows GOARCH=amd64`, using the corresponding output names and `.exe` for
Windows. Those targets are compile checks; the recorded runtime measurements
were performed only on macOS arm64.

The optional Python orchestration script uses those already-built native
executables. Python is needed only to repeat the measurement matrix, not to run
either database or the application:

```sh
python3 measure.py /private/tmp/j03-storage-spike
```

It creates disposable database files below that directory, executes one workload
at a time with an empty `PATH`, prints results, and writes `measurements.json`.
The matrix uses 1,000 and 10,000 additional String objects, three trials per
profile, and 30 measured alternating saves/reopens per trial. It also checks
standalone writer/reader snapshot digests. Binaries for all three targets must
exist if their sizes are to appear in the JSON output.

Each timing trial includes an initial save and six warm-up saves. Save timings
include the storage transaction and revision checks, excluding common snapshot
capture/encoding. Reopen timings include opening the handle, loading graph and
revisions, decoding, and validated object restoration, excluding the preceding
Close. File sizes are logical lengths after committed operations, not physical
allocated blocks or total bytes written. No compaction is requested.

On macOS the default sync policies differ: bbolt calls Go's `File.Sync`, which
requests `F_FULLFSYNC`; SQLite's `synchronous=FULL` defaults to `fullfsync=OFF`.
The script therefore measures a third profile with `-sqlite-fullfsync` enabled.
This requests the same macOS flush mechanism; it does not simulate power loss or
establish equivalence of every durability detail. The `settings` mode prints the
actual settings of a newly opened connection. The optional flag and reporting
are confined to this experiment.

Recorded results, commands, dependency evidence, and the resulting recommendation
are in [J-03-02](../../runs/J-03-02.md).
