# Workbench demos

Open or create a project, then use **Demos**. The chosen demo stages its definitions in the open project. Use **Project Manager → Save** to keep them across restarts.

- [ReviewNotes](#reviewnotes)
- [OpenAI ReviewNotes](#openai-reviewnotes)
- [Markdown review](#markdown-review)
- [Traffic Signal](#traffic-signal)
- [Numeric tests](#numeric-tests)
- [Daily Plan](#daily-plan)

## ReviewNotes

This example starts with an ordinary object you own. It gives you a baseline for understanding the model-backed demos and shows how to turn private application state into a result that can be inspected and saved.

| Class | Responsibility |
| --- | --- |
| `ReviewNotes` | Owns a title and an ordered collection of findings. `initialize` creates the collection and `addFinding:` changes it. |
| `OrderedCollection` | Keeps findings in order. `copyFindings` iterates with `do:` and returns a separate collection. |
| `Dictionary` | Groups findings by category and holds the resulting count and first finding. The entry method builds the report with `keysAndValuesDo:`. |

In the editor, compare `addFinding:`, which changes the receiver, with `copyFindings`, which returns a new collection. The accepted result is the report returned by the entry method. Try changing the sample findings in `run`, staging the method, and rerunning it. The count and first finding come directly from your changes.

### Try it in the Workbench

The local demo collects release-review findings, copies them using a block,
and builds a report Dictionary.

1. Choose **Stage ReviewNotes example**.
2. In **Run Status**, select **ReviewNotes run**, then click **Run**.
3. In **Inspector**, look for the `release` count of `2` and the
   `firstFinding` text, “Check the backup procedure.”
4. Choose **Finish run**, then **Accept verified result**. Use **Save Project**
   to keep it. Reopen the project and find the result under **Executions**.

The [Workbench guide](workbench.md) explains how staging, acceptance, and saving fit together.

## OpenAI ReviewNotes

The design keeps the completion call in one superclass. Each subclass owns the request it makes and how it interprets the reply. Read the inherited `summarize:` first, then compare the subclass methods.

| Class | Responsibility |
| --- | --- |
| `ModelReviewNotes` | Defines `summarize:` using `Model complete:`. Its entry point asks for a short plain-text summary. |
| `ModelFollowUpReviewNotes` | Inherits `summarize:` and asks for a follow-up checklist with explicitly named owners. |
| `ModelRiskReviewNotes` | Inherits `summarize:`, requests JSON, and constructs the report that appears in Inspector. |
| `Model` and `JSONDocument` | The model returns text. The JSON document lets the risk-review class navigate the structured reply and extract fields. |

The risk report is an example of a useful boundary. The model proposes findings, and Smalltalk assembles the Dictionary and counts the risks. Compare Run Output, which shows the incoming reply as it streams, with the structured value in Inspector.

### Try it in the Workbench

The model-backed demo uses one inherited completion method for three tasks.
It shows the difference between displaying a model reply and processing it
as structured data.

1. Configure a model as described in [Summarize review notes with OpenAI](ai.md#models).
2. Choose **Stage OpenAI ReviewNotes example**.
3. In **Run Status**, try **ModelReviewNotes run** for a short summary,
   **ModelFollowUpReviewNotes run** for a checklist, or **ModelRiskReviewNotes run**
   for risks and mitigations. Finish each run before starting the next.
4. Watch **Run Output** during a completion. After the risk review, inspect
   the result Dictionary for the risks, mitigations, and count. **Transcript**
   shows progress messages from the Smalltalk code.

Keep **Evaluations** open while the model works. It follows the current run's phase and shows the selected model and the completion records as they become available. **Run Output** shows the text stream. The wording and number of findings can vary with the model's reply.

## Markdown review

The example separates **document structure** from **editorial judgment**. The structure can be prepared once, while an editorial policy can change independently. The bundled Run Status reviewer reads the same fixed source directly, so you can vary the policy without running the preprocessor again.

| Class | Responsibility |
| --- | --- |
| `Markdown` | Abstract superclass shared by the five demo classes. |
| `MarkdownReader` | Supplies the fixed Markdown source through `asString`. |
| `MarkdownPreprocessor` | Uses the reader, a `Prompt`, and the `MarkdownStructure` Brief to ask the model for a heading tree. It maps the JSON reply into a `MarkdownDocument`. |
| `MarkdownDocument` | Holds the original source and top-level `MarkdownSection` objects. It uses those sections to build a table of contents. |
| `MarkdownSection` | Holds a section number, title, and child sections. It visits its children recursively when building the table of contents. |
| `MarkdownReviewer` | Sends the source text with `EditorialPolicy`. Its `review` method can also read a supplied document through `Prompt documentJSON`. |

For a clear comparison, add a specific rule to the policy, such as asking the reviewer to flag headings written as questions. Check both the output and the Brief revision recorded in Evaluations. The latter shows exactly which policy was used even if the model's wording varies.

### Try it in the Workbench

The preprocessor turns a Markdown document into a structure the program can
inspect. The reviewer applies a separately versioned editorial policy.

1. Configure a model using the [AI guide](ai.md#models). Choose **Stage Markdown review example**. **Project** now shows the five class definitions. **Briefs** shows `MarkdownStructure` and `EditorialPolicy`.
2. Run **MarkdownPreprocessor run**. Open **Evaluations** while the model works. After completion, look for `MarkdownStructure` in the completion records, the generated table of contents in **Transcript**, and the serialized document in **Inspector**. Choose **Finish run**.
3. Run **MarkdownReviewer run**. The fixture contains the sentence “Use the blacklist to restrict inbound traffic.” The original policy asks the model to replace `blacklist` with `blocklist`. Watch **Run Output** for that recommendation. In **Evaluations**, look for `EditorialPolicy` and its revision. Finish the run.
4. In **Briefs**, select **EditorialPolicy**, then **Edit Brief**. Replace the text with the following and click **Stage Brief revision** in the Editor.

   ```text
   Replace "blacklist" with "denylist". Keep the direction "inbound"
   in the replacement sentence. Return the original sentence and the
   recommended replacement as two separate lines.
   ```

5. Run **MarkdownReviewer run** again. The same source should now produce a recommendation containing `denylist` and `inbound`. Compare **Run Output** and check that **Evaluations** records the newly staged policy revision. Use **Project Manager → Save** if you want to keep it. The preprocessor and its Brief are independent of this change.

If you also want to see learning, select **MarkdownStructure**, enable **Learn**, and run the preprocessor again. Choose **Finish run** and watch the learning status in **Run Status** or **Evaluations**. A new revision appears only if learning proposes a change. Inspect it in **Briefs** before saving.


## Traffic Signal

The modal is intended for quick internal mini applications in the Workbench. A visible, interactive test is a typical use. Here the traffic-light sequence gives you a small, repeatable way to check callback dispatch, state changes, and visual feedback.

| Class | Responsibility |
| --- | --- |
| `TrafficSignalGame` | Creates the panel in `run` and owns the round and expected answer in local variables captured by a shared block. |
| `UIPanel` | Arranges the controls in a six-column, four-row grid. Returning it opens the Workbench modal. |
| `UIButton` | Each of the three buttons passes its answer to the same decision block. |
| `UIIndicator` | Shows the current signal by label and background color. |
| `UITextOutput` and `UIProgressBar` | Display feedback and the number of correct answers. |

A wrong answer changes the feedback but leaves the expected answer and progress untouched. A correct answer advances the game and updates the controls together. Close and reopen the interface to see the round start at zero. The game state lives in the Smalltalk block for that invocation. Project roots are available if a different mini application needs state across launches.

### Try it in the Workbench

This demo uses a modal grid to show how Smalltalk callbacks update controls.

1. Choose **Stage Traffic Signal game**. Run **TrafficSignalGame run** from
   **Run Status**, or open the class's Workspace and choose **Open interface**.
2. Try **Go** while the light is red. The game asks you to try again, and the
   progress bar stays at its current value.
3. Match the colors with **Stop**, **Go**, or **Wait**. Each correct answer
   advances progress. After three correct answers the game reports success.
4. Close the modal with **×** or Escape.

## Numeric tests

This suite shows how to turn important numeric rules into repeatable checks. It also shows how to read a failed result before changing the implementation.

| Class | Responsibility |
| --- | --- |
| `TestCase` | Supplies `setUp`, `tearDown`, `assert:`, `deny:`, and `assert:equals:`. |
| `ExactNumbersTest` | Subclasses `TestCase`. Its three parameterless methods check promotion, floor division, and half-even rounding through ordinary Smalltalk messages. |
| `Integer` and `LargeInteger` | Supply exact whole-number arithmetic. A result beyond the signed 64-bit range promotes automatically. Floor division of a negative value rounds toward negative infinity. |
| `Decimal` | Supplies exact decimal arithmetic and explicit rounding. At scale zero, half-even rounds `2.5` to `2`. |

The runner creates a new fixture for each test, runs its setup and cleanup, and rolls back changes to staged project state. The results describe technical checks on the Smalltalk program.

### Try it in the Workbench

1. Choose **Stage numeric tests**.
2. In **Run Status → Technical tests**, select **ExactNumbersTest** and click
   **Run tests**. **Evaluations** should show three passing tests.
3. In the **Classes** browser, select `ExactNumbersTest` and add the two
   methods below to its `tests` protocol. Stage the class and run its suite
   again. You should see three passes, one assertion failure, and one runtime
   error.

```smalltalk
testUnexpectedRounding
    | amount |
    amount := Decimal fromString: '2.5'.
    self assert: (amount roundToScale: 0 rounding: #halfEven) asString equals: '3'
```

```smalltalk
testDivisionByZeroExample
    (Decimal fromInteger: 1) divideBy: 0 scale: 2 rounding: #halfEven
```

Select either result in **Evaluations** to open its source. The first
calculation succeeds but the assertion expects the wrong value. The second
calculation raises a division-by-zero error. To return to a passing run,
select the original tests individually or remove the two demonstration
methods and stage the class again.

See [Technical tests](unit-testing.md) for fixtures and
test isolation.

| Result | What happened | What to inspect |
| --- | --- | --- |
| **Passed** | The method and its fixture completed without an assertion failure or runtime error. | Check that your assertions cover the behavior you intended to exercise. |
| **Failed** | The calculation completed, but `assert:equals:` found that actual and expected values differed. | In the example, the expected value should be `'2'` under half-even rounding. |
| **Error** | An operation raised an error before the test could finish. Fixture code can also raise an error. | In the example, inspect the zero divisor and the phase and source location reported in Evaluations. |

The suite continues with the remaining tests after a failure or error.


## Daily Plan

Daily Plan demonstrates how Smalltalk can combine data from two external MCP
tools into an agenda. The bundled reference server serves fixed sample data on
any supported platform, including macOS. It does not read Apple Calendar or
Notes. To use a real calendar or notes service, configure its MCP endpoint and
adapt the Smalltalk methods to the service's tool names, arguments, and response
structure. See [MCP connections](ai.md#mcp-connections) for supported transports
and authentication.

Start the read-only reference server in a separate terminal from the repository:

```sh
go run ./cmd/mcp-planning-fixture
```

1. In an open project, choose **Demos → Stage Daily Plan example**. Use
   `2026-12-11`, the date with fixture data.
2. The demo stages `Planning` with `http://127.0.0.1:8091/mcp` if that
   connection is missing. It uses the project's existing `Planning` connection
   when one is already configured.
3. Under **AI → MCP**, use **Test Connection** to check the endpoint and
   **Inspect Tools** to see `calendar_list` and `notes_search`.
4. In **Run → Run Status**, select **DailyPlan run** and click **Run**. Open
   **Run Output** to see the Markdown agenda.

The example calls both tools from Smalltalk, keeps meetings on the selected
date and open notes tagged `work` for that date, and orders them by start and
due time. The fixture yields Team sync at 09:00 and Review release at 13:00,
followed by Check deployment logs at 10:30 and Draft release notes at 16:00
in the Tasks section. Other dates have empty sections. Use
**Project Manager → Save** to keep the staged example and connection definition.
