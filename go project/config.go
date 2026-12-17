package main

import "telah3/internal/core"

// The desktop layer keeps these aliases so existing Walk widgets remain thin
// adapters while serialized state and path rules live in the UI-free core.
type Settings = core.Settings
type Config = core.Config
type UIState = core.UIState
type RefState = core.RefState
type FLState = core.FLState
type ImgState = core.ImgState
type UpscaleState = core.UpscaleState

func defaultSettings() Settings               { return core.DefaultSettings() }
func setEnv(e []string, k, v string) []string { return core.SetEnv(e, k, v) }
func defaultUI() UIState                      { return core.DefaultUI() }
func defaultConfig() Config                   { return core.DefaultConfig() }
func configFilePath() string                  { return core.ConfigFilePath() }
func loadConfig(p string) Config              { return core.LoadConfig(p) }
func mergeSettings(s Settings) Settings       { return core.MergeSettings(s) }
func mergeUI(u UIState) UIState               { return core.MergeUI(u) }
func padSlots(s []string) []string            { return core.PadSlots(s) }
func saveConfig(p string, c Config) error     { return core.SaveConfig(p, c) }
func fileExists(p string) bool                { return core.FileExists(p) }
func dirExists(p string) bool                 { return core.DirExists(p) }
