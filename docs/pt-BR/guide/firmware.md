# Compilar, exportar e gravar firmware

A seleção de dispositivos também exibe [orientações de atualização](./diagnostics#quais-dispositivos-atualizar) com base nos envios registrados neste computador. As recomendações não escondem dispositivos nem substituem a limpeza obrigatória ao migrar topologia.

## Compilação

Salve o projeto e escolha o método em **Configurações → Aplicativo → Compilador do firmware**. **Salvar e compilar** executa o fluxo completo; **Compilar** usa somente a revisão salva anteriormente. Docker é o padrão recomendado pela compatibilidade mais ampla; suas compilações usam contêiner temporário e cache.

Acompanhe a etapa e os logs no painel inferior. É possível editar enquanto uma compilação roda: o build continua associado à revisão original.

Para perfis nRF52840 compatíveis com o ZMK atual no Linux x86_64 e Windows x64, selecione **Integrado (experimental)** para compilar sem Docker. No primeiro uso, o app pede confirmação antes de baixar as ferramentas e mostra os tamanhos de download e disco. Ele prepara os pacotes em sua pasta de dados e os reutiliza offline. Não é preciso escolher uma pasta preparada. O método ainda não cobre ZMK Studio/nanopb, módulos externos de firmware, Sofle com ZMK 0.3, o perfil ZMK com fio do Silakka54 RP2040 ou macOS. Consulte os [ambientes nativos gerenciados](../../native-environments). O histórico e o guia de flash identificam o compilador; trocar de ambiente pode recomendar atualizar todos os dispositivos, mas não exige por si só uma limpeza de pareamento.

Se o Docker não estiver instalado ou o daemon estiver inacessível, o painel de compilação exibe uma orientação curta. Para um projeto compatível, **Configurações do compilador** abre **Configurações → Aplicativo** para escolher **Integrado (experimental)**. O aviso não troca o método nem baixa ferramentas automaticamente; o diagnóstico fica em **Detalhes técnicos**.

## Exportação

Após sucesso, use **Exportar firmware** e escolha uma pasta. Um toast confirma a exportação concluída e informa o destino. Cancelar o seletor não exibe sucesso.

O histórico permite recuperar firmwares de compilações anteriores. Confira a revisão e o alvo antes de gravar.

## Flash por UF2

Escolha **Fazer flash** para abrir o assistente por etapas. A barra de progresso mostra a etapa atual, e **Voltar** permite conferir as escolhas anteriores antes do envio.

1. **Metade.** Escolha a metade que você vai conectar e use **Avançar**.
2. **Conexão.** Siga as instruções de bootloader da sua controladora. Um único volume detectado é selecionado automaticamente. Se houver vários, escolha um ou use **Selecionar volume manualmente**. Use **Avançar** quando houver um volume selecionado.
3. **Envio.** Confira a metade, o volume do bootloader e o nome do firmware. Use **Enviar firmware** para iniciar. A navegação fica bloqueada durante o envio; se um volume detectado desaparecer antes de enviar, o assistente retorna à conexão.
4. **Resultado.** Espere o teclado reiniciar e teste o novo layout. O resultado distingue arquivo enviado, gravação final não confirmada e cópia interrompida. Use **Gravar próxima metade** para iniciar a próxima metade ou **Concluir** após enviar todos os alvos.

Cada tela mostra somente os controles da etapa atual. Para avançar, selecione a metade ou o volume, conforme a etapa. O arquivo só é enviado ao usar **Enviar firmware** na tela de revisão.
O aplicativo escolhe o artefato do alvo informado. Uma cópia concluída confirma o envio, mas o funcionamento final deve ser verificado no teclado. A primeira entrada no bootloader é manual; o reset compatível retorna automaticamente.

![Assistente de flash do Z-MapFlow mostrando a metade esquerda, o volume do bootloader e o firmware UF2 correspondente antes do envio](/images/z-mapflow-flash-wizard.png)

*Exemplo da etapa 3: confira o alvo, o firmware e a revisão da compilação antes de usar Enviar firmware. A captura mostra a interface padrão em inglês.*

Nos perfis Sofle, o app verifica a arquitetura instalada e explica quando é necessário limpar os pareamentos. Novas compilações oferecem um processo por dispositivo: **bootloader → firmware de reset → retorno automático ao bootloader → firmware final correspondente**. Você pode ignorar a limpeza após reconhecer o aviso sobre pareamento. O progresso fica salvo por dispositivo. Compilações antigas mantêm o guia anterior em duas fases; recompile para usar o retorno automático. Consulte o [guia de migração e retomada](./dongle#migracao-obrigatoria-e-retomada). Atualizações comuns de keymap mantêm os pareamentos.

## Escolha a operação

**Atualizar firmware** usa quatro etapas: **Dispositivo → Conexão → Instalação → Resultado**, mantendo os pareamentos. **Limpar pareamentos e instalar firmware** usa cinco: **Dispositivo → Conexão → Limpeza → Instalação → Resultado**. Limpeza grava o reset; Instalação detecta o retorno automático ao bootloader e aguarda **Gravar firmware final**.

Uma mudança de arquitetura recomenda a limpeza. **Atualizar firmware** continua disponível; confirme o aviso sobre pareamento para seguir sem limpeza. Uma alteração comum de keymap na arquitetura instalada abre o fluxo sem reset. Uma limpeza manual iniciada ou incompleta não passa a significar mudança de arquitetura.

As marcações de concluído são informativas. Selecione qualquer dispositivo, mesmo concluído, para começar novamente. No modo com limpeza, o reset é gravado primeiro mesmo que uma tentativa anterior já o tenha registrado. Apenas o progresso do dispositivo escolhido é limpo. O ícone de reiniciar no cabeçalho reinicia o assistente, sem alterar configurações das controladoras nem exigir nova compilação.

Se o sistema confirmar o envio final, o assistente retorna à seleção e marca o dispositivo como concluído. Se a escrita final for incerta, reconheça o reinício observado para confirmar. Esses registros não são verificação independente da memória do dispositivo. O histórico técnico e as recomendações do compilador ficam em **Detalhes** / **Ajuda e detalhes**.

Um firmware antigo sem retorno automático ainda precisa ser recompilado uma vez para incluir esse recurso. Se você já compilou com ele, mudanças na interface do assistente não exigem nova compilação.

![Escolha de fluxo e marcadores informativos de conclusão, com dados simulados](/images/z-mapflow-flash-operations-pt.png)

![Retorno automático detectado e firmware final aguardando envio, com dados simulados](/images/z-mapflow-flash-final-review-pt.png)

![Resultado do envio e seleção do próximo dispositivo, com dados simulados](/images/z-mapflow-flash-final-confirm-pt.png)

## Corrigir uma escolha acidental da configuração

Antes do primeiro envio, **Desfazer escolha da configuração** retorna à seleção do que está instalado, permitindo corrigir um clique errado, inclusive em **Não tenho certeza**. Também permite desfazer um clique acidental em **Fiz flash fora do app ou troquei as controladoras**, restaurando o fluxo anterior. A opção disponível continua válida ao fechar e reabrir o app.

Somente a escolha do guia é desfeita. Ao iniciar um envio, o app remove essa opção porque uma controladora já pode ter sido alterada, mesmo que a escrita depois retorne um erro. **Fechar** continua permitindo sair e retomar; confirmações pendentes e a limpeza obrigatória são preservadas. Voltar à escolha anterior não cancela uma escrita USB nem pula uma migração existente.

A tela inicial aproveita o espaço disponível da modal. Em janelas menores, as opções rolam juntas, sem ficarem limitadas a um painel curto e cortado.

## Reinicialização e avisos de gravação final

Bootloaders UF2 podem reiniciar automaticamente após receber o firmware, removendo o volume USB antes de o sistema operacional terminar a confirmação final de gravação. Na SuperMini nRF52840, o autor do projeto confirmou que o teclado funcionou após o app informar:

```text
sync /media/usuario/NICENANO/sofle-right.uf2: input/output error
```

Isso também pode ocorrer ao copiar um UF2 pelo gerenciador de arquivos. O comportamento é compatível com uma reinicialização do bootloader, mas o erro sozinho não comprova sucesso. Bootloaders UF2 podem [reiniciar ao receber todos os blocos](https://github.com/microsoft/uf2#rationale).

Quando a cópia completa retorna sem erro, mas a sincronização ou o fechamento final falha, o app mostra **Envio não confirmado** em um painel amarelo. O erro original do sistema fica em **Detalhes técnicos**. A metade selecionada não é marcada automaticamente como enviada.

- Espere o teclado reiniciar, reconecte normalmente se necessário e teste o novo layout. Se funcionar, use **Teclado funcionando — confirmar**. A metade recebe a indicação **Confirmado por você**, e você pode continuar para a outra metade.
- Se não funcionar, use **Reconectar e tentar novamente**, entre em modo bootloader, confira a metade e o volume selecionados e envie novamente.
- Se a própria cópia for interrompida, o aplicativo informa um erro. Uma cópia incompleta não oferece a confirmação de gravação final.

O app não repete o envio nem declara o teclado funcional apenas porque o volume desapareceu.


## Envio que permanece pendente

Durante o envio, o assistente separa as etapas de verificar o volume, abrir o arquivo, copiar, confirmar a gravação USB final e fechar. Os bytes indicam dados recebidos pelo sistema operacional; **não confirmam** que a controladora programou a memória. Após 30 segundos sem progresso de etapa/bytes, aparece um aviso de que o sistema continua aguardando. O app mantém o envio pendente, não tenta novamente sozinho e rejeita outro envio simultâneo.

Se continuar travado, desconecte a controladora selecionada, cancele cópias pendentes no gerenciador de arquivos, reconecte em bootloader e aguarde a operação anterior retornar antes de tentar novamente. Uma escrita USB bloqueada também pode bloquear uma segunda cópia manual. Repita apenas o firmware correspondente; limpar pareamento é necessário na migração inicial, não a cada tentativa de envio.

O app registra as etapas e o resultado do último envio em `flash/latest.json`, na pasta de configuração (`~/.config/z-mapflow/flash/latest.json` no Linux com o caminho XDG padrão). O arquivo inclui compilação/alvo, volume, bytes recebidos pelo sistema, horários e o erro retornado para diagnóstico. Um registro pendente não comprova sucesso nem falha de programação. Timeouts USB do Linux e volume inacessível precisam ser investigados além da interface do app.

## Unidades USB no Windows

Coloque a metade conectada em bootloader e aguarde sua unidade UF2 aparecer no Explorador. O app descobre unidades locais pela API Win32 e confere `INFO_UF2.TXT` com a controladora selecionada. Se não aparecer, selecione manualmente a raiz da unidade, como `E:\`. Informe explicitamente a metade conectada: a unidade não identifica sozinha esquerda ou direita. A cópia é feita diretamente pelo aplicativo Windows, sem encaminhar USB para o Docker. A validação com teclado físico no Windows ainda está pendente.
