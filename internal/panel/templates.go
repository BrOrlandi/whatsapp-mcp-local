package panel

// pageSource holds every template the panel renders. The shell, the masthead,
// the tabs, the cards, the dialogs and the colophon are v1's markup; what
// differs is what a local daemon has instead of a server: one WhatsApp account
// rather than instances, no login, and a chat preview to confirm the sync.
const pageSource = `
{{define "head"}}<!doctype html>
<html lang="{{lang}}"{{if .App}} data-app{{end}}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="icon" href="/favicon.svg" type="image/svg+xml"><link rel="alternate icon" href="/favicon.ico" sizes="16x16 32x32 48x48"><link rel="apple-touch-icon" href="/apple-touch-icon.png"><script src="/assets/i18n.js"></script><script src="/assets/theme.js"></script><title>{{t .Title}} · WhatsApp MCP</title><style>{{css .App}}</style></head><body><div class="shell">{{end}}

{{define "foot"}}
<footer class="colophon">
<p class="colophon__line">
<a class="colophon__link" href="{{repositoryURL}}" rel="noopener noreferrer" target="_blank">{{template "githubmark"}}<span>{{t "Código-fonte"}}</span></a>
<span class="colophon__sep">&middot;</span>
<a class="colophon__version" href="{{changelogURL}}" rel="noopener noreferrer" target="_blank" title="{{t "Ver o que mudou em cada versão"}}">v{{version}}</a>
{{with supportURL}}<span class="colophon__sep">&middot;</span>
<a class="colophon__support" href="{{.}}" rel="noopener noreferrer" target="_blank">{{t "Apoie o projeto"}}</a>{{end}}
</p>
</footer>
{{if .App}}{{template "updatebanner" .}}{{else if .Release}}{{template "releasebanner" .}}{{end}}
<script src="/assets/settings.js" defer></script><script src="/assets/app.js" defer></script></div></body></html>{{end}}

{{/* A new version, on every page of the app, in the bottom left corner. */}}
{{define "updatebanner"}}<aside class="update-banner" data-update-banner aria-live="polite"{{if not (eq .Update.State "available" "downloading" "ready" "manual")}} hidden{{end}}>
<button class="update-banner__close" type="button" aria-label="{{t "Agora não"}}" data-update-banner-close>&times;</button>
<p class="update-banner__title">{{t "Nova versão disponível"}}</p>
<p class="update-banner__text" data-update-banner-text>{{tf "O WhatsApp MCP %s está disponível. O aplicativo será reiniciado após a instalação." .Update.Latest}}</p>
<div class="actions"><button class="btn btn--small" type="button" data-update-banner-install>{{t "Atualizar agora"}}</button><a class="btn btn--ghost btn--small" data-update-banner-page href="{{.Update.Page}}" target="_blank" rel="noopener" hidden>{{t "Baixar a versão nova"}}</a></div>
</aside>{{end}}

{{/* The same corner on a server, where the page cannot install: it points at the steps. */}}
{{define "releasebanner"}}<aside class="update-banner" data-update-banner data-update-server aria-live="polite"{{if ne .Update.State "available"}} hidden{{end}}>
<button class="update-banner__close" type="button" aria-label="{{t "Agora não"}}" data-update-banner-close>&times;</button>
<p class="update-banner__title">{{t "Nova versão disponível"}}</p>
<p class="update-banner__text" data-update-banner-text>{{tf "O WhatsApp MCP %s está disponível." .Update.Latest}}</p>
<div class="actions"><a class="btn btn--small" href="/configuracoes#atualizacoes">{{t "Como atualizar"}}</a></div>
</aside>{{end}}

{{/* The version card in Configurações, on the computer and on a server: the
   installed version and the button to look, a line for where it stands, and,
   when there is a new version, a green box with its name, what changed and
   how to get it (the button on the computer, the command on a server). The
   script redraws it with the same parts after each check. */}}
{{define "updatecard"}}<section class="card" id="atualizacoes" data-update{{if .Release}} data-update-server{{end}}>
<div class="card__head"><h2 class="card__title">{{icon "refresh"}}{{t "Versão e atualizações"}}</h2></div>
<div class="card__body stack">
<div class="version-bar">
<div class="version"><span class="version__label">{{t "Versão instalada"}}</span><span class="version__number">{{.Settings.Version}}</span></div>
<div class="actions"><button class="btn btn--ghost btn--small" type="button" data-update-check>{{t "Procurar atualização"}}</button></div>
{{with .Settings.WacliVersion}}<span class="muted version-bar__wacli">{{tf "wacli %s" .}}</span>{{end}}
</div>
{{$u := .Update}}<p class="update-status{{if eq $u.State "current"}} update-status--ok{{else if eq $u.State "error"}} update-status--error{{end}}" data-update-status role="status"{{if not (eq $u.State "current" "checking" "error" "unsupported")}} hidden{{end}}><span class="update-status__icon" aria-hidden="true">{{icon "check"}}</span><span data-update-status-text>{{if eq $u.State "current"}}{{t "Você já tem a versão mais recente."}}{{else if eq $u.State "checking"}}{{t "Procurando uma versão nova…"}}{{else if eq $u.State "unsupported"}}{{tf "Esta é uma versão de desenvolvimento (%s), que não se atualiza sozinha." $u.Current}}{{else if eq $u.State "error"}}{{if .Release}}{{t "Não foi possível procurar uma versão nova agora. Clique em Procurar atualização para tentar de novo."}}{{else}}{{t "Não foi possível atualizar agora. Clique em Procurar atualização para tentar de novo."}}{{end}}{{end}}</span></p>
<div class="update-found" data-update-found{{if not (eq $u.State "available" "manual" "downloading" "ready")}} hidden{{end}}>
<p class="update-found__title">{{icon "check"}}{{t "Uma nova versão foi encontrada"}}</p>
<p class="update-found__name">WhatsApp MCP <span data-update-latest>{{$u.Latest}}</span></p>
{{if .App}}<p class="update-found__note" data-update-text{{if not (eq $u.State "available" "manual" "downloading" "ready")}} hidden{{end}}>{{if eq $u.State "available"}}{{t "O aplicativo será reiniciado após a instalação."}}{{else if eq $u.State "manual"}}{{t "Neste sistema, ela é instalada pelo pacote: baixe e instale como da primeira vez."}}{{else if eq $u.State "downloading"}}{{tf "Baixando a versão %s…" $u.Latest}} {{$u.Progress}}%{{else if eq $u.State "ready"}}{{tf "Versão %s pronta. O app está reiniciando." $u.Latest}}{{end}}</p>{{end}}
<div class="actions">{{if .App}}<button class="btn btn--small" type="button" data-update-install{{if ne $u.State "available"}} hidden{{end}}>{{t "Instalar e reiniciar"}}</button><a class="btn btn--small" data-update-page href="{{if $u.Page}}{{$u.Page}}{{else}}#{{end}}" target="_blank" rel="noopener"{{if not (and (eq $u.State "manual") $u.Page)}} hidden{{end}}>{{t "Baixar a versão nova"}}</a>{{end}}<a class="btn btn--ghost btn--small" data-update-notes href="{{changelogURL}}" target="_blank" rel="noopener noreferrer">{{t "Ver o que mudou"}}</a></div>
{{with .Release}}<div class="update-found__how" data-update-how>
{{if .Container}}<p>{{t "Para atualizar, rode no servidor, na pasta da instalação:"}}</p>
<div class="snippet"><pre data-copy><code>docker compose pull &amp;&amp; docker compose up -d</code></pre></div>
<p class="muted">{{t "Se o arquivo .env dessa pasta fixa uma versão (WHATSAPP_MCP_VERSION), troque-a pela nova antes. Suas conversas e configurações ficam."}}</p>
{{else}}<p>{{t "Para atualizar, rode no servidor:"}}</p>
<div class="snippet"><pre data-copy><code>whatsapp-mcp update</code></pre></div>
<p class="muted">{{t "Ele baixa a versão nova, confere o arquivo e reinicia o serviço. Suas conversas e configurações ficam."}}</p>
{{end}}</div>{{end}}
</div>
</div></section>
{{end}}

{{define "githubmark"}}<svg class="colophon__icon" viewBox="0 0 16 16" width="15" height="15" aria-hidden="true" focusable="false"><path fill="currentColor" d="M8 0C3.58 0 0 3.58 0 8a8 8 0 0 0 5.47 7.59c.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.4 7.4 0 0 1 2-.27c.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z"/></svg>{{end}}

{{/* The way into Configurações, in the top right corner of every page. */}}
{{define "settingslink"}}<a class="gear" href="/configuracoes" aria-label="{{t "Configurações"}}" title="{{t "Configurações"}}"{{if eq .Active "configuracoes"}} aria-current="page"{{end}}>{{icon "gear"}}</a>{{end}}

{{define "signout"}}{{if .Remote}}<form class="signout" method="post" action="/sair"><button class="btn btn--quiet" type="submit">{{t "Sair do painel"}}</button></form>{{end}}{{end}}

{{define "remotenote"}}{{if .Remote}}<div class="note" role="note"><p><strong>{{t "Você está vendo este painel de fora do servidor."}}</strong> {{t "Para usar o WhatsApp numa ferramenta de IA em outro computador ou no celular, use o endereço do servidor:"}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço do MCP"}}</span></div><pre data-copy><code>{{.PublicMCP}}</code></pre></div>
<p>{{t "Pelo login: cole o endereço no conector do Claude (navegador, celular ou app) ou do ChatGPT. Ele abre uma página deste servidor que pede a senha do painel."}}</p>
<p>{{t "Com uma chave: para o Claude Code, o Codex ou um script, crie uma chave e mande no cabeçalho Authorization: Bearer."}}</p>
<div class="actions"><a class="btn btn--ghost btn--small" href="/conexoes#chave-dialog">{{t "Criar uma chave"}}</a></div></div>{{end}}{{end}}

{{define "brandmark"}}<span class="brand__mark">{{logo}}</span><span class="brand__name">WhatsApp MCP</span>{{end}}

{{define "nav"}}
<header class="masthead"><a class="brand" href="/">{{template "brandmark"}}</a>
<div class="masthead__tools">{{template "signout" .}}{{template "settingslink" .}}</div></header>
<nav class="nav" aria-label="{{t "Seções"}}"{{if .LiveKey}} data-live="{{.LiveKey}}" data-live-tone="{{.HealthTone}}"{{if .LiveBusy}} data-live-busy{{end}}{{end}}>
<a href="/"{{if eq .Active "conectar"}} aria-current="page"{{end}}>{{icon "plug"}}<span>{{t "Conectar MCP"}}</span></a>
<a href="/whatsapp"{{if eq .Active "whatsapp"}} aria-current="page"{{end}}>{{icon "chat"}}<span>WhatsApp</span></a>
<a href="/status" data-nav-status{{if eq .Active "status"}} aria-current="page"{{end}}>{{icon "activity"}}{{if and (ne .HealthTone "ok") (ne .HealthTone "")}}<span class="sr-only">{{t "Atenção:"}} </span>{{end}}<span class="nav__label">{{t "Status"}}</span>{{if and (ne .HealthTone "ok") (ne .HealthTone "")}}<span class="nav__alert{{if eq .HealthTone "warn"}} nav__alert--warn{{end}}" aria-hidden="true">!</span>{{end}}</a>
<a href="/funcoes"{{if eq .Active "funcoes"}} aria-current="page"{{end}}>{{icon "list"}}<span>{{t "Funções"}}</span></a>
<a href="/receitas"{{if eq .Active "receitas"}} aria-current="page"{{end}}>{{icon "book"}}<span>{{t "Receitas"}}</span></a>
<a href="/ajuda"{{if eq .Active "ajuda"}} aria-current="page"{{end}}>{{icon "help"}}<span>{{t "Ajuda"}}</span></a>
</nav>
{{template "portbanner" .}}
{{template "othernumber" .}}
{{with .Error}}<p class="alert" role="alert">{{.}}</p>{{end}}
{{end}}

{{/* Another number was paired and the previous number's conversations were
deleted: said once, on every page, until the person has seen it. */}}
{{define "othernumber"}}{{if .NumberChanged}}<form class="note note--accent" method="post" action="/whatsapp/historico/visto" role="status">
<input type="hidden" name="back" value="{{.Here}}">
<p style="margin:0">{{if .ServerMode}}{{t "Você conectou outro número. As conversas do número anterior foram apagadas deste servidor."}}{{else}}{{t "Você conectou outro número. As conversas do número anterior foram apagadas deste computador."}}{{end}}</p>
<div class="actions" style="margin-top:10px"><button class="btn btn--quiet btn--small" type="submit">{{t "Entendi"}}</button></div>
</form>{{end}}{{end}}

{{/* The MCP's port taken by another program: WhatsApp keeps running, and the
way out is one click away. */}}
{{define "portbanner"}}{{with .MCPProblem}}<div class="alert" role="alert">
<p style="margin:0"><strong>{{t "As ferramentas de IA não alcançam o WhatsApp agora."}}</strong> {{if .OtherGateway}}{{tf "Outra cópia do WhatsApp MCP, provavelmente a versão de linha de comando, já usa a porta %d." .Port}}{{else}}{{tf "A porta %d já está em uso por outro programa." .Port}}{{end}} {{t "O WhatsApp continua conectado e recebendo; só o MCP espera uma porta livre."}}</p>
{{if .Suggest}}<form method="post" action="/configuracoes/porta" class="actions" style="margin-top:10px"><input type="hidden" name="port" value="{{.Suggest}}"><button class="btn btn--small" type="submit">{{tf "Usar a porta %d" .Suggest}}</button><a class="btn btn--quiet btn--small" href="/configuracoes#porta">{{t "Escolher outra"}}</a></form>{{end}}
</div>{{end}}{{end}}

{{/* The connection's state; one that passes on its own spins, and the page
refreshes when it has passed. */}}
{{define "syncpill"}}<span class="pill pill--{{.SyncTone}}{{if .SyncBusy}} pill--busy{{end}}" data-sync>{{if .SyncBusy}}<span class="spinner" aria-hidden="true"></span>{{end}}{{t .SyncLabel}}</span>{{end}}

{{/* Offered once everything works: the last step of the first run. */}}
{{define "autostartcheck"}}{{if .App}}<div class="stack" style="margin-top:18px;padding-top:14px;border-top:1px solid var(--border)">
<label class="check"><input type="checkbox" data-setting="autostart"{{if .Settings.Autostart}} checked{{end}}><span><strong>{{t "Abrir o WhatsApp MCP quando o computador ligar"}}</strong><span class="check__hint">{{t "Recomendado: assim as suas ferramentas de IA encontram o WhatsApp sempre que o computador ligar. Se preferir deixar para depois, a opção fica em Configurações."}}</span></span></label>
<p class="busy" data-setting-note role="status" hidden></p></div>{{end}}{{end}}

{{/* Connecting an AI tool is a flow of its own: the tool first, then the
steps for that one, which end when it connects. No tabs on the way. */}}
{{/* The language, on the first screen, before anything else is read: one
button per language, each in its own language, pressed for the one shown. */}}
{{/* A language's name in the panel's language, over its button on hover and
focus. Hidden from screen readers, which read the name in itself, with lang. */}}
{{define "hint"}}<span class="hint__body" aria-hidden="true" lang="{{lang}}">{{languageHint .}}</span>{{end}}
{{define "langpick"}}<div class="langpick" role="group" aria-label="{{t "Idioma"}}">
{{range languages}}<button class="langpick__btn hint" type="button" lang="{{.Code}}" data-language-pick="{{.Code}}" aria-pressed="{{if eq lang .Code}}true{{else}}false{{end}}">{{flag .Code}}<span>{{.Name}}</span>{{template "hint" .Code}}</button>
{{end}}</div>
<p class="busy langpick__note" data-language-note role="status" hidden></p>{{end}}

{{define "flowhead"}}
<header class="masthead"><a class="brand" href="/">{{template "brandmark"}}</a>
<div class="masthead__tools">{{template "signout" .}}{{template "settingslink" .}}</div></header>
<div class="flow">
{{template "portbanner" .}}
{{with .Error}}<p class="alert" role="alert">{{.}}</p>{{end}}
{{end}}

{{define "toolpicks"}}<ul class="toolpicks">
{{range .}}<li><a class="toolpick" href="/conectar/{{.Key}}"><span class="toolpick__icon">{{toolmark .Mark}}</span>
<span class="toolpick__text"><span class="toolpick__name">{{t .Name}}</span><span class="toolpick__hint">{{t .Hint}}</span></span>
{{if eq .State "live"}}<span class="pill pill--ok">{{t "Conectado"}}</span>{{else if eq .State "configured"}}<span class="pill pill--warn">{{t "Aguardando"}}</span>{{end}}
<span class="toolpick__go" aria-hidden="true">{{icon "chevron"}}</span></a></li>
{{end}}</ul>{{end}}

{{define "conectarescolha"}}{{template "head" .}}{{template "flowhead" .}}
<a class="flow__back" href="{{if .InSetup}}/instalacao{{else}}/{{end}}">{{icon "back"}}{{t "Voltar"}}</a>
<h1>{{t "Conectar ferramenta de IA ao MCP"}}</h1>
<p class="lead">{{t "Onde você vai usar o seu WhatsApp?"}}</p>
{{template "remotenote" .}}
{{template "toolpicks" .Tools}}
<p class="muted flow__note">{{if .ServerMode}}{{t "Para o ChatGPT na web, cole o endereço do servidor, no alto da página, num conector dele."}}{{else}}{{t "Não funciona no Claude pelo navegador ou pelo celular, nem no ChatGPT na web: só em programas instalados neste computador."}}{{end}}</p>
</div>
{{template "foot" .}}{{end}}

{{/* What a tool connected here may do, asked before the button that
configures it, with Completo marked: the choice goes with its key. */}}
{{define "accesspick"}}<div class="stack choices" role="group" aria-labelledby="ferramenta-acesso" aria-describedby="ferramenta-acesso-dica">
<p class="field"><span class="field__label" id="ferramenta-acesso">{{t "O que esta ferramenta pode fazer"}} <span class="tip" tabindex="0" aria-describedby="tip-ferramenta-acesso"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-ferramenta-acesso">{{t "Vale para o que a ferramenta faz pelo WhatsApp MCP. Uma ferramenta que roda comandos no computador ainda alcança os arquivos dele."}}</span></span></span><span class="field__hint" id="ferramenta-acesso-dica">{{t "Dá para mudar depois, em Suas conexões."}}</span></p>
<label class="check"><input type="radio" name="tool-access" value="full" checked><span><strong>{{t "Completo"}}</strong><span class="check__hint">{{t "Ler, buscar, enviar e organizar."}}</span></span></label>
<label class="check"><input type="radio" name="tool-access" value="read"><span><strong>{{t "Só leitura"}}</strong><span class="check__hint">{{t "Vê e busca, mas não envia, não apaga e não mexe em grupos."}}</span></span></label>
</div>{{end}}

{{define "conectarferramenta"}}{{template "head" .}}{{template "flowhead" .}}
{{if not .Done}}<a class="flow__back" href="/conectar">{{icon "back"}}{{t "Escolher outra ferramenta"}}</a>{{end}}
<div class="flow__title"><span class="toolpick__icon">{{toolmark .Tool.Mark}}</span><h1>{{t .Tool.Title}}</h1></div>

{{if .Done}}
<section class="card card--accent" data-connected>
<div class="card__head"><h2>{{t .Tool.Connected}}</h2><span class="pill pill--ok">{{t "Conectado"}}</span></div>
<div class="card__body stack">
<p class="muted">{{t "Já pode pedir coisas do seu WhatsApp para a sua IA. Para testar, mande isto no chat:"}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{t .Verification}}</code></pre></div>
{{if .InSetup}}<form method="post" action="/instalacao/avancar"><input type="hidden" name="to" value="done"><div class="actions"><button class="btn" type="submit">{{t "Ir para o painel"}}</button></div></form>
{{else}}<div class="actions"><a class="btn" href="/">{{t "Voltar ao painel"}}</a></div>{{end}}
</div></section>
{{else}}
{{if .Live}}<p class="alert alert--ok">{{tf "%s. Siga os passos abaixo só se quiser configurar de novo." (t .Tool.Connected)}}</p>{{end}}
<section class="card">
<div class="card__body">
<ol class="flowsteps">
{{if and (eq .Tool.Key "claude-desktop") .Setup.Remote}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp como conector do Claude"}}</h2>
<p class="muted">{{t "No Claude, abra Configurações › Conectores e clique em Adicionar conector personalizado. Dê o nome WhatsApp e cole este endereço:"}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço do MCP"}}</span></div><pre data-copy><code>{{.Setup.Endpoint}}</code></pre></div>
<p class="muted">{{t "O conector vale ao mesmo tempo no app do Claude para computador, no navegador e no celular."}}</p></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Entre com a senha do painel"}}</h2>
<p class="muted">{{t "Clique em Conectar no conector novo. O Claude abre uma página deste servidor: confira que ela diz que você volta para claude.ai, escolha o que ele pode fazer, digite a senha do painel e aprove."}}</p></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Pergunte ao Claude se o WhatsApp está conectado"}}</h2>
<p class="muted">{{t "Numa conversa nova do Claude, mande o texto abaixo. Ele deve responder com o seu número e as suas conversas recentes."}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{t .Verification}}</code></pre></div>
{{template "waittool" .}}</li>
{{else if eq .Tool.Key "claude-desktop"}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Claude Desktop"}}</h2>
{{if not .Setup.Desktop.Found}}<p class="note">{{t "O Claude Desktop não parece estar instalado neste computador."}} <a href="https://claude.ai/download" target="_blank" rel="noopener">{{t "Baixar o Claude Desktop"}}</a></p>{{end}}
{{if .Setup.DesktopReopens}}<p class="muted">{{t "O Claude Desktop vai fechar e abrir de novo sozinho, para carregar o WhatsApp. Se houver alguma conversa sendo escrita nele, termine antes."}}</p>{{end}}
{{template "accesspick" .}}
<div class="actions"><button class="btn" type="button" data-add-client="claude-desktop"{{if .Setup.DesktopReopens}} data-reopens{{end}}>{{if .Setup.Desktop.Configured}}{{t "Configurar de novo"}}{{else}}{{t "Adicionar ao Claude Desktop"}}{{end}}</button></div>
<p class="busy" data-client-note="claude-desktop" role="status" hidden></p>
<details class="resend" data-desktop-manual><summary>{{t "Prefiro configurar de outro jeito"}}</summary>
<h3 class="resend__title">{{t "Peça para o próprio Claude configurar"}}</h3>
<p class="muted">{{t "Copie o texto abaixo e mande para o Claude Desktop, de preferência na aba Code, que consegue mexer nos arquivos deste computador. Ele confere o app, testa a conexão, corrige a configuração e diz o que falta. Numa conversa comum, ele explica o passo a passo para você fazer."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Copie e mande para o Claude"}}</span></div>
<pre class="plain" data-copy><code>{{.Setup.DesktopPrompt}}</code></pre></div>
<h3 class="resend__title">{{t "Ou edite o arquivo você mesmo"}}</h3>
<p class="muted">{{tf "Feche o Claude Desktop por completo antes: aberto, ele desfaz mudanças feitas no arquivo. Abra o arquivo abaixo num editor de texto, cole o texto e abra o Claude de novo. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.DesktopPath}}</span></div>
<pre data-copy><code>{{.Setup.JSON}}</code></pre></div>
</details></li>
{{if .Setup.DesktopReopens}}<li class="flowstep"><h2 class="flowstep__title">{{t "Espere o Claude Desktop abrir de novo"}}</h2>
<p class="muted">{{t "O botão fecha e abre o Claude sozinho. Se ele não abrir, abra você mesmo. Se você configurou de outro jeito, feche o Claude por completo e abra de novo: só assim ele carrega o WhatsApp."}} {{.Setup.QuitHint}}</p></li>
{{else}}<li class="flowstep"><h2 class="flowstep__title">{{t "Feche o Claude Desktop por completo e abra de novo"}}</h2>
<p class="muted">{{t "Só assim ele carrega o WhatsApp."}} {{.Setup.QuitHint}}</p></li>{{end}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Pergunte ao Claude se o WhatsApp está conectado"}}</h2>
<p class="muted">{{t "Numa conversa nova do Claude Desktop, mande o texto abaixo. Ele deve responder com o seu número e as suas conversas recentes."}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{t .Verification}}</code></pre></div>
{{template "waittool" .}}</li>
{{else if and (eq .Tool.Key "claude-code") .Setup.Remote}}
{{template "keystep" .}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Claude Code"}}</h2>
<div data-entry="key"><p class="muted">{{t "No terminal do seu computador, rode este comando."}} {{template "keyhint" .}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Comando"}}</span></div>
<pre data-copy><code>{{.Setup.Command}}</code></pre></div></div>
<div data-entry="login"><p class="muted">{{t "No terminal do seu computador, rode este comando. Depois, numa sessão nova do Claude Code, digite /mcp, escolha whatsapp e Authenticate: abre uma página deste servidor que pede a senha do painel."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Comando"}}</span></div>
<pre data-copy><code>{{.Setup.LoginCommand}}</code></pre></div></div></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Abra uma sessão nova do Claude Code: uma sessão que já estava aberta não vê o WhatsApp."}}</p>
{{template "waittool" .}}</li>
{{else if eq .Tool.Key "claude-code"}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Claude Code"}}</h2>
{{template "accesspick" .}}
<div class="actions"><button class="btn" type="button" data-add-client="claude-code"{{if not .Setup.Code.Found}} disabled title="{{t "O comando claude não foi encontrado neste computador"}}"{{end}}>{{if .Setup.Code.Configured}}{{t "Configurar de novo"}}{{else}}{{t "Adicionar ao Claude Code"}}{{end}}</button></div>
<p class="busy" data-client-note="claude-code" role="status" hidden></p>
{{if not .Setup.Code.Found}}<p class="muted">{{t "O comando <code>claude</code> não foi encontrado. Instale o Claude Code ou rode o comando abaixo onde ele estiver."}}</p>{{end}}
<details class="resend"{{if not .Setup.Code.Found}} open{{end}}><summary>{{t "Prefiro rodar o comando"}}</summary>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Comando"}}</span></div>
<pre data-copy><code>{{.Setup.Command}}</code></pre></div>
</details></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Abra uma sessão nova do Claude Code: uma sessão que já estava aberta não vê o WhatsApp."}}</p>
{{template "waittool" .}}</li>
{{else if and (eq .Tool.Key "codex") .Setup.Remote}}
{{template "keystep" .}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Codex"}}</h2>
<div data-entry="key"><p class="muted">{{t "Acrescente este trecho ao arquivo de configuração do Codex, que vale para o app do ChatGPT, o app do Codex, o terminal e o editor de código."}} {{template "keyhint" .}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.CodexPath}}</span></div>
<pre data-copy><code>{{.Setup.CodexTOML}}</code></pre></div></div>
<div data-entry="login"><p class="muted">{{t "No terminal do seu computador, rode este comando. O navegador abre uma página deste servidor que pede a senha do painel; se ele não abrir sozinho, rode depois codex mcp login whatsapp."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Comando"}}</span></div>
<pre data-copy><code>{{.Setup.CodexLoginCommand}}</code></pre></div></div></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Abra uma conversa nova no Codex: pode ser no app do ChatGPT, no app do Codex, no terminal ou no editor. Se o app estiver aberto, feche e abra de novo."}}</p>
{{template "waittool" .}}</li>
{{else if eq .Tool.Key "codex"}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Codex"}}</h2>
{{template "accesspick" .}}
<div class="actions"><button class="btn" type="button" data-add-client="codex"{{if not .Setup.Codex.Found}} disabled title="{{t "O comando codex não foi encontrado neste computador"}}"{{end}}>{{if .Setup.Codex.Configured}}{{t "Configurar de novo"}}{{else}}{{t "Adicionar ao Codex"}}{{end}}</button></div>
<p class="busy" data-client-note="codex" role="status" hidden></p>
{{if not .Setup.Codex.Found}}<p class="muted">{{t "O comando <code>codex</code> não foi encontrado. Configure à mão, logo abaixo."}}</p>{{end}}
<details class="resend"{{if not .Setup.Codex.Found}} open{{end}}><summary>{{t "Prefiro fazer à mão"}}</summary>
<p class="muted">{{t "Acrescente este trecho ao arquivo de configuração do Codex, que vale para o app do ChatGPT, o app do Codex, o terminal e o editor de código."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.CodexPath}}</span></div>
<pre data-copy><code>{{.Setup.CodexTOML}}</code></pre></div>
<p class="muted">{{t "Ou rode este comando:"}}</p>
<div class="snippet"><pre data-copy><code>{{.Setup.CodexCommand}}</code></pre></div>
</details></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Abra uma conversa nova no Codex: pode ser no app do ChatGPT, no app do Codex, no terminal ou no editor. Se o app estiver aberto, feche e abra de novo."}}</p>
{{template "waittool" .}}</li>
{{else if and (eq .Tool.Key "cursor") .Setup.Remote}}
{{template "keystep" .}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Grok Build"}}</h2>
<div data-entry="key"><p class="muted">{{tf "Abra o arquivo abaixo, que o Grok Build também abre pelas configurações de MCP dele, e cole o texto. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}} {{template "keyhint" .}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.CursorPath}}</span></div>
<pre data-copy><code>{{.Setup.CursorJSON}}</code></pre></div></div>
<div data-entry="login"><p class="muted">{{tf "Abra o arquivo abaixo, que o Grok Build também abre pelas configurações de MCP dele, e cole o texto. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.CursorPath}}</span></div>
<pre data-copy><code>{{.Setup.CursorLoginJSON}}</code></pre></div>
<p class="muted">{{t "Depois, quando o Grok Build se conectar, abre uma página deste servidor que pede a senha do painel. Se essa página não abrir, volte e escolha Com uma chave."}}</p></div></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Feche o Grok Build e abra de novo: só assim ele carrega o WhatsApp."}}</p>
{{template "waittool" .}}</li>
{{else if and (eq .Tool.Key "antigravity") .Setup.Remote}}
{{template "keystep" .}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Antigravity"}}</h2>
<div data-entry="key"><p class="muted">{{tf "Abra o arquivo abaixo, que o Antigravity também abre pelas configurações de MCP dele, e cole o texto. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}} {{template "keyhint" .}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.AntigravityPath}}</span></div>
<pre data-copy><code>{{.Setup.AntigravityJSON}}</code></pre></div></div>
<div data-entry="login"><p class="muted">{{tf "Abra o arquivo abaixo, que o Antigravity também abre pelas configurações de MCP dele, e cole o texto. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.AntigravityPath}}</span></div>
<pre data-copy><code>{{.Setup.AntigravityLoginJSON}}</code></pre></div>
<p class="muted">{{t "Depois, quando o Antigravity se conectar, abre uma página deste servidor que pede a senha do painel; se ele pedir um código depois de você aprovar, copie o do navegador e cole nele. Se essa página não abrir, volte e escolha Com uma chave."}}</p></div></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Feche o Antigravity e abra de novo: só assim ele carrega o WhatsApp."}}</p>
{{template "waittool" .}}</li>
{{else if eq .Tool.Key "antigravity"}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Antigravity"}} <span class="tip tip--quiet" tabindex="0" aria-describedby="tip-antigravity"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-antigravity">{{t "O app, o editor e o terminal (agy) do Antigravity leem a mesma configuração, então um clique vale para os três."}}</span></span></h2>
{{if not .Setup.Antigravity.Found}}<p class="note">{{t "O Antigravity não parece estar instalado neste computador."}} <a href="https://antigravity.google/download" target="_blank" rel="noopener">{{t "Baixar o Antigravity"}}</a></p>{{end}}
{{template "accesspick" .}}
<div class="actions"><button class="btn" type="button" data-add-client="antigravity">{{if .Setup.Antigravity.Configured}}{{t "Configurar de novo"}}{{else}}{{t "Adicionar ao Antigravity"}}{{end}}</button></div>
<p class="busy" data-client-note="antigravity" role="status" hidden></p>
<details class="resend"><summary>{{t "Prefiro fazer à mão"}}</summary>
<p class="muted">{{tf "Abra o arquivo abaixo, que o Antigravity também abre pelas configurações de MCP dele, e cole o texto. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.AntigravityPath}}</span></div>
<pre data-copy><code>{{.Setup.AntigravityJSON}}</code></pre></div>
</details></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Feche o Antigravity e abra de novo: só assim ele carrega o WhatsApp."}}</p>
{{template "waittool" .}}</li>
{{else if eq .Tool.Key "cursor"}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Adicione o WhatsApp ao Grok Build"}} <span class="tip tip--quiet" tabindex="0" aria-describedby="tip-grok-cursor"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-grok-cursor">{{t "O Grok Build é o antigo Cursor. A configuração vai para o mesmo arquivo de antes (~/.cursor/mcp.json), que o Grok Build lê, no app e no terminal."}}</span></span></h2>
{{if not .Setup.Cursor.Found}}<p class="note">{{t "O Grok Build não parece estar instalado neste computador."}} <a href="https://grok.com/product/download#build" target="_blank" rel="noopener">{{t "Baixar o Grok Build"}}</a></p>{{end}}
{{template "accesspick" .}}
<div class="actions"><button class="btn" type="button" data-add-client="cursor">{{if .Setup.Cursor.Configured}}{{t "Configurar de novo"}}{{else}}{{t "Adicionar ao Grok Build"}}{{end}}</button></div>
<p class="busy" data-client-note="cursor" role="status" hidden></p>
<details class="resend"><summary>{{t "Prefiro fazer à mão"}}</summary>
<p class="muted">{{tf "Abra o arquivo abaixo, que o Grok Build também abre pelas configurações de MCP dele, e cole o texto. Se já houver outros servidores no arquivo, acrescente só o trecho <code>\"%s\"</code> dentro de <code>mcpServers</code>, sem apagar o resto." serverName}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{.Setup.CursorPath}}</span></div>
<pre data-copy><code>{{.Setup.CursorJSON}}</code></pre></div>
</details></li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Feche o Grok Build e abra de novo: só assim ele carrega o WhatsApp."}}</p>
{{template "waittool" .}}</li>
{{else}}
{{if .Setup.Remote}}{{template "keystep" .}}{{end}}
<li class="flowstep"><h2 class="flowstep__title">{{t "Peça para a sua ferramenta se configurar"}}</h2>
{{if .Setup.Remote}}<div data-entry="key"><p class="muted">{{t "Serve para o Windsurf e qualquer outra que aceite MCP. Copie o texto abaixo e mande no chat dela."}} {{template "keyhint" .}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Copie e mande para a sua ferramenta"}}</span></div>
<pre class="plain" data-copy><code>{{.Setup.AgentPrompt}}</code></pre></div></div>
<div data-entry="login"><p class="muted">{{t "Copie o texto abaixo e mande no chat dela. Quando ela se conectar, abre uma página deste servidor que pede a senha do painel. Se essa página não abrir, a ferramenta não faz login: volte e escolha Com uma chave."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Copie e mande para a sua ferramenta"}}</span></div>
<pre class="plain" data-copy><code>{{.Setup.LoginAgentPrompt}}</code></pre></div>
<p class="muted">{{t "Se ela pedir só o endereço do servidor, cole este:"}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{.Setup.Endpoint}}</code></pre></div></div>
{{else}}<p class="muted">{{t "Serve para o Windsurf e qualquer outra que aceite MCP. Copie o texto abaixo e mande no chat dela."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Copie e mande para a sua ferramenta"}}</span></div>
<pre class="plain" data-copy><code>{{.Setup.AgentPrompt}}</code></pre></div>{{end}}</li>
<li class="flowstep"><h2 class="flowstep__title">{{t "Espere a conexão"}}</h2>
<p class="muted">{{t "Quando ela terminar a configuração, feche e abra de novo, ou comece uma conversa nova."}}</p>
{{template "waittool" .}}</li>
{{end}}
</ol>
{{if and (eq .Tool.Key "claude-desktop") (not .Setup.Remote)}}
<div class="note waithelp" data-wait-help hidden>
<p><strong>{{t "Ainda não conectou?"}}</strong> {{t "Confira se fechou o Claude Desktop por completo, não só a janela. Se mesmo assim não der certo, peça para o próprio Claude configurar: ele testa a conexão e corrige o que faltar."}}</p>
<div class="actions"><button class="btn btn--ghost btn--small" type="button" data-open-manual>{{t "Pedir para o Claude configurar"}}</button></div>
</div>
{{end}}
</div></section>
{{end}}
</div>
{{template "foot" .}}{{end}}

{{/* The server mode's first step: the tool chooses how it comes in
(guide.MaySignIn, every tool but the Claude connector), the panel's password
checked. The key is made right here, shown once and filled into the next
steps, and the next step waits for it (app.js, data-key-required); the next
step carries both versions (data-entry), the one not chosen hidden by the
style, with or without the script. Signing in, the next step is not held.
The key-only branch is kept for a tool that could never sign in. */}}
{{define "keystep"}}<li class="flowstep">{{if .Tool.MaySignIn}}<h2 class="flowstep__title" id="entrada">{{t "Como a ferramenta vai entrar?"}}</h2>
<div class="stack choices" role="radiogroup" aria-labelledby="entrada" data-entry-pick>
<label class="check"><input type="radio" name="entry" value="login" checked><span><strong>{{t "Com a senha do painel"}}</strong><span class="check__hint">{{t "A ferramenta abre uma página deste servidor. Precisa suportar login."}}</span></span></label>
<label class="check"><input type="radio" name="entry" value="key"><span><strong>{{t "Com uma chave"}}</strong><span class="check__hint">{{t "Funciona com qualquer ferramenta."}}</span></span></label>
</div>
<div class="entry" data-entry="key">{{template "keyintro" .}}
{{template "keyform" .}}</div>
<div class="entry" data-entry="login"><p class="muted">{{t "Sem chave: o próximo passo traz só o endereço deste servidor. Quando a ferramenta se conectar, abre uma página deste servidor no navegador: escolha o que ela pode fazer, digite a senha do painel e aprove."}}</p></div>
{{else}}<h2 class="flowstep__title">{{t "Crie uma chave para esta ferramenta"}}</h2>
{{template "keyintro" .}}
{{template "keyform" .}}{{end}}</li>{{end}}

{{define "keyintro"}}<p class="muted">{{t "Esta ferramenta entra neste servidor com uma chave. Crie a chave aqui: ela já vai preenchida no próximo passo."}} <span class="tip" tabindex="0" aria-describedby="tip-chave-passo"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-chave-passo">{{t "A ferramenta manda a chave em cada pedido, no cabeçalho Authorization: Bearer. Em Suas conexões, dá para cortar o acesso dela quando quiser."}}</span></span></p>{{end}}

{{/* Makes a key for this tool without leaving the flow, with the fields
and the handler of the "Criar uma chave" modal. Without the script the form
posts to /conexoes, which shows the key. */}}
{{define "keyform"}}<form class="stack" method="post" action="/conexoes/chaves" data-create-key data-placeholder="{{.Setup.Key}}" data-key-required>
{{template "keyfields" (keyname .Tool)}}
<div class="actions"><button class="btn" type="submit">{{t "Criar chave"}}</button></div>
<p class="busy" data-key-note role="status" hidden></p>
</form>
<div class="secret" data-key-made hidden>
<p class="secret__title">{{t "Chave criada"}}</p>
<p class="muted">{{t "Ela já está no texto do próximo passo. Se quiser guardar uma cópia, guarde como uma senha: ela não aparece de novo."}}</p>
<div class="snippet"><pre data-copy><code data-key-value></code></pre></div>
</div>{{end}}

{{/* A key's name and what it may do: the same fields in the "Criar uma
chave" modal of /conexoes and in the connect flow's key step, whose name
comes filled in with the tool's (the value passed in). */}}
{{define "keyfields"}}<div><label class="field" for="chave-nome"><span class="field__label">{{t "Nome"}}</span><span class="field__hint">{{t "Para você reconhecer depois, como o nome da ferramenta."}}</span></label>
<input id="chave-nome" type="text" name="name" maxlength="60" required autocomplete="off" spellcheck="false" value="{{.}}"></div>
<div class="stack choices" role="group" aria-labelledby="chave-acesso" aria-describedby="chave-acesso-dica">
<p class="field"><span class="field__label" id="chave-acesso">{{t "O que pode fazer"}}</span><span class="field__hint" id="chave-acesso-dica">{{t "Dá para mudar depois, em Suas conexões."}}</span></p>
<label class="check"><input type="radio" name="access" value="full" checked><span><strong>{{t "Completo"}}</strong><span class="check__hint">{{t "Ler, buscar, enviar e organizar."}}</span></span></label>
<label class="check"><input type="radio" name="access" value="read"><span><strong>{{t "Só leitura"}}</strong><span class="check__hint">{{t "Vê e busca, mas não envia, não apaga e não mexe em grupos."}}</span></span></label>
</div>{{end}}

{{/* What the person does with the key in a snippet: replace it by hand, or
nothing once the flow filled it in. */}}
{{define "keyhint"}}<span data-key-pending>{{tf "Troque %s pela chave que você criou." .Setup.Key}}</span><span data-key-filled hidden>{{t "A sua chave já está no texto."}}</span>{{end}}

{{define "waittool"}}<p class="busy" role="status" data-wait-tool="{{.Tool.Key}}" data-wait-since="{{.Since}}" data-wait-who="{{t .Tool.Who}}"><span class="spinner" aria-hidden="true"></span>{{tf "Esta tela avisa quando %s se conectar." (t .Tool.Who)}}</p>
<div class="actions waitactions"><button class="btn btn--ghost btn--small" type="button" data-wait-check>{{t "Checar de novo"}}</button>{{if .InSetup}}<form method="post" action="/instalacao/avancar"><input type="hidden" name="to" value="done"><button class="btn btn--ghost btn--small" type="submit">{{t "Pular e ir para o painel"}}</button></form>{{else}}<a class="btn btn--ghost btn--small" href="/">{{t "Voltar para o início"}}</a>{{end}}</div>
<p class="busy" data-wait-result role="status" hidden></p>{{end}}

{{define "chatpreview"}}
<section class="card" data-chats>
<div class="card__head"><h2>{{t "Conversas recentes"}}</h2><span class="pill pill--off pill--plain" data-chats-count>…</span></div>
<div class="card__body">
<p class="muted">{{t "As 10 conversas que chegaram por último. Escolha uma para ver as mensagens dela e compare com o seu celular."}}</p>
<div class="preview-grid">
<ul class="chats" data-chat-list><li><div class="skeleton"></div></li><li><div class="skeleton"></div></li><li><div class="skeleton"></div></li></ul>
<div class="pane">
<div class="pane__head"><span class="avatar" data-thread-avatar></span><div class="pane__who"><strong data-thread-title>…</strong><span class="pane__meta" data-thread-meta></span></div></div>
<div class="thread" data-thread><div class="skeleton"></div></div>
<div class="actions" style="margin-top:12px"><button class="btn btn--ghost btn--small btn--wrap" type="button" data-history-chat>{{t "Buscar mensagens mais antigas desta conversa"}}</button></div>
<p class="busy" data-history-note role="status" hidden></p>
</div>
</div>
<p class="note" style="margin:16px 0 0">{{t "Se alguma conversa ou mensagem recente estiver faltando, peça o histórico ao celular: pela conversa, no botão acima, ou por todas as recentes, logo abaixo."}}</p>
</div></section>
{{end}}

{{define "historycard"}}
<section class="card">
<div class="card__head"><h2>{{t "Histórico"}}</h2>{{with .History}}{{if .FinishedAt}}<span class="pill pill--ok">{{t "Último pedido concluído"}}</span>{{else}}<span class="pill pill--warn">{{t "Buscando…"}}</span>{{end}}{{end}}</div>
<div class="card__body stack">
<p class="muted">{{if .ServerMode}}{{t "Cada pedido pode trazer mais histórico do WhatsApp para este servidor, e ele fica disponível para a sua ferramenta de IA consultar pelo MCP. O celular precisa estar com internet."}}{{else}}{{t "Cada pedido pode trazer mais histórico do WhatsApp para este computador, e ele fica disponível para a sua ferramenta de IA consultar pelo MCP. O celular precisa estar com internet."}}{{end}}</p>
{{with .History}}<p class="muted">{{if .FinishedAt}}{{tf "Último pedido: %s em %s." (newMessages .Added) (chatCount (len .Chats))}}{{else}}{{tf "Buscando: %d de %s, %s até agora." .Done (chatCount (len .Chats)) (newMessages .Added)}}{{end}}</p>{{end}}
<div class="actions"><button class="btn btn--ghost btn--small btn--wrap" type="button" data-history-all>{{t "Buscar mensagens mais antigas das conversas recentes"}}</button></div>
<p class="busy" data-history-all-note role="status" hidden></p>
</div></section>
{{end}}

{{/* Suas conexões: the first page's list, and, on a server whose first
page is still the setup, /conexoes's, so keys and logins can always be
seen, changed and cut. */}}
{{define "connectionlist"}}<section class="card" id="suas-conexoes">
<div class="card__head"><h2>{{t "Suas conexões"}}</h2>{{if .Connections}}<a class="btn btn--ghost btn--small" href="/conectar">{{t "Nova conexão"}}</a>{{end}}</div>
<div class="card__body">
{{if .Connections}}
<ul class="rows">
{{range $i, $c := .Connections}}{{if .FirstBare}}</ul>
<p class="rows__subtitle">{{if $.ServerMode}}{{t "Neste servidor"}}{{else}}{{t "Neste computador"}}{{end}} <span class="tip tip--quiet" tabindex="0" aria-describedby="tip-sem-chave"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-sem-chave">{{if .Asking}}{{t "Ferramentas sem uma chave própria. Com Pedir permissão ligado, elas só usam o WhatsApp depois que você permitir, ou com uma chave, que você dá em Gerenciar."}}{{else}}{{t "Ferramentas que usam o WhatsApp sem uma chave própria, como todas as conectadas antes desta versão. Elas têm acesso completo. Em Gerenciar, você pode dar a uma delas uma chave própria e escolher o que ela pode fazer."}}{{end}}</span></span></p>
<ul class="rows">{{end}}<li class="row{{if not .Live}} row--waiting{{end}}">
{{if .Mark}}<span class="tool-mark tool-mark--logo tool-mark--{{.Mark}}" aria-hidden="true">{{toolmark .Mark}}</span>{{else}}<span class="tool-mark" aria-hidden="true">{{initial .Tool}}</span>{{end}}
<span class="row__main"><span class="row__title">{{.Tool}}</span>
<span class="row__meta">{{.Summary}}{{with .Version}} <span class="tip tip--quiet" tabindex="0" aria-describedby="tip-versao-{{$i}}"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-versao-{{$i}}">{{$c.Tool}} {{.}}</span></span>{{end}}</span></span>
{{if .Expired}}<span class="pill pill--warn">{{t "Expirada"}}</span>{{else if .Asking}}{{else if .Live}}<span class="pill pill--ok">{{t "Conectada"}}</span>{{else if .Configured}}<span class="pill pill--warn">{{t "Aguardando"}}</span>{{end}}
<a class="btn btn--ghost btn--small" href="#{{.DialogID}}" aria-label="{{tf "Gerenciar %s" .Tool}}">{{t "Gerenciar"}}</a>
</li>{{end}}
</ul>
<p class="muted">{{if .ServerMode}}{{t "Todas usam a mesma sessão do WhatsApp neste servidor. Desconectar uma não mexe nas outras."}}{{else}}{{t "Todas usam a mesma sessão do WhatsApp neste computador. Desconectar uma não mexe nas outras."}}{{end}}</p>
{{else}}
<div class="empty"><p class="empty__title">{{t "Nenhuma ferramenta de IA conectada ainda"}}</p>
<p class="muted">{{t "Clique no botão acima, escolha onde você vai usar e siga o passo a passo. Leva menos de um minuto."}}</p></div>
{{end}}
</div></section>

{{/* One dialog per connection, the same for every kind: the name, what it
may do (an access only), the tools that used it, and the red button on its
own, asking once more before it acts (without a script, it acts at once:
the dialog was the step). Cutting an access and disconnecting a tool
without one are that one button, whose question says what happens. */}}
{{range $i, $c := .Connections}}
<div class="overlay" id="{{.DialogID}}" role="dialog" aria-modal="true" aria-labelledby="{{.DialogID}}-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="{{.DialogID}}-titulo">{{.Tool}}</h2><a class="dialog__close" href="#suas-conexoes" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body stack">
{{if eq $.ErrorIn .DialogID}}<p class="alert" role="alert">{{$.DialogError}}</p>{{end}}
{{if or .Renamable .Credential}}<form class="stack" id="{{.DialogID}}-salvar" method="post" action="/conexoes/salvar"><input type="hidden" name="client" value="{{.ID}}">{{with $.ListBack}}<input type="hidden" name="back" value="{{.}}">{{end}}
{{if .Renamable}}<div><label class="field" for="{{.DialogID}}-nome"><span class="field__label">{{t "Nome"}}</span><span class="field__hint">{{if .Credential}}{{t "Como esta conexão aparece aqui."}}{{else}}{{t "Como esta ferramenta aparece aqui. Deixe em branco para voltar ao nome original."}}{{end}}</span></label>
<input id="{{.DialogID}}-nome" type="text" name="name" value="{{.Tool}}" maxlength="60" autocomplete="off" spellcheck="false"{{if eq .Credential "local"}} required{{end}}></div>{{end}}
{{if .Credential}}<div class="stack choices" role="group" aria-labelledby="{{.DialogID}}-acesso" aria-describedby="{{.DialogID}}-acesso-dica">
<p class="field"><span class="field__label" id="{{.DialogID}}-acesso">{{t "O que pode fazer"}} <span class="tip" tabindex="0" aria-describedby="{{.DialogID}}-acesso-tip"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="{{.DialogID}}-acesso-tip">{{if eq .Credential "local"}}{{t "Vale para o que a ferramenta faz pelo WhatsApp MCP. Uma ferramenta que roda comandos no computador ainda alcança os arquivos dele."}} {{end}}{{t "A mudança vale no próximo pedido. A lista de funções que a ferramenta mostra muda quando ela se conectar de novo."}}</span></span></span><span class="field__hint" id="{{.DialogID}}-acesso-dica">{{t "Vale só para esta conexão."}}</span></p>
<label class="check"><input type="radio" name="access" value="full"{{if not .ReadOnly}} checked{{end}}><span><strong>{{t "Completo"}}</strong><span class="check__hint">{{t "Ler, buscar, enviar e organizar."}}</span></span></label>
<label class="check"><input type="radio" name="access" value="read"{{if .ReadOnly}} checked{{end}}><span><strong>{{t "Só leitura"}}</strong><span class="check__hint">{{t "Vê e busca, mas não envia, não apaga e não mexe em grupos."}}</span></span></label>
</div>{{end}}
</form>{{end}}
{{if not .Credential}}<p class="muted">{{if .Asking}}{{t "Esta ferramenta não tem chave própria. Com Pedir permissão ligado, ela só volta a usar o WhatsApp depois que você permitir, ou com uma chave."}}{{else}}{{t "Esta ferramenta usa o WhatsApp sem uma chave própria, com acesso completo."}}{{end}}</p>
{{if not $.Remote}}<details class="resend"><summary>{{t "Dar uma chave própria"}}</summary>
<form class="stack" method="post" action="/conexoes/chave-propria"{{if .Key}} data-busy="{{t "Configurando…"}}"{{end}}><input type="hidden" name="client" value="{{.ID}}">{{with $.ListBack}}<input type="hidden" name="back" value="{{.}}">{{end}}
<p class="muted" style="margin:0">{{if eq .ID "claude-desktop"}}{{t "Feche o Claude Desktop por completo antes. O painel escreve uma chave só dele na configuração, e ele a usa quando abrir de novo."}}{{else if toolKnown .ID}}{{tf "O painel escreve uma chave só do %s na configuração dele. Depois, reinicie a ferramenta." .Tool}}{{else}}{{t "A chave aparece uma vez, para você colar na configuração da ferramenta."}}{{end}}</p>
<div class="stack choices" role="group" aria-labelledby="{{.DialogID}}-novo-acesso">
<p class="field"><span class="field__label" id="{{.DialogID}}-novo-acesso">{{t "O que pode fazer"}}</span></p>
<label class="check"><input type="radio" name="access" value="full" checked><span><strong>{{t "Completo"}}</strong><span class="check__hint">{{t "Ler, buscar, enviar e organizar."}}</span></span></label>
<label class="check"><input type="radio" name="access" value="read"><span><strong>{{t "Só leitura"}}</strong><span class="check__hint">{{t "Vê e busca, mas não envia, não apaga e não mexe em grupos."}}</span></span></label>
</div>
<div class="actions"><button class="btn btn--ghost btn--small" type="submit">{{t "Criar a chave"}}</button></div>
</form></details>{{end}}{{end}}
{{if .Users}}<p class="muted">{{t "Usada por:"}} {{join .Users ", "}}</p>{{end}}
<form id="{{.DialogID}}-remover" method="post" action="/conexoes/remover" data-busy="{{if .Credential}}{{t "Cortando o acesso…"}}{{else}}{{t "Desconectando…"}}{{end}}"><input type="hidden" name="client" value="{{.ID}}">{{with $.ListBack}}<input type="hidden" name="back" value="{{.}}">{{end}}</form>
<div class="dialog__actions"><button class="btn btn--danger" type="submit" form="{{.DialogID}}-remover" data-confirm="#{{.DialogID}}-confirmar">{{if .Credential}}{{t "Cortar acesso"}}{{else}}{{t "Desconectar"}}{{end}}</button><span class="actions actions--end"><a class="btn btn--quiet" href="#suas-conexoes">{{if or .Renamable .Credential}}{{t "Cancelar"}}{{else}}{{t "Fechar"}}{{end}}</a>{{if or .Renamable .Credential}}<button class="btn" type="submit" form="{{.DialogID}}-salvar">{{t "Salvar"}}</button>{{end}}</span></div>
<div class="confirm" role="group" aria-labelledby="{{.DialogID}}-confirmar-titulo" id="{{.DialogID}}-confirmar" hidden>
{{if .Credential}}<p class="confirm__title" id="{{.DialogID}}-confirmar-titulo">{{t "Cortar o acesso?"}}</p>
<p class="confirm__text">{{if eq .Credential "local"}}{{if .Key}}{{if eq .Key "claude-desktop"}}{{tf "O <strong>%s</strong> para de usar o seu WhatsApp na hora, e a configuração do WhatsApp sai dele (com uma cópia do arquivo guardada ao lado)." .Tool}}{{else if or (eq .Key "claude-code") (eq .Key "codex") (eq .Key "cursor") (eq .Key "antigravity")}}{{tf "O <strong>%s</strong> para de usar o seu WhatsApp na hora, e a configuração do WhatsApp sai dele." .Tool}}{{else}}{{tf "O <strong>%s</strong> para de usar o seu WhatsApp na hora." .Tool}}{{end}}{{else}}{{tf "O <strong>%s</strong> para de usar o seu WhatsApp na hora." .Tool}}{{end}}{{else}}{{t "A ferramenta para de usar o seu WhatsApp na hora. Para voltar, ela precisa entrar de novo ou de uma chave nova."}}{{end}} {{t "As suas outras conexões continuam funcionando normalmente."}}</p>
<span class="actions actions--end"><button class="btn btn--quiet" type="button" data-confirm-no>{{t "Não cortar"}}</button><button class="btn btn--danger" type="submit" form="{{.DialogID}}-remover">{{t "Cortar mesmo"}}</button></span>
{{else}}<p class="confirm__title" id="{{.DialogID}}-confirmar-titulo">{{t "Desconectar esta ferramenta?"}}</p>
<p class="confirm__text">{{if .Configured}}{{if eq .Key "claude-desktop"}}{{tf "A configuração do WhatsApp é removida do <strong>%s</strong> (com uma cópia do arquivo guardada ao lado). Ele perde o acesso quando for reiniciado." .Tool}}{{else}}{{tf "A configuração do WhatsApp é removida do <strong>%s</strong>. Ele perde o acesso quando for reiniciado." .Tool}}{{end}}{{else}}{{tf "O <strong>%s</strong> sai desta lista. Se ele ainda tiver a configuração, volta a aparecer quando usar o WhatsApp de novo: remova-a na própria ferramenta." .Tool}}{{end}} {{t "As suas outras conexões continuam funcionando normalmente."}}</p>
<span class="actions actions--end"><button class="btn btn--quiet" type="button" data-confirm-no>{{t "Não desconectar"}}</button><button class="btn btn--danger" type="submit" form="{{.DialogID}}-remover">{{t "Desconectar mesmo"}}</button></span>
{{end}}</div>
</div></div></div>
{{end}}
{{end}}

{{define "conectar"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "Seu WhatsApp nas suas ferramentas de IA"}}</h1>
<p class="lead">{{t "Aqui você vê se está tudo funcionando e liga o seu WhatsApp a uma ferramenta de inteligência artificial que aceite MCP, como o Claude, o Codex ou a que você usar."}}</p>
{{template "remotenote" .}}

<section class="overview" data-wait-client="{{if .LiveCount}}false{{else}}true{{end}}">
<div class="overview__item overview__item--{{if eq .SyncTone "ok"}}ok{{else}}wait{{end}}" data-sync>
<span class="overview__icon" aria-hidden="true">{{if .SyncBusy}}<span class="spinner"></span>{{else if eq .SyncTone "ok"}}&#10003;{{else}}!{{end}}</span>
<div class="overview__body">
<p class="overview__title">{{if eq .SyncTone "ok"}}{{t "WhatsApp conectado"}}{{else}}{{t .SyncLabel}}{{end}}</p>
<p class="overview__detail">{{if .Phone}}<strong class="overview__phone">{{.Phone}}</strong>{{end}}{{.Name}}</p>
</div></div>

{{if .LiveCount}}
<div class="overview__item overview__item--ok">
<span class="overview__icon" aria-hidden="true">&#10003;</span>
<div class="overview__body">
<p class="overview__title">{{if eq .LiveCount 1}}{{t "1 ferramenta de IA conectada ao MCP"}}{{else}}{{tf "%d ferramentas de IA conectadas ao MCP" .LiveCount}}{{end}}</p>
<p class="overview__detail">{{tf "Já pode pedir coisas do seu WhatsApp para a sua IA. Última vez em uso: %s." (relativeSince .LastUse)}}</p>
</div></div>
{{else if .Connections}}
<div class="overview__item overview__item--wait">
<span class="overview__icon" aria-hidden="true">&hellip;</span>
<div class="overview__body">
<p class="overview__title">{{t "Esperando a sua ferramenta de IA"}}</p>
<p class="overview__detail">{{t "A configuração já está feita. Falta reiniciar a ferramenta. Esta tela avisa sozinha quando ela aparecer."}}</p>
</div></div>
{{else}}
<div class="overview__item">
<span class="overview__icon" aria-hidden="true">+</span>
<div class="overview__body">
<p class="overview__title">{{t "Nenhuma ferramenta de IA conectada"}}</p>
<p class="overview__detail">{{t "Falta um passo: ligar o seu assistente de IA a este WhatsApp."}}</p>
</div></div>
{{end}}
</section>

<div class="hero"><a class="btn btn--big" href="/conectar">{{t "Conectar ferramenta de IA ao MCP"}}</a></div>

{{template "connectionlist" .}}

{{/* The first days only: after that the examples live in Ajuda. */}}
{{if and .LiveCount .Newcomer}}
<section class="card">
<div class="card__head"><h2>{{t "Experimente pedir"}}</h2></div>
<div class="card__body">
<p class="muted">{{t "Escreva isso no chat da sua ferramenta de IA. Ler e procurar é seguro: mandar mensagem só acontece quando você pede."}}</p>
<ul class="prompts">
{{range .Prompts}}<li class="prompt"><div class="snippet"><pre data-copy><code>{{t .}}</code></pre></div></li>{{end}}
</ul>
<p class="muted" style="margin-bottom:0">{{t "Mais exemplos e respostas para dúvidas na <a href='/ajuda'>Ajuda</a>."}}</p>
</div></section>
{{end}}

{{template "foot" .}}{{end}}

{{define "whatsapp"}}{{template "head" .}}{{template "nav" .}}
<h1>WhatsApp</h1>
<p class="lead">{{if .ServerMode}}{{t "A conta conectada a este servidor e o que já chegou dela."}}{{else}}{{t "A conta conectada a este computador e o que já chegou dela."}}{{end}}</p>
{{with .OK}}<p class="alert alert--ok" role="status">{{.}}</p>{{end}}

<section class="card" id="conta">
<div class="card__head"><h2>{{t "Conta"}}</h2>{{template "syncpill" .}}</div>
<div class="card__body stack">
<div class="hello"><span class="avatar" style="background:#128c7e">{{initial .Name}}</span><div class="hello__who"><p class="hello__name">{{with .Name}}{{.}}{{else}}{{t "Sua conta"}}{{end}}{{with .Label}} <span class="pill pill--plain pill--label">{{.}}</span>{{end}}</p><p class="hello__phone">{{.Phone}}</p></div>
<span class="hello__action"><a class="btn btn--quiet btn--small" href="#nome-numero">{{if .Label}}{{t "Mudar o nome"}}{{else}}{{t "Dar um nome"}}{{end}}</a> <span class="tip" tabindex="0" aria-describedby="tip-nome-numero"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-nome-numero">{{t "Um nome curto para este número, como Pessoal ou Trabalho. A sua ferramenta de IA vê esse nome ao usar o WhatsApp, e ele vai junto em cada aviso dos webhooks."}}</span></span></span></div>
<dl class="facts">
<div class="fact"><dt>{{t "Última mensagem recebida"}}</dt><dd>{{relativeSince .Activity.NewestIncoming}}<span class="fact__detail">{{moment .Activity.NewestIncoming}}</span></dd></div>
<div class="fact"><dt>{{t "Mensagens guardadas"}}</dt><dd>{{count .Coverage.Messages}}</dd></div>
<div class="fact"><dt>{{t "Conversas"}}</dt><dd>{{count .Coverage.Chats}}</dd></div>
<div class="fact"><dt>{{t "Histórico desde"}}</dt><dd>{{moment .Coverage.Oldest}}</dd></div>
</dl>
</div></section>

{{template "chatpreview" .}}
{{template "historycard" .}}

<section class="card" id="zona-de-risco">
<div class="card__head"><h2>{{t "Zona de risco"}}</h2></div>
<div class="card__body">
<div class="actions"><a class="btn btn--danger btn--small" href="#encerrar-sessao">{{if .ServerMode}}{{t "Desconectar este servidor do WhatsApp"}}{{else}}{{t "Desconectar este computador do WhatsApp"}}{{end}}</a></div>
<p class="muted">{{if .ServerMode}}{{t "O servidor sai da lista de dispositivos conectados do seu celular. As mensagens já guardadas continuam nele."}}{{else}}{{t "O computador sai da lista de dispositivos conectados do seu celular. As mensagens já guardadas continuam aqui."}}{{end}}</p>
</div></section>

<div class="overlay" id="nome-numero" role="dialog" aria-modal="true" aria-labelledby="nome-numero-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="nome-numero-titulo">{{t "Nome deste número"}}</h2><a class="dialog__close" href="#conta" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<form method="post" action="/whatsapp/nome">
<label class="field" for="nome-numero-campo"><span class="field__label">{{t "Nome"}}</span><span class="field__hint">{{t "Por exemplo Pessoal ou Trabalho. Deixe em branco para tirar o nome."}}</span></label>
<input id="nome-numero-campo" type="text" name="label" value="{{.Label}}" maxlength="30" autocomplete="off" placeholder="{{t "Pessoal, Trabalho…"}}">
<div class="actions actions--end" style="margin-top:14px"><a class="btn btn--quiet" href="#conta">{{t "Cancelar"}}</a><button class="btn" type="submit">{{t "Salvar"}}</button></div>
</form>
</div></div></div>

<div class="overlay" id="encerrar-sessao" role="dialog" aria-modal="true" aria-labelledby="encerrar-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="encerrar-titulo">{{t "Desconectar do WhatsApp?"}}</h2><a class="dialog__close" href="#zona-de-risco" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<p>{{t "O pareamento é desfeito. Para voltar a usar, será preciso ler um novo QR code no celular."}}</p>
<p class="muted">{{if .ServerMode}}{{t "As mensagens já guardadas continuam neste servidor."}}{{else}}{{t "As mensagens já guardadas continuam neste computador."}}{{end}}</p>
<form method="post" action="/whatsapp/sair" data-busy="{{t "Desconectando…"}}"><div class="actions actions--end"><a class="btn btn--quiet" href="#zona-de-risco">{{t "Cancelar"}}</a><button class="btn btn--danger" type="submit">{{t "Desconectar"}}</button></div></form>
</div></div></div>
{{template "foot" .}}{{end}}

{{define "status"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "Status"}}</h1>
<p class="lead">{{if .ServerMode}}{{t "Se o seu WhatsApp está conectado e recebendo mensagens neste servidor."}}{{else}}{{t "Se o seu WhatsApp está conectado e recebendo mensagens neste computador."}}{{end}}</p>

<section class="card">
<div class="card__head"><h2>WhatsApp</h2>{{template "syncpill" .}}</div>
<div class="card__body stack">
{{if eq .Tone "ok"}}<p class="alert alert--ok">{{t "Nenhum problema detectado. As mensagens estão sendo recebidas e guardadas."}}</p>
{{else}}<ul class="problems">{{range .Checks}}{{if or (eq .Status "warn") (eq .Status "fail")}}<li{{if eq .Status "warn"}} class="problems__warn"{{end}}><strong>{{.Title}}:</strong> {{.Text}}</li>{{end}}{{end}}</ul>{{end}}
<dl class="facts">
<div class="fact"><dt>{{t "Última mensagem recebida"}}</dt><dd>{{relativeSince .Activity.NewestIncoming}}<span class="fact__detail">{{moment .Activity.NewestIncoming}}</span></dd></div>
{{with .Name}}<div class="fact"><dt>{{t "Conta"}}</dt><dd>{{.}}</dd></div>{{end}}
<div class="fact"><dt>{{t "Mensagens guardadas"}}</dt><dd>{{count .Coverage.Messages}}</dd></div>
<div class="fact"><dt>{{t "Histórico desde"}}</dt><dd>{{moment .Coverage.Oldest}}</dd></div>
</dl>
</div></section>

<section class="card">
<div class="card__head"><h2>{{t "Verificações"}}</h2></div>
<div class="card__body">
<ul class="rows">
{{range .Checks}}<li class="row">
<span class="row__main"><span class="row__title">{{.Title}}</span><span class="row__meta">{{.Text}}</span></span>
<span class="pill pill--{{if eq .Status "ok"}}ok{{else if eq .Status "busy"}}warn pill--busy{{else if eq .Status "warn"}}warn{{else}}off{{end}}">{{if eq .Status "ok"}}{{t "Ok"}}{{else if eq .Status "busy"}}<span class="spinner" aria-hidden="true"></span>{{t "Carregando"}}{{else if eq .Status "warn"}}{{t "Atenção"}}{{else}}{{t "Problema"}}{{end}}</span>
</li>{{end}}
</ul>
</div></section>

{{if .Gaps}}
<section class="card">
<div class="card__head"><h2>{{t "Períodos sem nenhuma mensagem"}}</h2></div>
<div class="card__body">
<ul class="rows">
{{range .Gaps}}<li class="row"><span class="row__main"><span class="row__title">{{moment .From}} → {{moment .Until}}</span><span class="row__meta">{{tf "%s sem mensagem em nenhuma conversa" (hours .Hours)}}</span></span></li>{{end}}
</ul>
<p class="muted">{{if .ServerMode}}{{t "Costuma ser o servidor desligado ou sem internet. O que o WhatsApp ainda guardava na fila chega sozinho quando ele volta; o resto só volta pedindo o histórico ao celular."}}{{else}}{{t "Costuma ser o computador desligado ou dormindo. O que o WhatsApp ainda guardava na fila chega sozinho quando ele volta; o resto só volta pedindo o histórico ao celular."}}{{end}}</p>
</div></section>
{{end}}

{{template "foot" .}}{{end}}

{{define "instalacao"}}{{template "head" .}}
<header class="masthead"><a class="brand" href="/instalacao">{{template "brandmark"}}</a>
<div class="masthead__tools">{{template "signout" .}}{{template "settingslink" .}}</div></header>
<div class="wizard-shell"{{if eq .Step 2}} style="max-width:620px"{{end}}>
{{template "langpick" .}}
{{template "portbanner" .}}
{{template "othernumber" .}}
<ol class="wizard" aria-label="{{t "Etapas da instalação"}}" style="max-width:520px;margin-left:auto;margin-right:auto">
{{range .Steps}}<li class="wizard__step wizard__step--{{.State}}"{{if eq .State "now"}} aria-current="step"{{end}}>
<span class="wizard__n" aria-hidden="true">{{if eq .State "done"}}✓{{else}}{{.Number}}{{end}}</span><span class="wizard__label">{{t .Label}}</span></li>{{end}}
</ol>

{{if eq .Step 1}}
<section class="card" data-pairing>
<div class="card__head"><h2>{{t "Conecte o seu WhatsApp"}}</h2></div>
<div class="card__body">
<div data-pair-qr>
<ol class="guide">
<li>{{t "Abra o <strong>WhatsApp</strong> no celular."}}</li>
<li>{{t "Toque em <strong>Configurações</strong> (no Android, o menu <strong>⋮</strong>)."}}</li>
<li>{{t "Toque em <strong>Dispositivos conectados</strong>, depois em <strong>Conectar um dispositivo</strong>."}}</li>
<li>{{t "Aponte a câmera para o código abaixo."}}</li>
</ol>
<div class="qrframe"><img class="qrcode" data-qr alt="{{t "QR code para conectar o WhatsApp"}}" width="260" height="260" hidden><div class="qrframe__wait" data-qr-wait><span class="progressline"><span class="spinner" aria-hidden="true"></span>{{t "Gerando o código…"}}</span></div></div>
<p class="muted" style="text-align:center">{{t "O código se renova sozinho a cada poucos segundos."}}</p>
<div class="actions" style="justify-content:center"><button class="linkbtn" type="button" data-pair-phone-toggle>{{t "Prefiro digitar um código no celular"}}</button></div>
<div data-pair-phone hidden>
<label class="field" for="phone"><span class="field__label">{{t "Número deste WhatsApp"}}</span>
<span class="field__hint">{{t "Com DDI e DDD. O celular pede um código de 8 caracteres, que vai aparecer aqui."}}</span></label>
<input id="phone" type="text" inputmode="tel" autocomplete="tel" placeholder="{{t "+55 11 91234-5678"}}" data-pair-phone-input>
<div class="actions"><button class="btn" type="button" data-pair-phone-go>{{t "Gerar código"}}</button></div>
</div>
</div>
<div data-pair-code hidden>
<p class="muted" data-code-wait><span class="progressline"><span class="spinner" aria-hidden="true"></span>{{t "Pedindo o código ao WhatsApp…"}}</span></p>
<div data-code-ready hidden>
<ol class="guide">
<li>{{t "No celular, abra o WhatsApp e vá em <strong>Dispositivos conectados</strong>."}}</li>
<li>{{t "Toque em <strong>Conectar um dispositivo</strong> e depois em <strong>Conectar com número de telefone</strong>."}}</li>
<li>{{t "Digite o código abaixo."}}</li>
</ol>
<p class="paircode" data-code></p>
</div>
<div class="actions" style="justify-content:center"><button class="linkbtn" type="button" data-pair-back>{{t "Voltar para o QR code"}}</button></div>
</div>
<div data-pair-sync hidden>
<p class="lead"><span class="progressline"><span class="spinner" aria-hidden="true"></span><strong>{{t "Conectado!"}}</strong></span></p>
<p class="muted">{{t "Só um instante…"}}</p>
</div>
<div data-pair-error hidden>
<p class="alert" role="alert" data-error-text></p>
<div class="actions"><button class="btn" type="button" data-pair-retry>{{t "Tentar de novo"}}</button></div>
</div>
</div></section>
<p class="muted" style="text-align:center">{{if .ServerMode}}{{t "Tudo roda neste servidor: as mensagens ficam nele, e nada passa por servidor de terceiros."}}{{else}}{{t "Tudo roda neste computador: as mensagens ficam aqui, e nada passa por servidor de terceiros."}}{{end}}</p>
{{end}}

{{if eq .Step 2}}
<section class="overview" style="grid-template-columns:1fr">
<div class="overview__item overview__item--ok">
<span class="overview__icon" aria-hidden="true">&#10003;</span>
<div class="overview__body">
<p class="overview__title">{{with .Name}}{{tf "WhatsApp conectado: %s" .}}{{else}}{{t "WhatsApp conectado"}}{{end}}</p>
<p class="overview__detail"><strong class="overview__phone">{{.Phone}}</strong>{{t "Confira se é este o número que você queria conectar."}}</p>
{{if .Arriving}}<p class="busy" data-sync-note style="margin-top:6px"><span class="spinner" aria-hidden="true"></span><span>{{tf "O celular está mandando o seu histórico: <span data-sync-count>%s</span> mensagens até agora. Pode seguir enquanto isso." (count .ArrivingCount)}}</span></p>{{end}}
</div></div>
</section>
{{if .LiveCount}}
<section class="card card--accent">
<div class="card__head"><h2>{{t "Tudo pronto"}}</h2><span class="pill pill--ok">{{if eq .LiveCount 1}}{{t "1 ferramenta conectada"}}{{else}}{{tf "%d ferramentas conectadas" .LiveCount}}{{end}}</span></div>
<div class="card__body">
<p class="lead">{{if eq .LiveCount 1}}{{tf "%s já está usando o seu WhatsApp." (liveTools .Connections)}}{{else}}{{tf "%s já estão usando o seu WhatsApp." (liveTools .Connections)}}{{end}}</p>
<p class="muted">{{t "Para testar, mande isto no chat:"}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{t .Verification}}</code></pre></div>
{{template "autostartcheck" .}}
<form method="post" action="/instalacao/avancar"><input type="hidden" name="to" value="done">
<div class="actions" style="margin-top:14px"><button class="btn btn--block" type="submit">{{t "Ir para o painel"}}</button></div></form>
</div></section>
{{else}}
<section class="card" data-wait-client="true">
<div class="card__head"><h2>{{t "Conecte a sua ferramenta de IA"}}</h2></div>
<div class="card__body">
<p class="muted">{{t "Onde você vai usar o seu WhatsApp? Escolha e siga o passo a passo."}}</p>
{{template "toolpicks" .Tools}}
</div></section>
<form method="post" action="/instalacao/avancar"><input type="hidden" name="to" value="done">
<div class="wizard__escape"><button class="btn btn--quiet" type="submit">{{t "Pular por enquanto"}}</button></div></form>
{{end}}
{{end}}
</div>
{{template "foot" .}}{{end}}

{{define "funcoes"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "O que o MCP sabe fazer"}}</h1>
<p class="lead">{{tf "As %d funções que a sua ferramenta de IA pode usar no seu WhatsApp." .Count}}</p>
<div class="tools">
{{range .Tools}}
<article class="tool">
<div class="tool__head"><span class="tool__name">{{.Name}}</span></div>
<p class="tool__desc">{{.Description}}</p>
{{if .Arguments}}<ul class="tool__args">
{{range .Arguments}}<li class="tool__arg"><span class="tool__argname">{{.Name}}</span><span class="tool__type">{{.Type}}</span>{{if .Required}}<span class="tool__req">{{t "obrigatório"}}</span>{{end}}<span class="tool__argdesc">{{.Description}}{{if .Choices}} {{t "Valores:"}} {{range $i, $c := .Choices}}{{if $i}}, {{end}}{{$c}}{{end}}.{{end}}</span></li>{{end}}
</ul>{{else}}<p class="tool__args muted">{{t "Sem argumentos."}}</p>{{end}}
</article>
{{end}}
</div>
{{template "foot" .}}{{end}}

{{define "ajuda"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "Ajuda"}}</h1>
<p class="lead">{{t "Respostas para as dúvidas mais comuns e exemplos para começar."}}</p>

<section class="card" id="perguntas">
<div class="card__head"><h2 class="card__title">{{icon "help"}}{{t "Perguntas frequentes"}}</h2></div>
<div class="card__body">
<div class="faq">
<details class="faq__item"><summary>{{t "Funciona no Claude pelo navegador ou pelo celular?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Sim. Este servidor tem um endereço na internet, e as ferramentas de IA que rodam na nuvem, como o Claude no navegador e no celular, conseguem se conectar a ele. O passo a passo está em <a href='/conectar'>Conectar ferramenta de IA ao MCP</a>."}}{{else}}{{t "Não. O WhatsApp MCP fica neste computador, e só programas instalados nele conseguem usá-lo, como o Claude Desktop, o Claude Code, o Codex e o Grok Build. O Claude no navegador, o app do celular e o ChatGPT na web rodam na nuvem e não alcançam o seu computador."}}{{end}}</p></div></details>
<details class="faq__item"><summary>{{t "A IA pode mandar mensagens sem eu pedir?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{t "Não. Ler e procurar é seguro: mandar, reagir, editar ou apagar uma mensagem só acontece quando você pede."}}</p></div></details>
<details class="faq__item"><summary>{{if .ServerMode}}{{t "As minhas mensagens saem deste servidor?"}}{{else}}{{t "As minhas mensagens saem deste computador?"}}{{end}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{t "O WhatsApp MCP guarda as mensagens só aqui e não manda nada para servidores de terceiros. Quando você pede algo à sua ferramenta de IA, ela lê as mensagens de que precisa para responder, e o que ela faz com elas segue as regras de privacidade dela."}}</p></div></details>
<details class="faq__item"><summary>{{if .ServerMode}}{{t "O servidor precisa ficar ligado?"}}{{else}}{{t "O computador precisa ficar ligado?"}}{{end}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Sim, e com internet, para receber as mensagens. Se ele ficar fora do ar por pouco tempo, o WhatsApp entrega o que ficou pendente quando ele volta. Se ainda faltar alguma coisa, peça o histórico ao celular na aba <a href='/whatsapp'>WhatsApp</a>."}}{{else}}{{t "Sim, para receber as mensagens. Se ele ficar desligado ou dormindo por pouco tempo, o WhatsApp entrega o que ficou pendente quando ele volta. Se ainda faltar alguma coisa, peça o histórico ao celular na aba <a href='/whatsapp'>WhatsApp</a>."}}{{end}}</p></div></details>
<details class="faq__item"><summary>{{t "Como trazer mensagens mais antigas?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Na aba <a href='/whatsapp'>WhatsApp</a>, use \"Buscar mensagens mais antigas\", para uma conversa ou para todas as recentes. Cada pedido traz mais histórico do celular para este servidor, e ele fica disponível para a sua ferramenta de IA consultar. O celular precisa estar com internet."}}{{else}}{{t "Na aba <a href='/whatsapp'>WhatsApp</a>, use \"Buscar mensagens mais antigas\", para uma conversa ou para todas as recentes. Cada pedido traz mais histórico do celular para este computador, e ele fica disponível para a sua ferramenta de IA consultar. O celular precisa estar com internet."}}{{end}}</p></div></details>
<details class="faq__item"><summary>{{t "A IA consegue ouvir os meus áudios?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Sim, depois de instalar a <a href='/configuracoes#transcricao'>Transcrição de áudio</a> nas Configurações. Quando você pede, o áudio vira texto aqui mesmo, sem sair do servidor. Os nomes da conversa e das pessoas ajudam a acertar como eles se escrevem, e cada áudio é transcrito uma vez só."}}{{else}}{{t "Sim, depois de instalar a <a href='/configuracoes#transcricao'>Transcrição de áudio</a> nas Configurações. Quando você pede, o áudio vira texto aqui mesmo, sem sair do computador. Os nomes da conversa e das pessoas ajudam a acertar como eles se escrevem, e cada áudio é transcrito uma vez só."}}{{end}}</p></div></details>
<details class="faq__item"><summary>{{t "Posso conectar mais de uma ferramenta de IA?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Pode. Todas usam o mesmo WhatsApp deste servidor, e desconectar uma não mexe nas outras. Para adicionar outra, use <a href='/conectar'>Conectar ferramenta de IA ao MCP</a>."}}{{else}}{{t "Pode. Todas usam o mesmo WhatsApp deste computador, e desconectar uma não mexe nas outras. Para adicionar outra, use <a href='/conectar'>Conectar ferramenta de IA ao MCP</a>."}}{{end}}</p></div></details>
<details class="faq__item"><summary>{{t "A minha ferramenta não aparece conectada. E agora?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{t "Feche a ferramenta e abra de novo, ou comece uma conversa nova: ela só carrega o WhatsApp ao iniciar. Se continuar assim, refaça o passo a passo em <a href='/conectar'>Conectar ferramenta de IA ao MCP</a> e confira a aba <a href='/status'>Status</a>."}}</p></div></details>
<details class="faq__item"><summary>{{t "O que a IA consegue fazer no meu WhatsApp?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{t "Ler, procurar e resumir conversas, transcrever áudios, mandar mensagens, fotos, enquetes e localização, reagir, editar e apagar mensagens e organizar conversas. A lista completa está em <a href='/funcoes'>Funções</a>."}}</p></div></details>
<details class="faq__item"><summary>{{if .ServerMode}}{{t "Como desconectar este servidor do WhatsApp?"}}{{else}}{{t "Como desconectar este computador do WhatsApp?"}}{{end}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Na aba <a href='/whatsapp'>WhatsApp</a>, em Zona de risco. O servidor sai dos dispositivos conectados do seu celular, e as mensagens já guardadas continuam nele."}}{{else}}{{t "Na aba <a href='/whatsapp'>WhatsApp</a>, em Zona de risco. O computador sai dos dispositivos conectados do seu celular, e as mensagens já guardadas continuam aqui."}}{{end}}</p></div></details>
{{if .App}}<details class="faq__item"><summary>{{t "Onde ficam os meus dados?"}}{{icon "chevron"}}</summary>
<div class="faq__answer"><p>{{if .ServerMode}}{{t "Numa pasta deste servidor, que aparece em <a href='/configuracoes#dados'>Configurações › Dados</a>. Lá também dá para abrir a pasta ou apagar tudo."}}{{else}}{{t "Numa pasta deste computador, que aparece em <a href='/configuracoes#dados'>Configurações › Dados</a>. Lá também dá para abrir a pasta ou apagar tudo."}}{{end}}</p></div></details>{{end}}
</div>
</div></section>

<section class="card" id="como-usar">
<div class="card__head"><h2 class="card__title">{{icon "chat"}}{{t "Como usar"}}</h2></div>
<div class="card__body stack">
<p class="muted">{{t "Escreva isso no chat da sua ferramenta de IA. Ler e procurar é seguro: mandar mensagem só acontece quando você pede."}}</p>
<ul class="prompts">
{{range .Prompts}}<li class="prompt"><div class="snippet"><pre data-copy><code>{{t .}}</code></pre></div></li>{{end}}
</ul>
<div class="note"><p style="margin:0">{{t "Quer ir além? As <a href='/receitas'>Receitas</a> trazem pedidos prontos para agendar mensagens, vigiar assuntos, resumir grupos e mais."}}</p></div>
</div></section>

<section class="card" id="transcrever">
<div class="card__head"><h2 class="card__title">{{icon "mic"}}{{t "Transcrever áudios"}}</h2></div>
<div class="card__body stack">
<p class="muted" style="margin:0" data-ajuda-asr>{{.ASR.Line}}</p>
<div class="actions"><a class="btn btn--quiet btn--small" href="{{.ASR.Href}}">{{.ASR.Action}}</a></div>
<h3 class="card__sub">{{t "Como pedir"}}</h3>
<p class="muted" style="margin:0">{{t "Peça algo como a mensagem abaixo. Os áudios já transcritos vêm junto das mensagens; os outros ela transcreve na hora, confere com a conversa e guarda a versão corrigida."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Exemplo"}}</span></div>
<pre class="plain" data-copy><code>{{t "Transcreva os áudios que recebi hoje no WhatsApp."}}</code></pre></div>
<p class="muted" style="margin:0">{{t "Cada áudio é transcrito uma vez: pedir de novo devolve o texto guardado."}}</p>
</div></section>
<section class="card" id="novidades">
<div class="card__head"><h2 class="card__title">{{icon "bell"}}{{t "Novidades"}}</h2></div>
<div class="card__body stack">
<p class="muted" style="margin:0">{{t "Cada versão nova traz correções e melhorias. As notas de cada uma contam o que mudou."}}</p>
<div class="actions"><a class="btn btn--ghost btn--small" href="{{changelogURL}}" target="_blank" rel="noopener noreferrer" data-changelog>{{t "Ver o que mudou em cada versão"}}</a></div>
</div></section>
{{template "foot" .}}{{end}}

{{define "receitas"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "Receitas"}}</h1>
<p class="lead">{{t "O WhatsApp MCP só responde pelo WhatsApp quando perguntado: esperar a hora, vigiar um termo e montar o relatório são trabalho da sua ferramenta de IA, escrito como instrução. Cada receita é um texto para colar."}}</p>
<div class="recipes">
{{range .Recipes}}
<article class="recipe">
<div class="recipe__head">
<h2 class="recipe__title">{{.Title}}</h2>
<p class="recipe__summary">{{.Summary}}</p>
</div>
<div class="recipe__meta">
{{range .Uses}}<span class="recipe__tool">{{.}}</span>{{end}}
{{with .Schedule}}<span class="recipe__tool recipe__tool--when">⏱ {{.}}</span>{{end}}
</div>
<div class="recipe__prompt">
<div class="snippet"><div class="snippet__head"><span class="snippet__title">Prompt</span></div>
<pre data-copy><code>{{.Prompt}}</code></pre></div>
</div>
{{with .Caveat}}<p class="recipe__caveat"><strong>{{t "Atenção:"}}</strong> {{.}}</p>{{end}}
</article>
{{end}}
</div>
{{template "foot" .}}{{end}}

{{define "logs-period"}}<div class="stack" role="group" aria-labelledby="logs-periodo" aria-describedby="logs-periodo-dica">
<p class="field"><span class="field__label" id="logs-periodo">{{t "Período"}}</span><span class="field__hint" id="logs-periodo-dica">{{t "Escolha um período que inclua quando o problema aconteceu."}}</span></p>
<label class="check"><input type="radio" name="horas" value="24"><span>{{t "Últimas 24 horas"}}</span></label>
<label class="check"><input type="radio" name="horas" value="72" checked><span>{{t "Últimos 3 dias"}}</span></label>
<label class="check"><input type="radio" name="horas" value="168"><span>{{t "Últimos 7 dias"}}</span></label>
</div>
<p class="muted">{{t "O arquivo não leva o texto das mensagens, nomes nem números. É um texto que você pode abrir e ler antes de mandar."}} <span class="tip" tabindex="0" aria-describedby="tip-logs-dialog"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-logs-dialog">{{t "Números, contatos, grupos e links viram códigos, sempre o mesmo para o mesmo contato. O arquivo é um texto que você pode abrir e ler antes de mandar. Ficam guardados os últimos 7 dias."}}</span></span></p>{{end}}

{{define "configuracoes"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "Configurações"}}</h1>
<p class="lead">{{if .ServerMode}}{{t "Como o WhatsApp MCP roda neste servidor."}}{{else}}{{t "Como o WhatsApp MCP roda neste computador."}}{{end}}</p>
{{with .OK}}<p class="alert alert--ok" role="status">{{.}}</p>{{end}}

{{if and .App .PortChanged}}
<section class="card card--accent">
<div class="card__head"><h2 class="card__title">{{icon "bell"}}{{t "Avise as suas ferramentas de IA"}}</h2></div>
<div class="card__body stack">
<ul class="rows">
<li class="row"><span class="row__main"><span class="row__title">{{t "Claude Desktop e Cowork"}}</span><span class="row__meta">{{t "Nada a fazer: ele encontra a porta nova sozinho. Uma conversa já aberta reconecta no próximo uso."}}</span></span><span class="pill pill--ok">{{t "Automático"}}</span></li>
<li class="row"><span class="row__main"><span class="row__title">Claude Code</span><span class="row__meta">{{if .Setup.Code.Configured}}{{t "Já usa o endereço novo."}}{{else if .Setup.Code.Found}}{{t "Ele guarda o endereço com a porta: atualize com um clique."}}{{else}}{{t "O comando claude não foi encontrado neste computador."}}{{end}}</span></span>
{{if and .Setup.Code.Found (not .Setup.Code.Configured)}}<button class="btn btn--small" type="button" data-add-client="claude-code">{{t "Atualizar o Claude Code agora"}}</button>{{end}}</li>
{{if or .Setup.Codex.Configured .Setup.Codex.Stale}}<li class="row"><span class="row__main"><span class="row__title">Codex</span><span class="row__meta">{{if .Setup.Codex.Configured}}{{t "Já usa o endereço novo."}}{{else}}{{t "Ele guarda o endereço com a porta: atualize com um clique."}}{{end}}</span></span>
{{if not .Setup.Codex.Configured}}<button class="btn btn--small" type="button" data-add-client="codex">{{t "Atualizar o Codex agora"}}</button>{{end}}</li>{{end}}
</ul>
<p class="busy" data-client-note="claude-code" role="status" hidden></p>
<p class="busy" data-client-note="codex" role="status" hidden></p>
{{if or .Setup.Cursor.Configured .Setup.Cursor.Stale}}<ul class="rows" style="margin-top:12px"><li class="row"><span class="row__main"><span class="row__title">{{t "Grok Build"}}</span><span class="row__meta">{{if .Setup.Cursor.Configured}}{{t "Já usa o endereço novo."}}{{else}}{{t "Ele guarda o endereço com a porta: atualize com um clique."}}{{end}}</span></span>
{{if not .Setup.Cursor.Configured}}<button class="btn btn--small" type="button" data-add-client="cursor">{{t "Atualizar o Grok Build agora"}}</button>{{end}}</li></ul>
<p class="busy" data-client-note="cursor" role="status" hidden></p>{{end}}
{{if or .Setup.Antigravity.Configured .Setup.Antigravity.Stale}}<ul class="rows" style="margin-top:12px"><li class="row"><span class="row__main"><span class="row__title">{{t "Antigravity"}}</span><span class="row__meta">{{if .Setup.Antigravity.Configured}}{{t "Já usa o endereço novo."}}{{else}}{{t "Ele guarda o endereço com a porta: atualize com um clique."}}{{end}}</span></span>
{{if not .Setup.Antigravity.Configured}}<button class="btn btn--small" type="button" data-add-client="antigravity">{{t "Atualizar o Antigravity agora"}}</button>{{end}}</li></ul>
<p class="busy" data-client-note="antigravity" role="status" hidden></p>{{end}}
<p class="muted">{{t "Outras ferramentas (Windsurf e outras) guardam o endereço antigo e precisam ser configuradas de novo. Mande isto no chat delas:"}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{.Setup.AgentPrompt}}</code></pre></div>
</div></section>
{{end}}

{{if .App}}
<section class="card" id="porta">
<div class="card__head"><h2 class="card__title">{{icon "port"}}{{t "Porta do MCP"}}</h2></div>
<div class="card__body stack">
<p class="muted">{{t "As ferramentas de IA falam com o WhatsApp MCP por este endereço, que só responde a programas instalados e rodando neste computador. Troque a porta se outro programa já usa esta, ou se você quiser uma porta específica."}}</p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço"}}</span></div><pre data-copy><code>{{.Setup.Endpoint}}</code></pre></div>
{{if .Settings.PortLocked}}<p class="note">{{t "A porta foi definida na instalação e não pode ser trocada por aqui."}} <span class="tip" tabindex="0" aria-describedby="tip-porta-env"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-porta-env">{{t "Pela variável de ambiente <code>WHATSAPP_MCP_PORT</code>. Para trocar, mude-a e abra o WhatsApp MCP de novo."}}</span></span></p>
{{else}}<div class="actions"><a class="btn btn--ghost btn--small" href="#porta-dialog">{{t "Trocar a porta"}}</a></div>{{end}}
</div></section>

{{if not .Settings.PortLocked}}<div class="overlay" id="porta-dialog" role="dialog" aria-modal="true" aria-labelledby="porta-dialog-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="porta-dialog-titulo">{{t "Trocar a porta"}}</h2><a class="dialog__close" href="#porta" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<form class="stack" method="post" action="/configuracoes/porta" data-busy="{{t "Trocando…"}}">
{{if eq .ErrorIn "porta-dialog"}}<p class="alert" role="alert">{{.DialogError}}</p>{{end}}
<div><label class="field" for="port"><span class="field__label">{{t "Porta"}}</span><span class="field__hint">{{t "Um número de 1024 a 65535. Trocar a porta desconecta as ferramentas de IA do MCP."}} <span class="tip" tabindex="0" aria-describedby="tip-porta"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-porta">{{t "O WhatsApp continua conectado. As ferramentas de IA ligadas por MCP, como Claude, Codex e outras, perdem a conexão e precisam do endereço novo. Depois de salvar, o app mostra como atualizar cada uma."}}</span></span></span></label>
<input id="port" class="input--short" type="number" name="port" min="1024" max="65535" value="{{.Port}}" required></div>
<div class="dialog__actions"><span class="actions actions--end"><a class="btn btn--quiet" href="#porta">{{t "Cancelar"}}</a><button class="btn" type="submit">{{t "Salvar"}}</button></span></div>
</form>
</div></div></div>{{end}}

<section class="card" id="ao-ligar">
<div class="card__head"><h2 class="card__title">{{icon "power"}}{{t "Ao ligar e ao fechar"}}</h2></div>
<div class="card__body stack">
<label class="check"><input type="checkbox" data-setting="autostart"{{if .Settings.Autostart}} checked{{end}}><span><strong>{{t "Abrir o WhatsApp MCP quando o computador ligar"}}</strong><span class="check__hint">{{tf "Ele abre só na %s, sem janela, e as ferramentas de IA já encontram o WhatsApp." tray}}</span></span></label>
{{if .Settings.CanHide}}<label class="check"><input type="checkbox" data-setting="close_to_tray"{{if .Settings.CloseToTray}} checked{{end}}><span><strong>{{tf "Fechar a janela mantém o app na %s" tray}}</strong><span class="check__hint">{{if mac}}{{t "Vale também para o ⌘Q."}} {{end}}{{t "Desmarcado, fechar a janela encerra o WhatsApp MCP, e as ferramentas de IA perdem o acesso até ele ser aberto de novo."}}</span></span></label>
{{else}}<p class="muted">{{t "Este sistema não mostra ícones na bandeja (no GNOME, isso pede a extensão AppIndicator). Por isso, fechar a janela só a minimiza."}}</p>{{end}}
<p class="busy" data-setting-note role="status" hidden></p>
<div class="actions"><a class="btn btn--danger btn--small" href="#encerrar-app">{{t "Encerrar o WhatsApp MCP"}}</a></div>
<p class="muted">{{t "Desliga o app de vez, até você abrir de novo."}}</p>
</div></section>

<div class="overlay" id="encerrar-app" role="dialog" aria-modal="true" aria-labelledby="encerrar-app-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="encerrar-app-titulo">{{t "Encerrar o WhatsApp MCP?"}}</h2><a class="dialog__close" href="#ao-ligar" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<p>{{t "O MCP é desligado: as ferramentas de IA perdem o acesso ao WhatsApp, e este computador para de receber mensagens enquanto o app estiver fechado."}}</p>
<p class="muted">{{t "Para voltar, abra o WhatsApp MCP de novo."}}</p>
<form method="post" action="/configuracoes/encerrar" data-busy="{{t "Encerrando…"}}"><div class="actions actions--end"><a class="btn btn--quiet" href="#ao-ligar">{{t "Cancelar"}}</a><button class="btn btn--danger" type="submit">{{t "Encerrar"}}</button></div></form>
</div></div></div>

{{end}}

{{/* Who may use the WhatsApp on this computer: "Pedir permissão para novas
ferramentas", off by default. Turning it on with tools still without a key
of their own goes through a dialog that lists them first. Not on a server,
whose agents always sign in. */}}
{{if .Access.Available}}
<section class="card" id="acesso">
<div class="card__head"><h2 class="card__title">{{icon "shield"}}{{t "Acesso das ferramentas"}}</h2></div>
<div class="card__body stack">
<div class="setting-line"><span class="setting-line__text"><strong>{{t "Pedir permissão para novas ferramentas"}}</strong> <span class="tip" tabindex="0" aria-describedby="tip-pedir-permissao"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-pedir-permissao">{{t "Vale para as ferramentas que fazem login, como o Claude Code e o Codex: elas abrem uma página deste computador, no navegador, para você permitir e escolher o que podem fazer. O Claude Desktop e as que não fazem login precisam de uma chave própria, que o painel dá em Suas conexões. Tudo acontece neste computador, sem passar pela internet."}}</span></span></span>
{{if .Access.On}}<form method="post" action="/configuracoes/acesso"><button class="switch" type="submit" role="switch" aria-checked="true" aria-label="{{t "Pedir permissão para novas ferramentas"}}"><span class="switch__track" aria-hidden="true"></span><span class="switch__label" aria-hidden="true"><span class="switch__on">{{t "Ligado"}}</span><span class="switch__off">{{t "Desligado"}}</span></span></button></form>
{{else if .Access.Bare}}<a class="switch" href="#acesso-dialog" role="switch" aria-checked="false" aria-label="{{t "Pedir permissão para novas ferramentas"}}"><span class="switch__track" aria-hidden="true"></span><span class="switch__label" aria-hidden="true"><span class="switch__on">{{t "Ligado"}}</span><span class="switch__off">{{t "Desligado"}}</span></span></a>
{{else}}<form method="post" action="/configuracoes/acesso"><input type="hidden" name="on" value="1"><button class="switch" type="submit" role="switch" aria-checked="false" aria-label="{{t "Pedir permissão para novas ferramentas"}}"><span class="switch__track" aria-hidden="true"></span><span class="switch__label" aria-hidden="true"><span class="switch__on">{{t "Ligado"}}</span><span class="switch__off">{{t "Desligado"}}</span></span></button></form>{{end}}</div>
<p class="muted">{{if .Access.On}}{{t "Uma ferramenta nova só usa o seu WhatsApp depois que você permitir. As que já têm chave própria continuam funcionando."}}{{if .Access.Token}} {{t "As ferramentas que usam o token deste computador continuam entrando."}}{{end}}{{else}}{{t "Desligado, qualquer ferramenta de IA deste computador que se conectar usa o seu WhatsApp com acesso completo, como sempre."}}{{end}}</p>
</div></section>

{{if and (not .Access.On) .Access.Bare}}<div class="overlay" id="acesso-dialog" role="dialog" aria-modal="true" aria-labelledby="acesso-dialog-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="acesso-dialog-titulo">{{t "Antes de ligar"}}</h2><a class="dialog__close" href="#acesso" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body stack">
{{if eq .ErrorIn "acesso-dialog"}}<p class="alert" role="alert">{{.DialogError}}</p>{{end}}
<p class="muted" style="margin:0">{{t "Estas ferramentas usam o WhatsApp sem uma chave própria. Com a opção ligada, as que fazem login vão pedir permissão; as outras param até ganhar uma chave. Dê uma chave a cada uma que você quer manter funcionando."}}</p>
<ul class="rows">
{{range .Access.Bare}}<li class="row">{{if .Mark}}<span class="tool-mark tool-mark--logo tool-mark--{{.Mark}}" aria-hidden="true">{{toolmark .Mark}}</span>{{else}}<span class="tool-mark" aria-hidden="true">{{initial .Tool}}</span>{{end}}
<span class="row__main"><span class="row__title">{{.Tool}}</span></span>
<form class="row__action" method="post" action="/conexoes/chave-propria" data-busy="{{t "Configurando…"}}"><input type="hidden" name="client" value="{{.ID}}"><input type="hidden" name="access" value="full"><input type="hidden" name="back" value="/configuracoes"><button class="btn btn--ghost btn--small" type="submit">{{t "Dar uma chave"}}</button></form></li>{{end}}
</ul>
<form method="post" action="/configuracoes/acesso"><input type="hidden" name="on" value="1">
<div class="dialog__actions"><span class="actions actions--end"><a class="btn btn--quiet" href="#acesso">{{t "Cancelar"}}</a><button class="btn" type="submit">{{t "Ligar"}}</button></span></div></form>
</div></div></div>{{end}}
{{end}}

<section class="card" id="webhooks" data-webhooks>
<div class="card__head"><h2 class="card__title">{{icon "code"}}Webhooks</h2><a class="btn btn--ghost btn--small" href="/webhooks/documentacao">{{icon "book"}}{{t "Documentação"}}</a></div>
<div class="card__body stack">
<p class="muted" data-webhooks-intro hidden>{{t "Avisam um programa seu a cada mensagem nova que chega, para ele agir sozinho: responder, registrar numa planilha, avisar em outro lugar. São para quem usa scripts ou automações."}} <span class="tip" tabindex="0" aria-describedby="tip-webhooks"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-webhooks">{{t "A cada mensagem, o WhatsApp MCP faz um POST com JSON no endereço, assinado com a chave do webhook. Se o endereço não responder com sucesso, ele tenta de novo até 10 vezes em menos de um minuto; depois disso o webhook é desligado e os avisos que esperavam são descartados. O formato de cada aviso está em Documentação, no alto deste card."}}</span></span></p>
<p class="note" data-webhooks-unavailable hidden>{{t "A parte que conecta ao WhatsApp está desatualizada e não avisa mensagens novas. Atualize o WhatsApp MCP para os webhooks funcionarem."}}</p>
<p class="busy" data-webhooks-loading role="status"><span class="spinner" aria-hidden="true"></span>{{t "Carregando…"}}</p>
<ul class="rows" data-webhooks-list hidden></ul>
<template data-webhook-test-icon>{{icon "send"}}</template>
<div class="empty" data-webhooks-empty hidden><p class="empty__title">{{t "Nenhum webhook configurado"}}</p><p class="muted" style="margin:6px 0 12px">{{t "Avisam um programa seu a cada mensagem nova, para quem usa scripts ou automações."}}</p><button class="btn btn--ghost btn--small" type="button" data-webhook-start>{{t "Configurar o primeiro webhook"}}</button></div>
<div class="secret" data-webhook-secret hidden>
<p class="secret__title">{{t "Webhook adicionado"}}</p>
<ol class="secret__steps">
<li class="secret__step"><span class="step__n" aria-hidden="true">1</span><div class="secret__step-body">
<p class="step__title">{{t "Guarde a chave"}}</p>
<p class="muted">{{t "Ela não aparece de novo. Com ela, o seu programa confere que cada aviso veio mesmo do WhatsApp MCP."}}</p>
<code class="secret__value" data-webhook-secret-value></code>
<div class="actions"><button class="btn btn--ghost btn--small" type="button" data-webhook-secret-copy>{{t "Copiar a chave"}}</button></div>
</div></li>
<li class="secret__step"><span class="step__n" aria-hidden="true">2</span><div class="secret__step-body">
<p class="step__title">{{t "Veja a documentação"}}</p>
<p class="muted">{{t "Ela mostra como cada aviso chega ao seu programa."}}</p>
<div class="actions"><a class="btn btn--ghost btn--small" href="/webhooks/documentacao" target="_blank" rel="noopener" data-webhook-secret-docs>{{icon "book"}}{{t "Ver a documentação"}}</a></div>
</div></li>
</ol>
<div class="actions"><button class="btn btn--small" type="button" data-webhook-secret-close>{{t "Finalizar"}}</button></div>
</div>
<div class="actions" data-webhooks-add hidden><button class="btn btn--small" type="button" data-webhook-add>{{t "Adicionar webhook"}}</button></div>
</div></section>

<div class="overlay" id="webhook-dialog" role="dialog" aria-modal="true" aria-labelledby="webhook-dialog-titulo" data-webhook-dialog>
<div class="dialog">
<div class="dialog__head"><h2 id="webhook-dialog-titulo" data-webhook-dialog-title>{{t "Adicionar webhook"}}</h2><a class="dialog__close" href="#webhooks" aria-label="{{t "Fechar"}}" data-webhook-close>&times;</a></div>
<div class="dialog__body">
<form class="stack" data-webhook-form>
<div><label class="field" for="webhook-url"><span class="field__label">{{t "Endereço"}}</span><span class="field__hint">{{t "O endereço do seu programa, começando com http:// ou https://."}}</span></label>
<input id="webhook-url" type="text" inputmode="url" autocomplete="off" spellcheck="false" placeholder="http://127.0.0.1:8080/whatsapp" required data-webhook-url></div>
<div class="stack" role="group" aria-labelledby="webhook-eventos" aria-describedby="webhook-eventos-dica">
<p class="field"><span class="field__label" id="webhook-eventos">{{t "Eventos"}}</span><span class="field__hint" id="webhook-eventos-dica">{{t "Avisar quando"}}</span></p>
<label class="check"><input type="checkbox" value="message" checked data-webhook-event><span>{{t "Chegar uma mensagem"}}</span></label>
<label class="check"><input type="checkbox" value="reaction" data-webhook-event><span>{{t "Alguém reagir a uma mensagem"}}</span></label>
<label class="check"><input type="checkbox" value="receipt" data-webhook-event><span>{{t "Uma mensagem sua for entregue, lida ou ouvida"}}</span></label>
<label class="check"><input type="checkbox" value="poll_vote" data-webhook-event><span>{{t "Alguém votar numa enquete"}}<span class="check__hint">{{t "Também quando trocar ou tirar o voto. Chega com o placar completo."}}</span></span></label>
<label class="check"><input type="checkbox" value="online" data-webhook-event><span>{{if .ServerMode}}{{t "O WhatsApp voltar a ficar on-line neste servidor"}}<span class="check__hint">{{t "Quando o servidor reinicia, ou quando a internet volta depois de alguns minutos. Bom para uma tarefa que lê o que chegou enquanto ele estava fora."}}</span>{{else}}{{t "O WhatsApp voltar a ficar on-line neste computador"}}<span class="check__hint">{{t "Ao ligar ou acordar o computador, ou quando a internet volta depois de alguns minutos. Bom para uma tarefa que lê o que chegou enquanto ele estava fora."}}</span>{{end}}</span></label>
</div>
<label class="check"><input type="checkbox" data-webhook-own><span>{{t "Incluir as mensagens que você manda"}}<span class="check__hint">{{t "Do celular ou pela sua ferramenta de IA."}}</span></span></label>
<p class="alert" role="alert" data-webhook-error hidden></p>
<div class="dialog__actions" data-webhook-actions><button class="btn btn--danger" type="button" data-webhook-delete hidden>{{icon "trash"}}{{t "Apagar webhook"}}</button><span class="actions actions--end"><a class="btn btn--quiet" href="#webhooks" data-webhook-close>{{t "Cancelar"}}</a><button class="btn" type="submit" data-webhook-submit>{{t "Adicionar webhook"}}</button></span></div>
<div class="confirm" role="group" aria-labelledby="webhook-apagar-titulo" data-webhook-delete-confirm hidden>
<p class="confirm__title" id="webhook-apagar-titulo">{{t "Apagar este webhook?"}}</p>
<p class="confirm__text">{{t "O endereço deixa de receber os avisos, e isso não se desfaz."}}</p>
<span class="actions actions--end"><button class="btn btn--quiet" type="button" data-webhook-delete-cancel>{{t "Não apagar"}}</button><button class="btn btn--danger" type="button" data-webhook-delete-yes>{{icon "trash"}}{{t "Apagar mesmo"}}</button></span>
</div>
</form>
</div></div></div>

{{/* Audio transcription: whether it works and where. Every state's parts are
on the page, and settings.js shows the right ones after the mode is saved or
the install ends, without a reload: the main action is the ghost button, the
other one quiet. */}}
{{$offsite := .ASR.Offsite}}{{$here := not $offsite}}
<section class="card" id="transcricao" data-asr data-asr-mode="{{.ASR.Mode}}"{{if .ServerMode}} data-asr-server{{end}}{{if .Local.Supported}} data-asr-supported{{end}}{{if .Local.Ready}} data-asr-local-ready{{end}}{{if .Local.Unavailable}} data-asr-unavailable{{end}}>
<div class="card__head"><h2 class="card__title">{{icon "mic"}}{{t "Transcrição de áudio"}}</h2><span class="pill pill--ok" data-asr-pill="on"{{if not (or .Local.Ready $offsite)}} hidden{{end}}>{{t "Ativa"}}</span><span class="pill pill--off" data-asr-pill="missing"{{if or .Local.Ready $offsite (not .Local.Supported) .Local.Unavailable}} hidden{{end}}>{{t "Não instalada"}}</span><span class="pill pill--off" data-asr-pill="unavailable"{{if or .Local.Ready $offsite (and .Local.Supported (not .Local.Unavailable))}} hidden{{end}}>{{t "Indisponível"}}</span></div>
<div class="card__body stack">
{{if .Local.Supported}}
<p class="muted" data-asr-ready{{if or (not .Local.Ready) $offsite}} hidden{{end}}>{{if .ServerMode}}{{t "Os áudios viram texto neste servidor, sem sair dele, só quando você pede."}}{{else}}{{t "Os áudios viram texto neste computador, sem sair dele, só quando você pede."}}{{end}} <span class="tip" tabindex="0" aria-describedby="tip-asr-ready"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-ready">{{tf "Quem transcreve é o Whisper, um programa de reconhecimento de fala, rodando %s." (accel .Local.Accel)}}</span></span></p>
{{/* Installed, but the engine does not start here (before sidecars-2, a
Windows without the Visual C++ runtime). Installing again fetches the programs
anew, so the install button stays, without the line about the download. */}}
<p class="muted" data-asr-unavailable-note{{if or (not .Local.Unavailable) $offsite}} hidden{{end}}>{{t "O programa de transcrição não abriu neste computador. Clique em Instalar a transcrição local para baixá-lo de novo."}} <span class="tip" tabindex="0" aria-describedby="tip-asr-unavailable"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-unavailable">{{t "O app testa o programa depois de instalar, e aqui ele não abriu. Se continuar assim depois de instalar de novo, escolha em Trocar onde transcrever um servidor compatível com a OpenAI ou a OpenAI, ou peça à sua ferramenta de IA que transcreva os áudios do jeito dela."}}</span></span></p>
<div class="stack" data-asr-missing{{if .Local.Ready}} hidden{{end}}>
<p class="muted" data-asr-missing-text{{if .Local.Unavailable}} hidden{{end}}>{{if .ServerMode}}{{t "Este servidor consegue transcrever os áudios sem que eles saiam dele. A instalação baixa cerca de 600 MB, uma vez só."}}{{else}}{{t "Este computador consegue transcrever os áudios sem que eles saiam daqui. A instalação baixa cerca de 600 MB, uma vez só."}}{{end}}</p>
<div class="actions"><button class="btn {{if $offsite}}btn--quiet{{else}}btn--ghost{{end}} btn--small" type="button" data-asr-install{{if eq .Local.Install.State "running"}} disabled{{end}}>{{t "Instalar a transcrição local"}}</button></div>
<p class="busy" data-asr-progress role="status"{{if ne .Local.Install.State "running"}} hidden{{end}}><span class="spinner" aria-hidden="true"></span><span data-asr-step>{{.Local.Install.Step}}</span></p>
<p class="alert" role="alert" data-asr-install-error{{if or (ne .Local.Install.State "error") .Local.Unavailable}} hidden{{end}}>{{t "A instalação não terminou. Confira a internet e clique em Instalar a transcrição local de novo."}}</p>
</div>
{{else}}
<p class="muted">{{t "A transcrição ainda não está disponível para este sistema."}}</p>
{{end}}
{{if and .Local.Supported (eq .Local.Accel "cpu")}}<p class="note" data-asr-cpu{{if or $offsite .Local.Unavailable}} hidden{{end}}>{{t "Sem uma placa de vídeo que o Whisper aproveite, ele roda no processador: cada áudio leva mais ou menos o próprio tempo para ser transcrito."}}</p>{{end}}
<details class="disclose" data-asr-howto{{if not (or (and .Local.Supported (not .Local.Unavailable)) $offsite)}} hidden{{end}}><summary><span style="display:inline-flex;align-items:center;gap:6px">{{icon "help"}}{{t "Como usar"}}</span></summary>
<div class="stack">
<p class="muted" style="margin:0">{{t "Peça à sua ferramenta de IA algo como:"}}</p>
<div class="snippet"><pre class="plain" data-copy><code>{{t "Transcreva os áudios que recebi hoje no WhatsApp."}}</code></pre></div>
<p class="muted" style="margin:0">{{t "Cada áudio é transcrito uma vez: pedir de novo devolve o texto guardado. Mais detalhes na <a href='/ajuda#transcrever'>Ajuda</a>."}}</p>
</div></details>
<div class="stack" data-asr-remote{{if $offsite}} data-asr-remote-on{{end}}>
<h3 class="card__sub">{{t "Onde transcrever"}} <span class="tip" tabindex="0" aria-describedby="tip-asr-remote"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-remote">{{t "Serve qualquer servidor que fale a API de transcrição da OpenAI, em qualquer endereço: um serviço na internet, um servidor seu ou um computador com placa de vídeo, que transcreve em segundos o que um processador comum leva minutos. Um exemplo: um Mac com chip Apple rodando <code>whatsapp-mcp transcription serve</code>, que mostra o endereço e guarda a chave para colar aqui. Se o servidor ou a OpenAI não responder, o áudio é transcrito aqui mesmo, quando a transcrição está instalada."}}</span></span></h3>
<p class="muted" style="margin:0" data-asr-remote-state>{{if eq .ASR.Mode "openai"}}{{t "Os áudios vão para a OpenAI."}}{{else if $offsite}}{{tf "Os áudios vão para %s." .ASR.URL}}{{else if .Local.Unavailable}}{{t "Os áudios ainda não podem ser transcritos."}}{{else if .ServerMode}}{{t "Os áudios são transcritos neste servidor."}}{{else}}{{t "Os áudios são transcritos neste computador."}}{{end}}</p>
{{if .ASR.FromEnv}}<p class="note">{{t "A transcrição foi definida na instalação e não pode ser trocada por aqui."}} <span class="tip" tabindex="0" aria-describedby="tip-asr-env"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-env">{{t "Pelas variáveis de ambiente <code>WHATSAPP_MCP_TRANSCRIPTION_MODE</code> e <code>WHATSAPP_MCP_TRANSCRIPTION_URL</code>, no arquivo .env da instalação ou no serviço. Para trocar, mude-as lá e reinicie o WhatsApp MCP."}}</span></span></p>
{{else}}<div class="actions"><a class="btn {{if and .Local.Supported (not .Local.Ready) $here}}btn--quiet{{else}}btn--ghost{{end}} btn--small" href="#asr-dialog" data-asr-open>{{t "Trocar onde transcrever"}}</a></div>{{end}}
</div>
{{/* The conversation context: what goes with each voice note to wherever it
is transcribed. Its line is a notice when that text leaves the computer;
settings.js rewrites it when the place changes. */}}
<div class="stack" data-asr-context{{if not $offsite}} hidden{{end}}>
<h3 class="card__sub">{{t "Contexto da conversa"}} <span class="tip" tabindex="0" aria-describedby="tip-asr-context"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-context">{{t "Junto com o áudio pode ir um pouco da conversa: os nomes das pessoas e o assunto ajudam a escrever certo nomes e palavras incomuns. Esse texto vai junto com o áudio para o servidor de transcrição ou para a OpenAI. Mensagens recentes em outra língua podem fazer o áudio sair traduzido. Em Mudar o contexto, você vê o que vai em cada opção."}}</span></span></h3>
<p class="{{if .ASR.Ctx.Leaves}}note{{else}}muted{{end}}" style="margin:0" data-asr-context-line>{{.ASR.Ctx.Line}}</p>
{{if .ASR.Ctx.FromEnv}}<p class="note">{{t "O contexto da conversa foi definido na instalação e não pode ser trocado por aqui."}} <span class="tip" tabindex="0" aria-describedby="tip-asr-context-env"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-context-env">{{t "Pela variável de ambiente <code>WHATSAPP_MCP_TRANSCRIPTION_CONTEXT</code> (none, names ou messages), no arquivo .env da instalação ou no serviço. Para trocar, mude-a lá e reinicie o WhatsApp MCP."}}</span></span></p>
{{else}}<div class="actions"><a class="btn btn--quiet btn--small" href="#asr-contexto-dialog">{{t "Mudar o contexto"}}</a></div>{{end}}
</div>
</div></section>

{{/* The context's dialog: a plain form, like Trocar a porta. The full
explanation is folded away under the choices, for whoever wants to read it. */}}
{{if not .ASR.Ctx.FromEnv}}<div class="overlay" id="asr-contexto-dialog" role="dialog" aria-modal="true" aria-labelledby="asr-contexto-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="asr-contexto-titulo">{{t "Contexto da conversa"}}</h2><a class="dialog__close" href="#transcricao" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<form class="stack" method="post" action="/configuracoes/transcricao/contexto" data-asr-context-form>
{{if eq .ErrorIn "asr-contexto-dialog"}}<p class="alert" role="alert">{{.DialogError}}</p>{{end}}<p class="alert" role="alert" data-asr-context-error hidden></p>
<div class="stack" role="group" aria-labelledby="asr-contexto" aria-describedby="asr-contexto-dica">
<p class="field"><span class="field__label" id="asr-contexto">{{t "O que vai junto com o áudio"}}</span><span class="field__hint" id="asr-contexto-dica" data-asr-context-where>{{.ASR.Ctx.Where}}</span></p>
<label class="check"><input type="radio" name="context" value="none" data-asr-context-level{{if eq .ASR.Ctx.Level "none"}} checked{{end}}><span><strong>{{t "Nada"}}</strong><span class="check__hint">{{t "Só o áudio é enviado."}}</span></span></label>
<label class="check"><input type="radio" name="context" value="names" data-asr-context-level{{if eq .ASR.Ctx.Level "names"}} checked{{end}}><span><strong>{{t "Só os nomes"}}</strong><span class="check__hint">{{t "O nome da conversa e os das pessoas que falam nela, para escrever os nomes certo. Nenhuma mensagem."}}</span></span></label>
<label class="check"><input type="radio" name="context" value="messages" data-asr-context-level{{if eq .ASR.Ctx.Level "messages"}} checked{{end}}><span><strong>{{t "Nomes e mensagens recentes"}}</strong><span class="check__hint">{{t "Também as últimas mensagens de texto antes do áudio, para acertar as palavras do assunto. Se elas estiverem em outra língua, o áudio pode sair traduzido."}}</span></span></label>
</div>
<details class="disclose"><summary><span style="display:inline-flex;align-items:center;gap:6px">{{icon "help"}}{{t "Para que serve e o que é enviado"}}</span></summary>
<div class="stack">
<p class="muted" style="margin:0">{{t "A transcrição erra mais em nomes de pessoas, lugares e palavras incomuns. Quando recebe junto com o áudio o nome da conversa, os nomes das pessoas e o que se falava, ela acerta mais."}}</p>
<p class="muted" style="margin:0">{{if .ServerMode}}{{t "Esse texto sai do servidor junto com o áudio. Quando a transcrição é neste servidor, vão sempre só os nomes, que não saem dele, e não há o que escolher."}}{{else}}{{t "Esse texto sai do computador junto com o áudio. Quando a transcrição é neste computador, vão sempre só os nomes, que não saem daqui, e não há o que escolher."}}{{end}}</p>
<p class="muted" style="margin:0">{{t "Nada: vai só o áudio. Só os nomes: até seis nomes, o da conversa e os das pessoas que falaram nela, cada um com poucas palavras, sem nenhuma mensagem. Nomes e mensagens recentes: também as últimas mensagens de texto antes do áudio, até umas 600 letras."}}</p>
<p class="muted" style="margin:0">{{t "As mensagens recentes pesam mais que a língua do áudio: numa conversa em português, um áudio em espanhol pode sair traduzido para o português. Por isso, sem escolha sua, não vai nada."}}</p>
<p class="muted" style="margin:0">{{t "Os áudios já transcritos continuam como estão. Para refazer um com o contexto novo, peça à sua ferramenta de IA para transcrevê-lo de novo."}}</p>
</div></details>
<div class="dialog__actions"><span class="actions actions--end"><a class="btn btn--quiet" href="#transcricao">{{t "Cancelar"}}</a><button class="btn" type="submit">{{t "Salvar"}}</button></span></div>
</form>
</div></div></div>{{end}}

{{/* Where voice notes are transcribed: the choice and what each place needs,
in a dialog that opens through the address like the others. The model is an
advanced choice: closed unless one other than the default was saved. */}}
{{if not .ASR.FromEnv}}<div class="overlay" id="asr-dialog" role="dialog" aria-modal="true" aria-labelledby="asr-dialog-titulo" data-asr-dialog>
<div class="dialog">
<div class="dialog__head"><h2 id="asr-dialog-titulo">{{t "Onde transcrever"}}</h2><a class="dialog__close" href="#transcricao" aria-label="{{t "Fechar"}}" data-asr-close>&times;</a></div>
<div class="dialog__body">
<form class="stack" data-asr-remote-form>
<div class="stack" role="group" aria-labelledby="asr-onde" aria-describedby="asr-onde-dica">
<p class="field"><span class="field__label" id="asr-onde">{{t "Transcrever os áudios"}}</span><span class="field__hint" id="asr-onde-dica">{{t "Onde os áudios viram texto quando você pede."}}</span></p>
<label class="check"><input type="radio" name="asr-mode" value="local" data-asr-mode{{if eq .ASR.Mode "local"}} checked{{end}}><span>{{if .ServerMode}}<strong>{{t "Neste servidor"}}</strong><span class="check__hint">{{t "O áudio não sai do servidor."}}</span>{{else}}<strong>{{t "Neste computador"}}</strong><span class="check__hint" data-asr-local-hint="ok"{{if .Local.Unavailable}} hidden{{end}}>{{t "O áudio não sai daqui."}}</span><span class="check__hint" data-asr-local-hint="unavailable"{{if not .Local.Unavailable}} hidden{{end}}>{{t "O programa não abriu aqui."}}</span>{{end}}</span></label>
<label class="check"><input type="radio" name="asr-mode" value="remote" data-asr-mode{{if eq .ASR.Mode "remote"}} checked{{end}}><span><strong>{{t "Em um servidor compatível com a OpenAI"}}</strong><span class="check__hint">{{t "Qualquer servidor que fale a API de transcrição da OpenAI, na internet ou na sua rede: você informa o endereço e a chave dele."}}</span></span></label>
<label class="check"><input type="radio" name="asr-mode" value="openai" data-asr-mode{{if eq .ASR.Mode "openai"}} checked{{end}}><span><strong>{{t "Na OpenAI"}}</strong><span class="check__hint">{{t "Com a sua chave da API. O áudio vai para a OpenAI, que cobra por minuto de áudio."}}</span></span></label>
</div>
<details class="disclose"><summary><span style="display:inline-flex;align-items:center;gap:6px">{{icon "help"}}{{t "Para que serve cada opção"}}</span></summary>
<div class="stack">
<p class="muted" style="margin:0">{{if .ServerMode}}{{t "Neste servidor, a transcrição é de graça e o áudio não sai dele. A instalação baixa cerca de 600 MB, uma vez só, e áudios longos saem inteiros. Junto com o áudio vão só os nomes da conversa e das pessoas, que também não saem dele."}}{{else}}{{t "Neste computador, a transcrição é de graça e o áudio não sai daqui. A instalação baixa cerca de 600 MB, uma vez só, e áudios longos saem inteiros. Junto com o áudio vão só os nomes da conversa e das pessoas, que também não saem daqui."}}{{end}}</p>
<p class="muted" style="margin:0">{{t "Um servidor compatível com a OpenAI pode estar em qualquer endereço, na internet ou na sua rede: um serviço contratado, um servidor seu ou um computador com placa de vídeo, que transcreve em segundos. Você informa o endereço e a chave dele. Na OpenAI, basta a chave da API."}}</p>
<p class="muted" style="margin:0">{{t "Nesses dois casos, o áudio sai daqui para ser transcrito, por escolha sua. Do resto da conversa, vai só o que você escolher em Contexto da conversa, que começa em Nada."}}</p>
</div></details>
<div class="stack" data-asr-fields="remote"{{if ne .ASR.Mode "remote"}} hidden{{end}}>
<div><label class="field" for="asr-remote-url"><span class="field__label">{{t "Endereço"}}</span><span class="field__hint">{{t "O endereço do servidor, como https://transcricao.exemplo.com ou http://192.168.0.10:47823."}}</span></label>
<input id="asr-remote-url" type="text" inputmode="url" autocomplete="off" spellcheck="false" placeholder="{{t "https://transcricao.exemplo.com"}}" value="{{.ASR.RemoteURL}}" data-asr-remote-url></div>
<div><label class="field" for="asr-remote-token"><span class="field__label">{{t "Chave"}}</span><span class="field__hint">{{if .ASR.HasRemoteToken}}{{t "Guardada. Deixe em branco para manter a mesma."}}{{else}}{{t "A chave do servidor, se ele pedir uma."}}{{end}}</span></label>
<input id="asr-remote-token" type="password" autocomplete="off" spellcheck="false" data-asr-remote-token></div>
<details class="disclose" data-asr-advanced{{if .ASR.RemoteModel}} open{{end}}><summary>{{t "Avançado"}}</summary>
<div><label class="field" for="asr-remote-model"><span class="field__label">{{t "Modelo"}}</span><span class="field__hint">{{t "Só se o servidor pedir um. Em branco, o padrão."}} <span class="tip tip--quiet" tabindex="0" aria-describedby="tip-asr-remote-model"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-remote-model">{{t "O nome do modelo que o servidor espera, mandado no campo model. Em branco, vai whisper-1."}}</span></span></span></label>
<input id="asr-remote-model" type="text" autocomplete="off" spellcheck="false" placeholder="whisper-1" value="{{.ASR.RemoteModel}}" data-asr-remote-model></div>
</details>
</div>
<div class="stack" data-asr-fields="openai"{{if ne .ASR.Mode "openai"}} hidden{{end}}>
<div><label class="field" for="asr-openai-key"><span class="field__label">{{t "Chave da API"}}</span><span class="field__hint">{{if .ASR.HasOpenAIKey}}{{t "Guardada. Deixe em branco para manter a mesma."}}{{else}}{{t "Crie uma em platform.openai.com, em API keys."}}{{end}}</span></label>
<input id="asr-openai-key" type="password" autocomplete="off" spellcheck="false" data-asr-openai-key></div>
<details class="disclose" data-asr-advanced{{if and .ASR.OpenAIModel (ne .ASR.OpenAIModel "whisper-1")}} open{{end}}><summary>{{t "Avançado"}}</summary>
<div><label class="field" for="asr-openai-model"><span class="field__label">{{t "Modelo"}}</span><span class="field__hint">{{t "Em branco, o padrão."}} <span class="tip tip--quiet" tabindex="0" aria-describedby="tip-asr-openai-model"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-asr-openai-model">{{t "O padrão é whisper-1. Também servem gpt-4o-transcribe e gpt-4o-mini-transcribe, que a OpenAI cobra de outro jeito."}}</span></span></span></label>
<input id="asr-openai-model" type="text" list="asr-openai-models" autocomplete="off" spellcheck="false" placeholder="whisper-1" value="{{.ASR.OpenAIModel}}" data-asr-openai-model></div>
<datalist id="asr-openai-models">{{range .ASR.OpenAIModels}}<option value="{{.}}">{{end}}</datalist>
</details>
</div>
<p class="alert" role="alert" data-asr-remote-error hidden></p>
<div class="dialog__actions"><span class="actions actions--end"><a class="btn btn--quiet" href="#transcricao" data-asr-close data-asr-cancel>{{t "Cancelar"}}</a><button class="btn" type="submit" data-asr-submit>{{t "Salvar e testar"}}</button></span></div>
</form>
</div></div></div>{{end}}

{{if .App}}
{{template "updatecard" .}}

{{end}}

{{if .ServerMode}}
<section class="card" id="enderecos">
<div class="card__head"><h2 class="card__title">{{icon "globe"}}{{t "Endereços do servidor"}}</h2></div>
<div class="card__body stack">
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço público"}}</span></div><pre class="plain" data-copy><code>{{.PublicURL}}</code></pre></div>
{{if .InsecurePublic}}<div class="note note--accent" role="note"><p><strong>{{t "Este endereço não é protegido."}}</strong> {{t "A senha do painel, as chaves e as mensagens passam por ele sem criptografia. Instale de novo com um endereço que comece com https."}} <span class="tip" tabindex="0" aria-describedby="tip-http"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-http">{{t "O endereço público começa com http://. Ponha na frente um proxy ou túnel com HTTPS e defina WHATSAPP_MCP_PUBLIC_URL com https://."}}</span></span></p></div>{{end}}
{{with .InternalURL}}<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço na rede interna"}}</span></div><pre class="plain" data-copy><code>{{.}}</code></pre></div>
<p class="muted">{{t "O endereço interno é para onde aponta o programa que deixa o servidor acessível na internet. Os dois são definidos na instalação e não mudam por aqui."}} <span class="tip" tabindex="0" aria-describedby="tip-enderecos"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-enderecos">{{t "O programa na frente do servidor é um proxy reverso, como o Traefik, o Caddy ou o Dokploy, ou um túnel. Os endereços vêm das variáveis WHATSAPP_MCP_PUBLIC_URL e WHATSAPP_MCP_PUBLIC_LISTEN."}}</span></span></p>{{end}}
</div></section>

{{end}}
{{if .Release}}
{{template "updatecard" .}}

{{end}}
<section class="card" id="aparencia" data-theme-switch>
<div class="card__head"><h2 class="card__title">{{icon "palette"}}{{t "Aparência"}}</h2></div>
<div class="card__body">
<fieldset class="themes"><legend class="sr-only">{{t "Tema"}}</legend>
<label class="theme-pick"><input type="radio" name="tema" value="light" data-theme-choice><span class="theme-pick__preview" aria-hidden="true"><span class="mini mini--light"><i></i><i></i><i></i></span></span><span class="theme-pick__label">{{icon "sun"}}{{t "Claro"}}</span></label>
<label class="theme-pick"><input type="radio" name="tema" value="dark" data-theme-choice><span class="theme-pick__preview" aria-hidden="true"><span class="mini mini--dark"><i></i><i></i><i></i></span></span><span class="theme-pick__label">{{icon "moon"}}{{t "Escuro"}}</span></label>
<label class="theme-pick"><input type="radio" name="tema" value="system" data-theme-choice><span class="theme-pick__preview" aria-hidden="true"><span class="mini mini--light"><i></i><i></i><i></i></span><span class="mini mini--dark mini--half"><i></i><i></i><i></i></span></span><span class="theme-pick__label">{{icon "monitor"}}{{t "Sistema"}}</span></label>
</fieldset>
</div></section>

{{$chosen := .Language}}
<section class="card" id="idioma">
<div class="card__head"><h2 class="card__title">{{icon "globe"}}{{t "Idioma"}}</h2></div>
<div class="card__body stack">
{{/* A form only for a browser without scripts: with them, choosing is enough. */}}
<form class="stack" method="post" action="/configuracoes/idioma">
<fieldset class="languages stack"><legend class="sr-only">{{t "Idioma"}}</legend>
<label class="check"><input type="radio" name="idioma" value="" data-language{{if eq $chosen ""}} checked{{end}}><span>{{if .ServerMode}}<strong>{{t "O do servidor"}}</strong><span class="check__hint">{{t "Português, español ou English, conforme o idioma configurado no servidor."}}</span>{{else}}<strong>{{t "O do sistema"}}</strong><span class="check__hint">{{t "Português, español ou English, conforme o idioma do computador."}}</span>{{end}}</span></label>
{{range languages}}<label class="check" lang="{{.Code}}"><input type="radio" name="idioma" value="{{.Code}}" data-language{{if eq $chosen .Code}} checked{{end}}><span class="check__flag hint">{{flag .Code}}<strong>{{.Name}}</strong>{{template "hint" .Code}}</span></label>
{{end}}</fieldset>
<noscript><div class="actions"><button class="btn btn--small" type="submit">{{t "Salvar"}}</button></div></noscript>
</form>
<p class="busy" data-language-note role="status" hidden></p>
</div></section>

<section class="card" id="arquivos" data-media>
<div class="card__head"><h2 class="card__title">{{icon "folder"}}{{t "Arquivos baixados"}}</h2></div>
<div class="card__body stack">
<p class="muted">{{if .ServerMode}}{{t "Fotos, áudios e documentos que a sua ferramenta de IA abriu ficam guardados neste servidor, para não serem baixados de novo. Apagar não perde nenhuma mensagem: se precisar, o arquivo é baixado outra vez, enquanto o WhatsApp ainda o tiver."}}{{else}}{{t "Fotos, áudios e documentos que a sua ferramenta de IA abriu ficam guardados neste computador, para não serem baixados de novo. Apagar não perde nenhuma mensagem: se precisar, o arquivo é baixado outra vez, enquanto o WhatsApp ainda o tiver."}}{{end}}</p>
<dl class="facts">
<div class="fact"><dt>{{t "Espaço usado"}}</dt><dd data-media-bytes>…</dd></div>
<div class="fact"><dt>{{t "Arquivos"}}</dt><dd data-media-files>…</dd></div>
<div class="fact"><dt>{{t "Exportações"}}</dt><dd data-media-exports>…</dd></div>
</dl>
<p class="muted" data-media-types hidden></p>
<div class="actions"><label class="check check--inline"><input type="checkbox" data-media-retention><span>{{t "Apagar sozinho os arquivos baixados há mais de"}}</span></label><input class="input--short" type="number" min="1" max="3650" value="30" aria-label="{{t "dias"}}" data-media-days disabled><span class="muted">{{t "dias"}}</span></div>
<p class="muted" style="margin:0">{{t "As exportações de conversas ficam até você apagar."}} <span class="tip" tabindex="0" aria-describedby="tip-exportacoes"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-exportacoes">{{if .ServerMode}}{{t "Quando você pede à sua ferramenta de IA para exportar conversas, ela grava um arquivo com as mensagens neste servidor, para analisar sem carregar tudo na conversa."}}{{else}}{{t "Quando você pede à sua ferramenta de IA para exportar conversas, ela grava um arquivo com as mensagens neste computador, para analisar sem carregar tudo na conversa."}}{{end}}</span></span></p>
<div class="actions"><button class="btn btn--ghost btn--small" type="button" data-media-clear hidden>{{t "Apagar os arquivos baixados"}}</button><button class="btn btn--ghost btn--small" type="button" data-media-clear-exports hidden>{{t "Apagar as exportações"}}</button></div>
<p class="busy" data-media-note role="status" hidden></p>
</div></section>

<section class="card" id="logs">
<div class="card__head"><h2 class="card__title">{{icon "activity"}}{{t "Logs para suporte"}}</h2></div>
<div class="card__body stack">
<p class="muted">{{t "Se algo estranho acontecer, baixe os logs e mande o arquivo para o suporte. Ele mostra o que o app fez e quando, sem o texto das mensagens, nomes ou números."}} <span class="tip" tabindex="0" aria-describedby="tip-logs"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-logs">{{t "Números, contatos, grupos e links viram códigos, sempre o mesmo para o mesmo contato. O arquivo é um texto que você pode abrir e ler antes de mandar. Ficam guardados os últimos 7 dias."}}</span></span></p>
<div class="actions"><a class="btn btn--ghost btn--small" href="#logs-dialog" data-logs-open>{{t "Baixar os logs"}}</a></div>
</div></section>

{{/* Logs: the period is a radio of a plain GET form, so the file downloads
without the script too; settings.js sends it through the API instead, which
in the desktop app saves it in Downloads (its window cannot download). */}}
<div class="overlay" id="logs-dialog" role="dialog" aria-modal="true" aria-labelledby="logs-dialog-titulo" data-logs-dialog>
<div class="dialog">
<div class="dialog__head"><h2 id="logs-dialog-titulo">{{t "Baixar os logs"}}</h2><a class="dialog__close" href="#logs" aria-label="{{t "Fechar"}}" data-logs-close>&times;</a></div>
<div class="dialog__body">
<form class="stack" method="get" action="/diagnostico/logs.txt" data-logs-form>
{{if .SupportEmail}}<ol class="secret__steps">
<li class="secret__step"><span class="step__n" aria-hidden="true">1</span><div class="secret__step-body stack">
<p class="step__title">{{t "Baixe o arquivo"}}</p>
{{template "logs-period"}}
<div class="actions"><button class="btn" type="submit" data-logs-submit>{{t "Baixar"}}</button></div>
<p class="busy" data-logs-note role="status" hidden></p>
<p class="alert" role="alert" data-logs-error hidden></p>
</div></li>
<li class="secret__step"><span class="step__n" aria-hidden="true">2</span><div class="secret__step-body">
<p class="step__title">{{t "Mande para o suporte"}}</p>
<p class="muted">{{t "Depois, mande o arquivo para o suporte, anexado a um e-mail para este endereço:"}}</p>
<div class="snippet snippet--mail"><pre class="plain" data-copy><code><a href="mailto:{{.SupportEmail}}?subject={{t "WhatsApp MCP: logs"}}" data-logs-mail>{{.SupportEmail}}</a></code></pre></div>
</div></li>
</ol>
<div class="dialog__actions"><a class="btn btn--quiet" href="#logs" data-logs-close data-logs-cancel>{{t "Cancelar"}}</a></div>
{{else}}{{template "logs-period"}}
<p class="busy" data-logs-note role="status" hidden></p>
<p class="alert" role="alert" data-logs-error hidden></p>
<div class="dialog__actions"><span class="actions actions--end"><a class="btn btn--quiet" href="#logs" data-logs-close data-logs-cancel>{{t "Cancelar"}}</a><button class="btn" type="submit" data-logs-submit>{{t "Baixar"}}</button></span></div>
{{end}}</form>
</div></div></div>

{{/* Feedback: two links that open an e-mail to the project, already
addressed, with the version, the system and the mode in the body, and the
address, to copy or to open Gmail's compose page filled in the same way. In
the desktop app, app.js hands them to the system (the window opens no mail
program by itself), and /api/abrir lets a mailto: or a Gmail compose through
only to this address and the logs' one. */}}
{{with .FeedbackEmail}}<section class="card" id="feedback">
<div class="card__head"><h2 class="card__title">{{icon "chat"}}{{t "Feedback e sugestões"}}</h2></div>
<div class="card__body stack">
<p class="muted">{{t "Conte o que achou do WhatsApp MCP ou peça algo que ele ainda não faz. Os botões abrem um e-mail já endereçado, com a versão do app."}} <span class="tip" tabindex="0" aria-describedby="tip-feedback"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-feedback">{{t "Os botões abrem o seu programa de e-mail; o endereço abre o Gmail no navegador. Além do que você escrever, o e-mail leva só a versão do app, o sistema e se ele roda num computador ou num servidor."}}</span></span></p>
<div class="snippet snippet--mail"><pre class="plain" data-copy><code><a href="{{gmailCompose . $.ServerMode}}" target="_blank" rel="noopener" data-feedback-gmail>{{.}}</a></code></pre></div>
<div class="actions"><a class="btn btn--ghost btn--small" href="{{feedbackMail . "feedback" $.ServerMode}}" data-feedback>{{t "Enviar feedback"}}</a><a class="btn btn--quiet btn--small" href="{{feedbackMail . "feature" $.ServerMode}}" data-feedback-feature>{{t "Pedir uma funcionalidade"}}</a></div>
</div></section>{{end}}

{{if .App}}
<section class="card" id="dados">
<div class="card__head"><h2 class="card__title">{{icon "folder"}}{{t "Dados"}}</h2></div>
<div class="card__body stack">
<p class="muted">{{t "As mensagens, a sessão do WhatsApp, as transcrições, o modelo de transcrição e as mídias baixadas ficam nesta pasta. Desinstalar o app não a apaga."}}</p>
<div class="snippet"><pre data-copy><code>{{.Settings.DataDir}}</code></pre></div>
<div class="actions"><button class="btn btn--ghost btn--small" type="button" data-open-folder>{{t "Abrir a pasta"}}</button><a class="btn btn--danger btn--small" href="#apagar-tudo">{{t "Apagar todos os dados deste computador"}}</a></div>
</div></section>

<div class="overlay" id="apagar-tudo" role="dialog" aria-modal="true" aria-labelledby="apagar-tudo-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="apagar-tudo-titulo">{{t "Apagar tudo?"}}</h2><a class="dialog__close" href="#dados" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<p>{{t "Este computador sai dos dispositivos conectados do seu WhatsApp. As mensagens guardadas, as transcrições, o modelo e as mídias são apagados, e o app fecha. Não tem volta."}}</p>
<p class="muted">{{t "O WhatsApp no celular não perde nada."}}</p>
<form method="post" action="/configuracoes/apagar" data-busy="{{t "Apagando…"}}">
<label class="field" for="confirm"><span class="field__label">{{tf "Digite <strong>%s</strong> para confirmar" (t "apagar")}}</span></label>
<input id="confirm" type="text" name="confirm" autocomplete="off" spellcheck="false" required>
<div class="actions actions--end" style="margin-top:14px"><a class="btn btn--quiet" href="#dados">{{t "Cancelar"}}</a><button class="btn btn--danger" type="submit">{{t "Apagar tudo"}}</button></div>
</form>
</div></div></div>
{{end}}
{{template "foot" .}}{{end}}

{{define "encerrado"}}{{template "head" .}}
<div class="wizard-shell" style="max-width:520px">
<section class="card">
<div class="card__head"><h2>{{t "Encerrando"}}</h2></div>
<div class="card__body"><p class="muted">{{t "O WhatsApp MCP está fechando. Para voltar a usar, abra o app de novo."}}</p></div>
</section></div></div></body></html>{{end}}

{{define "apagado"}}{{template "head" .}}
<div class="wizard-shell" style="max-width:520px">
<section class="card">
<div class="card__head"><h2>{{t "Tudo apagado"}}</h2></div>
<div class="card__body"><p class="muted">{{t "Este computador saiu dos dispositivos conectados do seu WhatsApp, e os dados foram apagados. O WhatsApp MCP vai fechar."}}</p></div>
</section></div></div></body></html>{{end}}

{{/* The server mode's keys: where one is made, and shown the one time it is
ever seen. The keys and logins themselves are listed in Suas conexões, on
the first page; this page is out of the menu, and its address stays for the
links that make a key. */}}
{{/* A tool's own key, made in Gerenciar for a tool the panel does not
configure: shown this one time, with where it goes. */}}
{{define "chavepropria"}}{{template "head" .}}{{template "nav" .}}
<h1>{{tf "Chave própria: %s" .Tool}}</h1>
<section class="card" id="chave-propria">
<div class="card__body stack">
<div class="secret">
<p class="secret__title">{{t "Chave criada"}}</p>
<ol class="secret__steps">
<li class="secret__step"><span class="step__n" aria-hidden="true">1</span><div class="secret__step-body">
<p class="step__title">{{t "Copie a chave"}}</p>
<p class="muted">{{t "Ela não aparece de novo. Guarde como uma senha."}}</p>
<div class="snippet" style="margin-top:10px"><pre data-copy><code>{{.Key}}</code></pre></div>
</div></li>
<li class="secret__step"><span class="step__n" aria-hidden="true">2</span><div class="secret__step-body">
<p class="step__title">{{t "Cole na configuração da ferramenta"}}</p>
<p class="muted">{{t "Onde a ferramenta guarda o endereço do WhatsApp MCP, acrescente a chave como cabeçalho de autorização e reinicie a ferramenta."}} <span class="tip" tabindex="0" aria-describedby="tip-chave-propria"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-chave-propria">{{t "A ferramenta manda a chave no cabeçalho Authorization: Bearer."}}</span></span></p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço do MCP"}}</span></div><pre data-copy><code>{{.Address}}</code></pre></div>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Cabeçalho"}}</span></div><pre data-copy><code>Authorization: Bearer {{.Key}}</code></pre></div>
</div></li>
</ol>
<div class="actions"><a class="btn btn--small" href="/#suas-conexoes">{{t "Finalizar"}}</a></div>
</div>
</div></section>
{{template "foot" .}}{{end}}

{{/* A tool on this computer asking to use the WhatsApp, with "Pedir
permissão para novas ferramentas" on: the person allows it and chooses what
it may do, or refuses. */}}
{{define "permitir"}}{{template "head" .}}{{template "flowhead" .}}
{{if .Problem}}<h1>{{t "Permitir acesso ao seu WhatsApp"}}</h1>
<p class="alert" role="alert">{{.Problem}}</p>{{else}}
<h1 class="ask"><span class="ask__who">{{.Name}}</span> <span class="ask__who">({{with .Back}}{{.}}{{else}}{{t "neste computador"}}{{end}})</span> {{t "quer se conectar ao seu WhatsApp"}}</h1>
<section class="card"><div class="card__body">
<form class="stack" method="post" action="/oauth/authorize">
{{range $k, $v := .Hidden}}<input type="hidden" name="{{$k}}" value="{{$v}}">{{end}}
<p class="muted" style="margin:0">{{t "Só permita se foi você que acabou de conectar uma ferramenta."}}</p>
<div class="stack choices" role="group" aria-labelledby="permitir-acesso" aria-describedby="permitir-acesso-dica">
<p class="field"><span class="field__label" id="permitir-acesso">{{t "O que esta ferramenta pode fazer"}}</span><span class="field__hint" id="permitir-acesso-dica">{{t "Dá para mudar depois, em Suas conexões."}}</span></p>
<label class="check"><input type="radio" name="access" value="full" required><span><strong>{{t "Completo"}}</strong><span class="check__hint">{{t "Ler, buscar, enviar e organizar."}}</span></span></label>
<label class="check"><input type="radio" name="access" value="read" required><span><strong>{{t "Só leitura"}}</strong><span class="check__hint">{{t "Vê e busca, mas não envia, não apaga e não mexe em grupos."}}</span></span></label>
</div>
<div class="actions actions--end"><button class="btn btn--quiet" type="submit" name="decision" value="deny" formnovalidate>{{t "Recusar"}}</button><button class="btn" type="submit" name="decision" value="allow">{{t "Permitir"}}</button></div>
</form>
</div></section>{{end}}
</div>
{{template "foot" .}}{{end}}

{{define "conexoes"}}{{template "head" .}}{{template "nav" .}}
<h1>{{t "Chaves para ferramentas de IA"}}</h1>
<p class="lead">{{t "Para ferramentas que não fazem login, como o Claude Code, o Codex, o n8n ou um script. As chaves e os logins aparecem em Suas conexões, na primeira página."}}</p>
{{with .OK}}<p class="alert alert--ok" role="status">{{.}}</p>{{end}}
<section class="card" id="com-acesso">
<div class="card__head"><h2>{{t "Criar uma chave"}}</h2>{{if not .NewKey}}<a class="btn btn--ghost btn--small" href="#chave-dialog">{{t "Criar uma chave"}}</a>{{end}}</div>
<div class="card__body stack">
{{if .NewKey}}<div class="secret">
<p class="secret__title">{{tf "Chave criada: %s" .NewKeyName}}</p>
<ol class="secret__steps">
<li class="secret__step"><span class="step__n" aria-hidden="true">1</span><div class="secret__step-body">
<p class="step__title">{{t "Guarde a chave"}}</p>
<p class="muted">{{t "Ela não aparece de novo. Guarde como uma senha. Se ninguém a usar em 24 horas, ela deixa de valer."}}</p>
<div class="snippet" style="margin-top:10px"><pre data-copy><code>{{.NewKey}}</code></pre></div>
</div></li>
<li class="secret__step"><span class="step__n" aria-hidden="true">2</span><div class="secret__step-body">
<p class="step__title">{{t "Use na sua ferramenta"}}</p>
<p class="muted">{{t "Cole o endereço do MCP e a chave na ferramenta. No Claude Code, é este comando:"}} <span class="tip" tabindex="0" aria-describedby="tip-chave-header"><span aria-hidden="true">?</span><span class="tip__body" role="tooltip" id="tip-chave-header">{{t "A ferramenta manda a chave no cabeçalho Authorization: Bearer."}}</span></span></p>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">{{t "Endereço do MCP"}}</span></div><pre data-copy><code>{{.Address}}</code></pre></div>
<div class="snippet"><div class="snippet__head"><span class="snippet__title">Claude Code</span></div><pre data-copy><code>claude mcp add --transport http whatsapp {{.Address}} --header "Authorization: Bearer {{.NewKey}}"</code></pre></div>
</div></li>
</ol>
<div class="actions"><a class="btn btn--small" href="/#suas-conexoes">{{t "Finalizar"}}</a></div>
</div>{{else}}<p class="muted">{{tf "Cole o endereço %s no conector do Claude ou do ChatGPT para entrar com a senha do painel. Para ferramentas que não fazem login, crie uma chave." .Address}}</p>
{{if not .ListBack}}<p class="muted" style="margin:0"><a href="/#suas-conexoes">{{t "Ver as suas conexões"}}</a></p>{{end}}{{end}}
</div></section>
{{if .ListBack}}{{template "connectionlist" .}}{{end}}

<div class="overlay" id="chave-dialog" role="dialog" aria-modal="true" aria-labelledby="chave-dialog-titulo" data-modal>
<div class="dialog">
<div class="dialog__head"><h2 id="chave-dialog-titulo">{{t "Criar uma chave"}}</h2><a class="dialog__close" href="#com-acesso" aria-label="{{t "Fechar"}}">&times;</a></div>
<div class="dialog__body">
<form class="stack" method="post" action="/conexoes/chaves">
{{if eq .ErrorIn "chave-dialog"}}<p class="alert" role="alert">{{.DialogError}}</p>{{end}}
<p class="muted" style="margin:0">{{t "Para ferramentas que não fazem login, como o Claude Code, o Codex, o n8n ou um script. A chave aparece uma vez só, e se ninguém a usar em 24 horas ela deixa de valer."}}</p>
{{template "keyfields" ""}}
<div class="dialog__actions"><span class="actions actions--end"><a class="btn btn--quiet" href="#com-acesso">{{t "Cancelar"}}</a><button class="btn" type="submit">{{t "Criar chave"}}</button></span></div>
</form>
</div></div></div>
{{template "foot" .}}{{end}}`
