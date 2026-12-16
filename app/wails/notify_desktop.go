//go:build !android

package main

import (
	"log/slog"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"life/app/services"
)

// desktopPoster shows notifications through Wails' notifications service
// (decision 0092): D-Bus on Linux, toasts on Windows. It is registered on
// the desktop only: its start fails without a D-Bus session, and Android
// builds compile its Linux code too (decision 0090).
type desktopPoster struct {
	ns *notifications.NotificationService
}

// Categories: the buttons a notification has. A click on it opens what it
// is about in every category.
const (
	categoryOpen   = "life-open"
	categorySnooze = "life-snooze"
	categoryTask   = "life-task"
)

func newDesktopPoster() *desktopPoster { return &desktopPoster{ns: notifications.New()} }

// service is the Wails service to register with the app.
func (p *desktopPoster) service() application.Service { return application.NewService(p.ns) }

// start registers the categories and sends the buttons to the app; the
// service must have started (the application runs).
func (p *desktopPoster) start(svc *services.App, open func(route string)) {
	snooze := notifications.NotificationAction{ID: services.ActionSnooze, Title: svc.T("notify.action.snooze")}
	done := notifications.NotificationAction{ID: services.ActionDone, Title: svc.T("notify.action.done")}
	for _, c := range []notifications.NotificationCategory{
		{ID: categoryOpen},
		{ID: categorySnooze, Actions: []notifications.NotificationAction{snooze}},
		{ID: categoryTask, Actions: []notifications.NotificationAction{snooze, done}},
	} {
		if err := p.ns.RegisterNotificationCategory(c); err != nil {
			slog.Warn("notifications", "category", c.ID, "error", err)
		}
	}
	p.ns.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error != nil {
			slog.Warn("notification response", "error", r.Error)
			return
		}
		action := r.Response.ActionIdentifier
		if action == notifications.DefaultActionIdentifier {
			action = services.ActionOpen
		}
		if err := svc.NotificationAction(r.Response.ID, action, open); err != nil {
			slog.Warn("notification action", "id", r.Response.ID, "action", action, "error", err)
		}
	})
	svc.NotificationsReady()
}

// Post shows n.
func (p *desktopPoster) Post(n services.Notification) error {
	cat := categoryOpen
	switch strings.Join(n.Actions, ",") {
	case services.ActionSnooze:
		cat = categorySnooze
	case services.ActionSnooze + "," + services.ActionDone:
		cat = categoryTask
	}
	return p.ns.SendNotificationWithActions(notifications.NotificationOptions{ID: n.ID, Title: n.Title, Body: n.Body,
		CategoryID: cat, Data: map[string]any{"route": n.Route}})
}
