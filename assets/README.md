# Brand assets

Logos and badges for ReOpenedSpy, for game patches, launchers, server lists,
community sites and anything else that runs on the network. Use them as they
are: don't redraw, recolor or stretch them.

![ReOpenedSpy](png/logo-horizontal-1200.png)

## Files

Everything in `png/` has a transparent background, except the social preview.

| File | Size | Use |
| --- | --- | --- |
| `emblem-{1024,512,256,128,64}.png` | square | App icons, avatars, a server's icon |
| `emblem-{48,32,16}.png` | square | Favicons and tray icons (prefer 32 or larger) |
| `logo-horizontal-{1600,1200,600}.png` | about 4.5 : 1 | Headers and splash screens on light backgrounds |
| `logo-horizontal-dark-{1600,1200,600}.png` | about 4.5 : 1 | The same on dark backgrounds |
| `wordmark-{1200,600}.png`, `wordmark-dark-{1200,600}.png` | about 9 : 1 | The name alone, where the emblem is already shown |
| `badge-powered-by-{180,90}.png` | about 3.8 : 1 | "Powered by ReOpenedSpy" in menus, about screens and websites |
| `badge-mini-128x32.png`, `badge-mini-256x64.png` | 4 : 1 | Small "powered by" slots in game menus, the size of the old GameSpy and OpenSpy badges |
| `social-preview-1280x640.png` | 2 : 1 | GitHub's social preview and link cards |

The badge sits on its own light panel, so it reads on any background.

When a game needs the badge in its own texture format (for example IGI-2's
`menusystem/gamespylogo.pic`), convert from `badge-mini-128x32.png`.

## Colors

| Name | Hex |
| --- | --- |
| Aqua cyan | `#06A7E2` |
| Emerald green | `#2DC469` |
| Dark slate | `#293F4D` |
| Ice blue | `#CCE4F0` |
| White | `#FFFFFF` |

Text set next to the logo uses a rounded geometric sans; Montserrat is the
closest free match.

## Credit

Link back to the project when you use a badge or logo, for example:
"Online play powered by ReOpenedSpy".

## Sources and rebuilding

`source/` holds the original artwork: the emblem and the horizontal logo on
white. `brand-sheet.jpg` is the identity sheet they come from. Every PNG is
built from those two sources:

```sh
python3 tools/brand_assets.py
```

The script cuts the emblem out along its circle, removes the logo's white
background while keeping soft edges and shadows, lightens the slate lettering
for the `-dark` files, and composes the badges and social preview. It needs
Pillow, NumPy and the Montserrat font. To change the art, replace a file in
`source/` and run it again.
