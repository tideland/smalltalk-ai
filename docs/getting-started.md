# Getting started

Start the installed IDE binary. This example assumes it is available as
`stai` on your PATH.

```sh
stai --web --data-dir ./smalltalk-data
```

Open the full **Workspace** URL printed in the terminal. The IDE creates
`projects/` and `briefs/` under the data directory.

1. Open **Project Manager**, enter `HelloWorld.db`, and choose **Create**.
2. Open **Classes**. Click **New** beside the class tree and create
   `HelloWorld` with superclass `Object`. Under **Protocols**, click **New**
   and name the protocol `examples`.
3. Under **Methods**, click **New**, enter the method header `helloWorld`,
   and replace the template in **Editor** with:

   ```smalltalk
   helloWorld
       ^ 'Hello, world!'
   ```

4. Add a second method with the header `run`:

   ```smalltalk
   run
       | greeting |
       greeting := self helloWorld.
       Transcript show: greeting.
       Transcript cr.
       ^ greeting
   ```

5. Click **Stage class changes**. Switch to **Run** mode, select **HelloWorld run**
   and click **Run**. Open the **Transcript** tab to see `Hello, world!`.
6. Click **Finish run**, then **Project Manager → Save** to keep the project.

Continue with the [Workbench guide](workbench.md) or try the [DemoBank walkthrough](demos.md).
