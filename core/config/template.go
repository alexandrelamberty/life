package config

// Template is a new config.toml: every key commented out with its default
// or an example. life config edit and the desktop app start from it.
const Template = `# Life Suite client configuration. Every key is optional.
# Reference: docs/configuration.md

# server_url  = "https://lifed.example.ts.net"   # https only; the default for life login
# editor      = "nvim"                           # default: $VISUAL, then $EDITOR, then vi
# date_format = "2006-01-02"                     # Go time layout
# week_start  = "monday"
# timezone    = "Europe/Brussels"                # default: the system's zone

[sync]
# auto        = true
# attachments = "lazy"                           # download attachment files when opened; "all": after every sync

[defaults]             # usually set with life collections default (or in the app) instead;
                       # a key set here wins over that
# notebook    = "inbox"
# calendar    = "personal"
# task_list   = "personal"
# journal     = "personal"
# addressbook = "contacts"

[notify]               # reminders: notifications in the apps, life reminders (decision 0091)
# events       = true                            # an event's alarms
# tasks        = true                            # a task's alarms, else its due time
# memos        = true                            # a memo's due date
# overdue      = true                            # each morning, what is past due
# sync         = true                            # conflicts, sync or backups failing (the apps)
# event_before = "15m"                           # before events without an alarm; default: none
# day_time     = "09:00"                         # when a day's reminders come (memos, tasks due on a day)

[app]                  # the desktop and Android apps
# editor = "foot -e nvim"                        # for "Edit in $EDITOR"; default: editor above
# vim    = false                                 # Vim keys in the desktop app's editor
# palette_apps = false                           # Linux: open your applications from the command palette
# favicons = true                                # bookmarks show their site's icon, fetched from the site
# link_checks = true                             # desktop: check bookmarked links about once a month

[app.calendar]         # the calendar's day and week views (decision 0064)
# hours = "06:00-22:00"                          # the part of the day they show; default: all of it

[app.spell]            # spell checking in the desktop app's editor (decision 0094)
# enabled  = true
# language = "en"                                # en, fr, en_GB…; an item's lang: field wins

[app.run]              # code blocks marked "<language> run" in the desktop app (decision 0039)
# enabled = false
# timeout = "60s"                                # at most 24h

[app.run.languages]    # a language's program; the code is its last argument; [] turns one off
# node = ["node", "-e"]

[player]               # play feed videos and podcasts in mpv (decision 0120); the address goes last
# enabled     = true
# command     = ["mpv"]                          # the program and its arguments, which win over the keys below
# quality     = "1080"                           # mpv: best, 2160, 1440, 1080, 720, 480, 360 or audio
# ytdl_format = "bestvideo[height<=?720]+bestaudio/best" # mpv: your own yt-dlp format; wins over quality
# ytdl_path   = "~/.local/bin/yt-dlp"            # mpv: yt-dlp when it is not on PATH
# config_dir  = "~/.config/mpv-feeds"            # mpv: a config folder of your own instead of ~/.config/mpv
`
