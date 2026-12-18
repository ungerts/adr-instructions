---
status: accepted
date: 2026-01-01
decision-makers: Architecture Team
---

# Use PostgreSQL for order persistence

## Context and Problem Statement

The order service stores orders, order lines and payment states. We need a
database that supports transactions across these tables and that our
operations team can run reliably.

## Decision Drivers

- ACID transactions across orders and payments.
- Operational maturity and managed hosting options.
- Schema evolution without downtime.

## Considered Options

- PostgreSQL
- MongoDB
- MySQL

## Decision Outcome

Chosen option: "PostgreSQL", because it is the only option that combines
multi-table transactions with mature managed hosting in our cloud.

### Consequences

- Good, because order and payment updates are atomic.
- Bad, because the team needs to learn PostgreSQL-specific tooling.

### Confirmation

The integration test suite runs against PostgreSQL in Testcontainers, and the
architecture review checks new persistence code against this ADR.

## Pros and Cons of the Options

### MongoDB

- Good, because the document model fits the order aggregate.
- Bad, because multi-document transactions add operational complexity.

## Constraints

- Every schema change must be a versioned Flyway migration in
  `src/main/resources/db/migration`.
- Services must not share tables; each service owns its schema.

## Patterns

- Access the database only through Spring Data repositories in the
  `persistence` package.
- Wrap each use case in one `@Transactional` service method.

## Anti-Patterns

- Changing the production schema manually or with `ddl-auto=update`.
- Running native SQL from controllers.

## Agent Guidance

- When a task needs a new column, add a Flyway migration first and then
  update the entity.
- Do not modify existing migration files; add a new one instead.

## Implementation References

- Reference repository: `src/main/java/com/example/orders/persistence/OrderRepository.java`
- Flyway documentation: <https://documentation.red-gate.com/flyway>

## More Information

The decision is revisited when the order volume exceeds the limits of a
single primary instance.
