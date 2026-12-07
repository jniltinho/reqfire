<p align="center">
  <a href="https://github.com/jniltinho/reqfire/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jniltinho/reqfire?sort=semver&color=blue&label=release"></a>
  <a href="https://github.com/jniltinho/reqfire/pkgs/container/reqfire"><img alt="Imagem" src="https://img.shields.io/badge/ghcr.io-reqfire-blue?logo=docker&logoColor=white"></a>
  <img alt="Go" src="https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="Vue" src="https://img.shields.io/badge/vue-3-42b883?logo=vuedotjs&logoColor=white">
</p>

<p align="center">
  <a href="#-início-rápido">Início rápido</a> ·
  <a href="#-recursos">Recursos</a> ·
  <a href="#-telas">Telas</a> ·
  <a href="docs/README.md">Documentação</a> ·
  <a href="README.md">English</a>
</p>

# Reqfire (`reqfire`)

**Testes de carga e cliente de API para APIs HTTP, num único binário Go — aplicativo desktop, console web e linha
de comando. Envie uma requisição como no Postman ou no HTTPie e depois coloque carga nela: latência, jitter, critérios de
aprovação, correlação com os logs do servidor e relatórios PDF/CSV.**

Um único binário Go com o console embutido. Cadastre as requisições a testar, escolha quantos usuários simultâneos e por quanto
tempo, e receba um veredito: **APROVADO** ou **REPROVADO** pelos limites que você definiu.

## ✨ Recursos

- 🚦 **Modos carga e latência** — de 1 a 500 usuários simultâneos por nível (opções 10 → 500), níveis
  progressivos, rampa de subida, pausa entre requisições, ou uma requisição por intervalo para medir o jitter.
- 🎯 **Modo taxa** — de 1 a 5000 requisições por segundo por nível, em instantes fixos, por mais lentas que sejam
  as respostas; requisições que encontram todos os agentes ocupados são descartadas e contadas, nunca enfileiradas.
- 🧪 **Perfis de teste** — fumaça, carga, estresse, pico e resistência a partir de um valor base.
- ✅ **Critérios de aprovação** — p50, p95, p99, jitter, taxa de erros, vazão mínima e requisições descartadas,
  avaliados em cada nível, também por cenário dentro de uma mistura.
- 🤖 **CI e monitoramento** — JUnit XML por execução (`--junit`) e métricas Prometheus em `/api/metrics`.
- 🧩 **Cenários e planos** — requisições salvas com autenticação (bearer, basic, cookies), variantes de corpo,
  regras de resposta e contagem de resultados; planos JSON validados campo a campo.
- 🔎 **Tempo do cliente × do servidor** — lê os logs do servidor no Kibana / OpenSearch depois do teste e liga cada
  requisição ao seu documento de log por um id de correlação.
- 📈 **Gráficos ao vivo e relatórios** — tempo de resposta durante o teste, vazão e erros por segundo, níveis lado a
  lado, comparação de execuções, PDF resumido ou completo e CSV (português e inglês).
- 🧙 **Simples para quem começa** — um assistente de 4 passos no painel; um formulário avançado para o resto.
- 🧭 **Cliente de API** — requisições manuais como no Postman ou no HTTPie: abas REST e GraphQL, WebSocket e SSE,
  coleções executadas uma vez em ordem, ambientes com `{{variáveis}}`, segredos ligados aos seus hosts, sessões de
  cookies, histórico, importação (cURL, HTTPie, Postman, OpenAPI, Hoppscotch) e snippets. Transforme uma requisição em
  cenário de carga com um clique: [docs/pt-BR/cliente-de-api.md](docs/pt-BR/cliente-de-api.md).
- 🔐 **Feito para equipe** — papéis (administrador, operador, leitor), tokens de API, auditoria, segredos
  criptografados e nunca mais exibidos, e carga só para hosts autorizados.

## 🚀 Início rápido

### Desktop (Linux e Windows)

