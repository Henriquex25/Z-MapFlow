# Configuração ZMK e idiomas

As configurações são organizadas nas abas **Teclado e firmware**, **Aplicativo** e **Diagnóstico**. Preferências do aplicativo são locais; opções de firmware pertencem ao projeto. Para habilitar logs USB e capturar a porta serial, consulte o [diagnóstico](./diagnostics).

## Importar uma configuração

Selecione o teclado/variante e abra seu `.keymap`. O aplicativo procura também o `.conf` de mesmo nome, headers `.h` locais e o `build.yaml` próximo. A geometria e ordem física das teclas vêm do plugin.

Camadas, encoders, macros e comportamentos são carregados. Ausência de configurações de encoder em uma camada preserva a herança. O importador não muda seu repositório original.

Includes locais `.dtsi`, condicionais e defines com parâmetros no próprio keymap exigem expansão prévia. Não há importação integral de qualquer repositório ZMK. A edição avançada preserva propriedades e subnós que não possuem formulário dedicado, sujeitos à validação do compilador.

A exportação `.keymap` inclui `.conf`, `build.yaml`, headers e arquivos auxiliares do plugin, inclusive snippets e código do OLED. Esse botão exporta fontes ZMK em vários arquivos; para um único ZIP com as preferências do app, use **Exportar → Configurações completas (.zip)**. Os nomes dos combos e das camadas condicionais acompanham o `.keymap` em um comentário de metadados, sem mudar o firmware. Preserve esse comentário ao editar externamente. Arquivos antigos sem metadados reaproveitam nomes do projeto salvo local quando os IDs correspondem; sem uma fonte contendo esses nomes, o app não consegue recuperá-los. Mantenha esses arquivos juntos ao usar a configuração fora do app. A exportação não substitui o manifesto West existente; repositórios externos ainda precisam das dependências do plugin e da revisão ZMK indicada.

## Flags e transportes

Em **Configurações → Aplicativo → Compilador do firmware**, escolha Docker (padrão) ou **Integrado (experimental)** para este computador. A compilação integrada está disponível no aplicativo para os perfis nRF52840 compatíveis de Linux/Windows e continua experimental. O próprio app baixa e verifica as ferramentas privadas após a confirmação do primeiro download; esse método dispensa Docker e pasta de pacotes preparados. Consulte o [experimento de ambientes](../../native-environments) para instalação, gerenciamento de espaço e limitações atuais. Essa preferência não altera as opções de firmware do projeto; na exportação completa, acompanha as preferências do aplicativo. Com estes pacotes iniciais, compilações com ZMK Studio/nanopb ou módulos externos ainda precisam de Docker.

O painel do compilador agrupa tamanhos de download/disco e ações; os identificadores técnicos ficam em **Detalhes do compilador**. A seleção manual de pacotes locais é reservada aos protótipos não publicados dos mantenedores; o app gerencia os downloads e a pasta de instalação.

A preparação do compilador mostra progresso em bytes no download, na verificação e na extração. As demais etapas mostram um indicador de atividade. No Windows, os arquivos gerados usam automaticamente uma pasta temporária curta quando necessário; as ferramentas instaladas e o cache do runtime continuam sendo reutilizados quando compatíveis.

O método de compilação é salvo separadamente do projeto do teclado. Salve as alterações nas flags antes de fechar o app. Se o projeto restaurado for incompatível com a preferência integrada salva, o seletor pede um método compatível; a compilação fica bloqueada até ajustar a configuração ou escolher Docker.

Na aba **Configurações**, ajuste as opções disponíveis e as flags Kconfig adicionais, por exemplo `CONFIG_ZMK_STUDIO=y`. O preset Studio USB configura o alvo central e o snippet necessário; revise a compatibilidade da sua controladora.

