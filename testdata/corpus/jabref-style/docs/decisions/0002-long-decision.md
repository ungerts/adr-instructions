---
parent: Decision Records
nav_order: 2
---
# Synchronise the cache in the background

## Context and Problem Statement

The cache blocks the user interface while it is rebuilt.

## Decision Outcome

Chosen option: "Background synchronisation", because the interface stays responsive.

### Scheduling

A single worker rebuilds the cache; new requests replace pending ones.

#### Cancellation

Closing the window cancels pending work.

### Error handling

Failures are logged and the previous cache stays in use.

### Consequences

* Good, because the interface never blocks
* Bad, because results can be stale for a short time

### Confirmation

`CacheWorkerTest` covers replacement and cancellation. See the [requirements](../requirements/cache.md).

<!-- markdownlint-disable-file MD024 -->
