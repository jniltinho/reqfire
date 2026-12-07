# Examples

Files to import, so a new installation has something to run. They call public test APIs
([httpbin.org](https://httpbin.org) and [JSONPlaceholder](https://jsonplaceholder.typicode.com)): these are shared
services, so the examples keep the load low. For a real load test use your own API, or `reqfire mock`, which serves a
fake JSON API on your machine.

| File | What it is | Console | Command line |
|---|---|---|---|
| [`seed/requests.txt`](seed/requests.txt) | Five requests: a URL line, then its JSON body (no body = GET) | **Scenarios → Import requests** | `reqfire seed examples/seed` |
| [`plan.json`](plan.json) | A test plan over those scenarios: one alone, a mix, a latency check and a plain URL | **Plans → Import JSON** | `reqfire plan import examples/plan.json` |
| [`collection.postman.json`](collection.postman.json) | A Postman v2.1 collection for the API client: folders, variables, a JSON body, a bearer token | **API client → Import** | `reqfire collection import examples/collection.postman.json` |

## From nothing to a first report

```bash
reqfire seed examples/seed                 # 5 scenarios, their hosts as authorized targets, and the "seed" plan
reqfire plan import examples/plan.json
reqfire probe get                          # one request, with the time broken down
reqfire run --plan public-apis --pdf report.pdf
```

`seed` names each scenario after its URL path: `get`, `post`, `posts`, `todos-1` and `delay-1`. Load is only sent to
authorized hosts; `seed` authorizes the hosts of the file, and **Settings → Authorized targets** lists them.

## Try a real load, locally

```bash
reqfire mock --addr 127.0.0.1:9090 &       # any path answers {"success", "id", "status"}
reqfire target add 127.0.0.1
reqfire run --url http://127.0.0.1:9090/orders --agents 10,20,50 --duration 30s --slo-p95 500ms
```
