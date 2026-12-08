package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/arthurjaexiste/software-aula/internal/layouts"
	"github.com/arthurjaexiste/software-aula/internal/protocol"
	"github.com/arthurjaexiste/software-aula/internal/server"
)

// Version is set at build time via -ldflags "-X main.Version=v1.0.0".
var Version = "dev"

func main() {
	if len(os.Args) < 2 {
		runUI(nil)
		return
	}

	switch strings.ToLower(os.Args[1]) {
	case "ui", "gui", "serve":
		runUI(os.Args[2:])
	case "list":
		runList()
	case "info":
		runInfo(os.Args[2:])
	case "light", "rgb":
		runLight(os.Args[2:])
	case "trigger", "rt":
		runTrigger(os.Args[2:])
	case "deadband", "deadzone":
		runDeadband(os.Args[2:])
	case "profile":
		runProfile(os.Args[2:])
	case "monitor":
		runMonitor()
	case "version", "-v", "--version":
		fmt.Println(Version)
	case "help", "-h", "--help":
		printHelp()
	default:
		fmt.Fprintf(os.Stderr, "Comando desconhecido: %s\n\n", os.Args[1])
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Print(`AULA WIN Controller (Go Native HID — Offline & Sem Telemetria)

Uso:
  aulawin.exe                     Abre a interface gráfica Desktop (GUI)
  aulawin.exe ui [flags]          Inicia a GUI (-addr 127.0.0.1:0, -no-open)
  aulawin.exe list                Lista interfaces HID compatíveis conectadas
  aulawin.exe info [-json]        Mostra firmware, capacidades, curso, polling rate e perfil
  aulawin.exe light get [-side]   Lê configuração atual de iluminação RGB
  aulawin.exe light set [flags]   Altera RGB (-mode -brightness -speed -dir -color -bg -rainbow -power -side)
  aulawin.exe trigger get [flags] Lê ponto de atuação e Rapid Trigger (-key W|46|all)
  aulawin.exe trigger set [flags] Define atuação/RT (-keys all|wasd|W,A,S,D -travel 1.2 -rt off|unified|separate -press 0.2 -release 0.2)
  aulawin.exe deadband get        Lê deadzone superior/inferior
  aulawin.exe deadband set [flags] Define deadzone (-keys all|W,A,S,D -top 0.1 -bottom 0.1)
  aulawin.exe profile get|set N   Lê ou altera o perfil onboard (0..4)
  aulawin.exe monitor             Monitor de curso Hall Effect ao vivo no terminal (Ctrl+C para sair)
`)
}

func runUI(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:0", "endereço HTTP local (ex: 127.0.0.1:8787)")
	noOpen := fs.Bool("no-open", false, "não abrir janela automaticamente")
	_ = fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := server.New(Version)
	if err := srv.Run(ctx, *addr, !*noOpen); err != nil {
		fmt.Fprintf(os.Stderr, "Erro no servidor: %v\n", err)
		os.Exit(1)
	}
}

func runList() {
	devs, err := protocol.FindCompatibleDevices()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro enumerando HID: %v\n", err)
		os.Exit(1)
	}
	if len(devs) == 0 {
		fmt.Println("Nenhum dispositivo HID compatível (UsagePage 0xFF1B / Usage 0x0091) encontrado.")
		return
	}
	for i, d := range devs {
		fmt.Printf("[%d] VID=0x%04X PID=0x%04X UsagePage=0x%04X Usage=0x%04X In=%d Out=%d Product=%q\n    Path: %s\n",
			i, d.VendorID, d.ProductID, d.UsagePage, d.Usage, d.InputReportLen, d.OutputReportLen, d.ProductString, d.Path)
	}
}

