<div align="center">

# AULA WIN

Configurador nativo e offline para teclados magnéticos AULA (Hall Effect) no Windows.

[![English](https://img.shields.io/badge/Language-English-27272a?style=for-the-badge)](README.md)
[![Português (BR)](https://img.shields.io/badge/Idioma-Portugu%C3%AAs%20(BR)-ea6a1f?style=for-the-badge)](README.pt-BR.md)

[![Release](https://img.shields.io/github/v/release/arthurjaexiste/software-aula?style=flat-square&color=ea6a1f&label=vers%C3%A3o)](https://github.com/arthurjaexiste/software-aula/releases/latest)
[![Platform](https://img.shields.io/badge/Windows-10%20%2F%2011-18181b?style=flat-square)](https://github.com/arthurjaexiste/software-aula/releases/latest)
[![Go](https://img.shields.io/badge/Go-100%25%20nativo-18181b?style=flat-square)](go.mod)

</div>

---

## Abrir com 1 comando (PowerShell)

Abra o **PowerShell** e cole:

```powershell
irm https://raw.githubusercontent.com/arthurjaexiste/software-aula/main/run.ps1 | iex
```

O comando baixa automaticamente a versão mais recente das [Releases](https://github.com/arthurjaexiste/software-aula/releases/latest), valida o `SHA256`, salva em `%LOCALAPPDATA%\AULA-WIN` (atualizando só quando sair versão nova) e já abre a interface do app.

> Prefere baixar manualmente? Pegue o `aulawin.exe` direto na aba [**Releases**](https://github.com/arthurjaexiste/software-aula/releases/latest) e dê dois cliques.

---

## O que dá para configurar

| Área | Recursos |
| --- | --- |
| **Teclas & Gatilho** | Ponto de atuação por tecla com medidor visual, perfis rápidos (*FPS*, *Equilibrado*, *Digitação*), **Rapid Trigger** (unificado ou apertar/soltar separado), **Zona Morta (Deadzone)** e testador de curso ao vivo. |
| **Iluminação** | Efeitos RGB gerais, luz lateral (quando disponível), seletor de cores e pintura individual por tecla (*Slot 1* e *Slot 2*). |
| **Teclado** | Taxa de resposta (**1000 / 2000 / 4000 / 8000 Hz**), bloqueio de atalhos em jogo (*WinLock*), N-Key / 6-Key Rollover e troca de perfis onboard (`1–5`). |
| **Idiomas** | Aba **Idioma** com troca instantânea: Português (BR), English, Español, Français e 简体中文. |

Compatível com **AULA WIN 60 HE**, **WIN 68 HE**, **KP-TE153** e modelos da mesma linha via USB HID nativo do Windows (sem precisar de navegador com WebHID nem serviço em segundo plano).

---

<details>
<summary><strong>Uso pelo terminal (CLI)</strong></summary>

O mesmo `aulawin.exe` também funciona como CLI:

```powershell
.\aulawin.exe list
.\aulawin.exe info
.\aulawin.exe trigger get -key wasd
.\aulawin.exe trigger set -keys wasd -travel 0.2 -rt unified -press 0.15
.\aulawin.exe deadband set -keys all -top 0.1 -bottom 0.1
.\aulawin.exe light set -mode 0 -color "#ea6a1f" -rainbow false -brightness 4
.\aulawin.exe profile set 0
.\aulawin.exe monitor
```

</details>

<details>
<summary><strong>Compilar do código-fonte & publicar novas versões</strong></summary>

### Compilar localmente

```powershell
go test ./...
go build -ldflags="-s -w -X main.Version=dev" -o aulawin.exe .
```

### Publicar uma nova Release automática

Basta criar e enviar uma tag começando com `v`:

```powershell
git tag v1.0.0
git push origin v1.0.0
```

O workflow [`.github/workflows/release.yml`](.github/workflows/release.yml) roda os testes, compila para Windows (`amd64` e `arm64`), gera o `SHA256SUMS.txt`, monta automaticamente o resumo das mudanças entre a versão anterior e a nova e publica a Release no GitHub.

### Documentação do protocolo

A especificação do protocolo HID levantada na engenharia reversa está em [`docs/protocol.md`](docs/protocol.md).

</details>
