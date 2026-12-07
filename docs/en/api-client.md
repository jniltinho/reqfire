# API Client: manual requests, collections and realtime

> Versão em português: [../pt-BR/cliente-de-api.md](../pt-BR/cliente-de-api.md)

The **API Client** menu is for testing an API by hand, one request at a time, like Postman, Hoppscotch or HTTPie.
It is not a load test: nothing is repeated and no pass criteria apply. Use it to explore an endpoint, check a login
flow, or try a request before you turn it into a load scenario.

- [1. The submenus](#1-the-submenus)
- [2. Where requests go](#2-where-requests-go)
- [3. Environments and variables](#3-environments-and-variables)
- [4. Secrets bound to hosts](#4-secrets-bound-to-hosts)
- [5. Cookie sessions](#5-cookie-sessions)
- [6. Collections, runs, import and export](#6-collections-runs-import-and-export)
- [7. From a request to the Probe or a scenario](#7-from-a-request-to-the-probe-or-a-scenario)
- [8. Limits](#8-limits)
- [9. Command line: `http` and `collection`](#9-command-line-http-and-collection)

---

## 1. The submenus

| Submenu | What it does |
|---|---|
| **REST** | Tabs of requests: method, URL, query parameters, headers, body (JSON, text, XML, URL-encoded form, multipart with files), authorization (none, inherit, bearer, basic, API key), tests and captures. The answer shows status, time broken down (DNS, connect, TLS, server, download), size, a foldable JSON tree, headers, cookies and the tests. **Preview** shows exactly what will be sent (secrets masked); **Snippet** writes it as cURL, HTTPie, Go, fetch or Python. |
| **GraphQL** | Query, variables and operation name, with the schema loaded by introspection. |
| **Realtime** | WebSocket and Server-Sent Events sessions with a log of every message, its direction, time and size, and why the session ended. |
| **Collections** | Requests saved in collections and folders, with authorization and headers inherited from the collection or folder. **Run** sends each request once, in order. |
| **Environments** | Variables for `{{name}}`, one environment active per tab, plus a global environment that always applies. |
| **History** | Every request you sent (masked), to reopen in a tab. It is kept for 90 days by default (Settings → Retention). |

Viewers see the history read-only. Operators and administrators can send requests.

## 2. Where requests go

The **server** sends every request, not your browser. CORS does not apply, and you can cancel a request while it waits.

By default a request may only go to an **authorized target**, the same list the load tests use (**Settings → Authorized
targets** or `reqfire target add HOST`). An administrator can instead tick **Settings → API client → Let the API
client reach any host**. Then the API client sends to any address typed, without authorizing the host first. Load
runs, and the Probe of a scenario or a URL, still need authorized targets.

Whatever the setting:

- only `http`, `https`, `ws` and `wss` are allowed;
- loopback (`localhost`, `127.0.0.1`), link-local and the cloud metadata address (`169.254.169.254`) are refused,
  unless that exact address is an authorized target;
- proxies from the environment are never used, and redirects are followed only to the same host;
- every attempt is audited with its method, host and path (never the query, headers or body).

## 3. Environments and variables

Write `{{name}}` anywhere in the URL, a header, the body or the authorization. A variable is looked up in the tab's
environment first, then in the global one. The built-in placeholders `{{uuid}}`, `{{seq}}`, `{{now}}`,
`{{randInt}}` and `{{agent}}` are generated once per request, so the preview shows the same value that is sent.

**Captures** copy a value from a JSON answer into a variable. For example, `access_token` after a login goes into
`{{token}}`, which the next request uses.

## 4. Secrets bound to hosts

Mark a variable, a header or an authorization value as **secret**. It is then encrypted in the database and never shown
again (it reads "stored"), and it is sent only to the hosts it is bound to. A secret variable is bound to the host of
`base_url` when you save it. A request that would carry it to another host is refused before anything is sent.

Secrets never appear in the history, the audit, snippets (they become placeholders such as `<token>`) or exports.
The tabs kept in your browser never hold typed secret values or credential headers, and they are forgotten when you
sign out.

## 5. Cookie sessions

Give a tab a **cookie session** name and the cookies the answers set are kept server-side under that name. They are
then sent with the next requests of any tab that uses the same session. Sessions belong to you, expire after 24 hours
unused, and can be inspected or cleared in the cookies dialog.

## 6. Collections, runs, import and export

- **Import** cURL or HTTPie commands (pasted), a Postman v2.1 collection, an OpenAPI 3 document or a Hoppscotch
  collection, up to 10 MiB. Scripts are never run (the report lists them), remote `$ref` are not fetched, and
  upload files must be attached again.
- **Run** a collection or a folder: each request is sent once, in order. Captures feed the following requests, and the
  results appear as they arrive. **Stop** ends it before the next request. You can choose to stop at the first failure.
- **Export** as Postman v2.1 or Hoppscotch JSON. Secret values are left out.

## 7. From a request to the Probe or a scenario

- **Open in Probe** repeats the request as prepared (the same bytes) and shows the time of each repetition. It follows
  the API client's destination rules.
- **Save as scenario** turns a REST tab into a load-test scenario. Environment variables are resolved and the
  built-ins kept. A bearer or basic authorization becomes the scenario's sealed authorization, and a secret header
  stays secret. Anything scenarios cannot hold is refused with one reason per field. That covers a multipart body,
  checks other than status and JSON path, an API key in the query, and a secret that would land in the URL or the body.

## 8. Limits

Settings → API client, each with its default:

| Limit | Default |
|---|---|
| Response read | 5 MiB (at most 50 MiB): above it the answer is cut and marked as truncated |
| Request body and uploads | 10 MiB |
| Longest timeout | 2 minutes (at most 5) |
| Requests waiting at once, per user | 5 |
| Requests in one collection run | 200 |
| Realtime session | 10 minutes, 1000 messages, 3 open sessions per user; one message at most 1 MiB |
| Any host | off |

## 9. Command line: `http` and `collection`

`reqfire http` sends one request with HTTPie's syntax. It follows the same rules, audit and history as the console.

```bash
reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7   # JSON body {"name":"ana","age":30}
reqfire http api.example.org/items page==2                           # query parameter
reqfire http --form POST api.example.org/upload title=q3 doc@report.pdf
reqfire http --env staging GET '{{base_url}}/health'
reqfire http --offline POST api.example.org/a x=1                    # print it, send nothing
reqfire http -A bearer -a "$TOKEN" --check-status api.example.org/me
reqfire http -v --timing api.example.org/                            # request too, and the time per phase
```

Items: `name=value` (string field), `name:=json` (raw JSON), `name==value` (query), `Header:value`, `field@file`
(file part), `name=@file` / `name:=@file` (field read from a file). A body can also come from `@file` or be piped on
stdin (`echo '{"a":1}' | reqfire http POST …`); a terminal or any other kind of stdin is never read.

Exit codes: **0** an answer came back (any status), **1** transport error or refusal, **2** timeout. With
`--check-status`: **3** for 3xx (not followed), **4** for 4xx, **5** for 5xx.

`reqfire collection` works on collections:

```bash
reqfire collection list
reqfire collection run Shop --env staging                 # exit 1 if a request fails or a check does not pass
reqfire collection run "Shop/Users" --stop-on-failure     # one folder
reqfire collection import postman.json                    # the format is detected (--format to force it)
reqfire collection export Shop --format hoppscotch -o .   # writes Shop.hoppscotch.json
```

Locally, the commands act on the data directory as the operating-system user (`cli:<user>` in the audit; no history).
With `--server URL --token TOKEN` (or `REQFIRE_SERVER` / `REQFIRE_TOKEN`), they act on a running console as the
token's user, with that user's history and cookie sessions. Collection runs are streamed as they go.
