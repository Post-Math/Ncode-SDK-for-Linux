---
name: Bug report
about: Something the SDK does is wrong or surprises you
title: "[bug] "
labels: bug
assignees: ''
---

<!--
Before opening:
  - Search existing issues to avoid duplicates.
  - Confirm the bug reproduces against the latest tagged release (or main).
  - Do NOT report security issues here — see SECURITY.md.
-->

## What happened

<!-- One or two sentences. -->

## Expected behaviour

<!-- What the SDK should have done instead. -->

## Reproduction

```go
// Smallest Go snippet that exhibits the bug. Prefer something that
// runs against pattern/stub so a reviewer can reproduce without
// NeoLAB credentials.
```

If the bug needs a real input PDF or NeoLAB-side state to reproduce,
describe how a reviewer can synthesise an equivalent input.

## Environment

- SDK version / commit:
- Go version (`go version`):
- OS / arch:
- For pen-recognition or print-quality bugs (in addition to the above):
  - Printer model:
  - Driver / RIP:
  - DPI used:
  - Kernel used (`Tri3` alternating, `Tri4`, `Diamond4`, `isBold`, custom):
  - NeoLABNcodeSDK.dll version (if relevant):

## Logs / output

<!-- Stack traces, stderr from ncode-cli, slog output, etc. Wrap in
     triple backticks. Trim irrelevant lines. -->

```
```

## Anything else

<!-- Workarounds you tried, related issues, hypotheses about cause. -->
