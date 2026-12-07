# arrival-rate Specification

## Purpose
Runs a load test at a target request rate (open model) instead of a fixed number of agents, so that a slow server
cannot slow the load down and hide its own degradation, and reports the requests the generator could not send.

## Requirements

### Requirement: Rate mode levels

A run in mode `rate` SHALL read each level as a target rate in requests per second, from 1 to 5000, run the levels
in order like the other modes, and refuse any rate outside that range with a validation error.

#### Scenario: Three rate levels

- **WHEN** a run is started with mode `rate`, levels 10, 50 and 100 and a duration of 60 s
- **THEN** three 60-second phases run in order, each sending close to 600, 3000 and 6000 requests

#### Scenario: Rate out of range

- **WHEN** a run is requested with mode `rate` and a level of 0 or 6000
- **THEN** it is refused with a validation error naming the range 1 to 5000

### Requirement: Fixed schedule independent of answers

In mode `rate` the start instant of the n-th request of a level SHALL depend only on the target rate and the ramp-up,
never on the response time of earlier requests.

#### Scenario: Slow server

- **WHEN** a run at 20 req/s targets an endpoint that takes 2 s to answer and the agent cap is 100
- **THEN** about 20 requests start every second and about 40 are in flight at once

#### Scenario: Request count without duration

- **WHEN** a rate level of 10 req/s sets 50 requests and no duration
- **THEN** it starts 50 measured requests over about 5 s and ends

#### Scenario: Schedule end

- **WHEN** a level of 1 req/s without ramp-up has a duration of 1 s
- **THEN** exactly one request is started, at the level start

### Requirement: Agent pool cap

In mode `rate` the system SHALL start agents on demand, never more than the run's `maxAgents` (1 to the configured
agent limit; the agent limit when not set), and SHALL report the highest number of agents used per level.

#### Scenario: Pool grows on demand

- **WHEN** a run at 50 req/s with `maxAgents` 200 targets an endpoint answering in 100 ms
- **THEN** the level reports a peak of agents well below 200 and no dropped request

#### Scenario: Cap above the limit

- **WHEN** a run sets `maxAgents` above the configured agent limit
- **THEN** it is refused with a validation error

### Requirement: Dropped requests

When a request's instant arrives while every agent is busy at the cap, or more than 1 s late because the generator
stalled, the system SHALL NOT send or queue it but count it as dropped, per level and per second, with a warning.

#### Scenario: Saturated pool

- **WHEN** a run at 100 req/s with `maxAgents` 10 targets an endpoint answering in 1 s
- **THEN** about 10 requests per second are sent, about 90 per second are counted as dropped, and the run carries a
  warning that the target rate was not reached

#### Scenario: Every request dropped

- **WHEN** a rate level with `maxDropped` 0 drops every request and completes none
- **THEN** the level still has a failed `dropped` check

#### Scenario: Dropped requests are not errors

- **WHEN** requests are dropped
- **THEN** they are not counted in requests, errors, error rate or latency percentiles

### Requirement: Rate ramp-up

In mode `rate` a ramp-up SHALL raise the rate linearly from 0 to the target over its length; requests sent during it
are warm-up and excluded from the level statistics, as in the other modes.

#### Scenario: Ramp of 10 s to 100 req/s

- **WHEN** a level of 100 req/s has a ramp-up of 10 s
- **THEN** about 500 requests are sent during the ramp-up, marked as warm-up, and the measured phase starts after it

### Requirement: Rate statistics

Each level summary of a rate run SHALL include the target rate, the dropped count and the peak agents; the achieved
throughput SHALL be the measured requests divided by the scheduled window, excluding the wait for the last answers.

#### Scenario: Level summary

- **WHEN** a rate level of 50 req/s ends
- **THEN** its summary shows target 50 req/s, the achieved req/s, the dropped count and the peak agents

### Requirement: Dropped criterion

The pass criteria SHALL accept `maxDropped`, the highest number of dropped requests allowed per level (0 allowed),
checked on the total of every level of a rate run, ignored for the other modes and not accepted per scenario.

#### Scenario: No drop allowed

- **WHEN** a rate run with `maxDropped` 0 drops 3 requests in one level
- **THEN** that level has a failed `dropped` check and the verdict is failed

#### Scenario: Load mode

- **WHEN** a load-mode run sets `maxDropped`
- **THEN** no `dropped` check is produced

### Requirement: Rate mode in plans

A plan entry or its defaults SHALL accept mode `rate`, levels up to 5000 and `maxAgents`; validation SHALL report,
with the entry's JSON path, levels above 500 when the entry's effective mode is load, latency or not set.

#### Scenario: Invalid plan rate

- **WHEN** a plan entry has mode `rate` and levels [10, 9000]
- **THEN** validation reports `$.entries[0].levels[1]` with the allowed range

#### Scenario: High level without rate mode

- **WHEN** a plan entry without a mode, under defaults without a mode, has levels [600]
- **THEN** validation reports `$.entries[0].levels[0]` saying that levels above 500 need mode `rate`