func runInfo(args []string) {
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "saída em JSON")
	_ = fs.Parse(args)

	c := mustOpen()
	defer c.Close()

	company := "suoai"
	modelName := c.Identity.Product
	if spec, ok := layouts.FindDeviceSpec(c.Identity.Product); ok {
		company = spec.Company
		modelName = spec.Name
	}

	tspec, _ := c.GetMaxTriggerTravel(company)
	pollRate, _ := c.GetPollRate()
	profileIdx, _ := c.GetProfileIndex()
	light, _ := c.GetLight(false)
	switches, _ := c.GetSupportedSwitches()

	if *asJSON {
		out := map[string]any{
			"model":        modelName,
			"hidInfo":      c.DeviceInfo(),
			"identity":     c.Identity,
			"info":         c.Info,
			"triggerSpec":  tspec,
			"pollRate":     pollRate,
			"profileIndex": profileIdx,
			"light":        light,
			"switches":     switches,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return
	}

	hi := c.DeviceInfo()
	fmt.Printf("Modelo:          %s (%s)\n", modelName, c.Identity.Product)
	fmt.Printf("Firmware:        v%s\n", c.Identity.Version)
	fmt.Printf("USB VID / PID:   0x%04X / 0x%04X (Usage 0x%04X:0x%04X)\n", hi.VendorID, hi.ProductID, hi.UsagePage, hi.Usage)
	fmt.Printf("Conexão:         %s", c.Info.TriModeName)
	if c.Info.Battery > 0 || c.Info.Charging {
		fmt.Printf(" (Bateria: %d%%, Carregando: %v)", c.Info.Battery, c.Info.Charging)
	}
	fmt.Println()
	if tspec.MaxTravel > 0 {
		fmt.Printf("Curso Hall:      %.2f mm – %.2f mm (passo %.2f mm, raw %d..%d)\n",
			tspec.MinMM, tspec.MaxMM, tspec.UnitMM, tspec.MinTravel, tspec.MaxTravel)
	}
	if pollRate > 0 {
		fmt.Printf("Polling Rate:    %d kHz\n", pollRate)
	}
	if profileIdx >= 0 {
		fmt.Printf("Perfil Onboard:  %d\n", profileIdx)
	}
	modeName := protocol.LightModeNames[light.Mode]
	if modeName == "" {
		modeName = fmt.Sprintf("Modo %d", light.Mode)
	}
	fmt.Printf("RGB Principal:   Power=%v | %s | Brilho=%d | Vel=%d | FullColor=%v | FG=#%02X%02X%02X\n",
		light.PowerOn, modeName, light.Brightness, light.Speed, light.FullColor,
		light.Foreground.R, light.Foreground.G, light.Foreground.B)

	caps := c.Info.Capabilities
	fmt.Printf("Capacidades:     HighPrecision=%v SOCD=%v CustomRGB=%v Deadband=%v PollRate=%v MoreSwitch=%v RS=%v RKRT=%v GamePad=%v\n",
		caps.HighPrecision, caps.SOCD, caps.CustomLight, caps.Deadband, caps.PollRate, caps.MoreSwitch, caps.RapidStop, caps.ReleaseKeyRT, caps.GamePad)
	fmt.Printf("WinLock / NKRO:  DisableWin=%v Shift+Tab=%v Alt+Tab=%v Alt+F4=%v | 6KRO=%v\n",
		c.Info.WinLock.DisableWin, c.Info.WinLock.DisableShiftTab, c.Info.WinLock.DisableAltTab, c.Info.WinLock.DisableAltF4, c.Info.Is6KeyMode)
}

func runLight(args []string) {
	if len(args) == 0 || args[0] == "get" {
		fs := flag.NewFlagSet("light get", flag.ExitOnError)
		side := fs.Bool("side", false, "ler luz lateral")
		if len(args) > 0 {
			_ = fs.Parse(args[1:])
		}
		c := mustOpen()
		defer c.Close()

		lc, err := c.GetLight(*side)
		if err != nil {
			fatalf("Erro lendo RGB: %v", err)
		}
		caps, _ := c.GetLightList(*side)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"config": lc, "caps": caps})
		return
	}

	if args[0] == "set" {
		fs := flag.NewFlagSet("light set", flag.ExitOnError)
		side := fs.Bool("side", false, "luz lateral")
		mode := fs.Int("mode", -1, "ID do modo de iluminação")
		brightness := fs.Int("brightness", -1, "brilho (0..4)")
		speed := fs.Int("speed", -1, "velocidade (0..4)")
		dir := fs.Int("dir", -1, "direção (0..5)")
		color := fs.String("color", "", "cor principal (#RRGGBB)")
		bg := fs.String("bg", "", "cor de fundo (#RRGGBB)")
		rainbow := fs.String("rainbow", "", "fullColor true|false")
		power := fs.String("power", "", "on|off")
		_ = fs.Parse(args[1:])

		c := mustOpen()
		defer c.Close()

		cfg, err := c.GetLight(*side)
		if err != nil {
			fatalf("Erro lendo configuração RGB atual: %v", err)
		}
		if *mode >= 0 {
			cfg.Mode = uint8(*mode)
		}
		if *brightness >= 0 {
			cfg.Brightness = uint8(*brightness)
		}
		if *speed >= 0 {
			cfg.Speed = uint8(*speed)
		}
		if *dir >= 0 {
			cfg.Direction = uint8(*dir)
		}
		if *color != "" {
			rgb, err := parseHexRGB(*color)
			if err != nil {
				fatalf("%v", err)
			}
			cfg.Foreground = rgb
		}
		if *bg != "" {
			rgb, err := parseHexRGB(*bg)
			if err != nil {
				fatalf("%v", err)
			}
			cfg.Background = rgb
		}
		if *rainbow != "" {
			cfg.FullColor = strings.EqualFold(*rainbow, "true") || *rainbow == "1"
		}
		if *power != "" {
			cfg.PowerOn = strings.EqualFold(*power, "on") || strings.EqualFold(*power, "true") || *power == "1"
		}
		if err := c.SetLight(cfg, *side); err != nil {
			fatalf("Erro aplicando RGB: %v", err)
		}
		fmt.Println("Iluminação RGB aplicada com sucesso.")
		return
	}
	fatalf("Use: aulawin.exe light get | set [flags]")
}

