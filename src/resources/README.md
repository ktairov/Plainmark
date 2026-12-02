# Application icon

`AppIcon.icon` is the macOS Icon Composer source. Its artwork is the unchanged
1024-pixel image from the existing Plainmark icon. The solid dark green background
fills the system enclosure; additional glass, specular effects and translucency
are disabled on the artwork.

Build with `make build` from `src/`. MyGo compiles the composition using Xcode's
`actool` and includes both `Assets.car` and a generated `AppIcon.icns` fallback in
the signed application. macOS packaging requires Xcode 26 or later.

`icon.png` remains the icon for other platforms. `icon.icns` is the legacy source.
