# Relatório de Engenharia Reversa — AULA WebHID Driver (`https://hed.aulacn.com/`)

## 1. Resumo Executivo

O alvo analisado (`https://hed.aulacn.com/`) é o configurador web (**WebHID**) oficial para teclados magnéticos Hall Effect da **AULA (狼蛛 / Suoai)** — especificamente os modelos **WIN 60 HE**, **WIN 68 HE** e **KP-TE153** baseados em MCU **Artery AT32** (`VID 0x2E3C`, `PID 0xC365`).

A análise estática do código-fonte desofuscado e a inspeção da captura de rede em runtime revelaram que:

1. **Plataforma White-Label OEM/ODM (`iLLumiPC`)**: O site é uma aplicação 100% estática (HTML/CSS/JS puro, sem framework SPA e sem API backend própria de configuração) compartilhada por **17+ marcas** de teclados magnéticos (AULA/Suoai, Kzzi, Wraith, QwertyKey, VARO, Machenike, Fantech, Cidoo, KlasseGear, Keycool, Silver Monkey, etc.). A marca, tema, idioma padrão e filtros WebHID são selecionados dinamicamente a partir de `window.location.hostname`.
2. **Protocolo WebHID Proprietário de 64 Bytes**: Toda a comunicação com o teclado ocorre via `navigator.hid` usando `usagePage: 0xFF1B`, `usage: 0x0091` e **Report ID `0x01`** com payloads de **63 bytes** (`0x3F`, totalizando 64 bytes no barramento USB). Foram mapeados **17 comandos HID** cobrindo identificação, heartbeat/bateria, iluminação RGB (principal, lateral e por tecla), remapeamento (camada principal e Fn), macros, atuação Hall Effect / Rapid Trigger, calibração, polling rate (até 8 kHz), teclas avançadas (DKS, MT, TGL, RS, RKRT), SOCD/PRCS, seleção de switches magnéticos, deadzone e modo GamePad.
3. **Sem Flashing DFU no Navegador**: Atualizações de firmware não são gravadas via WebHID. O app consulta `../config/firmware.json` e baixa um pacote `.rar` (`../config/firmware/<file>`) usando `window.showSaveFilePicker`. Da mesma forma, o modo *Musical Rhythm* baixa um executável Windows (`../plug/MusicalRhythm_Installer_V1.00.05.exe`).
4. **Telemetria e Session Replay Embutidos**: Além do configurador, a página carrega dois scripts de monitoramento de origem Baota/BT-Panel (`/bt-stats.js` com payload criptografado via RSA para `/bt-stats.gif`, e `/bt-replay.js` empacotando **`rrweb`** para gravação de sessão DOM enviada via `sendBeacon` para `/bt-stats-replay`).

---

## 2. Escopo, Evidências e Metodologia

### 2.1 Fontes de Evidência

| Tipo | Artefato / Evidence ID | Descrição |
| :--- | :--- | :--- |
| **Runtime (Captura de Navegador)** | `capture_evidence.json` (`ev_b0934d892515616078de2c873f2fe2d7639e6a9e31c3765a1ced038994c23ff0`, `ev_cf10193cdb7aa1e0467bf7f768731a368f8b3149dd83b5e5692776a3db821310`, view `ev_96da42372d0c77344fa10bc660190c4ac0e0d7f29cf35fe3951016723c7d9596`) | Carregamento real de `https://hed.aulacn.com/` em Chromium 158 (55 requisições, 54 respostas HTTP 200, 1 `net::ERR_ABORTED` em `image/icon_interchange.png`). |
| **Estático (Ativos Extraídos)** | `extracted/index.html`, `extracted/css/mainIndex8.min.css`, `extracted/config/{device,keys,language}.json`, `extracted/bt-{stats,replay}.js`, `extracted/js/*.min.js` | Ativos exatamente como servidos pelo host. |
| **Estático (JS Desofuscado)** | `deobfuscated/{agreement,wmIndex,variable,gamePadKey,themes,language,clearCache}.js` | Todos os 7 bundles ofuscados com `javascript-obfuscator` restaurados para código legível. |

### 2.2 Distinção entre Observações, Inferências e Limitações

- **Observações em Runtime**: Carregamento da página inicial, scripts, CSS, imagens e `fetch` de `config/language.json`, `config/keys.json` e `config/device.json`.
- **Observações Estáticas**: Estrutura completa dos pacotes WebHID, offsets de bytes, bitmasks, endpoints pós-conexão (`config/keys/<product>.json`, `config/firmware.json`, `config/firmware/<file>`, `plug/MusicalRhythm_Installer_V1.00.05.exe`) e comportamento de `bt-stats.js` / `bt-replay.js`.
- **Limitações / Não Observado em Runtime**: Nenhum teclado físico esteve conectado durante a captura do navegador. Portanto, os pacotes WebHID documentados abaixo derivam de **análise estática completa** de `agreement.js` e `wmIndex.js`, e não de captura ao vivo no barramento USB/HID. Os arquivos `config/firmware.json` e `config/keys/<product>.json` são requisitados apenas após a seleção de um dispositivo HID e não constam na captura passiva inicial.

---

## 3. Arquitetura do Frontend e Plataforma White-Label

### 3.1 Inventário de Scripts

| Arquivo (`extracted/js/` → `deobfuscated/`) | Tamanho (desofuscado) | Responsabilidade |
| :--- | ---: | :--- |
| `variable.js` | 11,9 KB | Modelos de dados (`ProfileSet`, `Profile`, `Trigger`, `Key`, `Light`, `AdvancedKey`, `Prcs`, `Step`, `Macro`, `MacroKey`, `Switch`, `Color`, `Device`, `KeySet`), estado global e SEO dinâmico para `varosoftware.com`. |
| `gamePadKey.js` | 15,5 KB | Tabelas de mapeamento para emulação de controle analógico (`gamePadClasical`: 33 entradas, `code1=0x18`; `gamePadXbox360`: 25 entradas, `code1=0x19`). |
| `themes.js` | 27,9 KB | `ThemeManager` com 7 temas (`light`, `dark`, `blue`, `green`, `mile_red`, `smx`, `tryhard`) aplicados via variáveis CSS em `<style id="dynamic-css-variables">`. |
| `wmIndex.js` | 245,3 KB | Controlador principal: Web Component `<wm-slider>`, detecção de marca por domínio, lista de filtros WebHID, descoberta inicial (`initDevice` com CMD `0x0D`), inicialização de estado, UI completa, gestão de perfis em `localStorage` e atualização de firmware. |
| `agreement.js` | 69,3 KB | Camada de protocolo WebHID (`协议` = *agreement/protocol*): parser central `readHidData()` em `hidDevice.oninputreport` e todas as funções `sendReport(0x01, ...)`. |
| `language.js` | 5,7 KB | Carregamento de `../config/language.json`, resolução `i18n` (10+ idiomas: `en`, `zh-cn`, `kr`, `jp`, `tr`, `pt-br`, `ar`, `de`, `es`, `pl`, `fr`) e overrides de terminologia por marca (`curCompany`). |
| `clearCache.js` | 8,3 KB | Utilitário `CacheCleaner` (limpa `localStorage`, `sessionStorage`, cookies, IndexedDB e Service Worker caches). |

