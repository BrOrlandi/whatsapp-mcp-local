# API local

O WhatsApp MCP responde em `http://127.0.0.1:47821`, só para programas deste
computador. Além do MCP, em `/mcp`, ele tem uma API pequena para um agente de
IA (Claude Code, Codex, Grok Build…) instalar, conectar e conferir o app sem
precisar da janela. O app e a versão de linha de comando têm a mesma API; só
`/api/app/open` é exclusivo do app.

## Acesso

- **Leituras** (`GET`) respondem a qualquer programa deste computador, sem
  chave. Isso inclui as rotas internas do painel, como as conversas recentes.
- **Ações** (`POST`, `PATCH`, `DELETE`) pedem `Content-Type: application/json`,
  mesmo sem corpo. Uma página de outro site aberta no navegador não consegue
  ler nem chamar nada daqui.
- Com a variável `WHATSAPP_MCP_TOKEN` definida, o `/mcp`, o `/health` e as
  ações pedem `Authorization: Bearer <token>`; as leituras continuam abertas.
  Um cabeçalho `Origin` não dispensa o token. No navegador, o painel pede o
  token uma vez, em `/token`, e guarda uma sessão num cookie; a janela do app
  não pede.
  Uma chave de acesso para todas as rotas, ligada em Configurações, fica para
  uma versão futura.
- **A porta** é 47821, a menos que tenha sido trocada em Configurações. Ela
  fica no `config.json` (campo `port`) da pasta de dados:

  | Sistema | Pasta de dados |
  |---|---|
  | macOS | `~/Library/Application Support/WhatsApp MCP/` |
  | Windows | `%LOCALAPPDATA%\WhatsApp MCP\` |
  | Linux | `~/.local/share/whatsapp-mcp/` |
  | Linha de comando | `~/.whatsapp-mcp/` |

## Endpoints

| Método e caminho | O que faz |
|---|---|
| `GET /api/status` | Onde as coisas estão e o que fazer em seguida (abaixo) |
| `POST /api/pair` | Começa a conectar o WhatsApp com um QR code. Com `{"phone": "+55 11 91234-5678"}`, pede um código para digitar no celular (e troca o QR code por ele). Devolve a conexão, com `qr` e `qr_png` enquanto há um QR code |
| `GET /api/pair/qr.png` | O QR code da vez, em PNG, enquanto `pairing.state` é `qr` |
| `POST /api/pair/cancel` | Cancela a conexão em andamento |
| `POST /api/logout` | Desconecta o WhatsApp deste computador, como o botão da aba WhatsApp |
| `POST /api/clients/claude-code` | Configura o MCP no Claude Code deste computador. `{"replace": true}` substitui uma configuração antiga |
| `POST /api/clients/claude-desktop` | O mesmo no Claude Desktop (chat e Cowork), que precisa ser reiniciado |
| `POST /api/clients/codex` | O mesmo no Codex (o do app do ChatGPT, o app do Codex, o terminal e o editor), pelo comando `codex mcp add` |
| `POST /api/clients/cursor` | O mesmo no Grok Build (antes Cursor), no `~/.cursor/mcp.json` de todos os projetos (com uma cópia do arquivo anterior) |
| `POST /api/clients/antigravity` | O mesmo no Antigravity (app, editor e `agy`), no `~/.gemini/config/mcp_config.json` (com uma cópia do arquivo anterior) |
| `POST /api/app/open` | Só no app: abre a janela, opcionalmente numa página: `{"path": "/status"}` |
| `GET /api/webhooks` | Os webhooks, com o estado e a última entrega de cada um ([abaixo](#webhooks)) |
| `POST /api/webhooks` | Cria um webhook e devolve o segredo que assina as entregas |
| `GET /api/webhooks/{id}` | Um webhook |
| `PATCH /api/webhooks/{id}` | Altera um webhook; `{"enabled": true}` religa um que foi desligado |
| `DELETE /api/webhooks/{id}` | Apaga um webhook |
| `POST /api/webhooks/{id}/test` | Manda uma entrega de teste agora e diz o que voltou |
| `GET /api/media` | Quanto ocupam os arquivos que as ferramentas baixaram: por tipo, por conversa, repetidos |
| `POST /api/media/retention` | Por quantos dias guardar os arquivos baixados: `{"days": 30}`, ou `0` para guardar sempre |
| `POST /api/media/purge` | Apaga os arquivos baixados (`{"what": "media"}`, opcionalmente só os de mais de `older_than_days`) ou as exportações (`{"what": "exports"}`) |
| `POST /mcp/files` | Recebe um arquivo para enviar (o corpo do pedido, ou o arquivo de um formulário; `?name=` dá o nome) e devolve a referência `upload:…` para o `url` do `send_media_message`. Pede o token, quando há um, como o `/mcp`. Aqui, no próprio computador, um caminho já basta; é o caminho de quem chega pelo [modo servidor](servidor.md#enviar-arquivos) |
| `GET /health` | O relatório de saúde completo; responde 503 quando algo falha |
| `GET /healthz` | Só diz que o processo está de pé |

Um erro volta como `{"error": "…"}`, em português, com o status 409 quando é
algo a resolver (por exemplo, um WhatsApp já conectado).

## `GET /api/status`

```json
{
  "app": "WhatsApp MCP Local",
  "version": "1.2.0",
  "desktop": true,
  "mcp_url": "http://127.0.0.1:47821/mcp",
  "whatsapp": {
    "state": "connected",
    "paired": true,
    "connected": true,
    "phone": "+55 (11) 91234-5678",
    "name": "Maria Silva",
    "label": "Pessoal",
    "last_message_at": "2026-10-06T03:15:49Z"
  },
  "pairing": { "state": "idle" },
  "health": { "status": "ok", "summary": "working: connected to WhatsApp and receiving messages", "checks": [] },
  "next": "ready"
}
```

`whatsapp.connected` é verdadeiro quando o WhatsApp está recebendo e pronto para
enviar.

Enquanto o QR code está na tela, `pairing` traz também o texto que ele
codifica, para outro programa desenhar o código (um terminal, uma página, um
bot), e `qr_version`, que muda a cada vez que o WhatsApp troca o código:

```json
"pairing": {
  "state": "qr",
  "qr_png": "http://127.0.0.1:47821/api/pair/qr.png",
  "qr": "https://wa.me/settings/linked_devices#2@…",
  "qr_version": 2
}
```

O texto liga a conta de quem ler o código a este computador: passe-o só para
quem vai ler. `next` diz o que fazer:

| `next` | Significa | O que fazer |
|---|---|---|
| `ready` | Conectado, recebendo e pronto para enviar | Usar o MCP |
| `pair` | Nenhum WhatsApp conectado | Abrir o app (a primeira tela já mostra o QR code), chamar `POST /api/pair` ou, no terminal, `whatsapp-mcp pair` |
| `scan` | Esperando a pessoa no celular | Ler o QR code (`pairing.qr_png` ou `pairing.qr`, também na janela do app) ou digitar `pairing.code` |
| `syncing` | Conectado; o celular está mandando o histórico | Esperar alguns minutos |
| `wait` | Abrindo, reconectando ou pausado por instantes | Perguntar de novo em alguns segundos |
| `error` | A sincronização parou | Ler `health.checks`: cada verificação que falha diz o que fazer |

No celular, o QR code se lê em *WhatsApp › Configurações › Dispositivos
conectados › Conectar dispositivo*; o código, no mesmo lugar, em *Conectar com
número de telefone*.

## Webhooks

Um webhook é um endereço que recebe um `POST` a cada mensagem nova, para um
script neste computador (ou na rede) agir por conta própria: responder,
registrar, avisar em outro lugar. Para criar:

```sh
curl -s -X POST -H 'Content-Type: application/json' \
  -d '{"url": "http://127.0.0.1:8080/whatsapp", "events": ["message"]}' \
  http://127.0.0.1:47821/api/webhooks
