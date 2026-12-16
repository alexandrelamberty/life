//go:build android

// Background sync for the Android app (decision 0034): SyncWorker.java, a
// periodic WorkManager job, calls nativeBackgroundSync with the app's files
// directory and the device tokens it read from the encrypted preferences.
// The Wails bridge needs the activity, so nothing here uses it.
package main

/*
#include <jni.h>
#include <stdlib.h>

static const char* lifeGetString(JNIEnv* env, jstring s) {
	if (s == NULL) return NULL;
	return (*env)->GetStringUTFChars(env, s, NULL);
}
static void lifeReleaseString(JNIEnv* env, jstring s, const char* c) {
	if (s != NULL && c != NULL) (*env)->ReleaseStringUTFChars(env, s, c);
}
static jstring lifeNewString(JNIEnv* env, const char* c) {
	return (*env)->NewStringUTF(env, c);
}
*/
import "C"

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"
	"unsafe"

	"life/app/services"
	"life/core/client"
	"life/core/config"
)

func jniString(env *C.JNIEnv, s C.jstring) string {
	c := C.lifeGetString(env, s)
	if c == nil {
		return ""
	}
	defer C.lifeReleaseString(env, s, c)
	return C.GoString(c)
}

// jniResult makes a Java string.
func jniResult(env *C.JNIEnv, s string) C.jstring {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	return C.lifeNewString(env, cs)
}

//export Java_com_wails_app_SyncWorker_nativeBackgroundSync
func Java_com_wails_app_SyncWorker_nativeBackgroundSync(env *C.JNIEnv, _ C.jclass, jDir, jTokens C.jstring) C.jstring {
	return jniResult(env, backgroundSync(jniString(env, jDir), jniString(env, jTokens)))
}

// backgroundSync makes the daily backup when due, syncs once and returns a line for the log. entriesJSON is
// the secure storage's entries: {"life-token:<url>": "<token>", …} and the
// backup share's password, {"life-share:<name>": "<password>"}.
func backgroundSync(root, entriesJSON string) (line string) {
	start := time.Now()
	ran := false // a sync that ran wrote its own line to app.log
	defer func() {
		if r := recover(); r != nil {
			line, ran = fmt.Sprintf("panic: %v", r), false
		}
		if !ran {
			// Failed before the sync: the log of the app (decision 0067).
			log, closer := services.LogTo(filepath.Join(root, "state"))
			log.Error("background sync", "error", line)
			closer.Close()
		}
		line = fmt.Sprintf("%s %s (%v)", start.UTC().Format(time.RFC3339), line, time.Since(start).Round(time.Millisecond))
	}()
	var entries map[string]string
	if err := json.Unmarshal([]byte(entriesJSON), &entries); err != nil {
		return "tokens: " + err.Error()
	}
	auth := client.Auth{Tokens: services.TokensFromStore(entries)}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	procMu.Lock()
	svc := procSvc
	procMu.Unlock()
	how := "with the app's services"
	if svc == nil {
		// No activity in this process: open the database for this run only.
		zone := deviceZone()
		var err error
		svc, err = services.New(ctx, services.Options{
			Config:   config.Options{Root: root},
			Program:  "life-android-sync",
			Zone:     zone,
			Platform: services.AndroidPlatform,
			Auth:     auth,
			Secrets:  services.SharesFromStore(entries),
			Poster:   services.QueuePoster(nil), // SyncWorker plans after the sync (decision 0093)
		})
		if err != nil {
			return "open: " + err.Error()
		}
		defer svc.Close()
		how = "headless"
	}
	// The daily backup of this device (decision 0074) when due; it logs
	// itself.
	backup := ""
	if info, err := svc.BackupIfDue(ctx); err != nil {
		backup = "; backup failed: " + err.Error()
	} else if info != nil {
		backup = "; backed up as " + info.Name
	}
	res := svc.SyncInBackground(ctx, auth, "background, "+how)
	ran = true
	if res.Error != "" {
		return fmt.Sprintf("%s, %s: %s%s", res.State, how, res.Error, backup)
	}
	return fmt.Sprintf("%s, %s: pulled %d, pushed %d, merged %d, conflicts %d, pending %d%s",
		res.State, how, res.Pulled, res.Pushed, res.Merged, res.Conflicts+res.ConflictCopies, res.Pending, backup)
}
