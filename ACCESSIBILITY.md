# Accessibility

This is about the [project page](https://efops.github.io/capsule/) and its
[demo page](https://efops.github.io/capsule/demo/). The aim for both is
level AA of the Web Content Accessibility Guidelines (WCAG) 2.2.

capsule itself is a command-line program: it prints plain text, uses no
colour that carries meaning by itself, and reads and writes ordinary files, so
it works with whatever terminal, screen reader or braille display you use
with your shell. The documentation is Markdown, shown by GitHub.

No independent audit has been made, and nobody who depends on assistive
technology has tested the pages yet. What follows is what the author checked,
how, and what is known not to be good enough.

## What was checked

Checked on 4 December 2026, for version 0.16.0 of the pages.

| What | How | Result |
|---|---|---|
| Contrast of text | Every pair of text and background colour, light and dark, computed with the WCAG formula | All at least 4.5 to 1. The faintest text colour was 2.4 to 1 and was replaced |
| Contrast of controls | The borders of buttons, tabs and fields against the page | At least 3 to 1. They were 1.2 to 1 and were changed |
| Keyboard | Read from the markup and the script, not tried with every browser | Everything that can be clicked is a link, a button or a form field and shows a focus ring. The tabs at the top move with the arrow keys, Home and End. A link at the very start of each page skips to the content |
| Moving pictures | Run in a browser | "Pause the animations" stops all three pictures on the project page and remembers the choice. On the demo page, "Show it whole, without motion" does the same for a recording. Both are still from the start when the system asks for reduced motion. Nothing flashes |
| Text for pictures | Read | Each picture has a description that says what it shows, not only what it is. The benchmark bars repeat a table that is beside them |
| Names and roles | Read from the markup | Fields have labels, groups of buttons have names, pressed and selected states are marked, and changing results are announced once rather than letter by letter |
| Small screens and zoom | Rendered 500 pixels wide | The text reflows. The pictures do not: see below |
| Language | Read | The pages say that they are in English |

## What is not good enough yet

- **The animated pictures on a narrow screen.** They keep a width at which
  their lettering can be read and scroll sideways instead of shrinking. Their
  descriptions say the same in words.
- **The pictures in the README on GitHub.** GitHub shows them as images, so
  there is no button to pause them there. They stop if your system asks for
  reduced motion, and each loop is slow and has nothing that flashes. The
  same pictures can be paused on the project page.
- **The cipher laboratory on the demo page** shows a grid of 104 small
  buttons, one for each unit of the network. Each has a name, but going
  through them one at a time with a keyboard is slow, and there is no
  shortcut past the grid other than the page's headings.
- **Recordings of terminal sessions** on the demo page are pictures of text.
  Their descriptions name the script they show, not every line; the scripts
  themselves are in [`demo/`](demo/) and print the same text when run.
- **The dashboard** (`capsule dashboard`) was not part of this check. It
  was built with a table of the same figures beside its charts and with
  keyboard focus on what can be picked, but its colours and its behaviour
  with assistive technology have not been measured as the pages' were.
- **No test with a screen reader in use** has been made: not VoiceOver, NVDA,
  JAWS or TalkBack. The markup follows the rules they rely on, which is not
  the same as having listened to it.

## Telling us about a problem

If something on the pages, in the documentation or in the program's output
gets in your way, please [open an issue](https://github.com/efops/capsule/issues/new/choose)
and say what you were using (browser, assistive technology) and what
happened. Such reports are treated as defects, not as requests.
