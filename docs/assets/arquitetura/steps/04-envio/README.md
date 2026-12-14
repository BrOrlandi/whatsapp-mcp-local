# 04 — Enviar uma mensagem de texto

[Abrir diagrama](diagram.png) · [Fonte Mermaid](SEQUENCE.txt)

| Pedido | Resposta | Por quê? |
|---|---|---|
| Chamar `send_text_message` com destinatário e texto | Resultado do envio | O processo de sync já possui a sessão que fala com o WhatsApp. |

O diagrama mostra um envio confirmado. Com `dry_run`, a ferramenta devolve uma prévia para conferir o destinatário e o texto.

[Referência no projeto](../../../../../internal/mcp/handlers.go)
