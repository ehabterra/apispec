# Contributing to APISpec

**APISpec** analyzes your Go code and automatically generates OpenAPI 3.1 specifications (YAML or JSON). It detects routes for popular frameworks (Gin, Echo, Chi, Fiber, Gorilla Mux, httprouter, `net/http`), follows call graphs to final handlers, and infers request/response types from real code.

Thank you for your interest in contributing to APISpec! Your contributions, feedback, and help are greatly appreciated.

## Getting Started

### Prerequisites

- Go 1.26+
- Git
- Basic understanding of Go AST and OpenAPI 3.1 specification (helpful but not required)

### Development Setup

1. **Fork and clone the repository**

   ```bash
   git clone https://github.com/your-username/apispec.git
   cd apispec
   ```

2. **Install dependencies**

   ```bash
   make deps
   ```

3. **Build the project**

   ```bash
   make build
   ```

4. **Run tests**

   ```bash
   make test
   ```

### Project layout

```text
apispec/
├── cmd/
│   ├── apispec/       # CLI generator
│   ├── apispecui/     # Browser UI + spec preview
│   └── apidiag/       # Paginated call-graph server
├── generator/         # High-level generator interface
├── internal/
│   ├── core/          # Framework detection & shared logic
│   ├── diagserver/    # Shared call-graph HTTP server (used by apidiag + apispecui)
│   ├── engine/        # Processing engine
│   ├── metadata/      # AST analysis & metadata extraction
│   └── spec/          # OpenAPI generation & mapping
├── pkg/patterns/      # Public pattern helpers
├── spec/              # Public spec package (configs, types)
├── testdata/          # Example projects used in tests
├── scripts/           # Build & utility scripts
└── docs/              # Long-form documentation
```

The binaries (`apispec`, `apispecui`, `apidiag`) are gitignored build artifacts.
After switching branches, rebuild *and restart* a running `apispecui` — it keeps
the code it started with, and a browser refresh will not pick up a new build.

## Before Making Changes

Before writing a feature or fixing an issue, please:

