# 03 — Resumir uma conversa

[Abrir diagrama](diagram.png) · [Fonte Mermaid](SEQUENCE.txt)

| Pedido | Resposta | Por quê? |
|---|---|---|
| Buscar as mensagens de uma conversa pelo identificador | Mensagens disponíveis no histórico local | O wacli consulta a cópia sincronizada. |
| Resumir o conteúdo retornado | Resumo no cliente de IA | O cliente recebeu o texto necessário para responder ao pedido. |

Quando o identificador da conversa ainda é desconhecido, o cliente pode localizá-lo com `list_chats`.

[Referência no projeto](../../../../../internal/mcp/handlers.go)