```

| Campo | O que é |
|---|---|
| `url` | O endereço, `http://` ou `https://` (obrigatório) |
| `events` | O que ele recebe: `message` (mensagens novas, o padrão), `reaction` (reações), `receipt` (as suas mensagens entregues, lidas ou ouvidas), `poll_vote` (votos em enquetes, com o placar) e `online` (o WhatsApp voltou a ficar acessível neste computador) |
| `include_own` | `true` também entrega as mensagens que a própria conta manda, do celular ou pelas ferramentas |
| `chats` | Só estas conversas (JIDs); vazio, todas |
| `enabled` | `false` desliga sem apagar |

A resposta traz o `secret`, uma única vez: ele assina cada entrega. Cada
entrega é um `POST` com JSON e estes cabeçalhos:

- `X-WhatsApp-MCP-Event`: `message`, `reaction`, `receipt`, `poll_vote` ou `online`;
- `X-WhatsApp-MCP-Delivery`: o id da entrega;
- `X-WhatsApp-MCP-Signature`: `sha256=` seguido do HMAC-SHA256 do corpo com o
  segredo, em hexadecimal. Confira antes de confiar no conteúdo.

```json
{
  "event": "message",
  "delivery_id": "9f2c41d07a3b8e65",
  "sent_at": "2026-10-07T12:00:01Z",
  "message": {
    "id": "3EB0C767D26A1D8B1E",
    "chat_jid": "5511912345678@s.whatsapp.net",
    "chat_name": "Maria Silva",
    "group": false,
    "timestamp": "2026-10-07T12:00:00Z",
    "from_me": false,
    "sender_jid": "5511912345678@s.whatsapp.net",
    "sender_name": "Maria Silva",
    "text": "Oi! Você vem amanhã?",
    "reply_to": { "id": "3EB0A1…", "text": "Combinado então" }
  },
  "account": { "label": "Pessoal", "phone": "+55 (11) 91234-5678" }
}
```

