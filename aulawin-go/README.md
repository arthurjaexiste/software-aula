# AULA WIN Controller (Go Native HID)

Executável nativo para Windows (`aulawin.exe`) escrito em **100% Go puro** (`CGO_ENABLED=0`), offline e **sem telemetria**, criado a partir da engenharia reversa do protocolo WebHID de `https://hed.aulacn.com/`.

## Recursos

- **Comunicação HID Nativa do Windows** (`setupapi.dll` + `hid.dll` + `kernel32.dll` com I/O overlapped e timeout limpo — não precisa de navegador com WebHID nem de GCC/CGO).
- **App Desktop Offline (GUI)** embutido no executável via `//go:embed`, abrindo em janela limpa (`Edge`/`Chrome --app`):
  - Mapa visual interativo com os layouts físicos oficiais (WIN 60 HE, WIN 68 HE, KP-TE153) com seleção múltipla por clique/Ctrl/arrastar.
  - Atuação Hall Effect, **Rapid Trigger** (unificado ou Press/Release independente) e **Deadzone** (topo/fundo).
  - **Monitor de curso ao vivo** (Streaming SSE direto do pacote HID `0x21/0x01`).
  - **Iluminação RGB** (teclas e luz lateral: modo, brilho, velocidade, direção, arco-íris, cores FG/BG e pintura por tecla Custom 1/2).
  - Troca de perfis onboard (`P0..P4`), leitura de capacidades do firmware, bateria/modo wireless, Polling Rate (`1/2/4/8 kHz`) e WinLock/NKRO.
- **CLI completa** no mesmo executável (`list`, `info`, `light`, `trigger`, `deadband`, `profile`, `monitor`).

## Como compilar

```powershell
go test ./...
go build -ldflags="-s -w" -o aulawin.exe .
```

## Exemplos de uso

```powershell
# Abrir interface gráfica Desktop
.\aulawin.exe

# Listar dispositivos HID compatíveis
.\aulawin.exe list

# Ler informações completas do teclado
.\aulawin.exe info

# Ler / alterar iluminação RGB
.\aulawin.exe light get
.\aulawin.exe light set -mode 0 -color "#00aaff" -rainbow false -brightness 4

# Ler / alterar atuação e Rapid Trigger no WASD
.\aulawin.exe trigger get -key wasd
.\aulawin.exe trigger set -keys wasd -travel 0.4 -rt unified -press 0.15

# Monitor de curso Hall Effect em tempo real no terminal
.\aulawin.exe monitor
```
