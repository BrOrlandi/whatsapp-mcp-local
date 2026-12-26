# Desenvolvimento

Go 1.26 ou mais novo. O app usa cgo no macOS (Xcode) e no Linux (GTK 3 e
WebKitGTK 4.1); a linha de comando e o bridge, não.

```sh
go test ./...
go build -o bin/whatsapp-mcp ./cmd/whatsapp-mcp         # a linha de comando
go build -o bin/whatsapp-mcp-bridge ./cmd/whatsapp-mcp-bridge
```

## Os programas

| Pasta | O que é |
|---|---|
| `cmd/app` | o app (Wails v3): janela, bandeja, ciclo de vida, migração, atualizações |
| `cmd/whatsapp-mcp` | a linha de comando: `serve`, `service install`, `pair`, `status`, `bridge`… ([Num servidor sem tela](servidor.md)) |
| `cmd/whatsapp-mcp-bridge` | o stdio que o Claude Desktop inicia, dentro do app |
| `internal/daemon` | o núcleo que o app e a linha de comando rodam: supervisor, índice, MCP, painel, HTTP |
| `internal/platform` | o que muda por sistema: pastas, processos (grupos e sinais; Job Object e `CTRL_BREAK` no Windows) |
| `internal/sidecar` | baixar e conferir os programas da transcrição |
| `internal/updater` | as atualizações do app |

## O app

```sh
scripts/build-macos.sh              # build/bin/WhatsApp MCP.app e WhatsApp-MCP.dmg (universal)
ARCHS=arm64 scripts/build-macos.sh  # só para este Mac, mais rápido
```

O `.dmg` abre com um fundo que manda arrastar o app para Applications
(`build/darwin/dmg-settings.py`); quem o monta é o `dmgbuild`, rodado pelo `uv`
(`brew install uv`).

Sem `SIGN_IDENTITY`, o app é assinado ad hoc e roda só neste Mac. Com
`SIGN_IDENTITY="Developer ID Application: …"` ele sai assinado, e com
`NOTARY_KEY`, `NOTARY_KEY_ID` e `NOTARY_ISSUER` (uma chave da API do App Store
Connect) o `.dmg` também é notarizado.

O Windows e o Linux compilam em qualquer máquina com Docker:

```sh
# Windows: o instalador NSIS, compilado sem cgo
docker run --rm -v "$PWD:/src" -w /src golang:1.26 bash -c \
  'apt-get update -qq && apt-get install -y -qq nsis unzip && scripts/build-windows.sh'

# Linux: .deb e AppImage, no Ubuntu 22.04 de build/linux/Dockerfile, na arquitetura da máquina
docker build -t wamcp-linux-build build/linux
docker run --rm --privileged -v "$PWD:/src" -w /src wamcp-linux-build scripts/build-linux.sh
```

### Rodar o app com dados de exemplo

Com `WHATSAPP_MCP_DATA` apontando para outra pasta, o app roda separado do que
estiver instalado (inclusive de outra cópia aberta), sem tocar nos dados reais:

```sh
T=$(mktemp -d); mkdir -p $T/store $T/data
WACLI_STORE_DIR=$T/store wacli --json doctor >/dev/null
sqlite3 $T/store/wacli.db < scripts/preview/seed.sql
echo '{"port":47892,"autostart":false,"seen":["first-run"]}' > $T/data/config.json
WHATSAPP_MCP_DATA=$T/data WACLI_STORE_DIR=$T/store WACLI_BIN=$PWD/scripts/preview/fake-wacli \
  "build/bin/WhatsApp MCP.app/Contents/MacOS/WhatsApp MCP"
```

Com o QR code na tela, `touch $T/store/SCAN` finge que o celular leu o código.
O `config.json` com `autostart: false` evita registrar o build de teste para
abrir com o sistema.

## Painel no navegador, com dados de exemplo

```sh
scripts/preview.sh                    # primeira vez: a tela do QR code
PREVIEW_PAIRED=1 scripts/preview.sh   # já pareado, com conversas de exemplo
```

O painel sobe em `http://127.0.0.1:47890` com um wacli falso
(`scripts/preview/fake-wacli`) que repassa as leituras para o wacli de verdade,
sobre um banco preenchido por `scripts/preview/seed.sql`. Só o que depende de
um celular é simulado: pareamento, sync e pedidos de histórico.

## A interface

As decisões de desenho do painel (texto, cores, cards, modais, linhas e
botões, movimento) e as peças do `style.go` para reaproveitar estão em
[interface.md](interface.md). Leia antes de mudar uma tela; ele termina com a
lista do que conferir antes de entregar.

