# J-18 implementation handover

Start from [J-18@1](../jobs/J-18@1.md) and the [plan](../plan/J-18.md).
The [original handover](J-18.md) records earlier alternatives. The versioned
job supersedes those proposals. Check branch, HEAD and status against
`105840394defa9c4ad2594fe54491497732dcf55`. Preserve existing changes.
Read [AGENTS.md](../../AGENTS.md), the [manifest](../MANIFEST.md),
[ADR-09](../decisions/ADR-09@1.md), [ADR-10](../decisions/ADR-10@1.md)
and [J-17 evidence](../runs/J-17-01.md).

1. Inventory selectors in internal/object and built-in references in
   internal/workspace. Test conversions before extending them. Check
   Float fraction variants, signed rounding and exact ratio normalization.
2. Follow UITable through internal/object/ui.go, internal/workspace/ui.go,
   the interaction transport and frontend/app.js. Current strings are
   bounded to 32 columns, 1024 rows and 512 bytes per cell. Keep authoritative
   values in Smalltalk. Test browser focus and row identity after refresh.
3. Follow internal/workspace/bank.go for source packaging. Keep calculator
   state and operations in editable Smalltalk. Run the AC-13 walkthrough
   headlessly and with controls. Use the same table in DemoBank.
4. Verify fresh project recreation, application ownership, direct and
   Workbench launch, Save and reopen. Follow the pre-beta policy. Update
   product documentation and check the current frontend scripts. Retry
   browser automation and record any actual restrictions separately from
   manual results. Append evidence to the [run](../runs/J-18-01.md).

Leave changes uncommitted and unpushed for review. Keep J-19 as an outline.
