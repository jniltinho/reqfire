# Cenários e planos: guia passo a passo

> English version: [../en/scenarios-and-plans.md](../en/scenarios-and-plans.md)

Este guia mostra como cadastrar as APIs que serão testadas (**cenários**), como agrupá-las em **planos** e como rodar e
ler um teste no **Reqfire**.

- [1. Visão geral](#1-visão-geral)
  - [1.1 Cadastrar uma nova API: o fluxo completo](#11-cadastrar-uma-nova-api-o-fluxo-completo)
- [2. Cenários](#2-cenários)
  - [2.1 Importar requisições](#21-importar-requisições)
  - [2.2 Criar ou editar um cenário](#22-criar-ou-editar-um-cenário)
  - [2.3 Conferir com a Sonda](#23-conferir-com-a-sonda)
  - [2.4 Filtros de log (Kibana)](#24-filtros-de-log-kibana)
- [3. Planos](#3-planos)
  - [3.1 Estrutura do documento](#31-estrutura-do-documento)
  - [3.2 Critérios de aprovação (slo)](#32-critérios-de-aprovação-slo)
  - [3.3 Exemplo completo](#33-exemplo-completo)
- [4. Rodar um teste](#4-rodar-um-teste)
- [5. Ler o resultado](#5-ler-o-resultado)
- [6. Linha de comando](#6-linha-de-comando)
- [7. Boas práticas](#7-boas-práticas)

---

## 1. Visão geral

O caminho é sempre o mesmo: cadastrar a requisição, conferir que ela responde, decidir a carga e os critérios de
aprovação, rodar e ler o relatório.

![Da requisição ao relatório](../diagrams/workflow.pt-BR.png)

<sub>Diagrama em vetor: [workflow.pt-BR.svg](../diagrams/workflow.pt-BR.svg)</sub>

| Termo | O que é |
|---|---|
| **Cenário** | Uma requisição HTTP salva (método, URL, cabeçalhos, autenticação, corpo e verificações), repetida pelo teste. |
| **Plano** | Um documento JSON com uma lista de testes (entradas) que rodam um após o outro, com configurações comuns. |
| **Execução** | Um teste rodado: guarda as configurações, os números por segundo, as amostras e o veredito. |
| **Nível (etapa)** | Um número de usuários simultâneos mantido por um tempo, ex.: 20 usuários por 2 min. |
| **Critério de aprovação** | Limites (tempo típico, tempo de 95%, erros…) que decidem **APROVADO** ou **REPROVADO**. |

O que acontece por baixo, numa execução:

![O que acontece em uma execução](../diagrams/run-lifecycle.pt-BR.png)

<sub>Vetor: [run-lifecycle.pt-BR.svg](../diagrams/run-lifecycle.pt-BR.svg)</sub>

> Só hosts autorizados recebem carga (**Configurações → Alvos autorizados → Autorizar host** ou `reqfire target add HOST`). Teste apenas
> sistemas que você tem permissão para carregar.

### 1.1 Cadastrar uma nova API: o fluxo completo

Do endereço da API ao primeiro relatório, com o papel necessário em cada passo (imagem em 2560×1440):

![Como cadastrar uma nova API para teste de carga](../diagrams/api-onboarding.pt-BR.png)

<sub>Vetor: [api-onboarding.pt-BR.svg](../diagrams/api-onboarding.pt-BR.svg)</sub>

---

## 2. Cenários

A tela **Configuração → Cenários** lista os cenários, com os botões **Executar** (abre o formulário de execução já com
o cenário), **Editar** e o menu `…` (duplicar, exportar, excluir).

![Lista de cenários](../img/pt-BR/scenarios.png)

Cada cenário tem cinco partes, uma por aba do editor:

![Anatomia de um cenário](../diagrams/scenario-anatomy.pt-BR.png)

<sub>Vetor: [scenario-anatomy.pt-BR.svg](../diagrams/scenario-anatomy.pt-BR.svg)</sub>

### 2.1 Importar requisições

O jeito mais rápido de cadastrar várias requisições é **Importar requisições**. Cole (ou escolha um arquivo) com um bloco
por requisição: a URL numa linha e o corpo JSON logo abaixo.

```text
https://api.example.com/search/v1
{ "...": "corpo da requisição de busca" }

https://api.example.com/auth/v1
{ "...": "corpo da requisição de login" }
```

![Importar requisições](../img/pt-BR/import-requests.png)

- Cada cenário recebe o **nome do caminho da URL** (`search-v1`, `auth-v1`); renomeie e inclua as verificações, os
  campos de resultado e o filtro de log no formulário do cenário.
- Uma URL que já existe com um corpo novo vira uma nova **variante de corpo** do mesmo cenário.
- Escolha a **conexão de log** para os cenários novos (ex.: `logs`), para o relatório buscar o tempo do servidor.

### 2.2 Criar ou editar um cenário

Clique em **Novo cenário** ou em **Editar**. As abas ficam fixas no alto; o número ao lado da aba mostra quantos itens ela
tem e o ponto indica que ela está configurada.

**Requisição** — nome, descrição, método, URL, tipo, tempo limite e cabeçalhos.

![Aba Requisição](../img/pt-BR/scenario-request.png)

| Campo | Dica |
|---|---|
| Nome | Curto e sem espaços estranhos; é usado nos planos (`"scenario": "auth"`). |
| Tempo limite (segundos) | Vazio usa o padrão das Configurações (120 s). Deve ser **maior que a resposta mais lenta válida** (por exemplo, 50 s num endpoint lento de relatório), senão a resposta lenta vira erro. |
| Seguir redirecionamentos | Só dentro do mesmo host. |
| Cabeçalhos | Marque **secreto** para valores sensíveis: são criptografados e nunca mais exibidos. |

**Autenticação** — sem autenticação, token Bearer, usuário e senha (Basic) ou cookies. As credenciais são
criptografadas no banco, nunca exibidas de novo, nunca exportadas e mascaradas nas execuções e relatórios.

![Aba Autenticação](../img/pt-BR/scenario-tab1.png)

**Corpo da requisição** — uma ou mais variantes do corpo JSON. Em **rodízio** cada requisição usa a próxima variante; em
**aleatório**, uma variante sorteada. Use variantes para não repetir sempre o mesmo cliente/pedido.

> Os corpos podem trazer dados pessoais; por isso não há print desta aba.

**Verificações da resposta** — o que transforma uma resposta em "ok" ou "erro".

![Aba Verificações da resposta](../img/pt-BR/scenario-tab3.png)

| Campo | Exemplo | Efeito |
|---|---|---|
| Status esperado | `2xx`, `200`, `200-299` | Outro status conta como erro. |
| O corpo deve conter | `"success":true` | Texto que precisa aparecer na resposta. |
| Campo de id de correlação | `result.id` | Liga cada requisição ao seu documento de log no servidor (tempo do cliente × tempo do servidor). |
| Regras de validação | `success` **igual a** `true` | Operadores: igual a, diferente de, existe, contém. Quebrar uma regra conta como erro. |
| Campos de resultado | `result.status` | Um campo por linha; o relatório conta cada valor (approved, denied…). **Não** é erro. |

**Logs** — a conexão (Kibana/OpenSearch) e a consulta usadas para ler os logs do servidor depois do teste. O tempo do
servidor vem do campo de duração da conexão (ex.: `duration_seconds`). Como escrever o filtro: [2.4 Filtros de log](#24-filtros-de-log-kibana).

![Aba Logs](../img/pt-BR/scenario-tab4.png)

### 2.3 Conferir com a Sonda

Antes de qualquer carga, mande **uma** requisição pela tela **Sonda**: ela mostra o status, onde o tempo foi gasto (DNS,
conexão, TLS, primeiro byte, transferência), as verificações e os campos de resultado.

![Sonda](../img/pt-BR/probe.png)

Se a sonda falhar, o teste de carga também vai falhar: corrija o cenário primeiro.

### 2.4 Filtros de log (Kibana)

Dois campos dizem quais documentos de log do servidor pertencem ao teste:

| Onde | Campo | Para quê |
|---|---|---|
| **Configurações → Conexões de log → Editar** | **Filtro base** | Vale para tudo que é lido dessa conexão (ex.: só o parceiro `ACME`). |
| **Cenários → Editar → aba Logs** | **Filtro de log** | Quais logs são desta API (ex.: `operation:CHECKOUT`). |

Na busca, os dois são combinados: `(filtro base) AND (filtro do cenário)`. Num plano com várias APIs, os filtros das
APIs entram com `OR` entre si. O mesmo texto vai no link **abrir no console** (em **Logs do servidor durante a execução**, no resultado), então dá para conferir no Kibana.

**Escreva do jeito simples ou na sintaxe do Kibana.** Os dois campos aceitam a sintaxe de busca do Kibana (Lucene),
como na barra de busca do Discover, e também a forma simples abaixo, que o console converte antes de buscar:

| Você escreve | É buscado como | Significa |
|---|---|---|
| `provider_display = Fake Provider` | `provider_display:"Fake Provider"` | O campo é igual ao valor (pode usar `=` ou `:`). |
| `provider_display:Fake Provider` | `provider_display:"Fake Provider"` | Valor com espaços: as aspas são colocadas sozinhas. |
| `operation:REFUND,CANCEL` | `operation:(REFUND OR CANCEL)` | `,` separa **valores** do mesmo campo: basta um bater. |
| `operation:CHECKOUT; partner:ACME` | `(operation:CHECKOUT) AND (partner:ACME)` | `;` separa **filtros**: todos precisam bater. |
| `partner = ACME; provider_display = Fake Provider, Other One` | `(partner:ACME) AND (provider_display:("Fake Provider" OR "Other One"))` | Os dois juntos. |
| `path:/v1/search` | `path:"/v1/search"` | Valores com `/`, `:` e outros símbolos também ganham aspas. |

Abaixo do campo aparece **Buscado como:** com o filtro convertido, sempre que a conversão mudar alguma coisa.

**Buscar e validar os filtros.** A janela **Buscar e validar filtros de log** abre de três lugares:

| Onde | Botão | Começa com |
|---|---|---|
| **Configurações → Conexões de log**, na linha da conexão (ao lado de Testar, Editar e Excluir) | **Validar filtros** | A conexão e o filtro base salvo; o filtro da API vazio. |
| **Configurações → Conexões de log → Editar**, embaixo do filtro base | **Validar filtro** | O filtro base como está digitado, mesmo antes de salvar. Já busca ao abrir. |
| **Cenários → Editar → aba Logs**, embaixo do filtro de log | **Validar filtro** | A conexão escolhida, o filtro base dela e o filtro da API digitado. Já busca ao abrir. |

Dentro da janela tudo pode ser trocado antes de buscar de novo:

- **Conexão de log** e **Período** (última hora, 6 horas, 24 horas, 7 dias ou 30 dias);
- **Filtro base** (da conexão, vale para todas as APIs) e **Filtro da API**, com **Copiar de um cenário…** para
  trazer o filtro (e a conexão) de um cenário já cadastrado;
- **Buscado como:** mostra, enquanto você digita, o filtro exatamente como vai para o Kibana. Enter também busca.

O resultado mostra:

- quantos documentos de log batem, o período e o link **abrir no console** para a mesma busca no Kibana;
- **Documentos**, **Erros** (quantidade e %), **Tempo do servidor p50** e **p95**;
- **Documentos ao longo do tempo**: uma barra por intervalo, com a parte de erros em vermelho (passe o mouse para ver
  a hora e as quantidades);
- os níveis (INFO, ERROR…), os erros e as mensagens mais frequentes, e até 20 documentos de exemplo.

Se vier **Nenhum documento de log**, a janela sugere o que conferir: um período maior, as maiúsculas do nome do campo
e limpar um filtro de cada vez para achar qual deles tira tudo. Precisa do papel Operador ou Admin; cada busca fica
registrada na Auditoria. A busca só lê os logs: não manda nenhuma requisição para a API testada.

**O que fica como está.** Se o filtro já usa a sintaxe do Kibana, nada é mudado:

| Exemplo | Por quê |
|---|---|
| `operation:(REFUND OR CANCEL)` | Já tem parênteses e `OR`. |
| `operation:CHECKOUT AND NOT level:DEBUG` | Já usa `AND` / `NOT`. |
| `provider_display:"Fake Provider"` | Já está entre aspas. |
| `message:"tempo esgotado; tente de novo"` | `;` e `,` **dentro de aspas** são texto, não separadores. |
| `status:>=500` | Faixa de valores. |
| `name:Oper*` | Curinga (`*` e `?`) numa palavra só. |

**Cuidados**

- Sem a conversão, `operation:REFUND,CANCEL` buscaria o texto literal "REFUND,CANCEL" e voltaria **zero logs, sem
  erro**. Se o resultado de logs vier vazio, confira o **Buscado como:** e teste o mesmo filtro no Kibana.
- O nome do campo é o do Kibana, com maiúsculas e minúsculas iguais (`provider_display`, não
  `providerinterface_display`).
- Curinga dentro de um valor com espaços (`Fake P*`) vira texto entre aspas e perde o efeito: use
  `provider_display:Fake*` ou a sintaxe do Kibana.

---

## 3. Planos

Um plano junta vários testes num documento só, para rodar sempre o mesmo conjunto (ex.: "todos os endpoints da API, sozinhos
e misturados"). A tela **Configuração → Planos** lista os planos com **Executar**, **Editar**, **Baixar** e **Excluir**;
**Novo plano** e **Importar JSON** ficam no alto.

![Lista de planos](../img/pt-BR/plans.png)

O editor valida o JSON enquanto você digita e mostra cada erro com o caminho do campo (ex.: `$.entries[2].levels`). À
direita há um resumo das opções.

![Editor de plano](../img/pt-BR/plan-editor.png)

### 3.1 Estrutura do documento

![Estrutura de um plano](../diagrams/plan-structure.pt-BR.png)

<sub>Vetor: [plan-structure.pt-BR.svg](../diagrams/plan-structure.pt-BR.svg)</sub>

| Chave | Obrigatória | Descrição |
|---|---|---|
| `name` | sim | 1 a 64 letras, dígitos, espaço, ponto, hífen ou sublinhado. |
| `description` | não | Texto livre. |
| `version` | não | Sobe sozinha a cada gravação. |
| `defaults` | não | Configurações comuns a todas as entradas. |
| `entries` | sim | Lista de testes; **cada entrada vira uma execução**. |

Cada entrada tem **um** destes alvos:

| Alvo | Exemplo |
|---|---|
| `scenario` — um cenário cadastrado | `{ "name": "auth", "scenario": "auth" }` |
| `scenarios` — mistura com pesos (parcela das requisições) | `{ "name": "mix", "scenarios": [{ "scenario": "search", "weight": 40 }, { "scenario": "auth", "weight": 60 }] }` |
| `request` — uma URL escrita no plano (segredos só como `${env:NOME}`) | `{ "name": "health", "request": { "name": "health", "url": "https://api.example.com/health" } }` |

Configurações (em `defaults` ou em cada entrada, que sobrescreve o padrão):

| Chave | Exemplo | Descrição |
|---|---|---|
| `mode` | `"load"` / `"latency"` / `"rate"` | Carga (usuários sem pausa), latência (uma requisição por intervalo) ou taxa (requisições por segundo). |
| `levels` | `[20, 30, 40, 50, 100]` | Usuários simultâneos de cada etapa (1–500), ou requisições por segundo no modo taxa (1–5000). |
| `maxAgents` | `200` | Modo taxa: máximo de requisições em andamento ao mesmo tempo; acima disso, são descartadas. |
| `duration` | `"2m"` | Quanto dura cada etapa. |
| `requests` | `2000` | Ou: quantas requisições cada etapa envia (no lugar de `duration`). |
| `rampUp` | `"10s"` | Tempo para colocar os usuários da etapa, aos poucos. |
| `think` | `"1s"` | Pausa de cada usuário entre requisições (modo carga). |
| `interval` | `"2s"` | Modo latência: tempo entre requisições. |
| `timeout` | `"120s"` | Tempo limite de cada requisição. |
| `abortErrorRate` | `0.5` | Para a etapa se os erros dos últimos 10 s passarem de 50%. |
| `keepAlive` | `true` | Reusar conexões. |
| `slo` | ver abaixo | Critérios de aprovação. |
| `logConnection` / `logQuery` | `"logs"` | De onde ler os logs do servidor. |
| `label` | `"sandbox · 20→100"` | Rótulo da execução. |

Durações usam o formato Go: `500ms`, `30s`, `2m`, `1m30s`.

### 3.2 Critérios de aprovação (`slo`)

| Chave | Exemplo | Passa quando |
|---|---|---|
| `p50` | `"30s"` | Metade das respostas fica dentro do tempo (tempo típico). |
| `p95` | `"50s"` | 95% das respostas ficam dentro do tempo. |
| `p99` | `"60s"` | 99% das respostas ficam dentro do tempo. |
| `jitter` | `"15s"` | A variação entre respostas seguidas fica dentro do limite (útil no modo latência). |
| `errorRate` | `0.05` | A taxa de erros fica em até 5%. |
| `minRps` | `1.5` | A vazão fica acima de 1,5 requisição/s. |
| `maxDropped` | `0` | Modo taxa: no máximo essa quantidade de requisições descartadas por nível (só no `slo` principal). |
| `byScenario` | `{ "search": { "p95": "15s" } }` | Limites próprios de um cenário dentro de uma mistura. |

Os critérios são avaliados **em cada etapa**; basta um falhar para o teste ser **REPROVADO**. Sem nenhum critério o
teste fica "não avaliado".

Exemplo para uma API que responde em 300 ms em média, com alguns casos de até 2 s:

```json
"slo": { "p50": "500ms", "p95": "2s", "errorRate": 0.05 }
```

### 3.3 Exemplo completo

```json
{
  "name": "sandbox",
  "description": "Sandbox: os quatro endpoints sozinhos e misturados",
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

Carga progressiva até 100 usuários:

```json
{ "name": "progressiva", "scenarios": [ { "scenario": "search", "weight": 40 }, { "scenario": "auth", "weight": 60 } ],
  "levels": [20, 30, 40, 50, 100], "duration": "2m" }
```

---

## 4. Rodar um teste

Há três caminhos:

1. **Painel → "Teste uma API em 4 passos"** (Wizard): o que testar, tipo de teste (verificação rápida, carga crescente
   ou estabilidade do tempo de resposta), critérios de aprovação e revisão.

   ![Wizard](../img/pt-BR/wizard.png)

2. **Nova execução** (formulário avançado): todas as opções de um teste em quatro abas (O que testar, Carga, Critérios de aprovação, Identificação e logs), inclusive mistura de cenários e níveis livres. Os critérios já vêm preenchidos com p95 2 s e erros 5%; troque pelos limites da sua API.

   ![Nova execução](../img/pt-BR/new-run.png)

3. **Planos → Executar**: enfileira uma execução para cada entrada do plano.

As execuções entram numa fila e rodam uma de cada vez; acompanhe em **Execuções**.

---

## 5. Ler o resultado

![Detalhe de uma execução](../img/pt-BR/run-detail.png)

- **Faixa do critério de aprovação**: cada critério com o limite, o valor medido e ✓/✗.
- **Tempo de resposta durante o teste**: cada ponto é uma requisição (verde ok, triângulo vermelho falha, cinza
  aquecimento que não conta); a linha escura é o tempo típico; a faixa sombreada mostra onde ficam 95% das respostas; a
  linha tracejada vermelha é o limite; linhas verticais marcam a entrada de mais usuários.
- **Níveis**: números de cada etapa (requisições, erros, p50/p95/p99, vazão).
- **Erros e resultados**: erros por classe e contagem dos campos de resultado (AUTORIZADO, NEGADO…).
- **Logs do servidor**: tempo medido pelo servidor (Kibana) e quantas requisições foram correlacionadas pelo id.
- **PDF resumido** ou **PDF completo**, **CSV** (resumo, por segundo, amostras) e **JUnit**; **Comparar** coloca
  execuções lado a lado. Modo taxa, perfis e CI: [taxa-ci-e-metricas.md](taxa-ci-e-metricas.md).
- **Requisições** conta só as medidas; a linha abaixo dá o total **enviado** com o aquecimento, que é o que aparece
  nos logs do servidor (Kibana).

A situação **CONCLUÍDA** (cinza) só diz que o teste terminou; o veredito é **APROVADO** (verde) ou **REPROVADO**
(vermelho).

---

## 6. Linha de comando

```bash
# cenários
reqfire scenario import requisicoes.txt        # URL + corpo JSON, repetidos
reqfire scenario list
reqfire probe auth                             # uma requisição, com o tempo detalhado

# planos
reqfire plan validate planos/sandbox.json     # confere esquema e cenários
reqfire plan import planos/sandbox.json       # grava (ou substitui)
reqfire plan export sandbox

# rodar
reqfire run --plan sandbox
reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20,30,40,50,100 \
  --duration 2m --timeout 120s --slo-p50 500ms --slo-p95 2s --slo-error-rate 0.05 --pdf relatorio.pdf

# contra um servidor remoto, com token de API
reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --plan sandbox
```

---

## 7. Boas práticas

- **Confira com a Sonda** antes de qualquer carga.
- **Tempo limite > resposta mais lenta válida** (ex.: 120 s para respostas de até 50 s).
- **Duração suficiente**: com respostas que levam de 15 a 30 s, use etapas de **2 min ou mais**; etapas curtas dão poucas amostras.
- **Critérios realistas**, tirados de produção; um limite baixo demais reprova tudo e não ajuda a decidir.
- **Suba a carga aos poucos** (`levels` crescentes) e use `abortErrorRate` para parar se o sistema cair.
- **Variantes de corpo** evitam repetir sempre o mesmo pedido (e o cache do servidor).
- **Segredos** só como cabeçalho secreto, autenticação do cenário ou `${env:NOME}` no plano — nunca em texto no plano.
