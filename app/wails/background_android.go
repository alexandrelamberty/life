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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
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

//export Java_com_wails_app_SyncWorker_nativeBackgroundSync
func Java_com_wails_app_SyncWorker_nativeBackgroundSync(env *C.JNIEnv, _ C.jclass, jDir, jTokens C.jstring) C.jstring {
	out := backgroundSync(jniString(env, jDir), jniString(env, jTokens))
	cs := C.CString(out)
	defer C.free(unsafe.Pointer(cs))
	return C.lifeNewString(env, cs)
}

// backgroundSync syncs once and returns a line for the log. entriesJSON is
// the secure storage's entries, {"life-token:<url>": "<token>", …}.
func backgroundSync(root, entriesJSON string) (line string) {
	start := time.Now()
	defer func() {
		if r := recover(); r != nil {
			line = fmt.Sprintf("panic: %v", r)
		}
		line = fmt.Sprintf("%s %s (%v)", start.UTC().Format(time.RFC3339), line, time.Since(start).Round(time.Millisecond))
		appendLog(root, line)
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
		})
		if err != nil {
			return "open: " + err.Error()
		}
		defer svc.Close()
		how = "headless"
	}
	res := svc.SyncInBackground(ctx, auth)
	if res.Error != "" {
		return fmt.Sprintf("%s, %s: %s", res.State, how, res.Error)
	}
	return fmt.Sprintf("%s, %s: pulled %d, pushed %d, merged %d, conflicts %d, pending %d",
		res.State, how, res.Pulled, res.Pushed, res.Merged, res.Conflicts+res.ConflictCopies, res.Pending)
}

// appendLog keeps the last background runs in state/background.log, for
// checking the job on a phone (adb shell run-as … cat).
func appendLog(root, line string) {
	path := filepath.Join(root, "state", "background.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	b, _ := os.ReadFile(path)
	if len(b) > 32<<10 { // keep the newest half
		b = b[len(b)/2:]
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	b = append(b, line+"\n"...)
	os.WriteFile(path, b, 0o600)
}
