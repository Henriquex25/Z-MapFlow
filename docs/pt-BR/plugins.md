# Contrato de plugins de teclado — versão 1

Os plugins são incluídos no build e registrados no ponto de composição em `app.go`. Não é necessário carregamento dinâmico. O core não conhece a geometria, os índices dos encoders ou os nomes dos shields de um teclado.

## Implementação

Implemente `devices.KeyboardDevice`:

```go
type KeyboardDevice interface {
    GetIdentifier() string
    GetName() string
    GetDefaultLayout() models.KeyboardLayout
    Descriptor() models.Plugin
}
```

Registre a implementação em `devices.NewRegistry(...)`, junto dos outros plugins. Use `internal/devices/soflev2` como referência. Um teclado diferente é exercitado por `internal/firmware/plugin_test.go`, incluindo arquivos de hardware e módulo externo.

## Descriptor

| Campo | Responsabilidade |
| --- | --- |
| `contractVersion` | Atualmente `1`. |
| `id`, `version`, `name` | Identidade permanente, versão do plugin e nome exibido. |
| `keymapName` | Prefixo dos arquivos `.keymap` e `.conf`, conforme esperado pelo shield. |
| `keyCount` | Número de posições do matrix transform, incluindo cliques de encoders. |
| `positions` | Uma posição por índice ZMK: ID físico, índice, x/y, largura/altura, rotação e sensor opcional. As dimensões usam unidades de tecla; a rotação é em graus. |
| `width`, `height` | Área total do desenho, nas mesmas unidades. |
| `sensors` | Ordem dos encoders no hardware, IDs estáveis e índice físico de cada clique. |
| `variants` | Perfis de controladora/firmware, alvos e instruções de bootloader. |
| `zmkRevision`, `buildImage` | Revisão e toolchain padrão; a variante pode sobrescrever ambos. Fixar uma revisão/tag e uma versão de imagem compatíveis. |
| `config`, `overlay` | Kconfig e devicetree específicos do dispositivo. O overlay é anexado ao keymap. |
| `files` | Arquivos de texto adicionais, relativos à pasta de configuração, como `boards/shields/...`. Caminhos devem usar `/`. Não sobrescrever arquivos gerados pelo core. |
| `modules` | Dependências west adicionais: nome, URL HTTPS, revisão e importação opcional do manifest. |
| `bindingArities` | Labels de behaviors específicos do plugin e número de parâmetros (0–2). Não redefinir os builtins. |
| `actions` | Ações extras expostas na paleta: nome e código. |
| `capabilities` | Recursos declarados: `layers`, `macros`, `combos`, `hold-tap`, `tap-dance`, `encoders`, `bluetooth`, `display`, `pointing`. |

Cada variante pode informar `features` com funcionalidades específicas da revisão, como `layer-locking`. A ausência significa suporte não declarado; o core não o presume a partir de um SHA. A extensão é opcional no contrato v1. Cada variante informa ID, nome, `targets`, `bootloaderBoards`, `uf2Family` e instruções. Cada alvo informa ID, nome da metade, board, shield e nome do artefato `.uf2`. IDs e nomes de arquivos devem ser estáveis. `bootloaderBoards` contém identificadores procurados no `INFO_UF2.TXT`; isso identifica uma controladora compatível, sem determinar automaticamente a metade.

O registro rejeita contratos incompatíveis, plugins duplicados, geometria incompleta, índices duplicados e arquivos fora da pasta de configuração. O projeto salvo identifica a versão do plugin e rejeita incompatibilidades. Ao mudar o contrato ou um mapeamento, defina uma migração antes de aceitar arquivos antigos; não reinterpretar seus índices silenciosamente.

## Bindings e referências

`KeyAction.keymapIndex` é o índice real no matrix transform, independentemente da ordem dos elementos no array ou da posição visual. O gerador ordena por esse índice. Cada camada precisa ter todos os bindings e os mesmos sensores declarados no plugin.

Camadas possuem IDs próprios. Uma referência interna como `&lt @{layer_id} SPACE` é resolvida para o índice ZMK somente na geração. A paleta cria essas referências; remover camadas em uso é bloqueado. Códigos numéricos de camada não são a representação recomendada do projeto.

