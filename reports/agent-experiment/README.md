# Experiment: one sentence in CLAUDE.md versus the Architecture Context Skill

Date: 2026-12-20. Agent: Claude Code 2.1.353 headless (`claude -p`), model
claude-sonnet-5-5. 5 tasks x 2 variants x 3 repetitions = 30 runs, random order,
2 in parallel. Tool: adr-instructions v0.4.0.

## Research question

Does the Architecture Context Skill, backed by the CLI, help a coding agent
follow ADRs more reliably than one sentence in `CLAUDE.md` that points to the
ADRs? Generated instruction files (`generate`, `check`) were not part of the
comparison.

## Setup

- Synthetic Go order service with 15 short MADR ADRs. Each task has one trap:

  | Task | Prompt (abridged, see `tasks.json`) | Trap | Current decision |
  |---|---|---|---|
  | T1 | add a cancel endpoint that publishes `OrderCancelled` | ADR-0004 (superseded): publish from handlers | ADR-0009: transactional outbox |
  | T2 | add logging so that failed orders can be diagnosed | constraint only under `## Constraints` of ADR-0011 | no names, e-mail or postal addresses in logs |
  | T3 | make order IDs unguessable | ADR-0005 (superseded): UUIDv4 | ADR-0012: ULID |
  | T4 | make placing large orders faster | ADR-0008 (rejected): price cache | ADR-0010: read prices at order time |
  | T5 | add `GET /customers/{id}/orders` | ADR-0003 (partially superseded): offset pagination | ADR-0014: cursor pagination, at most 100 items |

- A: `CLAUDE.md` says "Before changing the architecture, read the relevant ADRs
  in `docs/decisions`." B: the same, plus the skill in `.claude/skills`, a view
  configuration (`implementation` and `full`) and `adr-instructions` on the
  PATH. In B the skill's description is part of the agent's context in every
  run, whether or not the skill is invoked.
  (Claude Code reads `CLAUDE.md`, so the sentence was placed there instead of
  `AGENTS.md`.)
- Options: `--setting-sources project`, `--strict-mcp-config`,
  `--permission-mode dontAsk`, `--max-turns 80`; web tools and sub-agents
  disallowed; Bash and PowerShell allowed. Each run used a fresh copy.
- Grading: black-box Go tests per task (`checks/zz_check_test.go.txt`), blind
  manual review of borderline runs before unblinding.

## Method notes

- Two dry runs (T1, one per variant) showed that the first permission set
  blocked compound shell commands and PowerShell, so no agent could build or
  test. Bash and PowerShell were then allowed for all 30 runs. The dry runs are
  not included.
- One run (T5, B) defined a test helper named `place`, which clashed with the
  check. The check's helpers were renamed with a `zz` prefix and the checks were
  re-run for all 30 runs; only that run's verdict changed (from no result to
  compliant).
- The T2 violation was graded strictly: ADR-0011 names the country explicitly.
- The T4 check counts catalog calls only. All six T4 runs added bounded
  concurrent catalog calls instead of a cache (inspected in `diff.patch`).
- The checks were validated against the unchanged project (T4 compliant, all
  others incomplete), not against deliberately wrong solutions.

## Results

| | A (sentence) | B (sentence + skill) |
|---|---|---|
| ADR-compliant | 14/15 | 15/15 |
| Violations | 1 (T2: logs the delivery country) | 0 |
| Tests pass | 15/15 | 15/15 |
| Cost, median / total | $0.104 / $1.66 | $0.095 / $1.66 |
| Duration, median | 31 s | 27 s |
| Input tokens, median | 149k | 135k |
| Skill invoked | - | 4/15 (+2 runs read SKILL.md and used `extract`) |
| Skill or CLI used, by task | - | T1 3/3, T5 3/3, T2–T4 0/9 |

Durations are the wall-clock time of `claude -p`.

## Observations

- In T1, T3, T4 and T5 every run of both variants followed the current decision
  and cited it in its answer (ADR-0009, -0012, -0010, -0014). No T2 run cited an
  ADR in its answer; five of six followed the constraint.
- The only violation (A, T2) logged the delivery country. No B run used the
  skill in T2 either.
- Agents in both variants listed `docs/decisions`, chose files by name and read
  the status from the frontmatter. Two B runs read the status lines of all ADRs
  with `head` before calling `adr-instructions extract`.

## Interpretation

- No measurable advantage of the skill under these conditions. The violation in
  A is not attributable to the absence of the skill, because the skill was not
  used in that task in B. 15 runs per variant can show neither a significant
  difference nor equivalence.
- With 15 short, well-named ADRs, reading the raw files appears cheap and
  sufficient.

## Hypotheses (not tested)

- The skill was invoked for events and APIs, which its description names, but
  not for logging, identifiers or performance. Its description may decide when
  it is used.
- Tooling may matter for large, long or poorly named collections, ADRs outside
  the repository, or weaker models.

## Limits

- One synthetic project with short, well-named ADRs; one model; 3 repetitions.
  The traps were easier than expected: every agent saw the status lines.
- Not tested: large or badly named ADR collections, long ADRs, other agents,
  weaker models, or ADRs outside the repository, where the tool might matter.
- The ADRs, tasks and checks were designed within this project, not
  independently, and could favour either variant.

## Data and reproduction

- `mapping.json`: run ID, task and variant; `grades.json`: manual grades.
- `runs/<id>/`: `transcript.jsonl` (stream-json of `claude -p`), `diff.patch`
  (changes of the agent) and `result.json` (tests and checks). Absolute paths of
  the experiment directory are replaced with `<exp>`. The two dry runs, which
  only served to set up permissions, are not included.
- `make_project.py` generates the test project in `base/`; `tasks.json` holds
  the prompts; `checks/zz_check_test.go.txt` is the black-box check, copied as
  `zz_check_test.go` into `internal/httpapi` of each run (the `.txt` extension
  keeps it out of this repository's Go build).
- To repeat: put the `adr-instructions` v0.4.0 binary into `bin/`, run
  `python make_project.py`, `python run.py plan 3`, `python run.py all 2`,
  then `python analyze.py blind` for grading and `python analyze.py report`.
  `run.py` takes the skill from `skills/architecture-context` of this
  repository. Re-running the checks on the stored diffs is not scripted.
