# Demo applications

## DemoTableCalculator

Choose **Export CSV** to propose `history.csv` in the project FileSystem
directory. Confirm creation or replacement, or cancel to keep the current
file. This works from the Workbench and in direct launches. The CSV contains
the reference, local timestamp, type and result in history order. Export
preserves the original values and references. See [Streams](streams.md).

Open a fresh project, choose **Demos → Stage DemoTableCalculator**, select
**DemoTableCalculator run** in Run Status and click **Run**. No model,
agent or service is required. Choose **EXECUTE AS** to append each row.
After a successful calculation the reference and both operands clear.
Both operand types return to String, the operation to Add and the result
type to Automatic. Decimal scale and rounding stay unchanged.
Scroll horizontally on narrow screens. The two settings below the inputs
apply only to explicit Decimal output. The defaults are scale 2 and half-even.

| Reference | Left | Type | Operation | Right | Type | Output | Result |
| --- | --- | --- | --- | --- | --- | --- | --- |
| price | 12.5 | String | Add | 150 | Decimal | Float | 162.5 |
| total | $price | Decimal | Multiply | 10 | Integer | Decimal | 1625.00 |
| blank | $total | Decimal | Divide | 3 | Integer | Fraction | 1625/3 |
| blank | $1 | Fraction | Convert | — | — | Decimal | 541.67 |
| blank | $1 | Fraction | Multiply | 3 | Integer | Automatic | 1625 |
| blank | 9223372036854775807 | Integer | Add | 1 | Integer | Automatic | 9223372036854775808 |
| blank | $3 | Integer | Convert | — | — | String | 1625 |
| retry | 4 | Integer | Divide | 0 then 2 | Integer | Automatic | Error, then 2 |

Leave “blank” references empty for consecutive IDs starting at 1. Named
references begin with a letter and continue with letters, digits or
underscores. Case matters. Click a row or use the arrow keys to fill the
left operand and clear the name. Either operand accepts a dollar reference.
The table shows the host's local time and the actual class. Automatic keeps
the native result. Integer and LargeInteger both follow magnitude.

The calculator resolves references, converts operands and then evaluates
the chosen operation. For arithmetic a single String follows its numeric
partner. Two Strings are parsed independently as integer, ratio, fixed
decimal or exponent-bearing Float. **Convert** skips arithmetic. Unary
operations ignore the disabled controls. Power uses integer exponents for
exact bases. Remainder uses the integer protocol. Invalid input leaves the
draft available for correction. **Clear history** requires confirmation.

Try the **retry** example before correcting the divisor. Choose
**Diagnostics** in the error dialog and select the division frame.
Check the operands in **Inspector**. Close Diagnostics and the error
dialog, change zero to two and execute again. Earlier successful rows
survive the error. The calculator's **Clear history** changes calculator
data. **Clear history** inside Diagnostics only discards execution records.

Choose **Done** and save the staged project. Reopen and try `$1` again.
For a saved project named Calculator, launch directly with
`stai --data-dir ./smalltalk-data --project Calculator --run --entry DemoTableCalculator`.
Save during direct use to checkpoint work. Closing saves later changes.
The history contains the original inputs, choices, timestamp and typed
result. Each launch creates new controls and callbacks.

Inspect `DemoCalculator` for arithmetic and history, `DemoTableCalculator`
for controls and `DemoCalculatorTest` for the widget-free walkthrough.
Run the latter in **Run Status → Technical tests**. To reproduce the demo,
stage those classes and their `Demo` superclass in another fresh project.

## DemoBank

After **Fetch**, open **Diagnostics → Interactions** in a Workbench
launch. Select the fetch callback and compare the MCP statement with the
Model request and response. If the Model returned malformed JSON, the
completion can show success while the callback shows failure. Select
**Diagnostics** to locate the decoder call. Reviewing that reply incurs
no second completion.

In Questions, DemoAnalyst requests a Markdown reply with a `## Report`
heading. It extracts the first Report body with `section:` and passes it
to UIMarkdown, falling back to the full reply if the heading is missing.
The deterministic model fixture exercises this flow offline. The decoder
never renders HTML or executes diagram text.

