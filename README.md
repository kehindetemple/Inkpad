# Inkling

Plain-text editor for Windows (Go + Win32, no cgo, no third-party modules).

Build:  pwsh -File .\tools\build-windows.ps1
Test:   go test ./internal/...

- Grey suggestion: Tab accepts (press again for the next word), Esc hides it.
- Autocorrect: runs on Space, Enter and punctuation. Backspace right after undoes it.
- Right-click a word for alternatives or to add it to your dictionary.
- Online AI (optional): AI > Online AI settings, fill in base_url, api_key and model
  (any OpenAI-compatible API), set "enabled": true, save. Up to 1,000 characters
  before the cursor are sent to that service. The key is stored as plain text in
  %APPDATA%\Inkling\ai.json.
- Helpers are on for .txt, .md, .text, .rtf, .eml and unnamed files only.
- The formatting toolbar styles selected text directly: bold, italic, underline,
  strike-through, subscript, font family, font size, and text color. Ctrl+B and
  Ctrl+U toggle bold and underline; formatting with no selection applies to new
  typing. RTF files preserve rich formatting. Plain text files remain plain text.
  The editor also has links, headings, lists, bordered text tables, and uppercase
  conversion. Toolbar and tab controls show their names when hovered.
- The Theme button switches between Notepad light, Inkling dark, Ocean, and Rose,
  or opens a custom color wheel. Theme, font, and color preferences are saved in
  the Inkling settings file.
- The microphone button opens Windows voice typing (Win+H). Dictation availability
  depends on Windows voice typing and its configured language/microphone.
- The newspaper icon in the window, taskbar, and executable file is bundled from
  `cmd/inkling/Inkling.ico`.