## Idiomas

O app fala português (Brasil), espanhol e inglês. O texto continua escrito em
português no código, e é ele a chave: `{{t "…"}}` e `{{tf "… %s …" .X}}` nos
templates, `i18n.T("…")` e `i18n.Tf("…", x)` no Go, `t("…")` nos scripts do
painel. `internal/i18n/locales/es.json` e `en.json` levam cada texto à sua
tradução; o que não tiver tradução aparece em português. Um valor guardado para
depois (uma lista, um rótulo de tabela) leva `i18n.N("…")` onde é escrito e é
traduzido onde aparece.

O idioma é escolhido nos botões com bandeira da instalação (a tela do QR code
e a seguinte), com o nome de cada idioma no idioma do painel ao passar o mouse,
ou em *Configurações › Idioma*, no app e na linha de comando, e fica em
`config.json` (`"language"`); vazio, segue o do sistema. Um `config.json` sem
`"language"` é de uma versão anterior aos idiomas: quem atualiza continua em
português, mesmo com o computador em inglês, e só uma instalação nova segue o
sistema; na linha de comando, uma pasta de dados já em uso sem `config.json`
também fica em português, e uma nova ganha o seu na primeira execução. Os dois passam por `POST /api/idioma`, e a página volta no idioma novo. Na linha de comando,
`WHATSAPP_MCP_LANG` tem a palavra final quando o serviço inicia.

O idioma é só da interface. O que vai para programas não muda com ele: as
descrições e respostas das tools continuam em inglês para a IA (com os nomes das
telas em português, como antes), e os avisos dos webhooks, o de teste também,
levam as mensagens, os nomes e os valores como sempre. Os testes
`TestEventsDoNotFollowTheLanguage` (webhook), `TestAnswersDoNotFollowTheLanguage`
(mcp), `TestTranscribeErrorsDoNotFollowTheLanguage` (localasr) e
`TestFallbackNamesDoNotFollowTheLanguage` (index) conferem isso.

`go test ./internal/i18n` falha quando um texto novo não tem tradução nos dois
catálogos, quando uma tradução troca os `%s`/`%d` de lugar e quando um catálogo
traduz um texto que o código não usa mais. `coverage_test.go`, no mesmo pacote,
procura o texto que escapou do catálogo: palavras e atributos (`title`,
`aria-label`, `alt`, `placeholder`) nos templates fora de `{{t}}`, textos dos
scripts fora de `t()` e textos em português no Go fora de `i18n.T`/`Tf`/`N`. É
uma heurística (acento ou palavra que só as chaves em português têm); o que é
igual em todo idioma vai nas listas do próprio teste. Para outro idioma: um `locales/xx.json`
e uma linha em `i18n.Languages`.

## Testes

Os testes do supervisor, do pareamento, da recuperação de órfãos e do núcleo
usam um wacli falso escrito em Go (`internal/wacli/testdata/fakewacli`),
compilado no início dos testes, que imita o lock do store, o socket de
delegação, o `sync --follow` e o `auth`. Por ser Go, roda nos três sistemas, e
o CI (`.github/workflows/ci.yml`) roda tudo no macOS, no Windows e no Linux.
Eles cobrem, entre outros:

- operações exclusivas pausam e religam o sync, e envios concorrentes esperam;
- operações pedidas juntas e as conversas de um histórico dividem uma pausa,
  dentro dos limites, e nenhuma fica presa em erro, cancelamento ou ao fechar;
- o que vai pelo sync não o interrompe, cai na pausa com um wacli antigo e não
  se repete quando a resposta se perde;
- o pareamento vai do QR code até o sync rodando, e entrega o histórico ao sync;
- parar o núcleo não deixa nenhum wacli rodando;
- trocar a porta abre a nova antes de fechar a antiga, recusa uma porta ocupada
  sem derrubar a atual, e a variável de ambiente vence o `config.json`;
- o bridge segue o app para a porta nova;
- todas as páginas do painel renderizam dentro do app;
- o atualizador recusa um arquivo que não confere com o `checksums.txt` e, no
  macOS, um `.app` com a assinatura quebrada.

A transcrição de ponta a ponta (baixar os pacotes, conferir e transcrever um
áudio) só roda quando pedida, porque executa os programas de verdade:

```sh
WAMCP_E2E_PACKAGES=<pasta com os pacotes e um manifest.json> WAMCP_E2E_AUDIO=voz.ogg \
  WAMCP_E2E_EXPECT=<palavra> WAMCP_E2E_MODEL=<modelo já baixado> \
  go test -run TestInstallAndTranscribe ./internal/localasr
```