### 3.2 Ofuscação Aplicada

Todos os 7 arquivos JS da aplicação foram protegidos com `javascript-obfuscator`:
- Tabela de strings codificada em Base64 customizado com rotação aritmética auto-executável.
- Anti-debug/silenciamento de console: substitui `console.log`, `warn`, `info`, `error`, `exception`, `table` e `trace` por stubs ligados via `Function("return (function() {}.constructor('return this')())")`.
- Nomes de funções globais e propriedades de classes (`Profile`, `readHidData`, `setAnyTriggerValue`, etc.) foram preservados, permitindo reconstrução semântica integral.

### 3.3 Roteamento Multi-Marca por Hostname (`wmIndex.js`)

Na inicialização (`DOMContentLoaded`), `wmIndex.js` inspeciona `window.location.hostname` para restringir `curCompany` e o filtro WebHID `filters`:

| Substring do Hostname | `curCompany` / Lista | Título / Marca | VID:PID Permitidos (`usagePage: 0xFF1B, usage: 0x91`) |
| :--- | :--- | :--- | :--- |
| `aulacn.com` | `suoai` | 狼蛛在线驱动系统 (AULA) | `0x2E3C:0xC365` |
| `kzzi.com` | `kzzi` | kzzi | `0x0416:0x7402`, `0x2E3C:0xC365` |
| `wraith.software` | `mile_wraith` | Wraith | `0x2E3C:0xC365` |
| `qwertykey.eu` | `mile_qwerty` | Qwerty | `0x2E3C:0xC365..0xC368` |
| `varosoftware.com` | `mile_varo`, `mile_varo_ultra` | VARO SW | `0x0416:0x7372`, `0x2E3C:0xC365`, `0x117F:0x4006` |
| `storia-set-up.com` | `storia` | Storia-set-up | `0x0416:0x7372` |
| `qmk.center` | `gaopan`, `gaopan_kuanglin`, `gaopan_yenkee`, `gaopan_magnet` | QMK | `0x2E3C:0xC365` |
| `machenike.com` | `fengrun_machenike` | MachenikeDriver | `0x2E3C:0xC365` |
| `ess75.pressplayid.com` | `mile_essential` | Essential75 HE by Press Play | `0x2E3C:0xC365..0xC368` |
| `fantechworld.com` | `sanpin_fantech` | FANTECH | `0x2E3C:0xC365` |
| `tryhard-software.com` | `tryhard_software` | Tryhard (`keysFr.json`) | `0x2E3C:0xC365` |
| `silvermonkey.com` | `minghuaxin_smx` | SMX Software | `0x2E3C:0xC365` |
| `glick` | `sanpin_glick` | glick | `0x2E3C:0xC365` |
| `cidoo` | `mile_cidoo` | Cidoo | `0x2E3C:0xC365..0xC368` |
| `keyboard.klassegear.software` | `klassegear` | klassegear | `0x2E3C:0xC366..0xC368` |
| `nsycagaming.com` | `sanpin_nsycagaming` | nsycagaming | `0x2E3C:0xC365` |
| `keycool.vip` | `keycool` | keycool | `0x2E3C:0xC365` |
| *(fallback / outros)* | `""` (exclui `sanpin_glick`) | `iLLumiPC` | Todos os 25 pares VID:PID padrão |

**Lista completa de VID:PID no filtro padrão `iLLumiPC` (`wmIndex.js:1161-1214`)**:
- `0x0416` (Nuvoton): `0x7000`, `0x7372`, `0x7402`, `0x7472`, `0x7474`, `0x7500`, `0xC345` *(teclado mecânico sem Hall Effect — oculta abas Trigger/PRCS/Advanced)*, `0xC375`
- `0x17EF` (Lenovo): `0x61D4`, `0x61D6`
- `0x2E3C` (Artery Technology / AT32): `0x7500`, `0x7501`, `0x7502`, `0x7503`, `0x7505`, `0xC365` *(teclado padrão)*, `0xC366` *(modo GamePad Xbox360)*, `0xC367` *(modo GamePad Classical)*, `0xC368`, `0xC369`, `0xC370` *(wireless/bateria)*, `0xC371` *(wireless/bateria)*
- `0x117F`: `0x4006` *(duplicado no array)*
- `0x34D3`: `0x5301`
- `0x24AE` (Rapoo): `0x187B`

### 3.4 Dispositivos Declarados em `https://hed.aulacn.com/config/device.json`

| Modelo (`name`) | Produto (`product`) | VID / PID | Empresa (`company`) | Dimensões UI (`width × height`) | RGB (`hasLight`) |
| :--- | :--- | :--- | :--- | :--- | :---: |
| `WIN 60 HE` | `SI2825HEARGB` | `0x2E3C` / `0xC365` | `suoai` | `587 × 217` | Sim |
| `WIN 68 HE` | `SI2828HEARGB` | `0x2E3C` / `0xC365` | `suoai` | `625.5 × 217` | Sim |
| `WIN 60 HE` | `SI2825KZHEARGB` | `0x2E3C` / `0xC365` | `suoai` | `587 × 217` | Sim |
| `WIN 68 HE` | `SI2828KZHEARGB` | `0x2E3C` / `0xC365` | `suoai` | `625.5 × 217` | Sim |
| `KP-TE153` | `SI2851UKKZHEARGB` | `0x2E3C` / `0xC365` | `suoai` | `625.5 × 217` | Sim |

---

## 4. Endpoints HTTP, Firmware e Telemetria

### 4.1 Endpoints da Aplicação

