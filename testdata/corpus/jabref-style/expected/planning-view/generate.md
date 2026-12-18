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

### Store settings in one file per profile

Source: `docs/decisions/0001-split-consequences.md`

#### Decision

Chosen option: "One file per profile", because it comes out best (see below).

#### Consequences

##### Positive Consequences

* Profiles can be copied as files

##### Negative Consequences

* Shared settings are duplicated

#### Context and Problem Statement (background)

Settings of several profiles are mixed in one file.

#### Considered Options (background, not approved)

* One file per profile
* One shared file

#### Pros and Cons of the Options (background, not approved)

### One file per profile

* Good, because profiles are independent

### One shared file

* Bad, because profiles interfere

---

### Synchronise the cache in the background

Source: `docs/decisions/0002-long-decision.md`

#### Decision

Chosen option: "Background synchronisation", because the interface stays responsive.

#### Consequences

* Good, because the interface never blocks
* Bad, because results can be stale for a short time

#### Context and Problem Statement (background)

The cache blocks the user interface while it is rebuilt.

---

### Detect the legacy mode automatically

Source: `docs/decisions/0004-replace-legacy-mode.md`

#### Decision

Chosen option: "Automatic detection", because no setting is needed.

#### Consequences

* Consequences of both modes and their mixed use are documented
* Positive and negative consequences stay together in this subsection

#### Context and Problem Statement (background)

The preference from ADR-0003 is easy to forget.
