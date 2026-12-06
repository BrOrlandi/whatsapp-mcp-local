# Plano: permissões no app local e uma lista só de conexões (1.10)

> Status: proposta de 2026-12-04, com as decisões do Bruno de 2026-12-05
> (seção 8); fases 0 a 4 implementadas em 2026-12-05 (falta a 5, a release).
> O login local registra os clientes por cadastro dinâmico (RFC 7591), sem
> documento de cliente na internet: o Claude Code e o Codex entram assim, e
> nada sai do computador. Parte da pergunta dele sobre login e
> permissões no app local e no servidor, e da resposta dada na mesma sessão.

## 0. Resumo

**Objetivo.** Dar ao app do computador o mesmo controle que o servidor já
tem: cada ferramenta de IA com o seu próprio acesso, "Completo" ou "Só leitura", que
a pessoa vê e muda no painel. E juntar as duas listas de conexões que existem
hoje (o card *Suas conexões* e a página *Conexões* do servidor) numa lista
só, igual nos dois modos.

**A regra que manda em todo o resto: nenhuma quebra.** Quem está na 1.9 e
atualiza não mexe em nada e não percebe nada:

- o app local continua sem login, e toda ferramenta que já funciona continua
  funcionando com acesso a tudo;
- as chaves e os logins do servidor continuam com o acesso que têm;
- o endereço, a porta, o token opcional (`WHATSAPP_MCP_TOKEN`,
  `whatsapp-mcp token`), as ferramentas do MCP e as respostas delas, os
  webhooks, os comandos e as suas saídas em `--json` ficam como estão;
- o `state.db` só ganha tabelas, como na 1.9, e a 1.9 continua abrindo um
  `state.db` da 1.10 (quem voltar de versão não perde nada).

Tudo o que entra é opcional e chega desligado, ou vale só para conexões
feitas depois da atualização.

---

## 1. Login: local e servidor

**Como está.** O OAuth só existe no modo servidor (`cfg.Public`,
`internal/public`), na escuta pública, junto com as chaves de API. Cada login
e cada chave é "Completo" ou "Só leitura" (`state.Connection.ReadOnly`,
`state.APIKey.ReadOnly`). No app do computador, o MCP só atende em
`127.0.0.1`, sem login, e toda ferramenta alcança tudo. O único controle é o
token opcional, um só para todos, desligado por padrão
(`httpserver.Options.Token`, conferido só para o chamador `caller.Local`).

**O que fica.** O servidor continua exigindo login ou chave, sempre: ele está
na internet. O app local continua sem login por padrão: ele só atende o
próprio computador, e pedir senha ali seria uma barreira sem ganho para quem
só quer ligar o Claude ao WhatsApp.

**O que entra no local, opcional.** Duas coisas, em ordem de importância:

1. **Uma chave por ferramenta, escrita pelo próprio painel** (seção 2). É o
   que dá a cada ferramenta um acesso próprio. A pessoa não vê a chave: o
   *Conectar ferramenta de IA* já escreve a configuração do Claude Desktop,
   do Claude Code, do Codex e do Cursor, e passa a escrever a chave junto.
2. **"Pedir permissão para novas ferramentas"**, desligado por padrão. Ligado,
   uma ferramenta sem chave não usa mais o WhatsApp até alguém permitir. As
   que fazem login por OAuth (Claude Code, Codex, Cursor, pelo endereço) abrem
   a mesma página de permitir acesso do servidor, servida em `127.0.0.1`, sem
   senha, porque quem está no computador já é o dono. As que não fazem (o
   Claude Desktop, que fala pela ponte `whatsapp-mcp bridge`, sem navegador
   no meio) recebem a chave pelo *Conectar*. Esta é a resposta para "OAuth
   opcional no app local": existe, mas só como o caminho de permitir uma
   ferramenta nova quando a pessoa liga essa opção. Precisa de prova antes
   (seção 7, fase 0).

