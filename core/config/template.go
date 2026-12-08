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

[app]                  # the desktop app
# editor = "foot -e nvim"                        # for "Edit in $EDITOR"; default: editor above

[app.run]              # code blocks marked "<language> run" in the desktop app (decision 0039)
# enabled = false
# timeout = "60s"                                # at most 24h

[app.run.languages]    # a language's program; the code is its last argument; [] turns one off
# node = ["node", "-e"]
`
