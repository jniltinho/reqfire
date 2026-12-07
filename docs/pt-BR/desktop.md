# Reqfire no desktop

O Reqfire abre o console numa janela própria, como um aplicativo desktop: sem servidor para configurar e sem
endereço para digitar. É o mesmo programa e o mesmo console que o `reqfire serve` entrega
a um navegador.

![A janela do Reqfire](../img/pt-BR/desktop.png)

## 1. Iniciar

Baixe o arquivo do seu sistema na [última release](https://github.com/jniltinho/reqfire/releases/latest) e inicie
**sem nenhum comando**:

| Sistema | Arquivo | Iniciar |
|---|---|---|
| Linux x86-64 | `reqfire-<versão>-x86_64.AppImage` | `chmod +x reqfire-*.AppImage` e depois duplo clique, ou `./reqfire-*.AppImage` |
| Linux x86-64 | `reqfire_<versão>_linux_amd64.tar.gz` | extraia e rode `./reqfire` |
| Windows 10/11 (64 bits) | `reqfire_<versão>_windows_amd64.zip` | extraia e dê duplo clique em `reqfire.exe` |

`reqfire desktop` faz o mesmo e, quando a janela não pode abrir, diz o motivo. Todos os outros comandos (`serve`,
`run`, `probe`, `http`…) funcionam como antes e não abrem janela.

## 2. O que é a janela

- **O mesmo console.** Todas as páginas, temas e idiomas do console web; nada muda nem falta.
- **Só seu, até você compartilhar.** O console é servido apenas para esta máquina (`127.0.0.1`, numa porta escolhida
  a cada partida). Ninguém mais na rede o alcança, a menos que você ligue *Servir na rede* (seção 4).
- **Os testes rodam dentro da janela.** Fechar com um teste em execução ou na fila pergunta antes; se você
  confirmar, o teste é cancelado e o que já foi medido é mantido.
- **Uma janela por pasta de dados.** Iniciar o Reqfire de novo traz a janela aberta para a frente.
- **Arquivos.** As exportações (PDF, CSV, JSON, JUnit) são salvas na sua pasta de downloads, e um aviso mostra o
  nome do arquivo. Links para outros sites abrem no seu navegador.

## 3. Entrar

A janela pergunta quem é você, como o console web.

- **Primeira partida.** A janela abre em *Escolha a senha do administrador*: digite duas vezes a senha da conta
  `admin` (pelo menos 8 caracteres) e pronto. A senha gerada na instalação, guardada em `admin-password.txt` na
  pasta de dados, deixa de valer e o arquivo é removido. Uma pasta de dados de uma versão anterior, cuja janela
  abria sem perguntar, mostra esta página uma vez.
- **Depois disso** a janela abre na página de entrada, para qualquer usuário do console.
- **Manter-me conectado neste computador** (marcado por padrão) abre a janela já autenticada por 30 dias,
  contados de novo a cada partida. Termina quando você sai, quando sua senha ou seu papel muda, ou quando a conta
  é desativada. Desmarque em um computador que outras pessoas usam.
- Quando a senha do administrador foi definida antes da primeira partida (`REQFIRE_ADMIN_PASSWORD`, ou
  `admin_password` no arquivo de configuração) não há o que escolher: a janela abre na página de entrada.
- **Esqueceu a senha?** Feche a janela e rode `reqfire user reset-password admin` num terminal: ele imprime uma
  nova.

## 4. Servir na rede

Outras pessoas da mesma rede podem usar o console pelo navegador, sem configurar servidor:

1. Como administrador, abra **Configurações → Rede** na janela (a aba só existe ali).
2. Marque **Servir este console na rede local**, escolha o endereço deste computador (um endereço, ou todos) e a
   porta (a sugerida é 8080; de 1024 a 65535), e salve.
3. Passe às pessoas o endereço mostrado, como `http://192.168.1.10:8080`, e crie as contas delas em
   **Usuários**: cada pessoa entra com conta e papel próprios.

O que saber:

- **Não é criptografado**, nem as senhas. Use em uma rede em que você confia: quem alcançar a porta pode tentar
  entrar (as tentativas erradas são limitadas e auditadas). Para qualquer outro caso, use o `reqfire serve` atrás
  de HTTPS.
- **Para junto com a janela** e volta na próxima partida: um aviso diz onde o console está sendo servido, ou por
  que não está (a porta está em uso, o endereço não está mais neste computador).
- **Um endereço ou todos.** Um endereço serve a rede a que ele pertence. *Todos os endereços* acompanha o
  computador em toda rede em que ele entrar, inclusive a de um café ou de um hotel.
- **Abra pelo endereço mostrado**, não pelo nome do computador: outros nomes são recusados.
- **Firewall.** Quando outro computador não consegue abrir o endereço, libere a porta neste:

  ```bash
  sudo ufw allow 8080/tcp                    # Ubuntu, Debian (ufw)
  sudo firewall-cmd --add-port=8080/tcp      # Fedora, openSUSE (firewalld); acrescente --permanent para manter
  ```

  No Windows, na primeira vez, o sistema pergunta se o Reqfire pode ser alcançado pela rede: permita para
  **redes privadas**.

## 5. Onde ficam os dados

A janela, a linha de comando e o `serve` usam a mesma pasta de dados; por isso um teste iniciado na janela aparece
em `reqfire runs list` no terminal, e vice-versa.

```bash
reqfire version --paths      # mostra a pasta de dados e o banco em uso
```

| Regra, nesta ordem | Pasta |
|---|---|
| `REQFIRE_DATA_DIR`, ou `data_dir` no arquivo de configuração | a informada |
| existe uma pasta `data` onde o Reqfire é iniciado | `./data` |
| senão, no Linux | `~/.local/share/reqfire` (`$XDG_DATA_HOME/reqfire`) |
| senão, no Windows | `%LocalAppData%\reqfire` |

Faça backup de `reqfire.db` junto com `reqfire.key`: sem a chave, os segredos guardados não podem ser lidos.

## 6. Linux

A janela usa o GTK 4 e o WebKitGTK 6.0 do sistema, que a maioria dos desktops de 2024 em diante já tem. Se
faltarem, o Reqfire avisa e mostra os pacotes:

```bash
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4      # Debian 13, Ubuntu 24.04 e posteriores
sudo dnf install gtk4 webkitgtk6.0                   # Fedora
```

- O **AppImage** é um único arquivo para baixar e iniciar; ele usa as mesmas bibliotecas do sistema. Onde não há
  FUSE (alguns containers), rode com `--appimage-extract-and-run`.
- O **tar.gz** traz também `reqfire.desktop` e `reqfire.png`, para o menu de aplicativos: coloque o `reqfire` no
  `PATH` e copie o primeiro para `~/.local/share/applications/` e o segundo para
  `~/.local/share/icons/hicolor/256x256/apps/`.
- A janela leva o ícone do Reqfire por conta própria no X11 e no KDE Plasma 6.3 ou mais novo (com GTK 4.18 ou mais
  novo). No restante do Wayland (GNOME, um Plasma mais antigo) o ambiente usa o ícone do `reqfire.desktop`
  instalado: copie os dois arquivos acima.
- O binário Linux x86-64 precisa da glibc (qualquer distribuição comum). No Alpine, ou num servidor sem desktop,
  nada muda para o `serve` e a linha de comando; para container, use a imagem.
- O Linux arm64 ainda não tem janela: use `reqfire serve` e um navegador.

## 7. Windows

O Windows 11 já tem o que a janela precisa (WebView2). Num Windows 10 antigo sem ele, o Reqfire mostra uma mensagem
com o endereço para instalá-lo.

- O `reqfire.exe` também é o programa de linha de comando; por isso o duplo clique pode mostrar uma janela de
  console por um instante antes de a janela do Reqfire aparecer.
- Uma exportação abre o painel **Downloads** da janela, e um arquivo de mesmo nome ganha um número
  (`orders (1).json`); no Linux o arquivo mais novo substitui o anterior.
- O executável não é assinado digitalmente: se o Windows mostrar "O Windows protegeu o computador" (SmartScreen),
  clique em **Mais informações → Executar assim mesmo**.
- Para rodá-lo como servidor para outras máquinas, ou na inicialização: [windows.md](windows.md).

## 8. Quando usar o `serve`

| Você quer | Use |
|---|---|
| um console para a equipe sempre ligado, criptografado, ou acessado de fora da rede local | `reqfire serve` atrás de HTTPS, ou a imagem Docker |
| uma máquina sem tela (servidor, CI) | `reqfire serve`, ou só a linha de comando |
| macOS, FreeBSD, Linux arm64 | `reqfire serve` e um navegador (compilado do código onde não há release) |

## 9. Se a janela não abrir

| O que aparece | Causa e solução |
|---|---|
| o texto de ajuda, sem janela | não há sessão gráfica (SSH, servidor). Use `reqfire serve`. |
| `the desktop window needs GTK 4 and WebKitGTK 6.0` | instale os pacotes da seção 6. |
| `this build has no desktop window` | este binário foi compilado sem a janela (Linux arm64, a imagem do container, um `go build` simples). |
| nada, no Linux, ao iniciar pelo menu | rode `reqfire desktop` num terminal para ler o motivo. |

`reqfire desktop --self-test` abre a janela, espera o console carregar, fecha e termina com 0 (1 após
60 segundos): uma verificação rápida depois de instalar.
