# Review checklist

Edit this list to match your team's merge request rules. The reviewer follows it over its own taste.

- [ ] The diff does what the task asks, and nothing else: no unrelated changes, renames or formatting.
- [ ] New and changed behaviour is covered by tests that would fail without the change.
- [ ] No existing tests are disabled, skipped or deleted without a stated reason.
- [ ] Errors are handled: no empty catch blocks, no swallowed errors, no ignored return values.
- [ ] No secrets, tokens, passwords or personal data in code, tests or logs.
- [ ] No debug output, commented-out code or TODOs without a ticket.
- [ ] Names say what things are; a reader does not need a comment to understand them.
- [ ] The code follows the project's existing style, structure and libraries.
- [ ] Public behaviour changes are reflected in docs or specs.
