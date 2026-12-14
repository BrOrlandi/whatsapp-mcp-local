# 05 — Marcar uma conversa como resolvida

[Abrir diagrama](diagram.png) · [Fonte Mermaid](SEQUENCE.txt)

| Pedido | Resposta | Por quê? |
|---|---|---|
| Chamar `mark_handled` com o identificador da conversa | Confirmação da marca local | Retirar uma conversa já tratada da lista de pendências. |

A marca só afeta a triagem neste computador. Para removê-la manualmente, chame a ferramenta com `clear: true`.

[Referência no projeto](../../../../../internal/mcp/triage.go)
