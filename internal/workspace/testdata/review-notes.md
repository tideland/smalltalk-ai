# ReviewNotes by hand

Create ReviewNotes under Object with instance variables `title findings`. Stage each method separately. Initialize explicitly after allocation.

### Initialization

```smalltalk
initialize
    title := 'Untitled review'.
    findings := OrderedCollection new.
    ^ self
```

### Read the title

```smalltalk
title
    ^ title
```

### Change the title

```smalltalk
title: aString
    title := aString.
    ^ self
```

### Add a finding

```smalltalk
addFinding: aString
    findings add: aString.
    ^ self
```

### Read by index

```smalltalk
findingAt: anIndex
    ^ findings at: anIndex
```

### Count findings

```smalltalk
findingCount
    ^ findings size
```

### Try the initialized object in Workspace

```smalltalk
ReviewNotes new initialize title
```

### Copy with a block

```smalltalk
copyFindings
    | copy |
    copy := OrderedCollection new.
    findings do: [:finding |
        copy add: finding
    ].
    ^ copy
```

### Build a report in Workspace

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
