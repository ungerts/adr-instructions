## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing these generated instructions. The ADR files are the
source of truth.

View: `review`

Decision, Consequences and Constraints state what was decided and must be
followed. Sections marked as background explain a decision; considered options
and their pros and cons are evaluated alternatives, not approved decisions.

### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`

#### Decision

Chosen option: PostgreSQL.

#### Consequences

- Database migrations must be version controlled.

#### Constraints

- Production schema changes must use migrations.

#### Anti-Patterns

- Manual production schema changes.

#### Confirmation

Database integration tests verify persistence behavior.
