## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing these generated instructions. The ADR files are the
source of truth.

### Store settings in one file per profile

Source: `docs/decisions/0001-split-consequences.md`

#### Decision

Chosen option: "One file per profile", because it comes out best (see below).

#### Consequences

##### Positive Consequences

* Profiles can be copied as files

##### Negative Consequences

* Shared settings are duplicated

---

### Synchronise the cache in the background

Source: `docs/decisions/0002-long-decision.md`

#### Decision

Chosen option: "Background synchronisation", because the interface stays responsive.

##### Scheduling

A single worker rebuilds the cache; new requests replace pending ones.

#### Cancellation

Closing the window cancels pending work.

##### Error handling

Failures are logged and the previous cache stays in use.

#### Consequences

* Good, because the interface never blocks
* Bad, because results can be stale for a short time

#### Confirmation

`CacheWorkerTest` covers replacement and cancellation. See the [requirements](../requirements/cache.md).

<!-- markdownlint-disable-file MD024 -->

---

### Detect the legacy mode automatically

Source: `docs/decisions/0004-replace-legacy-mode.md`

#### Decision

Chosen option: "Automatic detection", because no setting is needed.

#### Consequences

* Consequences of both modes and their mixed use are documented
* Positive and negative consequences stay together in this subsection
