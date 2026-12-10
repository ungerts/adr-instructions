---
status: accepted
date: 2026-09-05
---

# Use PostgreSQL

## Context and Problem Statement

Which relational database should back the service?

## Considered Options

* PostgreSQL
* MySQL

## Decision Outcome

Chosen option: "PostgreSQL", because it is a robust open-source RDBMS with strong
SQL standard compliance.

### Consequences

- Operators must run PostgreSQL 15 or newer.
- Schema migrations are managed with Flyway.

### Confirmation

A smoke test opens a PostgreSQL connection during the verification build.
