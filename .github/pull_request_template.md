<!--
Thanks for opening a pull request.

Before you submit, confirm:
  - You read CONTRIBUTING.md and your change fits within the SDK's scope.
  - You opened this PR from a topic branch on YOUR fork
    (not directly on `main`).
  - The change is single-purpose. Split unrelated edits into separate PRs.

If you have not opened an issue yet for non-trivial changes, please
do so first — a 5-minute design conversation up front saves a 5-day
implementation that gets rejected.
-->

## Summary

<!-- One or two sentences: what changed and why. -->

## Type of change

- [ ] Bug fix (non-breaking)
- [ ] New feature (non-breaking)
- [ ] Breaking change (renames, removed/changed exported names, behaviour change visible to SDK consumers)
- [ ] Documentation only
- [ ] CI / repository hygiene

## Related issues

<!-- e.g. "fixes #123", "refs #456". Use "fixes" only when this PR fully resolves the issue. -->

## What I tested

<!-- Local commands run, manual checks performed, hardware/printer combinations
     covered if pen-recognition behaviour is affected. -->

```
go build ./... && go vet ./... && go test ./... && gofmt -l .
```

- [ ] Output of the above is clean on my machine
- [ ] New code paths have unit tests, or the PR description explains why a test isn't reasonable

## Cross-platform parity

- [ ] No `runtime.GOOS` branches added outside `pattern/neolab` (or, if added, justified in the PR description)
- [ ] Builds on linux/amd64, linux/arm64, darwin/arm64, windows/amd64 (CI cross-build job will catch this; tick after CI passes)

## Public API impact

<!-- Required if any exported name in ncode/, pattern/, pattern/kernels/,
     pattern/neolab/, pattern/stub/, or pdf/ was added, removed, or
     changed. Otherwise leave blank. -->

- Added:
- Removed:
- Signature-changed:

## Licence acknowledgement

- [ ] I understand that my contribution is released under Apache-2.0 (see [`LICENSE`](../LICENSE))
- [ ] I am aware that binaries built from this SDK incur an AGPL-3.0 transitive obligation via `go-fitz`/MuPDF, and my change does not silently introduce additional licence-incompatible dependencies

## Notes for the reviewer

<!-- Anything else worth knowing: known limitations, follow-up work, open
     questions, screenshots if UI/diagnostic output changed, etc. -->
