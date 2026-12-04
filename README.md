# BorderlessFS

BorderlessFS sets the display mode for Microsoft Flight Simulator 2024 and launches the simulator. It runs on Windows x64 without an installer or Go.

## Getting started

1. Download `BorderlessFS-<tag>-x64.zip` from [GitHub Releases](https://github.com/ziul510/BorderlessFS/releases). Extract it and open `BorderlessFS.exe`.
2. Close MSFS 2024 before changing modes. Check the configuration path in the bar at the bottom. Select **Fullscreen**, **Windowed**, or **Borderless**. Borderless fills the display without a window frame.
3. When your selection is highlighted, click **Start Sim**. BorderlessFS uses the edition that owns the standard config unless you choose an executable.

## If a file is missing

If the configuration is missing, run MSFS 2024 once and close it. Reopen BorderlessFS or click the bottom bar and choose **Locate file**. Select the simulator's `UserCfg.opt`. The standard locations are:

- Steam: `%APPDATA%\Microsoft Flight Simulator 2024\UserCfg.opt`
- Microsoft Store or Xbox: `%LOCALAPPDATA%\Packages\Microsoft.Limitless_8wekyb3d8bbwe\LocalCache\UserCfg.opt`

If the simulator is missing, click **Start Sim**, then type the path or click **Browse** and select `FlightSimulator2024.exe`. If Windows blocks direct launch, BorderlessFS can request launch through Steam or Xbox when it detects the corresponding MSFS 2024 installation. Right-click **Start Sim** to choose a different executable. BorderlessFS remembers these selections for your Windows account.

If saving fails, close MSFS 2024 and any editor holding `UserCfg.opt`. Check that you can write to the file. If the app reports that the Video section is missing or invalid, check that you selected the MSFS 2024 configuration.

## Build from source

On Windows x64, use Go 1.26 or later and PowerShell 7.

```powershell
pwsh -File scripts/build.ps1
pwsh -File scripts/package.ps1
```

Find the EXE, ZIP, and ZIP checksum in the `BorderlessFS-build` folder under your temporary directory. The ZIP also contains `SHA256SUMS.txt`. You can download the same files from a manual run of the [Build Windows release workflow](.github/workflows/build.yml).

## License

[Apache License 2.0](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES) for bundled components. Press Ctrl+L to view the licenses in the app.
