# Getting started with Smalltalk AI

Create a project and build a query class that stores a title and an ordered
collection of findings. You can run the example locally without a model provider
or credentials. To load the completed class and the workspace from section 4,
choose **Create ReviewNotes example** in **Settings → Demo** after creating a project.

## 1. Create a project

From the repository root, start the IDE:

```sh
go run ./cmd/ide --web --projects . --port 8080
```

Open the full URL printed in the terminal, including the part after `#`.
Choose **Project → New Project…**, enter `review-notes.db`, and click **Create**.
The database is created in the directory passed to `--projects`.

## 2. Create the query class

In **Browser → Classes**, click **New**. Name the class `ReviewNotes` and leave
its superclass as `Object`. Open **Class Properties** and enter
`title, findings` under **Instance variables**. Set these before the first
stage. Each instance has its own slots, and the class's methods access them by
name.

To add a method, select a protocol, click **New** beside **Methods**, and enter
the method's first line as the header. Then replace the generated source in the
**Editor** with the corresponding complete method below. Add each method
separately.

### Initialize an instance

Create and select the protocol `initialization`. Add `initialize`:

```smalltalk
initialize
    title := 'Untitled review'.
    findings := OrderedCollection new.
    ^ self
```

Call `ReviewNotes new initialize` to create and initialize an instance.
`new` allocates the object. You send `initialize` explicitly, and it returns
the initialized object.

### Read and change values

Create and select the protocol `accessing`. Add these methods one at a time:

```smalltalk
title
    ^ title
```

```smalltalk
title: aString
    title := aString.
    ^ self
```

```smalltalk
addFinding: aString
    findings add: aString.
    ^ self
```

```smalltalk
findingAt: anIndex
    ^ findings at: anIndex
```

```smalltalk
findingCount
    ^ findings size
```

`:=` assigns a value and `^` returns one. Ordered collections start at
index 1. The accessor methods expose individual findings and the count.

## 3. Stage and run the query

Click **Stage class changes** in the Editor. Then open **Workspace** and enter:

```smalltalk
| review result |
review := ReviewNotes new initialize.
review title: 'Release review'.
review addFinding: 'Check the backup procedure'.
review addFinding: 'Document the rollback procedure'.
result := Dictionary new.
result at: 'title' put: review title.
result at: 'firstFinding' put: (review findingAt: 1).
result at: 'findingCount' put: review findingCount.
result
```

Click **Stage workspace expression**, then **Run staged workspace**. The
Workspace returns the value of its last expression. In **Inspector**, the
dictionary should contain the title `Release review`, the first finding
`Check the backup procedure`, and a finding count of `2`.

In **Settings → Run Status**, click **Finish run**, then use **Project → Save Project** to keep the staged source.
To keep the result too, use **Accept verified result** in **Run Status** with a
root name such as `releaseReview`, then save again.

## 4. Iterate over the collection with a closure

Add `copyFindings` in the `accessing` protocol and click **Stage class changes**.

```smalltalk
copyFindings
    | copy |
    copy := OrderedCollection new.
    findings do: [:finding |
        copy add: finding
    ].
    ^ copy
```

`do:` invokes the block once per finding in collection order. The block
receives each finding as its argument and captures the temporary `copy`.
The method returns the separate ordered collection.

In **Workspace**, enter the following expression. Click **Stage workspace
expression**, then **Run staged workspace**.

```smalltalk
| review byCategory report |
review := ReviewNotes new initialize.
review addFinding: 'Check the backup procedure'.
review addFinding: 'Document the rollback procedure'.
byCategory := Dictionary new.
byCategory at: 'release' put: review copyFindings.
report := Dictionary new.
byCategory keysAndValuesDo: [:category :entries |
    report at: category put: entries size
].
report at: 'firstFinding' put: (review copyFindings at: 1).
report
```

The Inspector shows `release` with the value `2` and `firstFinding` with the
value `Check the backup procedure`. `keysAndValuesDo:` supplies the key and
value separately; Dictionary traversal order is unspecified. Click **Finish
run** before accepting the result or saving the project.

## 5. Summarize review notes with OpenAI

Set `OPENAI_API_KEY` and `OPENAI_MODEL` in the environment of the IDE process
before launching it. Use a model identifier available to your API account that
supports the Responses API. Keep the key in host configuration. The project
stores the source and, after acceptance and saving, the output and provenance.

In an open project, choose **Settings → Demo → Create OpenAI ReviewNotes
example**. The bundled `ModelReviewNotes` class has a `summarize:` method:

```smalltalk
summarize: prompt
    ^ Model complete: prompt
```

The staged workspace supplies sample release notes:

```smalltalk
ModelReviewNotes new summarize: 'Summarize these release review notes in two short bullets:
Check the backup procedure.
Document the rollback procedure.'
```

The demo also stages two subclasses and uses one shared OpenAI agent. Open **Project → Project View** and select a query in the **Queries** list.

| Query | Class | Result requested |
| --- | --- | --- |
| `review-notes-model` | `ModelReviewNotes` | Two-bullet summary of release notes |
| `review-notes-model-risks` | `ModelRiskReviewNotes` | A Dictionary with risks, mitigations, and a risk count |
| `review-notes-model-follow-ups` | `ModelFollowUpReviewNotes` | Follow-up checklist with explicitly named owners |

The two subclasses call the inherited `summarize:` method via `self`.
You can start with either subclass. The Workbench activates the latest staged
source superclass revisions and identifies them in the execution trace.

The risk-review query's latest revision requests a JSON reply, opens it with
`JSON decode:`, and selects the risks with `jsonDocumentAt:`. It collects
mitigations through `at:keysAndValuesDo:` and returns a report Dictionary in
**Inspector**. **Transcript** shows when the request starts and how many risks
were found. Use **Create OpenAI ReviewNotes example** again in an existing
project to stage revision 3.


**Settings → Provider and Model** lists OpenAI above the configured host
model. If model execution is unavailable, the model list is empty. The view
reads the host configuration locally.

Choose **Settings → Run Status → Run with OpenAI…** or **Run staged workspace**
and confirm that the explicit prompt will go to OpenAI. Stage any edits first.
The run uses the exact staged query and agent revisions. **Cancel run** stops an
active run. On success, check the text in **Inspector** and the verdict in
**Evaluations**. In **Run Status**, click **Finish run**, enter a **Saved result
name**, and click **Accept verified result**. Use **Project → Save Project** to
make the accepted result and provenance durable.

After reopening, select the saved result in the Project view’s **Executions** list to see its outcome, exact agent and query references, provider,
and requested model in **Evaluations**. You can also enter its name in
**Run Status** and choose **Inspect accepted result** or **Inspect result
provenance**.

The model execution has a 45-second deadline and allows one nonstreaming
request per run. It accepts a nonblank String prompt up to 16 KiB, requests up
to 1,024 output tokens with provider response storage disabled, and bounds the
response body to 256 KiB and returned text to 32 KiB.