Baixe o arquivo do seu sistema na [última release](https://github.com/jniltinho/reqfire/releases/latest) e inicie
sem nenhum comando: o console abre na sua própria janela, servindo só esta máquina. A primeira partida pede que você
escolha a senha do administrador; Configurações → Rede pode servir o console para a rede local.

| Sistema | Arquivo | Iniciar |
|---|---|---|
| Linux x86-64 | `reqfire-<versão>-x86_64.AppImage` | `chmod +x reqfire-*.AppImage && ./reqfire-*.AppImage` |
| Linux x86-64 | `reqfire_<versão>_linux_amd64.tar.gz` | `./reqfire` |
| Windows 10/11 | `reqfire_<versão>_windows_amd64.zip` | duplo clique em `reqfire.exe` |

No Linux a janela usa o GTK 4 e o WebKitGTK 6.0 do sistema (`sudo apt install libgtk-4-1 libwebkitgtk-6.0-4`); no
Windows, o WebView2 que o Windows 11 já traz. Mais detalhes, e onde ficam os dados:
[docs/pt-BR/desktop.md](docs/pt-BR/desktop.md).

### Docker (um console para a equipe)

```bash
docker run -d --name reqfire -p 127.0.0.1:8080:8080 -v reqfire-data:/data ghcr.io/jniltinho/reqfire:latest
docker exec reqfire cat /data/admin-password.txt     # a senha gerada do "admin"
```

Abra <http://localhost:8080> e entre como `admin`. Ou use o [`docker-compose.yaml`](docker-compose.yaml):
`docker compose up -d`.

### Binário como servidor (Linux ou Windows)

O mesmo arquivo é o console web e a linha de comando: baixe o arquivo do seu sistema na
[última release](https://github.com/jniltinho/reqfire/releases/latest) (`linux_amd64`, `linux_arm64`,
`windows_amd64`) e confira com o `checksums.txt`. Um único processo serve o console e roda os testes:

```bash
tar -xzf reqfire_*_linux_amd64.tar.gz
REQFIRE_ADMIN_PASSWORD='escolha-uma' ./reqfire serve      # → http://127.0.0.1:8080
```

No Windows: [rodar sem Docker](docs/pt-BR/windows.md) (PowerShell, tarefa na inicialização, firewall).

### Primeiro teste

1. **Configurações → Alvos autorizados**: autorize o host que pode receber carga.
2. **Cenários → Importar requisições**: cole a URL e o corpo JSON (ou crie um cenário).
3. **Sonda**: mande uma requisição e confira que ela responde.
4. **Painel → Teste uma API em 4 passos**, ou **Nova execução**, ou **Planos → Executar**.

Sem uma API à mão? Em [examples/](examples/README.md) há arquivos de requisições, um plano e uma coleção prontos
para importar, sobre APIs públicas de teste: `reqfire seed examples/seed`.

O guia passo a passo, com prints e diagramas, está em [docs/](docs/README.md).

## 📸 Telas

| Detalhe da execução | Editor de cenário |
|---|---|
| ![Detalhe da execução](docs/img/pt-BR/run-detail.png) | ![Editor de cenário](docs/img/pt-BR/scenario-tab3.png) |
| **Assistente** | **Editor de plano** |
| ![Assistente](docs/img/pt-BR/wizard.png) | ![Editor de plano](docs/img/pt-BR/plan-editor.png) |

## 🖥️ Linha de comando

```bash
reqfire run --scenario auth --agents 10,20,50 --duration 2m --slo-p50 500ms --slo-p95 2s --slo-error-rate 0.05
reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20,30,40,50,100 --duration 2m --pdf relatorio.pdf
reqfire run --plan sandbox --junit resultados.xml
reqfire run --scenario search --rate 20,50,100 --duration 2m --max-agents 200 --slo-max-dropped 0
reqfire run --scenario search --profile spike --rate 20   # 20 → 100 → 20 req/s
reqfire report 7 --kind summary                         # PDF resumido; --kind full (padrão) com todas as seções
reqfire probe search                                   # uma requisição, com o tempo detalhado
reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --plan sandbox
reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7   # uma requisição manual, sintaxe do HTTPie
reqfire collection run Loja --env staging                            # uma coleção uma vez; sai com 1 se um teste falhar
```

`reqfire --help` lista todos os comandos: `desktop`, `serve`, `run`, `probe`, `http`, `collection`, `scenario`, `plan`, `runs`, `report`,
`user`, `token`, `target`, `conn`, `seed`, `mock`, `healthcheck`, `version`. Modo taxa, perfis, PDFs, JUnit e
Prometheus: [docs/pt-BR/taxa-ci-e-metricas.md](docs/pt-BR/taxa-ci-e-metricas.md). `http` e `collection`:
[docs/pt-BR/cliente-de-api.md](docs/pt-BR/cliente-de-api.md#9-linha-de-comando-http-e-collection).

## ⚙️ Configuração

As configurações de partida vêm de um arquivo TOML (`-c config.toml`) ou de variáveis `REQFIRE_*`; o resto (alvos,
conexões de log, limites, padrões, marca do relatório) é editado em **Configurações**.

| Variável | Padrão | Significado |
|---|---|---|
| `REQFIRE_ADDR` | `127.0.0.1:8080` | Endereço do console. |
| `REQFIRE_DATA_DIR` | `./data` se existir; senão, a pasta do seu usuário | Banco SQLite, chave de criptografia e arquivos gerados. `reqfire version --paths` mostra qual é. |
| `REQFIRE_SECRET_KEY_FILE` | `<data>/reqfire.key` | Chave que criptografa os segredos. Faça backup junto com o banco. |
| `REQFIRE_ADMIN_PASSWORD` | gerada | Só na primeira partida: senha do `admin`. |
| `REQFIRE_SESSION_HOURS` | `12` | Duração da sessão. |
| `REQFIRE_SECURE_COOKIE` | `0` | `1` quando há HTTPS na frente do console. |
| `REQFIRE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` ou `error`. |
| `REQFIRE_TOKEN` | — | Token de API para o modo `--server` da linha de comando. |

A pasta do usuário é `~/.local/share/reqfire` no Linux (`$XDG_DATA_HOME/reqfire`) e `%LocalAppData%\reqfire` no
Windows. Atualizando da 0.4 ou anterior: o Redis e o comando `worker` deixaram de existir (os testes rodam dentro do
`serve`, e o container tem um único processo); `REQFIRE_REDIS_ADDR` e `REQFIRE_REDIS_PASSWORD` são ignoradas e
podem ser removidas.

## 🛠️ Compilar

Precisa de Go 1.27 e Node 24 (ou só Docker para o `make dist`).

```bash
make deps          # módulos Go e pacotes do frontend
make build-prod    # frontend + bin/reqfire com o console embutido (sem a janela desktop, estático)
make build-desktop # bin/reqfire com a janela desktop (Linux amd64)
make check         # gofmt, vet, lint/formatação do frontend, testes Go
make check-desktop # a janela abre e autentica, dentro do Docker (GTK, WebKitGTK, display virtual)
make dist          # arquivos da release e o AppImage em dist/ (Linux amd64/arm64, Windows amd64), dentro do Docker
make docker        # a imagem do container
```

Uma release sai ao enviar uma tag `vX.Y.Z`: o [`release.yml`](.github/workflows/release.yml) anexa os arquivos à
Release do GitHub e o [`docker.yml`](.github/workflows/docker.yml) publica a imagem no GitHub Packages. O processo
completo está em [`.claude/skills/create-release`](.claude/skills/create-release/SKILL.md).

## 🔒 Segurança

- Teste apenas sistemas que você tem permissão para carregar; os hosts precisam ser autorizados antes de qualquer
  requisição. Um administrador pode deixar o Cliente de API (só requisições manuais) acessar qualquer host; loopback,
  link-local e o endereço de metadados da nuvem continuam recusados, salvo se autorizados.
- `base/` (requisições reais e cookies do navegador), `data/`, `data-local/` e `dist/` nunca entram no repositório.
- Segredos (tokens, cookies, senhas, cabeçalhos secretos) são criptografados no banco e nunca registrados em log,
  devolvidos pela API ou exportados.
