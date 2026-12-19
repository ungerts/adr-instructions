---
status: accepted
date: 2026-01-01
decision-makers: [Architecture Team, Ops]
---

# Use a `transactional` outbox

## Context and Problem Statement

Events get lost when the broker is down.

* Which mechanism is reliable? Größe: 日本

## Decision Drivers

- No lost events
- Simple operation:

  ```sh
  make run
  ```

## Considered Options

- Transactional outbox
- Change data capture: "CDC"

## Decision Outcome

Chosen option: Transactional outbox

It needs no new infrastructure.

See [the pattern](https://example.com/outbox).

### Positive Consequences

- No lost events

### Negative Consequences

- More tables

### Confirmation

Integration tests stop the broker.

## Pros and Cons of the Options

##### Transactional outbox

A table next to the business data.

###### Pros

- No lost events

###### Neutral

- Needs a relay

###### Cons

- More tables

##### Change data capture: "CDC"

###### Cons

- Needs new infrastructure

## More Information

Revisit next year.

## Patterns

- Write events in the same transaction.

## Anti-Patterns

- Publishing directly to the broker.

## Constraints

Every event has a unique id.

## Agent Guidance

1. Add the event type.
2. Add a test.

## Implementation References

- <https://example.com/relay>
