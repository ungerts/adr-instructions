# Store Timestamps in UTC

## Decision Outcome

All persisted timestamps are stored in UTC and converted to a local time zone
only for presentation.

### Confirmation

A persistence test asserts that stored timestamps carry a UTC offset.
