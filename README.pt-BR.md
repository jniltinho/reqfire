<p align="center">
  <img src="docs/img/cover.svg" alt="Reqfire: testes de carga e cliente de API para APIs HTTP, num único binário Go" width="100%">
</p>

<p align="center">
  <a href="https://github.com/jniltinho/reqfire/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jniltinho/reqfire?sort=semver&color=blue&label=release"></a>
  <a href="https://github.com/jniltinho/reqfire/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/jniltinho/reqfire/total?label=downloads&color=blue"></a>
  <a href="https://github.com/jniltinho/reqfire/pkgs/container/reqfire"><img alt="Imagem" src="https://img.shields.io/badge/ghcr.io-reqfire-blue?logo=docker&logoColor=white"></a>
  <img alt="Go" src="https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="Vue" src="https://img.shields.io/badge/vue-3-42b883?logo=vuedotjs&logoColor=white">
  <a href="LICENSE"><img alt="Licença: MIT" src="https://img.shields.io/badge/license-MIT-green"></a>
  <a href="https://github.com/jniltinho/reqfire/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/jniltinho/reqfire?style=social"></a>
</p>

<p align="center">
  <a href="#-início-rápido">Início rápido</a> ·
  <a href="#-por-que-o-reqfire">Por que o Reqfire</a> ·
  <a href="#-telas">Telas</a> ·
  <a href="docs/README.md">Documentação</a> ·
  <a href="README.md">English</a>
</p>

# Reqfire

**Testes de carga e cliente de API para APIs HTTP, num único binário Go — aplicativo desktop, console web e linha
de comando.** Envie uma requisição como no Postman ou no HTTPie, coloque carga nela e receba um veredito:
**APROVADO** ou **REPROVADO** pelos limites que você definiu. Latência, jitter, critérios de aprovação, correlação
com os logs do servidor e relatórios PDF/CSV.

Para quem cansou dos laços de `curl` improvisados e não quer mais uma assinatura SaaS: roda numa máquina que é sua,
com o console compilado dentro do binário — nada a instalar, sem conta, sem cobrança por usuário. Código aberto
sob a licença MIT.

<p align="center">
  <img src="docs/img/pt-BR/run-detail.png" alt="Uma execução no Reqfire: tempo de resposta durante o teste, vazão e erros por segundo, e o veredito APROVADO/REPROVADO por nível" width="900">
</p>

## ✨ Por que o Reqfire

- 🔥 **Da requisição ao teste de carga em um clique** — cadastre uma requisição (ou importe), escolha quantos
  usuários simultâneos e por quanto tempo, e mande ver. O mesmo funciona na janela desktop, no console web ou na CLI.
- 🚦 **Toda forma de carga** — modos carga, latência e taxa: de 1 a 500 usuários simultâneos ou de 1 a 5000
  requisições por segundo, níveis progressivos, rampa de subida e pausa entre requisições; perfis de fumaça, carga,
  estresse, pico e resistência a partir de um valor base.
- ✅ **Um veredito, não só gráficos** — APROVADO/REPROVADO por p50, p95, p99, jitter, taxa de erros, vazão mínima e
  requisições descartadas, avaliados em cada nível e por cenário dentro de uma mistura.
- 🧭 **Um cliente de API de verdade** — requisições manuais como no Postman ou no HTTPie: REST e GraphQL, WebSocket
  e SSE, coleções, ambientes com `{{variáveis}}`, segredos ligados aos seus hosts, sessões de cookies, histórico e
  importação de cURL, HTTPie, Postman, OpenAPI e Hoppscotch. Transforme qualquer requisição em cenário de carga com
  um clique.
- 🔎 **Tempo do cliente × do servidor** — lê os logs do servidor no Kibana / OpenSearch depois da execução e liga
  cada requisição ao seu documento de log por um id de correlação, para você ver onde o tempo realmente foi.
- 🤖 **Encaixa em CI e monitoramento** — JUnit XML por execução (`--junit`) e métricas Prometheus em `/api/metrics`.
- 📈 **Gráficos ao vivo e relatórios para compartilhar** — tempo de resposta durante o teste, vazão e erros por
  segundo, níveis lado a lado, comparação de execuções, e PDF resumido ou completo e CSV (português e inglês).
- 🔐 **Feito para equipe** — papéis (administrador, operador, leitor), tokens de API, auditoria, segredos
  criptografados e nunca mais exibidos, e carga só para hosts que você autorizou.

Começando agora? Um assistente de 4 passos no painel monta o seu primeiro teste; um formulário avançado tem o resto.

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

### Seu primeiro teste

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

O mesmo binário é uma CLI completa — uma requisição, um teste de carga inteiro, ou uma coleção no CI:

```bash
reqfire run --scenario auth --agents 10,20,50 --duration 2m --slo-p50 500ms --slo-p95 2s --slo-error-rate 0.05
reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20,30,40,50,100 --duration 2m --pdf relatorio.pdf
reqfire run --scenario search --rate 20,50,100 --duration 2m --max-agents 200 --slo-max-dropped 0
reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7   # uma requisição manual, sintaxe do HTTPie
reqfire collection run Loja --env staging                            # uma coleção uma vez; sai com 1 se um teste falhar
```

Todos os comandos, a configuração, como compilar e o modelo de segurança estão na
**[documentação](docs/README.md)**.

## 🔒 Segurança

Teste apenas sistemas que você tem permissão para carregar: os hosts precisam ser autorizados antes de qualquer
requisição, e os segredos são criptografados em repouso, nunca registrados em log, devolvidos pela API ou
exportados. O modelo completo está na [documentação](docs/README.md#-security).