`account` é o número em que a mensagem chegou, com o nome que a pessoa deu a
ele na aba WhatsApp (`label`, ausente quando não tem nome). Serve para um mesmo
script atender mais de um número.

Uma mensagem com mídia traz `media` (`type`, `mime_type`, `filename`, `bytes`,
`caption`), sem o arquivo: se precisar dele, o script pede pelo MCP
(`download_media`, que o devolve do jeito que chegou). Uma reação traz
`reaction` (`to`, `emoji`; vazio quando foi removida); uma confirmação, `receipt` (`message_ids`, `type`:
`delivered`, `read` ou `played`); um voto em enquete, `poll_vote` (`poll_id`,
`chat_jid`, `voter_jid`, `selected`: vazio quando a pessoa tirou o voto, `null`
quando não deu para ler o voto; e o placar, `question`, `options`, `tally` e
`voters`, quando a enquete está neste computador). Só chegam mensagens novas: o histórico que o
celular manda depois de conectar não é entregue.

`online` avisa que o WhatsApp voltou a ficar acessível neste computador, para um
script rodar o que precisa das conversas nessa hora (por exemplo, resumir o que
chegou à noite). Traz `online.reason`: `started` (o app abriu, com o computador
ou à mão), `woke` (o computador acordou) ou `reconnected` (a internet ou o
WhatsApp voltou depois de ao menos dois minutos fora), e, quando o app sabe,
`offline_since` e `offline_seconds` (o tempo fora até a conexão voltar). O aviso
espera até 3 minutos o histórico que o celular manda ao conectar assentar; se ele
demorar mais, o aviso sai antes de o histórico terminar. Não chega nas pausas
curtas das ferramentas nem numa queda de poucos segundos, e o filtro de conversas
(`chats`) não se aplica a ele. Os despertares curtos do macOS (Power Nap) também
podem mandar `woke`: quem roda uma tarefa a cada aviso faz bem em guardar um
intervalo mínimo entre elas.

**Entrega.** Cada webhook tem uma fila, entregue em ordem. Qualquer resposta
`2xx` conta como entregue; responda em até 3 segundos e faça o trabalho
pesado depois. Uma entrega que falha é tentada de novo, em intervalos
crescentes, até 10 vezes em menos de um minuto, com as mensagens seguintes
esperando na fila. Na 10ª falha o webhook é **desligado** e a fila de
pendentes é **descartada**; `GET /api/webhooks` mostra `enabled: false`,
`disabled_at` e `disabled_reason`, e `PATCH` com `{"enabled": true}` o religa,
com a fila vazia. `POST /api/webhooks/{id}/test` manda uma entrega de teste
(com `"test": true`) sem contar para o desligamento.

A mesma configuração aparece em **Configurações › Webhooks**, no app e no
painel da linha de comando, e o botão **Documentação** do card abre uma página
com um exemplo de cada tipo de aviso, os campos, a conferência da assinatura e
um receptor mínimo em Python.

Os webhooks precisam de um wacli que entregue mensagens novas (o que vem com o
app entrega); com um mais antigo, `GET /api/webhooks` responde
`"available": false`.

## Pela linha de comando

A versão de linha de comando tem um comando para cada coisa desta API, com
saída em JSON e códigos de saída para scripts: `whatsapp-mcp status`, `pair`,
`logout`, `webhooks`… Veja [Num servidor sem tela](servidor.md).

## Exemplos

```sh
# macOS e Linux
curl -s http://127.0.0.1:47821/api/status
curl -s -X POST -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:47821/api/pair
curl -s -X POST -H 'Content-Type: application/json' -d '{"phone": "+55 11 91234-5678"}' http://127.0.0.1:47821/api/pair
curl -s -X POST -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:47821/api/clients/claude-code
```

```powershell
# Windows (PowerShell)
Invoke-RestMethod http://127.0.0.1:47821/api/status
Invoke-RestMethod -Method Post -ContentType 'application/json' -Body '{}' http://127.0.0.1:47821/api/pair
Invoke-RestMethod -Method Post -ContentType 'application/json' -Body '{}' http://127.0.0.1:47821/api/app/open
```
