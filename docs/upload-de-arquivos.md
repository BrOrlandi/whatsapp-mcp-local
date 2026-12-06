# Enviar arquivos de outro computador

Como uma ferramenta de IA ligada ao [modo servidor](servidor.md) envia no
WhatsApp um arquivo que está no computador dela, e não num endereço `https`.
O guia de uso está em [servidor.md](servidor.md#enviar-arquivos); aqui ficam
os contratos, os limites, o modelo de ameaças e como desligar. Responde à
issue #12.

## Como funciona

O servidor não lê os arquivos de quem chama. O arquivo sobe antes para o
servidor, que devolve uma referência `upload:<id>`, e o `send_media_message`
recebe essa referência no `url`. Há três jeitos de subir:

| Quem | Como sobe | Credencial |
|---|---|---|
| Uma ferramenta que roda comandos (Claude Code, Codex, Grok Build) | Pede o envio com o caminho do arquivo; a resposta traz um `curl` para um endereço de uso único; ela roda e envia com a referência | O próprio endereço (veja abaixo) |
| Claude Desktop pela ponte (`whatsapp-mcp bridge --url`) | A ponte, que roda no computador do arquivo, vê o caminho no pedido, sobe o arquivo e troca o caminho pela referência | A chave da ponte |
| Um script ou o n8n | `POST /mcp/files` | A chave (`Authorization: Bearer`) |

O Claude no navegador e o ChatGPT não rodam comandos nem têm a ponte: para
eles, o arquivo continua precisando de um endereço `https`.

Por que um endereço de uso único, e não o `curl` com a chave: o modelo nunca vê
a chave nem o token do login, que ficam com o cliente MCP, e não deve passar um
segredo por um comando. O endereço é como os links do `download_media`: o
segredo está nele, e ele vale pouco e para uma coisa só.

## Contratos

### `POST /mcp/files`

- **Credencial:** a mesma do `/mcp`. No endereço público, uma chave ou um
  token de login; no endereço local, o token, quando há um.
- **Corpo:** o arquivo cru (`curl --data-binary @arquivo`) ou o arquivo de um
  formulário `multipart/form-data` (`curl -F file=@arquivo`). `?name=` dá o
  nome; sem ele, vale o do formulário, ou `file` com a extensão do tipo.
- **201:**

  ```json
  {"url": "upload:3f9c0a7b5e2d4c1f8a6b9e0d7c3f2a1b", "name": "foto.jpg", "bytes": 48213,
   "mime_type": "image/jpeg", "expires_at": "2026-12-05T19:30:00Z",
   "next": "call send_media_message with this url; the file is deleted once sent, or after an hour"}
  ```

- **Erros**, sempre como `{"error": "…"}`, no endereço público e no local: 401
  sem credencial ou com uma errada; 403 para uma conexão que não pode enviar
  (*Só leitura*, ou sem a ferramenta `send_media_message`); 413 acima de 100 MiB;
  429 com a cota cheia; 400 vazio ou interrompido.

### `POST /mcp/files/<endereço>`

O endereço de uso único que a resposta de um envio dá. Sem credencial: o
segredo do endereço (192 bits) é a credencial. Vale 15 minutos e uma vez; o
arquivo sobe para a conexão que pediu o envio, com o nome do caminho dado.
Vencido, usado ou inventado: 401 no endereço público sem credencial, 404 no
endereço local ou com uma credencial, sempre com o que fazer (pedir outro
endereço chamando o envio de novo com o caminho). As mesmas respostas do
anterior no resto.

### `send_media_message`

Compatível com o que já existia: o `url` passa a aceitar também
`upload:<id>`. Um caminho ou um `http(s)` continuam como antes no computador
do app; de outro computador, `https` continua valendo, e um caminho, que
antes era recusado, agora responde (sem erro, com `"sent": false`) com o
comando que sobe o arquivo.

- A referência só vale para a conexão que subiu o arquivo; a de outra é
  respondida como inexistente.
- O tipo do conteúdo precisa combinar com o `type`: um PDF não vai como
  `image`. `document` aceita qualquer coisa; `sticker` precisa ser WebP. Um
  conteúdo que o servidor não reconhece (um vídeo QuickTime, um MP3 sem tags)
  vale pelo nome, como num envio por caminho ou URL.
- Um documento vai com o nome que o arquivo tinha, acentos e espaços
  incluídos, a não ser que `filename` diga outro.
- `dry_run` confere o arquivo sem usá-lo.
- **Enviado:** o arquivo é apagado. **Recusado** (o WhatsApp ou o wacli
  disseram que não): fica até a hora acabar, para uma nova tentativa.
- **Incerto:** quando o wacli recebeu o envio e a resposta não voltou (passou
  do tempo, quem chamou desistiu, ou a resposta veio ilegível), o resultado é
  `"sent": "uncertain"`, com a orientação de conferir a conversa
  (`get_chat_messages`) antes de enviar de novo. Nada é reenviado sozinho. O
  arquivo fica até a hora acabar, para que um reenvio decidido depois de
  conferir seja possível sem subir de novo, por quem tem a referência
  `upload:` (quem subiu pelo comando ou pelo `POST /mcp/files`). Pela ponte, a
  referência fica com a ponte: um novo envio com o caminho sobe o arquivo de
  novo. Isso vale para todo envio, não só de arquivos; numa edição incerta, a
  orientação é ler a mensagem e comparar o texto.
- Dois envios ao mesmo tempo com a mesma referência: o segundo é recusado
  ("está sendo enviado agora"), para o arquivo nunca sair duas vezes por
  corrida.

## Limites

| O quê | Limite |
|---|---|
| Tamanho | 100 MiB, o do WhatsApp, contado enquanto chega |
| Arquivos esperando envio | 10 por conexão; 1 GiB somando todas |
| Subindo ao mesmo tempo | 2 por conexão |
| Vida de um arquivo | 1 hora, ou até ser enviado, ou até o servidor reiniciar |
| Endereços de uso único | 15 minutos, uma vez, 20 por conexão ao mesmo tempo |
| Tempo para o arquivo chegar | 20 minutos (os outros pedidos têm 30 segundos); pela ponte, 15 minutos, o tempo que ela espera por um pedido |

## Modelo de ameaças

| Ameaça | O que impede |
|---|---|
| Alguém sem credencial sobe arquivos (enche o disco, planta conteúdo) | `/mcp/files` pede a credencial do MCP; o corpo só é lido depois dela; endereços de uso único são aleatórios (192 bits), curtos e de uma vez |
| Uma conexão *Só leitura* envia mídia subindo um arquivo | Subir exige poder usar `send_media_message`; o envio passa pela mesma regra |
| Uma conexão envia o arquivo de outra | Cada arquivo pertence a uma chave ou a um login (o id da conexão, que sobrevive à renovação do token); a referência de outra é respondida como inexistente, sem dizer que existe |
| Adivinhar uma referência | 128 bits aleatórios; e não adiantaria sem ser a conexão dona |
| Caminho no nome ou na referência (`../`, `/etc/passwd`) | A referência só é procurada numa tabela, e só se for 32 dígitos hex; o nome perde as pastas e fica só com letras, números, `.`, `-` e `_` no disco; cada arquivo nasce numa pasta nova com nome aleatório, criado com `O_EXCL` |
| Links simbólicos | O servidor não segue nenhum: nunca abre um arquivo por um nome que veio de fora; a pasta `uploads/` é esvaziada ao iniciar sem seguir links (o que um link apontava fica intacto). Quem já escreve na pasta de dados do servidor está fora deste modelo: já tem a sessão do WhatsApp |
| Mentir o tipo (um texto ou um zip como "foto.jpg") | O tipo vem do conteúdo: um conteúdo reconhecido que não é imagem (texto, PDF, zip) não vai como imagem, seja qual for o nome. Um conteúdo que o servidor não reconhece (um executável, um vídeo QuickTime) vale pelo nome, como num envio por caminho ou URL |
| Ler o arquivo de volta, ou de um caminho qualquer do servidor | Nada serve os arquivos; quem é de fora continua sem poder dar um caminho do servidor; as respostas trocam a pasta `uploads/` por um nome curto |
| Encher o disco | Os limites acima; o espaço de cada upload é reservado antes de ele chegar, então uploads ao mesmo tempo não passam de 1 GiB somados; um arquivo interrompido é apagado na hora |
| Envio em dobro (tentativa automática, corrida) | Nada reenvia sozinho; envio incerto é marcado como tal; um envio por vez por arquivo |
| A ponte manda para o servidor um arquivo do computador que a IA nomeou (uma instrução escondida numa mensagem pode pedir um arquivo sensível) | É o mesmo risco que o app já tem no próprio computador, onde o `send_media_message` lê qualquer caminho ([plano-seguranca.md](plano-seguranca.md#arquivos-que-podem-ser-enviados)): a ponte só sobe arquivos comuns, até 100 MiB, só para o servidor configurado nela, e o arquivo só sai para o WhatsApp no envio. Uma lista de pastas permitidas, para os dois casos, está em aberto nesse plano |
| Segredos e conteúdo no log | O log de diagnóstico guarda só tamanho e tipo; o `url` das chamadas fica de fora; o endereço de uso único aparece como `/mcp/files/…` |

Permissões: a pasta de cada arquivo é `0700` e o arquivo, `0600`, do usuário do
servidor.

## Requisitos para instalar

- **Proxy:** deixe passar corpos de 110 MB em `/mcp/files`. O nginx recusa
  acima de 1 MB por padrão: `client_max_body_size 110m;` (o exemplo do
  instalador já traz). O Caddy não limita por padrão.
- **Túnel da Cloudflare:** o plano grátis aceita até 100 MB por pedido,
  pouco abaixo dos 100 MiB do WhatsApp.
- **Disco:** até 1 GiB em `uploads/`, na pasta de dados do servidor.
- **Tempo:** um proxy com tempo de leitura curto corta uploads lentos; o
  exemplo do nginx usa 15 minutos.

## Como desligar

Nada é guardado de forma permanente, a não ser os arquivos que esperavam
envio: ao voltar para a versão anterior, a pasta `uploads/`, na pasta de dados
do servidor, fica para trás, porque a versão anterior não a usa nem a limpa.
Depois de voltar, apague-a à mão (é seguro; nada mais a lê). Sem voltar de versão, para tirar o recurso só
do endereço público, basta o proxy recusar `/mcp/files` (no nginx,
`location /mcp/files { return 403; }`): os envios por `https` e no próprio
servidor continuam como antes.

## Relação com a PR #8

A PR #8 (`BrOrlandi/cli-headless`, o app do Mac como controle de um servidor,
por um canal Noise próprio) foi substituída pelo modo servidor da 1.9 (veja
[plano-servidor.md](plano-servidor.md)), e esse caminho não volta. O upload
usa só o transporte do modo servidor que já existe (o endereço público, as
chaves e o OAuth) e não depende dela nem a enfraquece. No desenho da PR #8, o
app do Mac servia o MCP no próprio computador, então um caminho local já
chegaria; o mesmo resultado aqui vem da ponte.
