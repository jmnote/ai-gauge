package ui

import (
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"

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
	layoutMu       sync.Mutex
	contentHeight  atomic.Int32
	sizing         atomic.Bool
	uiScale        atomic.Int32
	drag           dragState
	restore        *windowRestore
	maximized      atomic.Bool
}

const (
	initialWindowWidth  = 250
	initialWindowHeight = 250
	minWindowHeight     = 100
	defaultWindowWidth  = 250
	minWindowWidth      = 200
	maxWindowWidth      = 1000
	settingsWindowWidth = 400
)

func Run(frontendAssets fs.FS, icon []byte, startHidden, openSettings bool) error {
	rt := &runtime{icon: icon}
	appService := usageapp.NewApp(rt.setContentHeight, rt.setWindowWidth, rt.setAlwaysOnTop, rt.hideToTray, rt.showSettingsWindow, rt.emitSettingsChanged, rt.setGlobalHotkey)
	rt.appService = appService
	appService.SetSettingsContentHeightHandler(rt.setSettingsContentHeight)
	appService.SetResetUIScaleHandler(rt.resetUIScale)
	appService.SetResetWindowWidthHandler(rt.resetWindowWidth)
	appService.SetToggleMaximizeHandler(rt.toggleMaximize)
	rt.uiScale.Store(100)
	if settings, err := appService.GetSettings(); err == nil {
		rt.uiScale.Store(int32(settings.UIScale))
	}

	rt.application = application.New(application.Options{
		Name: "AI Gauge",
		Icon: icon,
		Windows: application.WindowsOptions{
			WndProcInterceptor: rt.interceptMessage,
		},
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
		URL:                 "/index.html",
		Width:               initialWindowWidth,
		Height:              initialWindowHeight,
		MinWidth:            minWindowWidth,
		MinHeight:           minWindowHeight,
		MaxWidth:            maxWindowWidth,
		DisableResize:       false,
		MaximiseButtonState: application.ButtonDisabled,
		Frameless:           true,
		Hidden:              startHidden,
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

func (rt *runtime) setContentHeight(height int) {
	rt.contentHeight.Store(int32(height))
	rt.fitContentHeight()
}

func (rt *runtime) fitContentHeight() {
	rt.layoutMu.Lock()
	defer rt.layoutMu.Unlock()
	if rt.window == nil || rt.sizing.Load() {
		return
	}
	if rt.maximized.Load() {
		rt.fitMaximizedLocked()
		return
	}
	width, _ := rt.window.Size()
	rt.resizeWindowLocked(width)
}

func (rt *runtime) resizeWindowLocked(width int) {
	currentWidth, currentHeight := rt.window.Size()
	workWidth, workHeight := workAreaSize(rt.window)
	width = max(width, narrowestWidth(int(rt.uiScale.Load())))
	if workWidth > 0 {
		width = min(width, workWidth)
	}
	height := currentHeight
	if contentHeight := int(rt.contentHeight.Load()); contentHeight > 0 {
		height = scaledHeight(contentHeight, int(rt.uiScale.Load()), workHeight)
	}
	if width == currentWidth && height == currentHeight {
		return
	}
	x, y := rt.window.Position()
	rt.window.SetSize(width, height)
	if screen, err := rt.window.GetScreen(); err == nil && screen != nil {
		if anchored := anchoredX(x, currentWidth, width, screen.WorkArea.X, screen.WorkArea.Width); anchored != x {
			rt.window.SetPosition(anchored, y)
		}
	}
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
	if rt.window != nil && !rt.maximized.Load() {
		rt.resizeWindowLocked(width)
	}
}

func (rt *runtime) resetUIScale() {
	rt.layoutMu.Lock()
	if rt.window != nil && !rt.maximized.Load() {
		width, _ := rt.window.Size()
		rt.applyScaleLocked(100, rescaledWidth(width, int(rt.uiScale.Load()), 100))
	}
	rt.layoutMu.Unlock()
	rt.saveLayout()
}

func (rt *runtime) resetWindowWidth() {
	rt.setWindowWidth(defaultWindowWidth * int(rt.uiScale.Load()) / 100)
	rt.saveLayout()
}

func (rt *runtime) saveLayout() {
	rt.layoutMu.Lock()
	if rt.window == nil || rt.maximized.Load() || rt.sizing.Load() {
		rt.layoutMu.Unlock()
		return
	}
	width, _ := rt.window.Size()
	scale := int(rt.uiScale.Load())
	rt.layoutMu.Unlock()
	width = max(minWindowWidth, min(width, maxWindowWidth))
	if err := rt.appService.SaveWindowLayout(width, scale); err != nil {
		rt.application.Logger.Warn("failed to save window layout", "error", err)
	}
}

func (rt *runtime) applyScaleLocked(scale, width int) {
	rt.uiScale.Store(int32(scale))
	rt.application.Event.Emit(sizingEvent, sizingUpdate{Scale: scale})
	rt.resizeWindowLocked(width)
}

func (rt *runtime) toggleMaximize() {
	rt.layoutMu.Lock()
	defer rt.layoutMu.Unlock()
	if rt.window == nil || rt.contentHeight.Load() <= 0 || rt.sizing.Load() {
		return
	}
	if rt.maximized.Load() {
		rt.unmaximizeLocked()
		return
	}
	width, _ := rt.window.Size()
	x, y := rt.window.Position()
	rt.restore = &windowRestore{scale: int(rt.uiScale.Load()), width: width, x: x, y: y}
	rt.maximized.Store(true)
	rt.fitMaximizedLocked()
}

func (rt *runtime) unmaximizeLocked() {
	previous := rt.restore
	rt.restore = nil
	rt.maximized.Store(false)
	rt.uiScale.Store(int32(previous.scale))
	rt.application.Event.Emit(sizingEvent, sizingUpdate{Scale: previous.scale, Restored: true})
	_, workHeight := workAreaSize(rt.window)
	rt.window.SetSize(previous.width, scaledHeight(int(rt.contentHeight.Load()), previous.scale, workHeight))
	rt.window.SetMaxSize(maxWindowWidth, 0)
	rt.window.SetPosition(previous.x, previous.y)
	rt.clampWindow()
}

func (rt *runtime) fitMaximizedLocked() {
	screen, err := rt.window.GetScreen()
	if err != nil || screen == nil {
		return
	}
	work := screen.WorkArea
	scale := maximizedScale(int(rt.contentHeight.Load()), work.Height)
	rt.uiScale.Store(int32(scale))
	rt.application.Event.Emit(sizingEvent, sizingUpdate{Scale: scale, Maximized: true})
	if width, height := rt.window.Size(); width != work.Width || height != work.Height {
		rt.window.SetSize(work.Width, work.Height)
	}
	if x, y := rt.window.Position(); x != work.X || y != work.Y {
		rt.window.SetPosition(work.X, work.Y)
	}
}

func (rt *runtime) finishSizing() {
	scale := int(rt.uiScale.Load())
	rt.application.Event.Emit(sizingEvent, sizingUpdate{Scale: scale})
	rt.fitContentHeight()
	rt.saveLayout()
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
		Name:                "settings",
		Title:               "AI Gauge - Settings",
		URL:                 "/dialogs/settings.html",
		Width:               settingsWindowWidth,
		Height:              560,
		MinWidth:            settingsWindowWidth,
		MinHeight:           300,
		MaxWidth:            settingsWindowWidth,
		MaxHeight:           1600,
		DisableResize:       true,
		MaximiseButtonState: application.ButtonDisabled,
		Frameless:           true,
		Windows:             application.WindowsWindow{NonClientRegionSupport: true},
		InitialPosition:     application.WindowCentered,
		HideOnEscape:        true,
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