| Método | URL / Caminho | Tipo de Evidência | Finalidade |
| :--- | :--- | :--- | :--- |
| `GET` | `https://hed.aulacn.com/` | Runtime (200) | Documento principal HTML (`index.html`). |
| `GET` | `/css/mainIndex8.min.css?v=1781169884280` | Runtime (200) | Folha de estilos principal. |
| `GET` | `/js/{variable,gamePadKey,themes,wmIndex,agreement,language,clearCache}.min.js?v=1781169884280` | Runtime (200) | Lógica do aplicativo e protocolo WebHID. |
| `GET` | `/config/language.json` | Runtime (200) | Dicionário i18n completo (~178 KB). |
| `GET` | `/config/keys.json` | Runtime (200) | Catálogo de teclas remapeáveis (`Default`, `Expand`, `Special`, `KeyboardLight`). |
| `GET` | `/config/device.json?t=<unix_sec>` | Runtime (200) | Lista de produtos suportados neste host (cache-busting por segundo). |
| `GET` | `/config/keys/<product>.json?t=v1` | Estático (`wmIndex.js:803`) | Mapa físico de teclas (coordenadas `x, y, width, height`, `index`, `hidCode`, layout `us`/`uk`/`jp`) para o `product` retornado pelo CMD `0x0D`. |
| `GET` | `/config/keysFr.json` / `/config/keysTr.json` | Estático (`wmIndex.js:2235`) | Tabelas de teclas alternativas para `tryhard` (FR) e `QK75CHEARGB` (TR). |
| `GET` | `/config/firmware.json` | Estático (`wmIndex.js:168`) | Manifesto de versões de firmware (`{ device: [{ product, version, file }] }`), consultado imediatamente após inicialização e novamente após 5 s. |
| `GET` | `/config/firmware/<file>` | Estático (`wmIndex.js:182`) | Download em streaming do pacote de atualização `.rar` (`Firmware Update Tool`) salvo no disco via `window.showSaveFilePicker()`. |
| `GET` | `/plug/MusicalRhythm_Installer_V1.00.05.exe` | Estático (`index.html:969`, `wmIndex.js:1549`) | Instalador Windows do plugin auxiliar de áudio/FFT para o modo de iluminação *Musical Rhythm*. |

> **Persistência Local**: Perfis do usuário (5 perfis em `ProfileSet`) são serializados em JSON (convertendo `Map` para arrays via `replacer`) e armazenados em `localStorage.getItem(curDevice.product)`. Não existe sincronização em nuvem nem autenticação de usuário.

### 4.2 Scripts de Telemetria e Gravação de Sessão (BT-Panel / Baota)

Inseridos no final de `<head>` em `index.html:72`:

1. **`/bt-stats.js?site=e05bbff7-f331-4d6b-8b9b-a2e88157576d&version1`** (observado em runtime, HTTP 200):
   - Coleta resolução de tela, idioma, referrer, cliques, tempo de permanência (`page_leave`) e navegações `history.pushState`/`replaceState`.
   - Grava cookies `ANACCOUNT` (365 dias) e `ANASID` (sessão).
   - Encripta payloads usando uma chave pública RSA-2048 embutida (`Z = "MIIBIjANBgkqhkiG..."`) e transmite para **`/bt-stats.gif`** (com fallback de erros JS via `new Image().src = "/bt_error.gif?..."`).
2. **`/bt-replay.js?site=e05bbff7-f331-4d6b-8b9b-a2e88157576d`** (observado em runtime, HTTP 200, 186 KB):
   - Empacota a biblioteca **`rrweb`** para gravação completa de mutações DOM e interações da sessão.
   - Consulta **`/bt-replay-config?site=...`** e envia lotes (a cada 100 eventos ou em `visibilitychange`/`pagehide`) via `navigator.sendBeacon` (`application/json`) para **`/bt-stats-replay`**.
   - Configurado com `maskAllInputs: true` e bloqueio de elementos com classe `.bt-replay-block`.

---

## 5. Especificação do Protocolo WebHID

### 5.1 Camada de Transporte e Enquadramento (Framing)

- **Interface HID**: `usagePage = 0xFF1B`, `usage = 0x0091`. Em `initDevice()`, o driver percorre `device.collections` e abre o dispositivo cuja coleção possui `inputReports.length > 0 && outputReports.length > 0`.
- **Report ID**: Sempre **`0x01`** (`hidDevice.sendReport(0x01, data)` e `reportId === 0x01` no evento `oninputreport`).
- **Tamanho do Payload**: **`63` bytes (`0x3F`)** passados à API WebHID (64 bytes no pacote USB HID somando o Report ID `0x01`). *(Exceção: `getSleepTimer()` aloca apenas 6 bytes).*
- **Formato Geral do Cabeçalho (Bytes `0..4` do `Uint8Array(63)`)**:

| Offset | Campo | Tamanho | Descrição |
| :---: | :--- | :---: | :--- |
| `0` | `cmd` | 1 byte | Código do comando (ver Tabela 5.3). |
| `1` | `sub` | 1 byte | Subcomando, direção (`0x80` frequentemente indica leitura/resposta vs `0x00` escrita) ou índice de slot. |
| `2..3` | `page` | 2 bytes (`uint16 BE`) | Índice de página/pacote ou índice de slot (`(buf[2] << 8) \| buf[3]`). |
| `4` | `len` | 1 byte | Comprimento útil do payload em bytes (máximo `0x3A` = 58 bytes). |
| `5..62` | `payload` | até 58 bytes | Dados específicos do comando (padding com `0x00`). |

- **Geometria da Matriz de Teclas (`6 × 22`)**:
  - Máximo de **132 posições** (`0x84`, índices `0..131`), organizadas em **6 linhas** (`0..5`) × **22 colunas** (`0x16`, `0..21`).
  - Conversão: `row = Math.floor(index / 22)`, `col = index % 22`, e inversamente `index = 22 * row + col`.
  - **Bitmask de Teclas (22 bytes)**: `mask[col]` (para `col = 0..21`) tem o bit `row` (`1 << row`, `row = 0..5`) setado quando a tecla `index = 22 * row + col` está selecionada/ativa.

### 5.2 Sequência de Handshake e Inicialização (`wmIndex.js:2142-2325`)

1. `navigator.hid.requestDevice({ filters })` (ou `getDevices()` no carregamento).
2. **`initDevice()`**: Para cada dispositivo que coincide com `devList` (VID/PID + `curCompany`), abre a interface e envia **`CMD 0x0D`** até receber resposta com `product` idêntico a `devList[i].product` (também extrai `version`).
3. **`deviceInitialization()`**:
   - Carrega layout físico `../config/keys/<product>.json?t=v1`.
   - Registra `readHidData()` em `hidDevice.oninputreport`.
   - Executa em sequência:
     1. `initInfo()` → **`CMD 0x01`** (descobre feature flags, WinLock, 6KRO, bateria, modo USB/2.4G)
     2. `initFnKeyState()` → **`CMD 0x0E`** (teclas bloqueadas na camada Fn)
     3. `initMacroValue()` → **`CMD 0x19`** (`sub = 0x80..0x89`, 10 slots de macro)
     4. *(Se `pid !== 0xC345`)* `initAdvancedKeys()` → **`CMD 0x22`** (`sub = 0x80`, 40 slots)
     5. *(Se `isPrcs`)* `initPrcsPower()` + `initPrcsData()` → **`CMD 0x24`** (`sub = 0x02`, `0x01`)
     6. `initKeyValue("default")` + `initKeyValue("fn")` → **`CMD 0x18`** (`sub = 0x80`, `0x82`)
     7. *(Se `hasLight`)* `readLightList()` (**`0x0A`**), `readSideLightList()` (**`0x02`**), `initLightValue()` (**`0x07`**), `initSideLightValue()` (**`0x08`**), e se `isCustomLight`: `initCustomNumber()` (**`0x09/0x20`**) + `initCustomLightValue(0/1)` (**`0x09/0x80, 0x81`**)
     8. *(Se `pid !== 0xC345`)* `readMaxTriggerTravel()` (**`0x21/0x04`**), `readTriggerData()` (**`0x21/0x05`** por tecla), se `isPollRate`: `readPollRate()` (**`0x21/0x09`**)
     9. *(Se `isMoreSwitch`)* `initSwitchList()` (**`0x25/0x00`**), `initKeySwitch()` (**`0x25/0x02`**)
     10. *(Se `isDeadBand`)* `readDeadBand()` (**`0x26/0x00`**)
     11. *(Se `pid === 0xC370 || 0xC371`)* `getSleepTimer()` (**`0x14/0x02`**)
     12. `initPresetProfileIndex()` → **`CMD 0x21/0x11`** (lê perfil ativo no teclado)
   - Inicia polling contínuo de **`heartbeat()` (`CMD 0x01`) a cada `1000 ms`** (`setInterval(heartbeat, 1000)`).

