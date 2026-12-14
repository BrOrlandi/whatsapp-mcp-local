# 06 — Transcrever um áudio localmente

[Abrir diagrama](diagram.png) · [Fonte Mermaid](SEQUENCE.txt)

| Pedido | Resposta | Por quê? |
|---|---|---|
| Pedir a transcrição de uma mensagem de áudio | Texto salvo ou transcrição recém-gerada | Reaproveitar o trabalho em pedidos posteriores. |
| Processar um áudio pela primeira vez em modo local | Texto reconhecido pelo Whisper | O ffmpeg prepara o áudio no formato esperado pelo motor. |

Este fluxo considera o motor local instalado e um pedido sem `refresh`. As opções de processamento remoto estão no guia de transcrição.

[Referência no projeto](../../../../../docs/transcricao.md)
