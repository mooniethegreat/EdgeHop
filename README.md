[![EdgeHop by MunarLabs • Mac on the left, Windows on the right](docs/edgehop.svg)](https://munarlabs.com/)

# EdgeHop

Move your mouse off the **left edge of your Windows desktop** to control the Mac beside it. The pointer appears on the Mac’s right edge at the same relative height. Your keyboard follows the pointer. Move back to the right or press **Ctrl + Alt + Esc** to return to Windows.

Made by [MunarLabs](https://munarlabs.com/) · [MIT License](LICENSE) · [All releases](https://github.com/mooniethegreat/EdgeHop/releases)

## Download the preview

| Computer | Package | Role |
| --- | --- | --- |
| Windows 11 x64 | [Windows setup](https://github.com/mooniethegreat/EdgeHop/releases/download/v0.1.1/EdgeHop-Windows-Setup.exe) | Shares your physical keyboard and mouse |
| macOS Tahoe 26 | [Mac app for Apple silicon and Intel](https://github.com/mooniethegreat/EdgeHop/releases/download/v0.1.1/EdgeHop-Mac.zip) | Receives input on the main display |

[SHA-256 checksums](https://github.com/mooniethegreat/EdgeHop/releases/download/v0.1.1/SHA256SUMS.txt) · [Release notes](https://github.com/mooniethegreat/EdgeHop/releases/tag/v0.1.1)

**Preview 0.1.1** targets Windows 11 and macOS Tahoe 26.6. The two-machine handoff has not been tested on physical Mac hardware. Read the setup and signing notes before installing.

## First run

1. Put the two computers on the same trusted Wi-Fi or Ethernet network. Both machines need to be awake and signed in.
2. Transfer **EdgeHop-Mac.zip** to the Mac. Unzip it on macOS, open **EdgeHop.app**, and select **Install & Open**. It installs in your home Applications folder. If you already put it in Applications, just open it.
3. In EdgeHop on the Mac, choose **Allow Accessibility**. Enable the installed EdgeHop app in **System Settings → Privacy & Security → Accessibility**. Allow incoming connections and local network access if prompted. The Mac menu bar shows **EdgeHop**.
4. On Windows, run **EdgeHop-Windows-Setup.exe**. Leave **Open EdgeHop** selected. Setup installs for your user account and adds a Start menu entry.
5. Enter the Mac's **IPv4 address** from EdgeHop in the Windows window and click **Connect**. If the Mac lists several addresses, choose the Wi-Fi or Ethernet address on the same network as the PC. Hover over the line to see the full list.
6. Compare the six digits on both screens. Only if they match and you initiated the connection, select **Match** on Windows and **Numbers Match** on the Mac. The order does not matter. The number expires in 90 seconds.

This preview has no Windows publisher certificate. The Mac app is ad hoc signed and has no Developer ID or Apple notarization. The operating systems may warn or block launch. Check the included SHA-256 values against a trusted copy before opening. Do not disable system protections. See [Apple's app safety guidance](https://support.apple.com/en-us/102445) and [Accessibility settings](https://support.apple.com/guide/mac-help/allow-accessibility-apps-to-access-your-mac-mh43185/mac).

## Using it

- When Windows says **Ready to switch**, move left off the far-left Windows display. Enter the Mac's main display just inside its right edge at the corresponding height. The keyboard follows. Move back through the right edge to return.
- **Ctrl + Alt + Esc** on the Windows keyboard returns immediately. A Windows banner appears during Mac control. A lost connection ends remote control after roughly two seconds of missed heartbeats. If a device is unavailable, normal Windows input stays local.
- Release held keys and mouse buttons before crossing. Drag inside an individual screen. A drag cannot cross between operating systems.
- Windows key maps to Command, Alt to Option and Ctrl to Control. Use **Windows + C** for Copy on the Mac. The Mac's keyboard layout determines typed characters. Common letters, punctuation, function keys, navigation, mouse buttons and wheels are mapped. Media keys, special layouts, secure desktops, games with raw input and OS-reserved shortcuts can behave differently.
- Closing a window keeps EdgeHop running. Reopen from the Windows notification area or the Mac menu bar. **Pause** stops sharing. **Quit** ends that copy of the app.
- Both apps request startup at user sign-in. Change **Start at sign-in** on the PC or **Open at Login** on the Mac. If macOS requires approval, use **System Settings → General → Login Items & Extensions**. If automatic registration fails, add the installed EdgeHop app there. This utility does not operate at the OS sign-in screen.
- If the Mac address changes, enter the current one in the Windows window once the old connection drops. A DHCP reservation on your router can keep it stable. No public address or port forwarding is needed.

## Connection and privacy

The Windows PC connects directly to the Mac using TCP port 43186 on private or link-local IPv4. Guest Wi-Fi isolation, VPN routes and firewalls can prevent a connection. The Mac accepts one PC at a time. No cloud relay, clipboard sharing, screen capture or keystroke history is included.

Both ends use TLS 1.3 and a per-user identity. The first connection requires approval of the same TLS session number on both computers. Subsequent connections check the saved peer public key. Do not approve unexpected requests. The Windows keyboard hook runs only during the handoff. The mouse hook is active while connected so it can detect the edge.

Use **Forget PC** and **Forget Mac** on both devices before pairing a replacement or after an identity change. The per-user identity and preferences are stored in %LOCALAPPDATA%\EdgeHop on Windows and ~/Library/Application Support/EdgeHop on macOS. Protect these files as private data.

## Removal

Quit both apps. Uninstall EdgeHop from Installed apps on Windows. On the Mac, turn off **Open at Login**, quit, remove EdgeHop from Accessibility and move the installed app to the Trash. Remove ~/Library/Application Support/EdgeHop if you want to discard the saved identity.

## Verification and source

This preview was built on Windows. Automated tests covered Windows control creation, pairing and reconnection over loopback TCP, input mapping, drag boundaries and releasing keys and buttons on disconnect. Both Mac architectures were compiled and vetted. The packaging check verifies the archive permissions, executable formats and ad hoc code directory digests. It cannot determine whether macOS will approve the app.

A live Tahoe 26.6 Mac was unavailable. The two-computer handoff, native Mac events, Gatekeeper, Accessibility approval, physical keyboard shortcut and sign-in behavior still need hardware verification. The installers were built without installing them on the development PC.

### First hardware check

Use a blank text document on the Mac. Move across at the top, middle and bottom, type a short line, scroll, double-click and try Windows + A. Move back and check that typing goes to Windows. Cross again and try Ctrl + Alt + Esc. Quit EdgeHop on the Mac while connected and confirm that Windows regains control. Finally sign out and back in on both computers and verify automatic reconnect.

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
