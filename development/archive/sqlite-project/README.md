# SQLite project storage archive

This is the complete SQLite project adapter and test suite from J-03-01, retained
as executable development memory after the user selected bbolt for production
on 2026-11-30. It is a separate Go module and contributes no SQLite dependency
to the application build.

The preserved implementation uses `modernc.org/sqlite v1.63.0`, its matching
`modernc.org/libc v1.80.1`, SQLite schema version 1, and the existing object
snapshot/native-binding boundary through a local module replacement. It includes
explicit create/open/close, atomic graph/revision saves, generation checks,
immutable revisions, the SQL-trigger failure test, and process-restart checks.
`project.go` and `project_test.go` are byte-for-byte copies of the implementation
before the production switch.

From this directory:

```sh
go mod tidy
CGO_ENABLED=0 go test ./...
go vet ./...
```

The application's `go test ./...` deliberately excludes this nested module.
The pinned module replacement resolves `internal/object` from the current
checkout; future changes to that boundary require revalidating this archive.
The module path remains inside the application namespace so Go's internal-package
access rules permit that import.

Relevant development memory:

- [SQLite decision, ADR-02@2](../../decisions/ADR-02@2.md).
- [Initial implementation, J-03-01](../../runs/J-03-01.md).
- [Paired engine comparison, J-03-02](../../runs/J-03-02.md).
- [Reproducible comparison module](../../spikes/storage/README.md).
- [Current bbolt decision, ADR-02@3](../../decisions/ADR-02@3.md).
- [Production switch record, J-03-03](../../runs/J-03-03.md).

For later reuse, start from these files rather than reconstructing SQL from the
comparison prototype. Recheck driver/toolchain support and the macOS fullfsync
tradeoff documented in J-03-02. The archived SQL schema and the new bbolt schema
have different file formats, even though both use the object snapshot version 1.
A future conversion must explicitly transfer scope, stable IDs, allocation
marks, roots, binding descriptors, and immutable revisions. No automatic file
conversion or selectable production SQLite backend is introduced by this archive.
