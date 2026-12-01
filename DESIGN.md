# Reading interface

The visual authority is the user-approved plan.md, sections 4–5. This implementation follows that specification directly.

- Mode: Read, with small Operate controls for opening, reloading, zooming, finding, and locating source issues.
- Native AppKit chrome surrounds a WKWebView of fixed US Letter pages. Windows resize the viewport, never the screenplay measure.
- Courier Prime 12 pt on a 12 pt grid for screenplay/source; system UI font for controls.
- Wave: background #1F1F28, page #16161D, text #DCD7BA, accent #7AA89F, focus #7FB4CA, problem #FF7A85, warning #E6C384.
- Lotus: background #F2ECBC, page #FFFCF0, text #545464, accent #4E6854, focus #326B75, problem #B32632, warning #805600.
- Inspector starts closed. Problems and warnings have text labels and different underline patterns. Loading/read failures retain the last complete screenplay with visible status.
- No decorative motion. Theme and zoom preserve pagination and reading context.
- Scene navigation is a hideable left outline, normally 270 px wide, using system UI type. Fountain sections collapse their descendants; scene rows show the heading, scene number, and measured page reference.
- Current-scene state uses the theme's selection fill and semibold text. Keyboard focus remains distinct through an inset focus ring. Arrow keys navigate the outline and expand or collapse sections; live reload preserves section state and meaningful keyboard focus.
- At viewport widths of 650 px or less, the outline becomes a 240 px overlay, capped at 70% of the viewport. Selecting a scene closes it and returns focus to the reader, leaving the fixed screenplay measure intact.
- Follow Neovim starts enabled for each document window. Its toggle shows a pressed state, with a quiet waiting, current-line, or paused status. Following changes the reading position without taking focus from the external editor.
- PDF output retains the measured US Letter pagination and Courier Prime typography, using black text on white paper independently of reader theme or zoom. Navigation, search highlights, diagnostic marks, and page shadows stay out of the exported screenplay.
