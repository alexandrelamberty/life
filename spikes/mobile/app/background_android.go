//go:build android

// M6 phase A: can Go run when Android starts the process for a WorkManager
// job, with no activity? SyncWorker.java loads libwails.so and calls
// nativeBackgroundSync; this records what works into files/background.log.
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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	mobilespike "life/spikes/mobile"
)

func goString(env *C.JNIEnv, s C.jstring) string {
	c := C.lifeGetString(env, s)
	if c == nil {
		return ""
	}
	defer C.lifeReleaseString(env, s, c)
	return C.GoString(c)
}

//export Java_com_wails_app_SyncWorker_nativeBackgroundSync
func Java_com_wails_app_SyncWorker_nativeBackgroundSync(env *C.JNIEnv, _ C.jclass, jDir, jToken C.jstring) C.jstring {
	out := backgroundSync(goString(env, jDir), goString(env, jToken))
	cs := C.CString(out)
	defer C.free(unsafe.Pointer(cs))
	return C.lifeNewString(env, cs)
}

func backgroundSync(dir, token string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s background run: pid %d, dir %q, token from Java: %v\n",
		time.Now().UTC().Format(time.RFC3339), os.Getpid(), dir, token != "")
	fmt.Fprintf(&b, "  Mobile.StoragePath() = %q\n", safeStoragePath())
	fmt.Fprintf(&b, "  %s\n", zoneReport())
	fmt.Fprintf(&b, "  Mobile.SecureGet without activity: %s\n", secureGetReport())

	url, err := os.ReadFile(filepath.Join(dir, urlFile))
	switch {
	case err != nil:
		fmt.Fprintf(&b, "  sync: no saved server URL (%v)\n", err)
	case token == "":
		fmt.Fprintf(&b, "  sync: no token from Java\n")
	default:
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		start := time.Now()
		r, err := mobilespike.Run(ctx, dir, string(url), token, nil)
		if err != nil {
			fmt.Fprintf(&b, "  sync failed after %v: %v\n", time.Since(start).Round(time.Millisecond), err)
		} else {
			fmt.Fprintf(&b, "  sync ok in %v: %s\n", time.Since(start).Round(time.Millisecond),
				strings.ReplaceAll(r.String(), "\n", "; "))
		}
	}
	out := b.String()
	if f, err := os.OpenFile(filepath.Join(dir, "background.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.WriteString(out)
		f.Close()
	}
	return out
}

func safeStoragePath() (p string) {
	defer func() {
		if r := recover(); r != nil {
			p = fmt.Sprintf("panic: %v", r)
		}
	}()
	return application.Mobile.StoragePath()
}

// secureGetReport tries the Keystore through the Wails bridge, which may not
// exist when no activity started; it must neither hang nor crash the worker.
func secureGetReport() string {
	done := make(chan string, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Sprintf("panic: %v", r)
			}
		}()
		_, ok, err := application.Mobile.SecureGet(tokenKey)
		done <- fmt.Sprintf("found=%v err=%v", ok, err)
	}()
	select {
	case s := <-done:
		return s
	case <-time.After(5 * time.Second):
		return "no answer after 5 s"
	}
}
