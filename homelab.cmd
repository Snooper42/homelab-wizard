@echo off
rem Runs the homelab CLI on Windows, rebuilding it first when Go is installed
rem (install Go and Node once with: winget install GoLang.Go OpenJS.NodeJS.LTS).
setlocal
set "ROOT=%~dp0"
set "ROOT=%ROOT:~0,-1%"
set "BIN=%ROOT%\bin\homelab.exe"
set "VERSION=dev"
if exist "%ROOT%\VERSION" set /p VERSION=<"%ROOT%\VERSION"
rem The newest release this checkout has (its v0.42.8 tag), as the release
rem builds and the iPhone app number it; VERSION in a copy without tags.
set "TAG="
for /f "delims=" %%T in ('git -C "%ROOT%" tag --list "v*" --merged HEAD --sort=-v:refname 2^>nul ^| findstr /r /x "v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*"') do if not defined TAG set "TAG=%%T"
if defined TAG set "VERSION=%TAG:~1%"
where go >nul 2>nul
if %errorlevel%==0 goto build
if exist "%BIN%" goto run
:shipped
rem Without Go, or Node for the page, the CLI that ships with the desktop app does the job.
for %%A in ("%ProgramFiles%\Snooper42\Homelab Wizard\homelab.exe" "%LOCALAPPDATA%\Programs\Homelab Wizard\homelab.exe") do (
  if exist %%A (
    %%A --root "%ROOT%" %*
    exit /b
  )
)
echo The homelab CLI is built with Go and Node. Install them once with:  winget install GoLang.Go OpenJS.NodeJS.LTS 1>&2
echo Or install the Homelab Wizard app, which brings its own copy. 1>&2
exit /b 1

:build
pushd "%ROOT%"
rem The page the CLI serves is built, not committed; a folder the app made
rem comes with it built.
if exist ".homelab-kit.json" if exist "web\dist\app.js" goto cli
where npm >nul 2>nul
if errorlevel 1 (popd & goto shipped)
if not exist "node_modules\esbuild" call npm ci --silent --no-audit --no-fund
node web\build.mjs
if errorlevel 1 (popd & goto shipped)
:cli
go build -trimpath -ldflags "-s -w -X main.version=%VERSION%" -o "%BIN%" ./cmd/homelab
if errorlevel 1 (popd & exit /b 1)
rem Starts the scheduled jobs without a console window.
go build -trimpath -ldflags "-s -w -H=windowsgui" -o "%ROOT%\bin\homelab-run.exe" ./cmd/homelab-run
popd

:run
"%BIN%" --root "%ROOT%" %*
