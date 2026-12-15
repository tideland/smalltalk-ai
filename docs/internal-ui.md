# Internal UI for demos and interactive tests

Use a `UIPanel` for a quick mini application inside the Workbench. A panel
can expose a state transition, exercise a callback, or make a demo visible
without leaving the project. The panel hosts controls and callbacks.
Smalltalk code owns the behavior and any state that should survive a
panel launch.

## Build and launch a panel

A Workspace expression or a staged `run` method can return a `UIPanel`.
In Workspace choose **Open interface**. For a method, select the class
entry point in **Run Status** and click **Run**.

Try this in Workspace:

```smalltalk
| panel button output |
panel := UIPanel new.
panel text: 'Callback check'.
panel columns: 2 rows: 1.
button := UIButton new.
button text: 'Send'.
output := UITextOutput new.
output text: 'Waiting'.
button onAction: [output text: 'Callback received'].
panel add: button column: 1 row: 1 width: 1 height: 1.
panel add: output column: 2 row: 1 width: 1 height: 1.
panel
```

Click **Send** and check that the output switches from **Waiting** to
**Callback received**. Close with **×** or Escape. Each launch creates
fresh controls. A closure can retain data for the life of the interface.
For data that should survive launches and saves, use a persistent project
root.

## Layout and events

`columns:rows:` sets the grid size. `add:column:row:width:height:` places a
control at one-based coordinates with a span in cells. Placements must fit
the grid and occupy separate cells. `paddingX:y:` sets horizontal and
vertical margins as viewport percentages.

| Control | Use |
| --- | --- |
| `UITextInput` | Read single-line text with `value` in a callback. |
| `UIButton` | Bind a zero-argument block with `onAction:`. |
| `UIList` | Add choices with `addItem:` and receive the selected item in an `onSelect:` block. |
| `UITextOutput` | Update read-only feedback with `text:`. |
| `UIIndicator` | Show a state as text and color. |
| `UIProgressBar` | Update a count with `progress:` and set its range using `maximum:`. |

Callbacks run serially. The interface refreshes when a callback completes.
Send `refresh` to the panel to publish intermediate progress.
[DemoBank](demos.md) uses `show` and `hide` to switch from progress to questions.

## Standalone application sessions

A future standalone mode could open an application in a separate browser
window with its own session, potentially served on a second port. The
IDE's panel and control model is a starting point for that design.
Standalone application sessions are not implemented. See the
[J‑14 handover](../development/handover/J-14.md#application-sessions).
