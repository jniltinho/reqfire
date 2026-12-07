# Rodar no Windows sem Docker

O Reqfire é um único arquivo, `reqfire.exe`, com o console web embutido. No Windows ele roda sem Docker:
um único processo serve o console e roda os testes. Precisa só do Windows 10/11 ou Windows Server 2016+ (64 bits).

Este guia trata de rodá-lo como servidor (`reqfire serve`), para um navegador e para outras máquinas. Para usá-lo
como aplicativo desktop, dê um duplo clique em `reqfire.exe`: [desktop.md](desktop.md).

## 1. Baixar

1. Abra <https://github.com/jniltinho/reqfire/releases/latest>.
2. Baixe `reqfire_<versão>_windows_amd64.zip` e `checksums.txt`.
3. (Opcional) Confira o arquivo no PowerShell. O resultado deve ser igual à linha do `.zip` no `checksums.txt`:

   ```powershell
   Get-FileHash .\reqfire_0.2.0_windows_amd64.zip -Algorithm SHA256
   ```

Pela linha de comando, com o [GitHub CLI](https://cli.github.com/):

```powershell
gh release download -R jniltinho/reqfire -p "*windows_amd64.zip" -p checksums.txt
```

## 2. Extrair

Extraia o `.zip` numa pasta do **disco local**, por exemplo `C:\reqfire`:

```powershell
Expand-Archive .\reqfire_0.2.0_windows_amd64.zip -DestinationPath C:\reqfire
cd C:\reqfire
Unblock-File .\reqfire.exe        # tira a marca de "baixado da internet"
.\reqfire.exe version
```

> **Use uma pasta local.** O banco (SQLite) não funciona numa pasta de rede, no OneDrive em modo "sob demanda" ou
> numa pasta do WSL (`\\wsl$\...`). Nesses casos o console para com `database data\reqfire.db: Incorrect function`.

Se o Windows mostrar "O Windows protegeu o computador" (SmartScreen), clique em **Mais informações → Executar assim
mesmo**. O executável não é assinado digitalmente.

## 3. Primeira partida

No PowerShell, dentro de `C:\reqfire`:

```powershell
mkdir data                        # mantém os dados ao lado do programa (veja abaixo)
$env:REQFIRE_ADMIN_PASSWORD = "escolha-uma-senha-forte"
.\reqfire.exe serve
```

Aparece `console started addr=http://127.0.0.1:8080`. Abra <http://localhost:8080> e entre com o usuário **`admin`** e
a senha escolhida. A senha só é usada na primeira partida, quando o banco é criado. Sem ela, o console gera uma
senha e a grava em `C:\reqfire\data\admin-password.txt`.

O console fica rodando enquanto a janela estiver aberta. Para parar, use **Ctrl+C**.

Tudo fica em `C:\reqfire\data`, porque essa pasta existe: o reqfire usa a pasta `data` do diretório em que é
iniciado quando ela existe e, senão, `%LocalAppData%\reqfire` (que é o que a janela desktop usa por padrão).
`.\reqfire.exe version --paths` mostra a pasta em uso; `data_dir` no arquivo de configuração a fixa.

| Arquivo | O que é |
|---|---|
| `reqfire.db` | O banco: cenários, planos, execuções, usuários, configurações. |
| `reqfire.key` | A chave que criptografa os segredos (tokens, cookies, senhas). **Faça backup junto com o banco.** |
| `admin-password.txt` | Só existe se a senha do `admin` foi gerada; apague depois de anotar. |

## 4. Configuração (opcional)

As variáveis `REQFIRE_*` do [README](../../README.pt-BR.md#️-configuração) valem no Windows. Para não digitá-las
toda vez, crie `C:\reqfire\config.toml`:

```toml
addr = "127.0.0.1:8080"     # "0.0.0.0:8080" para abrir na rede
data_dir = "data"
session_hours = 12
log_level = "info"
```

e rode `.\reqfire.exe serve -c config.toml`.

### Abrir para outras máquinas

1. Use `addr = "0.0.0.0:8080"`.
2. Libere a porta no firewall. Abra o PowerShell **como administrador**:

   ```powershell
   New-NetFirewallRule -DisplayName "Reqfire" -Direction Inbound -Protocol TCP -LocalPort 8080 -Action Allow
   ```

3. Os colegas acessam `http://<nome-ou-ip-da-máquina>:8080`. Crie um usuário para cada um em **Usuários**.

## 5. Deixar rodando sem janela

Crie `C:\reqfire\iniciar.bat`:

```bat
@echo off
cd /d C:\reqfire
reqfire.exe serve -c config.toml >> data\serve.log 2>&1
```

Para iniciar junto com o Windows, mesmo sem ninguém logado, registre uma tarefa agendada. Abra o PowerShell **como
administrador**:

```powershell
$acao = New-ScheduledTaskAction -Execute "C:\reqfire\iniciar.bat" -WorkingDirectory "C:\reqfire"
$gatilho = New-ScheduledTaskTrigger -AtStartup
Register-ScheduledTask -TaskName "Reqfire" -Action $acao -Trigger $gatilho -User "SYSTEM" -RunLevel Highest
Start-ScheduledTask -TaskName "Reqfire"
```

Para parar: `Stop-ScheduledTask -TaskName "Reqfire"`, ou `taskkill /F /IM reqfire.exe`. Para remover:
`Unregister-ScheduledTask -TaskName "Reqfire" -Confirm:$false`.

## 6. Linha de comando

O mesmo `.exe` roda os testes sem o console, com os dados de `data\`:

```powershell
.\reqfire.exe probe search
.\reqfire.exe run --scenario auth --agents 10,20 --duration 2m --slo-p50 500ms --slo-p95 2s --pdf relatorio.pdf
.\reqfire.exe runs list
.\reqfire.exe user reset-password admin
```

Ou comanda um console que já está rodando (em outra máquina, ou num container), com um token criado em **Tokens**:

```powershell
$env:REQFIRE_TOKEN = "<token>"
.\reqfire.exe run --server http://servidor:8080 --plan sandbox
```

## 7. Levar os dados de outra instalação

Para usar no Windows os dados de outra instalação (um container, um Linux ou o pacote Docker do `dist/`):

1. Pare o console nos dois lados.
2. Copie `reqfire.db` **e** `reqfire.key` para `C:\reqfire\data\`. Sem a chave, os segredos salvos não abrem.
3. Suba com `.\reqfire.exe serve`. Os usuários e as senhas são os da instalação de origem.

## 8. Atualizar

1. Pare o console.
2. Faça backup de `C:\reqfire\data`.
3. Troque o `reqfire.exe` pelo da nova release e suba de novo. O banco é atualizado sozinho na partida.

## Problemas comuns

| Mensagem | Causa e solução |
|---|---|
| `Incorrect function` ao abrir o banco | A pasta `data` está numa pasta de rede, no OneDrive ou no WSL. Use uma pasta do disco local. |
| `bind: Only one usage of each socket address` | A porta já está em uso, talvez por outro `reqfire.exe`. Feche-o (`taskkill /F /IM reqfire.exe`) ou use outra porta (`$env:REQFIRE_ADDR="127.0.0.1:8090"`). |
| O antivírus apaga ou bloqueia o `.exe` | Executáveis Go novos às vezes são marcados por engano. Confira o hash com o `checksums.txt` e peça a liberação da pasta `C:\reqfire`. |
| Esqueci a senha do `admin` | Pare o console e rode `.\reqfire.exe user reset-password admin`. A nova senha aparece na tela. |
| O teste é recusado com "host não autorizado" | Autorize o host em **Configurações → Alvos autorizados**. |