### 5.3 Mapa Geral de Comandos HID

| `cmd` (`byte[0]`) | Direção | Função | Paginado? |
| :---: | :---: | :--- | :---: |
| `0x01` | OUT / IN | Heartbeat, capacidades do firmware, bateria/modo wireless, WinLock e 6KRO | Não |
| `0x02` | OUT / IN | Listar modos, brilho máx. e velocidade máx. da **luz lateral** | Não |
| `0x07` | OUT / IN | Ler (`sub=1`) / Escrever (`sub=0`) configuração de **iluminação principal** | Não |
| `0x08` | OUT / IN | Ler (`sub=1`) / Escrever (`sub=0`) configuração de **iluminação lateral** | Não |
| `0x09` | OUT / IN | Iluminação **customizada por tecla** (Custom1/Custom2) | Sim (8 páginas, 18 teclas/pág) |
| `0x0A` | OUT / IN | Listar modos, brilho máx. e velocidade máx. da **iluminação principal** | Não |
| `0x0D` | OUT / IN | Identificação do dispositivo (`product`, `version`, `dongle`) | Não |
| `0x0E` | OUT / IN | Ler máscara de teclas **não remapeáveis na camada Fn** | Não |
| `0x14` | OUT / IN | Sistema: Reset de fábrica, WinLock/6KRO, Modo GamePad, Sleep Timer | Não |
| `0x17` | OUT | Entrar / sair do modo **Musical Rhythm** | Não |
| `0x18` | OUT / IN | Ler / escrever **Keymap** (camada Default `0x00`/`0x80` e Fn `0x02`/`0x82`) | Sim (10 páginas, 14 teclas/pág) |
| `0x19` | OUT / IN | Ler / escrever **Macros** (10 slots, 256 bytes/slot) | Sim (5 páginas/slot, 58 bytes/pág) |
| `0x21` | OUT / IN | **Hall Effect / Atuação / Rapid Trigger**, teste ao vivo, calibração, polling rate, perfis | Por tecla / Único |
| `0x22` | OUT / IN | **Teclas Avançadas** (DKS, MT, TGL, RS, RKRT — 40 slots `0..39`) | Sim (40 pacotes) |
| `0x24` | OUT / IN | **PRCS / SOCD** (ligar/desligar, hotkey, até 20 pares de teclas) | Sim (2 páginas, 10 pares/pág) |
| `0x25` | OUT / IN | **Switches Magnéticos** (lista suportada e tipo de switch por tecla) | Sim (3 páginas, 58 teclas/pág) |
| `0x26` | OUT / IN | **Deadband / Deadzone** superior e inferior por tecla | Sim (5 páginas) |

---

### 5.4 Especificação Detalhada por Comando

#### `CMD 0x0D` — Identificação do Produto e Firmware (`wmIndex.js:2297-2311`)
- **OUT**: `[0x0D, 0x00, ...]`
- **IN** (`buf[0] === 0x0D && buf[3] === 0x00`):
  - `buf[1]`: status (`0x00` indica sucesso).
  - `buf[4]`: índice final de slice (`subarray(5, buf[4])` — note que o código usa `buf[4]` como índice final absoluto, não comprimento relativo a 5).
  - Payload decodificado como texto UTF-8/ASCII separado por vírgula (`,`):
    - `parts[4]`: `devProduct` (ex.: `SI2825HEARGB`, comparado com `device.json`).
    - `parts[5]`: versão de firmware (strip de bytes de controle `0x00..0x08, 0x0E..0x1F`, remove `'V'`, converte `'_'` em `'.'`).
    - Se a string completa contiver `"dongle"` mais de uma vez, dispara alerta de reconexão 2.4G (`sleepSetTip7`).

#### `CMD 0x01` — Informações do Dispositivo & Heartbeat (`agreement.js:43-54, 309-326`)
- **OUT**: `[0x01, 0x00, ...]` (enviado na inicialização e a cada 1 s).
- **IN** (`buf[0] === 0x01`):
  - `buf[1]`: Estado de modo de conexão (mudança em relação ao valor anterior dispara alerta `sleepSetTip7` e recarrega a página).
  - `buf[8]`: Status de carregamento (`0x01` = carregando; outro = descarregando).
  - `buf[9]`: Nível de bateria (`0..100` %).
  - `buf[10]`: `triMode` (`0x00` = `USB`, `0x01` = `2.4G`).
  - `buf[14]` (`payload[9]`): `isPrcs` (`0x01` = suporta SOCD/PRCS).
  - `buf[17]` (`payload[12]`): **Bitflags de Recursos 1**:
    - `bit 0 (0x01)`: `isAnyKeyCalibration` (calibração de qualquer tecla)
    - `bit 1 (0x02)`: `isCustomLight` (RGB por tecla)
    - `bit 2 (0x04)`: `isMoreSwitch` (seleção de múltiplos switches magnéticos)
    - `bit 3 (0x08)`: `isPollRate` (seleção de polling rate)
    - `bit 4 (0x10)`: `isDeadBand` (deadzone superior/inferior)
    - `bit 5 (0x20)`: `isMusicRhythm` (modo música/ritmo)
    - `bit 7 (0x80)`: `isALlAnd6keySwitch` (chaveamento NKRO / 6KRO)
  - `buf[18]` (`payload[13]`): **Bitflags de Recursos 2**:
    - `bit 0 (0x01)`: `isHighPrecision` (divisor de unidade de curso `1000` em vez de `100`)
    - `bit 2 (0x04)`: `isGamePad` (emulação GamePad)
    - `bit 3 (0x08)`: `isRS` (Rapid Stop / Rappy Snappy)
    - `bit 4 (0x10)`: `isRKRT` (Release Key / Release Trigger)
  - `buf[20]` (`payload[15]`): **Bitmask WinLock (`other`)**:
    - `bit 0 (0x01)`: Desabilitar tecla Windows (`perCheckbox1`)
    - `bit 1 (0x02)`: Desabilitar `Shift+Tab` (`perCheckbox2`)
    - `bit 2 (0x04)`: Desabilitar `Alt+F4` (`perCheckbox4`)
    - `bit 3 (0x08)`: Desabilitar `Alt+Tab` (`perCheckbox3`)
  - `buf[21]` (`payload[16]`): `isMusicRhythmOn` (`0x01` = ativo).
  - `buf[22]` (`payload[17]`): `bit 0 (0x01)` = `is6KeyMode` (`1` = 6KRO, `0` = NKRO).

