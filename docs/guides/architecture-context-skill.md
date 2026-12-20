# Architecture Context Skill

[`skills/architecture-context/SKILL.md`](../../skills/architecture-context/SKILL.md)
is an [Agent Skill](https://agentskills.io/) that teaches a coding agent to
retrieve the architecture context of its current task with this CLI, instead of
loading every decision up front. The responsibilities are separate:

- **ADRs** provide the authoritative architectural decisions.
- The **skill** defines the workflow for discovery, selection and retrieval.
- **`adr-instructions`** performs deterministic projections of the ADRs it is
  given. It does not search, rank or fetch them.
- The **agent** determines which ADRs and which view are relevant, and applies
  the retrieved context.

## Installing the skill

The skill needs `adr-instructions` on the `PATH` (see
[Installation](installation.md)). Claude Code reads
[skills](https://code.claude.com/docs/en/skills) from `~/.claude/skills` (user
level, all projects) and from `.claude/skills` in a repository (project level,
can be committed for the team). Run from a clone of this repository:

```sh
# Bash, user level
mkdir -p ~/.claude/skills
cp -R skills/architecture-context ~/.claude/skills/

# Bash, project level
mkdir -p /path/to/project/.claude/skills
cp -R skills/architecture-context /path/to/project/.claude/skills/
```

```powershell
# PowerShell, user level
New-Item -ItemType Directory -Force "$HOME\.claude\skills" | Out-Null
Copy-Item -Recurse -Force skills\architecture-context "$HOME\.claude\skills"

# PowerShell, project level
New-Item -ItemType Directory -Force C:\path\to\project\.claude\skills | Out-Null
Copy-Item -Recurse -Force skills\architecture-context C:\path\to\project\.claude\skills
```

Claude Code can then load the skill when a task matches its description, or
directly with `/architecture-context`.

The skill is a single `SKILL.md` in the open Agent Skills format and uses no
Claude-specific features. For another agent that supports the format, copy the
directory to the location that agent documents. Only the format is portable;
no other agent has been tested.

## Configuring views for the skill

The skill works without configuration, but then only the built-in `legacy` view
exists. It omits constraints, patterns and the rationale, so the agent has to
read those sections in the original ADRs. Define at least one view for code
changes and one for everything else in the `.adr-instructions.yaml` of the
project:

```yaml
views:
  implementation:
    description: Instructions for code changes
    includeSections: [patterns, antiPatterns, agentGuidance, implementationReferences]
  full:
    description: All supported ADR information
    includeSections: [confirmation, context, decisionDrivers, consideredOptions, prosAndCons, moreInformation, patterns, antiPatterns, agentGuidance, implementationReferences]
```

The names are examples. The agent chooses by `description` and `sections`, so
describe the purpose of each view. Every configured view also contains the
decision, consequences and constraints. More views are in
[`docs/examples/views/.adr-instructions.yaml`](../examples/views/.adr-instructions.yaml);
see [Views](views.md) for all options.

## Retrieving task-specific context

1. **Sources**: the agent finds ADR locations in `AGENTS.md`, `CLAUDE.md`,
   documentation, configuration and references in ADRs.
2. **ADRs**: it selects the relevant decisions from indexes, file names, titles
   and the search tools it already has.
3. **View**: it lists the configured [views](views.md) and chooses the narrowest
   sufficient one. View names differ between repositories; only `legacy` always
   exists.
4. **Projection**: it extracts the selected ADRs and reads stdout directly in
   its context. Further ADRs or a broader view follow only when needed.

This progressive disclosure keeps unrelated decisions and sections out of the
context window. The commands are the same in Bash and PowerShell; `<id>` is an
`id` from the first one:

```sh
adr-instructions views list --format json
adr-instructions extract docs/decisions/0001.md --view <id>
adr-instructions extract docs/decisions/0002.yaml --view <id> --format json
```

[MADR and YADR](../reference/input-formats.md) input and Markdown, JSON and YAML output are
supported in any combination. ADRs can also come from known external sources
that the agent is authorized to access. For a local checkout, pass its `--root`;
the file argument stays relative to the current directory:

```sh
adr-instructions extract ../architecture/docs/decisions/0007.md \
  --root ../architecture --view <id>
```

For other sources, the agent retrieves the original document with its own tools
and pipes it in, one ADR per call. The CLI itself stays offline:

```sh
git -C ../architecture show origin/main:docs/decisions/0007.md \
  | adr-instructions extract - --input-format madr \
      --source-name architecture/docs/decisions/0007.md
```

In Windows PowerShell 5.1, pipes between programs re-encode text and can corrupt
non-ASCII characters. Use a file argument or Bash there.

## Skill or instruction files

| | Skill | `generate` |
|---|---|---|
| Content | ADRs and view chosen for the task | all selected ADRs of the collection, one view per target |
| Delivery | stdout, for the current session | [instruction files](../reference/instruction-files.md#targets) in the repository |
| Chosen by | the agent, on demand | the configuration, in advance |
| Drift check | not needed, the ADRs are read each time | `check` |

The two workflows complement each other: instruction files provide an always
present baseline without any action by the agent, and the skill adds details for
the task at hand. The skill is read-only and does not create or update
`AGENTS.md`, `CLAUDE.md` or other files unless explicitly asked to.
