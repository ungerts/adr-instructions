## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing these generated instructions. The ADR files are the
source of truth.

View: `planning`

Decision, Consequences and Constraints state what was decided and must be
followed. Sections marked as background explain a decision; considered options
and their pros and cons are evaluated alternatives, not approved decisions.

Decisions with a status other than accepted are shown with their status. They
are not in force and must not be treated as accepted architecture decisions.

### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`
Status: `accepted`
Date: `2026-01-01`
Decision makers: `Architecture Team`

#### Decision

Chosen option: PostgreSQL.

#### Consequences

- Database migrations must be version controlled.

#### Constraints

- Production schema changes must use migrations.

#### Context and Problem Statement (background)

CONTEXT-TEXT

#### Decision Drivers (background)

DRIVERS-TEXT

#### Considered Options (background, not approved)

- PostgreSQL
- OPTION-MYSQL

#### Pros and Cons of the Options (background, not approved)

PROSCONS-TEXT

#### More Information (background)

MOREINFO-TEXT

---

### Use Kafka

Source: `docs/decisions/0002-use-kafka.md`
Status: `proposed`

#### Decision

Chosen option: Kafka.

#### Considered Options (background, not approved)

- Kafka
- RabbitMQ