func runTrigger(args []string) {
	if len(args) == 0 || args[0] == "get" {
		fs := flag.NewFlagSet("trigger get", flag.ExitOnError)
		keyArg := fs.String("key", "all", "tecla (ex: W, 46, all)")
		if len(args) > 0 {
			_ = fs.Parse(args[1:])
		}
		c := mustOpen()
		defer c.Close()

		company := "suoai"
		if spec, ok := layouts.FindDeviceSpec(c.Identity.Product); ok {
			company = spec.Company
		}
		tspec, err := c.GetMaxTriggerTravel(company)
		if err != nil {
			fatalf("Erro lendo curso máximo: %v", err)
		}
		kl, _ := layouts.LoadKeyLayout(c.Identity.Product)
		indices := resolveKeys(*keyArg, kl)
		if len(indices) == 0 {
			fatalf("Nenhuma tecla encontrada para %q", *keyArg)
		}
		nameByIdx := map[int]string{}
		if kl != nil {
			for _, k := range kl.Keys {
				nameByIdx[k.Index] = k.Name
			}
		}
		for _, idx := range indices {
			kt, err := c.GetKeyTrigger(idx)
			if err != nil {
				fatalf("Erro lendo tecla %d: %v", idx, err)
			}
			modeStr := "Normal"
			if kt.Mode == protocol.TriggerModeRTUnified {
				modeStr = "RT-Unified"
			} else if kt.Mode == protocol.TriggerModeRTSeparate {
				modeStr = "RT-Separate"
			}
			fmt.Printf("idx=%-3d %-7s | %-11s | Atuação=%.2fmm | Press=%.2fmm | Release=%.2fmm\n",
				idx, nameByIdx[idx], modeStr,
				float64(kt.Travel)*tspec.UnitMM,
				float64(kt.Interval1)*tspec.UnitMM,
				float64(kt.Interval2)*tspec.UnitMM)
		}
		return
	}

	if args[0] == "set" {
		fs := flag.NewFlagSet("trigger set", flag.ExitOnError)
		keysArg := fs.String("keys", "", "teclas: all, wasd, ou lista (ex: W,A,S,D ou 46,68)")
		travelMM := fs.Float64("travel", 1.2, "ponto de atuação em mm")
		rtMode := fs.String("rt", "off", "off | unified | separate")
		pressMM := fs.Float64("press", 0.3, "sensibilidade RT press em mm")
		releaseMM := fs.Float64("release", 0.3, "sensibilidade RT release em mm")
		_ = fs.Parse(args[1:])

		if *keysArg == "" {
			fatalf("Informe -keys (ex: -keys all ou -keys wasd)")
		}
		c := mustOpen()
		defer c.Close()

		company := "suoai"
		if spec, ok := layouts.FindDeviceSpec(c.Identity.Product); ok {
			company = spec.Company
		}
		tspec, err := c.GetMaxTriggerTravel(company)
		if err != nil {
			fatalf("Erro lendo curso máximo: %v", err)
		}
		kl, _ := layouts.LoadKeyLayout(c.Identity.Product)
		indices := resolveKeys(*keysArg, kl)
		if len(indices) == 0 {
			fatalf("Nenhuma tecla encontrada para %q", *keysArg)
		}

		var mode uint8 = protocol.TriggerModeNormal
		switch strings.ToLower(*rtMode) {
		case "off", "normal", "0":
			mode = protocol.TriggerModeNormal
		case "unified", "on", "1":
			mode = protocol.TriggerModeRTUnified
		case "separate", "sep", "2":
			mode = protocol.TriggerModeRTSeparate
		default:
			fatalf("Modo RT inválido: %s (use off, unified ou separate)", *rtMode)
		}

		travelRaw := mmToRaw(*travelMM, tspec.UnitMM, tspec.MinTravel, tspec.MaxTravel)
		pressRaw := mmToRaw(*pressMM, tspec.UnitMM, 1, tspec.MaxTravel/2)
		releaseRaw := pressRaw
		if mode == protocol.TriggerModeRTSeparate {
			releaseRaw = mmToRaw(*releaseMM, tspec.UnitMM, 1, tspec.MaxTravel/2)
		}

		if err := c.SetKeysTrigger(mode, indices, travelRaw, pressRaw, releaseRaw); err != nil {
			fatalf("Erro aplicando gatilho: %v", err)
		}
		fmt.Printf("Gatilho aplicado em %d tecla(s): travel=%.2fmm mode=0x%02X press=%.2fmm release=%.2fmm\n",
			len(indices), float64(travelRaw)*tspec.UnitMM, mode, float64(pressRaw)*tspec.UnitMM, float64(releaseRaw)*tspec.UnitMM)
		return
	}
	fatalf("Use: aulawin.exe trigger get | set [flags]")
}

