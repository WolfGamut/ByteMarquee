# ByteMarquee

Turn a spare phone or tablet into a rotating tech news display. A Windows PC (Linux and Mac coming soon) fetches RSS and Atom feeds and serves a page on your local network. The display shows one headline, summary, and image (when available) at a time. Tap the left or right half of the screen to move between stories, or let it advance on its own.

## Start the display

For a 64-bit Intel or AMD Windows PC, [download ByteMarquee for Windows](https://github.com/WolfGamut/ByteMarquee/releases/latest/download/ByteMarquee-windows-x64.zip). Extract the ZIP and look for `TechNewsDisplay.exe`. If you downloaded GitHub’s **Source code (zip)** instead, [build the Windows app](#build-the-windows-app) first.

1. Put the whole portable folder somewhere you can write to, such as your Documents folder. If it came in a ZIP, extract it first.
2. Double-click `TechNewsDisplay.exe` on the PC. It opens **Display overview** in your browser.
3. On a phone or tablet on the same local network, open the address shown under **Connect a device**. Leave the PC running while you use the display.

By default the display rotates through up to 20 stories, newest first, and advances every 60 seconds. The PC fetches feeds at startup and every 24 hours. Use **Refresh feeds** on the overview to fetch them sooner. Eligible cached stories can keep the display running between successful fetches.

## Choose what appears

Open `http://127.0.0.1:8787/status` on the Windows PC to return to settings. Other devices on your network can view the display. Changing its settings requires access to the PC.

| In settings | What you can do |
| --- | --- |
| **Overview** | Copy the device address, check the last refresh, or open a preview on the PC. Open **App details** to see file locations or quit the app. |
| **Sources** | Turn feeds on or off. Expand a source to inspect accepted and blocked stories. Use **Add source** to test an RSS or Atom feed before saving it. |
| **Stories** | Hide a story from rotation, or open **Hidden** to restore it. |
| **Filters** | Try a preset, preview recent matches, and choose **Save filters** to apply it. |

The four presets are **Everyday tech**, **PCs & home lab**, **Phones & gadgets**, and **Software, AI & security**. Each starts in Strict mode and keeps your blocked rules. The preview counts unique matching stories from your enabled feeds and shows up to three example headlines. It takes source-specific filtering levels and manually allowed or hidden stories into account.

Use **Customize filter rules** to edit individual topics. **Strict** filters political, legal, regulatory, and entertainment coverage. **Balanced** relaxes some entertainment exclusions. **No Filter** bypasses topic filtering for feeds that use the global setting.

The default feeds are Ars Technica, TechCrunch, Engadget, Tom's Hardware, 9to5Mac, Gizmodo, and The Verge. AnandTech is listed but switched off. It ended editorial publication in 2024, and its old feed address redirects to its forums. [AnandTech's announcement](https://forums.anandtech.com/threads/anandtech-editorial-announcement.2621717/)

The app fetches article text and images from the configured publishers when it runs. Each publisher’s terms apply to that content. The portable download starts with an empty story cache.

## Build the Windows app

1. On a Windows PC, install Go 1.22 or newer. [Download Go for Windows](https://go.dev/dl/)
2. Extract the source ZIP or clone the repository. Open the folder that contains `go.mod`.
3. Double-click [build-release.bat](build-release.bat). When it reports success, open `release\portable`.
4. Copy the whole portable folder to the location where you want to run the display, then double-click `TechNewsDisplay.exe`.

The portable folder includes the executable, `config.json`, this README, third-party notices, two optional startup scripts, and a `data\` directory. Only the build machine needs Go. The executable contains the HTML, CSS, and JavaScript and runs without a separate web server, Node.js, or database.

Rebuilding updates the program, README, and startup scripts. It preserves the existing portable configuration and data. To make a package for someone else, build from a fresh copy of the source and zip the contents of `release\portable` before running the app. That gives them the [factory configuration](config.json) and an empty data folder.

## Configuration and backups

The settings page saves changes in `config.json` next to the executable. To adjust rotation timing or change the port, quit the app, edit the file in a text editor, then relaunch it.

| Setting | Default | Purpose |
| --- | --- | --- |
| `port` | `8787` | Port for the display and local settings |
| `displaySeconds` | `60` | Seconds to show each story |
| `articlePoolSize` | `20` | Maximum stories in rotation |
| `refreshMinutes` | `1440` | Minutes between scheduled feed refreshes |
| `contentMode` | `strict` | Global filtering level. Also accepts `balanced` and `none`. |

The same file stores sources, per-source overrides, filter rules, and the exact URLs of stories you have hidden or allowed. Back up this file to keep your preferences. The default cache and log are `data\cache.json` and `data\app.log`. **Overview → App details** shows the paths in use.

## Start automatically with Windows

For a display that should work before anyone signs in, use the optional Windows startup task. Choose a permanent folder where only trusted administrators can modify the executable, since the task runs it as the Windows SYSTEM account.

1. In the portable folder, double-click `install-boot-startup.bat` and approve the administrator prompt.
2. The script registers a task named `TechNewsDisplay` and starts it. On later boots it launches the app in the background after a 30-second delay.
3. Open the local settings address after signing in. To remove the task, run `uninstall-boot-startup.bat`. If you move the folder, run the installer again from the new location.

## Troubleshooting

- **The phone cannot connect.** Verify that it is on the same local network and that you entered the address under **Connect a device**. If Windows Firewall prompts you on a trusted home network, allow the app on **Private networks**. You can also find the allowance under **Windows Security → Firewall & network protection → Allow an app through firewall**.
- **The port is already in use.** If the app is already running, open its local settings page. To use a different port, edit `port` in `config.json` and use the new port in the browser address.
- **A feed reports an error.** Open the feed warning in **Overview** for the source and its last error. A failing feed can be switched off while the others continue refreshing.
- **The app fails to start.** Check `data\startup-error.log` and `data\app.log`. Use a folder where the app can save its configuration and data.

## Development

Run `go test ./...` from the source folder. [main.go](main.go) starts the server, [fetch.go](fetch.go) reads feeds, and [filter.go](filter.go) evaluates stories. The [display page](web/index.html) and [settings page](web/status.html) use plain HTML, CSS, and JavaScript. Rebuild the executable after editing embedded assets.

## License

The app’s source code and documentation are available under the [MIT License](LICENSE). The Windows executable includes Go and other components covered by the [third-party notices](THIRD-PARTY-NOTICES.txt).
