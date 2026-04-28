---
name: Feature request
about: Suggest a new capability or a change to an existing one
title: "[feature] "
labels: enhancement
assignees: ''
---

<!--
Before opening:
  - Skim CONTRIBUTING.md "Scope" — features that fall outside scope
    will be closed without action. Linux/Mono support and dilation
    kernels / PDF-pipeline polish are in; reimplementing NeoLAB's
    proprietary algorithm or building application-level features
    is out.
  - Describe the use case BEFORE the proposed API. We want to
    understand the problem before agreeing on the shape of the fix.
-->

## Use case

<!-- What you are trying to do with the SDK that isn't currently
     possible (or is awkward). Concrete example preferred. -->

## Why the current API doesn't work

<!-- Which existing types / functions you tried, and where they fall
     short. -->

## Proposed change

<!-- Sketch the API or behavioural change. A small Go snippet of
     "what calling code would look like" is more useful than prose. -->

```go
// Hypothetical calling-code shape after the change.
```

## Alternatives considered

<!-- Workarounds you've used, similar features in other SDKs, etc. -->

## Compatibility impact

- [ ] No public API change
- [ ] Adds new exported names (non-breaking)
- [ ] Renames or removes existing exported names (breaking)
- [ ] Adds a new dependency (please justify)

## Anything else

<!-- Printer/kernel context if pen-recognition is involved. -->
