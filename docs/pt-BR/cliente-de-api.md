# Cliente de API: requisições manuais, coleções e tempo real

> English version: [../en/api-client.md](../en/api-client.md)

O menu **Cliente de API** serve para testar uma API manualmente, uma requisição por vez, como no Postman, no Hoppscotch ou
no HTTPie. Não é um teste de carga: nada é repetido e não há critérios de aprovação. Use-o para explorar um endpoint,
conferir um fluxo de login ou experimentar uma requisição antes de transformá-la em cenário de carga.

- [1. Os submenus](#1-os-submenus)
- [2. Para onde as requisições vão](#2-para-onde-as-requisições-vão)
- [3. Ambientes e variáveis](#3-ambientes-e-variáveis)
- [4. Segredos ligados a hosts](#4-segredos-ligados-a-hosts)
- [5. Sessões de cookies](#5-sessões-de-cookies)
- [6. Coleções, execução, importação e exportação](#6-coleções-execução-importação-e-exportação)
- [7. Da requisição para a Sonda ou um cenário](#7-da-requisição-para-a-sonda-ou-um-cenário)
- [8. Limites](#8-limites)
- [9. Linha de comando: `http` e `collection`](#9-linha-de-comando-http-e-collection)

---

## 1. Os submenus

| Submenu | O que faz |
|---|---|
| **REST** | Abas de requisições: método, URL, parâmetros de query, cabeçalhos, corpo (JSON, texto, XML, formulário URL-encoded, multipart com arquivos), autorização (nenhuma, herdar, bearer, basic, chave de API), testes e capturas. A resposta mostra status, tempo por fase (DNS, conexão, TLS, servidor, download), tamanho, uma árvore JSON que se recolhe, cabeçalhos, cookies e os testes. **Prévia** mostra exatamente o que será enviado (segredos mascarados); **Snippet** gera o código em cURL, HTTPie, Go, fetch ou Python. |
| **GraphQL** | Query, variáveis e nome da operação, com o schema carregado por introspecção. |
| **Tempo real** | Sessões WebSocket e Server-Sent Events, com um log de cada mensagem, sua direção, hora e tamanho, e o motivo do encerramento. |
| **Coleções** | Requisições salvas em coleções e pastas, com autorização e cabeçalhos herdados da coleção ou da pasta. **Executar** envia cada requisição uma vez, em ordem. |
| **Ambientes** | Variáveis para `{{nome}}`, um ambiente ativo por aba, além de um ambiente global que sempre vale. |
| **Histórico** | Toda requisição enviada (mascarada), para reabrir numa aba. Fica guardado por 90 dias por padrão (Configurações → Retenção). |

Visualizadores veem o histórico somente para leitura. Operadores e administradores podem enviar requisições.

## 2. Para onde as requisições vão

Quem envia cada requisição é o **servidor**, não o seu navegador. O CORS não se aplica, e você pode cancelar uma
requisição enquanto ela espera.

Por padrão, uma requisição só pode ir a um **alvo autorizado**, a mesma lista dos testes de carga (**Configurações → Alvos
autorizados** ou `reqfire target add HOST`). Em vez disso, um administrador pode marcar **Configurações → Cliente de
API → Permitir que o Cliente de API acesse qualquer host**. Assim o Cliente de API envia a qualquer endereço digitado,
sem autorizar o host antes. Testes de carga, e a Sonda de um cenário ou de uma URL, continuam exigindo alvos autorizados.

Qualquer que seja a configuração:

- só `http`, `https`, `ws` e `wss` são permitidos;
- loopback (`localhost`, `127.0.0.1`), link-local e o endereço de metadados da nuvem (`169.254.169.254`) são recusados,
  salvo se aquele endereço exato for um alvo autorizado;
- proxies do ambiente nunca são usados, e redirecionamentos só são seguidos para o mesmo host;
- toda tentativa fica na auditoria com o método, o host e o caminho (nunca a query, os cabeçalhos ou o corpo).

## 3. Ambientes e variáveis

Escreva `{{nome}}` em qualquer lugar da URL, de um cabeçalho, do corpo ou da autorização. A variável é procurada primeiro
no ambiente da aba e depois no global. Os marcadores embutidos `{{uuid}}`, `{{seq}}`, `{{now}}`, `{{randInt}}` e
`{{agent}}` são gerados uma vez por requisição, então a prévia mostra o mesmo valor que é enviado.

**Capturas** copiam um valor de uma resposta JSON para uma variável. Por exemplo, o `access_token` de um login vai
para `{{token}}`, que a requisição seguinte usa.

## 4. Segredos ligados a hosts

Marque uma variável, um cabeçalho ou um valor de autorização como **secreto**. Ele passa a ficar criptografado no banco e
nunca mais é mostrado (aparece como "guardado"), e só é enviado aos hosts a que está ligado. Uma variável secreta fica
ligada ao host de `base_url` quando você a salva. Uma requisição que a levaria a outro host é recusada antes de qualquer
envio.

Segredos nunca aparecem no histórico, na auditoria, nos snippets (viram marcadores como `<token>`) nem nas exportações.
As abas guardadas no navegador nunca têm valores secretos digitados nem cabeçalhos de credencial, e são esquecidas ao
sair.

## 5. Sessões de cookies

Dê um nome de **sessão de cookies** a uma aba e os cookies que as respostas definem ficam guardados no servidor com
esse nome. Eles vão então nas próximas requisições de qualquer aba que use a mesma sessão. As sessões são suas, expiram
após 24 horas sem uso e podem ser vistas ou limpas no diálogo de cookies.

## 6. Coleções, execução, importação e exportação

- **Importar** comandos cURL ou HTTPie (colados), uma coleção Postman v2.1, um documento OpenAPI 3 ou uma coleção
  Hoppscotch, até 10 MiB. Scripts nunca são executados (o relatório os lista), `$ref` remotos não são buscados e os
  arquivos de upload precisam ser anexados de novo.
- **Executar** uma coleção ou pasta: cada requisição é enviada uma vez, em ordem. As capturas alimentam as seguintes, e
  os resultados aparecem conforme chegam. **Parar** encerra antes da próxima requisição. Você pode escolher parar na
  primeira falha.
- **Exportar** como JSON do Postman v2.1 ou do Hoppscotch. Os valores secretos ficam de fora.

## 7. Da requisição para a Sonda ou um cenário

- **Abrir na Sonda** repete a requisição como foi preparada (os mesmos bytes) e mostra o tempo de cada repetição. Segue
  as regras de destino do Cliente de API.
- **Salvar como cenário** transforma uma aba REST num cenário de carga. As variáveis de ambiente são resolvidas e os
  marcadores embutidos mantidos. Uma autorização bearer ou basic vira a autorização selada do cenário, e um cabeçalho
  secreto continua secreto. O que os cenários não comportam é recusado com um motivo por campo. Isso inclui corpo
  multipart, testes que não sejam de status ou caminho JSON, chave de API na query, e um segredo que iria parar na URL
  ou no corpo.

## 8. Limites

Configurações → Cliente de API, cada um com seu padrão:

| Limite | Padrão |
|---|---|
| Leitura da resposta | 5 MiB (no máximo 50 MiB): acima disso a resposta é cortada e marcada como truncada |
| Corpo da requisição e uploads | 10 MiB |
| Maior timeout | 2 minutos (no máximo 5) |
| Requisições esperando ao mesmo tempo, por usuário | 5 |
| Requisições numa execução de coleção | 200 |
| Sessão em tempo real | 10 minutos, 1000 mensagens, 3 sessões abertas por usuário; cada mensagem com no máximo 1 MiB |
| Qualquer host | desligado |

## 9. Linha de comando: `http` e `collection`

`reqfire http` envia uma requisição com a sintaxe do HTTPie. Segue as mesmas regras, auditoria e histórico do console.

```bash
reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7   # corpo JSON {"name":"ana","age":30}
reqfire http api.example.org/items page==2                           # parâmetro de query
reqfire http --form POST api.example.org/upload title=q3 doc@report.pdf
reqfire http --env staging GET '{{base_url}}/health'
reqfire http --offline POST api.example.org/a x=1                    # mostra, não envia
reqfire http -A bearer -a "$TOKEN" --check-status api.example.org/me
reqfire http -v --timing api.example.org/                            # a requisição também, e o tempo por fase
```

Itens: `nome=valor` (campo texto), `nome:=json` (JSON puro), `nome==valor` (query), `Cabecalho:valor`, `campo@arquivo`
(parte de arquivo), `nome=@arquivo` / `nome:=@arquivo` (campo lido de um arquivo). O corpo também pode vir de `@arquivo`
ou por um pipe na entrada padrão (`echo '{"a":1}' | reqfire http POST …`); um terminal ou outro tipo de entrada
padrão nunca é lido.

Códigos de saída: **0** veio uma resposta (qualquer status), **1** erro de transporte ou recusa, **2** timeout. Com
`--check-status`: **3** para 3xx (não seguido), **4** para 4xx, **5** para 5xx.

`reqfire collection` trabalha com coleções:

```bash
reqfire collection list
reqfire collection run Loja --env staging                 # sai com 1 se uma requisição falhar ou um teste não passar
reqfire collection run "Loja/Usuarios" --stop-on-failure  # uma pasta
reqfire collection import postman.json                    # o formato é detectado (--format para forçar)
reqfire collection export Loja --format hoppscotch -o .   # grava Loja.hoppscotch.json
```

Localmente, os comandos atuam no diretório de dados como o usuário do sistema operacional (`cli:<usuario>` na
auditoria; sem histórico). Com `--server URL --token TOKEN` (ou `REQFIRE_SERVER` / `REQFIRE_TOKEN`), atuam num
console em execução como o usuário do token, com o histórico e as sessões de cookies dele. As execuções de coleção chegam
conforme acontecem.
