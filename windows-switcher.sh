#!/bin/bash

# Windows window switcher using fzf
# This script lists all Windows applications with visible windows and allows switching to them

# Get Windows windows with their process IDs
windows_data=$(powershell.exe -Command "
Get-Process | Where-Object {\$_.MainWindowTitle -ne ''} |
ForEach-Object { \"{0}|{1}|{2}\" -f \$_.Id, \$_.ProcessName, \$_.MainWindowTitle }
" | tr -d '\r')

if [ -z "$windows_data" ]; then
    echo "No Windows windows found"
    exit 1
fi

# Use fzf to select
selected=$(echo "$windows_data" | fzf \
    --delimiter='|' \
    --with-nth=2,3 \
    --preview-window=hidden \
    --height=40% \
    --reverse \
    --prompt="Switch to Windows window > " \
    --header="Select a Windows application to focus")

if [ -n "$selected" ]; then
    process_id=$(echo "$selected" | cut -d'|' -f1)
    app_name=$(echo "$selected" | cut -d'|' -f2)
    window_title=$(echo "$selected" | cut -d'|' -f3)

    # Focus the window using PowerShell
    powershell.exe -ExecutionPolicy Bypass -Command "
Add-Type @\"
    using System;
    using System.Runtime.InteropServices;
    public class WinAPI {
        [DllImport(\"user32.dll\")]
        public static extern bool SetForegroundWindow(IntPtr hWnd);
        [DllImport(\"user32.dll\")]
        public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
    }
\"@

\$proc = Get-Process -Id $process_id -ErrorAction SilentlyContinue
if (\$proc -and \$proc.MainWindowHandle -ne [IntPtr]::Zero) {
    [WinAPI]::ShowWindow(\$proc.MainWindowHandle, 9) | Out-Null
    [WinAPI]::SetForegroundWindow(\$proc.MainWindowHandle) | Out-Null
}
" 2>/dev/null

    echo "Switched to: $app_name - $window_title"
fi
