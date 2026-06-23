# Generate PWA + favicon + apple-touch-icon PNGs for the M4 web GUI.
#
# One-shot script. Outputs to internal/web/static/icons/. Idempotent: overwrites
# existing files. Requires Windows PowerShell (uses System.Drawing).
#
# Usage:  pwsh -File scripts/gen_pwa_icons.ps1

[CmdletBinding()]
param(
    [string]$OutDir = "internal/web/static/icons"
)

Add-Type -AssemblyName System.Drawing

if (-not (Test-Path $OutDir)) {
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
}
$OutDirAbs = (Resolve-Path $OutDir).Path

function New-EtsiIcon {
    param(
        [Parameter(Mandatory)][int]$Size,
        [Parameter(Mandatory)][string]$FileName
    )
    $bmp = New-Object System.Drawing.Bitmap $Size, $Size
    $g   = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode      = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $g.TextRenderingHint  = [System.Drawing.Text.TextRenderingHint]::AntiAlias

    # Background: ETSI blue (#003B71)
    $bgColor = [System.Drawing.Color]::FromArgb(0, 59, 113)
    $bg = New-Object System.Drawing.SolidBrush $bgColor
    $g.FillRectangle($bg, 0, 0, $Size, $Size)

    # Foreground text "ETSI", white, centered
    $fg = New-Object System.Drawing.SolidBrush ([System.Drawing.Color]::White)
    $fontSize = [int]($Size * 0.28)
    $font     = New-Object System.Drawing.Font ("Segoe UI", $fontSize, [System.Drawing.FontStyle]::Bold)
    $sf       = New-Object System.Drawing.StringFormat
    $sf.Alignment     = [System.Drawing.StringAlignment]::Center
    $sf.LineAlignment = [System.Drawing.StringAlignment]::Center
    $rect = New-Object System.Drawing.RectangleF 0, 0, $Size, $Size
    $g.DrawString("ETSI", $font, $fg, $rect, $sf)

    $out = Join-Path $OutDirAbs $FileName
    $bmp.Save($out, [System.Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $bmp.Dispose(); $font.Dispose(); $bg.Dispose(); $fg.Dispose()
    Write-Host "wrote $out ($Size x $Size)"
}

New-EtsiIcon -Size 192 -FileName "icon-192.png"
New-EtsiIcon -Size 512 -FileName "icon-512.png"
New-EtsiIcon -Size 180 -FileName "apple-touch-icon.png"
New-EtsiIcon -Size 32  -FileName "favicon.png"
