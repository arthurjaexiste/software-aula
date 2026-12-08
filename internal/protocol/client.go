package protocol

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/arthurjaexiste/software-aula/internal/hid"
)

type waiter struct {
	match func(p []byte) bool
	ch    chan []byte
}

// Client manages a live native HID session to an AULA/Suoai keyboard.
type Client struct {
	dev *hid.Device

	cmdMu sync.Mutex // serializes request-response exchanges

	mu           sync.Mutex
	waiters      map[int]*waiter
	nextWaiterID int
	travelSubs   map[int]chan TravelSample
	nextSubID    int
	unitMM       float64
	closed       bool
	stopCh       chan struct{}
	doneCh       chan struct{}

	Identity Identity
	Info     DeviceInfoState
	Spec     TriggerSpec
}

// FindCompatibleDevices enumerates all connected HID interfaces matching usagePage 0xFF1B, usage 0x0091.
func FindCompatibleDevices() ([]hid.DeviceInfo, error) {
	all, err := hid.Enumerate(0, 0, UsagePage, Usage)
	if err != nil {
		return nil, err
	}
	// Filter to known VID/PIDs first; if none match known VID/PIDs, still return any 0xFF1B/0x0091 match.
	var known []hid.DeviceInfo
	for _, d := range all {
		for _, vp := range KnownDevices {
			if d.VendorID == vp.VID && d.ProductID == vp.PID {
				known = append(known, d)
				break
			}
		}
	}
	if len(known) > 0 {
		return known, nil
	}
	return all, nil
}

// OpenAuto finds and opens the first compatible AULA keyboard and reads its Identity + DeviceInfo.
func OpenAuto() (*Client, error) {
	devs, err := FindCompatibleDevices()
	if err != nil {
		return nil, err
	}
	if len(devs) == 0 {
		return nil, errors.New("nenhum teclado AULA compatível (usagePage 0xFF1B / usage 0x0091) encontrado")
	}

	var lastErr error
	for _, info := range devs {
		c, err := OpenPath(info.Path)
		if err != nil {
			lastErr = err
			continue
		}
		if _, err := c.Identify(); err != nil {
			lastErr = err
			c.Close()
			continue
		}
		_, _ = c.GetInfo()
		return c, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("falha ao abrir interface HID do teclado")
}

// OpenPath opens a specific Windows HID device path.
func OpenPath(path string) (*Client, error) {
	dev, err := hid.OpenPath(path)
	if err != nil {
		return nil, err
	}
	c := &Client{
		dev:        dev,
		waiters:    make(map[int]*waiter),
		travelSubs: make(map[int]chan TravelSample),
		unitMM:     0.01,
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func (c *Client) DeviceInfo() hid.DeviceInfo {
	return c.dev.Info
}

func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	close(c.stopCh)
	for id, ch := range c.travelSubs {
		close(ch)
		delete(c.travelSubs, id)
	}
	c.mu.Unlock()

	err := c.dev.Close()
	<-c.doneCh
	return err
}

func (c *Client) readLoop() {
	defer close(c.doneCh)
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}
		reportID, payload, err := c.dev.ReadReport(150 * time.Millisecond)
		if err != nil {
			if errors.Is(err, hid.ErrTimeout) {
				continue
			}
			// Device disconnected or closed
			return
		}
		if reportID != ReportID || len(payload) < 5 {
			continue
		}
		pkt := make([]byte, len(payload))
		copy(pkt, payload)

		c.mu.Lock()
		unitMM := c.unitMM
		for _, w := range c.waiters {
			if w.match(pkt) {
				select {
				case w.ch <- pkt:
				default:
				}
			}
		}
		if pkt[0] == CmdTrigger && len(pkt) >= 10 && pkt[5] == 0x01 && len(c.travelSubs) > 0 {
			if sample, ok := ParseTravelSample(pkt, unitMM); ok {
				sample.Timestamp = time.Now().UnixMilli()
				for _, ch := range c.travelSubs {
					select {
					case ch <- sample:
					default:
						// Drop oldest if subscriber is slow
						select {
						case <-ch:
						default:
						}
						select {
						case ch <- sample:
						default:
						}
					}
				}
			}
		}
		c.mu.Unlock()
	}
}