#### `CMD 0x0A` e `CMD 0x02` — Capacidades de Iluminação (`agreement.js:55-78, 524-542`)
- **OUT**: `[0x0A, ...]` (teclas) ou `[0x02, ...]` (luz lateral).
- **IN**: `len = buf[4]`, `data = buf[5 .. 5+len-1]`:
  - `data[0 .. len-5]`: Lista de IDs de modos suportados.
  - `data[len-2]`: `maxLightSpeed` / `maxSideLightSpeed`.
  - `data[len-1]`: `maxLightBrightness` / `maxSideLightBrightness`.
  - *(Nota: para teclas, o frontend anexa `0x64` = 100 se `isMusicRhythm` e sempre anexa `0x0A` = 10 Custom. Para side-light, o modo `0x05` é ignorado na renderização).*

#### `CMD 0x07` e `CMD 0x08` — Controle de Iluminação Principal / Lateral (`agreement.js:79-84, 544-570`)
- **Ler (OUT)**: `[0x07|0x08, 0x01, 0x00, ...]`
- **Escrever (OUT)**: `[0x07|0x08, 0x00, 0x00, 0x00, 0x0E, mode, brightness, speed, fgR, fgG, fgB, bgR, bgG, bgB, direction, fullColor, power]`
- **Resposta (IN)**: Mesmo layout em `buf[5..16]` (`len = buf[4] >= 12`):
  - `mode` (Principal): `0`=Static, `1`=Breath, `2`=Wave, `3`=Neon, `4`=Radar, `6`=Reactive, `7`=Aurora, `8`=Ripple, `9`=Twinkle, `10`=Custom, `11`=Cross, `12`=Speed Respond, `14`=Auto Ripple, `15`=Striation, `16`=Fireworks, `100`=Musical Rhythm (UI).
  - `mode` (Lateral): `0`=Static, `1`=Breath, `2`=Wave, `3`=Collision, `4`=Neon, `5`=Close.
  - `direction`: `0`=Right/Clockwise, `1`=Left/Anticlockwise, `2`=Up, `3`=Down, `4`=Spread, `5`=Gather (valores `>= 6` são normalizados para `0`).
  - `fullColor`: `0`=Cor fixa, `1`=Arco-íris/Full Color.
  - `power`: **Invertido** — `0x00` = Ligado, `0x01` = Desligado (`lightPower.checked = (0 === power)`).

#### `CMD 0x09` — Iluminação Customizada por Tecla (`agreement.js:85-93, 571-613`)
- **Consultar slot ativo (OUT)**: `[0x09, 0x20, ...]` → **IN** com `buf[1] === 0x00` (`Custom1`) ou `0x01` (`Custom2`).
- **Ler mapa de cores (OUT)**: `[0x09, 0x80|0x81, ...]` (`0x80` = Custom1, `0x81` = Custom2).
  - **IN**: Dispositivo envia 8 pacotes (`page = 0..7`), cada um com até 54 bytes (`0x36` = 18 teclas × 3 bytes RGB): `keyIndex = 18 * page + i`, `RGB = payload[3*i .. 3*i+2]`. Conclui quando `page === 7`.
- **Escrever mapa de cores (OUT)**: Buffer de **396 bytes** (`0x18C` = 132 teclas × 3 bytes `[R, G, B]`) fragmentado em blocos de **54 bytes (`0x36`)** (8 pacotes, `page = 0..7`, último pacote com 18 bytes):
  - `[0x09, slot(0|1), page_hi, page_lo, chunkLen, RGB_bytes...]` com `sleep(5)` ms entre pacotes.

#### `CMD 0x17` — Estado do Modo Música/Ritmo (`agreement.js:327-332`)
- **OUT**: `[0x17, 0x00, 0x00, 0x00, 0x02, state1, state2]`
  - Entrar (`'in'`): `state1 = 0x01, state2 = 0x01`.
  - Sair (`'out'`): `state1 = 0x00, state2 = 0x00`.

#### `CMD 0x0E` — Teclas Bloqueadas na Camada Fn (`agreement.js:94-103, 458-467`)
- **OUT**: `[0x0E, 0x00, ...]`
- **IN**: `buf[4]` = comprimento (22 bytes), `buf[5..26]` = bitmask `6 × 22` indicando índices de teclas não remapeáveis na camada Fn (`fnKeyState`).

#### `CMD 0x18` — Leitura e Escrita de Keymap (`agreement.js:113-159, 402-456`)
- **Estrutura de entrada**: **4 bytes por tecla** `[code1, byteB, byteC, byteD]`, total de **528 bytes (`0x210`)** para 132 teclas, fragmentado em **10 pacotes** (`page = 0..9`) de **56 bytes (`0x38` = 14 teclas/pacote)**, último pacote com 24 bytes (`0x18`).
- **Leitura (OUT)**: `[0x18, 0x80|0x82, ...]` (`0x80` = camada Default, `0x82` = camada Fn). Conclui quando `page === 9`.
- **Escrita (OUT)**: `[0x18, 0x00|0x02, page_hi, page_lo, chunkLen, entries...]` (`0x00` = Default, `0x02` = Fn).
- **Codificação dos 4 bytes por tipo (`code1`)**:

| `code1` | Categoria | `byteB` | `byteC` | `byteD` | Observações |
| :---: | :--- | :--- | :--- | :--- | :--- |
| `0x00` | Tecla HID padrão | `hidCode` (USB Usage Page `0x07`) | `0x00` | `0x00` | Ex.: `0x04`=A, `0xE0`=LCtrl. |
| `0x01` | Tecla `Fn` | `hidCode` | `0x00` | `0x00` | Atribuído automaticamente quando `code === "KeyFn"`. |
| `0x02..0x06` | Controle de iluminação | Subfunção (ver `keys.json`) | `0x00` | `0x00` | `0x02`=Modo, `0x03`=Brilho, `0x04`=Velocidade, `0x05`=Direção, `0x06`=Cor. |
| `0x07` | Multimídia / Consumer | Código proprietário (`0x10`=Vol+, `0x11`=Vol-, `0x12`=Mute, `0x13`=Play/Pause, `0x14`=Next, `0x15`=Prev, `0x16`=Stop, `0x20..0x34`=Browser/Apps) | `0x00` | `0x00` | Ver `extracted/config/keys.json:137-154`. |
| `0x10` | Macro | `origKey.hidCode` | `macroSlot (0..9)` | `0x00` | `macroSlot` vem de `usedMacro`. |
| `0x11` | Função Especial | `0x00`=LockKeyboard, `0x02`=LockWin, `0x04`=CloseAllLight | `0x00` | `0x00` | `keys.json:172-173, 188`. |
| `0x12` | Mouse | **`code3`** (`0x00`=Botão, `0x01`=Scroll) | **`hidCode`** (`0x01`=L, `0x02`=R, `0x04`=M, `0x08`=Fwd, `0x10`=Back; Scroll: `0x01`=Up, `0xFF`=Down) | `code4` | **Atenção**: `byteB` e `byteC` são invertidos em relação ao objeto `Key`! |
| `0x13` | Combinação (2-3 teclas) | `hidCode1` (modificador) | `hidCode2` | `hidCode3` (opcional) | Ex.: Copy = `[0x13, 0xE0, 0x06, 0x00]`. |
| `0x17` | Tecla Avançada | `advIndex (0..39)` | `advIndex` | `0x00` | Referencia um slot gravado via `CMD 0x22`. |
| `0x18` | GamePad Classical | `hidCode (0x00..0x20)` | `0x00` | `0x00` | Ativo quando `PID === 0xC367`. |
| `0x19` | GamePad Xbox360 | `hidCode (0x00..0x18)` | `0x00` | `0x00` | Ativo quando `PID === 0xC366`. |

> **Rotary Knob (`agreement.js:426`)**: Em dispositivos com `hasRotaryKnob && pid !== 0xC365`, o driver sobrescreve fixamente os offsets `0x40..0x55` do buffer Default (teclas `16..21`) com ações de volume e controle de luz (`[07 12]`, `[07 11]`, `[07 10]`, `[02 02]`, `[03 01]`, `[03 00]`).

#### `CMD 0x19` — Macros (`agreement.js:160-181, 469-522`)
- **Capacidade**: **10 slots** (`0..9`), **256 bytes (`0x100`)** por slot, fragmentados em **5 pacotes** (`page = 0..4`) de até **58 bytes (`0x3A`)** (último pacote com 24 bytes).
- **Ler (OUT)**: `[0x19, 0x80 + slot, ...]` para `slot = 0..9`.
- **Escrever (OUT)**: `[0x19, slot, page_hi, page_lo, chunkLen, data...]` (aguarda ACK `IN` com `buf[0] === 0x19 && buf[1] < 0x80` a cada pacote).
- **Layout interno do buffer de 256 bytes**:
  - **Cabeçalho (bytes `0..7`)**:
    - `byte[0]`: `(isDuplicate ? 0x80 : 0x00) | (macroIndex & 0x7F)` — se o bit 7 estiver setado na leitura, indica referência duplicada e encerra a leitura daquele slot.
    - `byte[1]`: Modo de execução (`0`=Executar 1 vez, `1`=Executar `N` vezes, `2`=Alternar play/stop ao pressionar, `3`=Loop enquanto pressionado).
    - `byte[3]`: Comprimento total dos passos em bytes (`4 * steps.length`, máximo prático no parser de leitura: `<= 58` por pacote).
    - `byte[4..5]`: Contagem `N` de repetições (`uint16 BE`).
  - **Passos (a partir do byte `8`, 4 bytes por passo)**:
    - `step[0]`: `hidCode` (para teclado: Usage HID; para mouse: `0`=Left, `1`=Middle, `2`=Right).
    - `step[1]`: `(state << 4) | type` — `type`: `0`=Teclado, `1`=Mouse; `state`: `1`=Press (Down), `0`=Release (Up).
    - `step[2..3]`: `delay` em ms (`uint16 BE`). **Importante**: no fio, o delay armazenado no passo `i` corresponde ao atraso *antes do passo `i+1`* (o último passo grava `0`), e na leitura o driver desloca os delays uma posição adiante (`agreement.js:172-174`).

#### `CMD 0x21` — Hall Effect, Rapid Trigger, Calibração, Polling Rate e Perfis (`agreement.js:182-223, 333-400, 691-748, 907-921`)

O byte **`buf[5]`** atua como subcomando funcional:

| `buf[5]` | Operação | Formato OUT (`buf[0..N]`) | Formato IN (`buf[0..N]`) |
| :---: | :--- | :--- | :--- |
| `0x00` / `0x0C` / `0x0D` | **Escrever Gatilho / Rapid Trigger** (`setAnyTriggerValue`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=mode` (`0x00`=Normal, `0x0C`=RT Unificado, `0x0D`=RT Separado), `buf[6..27]`=bitmask 22B das teclas, `buf[28]=travel_lo`, `buf[29]=travel_lo`, `buf[30]=int1_lo`, `buf[31]=int2_lo`, `buf[32]=travel_hi`, `buf[33]=travel_hi`, `buf[34]=int1_hi`, `buf[35]=int2_hi` | — |
| `0x01` | **Telemetria de Curso ao Vivo** | *(ativada via `0x02`)* | `buf[6]`, `buf[7]` (posição/tecla), profundidade **`uint16 LE`**: `(buf[9] << 8) \| buf[8]` |
| `0x02` | **Iniciar Teste de Curso** (`openTriggerTest`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=0x02`, `buf[6..27]`=bitmask 22B de todas as teclas | Gera fluxo assíncrono `0x21/0x01` |
| `0x03` | **Parar Teste de Curso** (`closeTriggerTest`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=0x03` | — |
| `0x04` | **Ler Curso Máximo e Unidade** (`readMaxTriggerTravel`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=0x04` | `maxTravel = (buf[9] << 8) \| buf[6]`; `rawUnit = buf[7] \|\| 10`; `triggerUnit = rawUnit / (isHighPrecision ? 1000 : 100)`; `minTravel = buf[10]` (com fallbacks `1..3` se `0`) |
| `0x05` | **Ler Gatilho de 1 Tecla** (`readTriggerData`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=0x05`, `buf[6]=row`, `buf[7]=col` | `mode = buf[6]`; `travel = (buf[11] << 8) \| buf[7]`; `interval1 = (buf[13] << 8) \| buf[9]`; `interval2 = (buf[14] << 8) \| buf[10]` |
| `0x06` | **Resetar Gatilhos** (`resetTrigger`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=0x06` | — |
| `0x07` | **Calibrar Tecla Única** (`reviseKey`) | `buf[0]=0x21`, `buf[4]=0x18`, `buf[5]=0x07`, `buf[6]=row`, `buf[7]=col` | — |
| `0x08` / `0x0F` / `0x10` | **Calibração Global / Qualquer Tecla** (`reviseKeys`) | All-key: start=`(0x08, 0x00)`, stop=`(0x08, 0x01)`. Any-key: start=`(0x0F, 0x00)`, stop=`(0x10, 0x00)` em `(buf[5], buf[6])`, `buf[4]=0x18` | `buf[5]`=`0x08` ou `0x0F`; `buf[6]`: `0`=Concluído/Parado, `1`=Em progresso (`buf[7..28]`=bitmask 22B das teclas já calibradas), `2` ou `4`=Falha |
| `0x09` | **Polling Rate** (`readPollRate` / `setPollRate`) | Ler: `buf[4]=0x01, buf[5]=0x09`. Escrever: `buf[5]=0x09, buf[6]=0x01, buf[7]=rate` (`1`=1KHz, `2`=2KHz, `4`=4KHz, `8`=8KHz — **reinicia o teclado**) | `buf[6]` = `1 \| 2 \| 4 \| 8` |
| `0x11` | **Ler Perfil Onboard Ativo** (`initPresetProfileIndex`) | `buf[0]=0x21`, `buf[5]=0x11` | `buf[6]` = `presetNumber` (`0..4`). Ao receber, o app recarrega todo o estado do teclado. |
| `0x12` | **Trocar Perfil Onboard** (`setProfileIndex`) | `buf[0]=0x21`, `buf[5]=0x12`, `buf[6]=index` | Dispara evento `0x21/0x11` com o novo índice |

#### `CMD 0x22` — Teclas Avançadas (`agreement.js:224-265, 750-788`)
- **Capacidade**: **40 slots** (`0..39` / `0x00..0x27`).
- **Ler (OUT)**: `[0x22, 0x80, ...]` → **IN**: 40 pacotes (`slot = (buf[2] << 8) | buf[3]`, conclui em `slot === 0x27`).
- **Escrever (OUT)**: Envia todos os 40 slots sequencialmente: `[0x22, slot, 0x00, 0x00, 0x32, type, payload...]`.
- **Tipos (`buf[5]`)**:
  - **`0x00`**: Slot vazio.
  - **`0x01` — DKS (Dynamic Keystroke)**:
    - `buf[6..9]`: `route1..route4` (pontos de curso em décimos de mm, ex.: `0x0F` = 1.5 mm, `0x24` = 3.6 mm).
    - 4 ações (`i = 0..3`), **8 bytes por ação** em `buf[10 + 8*i .. 17 + 8*i]`:
      - `[code1, hidCode, code3, code4, step0, step1, step2, step3]`
      - Valores de `step`: `0`=Inativo, `1`=Pulso (tap), `2`=Segurar/início de hold, `3`=Continuação de hold entre pontos.
  - **`0x02` — MT (Mod-Tap)**:
    - `buf[6..9]`: Tecla de **Long Press / Hold** (`keys[1]`: `[code1, hidCode, code3, code4]`).
    - `buf[10..13]`: Tecla de **Tap / Click** (`keys[0]`: `[code1, hidCode, code3, code4]`).
    - `buf[14]`: Duração de hold em unidades de **10 ms** (ex.: `0x0F` = 150 ms).
  - **`0x03` — TGL (Toggle)**:
    - `buf[6..9]`: Tecla alvo `[code1, hidCode, code3, code4]`.
  - **`0x04` — RS (Rapid Stop / Rappy Snappy)**:
    - `buf[6..11]`: Tecla 1 `[code1, hidCode, code3, code4, row1, col1]`.
    - `buf[12..17]`: Tecla 2 `[code1, hidCode, code3, code4, row2, col2]`.
  - **`0x05` — RKRT (Release Key / Release Trigger)**:
    - `buf[6..9]`: Tecla primária (ao pressionar) `[code1, hidCode, code3, code4]`.
    - `buf[12..15]`: Tecla secundária (enviada ao soltar) `[code1, hidCode, code3, code4]` (`buf[10..11]` = `0x00`).

#### `CMD 0x24` — PRCS / SOCD (`agreement.js:266-280, 789-830`)
- **Ligar/Desligar (OUT)**: `[0x24, 0x03, 0x00, 0x00, 0x01, power(0|1)]`.
- **Ler Estado e Hotkey (OUT)**: `[0x24, 0x02, ...]` → **IN**: `buf[5]` = `power (0|1)`, `buf[9]` = `hotkey1_hid`, `buf[10]` = `hotkey2_hid`.
- **Ler Pares (OUT)**: `[0x24, 0x01, ...]` → **IN**: 2 páginas (`page = 0, 1`), cada uma com 10 entradas de 4 bytes em `buf[5..44]`.
- **Escrever Pares (OUT)**: 2 páginas (`page = 0, 1`), `[0x24, 0x00, page_hi, page_lo, 0x28, entries...]` (máximo **20 pares**):
  - Entrada de 4 bytes: `[enabled(0x01), model, key1.hidCode, key2.hidCode]` (entrada vazia: `0x00` ou `[0x07, 0xFF, 0xFF, 0xFF]`).
  - Em layouts não-US (`curDevice.type !== 'us'`), `hidCode 0x31` em `key2` é remapeado para `0x32`.
  - **Modelos SOCD (`model`)**:
    - `0x00` (`Model1`): Última entrada prevalece (*Last Input Priority* — interrompe a primeira tecla).
    - `0x01` (`Model2`): Prioridade absoluta para `Key1`.
    - `0x02` (`Model3`): Prioridade absoluta para `Key2`.
    - `0x03` (`Model4`): Neutro (*Neutral* — segunda tecla cancela a primeira sem acionar).

#### `CMD 0x25` — Switches Magnéticos (`agreement.js:281-298, 832-869`)
- **Ler Switches Suportados (`sub=0x00`)**:
  - **OUT**: `[0x25, 0x00, ...]`
  - **IN**: `count = (buf[5] << 8) | buf[6]`, seguido de `count` bytes com os IDs de switch (`buf[7 .. 7+count-1]`), mapeados na tabela `switchDefault` (`wmIndex.js:1214`):
    `1`=HM1/灰木磁轴 (3.4mm), `2`=HH1/黑皇磁轴 (3.4mm), `3`=CY1/磁玉轴 (3.4mm), `4`=TW1/天王磁轴 (3.4mm), `5`=TC1/TTC Kom 万磁王 (3.4mm), `6`=SL1/矢量磁轴 (3.4mm), `7`=FZ1/粉轴 (3.9mm), `8`=GJP/Gateron Jade Pro (3.4mm), `9`=HMZ/海木轴 (3.4mm), `10`=GW1/Gateron K2-20 White (3.9mm), `11`=VA1/VARO Very Peri (3.4mm), `12`=OTK (3.4mm), `13`=CN1/磁能 (3.4mm), `14`=RY1/如意 (3.4mm), `15`=WCG/万磁Gaming (3.4mm), `16`=JY1/静音磁轴 (3.6mm), `17`=CS1/磁神 (3.4mm), `18`=VA2/Contactless Very Peri (3.4mm), `19`=CD (3.4mm), `21`=YH1/玉皇 (3.4mm), `22`=EM1/闪电 (3.5mm), `23`=GGS/Gateron Genty Silent (3.5mm). *(Nota: ID `20` existe em `language.json` como "白玉轴", mas está omitido em `switchDefault`).*
- **Ler Switch por Tecla (`sub=0x02`)**:
  - **OUT**: `[0x25, 0x02, ...]` → **IN**: 3 páginas (`page = 0..2`), 58 bytes/página (`keyIndex = 58 * page + i`).
- **Escrever Switch por Tecla (`sub=0x01`)**:
  - Buffer de **132 bytes (`0x84`)** (1 byte por tecla), enviado em 3 páginas (`58 + 58 + 16`): `[0x25, 0x01, page_hi, page_lo, chunkLen, switchIds...]`.

#### `CMD 0x26` — Deadzone / Deadband (`agreement.js:299-304, 870-906`)
- **Ler (`sub=0x00`)**:
  - **OUT**: `[0x26, 0x00, ...]` → **IN**: 5 páginas (`page = 0..4`), **29 teclas/página (`0x1D`)** × 2 bytes:
    - `keyIndex = 29 * page + i`
    - `deadbandTop = payload[2*i]`, `deadbandBottom = payload[2*i + 1]` (em unidades de `triggerUnit`).
- **Escrever (`sub=0x01`)**:
  - Buffer de **264 bytes** (`132 × 2`), fragmentado em 5 pacotes de até 58 bytes (`0x3A`, último com 32 bytes): `[0x26, 0x01, page_hi, page_lo, chunkLen, top0, bot0, ...]`.

#### `CMD 0x14` — Sistema, Performance, GamePad e Sleep (`agreement.js:104-112, 614-661`)
- **Reset de Fábrica (`resetKeyboard`)**:
  - **OUT**: `[0x14, 0x00, 0x00, 0x00, 0x01, 0x01, ...]`
  - **IN** (`buf[0] === 0x14 && buf[5] === 0x01`): aciona sincronização de reset na UI.
- **WinLock e 6KRO/NKRO (`setPerformanceValue`)**:
  - **OUT**: `buf[0]=0x14, buf[4]=0x01, buf[12]=disableWin, buf[13]=disableShiftTab, buf[14]=disableAltF4, buf[15]=disableAltTab, buf[18]=is6KeyMode(0|1)`.
- **Modo GamePad (`setGamePadMode`)**:
  - **OUT**: `[0x14, 0x03, 0x00, 0x00, 0x01, mode]` (`0`=Desabilitado/PID `0xC365`, `1`=Xbox360/PID `0xC366`, `2`=Classical/PID `0xC367`). Reinicia o teclado com o novo PID.
- **Sleep Timer (apenas modelos wireless `PID 0xC370 / 0xC371`)**:
  - **Ler (`getSleepTimer`)**: `[0x14, 0x02, 0x00, 0x00, 0x00, 0x00]` (6 bytes) → **IN** (`buf[1] === 0x02`): `lightSleepSec = (buf[8] << 8) | buf[9]`, `keyboardSleepSec = (buf[10] << 8) | buf[11]` (UI exibe em minutos dividindo por 60).
  - **Escrever (`setSleepTimer`)**: `buf[0]=0x14, buf[1]=0x01, buf[8..9]=lightSleepSec (uint16 BE), buf[10..11]=keyboardSleepSec (uint16 BE)`.

---

## 6. Bugs e Peculiaridades Identificados no Driver Oficial

A leitura direta do código desofuscado revelou múltiplos defeitos de implementação úteis para quem desenvolver um cliente alternativo:

1. **`resetDeadBand()` não reseta nada (`agreement.js:900-906`)**: Envia exatamente `[0x26, 0x00]` — o mesmo pacote de `readDeadBand()`. Ou o firmware não possui subcomando de reset separado ou houve erro de copy-paste no driver.
2. **Flag de sincronização errada em `readDeadBand()` (`agreement.js:874`)**: O método zera `isInitKeySwitch = false` antes do envio em vez de `isInitDeadBand = false`, podendo causar retorno prematuro se `isInitDeadBand` já estivesse `true`.
3. **Bug de cache em `setFnKeyValue()` (`agreement.js:448`)**: Atribui `cacheFnKeys = recKeys` (camada principal) em vez de `fnKeys`.
4. **Comparação de `vid` em vez de `pid` em tooltips de GamePad (`wmIndex.js:2221`)**: No `switch` de `onmouseenter`, `case 0x18` checa `0xc367 === curDevice.vid` e `case 0x19` checa `0xc366 === curDevice.vid` (valores que são PIDs, nunca VIDs), impedindo a exibição correta do tipo GamePad no tooltip.
5. **Divergência no campo de comprimento (`buf[4]`) em `setAnyTriggerValue()` (`agreement.js:699`)**: Define `buf[4] = 0x18` (24 bytes), mas copia 31 bytes (`0x1F`) a partir do offset `5` (`buf[5..35]`). Clientes compatíveis devem preservar `buf[4] = 0x18` caso o firmware valide esse campo literalmente.
6. **Endianness mista e campos de 16 bits não-contíguos**:
   - Páginas (`buf[2..3]`), delays/contagens de macro (`0x19`), sleep timers (`0x14`) e contagem de switches (`0x25`): **Big-Endian**.
   - Telemetria de curso ao vivo (`0x21/0x01`, `buf[8..9]`): **Little-Endian**.
   - `0x21/0x04` (`maxTravel`), `0x21/0x05` e `setAnyTriggerValue` (`travel`, `interval1`, `interval2`): bytes baixos e altos armazenados em **offsets separados** (provavelmente extensão retrocompatível de campos originalmente de 8 bits para suportar alta precisão `0.01 mm`).
7. **Buffer curto em `getSleepTimer()` (`agreement.js:648`)**: Aloca `new ArrayBuffer(6)` em vez de `0x3F` (63 bytes), o que pode falhar em pilhas HID estritas que exigem o tamanho exato do Output Report descriptor.

---

## 7. Lacunas Remanescentes

- **Validação em Hardware Real**: A confirmação de ACK/timing exato, comportamento de `0x21/0x01` e conteúdo de `0x0D` (CSV completo) requer teste com um teclado físico `0x2E3C:0xC365` conectado.
- **Ativos Pós-Conexão**: Os arquivos `/config/firmware.json` e `/config/keys/SI2825HEARGB.json` (e dos demais 4 produtos listados em `device.json`) não foram coletados na captura passiva sem dispositivo.
- **Protocolo do Plugin de Áudio**: O envio de espectro de áudio para iluminação *Musical Rhythm* é feito pelo executável nativo `MusicalRhythm_Installer_V1.00.05.exe`, fora do escopo do frontend web.