Macros e behaviors criados pelo editor usam IDs com prefixo `zm_`. O prefixo `zm_sensor_` fica reservado ao gerador. A validação cobre quantidade de parâmetros, referências inexistentes, ciclos entre recursos, consistência de cliques e estrutura do projeto. A compilação real continua sendo a verificação dos códigos e das opções disponíveis na revisão ZMK escolhida.

Hold-taps referenciam dois behaviors de zero ou um parâmetro, encaminhando um argumento a cada um. A definição e os argumentos de uso são distintos; `parameters` configura os padrões para novas atribuições. Macros aceitam até dois parâmetros e controles nativos; tap-dances e mod-morphs são bindings sem parâmetros. Propriedades e subnós nativos são preservados. A rotação do encoder é composta em um sensor-rotate por camada, com `tapMs` opcional; `triggersPerRotation` representa hardware e precisa coincidir entre camadas.

O projeto persistido usa schema 2. A migração de schema 1 mantém configurações históricas e recalcula a revisão sem alterar os dados de entrada. Não introduzir novos campos com mudança de significado em projetos antigos sem atualizar a migração.

## Limites atuais e validação de uma contribuição

O transporte de firmware implementado é UF2 por volume montado. Um teclado que exige outro protocolo precisa de um novo transporte no core, com sua seleção declarada pelo plugin.

Teste geometria e índices, layout padrão, geração de arquivos e compilação de cada alvo. Confira se os arquivos exportados e as instruções correspondem às controladoras. Faça a validação física de bootloader e flash no teclado real; testes de cópia usam pastas simuladas.

Após mudanças na API Go, regenere os bindings com `wails generate module`. Os tipos do frontend são derivados desses modelos. Não criar outra definição da geometria em React.

## Configuração adicional de build e idiomas

`Target.role` é opcional: `central`, `peripheral` ou `standalone`. O preset Studio USB usa esses metadados, sem inferir o papel pelo nome ou pelo lado do teclado. A extensão é compatível com o contrato v1; plugins sem papel declarado continuam oferecendo edição manual por alvo.

`Project.buildTargets` guarda snippets e argumentos CMake por `targetId`; board, shield e artefatos continuam pertencendo ao plugin. O gerador exporta `build.yaml` e o provedor local aplica snippets com `west -S` e os argumentos após `--`. Flags são delimitadas individualmente, com quoting próprio para o shell. Alterações são isoladas pelo snapshot de cada job.

`Project.headers` contém headers `.h` locais e dependências, com nomes relativos seguros. Eles não podem substituir arquivos do plugin. `SensorAction.inherited` indica herança da rotação na camada; o clique físico continua independente. Ausência desse campo mantém a geração histórica. Esses campos opcionais mantêm a leitura de projetos schema 2 existentes sem reinterpretar dados anteriores.

## Guia de implementação passo a passo

O [guia completo em inglês](../plugins) mostra como coletar os dados de hardware, criar o pacote, mapear posições e encoders, declarar variantes e alvos, registrar o dispositivo em `app.go`, testar geração/build/flash e abrir um PR. Plugins são incluídos no aplicativo; ainda não há instalação dinâmica. Não é necessário criar um componente de teclado em React.

## Posições sem switch e encoders opcionais

`Position.hidden: true` preserva um índice de matriz sem desenhar uma tecla inexistente, como nas quatro posições extras do Silakka54 Wireless. O binding continua presente no projeto e na exportação. Cada índice real continua exigindo exatamente uma posição.

Um encoder somente de rotação pode ter uma posição adicional com `keymapIndex: -1`, `sensorId` e um sensor com `clickKeymapIndex: -1` e `codeClick` vazio. Esse controle não aumenta `keyCount` e não aparece nos seletores de posições físicas. Não presumir onde está o clique: se estiver ligado à matriz, continua sendo uma tecla comum. Consulte o plugin Lily58.

`Plugin.disableSleep: true` declara que a controladora não oferece repouso profundo. Projetos novos iniciam com sleep desativado, o controle fica oculto, a validação rejeita ativá-lo e o gerador omite o timeout incompatível. Plugins anteriores mantêm seus padrões.

## Dongles e ajustes por alvo