func (c *Client) addWaiter(bufSize int, match func(p []byte) bool) (int, chan []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := c.nextWaiterID
	c.nextWaiterID++
	ch := make(chan []byte, bufSize)
	c.waiters[id] = &waiter{match: match, ch: ch}
	return id, ch
}

func (c *Client) removeWaiter(id int) {
	c.mu.Lock()
	delete(c.waiters, id)
	c.mu.Unlock()
}

func (c *Client) sendAndWait(payload []byte, timeout time.Duration, match func(p []byte) bool) ([]byte, error) {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	wid, ch := c.addWaiter(8, match)
	defer c.removeWaiter(wid)

	if err := c.dev.WriteReport(ReportID, payload, time.Second); err != nil {
		return nil, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case resp := <-ch:
		return resp, nil
	case <-timer.C:
		return nil, fmt.Errorf("timeout aguardando resposta para CMD 0x%02X", payload[0])
	case <-c.stopCh:
		return nil, hid.ErrClosed
	}
}

func (c *Client) sendOnly(payload []byte) error {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()
	return c.dev.WriteReport(ReportID, payload, time.Second)
}

// Identify sends CMD 0x0D and parses product/version.
func (c *Client) Identify() (Identity, error) {
	resp, err := c.sendAndWait(BuildIdentify(), 1500*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdIdentify && p[3] == 0x00
	})
	if err != nil {
		return Identity{}, err
	}
	id, err := ParseIdentify(resp)
	if err != nil {
		return Identity{}, err
	}
	c.Identity = id
	return id, nil
}

// GetInfo sends CMD 0x01 and returns capabilities, battery, wireless mode, WinLock and 6KRO state.
func (c *Client) GetInfo() (DeviceInfoState, error) {
	resp, err := c.sendAndWait(BuildInfo(), 1500*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdInfo
	})
	if err != nil {
		return DeviceInfoState{}, err
	}
	info, err := ParseInfo(resp)
	if err != nil {
		return DeviceInfoState{}, err
	}
	c.Info = info
	return info, nil
}

// GetLightList queries supported modes and max brightness/speed for main (0x0A) or side (0x02) lighting.
func (c *Client) GetLightList(side bool) (LightCaps, error) {
	cmd := uint8(CmdLightList)
	timeout := 1200 * time.Millisecond
	if side {
		cmd = CmdSideLightList
		timeout = 400 * time.Millisecond
	}
	resp, err := c.sendAndWait(BuildLightList(side), timeout, func(p []byte) bool {
		return p[0] == cmd
	})
	if err != nil {
		return LightCaps{}, err
	}
	return ParseLightList(resp)
}

// GetLight reads current RGB configuration for main (0x07) or side (0x08) lighting.
func (c *Client) GetLight(side bool) (LightConfig, error) {
	cmd := uint8(CmdLight)
	if side {
		cmd = CmdSideLight
	}
	resp, err := c.sendAndWait(BuildGetLight(side), 1500*time.Millisecond, func(p []byte) bool {
		return p[0] == cmd
	})
	if err != nil {
		return LightConfig{}, err
	}
	return ParseLight(resp)
}

// SetLight writes RGB configuration for main (0x07) or side (0x08) lighting.
func (c *Client) SetLight(cfg LightConfig, side bool) error {
	return c.sendOnly(BuildSetLight(cfg, side))
}

// GetCustomLight reads per-key custom RGB colors for slot 0 or 1 (8 pages).
func (c *Client) GetCustomLight(slot int) (map[int]RGB, error) {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	sub := uint8(0x80)
	if slot != 0 {
		sub = 0x81
	}
	wid, ch := c.addWaiter(16, func(p []byte) bool {
		return p[0] == CmdCustomLight && p[1] == sub
	})
	defer c.removeWaiter(wid)

	if err := c.dev.WriteReport(ReportID, BuildGetCustomLight(slot), time.Second); err != nil {
		return nil, err
	}

	colors := make(map[int]RGB)
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case p := <-ch:
			page := int(p[2])<<8 | int(p[3])
			n := int(p[4])
			if 5+n > len(p) {
				n = len(p) - 5
			}
			data := p[5 : 5+n]
			for i := 0; i < len(data)/3; i++ {
				keyIdx := 18*page + i
				colors[keyIdx] = RGB{R: data[3*i], G: data[3*i+1], B: data[3*i+2]}
			}
			if page >= 7 {
				return colors, nil
			}
		case <-deadline.C:
			if len(colors) > 0 {
				return colors, nil
			}
			return nil, errors.New("timeout lendo iluminação customizada por tecla")
		case <-c.stopCh:
			return nil, hid.ErrClosed
		}
	}
}

