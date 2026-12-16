//go:build android

// Notifications on Android (decision 0093). The app cannot keep a loop
// running while it is closed, so Reminders.java asks for a plan, posts what
// is due now and sets an alarm for each later notification; an alarm posts
// its notification and calls nativeShown. The app's services ask Java for a
// new plan through Wails' notification bridge (WailsBridge.postNotification
// with {"life":"plan"}) when data or settings change.
package main

// #include <jni.h>
import "C"

import (
	"context"
	"encoding/json"
	"fmt"
	gosync "sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
	"life/core/client"
	"life/core/config"
)

// planKick asks Java for a new plan, at most every two seconds: a burst of
// changes (a sync) makes one plan.
var planKick = func() func() {
	var mu gosync.Mutex
	var t *time.Timer
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if t != nil {
			return
		}
		t = time.AfterFunc(2*time.Second, func() {
			mu.Lock()
			t = nil
			mu.Unlock()
			application.Android.Notify(`{"life":"plan"}`)
		})
	}
}()

// withServices runs fn with the process's services, or with services
// opened for this call when no activity runs (an alarm, after a reboot).
func withServices(root string, fn func(ctx context.Context, svc *services.App) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	procMu.Lock()
	svc := procSvc
	procMu.Unlock()
	if svc == nil {
		var err error
		svc, err = services.New(ctx, services.Options{
			Config:   config.Options{Root: root},
			Program:  "life-android-remind",
			Zone:     deviceZone(),
			Platform: services.AndroidPlatform,
			Auth:     client.Auth{Tokens: services.TokensFromStore(map[string]string{})},
			Poster:   services.QueuePoster(nil),
		})
		if err != nil {
			return err
		}
		defer svc.Close()
	}
	return fn(ctx, svc)
}

func errorJSON(err error) string {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return string(b)
}

// nativePlan returns the plan as JSON: {"now": [notification…], "later":
// [{"at": RFC 3339, "n": notification}…]}, or {"error": "…"}.
//
//export Java_com_wails_app_Reminders_nativePlan
func Java_com_wails_app_Reminders_nativePlan(env *C.JNIEnv, _ C.jclass, jDir C.jstring, jHorizonMin C.jint) C.jstring {
	root, horizon := jniString(env, jDir), time.Duration(jHorizonMin)*time.Minute
	res := ""
	func() {
		defer func() {
			if r := recover(); r != nil {
				res = errorJSON(fmt.Errorf("panic: %v", r))
			}
		}()
		err := withServices(root, func(ctx context.Context, svc *services.App) error {
			plan, err := svc.NotificationPlan(ctx, horizon)
			if err != nil {
				return err
			}
			b, err := json.Marshal(plan)
			res = string(b)
			return err
		})
		if err != nil {
			res = errorJSON(err)
		}
	}()
	return jniResult(env, res)
}

// nativeShown records that an alarm posted its notification; "" or an
// error.
//
//export Java_com_wails_app_Reminders_nativeShown
func Java_com_wails_app_Reminders_nativeShown(env *C.JNIEnv, _ C.jclass, jDir, jID C.jstring) C.jstring {
	root, id := jniString(env, jDir), jniString(env, jID)
	err := withServices(root, func(ctx context.Context, svc *services.App) error {
		return svc.ReminderShown(ctx, id)
	})
	if err != nil {
		return jniResult(env, err.Error())
	}
	return jniResult(env, "")
}

// nativeAction handles a notification's button (snooze, done); n is the
// notification as JSON. "" or an error.
//
//export Java_com_wails_app_Reminders_nativeAction
func Java_com_wails_app_Reminders_nativeAction(env *C.JNIEnv, _ C.jclass, jDir, jN, jAction C.jstring) C.jstring {
	root, nJSON, action := jniString(env, jDir), jniString(env, jN), jniString(env, jAction)
	var n services.Notification
	if err := json.Unmarshal([]byte(nJSON), &n); err != nil {
		return jniResult(env, err.Error())
	}
	err := withServices(root, func(_ context.Context, svc *services.App) error {
		return svc.NotificationActionFor(n, action)
	})
	if err != nil {
		return jniResult(env, err.Error())
	}
	return jniResult(env, "")
}