Uma variante pode declarar um dongle central, vários periféricos e um ou mais alvos de reset por controladora. `Target.kind` aceita vazio/`keyboard`, `dongle` e `settings-reset`; `role` continua indicando o papel no transporte. O assistente genérico lista os dispositivos operacionais e acompanha os progressos de reset e firmware independentemente, combinando os envios nas compilações com retorno automático ao bootloader. Compartilhe o arquivo apenas entre dispositivos com a mesma placa compatível e família UF2. `Target.Controller` é um ID estável opcional de compatibilidade; sem ele, usa-se o nome da board. Cada controladora deve ter exatamente um reset correspondente, mesmo quando a família UF2 é igual. Inclua também resets necessários para retirar um dongle em migrações de retorno. O registro verifica a compatibilidade das boards e o assistente seleciona o reset pela controladora. Um dongle retirado de controladora desconhecida exige identificação antes do envio. A variante continua usando uma única família UF2; outras famílias ou protocolos precisam de implementação específica.

`Target.config` mapeia nomes `CONFIG_` obrigatórios para seus valores. O gerador aplica essas flags aos comandos locais e ao `build.yaml` exportado, elimina argumentos idênticos e rejeita valores contraditórios por alvo. A interface mostra esses ajustes apenas para leitura. Não inclua nesse mapa opções que o usuário deva poder alterar. O gerador Bluetooth reserva conexões/pareamentos para os periféricos declarados além dos perfis de host selecionados.

`Variant.files` fornece arquivos relativos seguros somente à variante ativa, combinados sobre `Plugin.files`. Caminhos externos e nomes de arquivos gerados são rejeitados. `Variant.overlay` é opcional: ausente herda o overlay do plugin; uma string vazia o remove. Isso preserva transforms/índices de sensores sem ativar GPIOs de encoders no dongle. Os campos são aditivos, sem alterar o schema de projetos ou os IDs antigos. Consulte o [guia do dongle Sofle](./guide/dongle).

## Sincronização opcional de status

Uma variante verificada pode declarar `peripheral-status-sync` em `features` e incluir o módulo comum de `internal/zmkmodules/statussync.Files()`. `Options.peripheralStatusSync` é opcional/falso por padrão e exige esse recurso; outras variantes o rejeitam. O gerador controla `CONFIG_ZMAPFLOW_STATUS_SYNC` e escolhe a tela receptora personalizada apenas com sincronização e Display ativos. Um central sem tela deve desativar `CONFIG_ZMK_DISPLAY_STATUS_SCREEN_CUSTOM` nas flags gerenciadas. Mantenha o perfil padrão anterior.