// SetCustomLight writes per-key custom RGB colors for slot 0 or 1.
func (c *Client) SetCustomLight(slot int, colors map[int]RGB) error {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()
	packets := BuildSetCustomLightPackets(slot, colors)
	for _, pkt := range packets {
		if err := c.dev.WriteReport(ReportID, pkt, time.Second); err != nil {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}

// GetMaxTriggerTravel reads CMD 0x21 sub 0x04 and updates the client's unitMM.
func (c *Client) GetMaxTriggerTravel(company string) (TriggerSpec, error) {
	resp, err := c.sendAndWait(BuildReadMaxTriggerTravel(), 1500*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdTrigger && len(p) >= 11 && p[5] == 0x04
	})
	if err != nil {
		return TriggerSpec{}, err
	}
	spec, err := ParseMaxTriggerTravel(resp, c.Info.Capabilities.HighPrecision, company)
	if err != nil {
		return TriggerSpec{}, err
	}
	c.mu.Lock()
	c.unitMM = spec.UnitMM
	c.mu.Unlock()
	c.Spec = spec
	return spec, nil
}

// GetKeyTrigger reads trigger/RT settings for a single matrix key index.
func (c *Client) GetKeyTrigger(index int) (KeyTrigger, error) {
	resp, err := c.sendAndWait(BuildReadKeyTrigger(index), 800*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdTrigger && len(p) >= 15 && p[5] == 0x05
	})
	if err != nil {
		return KeyTrigger{}, err
	}
	return ParseKeyTrigger(index, resp)
}

// GetAllKeyTriggers reads trigger/RT settings for every given key index sequentially.
func (c *Client) GetAllKeyTriggers(indices []int) (map[int]KeyTrigger, error) {
	out := make(map[int]KeyTrigger, len(indices))
	for _, idx := range indices {
		kt, err := c.GetKeyTrigger(idx)
		if err != nil {
			return out, fmt.Errorf("erro lendo gatilho da tecla %d: %w", idx, err)
		}
		out[idx] = kt
	}
	return out, nil
}

// SetKeysTrigger applies actuation and Rapid Trigger settings to one or more keys.
func (c *Client) SetKeysTrigger(mode uint8, indices []int, travel, interval1, interval2 uint16) error {
	if len(indices) == 0 {
		return errors.New("nenhuma tecla selecionada")
	}
	return c.sendOnly(BuildSetAnyTrigger(mode, indices, travel, interval1, interval2))
}

// ResetTrigger resets all key actuation/RT settings to factory defaults.
func (c *Client) ResetTrigger() error {
	return c.sendOnly(BuildResetTrigger())
}

// StartTriggerTest enables live key depth streaming (CMD 0x21 sub 0x02).
func (c *Client) StartTriggerTest(indices []int) error {
	return c.sendOnly(BuildOpenTriggerTest(indices))
}

// StopTriggerTest disables live key depth streaming (CMD 0x21 sub 0x03).
func (c *Client) StopTriggerTest() error {
	return c.sendOnly(BuildCloseTriggerTest())
}

// SubscribeTravel registers a channel to receive live TravelSample reports.
func (c *Client) SubscribeTravel() (<-chan TravelSample, func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := c.nextSubID
	c.nextSubID++
	ch := make(chan TravelSample, 64)
	c.travelSubs[id] = ch
	unsub := func() {
		c.mu.Lock()
		if existing, ok := c.travelSubs[id]; ok {
			delete(c.travelSubs, id)
			close(existing)
		}
		c.mu.Unlock()
	}
	return ch, unsub
}