Snippets e argumentos CMake pertencem a cada alvo da matriz de compilação. O USB para digitação e o transporte USB do Studio são recursos distintos; use as opções apropriadas à revisão ZMK e ao hardware. Consulte a [documentação oficial ZMK](https://zmk.dev/docs) para dependências específicas.

## Escolher o idioma das teclas

Abra a aba **Idiomas** da paleta e use o seletor **Idioma das teclas**, exibido somente nessa aba. Escolha **US / ANSI**, **Português (Brasil) — ABNT2** ou um header importado anteriormente. A mesma seleção está em **Configurações → Layout do sistema operacional**.

Para ABNT2, selecione Português e a paleta abre **Idiomas** com os caracteres incluídos, como `Ç`. Arraste um caractere para uma tecla ou clique nele e depois no destino. A busca aceita caracteres ou nomes de aliases. As atribuições existentes mantêm seus códigos ao escolher outro idioma.

### Adicionar outro idioma

1. Abra **Idiomas → Encontrar idiomas**. O navegador abre os [headers do ZMK Locale Generator](https://github.com/joelspadin/zmk-locale-generator/releases/latest). Baixe o `.h` correspondente ao layout de teclado configurado no seu computador.
2. Use **Adicionar idioma (.h)** na paleta e selecione o arquivo. Mantenha eventuais headers locais dos quais ele depende na mesma pasta durante a importação.
3. O app seleciona o header importado e mostra seus aliases. Arraste-os ao teclado. Quando o header identifica explicitamente um caractere, o app pode exibir esse símbolo; caso contrário, exibe o nome do alias.

Os arquivos e includes ficam no projeto e acompanham a exportação do keymap e a compilação do firmware. **Configurações → Headers e idiomas** permite criar ou editar um header como opção avançada. Arquivos existentes com conteúdo diferente são recusados na importação.

Configure o mesmo layout de teclado no sistema operacional. O app não altera essa configuração: [o ZMK envia códigos interpretados pelo computador](https://zmk.dev/blog/2024/01/05/zmk-tools#zmk-locale-generator).

**O idioma da interface é independente:** inglês ou Português Brasil em **Configurações → Aplicativo** altera os controles do app. Ele não habilita ABNT2, não altera bindings e não traduz nomes de camadas ou macros criados pelo usuário.

## Orientação do OLED

No Sofle v2, abra **Configurações → Layout do sistema e recursos → Orientação do OLED** e ative **Girar OLED Direita em 180°** para virar a tela direita na sua direção. A esquerda pode ser girada independentemente. As duas opções começam desativadas e estão disponíveis nos perfis atual e ZMK 0.3, **com ou sem dongle USB central**. Habilite **OLED com status** para alterar a orientação; desativar o display preserva suas escolhas.

Salve, recompile e grave a metade escolhida. Alterar somente a orientação não exige limpar o pareamento. O layout horizontal, as cores e os tamanhos das fontes são preservados; a rotação não acrescenta informações que o perfil escolhido normalmente não exibe.

A orientação fica salva por alvo de build no projeto e no `build.yaml` exportado, e permanece ao trocar entre perfis Sofle compatíveis. Mudar a central/controladora ainda pode exigir o [fluxo separado de limpeza de pareamento](./dongle); alterar apenas a orientação não modifica essa organização.

## Bluetooth e energia

Em **Configurações → Bluetooth e energia**, **Inatividade para repouso (minutos)** define o tempo sem atividade antes do repouso automático. Por exemplo, `15` representa 15 minutos e `1.5` representa 90 segundos. O intervalo aceito continua sendo de um segundo a 24 horas, com suporte a frações de minuto.

O backend valida o valor e converte para milissegundos no projeto salvo e em `CONFIG_ZMK_IDLE_SLEEP_TIMEOUT` do ZMK. Abrir um projeto ou importar um `.conf` preserva o valor exato em milissegundos, mesmo quando ele não corresponde a minutos inteiros. Ative **Repouso automático** para usar esse tempo.

Com dongle central, esses controles passam a se chamar **Repouso automático das metades** e **Inatividade das metades para repouso (minutos)**. O receptor permanece acordado por padrão. O repouso opcional dele é independente e fica em [Opções do dongle](./dongle); ativá-lo na bateria em um receptor sem tecla para despertar pode exigir reset físico para voltar a usá-lo.

## Editar combos, macros e comportamentos

Combos, macros, comportamentos e regras de camadas condicionais começam recolhidos. O nome e as ações do cabeçalho continuam disponíveis. Use a seta para expandir um recurso; os demais mantêm seu estado. A abertura e o fechamento são animados, respeitam a preferência de movimento reduzido e mantêm o cabeçalho parado. Um campo incompleto inválido mantém o cartão aberto até a correção, para não esconder erros de salvamento.

Para um combo, expanda o cartão e selecione pelo menos duas posições no desenho do teclado. Em **Ação do combo**, escolha um **Comportamento** e depois seus parâmetros:

- **Pressionar tecla (&kp):** clique no slot de tecla e escolha na paleta, ou digite um atalho válido em **Parâmetro avançado**.
- **Macros / Comportamentos:** escolha uma macro ou comportamento criado no projeto. Os parâmetros de uso aparecem quando necessários.
- **Entrar no bootloader (&bootloader):** não exige parâmetros, portanto não aparece campo de tecla.

Ações indisponíveis no teclado, inválidas ou recursivas ficam desabilitadas. Arrastar da paleta e o código ZMK avançado continuam disponíveis. Nas etapas de macros, o lápis abre o dropdown de ação e os slots de parâmetros; ações internas de comportamentos usam os mesmos controles, respeitando seus limites. Os checkboxes de camada restringem a ativação do combo; nenhuma selecionada significa todas.

Para o bootloader do dongle, veja [o atalho por combo](./dongle#entrar-no-bootloader-do-dongle-com-um-combo).

### Buscar comportamentos e escolher parâmetros

Clique no seletor de comportamento e digite um nome, código ou grupo, como `bootloader` ou `Macros`. Use as setas e Enter, ou clique em um resultado. Escape cancela a busca; apenas digitar não altera o binding. Listas longas exibem somente as opções visíveis. O campo opcional **Parâmetro avançado** aceita atalhos validados, como `LC(A)`.

Campos de teclas e parâmetros de lista usam slots ligados à paleta inferior, filtrada para o argumento selecionado. O tipo de ação continua sendo escolhido em dropdown; a entrada de texto avançado é opcional. Consulte [escolher ações e parâmetros](./getting-started#escolher-acoes-e-parametros).

## OLED vertical (experimental)

![Configurações de layout do OLED e identificação da camada](/images/z-mapflow-oled-settings.png)

![OLED vertical com texto menor, USB compacto e periféricos conectados/desconectados](/images/z-mapflow-portrait-oled.png)

Firmware emulado, ampliado para facilitar a leitura; a aparência no OLED físico ainda precisa de teste.

Nos **perfis Sofle v2 com ZMK atual**, cada metade também possui o seletor **Layout do OLED** em **Configurações → Teclado e firmware → Orientação do OLED**. Escolha **Vertical · 32×128** para o SSD1306 padrão de 0,91 polegada e 128×32 pixels. O perfil ZMK 0.3 mantém apenas horizontal/180°; os demais plugins ainda não oferecem o modo vertical.

A tela vertical mantém o tema monocromático e usa tamanho nominal de 14px em todos os campos. O texto usa uma fonte bitmap estreita, derivada da UNSCII do LVGL, com avanço de 8px por caractere; os ícones padrão do ZMK vêm da Montserrat 14. Assim, BASE e 100% ocupam os 32 pixels sem rolar. A ordem é sempre bateria, porcentagem, conexão/estado e camada. O texto um pouco mais baixo mantém o avanço de 8px e dá mais espaço entre os elementos: os intervalos são de 5px, ou 2px ao mostrar nome e número para acomodar sete linhas sem cortar os caracteres. O Bluetooth usa duas linhas de conexão/perfil: o X substitui o check na mesma linha ao desconectar. O USB usa apenas uma linha e aproxima a camada, sem deixar um espaço vazio; bateria e conexão mantêm suas posições. Escolha **Nome da camada**, **Número da camada** ou **Nome e número abaixo** por metade. Os números usam os índices do app, começando em zero. A rolagem é ativada apenas quando o texto ultrapassa a largura disponível e reinicia ao chegar ao fim; atualizações sem alteração de texto não reiniciam essa rolagem. O sentido vertical padrão foi ajustado após o teste no Sofle. **Inverter OLED vertical …** gira o modo vertical em mais 180°; no modo horizontal, a opção mantém o rótulo **Girar OLED … em 180°**. A fonte estreita mantém quatro caracteres por linha. Os símbolos preservam suas proporções, portanto desenhos diferentes podem ter larguras visuais diferentes mesmo no mesmo tamanho nominal.

Com dongle central, ative **Sincronizar camada e conexão com as metades** para exibir a camada e a saída do dongle. Sem sincronização, o periférico mostra apenas a própria bateria e os ícones de conexão split, sem mensagens Connected/Waiting for central nem inventar a camada ou a saída do central. A metade central mostra sua camada/saída local normalmente. A sincronização mantém o limite existente do nome de camada transmitido; essa mudança não aumenta o pacote.

Salve, recompile e grave a metade alterada; mudar só o layout não exige limpar o pareamento. Ao ativar a sincronização pela primeira vez, atualize dongle e metades como no [guia do dongle](./dongle). Desativar o display preserva orientação e estilo. Trocar para um perfil sem suporte vertical remove esses ajustes.

O modo usa rotação dos pixels por software e está **pendente de teste no OLED físico**. Testes de pixels, emulação e compilação não comprovam contraste, direção de leitura ou qualidade da rolagem no dispositivo. O modo horizontal continua disponível como alternativa.

## Transferir configurações entre computadores

Use os botões **Exportar** e **Importar** na barra lateral direita.

**Exportar** abre uma modal com duas opções:

- **Configurações completas (.zip):** projeto do teclado (layout, macros, combos, comportamentos, flags de firmware, variante com central/dongle, ajustes por alvo e headers personalizados), idioma da interface e preferência de compilador, inclusive **Integrado**. Inclui as edições válidas atuais, mesmo ainda não salvas.
- **Keymap ZMK (.keymap):** layout e configuração de firmware, com os arquivos auxiliares necessários, mantendo as preferências do aplicativo fora da exportação. Não há exportação avulsa de JSON.

**Importar** abre um único seletor de arquivos. Um `.keymap` importa apenas o projeto do teclado, mantendo as preferências do aplicativo; o app também procura seus arquivos auxiliares. Um `.zip` é validado como pacote completo do Z-MapFlow antes da confirmação e da aplicação. A importação de keymap sempre apresenta uma confirmação com teclado, variante e quantidades de camadas/recursos, avisando que é preciso salvar depois. Até salvar, **Descartar alterações** restaura o projeto aberto antes da primeira importação pendente, incluindo edições que já estavam em andamento. O projeto importado de um ZIP completo já fica salvo; a confirmação informa que essa aplicação é imediata.

O ZIP contém somente `manifest.json`, `project.json` e `preferences.json`. Não inclui firmwares compilados, logs, caches, ferramentas baixadas, caminhos específicos da máquina, permissões para download nem registros do hardware já gravado. Atividade dos convites de apoio e estado temporário do editor (aba selecionada, zoom, cartões abertos) também continuam locais. Transferir configurações nunca compila nem grava um dispositivo.

Antes da confirmação, a importação verifica plugin, versão do plugin, variante de hardware, referências do projeto e receita das fontes geradas. Se o plugin não existir ou o projeto for incompatível, exibe um aviso: ignora todo o projeto do teclado, mantém o projeto atual e permite importar as preferências compatíveis do aplicativo. Preferências de idioma/compilador não suportadas são ignoradas independentemente. ZIP corrompido ou formato de arquivo não suportado é recusado antes de aplicar alterações. Os itens ignorados aparecem na confirmação e no resultado. Uma importação parcial **não** deixa as receitas dos teclados iguais.

O projeto importado com sucesso já fica salvo. Antes da substituição, o projeto atual (incluindo edições válidas ainda não salvas) e as preferências são gravados em `settings/previous-settings.zip` dentro da pasta de dados do aplicativo. O caminho aparece após a importação; importe esse ZIP para recuperar o estado anterior. Apenas a cópia de recuperação mais recente é mantida.

A preferência pelo compilador integrado acompanha a transferência, sem ferramentas nem autorização para baixá-las. Os pacotes são escolhidos para o sistema operacional de destino; no mesmo sistema, o pacote fixado é preservado. Ambientes incompatíveis ficam explicitamente indisponíveis, sem troca silenciosa para Docker. Em um computador novo, continua valendo o fluxo normal de preparação/download.

Use versões compatíveis do app e dos plugins nas duas máquinas. O arquivo verifica se o projeto gera a mesma receita de fontes, incluindo revisão ZMK e imagem de compilação. Isso não promete binários idênticos byte a byte entre sistemas operacionais ou toolchains diferentes. Para transferir novas alterações, exporte e importe novamente: é uma transferência manual, sem mesclagem automática nem servidor de sincronização.

## Alterações ainda não salvas

Uma bolinha âmbar aparece ao lado do seletor de teclado, na parte superior, enquanto houver alterações, um layout novo ainda não salvo ou campos inválidos pendentes. Pare o mouse sobre ela para ver o aviso; o indicador também pode receber foco pelo teclado. Não há faixa nem texto persistente ocupando o editor.

Após importar um keymap, o tooltip informa que o layout ainda não foi salvo e orienta usar **Salvar** na barra lateral. A bolinha desaparece ao salvar com sucesso ou descartar as alterações. Uma falha ao salvar mantém o indicador e a possibilidade de recuperar o projeto anterior. Se esse projeto anterior já tinha edições não salvas, elas continuam pendentes após descartar a importação.

## Clonar macros, combos e comportamentos

O cabeçalho de cada item tem o botão **Clonar**, disponível mesmo com o cartão recolhido. A cópia aparece logo após o original, com um ID novo e um nome distinto (`(cópia)`, `(cópia 2)` etc.). Tempos, ações, parâmetros, posições de ativação e referências às camadas são preservados. Editar a cópia não modifica o original nem a configuração salva; salve o projeto para manter as cópias.

Definições de comportamento podem ser clonadas independentemente. Personalizações globais, como `&sk`, continuam únicas: o botão Clonar fica desabilitado com uma explicação. Crie uma nova definição para ter uma configuração atribuível separadamente. Labels de subnós nativos e suas referências internas recebem novas identidades na definição clonada, preservando referências externas.
