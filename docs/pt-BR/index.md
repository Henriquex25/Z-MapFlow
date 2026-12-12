---
layout: home
hero:
  name: Z-MapFlow
  text: Arraste, compile e faça o flash
  tagline: Configure seu teclado ZMK visualmente, compile o firmware localmente e grave no teclado—tudo no mesmo aplicativo desktop.
  actions:
    - theme: brand
      text: Instalar
      link: /pt-BR/guide/install
    - theme: alt
      text: Teclados e controladoras
      link: /pt-BR/guide/keyboards
    - theme: alt
      text: Contribuir
      link: /pt-BR/community/contributing
features:
  - title: Arraste e solte as teclas
    details: Arraste ações para teclas ou encoders, troque atribuições e organize camadas, macros e comportamentos enquanto visualiza o layout físico.
  - title: Compile pelo editor
    details: Salve e compile com Docker ou com o compilador integrado experimental. Acompanhe o progresso e os logs enquanto a revisão salva é compilada.
  - title: Faça o flash pelo aplicativo
    details: Siga o fluxo UF2 guiado para cada metade. Conecte em modo bootloader e deixe o app enviar o firmware correspondente, ou exporte para depois.
---

## Do layout ao teclado, em um só lugar

O Z-MapFlow reúne edição de layout, compilação de firmware e flash guiado no mesmo espaço de trabalho. Transforme uma ideia em uma atribuição de tecla, compile a configuração salva e envie ao teclado com menos etapas entre as mudanças.

![Z-MapFlow exibindo um layout Sofle v2, camadas à esquerda, paleta de ações abaixo e controles de firmware no rodapé](/images/z-mapflow-layout.png)

*O editor atual: camadas à esquerda, layout no centro, ações na paleta inferior e controles de salvar/compilar à direita. Progresso do firmware, exportação e flash ficam no rodapé.*

[Instale o aplicativo](/pt-BR/guide/install), siga os [primeiros passos de edição](/pt-BR/guide/getting-started) e depois [compile e faça o flash do firmware](/pt-BR/guide/firmware).

## Cresça com a comunidade

Contribua com correções, documentação, traduções ou [um plugin para outro teclado](/pt-BR/plugins).

**Linux x86_64, com builds Windows x64 em testes iniciais**, com plugins Sofle v2, Lily58 e Silakka54. Consulte [Teclados compatíveis](./guide/keyboards) para controladoras e o port ZMK com fio experimental. O workflow atualizado gera os pacotes Windows; releases anteriores podem conter apenas Linux. macOS está planejado. A compatibilidade de outros teclados entra por plugins. A interface inicia em inglês, com Português (Brasil) disponível em Configurações → Aplicativo. Compilação bem-sucedida não substitui a validação no hardware.
