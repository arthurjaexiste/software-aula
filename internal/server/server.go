package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/arthurjaexiste/software-aula/internal/hid"
	"github.com/arthurjaexiste/software-aula/internal/layouts"
	"github.com/arthurjaexiste/software-aula/internal/protocol"
	"github.com/arthurjaexiste/software-aula/internal/ui"
)

type FullState struct {
	AppVersion      string                       `json:"appVersion,omitempty"`
	Connected       bool                         `json:"connected"`
	Error           string                       `json:"error,omitempty"`
	HIDInfo         *hid.DeviceInfo              `json:"hidInfo,omitempty"`
	Identity        *protocol.Identity           `json:"identity,omitempty"`
	Info            *protocol.DeviceInfoState    `json:"info,omitempty"`
	Layout          *layouts.KeyLayout           `json:"layout,omitempty"`
	TriggerSpec     *protocol.TriggerSpec        `json:"triggerSpec,omitempty"`
	Triggers        map[int]protocol.KeyTrigger  `json:"triggers,omitempty"`
	Deadband        map[int]protocol.Deadband    `json:"deadband,omitempty"`
	LightCaps       *protocol.LightCaps          `json:"lightCaps,omitempty"`
	SideLightCaps   *protocol.LightCaps          `json:"sideLightCaps,omitempty"`
	Light           *protocol.LightConfig        `json:"light,omitempty"`
	SideLight       *protocol.LightConfig        `json:"sideLight,omitempty"`
	CustomLight0    map[int]protocol.RGB         `json:"customLight0,omitempty"`
	CustomLight1    map[int]protocol.RGB         `json:"customLight1,omitempty"`
	PollRate        uint8                        `json:"pollRate"`
	ProfileIndex    int                          `json:"profileIndex"`
	Switches        []protocol.SwitchInfo        `json:"switches,omitempty"`
	LightModeNames  map[uint8]string             `json:"lightModeNames"`
	SideModeNames   map[uint8]string             `json:"sideModeNames"`
	DirectionNames  map[uint8]string             `json:"directionNames"`
}

type Server struct {
	mu           sync.Mutex
	appVersion   string
	client       *protocol.Client
	state        FullState
	travelActive int
}

func New(appVersion string) *Server {
	if appVersion == "" {
		appVersion = "dev"
	}
	return &Server{
		appVersion: appVersion,
		state: FullState{
			AppVersion:     appVersion,
			ProfileIndex:   -1,
			LightModeNames: protocol.LightModeNames,
			SideModeNames:  protocol.SideLightModeNames,
			DirectionNames: protocol.DirectionNames,
		},
	}
}

