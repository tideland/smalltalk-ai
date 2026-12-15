# Workbench demo

## DemoBank

Select a [default model](ai.md#models) in **AI → Models** or configure
`OPENAI_API_KEY` and `OPENAI_MODEL` at startup. In an open project choose **Demos → Stage DemoBank**.
The virtual bank runs inside STAI. Its reserved MCP endpoint
`https://demo-bank.invalid/mcp` needs no separate service. Only use
fictional data here. The configured model receives the statement and,
on each question, the structured bookings and question.

1. Select **DemoApplication run** in **Run Status** and click **Run**.
2. Click **Fetch**. `DemoBank` calls the MCP `statement` tool. While the
   progress bar is visible, the status changes to “Bank statement loaded
   and will be processed”.
3. `DemoStatement` sends a structured Prompt with two editable Briefs
   from **AI → Briefs**. `DemoStatementLayout` defines the date, 40-column
   description, continuation lines, permitted characters and right-aligned
   amounts such as `+$3,450.00`. `DemoBookingSchema` specifies a JSON
   object with an ordered `bookings` array of `date`, `text` and `amount`
   strings. `JSONDecoder` reads the reply. The demo checks the count,
   dates, nonblank descriptions and two decimal places.
4. After “Done, 120 bookings processed”, enter “All car bookings” and
   click **Ask**. `DemoAnalyst` first asks the model to identify the
   target currency, then sends a separate Prompt with the booking data. Check the answer on the right against twelve months of insurance,
   fuel and parking, 36 car bookings in total.
5. Try “Sum of the latest five insurance bookings”. Three home debits
   of $24.50 and two car debits of $68.90 total **−$211.30**.
   Check the returned rows. Model extraction and arithmetic can vary.

6. Follow up with “Show in GBP”. The model receives the preceding
   question so it can apply the same filter and total in pounds. For
   a standalone example, ask “Show car insurance in British pounds with
   the rate on each booking date”. The $68.90 debit on 7 December 2025
   converts to £51.61 at 0.74908 GBP per USD.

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

Close and rerun after a failed request. Save the project to keep the
classes, connections and Briefs. Fetch again in a new dialog. The six
classes inherit from `Demo`. To remove the hierarchy, delete its
subclasses first. Deleting a superclass never cascades.

## Savings and application structure

The statement covers December 2025 through November 2026. Each month
includes one debit to the savings account, starting at $100 and
increasing by $10 each month. The matching savings ledger starts at
zero. Its twelve credits total **$1,860.00**.

| Class | Responsibility |
| --- | --- |
| `DemoApplication` | Starts the application and coordinates the services |
| `DemoBankUI` | Creates the panel, sends actions and displays progress and results |
| `DemoBank` | Fetches the statement and sums the separate savings ledger using Decimal |
| `DemoStatement` | Extracts and checks the structured document |
| `DemoAnalyst` | Answers questions about the statement |
| `DemoTravel` | Searches for flights and compares quoted prices locally |

Stage the current DemoBank in a fresh project after a breaking change.
Staging identical definitions again is safe. A conflicting definition
stops staging and leaves your work intact.

## Search for flights

1. Use the model already configured for statement extraction or configure
   a [default ACP agent](ai.md#acp-agents) under **AI → Models**.
2. Under **AI → MCP**, select **Kiwi** and choose **Test Connection**.
   The [Kiwi.com MCP server](https://www.kiwi.com/en/pages/mcp/) at
   `https://mcp.kiwi.com` advertises `search-flight`. No provider token
   was required in testing.
3. After **Fetch**, enter “Bremen to Rome, 4–11 May 2027, one adult,
   return” in the travel field. Choose **Search with Agent** for a fresh
   ACP session or **Search with Model** for the default model. Each
   button sends the itinerary to the selected service. Use only travel
   details here.
4. Review the routes, departures, stops, USD fares and remaining savings.
   The output includes Kiwi booking URLs. Open a URL separately to check
   the final details. The demo never reserves or pays. Allow for expenses
   such as baggage, accommodation and meals when planning a trip.

DemoTravel discovers the tool schema. The selected agent or model
translates the itinerary into search arguments. Smalltalk sets the currency to USD
and submits the search to Kiwi. It reads structured itineraries directly
and compares positive fares with the savings balance locally using Decimal.
Neither the travel agent nor Kiwi receives the statement or savings.
If discovery or ACP authentication fails, the panel stays open for questions
and retries. ACP code `-32000` means the agent requires authentication.
Check the alias shown in the output, authenticate that adapter on the
STAI host and retry. Alternatively choose **Search with Model**. STAI
never switches providers automatically. A failure during a direct model
call, JSON decoding or the subsequent Kiwi tool call can require a rerun.

## Ask an ACP agent

To try [ACP](ai.md#acp-agents) without changing extraction, stage a new
revision of `DemoAnalyst >> answer:rows:currency:` with its last line changed to
`^ Agent complete: prompt`. Run DemoApplication again. Fetch and currency
selection still use the direct model. Each supported question sends the structured bookings, question and
schema Brief to the default agent in a fresh session. Restore
`^ Model complete: prompt` to return to direct calls.
