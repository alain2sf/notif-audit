package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/alain2sf/notif-audit/gui/internal/service"
)

// Events that the interface listens to.
const (
	eventRescan    = "menu:rescan"
	eventFind      = "menu:find"
	eventReview    = "menu:review"
	eventUndo      = "menu:undo"
	eventSettings  = "menu:settings"
	eventStep      = "change:step" // one step of a change is done
	eventStillBusy = "change:busy" // the user tried to quit during a change
)

func init() {
	application.RegisterEvent[application.Void](eventRescan)
	application.RegisterEvent[application.Void](eventFind)
	application.RegisterEvent[application.Void](eventReview)
	application.RegisterEvent[application.Void](eventUndo)
	application.RegisterEvent[application.Void](eventSettings)
	application.RegisterEvent[service.Step](eventStep)
	application.RegisterEvent[application.Void](eventStillBusy)
}

func newMenu(app *application.App) *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	list := menu.AddSubmenu("List")
	list.Add("Rescan").SetAccelerator("CmdOrCtrl+R").OnClick(func(*application.Context) { app.Event.Emit(eventRescan) })
	list.Add("Find").SetAccelerator("CmdOrCtrl+F").OnClick(func(*application.Context) { app.Event.Emit(eventFind) })
	list.AddSeparator()
	list.Add("Review Changes…").SetAccelerator("CmdOrCtrl+Return").OnClick(func(*application.Context) { app.Event.Emit(eventReview) })
	list.Add("Undo Last Removal…").OnClick(func(*application.Context) { app.Event.Emit(eventUndo) })
	list.AddSeparator()
	list.Add("Notification Settings…").OnClick(func(*application.Context) { app.Event.Emit(eventSettings) })
	menu.AddRole(application.WindowMenu)
	return menu
}