func (s *Server) ConnectAndSync() FullState {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.client != nil {
		_ = s.client.Close()
		s.client = nil
	}

	st := FullState{
		AppVersion:     s.appVersion,
		ProfileIndex:   -1,
		LightModeNames: protocol.LightModeNames,
		SideModeNames:  protocol.SideLightModeNames,
		DirectionNames: protocol.DirectionNames,
	}

	c, err := protocol.OpenAuto()
	if err != nil {
		st.Error = err.Error()
		s.state = st
		return st
	}
	s.client = c
	st.Connected = true
	hInfo := c.DeviceInfo()
	st.HIDInfo = &hInfo
	id := c.Identity
	st.Identity = &id
	info := c.Info
	st.Info = &info

	// Load embedded layout matching product (or fallback to SI2825HEARGB)
	company := "suoai"
	if spec, ok := layouts.FindDeviceSpec(id.Product); ok {
		company = spec.Company
	}
	kl, err := layouts.LoadKeyLayout(id.Product)
	if err != nil {
		kl, _ = layouts.LoadKeyLayout("SI2825HEARGB")
	}
	st.Layout = kl

	// Light caps & configs
	if lc, err := c.GetLightList(false); err == nil {
		st.LightCaps = &lc
	}
	if slc, err := c.GetLightList(true); err == nil && len(slc.Modes) > 0 {
		st.SideLightCaps = &slc
	}
	if l, err := c.GetLight(false); err == nil {
		st.Light = &l
	}
	if st.SideLightCaps != nil {
		if sl, err := c.GetLight(true); err == nil {
			st.SideLight = &sl
		}
	}
	if info.Capabilities.CustomLight {
		if c0, err := c.GetCustomLight(0); err == nil {
			st.CustomLight0 = c0
		}
		if c1, err := c.GetCustomLight(1); err == nil {
			st.CustomLight1 = c1
		}
	}

	// Trigger spec & per-key triggers
	if hInfo.ProductID != 0xC345 {
		if tspec, err := c.GetMaxTriggerTravel(company); err == nil {
			st.TriggerSpec = &tspec
		}
		if kl != nil {
			indices := make([]int, 0, len(kl.Keys))
			for _, k := range kl.Keys {
				indices = append(indices, k.Index)
			}
			if trigs, err := c.GetAllKeyTriggers(indices); err == nil {
				st.Triggers = trigs
			}
		}
		if info.Capabilities.PollRate {
			if pr, err := c.GetPollRate(); err == nil {
				st.PollRate = pr
			}
		}
		if info.Capabilities.Deadband {
			if db, err := c.GetDeadband(); err == nil {
				st.Deadband = db
			}
		}
		if info.Capabilities.MoreSwitch {
			if sws, err := c.GetSupportedSwitches(); err == nil {
				st.Switches = sws
			}
		}
	}

	if pidx, err := c.GetProfileIndex(); err == nil {
		st.ProfileIndex = pidx
	}

	s.state = st
	return st
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		if s.travelActive > 0 {
			_ = s.client.StopTriggerTest()
			s.travelActive = 0
		}
		_ = s.client.Close()
		s.client = nil
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/connect", s.handleConnect)
	mux.HandleFunc("/api/disconnect", s.handleDisconnect)
	mux.HandleFunc("/api/light", s.handleSetLight)
	mux.HandleFunc("/api/light/custom", s.handleSetCustomLight)
	mux.HandleFunc("/api/trigger", s.handleSetTrigger)
	mux.HandleFunc("/api/trigger/reset", s.handleResetTrigger)
	mux.HandleFunc("/api/deadband", s.handleSetDeadband)
	mux.HandleFunc("/api/profile", s.handleSetProfile)
	mux.HandleFunc("/api/performance", s.handleSetPerformance)
	mux.HandleFunc("/api/pollrate", s.handleSetPollRate)
	mux.HandleFunc("/api/travel/stream", s.handleTravelStream)
	mux.Handle("/", http.FileServer(http.FS(ui.StaticFS())))
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	c := s.client
	st := s.state
	s.mu.Unlock()

	if c != nil && r.URL.Query().Get("refresh") == "1" {
		if info, err := c.GetInfo(); err == nil {
			s.mu.Lock()
			s.state.Info = &info
			st = s.state
			s.mu.Unlock()
		}
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	st := s.ConnectAndSync()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	s.Close()
	s.mu.Lock()
	s.state.Connected = false
	st := s.state
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSetLight(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		Side   bool                 `json:"side"`
		Config protocol.LightConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	if err := c.SetLight(req.Config, req.Side); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	cfgCopy := req.Config
	if req.Side {
		s.state.SideLight = &cfgCopy
	} else {
		s.state.Light = &cfgCopy
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetCustomLight(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		Slot   int                     `json:"slot"`
		Colors map[string]protocol.RGB `json:"colors"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	var merged map[int]protocol.RGB
	if req.Slot == 0 {
		merged = cloneRGBMap(s.state.CustomLight0)
	} else {
		merged = cloneRGBMap(s.state.CustomLight1)
	}
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	for k, v := range req.Colors {
		if idx, err := strconv.Atoi(k); err == nil && idx >= 0 && idx < protocol.MaxKeys {
			merged[idx] = v
		}
	}
	if err := c.SetCustomLight(req.Slot, merged); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	if req.Slot == 0 {
		s.state.CustomLight0 = merged
	} else {
		s.state.CustomLight1 = merged
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func cloneRGBMap(in map[int]protocol.RGB) map[int]protocol.RGB {
	out := make(map[int]protocol.RGB, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (s *Server) handleSetTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		Mode      uint8  `json:"mode"`
		Indices   []int  `json:"indices"`
		Travel    uint16 `json:"travel"`
		Interval1 uint16 `json:"interval1"`
		Interval2 uint16 `json:"interval2"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	if err := c.SetKeysTrigger(req.Mode, req.Indices, req.Travel, req.Interval1, req.Interval2); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	if s.state.Triggers == nil {
		s.state.Triggers = make(map[int]protocol.KeyTrigger)
	}
	for _, idx := range req.Indices {
		s.state.Triggers[idx] = protocol.KeyTrigger{
			Index:     idx,
			Mode:      req.Mode,
			Travel:    req.Travel,
			Interval1: req.Interval1,
			Interval2: req.Interval2,
		}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResetTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	if err := c.ResetTrigger(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	time.Sleep(150 * time.Millisecond)
	st := s.ConnectAndSync()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSetDeadband(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		Indices []int  `json:"indices"`
		Top     uint8  `json:"top"`
		Bottom  uint8  `json:"bottom"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	merged := make(map[int]protocol.Deadband, len(s.state.Deadband))
	for k, v := range s.state.Deadband {
		merged[k] = v
	}
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	for _, idx := range req.Indices {
		if idx >= 0 && idx < protocol.MaxKeys {
			merged[idx] = protocol.Deadband{Top: req.Top, Bottom: req.Bottom}
		}
	}
	if err := c.SetDeadband(merged); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	s.state.Deadband = merged
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		Index uint8 `json:"index"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	if err := c.SetProfileIndex(req.Index); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	time.Sleep(150 * time.Millisecond)
	st := s.ConnectAndSync()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSetPerformance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		WinLock protocol.WinLock `json:"winLock"`
		Is6Key  bool             `json:"is6Key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	if err := c.SetPerformance(req.WinLock, req.Is6Key); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	if s.state.Info != nil {
		s.state.Info.WinLock = req.WinLock
		s.state.Info.Is6KeyMode = req.Is6Key
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetPollRate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		Rate uint8 `json:"rate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "teclado não conectado"})
		return
	}
	if err := c.SetPollRate(req.Rate); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restarting": true})
}

func (s *Server) handleTravelStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	c := s.client
	var indices []int
	if s.state.Layout != nil {
		for _, k := range s.state.Layout.Keys {
			indices = append(indices, k.Index)
		}
	}
	if c == nil {
		s.mu.Unlock()
		http.Error(w, "teclado não conectado", http.StatusServiceUnavailable)
		return
	}
	s.travelActive++
	needStart := s.travelActive == 1
	s.mu.Unlock()

	if needStart {
		_ = c.StartTriggerTest(indices)
	}

	ch, unsub := c.SubscribeTravel()
	defer func() {
		unsub()
		s.mu.Lock()
		s.travelActive--
		needStop := s.travelActive <= 0
		if needStop {
			s.travelActive = 0
		}
		curClient := s.client
		s.mu.Unlock()
		if needStop && curClient != nil {
			_ = curClient.StopTriggerTest()
		}
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	fmt.Fprintf(w, "event: ready\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	keepAlive := time.NewTicker(10 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case sample, open := <-ch:
			if !open {
				return
			}
			b, _ := json.Marshal(sample)
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}

// Run starts the HTTP server on listenAddr (e.g., "127.0.0.1:0"), optionally opens a desktop app window, and blocks until ctx is done.
func (s *Server) Run(ctx context.Context, listenAddr string, openWindow bool) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String()
	httpSrv := &http.Server{Handler: s.Handler()}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	// Initial connection attempt (non-fatal if keyboard is unplugged)
	st := s.ConnectAndSync()
	if st.Connected && st.Identity != nil {
		log.Printf("Conectado ao teclado %s (v%s) em %s", st.Identity.Product, st.Identity.Version, url)
	} else {
		log.Printf("Servidor iniciado em %s (aguardando teclado: %s)", url, st.Error)
	}

	if openWindow {
		go func() {
			time.Sleep(200 * time.Millisecond)
			openDesktopWindow(url)
		}()
	}

	err = httpSrv.Serve(ln)
	s.Close()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func openDesktopWindow(url string) {
	// Prefer Edge or Chrome in clean --app mode so it feels like a native desktop executable.
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, bin := range candidates {
		if bin != "" {
			if _, err := os.Stat(bin); err == nil {
				cmd := exec.Command(bin, "--app="+url, "--window-size=1180,790")
				if err := cmd.Start(); err == nil {
					return
				}
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
