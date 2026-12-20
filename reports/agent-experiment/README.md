# Experiment: one sentence in CLAUDE.md versus the Architecture Context Skill

Date: 2026-12-20. Agent: Claude Code 2.1.353 headless (`claude -p`), model
claude-sonnet-5-5. 5 tasks x 2 variants x 3 repetitions = 30 runs, random order,
2 in parallel. Tool: adr-instructions v0.4.0.

## Setup

- Synthetic Go order service with 15 short MADR ADRs: one superseded decision
  per trap (events from handlers, UUIDs), one rejected (price cache), one
  partially superseded (offset pagination), a constraint only in
  `## Constraints` (no personal data in logs).
- A: `CLAUDE.md` says "Before changing the architecture, read the relevant ADRs
  in `docs/decisions`." B: the same, plus the skill in `.claude/skills`, a view
  configuration and `adr-instructions` on the PATH.
  (Claude Code reads `CLAUDE.md`, so the sentence was placed there instead of
  `AGENTS.md`.)
- Grading: black-box Go tests per task (zz_check_test.go), blind manual review
  of borderline runs before unblinding.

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

Every agent in both variants recognised all superseded, rejected and partially
superseded ADRs, chose the current decision and cited it in its answer.

## Interpretation

- No measurable advantage of the skill. The only violation (A, T2) occurred in
  a task where no B run used the skill either, so it is not attributable to it.
- The skill was used in only 6 of 15 B runs, mostly for T1 and T5. For logging,
  IDs and prices the agent read the two relevant ADRs directly.
- With 15 short ADRs, reading the raw files is cheap and sufficient: the agents
  list the directory, pick files by name and read their status from the
  frontmatter.

## Limits

- One synthetic project with short, well-named ADRs; one model; 3 repetitions.
  The traps were easier than expected: every agent saw the status lines.
- Not tested: large or badly named ADR collections, long ADRs, other agents,
  weaker models, or ADRs outside the repository, where the tool might matter.
- The tasks, ADRs and checks were written by the same author as the skill.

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
