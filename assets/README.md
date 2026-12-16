# Brand assets

Logos and badges for renwspy, for game patches, launchers, server lists,
community sites and anything else that runs on the network. Use them as they
are: don't redraw, recolor or stretch them.

![renwspy](png/logo-horizontal-1200.png)

## Files

Everything in `png/` has a transparent background, except the social preview
and the `panel` badges. The black outline around the wordmark and the emblem
keeps them readable on light, dark and colored backgrounds.

| File | Size | Use |
| --- | --- | --- |
| `emblem-{512,256,128,64}.png` | square | App icons, avatars, a server's icon |
| `emblem-{48,32,16}.png` | square | Favicons and tray icons (prefer 32 or larger) |
| `logo-horizontal-{1600,1200,600}.png` | about 3 : 1 | Headers and splash screens, on any background |
| `wordmark-{1200,600}.png` | about 4.5 : 1 | The name alone, where the emblem is already shown |
| `badge-powered-by-dark-{1200,600,300}.png` | about 3 : 1 | "Powered by renwspy" on dark backgrounds (white "POWERED BY") |
| `badge-powered-by-{1200,600,300}.png` | about 3 : 1 | The same on light backgrounds (black "POWERED BY") |
| `badge-mini-128x32.png`, `badge-mini-256x64.png` | 4 : 1 | "Powered by" slots in dark game menus, the size of the old GameSpy and OpenSpy badges |
| `badge-mini-panel-128x32.png`, `badge-mini-panel-256x64.png` | 4 : 1 | The same on a dark panel, for menus of any color |
| `social-preview-1280x640.png` | 2 : 1 | GitHub's social preview and link cards |

When a game needs the badge in its own texture format (for example IGI-2's
`menusystem/gamespylogo.pic`), convert from `badge-mini-128x32.png`.

## Colors

| Name | Hex |
| --- | --- |
| Spy blue | `#00A0FE` |
| White | `#FFFFFF` |
| Outline black | `#000000` |
| Night (background) | `#090A0E` |

"POWERED BY" and other text set next to the logo use a geometric sans;
Montserrat is the closest free match.

## Credit

Link back to the project when you use a badge or logo, for example:
"Online play powered by renwspy" with a link to `renwspy.com`.

## Sources and rebuilding

`source/renwspy-powered-by.jpg` is the original artwork, on its dark
background. Every PNG is built from it:

```sh
python3 tools/brand_assets.py
```

The script removes the background while keeping the black outline and soft
edges, separates the emblem, the "POWERED BY" line and the wordmark, and
composes the logos, badges and social preview. It needs Pillow, NumPy and the
Montserrat font. To change the art, replace the source and run it again.
