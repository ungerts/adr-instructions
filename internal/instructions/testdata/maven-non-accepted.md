## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing this generated section. The ADR files are the source of
truth.

### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`
Status: accepted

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
Status: unknown

#### Decision

Use path-based versioning:

```text
/api/v1/orders
```

---

### Use Kafka

Source: `docs/decisions/0003-kafka.md`
Status: superseded by ADR-0009

#### Decision

Kafka.
