# Dependências

O que o projeto precisa para funcionar, do mais crítico para o menos, e o que
acontece quando cada peça muda ou falta.

## Visão geral

```
                       ┌──────────────── WhatsApp MCP (app Wails, um processo) ─────────┐
Claude Desktop ─stdio─► whatsapp-mcp-bridge ─┐                                          │
Claude Code ───HTTP───┤ MCP + painel ── supervisor ──► wacli ──► whatsmeow ──► WhatsApp │
                       │      │               (dentro do app) │                          │
                       │      │                               ├─ session.db (sessão)     │
                       │      │                               └─ wacli.db   (mensagens)  │
                       │      └── state.db (transcrições, clientes)  config.json (porta) │
                       │      └── transcrição ──► ffmpeg ──► whisper-cli ──► modelo      │
                       │           (baixados quando a transcrição é ativada)             │
                       └──────────────────────────────────────────────────────────────────┘
     janela: WKWebView (macOS) · WebView2 (Windows) · WebKitGTK 4.1 (Linux)
     linha de comando: o mesmo núcleo como serviço, launchd (macOS) · systemd --user (Linux)
```

## Críticas: sem elas nada funciona

### wacli

| | |
|---|---|
| O que é | Cliente de WhatsApp em linha de comando, de [openclaw/wacli](https://github.com/openclaw/wacli), licença MIT |
| Versão em uso | 0.31.0, dentro do app, fixada em `build/wacli.env` com o sha256 de cada sistema |
| Para que serve | Pareia o computador como dispositivo conectado, mantém a sessão, recebe e guarda as mensagens, envia, baixa mídia |

É a dependência mais importante, e o projeto depende de várias partes dela, não
só dos comandos:

| Do que o daemon depende | Onde | Se mudar |
|---|---|---|
| Saída `--json` dos comandos (`{success, data, error}`) | todas as tools | uma tool passa a falhar ao ler a resposta |
| Eventos `--events` do `sync` e do `auth` (`connected`, `qr_code`, `pair_code`, `history_sync`, `progress`…) | supervisor, pareamento, painel | o QR code ou o estado do sync deixam de aparecer |
| O socket de delegação do `sync --follow` (`.send.sock` no Unix; named pipe `\\.\pipe\wacli-send-<hash>` no Windows desde o wacli 0.23) para receber envios, mudanças de estado das conversas, apagar, verificar números, foto de perfil, grupo ao vivo e link de convite | supervisor | envios esperam o tempo limite em vez de sair; os outros passam a pausar o sync |
| O texto dos erros do wacli: "locked" quando o banco está ocupado, e "outcome unknown", "may still have gone through" ou "check before retrying" quando a resposta se perdeu | `IsLockError` e `OutcomeUnknown` (`internal/wacli/cli.go`) | apagar falha em vez de cair na pausa, ou diz que falhou quando não se sabe |
| Os eventos `app_state_recovery_requested` e `app_state_recovery_requested_background` | contagem por dia no log de diagnóstico | a contagem fica em zero |
| O webhook do `sync` (`--webhook`, `--webhook-secret`, `--webhook-events`, `--webhook-allow-private`) e o formato do que ele posta | relay dos webhooks (`internal/webhook`) | os webhooks param de receber; sem as flags, o sync roda sem elas e a API diz `"available": false` |
| O arquivo `LOCK`, com `pid=` | recuperação depois de uma queda | um sync órfão não é encerrado sozinho |
| O esquema do `wacli.db` (tabelas `messages`, `chats`, `contacts`, `groups`…), lido em modo somente leitura | prévias, nomes, contexto de áudio, saúde | a consulta afetada falha com erro de SQL |
| O esquema do `session.db` do whatsmeow (`whatsmeow_contacts`, `whatsmeow_lid_map`, `whatsmeow_device`), usado para nomes, para o seu próprio número e LID e para recuperar um vínculo revogado | nomes de pessoas, o seu próprio nome, as menções | volta a aparecer número em vez de nome; as menções deixam de ser achadas |

No app, o wacli é fixado: cada versão do app traz uma versão testada, baixada
dos releases oficiais e conferida pelo sha256 que eles publicam, e ele só muda
com uma versão nova do app. A documentação do wacli avisa que o esquema do banco
pode mudar entre versões; antes de trocar a versão em `build/wacli.env`, vale
rodar os testes e conferir a aba Status e a prévia de conversas. A linha de
comando usa o wacli instalado ao lado dela ou o que já estiver no computador.
O `install.sh` instala a mesma versão fixada, conferida pelo sha256: a versão e
os sha256 estão repetidos nele, e um teste cobra que batam com o
`build/wacli.env` (troque os dois juntos). Ele também confere o arquivo da
linha de comando pelo `checksums.txt` da release.

### whatsmeow

| | |
|---|---|
| O que é | A biblioteca que implementa o protocolo do WhatsApp Web, de [tulir/whatsmeow](https://github.com/tulir/whatsmeow), usada por dentro do wacli |
| Risco | É não oficial. Quando o WhatsApp muda o protocolo, a conexão pode parar até sair uma versão nova do whatsmeow e, depois, do wacli |

O projeto não fala com o whatsmeow diretamente: a correção chega atualizando o
wacli.

### WhatsApp

A conta precisa estar ativa no celular. Um dispositivo conectado que fica
semanas sem se conectar é desconectado pelo WhatsApp, e aí é preciso ler o QR
code de novo. O celular também precisa estar com internet para mandar
histórico antigo e para reenviar mídia que expirou.

### O que abre o app, ou o serviço, no login

| | Como |
|---|---|
| App no macOS 13+ | item de início do sistema (SMAppService); no macOS 11 e 12, um LaunchAgent |
| App no Windows | valor `com.brorlandi.whatsapp-mcp` em `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` |
| App no Linux | `~/.config/autostart/` (padrão XDG: GNOME, KDE, XFCE) |
| Linha de comando no macOS | LaunchAgent `com.brorlandi.whatsapp-mcp`, com `KeepAlive` |
| Linha de comando no Linux | unit `systemd --user` `whatsapp-mcp.service` |

### O webview de cada sistema

| Sistema | Webview | Observação |
|---|---|---|
| macOS 11+ | WKWebView | vem no sistema |
| Windows 10 e 11 | WebView2 (Edge) | vem no Windows 11 e no 10 atualizado; o instalador instala se faltar |
| Linux | WebKitGTK 4.1 com GTK 3 | dependência do `.deb`; o AppImage traz junto |

## Da transcrição: necessárias só para transcrever no computador

| Peça | Versão | Origem | Para que serve |
|---|---|---|---|
| whisper.cpp (`whisper-cli`) | 1.9.2 | compilado pelo projeto (macOS, Linux e, desde o `sidecars-2`, Windows, cruzado com MinGW-w64 numa imagem Debian 13 fixada por digest), com o código fonte conferido por sha256 e o `scripts/sidecars/whisper-encode-once.patch`, publicado num release `sidecars-N` | roda o modelo |
| ffmpeg mínimo | 7.1.1 | compilado pelo projeto (`scripts/sidecars/build-ffmpeg.sh`) | converte o áudio do WhatsApp (Ogg Opus, AAC, MP3) para WAV 16 kHz |
| Modelo `ggml-large-v3-turbo-q5_0.bin` | 574.041.195 bytes | Hugging Face, `ggerganov/whisper.cpp`, conferido por sha256 | o Whisper large-v3-turbo quantizado |

Nada disso vem no instalador: o app baixa quando a transcrição é ativada, e
confere tudo por sha256 (veja [transcricao.md](transcricao.md)). Sem elas, o
resto continua funcionando, e a tool `transcribe_audio` explica como instalar.

Riscos: as opções de linha de comando do `whisper-cli` podem mudar entre
versões, por isso a versão é fixa e só muda com um novo `sidecars-N`. O modelo
é baixado uma vez e não muda.

No Windows, até o `sidecars-1` o pacote era o build oficial do whisper.cpp, que
dependia do runtime do Microsoft Visual C++; desde o `sidecars-2` é um programa
estático, sem runtime a instalar, e o app troca o antigo sozinho ao atualizar
([transcricao.md](transcricao.md#windows-um-programa-só-desde-o-sidecars-2)).
Compilar o Windows pede MinGW-w64 12 ou mais novo (o do Ubuntu 22.04 e do Debian
12 não compila o whisper.cpp 1.9).

## Opcionais

| Peça | Quando entra |
|---|---|
| `claude` (Claude Code) | o botão "Adicionar ao Claude Code" roda `claude mcp add`/`remove` |
| Claude Desktop | o botão "Adicionar ao Claude Desktop" edita `claude_desktop_config.json`, guardando uma cópia antes |
| Homebrew | só para a linha de comando: sem release publicado, o instalador usa para instalar o Go |
| Go 1.26+ | só para compilar a partir do código; as releases saem com o Go fixado em `build/go.env`, que o `scripts/release.sh` usa e confere em cada binário |

## Bibliotecas Go

| Biblioteca | Para que serve |
|---|---|
| `github.com/wailsapp/wails/v3` (beta.27, fixada) | a janela, a bandeja, a instância única, as notificações e o item de início do app |
| `golang.org/x/sys` | Job Objects, consoles e registro no Windows |
| `github.com/godbus/dbus/v5` | no Linux, descobrir se há bandeja |
| `modernc.org/sqlite` | SQLite em Go puro: lê `wacli.db` e `session.db` e mantém o `state.db` |
| `github.com/skip2/go-qrcode` | desenha o QR code do pareamento no painel |

A linha de comando e o bridge não usam cgo nem o Wails: são binários Go puros,
que não dependem de bibliotecas do sistema. O app usa cgo no macOS e no Linux
(o webview do sistema); no Windows, não.

## Onde ficam os dados

Na pasta de dados do app (`~/Library/Application Support/WhatsApp MCP` no
macOS, `%LOCALAPPDATA%\WhatsApp MCP` no Windows, `~/.local/share/whatsapp-mcp`
no Linux; na linha de comando, `~/.wacli` e `~/.whatsapp-mcp`):

| Caminho | Dono | Conteúdo | Tamanho típico |
|---|---|---|---|
| `wacli/session.db` | wacli/whatsmeow | a sessão e as chaves do dispositivo conectado | pequeno |
| `wacli/wacli.db` | wacli | mensagens, conversas, contatos, grupos | ~130 MB para ~40 mil mensagens |
| `state.db` | app | transcrições, clientes conectados, etapa da instalação, conversas marcadas como resolvidas ou adiadas, webhooks | menos de 1 MB |
| `config.json` | app | porta, abrir com o sistema, fechar = esconder | pequeno |
| `models/` | app | o modelo de transcrição | 574 MB |
| `bin/` | app | `whisper-cli` e `ffmpeg`, com o sha256 de cada um | poucos MB |
| `media/` | app | áudios e arquivos baixados para transcrever ou entregar | cresce com o uso; a retenção (`POST /api/media/retention`) apaga os antigos |
| `exports/` | app | as exportações do `export_messages`, em NDJSON | o tamanho do que foi exportado |
| `updates/` | app | a versão nova baixada, até ser instalada | o tamanho do instalador |

O app lê o `wacli.db` em modo somente leitura. Ao parear de novo, se o WhatsApp
rejeitar o dispositivo e o wacli deixar tanto o marcador `SESSION_REVOKED`
quanto o registro antigo no `session.db`, o app conclui a remoção desse
registro com o `LOCK` do wacli em mãos e pede um novo código. Desde o 0.31, o
`wacli auth` nem começa com o marcador na pasta: o app o tira antes de cada
pareamento, e o wacli o grava de novo se o WhatsApp rejeitar o dispositivo. O `state.db`
guarda de que número são as conversas: se o WhatsApp parear outro número, o app
apaga, com o sync parado, o `wacli.db` (o wacli cria outro), as transcrições,
as marcações, `media/` e `exports/`, e nunca o `session.db`. Só quando o dono
anterior é conhecido e o `wacli.db` tem mensagens; o mesmo número não apaga nada. A pasta `media/` pode
ser apagada a qualquer momento: o que for pedido de novo é baixado outra vez,
se o WhatsApp ainda tiver o arquivo. Desinstalar o app não apaga a pasta de
dados; **Configurações › Apagar todos os dados deste computador** apaga, depois
de desconectar o dispositivo do WhatsApp.
