# Generates the macOS app icon from the Windows master artwork.
# Output: a 1024px HIG-style rounded-square icon (824 content in a 1024 canvas,
# ~185px corner radius) plus a 512px copy embedded by the darwin desktop shell.
param(
    [string]$Source = "$PSScriptRoot/windows/app-icon.png",
    [string]$OutMac = "$PSScriptRoot/darwin/app-icon-mac.png",
    [string]$OutEmbedded = "$PSScriptRoot/../backend/internal/desktopapp/assets/app-icon-darwin.png"
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing

# ASCII-only comments: Windows PowerShell 5.1 reads BOM-less scripts as ANSI,
# so non-ASCII text here would corrupt the inline C# source.
Add-Type -ReferencedAssemblies System.Drawing -TypeDefinition @'
using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Drawing.Imaging;

public static class MacIconGen {
    public static void Generate(string sourcePath, string out1024, string out512) {
        using (var src = new Bitmap(sourcePath)) {
            // Sample gradient endpoints on the vertical centerline above and
            // below the white glyph so the brand colours stay unchanged.
            Color top = src.GetPixel(src.Width / 2, (int)(src.Height * 0.12));
            Color bottom = src.GetPixel(src.Width / 2, (int)(src.Height * 0.88));
            using (var art = Render(src, top, bottom, 1024)) {
                art.Save(out1024, ImageFormat.Png);
                using (var small = new Bitmap(art, new Size(512, 512))) {
                    small.Save(out512, ImageFormat.Png);
                }
            }
        }
    }

    static Bitmap Render(Bitmap src, Color top, Color bottom, int canvas) {
        var bmp = new Bitmap(canvas, canvas, PixelFormat.Format32bppArgb);
        using (var g = Graphics.FromImage(bmp)) {
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.InterpolationMode = InterpolationMode.HighQualityBicubic;
            g.PixelOffsetMode = PixelOffsetMode.HighQuality;
            g.Clear(Color.Transparent);

            // HIG: centered 824 content area inside a 1024 canvas, radius ~185.
            float margin = canvas * 100f / 1024f;
            float size = canvas - margin * 2;
            float radius = canvas * 185f / 1024f;
            using (var path = RoundedRect(margin, margin, size, size, radius))
            using (var brush = new LinearGradientBrush(
                new RectangleF(margin, margin, size, size), top, bottom, LinearGradientMode.Vertical)) {
                g.FillPath(brush, path);
            }

            using (var glyph = new Bitmap(src.Width, src.Height, PixelFormat.Format32bppArgb)) {
                for (int y = 0; y < src.Height; y++) {
                    for (int x = 0; x < src.Width; x++) {
                        Color c = src.GetPixel(x, y);
                        if (c.A > 40 && c.R > 220 && c.G > 220 && c.B > 220) {
                            glyph.SetPixel(x, y, Color.White);
                        }
                    }
                }
                g.DrawImage(
                    glyph,
                    new RectangleF(margin, margin, size, size),
                    new RectangleF(0, 0, src.Width, src.Height),
                    GraphicsUnit.Pixel);
            }
        }
        return bmp;
    }

    static GraphicsPath RoundedRect(float x, float y, float w, float h, float r) {
        var path = new GraphicsPath();
        float d = r * 2;
        path.AddArc(x, y, d, d, 180, 90);
        path.AddArc(x + w - d, y, d, d, 270, 90);
        path.AddArc(x + w - d, y + h - d, d, d, 0, 90);
        path.AddArc(x, y + h - d, d, d, 90, 90);
        path.CloseFigure();
        return path;
    }
}
'@

New-Item -ItemType Directory -Force -Path (Split-Path $OutMac), (Split-Path $OutEmbedded) | Out-Null
[MacIconGen]::Generate((Resolve-Path $Source), $OutMac, $OutEmbedded)
Write-Host "generated: $OutMac"
Write-Host "generated: $OutEmbedded"
