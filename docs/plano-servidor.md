# Plano do modo servidor: o que falta

O plano foi cumprido na 1.9 e na 1.10: escuta pública com senha, painel na
web, login (OAuth) e chaves, *Só leitura* por conexão, Docker com um comando,
imagem pública no `ghcr.io`, etapa de servidor nos testes de integração,
envio de arquivo pelo servidor e a página `/servidor` do site. Como funciona
hoje: [servidor.md](servidor.md). O plano completo, com o desenho e as fases,
está no histórico do git (commit `91449ea`).

## Falta

- **Testar os conectores de verdade:** o Claude (navegador e celular), o
  ChatGPT e o login do Claude Code. O `servidor.md` ainda os marca como "A
  confirmar"; o login já funcionou com outros clientes (Antigravity, Orca). O
  do Grok Build está na issue #26.
- **Testar os jeitos de ter `https`:** Tailscale Funnel (a opção recomendada
  no guia), túnel da Cloudflare e Caddy com certificado de verdade, com e sem
  Docker. Se o Funnel não servir para os conectores, ele deixa de ser o
  recomendado.
- **Atualizar o `servidor.md`:** tirar o aviso "Chega com a versão 1.9.0" e
  cada "A confirmar" que os testes acima resolverem.
- **Trocar a senha do painel pela tela.** Hoje só pelo instalador ou por
  `server setup --new-password`.
- **Idioma do painel no servidor:** "o do sistema" é o do servidor, não o do
  navegador de quem abre. A conferir se vale seguir o navegador.
- **Passo a passo para levar o WhatsApp do app do computador para um
  servidor** (parear de novo; o que vem e o que não vem junto).
- **Ajuda "app + túnel":** para quem não tem servidor e quer o Claude do
  celular alcançando o app do computador. Uma instalação, um endereço; o app
  não controla servidor nenhum.
- **Guia de migração no repositório da versão servidor antiga:** a tabela
  ainda diz "ainda não" para o claude.ai e o celular.
- **Limpar as branches** do modo remoto antigo e as cópias sem uso
  (`BrOrlandi/cli-headless` vira uma tag de arquivo antes).

### Depende do Bruno

- Um testador externo instalar num Linux dele, só com a documentação.
- Avisar quem instalou uma `v2.0.0-beta` de que a troca para a versão atual é
  à mão (o atualizador não oferece, porque o número é maior).

## Para a 2.0

- **Regras do Pro por acesso** (conversas e ferramentas permitidas), local ou
  do servidor, como campos do chamador (`caller.Rules`) que só o Pro
  preenche; a tela de autorização e a de criar chave mostram as opções pagas.
- **Vários números:** refazer os ganchos da `BrOrlandi/pro-hooks` sobre o
  `main`; no servidor, cada número com o seu `/mcp/<slug>`, com o mesmo login
  e as mesmas chaves ([plano](plano-multiplas-contas.md)).
- **Licença por e-mail e conta no site**, contando números e não aparelhos;
  pagamento, preços, termos e privacidade.
- **Lista de e-mails no site** ("Avise-me"), com confirmação em duas etapas e
  a página de privacidade antes.
- **Orquestrador:** pede do app um carimbo de tempo e um id na assinatura dos
  webhooks (cabeçalhos novos, sem quebrar os atuais).
- **Rename do repositório** para `whatsapp-mcp`, e a imagem Docker com o nome
  definitivo no mesmo dia.

A decidir: a data do rename; vender por total de números ou por números
extras; o preço do Orquestrador e onde ele roda.
