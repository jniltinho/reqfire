# Modo taxa, perfis, relatórios, CI e métricas

Este guia cobre o modo **taxa** (requisições por segundo), os **perfis de teste** prontos, os dois **PDFs**, o
**JUnit XML** para pipelines de CI e as **métricas Prometheus** do console.

---

## 1. Modo taxa (requisições por segundo)

Nos modos carga e latência cada usuário só manda a próxima requisição depois da resposta. Se o servidor fica lento,
o teste também fica lento e manda **menos** carga, escondendo a própria degradação.

No modo **taxa** cada nível é uma **taxa alvo**, de 1 a 5000 req/s. As requisições saem em **instantes fixos**, por
mais lentas que sejam as respostas:

- Os agentes são criados conforme a necessidade, até o **máximo de agentes** (`maxAgents`, de 1 a 500; o padrão é o
  limite configurado).
- Uma requisição cujo instante chega com todos os agentes ocupados é **descartada**: não é enviada nem fica numa
  fila. Ela é contada por nível e por segundo, e a execução recebe um aviso. O mesmo vale para uma requisição com
  mais de 1 s de atraso porque o gerador travou.
- As requisições descartadas não entram nas requisições, nos erros nem nos percentis.
- A **rampa de subida** aumenta a taxa de 0 até o alvo de forma linear; o que sai durante a rampa é aquecimento.
- O resumo de cada nível mostra a **taxa alvo**, a vazão atingida, as **descartadas** e o **pico de agentes**.

Critério de aprovação próprio: `maxDropped`, o máximo de descartadas por nível (`0` = a taxa alvo precisa ser
atingida). Ele vale só no modo taxa e só no `slo` principal, não em `byScenario`.

```bash
# 20, 50 e 100 req/s, 2 min cada, no máximo 200 requisições em andamento, nenhuma descartada
reqfire run --scenario search --rate 20,50,100 --duration 2m --max-agents 200 --slo-max-dropped 0
```

Num plano:

```json
{ "name": "search-taxa", "scenario": "search", "mode": "rate", "levels": [20, 50, 100], "maxAgents": 200,
  "duration": "2m", "rampUp": "15s", "slo": { "p95": "50s", "maxDropped": 0 } }
```

> Níveis acima de 500 só são aceitos quando o modo efetivo da entrada é `rate`.

## 2. Perfis de teste

Os perfis preenchem níveis, duração e rampa a partir de um valor base **B** (usuários ou req/s). Tudo continua
editável depois.

| Perfil | Níveis | Duração por nível | Rampa | Para quê |
|---|---|---|---|---|
| `smoke` (fumaça) | 1 | 30 s | — | Conferir que o cenário funciona |
| `load` (carga) | B | 5 min | 30 s | A carga esperada |
| `stress` (estresse) | B/2, B, 2B, 3B, 4B | 2 min | 15 s | Achar o limite |
| `spike` (pico) | B, 5B, B | 1 min | sem rampa | Um pico repentino e a volta |
| `soak` (resistência) | B | 30 min | 1 min | Degradação e vazamentos |

```bash
reqfire run --scenario search --profile stress --agents 20     # 10, 20, 40, 60, 80 usuários
reqfire run --scenario search --profile spike --rate 20        # 20 → 100 → 20 req/s
```

No console, em **Nova execução → Carga**, os botões de perfil usam o primeiro nível escolhido como base (ou 10).
A API é `GET /api/profiles?base=20&mode=rate`.

## 3. Requisições do aquecimento e os logs do servidor (Kibana)

O KPI **Requisições**, o PDF e o CSV contam só as requisições **medidas**. As da **rampa de subida** (aquecimento)
ficam fora das estatísticas, mas **chegam ao servidor** e aparecem nos logs. Para comparar com o Kibana, use o
total **enviado**:

> enviadas = medidas + aquecimento

Exemplo real: 1.897 medidas + 254 de aquecimento = 2.151 enviadas; o Kibana mostrou 2.148 a 2.154, conforme a
janela. As diferenças pequenas vêm das bordas da janela: o servidor grava o log depois de responder (até 1 a 2 s
após o fim), e a busca dos logs usa a margem da conexão (30 s antes e depois), que pode pegar outro tráfego.

O console mostra "N enviadas, W no aquecimento" abaixo do KPI e **Requisições enviadas** na aba Logs do servidor.
O CSV de resumo tem a coluna `warmup`.

## 4. Relatórios em PDF: resumido e completo

| | Resumido | Completo |
|---|---|---|
| Para quem | Gestão, revisão rápida, anexar num chamado | Quem analisa e investiga |
| Conteúdo | Veredito, alvo, critérios, principais resultados, tabela por nível, percentis, p95 e vazão ao longo do tempo | Quatro partes: **1. visão executiva**; **2. análise de desempenho** (capacidade e ponto de saturação pela escala entre níveis e pela Lei de Little, estabilidade segundo a segundo, saúde do gerador de carga); **3. baixo nível** (fases do tempo DNS/conexão/TLS/TTFB/transferência, distribuição completa, distribuição acumulada, carga útil, corpos usados, códigos de status, erros, resultados de negócio, logs do servidor); **4. anexo** (configuração completa com segredos mascarados, critérios configurados, versão e glossário) |
| Tamanho | ~2 páginas | 10 a 15 páginas |

No console: botões **PDF resumido** e **PDF completo** no detalhe da execução. Na linha de comando:

```bash
reqfire report 7 --kind summary -o run-7-resumo.pdf
reqfire report 7 -o run-7.pdf                         # --kind full é o padrão
reqfire run --scenario search --agents 10 --duration 1m --pdf resumo.pdf --pdf-kind summary
```

API: `GET /api/runs/7/report.pdf?kind=summary|full&lang=pt-BR`.

## 5. JUnit XML para pipelines de CI

Cada execução vira uma `testsuite`; cada critério de cada nível vira um `testcase`, com uma falha
"medido X, limite Y" quando não passa. Uma execução interrompida, cancelada ou abortada falha sempre.

```bash
reqfire run --plan sandbox --junit resultados.xml
reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --plan sandbox --junit resultados.xml
```

O código de saída continua sendo a fonte da verdade (`0` aprovado, diferente de zero reprovado ou com erro). Com
Ctrl-C, todas as execuções aceitas são canceladas e o arquivo é escrito mesmo assim.

No console: botão **JUnit** no detalhe da execução; API `GET /api/runs/:id/report.xml` (409 enquanto roda).

## 6. Métricas Prometheus

`GET /api/metrics` devolve o formato de texto do Prometheus (0.0.4). Exige um token com permissão de leitura e não
gera registro de auditoria.

- `reqfire_runs{status="..."}`: execuções por situação.
- `reqfire_live_*`: cada execução em andamento, do último segundo completo: `level`, `rps`,
  `errors_per_second`, `dropped_per_second` e `p95_seconds`.
- `reqfire_last_*{plan,entry}`: o último resultado terminado de cada plano e entrada: `rps`, `error_rate`,
  `p95_seconds`, `passed` (1 aprovado, 0 reprovado) e `ended_timestamp_seconds`; no máximo 200 séries.

```yaml
scrape_configs:
  - job_name: reqfire
    metrics_path: /api/metrics
    scheme: http
    authorization:
      credentials_file: /etc/prometheus/reqfire.token   # reqfire token create <usuário> prometheus
    static_configs:
      - targets: ["console:8080"]
```
