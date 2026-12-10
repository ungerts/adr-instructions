## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing these generated instructions. The ADR files are the
source of truth.

Decisions with a status other than accepted are shown with their status. They
are not in force and must not be treated as accepted architecture decisions.

### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`
Status: `accepted`

#### Decision

Chosen option: PostgreSQL.

#### Consequences

- Database migrations must be version controlled.
- Integration tests must use PostgreSQL.

#### Confirmation

Database integration tests verify persistence behavior.

---

### Version REST APIs

Source: `docs/decisions/api/0002-version-rest-apis.md`
Status: `unknown`

#### Decision

Use path-based versioning:

```text
/api/v1/orders
```

---

### Use Kafka

Source: `docs/decisions/0003-kafka.md`
Status: `superseded by ADR-0009`

#### Decision

Kafka.
