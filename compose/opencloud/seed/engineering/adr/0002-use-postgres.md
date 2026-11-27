# 2. Use PostgreSQL for the order service

Status: accepted

## Context

The order service needs transactions across tables and reports that join them.

## Decision

PostgreSQL 17, one database per service, migrations in the service's repository.

## Consequences

The team runs backups and upgrades itself; the SRE runbook covers both.