func runDeadband(args []string) {
	if len(args) == 0 || args[0] == "get" {
		c := mustOpen()
		defer c.Close()
		tspec, _ := c.GetMaxTriggerTravel("suoai")
		db, err := c.GetDeadband()
		if err != nil {
			fatalf("Erro lendo deadband: %v", err)
		}
		kl, _ := layouts.LoadKeyLayout(c.Identity.Product)
		if kl != nil {
			for _, k := range kl.Keys {
				d := db[k.Index]
				fmt.Printf("idx=%-3d %-7s | Top=%.2fmm (raw %d) | Bottom=%.2fmm (raw %d)\n",
					k.Index, k.Name, float64(d.Top)*tspec.UnitMM, d.Top, float64(d.Bottom)*tspec.UnitMM, d.Bottom)
			}
		} else {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(db)
		}
		return
	}

	if args[0] == "set" {
		fs := flag.NewFlagSet("deadband set", flag.ExitOnError)
		keysArg := fs.String("keys", "all", "teclas: all, wasd, ou lista")
		topMM := fs.Float64("top", 0.1, "deadzone superior em mm")
		botMM := fs.Float64("bottom", 0.1, "deadzone inferior em mm")
		_ = fs.Parse(args[1:])

		c := mustOpen()
		defer c.Close()
		tspec, err := c.GetMaxTriggerTravel("suoai")
		if err != nil {
			fatalf("Erro lendo unidade de curso: %v", err)
		}
		cur, _ := c.GetDeadband()
		if cur == nil {
			cur = map[int]protocol.Deadband{}
		}
		kl, _ := layouts.LoadKeyLayout(c.Identity.Product)
		indices := resolveKeys(*keysArg, kl)
		topRaw := uint8(math.Round(*topMM / tspec.UnitMM))
		botRaw := uint8(math.Round(*botMM / tspec.UnitMM))
		for _, idx := range indices {
			cur[idx] = protocol.Deadband{Top: topRaw, Bottom: botRaw}
		}
		if err := c.SetDeadband(cur); err != nil {
			fatalf("Erro aplicando deadband: %v", err)
		}
		fmt.Printf("Deadzone aplicada em %d tecla(s): top=%.2fmm bottom=%.2fmm\n",
			len(indices), float64(topRaw)*tspec.UnitMM, float64(botRaw)*tspec.UnitMM)
		return
	}
	fatalf("Use: aulawin.exe deadband get | set [flags]")
}

