# Mobile spike (M2)

Goal (spec section 12, "Mobile specifics"; section 17, M2): find out whether a
Wails v3 app can open the local SQLite database and make one sync call on
Android (iOS is not a target, decision 0020). If it can't, the fallback is the
same `core` built with `gomobile bind` inside a thin native shell. The result goes in
[decision 0019](../../docs/decisions/0019-mobile-spike.md).

## What is here

`spike.go` is the Go half: `Run` opens `life.db` in a data directory and runs
one sync cycle with `core/sync`. `go test ./spikes/mobile` runs it against a
real `lifed` API. It already builds for Android:

```sh
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build ./spikes/mobile
```

## What is left: the device run

This needs the Android SDK and NDK, which this repository's development machine
does not have (installing them means accepting Google's SDK licence).

1. Create a throwaway Wails v3 project outside this module, for example
   `wails3 init -n life-spike -t vanilla -d /tmp/life-spike`, and in its
   `go.mod` add `require life v0.0.0` and `replace life => <path to this repo>`.
2. Add a service that calls `mobilespike.Run` and returns `Result.String()`.
   Use the app's private storage as the data directory. Take the server URL
   and a device token (from `life login --print-token` against a test `lifed`)
   from two text fields.

   ```go
   type SpikeService struct{ DataDir string }

   func (s *SpikeService) Run(serverURL, token string) (string, error) {
       r, err := mobilespike.Run(context.Background(), s.DataDir, serverURL, token, nil)
       if err != nil {
           return "", err
       }
       return r.String(), nil
   }
   ```
3. Android: set `ANDROID_HOME`, install an NDK, and follow the Wails v3 mobile
   documentation (`wails3 docs`; the v3.0.0 CLI provides
   `wails3 android overlay:gen`). Run the app on a device or emulator.
4. Write down in decision 0019: does it build, does `Run` succeed against
   `lifed` over HTTPS (Tailscale certificate), how long do open and sync take,
   and does the database survive restarting the app. Then decide **go** (Wails
   on Android in M6) or **fallback** (`gomobile bind`).