In an open Workbench project choose **Demos → Stage DemoBank**. For a
[direct launch](applications.md#give-each-user-a-working-copy), start
with the bundled database and continue at step 2.
The virtual bank runs inside STAI. Its reserved MCP endpoint
`https://demo-bank.invalid/mcp` needs no separate service. Only use
fictional data here. The configured model receives the statement and,
on each question, the structured bookings and question.

1. Select **DemoApplication run** in **Run Status** and click **Run**.
   The application fills the STAI window. The Workbench stays open underneath.
   Alternatively, select `DemoApplication` in Classes and evaluate its
   `DemoApplication new run` expression with **Open interface** in Workspace.
2. Set up a [default model](ai.md#models) under **Settings → Models**
   if needed. Click **Fetch**. `DemoBank` calls the MCP `statement` tool. While the
   progress bar is visible, the status changes to “Bank statement loaded
   and will be processed”.
3. `DemoStatement` sends a structured Prompt with two editable Briefs
   from **AI → Briefs**. `DemoStatementLayout` defines the date, 40-column
   description, continuation lines, permitted characters and right-aligned
   amounts such as `+$3,450.00`. `DemoBookingSchema` specifies a JSON
   object with an ordered `bookings` array of `date`, `text` and `amount`
   strings. `JSONDecoder` reads the reply. The demo checks the count,
   dates, nonblank descriptions and two decimal places.
4. After “Done, 120 bookings processed”, inspect the scrollable **Date**,
   **Booking** and **USD** columns on the left. Click a row or use
   the arrow keys to see its date, description and Decimal amount in the
   status area. Signed USD values use two places. Selection works offline
   on a reopened statement and leaves the imported data unchanged. The savings balance appears
   at the top. On the **Questions** tab, enter “All car bookings” and
   click **Ask**. `DemoAnalyst` first asks the model to identify the
   target currency, then sends a separate Prompt with the booking data.
   Check the answer on the right against twelve months of insurance,
   fuel and parking, 36 car bookings in total.
5. Try “Sum of the latest five insurance bookings”. Three home debits
   of $24.50 and two car debits of $68.90 total **−$211.30**.
   Check the returned rows. Model extraction and arithmetic can vary.
6. Follow up with “Show in GBP”. The model receives the preceding
   question so it can apply the same filter and total in pounds. For
   a standalone example, ask “Show car insurance in British pounds with
   the rate on each booking date”. The $68.90 debit on 7 December 2025
   converts to £51.61 at 0.74908 GBP per USD.
7. Switch to **Travel** to [search for flights](#search-for-flights).
   The booking table stays visible. Returning to **Questions** restores
   its input and result. Choose **Done** or **×** to finish.

### Choosing a reporting currency

Each **Ask** uses two model prompts when a supported currency is selected.
The first receives the current and previous questions without any booking
rows. It identifies the target from a code, name or symbol. USD is the
default. A new **Fetch** clears the previous question. The account,
savings and flight budget always stay in USD.

For another currency, the bank's `exchange_rates` tool looks up the
target units per USD for each of the 120 booking dates. The embedded
[Frankfurter reference rates](https://frankfurter.dev/) cover 160 target
currencies. If the date has no observation, the demo uses the latest
earlier one. An unavailable target produces a message without a guessed
conversion. No transaction data leaves STAI for a rate lookup.

DemoAnalyst multiplies each signed USD amount by its own rate with Decimal
and rounds half even to the target precision. The answer prompt includes
the original amount, rate, effective date and converted value. The model
selects rows and reports the total. Check its selection and arithmetic.
Reference rates may differ from actual bank charges.

### Saving and retrying

In the Workbench, **Done** or **×** stages the completed work. Use **Save**
in Project Manager to keep it. For [direct launches](applications.md),
**Save** in the application commits without closing. **Done** and **×**
save any later changes and stop STAI.

Reopen the saved project and run `DemoApplication` again. The last successful
statement and savings balance appear without another extraction. Two class
variables on `DemoApplication` hold the JSON text (`LastStatement`) and the
Decimal balance (`LastSavings`). The application rebuilds the table from
these values. Input fields, question history and travel results start fresh.
A failed or cancelled **Fetch** leaves the previous statement available.
Retry once the problem is resolved. If you need to change the model in the
Workbench, close the application first.

## Savings and application structure

The statement covers December 2025 through November 2026. Each month
includes one debit to the savings account, starting at $100 and
increasing by $10 each month. The matching savings ledger starts at
zero. Its twelve credits total **$1,860.00**.

| Class | Responsibility |
| --- | --- |
| `DemoApplication` | Starts the application and coordinates the services |
| `DemoBankUI` | Builds the table, Questions and Travel tabs, handles events and displays progress |
| `DemoBank` | Fetches the statement and sums the separate savings ledger using Decimal |
| `DemoStatement` | Extracts and checks the structured document |
| `DemoAnalyst` | Answers questions about the statement |
| `DemoTravel` | Searches for flights and compares quoted prices locally |

These six classes inherit from `Demo`. To remove the hierarchy, delete its
subclasses first. Deleting a superclass never cascades.

Stage the current DemoBank in a fresh project after a breaking change.
Staging identical definitions again is safe. A conflicting definition
stops staging and leaves your work intact.

## Search for flights

1. With the statement open, select **Travel**. DemoBank already uses
   **Kiwi** for flight searches. Enter “Bremen to Rome, 4–11 May 2027,
   one adult, return”. Include only travel details.
2. Choose **Search with Model** for the current default model or **Search
   with Agent** for the default ACP agent. The second button appears when
   an agent is configured. You can [add one now](#add-hermes-while-travel-is-open)
   without losing your itinerary. Both options use Kiwi.
3. Review the routes, departures, stops, USD fares and remaining savings.
   The output includes Kiwi booking URLs. Open a URL separately to check
   the final details. The demo never reserves or pays. Allow for expenses
   such as baggage, accommodation and meals when planning a trip.

For optional diagnostics, open **Settings → MCP** and select **Kiwi**.
The Workbench also preselects **Kiwi** in **AI → MCP** when staging
DemoBank. **Test Connection** checks the
[Kiwi.com MCP server](https://www.kiwi.com/en/pages/mcp/) at
`https://mcp.kiwi.com`. It advertises `search-flight` and required no
provider token in testing.

DemoTravel discovers the tool schema. The selected agent or model
translates the itinerary into search arguments. Smalltalk sets the currency to USD
and submits the search to Kiwi. It reads structured itineraries directly
and compares positive fares with the savings balance locally using Decimal.
Neither the travel agent nor Kiwi receives the statement or savings.
If discovery or ACP authentication fails, the application stays open for questions
and retries. ACP code `-32000` means the agent requires authentication.
Check the alias shown in the output, authenticate that adapter on the
STAI host and retry. Alternatively choose **Search with Model**. STAI
never switches providers automatically. If the model, JSON decoding or the Kiwi
tool call fails, check the error and retry from **Travel**.

### Add Hermes while Travel is open

1. Install [Hermes Agent with Ollama](https://docs.ollama.com/integrations/hermes)
   on the machine running STAI and select a model for Hermes. A model
   download by itself does not install an ACP adapter.
2. In a terminal run `hermes acp --check` to check the
   [ACP setup](https://hermesagent.com/docs/user-guide/features/acp).
   Run `command -v hermes` to find the executable.
3. Leave your itinerary in Travel. Open **Settings → Agents → Add agent**.
   Enter `Hermes` and the absolute path from step 2. Choose **Next**.
   Enter `["acp"]` as the arguments. Leave the environment field empty
   unless your installation requires additional variable names.
4. Review the launch settings and choose **Save agent**. The first agent
   becomes the default. If another agent is already the default, select
   **Hermes** and choose **Make default**. You can confirm **Test agent**
   to check initialization before trying a search.
5. Close Settings. Check that the **Travel** tab still shows your itinerary.
   Choose **Search with Agent** to start a fresh session with Hermes.

On [direct launch](applications.md#give-each-user-a-working-copy), choose
**Done** to save and exit. Reopen the same project with the same data
directory and omit `--copy-from`. Travel restores the saved statement and
savings. STAI reads the agent registration from the data directory.
It does not save the live agent session or the itinerary draft.

## Ask an ACP agent

To try [ACP](ai.md#acp-agents) without changing extraction, stage a new
revision of `DemoAnalyst >> answer:rows:currency:` with its last line changed to
`^ Agent complete: prompt`. Run DemoApplication again. Fetch and currency
selection still use the direct model. Each supported question sends the structured bookings, question and
schema Brief to the default agent in a fresh session. Restore
`^ Model complete: prompt` to return to direct calls.
