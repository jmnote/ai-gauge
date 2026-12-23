package ui

import (
	"fmt"
	"io/fs"
	"sync"

	usageapp "github.com/jmnote/ai-gauge/internal/app"
	"github.com/jmnote/ai-gauge/internal/config"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// settingsChangedEvent is the Wails event name both windows listen for to
// stay in sync with settings the other one just saved.
const settingsChangedEvent = "aigauge:config-updated"

var singleInstanceKey = [32]byte{
	0x61, 0x69, 0x67, 0x61, 0x75, 0x67, 0x65, 0x2d,
	0x73, 0x69, 0x6e, 0x67, 0x6c, 0x65, 0x2d, 0x69,
	0x6e, 0x73, 0x74, 0x61, 0x6e, 0x63, 0x65, 0x2d,
	0x6b, 0x65, 0x79, 0x2d, 0x76, 0x31, 0x2d, 0x30,
}

type runtime struct {
	application    *application.App
	appService     *usageapp.App
	window         *application.WebviewWindow
	settingsWindow *application.WebviewWindow
	icon           []byte
	activeHotkey   string
	uiScale        int
	layoutMu       sync.Mutex
}

const (
	initialWindowWidth  = 250
	initialWindowHeight = 250
	minWindowWidth      = 200
	maxWindowWidth      = 600
)

func Run(frontendAssets fs.FS, icon []byte, startHidden, openSettings bool) error {
	rt := &runtime{icon: icon}
	appService := usageapp.NewApp(rt.setContentHeight, rt.setWindowWidth, rt.setAlwaysOnTop, rt.hideToTray, rt.showSettingsWindow, rt.emitSettingsChanged, rt.setGlobalHotkey)
	rt.appService = appService
	appService.SetSettingsContentHeightHandler(rt.setSettingsContentHeight)
	appService.SetUILayoutScaleHandler(rt.setUIScale)

	rt.application = application.New(application.Options{
		Name: "AI Gauge",
		Icon: icon,
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(frontendAssets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:      "com.aigauge.app",
			EncryptionKey: singleInstanceKey,
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				rt.showWindow()
			},
		},
	})
	rt.window = rt.application.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "AI Gauge",
		// Wails' asset server expects an index.html at the asset root
		// regardless of which URL a window is actually given (confirmed by a
		// dummy frontend/index.html alone fixing an otherwise-persistent 404)
		// - so the main window's page stays at the frontend root while
		// settings/provider, which are only ever opened by their explicit
		// URL, live under dialogs/.
		URL:           "/index.html",
		Width:         initialWindowWidth,
		Height:        initialWindowHeight,
		MinWidth:      minWindowWidth,
		MinHeight:     initialWindowHeight,
		MaxWidth:      maxWindowWidth,
		MaxHeight:     initialWindowHeight,
		DisableResize: false,
		Frameless:     true,
		Hidden:        startHidden,
		Windows: application.WindowsWindow{
			NonClientRegionSupport: true,
		},
	})
	rt.configureWindow()
	rt.configureTray()
	if openSettings {
		rt.application.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
			rt.showSettingsWindow()
		})
	}
	return rt.application.Run()
}

func workAreaSize(window *application.WebviewWindow) (int, int) {
	if screen, err := window.GetScreen(); err == nil && screen != nil {
		return screen.WorkArea.Width, screen.WorkArea.Height
	}
	return 0, 0
}

func minimumWindowWidth(scale int) int {
	return min(minWindowWidth*max(scale, 100)/100, maxWindowWidth)
}

func rescaleWindowWidth(width, from, to int) int {
	if from > 0 {
		width = (width*to + from/2) / from
	}
	return max(minimumWindowWidth(to), min(width, maxWindowWidth))
}

func (rt *runtime) setUIScale(scale int) {
	rt.layoutMu.Lock()
	defer rt.layoutMu.Unlock()
	previousScale := rt.uiScale
	rt.uiScale = scale
	if rt.window != nil && previousScale != scale {
		width, height := rt.window.Size()
		minimumWidth := minimumWindowWidth(scale)
		if workWidth, _ := workAreaSize(rt.window); workWidth > 0 {
			minimumWidth = min(minimumWidth, workWidth)
		}
		rt.window.SetMinSize(minimumWidth, height)
		rt.setWindowWidthLocked(rescaleWindowWidth(width, previousScale, scale))
	}
	if rt.settingsWindow != nil {
		width := 320 * scale / 100
		if workWidth, _ := workAreaSize(rt.settingsWindow); workWidth > 0 {
			width = min(width, workWidth)
		}
		_, height := rt.settingsWindow.Size()
		rt.settingsWindow.SetSize(width, height)
	}
}

func (rt *runtime) setContentHeight(height int) {
	rt.layoutMu.Lock()
	defer rt.layoutMu.Unlock()
	rt.setContentHeightLocked(height)
}

