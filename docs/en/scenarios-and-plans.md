# Scenarios and plans: step-by-step guide

> Versão em português: [../pt-BR/cenarios-e-planos.md](../pt-BR/cenarios-e-planos.md)

This guide shows how to register the APIs under test (**scenarios**), how to group them into **plans**, and how to run
and read a test in **Reqfire**.

- [1. Overview](#1-overview)
  - [1.1 Adding a new API: the whole flow](#11-adding-a-new-api-the-whole-flow)
- [2. Scenarios](#2-scenarios)
  - [2.1 Import requests](#21-import-requests)
  - [2.2 Create or edit a scenario](#22-create-or-edit-a-scenario)
  - [2.3 Check it with the Probe](#23-check-it-with-the-probe)
  - [2.4 Log filters (Kibana)](#24-log-filters-kibana)
- [3. Plans](#3-plans)
  - [3.1 Document structure](#31-document-structure)
  - [3.2 Pass criteria (slo)](#32-pass-criteria-slo)
  - [3.3 Full example](#33-full-example)
- [4. Run a test](#4-run-a-test)
- [5. Read the result](#5-read-the-result)
- [6. Command line](#6-command-line)
- [7. Good practices](#7-good-practices)

---

## 1. Overview

The path is always the same: register the request, check that it answers, choose the load and the pass criteria, run it
and read the report.

![From request to report](../diagrams/workflow.en.png)

<sub>Vector: [workflow.en.svg](../diagrams/workflow.en.svg)</sub>

| Term | What it is |
|---|---|
| **Scenario** | A saved HTTP request (method, URL, headers, authentication, body and checks) that the test repeats. |
| **Plan** | A JSON document with a list of tests (entries) that run one after the other, with shared settings. |
| **Run** | One executed test: it keeps the settings, the per-second numbers, the samples and the verdict. |
| **Level (stage)** | A number of simultaneous users held for a while, e.g. 20 users for 2 min. |
| **Pass criteria** | Limits (typical time, 95% time, errors…) that decide **PASSED** or **FAILED**. |

What happens under the hood in a run:

![What happens in a run](../diagrams/run-lifecycle.en.png)

<sub>Vector: [run-lifecycle.en.svg](../diagrams/run-lifecycle.en.svg)</sub>

> Only authorized hosts receive load (**Settings → Authorized targets → Authorize host** or `reqfire target add HOST`).
> Only test systems you are allowed to load.

### 1.1 Adding a new API: the whole flow

From the API URL to the first report, with the role each step needs (2560×1440 image):

![How to add a new API for load testing](../diagrams/api-onboarding.en.png)

<sub>Vector: [api-onboarding.en.svg](../diagrams/api-onboarding.en.svg)</sub>

---

## 2. Scenarios

**Configuration → Scenarios** lists the scenarios, with **Execute** (opens the run form with the scenario), **Edit** and
the `…` menu (duplicate, export, delete).

![Scenario list](../img/en/scenarios.png)

A scenario has five parts, one per tab of the editor:

![Anatomy of a scenario](../diagrams/scenario-anatomy.en.png)

<sub>Vector: [scenario-anatomy.en.svg](../diagrams/scenario-anatomy.en.svg)</sub>

### 2.1 Import requests

The fastest way to register several requests is **Import requests**. Paste (or choose a file with) one block per
request: the URL on a line and its JSON body right below.

```text
https://api.example.com/search/v1
{ "...": "search request body" }

https://api.example.com/auth/v1
{ "...": "login request body" }
```

![Import requests](../img/en/import-requests.png)

- Each scenario is **named after the URL path** (`search-v1`, `auth-v1`); rename it and add its checks, outcome
  fields and log filter in the scenario form.
- A known URL with a new body becomes a new **body variant** of the same scenario.
- Pick the **log connection** of the new scenarios (e.g. `logs`) so the report reads the server time.

### 2.2 Create or edit a scenario

Click **New scenario** or **Edit**. The tabs stay fixed at the top; the number next to a tab shows how many items it has
and the dot shows it is configured.

**Request**: name, description, method, URL, type, timeout and headers.

![Request tab](../img/en/scenario-request.png)

| Field | Tip |
|---|---|
| Name | Short; plans refer to it (`"scenario": "auth"`). |
| Timeout (seconds) | Empty uses the Settings default (120 s). It must be **longer than the slowest valid answer** (say 50 s for a slow report endpoint), or a slow answer becomes an error. |
| Follow redirects | Same host only. |
| Headers | Tick **secret** for sensitive values: they are encrypted and never shown again. |

**Authentication**: none, bearer token, user and password (Basic) or cookies. Credentials are encrypted in the
database, never shown again, never exported, and masked in runs and reports.

![Authentication tab](../img/en/scenario-tab1.png)

**Request body**: one or more variants of the JSON body. In **rotate** each request takes the next variant; in
**random**, a random one. Use variants so the test does not repeat the same customer/order every time.

> Bodies may carry personal data, so this tab has no screenshot.

**Response checks**: what makes an answer "ok" or "error".

![Response checks tab](../img/en/scenario-tab3.png)

| Field | Example | Effect |
|---|---|---|
| Expected status | `2xx`, `200`, `200-299` | Any other status counts as an error. |
| The body must contain | `"success":true` | Text that must appear in the answer. |
| Correlation id field | `result.id` | Joins each request to its server log document (client time vs server time). |
| Validation rules | `success` **equals** `true` | Operators: equals, not equals, exists, contains. Breaking a rule counts as an error. |
| Outcome fields | `result.status` | One field per line; the report counts each value (approved, denied…). **Not** an error. |

**Logs**: the connection (Kibana/OpenSearch) and query used to read the server logs after the test. The server time
comes from the duration field of the connection (e.g. `duration_seconds`). How to write the filter: [2.4 Log filters](#24-log-filters-kibana).

![Logs tab](../img/en/scenario-tab4.png)

### 2.3 Check it with the Probe

Before any load, send **one** request from the **Probe** page: it shows the status, where the time went (DNS, connect,
TLS, first byte, transfer), the checks and the outcome fields.

![Probe](../img/en/probe.png)

If the probe fails, the load test fails too: fix the scenario first.

### 2.4 Log filters (Kibana)

Two fields say which server log documents belong to the test:

| Where | Field | What for |
|---|---|---|
| **Settings → Log connections → Edit** | **Base filter** | Applies to everything read from that connection (e.g. only partner `ACME`). |
| **Scenarios → Edit → Logs tab** | **Log filter** | Which logs belong to this API (e.g. `operation:CHECKOUT`). |

The search combines both: `(base filter) AND (scenario filter)`. In a plan with several APIs, the APIs' filters are
joined with `OR`. The same text goes into the **open in the console** link (under **Server logs during the run**, in the result), so you can check it in Kibana.

**Write it plainly or in Kibana syntax.** Both fields take the Kibana (Lucene) search syntax, as in Discover's search
bar, and also the plain form below, which the console converts before searching:

| You write | Searched as | Meaning |
|---|---|---|
| `provider_display = Fake Provider` | `provider_display:"Fake Provider"` | The field equals the value (`=` or `:`). |
| `provider_display:Fake Provider` | `provider_display:"Fake Provider"` | A value with spaces is quoted for you. |
| `operation:REFUND,CANCEL` | `operation:(REFUND OR CANCEL)` | `,` separates **values** of one field: any may match. |
| `operation:CHECKOUT; partner:ACME` | `(operation:CHECKOUT) AND (partner:ACME)` | `;` separates **filters**: all must match. |
| `partner = ACME; provider_display = Fake Provider, Other One` | `(partner:ACME) AND (provider_display:("Fake Provider" OR "Other One"))` | Both together. |
| `path:/v1/search` | `path:"/v1/search"` | Values with `/`, `:` and other symbols are quoted too. |

Below the field, **Searched as:** shows the converted filter whenever the conversion changed something.

**Search and check the filters.** The **Search and check log filters** window opens from three places:

| Where | Button | Starts with |
|---|---|---|
| **Settings → Log connections**, on the connection's row (next to Test, Edit and Delete) | **Check filters** | The connection and its saved base filter; an empty API filter. |
| **Settings → Log connections → Edit**, under the base filter | **Check filter** | The base filter as typed, even before saving. Searches right away. |
| **Scenarios → Edit → Logs tab**, under the log filter | **Check filter** | The chosen connection, its base filter and the API filter as typed. Searches right away. |

Everything can be changed in the window before searching again:

- **Log connection** and **Period** (last hour, 6 hours, 24 hours, 7 days or 30 days);
- **Base filter** (the connection's, for every API) and **API filter**, with **Copy from a scenario…** to bring in a
  saved scenario's filter (and connection);
- **Searched as:** shows, while you type, the filter exactly as it goes to Kibana. Enter also searches.

The result shows:

- how many log documents match, the period and the **open in the console** link to the same search in Kibana;
- **Documents**, **Errors** (count and %), **Server time p50** and **p95**;
- **Documents over time**: one bar per interval, the errors in red (hover for the time and the counts);
- the levels (INFO, ERROR…), the most frequent errors and messages, and up to 20 sample documents.

If it says **No log document**, the window suggests what to check: a longer period, the case of the field name, and
clearing one filter at a time to find which one removes everything. It needs the Operator or Admin role; each search
is recorded in the Audit log. It only reads the logs: no request is sent to the API under test.

**What is left alone.** A filter already in Kibana syntax is not changed:

| Example | Why |
|---|---|
| `operation:(REFUND OR CANCEL)` | Already has parentheses and `OR`. |
| `operation:CHECKOUT AND NOT level:DEBUG` | Already uses `AND` / `NOT`. |
| `provider_display:"Fake Provider"` | Already quoted. |
| `message:"timed out; try again"` | `;` and `,` **inside quotes** are text, not separators. |
| `status:>=500` | A range. |
| `name:Oper*` | A wildcard (`*`, `?`) in a single word. |

**Watch out**

- Without the conversion, `operation:REFUND,CANCEL` would search the literal text "REFUND,CANCEL" and return **zero
  logs, with no error**. If the logs come back empty, check **Searched as:** and try the same filter in Kibana.
- The field name is Kibana's, with the same case (`provider_display`, not `providerinterface_display`).
- A wildcard inside a value with spaces (`Fake P*`) becomes quoted text and stops working: use
  `provider_display:Fake*` or the Kibana syntax.

---

## 3. Plans

A plan puts several tests in one document so you always run the same set (e.g. "every endpoint of the API, alone and
mixed"). **Configuration → Plans** lists the plans with **Execute**, **Edit**, **Download** and **Delete**; **New plan**
and **Import JSON** are at the top.

![Plan list](../img/en/plans.png)

The editor validates the JSON while you type and shows every error with the field path (e.g. `$.entries[2].levels`). A
summary of the options is on the right.

![Plan editor](../img/en/plan-editor.png)

### 3.1 Document structure

![Structure of a plan](../diagrams/plan-structure.en.png)

<sub>Vector: [plan-structure.en.svg](../diagrams/plan-structure.en.svg)</sub>

| Key | Required | Description |
|---|---|---|
| `name` | yes | 1 to 64 letters, digits, space, dot, dash or underscore. |
| `description` | no | Free text. |
| `version` | no | Goes up by itself on every save. |
| `defaults` | no | Settings shared by every entry. |
| `entries` | yes | List of tests; **each entry becomes one run**. |

Each entry has **one** of these targets:

| Target | Example |
|---|---|
| `scenario`: a stored scenario | `{ "name": "auth", "scenario": "auth" }` |
| `scenarios`: weighted mix (share of the requests) | `{ "name": "mix", "scenarios": [{ "scenario": "search", "weight": 40 }, { "scenario": "auth", "weight": 60 }] }` |
| `request`: a URL written in the plan (secrets only as `${env:NAME}`) | `{ "name": "health", "request": { "name": "health", "url": "https://api.example.com/health" } }` |

Settings (in `defaults` or in each entry, which overrides the default):

| Key | Example | Description |
|---|---|---|
| `mode` | `"load"` / `"latency"` / `"rate"` | Load (users back to back), latency (one request per interval) or rate (requests per second). |
| `levels` | `[20, 30, 40, 50, 100]` | Simultaneous users of each stage (1–500), or requests per second in rate mode (1–5000). |
| `maxAgents` | `200` | Rate mode: most requests in flight at once; above it, requests are dropped. |
| `duration` | `"2m"` | How long each stage lasts. |
| `requests` | `2000` | Or: how many requests each stage sends (instead of `duration`). |
| `rampUp` | `"10s"` | Time to bring in the users of a stage gradually. |
| `think` | `"1s"` | Pause of each user between requests (load mode). |
| `interval` | `"2s"` | Latency mode: time between requests. |
| `timeout` | `"120s"` | Timeout of one request. |
| `abortErrorRate` | `0.5` | Stops the stage when the errors of the last 10 s pass 50%. |
| `keepAlive` | `true` | Reuse connections. |
| `slo` | see below | Pass criteria. |
| `logConnection` / `logQuery` | `"logs"` | Where to read the server logs from. |
| `label` | `"sandbox · 20→100"` | Label of the run. |

Durations use the Go format: `500ms`, `30s`, `2m`, `1m30s`.

### 3.2 Pass criteria (`slo`)

| Key | Example | Passes when |
|---|---|---|
| `p50` | `"30s"` | Half of the answers come within the time (typical time). |
| `p95` | `"50s"` | 95% of the answers come within the time. |
| `p99` | `"60s"` | 99% of the answers come within the time. |
| `jitter` | `"15s"` | The variation between consecutive answers stays within the limit (useful in latency mode). |
| `errorRate` | `0.05` | The error rate stays at or below 5%. |
| `minRps` | `1.5` | Throughput stays above 1.5 requests/s. |
| `maxDropped` | `0` | Rate mode: at most this many dropped requests per level (top level only). |
| `byScenario` | `{ "search": { "p95": "15s" } }` | Limits of their own for one scenario inside a mix. |

Criteria are checked **at every level**; a single broken one makes the test **FAILED**. With no criteria the test is
"not judged".

Example for an API that answers in 300 ms on average, some cases up to 2 s:

```json
"slo": { "p50": "500ms", "p95": "2s", "errorRate": 0.05 }
```

### 3.3 Full example

```json
{
  "name": "sandbox",
  "description": "Sandbox: the four endpoints alone and mixed",
  "defaults": {
    "levels": [10, 20, 50],
    "duration": "2m",
    "rampUp": "10s",
    "timeout": "30s",
    "abortErrorRate": 0.5,
    "logConnection": "logs",
    "slo": { "p50": "500ms", "p95": "2s", "errorRate": 0.05 }
  },
  "entries": [
    {
      "name": "mix",
      "scenarios": [
        { "scenario": "orders", "weight": 10 },
        { "scenario": "search", "weight": 40 },
        { "scenario": "auth", "weight": 30 },
        { "scenario": "extension", "weight": 20 }
      ]
    },
    { "name": "search", "scenario": "search", "slo": { "p50": "200ms", "p95": "1s", "errorRate": 0.05 } },
    { "name": "auth", "scenario": "auth" },
    {
      "name": "search-latency",
      "scenario": "search",
      "mode": "latency",
      "levels": [1],
      "interval": "2s",
      "duration": "5m",
      "slo": { "p50": "500ms", "p95": "2s", "jitter": "300ms", "errorRate": 0.05 }
    }
  ]
}
```

Progressive load up to 100 users:

```json
{ "name": "progressive", "scenarios": [ { "scenario": "search", "weight": 40 }, { "scenario": "auth", "weight": 60 } ],
  "levels": [20, 30, 40, 50, 100], "duration": "2m" }
```

---

## 4. Run a test

There are three ways:

1. **Dashboard → "Test an API in 4 steps"** (wizard): what to test, kind of test (quick check, growing load or response
   time stability), pass criteria and review.

   ![Wizard](../img/en/wizard.png)

2. **New run** (advanced form): every option of a test in four tabs (What to test, Load, Pass criteria, Identification and logs), including scenario mixes and free levels. The criteria come filled with p95 2 s and errors 5%; change them to your API's limits.

   ![New run](../img/en/new-run.png)

3. **Plans → Execute**: queues one run per entry of the plan.

Runs go into a queue and run one at a time; follow them in **Runs**.

---

## 5. Read the result

![Run detail](../img/en/run-detail.png)

- **Pass criteria strip**: each criterion with its limit, the measured value and ✓/✗.
- **Response time during the test**: each dot is one request (green ok, red triangle failed, grey warm-up not counted);
  the dark line is the typical time; the shaded band shows where 95% of the answers stay; the dashed red line is the
  limit; vertical lines mark where more users came in.
- **Levels**: numbers of each stage (requests, errors, p50/p95/p99, throughput).
- **Errors and outcomes**: errors by class and the count of the outcome fields (AUTORIZADO, NEGADO…).
- **Server logs**: time measured by the server (Kibana) and how many requests were correlated by id.
- **PDF summary** or **Full PDF**, **CSV** (summary, per second, samples) and **JUnit**; **Compare** puts runs side
  by side. Rate mode, profiles and CI: [rate-ci-and-metrics.md](rate-ci-and-metrics.md).
- **Requests** counts only the measured ones; the line under it gives the total **sent** with the warm-up, which is
  what the server logs (Kibana) show.

The **DONE** status (grey) only says the test finished; the verdict is **PASSED** (green) or **FAILED** (red).

---

## 6. Command line

```bash
# scenarios
reqfire scenario import requests.txt           # URL + JSON body, repeated
reqfire scenario list
reqfire probe auth                             # one request, with the time broken down

# plans
reqfire plan validate plans/sandbox.json      # checks the schema and the scenarios
reqfire plan import plans/sandbox.json        # stores (or replaces)
reqfire plan export sandbox

# run
reqfire run --plan sandbox
reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20,30,40,50,100 \
  --duration 2m --timeout 120s --slo-p50 500ms --slo-p95 2s --slo-error-rate 0.05 --pdf report.pdf

# against a remote console, with an API token
reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --plan sandbox
```

---

## 7. Good practices

- **Check with the Probe** before any load.
- **Timeout > slowest valid answer** (e.g. 120 s for answers of up to 50 s).
- **Long enough stages**: with answers that take 15–30 s use stages of **2 min or more**; short stages give few samples.
- **Realistic criteria**, taken from production; a limit that is too low fails everything and does not help decide.
- **Raise the load gradually** (growing `levels`) and use `abortErrorRate` to stop if the system breaks.
- **Body variants** avoid repeating the same order (and the server cache).
- **Secrets** only as a secret header, the scenario authentication or `${env:NAME}` in the plan, never as plain text in
  the plan.
