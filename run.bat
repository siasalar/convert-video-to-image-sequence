@echo off
setlocal enabledelayedexpansion

echo.
echo ======================================
echo   FrameForge - Setup ^& Run
echo ======================================
echo.

:: ── Check Go ──────────────────────────────────────────────────────
where go >nul 2>&1
if %errorlevel% neq 0 (
    echo [warn] Go not found in PATH.
    echo.

    :: Try winget first
    where winget >nul 2>&1
    if !errorlevel! equ 0 (
        echo [info] Installing Go via winget...
        winget install --id GoLang.Go -e --accept-source-agreements --accept-package-agreements --disable-interactivity
        echo [info] Go installed. You may need to restart your terminal for PATH changes.
    ) else (
        where choco >nul 2>&1
        if !errorlevel! equ 0 (
            echo [info] Installing Go via Chocolatey...
            choco install golang -y
        ) else (
            echo [error] No package manager found. Install Go from https://go.dev/dl/
            pause
            exit /b 1
        )
    )

    :: Refresh PATH for this session
    set "PATH=%LOCALAPPDATA%\Microsoft\WinGet\Links;C:\Program Files\Go\bin;C:\Go\bin;%PATH%"

    where go >nul 2>&1
    if !errorlevel! neq 0 (
        echo [error] Go was installed but is not in PATH.
        echo         Please restart your terminal and run this script again.
        pause
        exit /b 1
    )
)

for /f "tokens=3" %%v in ('go version') do echo [ok] Go %%v

:: ── Check FFmpeg ──────────────────────────────────────────────────
where ffmpeg >nul 2>&1
if %errorlevel% neq 0 (
    echo [warn] FFmpeg not found in PATH.
    echo.

    :: Scan common winget FFmpeg locations
    if exist "%LOCALAPPDATA%\Microsoft\WinGet\Packages" (
        for /d %%d in ("%LOCALAPPDATA%\Microsoft\WinGet\Packages\Gyan.FFmpeg*") do (
            for /d %%s in ("%%d\*") do (
                if exist "%%s\bin\ffmpeg.exe" (
                    echo [info] Found FFmpeg at %%s\bin
                    set "PATH=%%s\bin;!PATH!"
                )
            )
        )
    )

    where ffmpeg >nul 2>&1
    if !errorlevel! neq 0 (
        :: Try winget
        where winget >nul 2>&1
        if !errorlevel! equ 0 (
            echo [info] Installing FFmpeg via winget...
            winget install --id Gyan.FFmpeg -e --accept-source-agreements --accept-package-agreements --disable-interactivity

            :: Re-scan after install
            for /d %%d in ("%LOCALAPPDATA%\Microsoft\WinGet\Packages\Gyan.FFmpeg*") do (
                for /d %%s in ("%%d\*") do (
                    if exist "%%s\bin\ffmpeg.exe" (
                        set "PATH=%%s\bin;!PATH!"
                    )
                )
            )
        ) else (
            where choco >nul 2>&1
            if !errorlevel! equ 0 (
                echo [info] Installing FFmpeg via Chocolatey...
                choco install ffmpeg -y
            ) else (
                echo [error] No package manager found. Install FFmpeg from https://ffmpeg.org/download.html
                pause
                exit /b 1
            )
        )

        where ffmpeg >nul 2>&1
        if !errorlevel! neq 0 (
            echo [error] FFmpeg was installed but is not in PATH.
            echo         Please restart your terminal and run this script again.
            pause
            exit /b 1
        )
    )
)

for /f "tokens=3" %%v in ('ffmpeg -version 2^>^&1') do (
    echo [ok] FFmpeg %%v
    goto :ffmpeg_done
)
:ffmpeg_done

:: ── Check ffprobe ─────────────────────────────────────────────────
where ffprobe >nul 2>&1
if %errorlevel% neq 0 (
    echo [error] ffprobe not found. It should be bundled with FFmpeg.
    echo         Reinstall FFmpeg from https://ffmpeg.org/download.html
    pause
    exit /b 1
)
echo [ok] ffprobe found

echo.
echo All dependencies satisfied.
echo.

:: ── Build and run ─────────────────────────────────────────────────
echo Building FrameForge...
go build -o frameforge.exe .
if %errorlevel% neq 0 (
    echo [error] Build failed.
    pause
    exit /b 1
)

echo Starting FrameForge...
echo.
frameforge.exe