O módulo embutido usa APIs públicas da revisão ZMK fixada, snapshots de 20 bytes, escrita criptografada nos vínculos existentes e atualização inicial/após reconectar. Os arquivos exportados incluem o módulo Zephyr e suas fontes C, sem outra dependência west. Outras versões de Zephyr/LVGL e controladoras precisam de compilação e validação próprias. Consulte [a configuração](./guide/dongle#sincronizacao-opcional-de-camada-e-conexao).

## Fluxo obrigatório de migração de organização

Declare `pairing-migration` nas variantes compatíveis e inclua um alvo `settings-reset`. Cada dispositivo físico precisa de ID estável e papel central/periférico correto; gerencie as flags de papel em `Target.Config` para impedir overrides contraditórios. Os perfis comuns atual/legado do Sofle e o perfil com dongle implementam esse contrato. Um perfil com duas metades pode gerar três artefatos, exibindo apenas dois dispositivos para o firmware final.

O serviço compara IDs, papéis e tipos dos alvos operacionais, sem tratar o perfil salvo ou um alias da toolchain como prova de hardware instalado. O estado inicial vem de uma declaração explícita; tentativas/envios e recibos nativos ficam no progresso local. A limpeza obrigatória reúne dispositivos da origem, de uma migração parcial e do destino. Receptores retirados recebem apenas reset e saem da seleção de firmware final. Só compartilhe reset entre famílias UF2 compatíveis; famílias diferentes precisam de uma implementação dedicada e validada.

O backend salva a intenção antes da escrita USB. Compilações registradas com `resetBootloader` oferecem uma sequência por dispositivo: reconhecer seu reset/reinício ou a escolha explícita de ignorar a limpeza e instalar seu firmware final, preservando o progresso dos demais. Escritas incompletas não permitem reconhecimento. Incertezas na escrita final ficam pendentes para recuperação. Compilações antigas mantêm o bloqueio até limpar todos os dispositivos. A feature `sequential-reset-flash` exige reset compatível com `CONFIG_ZMAPFLOW_RESET_BOOTLOADER=y`; habilite somente nos alvos de reset e inclua o módulo `zmapflow-reset/` nos fontes gerados/exportados. O módulo observa o resultado real da limpeza e só solicita o bootloader em caso de sucesso. O app registra a remoção e o retorno USB sem ambiguidade separadamente de reconhecimentos manuais. Ele pausa para revisão e envio explícito do firmware final. O envio confirmado pelo sistema ou o reconhecimento de uma escrita incerta registra a conclusão. O modo escolhido e a recomendação de migração são independentes: FlashPlan.mode representa a operação, migration compara a arquitetura instalada com o destino. RestartGuide limpa apenas o progresso; PrepareDevice reinicia os passos do dispositivo selecionado. Marcas de conclusão são informativas e não bloqueiam repetir ou trocar dispositivos. Atualizações comuns sem limpeza mantêm o fluxo existente. O progresso local sobrevive a reaberturas e recompilações compatíveis; importações não estabelecem estado físico. Consulte `internal/flash/topology_test.go` e o [guia de migração](./guide/dongle#migracao-obrigatoria-e-retomada).

A identidade de migração também considera `Target.Controller`, sem confundir aliases de toolchain com troca física. Registros antigos são atualizados sem impor reset apenas pela adição desses metadados. Veja o perfil XIAO do Sofle e seu retorno pelo perfil atual.

## Checklist de validação para contribuidores

Copie esta lista para PRs de plugins. Informe **Passou**, **Falhou**, **Não testado** ou **Não se aplica** para cada item, identificando a revisão do teclado e a controladora. Compilação, cópia simulada e funcionamento físico são resultados diferentes; passar no CI não confirma o hardware.

| Verificação | Resultado / evidência |
| --- | --- |
| Ordem da matriz/transform e todos os índices conferem com fontes ZMK funcionais | |
| Geometria, tamanhos/ângulos dos polegares, limites e quantidade de teclas conferem | |
| Registro/projeto padrão validam; salvar/abrir e exportar/importar preservam bindings | |
| Todos os alvos board/shield compilam na revisão ZMK fixada | |
| Encoders: sentido de rotação, índices dos cliques e sensores opcionais | |
| Reset correspondente e instruções de bootloader para cada controladora | |
| Descoberta do volume UF2 e envio nos sistemas declarados | |
| Todas as teclas e ambas as metades produzem a saída esperada | |
| Pareamento, repouso/despertar e reconexão no hardware | |
| OLED, bateria, USB e Bluetooth funcionam quando anunciados | |
| Migração com dongle, recuperação/reset e sincronização opcional, se disponíveis | |
| Recursos incompatíveis bloqueados e combinações não testadas documentadas | |

Anexe logs de compilação, uma imagem do layout e um relato do teste físico. Se não tiver o hardware, informe isso e convide quem possui o modelo para testar; identifique o suporte experimental. Não inclua dados privados de pareamento nem logs de teclas sem revisá-los.

Os logs USB podem ser habilitados por alvo em **Configurações → Diagnóstico**. A orientação de atualização depende de IDs estáveis e papéis central/periférico corretos. Consulte o [diagnóstico](./guide/diagnostics).

### Contrato experimental do OLED vertical

A feature de variante `oled-portrait` está declarada apenas nos perfis Sofle com ZMK atual. Exige o módulo compartilhado de status, os snippets de layout/estilo e um SSD1306 monocromático de 128×32 com LVGL 9. O app renderiza um layout lógico de 32×128; alvos de dongle/reset sem tela não podem oferecer esses controles. `oled-rotate-180` permite inverter a varredura independentemente. A capability `display`, sozinha, não garante suporte vertical.

Os ajustes usam os snippets por alvo já existentes e são preservados no JSON/build.yaml. A compilação seleciona uma única tela customizada e omite os snippets verticais quando Display está desligado. O periférico comum exibe apenas conexão/bateria; camada e saída remotas exigem sincronização. Valide pixels, atualizações parciais, as duas polaridades monocromáticas, limites do texto e rolagem; teste a orientação no hardware antes de declarar suporte físico. Veja o [teste emulado do display](https://github.com/Henriquex25/Z-MapFlow/tree/main/internal/zmkmodules/statussync/testdata/display).
