# Internal panels and applications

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
| `UIButton` | Bind a zero-argument block with `onAction:`. Use [`requires: #Agent`](#adapt-a-button-to-agent-availability) for an optional ACP action. |
| `UIList` | Add choices with `addItem:` and receive the selected item in an `onSelect:` block. |
| `UITextOutput` | Update read-only feedback with `text:`. |
| `UIIndicator` | Show a state as text and color. |
| `UIProgressBar` | Update a count with `progress:` and set its range using `maximum:`. |

Callbacks run serially. The interface refreshes when a callback completes.
Send `refresh` to the panel to publish intermediate progress.
[DemoBank](demos.md) uses `show` and `hide` to switch from progress to questions.

## Run a full-screen application

Return `UIPanel new application` to occupy the whole Workbench. Keep the
panel in a temporary so its callbacks can request `close`. An application
owns the open project until it exits. Editor drafts, selections and the
Workbench layout remain underneath it. To open a child dialog, return a
fresh ordinary panel as the last expression of a callback. Only the top
dialog receives input. Its close button, Escape and `close` return to the
parent. Up to eight dialogs may be nested.

Try this in Workspace with **Open interface**. Edit the note, switch
tabs, and choose **Review**. Close the child with Escape. The note stays
in the editor and keyboard focus returns to **Review**.

```smalltalk
| panel tabs editor page preview review |
panel := UIPanel new application.
panel text: 'Notes'.
panel columns: 1 rows: 8.
tabs := UITabs new.
editor := UITextArea new.
editor text: 'Draft'.
editor value: '# Day one'.
page := UIPanel new.
page text: 'Edit'.
page columns: 1 rows: 1.
page add: editor column: 1 row: 1 width: 1 height: 1.
tabs addPage: page.
preview := UIMarkdown new.
page := UIPanel new.
page text: 'Preview'.
page columns: 1 rows: 1.
page add: preview column: 1 row: 1 width: 1 height: 1.
tabs addPage: page.
tabs onSelect: [:title | preview text: editor value].
review := UIButton new.
review text: 'Review'.
review onAction: [
    | child result |
    child := UIPanel new.
    child text: 'Review notes'.
    child columns: 1 rows: 1.
    child paddingX: 20 y: 25.
    result := UITextOutput new.
    result text: editor value.
    child add: result column: 1 row: 1 width: 1 height: 1.
    child
].
panel add: tabs column: 1 row: 1 width: 1 height: 7.
panel add: review column: 1 row: 8 width: 1 height: 1.
panel
```

A successful Workbench exit leaves persistent changes staged. Choose
**Save** in Project Manager to commit them. On [direct launch](applications.md),
`panel direct` answers true, `panel save` in a callback requests a save after
verification and closing the application saves again before exiting.
Cancelling a pending callback stops that action. Close again to leave.
A failed callback can be retried without losing earlier verified changes.
Keep persistent values in project roots or class variables. Live controls,
closures and Agent sessions cannot be saved.

## Adapt a button to agent availability

STAI provides [Settings](applications.md#application-settings) beside
the close button in the outer application title bar. It takes no grid
space. You can show a button only when an ACP agent is configured by
sending `requires: #Agent` to a `UIButton`. Add the button to the grid
even if there is no agent at launch.

Try this in Workspace with **Open interface**. It checks registration
without launching an agent or sending a prompt.

```smalltalk
| panel status button |
panel := UIPanel new application.
panel text: 'Agent availability'.
panel columns: 1 rows: 2.
status := UILabel new.
status text: 'Manage adapters in Settings → Agents.'.
button := UIButton new.
button text: 'Check registration'.
button requires: #Agent.
button onAction: [
    Agent isConfigured ifTrue: [status text: 'A default agent is configured.']
].
panel add: status column: 1 row: 1 width: 1 height: 1.
panel add: button column: 1 row: 2 width: 1 height: 1.
panel
```

With no agent, only the label appears in the grid. Register an adapter
under **Settings → Agents** and return to see **Check registration**.
The button disappears if you remove the last agent. A button you
explicitly `hide` stays hidden until you send `show` and the requirement
is met. [Travel](demos.md#search-for-flights) uses both conditions to
wait for a statement and an agent. Registration does not guarantee
authentication or a successful turn.

## Compose the grid

Place another `UIPanel` in a cell for a titled group with its own grid.
Each control has a single parent. One container holds up to 64 children,
with at most 256 controls across 12 levels. Grids scroll at small sizes.
Users cannot rearrange controls.

For a tabbed view, set a unique `text:` title on each page before sending
`addPage:` to its `UITabs`. The first page opens initially. Select another
page with `value: 'Preview'`, or let the user click a tab. An optional
`onSelect:` block receives the title. Inactive pages keep their values
and reject input. A simple tab strip can instead use `addItem:`.

| Control | Messages and behavior |
| --- | --- |
| `UILabel`, `UIStatus` | Set a caption or status announcement with `text:`. |
| `UITextArea`, `UISource` | Use UITextArea for prose. UISource highlights Smalltalk and checks Workspace syntax without evaluation. Use `text:` for the label and `value:` for the contents. |
| `UICheckbox` | Use the Strings `'true'` or `'false'` with `value:`. |
| `UIRadio`, `UIDropdown`, `UIList`, `UIMenu` | Add distinct labels with `addItem:`. Read the chosen String with `value` or bind `onSelect: [:item \| ...]`. |
| `UITree` | Add slash-separated paths such as `'Travel/Flights'`. Expand shared branches and select a leaf to receive the full path. |

Every action sends the current visible inputs. Single-line, multiline and
source inputs can also use `onChange:` with a one-argument block on edit
commit. Checkbox changes use the same protocol. Text values have a 16 KiB
UTF-8 limit. Keep longer content in the project and show an excerpt.

## Present data

A `UITable` displays read-only rows. Set String headers, then configure
one-based columns before adding rows. Arrays and OrderedCollections are
accepted. The default display uses raw text or `asString`. A unary format
block receives the typed field and returns text. Use `#left`, `#center`
or `#right`. Per-cell overrides use parallel arrays with `nil` for inherited
defaults. Formatters cannot mutate the table they are formatting.

```smalltalk
| panel table status |
panel := UIPanel new application.
panel columns: 1 rows: 4.
status := UIStatus new text: 'Select a booking'.
table := UITable new text: 'Bookings'.
table headers: { 'Booking'. 'USD' }.
table column: 2 align: #right format: [:n | n printShowingDecimalPlaces: 2].
table addRow: { 'Rail ticket'. '-42.00' asDecimal }.
table addRow: { 'Share'. 1 / 3 }
    formats: { nil. [:n | n printShowingDecimalPlaces: 3] }
    alignments: { #center. nil }.
table onSelect: [:index :fields | status text: (fields at: 2) asString].
panel add: table column: 1 row: 1 width: 1 height: 3.
panel add: status column: 1 row: 4 width: 1 height: 1.
panel
```

Select **Share** to read `1/3` even though the cell shows 0.333. The
callback receives a one-based index and a fresh Array of the original
objects. Only presentation data and row IDs reach the browser. Click or
use Up, Down, Home, End, Enter or Space. Headers stay visible on scroll.
Surviving rows retain identity across refreshes. `replaceRow: 1 with: fields`
retires the old identity and clears that row's selection. `clearRows`
keeps column definitions. Setting headers again resets the table.
Invalid changes fail before publication. Limits are 32 columns, 1,024
rows and 512 UTF-8 bytes per displayed field or header.

Use `disable` and `enable` on text inputs, text areas, checkboxes, lists
and dropdowns to retain inactive values. `DateTime now localShortString` shows host local time in 24-hour
YY-MM-DD hh:mm:ss format. Saved DateTime values remain UTC.

Use `UIMarkdown text:` on an instance to display a reply with headings,
list items, bold spans, inline code and fenced code. HTML and links
remain inert text. A fenced block marked `mermaid` uses the same local
renderer as a `UIMermaid` control. For example, send
`diagram text: 'flowchart TD
A --> B'`. The sandbox displays a static image and keeps the original
source under **Diagram source**, including when rendering fails.
Update the text in a later callback to correct a diagram.
