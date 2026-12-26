# 02 — Conectar um cliente MCP

[Abrir diagrama](diagram.png) · [Fonte Mermaid](SEQUENCE.txt)

| Pedido | Resposta | Por quê? |
|---|---|---|
| Inicializar a sessão MCP por HTTP | O daemon devolve suas capacidades | Permitir que o cliente chame as ferramentas diretamente pelo endereço local. |
| Inicializar a sessão por stdio | A ponte devolve as capacidades ao cliente por stdio | Permitir que um cliente que inicia processos locais use o mesmo servidor MCP. |

A porta padrão é 47821. A ponte consulta a configuração local para encontrar o daemon.

[Referência no projeto](../../../../../docs/api.md)
