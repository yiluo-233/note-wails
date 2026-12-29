package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WindowState 记录窗口的正常尺寸与最大化状态。
type WindowState struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized"`
}

const (
	defaultWindowWidth  = 900
	defaultWindowHeight = 670
)

// LoadWindowState 读取上次保存的窗口状态，不存在或无效时返回默认值。
func LoadWindowState(dataDir string) WindowState {
	state := WindowState{
		Width:     defaultWindowWidth,
		Height:    defaultWindowHeight,
		Maximized: false,
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "window-state.json"))
	if err != nil {
		return state
	}
	var saved WindowState
	if err := json.Unmarshal(raw, &saved); err != nil {
		return state
	}
	if saved.Width >= 400 && saved.Height >= 300 {
		state = saved
	}
	return state
}

// SaveWindowState 将窗口尺寸与最大化状态持久化到本地文件。
func SaveWindowState(dataDir string, state WindowState) error {
	if state.Width < 400 || state.Height < 300 {
		return nil
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, "window-state.json"), raw, 0o644)
}
