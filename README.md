# BorderlessFS

BorderlessFS changes the display mode in Microsoft Flight Simulator 2024 and starts the simulator. It runs on Windows x64 without an installer.

## Download

Open a successful [Build Windows release run](https://github.com/ziul510/BorderlessFS/actions/workflows/build.yml). Under **Artifacts**, download `BorderlessFS-manual-x64`. Extract it, then run `BorderlessFS.exe`.

Published builds appear under [Releases](https://github.com/ziul510/BorderlessFS/releases) as `BorderlessFS-<tag>-x64.zip`.

## Change the display mode

1. Close MSFS 2024. Open BorderlessFS and check the `UserCfg.opt` path in the bottom bar.
2. Select **Fullscreen**, **Windowed**, or **Borderless**. The highlight shows the saved mode. Borderless fills the display without a frame.
3. Click **Start Sim**. A selected executable takes priority. Otherwise, BorderlessFS prefers the edition that matches the config path when that edition is detected.

## Find a missing file

On startup, BorderlessFS checks the standard paths before a saved custom path. If automatic discovery finds only the other edition, BorderlessFS uses that edition's standard config. To use a custom file when a standard file exists, select it from the bottom bar for that session.

If `UserCfg.opt` is missing, start MSFS 2024 once, then close it. Click the bottom bar in BorderlessFS and choose **Locate file**. Check the path for your edition.

| Edition | Configuration file |
| --- | --- |
| Steam | `%APPDATA%\Microsoft Flight Simulator 2024\UserCfg.opt` |
| Microsoft Store or Xbox | `%LOCALAPPDATA%\Packages\Microsoft.Limitless_8wekyb3d8bbwe\LocalCache\UserCfg.opt` |

If **Start Sim** asks for an executable, use **Browse** to select `FlightSimulator2024.exe`, then click **Save & Start**. Right-click **Start Sim** to select a different executable. If Windows blocks direct launch, BorderlessFS can request launch through Steam or Xbox when it detects the matching installation.

If a mode change fails, close MSFS 2024 and any editor that has `UserCfg.opt` open. If BorderlessFS reports a missing or invalid `Video` section, check that you selected the MSFS 2024 config.

## Build from source

Use Go 1.26 or later and PowerShell 7 on Windows x64.

```powershell
pwsh -File scripts/build.ps1
pwsh -File scripts/package.ps1
```

Find `BorderlessFS.exe`, `BorderlessFS-manual-x64.zip`, and its SHA-256 checksum in `%TEMP%\BorderlessFS-build`.

## License

[Apache License 2.0](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES), or press `Ctrl+L` in BorderlessFS.