// GetDeadband reads top/bottom deadzone for all keys (5 pages, CMD 0x26 sub 0x00).
func (c *Client) GetDeadband() (map[int]Deadband, error) {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	wid, ch := c.addWaiter(16, func(p []byte) bool {
		return p[0] == CmdDeadband && p[1] == 0x00
	})
	defer c.removeWaiter(wid)

	if err := c.dev.WriteReport(ReportID, BuildReadDeadband(), time.Second); err != nil {
		return nil, err
	}

	out := make(map[int]Deadband)
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case p := <-ch:
			page := int(p[2])<<8 | int(p[3])
			n := int(p[4])
			if 5+n > len(p) {
				n = len(p) - 5
			}
			data := p[5 : 5+n]
			const perPage = 0x1D // 29 keys per page
			for i := 0; i < perPage && 2*i+1 < len(data); i++ {
				keyIdx := page*perPage + i
				if keyIdx < MaxKeys {
					out[keyIdx] = Deadband{Top: data[2*i], Bottom: data[2*i+1]}
				}
			}
			if page >= 4 {
				return out, nil
			}
		case <-deadline.C:
			if len(out) > 0 {
				return out, nil
			}
			return nil, errors.New("timeout lendo deadband")
		case <-c.stopCh:
			return nil, hid.ErrClosed
		}
	}
}

// SetDeadband writes top/bottom deadzone for all keys (5 pages, CMD 0x26 sub 0x01).
func (c *Client) SetDeadband(entries map[int]Deadband) error {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()
	for _, pkt := range BuildSetDeadbandPackets(entries) {
		if err := c.dev.WriteReport(ReportID, pkt, time.Second); err != nil {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}

// GetPollRate reads current USB polling rate (1, 2, 4, 8 kHz).
func (c *Client) GetPollRate() (uint8, error) {
	resp, err := c.sendAndWait(BuildReadPollRate(), 1500*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdTrigger && len(p) >= 7 && p[5] == 0x09
	})
	if err != nil {
		return 0, err
	}
	return resp[6], nil
}

// SetPollRate sets USB polling rate (1, 2, 4, or 8 kHz). Note: restarts the keyboard!
func (c *Client) SetPollRate(rate uint8) error {
	if rate != 1 && rate != 2 && rate != 4 && rate != 8 {
		return fmt.Errorf("polling rate inválido: %d (use 1, 2, 4 ou 8)", rate)
	}
	return c.sendOnly(BuildSetPollRate(rate))
}

// GetProfileIndex reads current active onboard profile (CMD 0x21 sub 0x11).
func (c *Client) GetProfileIndex() (int, error) {
	resp, err := c.sendAndWait(BuildGetProfileIndex(), 400*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdTrigger && len(p) >= 7 && p[5] == 0x11
	})
	if err != nil {
		return -1, err
	}
	return int(resp[6]), nil
}

// SetProfileIndex switches active onboard profile (CMD 0x21 sub 0x12).
func (c *Client) SetProfileIndex(idx uint8) error {
	return c.sendOnly(BuildSetProfileIndex(idx))
}

// SetPerformance writes WinLock bitflags and NKRO/6KRO mode (CMD 0x14).
func (c *Client) SetPerformance(wl WinLock, is6Key bool) error {
	return c.sendOnly(BuildSetPerformance(wl, is6Key))
}

// GetSupportedSwitches queries supported magnetic switch IDs (CMD 0x25 sub 0x00).
func (c *Client) GetSupportedSwitches() ([]SwitchInfo, error) {
	resp, err := c.sendAndWait(BuildGetSwitchList(), 1500*time.Millisecond, func(p []byte) bool {
		return p[0] == CmdSwitch && p[1] == 0x00
	})
	if err != nil {
		return nil, err
	}
	n := int(resp[4])
	if n < 2 || 5+n > len(resp) {
		return nil, nil
	}
	data := resp[5 : 5+n]
	count := int(data[0])<<8 | int(data[1])
	var list []SwitchInfo
	for i := 0; i < count && 2+i < len(data); i++ {
		id := data[2+i]
		if sw, ok := SwitchCatalog[id]; ok {
			list = append(list, sw)
		} else {
			list = append(list, SwitchInfo{ID: id, Code: fmt.Sprintf("SW%d", id), Name: fmt.Sprintf("Switch #%d", id), TravelMM: 3.4, ColorHex: "#888888"})
		}
	}
	return list, nil
}
