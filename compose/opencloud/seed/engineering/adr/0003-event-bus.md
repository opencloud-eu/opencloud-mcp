# 3. Send domain events over NATS

Status: proposed

## Context

Services poll each other for changes, which costs load and adds minutes of delay.

## Decision

Services publish domain events to NATS JetStream; consumers keep their own copy of what they need.

## Consequences

Every event gets a schema and a version. Replays need an idempotent consumer.