1. **Check existing issues** on GitHub to see if your idea or bug is already being discussed
2. **Check the issue is free**: an issue with an assignee, or with an open pull request linked to it, is already taken (see [Claiming an issue](#claiming-an-issue))
3. **Comment `/take` on the issue** to claim it, or comment to ask questions first
4. **Create a new issue** to discuss your proposal if it doesn't exist yet - I'd love to hear your ideas!
5. **Wait for feedback** before starting implementation (if possible) to avoid duplicate work

This helps us work together effectively and ensures contributions align with the project's direction.

### Claiming an issue

One person works on an issue at a time, so nobody spends an evening on a fix
that someone else has already opened.

- **Unassigned issues are free to pick up.** If an issue has an assignee, or a
  comment saying it is being worked on in an open pull request, it is taken.
  Please don't open a competing pull request for it; ask on the issue instead.
- **Say you're taking it.** Comment `/take` on the issue and a bot assigns it
  to you. Comment `/release` to give it back if you can't continue. Closing one
  of your pull requests doesn't release a `/take` claim. How long a claim lasts
  is under [How long a claim lasts](#how-long-a-claim-lasts).
- **Opening a pull request claims it too.** Link the issue with a closing
  keyword in the pull request description, such as `Fixes #123`. A bot assigns
  the issue to the author of the first open pull request that links it, usually
  within a few minutes. If nothing happens, comment `/take` on the issue. If
  GitHub won't let the bot assign you (it only assigns people who have commented
  on the issue or have access to the repository), it leaves a comment on the
  issue recording your claim instead, which counts the same. Draft pull requests
  count. A plain mention such as `see #123` does not claim anything.
- **Closing releases it.** If the pull request is closed without being merged,
  the bot removes the assignment and notes on the issue that it is free again.
  If you can't finish, comment `/release` on the issue (or just say so). A
  maintainer can also release a claim by unassigning you; the bot won't put the
  assignment back, so ask on the issue if you want it again.
- **Already assigned?** If you open a pull request for an issue someone else
  holds, the bot says so on your pull request and a maintainer will look at how
  the two pieces of work fit together. If two pull requests claim the same issue
  at the same moment, the earlier claim stands and the bot withdraws the other. Occasionally two pull requests for the
  same issue both arrive; the maintainers then merge the one that fits the
  codebase best and explain why on the other.

### How long a claim lasts

A claimed issue is closed to everyone else, so a claim has a time limit. A
maintainer always reminds you first, in a comment, and nothing is released
without that reminder.

| Situation | Reminder | Released |
|-----------|----------|----------|
| No pull request and no update from you | after 7 days | 3 days later |
| Updates from you, but no pull request yet | after 21 days | 30 days after you claimed it |
| Your pull request is waiting for you | after 14 days | 7 days later |
| Your pull request is waiting for a maintainer | never | never |

**Urgent issues, labelled `P0`, have shorter limits**, because they hold up the
next version or give many users wrong output:

| Situation (`P0`) | Reminder | Released |
|------------------|----------|----------|
| No pull request and no update from you | after 2 days | 1 day later |
| Updates from you, but no pull request yet | after 5 days | 7 days after you claimed it |
| Your pull request is waiting for you | after 3 days | 2 days later |

If a claimed issue becomes `P0` later, the shorter limits count from the day it
gets the label.

- **An update** is any comment of yours on the issue or its pull request that
  says where you are, or a new commit on the pull request. One sentence is
  enough.
- **A draft pull request counts as a pull request.** Opening one early is the
  easiest way to keep your claim.
- **Your pull request is waiting for you** when a maintainer asked for a change
  or a question is open, when a check fails because of your change, or when it
  conflicts with `main`. If you answered and nothing is left for you to do, it
  is waiting for a maintainer and the clock stops.
- **After a release** the issue is free for anyone, including you: `/take`
  claims it again if nobody else has. An open pull request for it is closed at
  the same time, because an open one keeps the issue claimed. To go on with it,
  comment `/take` first, then reopen it. If someone else continues from your
  commits, you keep the credit for them.
- A release says nothing about you or your work. It only lets somebody else try.

#### Asking for more time

Comment on the issue before the limit, or in reply to the reminder, and say
until when, for example:

> I need more time, until 15 January.

- **You don't have to give a reason.** Holidays, exams, work or a harder problem
  than expected are all fine.
- **Up to 14 more days is yours as soon as you ask**, once per claim. No one has
  to approve it.
- **For longer, or a second time,** a maintainer answers on the issue. Until
  then the issue stays yours.
- **For a `P0` issue** a maintainer has to agree first, and may suggest that
  somebody helps you or takes over.
- **Missed the limit?** Ask on the issue anyway. If nobody else has started, you
  get it back.

These limits apply from 26 December 2026. For an issue claimed before that, they
count from that day.

#### When a maintainer offers to finish your work

Your work is yours to finish, and it can go into a later release. A maintainer
does the last steps only when one of these is true:

- you agreed to it;
- the time limit above has passed;
- it is urgent, such as a `P0` issue or something that holds up a release.

We ask you first, and saying "I'll do it" is always fine. For an urgent issue we
may not be able to wait long for the answer. For small things, such as a
conflict or a changelog line, you may get a ready patch to apply instead.

If we finish it, your commits stay under your name, you get the credit in the
changelog, and the pull request says what we added.

## Making Changes

### Workflow

1. **Create a feature branch**
   ```bash
   git checkout -b feature/your-feature-name
   # or
   git checkout -b fix/issue-description
   ```

2. **Make your changes**
   - Write clean, well-documented code
   - Follow Go coding standards
   - Add tests when possible

3. **Run tests and linting**
   ```bash
   make test          # Run all tests
   make coverage      # Check test coverage
   make lint          # Run linting checks
   make fmt           # Format code
   ```

4. **Commit your changes**
   ```bash
   git commit -m "Add: brief description of your changes"
   ```

5. **Push and create a Pull Request**
   ```bash
   git push origin feature/your-feature-name
   ```

## Code Standards

- **Write tests when possible**: Tests are helpful, but don't worry if you're not sure how to test something - we can figure it out together
- **Follow Go conventions**: Use `gofmt`, `go vet`, and follow standard Go style
- **Document public APIs**: Add comments for exported functions and types
- **Keep it simple**: Write clear, readable code
- **Don't worry about perfection**: If something isn't quite right, we can iterate on it together. Please add a TODO comment for incomplete parts so we can address them later.

## Testing

- Run tests: `make test` — this is what CI runs and the source of truth
- Check coverage: `make coverage`
- Run specific tests: `go test ./internal/spec -v -run "Test.*Comprehensive"`
- Add test cases in `testdata/` for framework-specific features
- Refresh the coverage badge if coverage moves: `make update-badge`

### Routes the gin fixtures serve

`generator/testdata/gin_runtime_routes.txt` lists what each gin fixture really
serves, as gin prints it. `go test ./generator` fails when a fixture's spec lacks
one of those routes, or when a gin fixture was added or changed since its lines
were saved; CI only reads the file and runs no fixture. After adding or changing
a gin fixture, refresh its lines and commit them:

```bash
scripts/runtime-routes.py <fixture>   # no argument: all of them
```

The script runs each fixture from a copy, without network access (macOS
`sandbox-exec`, which also limits writes to a temporary directory, or Linux
`unshare`); add `--download` if modules are missing. On Windows, or without a
sandbox, say so in your pull request and a maintainer will refresh the file. A route that is rightly or knowingly not
documented goes in `knownRouteGaps` (`generator/runtime_routes_gaps_test.go`)
with its issue and reason. The test says when to remove it.

### Required: compare the fixtures before you submit

`make test` proves the pipeline still *works*. It does not prove the output did
not *change*: the fixture tests in `generator/` are deliberately structural —
expected routes present, no dangling `$ref`s, no unresolved placeholders — so
that schema evolution doesn't churn them. Everything between "it still runs" and
"it produces the same document" is caught by `scripts/compare-spec.sh`, which
regenerates a spec for every project under `testdata/` and diffs it key by key.

**Run it for any change that can move the output** — anything in `internal/`,
`generator/`, `spec/`, or a framework config. Doc-only and tooling-only changes
can skip it.

There is no committed baseline to compare against: fixture `openapi*.yaml` and
`used-config.yaml` files are gitignored build artifacts. So generate the
baseline from the code *without* your change, then compare:

```bash
# 1. baseline, from a tree without your change (pick an unused version number)
git stash                       # or: git checkout main
scripts/compare-spec.sh -g -v 900

# 2. bring your change back and compare against it
git stash pop                   # or: git checkout your-branch
scripts/compare-spec.sh -v 900
```

Each pass builds `apispec` once; the two together take a few minutes over the
full fixture set. A clean run ends with:

```text
RESULT: no drift across all paths (status sets, keys, and values match).
```

The script exits non-zero and prints the offending keys otherwise. It reports
three kinds of drift, all of which fail:

- **STATUS CHANGES** — an operation gained or lost a response status. This is
  the one that catches a route quietly degrading to `default`.
- **MISSING** — a key in the baseline is absent from the new spec.
- **CHANGED** — a key exists in both with a different value (a `$ref`
  retargeted, a type flipped, a `format` dropped).

Added keys are informational and shown only with `-a`, so a change that only
*adds* passes by default.

Two things worth knowing when you read the output:

- **The MISSING list includes keys that merely MOVED.** A schema that gains a
  wrapper (`$ref` → `allOf: [$ref, …]`) reports every affected `$ref` path as
  missing, and a renamed path reports its whole subtree. Before concluding
  something was lost, count the thing itself — references to the component,
  operations, responses — rather than reading the key diff.
- **A refactor ships with zero drift.** If your change is meant to be
  behaviour-preserving and the comparison is not clean, that is a finding, not
  noise. A deliberate behaviour change is fine — say so in the PR, explain each
  drifted key, and add a fixture that covers the new behaviour.

By default the project set is every project under `testdata/`, plus any paths
listed in `scripts/compare-spec.paths` (gitignored, for running the comparison
against real services you have locally). Paths that don't exist are skipped, so
without that file you get the fixture set.

Useful flags: `-a` to also list added keys, `-k` to keep the generated spec for
inspection, `--bin PATH` to reuse a built binary, and a path argument to limit
the run to one project (`scripts/compare-spec.sh -v 900 testdata/gin`). If you
change the comparator itself, `scripts/compare-spec.sh --self-test` checks its
key semantics.

Finally, make sure the run left nothing behind: `git status` should be clean.
Generated specs and configs under `testdata/` are gitignored, but a binary built
inside a fixture is not — `TestNoCompiledBinariesUnderTestdata` reads git state,
so it passes locally against an unstaged binary and fails only in CI.

## Adding Framework Support

To add support for a new web framework:

1. **Add a registry entry** in `internal/core/frameworks.go` — the single source for detection patterns, dependency analysis and the UI picker
2. **Add the default configuration** in `internal/spec/config_<framework>.go` (each framework lives in its own file alongside `config.go`) and map it in `internal/spec/framework_config.go`
3. **Add a fixture project** under `testdata/<framework>/` and a corresponding test case
4. **Update documentation**: the support matrix in `README.md` and, if the framework needs config, [`docs/CONFIGURATION.md`](docs/CONFIGURATION.md)

Nothing else needs editing: the detector, the dependency analyser and the UI all
project the registry, and `TestFrameworkConfigsCoverRegistry` fails if step 2's
mapping is missed.

Step 2 is the one part that can be deferred. A registry entry with
`HasDefaultConfig: false` (as `fasthttp` has today) is classified during
dependency analysis — so its packages are included in the walk and its imports
are treated as external — but extracts no routes, and the project is analysed
with the `net/http` surface instead. That is a useful half-step, not a
destination: leave a comment on the entry saying so.

If you're unsure about any step, feel free to ask questions or create a draft PR - I'm happy to help!

## Submitting Changes

1. Ensure all tests pass (`make test`)
2. **Compare the fixtures** (`scripts/compare-spec.sh`) and confirm the output
   drift is zero, or explain every drifted key in the PR — see
   [Required: compare the fixtures before you submit](#required-compare-the-fixtures-before-you-submit)
3. Run linting (`make lint`) - if it fails, don't worry, we can fix it together
4. Check `git status` is clean — no generated specs, configs or binaries left behind
5. Update documentation if needed
6. Create a Pull Request with a clear description
7. Link the issue it fixes with a closing keyword (`Fixes #123`), which also claims it — see [Claiming an issue](#claiming-an-issue)

**Note**: PRs don't need to be perfect. If you're stuck or unsure about something, feel free to open a draft PR and ask for help. Collaboration and feedback help us all improve!

## After Your First Pull Request

- **You are credited.** User-visible changes are listed in [CHANGELOG.md](CHANGELOG.md) with your
  name and pull request, your picture goes in the README, and the GitHub release notes list every
  merged pull request.
- **Pick a second one.** [Good first issues](https://github.com/ehabterra/apispec/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22+no%3Aassignee)
  are small and checked. After one of those,
  [any unassigned bug](https://github.com/ehabterra/apispec/issues?q=is%3Aissue+is%3Aopen+label%3Abug+no%3Aassignee)
  without an open pull request is yours to `/take`. Issues close to code you already changed are
  the easiest next step.
- **Try it on your own service.** Run apispec on a Go API you know. If a route is missing or wrong,
  the registration line in an issue is as useful as a fix.
- **Follow along.** **Watch → Custom → Releases** tells you when your change ships. A star keeps the
  project in your list. Neither has any effect on reviews.

## Using AI Tools

You are welcome to use AI assistants, code generators or any other tools while
working on apispec. Whatever tools you use, **you are responsible for what you
submit**, exactly as if you had written every line yourself:

- **Understand your change.** You should be able to explain why each part of
  the diff is there and answer review questions about it in your own words.
- **Verify it yourself.** Run the tests, lint and the fixture comparison
  above, and check any claim in the PR (a benchmark, a drift count, "this
  fixes #N") against what you actually ran. Don't paste output you haven't
  checked.
- **Keep the scope honest.** Remove unrelated edits, generated files and
  leftover experiments before you open the PR.
- **Own the follow-up.** Review comments are addressed to you, not to the
  tool; please read and answer them yourself.

Mentioning that you used a tool is up to you. It doesn't change how a PR is
reviewed: every PR is held to the same standard.

## Questions?

If you have questions, need help, or want to discuss something:

- Open an issue on GitHub
- Comment on existing issues
- Don't hesitate to ask - your questions and contributions help make this project better!

## License

By contributing to APISpec, you agree that your contributions will be licensed under the Apache License 2.0, as stated in the [LICENSE](LICENSE) file.

## Code of Conduct

APISpec is committed to fostering a welcoming and inclusive community. Please read and follow our [Code of Conduct](CODE_OF_CONDUCT.md). All contributors are expected to uphold a respectful and collaborative environment.

## A Note from the Maintainer

I'm relatively new to open-source contribution, and I value your help and collaboration. If you notice something that could be improved, have suggestions, or want to help in any way, please reach out. Your contributions, feedback, and expertise are what make this project better for everyone.

Thank you for contributing! 🎉
