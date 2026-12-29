# QA robot

Builds the native desktop app, opens its real window and uses it as a person
would: creates an account, changes the theme, opens the settings, signs out and
signs in again, then converts an image, merges and rotates PDFs, validates data,
uses the hash, diff, password, CPF and LLM cost screens and reads the history. It finds each control by the
name a screen reader gets, so a control without a name fails the run.

The files it converts are written by `fixtures.go`. The PDF runs need `qpdf`;
without it they only check that the screen says the engine is missing.

```sh
go run ./rpa
go run ./rpa -out some/folder
```

Each run leaves screenshots and the app log in `rpa/logs/<date>/`, which git
ignores. **Look at the screenshots**: the robot checks that a control exists and
works, not that it looks right.

The app runs on a temporary data directory that is deleted at the end, and keeps
its secrets in memory. The `rpa` build tag adds the automation plugin; no other
build has it.

To add a check, add a scenario to `scenarios.go`. They run in order on the same
window, and each one starts where the last one ended.
