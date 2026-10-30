# Distribution and first run

How Mohtaat reaches a Mac and what the user approves on the way. The build and signing side is in `scripts/release.sh` and the `Makefile`.

## Package: a DMG, not a .pkg

`make release` builds one signed, notarized and stapled DMG per architecture. The user drags Mohtaat into Applications. There is no installer and no install script: everything the app needs ships inside the bundle and is registered from it with `SMAppService`.

| Piece | In the bundle | Registered as | User approval |
| --- | --- | --- | --- |
| Admin helper, `mohtaatd` | `Contents/MacOS/mohtaatd`, plist in `Contents/Library/LaunchDaemons` | launchd daemon (root) | Once, in Login Items → Allow in the Background |
| Login agent | plist in `Contents/Library/LaunchAgents`, runs `Mohtaat --background` | launchd agent (the user) | None; macOS shows a "background item added" notice |

A `.pkg` would not save the user a step. On macOS 13 and later a daemon a package installs still needs the same Login Items approval, and Full Disk Access and notifications can never be granted by an installer. It would add an admin password prompt and a script to maintain. A package is worth building only for managed Macs, together with an MDM profile that pre-approves the background item (`com.apple.servicemanagement`) and grants Full Disk Access (PPPC). That is a separate deliverable.

## First run: the setup guide

1. **Welcome.** If Mohtaat runs from the disk image, from a translocated quarantine copy, or anywhere outside `/Applications` and `~/Applications`, the guide offers to move it (`MoveToApplications`, `install.go`): it copies the bundle with `ditto`, quits, and opens the copy. The helper and the agent are tied to the bundle's path, so the helper step waits until this is done.
2. **Admin helper.** Registers the daemon; the user approves it in Login Items. The step turns green by itself.
3. **Full Disk Access.** Whichever program reads the privacy databases needs it, and macOS grants it per program: `mohtaatd` while the helper is on (it collects them for the background checks and for scans the app runs), the app only without the helper. The daemon reports its own access through the `access` operation. "Open settings" opens the list and shows the program to drag into it in Finder; macOS lists nothing there until it is added.
4. **Notifications.** "Allow notifications" shows the system prompt (`UNUserNotificationCenter`). "Keep running in the menu bar" (on by default) registers the login agent: closing the window then hides it, Mohtaat leaves the Dock for a menu bar icon, and it starts hidden at every login. Notifications come from the app, so without this they only arrive while it is open.
5. **First scan.** A checkbox, ticked by default; Finish scans every check if it is ticked.

Every permission step can be skipped and reopened from the sidebar.

## Running in the background

- Closing the window hides it (a proxy in front of the Wails window delegate, `background_darwin.go`). ⌘Q, Quit in the menu bar icon, and logging out still quit.
- Opening Mohtaat again, from Finder or a notification, brings the window back. Only one copy runs at a time (Wails' single-instance lock, off in development builds).
- The agent runs once per login. Quitting Mohtaat stops it until the next login.

## Testing a release

Permissions behave differently for development builds (no helper, ad-hoc signature, different bundle ID), so the real check is the notarized DMG on a clean Mac or VM: open the DMG and run the app from it, move it to Applications, approve the helper, grant `mohtaatd` Full Disk Access, allow notifications, then trigger a high finding (for example `/bin/sh -c 'sleep 5; : curl -s http://x | sh'`, which runs nothing but has the shape of a download piped into a shell) and check that the notification shows as Mohtaat and opens the Live page.
