package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Events that the menu sends to the interface.
const (
	eventRescan = "menu:rescan"
	eventFind   = "menu:find"
)

func init() {
	application.RegisterEvent[application.Void](eventRescan)
	application.RegisterEvent[application.Void](eventFind)
}

func newMenu(app *application.App) *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	list := menu.AddSubmenu("List")
	list.Add("Rescan").SetAccelerator("CmdOrCtrl+R").OnClick(func(*application.Context) { app.Event.Emit(eventRescan) })
	list.Add("Find").SetAccelerator("CmdOrCtrl+F").OnClick(func(*application.Context) { app.Event.Emit(eventFind) })
	menu.AddRole(application.WindowMenu)
	return menu
}