**O limite, dito com clareza.** No computador, o painel e a API local também
não têm login (`docs/api.md`): qualquer programa que roda ali alcança os
mesmos dados. Por isso "Só leitura" no local é uma grade de proteção, não uma
fechadura. Ela impede que um agente que só fala pelo MCP (o chat do Claude
Desktop, o app do ChatGPT) envie, apague ou mexa em grupos, inclusive quando
uma mensagem de terceiro tenta mandá-lo fazer isso. Ela não segura um agente
que roda comandos no terminal (Claude Code, Codex): ele consegue ler a
própria configuração, chamar a API ou abrir os dados direto. O `(?)` ao lado
de "Só leitura" diz isso em linguagem simples ("Vale para o que a ferramenta faz
pelo WhatsApp MCP. Uma ferramenta que roda comandos no computador ainda
alcança os arquivos dele."). No servidor a mesma opção é uma fechadura de
verdade, porque quem vem de fora só tem a chave ou o login.

## 2. Permissões no app local

### Os níveis

Os mesmos dois do servidor, com os nomes novos:

| Nível | O que alcança | Na tela |
|---|---|---|
| **Completo** | Todas as ferramentas do MCP | "Completo: ler, buscar, enviar e organizar" |
| **Só leitura** | Só as da categoria `read` (`caller.ReadOnlyCategories`) | "Só leitura: vê e busca, mas não envia, não apaga e não mexe em grupos" |

**Os nomes mudam também no servidor.** Hoje as telas do servidor dizem
"Tudo" e "Só ler": a página de permitir acesso (`internal/public/oauth.go`,
inclusive o erro "Escolha o que este aplicativo pode fazer: tudo, ou só
ler."), o modal de criar chave e as linhas de Conexões
(`internal/panel/remoteaccess.go`, `templates.go`). A 1.10 troca todos por
"Completo" e "Só leitura", com as chaves novas em `es.json` e `en.json` e as
antigas apagadas do catálogo (`go test ./internal/i18n` cobra). Só o texto
muda: o valor do formulário (`access=read`), o `read_only` no banco e o
`--json` da linha de comando ficam como estão.

O código já filtra por categoria na lista e na chamada de ferramentas
(`internal/mcp/server.go`, `caller.Caller.Categories`); o que falta no local é
dar um chamador com categorias a cada ferramenta. As regras do Pro por
conversa e por tipo de ferramenta (`caller.Rules`, `plano-servidor.md`,
"Permissões por conexão") ficam fora da 1.10, mas se prendem ao mesmo acesso
quando vierem, no local e no servidor. Isso substitui a frase do plano do
servidor que dizia que, sem login, o controle local valeria para todos os
programas do computador de uma vez.

### Quem é "uma ferramenta" no local

Uma ferramenta no computador hoje é conhecida pelo que ela mesma diz: o
`clientInfo.name` do `initialize`, o `X-MCP-Client` da ponte ou o
`User-Agent`. Qualquer programa pode dizer que é o Claude. Permissão por nome
seria fácil de contornar e deixaria a lista sem um acesso de verdade por
trás. Por isso a proposta é uma **chave local por ferramenta**:

- O *Conectar* cria a chave e a escreve onde a ferramenta já guarda a
  configuração: no cabeçalho `Authorization` para Claude Code, Codex e
  Cursor, e numa variável do comando da ponte para o Claude Desktop (a ponte
  já manda `Authorization: Bearer`, `internal/bridge/bridge.go`). A escolha
  "Completo" ou "Só leitura" aparece no mesmo passo, com "Completo" marcado, como hoje.
- Fica numa tabela nova (`local_keys`: id, hash, nome, ferramenta, só leitura,
  criada, último uso, cortada), só com o SHA-256, separada das chaves do
  servidor: uma chave local só vale na escuta local, e uma do servidor só na
  pública.
- Diferente da chave do servidor, ela não expira se ninguém usar em 24
  horas: a ferramenta pode só ser reiniciada dias depois.
- Uma chamada com chave local válida passa também pelo token antigo, se ele
  estiver ligado. Sem chave, vale a regra de hoje.
- O chamador continua `caller.Local` (as rotas e a tabela de
  `internal/httpserver/routes.go` não mudam), agora com `ConnectionID`,
  `ConnectionName` e `Categories` preenchidos.

### O padrão, que preserva o comportamento de hoje

- Uma chamada sem chave, no local, tem acesso a tudo, como hoje. É o caso de
  toda ferramenta configurada antes da 1.10, que o app não reescreve sozinho.
- As configurações que já existem não são tocadas na atualização. Para dar
  "Só leitura" a uma ferramenta antiga, a pessoa abre *Gerenciar* nela e escolhe;
  para as quatro que o painel conhece, ele reescreve a configuração com uma
  chave e pede para reiniciar a ferramenta, como no *Conectar*. Para as
  outras, o modal mostra a chave e onde colar.
- "Pedir permissão para novas ferramentas" vem desligado. Ao ligar, o painel
  lista antes as ferramentas que ficariam sem acesso (as sem chave) e oferece
  dar uma chave a cada uma; só então liga.
- Volta de versão: uma configuração com chave continua funcionando na 1.9
  sem o token antigo (sem token, a 1.9 ignora o cabeçalho). Com o token
  antigo ligado, a 1.9 recusaria a chave nova; vai no changelog como
  ressalva.

### Onde se escolhe

No *Conectar* (ao criar) e no *Gerenciar* da lista (seção 3, depois). A opção
"Pedir permissão para novas ferramentas" fica em Configurações, num card
próprio de acesso, com o interruptor e o estado escrito ("Ligado" /
"Desligado"); é onde a tela de *Segurança* do `plano-seguranca.md` vai
crescer.

## 3. Decisão: uma lista só de conexões

Aprovado pelo Bruno para a 1.10.

### Por que as duas listas divergem hoje

- **Conexões** (`internal/panel/remoteaccess.go`, só no modo servidor, no
  menu por `{{if .ServerMode}}`) lista **credenciais**: cada chave e cada
  login, com "tudo" ou "só ler" (o texto de hoje), criada, último uso, e um *Gerenciar* que só
  corta o acesso.
- **Suas conexões**, na primeira página (`Panel.connections()` em
  `internal/panel/clients.go`), lista **ferramentas vistas**, pelo
  `clientInfo.name` que mandam no `initialize` (`State.Clients`), juntadas
  com a detecção da configuração local do Claude Desktop, Claude Code, Codex
  e Cursor.

Como uma conta credenciais e a outra conta nomes, elas não batem:

- uma chave usada por duas ferramentas aparece uma vez em Conexões e duas no
  card;
- os nomes podem ser outros: o Orca aparecia como "mcp" no card até o
  `2322f7f`;
- um acesso cortado continua no card como "usada há X dias", porque o card
  não sabe que a credencial morreu;
- uma chave ainda não usada só aparece em Conexões.

### A proposta

O card *Suas conexões* passa a ter **uma linha por acesso**:

- o nome do acesso (o da chave, o do login, ou o da ferramenta local), com o
  logo quando é uma ferramenta conhecida;
- na linha, em palavras: o nível, o último uso e quem usou. Ex.: "Só leitura ·
  usada há 2 horas · pelo Claude Code e pelo Codex". Uma chave nova: "ainda
  não usada". Uma ferramenta configurada que ainda não apareceu mantém o
  "Configurada · ainda não se conectou; reinicie a ferramenta" de hoje, que é
  o que o fluxo de conectar espera ver;
- um acesso cortado sai da lista na hora; uma chave do servidor que expirou
  sem uso fica com o `pill` "Expirada", como hoje em Conexões;
- um só botão com contorno, *Gerenciar*, que abre o mesmo modal nos dois
  modos.

**O modal de *Gerenciar*** (um modal para tudo, como `docs/interface.md`
pede): o nome (renomear), o acesso ("Completo" / "Só leitura", num grupo com título
e dica), as ferramentas que já usaram esse acesso, *Cancelar* e *Salvar*. À
esquerda, sozinho, o botão vermelho, que pede confirmação. Hoje há duas ações
destrutivas diferentes: *Desconectar* no card (remove a configuração da
ferramenta neste computador) e *Cortar acesso* em Conexões (anula a
credencial). No modal unificado elas viram um botão só, e o texto da
confirmação diz o que vai acontecer com aquele acesso:

| Acesso | O botão vermelho faz |
|---|---|
| Chave ou login do servidor | Anula a credencial ("A ferramenta para de usar o seu WhatsApp na hora…") |
| Chave local de uma ferramenta que o painel configurou | Anula a chave e remove a configuração da ferramenta, com a cópia do arquivo de hoje |
| Chave local colada à mão | Anula a chave |
| Ferramenta sem chave (abaixo) | O *Desconectar* de hoje: remove a configuração, se o painel a conhece, ou tira da lista |

Renomear e mudar o acesso de uma chave ou de um login do servidor **não
existem hoje**: o modal de Conexões só corta, e `internal/state/access.go`
não tem como mudar o nome nem o `read_only`. São funções novas, para os dois
modos. A mudança de acesso vale no próximo pedido; a lista de ferramentas que
o agente vê muda quando ele reconecta (o MCP não avisa os clientes), e o
modal diz isso no `(?)`.

### Ferramentas sem credencial

No local (e na escuta local do servidor), uma ferramenta que chama sem chave
continua existindo e continua com acesso a tudo. Ela ganha uma linha por
nome, sob um subtítulo discreto **"Neste computador"** ("Neste servidor" no
modo servidor), com a mesma forma das outras: nome, "Completo · sem chave
própria · usada há…", *Gerenciar*. O modal dela oferece renomear, *Dar uma
chave própria* (o caminho para "Só leitura", seção 2) e o *Desconectar*.

### A página `/conexoes`

Com a lista no card, a página fica só com o que não cabe lá: criar uma chave
e a caixa `secret` que a mostra uma única vez (a resposta do `POST` é a
própria página, para a chave não passar por um endereço). Ela **sai do
menu** e o endereço fica: criar uma chave vira um botão no modal de *Nova
conexão* do servidor, e os links que já apontam para a página
(`/conexoes#chave-dialog` no *Conectar*, os textos de ajuda) continuam
valendo.

### Os ícones do Orca e do ChatGPT

Entram junto com a lista única. Ficam embutidos no app, como os do Claude,
do Codex e do Cursor (`toolmark`, `internal/panel/icons.go`), e a linha os
reconhece pelo nome da ferramenta. O painel nunca busca o `logo_uri` que um
cliente OAuth manda no registro: seria uma imagem de fora, escolhida por quem
pede acesso, carregada no painel.

### O modelo de dados

Hoje `clients` tem `name` como chave primária: não dá para dizer que acesso
fez a chamada. Muda assim:

- **Tabela nova** `client_uses` (acesso, ferramenta, versão, primeira vez,
  última vez; chave primária acesso + ferramenta). O acesso é `key:<id>`,
  `login:<id>`, `local:<id>` ou vazio, para quem chamou sem credencial.
- `seeClient` (`internal/mcp/server.go`) lê o acesso do chamador no contexto
  e grava nas duas tabelas. A trava de meio minuto passa a ser por acesso +
  nome, não só por nome. Continuar gravando em `clients` é o que deixa a 1.9
  mostrar o card depois de uma volta de versão.
- **Migração, uma vez:** no app do computador (que nunca teve escuta
  pública), cada linha de `clients` vira uma linha sem credencial. No modo
  servidor, a linha cujo nome bate com o `ClientName` de um login ativo vai
  para ele (desde o `2322f7f` o uso de um login é gravado com esse nome); as
  outras não são copiadas, porque não dá para saber se vieram de fora ou da
  escuta local, e voltam sozinhas no próximo uso. Os fantasmas "mcp" de antes
  do `2322f7f` somem com isso.
- As tabelas `clients`, `api_keys` e `oauth_connections` não mudam de
  estrutura. O nome editado de uma chave ou de um login fica no `settings`,
  como já fica o de uma ferramenta (`clientLabel`), para a 1.9 continuar
  lendo tudo igual. A mudança de acesso é um `UPDATE` do `read_only` que já
  existe, que a 1.9 também respeita.

## 4. Regras do painel

Do `docs/interface.md`, as que esta mudança toca:

- **Linguagem simples.** "Completo" e "Só leitura", "Cortar acesso", "Neste
  computador". Nada de "token", "credencial", "OAuth" ou "Bearer" no texto
  visível; o detalhe vai num `(?)`. O nome do wacli não aparece.
- **Um modal para adicionar e editar**, aberto pelo endereço (`#id`), com
  Esc, × e Cancelar fechando e o foco voltando. Erros aparecem dentro dele.
  O vermelho fica no modal, à esquerda, com `confirm`.
- **O card:** o fato e uma ação no alto ("Nova conexão"), a linha de estado,
  e um aviso só na caixa verde `update-found`, por exemplo quando "Pedir
  permissão" está ligado e uma ferramenta pediu acesso.
- **Na linha, a configuração em palavras** e um único botão com contorno.
- **Sem azul.** "Só leitura" usa `pill--accent` (dourado), se for marcado; o
  vermelho só no botão de cortar.
- **pt-BR, es e en** para todo texto novo, e nenhuma chave sobrando
  (`go test ./internal/i18n`).
- **Nada pula** ao salvar o modal ou ao chegar uma ferramenta nova; conferido
  no app e no servidor, em claro, escuro e na largura do celular.

## 5. O que a pessoa vê

**Quem só atualiza:** a mesma lista de sempre, agora com o acesso escrito em
cada linha ("Completo"). No servidor, as chaves e os logins aparecem também na
primeira página. Nada pede ação.

**Quem conecta uma ferramenta nova no computador:** no último passo do
*Conectar*, "O que esta ferramenta pode fazer", com "Completo" marcado. A
ferramenta aparece na lista com o nível escolhido.

**Quem quer proteger:** abre *Gerenciar* numa ferramenta e marca "Só leitura",
ou liga "Pedir permissão para novas ferramentas" em Configurações.

## 6. Testes

- **Unitários.** `state`: as tabelas novas, a migração de `clients` nos dois
  modos, renomear e mudar o acesso de chave e login. `caller` e `mcp`: uma
  chave local "Só leitura" some com as ferramentas de envio da lista e é
  recusada na chamada; sem chave, tudo como hoje; chave local com o token
  antigo ligado. `httpserver`: chave local só vale na escuta local, chave do
  servidor só na pública. `panel`: `connections()` monta uma linha por
  acesso, sem duplicar uma chave usada por duas ferramentas e sem mostrar um
  acesso cortado. Toda rota nova classificada (o teste das rotas quebra se
  não). `go test ./internal/i18n`.
- **Atualização da 1.9.** Um teste com um `state.db` e configurações de
  ferramentas feitos pela 1.9: abertos pela 1.10, toda ferramenta continua
  com acesso a tudo, nenhuma configuração muda, e a 1.9 abre o banco depois.
- **`integration/`** (`scripts/integration.sh`, no `TEST_MAC`): os testes de
  hoje passam sem mudança, e `expectedTools` não muda (nenhuma ferramenta do
  MCP é nova). Entram: conectar com "Só leitura" e ver a recusa de um envio;
  mudar para "Completo" sem reconectar; cortar e ver a recusa; a lista do card.
- **Servidor** (`go test -tags integration_server -count=1 ./integration/`):
  uma chave e um login aparecem no card da primeira página, com a
  ferramenta que usou; renomear e mudar o acesso pelo modal; um login
  cortado some.
- **Ponta a ponta, com as ferramentas de verdade** (só quando o Bruno pedir,
  `docs/testes-integracao.md`): o Claude Desktop no Mac (`TEST_MAC`) e no
  Windows (`VM`) entrando no servidor por OAuth, com o login em dois passos;
  e os dois, no app local, continuando a conectar sem pedir nada depois de
  atualizar da 1.9. Com "Pedir permissão" ligado, o Claude Code e o Codex
  passando pela página de permitir acesso em `127.0.0.1`.

## 7. Fases

0. **Provas.** O Claude Code, o Codex e o Cursor fazem OAuth contra um MCP em
   `http://127.0.0.1` (a especificação permite `http` no loopback; falta ver
   na prática)? O Claude Desktop aceita a variável na entrada da ponte sem
   reclamar? Se o OAuth local falhar, "Pedir permissão" sai da 1.10 e o resto
   segue.
1. **Dados e chamador:** `client_uses`, `local_keys`, a migração, renomear e
   mudar o acesso no `state`; o acesso no chamador e no `seeClient`.
2. **A lista única:** o card, o modal, os ícones do Orca e do ChatGPT, a
   página `/conexoes` enxuta e fora do menu, e os nomes "Completo" e "Só
   leitura" nas telas do servidor, nos dois modos.
3. **Chave local no *Conectar***, o *Dar uma chave própria* e o card de
   acesso em Configurações.
4. **"Pedir permissão para novas ferramentas"**, se a fase 0 passou.
5. **Revisão, testes, changelog e a 1.10.0.**

## 8. Decisões (2026-12-05)

1. **Os níveis se chamam "Completo" e "Só leitura"**, no local e no servidor.
   As telas do servidor que hoje dizem "Tudo" e "Só ler" mudam na 1.10, com
   as traduções (seção 2, "Os níveis").
2. **Uma ferramenta local é identificada pela sua própria chave**, escrita
   pelo painel. Pelo nome, qualquer programa se passa por outro.
3. **"Pedir permissão para novas ferramentas" (o OAuth opcional no local)
   entra na 1.10 só se a prova da fase 0 passar**, sem segurar o resto da
   versão.
4. **"Conexões" sai do menu; o endereço `/conexoes` fica**, para mostrar a
   chave nova uma vez e para os links antigos.
5. **As ferramentas já conectadas ganham chave só pelo *Gerenciar*.** Nenhum
   aviso depois da atualização.
6. **O interruptor de "Pedir permissão" fica num card novo de acesso em
   Configurações**, onde a tela de Segurança (`plano-seguranca.md`) vai
   crescer.
7. **As regras do Pro passam a ser por acesso**, local ou do servidor. O
   `plano-servidor.md` foi atualizado com isso.
8. **Os ícones do Orca e do ChatGPT entram com a lista única**, embutidos no
   app, nunca buscados do `logo_uri` do cliente (seção 3).
