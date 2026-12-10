# Unit testing Smalltalk code

Use the SUnit-style runner for repeatable technical checks on Smalltalk
behavior. A test can check arithmetic, collection contents, or an object
state change. The normal Run Status verification workflow handles
application runs and acceptance of their results.

## Write a test

Create a subclass of `TestCase`. Add a parameterless method whose name
starts with `test`, then stage the class.

```smalltalk
testDecimalRounding
    | amount |
    amount := Decimal fromString: '2.5'.
    self assert: (amount roundToScale: 0 rounding: #halfEven) asString equals: '2'
```

Use `assert:` for an expected true value, `deny:` for an expected false
value, and `assert:equals:` to compare actual and expected values. Add
`setUp` to initialize test instance variables and `tearDown` for cleanup.

## Run tests and read the results

In **Run Status → Technical tests**, select one method, one test class,
or **All tests** and click **Run tests**. The runner uses staged revisions.
Each test receives a fresh instance, runs setup and cleanup, and rolls
back its changes to the open project's state. Technical tests have no
model or file access.

| Result | Meaning |
| --- | --- |
| **Passed** | The test and its fixture completed without a failure or error. |
| **Failed** | An assertion did not hold. Check the expected value and the behavior under test. |
| **Error** | The runtime raised an error during loading, setup, the test method, or cleanup. Read the reported phase and diagnostic. |

**Evaluations** lists the results. Select a failure or error to open its
source. The [numeric demo](demos.md#numeric-tests) shows one passing suite
and how to add both an assertion failure and a division-by-zero error.
