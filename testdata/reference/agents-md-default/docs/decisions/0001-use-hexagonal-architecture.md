---
status: "accepted"
---

# Use Hexagonal Architecture

## Context and Problem Statement

How should the codebase keep domain logic independent from frameworks?

## Decision Outcome

Chosen option: "Hexagonal Architecture", because domain logic must remain
independent from infrastructure technologies.

### Consequences

- Domain code must not depend on adapters.
- Infrastructure implementations belong in adapter modules.

### Confirmation

Architecture dependencies are verified using ArchUnit.
