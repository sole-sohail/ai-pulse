# AI Pulse

Every Claude and Codex session on your computer, on one page: what waits for you, what is stuck, what is done and what comes next.
A small, free app for Mac and Windows, in 33 languages.

- **Live:** all sessions by project. Click a state, such as "working", to see just those sessions.
- **Alerts:** a notification when a session waits for you or seems stuck, and the count in the menu bar or tray.
- **Today, Usage, History:** what got finished, tokens by day and project, and a search through past sessions.
- **Straight to the session:** opens it in Claude, Codex, or the editor window it runs in (VS Code, Cursor, Windsurf).

## Install

**Mac** (macOS 13 or newer): [download AI-Pulse-mac.zip](https://github.com/sole-sohail/ai-pulse/releases/latest/download/AI-Pulse-mac.zip), open it, and move AI Pulse to Applications.
The app is not signed with a paid Apple certificate, so the first time your Mac refuses to open it:

1. Open AI Pulse once and close the warning.
2. Go to System Settings, Privacy & Security, scroll down and click **Open Anyway**, then confirm.

**Windows 11**: [download AI-Pulse.exe](https://github.com/sole-sohail/ai-pulse/releases/latest/download/AI-Pulse.exe), put it in a folder of its own and open it.
If Windows says it protected your PC, click **More info**, then **Run anyway**.

You only do this once: AI Pulse updates itself after that.

## What it reads, and what leaves your computer

AI Pulse only reads the files that Claude and Codex keep in your home folder, and calls no AI, so it uses no tokens. Nothing about
you or your sessions leaves the computer. The page is served at `http://127.0.0.1:5291/`, to this computer only.

The one thing it does on the internet: about once a day it asks GitHub for a newer version. You can turn that off on the About page.
Updates are installed only if they carry this project's signature.

It keeps two things of its own: your settings, and a cache of past sessions so that history opens fast. Both stay on this computer.

## Build it

You need [Go](https://go.dev) 1.27 or newer, and Xcode for the Mac app.

```bash
app/build.sh
```

This tests everything, installs the Mac app in Applications and writes the Windows program to `dist/`. A version you build yourself
never asks for updates. On Windows it needs WebView2, which is part of Windows 11.

| File | What it does |
| --- | --- |
| `claude.go`, `codex.go` | Understand each tool's transcripts |
| `board.go`, `session.go` | Find the running sessions and follow their files |
| `history.go` | Past sessions: tokens, the day's summary, search |
| `alerts.go` | What needs you, and when that is worth a notification |
| `editors.go` | Opens a session in the editor window it runs in |
| `words.go`, `words/` | The languages, one file each |
| `update.go`, `replace_*.go`, `app/sign/` | Updates: finding, checking and installing them |
| `main.go`, `page.*`, `motion.js`, `about.js` | The server, the page and how it moves |
| `app/`, `window_*.go`, `icon.go` | The Mac app, and the window and tray icon on Windows |

## Languages

Arabic, Bengali, Chinese (simplified and traditional), Czech, Danish, Dutch, English, Finnish, French, German, Greek, Hebrew, Hindi,
Hungarian, Indonesian, Italian, Japanese, Korean, Malay, Norwegian, Persian, Polish, Portuguese, Romanian, Russian, Spanish, Swedish,
Thai, Turkish, Ukrainian, Urdu and Vietnamese.

The translations were made by AI and have not been reviewed by native speakers. Corrections are welcome: each language is one file in
`words/`, from the English text to its translation. To add one, copy `words/en.json`; the tests say what is missing.

## Make a release

Every release is signed with a private key that must never be in this repository. Losing it means that installed copies can no longer update.

```bash
go run ./app/sign new ~/ai-pulse.key    # once
app/build.sh release ~/ai-pulse.key     # the version in version.txt, into dist/release/
```

Upload the three files from `dist/release/` to a GitHub release tagged with that version. Installed copies find it within a day.

## Who made it

[Sohail Ahmad](https://sohailahmad.com), senior AI developer and full stack engineer in Dubai. There is also [a blog](https://blog.sohailahmad.com).

## Licence

AI Pulse is free to use, change and share. Always credit Sohail Ahmad with a link to [sohailahmad.com](https://sohailahmad.com), and never sell it. The [licence](LICENSE) is MIT with a credit condition and the [Commons Clause](https://commonsclause.com), so the code is open to read but this is not "open source" in the strict sense.

The Figtree font is under the [SIL Open Font License](fonts/LICENSE.txt),
and four of the icons come from [Feather](https://feathericons.com) (MIT).

AI Pulse is an independent project. It is not made or endorsed by Anthropic or OpenAI.
