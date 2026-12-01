# Reading interface

The visual authority is the user-approved plan.md, sections 4–5. This implementation follows that specification directly.

- Mode: Read, with small Operate controls for opening, reloading, zooming, finding, and locating source issues.
- Native AppKit chrome surrounds a WKWebView of fixed US Letter pages. Windows resize the viewport, never the screenplay measure.
- Courier Prime 12 pt on a 12 pt grid for screenplay/source; system UI font for controls.
- Wave: background #1F1F28, page #16161D, text #DCD7BA, accent #7AA89F, focus #7FB4CA, problem #FF7A85, warning #E6C384.
- Lotus: background #F2ECBC, page #FFFCF0, text #545464, accent #4E6854, focus #326B75, problem #B32632, warning #805600.
- Inspector starts closed. Problems and warnings have text labels and different underline patterns. Loading/read failures retain the last complete screenplay with visible status.
- No decorative motion. Theme and zoom preserve pagination and reading context.