Com `WAMCP_E2E_PACKAGES=published`, ele baixa os pacotes fixados em
`internal/sidecar/manifest.json`, do release publicado.

Os testes de integração com as ferramentas de IA de verdade (o Claude Desktop
no Windows, numa VM do VMPal, e no macOS, num Mac de testes) também só rodam
sob demanda, e têm roteiro próprio: [testes-integracao.md](testes-integracao.md).

## Publicar

Toda versão é compilada e publicada à mão, neste Mac: o GitHub Actions só roda
os testes. O instalador do Windows não é assinado.

- **Antes de tudo, os testes de integração:** `scripts/integration.sh` compila
  o que vai sair, instala no Mac de testes e passa por todas as funções do app
  com o WhatsApp de verdade ([testes-integracao.md](testes-integracao.md#suíte-automática)).
  Só se publica com tudo verde.

- **Uma versão do app:** com o `CHANGELOG.md` escrito e a tag `vX.Y.Z` criada
  (anotada), `scripts/release.sh X.Y.Z` compila a tag num clone à parte e deixa
  em `dist/vX.Y.Z/` o `.dmg` assinado e notarizado, o instalador do Windows, o
  AppImage e o `.deb` (amd64 e arm64, em Docker), a linha de comando de cada
  sistema e o `checksums.txt`. O `.dmg`, o instalador do Windows e os AppImage
  vão duas vezes, com os mesmos bytes: com o nome fixo, que o atualizador do
  app procura e que nunca muda, e com a versão antes da extensão
  (`WhatsApp-MCP-X.Y.Z.dmg`, `WhatsApp-MCP-Setup-X.Y.Z.exe`,
  `WhatsApp-MCP-<arch>-X.Y.Z.AppImage`), que é o que a página de download
  entrega. Ele precisa de `SIGN_IDENTITY`
  (`Developer ID Application: …`), `NOTARY_KEY` (o `.p8` da chave da API do
  App Store Connect), `NOTARY_KEY_ID` e `NOTARY_ISSUER`. Depois:

  ```sh
  git push origin main vX.Y.Z
  gh release create vX.Y.Z --verify-tag --latest --title "WhatsApp MCP Local X.Y.Z" \
    --notes-file <a entrada do CHANGELOG mais os avisos de instalação> -- dist/vX.Y.Z/*
  ```

  e abrir https://whatsappmcp.com.br/download para ver a versão nova
  em todos os sistemas.
- **Na 1.10, junto com a release: o site deixa de dizer que a transcrição não
  funciona no Windows.** Só com a 1.10 publicada o Windows recebe o motor do
  `sidecars-2` (#14, #20); antes disso o texto do site ainda vale. No mesmo
  push da release (um push em `site/` publica o site na hora):
  - [ ] `site/ajuda/transcricao/index.html`: a seção "No Windows";
  - [ ] `site/en/download/index.html` e `site/es/download/index.html`: a linha
    `os__req` do Windows sobre transcrever áudios;
  - [ ] `site/ferramentas/index.html` (e `en`/`es`): o "no Windows, ainda não"
    do `transcribe_audio`;
  - [ ] `scripts/site-dados/ferramentas.json`: gerar de novo
    (`scripts/site-telas.sh`), com a descrição nova do `transcribe_audio`.
- **Na 1.10, junto com a release: o site do servidor diz os níveis novos.**
  A página de permitir acesso passou a dizer *Completo* e *Só leitura*; até a
  1.10 sair, o site ainda descreve a 1.9. No mesmo push da release:
  - [ ] `site/servidor/index.html` (e `en`/`es`): "tudo, ou só ler" vira
    "Completo ou Só leitura".
- **Na 1.10, junto com a release: o site cita o Antigravity.** O Conectar da
  1.10 tem o Antigravity entre as ferramentas; até a release, o site lista só
  as da 1.9. No mesmo push da release:
  - [ ] `site/index.html` (e `en`/`es`): as listas de ferramentas (o "um
    clique liga…", a legenda *Escolher a ferramenta*, "como o Claude Desktop,
    o Claude Code, o Codex e o Grok Build" e a pergunta de com quais
    ferramentas funciona) ganham o Antigravity, que também liga com um clique;
  - [ ] a captura da tela *Escolher a ferramenta* (`scripts/site-telas.sh`),
    que passa a mostrar o Antigravity.
- **A imagem Docker do modo servidor:** o `scripts/release.sh` confere logo no
  começo, antes de compilar ou notarizar qualquer coisa, que o Docker está
  rodando e guarda imagens de duas plataformas (o armazenamento containerd).
  No fim, `scripts/build-image.sh X.Y.Z` (que também roda sozinho) monta a
  imagem para `amd64` e `arm64` no Docker deste Mac (o nome vem do
  `compose.yml`), e nunca a publica. Antes, a etapa de servidor dos testes de
  integração sobe a imagem e passa pelo login, por uma chave, pelo OAuth e
  por uma chamada de ferramenta, sem conta do WhatsApp:
  `go test -tags integration_server -count=1 ./integration/`. Depois da
  release, `docker login ghcr.io` e `scripts/push-image.sh X.Y.Z` publicam as
  tags `X.Y.Z` e `latest`, com confirmação. Uma versão de teste
  (`X.Y.Z-beta.N`) sai só com a própria tag, nunca como `latest`, e a release
  dela no GitHub vai com `--prerelease --latest=false`.
- **Os programas da transcrição** mudam pouco, e saem num release `sidecars-N`
  à parte, que não é marcado como o mais recente (o atualizador do app não o
  confunde com uma versão). Cada sistema compila com `scripts/sidecars/`
  (`build-whisper.sh` e `build-ffmpeg.sh`; no Mac, precisa do `cmake`):

  ```sh
  # macOS: whisper universal com Metal, ffmpeg de cada arquitetura unido com lipo
  scripts/sidecars/build-whisper.sh out/mac
  ARCH=arm64 scripts/sidecars/build-ffmpeg.sh out/ff-arm64
  ARCH=x86_64 scripts/sidecars/build-ffmpeg.sh out/ff-x86_64
  lipo -create -output out/mac/ffmpeg out/ff-arm64/ffmpeg out/ff-x86_64/ffmpeg
  SIGN_IDENTITY="Developer ID Application: …" scripts/sidecars/package.sh darwin universal out/mac pkg

  # Linux, uma vez por arquitetura (--platform linux/arm64 e linux/amd64)
  docker run --rm --platform linux/$ARCH -v "$PWD:/src" -w /src wamcp-linux-build:$ARCH bash -c \
    'scripts/sidecars/build-whisper.sh out/linux-$ARCH && scripts/sidecars/build-ffmpeg.sh out/linux-$ARCH && scripts/sidecars/package.sh linux $ARCH out/linux-$ARCH pkg'

  # Windows: whisper e ffmpeg cruzados com MinGW-w64 numa imagem Debian 13 fixada
  # (a do build do Linux, Ubuntu 22.04, tem um MinGW velho demais); para se um
  # dos dois importar uma DLL de runtime (MSVCP140, VCRUNTIME140, libstdc++…)
  scripts/sidecars/build-windows.sh out && mv out/transcription_windows_amd64.zip pkg/

  scripts/sidecars/manifest.py sidecars-N pkg   # fixa os pacotes em internal/sidecar/manifest.json
  gh release create sidecars-N --latest=false --title "Transcrição (sidecars-N)" --notes "…" pkg/*
  ```

  Um `sidecars-N` pode trazer só os sistemas que mudaram: `manifest.py
  sidecars-N pkg --keep <arquivo>…` mantém a entrada atual de cada pacote
  nomeado (que continua apontando para o release que o publicou), e sem o
  `--keep` falta de pacote é erro. Programas de outro pacote que o fixado são
  trocados pelo app sozinho quando ele abre (`sidecar.Outdated`), então um
  pacote republicado igual, com outro endereço, faria todo mundo baixá-lo de
  novo à toa. O `sidecars-2` só trouxe o Windows de CPU; o pacote CUDA, que
  nada aqui compila, fica sempre o do `sidecars-1` (o build oficial, que
  precisa do runtime do Visual C++: o app só o escolhe com placa NVIDIA e esse
  runtime, e volta para o de CPU se ele não abrir):

  ```sh
  scripts/sidecars/manifest.py sidecars-2 pkg --keep transcription_darwin_universal.tar.gz \
    transcription_linux_amd64.tar.gz transcription_linux_arm64.tar.gz transcription_windows_amd64_cuda.zip
  ```

  Antes de publicar, `WAMCP_E2E_PACKAGES=pkg` testa a instalação e a
  transcrição a partir deles; depois, `WAMCP_E2E_PACKAGES=published`, a partir
  do release.
- **O wacli:** a versão e os sha256 ficam em `build/wacli.env`. Trocar a versão
  é trocar esse arquivo, rodar os testes e publicar uma versão nova do app.
- **Os ícones** saem de `build/icons/*.svg` com `scripts/icons.sh`.