func runProfile(args []string) {
	c := mustOpen()
	defer c.Close()

	if len(args) == 0 || args[0] == "get" {
		idx, err := c.GetProfileIndex()
		if err != nil {
			fatalf("Erro lendo perfil: %v", err)
		}
		fmt.Printf("Perfil ativo: %d\n", idx)
		return
	}
	if args[0] == "set" && len(args) >= 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 || n > 4 {
			fatalf("Perfil inválido: %s (use 0..4)", args[1])
		}
		if err := c.SetProfileIndex(uint8(n)); err != nil {
			fatalf("Erro trocando perfil: %v", err)
		}
		fmt.Printf("Perfil alterado para %d.\n", n)
		return
	}
	fatalf("Use: aulawin.exe profile get | set <0..4>")
}

func runMonitor() {
	c := mustOpen()
	defer c.Close()

	tspec, _ := c.GetMaxTriggerTravel("suoai")
	kl, _ := layouts.LoadKeyLayout(c.Identity.Product)
	var indices []int
	nameByIdx := map[int]string{}
	if kl != nil {
		for _, k := range kl.Keys {
			indices = append(indices, k.Index)
			nameByIdx[k.Index] = k.Name
		}
	}

	ch, unsub := c.SubscribeTravel()
	defer unsub()

	if err := c.StartTriggerTest(indices); err != nil {
		fatalf("Erro iniciando monitor de curso: %v", err)
	}
	defer c.StopTriggerTest()

	fmt.Printf("Monitor de curso ao vivo (%s, passo %.2fmm). Pressione teclas no teclado (Ctrl+C para sair)...\n",
		c.Identity.Product, tspec.UnitMM)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nMonitor encerrado.")
			return
		case s, ok := <-ch:
			if !ok {
				return
			}
			barLen := 0
			if tspec.MaxMM > 0 {
				barLen = int(math.Round((s.DepthMM / tspec.MaxMM) * 30))
				if barLen > 30 {
					barLen = 30
				}
				if barLen < 0 {
					barLen = 0
				}
			}
			bar := strings.Repeat("█", barLen) + strings.Repeat("░", 30-barLen)
			label := nameByIdx[s.KeyIndex]
			if label == "" {
				label = fmt.Sprintf("#%d", s.KeyIndex)
			}
			fmt.Printf("\rTecla %-7s (r%d,c%02d) | %5.2f mm | [%s] (raw=%3d)   ",
				label, s.Row, s.Col, s.DepthMM, bar, s.RawDepth)
		}
	}
}

func mustOpen() *protocol.Client {
	c, err := protocol.OpenAuto()
	if err != nil {
		fatalf("Erro conectando ao teclado: %v", err)
	}
	return c
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func parseHexRGB(s string) (protocol.RGB, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return protocol.RGB{}, fmt.Errorf("cor inválida %q (use #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return protocol.RGB{}, fmt.Errorf("cor inválida %q: %w", s, err)
	}
	return protocol.RGB{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}, nil
}

func mmToRaw(mm, unit float64, minRaw, maxRaw uint16) uint16 {
	if unit <= 0 {
		unit = 0.01
	}
	v := int(math.Round(mm / unit))
	if v < int(minRaw) {
		v = int(minRaw)
	}
	if maxRaw > 0 && v > int(maxRaw) {
		v = int(maxRaw)
	}
	return uint16(v)
}

func resolveKeys(spec string, kl *layouts.KeyLayout) []int {
	s := strings.TrimSpace(strings.ToLower(spec))
	if s == "all" {
		if kl != nil {
			out := make([]int, 0, len(kl.Keys))
			for _, k := range kl.Keys {
				out = append(out, k.Index)
			}
			return out
		}
		out := make([]int, protocol.MaxKeys)
		for i := range out {
			out[i] = i
		}
		return out
	}
	if s == "wasd" && kl != nil {
		return resolveKeys("KeyW,KeyA,KeyS,KeyD", kl)
	}
	parts := strings.Split(spec, ",")
	seen := map[int]bool{}
	var out []int
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" {
			continue
		}
		if idx, err := strconv.Atoi(tok); err == nil {
			if idx >= 0 && idx < protocol.MaxKeys && !seen[idx] {
				seen[idx] = true
				out = append(out, idx)
			}
			continue
		}
		if kl != nil {
			for _, k := range kl.Keys {
				if strings.EqualFold(k.Name, tok) || strings.EqualFold(k.Code, tok) || strings.EqualFold(k.Code, "Key"+tok) {
					if !seen[k.Index] {
						seen[k.Index] = true
						out = append(out, k.Index)
					}
					break
				}
			}
		}
	}
	return out
}
