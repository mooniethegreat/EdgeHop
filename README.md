[![EdgeHop by MunarLabs • Mac on the left, Windows on the right](docs/edgehop.svg)](https://munarlabs.com/)

# EdgeHop

Share a mouse and keyboard in either direction. Keep the Mac on the left and the PC on the right.

[Made by MunarLabs](https://munarlabs.com/) · [MIT License](LICENSE) · [Release notes](https://github.com/mooniethegreat/EdgeHop/releases/tag/v0.2.0)

## Download the preview

**Update both computers to 0.2.0.** Quit the previous version on each one first. The older one-way release cannot connect to this version.

| Mac on the left | PC on the right |
| --- | --- |
| [Download for Mac](https://github.com/mooniethegreat/EdgeHop/releases/download/v0.2.0/EdgeHop-Mac.zip) | [Download for Windows](https://github.com/mooniethegreat/EdgeHop/releases/download/v0.2.0/EdgeHop-Windows-Setup.exe) |
| macOS Tahoe 26.6 · Apple silicon and Intel | Windows 11 x64 |
| Unzip, open EdgeHop and choose **Update & Open** or **Install & Open**. | Run Setup. Open EdgeHop. |
| In System Settings → Privacy & Security, enable **Accessibility** and **Input Monitoring** for the installed app. Reopen it. | Enter the Mac address shown in EdgeHop. Click **Connect**. |

[SHA-256 checksums](https://github.com/mooniethegreat/EdgeHop/releases/download/v0.2.0/SHA256SUMS.txt)

This is a preview. The Windows installer is unsigned. The Mac app is ad hoc signed without Apple notarization. The OS may warn or block launch. See [Apple’s app safety guide](https://support.apple.com/en-us/102445).

## Pair once

1. Use the same trusted Wi-Fi or Ethernet network. Allow local connections when prompted.
2. **Compare the six digits on both screens.** No typing is needed. Only click **Approve PIN** on both devices if you initiated the connection and the PINs match.
3. Wait for **Ready · Both local**. An upgrade from one-way sharing needs approval once for two-way control.

## Switch computers

| Use this mouse and keyboard | To control the other screen | To return |
| --- | --- | --- |
| Windows PC | Click **Control Mac** or cross the left edge | Cross the Mac’s right edge or press **Ctrl + Alt + Esc** |
| Mac | Click **Control PC** or cross the right edge | Cross the PC’s left edge or press **Control + Option + Esc** |

Both windows show **PC controls Mac** or **Mac controls PC**. A button starts in the middle of the other screen. Crossing an edge preserves the pointer’s height. The receiving computer checks its cursor position before the sending app takes input. The move count shows how many moves the receiver processed.

Release buttons and modifier keys before switching. The Windows key maps to Command. Alt maps to Option. Ctrl maps to Control. In the other direction, Command maps to the Windows key. Each computer uses its own keyboard layout.

## If the mouse stays still

- **Check the version** in both title bars. Quit any old copy in the menu bar or tray.
- **Check permissions** on the Mac. If you updated an ad hoc build, reselect the installed EdgeHop in Accessibility and Input Monitoring, then quit and reopen it.
- **Use the Control button first.** Check the pointer on the other computer’s main display. Watch the move count. Click **Take back** on the receiving computer to stop the session.
- **Check the address.** Both computers must be awake, signed in and reachable on the local network. Avoid guest Wi-Fi isolation. The PC opens a direct connection to TCP 43186 on the Mac. Never forward this port to the internet.
- **Identity changed?** Verify the computers before using **Forget PC** and **Forget Mac**. Only pair again with the device you trust.

## Scope and privacy

Input goes over a mutually pinned TLS 1.3 connection. There is no screen recording, clipboard transfer or keystroke history. Physical input is forwarded only when the other side has accepted control. A disconnect releases held inputs. Pause stops sharing. Closing a window leaves the app available from the Windows tray or Mac menu bar.

This layout targets one main screen per computer. Windows starts the automatic switch at the far-left desktop edge. Remote applications with elevated privileges, secure system screens, special keyboards and games that read devices directly may reject input.

Both apps request login startup. Use **Start at sign-in** on Windows or **Open at Login** on the Mac to change it. To uninstall, quit both apps. Remove the Windows app from Installed apps. On Mac, disable startup, remove EdgeHop from both privacy lists and move the app to the Trash. Per-user settings and identity files live in `%LOCALAPPDATA%\EdgeHop` and `~/Library/Application Support/EdgeHop`.

## Test coverage

The tests include both directions over loopback TLS, upgrade approval, refused cursor handoffs, release on disconnect, input mapping and native Windows controls. The native Windows pointer test moves the cursor a few pixels and restores it. It is opt-in. The Mac application cross-compiles for both architectures. A physical Tahoe handoff has not yet been verified.


## Build from source

The packaging script runs on Windows x64 with Go 1.26, Git and Inno Setup 6 installed. It cross-compiles both Mac architectures, tests the controller and shared packages, and makes an ad hoc signed universal app. It downloads pinned versions of rsrc and rcodesign and checks the rcodesign archive against a SHA-256 digest.

```powershell
git clone https://github.com/mooniethegreat/EdgeHop.git
Set-Location EdgeHop
go test ./...
go vet ./...
.\build.ps1 -WorkDir (Join-Path $PWD 'out')
```

Use a dedicated empty output directory for the first build. The packages and checksums appear in `out/Installers`. Supply `-InnoCompiler` with the full path to ISCC.exe if it is installed outside the usual locations. The release process keeps the build cache and local storage configuration out of Git.

| Source | Purpose |
| --- | --- |
| `cmd/windows` | Windows controls, tray icon and input handoff |
| `cmd/mac` | AppKit interface and Quartz input events |
| `internal/link` | TLS, pairing, heartbeat and session state |
| `internal/input` | Coordinate mapping, keyboard translation and cleanup |
| `tools/pack` and `packaging` | Native resources, installer, universal binary and archive verification |

## Contributing

Include your OS versions and the steps to reproduce an issue. Omit pairing numbers, network addresses, private keys and personal information. For input changes, run the automated tests and describe the hardware checks you completed.

## License

The software is available under the [MIT License](LICENSE). See the [MunarLabs branding notes](docs/BRAND.md) for the name and logo. Visit [munarlabs.com](https://munarlabs.com/) for more projects.
