# Architecture

## Design principles

- Deterministic, reproducible output: identical input bytes, source metadata
  and configuration produce identical output.
- Structural projection only. Selected MADR sections are copied verbatim, and
  YADR values are copied as decoded by YAML. There is no summarisation,
  paraphrasing, translation or inference.
- Independent concerns: input formats define how decisions are captured, views
  what is projected, output formats how it is represented, and targets where it
  is delivered.
- Offline: no network access, no telemetry, no language model, no API calls.
- First-class Unix pipelines: results go to stdout and diagnostics to stderr.
  `-` means standard input.
- Source ADRs are never modified. Manually maintained instructions are never
  silently overwritten.

## Architecture overview

```mermaid
flowchart TB
    adrs["MADR and YADR documents<br/>docs/decisions<br/>single source of truth"]

    subgraph model["Canonical model"]
        doc["Canonical ADR model<br/>parsed and validated once"]
    end

    subgraph views["Views: what is projected"]
        impl["Implementation view"]
        review["Review view"]
        verify["Verification view"]
    end

    subgraph delivery["Targets and streams: where it is delivered"]
        claude["CLAUDE.md"]
        reviewmd["review.md"]
        stdout["Markdown / JSON / YAML on stdout"]
    end

    adrs --> doc
    doc --> impl & review & verify
    impl -. example .-> claude
    review -. example .-> reviewmd
    verify -. example .-> stdout
```

Views define what architectural context is projected, while
targets define where it is delivered. A single ADR collection
can serve multiple agents through independently configurable,
deterministic projections.

The view names and the dashed mappings are examples. Views are defined in the
configuration, and any view can be bound to any target (`targetViews`) or
selected with `--view` on the command line. Every view keeps the decision,
consequences and constraints; see [Views](../guides/views.md) and [Targets](../reference/instruction-files.md#targets).