func (rt *runtime) setContentHeightLocked(height int) {
	if rt.window == nil {
		return
	}
	if _, workHeight := workAreaSize(rt.window); workHeight > 0 {
		height = min(height, workHeight)
	}
	width, currentHeight := rt.window.Size()
	if height == currentHeight {
		return
	}
	minimumWidth := minimumWindowWidth(rt.uiScale)
	if workWidth, _ := workAreaSize(rt.window); workWidth > 0 {
		minimumWidth = min(minimumWidth, workWidth)
	}
	// Resizing is enabled so the user can choose a width, but height remains
	// content-driven. Update the equal min/max height constraints in an order
	// that never temporarily crosses them, then apply the new content height.
	if height >= currentHeight {
		rt.window.SetMaxSize(maxWindowWidth, height)
		rt.window.SetMinSize(minimumWidth, height)
	} else {
		rt.window.SetMinSize(minimumWidth, height)
		rt.window.SetMaxSize(maxWindowWidth, height)
	}
	rt.window.SetSize(width, height)
	rt.clampWindow()
}

func (rt *runtime) setSettingsContentHeight(height int) {
	rt.layoutMu.Lock()
	defer rt.layoutMu.Unlock()
	if rt.settingsWindow == nil {
		return
	}
	if height < 300 {
		height = 300
	}
	if height > 1600 {
		height = 1600
	}
	if _, workHeight := workAreaSize(rt.settingsWindow); workHeight > 0 {
		height = min(height, workHeight)
	}
	width, _ := rt.settingsWindow.Size()
	rt.settingsWindow.SetSize(width, height)
}

func (rt *runtime) setWindowWidth(width int) {
	rt.layoutMu.Lock()
	defer rt.layoutMu.Unlock()
	rt.setWindowWidthLocked(width)
}

func (rt *runtime) setWindowWidthLocked(width int) {
	if rt.window == nil {
		return
	}
	_, height := rt.window.Size()
	width = max(width, minimumWindowWidth(rt.uiScale))
	if workWidth, _ := workAreaSize(rt.window); workWidth > 0 {
		width = min(width, workWidth)
	}
	rt.window.SetSize(width, height)
	rt.clampWindow()
}

// emitSettingsChanged broadcasts a settings update to every open window (main
// and settings) so whichever one did not make the change re-renders from it,
// replacing the previous design where each window's localStorage had to be
// reconciled with the others via a storage-event/Wails-event round trip.
func (rt *runtime) emitSettingsChanged(settings config.Settings) {
	if rt.application == nil {
		return
	}
	rt.application.Event.Emit(settingsChangedEvent, settings)
}

func (rt *runtime) setAlwaysOnTop(alwaysOnTop bool) {
	if rt.window == nil {
		return
	}
	rt.window.SetAlwaysOnTop(alwaysOnTop)
}

func (rt *runtime) setGlobalHotkey(enabled bool, shortcut string) error {
	if !enabled {
		if rt.activeHotkey == "" {
			return nil
		}
		err := rt.application.GlobalShortcut.Unregister(rt.activeHotkey)
		if err == nil {
			rt.activeHotkey = ""
		}
		return err
	}

	if shortcut == "" {
		return fmt.Errorf("a global hotkey must be selected")
	}
	if shortcut == rt.activeHotkey {
		return nil
	}
	if err := rt.application.GlobalShortcut.Register(shortcut, rt.toggleWindow); err != nil {
		return err
	}
	previousHotkey := rt.activeHotkey
	if previousHotkey != "" {
		if err := rt.application.GlobalShortcut.Unregister(previousHotkey); err != nil {
			_ = rt.application.GlobalShortcut.Unregister(shortcut)
			return err
		}
	}
	rt.activeHotkey = shortcut
	return nil
}

func (rt *runtime) showWindow() {
	if rt.window == nil {
		return
	}
	rt.window.Restore()
	rt.window.Show()
	rt.window.Focus()
}

// toggleWindow decides by actual OS window state rather than a remembered
// visible/hidden flag, so a hotkey press brings a visible-but-occluded
// window to the front instead of hiding it.
func (rt *runtime) toggleWindow() {
	if rt.window != nil && rt.window.IsVisible() && rt.window.IsFocused() {
		rt.hideToTray()
		return
	}
	rt.showWindow()
}

func (rt *runtime) hideToTray() {
	if rt.window == nil {
		return
	}
	rt.window.Hide()
}

func (rt *runtime) showSettingsWindow() {
	if rt.settingsWindow == nil {
		rt.createSettingsWindow()
	}
	rt.settingsWindow.Restore()
	rt.settingsWindow.Show()
	rt.settingsWindow.Focus()
}

func (rt *runtime) createSettingsWindow() {
	rt.settingsWindow = rt.application.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "settings",
		Title:           "AI Gauge - Settings",
		URL:             "/dialogs/settings.html",
		Width:           320,
		Height:          560,
		MinWidth:        320,
		MinHeight:       300,
		MaxWidth:        640,
		MaxHeight:       1600,
		DisableResize:   true,
		Frameless:       true,
		Windows:         application.WindowsWindow{NonClientRegionSupport: true},
		InitialPosition: application.WindowCentered,
		HideOnEscape:    true,
	})

	rt.settingsWindow.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if rt.appService != nil {
			_ = rt.appService.CleanupPendingProviderInstances()
		}
		event.Cancel()
		rt.settingsWindow.Hide()
	})

	rt.settingsWindow.RegisterHook(events.Common.WindowFocus, func(event *application.WindowEvent) {
		rt.application.Event.Emit("aigauge:window-focus", nil)
	})
}
