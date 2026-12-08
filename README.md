# AULA WIN Controller

Aplicativo nativo e offline para Windows para configurar teclados magnéticos AULA (WIN 60 HE, WIN 68 HE, KP-TE153 e modelos compatíveis), escrito em Go puro (`CGO_ENABLED=0`) usando a API HID nativa do Windows.

## Recursos

- **Sensibilidade & Rapid Trigger**: ponto de atuação por tecla com visualização de curso, perfis rápidos (FPS, Equilibrado, Digitação), Rapid Trigger unificado ou independente e Zona Morta (Deadzone).
- **Testador ao vivo**: leitura em tempo real da profundidade de acionamento de cada tecla.
- **Iluminação RGB**: efeitos gerais, luz lateral (quando suportada) e pintura individual por tecla (Slot 1 e Slot 2).
- **Teclado & Modo Jogo**: taxa de resposta (Polling Rate 1000–8000 Hz), bloqueio de atalhos (WinLock), N-Key / 6-Key Rollover e troca de perfis onboard.
- **Multi-idioma**: aba dedicada de idiomas (`PT-BR`, `EN`, `ES`, `FR`, `ZH-CN`).
- **CLI completa** embutida no mesmo executável (`list`, `info`, `light`, `trigger`, `deadband`, `profile`, `monitor`, `version`).

## Como compilar localmente

```powershell
cd aulawin-go
go test ./...
go build -ldflags="-s -w -X main.Version=dev" -o aulawin.exe .
```

## Como publicar uma nova versão (Release automática)

Sempre que você criar e enviar uma tag começando com `v` (por exemplo `v1.0.0`), o workflow [release.yml](.github/workflows/release.yml) roda os testes, compila os executáveis para Windows (`amd64` e `arm64`), gera o `SHA256SUMS.txt` e publica a Release automaticamente no GitHub:

```powershell
git tag v1.0.0
git push origin v1.0.0
```

Tags com sufixo (ex: `v1.0.0-beta.1`) são publicadas automaticamente como *Pre-release*. Também é possível disparar manualmente pela aba **Actions → Release → Run workflow**.
