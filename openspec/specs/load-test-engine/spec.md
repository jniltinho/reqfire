# load-test-engine Specification

## Purpose
Generates concurrent HTTP load against one endpoint with a chosen number of agents and measures every request, so
that latency, throughput and errors can be compared between concurrency levels and between runs.

## Requirements

### Requirement: Concurrency levels

The system SHALL run a test with a number of concurrent agents between 1 and 500, offering the presets 10, 20, 30,
40, 50, 100, 200, 300, 400 and 500, and SHALL refuse any value outside that range.

#### Scenario: Preset level

- **WHEN** a run is started with 50 agents
- **THEN** exactly 50 agents send requests concurrently for the whole measured phase

#### Scenario: Out-of-range level

- **WHEN** a run is requested with 0 or 150 agents
- **THEN** the request is refused with a validation error naming the allowed range

### Requirement: Stepped runs

The system SHALL accept a list of levels in one run (for example 10, 20, 30, 40, 50, 100), execute them one after
another with the same limits, and report the results of each level separately.

#### Scenario: Several levels

- **WHEN** a run is started with the levels 10, 50 and 100 and a duration of 30 s
- **THEN** three 30-second phases run in order and the results hold one summary per level

### Requirement: Run limits

Each level SHALL stop after its duration or after its total request count, whichever is configured, with an optional
ramp-up during which agents start evenly, an optional think time between an agent's requests and a per-request timeout.

#### Scenario: Duration limit

- **WHEN** a level runs with a duration of 60 s
- **THEN** no new request starts after 60 s and in-flight requests finish or time out

#### Scenario: Request-count limit

- **WHEN** a level runs with a limit of 1000 requests
- **THEN** exactly 1000 requests are measured for that level

#### Scenario: Ramp-up excluded

- **WHEN** a level has a ramp-up of 10 s
- **THEN** requests completed during the ramp-up are recorded but marked as warm-up and left out of the level summary

### Requirement: Per-request measurement

The system SHALL record for every request its start time, DNS lookup, TCP connect, TLS handshake, time to first
byte and total time, the HTTP status, the response size, the agent and the error class when it fails.

#### Scenario: Successful request

- **WHEN** a request completes with status 200
- **THEN** its sample holds every timing phase, the status and the body size

#### Scenario: Failed request

- **WHEN** a request fails by timeout, connection refusal, DNS error, TLS error or unexpected status
- **THEN** its sample is counted as an error with that class and its timings up to the failure

### Requirement: Success criteria

A request SHALL count as successful only when its status is in the run's expected set (default 2xx), when a body
check is configured its body contains the expected text, and every JSON assertion of the scenario holds.

#### Scenario: Unexpected status

- **WHEN** the expected set is 200 and a response returns 202
- **THEN** that request counts as an error of class "status"

### Requirement: JSON assertions

A scenario SHALL accept JSON assertions on the response body — a dotted path and an operator (equals, not equals,
exists, contains) with a value — and a failed assertion SHALL count the request as an error of class "assertion"
with the path in the error detail.

#### Scenario: Business failure with HTTP 200

- **WHEN** a response has status 200 and `success` is `false`
- **THEN** the request counts as an "assertion" error naming `success`

#### Scenario: Business outcome captured

- **WHEN** a scenario names `result.eligible` as an outcome field
- **THEN** the run summary counts the requests per value of that field (e.g. true 12, false 88) without failing them

### Requirement: Aggregated statistics

The system SHALL compute for each level and for each second of a run: request count, error count and rate,
throughput, minimum, maximum, mean and the p50, p90, p95 and p99 latencies, plus the count per status code and per error class.

#### Scenario: Level summary

- **WHEN** a level finishes
- **THEN** its summary holds the counts, rates and percentiles above computed over the measured phase only

### Requirement: Error-rate abort

The system SHALL stop a run early when the error rate over the last 10 seconds exceeds the run's abort threshold, and
SHALL keep the results measured until then.

#### Scenario: Target collapses

- **WHEN** the abort threshold is 50 % and 60 % of the requests in the last 10 s failed
- **THEN** the run stops with the status "aborted" and the reason, and its partial results are kept

### Requirement: Faithful request replay

Every agent SHALL send the scenario's method, URL, headers, cookies and body exactly, with its own connection pool,
and SHALL not follow redirects unless the scenario allows it.

#### Scenario: JSON POST

- **WHEN** a scenario posts a JSON body with a Content-Type header and a cookie
- **THEN** each request carries that body, header and cookie unchanged

### Requirement: Jitter and stability metrics

For each level and each second the system SHALL also compute the standard deviation, the coefficient of variation,
the interquartile range, the p99−p50 spread and the jitter (mean absolute difference between consecutive latencies of
the same agent), for the total time and for time to first byte.

#### Scenario: Stable API

- **WHEN** every request of a level takes 100 ms ± 2 ms
- **THEN** the summary reports a jitter of about 2 ms or less and a coefficient of variation near 0.02

#### Scenario: Unstable API

- **WHEN** latencies alternate between 100 ms and 900 ms
- **THEN** the jitter reported is about 800 ms and the spread p99−p50 is about 800 ms

### Requirement: Latency and jitter test mode

Besides load mode, a run SHALL support a latency mode: a fixed number of agents (default 1) each sending one request
per fixed interval (for example every 1 s) for a duration, so baseline latency and jitter are measured without load.

#### Scenario: Baseline over 10 minutes

- **WHEN** a latency-mode run uses 1 agent, an interval of 1 s and 10 minutes
- **THEN** about 600 requests are measured at a steady pace and the summary includes latency percentiles and jitter

#### Scenario: Slow response longer than interval

- **WHEN** a response takes longer than the interval
- **THEN** the next request starts right after it and the late start is counted as a missed interval

### Requirement: SLO validation

A run or plan entry SHALL accept thresholds — maximum p50, p95, p99, jitter, error rate and minimum throughput,
per level or for all levels — and the run SHALL end with a verdict "passed" or "failed" listing each threshold
with its measured value.

#### Scenario: Threshold breached

- **WHEN** the threshold is p95 ≤ 800 ms and jitter ≤ 50 ms, and level 50 measures p95 = 950 ms
- **THEN** the run's verdict is "failed" and level 50 shows the p95 breach with both values

#### Scenario: No thresholds

- **WHEN** a run has no thresholds
- **THEN** its verdict is "not evaluated"

### Requirement: Mixed runs

A run SHALL accept several scenarios with a weight each; at every request an agent SHALL pick a scenario with
probability proportional to its weight, and the results SHALL be computed per scenario (and request type) and in total.

#### Scenario: Four scenarios together

- **WHEN** a run with 50 agents uses `orders` 10, `search` 40, `auth` 30 and `extension` 20
- **THEN** about 10 %, 40 %, 30 % and 20 % of the requests go to each endpoint and each has its own percentiles, jitter and error rate

#### Scenario: SLO per type

- **WHEN** a mixed run has an SLO of p95 ≤ 2 s for `orders` and ≤ 500 ms for `search`
- **THEN** each type is checked against its own threshold and the verdict lists them separately

#### Scenario: Single scenario

- **WHEN** a run uses one scenario
- **THEN** it behaves as a normal run with weight 100 %
